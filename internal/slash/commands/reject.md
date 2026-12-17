---
description: Reject a PipeSpec step that waits for a human, with the reason
argument-hint: "<task-id> <reason>"
---
Reject the step of a PipeSpec task that waits for a human gate and send it back to the agent with a reason.

Input: $ARGS (a task id, then the reason).

## Steps

1. Run `pipespec status <task-id>` and check that the task is waiting for approval.
2. The reason goes to the agent as feedback, so make it concrete: what is wrong and what is expected instead. If the user gave no reason, ask for one. You may sharpen the user's wording, but do not add demands they did not make.
3. Run `pipespec reject <task-id> -m "<reason>"`.
4. Offer `/pipe:run <task-id>` to rerun the step with the feedback.

$RULES
