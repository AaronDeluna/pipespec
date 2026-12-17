---
description: Show PipeSpec tasks and where each one is now
argument-hint: "[task-id]"
---
Show the state of PipeSpec tasks.

Input: $ARGS (a task id, or empty for every active task).

## Steps

1. With a task id: run `pipespec status <task-id>`. Without one: run `pipespec status`.
2. Report briefly: which step each task is on, its state (running, waiting for approval, escalated, done) and the reason if it stopped.
3. Suggest the one next action that fits the state:
   - waiting for approval → read the step's handoff (`<Folder>/NN-<agent>/handoff.md`, where Folder, the step number NN and the agent come from `pipespec status <task-id>`), summarize it, and offer `/pipe:approve` or `/pipe:reject`;
   - escalated → say why, and what to fix before `/pipe:run <task-id>`;
   - running or created → `/pipe:run <task-id>` continues it;
   - done → `pipespec archive <task-id>` moves it to the archive.

$RULES
