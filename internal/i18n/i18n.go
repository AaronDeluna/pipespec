// Package i18n translates what PipeSpec prints to the person at the terminal.
// The English text is the key: code keeps its English format strings and
// passes them through T, so a missing translation falls back to English.
package i18n

// T returns en in the language lang ("en" or "ru").
func T(lang, en string) string {
	if lang == "ru" {
		if s, ok := ru[en]; ok {
			return s
		}
	}
	return en
}

var ru = map[string]string{
	// runner
	"↻ resuming after escalation: %s\n":                                    "↻ продолжаю после эскалации: %s\n",
	"✓ task %s done\n":                                                     "✓ задача %s готова\n",
	"⏸ step %d (%s) waits for approval: pipespec approve %s\n":             "⏸ шаг %d (%s) ждёт апрува: pipespec approve %s\n",
	"✗ escalated: %s\n  fix it and run again: %s\n":                        "✗ нужен человек: %s\n  исправь и запусти снова: %s\n",
	"✓ approved, task %s done\n":                                           "✓ принято, задача %s готова\n",
	"✓ approved. Next: pipespec run %s\n":                                  "✓ принято. Дальше: pipespec run %s\n",
	"✓ rejected. Next: pipespec run %s\n":                                  "✓ возвращено. Дальше: pipespec run %s\n",
	"● task %s created: %s\n":                                              "● задача %s создана: %s\n",
	"→ step %d/%d %s (attempt %d, continues after a stop)\n":               "→ шаг %d/%d %s (попытка %d, продолжение после остановки)\n",
	"→ step %d/%d %s: the agent had finished, checking its result again\n": "→ шаг %d/%d %s: агент уже закончил, заново проверяю результат\n",
	"→ step %d/%d %s (attempt %d)\n":                                       "→ шаг %d/%d %s (попытка %d)\n",
	"  gate: waiting for a human\n":                                        "  гейт: ждёт человека\n",
	"  gate: %s\n":                                                         "  гейт: %s\n",
	"  gate: judge by %s\n":                                                "  гейт: судья по %s\n",
	"  ↻ retry (%d of %d)\n":                                               "  ↻ повтор (%d из %d)\n",
	"  ← returned to step %d %s\n":                                         "  ← возврат на шаг %d %s\n",
	"%s is working":                                                        "%s работает",
	"%s interrupted":                                                       "%s прерван",
	"%s timed out":                                                         "%s не уложился во время",
	"%s did not start":                                                     "%s не запустился",
	"%s failed":                                                            "%s упал",
	"%s finished without handoff.md":                                       "%s закончил без handoff.md",
	"%s finished":                                                          "%s закончил",
	"checking: %s":                                                         "проверка: %s",
	"the judge is reading %s":                                              "судья читает %s",
	"◦ read":                                                               "◦ читает",
	"log: %s":                                                              "лог: %s",
	"no new actions for %s":                                                "без новых действий %s, думает или пишет",
	"  (+%d lines)":                                                        "  (+%d стр.)",
	"step %s exceeded timeout %s":                                          "шаг %s превысил таймаут %s",
	"agent %s failed to start: %v":                                         "агент %s не запустился: %v",
	"the gate of step %s could not run: %v":                                "гейт шага %s не смог запуститься: %v",
	"step %s failed: %s":                                                   "шаг %s не прошёл: %s",
	"step %s already returned the task to %s %d times":                     "шаг %s уже вернул задачу на %s раз: %d",

	"\n⏹ stopped. Continue from the same step: %s\n": "\n⏹ остановлено. Продолжить с того же шага: %s\n",

	// task states
	"running": "в работе",
	"waiting for approval (pipespec approve / reject)": "ждёт апрува (pipespec approve / reject)",
	"escalated, needs a human":                         "нужен человек",
	"done":                                             "готово",

	// run
	"skip %s: escalated, fix it and run: pipespec run %s\n":                 "пропуск %s: нужен человек, исправь и запусти: pipespec run %s\n",
	"Nothing to run. Start a task: pipespec run <task-id> --from ticket.md": "Запускать нечего. Начни задачу: pipespec run <task-id> --from ticket.md",
	"or put a task.md into pipespec/tasks/<task-id>/ and run again.":        "или положи task.md в pipespec/tasks/<task-id>/ и запусти снова.",
	"Tasks to run: %s\n": "Задачи к запуску: %s\n",

	// status
	"Task:     %s\n":                  "Задача:     %s\n",
	"State:    %s\n":                  "Состояние:  %s\n",
	"Step:     %d (%s), attempt %d\n": "Шаг:        %d (%s), попытка %d\n",
	"Reason:   %s\n":                  "Причина:    %s\n",
	"Feedback: %s\n":                  "Замечания:  %s\n",
	"Folder:   %s\n":                  "Папка:      %s\n",
	"Updated:  %s\n":                  "Обновлено:  %s\n",
	"No active tasks. Start one: pipespec run <task-id> --from ticket.md": "Активных задач нет. Начни: pipespec run <task-id> --from ticket.md",
	"%-14s step %d %-12s %s\n":                     "%-14s шаг %d %-12s %s\n",
	"%-14s %-19s new, starts with: pipespec run\n": "%-14s %-19s новая, запуск: pipespec run\n",

	// change
	"%s is already done (the task is archived). Archive the change: openspec archive %s\n": "%s уже готов (задача в архиве). Заархивируй чейндж: openspec archive %s\n",
	"Run this change?":                  "Запустить этот чейндж?",
	"Run %d changes one after another?": "Запустить по очереди чейнджей: %d?",
	"Cancelled, nothing started.":       "Отменено, ничего не запущено.",
	"✓ change %s is done. Archive it in OpenSpec: openspec archive %s\n": "✓ чейндж %s готов. Заархивируй его в OpenSpec: openspec archive %s\n",
	"\nStopped: %s is not done, the next changes may build on it.\n":     "\nОстановлено: %s не готов, следующие чейнджи могут на него опираться.\n",
	"Not started: %s. Run them anyway: pipespec change --keep-going\n":   "Не запущены: %s. Запустить всё равно: pipespec change --keep-going\n",
	"skip %s: %s\n":                                 "пропуск %s: %s\n",
	"the name cannot be a task id, skipped":         "имя не годится как id задачи, пропущен",
	"escalated, fix it and run: pipespec change %s": "нужен человек, исправь и запусти: pipespec change %s",
	"already done (the task is archived). Archive the change: openspec archive %s": "уже готов (задача в архиве). Заархивируй чейндж: openspec archive %s",
	"no such change in %s": "нет такого чейнджа в %s",
	"No OpenSpec changes to run. Create one with OpenSpec, then: pipespec change <name>": "Нет чейнджей OpenSpec к запуску. Создай чейндж в OpenSpec, потом: pipespec change <name>",
	"OpenSpec changes to run, in this order:":                                            "Чейнджи OpenSpec к запуску, по порядку:",
	"new":              "новый",
	"step %d (%s), %s": "шаг %d (%s), %s",
	"\nSummary:":       "\nИтог:",

	// human gate review
	"Step %d (%s) is done and waits for your review.\n": "Шаг %d (%s) закончен и ждёт твоей проверки.\n",
	"Result: %s\n\n": "Результат: %s\n\n",
	"Accept? [y] accept  [n] send back with a note  [l] decide later: ": "Принять? [y] принять  [n] вернуть с замечанием  [l] решить позже: ",
	"✓ accepted": "✓ принято",
	"What should be fixed? (the agent gets this): ":             "Что исправить? (это получит агент): ",
	"  a note is required, the agent needs to know what to fix": "  нужно замечание: агенту надо знать, что исправить",
	"What should be fixed? ":                                    "Что исправить? ",
	"⏸ left waiting. Later: pipespec run %s\n":                  "⏸ оставлено ждать. Позже: pipespec run %s\n",
	"↩ sent back with your note":                                "↩ возвращено с твоим замечанием",
	"  type y, n or l":                                          "  введи y, n или l",
	"(cannot read the result: %v)\n":                            "(не удалось прочитать результат: %v)\n",
	"  … %d more lines in the file\n":                           "  … ещё строк в файле: %d\n",

	// permission questions
	"\n⚠ %s wants to use %s:\n": "\n⚠ %s просит разрешение на %s:\n",
	"    why: %s\n":             "    зачем: %s\n",
	"    the agent says: %s\n":  "    агент пишет: %s\n",
	"  [y] allow once  [a] allow this exact action for the run  [n] deny: ": "  [y] разрешить один раз  [a] разрешать это действие до конца прогона  [n] запретить: ",
	"  type y, a or n: ":                       "  введи y, a или n: ",
	"  Why? (optional, the agent gets this): ": "  Почему? (необязательно, это получит агент): ",
	"  ✓ %s allowed again: %s\n":               "  ✓ %s снова разрешён: %s\n",
}
