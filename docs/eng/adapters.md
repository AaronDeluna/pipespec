# Agent adapters

An adapter knows how to start one CLI in headless mode: how to pass the prompt, attach the agent folder and the bus, and read the answer and token usage. The runner itself does not depend on any CLI.

| runtime | CLI | Status |
|---|---|---|
| `claude` | Claude Code | works |
| `codex` | OpenAI Codex CLI | works, config isolation is partial |
| `qwen` | Qwen Code | works, checked with a fake binary |
| `gigacode` | GigaCode (a Qwen Code fork) | same adapter as `qwen` |
| `api` | none: an OpenAI-compatible API, the loop runs in PipeSpec | works, checked with a fake server |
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

Runs `codex exec --json --cd <project> -`, prompt on stdin.

Codex has no flag for a system prompt, so `AGENT.md` goes in front of the prompt. The bus is attached with `-c mcp_servers.pipespec...`.

**Agent settings.** Codex keeps auth in `CODEX_HOME`, so the agent starts from your `~/.codex/config.toml`. Put agent-specific keys into `agents/<name>/config.toml`, each top-level line is passed as `-c key=value`:

```toml
model = "gpt-6-luna"
model_reasoning_effort = "low"
```

Tables (`[section]`) are not supported there, but dotted keys work.

**What the agent may do.** PipeSpec passes no sandbox flag: you choose it with `sandbox_mode` in the agent's `config.toml`. The template writes `workspace-write`. Without the line Codex takes the mode from your `~/.codex/config.toml`, read-only if none is set, and `pipespec flow validate` warns about it.

```toml
sandbox_mode = "workspace-write"      # write only inside the project, no network, no Docker
# sandbox_mode = "danger-full-access" # like your own terminal: network, Docker, ~/.m2
```

In between: keep `workspace-write` and open only what the build needs, for example Maven's `~/.m2` and the network:

```toml
sandbox_workspace_write.writable_roots = ["/Users/you/.m2"]
sandbox_workspace_write.network_access = true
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

## api

The agent talks straight to an **OpenAI-compatible API** (`POST <base_url>/chat/completions`), with no agent CLI at all. PipeSpec runs the agent loop itself: it sends the prompt, executes the tools the model calls and sends the results back, until the model answers without a tool call. Good for corporate models behind an internal API, where installing Node and agent CLIs is not an option.

Where the endpoint is, in `pipespec.yaml` (written by `init --runtime api`):

```yaml
api:
  base_url: https://llm.corp/v1
  api_key_env: CORP_LLM_KEY   # the variable with the key; the key itself is never stored
  model: corp-pro             # for the judge and agents without a model
```

Each agent has `agents/<name>/api.json`:

```json
{
  "model": "corp-pro",
  "tools": ["read", "write"],
  "max_turns": 40
}
```

| Key | Meaning |
|---|---|
| `model` | the model; empty: `api.model` |
| `tools` | what the agent may do: `read` (read_file, list_files, search), `write` (write_file, edit_file), `shell` (run_command in the project root). Empty: text only |
| `base_url`, `api_key_env` | another endpoint for this agent; empty: the `api` block |
| `max_turns` | how many model calls before giving up, default 40 |
| `temperature` | optional |

- File tools work only inside the project: a path outside it, symlinks included, is refused.
- `shell` runs any command, like the CLIs in yolo mode. Give it only to agents that must build and test.
- The final answer is saved as `handoff.md` if the agent did not write it. So even an API without tool calling (`"tools": []`) works as a step or as a judge.
- Without `api.json` an agent can only read. The judge uses the `api` block.
- 429 and 5xx are retried three times. No bus: an api agent cannot `ask` earlier stages.
- Env fallbacks: `PIPESPEC_API_BASE_URL`, `PIPESPEC_API_MODEL`, `PIPESPEC_API_KEY`.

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
