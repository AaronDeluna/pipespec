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

Which CLI runs the agents that don't set their own. Options: `claude`, `codex`, `script`. See [adapters.md](adapters.md).

## agents

Every agent is a folder `pipespec/agents/<name>/` plus an entry here. They must match: `flow validate` complains about a folder without an entry and an entry without a folder.

| Key | Meaning |
|---|---|
| `description` | What the agent does, in a line |
| `runtime` | Its own runtime instead of the default one |

Model, permissions and MCP servers are not set here. They live in the native config of the CLI inside the agent folder (for example, `settings.json` for Claude Code).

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
- the judge's checklist is missing.

Warnings:

- a step without a gate;
- an orchestrator without `limits.max_steps`;
- an agent without `AGENT.md`.

Typos in keys (`retries` instead of `retry`) are errors too, with the line number.
