"""Readers of the CLI's standard error and of the run records of run_stage.py.

A line of a form not listed here fails the read: no value is guessed.
"""

import json
import re
from decimal import Decimal
from pathlib import Path

STAGES = ("generation", "shorten", "review")
_STAGE = "(generation|shorten|review)"
_ORIGIN = "(run|reused)"

_TOKENS_KNOWN = re.compile(
    r"tokens: %s %s known input=(\d+) cache_read=(\d+) cache_write=(\d+) output=(\d+) (?:model=(.+)|nomodel)" % (_STAGE, _ORIGIN))
_TOKENS_UNKNOWN = re.compile(r"tokens: %s %s unknown reason=(\S+) (?:model=(.+)|nomodel)" % (_STAGE, _ORIGIN))
_COST_KNOWN = re.compile(
    r"cost: %s %s known usd=(\d+\.\d{6}) (?:flat|off-peak|peak|short-prompt|long-prompt) at=\S+" % (_STAGE, _ORIGIN))
_COST_UNKNOWN = re.compile(r"cost: %s %s unknown reason=(\S+) at=\S+" % (_STAGE, _ORIGIN))
_OVER_LIMIT = re.compile(r"warning: the article body is (\d+) characters, over the (\d+)-character limit")
_WROTE = re.compile(r"wrote the article to .+ \(model: (.+), model version: .+\)")
_FAILURE = re.compile(r"(?:the (?:transcript|write|publish) stage|the run) failed: .*")
_OTHER = (
    re.compile(r"warning: .*"),
    re.compile(r"the shorten step ran \(model: .+, model version: .+\)"),
    re.compile(r"the review step returned .+"),
    re.compile(r"wrote the review log to .+"),
    re.compile(r"saved the artifacts to .+"),
    re.compile(r"cost-total: (?:run|article) (?:known usd=\d+\.\d{6}|unknown)"),
    re.compile(r"(?:yt-dlp|the LLM call) timed out after the \d+-minute limit"),
    re.compile(r"the run was interrupted; .*"),
    re.compile(r"the cached transcript is invalid; .*"),
    re.compile(r"the finished article was kept in .+"),
    re.compile(r"the article was written to .+, but writing the review log to .+ failed: .*"),
    re.compile(r"do not run again: .*"),
    re.compile(r"--no-review skips the review step, .*"),
)
# The line the 0170 runs appended to their logs.
_LEGACY_END = re.compile(r"rc=(\d+) seconds=(\d+)")


class LogError(Exception):
    pass


class Log:
    def __init__(self):
        self.tokens = {}  # (stage, origin) -> (input, cache_read, cache_write, output) or None
        self.costs = {}  # (stage, origin) -> Decimal or None
        self.models = {}  # (stage, origin) -> model name or None
        self.over_limit = None  # (body characters, limit) or None
        self.article_model = None
        self.failures = []
        self.legacy_end = None  # (exit code, seconds) or None


def _set(table, key, value, where):
    if key in table:
        raise LogError("%s: two lines for %s %s" % (where, key[0], key[1]))
    table[key] = value


def read_log(path):
    log = Log()
    try:
        text = Path(path).read_text(encoding="utf-8")
    except (OSError, UnicodeError) as exc:
        raise LogError("%s: %s" % (path, exc))
    if text and not text.endswith("\n"):
        raise LogError("%s: the last line is cut off" % path)
    for number, line in enumerate(text.split("\n")[:-1], 1):
        where = "%s:%d" % (path, number)
        if log.legacy_end is not None:
            raise LogError("%s: a line after the exit code line" % where)
        m = _LEGACY_END.fullmatch(line)
        if m:
            log.legacy_end = (int(m[1]), int(m[2]))
            continue
        if not line.startswith("yt2column: "):
            raise LogError("%s: unexpected line" % where)
        body = line[len("yt2column: "):]
        if m := _TOKENS_KNOWN.fullmatch(body):
            _set(log.tokens, (m[1], m[2]), tuple(int(m[i]) for i in (3, 4, 5, 6)), where)
            log.models[(m[1], m[2])] = m[7]
        elif m := _TOKENS_UNKNOWN.fullmatch(body):
            _set(log.tokens, (m[1], m[2]), None, where)
            log.models[(m[1], m[2])] = m[4]
        elif m := _COST_KNOWN.fullmatch(body):
            _set(log.costs, (m[1], m[2]), Decimal(m[3]), where)
        elif m := _COST_UNKNOWN.fullmatch(body):
            _set(log.costs, (m[1], m[2]), None, where)
        elif m := _OVER_LIMIT.fullmatch(body):
            log.over_limit = (int(m[1]), int(m[2]))
        elif m := _WROTE.fullmatch(body):
            log.article_model = m[1]
        elif _FAILURE.fullmatch(body):
            log.failures.append(body)
        elif not any(p.fullmatch(body) for p in _OTHER):
            raise LogError("%s: unexpected line" % where)
    return log


def call_name(article, stage, attempt, number=1):
    """The name of a run record. number tells apart the writeouts of one stage."""
    name = "%s.%s.%s" % (article, stage, attempt)
    return name if number == 1 else "%s-%d" % (name, number)


class Call:
    """One start of the CLI recorded by run_stage.py. Every writeout has attempt "writeout"."""

    def __init__(self, directory, name, start, end):
        self.name = name
        self.log_path = Path(directory) / (name + ".log")
        self.article = start["article"]
        self.video = start["video"]
        self.stage = start["stage"]
        self.attempt = start["attempt"]
        self.started_at = start["started_at"]
        self.exit_code = None if end is None else end["exit_code"]
        self.seconds = None if end is None else end["seconds"]

    @property
    def interrupted(self):
        return self.exit_code is None or self.exit_code < 0


def read_calls(directory):
    directory = Path(directory)
    calls = []
    for start_path in sorted(directory.glob("*.start.json")):
        name = start_path.name[: -len(".start.json")]
        end_path = directory / (name + ".end.json")
        try:
            start = json.loads(start_path.read_text(encoding="utf-8"))
            end = json.loads(end_path.read_text(encoding="utf-8")) if end_path.exists() else None
            call = Call(directory, name, start, end)
            number = start.get("number", 1)  # records made before writeouts were numbered have none
            if type(number) is not int or number < 1 or (number > 1 and call.attempt != "writeout"):
                raise ValueError("bad number")
            if call.stage not in STAGES or name != call_name(call.article, call.stage, call.attempt, number):
                raise ValueError("the record does not match its name")
        except (OSError, ValueError, KeyError, TypeError) as exc:
            raise LogError("%s: broken run record: %s" % (start_path, exc))
        calls.append(call)
    return calls
