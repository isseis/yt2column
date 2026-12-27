"""Starts the scorer on one material and saves its answer only when the start is verified.

  score.py MATERIAL RESULT

RESULT and RESULT.stream.jsonl (Claude Code's raw output) must not exist.
"""

import argparse
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

MODEL = "claude-fable-5-2"
FLAGS = ["-p", "--model", MODEL, "--effort", "high", "--tools", "", "--strict-mcp-config", "--safe-mode",
         "--restricted", "--disable-slash-commands", "--no-session-persistence", "--output-format", "stream-json",
         "--verbose"]
ENV_NAMES = ("HOME", "PATH", "USER", "LOGNAME")


def problems(events):
    """Why the run cannot be used, or an empty list."""
    found = []
    starts = [e for e in events if e.get("type") == "system" and e.get("subtype") == "init"]
    results = [e for e in events if e.get("type") == "result"]
    messages = [e["message"] for e in events if e.get("type") == "assistant"]
    if len(starts) != 1:
        return ["no single start record"]
    start = starts[0]
    if start.get("tools") != []:
        found.append("tools are available")
    if start.get("mcp_servers") != []:
        found.append("MCP servers are configured")
    if start.get("apiKeySource") != "none":
        found.append("an API key is in use")
    models = [start.get("model")] + [m.get("model") for m in messages]
    if not messages or any(m != MODEL for m in models):
        found.append("another model: %s" % sorted({str(m) for m in models}))
    if any(block.get("type") == "tool_use" for m in messages for block in m.get("content", [])):
        found.append("a tool was used")
    if (len(results) != 1 or results[0].get("subtype") != "success" or results[0].get("is_error") is not False
            or not isinstance(results[0].get("result"), str) or not results[0]["result"].strip()
            or results[0].get("stop_reason") not in (None, "end_turn")
            # A cut answer that Claude Code resumes by itself ends as a success holding only the last part.
            or results[0].get("num_turns") != 1
            or any(m.get("stop_reason") not in (None, "end_turn") for m in messages)):
        found.append("no complete result")
    return found


def main():
    parser = argparse.ArgumentParser(allow_abbrev=False)
    parser.add_argument("--claude", default="claude")
    parser.add_argument("material", type=Path)
    parser.add_argument("result", type=Path)
    args = parser.parse_args()
    stream = Path(str(args.result) + ".stream.jsonl")
    if args.result.exists() or stream.exists():
        print("STOP: the result already exists")
        return 1
    env = {name: os.environ[name] for name in ENV_NAMES if name in os.environ}
    with tempfile.TemporaryDirectory(prefix="scorer-") as empty, open(args.material, "rb") as material, open(stream, "xb") as out:
        code = subprocess.run([args.claude] + FLAGS, stdin=material, stdout=out, cwd=empty, env=env).returncode
    try:
        events = [json.loads(line) for line in stream.read_text(encoding="utf-8").split("\n") if line]
        found = problems(events)
    except (ValueError, KeyError, AttributeError, TypeError) as exc:
        events, found = [], ["the output cannot be read: %r" % exc]
    if code != 0:
        found.append("exit code %d" % code)
    if found:
        print("STOP, the result is not saved: %s" % "; ".join(found))
        return 1
    args.result.write_text(next(e["result"] for e in events if e.get("type") == "result") + "\n", encoding="utf-8")
    print("saved %s" % args.result)
    return 0


if __name__ == "__main__":
    sys.exit(main())
