"""Turns the run records, the logs, and check_article.py's output into the tables of the evaluation record.

  summarize.py [--extra-logs DIR] tables
  summarize.py [--extra-logs DIR] check-record RECORD.md   (the tables are in the record verbatim)
  summarize.py reproduce LOG_DIR                           (the values of an earlier run's logs)

The candidate's earlier logs in EVAL_DIR/0170/opus56/log, and those of any
--extra-logs directory, count for the output and speed values only, not for
costs and averages.
"""

import argparse
import json
import math
import re
import subprocess
import sys
from decimal import Decimal
from pathlib import Path

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).resolve().parent))
import evallog  # noqa: E402
import run_stage  # noqa: E402

CHECK_ARTICLE = Path(__file__).resolve().parents[2] / "0008_column_prompt" / "check_article.py"
# Tier by the transcript's characters: (lowest, body floor, body limit, sections).
TIERS = ((20001, 5000, 8000, (5, 8)), (14001, 3700, 6000, (4, 6)), (0, 2500, 4000, (3, 5)))
LONG_VIDEO_SECONDS = 15 * 60
MAX_OUTPUT = 20000  # condition (a): half of the output limit
MIN_SPEED = run_stage.OUTPUT_LIMIT / 450  # condition (b): tokens per second
ITEMS = ("長さ", "節の数", "タイトルの字数", "動画タイトルとの一致", "リード文", "見出しの水準", "絵文字", "URL")
# check_article.py's reasons. None: the reason is replaced by the value compared here.
REASONS = (
    (r"title is \d+ chars \(AC-06\)", "タイトルの字数"),
    (r"title equals the video title \(AC-07\)", "動画タイトルとの一致"),
    (r"no lead before the first heading \(AC-06\)", "リード文"),
    (r"a heading other than level 2 in the body \(AC-06\)", "見出しの水準"),
    (r"emoji \(AC-05\)", "絵文字"),
    (r"URL \(AC-13\)", "URL"),
    (r"\d+ level-2 sections \(AC-06\)", None),
    (r"body is \d+ chars, (?:outside \d+-\d+|over \d+) \(AC-1[01]\)", None),
)
KINDS = (
    (r'stop_reason is \"refusal\"', "応答の拒否"),
    ("generation truncated by the output token limit", "打ち切り"),
    ("empty generation", "空の応答"),
    ("timed out", "期限切れ"),
    ("unexpected HTTP status", "API のエラー"),
)
STAGE_NAMES = {"generation": "生成", "shorten": "字数の調整", "review": "検証・推敲"}


class Stop(Exception):
    pass


def table(header, rows):
    lines = ["| " + " | ".join(header) + " |", "|" + "---|" * len(header)]
    lines += ["| " + " | ".join(str(c) for c in row) + " |" for row in rows]
    return "\n".join(lines)


def video_of(eval_dir, video):
    """(transcript characters without white space, duration in seconds) from the cache."""
    cache = eval_dir / "cache"
    slot = (cache / (video + ".current")).read_text(encoding="utf-8").strip()
    directory = cache / ("%s.%s" % (video, slot))
    info = json.loads((directory / (video + ".info.json")).read_text(encoding="utf-8"))
    events = json.loads((directory / (video + ".ja.json3")).read_text(encoding="utf-8"))["events"]
    text = "".join(seg.get("utf8", "") for event in events for seg in event.get("segs", []))
    return sum(1 for c in text if not c.isspace()), info["duration"]


def check_article(eval_dir, video, path):
    """(body characters, {item: passed}) of one article, judged item by item."""
    done = subprocess.run([sys.executable, "-I", str(CHECK_ARTICLE), str(eval_dir / "cache"), video, str(path)],
                          capture_output=True, text=True)
    if done.returncode != 0:
        raise Stop("check_article.py failed for %s: %s" % (path, done.stderr.strip()))
    cells = [c.strip() for c in re.split(r"(?<!\\)\|", done.stdout.strip().split("\n")[-1])[1:-1]]
    if len(cells) != 7 or not cells[4].isdigit() or not cells[5].isdigit():
        raise Stop("check_article.py cannot read %s" % path)
    sections, length = int(cells[4]), int(cells[5])
    characters, duration = video_of(eval_dir, video)
    floor, limit, allowed = next((f, m, s) for low, f, m, s in TIERS if characters >= low)
    floor = min(floor, math.ceil(characters * 3 / 10)) if duration >= LONG_VIDEO_SECONDS else 0
    verdicts = dict.fromkeys(ITEMS, True)
    verdicts["長さ"] = floor <= length <= limit
    verdicts["節の数"] = allowed[0] <= sections <= allowed[1]
    for reason in [] if cells[6] == "pass" else cells[6].split("; "):
        for pattern, item in REASONS:
            if re.fullmatch(pattern, reason):
                if item:
                    verdicts[item] = False
                break
        else:
            raise Stop("check_article.py gave an unknown reason for %s: %s" % (path, reason))
    return length, verdicts


class Stage:
    """What one stage of one article produced: the paid call, and the log that shows the article."""

    def __init__(self, call, written):
        self.call, self.written = call, written
        log = evallog.read_log(call.log_path)
        tokens = log.tokens.get((call.stage, "run"))
        self.input = None if tokens is None else sum(tokens[:3])
        self.output = None if tokens is None else tokens[3]
        self.cost = log.costs.get((call.stage, "run"))
        self.model = log.models.get((call.stage, "run"))
        self.over_limit = evallog.read_log(written.log_path).over_limit


def obtained(root, calls, article, stage):
    """The Stage that produced the article's stage, or None."""
    mine = [c for c in calls if c.article == article and c.stage == stage]
    written = next((c for c in mine if c.exit_code == 0), None)
    if written is None:
        return None
    if written.attempt != "writeout":
        return Stage(written, written)
    saved = run_stage.saved_call(root, calls, article, stage)
    if saved is None:
        raise Stop("no paid call saved the %s of %s" % (stage, article))
    return Stage(saved, written)


def collect(root, calls):
    """{article: {stage: Stage}} and the articles not obtained. Stops on an unfinished article."""
    articles, missing = {}, []
    for article in run_stage.articles(1) + run_stage.articles(3):
        stages = articles[article] = {}
        for name in evallog.STAGES:
            if name == "shorten" and stages["generation"].over_limit is None:
                continue
            stage = obtained(root, calls, article, name)
            if stage is None:
                if not run_stage.exhausted(root, calls, article):
                    raise Stop("%s has no %s and has a retry left" % (article, name))
                missing.append(article)
                break
            stages[name] = stage
    return articles, missing


def shown(value, unknown="不明"):
    return unknown if value is None else "{:,}".format(value)


def speed_rows(samples, unmeasured=()):
    """samples: (label, output tokens or None for a truncated call, seconds).

    unmeasured: successful calls whose output tokens the log does not give.
    """
    truncated = [s for s in samples if s[1] is None]
    measured = [s for s in samples if s[1] is not None]
    if not measured:
        raise Stop("no successful call to measure")
    largest = max(measured, key=lambda s: s[1])
    slowest = min(measured, key=lambda s: s[1] / s[2])
    speed = slowest[1] / slowest[2]
    undecided = "判定できない" if unmeasured else "満たす"
    rows = [
        ["最大の出力（トークン）", "40,000 以上" if truncated else shown(largest[1]), (truncated or [largest])[0][0]],
        ["最も遅い速さ（トークン/秒）", "%.1f" % speed, slowest[0]],
        ["条件 (a)（最大の出力が 20,000 以下）", "満たさない" if truncated or largest[1] > MAX_OUTPUT else undecided, ""],
        ["条件 (b)（最も遅い速さが約 88.9 以上）", undecided if speed >= MIN_SPEED else "満たさない", ""],
    ]
    if unmeasured:
        rows.append(["出力のトークン数が不明の呼び出し", len(unmeasured), "、".join(unmeasured)])
    return rows


def legacy_samples(directory):
    """(label, Log) of every "<video>-<run>-<stage>.log" of an earlier run."""
    logs = []
    for path in sorted(Path(directory).glob("*.log")):
        match = re.fullmatch(r"(.+-\d+)-(generation|shorten|review)\.log", path.name)
        log = evallog.read_log(path)
        if not match or log.legacy_end is None or log.legacy_end[0] != 0:
            raise Stop("%s is not the log of a successful stage" % path)
        logs.append((match[1], match[2], log))
    if not logs:
        raise Stop("no log in %s" % directory)
    return sorted(logs, key=lambda x: (x[0], evallog.STAGES.index(x[1])))


def reproduce(directory):
    rows, totals, samples = [], {}, []
    for article, stage, log in legacy_samples(directory):
        tokens = log.tokens[(stage, "run")]
        cost = log.costs[(stage, "run")]
        seconds = log.legacy_end[1]
        rows.append([article, STAGE_NAMES[stage], shown(sum(tokens[:3])), shown(tokens[3]), seconds, shown(cost)])
        totals.setdefault(article, []).append(cost)
        samples.append(("%s %s" % (article, STAGE_NAMES[stage]), tokens[3], seconds))
    total_rows = [[a, "不明" if None in c else sum(c)] for a, c in sorted(totals.items())]
    return [table(["記事", "工程", "入力のトークン数", "出力のトークン数", "時間（秒）", "推定コスト（USD）"], rows),
            table(["記事", "推定コスト（USD）"], total_rows),
            table(["項目", "値", "呼び出し"], speed_rows(samples))]


def tables(args):
    """(the tables, the total cost, the approved limit)."""
    approval = run_stage.read_approval(args.root)
    decided = approval.get("decided_costs", {})
    calls = evallog.read_calls(args.root / "log")
    articles, missing = collect(args.root, calls)

    runs, stage_rows, article_rows, check_rows, samples, unmeasured = [], [], [], [], [], []
    averages = []
    for article, stages in articles.items():
        video = article.rsplit("-", 1)[0]
        lengths = {}
        for name, stage in stages.items():
            label = "%s %s" % (article, STAGE_NAMES[name])
            runs.append([article, STAGE_NAMES[name], stage.call.started_at, stage.model, "high", video])
            stage_rows.append([article, STAGE_NAMES[name], shown(stage.input), shown(stage.output),
                               "%.1f" % stage.call.seconds, shown(stage.cost)])
            if stage.output is None:
                unmeasured.append(label)
            else:
                samples.append((label, stage.output, stage.call.seconds))
        if article in missing:
            article_rows.append([article, "得られなかった", "", "", "", "", ""])
            continue
        final = stages["review"]
        for moment, stage in (("生成の直後", stages["generation"]), ("最終", final)):
            path = args.root / "out" / (stage.written.name + ".md")
            length, verdicts = check_article(args.eval_dir, video, path)
            lengths[moment] = length
            cells = ["合格" if verdicts[i] else "不合格" for i in ITEMS]
            # Under 15 minutes the length also fails when the scorer gives redundancy 1.
            if verdicts["長さ"] and video_of(args.eval_dir, video)[1] < LONG_VIDEO_SECONDS:
                cells[ITEMS.index("長さ")] = "合格（冗長さ 1 なら不合格）"
            check_rows.append([article, moment] + cells)
        costs = [s.cost for s in stages.values()]
        cost = None if None in costs else sum(costs)
        seconds = sum(s.call.seconds for s in stages.values())
        article_rows.append([article, shown(lengths["生成の直後"]), shown(lengths["最終"]),
                             "あり" if "shorten" in stages else "なし",
                             "あり" if final.over_limit else "なし", "%.1f" % seconds, shown(cost)])
        if run_stage.tier_of(video) == 1:
            averages.append((cost, seconds))

    failed, unknown, expired = [], [], []
    for call in calls:
        if call.attempt == "writeout":
            continue
        cost, how = (decided[call.name], "decided") if call.name in decided else run_stage.call_cost(call, calls)
        word = {"decided": "人が決めた額", "estimated": "見積もり", "rejected key": "401（0 USD と数える）"}.get(how)
        if word:
            unknown.append([call.name, word, cost])
        if call.exit_code == 0 or run_stage.config_error(call):
            continue
        stage = articles.get(call.article, {}).get(call.stage)
        if stage is not None and stage.call.name == call.name:
            continue  # the response was saved and written out later
        if call.interrupted:
            kind = "中断"
        elif call.name in decided:
            kind = "ログを読めない"
        else:
            failures = evallog.read_log(call.log_path).failures
            kind = next((word for mark, word in KINDS if any(mark in f for f in failures)), "その他")
            if kind == "期限切れ":
                expired.append("%s %s" % (call.article, STAGE_NAMES[call.stage]))
            if kind == "打ち切り":
                samples.append(("%s %s" % (call.article, STAGE_NAMES[call.stage]), None, call.seconds))
        failed.append([call.name, call.article, STAGE_NAMES[call.stage], kind, cost, word or ""])

    # The candidate's earlier articles always count for the output and speed values.
    for directory in [args.eval_dir / "0170" / "opus56" / "log"] + args.extra_logs:
        for article, stage, log in legacy_samples(directory):
            samples.append(("%s %s（既存）" % (article, STAGE_NAMES[stage]), log.tokens[(stage, "run")][3], log.legacy_end[1]))

    if not averages or any(c is None for c, _ in averages):
        mean_cost = "不明"
    else:
        mean_cost = "%.6f" % (sum(c for c, _ in averages) / len(averages))
    mean_seconds = "%.1f" % (sum(s for _, s in averages) / len(averages)) if averages else "不明"
    total = run_stage.total_cost(calls, approval)
    result = [
        table(["記事", "工程", "開始の日時（UTC）", "モデル", "effort", "動画 ID"], runs),
        table(["記事", "工程", "入力のトークン数", "出力のトークン数", "時間（秒）", "推定コスト（USD）"], stage_rows),
        table(["記事", "生成の直後の字数", "最終の字数", "字数の調整", "超過の警告（最終）", "時間の和（秒）", "推定コスト（USD）"], article_rows),
        table(["記事", "時点"] + list(ITEMS), check_rows),
        table(["呼び出し", "記事", "工程", "種類", "推定コスト（USD）", "額の出どころ"], failed),
        table(["区分 1 の平均", "値"], [["記事の件数", len(averages)], ["記事 1 件の推定コスト（USD）", mean_cost],
                                        ["記事 1 件の時間（秒）", mean_seconds]]),
        table(["項目", "値", "呼び出し"], speed_rows(samples, unmeasured)
              + ([["期限切れの呼び出し（条件 (b) の判定に含めない）", len(expired), "、".join(expired)]] if expired else [])),
        table(["費用が不明の呼び出し", "額の出どころ", "合計に含めた額（USD）"], unknown),
        table(["項目", "値"], [["推定コストの合計（USD）", total], ["費用が不明の呼び出しの数", len(unknown)],
                               ["承認された上限（USD）", approval["limit_usd"]]]),
    ]
    return result, total, approval["limit_usd"]


def main():
    parser = argparse.ArgumentParser(allow_abbrev=False)
    parser.add_argument("--eval-dir", type=Path, default=Path.home() / "yt2column-eval")
    parser.add_argument("--root", type=Path)
    parser.add_argument("--extra-logs", type=Path, action="append", default=[])
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("tables")
    commands.add_parser("check-record").add_argument("record", type=Path)
    commands.add_parser("reproduce").add_argument("log_dir", type=Path)
    args = parser.parse_args()
    args.eval_dir = args.eval_dir.resolve()
    args.root = (args.root or args.eval_dir / "0175").resolve()
    try:
        if args.command == "reproduce":
            print("\n\n".join(reproduce(args.log_dir)))
            return 0
        result, total, limit = tables(args)
        if total > limit:
            raise Stop("the total %s USD is over the approved limit %s USD" % (total, limit))
        if args.command == "tables":
            print("\n\n".join(result))
            return 0
        record = "\n" + args.record.read_text(encoding="utf-8") + "\n"
        absent = [t for t in result if "\n" + t + "\n\n" not in record + "\n"]
        for t in absent:
            print("not in the record:\n%s\n" % t)
        print("record_matches: %s" % ("FAIL" if absent else "PASS"))
        return 1 if absent else 0
    except (Stop, run_stage.Refused, evallog.LogError, OSError, ValueError, KeyError) as exc:
        print("STOP: %r" % exc)
        return 1


if __name__ == "__main__":
    sys.exit(main())
