---
description: Run OpenSpec changes through the PipeSpec flow
argument-hint: "[change-name]"
---
Run OpenSpec changes as PipeSpec tasks: each change goes through the whole flow.

Input: $ARGS (a change name, or empty for every active change).

## Steps

1. Check that `pipespec/pipespec.yaml` has an `openspec:` line. If not, say that OpenSpec is not connected and suggest `pipespec settings --openspec <folder>`; stop.
2. With a name: run `pipespec change <name> --no-input`.
   Without one: list the active changes (folders in `<openspec>/changes/`, except `archive/`), show them to the user, and once they agree run `pipespec change --yes --no-input`. It runs the changes one by one and stops at the first change that is not done.
3. This can take a long time. Run it in the foreground with the longest timeout your tools allow, or in the background and wait.
4. Report the summary from the end of the output: which changes are done and which one stopped, and why. For a stopped one, follow the same advice as for a stopped task in `/pipe:run`.

$RULES
