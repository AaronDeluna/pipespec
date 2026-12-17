# OpenSpec

[OpenSpec](https://github.com/Fission-AI/OpenSpec) описывает, **что** строить: чейндж с предложением, задачами и дельтами спек. PipeSpec описывает, **как** задача доходит до «готово»: агенты и гейты. Если подключить OpenSpec, каждый его чейндж едет по твоему флоу как задача.

PipeSpec читает файлы OpenSpec сам, CLI `openspec` для этого не нужен.

## Подключить

`pipespec init` находит папку `openspec/` в проекте и спрашивает, подключить ли её. В проекте, где PipeSpec уже есть:

```bash
pipespec settings                          # в меню есть пункт OpenSpec
pipespec settings --openspec openspec      # то же без меню
pipespec settings --openspec none          # отключить
```

OpenSpec в другой папке: `pipespec init --openspec docs/openspec`. В любом случае это одна строка в `pipespec.yaml`:

```yaml
openspec: openspec   # путь от корня проекта
```

## Запустить

```bash
pipespec change add-login                  # один чейндж
pipespec change                            # все активные чейнджи
```

**Один чейндж.** Id задачи — имя чейнджа. Описание задачи (`task.md`) собирается из `proposal.md`, `design.md`, `tasks.md` и всех дельт спек из `specs/`. Агентам говорится выполнить каждое требование и сценарий и отмечать пункты `tasks.md` по мере готовности. Повторный запуск той же команды продолжает задачу с места остановки.

**Все чейнджи.** PipeSpec показывает активные чейнджи (без `changes/archive/`) и спрашивает перед стартом:

```text
OpenSpec changes to run, in this order:
  1. add-login                    new
  2. add-logout                   step 2 (developer), running
Run 2 changes one after another? [y/N]
```

- Чейнджи идут по очереди, в порядке имён. Они могут трогать одни и те же файлы, поэтому параллельно не запускаются.
- Запуск останавливается на первом чейндже, который не дошёл до «готово»: следующие могут от него зависеть. `--keep-going` прогоняет остальные всё равно, в конце печатается сводка.
- Готовые чейнджи и эскалированные задачи пропускаются. Эскалированный почини и запусти по имени.
- `--yes` не спрашивает подтверждение, `--no-input` не спрашивает вообще ничего (для CI).

## Когда чейндж готов

Задача как обычно уезжает в `pipespec/tasks/archive/`. Сам чейндж OpenSpec PipeSpec не архивирует: при этом дельты вливаются в спеки, и это решение человека. PipeSpec печатает команду:

```bash
openspec archive add-login
```

## Что проверяется

`pipespec flow validate` выдаёт ошибку, если `openspec:` указывает на папку без `changes/`.
