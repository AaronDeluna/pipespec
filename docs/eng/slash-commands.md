# Slash commands: drive PipeSpec from your AI chat

`pipespec init` also writes `/pipe:` slash commands and a `pipespec` skill into the project, for the AI you chat with there. Then you don't switch to the terminal: you type `/pipe:run TEST-111 add a login form` in Claude Code, and the AI starts the task, watches it, reads the handoff and tells you what happened.

| Command | What the AI does |
|---|---|
| `/pipe:status [task]` | shows where tasks are and the next action |
| `/pipe:run <task> [what to do]` | checks the flow, creates or continues the task, reports how it stopped |
| `/pipe:approve <task>` | summarizes the step's handoff, asks you, then `pipespec approve` |
| `/pipe:reject <task> <reason>` | turns your reason into concrete feedback and rejects |
| `/pipe:trace <task>` | tells the task's story: gates, retries, where it broke |
| `/pipe:change [name]` | runs OpenSpec changes through the flow |
| `/pipe:flow [change]` | explains the flow, or edits it as you describe and validates |
| `/pipe:agent <name> [role]` | connects a ready-made agent or creates one and writes its `AGENT.md` |

The `pipespec` skill is a short reference of the layout, config and commands, so the AI knows how PipeSpec works even without a command.

## Tools

| Tool | Files | Typed as |
|---|---|---|
| Claude Code | `.claude/commands/pipe/*.md`, `.claude/skills/pipespec/` | `/pipe:run` |
| Codex | `.agents/skills/pipespec-*/` (skills only) | `$pipespec-run` |
| Qwen Code | `.qwen/commands/pipe/*.toml`, `.qwen/skills/pipespec/` | `/pipe:run` |
| GigaCode | `.gigacode/commands/pipe/*.toml`, `.gigacode/skills/pipespec/` | `/pipe:run` |
| Gemini CLI | `.gemini/commands/pipe/*.toml`, `.gemini/skills/pipespec/` | `/pipe:run` |
| Cursor | `.cursor/commands/pipe-*.md`, `.cursor/skills/pipespec/` | `/pipe-run` |

`init` installs them for the agent CLI you picked and for every tool whose folder the project already has. `--commands claude,qwen` picks the tools, `--commands none` skips them.

```bash
pipespec commands                 # refresh after an update of pipespec, or install for the tools found
pipespec commands claude cursor   # these tools
pipespec commands --remove        # remove them all
```

Restart the tool if it was open, so it reads the new commands.

## Safe by design

- Every generated file carries the `pipespec:generated` mark. Only such files are rewritten or removed; your own `.claude/commands/pipe/run.md` stays as is.
- The AI runs `run` and `change` with `--no-input`: a human gate stops the task, and the AI asks you. Approving is your call, the commands say so.
- An agent action that its settings don't allow is denied without a terminal. The AI names the permission to add to the agent's settings, or you run that task in a terminal.
- Agents of a running step see the same project folder. So `run`, `change`, `approve`, `reject` and `archive` refuse to work when `PIPESPEC_TASK_ID` is set: an agent cannot start or judge tasks.
