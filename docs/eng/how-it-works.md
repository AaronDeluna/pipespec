# How a task runs

## Setting up: init

`pipespec init` asks, with an arrow-key menu:

1. **Language** of agent instructions, checklists and comments: English or Russian.
2. **Agent CLI**: Claude Code, Codex, or Script (no LLM, to try the flow for free).
3. **Default model.** Claude Code: `sonnet`, `opus`, `haiku`. Codex: the models from its local cache (`~/.codex/models_cache.json`), no network. Or the CLI default, or any name you type. It goes into each agent's native config (`settings.json` or `config.toml`).
4. **Setup**: an example flow (analyst → developer → reviewer) or an empty `pipespec.yaml` with hints that you fill in yourself.
5. **OpenSpec**, only if the project has an `openspec/` folder: connect it, so that its changes run with `pipespec change`. See [openspec.md](openspec.md).

Flags answer questions up front: `--lang`, `--runtime`, `--model`, `--empty`, `--openspec`. `--no-input` (or no terminal) takes defaults for the rest; a found `openspec/` is connected.

## One step

1. The runner builds the prompt: the task description, the previous step's `handoff.md` and, on a retry, why the last result was not accepted. The prompt is saved to `prompt.md` in the step folder.
2. It starts the agent as a separate headless CLI process. All CLI output goes to `agent.log`.
3. It checks that the agent exited with code 0 and left `handoff.md`. Without `handoff.md` the step does not count.
4. It runs the gate.
5. It decides where the task goes next.

## One task or all of them

```bash
pipespec run TEST-111 --from ticket.md    # start a new task
pipespec run TEST-111                     # continue one task
pipespec run                              # run every task in pipespec/tasks
```

Without an id, `run` goes through `pipespec/tasks` in id order and takes:

- new tasks: a folder with only `task.md`, never started;
- tasks in progress;
- tasks waiting for approval (in a terminal you are asked right away).

Escalated tasks are skipped with a note: fix the cause, then run them by id. Done tasks are already in the archive.

## Where next

| What happened | What the runner does |
|---|---|
| Gate passed | Next step. After the last one the task is done and moves to the archive |
| `human` gate | In a terminal: shows the result and asks to accept, send back with a note, or decide later. Otherwise (or with `--no-input`) stops and waits for `approve` or `reject` |
| Failed, `retry` left | Runs the same step again, the agent sees why |
| Failed, retries spent, `on_fail` set | Sends the task back to that step. That agent sees the `handoff.md` and the reason |
| Failed, nowhere to go | Escalation: the task waits for a human |
| Agent exceeded `timeout` | Escalation at once, no retries |
| Agent failed to start (no binary, etc.) | Escalation at once |

"Failed" means a failed gate, a non-zero agent exit code or a missing `handoff.md`.

`on_fail` returns are limited: one step can send the task back at most 3 times. This stops an endless reviewer ↔ developer ping-pong.

After an escalation, fix the cause and run `pipespec run <id>` again: the step starts over with fresh retries.

## Task folder

```
pipespec/tasks/TEST-111/
  task.md              # the task
  status.yaml          # where the task is now
  trace.jsonl          # full history, one event per line
  01-analyst/
    prompt.md          # what the agent received
    agent.log          # raw CLI output
    handoff.md         # the stage result, required
    handoff.prev.md    # the previous attempt's result, after a retry
    gate.log           # shell gate output
    judge.log          # judge output
    failure.md         # why the stage was not accepted
  02-developer/
  messages/            # bus messages
```

A done task moves to `tasks/archive/<yyyy-mm>/`. An abandoned task can go there with `pipespec archive <id>`. `status` and `trace` find tasks in the archive too.

Commit the task folder: it is the history of the agents' work.

## status.yaml

```yaml
task: TEST-111
state: running            # running | waiting_approval | escalated | done
step: 2
agent: developer
attempt: 1
input: 01-analyst/handoff.md      # what the current step received
feedback: 03-reviewer/failure.md  # why the step is being redone
returns: {reviewer: 1}            # how many times a step sent the task back
reason: ...                       # why the task was escalated
```

The state changes only through the runner, and every change is written to `trace.jsonl`. Better not edit `status.yaml` by hand.

## Environment variables

Agents and shell gates get:

| Variable | Value |
|---|---|
| `PIPESPEC_PROJECT_DIR` | project root |
| `PIPESPEC_TASK_ID` | task id |
| `PIPESPEC_TASK_DIR` | task folder |
| `PIPESPEC_STAGE_DIR` | current step folder |
| `PIPESPEC_HANDOFF` | where to write `handoff.md` |
| `PIPESPEC_AGENT` | agent name |

Agents and gates run in the project root: the agent can change code, the gate can build it.

## What you see while an agent works

`run` prints what the agent does, live, one short line per action:

```text
→ step 2/3 developer (attempt 1)
    › Checking the module layout, then making the planned change
    $ sed -n '1,120p' core-utils/src/main/java/ru/bank/qa/utils/Utils.java
    ✎ update core-utils/src/main/java/ru/bank/qa/utils/Utils.java
    ✎ add core-utils/src/test/java/ru/bank/qa/utils/UtilsTest.java
    $ mvn -o -q test-compile
      ✗ exit 1
  gate: sh pipespec/gates/build.sh
```

`›` the agent says something, `$` runs a command, `◦ read` reads a file, `✎` changes a file, `⌕` searches, `⚙` calls another tool, `✗` the last action failed. The full raw output is in the stage's `agent.log`. Works for Claude Code and Codex.

## Agent permissions

An agent in headless mode cannot ask you anything by itself. By default, every action its settings do not allow is simply denied.

When you run `pipespec run` in a terminal, PipeSpec catches these requests and asks you:

```text
⚠ developer wants to use Bash:
    mvn -pl common -Dtest=JsonUtilTest test
    # Run the new tests
  [y] allow once  [a] allow this exact action for the run  [n] deny:
```

- `y` allows this one call.
- `a` allows the exact same action again without asking, until `run` exits.
- `n` denies it. You can add a reason, and the agent gets it.

Every decision is written to `trace.jsonl` as a `permission` event.

Without a terminal, with `--no-input` or with `--no-bus`, nothing is asked and such actions are denied.

Supported for Claude Code (through `--permission-prompt-tool`). Codex in `exec` mode has no such hook: what it may do is decided by its sandbox mode, which you set in the agent's `config.toml` (see [adapters](adapters.md#codex)).

Tip: allow safe, frequent actions in the agent's `settings.json` up front, so you are asked only about the rest.

## The bus

Agents talk only through the bus, and only with typed messages. Messages are files in `messages/`:

```
0001-handoff-analyst-to-developer.md
0002-question-developer-to-analyst.md
0003-answer-analyst-to-developer.md
0004-reject-reviewer-to-developer.md
```

The runner writes `handoff` and `reject` on transitions. `question` and `answer` appear when an agent asks something.

The bus is attached to the agent as an MCP server named `pipespec` with two tools:

- `ask(to, question)` asks the agent of an earlier step. The runner wakes that agent up with its own `handoff.md` and the question, and returns the answer. This way it answers from what it did, not from scratch.
- `read_inbox()` reads the messages addressed to the agent.

Limits:

- you can only ask earlier steps of the pipeline;
- at most 5 questions per stage;
- the chain "asked → that one asked further" is at most 2 deep.

To run without the bus: `pipespec run <id> --no-bus`.
