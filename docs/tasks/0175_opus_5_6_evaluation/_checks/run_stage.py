"""Runs the evaluation's CLI calls after checking the approval, the cache, and the cost.

  run_stage.py cache-check --cli CLI                      (no API key, no LLM)
  run_stage.py run --cli CLI BATCH [--skip ARTICLE ...]   (paid)
  run_stage.py retry --cli CLI ARTICLE STAGE              (paid, on a human's instruction)
  run_stage.py writeout --cli CLI ARTICLE STAGE           (no API key, no LLM)

BATCH is generation, shorten, review (all tier 1 calls of that stage, in
parallel) or tier3 (the next single tier 3 call). --eval-dir holds the cache and
the earlier outputs; --root (default EVAL_DIR/0175) holds the approval record
and everything this script writes.
"""

import argparse
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import threading
import time
from datetime import datetime, timezone
from decimal import Decimal
from pathlib import Path

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).resolve().parent))
import evallog  # noqa: E402

MODEL = "claude-opus-5-6"
TIER1 = ("roNZ-rLxhUE", "18tbwwPM91A", "zW1RBacSqjk", "leE02uqgaKg", "EqnGQDU71-Y")
TIER3 = ("5DbGpfqGCa4",)
RUNS = (1, 2)
MAX_RETRIES = 2
# The largest measured cost of one call, per tier and stage (design section 3.4).
PROJECTED = {
    (1, "generation"): Decimal("0.339872"), (1, "shorten"): Decimal("0.175392"), (1, "review"): Decimal("0.150452"),
    (3, "generation"): Decimal("0.627416"), (3, "shorten"): Decimal("0.327488"), (3, "review"): Decimal("0.279688"),
}
# Generation input tokens of the baseline runs, used until the candidate has one.
BASELINE_INPUT = {
    "roNZ-rLxhUE": 21451, "18tbwwPM91A": 16528, "zW1RBacSqjk": 14937,
    "leE02uqgaKg": 15041, "EqnGQDU71-Y": 11377, "5DbGpfqGCa4": 38904,
}
OUTPUT_LIMIT = 40000
USD_PER_INPUT = Decimal(4) / 1000000
USD_PER_OUTPUT = Decimal(20) / 1000000
USAGE_HINT = "yt2column: run 'yt2column -h' for usage"


class Refused(Exception):
    pass


def tier_of(video):
    return 1 if video in TIER1 else 3


def articles(tier):
    return ["%s-%d" % (v, n) for v in (TIER1 if tier == 1 else TIER3) for n in RUNS]


def now():
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds")


def sha256(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def write_json(path, value):
    Path(path).write_text(json.dumps(value, indent=1, sort_keys=True) + "\n", encoding="utf-8")


# --- approval, cost, and state ---

def read_approval(root):
    """The last line of the approval record; only it is followed."""
    path = root / "approval.jsonl"
    try:
        lines = [x for x in path.read_text(encoding="utf-8").split("\n") if x.strip()]
        record = json.loads(lines[-1], parse_float=Decimal)
        required = {"approved_at": str, "count": int, "estimate_usd": (int, Decimal), "limit_usd": (int, Decimal),
                    "key_var": str, "cli_sha256": str}
        optional = {"workspace_var": str, "decided_costs": dict}
        if set(record) - set(required) - set(optional):
            raise ValueError("unknown member")
        for name, kind in required.items():
            if not isinstance(record[name], kind) or record[name] in ("", 0):
                raise ValueError("bad " + name)
        # A key value written in place of a variable name must not be echoed later.
        for name in ("key_var", "workspace_var"):
            if name in record and not re.fullmatch(r"[A-Z_][A-Z0-9_]*", str(record[name])):
                raise ValueError("bad " + name)
        for name, kind in optional.items():
            if name in record and (not isinstance(record[name], kind) or record[name] == ""):
                raise ValueError("bad " + name)
        for value in record.get("decided_costs", {}).values():
            if not isinstance(value, (int, Decimal)) or value < 0:
                raise ValueError("bad decided cost")
    except (OSError, ValueError, KeyError, IndexError, TypeError) as exc:
        raise Refused("the approval record %s cannot be read: %s" % (path, exc))
    return record


def secrets_of(approval):
    """The child's secret variables, from the variables the record names."""
    names = {"ANTHROPIC_API_KEY": approval["key_var"]}
    if "workspace_var" in approval:
        names["ANTHROPIC_WORKSPACE_ID"] = approval["workspace_var"]
    values = {}
    for child_name, name in names.items():
        if not os.environ.get(name):
            raise Refused("the variable %s named in the approval record is not set" % name)
        values[child_name] = os.environ[name]
    return values


def generation_input(video, calls):
    measured = []
    for call in calls:
        if call.video == video and call.stage == "generation" and call.exit_code == 0 and call.attempt != "writeout":
            try:
                tokens = evallog.read_log(call.log_path).tokens.get(("generation", "run"))
            except evallog.LogError:
                continue  # total_cost judges this call itself
            if tokens:
                measured.append(sum(tokens[:3]))
    return max(measured) if measured else BASELINE_INPUT[video]


def estimate(call, calls):
    """An upper estimate of a call whose cost the log does not give."""
    tokens = generation_input(call.video, calls)
    if call.stage != "generation":
        tokens += OUTPUT_LIMIT
    return tokens * USD_PER_INPUT + OUTPUT_LIMIT * USD_PER_OUTPUT


def call_cost(call, calls):
    """(cost in USD, how it was obtained). Raises LogError when the log cannot be read."""
    if call.interrupted:
        return estimate(call, calls), "estimated"
    if usage_error(call):  # the CLI stopped before any LLM call
        return Decimal(0), "no call"
    log = evallog.read_log(call.log_path)
    known = log.costs.get((call.stage, "run"))
    if known is not None:
        return known, "measured"
    if call.exit_code == 0:
        if (call.stage, "run") not in log.costs:
            raise evallog.LogError("%s: a successful call has no cost line" % call.log_path)
        return estimate(call, calls), "estimated"
    if any("unexpected HTTP status: 401:" in f for f in log.failures):
        return Decimal(0), "rejected key"
    return estimate(call, calls), "estimated"


def usage_error(call):
    """Whether the CLI ended on a configuration or usage error. A crash exits with 2 as well."""
    if call.exit_code != 2:
        return False
    try:
        lines = call.log_path.read_text(encoding="utf-8").split("\n")
    except (OSError, UnicodeError):
        return False
    return (lines[-2:] == [USAGE_HINT, ""]
            and all(x.startswith("yt2column: ") and not x.startswith(("yt2column: tokens:", "yt2column: cost:"))
                    for x in lines[:-1]))


def config_error(call):
    """A mistake of the operator's settings: neither a failure nor a retry."""
    if usage_error(call):
        return True
    if call.interrupted or call.exit_code == 0:
        return False
    try:
        failures = evallog.read_log(call.log_path).failures
    except evallog.LogError:
        return False
    if any("unexpected HTTP status: 401:" in f for f in failures):
        return True
    # A 400 counts only after the operator found a setting to be its cause and
    # created "<call name>.config-error" next to the log.
    return (any("unexpected HTTP status: 400:" in f for f in failures)
            and call.log_path.with_name(call.name + ".config-error").exists())


def total_cost(calls, approval):
    """The cost of every call so far. A call that cannot be estimated needs a decided cost."""
    decided = approval.get("decided_costs", {})
    total = Decimal(0)
    for call in calls:
        if call.attempt == "writeout":
            continue
        if call.name in decided:
            total += decided[call.name]
            continue
        try:
            total += call_cost(call, calls)[0]
        except evallog.LogError as exc:
            raise Refused("the cost of %s cannot be estimated and the approval record decides none: %s" % (call.name, exc))
    return total


def paid(calls, article, stage):
    return [c for c in calls if c.article == article and c.stage == stage and c.attempt != "writeout"]


def saved_call(root, calls, article, stage):
    """The failed call whose response was saved before a later write failed, or None."""
    video = article.rsplit("-", 1)[0]
    mine = paid(calls, article, stage)
    if any(c.exit_code == 0 for c in mine) or not (root / "artifacts" / article / ("%s.%s.json" % (video, stage))).exists():
        return None
    for call in sorted(mine, key=lambda c: c.attempt, reverse=True):
        if not call.interrupted and call.exit_code != 2:
            try:
                if evallog.read_log(call.log_path).costs.get((stage, "run")) is not None:
                    return call
            except evallog.LogError:
                pass
    return None


def state(root, calls, article, stage):
    """none, ok, unwritten (saved, but a later write failed), or failed."""
    if any(c.article == article and c.stage == stage and c.exit_code == 0 for c in calls):
        return "ok"
    if saved_call(root, calls, article, stage):
        return "unwritten"
    return "none" if all(config_error(c) for c in paid(calls, article, stage)) else "failed"


def exhausted(root, calls, article):
    """Whether the article failed more often than it may be retried."""
    failures = 0
    for stage in evallog.STAGES:
        saved = saved_call(root, calls, article, stage)
        failures += sum(1 for c in paid(calls, article, stage)
                        if c.exit_code != 0 and not config_error(c) and (saved is None or c.name != saved.name))
    return failures > MAX_RETRIES


def over_limit(calls, article, stage):
    for c in calls:
        if c.article == article and c.stage == stage and c.exit_code == 0:
            return evallog.read_log(c.log_path).over_limit is not None
    raise Refused("no successful %s of %s" % (stage, article))


def next_stage(root, calls, article, skip):
    """The stage to launch next, or None when the article needs none. Refuses on an unsettled stage."""
    for stage in evallog.STAGES:
        if stage == "shorten" and not over_limit(calls, article, "generation"):
            continue
        current = state(root, calls, article, stage)
        if current == "none":
            return None if article in skip else stage
        if current == "unwritten":
            raise Refused("write out the %s of %s first (writeout)" % (stage, article))
        if current == "failed":
            if article in skip or exhausted(root, calls, article):
                return None
            raise Refused("the %s of %s failed: retry it, or pass --skip %s" % (stage, article, article))
    return None


def plan_batch(root, calls, batch, skip):
    if batch == "tier3":
        for article in articles(1):
            if next_stage(root, calls, article, skip):
                raise Refused("tier 1 is not finished: %s" % article)
        for article in articles(3):
            stage = next_stage(root, calls, article, skip)
            if stage:
                return [(article, stage)]
        return []
    wanted = []
    order = evallog.STAGES.index(batch)
    for article in articles(1):
        if batch == "generation":
            if state(root, calls, article, batch) == "none" and article not in skip:
                wanted.append((article, batch))
            continue
        if state(root, calls, article, "generation") == "none" and article not in skip:
            raise Refused("the generation of %s has not run" % article)
        stage = next_stage(root, calls, article, skip)
        if stage == batch:
            wanted.append((article, stage))
        elif stage and evallog.STAGES.index(stage) < order:
            raise Refused("the %s of %s comes first" % (stage, article))
    return wanted


# --- launching ---

def copy_cache(eval_dir, video, target):
    source = eval_dir / "cache"
    slot = (source / (video + ".current")).read_text(encoding="utf-8").strip()
    target.mkdir(parents=True)
    shutil.copy2(source / (video + ".current"), target)
    shutil.copytree(source / ("%s.%s" % (video, slot)), target / ("%s.%s" % (video, slot)))


def cache_hashes(eval_dir):
    hashes = {}
    for video in TIER1 + TIER3:
        source = eval_dir / "cache"
        slot = (source / (video + ".current")).read_text(encoding="utf-8").strip()
        for path in [source / (video + ".current")] + sorted((source / ("%s.%s" % (video, slot))).iterdir()):
            if path.is_file():
                hashes[str(path.relative_to(source))] = sha256(path)
    return hashes


def child_env(cache_dir):
    return {"HOME": os.environ["HOME"], "PATH": os.environ["PATH"],
            "YT2COLUMN_CACHE_DIR": str(cache_dir), "YT2COLUMN_YTDLP_PATH": "/usr/bin/false"}


def url_of(video):
    return "https://www.youtube.com/watch?v=" + video


def flags_for(root, calls, article, stage, name, writeout):
    flags = ["--keep-cache", "--artifacts", str(root / "artifacts" / article), "--out", str(root / "out" / (name + ".md"))]
    if writeout:
        flags += {"generation": ["--after", "generation", "--no-shorten", "--no-review"],
                  "shorten": ["--after", "shorten", "--no-review"],
                  "review": ["--after", "review"]}[stage]
        return flags
    if stage == "generation":
        flags += ["--no-review", "--no-shorten"]
    elif stage == "shorten":
        flags += ["--after", "generation", "--no-review"]
    else:
        if state(root, calls, article, "shorten") == "ok":
            flags += ["--after", "shorten"]
        else:
            flags += ["--after", "generation", "--no-shorten"]
        flags += ["--review-log", str(root / "out" / (name + ".review-changes.txt"))]
    return flags


class Launch:
    def __init__(self, args, calls, article, stage, attempt, secrets):
        self.article, self.stage = article, stage
        self.video = article.rsplit("-", 1)[0]
        self.attempt, self.number = attempt, 1
        self.log_dir = args.root / "log"
        self.name = evallog.call_name(article, stage, attempt)
        # A failed writeout keeps its files, so the next one takes the first unused name.
        while attempt == "writeout" and ((args.root / "work" / self.name).exists()
                                         or (self.log_dir / (self.name + ".log")).exists()):
            self.number += 1
            self.name = evallog.call_name(article, stage, attempt, self.number)
        work = args.root / "work" / self.name / "cache"
        copy_cache(args.eval_dir, self.video, work)
        for directory in (self.log_dir, args.root / "out", args.root / "artifacts" / article):
            directory.mkdir(parents=True, exist_ok=True)
        self.env = child_env(work)
        if attempt != "writeout":
            self.env.update(secrets)
            self.env["YT2COLUMN_LLM"] = "claude/%s+high" % MODEL
        self.argv = [str(args.cli)] + flags_for(args.root, calls, article, stage, self.name, attempt == "writeout") + [url_of(self.video)]
        self.exit_code = None

    def run(self):
        # The log is created first, so an earlier record of the same name is never overwritten.
        with open(self.log_dir / (self.name + ".log"), "xb") as log:
            write_json(self.log_dir / (self.name + ".start.json"),
                       {"article": self.article, "video": self.video, "stage": self.stage, "attempt": self.attempt,
                        "number": self.number, "started_at": now(), "argv": self.argv})
            began = time.monotonic()
            code = subprocess.run(self.argv, env=self.env, stdin=subprocess.DEVNULL, stdout=log, stderr=log).returncode
            seconds = round(time.monotonic() - began, 3)
        write_json(self.log_dir / (self.name + ".end.json"), {"exit_code": code, "seconds": seconds})
        self.exit_code = code
        print("%s: exit %d, %.3f seconds" % (self.name, code, seconds))


def refuse_live_child(cli):
    listing = subprocess.run(["/bin/ps", "-axww", "-o", "pid=,command="], capture_output=True, text=True, check=True).stdout
    for line in listing.splitlines():
        pid, _, command = line.strip().partition(" ")
        if str(cli) in command and int(pid) != os.getpid() and "run_stage.py" not in command:
            raise Refused("a CLI started earlier is still running (process %s)" % pid)


def paid_launches(args, approval, calls, wanted):
    """Every check before a paid launch, then the calls of one batch in parallel."""
    refuse_live_child(args.cli)
    digest = sha256(args.cli)
    if digest != approval["cli_sha256"]:
        raise Refused("the CLI is not the approved binary")
    try:
        checked = json.loads((args.root / "cache-check.json").read_text(encoding="utf-8"))
        if checked["cli_sha256"] != digest or checked["cache"] != cache_hashes(args.eval_dir):
            raise ValueError("it was made with another CLI or cache")
    except (OSError, ValueError, KeyError) as exc:
        raise Refused("no valid cache check: %s" % exc)
    secrets = secrets_of(approval)
    spent = total_cost(calls, approval)
    projected = sum(PROJECTED[(tier_of(a.rsplit("-", 1)[0]), s)] for a, s in wanted)
    if spent + projected > approval["limit_usd"]:
        raise Refused("spent %s USD plus projected %s USD is over the limit %s USD" % (spent, projected, approval["limit_usd"]))
    launches = []
    for article, stage in wanted:
        attempt = 1 + sum(1 for c in calls if c.article == article and c.stage == stage and c.attempt != "writeout")
        launches.append(Launch(args, calls, article, stage, attempt, secrets))
    threads = [threading.Thread(target=launch.run) for launch in launches]
    for thread in threads:
        thread.start()
    for thread in threads:
        thread.join()
    after = read_approval(args.root)
    try:
        spent = total_cost(evallog.read_calls(args.root / "log"), after)
    except Refused as exc:
        print("STOP, approve again: %s" % exc)
        return 3
    print("spent so far: %s USD (limit %s USD)" % (spent, after["limit_usd"]))
    if spent > after["limit_usd"]:
        print("STOP, approve again: the total is over the limit")
        return 3
    return 0 if all(launch.exit_code == 0 for launch in launches) else 1


# --- operations ---

def cache_check(args):
    result = args.root / "cache-check.json"
    if result.exists():
        result.unlink()
    args.root.mkdir(parents=True, exist_ok=True)
    work = args.root / "cache-check"
    if work.exists():
        shutil.rmtree(work)
    before = cache_hashes(args.eval_dir)
    failed = []
    for video in TIER1 + TIER3:
        source = args.eval_dir / ("0018/work/B3/%s-1" % video if video in TIER1 else "0170/artifacts/%s-1" % video)
        shutil.copytree(source, work / video / "artifacts")
        copy_cache(args.eval_dir, video, work / video / "cache")
        argv = [str(args.cli), "--keep-cache", "--artifacts", str(work / video / "artifacts"), "--after", "review",
                "--out", str(work / video / "article.md"), url_of(video)]
        done = subprocess.run(argv, env=child_env(work / video / "cache"), stdin=subprocess.DEVNULL, capture_output=True)
        print("%s: exit %d" % (video, done.returncode))
        if done.returncode != 0:
            sys.stdout.write(done.stderr.decode("utf-8", "replace"))
            failed.append(video)
    if failed:
        raise Refused("the cache check failed for %s" % ", ".join(failed))
    write_json(result, {"cli_sha256": sha256(args.cli), "cache": before, "at": now()})
    return 0


def run_batch(args):
    approval = read_approval(args.root)
    calls = evallog.read_calls(args.root / "log")
    wanted = plan_batch(args.root, calls, args.batch, set(args.skip))
    if not wanted:
        print("nothing to launch")
        return 0
    return paid_launches(args, approval, calls, wanted)


def retry(args):
    approval = read_approval(args.root)
    calls = evallog.read_calls(args.root / "log")
    if state(args.root, calls, args.article, args.stage) != "failed":
        raise Refused("the %s of %s has not failed" % (args.stage, args.article))
    if exhausted(args.root, calls, args.article):
        raise Refused("%s has no retry left" % args.article)
    return paid_launches(args, approval, calls, [(args.article, args.stage)])


def writeout(args):
    calls = evallog.read_calls(args.root / "log")
    if state(args.root, calls, args.article, args.stage) != "unwritten":
        raise Refused("the %s of %s does not need writing out" % (args.stage, args.article))
    launch = Launch(args, calls, args.article, args.stage, "writeout", {})
    launch.run()
    return 0 if launch.exit_code == 0 else 1


def main():
    parser = argparse.ArgumentParser(allow_abbrev=False)
    parser.add_argument("--eval-dir", type=Path, default=Path.home() / "yt2column-eval")
    parser.add_argument("--root", type=Path)
    commands = parser.add_subparsers(dest="command", required=True)
    for name, function in (("cache-check", cache_check), ("run", run_batch), ("retry", retry), ("writeout", writeout)):
        command = commands.add_parser(name)
        command.set_defaults(function=function)
        command.add_argument("--cli", type=Path, required=True)
        if name == "run":
            command.add_argument("batch", choices=evallog.STAGES + ("tier3",))
            command.add_argument("--skip", nargs="+", default=[], choices=articles(1) + articles(3))
        elif name != "cache-check":
            command.add_argument("article", choices=articles(1) + articles(3))
            command.add_argument("stage", choices=evallog.STAGES)
    args = parser.parse_args()
    args.cli = args.cli.resolve()
    args.eval_dir = args.eval_dir.resolve()
    args.root = (args.root or args.eval_dir / "0175").resolve()
    try:
        return args.function(args)
    except (Refused, evallog.LogError, OSError) as exc:
        print("REFUSED: %s" % exc)
        return 1


if __name__ == "__main__":
    sys.exit(main())
