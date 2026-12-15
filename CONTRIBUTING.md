# Contributing to PipeSpec

## Build and test

```bash
make build     # bin/pipespec
make test      # all tests, no network, no LLM
make vet
make vendor    # after changing dependencies
```

Dependencies live in `vendor/` so the project builds in an air-gapped network. Add a new dependency only when there is no way around it.

## Layout

```
cmd/pipespec/       entry point
internal/
  cli/              commands: parse flags, call the packages below
  flow/             pipespec.yaml: parsing and validate
  agent/            the agent folder
  runner/           moves a task through the steps
  gate/             shell and judge gates
  adapter/          starts CLIs: claude, codex, script
  task/             the task folder and status.yaml
  trace/            trace.jsonl
  bus/              agent messages and the MCP server
  scaffold/         init templates (go:embed)
docs/
  eng/              documentation in English
  ru/               the same in Russian
```

Rules:

- The runner knows nothing about specific CLIs. Everything CLI-specific goes into an adapter.
- Task state changes only through `task.Apply`. It also writes the event to `trace.jsonl`.
- PipeSpec itself never goes to the network.
- Code, CLI output, prompts and templates are in English.
- Docs exist in two languages. When you change `docs/eng`, update `docs/ru` too.

The runner's integration tests (`internal/runner/runner_test.go`) use a fake adapter that writes `handoff.md` instead of an LLM. Cover new runner behavior there.

## Commits

One line: `<type>: <what was done>`. English, imperative mood, no trailing period.

| Type | When |
|---|---|
| `feat` | new functionality |
| `fix` | a bug fix |
| `docs` | documentation |
| `refactor` | a change that does not alter behavior |
| `test` | tests |
| `chore` | everything else: build, dependencies, configs |

```
feat: add judge gate
fix: keep retry counter after reject
chore: vendor dependencies
```

No trailers like `Co-Authored-By` or "Generated with …".

## Branches

The main branch is `master`. Work happens in `<type>/<short-kebab-name>` branches:

```
feat/gigacode-adapter
fix/retry-counter
docs/bus-limits
```

## Release

```bash
git tag v0.1.0
git push origin v0.1.0
```

GitHub Actions runs the tests, builds binaries for every platform with `SHA256SUMS` and publishes the release. `install.sh` picks up the new version right away.
