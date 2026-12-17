# Хаб: готовые агенты

`pipespec hub` подключает агентов, которых ты не писал сам: дефолтных, которые вшиты в бинарь, и агентов из любого git-репозитория.

```bash
pipespec hub                                          # меню
pipespec hub add verifier                             # дефолтный агент
pipespec hub add git@github.com:team/agents.git qa    # агент из git
pipespec hub remove verifier
```

## Меню

```text
? PipeSpec hub · ✓ connected
 > ●   proposer       connect · Turns a ticket into an OpenSpec change
   ○ ✓ verifier       Checks the code against every scenario of the change
   ○ • reviewer       the name is taken by another agent of yours
   ○ ✓ analyst        Breaks the task down and writes the plan
   ○ + Add an agent from git…
   ○ Exit
```

- `✓` — агент подключён. `•` — у тебя есть свой агент с таким именем; если выбрать, хаб предложит заменить.
- Выбери дефолтного агента — он подключится. Выбери подключённого — можно поменять модель или отключить.
- Без терминала `pipespec hub` печатает список.

Дефолтные агенты: **proposer**, **implementer**, **verifier**, **reviewer**. Что делает каждый и готовые флоу для них — в [agents/README.md](../../agents/README.md).

## Что происходит при подключении

1. Папка агента копируется в `pipespec/agents/<имя>/`.
2. Агент добавляется в `agents:` в `pipespec.yaml` со строкой `source:`: `default` или `<репозиторий>@<коммит>`.
3. Создаётся нативный конфиг CLI проекта с моделью проекта.

Флоу не меняется: ставь агента во `flows` сам. Отключение удаляет папку и запись и не сработает, пока флоу использует агента. Своих агентов (без `source:`) хаб никогда не удаляет.

## Агенты из git

В репозитории каждый агент лежит в `agents/<имя>/` с `AGENT.md` (или `<имя>/AGENT.md` в корне). Первое предложение `AGENT.md` становится описанием.

- PipeSpec запускает твой `git`, поэтому работают твои ключи: приватный репозиторий подтянется, если у тебя есть доступ. Без доступа будет сообщение «cannot access the repository: check the address and that you have access to it».
- Агент закрепляется на коммите, с которого его поставили (`source:`), и сам не меняется.
- Перед подключением PipeSpec показывает файлы агента и отмечает, на что посмотреть: исполняемые файлы и скрипты, скачивание и запуск кода, сеть, URL, удаление файлов, чтение ключей и секретов, хуки CLI, MCP-серверы, широкие разрешения и текст, который пытается отговорить проверку. Файлы только читаются, ничего не запускается.
- Если есть находки, в меню по умолчанию «нет», а `pipespec hub add` требует `--yes`.

Проверка — это список того, что стоит прочитать, а не гарантия. Гейты и скрипты агента выполняются на твоей машине.

## Свой агент

`pipespec agent new` (или «+ Create a new agent…» в меню хаба) спрашивает имя, строку описания, с чего начать инструкции (пустая схема или копия дефолтного агента), кто запускает агента (любой CLI или `api` для OpenAI-совместимого эндпоинта), модель и ставить ли его в конец пайплайна. Флаги отвечают заранее:

```bash
pipespec agent new test-writer --description "Writes unit tests" --runtime codex --model gpt-6-luna
pipespec agent new checker --runtime api --api-url https://llm.corp/v1 --api-key-env CORP_KEY \
    --model corp-pro --api-tools read --flow
```

Пустая схема — та же, что у дефолтных агентов: роль, где ты, вход, шаги, правила, формат handoff, критерий «готово». Заполни места в `<угловых скобках>`.
