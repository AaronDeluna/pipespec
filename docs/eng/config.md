# pipespec.yaml

The whole project config is one file: `pipespec/pipespec.yaml`. It has three blocks: the default runtime, the agents and the flow.

```yaml
runtime: claude

agents:
  analyst:
    description: Breaks the task down and writes the plan
  reviewer:
    description: Checks the diff against MR rules
    runtime: codex          # its own runtime for one agent

flows:
  pipeline:
    - analyst
    - reviewer:
        gate: ./gradlew test
```

## runtime

Which CLI runs the agents that don't set their own. Options: `claude`, `codex`, `qwen`, `gigacode`, `api`, `script`. See [adapters.md](adapters.md).

## lang

The language of agent texts that PipeSpec generates: `en` (default) or `ru`. Set by `init`, changed by `pipespec settings`.

## api

Only for the `api` runtime: the OpenAI-compatible endpoint that agents and the judge use. `base_url`, `api_key_env` (the variable with the key, never the key itself) and `model`. See [adapters.md](adapters.md#api).

## openspec

The OpenSpec folder, relative to the project root. Optional: with it, OpenSpec changes run as tasks with `pipespec change`. See [openspec.md](openspec.md).

## Changing settings later

```bash
pipespec settings                       # a menu: language, agent CLI, model, OpenSpec
pipespec settings --model gpt-6-luna    # the same without the menu
```

- **Agent CLI** rewrites `runtime:` and creates the new CLI's native config in every agent that has no `runtime:` of its own.
- **Model** is written into each of those agents' native config (`settings.json` or `config.toml`).
- **Language** rewrites `lang:`, translates the lines of `pipespec.yaml` that init wrote, and translates `AGENT.md` files and checklists only if you have not edited them. Edited files are kept and listed.

Without a terminal, `pipespec settings` prints the current settings.

## agents

Every agent is a folder `pipespec/agents/<name>/` plus an entry here. They must match: `flow validate` complains about a folder without an entry and an entry without a folder.

| Key | Meaning |
|---|---|
| `description` | What the agent does, in a line |
| `runtime` | Its own runtime instead of the default one |
| `source` | Where the agent came from: `default` or `<repository>@<commit>`. Written by [`pipespec hub`](hub.md); your own agents have none |

Model, permissions and MCP servers are not set here. They live in the native config of the CLI inside the agent folder (for example, `settings.json` for Claude Code).

### Skills

Put skills in `agents/<name>/skills/<skill>/SKILL.md`, in the usual format: front matter with `name` and `description`, then the instructions. Skills from [superpowers](https://github.com/obra/superpowers) or Anthropic's collection work as they are.

PipeSpec adds an index to the agent's instructions: each skill's name, its description and the path to its SKILL.md. The agent reads a skill when its description fits the work, so the same skills work on every runtime: Claude Code, Codex, Qwen Code, GigaCode and `api`. The agent sees only its own skills. `flow validate` fails on a SKILL.md without a description.

## flows

`flows` holds exactly one block: `pipeline` or `orchestrated`.

### pipeline

A list of steps. Each step is run by one agent, steps go in order.

Short form, just the agent name:

```yaml
pipeline:
  - analyst
  - developer
```

Full form, with settings:

```yaml
pipeline:
  - developer:
      gate: ./gradlew test --tests "$TEST"
      retry: 3
      timeout: 30m
      on_fail: analyst
```

| Key | Meaning | Default |
|---|---|---|
| `gate` | The check at the end of the step, see below | no check |
| `retry` | How many times to rerun the step after a failure | 0 |
| `on_fail` | Where to send the task once retries are spent | escalate to a human |
| `timeout` | How long to wait for the agent: `90s`, `30m`, `2h` | no limit |

### Gates

```yaml
gate: human                                # wait for `pipespec approve`
gate: ./gradlew test                       # any other string is a shell command, passes on exit code 0
gate: { judge: checklists/review.md }      # an LLM judge checks against a checklist
gate: { judge: checklists/review.md, runtime: claude }   # a judge on a specific runtime
```

The shell command runs in the project root. It gets the `PIPESPEC_*` variables (see [how-it-works.md](how-it-works.md#environment-variables)).

The checklist path is relative to `pipespec/`. The judge answers `PASS` or `FAIL: reason` on the last line.

A step without a gate passes as soon as the agent finishes and leaves `handoff.md`. `flow validate` warns about such steps: a pipeline without checks is exactly what PipeSpec is meant to prevent.

### orchestrated

```yaml
flows:
  orchestrated:
    orchestrator: lead
    delegates: [analyst, developer, reviewer]   # omitted → all agents
    limits:
      max_steps: 20
```

A lead agent picks the route. The format is already validated, but **execution is not implemented yet**: `pipespec run` returns an error for such a flow.

## What `pipespec flow validate` checks

Errors (the flow will not run):

- an agent folder without an entry in `agents`, or the other way round;
- `flows` has no block, or has both;
- a step refers to an unknown agent;
- no adapter for a runtime;
- `on_fail` points to an agent that is not in the pipeline, or to the step itself;
- the judge's checklist is missing;
- `openspec:` points to a folder without `changes/`.

Warnings:

- a step without a gate;
- an orchestrator without `limits.max_steps`;
- an agent without `AGENT.md`.

Typos in keys (`retries` instead of `retry`) are errors too, with the line number.
