# OpenSpec

[OpenSpec](https://github.com/Fission-AI/OpenSpec) describes **what** to build: a change with a proposal, tasks and spec deltas. PipeSpec describes **how** a task gets to "done": agents and gates. With OpenSpec connected, every OpenSpec change runs through your flow as a task.

PipeSpec reads the OpenSpec files itself and does not need the `openspec` CLI.

## Connect

`pipespec init` finds an `openspec/` folder in the project and asks whether to connect it. In a project that already has PipeSpec:

```bash
pipespec settings                          # the menu has an OpenSpec item
pipespec settings --openspec openspec      # the same without the menu
pipespec settings --openspec none          # disconnect
```

OpenSpec in another folder: `pipespec init --openspec docs/openspec`. Either way it is one line in `pipespec.yaml`:

```yaml
openspec: openspec   # the path is relative to the project root
```

## Run

```bash
pipespec change add-login                  # one change
pipespec change                            # every active change
```

**One change.** The task id is the change name. The task description (`task.md`) is the change's `proposal.md`, `design.md`, `tasks.md` and every spec delta under `specs/`. Agents are told to meet every requirement and scenario, and to tick the items of `tasks.md` as they are done. Run the same command again to continue the task from where it stopped.

**Every change.** PipeSpec lists the active changes (not `changes/archive/`) and asks before it starts:

```text
OpenSpec changes to run, in this order:
  1. add-login                    new
  2. add-logout                   step 2 (developer), running
Run 2 changes one after another? [y/N]
```

- Changes run one after another, in name order. They may touch the same files, so they never run in parallel.
- It stops at the first change that is not done: the next ones may build on it. `--keep-going` runs the rest anyway; a summary at the end shows what passed and what did not.
- Done changes and escalated tasks are skipped. Fix an escalated one and run it by name.
- `--yes` skips the question, `--no-input` never asks anything (for CI).

## When a change is done

The task is archived in `pipespec/tasks/archive/` as usual. PipeSpec does not archive the OpenSpec change: that merges the spec deltas into your specs, which is your call. It prints the command:

```bash
openspec archive add-login
```

## What PipeSpec checks

`pipespec flow validate` fails when `openspec:` points to a folder without `changes/`.
