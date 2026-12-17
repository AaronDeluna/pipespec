---
description: Create a PipeSpec agent or connect a ready-made one
argument-hint: "<name> [what it does]"
---
Create a new PipeSpec agent, or connect a ready-made one.

Input: $ARGS (an agent name, then what the agent should do).

## Steps

1. Check whether a ready-made agent fits. The ready-made agents are proposer (ticket → OpenSpec change), implementer (code from a change), verifier (checks every scenario), reviewer (review by a checklist). If one of them fits, suggest it and connect it with `pipespec hub add <name>`. Agents from git: `pipespec hub add <repo> <agent>`; it scans the agent first and refuses on findings — show the findings to the user, and pass `--yes` only if they agree.
2. Otherwise create the agent:
   `pipespec agent new <name> --description "<one line>" --no-input`
   Add `--runtime <claude|codex|qwen|gigacode|api>` and `--model <model>` only if the user asked for them; by default the agent uses the project's runtime. Add `--flow` if the user wants the agent appended as the last step of the pipeline.
3. Fill in `pipespec/agents/<name>/AGENT.md`: the command wrote a skeleton with parts in `<angle brackets>`. Replace each of them, written in English, in the same structure:
   - **Role** — one or two sentences: who the agent is and what it owns;
   - **Where you are** — it runs as one step of a PipeSpec flow, in the project root, isolated from other agents;
   - **Input** — the task description and the previous step's `handoff.md`;
   - **Steps** — numbered, concrete, in the order of the work;
   - **Rules** — what it must never do (for example, edit files outside its job);
   - **Handoff** — what its `handoff.md` must contain, since the next agent reads only that;
   - **Done when** — a checkable condition, matching the gate of its step.
   Keep it short and imperative. Don't copy the project's code conventions into it unless the agent needs them.
4. Run `pipespec flow validate`. If the agent is not in the flow yet, offer `/pipe:flow` to place it and give it a gate.

$RULES
