### Harness model mapping

The concrete model, launch mechanism, and model-ID verification pattern for
each harness and role. This table is the single source of truth read by
the `high-review` and `review-records` subcommands of the decision tool
(`_lib/decide-tool.md`, from `origin/main`'s copy of this file), by the
`chief` tool's staff (from `origin/main`'s copy, to decide whether the agent
a `/runpr` was sent to can launch the merge gate's worker of both roles), by
the harness adapters, and by the guidance of `fixpr.md` Phase 1 (which matches the
session's model against the `high` and `standard` rows, and reads the
Antigravity `low` and `high` rows to show the recommended model). It sits in its
own section outside "PR marker conventions" and "Command routing", with
`Harness` as its first column header, so `ParseOldValues`, `ParseRouting`, and
`contextRow` do not scan it.

| Harness | Role | Launch | Model | Verification pattern |
|---|---|---|---|---|
| `Claude Code` | `high` | `agent` | `opus` | `claude-opus-*` |
| `Claude Code` | `standard` | `agent` | `sonnet` | `claude-sonnet-*` |
| `Claude Code` | `low` | `agent` | `haiku` | `claude-haiku-*` |
| `Claude Code` | `cross-check` | `agent` | `fable` | `claude-fable-*` |
| `Claude Code` | `cross-check-light` | `agent` | `opus` | `claude-opus-*` |
| `Antigravity` | `high` | `swarm` | `gemini-4-neon-high` | `gemini-4-neon-high` |
| `Antigravity` | `standard` | `swarm` | `gemini-4-neon-medium` | `gemini-4-neon-medium` |
| `Antigravity` | `low` | `swarm` | `gemini-4-hydrogen-medium` | `gemini-4-hydrogen-medium` |
| `Antigravity` | `cross-check` | `none` | `fable` | `-` |
| `Antigravity` | `cross-check-light` | `swarm` | `claude-opus-5-5-high` | `claude-opus-5-5-high` |
| `OpenCode` | `low` | `none` | `DeepSeek V4.1 Flash OpenCode Go` | `-` |
