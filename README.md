<p align="center">
  <a href="https://github.com/AaronDeluna/pipespec">
    <img src="assets/banner.svg" alt="PipeSpec — design the pipeline once, let AI agents ride it" width="100%">
  </a>
</p>

<p align="center">
  <a href="https://github.com/AaronDeluna/pipespec/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/AaronDeluna/pipespec/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/AaronDeluna/pipespec/releases"><img alt="Release" src="https://img.shields.io/github/v/release/AaronDeluna/pipespec?style=flat-square&include_prereleases"></a>
  <img alt="Go" src="https://img.shields.io/github/go-mod/go-version/AaronDeluna/pipespec?style=flat-square">
  <img alt="Single binary" src="https://img.shields.io/badge/install-single%20binary-5eead4?style=flat-square">
  <img alt="Zero network" src="https://img.shields.io/badge/network-zero-818cf8?style=flat-square">
</p>

<p align="center">
  <b>OpenSpec describes <i>what</i> to build.<br>PipeSpec describes <i>how</i> a task travels through AI agents until it's done.</b>
</p>

Our philosophy:

```text
→ humans design the route, not the LLM
→ gates decide, not "the model thinks it looks fine"
→ one narrow agent per stage, not one agent that does everything
→ every step is traced, nothing happens off the record
→ one binary, zero network: works in air-gapped environments
```

## See it in action

```text
$ pipespec init
✔ Language / Язык English
✔ Which agent CLI will run your agents? Codex
✔ Default model for the agents gpt-6-luna
✔ How to set up pipespec/? Example flow

✔ PipeSpec is set up in pipespec/
  + pipespec/pipespec.yaml
  + pipespec/agents/analyst/AGENT.md
  …

$ pipespec run TEST-111 --from ticket.md
● task TEST-111 created: ~/your-project/pipespec/tasks/TEST-111
→ step 1/3 analyst (attempt 1)
✓ analyst finished · 1m12s
  gate: waiting for a human
⏸ step 1 (analyst) waits for approval: pipespec approve TEST-111

$ pipespec approve TEST-111 && pipespec run TEST-111
✓ approved. Next: pipespec run TEST-111
→ step 2/3 developer (attempt 1)
✓ developer finished · 3m40s
  gate: ./gradlew test
  ✗ `./gradlew test`: exit 1
  ↻ retry (1 of 3)
→ step 2/3 developer (attempt 2)
  gate: ./gradlew test
  ✓ `./gradlew test`: exit 0
→ step 3/3 reviewer (attempt 1)
  gate: judge by checklists/review.md
  ✗ judge: FAIL no test for the empty list case
  ← returned to step 2 developer
→ step 2/3 developer (attempt 1)
  gate: ./gradlew test
  ✓ `./gradlew test`: exit 0
→ step 3/3 reviewer (attempt 1)
  gate: judge by checklists/review.md
  ✓ judge: PASS
✓ task TEST-111 done
```

While an agent or a gate works, a spinner shows who is busy and for how long; it turns into ✓ or ✗ when the step ends.

<details>
<summary><strong>What does a task folder look like?</strong></summary>

Everything an agent saw, did and was told lives next to your code, in git:

```text
pipespec/tasks/TEST-111/
├── task.md              # the task
├── status.yaml          # where it is now
├── trace.jsonl          # full history: steps, gates, tokens
├── 01-analyst/
│   ├── prompt.md        # exactly what the agent received
│   ├── agent.log        # raw CLI output
│   └── handoff.md       # the result, passed to the next stage
├── 02-developer/
│   ├── gate.log         # why the gate failed
│   └── failure.md       # what the agent was told to fix
└── messages/            # agent ↔ agent questions and answers
```

Finished tasks move to `tasks/archive/<yyyy-mm>/` automatically.

</details>

## How it works

<p align="center">
  <img src="assets/pipeline.svg" alt="A task goes analyst → developer → reviewer, each stage ends with a gate" width="100%">
</p>

- **A flow is a file.** You describe stages, gates and transitions in `pipespec/pipespec.yaml`. It lives in git next to your code.
- **Each stage runs its own agent.** A separate headless CLI process (Claude Code, Codex, …) with its own instructions and settings. It sees the task and the previous stage's `handoff.md`, nothing else.
- **Gates decide.** A shell command (`./gradlew test`), an LLM judge with a checklist, or you.
- **Failures have a route.** Retry the stage, send the task back with notes (`on_fail`), or stop and call a human.
- **Agents talk only through the bus.** A stage can `ask` an earlier one a question over MCP. No free chat.
- **You stay in control.** When an agent wants to do something its settings don't allow, `run` asks you in the terminal: allow once, allow for the run, or deny.

## Quick Start

Install PipeSpec. On macOS or Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/AaronDeluna/pipespec/master/install.sh | sh
```

Then go to your project and create a flow:

```bash
cd your-project
pipespec init
```

It asks four questions with an arrow-key menu: the language of agent instructions (English or Russian), the agent CLI, its default model, and whether to start from an example flow or an empty config. In scripts, answer with flags: `pipespec init --lang ru --runtime codex --model gpt-6-luna --no-input`. Changed your mind later? `pipespec settings` opens the same menu.

Point the developer's gate at a real check in `pipespec/pipespec.yaml`, then:

```bash
pipespec flow validate
pipespec run TEST-111 --from ticket.md
```

When a stage waits for you, `run` shows its result right in the terminal and asks:

```text
────────────────────────────────────────────────────────────
Step 1 (analyst) is done and waits for your review.
Result: pipespec/tasks/TEST-111/01-analyst/handoff.md

  # Plan
  1. Create JsonUtilTest with three cases …
────────────────────────────────────────────────────────────
Accept? [y] accept  [n] send back with a note  [l] decide later: n
What should be fixed? (the agent gets this): add a test for malformed JSON
↩ sent back with your note
→ step 1/3 analyst (attempt 2)
```

If an agent wants to run something its settings don't allow, you'll be asked too:

```text
⚠ developer wants to use Bash:
    mvn -pl common -Dtest=JsonUtilTest test
  [y] allow once  [a] allow this exact action for the run  [n] deny:
```

Decided later, or running in CI (`--no-input`)? Use the commands:

```bash
pipespec approve TEST-111                   # accept
pipespec reject  TEST-111  -m "why not"     # send back with your notes
pipespec run     TEST-111                   # continue
```

Got several tasks? Put each into `pipespec/tasks/<task-id>/task.md` and run them all:

```bash
pipespec run                                # every task in pipespec/tasks, one after another
```

Using [OpenSpec](https://github.com/Fission-AI/OpenSpec)? Connect it in `init` or `pipespec settings`, and its changes run through your flow:

```bash
pipespec change add-login                   # one OpenSpec change
pipespec change                             # every active change, one after another
```

Need a ready-made agent? `pipespec hub` connects the default ones (proposer, implementer, verifier, reviewer) or any agent from a git repository. Your own: `pipespec agent new` asks for the role, the CLI or an API endpoint, and the model.

Rather stay in your AI chat? `init` adds `/pipe:` slash commands for Claude Code, Codex, Qwen Code, GigaCode, Gemini CLI and Cursor: `/pipe:run TEST-111 add a login form`, `/pipe:approve`, `/pipe:flow add a tester after developer`. See [slash commands](docs/eng/slash-commands.md).

Keep an eye on it:

```bash
pipespec status                             # all active tasks
pipespec status TEST-111                    # where is it now
pipespec trace  TEST-111                    # full history with tokens
```

> [!TIP]
> Want to try it without spending tokens? `pipespec init --runtime script` creates stub agents that finish in a second, so you can walk the whole flow first.

<details>
<summary><strong>Other ways to install</strong></summary>

**Specific version or folder:**

```bash
curl -fsSL https://raw.githubusercontent.com/AaronDeluna/pipespec/master/install.sh \
  | PIPESPEC_VERSION=v0.1.0 PIPESPEC_INSTALL_DIR=/usr/local/bin sh
```

**From an internal mirror** (Nexus, Artifactory) that hosts the release files:

```bash
curl -fsSL https://nexus.corp/pipespec/install.sh | PIPESPEC_BASE_URL=https://nexus.corp/pipespec sh
```

**Windows or air-gapped:** download `pipespec-<os>-<arch>` and `SHA256SUMS` from [Releases](https://github.com/AaronDeluna/pipespec/releases), check the sum, put the binary on your `PATH`.

**With Go 1.25+:**

```bash
go install github.com/AaronDeluna/pipespec/cmd/pipespec@latest
```

If `pipespec` is not found afterwards, add `~/go/bin` to your `PATH`.

**From source, offline** (dependencies are vendored):

```bash
make build        # → bin/pipespec
make release      # all platforms + SHA256SUMS → dist/
```

</details>

## The flow file

```yaml
runtime: claude                     # default agent CLI

agents:
  analyst:
    description: Breaks the task down and writes the plan
  developer:
    description: Writes code and tests
  reviewer:
    description: Checks the diff against MR rules
    runtime: codex                  # per-agent override

flows:
  pipeline:
    - analyst:
        gate: human                 # wait for `pipespec approve`
    - developer:
        gate: ./gradlew test        # passes on exit code 0
        retry: 3
        timeout: 30m
    - reviewer:
        gate: { judge: checklists/review.md }
        on_fail: developer          # rejected → back to the developer, with notes
```

Each agent is a folder: `pipespec/agents/<name>/` with `AGENT.md` (the role) and the native config of its CLI (`settings.json` for Claude Code). Copy the folder to another project, and the agent comes with it.

## Supported agents

| Runtime | CLI | Status |
|---|---|---|
| `claude` | [Claude Code](https://docs.anthropic.com/en/docs/claude-code) | ✅ |
| `codex` | [Codex CLI](https://github.com/openai/codex) | ✅ |
| `qwen` | [Qwen Code](https://github.com/QwenLM/qwen-code) | ✅ |
| `gigacode` | GigaCode (a Qwen Code fork) | ✅ |
| `api` | no CLI: any OpenAI-compatible API, PipeSpec runs the tools | ✅ |
| `script` | any executable, no LLM | ✅ |

Adding a CLI means writing one adapter. See [adapters](docs/eng/adapters.md).

## Why PipeSpec?

One agent that does everything drifts: halfway through the task it forgets the rules, and you can't tell which part went wrong. Weaker models, such as corporate ones behind an API without fine-tuning, drift even more.

PipeSpec splits the work into narrow stages with hard checks between them:

- **Predictable.** A narrow task plus a strict gate leaves little room to drift.
- **Debuggable.** Every prompt, output, gate result and token is on disk. You see exactly which stage broke.
- **Repeatable.** Tasks of one kind take the same route every time.
- **Portable.** Agents are folders. Reuse them across projects and flows.
- **Enterprise-friendly.** One static binary. No runtime, no telemetry, no network calls of its own.

### How we compare

**vs. [OpenSpec](https://github.com/Fission-AI/OpenSpec)** — a great flow of *artifacts* (proposal → specs → tasks), all done by one agent. PipeSpec is a flow of *agents*: every stage has its own isolated agent and a gate. They work well together: OpenSpec for the what, PipeSpec for the how, and `pipespec change` runs an OpenSpec change through your flow.

**vs. Claude Code Agent Teams** — a lead agent decides on the fly who does what. In PipeSpec a human designs the route up front, and it's versioned in git.

**vs. [orca](https://github.com/VirtusLab/orca)** — deterministic AI flows written in Scala code. PipeSpec flows are declarative YAML, agents are portable packages, and the bus has explicit rules.

**vs. one big prompt** — works until it doesn't, and then you don't know why.

## Docs

→ **[pipespec.yaml](docs/eng/config.md)**: the full format, gates, validation<br>
→ **[How a task runs](docs/eng/how-it-works.md)**: retries, returns, task folder, the bus<br>
→ **[Adapters](docs/eng/adapters.md)**: Claude Code, Codex, script, adding your own<br>
→ **[OpenSpec](docs/eng/openspec.md)**: run OpenSpec changes through your flow<br>
→ **[Slash commands](docs/eng/slash-commands.md)**: drive PipeSpec from Claude Code, Codex, Qwen Code, Cursor<br>
→ **[Hub](docs/eng/hub.md)**: connect default agents or agents from git with `pipespec hub`<br>
→ **[Default agents](agents/README.md)**: proposer, implementer, verifier, reviewer<br>
→ **[Decisions](docs/eng/decisions.md)**: what's decided and what's still open<br>
→ **[Contributing](CONTRIBUTING.md)**: build, test, commit rules, releases

🇷🇺 Документация на русском: [docs/ru](docs/ru/config.md).

## Status

PipeSpec is an early MVP. What works today and what's next:

- [x] `init`, `flow validate`, `run`, `approve`, `reject`, `status`, `trace`, `archive`
- [x] `pipeline` mode with retries, `on_fail` returns, timeouts and escalation
- [x] `shell`, `judge` and `human` gates
- [x] Agent bus over MCP: `ask` earlier stages, typed messages in files
- [x] Review human gates and agent permission requests right in the terminal
- [x] OpenSpec changes run as tasks: `pipespec change`
- [x] `pipespec hub`: default agents and agents from git, with a safety scan
- [x] `pipespec agent new`: create an agent on any CLI or straight on an OpenAI-compatible API
- [x] `/pipe:` slash commands: run, approve and change the flow from your AI chat
- [x] Claude Code, Codex and script adapters
- [x] One binary for Linux, macOS and Windows; install script with checksum check
- [x] English CLI output and docs, Russian docs alongside
- [ ] GigaCode adapter
- [ ] Full agent isolation (own config dir per CLI)
- [ ] `orchestrated` mode: a lead agent routes tasks within the same rails
- [ ] Named pipelines per task type
- [ ] `pipespec watch` daemon and TUI dashboard

## Contributing

Issues and ideas are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) for how to build, test and name commits.
