# PipeSpec

PipeSpec ведёт задачу через цепочку ИИ-агентов, которую заранее спроектировал человек.

Каждый этап выполняет свой изолированный агент. В конце этапа стоит гейт: команда, судья по чек-листу или человек. Если гейт не пройден, задача повторяется, возвращается на шаг назад или уходит к человеку. Всё, что происходит, записывается в папку задачи.

> OpenSpec описывает, **что** строить. PipeSpec описывает, **как** задача проходит через агентов до состояния «готово».

Методология называется **APD — Agent Pipeline Development**.

## Установка

PipeSpec — один статический бинарь без зависимостей.

**Через Go** (нужен Go 1.25+):

```bash
go install github.com/AaronDeluna/pipespec/cmd/pipespec@master
```

Бинарь ляжет в `~/go/bin`. Если после установки `pipespec` не находится (`command not found`), добавь эту папку в `PATH` (для zsh):

```bash
echo 'export PATH="$HOME/go/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc
```

Для bash — то же самое, но в `~/.bashrc`. Проверка: `pipespec --version`.

**Готовым бинарём:** скачай его под свою платформу и положи в любую папку из `PATH`.

**Из исходников** (сеть не нужна, зависимости лежат в `vendor/`):

```bash
make build        # → bin/pipespec
make release      # бинари под все платформы + SHA256SUMS → dist/
```

Удобный алиас: `alias pspec=pipespec` (не `ps` — это системная команда).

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
