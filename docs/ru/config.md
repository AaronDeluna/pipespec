# Формат pipespec.yaml

Весь конфиг проекта — один файл `pipespec/pipespec.yaml`. В нём три блока: рантайм по умолчанию, агенты и флоу.

```yaml
runtime: claude

agents:
  analyst:
    description: Разбирает задачу, пишет план
  reviewer:
    description: Проверяет диф по правилам MR
    runtime: codex          # свой рантайм для одного агента

flows:
  pipeline:
    - analyst
    - reviewer:
        gate: ./gradlew test
```

## runtime

Какой CLI запускает агентов, если у агента не указан свой. Варианты: `claude`, `codex`, `qwen`, `gigacode`, `api`, `script`. Подробнее — в [adapters.md](adapters.md).

## lang

Язык текстов агентов, которые генерирует PipeSpec: `en` (по умолчанию) или `ru`. Задаётся в `init`, меняется через `pipespec settings`.

## api

Только для рантайма `api`: OpenAI-совместимый эндпоинт для агентов и судьи. `base_url`, `api_key_env` (переменная с ключом, не сам ключ) и `model`. Подробнее — в [adapters.md](adapters.md#api).

## openspec

Папка OpenSpec, путь от корня проекта. Необязательно: если указана, чейнджи OpenSpec запускаются задачами через `pipespec change`. Подробнее — в [openspec.md](openspec.md).

## Поменять настройки потом

```bash
pipespec settings                       # меню: язык, CLI агентов, модель, OpenSpec
pipespec settings --model gpt-6-luna    # то же без меню
```

- **CLI агентов** меняет `runtime:` и создаёт родной конфиг нового CLI у всех агентов без своего `runtime:`.
- **Модель** записывается в родной конфиг этих агентов (`settings.json` или `config.toml`).
- **Язык** меняет `lang:`, переводит строки `pipespec.yaml`, которые написал init, и переводит `AGENT.md` и чек-листы, только если ты их не правил. Изменённые файлы не трогает и перечисляет.

Без терминала `pipespec settings` просто печатает текущие настройки.

## agents

Каждый агент — это папка `pipespec/agents/<имя>/` и запись здесь. Они должны совпадать: `flow validate` ругается на папку без записи и на запись без папки.

| Ключ | Что значит |
|---|---|
| `description` | Коротко, чем агент занимается |
| `runtime` | Свой рантайм вместо рантайма по умолчанию |
| `source` | Откуда агент: `default` или `<репозиторий>@<коммит>`. Пишет [`pipespec hub`](hub.md); у своих агентов его нет |

Модель, разрешения и MCP-серверы здесь не задаются: они лежат в нативном конфиге CLI в папке агента (например, `settings.json` у Claude Code).

### Скиллы

Скиллы кладутся в `agents/<имя>/skills/<скилл>/SKILL.md` в обычном формате: front matter с `name` и `description`, дальше инструкции. Скиллы из [superpowers](https://github.com/obra/superpowers) или коллекции Anthropic подходят как есть.

PipeSpec дописывает к инструкциям агента оглавление: имя каждого скилла, его описание и путь к SKILL.md. Агент читает скилл, когда описание подходит к работе, поэтому одни и те же скиллы работают в любом рантайме: Claude Code, Codex, Qwen Code, GigaCode и `api`. Агент видит только свои скиллы. `flow validate` падает на SKILL.md без описания.

## flows

Под `flows` ровно один блок: `pipeline` или `orchestrated`.

### pipeline

Список шагов. Каждый шаг выполняет один агент, шаги идут по порядку.

Короткая запись — просто имя агента:

```yaml
pipeline:
  - analyst
  - developer
```

Полная запись — с настройками:

```yaml
pipeline:
  - developer:
      gate: ./gradlew test --tests "$TEST"
      retry: 3
      timeout: 30m
      on_fail: analyst
```

| Ключ | Что значит | По умолчанию |
|---|---|---|
| `gate` | Проверка в конце шага, см. ниже | нет проверки |
| `retry` | Сколько раз повторить шаг после неудачи | 0 |
| `on_fail` | Куда вернуть задачу, когда повторы кончились | эскалация к человеку |
| `timeout` | Сколько ждать агента: `90s`, `30m`, `2h` | без ограничения |

### Гейты

```yaml
gate: human                                # ждать `pipespec approve`
gate: ./gradlew test                       # любая другая строка — shell-команда, пройдено при коде 0
gate: { judge: checklists/review.md }      # LLM-судья проверяет по чек-листу
gate: { judge: checklists/review.md, runtime: claude }   # судья на конкретном рантайме
```

Shell-команда выполняется в корне проекта. Ей доступны переменные `PIPESPEC_*` (см. [how-it-works.md](how-it-works.md#переменные-окружения)).

Путь к чек-листу считается от папки `pipespec/`. Судья отвечает `PASS` или `FAIL: причина` последней строкой.

Шаг без гейта проходит, как только агент закончил и оставил `handoff.md`. `flow validate` предупреждает о таких шагах: пайплайн без проверок — это то, от чего PipeSpec должен уберечь.

### orchestrated

```yaml
flows:
  orchestrated:
    orchestrator: lead
    delegates: [analyst, developer, reviewer]   # не указано → все агенты
    limits:
      max_steps: 20
```

Маршрут выбирает агент-оркестратор. Формат уже проверяется, но **исполнение пока не реализовано**: `pipespec run` для такого флоу вернёт ошибку.

## Что проверяет `pipespec flow validate`

Ошибки (флоу не запустится):

- папка агента без записи в `agents` и наоборот;
- под `flows` нет блока или указаны оба;
- шаг ссылается на неизвестного агента;
- нет адаптера для рантайма;
- `on_fail` указывает на агента, которого нет в pipeline, или на сам шаг;
- чек-лист судьи не найден;
- `openspec:` указывает на папку без `changes/`.

Предупреждения:

- шаг без гейта;
- оркестратор без `limits.max_steps`;
- у агента нет `AGENT.md`.

Опечатки в ключах (`retries` вместо `retry`) — тоже ошибка, с номером строки.
