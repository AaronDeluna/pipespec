---
description: Explain the history of a PipeSpec task - steps, gates, retries, tokens
argument-hint: "<task-id>"
---
Explain what happened to a PipeSpec task.

Input: $ARGS (a task id).

## Steps

1. Run `pipespec trace <task-id>`.
2. Tell the story in a few lines: which steps ran, which gates failed and why, retries and returns to earlier steps, and where time and tokens went.
3. If something failed, open the stage folder (`pipespec/tasks/<task-id>/NN-<agent>/`: `handoff.md`, `failure.md`, `agent.log`, `gate.log`) and point to the cause. Suggest a concrete fix of the flow or of an agent's instructions if the same failure repeats.

$RULES
