# Agent adapters

An adapter knows how to start one CLI in headless mode: how to pass the prompt, attach the agent folder and the bus, and read the answer and token usage. The runner itself does not depend on any CLI.

| runtime | CLI | Status |
|---|---|---|
| `claude` | Claude Code | works |
| `codex` | OpenAI Codex CLI | works, config isolation is partial |
| `qwen` | Qwen Code | works, checked with a fake binary |
| `gigacode` | GigaCode (a Qwen Code fork) | same adapter as `qwen` |
| `script` | an executable in the agent folder | works |

The binary is looked up in `PIPESPEC_<RUNTIME>_BIN` (for example `PIPESPEC_GIGACODE_BIN`), then in `PATH`, then in `~/.local/bin`.

## claude

Runs `claude -p --output-format stream-json --verbose --strict-mcp-config`, prompt on stdin.

From the agent folder it takes:

| File | Flag |
|---|---|
| `AGENT.md` | `--append-system-prompt-file` |
| `settings.json` | `--settings`: model, permissions, hooks |
| `mcp.json` | `--mcp-config`: the agent's own MCP servers |

MCP is strict: the agent sees only its own `mcp.json` and the bus.

In headless mode the agent cannot ask for permission itself. When `pipespec run` has a terminal, actions that `settings.json` does not allow are forwarded to you (see [agent permissions](how-it-works.md#agent-permissions)). Allow frequent safe actions up front:

```json
{
  "model": "sonnet",
  "permissions": {
    "allow": ["Read", "Edit", "Write", "Glob", "Grep", "Bash(./gradlew:*)"],
    "defaultMode": "acceptEdits"
  }
}
```

**Isolation limit.** Claude Code still picks up the user's settings, skills and hooks from `~/.claude`. Full isolation through `CLAUDE_CONFIG_DIR` may break subscription auth, so it is not enabled yet. This is an open question, see [decisions.md](decisions.md).

## codex

Runs `codex exec --json --sandbox workspace-write --cd <project> -`, prompt on stdin.

Codex has no flag for a system prompt, so `AGENT.md` goes in front of the prompt. The bus is attached with `-c mcp_servers.pipespec...`.

**Agent settings.** Codex keeps auth in `CODEX_HOME`, so the agent starts from your `~/.codex/config.toml`. Put agent-specific keys into `agents/<name>/config.toml`, each top-level line is passed as `-c key=value`:

```toml
model = "gpt-6-luna"
model_reasoning_effort = "low"
```

Tables (`[section]`) are not supported there, but dotted keys work. For example, Maven needs to write to `~/.m2`, which the `workspace-write` sandbox blocks:

```toml
sandbox_workspace_write.writable_roots = ["/Users/you/.m2"]
```

## qwen and gigacode

GigaCode is a fork of Qwen Code: same flags, same events. One adapter serves both, only the binary differs.

Runs `<bin> --output-format stream-json --approval-mode yolo <prompt>`.

- `AGENT.md` → `--append-system-prompt`.
- `settings.json` in the agent folder → the model, in Qwen's own format: `{"model": {"name": "..."}}`, passed as `-m`.
- `mcp.json` → the agent's own MCP servers. Only they and the bus are allowed (`--allowed-mcp-server-names`).

**Approval mode is yolo.** In headless mode nobody can approve a tool call, so every action runs. What counts as done is decided by the gates.

**Isolation limit.** These CLIs have no flag for the config folder, so the rest (auth, providers, hooks) comes from `~/.qwen/settings.json` or `~/.gigacode/settings.json`. `init` and `settings` read model names from there, never keys.

**When the API keeps failing** (no credits, rate limit), Qwen Code retries without end. Give the step a `timeout:`, otherwise it waits forever.

## script

Runs `agents/<name>/run` (`run.cmd` on Windows). The prompt comes on stdin, the `PIPESPEC_*` variables in the environment. The script must write `$PIPESPEC_HANDOFF`. Its stdout is the answer.

What it is for:

- deterministic steps without an LLM: a generator, a formatter, a template migration;
- walking the whole flow without spending tokens (`pipespec init --runtime script`).

A judge cannot run on `script`: a judge has no folder with a script.

## Adding an adapter

1. Implement `adapter.Adapter` in `internal/adapter/<name>.go`: one method, `Run(ctx, Request) (Result, error)`.
2. Start the process with `execute`: it writes the log and handles timeouts correctly.
3. Register it in `init()` in `adapter.go`.
4. Add a test for parsing the CLI output, like in `adapter_test.go`.
