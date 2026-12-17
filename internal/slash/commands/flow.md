---
description: Show or change the PipeSpec flow - steps, gates, retries
argument-hint: "[what to change]"
---
Show the PipeSpec flow, or change it as the user describes.

Input: $ARGS (empty: explain the current flow; otherwise the change in plain words, for example "add a tester after developer with gate npm test").

## Steps

1. Read `pipespec/pipespec.yaml`.
2. Without a requested change: explain the flow in a few lines — each step, its agent and what it does, its gate, retries and where a failure goes. Point out steps without a gate.
3. With a change: edit only the `flows:` block (and `agents:` if a new agent is involved), keeping the comments and the style of the file. The format:

   ```yaml
   flows:
     pipeline:                      # exactly one of: pipeline, orchestrated
       - analyst:
           gate: human              # wait for pipespec approve
       - developer:
           gate: ./gradlew test     # any other string is a shell command, passes on exit 0
           retry: 3                 # reruns after a failed gate
           timeout: 30m
       - reviewer:
           gate: { judge: checklists/review.md }   # an LLM judge, path relative to pipespec/
           on_fail: developer       # after the retries, return the task to this step
   ```

   - Every agent in the flow must exist as `pipespec/agents/<name>/` and in `agents:`. If the user wants a new one, create it with `/pipe:agent` first.
   - Prefer deterministic gates (build, tests, linters) over judges. A step without a gate is allowed but `validate` warns about it.
   - A judge needs a checklist file; create it under `pipespec/checklists/` if it does not exist, with checkable items, one per line.
4. Run `pipespec flow validate` and fix every error. Show the user the resulting `flows:` block.

$RULES
