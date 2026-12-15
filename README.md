# PipeSpec

PipeSpec ведёт задачу через цепочку ИИ-агентов, которую заранее спроектировал человек.

Каждый этап выполняет свой изолированный агент. В конце этапа стоит гейт: команда, судья по чек-листу или человек. Если гейт не пройден, задача повторяется, возвращается на шаг назад или уходит к человеку. Всё, что происходит, записывается в папку задачи.

> OpenSpec описывает, **что** строить. PipeSpec описывает, **как** задача проходит через агентов до состояния «готово».

Методология называется **APD — Agent Pipeline Development**.

## Установка

PipeSpec — один бинарь без зависимостей: ни Go, ни Node, ни Python не нужны.

**macOS и Linux — одной командой:**

```bash
curl -fsSL https://raw.githubusercontent.com/AaronDeluna/pipespec/master/install.sh | sh
```

Скрипт скачает бинарь последнего релиза под твою систему, сверит SHA256 и положит его в `~/.local/bin`. Если этой папки нет в `PATH`, он подскажет, как её добавить.

Настройки скрипта:

| Переменная | Зачем |
|---|---|
| `PIPESPEC_VERSION=v0.1.0` | поставить конкретную версию |
| `PIPESPEC_INSTALL_DIR=/usr/local/bin` | поставить в другую папку |
| `PIPESPEC_BASE_URL=https://nexus.corp/pipespec` | качать с внутреннего зеркала |

**Windows и закрытый контур — вручную.** На странице [Releases](https://github.com/AaronDeluna/pipespec/releases) скачай `pipespec-<os>-<arch>` и `SHA256SUMS`, сверь сумму и положи бинарь в любую папку из `PATH`. На Windows переименуй его в `pipespec.exe`.

**Через Go** (если он есть, нужен 1.25+):

```bash
go install github.com/AaronDeluna/pipespec/cmd/pipespec@latest
```

Бинарь ляжет в `~/go/bin`. Если `pipespec` не находится, добавь папку в `PATH`:

```bash
echo 'export PATH="$HOME/go/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc
```

**Из исходников** (сеть не нужна, зависимости лежат в `vendor/`):

```bash
make build        # → bin/pipespec
make release      # бинари под все платформы + SHA256SUMS → dist/
```

Проверка: `pipespec --version`. Удобный алиас: `alias pspec=pipespec` (не `ps` — это системная команда).

## Быстрый старт

```bash
pipespec init                          # создаёт pipespec/ с примером флоу
pipespec flow validate                 # проверяет конфиг и папки агентов
pipespec run PVATF-123 --from ticket.md
```

Задача пойдёт по шагам. Если шаг ждёт человека:

```bash
pipespec approve PVATF-123             # принять
pipespec reject PVATF-123 -m "причина" # вернуть агенту с замечанием
pipespec run PVATF-123                 # продолжить
```

Посмотреть, что происходит:

```bash
pipespec status PVATF-123              # где задача сейчас
pipespec trace PVATF-123               # вся история: шаги, гейты, токены
```

Попробовать без LLM: `pipespec init --runtime script`. Агенты будут скриптами-заглушками.

## Как выглядит флоу

```yaml
runtime: claude

agents:
  analyst:   { description: Разбирает задачу и пишет план }
  developer: { description: Пишет код по плану }
  reviewer:  { description: Проверяет результат }

flows:
  pipeline:
    - analyst:
        gate: human                       # ждать апрува человека
    - developer:
        gate: ./gradlew test              # пройдено, если команда вернула 0
        retry: 3
    - reviewer:
        gate: { judge: checklists/review.md }
        on_fail: developer                # не принято → назад разработчику
```

## Документация

- [Формат pipespec.yaml](docs/config.md)
- [Как идёт задача](docs/how-it-works.md): шаги, ретраи, возвраты, папка задачи, шина
- [Адаптеры агентов](docs/adapters.md): Claude Code, Codex, script
- [Принятые решения и открытые вопросы](docs/decisions.md)
- [Как участвовать в разработке](CONTRIBUTING.md)
