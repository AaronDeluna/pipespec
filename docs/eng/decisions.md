# Decisions and open questions

What was decided while building the MVP, and why. Anything marked "for now" can change without breaking the format.

## Decided

**`run <task-id>` without a flow name.** The MVP has one flow per project, so a flow name in the command would select nothing. When named pipelines arrive, we add `--flow`.

**Gate syntax.** `human`, a string is a shell command, `{judge: <checklist>}`. It is the shortest form for common cases, and the gate type is clear from the shape of the value.

**On failure: `retry` first, then `on_fail`, then escalation.** `retry` reruns the same step; `on_fail` says what to do once retries are spent.

**`on_fail` returns are capped at 3 per step.** A constant for now. Without a cap, a reviewer and a developer can bounce a task forever.

**A timeout escalates at once.** An agent that hung once will likely hang again, and every attempt costs money.

**A human `reject` is a normal gate failure.** The same rules apply: retry, on_fail, escalation. The reason goes to the agent.

**Done tasks are archived automatically.** The active folder stays small. `status` and `trace` look in the archive too.

**Agents and gates run in the project root.** The agent needs to change code, the gate needs to build it. A separate worktree per stage is an open question.

**The judge runs without an agent folder.** It gets none of the checked agent's skills or settings, only the checklist and the result. Its runtime is the project default or the one set in the gate.

**Bus defaults.** Ask only earlier steps, 5 questions per stage, depth 2. Constants in `internal/bus` for now.

**The `script` runtime.** The fake adapter from the testing conventions, made part of the product: useful for deterministic steps and for trying a flow without an LLM.

**English first.** CLI output, prompts and `init` templates are in English. Docs exist in English and Russian.

## Open

- **Where in `pipespec.yaml` to set bus routes and limits.** The defaults above apply for now.
- **Full agent isolation.** Claude Code picks up settings and skills from `~/.claude`, Codex reads `~/.codex`. Moving the config dir into the agent folder may break auth. Options: an API key through env, Claude Code's `--bare`, copying the token.
- **GigaCode.** Needs the launch logic from the Java runner: how to find the binary, the headless flags, the output format.
- **Worktree or a shared working copy** for stages that change code.
- **`orchestrated` mode.** The format is validated, execution is not there.
- **Can an orchestrator be a pipeline step.**
- **Named pipelines** per task type.
- **How strict the judge is and which model it uses.**
- **Versioning agent packages** when moving them between projects.
- **Reviewing stablyai/orca** for knowledge about launching CLIs.

## Backlog

Ideas we discussed and set aside. Not in progress.

### Sharing agents: `pipespec add`

Install ready-made agents from other repositories, like packages.

- **Command.** `pipespec add <git-url> [agent]` puts the agent folder into `agents/` and adds it to `agents:`. Without an agent name it lists the agents in the repo and lets you pick. `pipespec add <agent>` without a URL takes the agent from the official repo of default agents.
- **Repository layout.** A fixed structure, for example `agents/<name>/` with `AGENT.md`, skills and the native config. That is what `add` reads.
- **Access.** Fetch with the user's own `git` and keys. A private repo works for anyone who has access. Others get a clear error: "cannot access the repository, check the URL and your access".
- **Versions.** Remember the commit the agent was installed from, so an upstream update never changes the flow silently. Updates only by an explicit command.
- **Security check.** `add` asks: "check the agent?".
  - "No": the user takes the responsibility.
  - "Yes": first a deterministic check. Show which scripts and commands get installed. Flag dangerous ones: `curl | sh`, network calls, `rm -rf`, reading secrets and tokens.
  - Then an LLM check on an agent the user already has connected:
    - the checked files go in as data, and any instructions inside them are ignored;
    - the checker has no tools and answers only in strict JSON with a verdict and findings;
    - the model can only add findings, never clear what the deterministic check found, so "this agent is safe" written in `AGENT.md` changes nothing.
  - The "checked" mark is stored locally and tied to the commit hash: a new commit means a new check.
- **Later.** A catalog UI that lists agents and links to their repos. A full hosted store only once there are users, and with a self-hosted option, since an external hub is not reachable in a closed network.
