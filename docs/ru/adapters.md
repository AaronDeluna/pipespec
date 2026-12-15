# Адаптеры агентов

Адаптер знает, как запустить конкретный CLI в headless-режиме: как передать промт, подключить папку агента и шину, и как прочитать ответ и расход токенов. Раннер от конкретного CLI не зависит.

| runtime | CLI | Статус |
|---|---|---|
| `claude` | Claude Code | работает |
| `codex` | OpenAI Codex CLI | работает, изоляция конфига неполная |
| `script` | исполняемый файл в папке агента | работает |
| `gigacode` | GigaCode | **нет** — ждёт переноса логики из Java-раннера |

Путь к бинарю можно переопределить: `PIPESPEC_CLAUDE_BIN`, `PIPESPEC_CODEX_BIN`.

## claude

Запуск: `claude -p --output-format stream-json --verbose --strict-mcp-config`, промт через stdin.

Из папки агента берётся:

| Файл | Флаг |
|---|---|
| `AGENT.md` | `--append-system-prompt-file` |
| `settings.json` | `--settings` — модель, разрешения, хуки |
| `mcp.json` | `--mcp-config` — свои MCP-серверы агента |

MCP строгий: агент видит только свой `mcp.json` и шину.

В headless-режиме агент сам не может спросить разрешения. Когда у `pipespec run` есть терминал, действия, не разрешённые в `settings.json`, приходят к тебе (см. [разрешения агентов](how-it-works.md#разрешения-агентов)). Частые безопасные действия разреши заранее:

```json
{
  "model": "sonnet",
  "permissions": {
    "allow": ["Read", "Edit", "Write", "Glob", "Grep", "Bash(./gradlew:*)"],
    "defaultMode": "acceptEdits"
  }
}
```

**Ограничение изоляции.** Claude Code всё ещё подхватывает пользовательские настройки, скиллы и хуки из `~/.claude`. Полная изоляция через `CLAUDE_CONFIG_DIR` может сломать авторизацию по подписке, поэтому пока не включена. Это открытый вопрос, см. [decisions.md](decisions.md).

## codex

Запуск: `codex exec --json --sandbox workspace-write --cd <проект> -`, промт через stdin.

У Codex нет флага для системного промта, поэтому `AGENT.md` подставляется в начало промта. Шина подключается через `-c mcp_servers.pipespec...`.

**Настройки агента.** Codex хранит авторизацию в `CODEX_HOME`, поэтому агент стартует с твоего `~/.codex/config.toml`. Своё для агента клади в `agents/<имя>/config.toml`, каждая строка верхнего уровня передаётся как `-c key=value`:

```toml
model = "gpt-6-luna"
model_reasoning_effort = "low"
```

Таблицы (`[section]`) там не поддерживаются, но ключи через точку работают. Например, Maven пишет в `~/.m2`, а песочница `workspace-write` это запрещает:

```toml
sandbox_workspace_write.writable_roots = ["/Users/you/.m2"]
```

## script

Запускает `agents/<имя>/run` (на Windows `run.cmd`). Промт приходит на stdin, переменные `PIPESPEC_*` — в окружении. Скрипт обязан записать `$PIPESPEC_HANDOFF`. Его stdout считается ответом.

Зачем он нужен:

- детерминированные шаги без LLM: генератор, форматтер, миграция по шаблону;
- прогнать флоу целиком, не тратя токены (`pipespec init --runtime script`).

Судью на `script` запустить нельзя: у судьи нет папки со скриптом.

## Как добавить адаптер

1. Реализуй интерфейс `adapter.Adapter` в `internal/adapter/<имя>.go`: один метод `Run(ctx, Request) (Result, error)`.
2. Запусти процесс через `execute` — он пишет лог и правильно обрабатывает таймаут.
3. Зарегистрируй в `init()` в `adapter.go`.
4. Добавь тест на разбор вывода CLI, как в `adapter_test.go`.
