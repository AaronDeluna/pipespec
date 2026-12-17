---
description: Start a new PipeSpec task or continue one through the flow
argument-hint: "<task-id> [what to do]"
---
Run a task through the PipeSpec flow.

Input: $ARGS — a task id (for example `TEST-111`), then optionally the task description. A description can also be a path to a file, or come from earlier in this conversation.

## Steps

1. Run `pipespec flow validate`. If it fails, show the errors and stop: offer `/pipe:flow` to fix the config.
2. Decide whether the task is new: run `pipespec status <task-id>`.
   - It exists → continue it with `pipespec run <task-id> --no-input`.
   - It is new and you have a description → write the description to a temporary file outside `pipespec/` (or reuse the file the user named) and run `pipespec run <task-id> --from <file> --no-input`. For a one-line description `-m "<text>"` is enough.
   - It is new and there is no description → ask the user what the task is. Do not invent one.
   - No task id → ask for one. Ids look like `TEST-111`.
3. The run can take many minutes: each step starts a separate agent. Run it in the foreground with the longest timeout your tools allow, or in the background and wait for it to finish. Do not start a second run of the same task while one is going.
4. When it stops, read the last lines of the output and report:
   - `✓ task … done` → done. Mention `pipespec trace <task-id>` for the history;
   - `⏸ … waits for approval` → read that step's handoff (`pipespec/tasks/<task-id>/NN-<agent>/handoff.md`), summarize what the agent did, and ask the user to approve or reject (`/pipe:approve`, `/pipe:reject`);
   - `✗ escalated: …` → explain the reason. Look at the stage folder named in the output (`agent.log`, `gate.log`, `failure.md`) and say what likely needs fixing. Do not fix project code yourself unless the user asks.
   - an action was denied → name the tool the agent wanted and suggest allowing it in that agent's settings (for Claude Code: `pipespec/agents/<agent>/settings.json`), or running `pipespec run <task-id>` in a terminal to answer the question by hand.

$RULES
