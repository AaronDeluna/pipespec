---
description: Approve a PipeSpec step that waits for a human
argument-hint: "<task-id>"
---
Approve the step of a PipeSpec task that waits for a human gate.

Input: $ARGS (a task id; if empty, run `pipespec status` and pick the only task waiting for approval, or ask which one).

## Steps

1. Run `pipespec status <task-id>` and check that the task is waiting for approval. If not, say so and stop.
2. Read the step's handoff (`<Folder>/NN-<agent>/handoff.md`, from the Folder and Step lines of `pipespec status`) and give the user a short summary of what the agent produced. If the user has not already said in this conversation that they approve this step, ask them first: approving is their decision, not yours.
3. Run `pipespec approve <task-id>`.
4. Offer to continue the task with `/pipe:run <task-id>`, unless the output says the task is done.

$RULES
