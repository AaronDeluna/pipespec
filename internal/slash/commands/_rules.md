## Rules

- PipeSpec is driven only through the `pipespec` CLI. Never edit `pipespec/tasks/` by hand: task state changes only through the CLI, which records every change in `trace.jsonl`.
- Always pass `--no-input` to `run` and `change`: there is no terminal to answer questions in. Human gates then stop the task instead of asking, and agent actions that the agent's settings do not allow are denied.
- If the environment variable `PIPESPEC_TASK_ID` is set, you are an agent inside a PipeSpec step. Do not run this command: say that it is meant for the user's own chat, and go on with your stage.
- Run commands from the project root. If `pipespec` is not found, tell the user to install it and stop.
