# Hub: ready-made agents

`pipespec hub` connects agents you did not write yourself: the default agents that ship inside the binary, and agents from any git repository.

```bash
pipespec hub                                          # the menu
pipespec hub add verifier                             # a default agent
pipespec hub add git@github.com:team/agents.git qa    # an agent from git
pipespec hub remove verifier
```

## The menu

```text
? PipeSpec hub · ✓ connected
 > ●   proposer       connect · Turns a ticket into an OpenSpec change
   ○ ✓ verifier       Checks the code against every scenario of the change
   ○ • reviewer       the name is taken by another agent of yours
   ○ ✓ analyst        Breaks the task down and writes the plan
   ○ + Add an agent from git…
   ○ Exit
```

- `✓`: the agent is connected. `•`: you have your own agent with that name; picking it offers to replace it.
- Pick a default agent to connect it. Pick a connected agent to change its model or disconnect it.
- Without a terminal, `pipespec hub` prints the list.

Default agents: **proposer**, **implementer**, **verifier**, **reviewer**. What each does and ready flows for them: [agents/README.md](../../agents/README.md).

## What connecting does

1. Copies the agent folder into `pipespec/agents/<name>/`.
2. Adds it to `agents:` in `pipespec.yaml` with a `source:` line: `default`, or `<repository>@<commit>`.
3. Writes the native config of the project's agent CLI with the project's model.

The flow is not changed: put the agent into `flows` yourself. Disconnecting deletes the folder and the entry, and is refused while the flow still uses the agent. Your own agents (no `source:`) are never deleted by the hub.

## Agents from git

A repository keeps each agent in `agents/<name>/` with an `AGENT.md` (or `<name>/AGENT.md` at the top). The first sentence of `AGENT.md` becomes the description.

- PipeSpec runs your own `git`, so your keys and credentials apply: a private repository works if you have access. Without access you get "cannot access the repository: check the address and that you have access to it".
- The agent is pinned to the commit it was installed from (`source:`). It never changes under you.
- Before connecting, PipeSpec lists the agent's files and flags what deserves a look: executable files and scripts, downloading and running code, network access, URLs, deleting files, reading credentials or secrets, CLI hooks, MCP servers, wide permissions, and text that tries to talk a checker out of checking. It only reads the files, never runs them.
- With findings, the menu defaults to "no"; `pipespec hub add` needs `--yes`.

The scan is a list of things to read, not a guarantee. An agent's gates and scripts run on your machine.

## Your own agent

`pipespec agent new` (or "+ Create a new agent…" in the hub menu) asks for the name, a line of description, where to start the instructions (the empty layout or a copy of a default agent), who runs the agent (any CLI, or `api` for an OpenAI-compatible endpoint), the model, and whether to put it at the end of the pipeline. Flags answer the questions up front:

```bash
pipespec agent new test-writer --description "Writes unit tests" --runtime codex --model gpt-6-luna
pipespec agent new checker --runtime api --api-url https://llm.corp/v1 --api-key-env CORP_KEY \
    --model corp-pro --api-tools read --flow
```

The empty layout is the one the default agents use: role, where you are, input, steps, rules, the handoff format, done when. Fill in the parts in `<angle brackets>`.
