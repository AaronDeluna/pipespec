# Адаптеры агентов

Адаптер знает, как запустить конкретный CLI в headless-режиме: как передать промт, подключить папку агента и шину, и как прочитать ответ и расход токенов. Раннер от конкретного CLI не зависит.

| runtime | CLI | Статус |
|---|---|---|
| `claude` | Claude Code | работает |
| `codex` | OpenAI Codex CLI | работает, изоляция конфига неполная |
| `qwen` | Qwen Code | работает, проверен на фейковом бинаре |
| `gigacode` | GigaCode (форк Qwen Code) | тот же адаптер, что `qwen` |
| `script` | исполняемый файл в папке агента | работает |

Бинарь ищется в `PIPESPEC_<RUNTIME>_BIN` (например, `PIPESPEC_GIGACODE_BIN`), потом в `PATH`, потом в `~/.local/bin`.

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

## qwen и gigacode

GigaCode — форк Qwen Code: те же флаги, те же события. Один адаптер на оба, отличается только бинарь.

Запуск: `<бинарь> --output-format stream-json --approval-mode yolo <промт>`.

- `AGENT.md` → `--append-system-prompt`.
- `settings.json` в папке агента → модель, в формате самого Qwen: `{"model": {"name": "..."}}`, передаётся как `-m`.
- `mcp.json` → свои MCP-серверы агента. Разрешены только они и шина (`--allowed-mcp-server-names`).

**Режим подтверждений — yolo.** В headless-режиме подтвердить действие некому, поэтому выполняется всё. Что считать готовым, решают гейты.

**Ограничение изоляции.** У этих CLI нет флага для папки конфига, поэтому остальное (авторизация, провайдеры, хуки) берётся из `~/.qwen/settings.json` или `~/.gigacode/settings.json`. `init` и `settings` читают оттуда только названия моделей, ключи не трогают.

**Если API всё время падает** (нет кредитов, лимиты), Qwen Code повторяет запрос бесконечно. Задай шагу `timeout:`, иначе он будет ждать вечно.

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
