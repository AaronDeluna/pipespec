---
name: pipespec
description: Reference for PipeSpec, the CLI that runs a task through a pipeline of isolated AI agents with gates. Use when the user asks about the pipespec/ folder, pipespec.yaml, PipeSpec tasks, flows, gates or agents, or wants to run, approve or debug a PipeSpec task.
---
# PipeSpec

PipeSpec runs a task through a **flow** that a human designed: a chain of isolated AI agents, each of them one **step** with a **gate** at the end. The flow lives in `pipespec/pipespec.yaml`; everything that happens to a task is written to its folder.

If the environment variable `PIPESPEC_TASK_ID` is set, you are an agent inside a PipeSpec step. Do your stage as its prompt says and do not run `pipespec run`, `change`, `approve` or `reject`.

## Layout

```
pipespec/
  pipespec.yaml            the only config: runtime, agents, flow
  agents/<name>/           one folder per agent
    AGENT.md               role and instructions
    settings.json          native config of its CLI (Claude Code); config.toml for Codex,
                           settings.json for Qwen/GigaCode, api.json for the api runtime
  checklists/              checklists of judge gates
  tasks/<task-id>/
    status.yaml            current step, attempt, state
    01-<agent>/            one folder per step: handoff.md, prompt.md, agent.log, gate.log, failure.md
    messages/              messages between agents (the bus)
    trace.jsonl            every transition, gate result and token count
  tasks/archive/<yyyy-mm>/ closed tasks
```

## Config

```yaml
runtime: claude                 # claude, codex, qwen, gigacode, api, script
agents:
  analyst:
    description: Breaks the task down and writes the plan
  reviewer:
    description: Checks the diff
    runtime: codex              # its own CLI
flows:
  pipeline:                     # or orchestrated: { orchestrator, delegates, limits }
    - analyst:
        gate: human             # wait for pipespec approve
    - developer:
        gate: ./gradlew test    # shell command, passes on exit 0
        retry: 3
        timeout: 30m
    - reviewer:
        gate: { judge: checklists/review.md }
        on_fail: developer      # after the retries, back to this step
```

Without `on_fail`, a step that runs out of retries escalates to a human. Every agent folder must be listed under `agents:` and the other way round; `pipespec flow validate` checks it.

## How a step runs

1. The runner starts the agent's CLI headless, with its own instructions and settings, in the project root.
2. The prompt holds the task description and the previous step's `handoff.md`.
3. The agent must write its own `handoff.md` (path in `PIPESPEC_HANDOFF`): what it did, what matters for the next step, what is open. Without it the step fails.
4. The gate decides: pass → next step; fail → retry, `on_fail`, or escalation.

## Commands

| Command | What it does |
|---|---|
| `pipespec status [id]` | where a task is; without an id, every active task |
| `pipespec run <id> -m "<text>" \| --from <file> --no-input` | create a task and run it; `pipespec run <id> --no-input` continues one |
| `pipespec approve <id>` | pass a human gate |
| `pipespec reject <id> -m "<reason>"` | fail a human gate; the reason goes to the agent |
| `pipespec trace <id>` | the history: steps, gates, retries, tokens |
| `pipespec change [name] --no-input` | run OpenSpec changes through the flow (`--yes` for all) |
| `pipespec flow validate` | check the config and agent folders |
| `pipespec agent new <name> --description "..." --no-input` | create an agent (`--runtime`, `--model`, `--flow`) |
| `pipespec hub add <agent>` / `<repo> <agent>` | connect a ready-made agent or one from git |
| `pipespec archive <id>` | move a closed task to the archive |

Output markers: `→ step` a step starts, `✓`/`✗` an agent or gate result, `↻` retry, `←` return to an earlier step, `⏸` waiting for approval, `✗ escalated` stopped for a human.

## Rules

- Change task state only through the CLI; never edit `pipespec/tasks/` by hand.
- Approving or rejecting a human gate is the user's decision. Summarize the `handoff.md` and ask.
- Prefer deterministic gates (build, tests, linters) over judges when changing a flow.
- API keys are never written to files: `api_key_env` holds only the name of the variable.
