# Default agents

Ready-made agents from the PipeSpec authors. Each folder is a complete agent: copy it into `pipespec/agents/` of your project, add it to `agents:` in `pipespec.yaml`, and it works with any agent CLI.

| Agent | What it does | Gate it is built for |
|---|---|---|
| [proposer](proposer/AGENT.md) | Turns a ticket into an OpenSpec change: proposal, tasks, spec deltas. No code. | `openspec validate --strict`, or a human |
| [implementer](implementer/AGENT.md) | Writes the code for an OpenSpec change, with a test for every scenario, and ticks `tasks.md`. | your build and tests |
| [verifier](verifier/AGENT.md) | Checks the code against every scenario of the change and runs the tests. Ends with `VERDICT: PASS` or `FAIL`. | its verdict line |
| [reviewer](reviewer/AGENT.md) | Reviews the diff against [checklist.md](reviewer/checklist.md). Ends with `VERDICT: APPROVE` or `CHANGES`. | its verdict line |

The instructions are in English for every agent and every model. They follow one layout: role, place in the pipeline, input, steps, rules, the exact `handoff.md` format, and when the work is done.

## Install

Until `pipespec add` exists, copy the folders:

```bash
git clone --depth 1 https://github.com/AaronDeluna/pipespec /tmp/pipespec-agents
cp -R /tmp/pipespec-agents/agents/{proposer,implementer,verifier,reviewer} pipespec/agents/
```

Then add them to `agents:` (see the flows below) and give them a model: `pipespec settings --model <model>` writes the native config of every agent on the default CLI.

> [!NOTE]
> The example flow of `pipespec init` also has a `reviewer`. Copying this one replaces it. Keep your own `checklist.md` if you edited it.

## Flow: run OpenSpec changes

The change already exists in `openspec/changes/`. Run it with `pipespec change <name>`.

```yaml
openspec: openspec

agents:
  implementer:
    description: Writes the code for an OpenSpec change
  verifier:
    description: Checks the code against every scenario of the change
  reviewer:
    description: Reviews the diff against the team checklist

flows:
  pipeline:
    - implementer:
        gate: ./gradlew test        # your build and tests
        retry: 2
        timeout: 45m
    - verifier:
        gate: >-
          grep -v '^[[:space:]]*$' "$PIPESPEC_HANDOFF" | tail -n 1 | grep -qx 'VERDICT: PASS'
        on_fail: implementer
        timeout: 20m
    - reviewer:
        gate: >-
          grep -v '^[[:space:]]*$' "$PIPESPEC_HANDOFF" | tail -n 1 | grep -qx 'VERDICT: APPROVE'
        on_fail: implementer
        timeout: 20m
```

## Flow: from a ticket to merged code

The proposer writes the change first. Run it with `pipespec run TICKET-1 --from ticket.md`.

```yaml
openspec: openspec

agents:
  proposer:
    description: Turns a ticket into an OpenSpec change
  implementer:
    description: Writes the code for an OpenSpec change
  verifier:
    description: Checks the code against every scenario of the change
  reviewer:
    description: Reviews the diff against the team checklist

flows:
  pipeline:
    - proposer:
        # The first line of the proposer's handoff is "Change: <name>".
        gate: >-
          n=$(sed -n '1s/^Change: *//p' "$PIPESPEC_HANDOFF") && test -n "$n" &&
          openspec validate "$n" --strict
        retry: 2
    - implementer:
        gate: ./gradlew test
        retry: 2
        timeout: 45m
    - verifier:
        gate: >-
          grep -v '^[[:space:]]*$' "$PIPESPEC_HANDOFF" | tail -n 1 | grep -qx 'VERDICT: PASS'
        on_fail: implementer
    - reviewer:
        gate: >-
          grep -v '^[[:space:]]*$' "$PIPESPEC_HANDOFF" | tail -n 1 | grep -qx 'VERDICT: APPROVE'
        on_fail: implementer
```

- Want to approve the spec before any code is written? Use `gate: human` for the proposer.
- No `openspec` CLI? Check that the change exists instead: `test -f "openspec/changes/$n/proposal.md"`.

## Writing your own agent

Use the same layout, so that any model, strong or weak, knows where it is and what "done" means:

1. **Role**: one or two sentences, including what the agent does *not* do.
2. **Where you are**: which stages come before and after, and what happens to its result.
3. **Input**: where to find the task, the previous result, the files to read, and what a retry means.
4. **Steps**: numbered, concrete, in order.
5. **Rules**: what it must not touch or do.
6. **handoff.md**: the exact format, with an example. Put anything a gate reads (a verdict, a name) on a fixed line.
7. **Done when**: a checkable condition.

Gates should read fixed lines, not judge free text: `VERDICT: PASS` on the last line is easy to check with `grep`, and a model cannot argue with it.
