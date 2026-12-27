"""Builds one blinded scoring material per video, and the file that maps its names back.

  make_materials.py --out DIR VIDEO [ARTICLE ...]
  make_materials.py --out DIR --questions VIDEO [ARTICLE ...]

Without ARTICLE, the final articles of the video in the run records are used.
"""

import argparse
import json
import random
import re
import sys
from pathlib import Path

sys.dont_write_bytecode = True
HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(HERE.parents[1] / "0008_column_prompt"))
import check_article  # noqa: E402
import evallog  # noqa: E402
import run_stage  # noqa: E402
import summarize  # noqa: E402

NAMES = "ABCDEFGH"
MODEL_WORDS = re.compile(r"claude|opus|sonnet|haiku|fable|deepseek|gpt-", re.IGNORECASE)


class Stop(Exception):
    pass


def rubric(video):
    tier = run_stage.tier_of(video)
    text = (HERE / ("rubric_tier%d.md" % tier)).read_text(encoding="utf-8")
    preamble, *videos = re.split(r"(?m)^(?=## 動画 )", text)
    mine = [s for s in videos if s.split("\n", 1)[0] == "## 動画 " + video]
    if len(mine) != 1:
        raise Stop("no rubric section for %s" % video)
    common = (HERE / "rubric_common.md").read_text(encoding="utf-8")
    return "\n".join((common, preamble, mine[0]))


def video_material(eval_dir, video):
    cache = eval_dir / "cache"
    slot = (cache / (video + ".current")).read_text(encoding="utf-8").strip()
    directory = cache / ("%s.%s" % (video, slot))
    info = json.loads((directory / (video + ".info.json")).read_text(encoding="utf-8"))
    events = json.loads((directory / (video + ".ja.json3")).read_text(encoding="utf-8"))["events"]
    lines, expected = [], []
    for event in events:
        text = "".join(seg.get("utf8", "") for seg in event.get("segs", []))
        expected.append(text)
        if text.strip():
            seconds = event["tStartMs"] // 1000
            lines.append((("%02d:%02d" % (seconds // 60, seconds % 60)), " ".join(text.split())))
    if "".join("".join(expected).split()) != "".join("".join(t for _, t in lines).split()) or not lines:
        raise Stop("the transcript of %s is not complete in the material" % video)
    return "\n".join((
        "## Video title", info["title"], "", "## Channel name", info.get("channel", ""), "",
        "## Description", info.get("description", ""), "", "## Timed transcript",
        "\n".join("[%s] %s" % line for line in lines)))


def article_text(path, video):
    """The article's title and body, without the front matter, channel line, and source block."""
    text = Path(path).read_text(encoding="utf-8")
    header, source = check_article.HEADER_RE.match(text), check_article.SOURCE_RE.search(text)
    if header is None or source is None:
        raise Stop("%s is not an --out article" % path)
    if video not in source[0]:
        raise Stop("%s is an article of another video" % path)
    return "# %s\n\n%s" % (header["title"], text[header.end():source.start()].strip())


def final_articles(args):
    calls = evallog.read_calls(args.root / "log")
    articles, _ = summarize.collect(args.root, calls)
    return [args.root / "out" / (stages["review"].written.name + ".md")
            for article, stages in articles.items()
            if article.rsplit("-", 1)[0] == args.video and "review" in stages]


def main():
    parser = argparse.ArgumentParser(allow_abbrev=False)
    parser.add_argument("--eval-dir", type=Path, default=Path.home() / "yt2column-eval")
    parser.add_argument("--root", type=Path)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--questions", action="store_true")
    parser.add_argument("video", choices=run_stage.TIER1 + run_stage.TIER3)
    parser.add_argument("article", nargs="*", type=Path)
    args = parser.parse_args()
    args.root = args.root or args.eval_dir / "0175"
    try:
        paths = args.article or final_articles(args)
        if not paths or len(paths) > len(NAMES):
            raise Stop("no article, or too many")
        paths = list(paths)
        random.SystemRandom().shuffle(paths)
        prompt = "question_count_prompt.md" if args.questions else "scoring_prompt.md"
        parts = [(HERE / prompt).read_text(encoding="utf-8"), rubric(args.video), video_material(args.eval_dir, args.video)]
        mapping = {}
        for letter, path in zip(NAMES, paths):
            name = "Article " + letter
            mapping[name] = str(Path(path).resolve())
            parts.append("# %s\n\n%s" % (name, article_text(path, args.video)))
        material = "\n\n".join(parts) + "\n"
        found = MODEL_WORDS.search(material) or re.search(re.escape(args.video) + r"-\d", material)
        if found:
            raise Stop("the material names a model or a run: %r" % found[0])
        args.out.mkdir(parents=True, exist_ok=True)
        stem = "%s-%s" % ("questions" if args.questions else "scoring", args.video)
        with open(args.out / (stem + ".md"), "x", encoding="utf-8") as f:
            f.write(material)
        with open(args.out / (stem + ".mapping.json"), "x", encoding="utf-8") as f:
            json.dump(mapping, f, ensure_ascii=False, indent=1)
        print("wrote %s" % (args.out / (stem + ".md")))
        return 0
    except (Stop, summarize.Stop, evallog.LogError, OSError, ValueError, KeyError) as exc:
        print("STOP: %s" % exc)
        return 1


if __name__ == "__main__":
    sys.exit(main())
