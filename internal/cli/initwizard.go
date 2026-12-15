package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/AaronDeluna/pipespec/internal/scaffold"
)

// texts of the init wizard in both languages; the first question is asked
// in English, the rest in the language just chosen.
var initText = map[string]map[string]string{
	"en": {
		"runtime":      "Which agent CLI will run your agents?",
		"model":        "Default model for the agents",
		"model.other":  "Model name:",
		"setup":        "How to set up pipespec/?",
		"setup.ex":     "Example flow",
		"setup.exHint": "analyst → developer → reviewer, ready to run",
		"setup.empty":  "Empty",
		"setup.emHint": "only a commented pipespec.yaml, you fill it in",
		"cli.default":  "CLI default",
		"cli.defHint":  "whatever your CLI config says",
		"other":        "Other…",
		"otherHint":    "type a model name",
		"script.hint":  "a shell script, no LLM: to try PipeSpec for free",
		"done":         "PipeSpec is set up in",
		"next":         "Next steps:",
		"n.flow":       "Look at the flow:",
		"n.validate":   "Check it:",
		"n.run":        "Run a task:",
		"n.agents":     "Add agents: a folder agents/<name>/ with AGENT.md, and a line in",
		"n.flowfill":   "Describe the flow in",
	},
	"ru": {
		"runtime":      "Какой CLI будет запускать агентов?",
		"model":        "Модель агентов по умолчанию",
		"model.other":  "Название модели:",
		"setup":        "Как настроить pipespec/?",
		"setup.ex":     "Пример флоу",
		"setup.exHint": "analyst → developer → reviewer, можно сразу запускать",
		"setup.empty":  "Пустой",
		"setup.emHint": "только pipespec.yaml с подсказками, заполняешь сам",
		"cli.default":  "Как в CLI",
		"cli.defHint":  "модель из твоего конфига CLI",
		"other":        "Другая…",
		"otherHint":    "ввести название",
		"script.hint":  "shell-скрипт без LLM: попробовать PipeSpec бесплатно",
		"done":         "PipeSpec настроен в",
		"next":         "Дальше:",
		"n.flow":       "Посмотри флоу:",
		"n.validate":   "Проверь:",
		"n.run":        "Запусти задачу:",
		"n.agents":     "Добавь агентов: папка agents/<имя>/ с AGENT.md и строка в",
		"n.flowfill":   "Опиши флоу в",
	},
}

// welcome prints the init banner.
func welcome(t *tui) {
	logo := []string{
		"            ",
		" ▐█▌─▶▐█▌─▶▐█▌",
		"            ",
	}
	text := []string{
		t.s.bold("Welcome to PipeSpec"),
		t.s.dim("You design the flow, isolated agents run it"),
		"",
	}
	for i := range logo {
		fmt.Fprintf(t.out, "%s   %s\n", t.s.cyan(logo[i]), text[i])
	}
	fmt.Fprintln(t.out, "This setup will configure:")
	for _, l := range []string{"language of agent instructions", "agent CLI and its model", "an example flow, or an empty one"} {
		fmt.Fprintln(t.out, t.s.dim("  • "+l))
	}
	fmt.Fprintln(t.out)
}

// askInit fills the options that flags did not set.
func askInit(t *tui, o *scaffold.Options, ask map[string]bool) error {
	welcome(t)
	if ask["lang"] {
		langs := []choice{{Label: "English", Value: "en"}, {Label: "Русский", Value: "ru"}}
		i, err := t.selectOne("Language / Язык", langs, 0)
		if err != nil {
			return err
		}
		o.Lang = langs[i].Value
	}
	tx := initText[o.Lang]

	if ask["runtime"] {
		rts := []choice{
			{Label: "Claude Code", Hint: "claude", Value: "claude"},
			{Label: "Codex", Hint: "codex", Value: "codex"},
			{Label: "Script", Hint: tx["script.hint"], Value: "script"},
		}
		i, err := t.selectOne(tx["runtime"], rts, 0)
		if err != nil {
			return err
		}
		o.Runtime = rts[i].Value
	}

	if ask["model"] && o.Runtime != "script" {
		models := append(modelChoices(o.Runtime), choice{Label: tx["cli.default"], Hint: tx["cli.defHint"]})
		models = append(models, choice{Label: tx["other"], Hint: tx["otherHint"], Value: "\x00other"})
		i, err := t.selectOne(tx["model"], models, 0)
		if err != nil {
			return err
		}
		o.Model = models[i].Value
		if o.Model == "\x00other" {
			if o.Model, err = t.input(tx["model.other"]); err != nil {
				return err
			}
		}
	}

	if ask["empty"] {
		setups := []choice{
			{Label: tx["setup.ex"], Hint: tx["setup.exHint"]},
			{Label: tx["setup.empty"], Hint: tx["setup.emHint"]},
		}
		i, err := t.selectOne(tx["setup"], setups, 0)
		if err != nil {
			return err
		}
		o.Empty = i == 1
	}
	fmt.Fprintln(t.out)
	return nil
}

// modelChoices lists models for a runtime. Claude Code takes stable aliases.
// For Codex the list comes from Codex's own local cache, no network.
func modelChoices(runtime string) []choice {
	switch runtime {
	case "claude":
		return []choice{
			{Label: "sonnet", Hint: "balanced", Value: "sonnet"},
			{Label: "opus", Hint: "the strongest, the most expensive", Value: "opus"},
			{Label: "haiku", Hint: "fast and cheap", Value: "haiku"},
		}
	case "codex":
		home := os.Getenv("CODEX_HOME")
		if home == "" {
			if h, err := os.UserHomeDir(); err == nil {
				home = filepath.Join(h, ".codex")
			}
		}
		data, err := os.ReadFile(filepath.Join(home, "models_cache.json"))
		if err != nil {
			return nil
		}
		var cache struct {
			Models []struct {
				Slug        string `json:"slug"`
				Description string `json:"description"`
				Visibility  string `json:"visibility"`
			} `json:"models"`
		}
		if json.Unmarshal(data, &cache) != nil {
			return nil
		}
		var out []choice
		for _, m := range cache.Models {
			if m.Slug != "" && m.Visibility == "list" {
				out = append(out, choice{Label: m.Slug, Hint: strings.TrimSuffix(m.Description, "."), Value: m.Slug})
			}
		}
		return out
	}
	return nil
}

// printInitDone prints what was created and what to do next.
func printInitDone(out io.Writer, s style, o scaffold.Options, created []string) {
	tx := initText[o.Lang]
	if tx == nil {
		tx = initText["en"]
	}
	fmt.Fprintf(out, "%s %s %s\n", s.green("✔"), s.bold(tx["done"]), s.cyan("pipespec/"))
	for _, f := range created {
		fmt.Fprintln(out, s.dim("  + "+f))
	}
	fmt.Fprintf(out, "\n%s\n", s.bold(tx["next"]))
	step := func(n int, text, cmd string) {
		fmt.Fprintf(out, "  %d. %s %s\n", n, text, s.cyan(cmd))
	}
	if o.Empty {
		step(1, tx["n.agents"], "pipespec/pipespec.yaml")
		step(2, tx["n.flowfill"], "pipespec/pipespec.yaml")
		step(3, tx["n.validate"], "pipespec flow validate")
		return
	}
	step(1, tx["n.flow"], "pipespec/pipespec.yaml")
	step(2, tx["n.validate"], "pipespec flow validate")
	step(3, tx["n.run"], `pipespec run TASK-1 -m "..."`)
}
