package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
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
		"api.hint":     "an OpenAI-compatible API, no agent CLI",
		"done":         "PipeSpec is set up in",
		"next":         "Next steps:",
		"n.flow":       "Look at the flow:",
		"n.validate":   "Check it:",
		"n.run":        "Run a task:",
		"n.agents":     "Add agents: a folder agents/<name>/ with AGENT.md, and a line in",
		"n.flowfill":   "Describe the flow in",
		"s.title":      "PipeSpec settings",
		"s.lang":       "Language",
		"s.cli":        "Agent CLI",
		"s.model":      "Model",
		"s.save":       "Save and exit",
		"s.quit":       "Exit without saving",
		"s.changed":    "changed",
		"s.mixed":      "agents use different models",
		"s.saved":      "Settings saved",
		"s.nothing":    "Nothing changed.",
		"s.note":       "Agents with their own runtime: in pipespec.yaml keep their settings.",
		"os.found":     "Found OpenSpec in %s. Connect it?",
		"os.yes":       "Yes",
		"os.yesHint":   "run changes as tasks: pipespec change [name]",
		"os.no":        "No",
		"os.other":     "Another folder…",
		"os.otherHint": "type the path to the OpenSpec folder",
		"os.path":      "Path to the OpenSpec folder:",
		"os.off":       "not connected",
		"n.change":     "Run OpenSpec changes:",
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
		"api.hint":     "OpenAI-совместимый API, без CLI агента",
		"done":         "PipeSpec настроен в",
		"next":         "Дальше:",
		"n.flow":       "Посмотри флоу:",
		"n.validate":   "Проверь:",
		"n.run":        "Запусти задачу:",
		"n.agents":     "Добавь агентов: папка agents/<имя>/ с AGENT.md и строка в",
		"n.flowfill":   "Опиши флоу в",
		"s.title":      "Настройки PipeSpec",
		"s.lang":       "Язык",
		"s.cli":        "CLI агентов",
		"s.model":      "Модель",
		"s.save":       "Сохранить и выйти",
		"s.quit":       "Выйти без сохранения",
		"s.changed":    "изменено",
		"s.mixed":      "у агентов разные модели",
		"s.saved":      "Настройки сохранены",
		"s.nothing":    "Ничего не изменилось.",
		"s.note":       "Агенты со своим runtime: в pipespec.yaml сохраняют свои настройки.",
		"os.found":     "Нашёл OpenSpec в %s. Подключить?",
		"os.yes":       "Да",
		"os.yesHint":   "чейнджи запускаются задачами: pipespec change [имя]",
		"os.no":        "Нет",
		"os.other":     "Другая папка…",
		"os.otherHint": "ввести путь к папке OpenSpec",
		"os.path":      "Путь к папке OpenSpec:",
		"os.off":       "не подключён",
		"n.change":     "Запусти чейнджи OpenSpec:",
	},
}

// welcome prints the init banner.
func welcome(t *tui) {
	fmt.Fprintln(t.out)
	for _, l := range logoLines(t.s) {
		fmt.Fprintln(t.out, "  "+l)
	}
	fmt.Fprintln(t.out)
	fmt.Fprintln(t.out, "  "+t.s.dim("Design the pipeline once. Let AI agents ride it."))
	fmt.Fprintln(t.out)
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
			{Label: "Qwen Code", Hint: "qwen", Value: "qwen"},
			{Label: "GigaCode", Hint: "gigacode", Value: "gigacode"},
			{Label: "API", Hint: tx["api.hint"], Value: "api"},
			{Label: "Script", Hint: tx["script.hint"], Value: "script"},
		}
		i, err := t.selectOne(tx["runtime"], rts, 0)
		if err != nil {
			return err
		}
		o.Runtime = rts[i].Value
	}

	if o.Runtime == "api" && ask["api-url"] {
		api, err := askAPI(t, scaffold.API{}, ask["api-tools"])
		if err != nil {
			return err
		}
		if !ask["api-tools"] {
			api.Tools = o.API.Tools
		}
		o.API = api
	}

	if ask["model"] && o.Runtime != "script" {
		m, err := askModel(t, tx, o.Runtime, "", true)
		if err != nil {
			return err
		}
		o.Model = m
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

	if ask["openspec"] && o.OpenSpec != "" {
		yes := []choice{{Label: tx["os.yes"], Hint: tx["os.yesHint"]}, {Label: tx["os.no"]}}
		i, err := t.selectOne(fmt.Sprintf(tx["os.found"], "./"+o.OpenSpec), yes, 0)
		if err != nil {
			return err
		}
		if i == 1 {
			o.OpenSpec = ""
		}
	}
	fmt.Fprintln(t.out)
	return nil
}

// askModel asks for the model of a runtime; current is preselected.
func askModel(t *tui, tx map[string]string, runtime, current string, collapse bool) (string, error) {
	if runtime == "api" { // no list to offer: the endpoint knows its models
		m, err := t.input(strings.TrimSuffix(tx["model.other"], ":") + " (empty: api.model of pipespec.yaml):")
		if err != nil {
			return current, err
		}
		return m, nil
	}
	models := append(modelChoices(runtime), choice{Label: tx["cli.default"], Hint: tx["cli.defHint"]})
	models = append(models, choice{Label: tx["other"], Hint: tx["otherHint"], Value: "\x00other"})
	def := 0
	for i, m := range models {
		if m.Value == current && (current != "" || i == len(models)-2) {
			def = i
		}
	}
	i, err := t.pick(tx["model"], models, def, collapse)
	if err != nil {
		return "", err
	}
	if models[i].Value != "\x00other" {
		return models[i].Value, nil
	}
	return t.input(tx["model.other"])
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
	case "qwen", "gigacode":
		return qwenModels(runtime)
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
func printInitDone(out io.Writer, s style, o scaffold.Options, created []string, commands string) {
	defer func() {
		if commands != "" {
			fmt.Fprintf(out, "\n%s\n", s.dim(commands))
		}
	}()
	tx := initText[o.Lang]
	if tx == nil {
		tx = initText["en"]
	}
	fmt.Fprintf(out, "%s %s %s\n", s.green("✔"), s.bold(tx["done"]), s.cyan("pipespec/"))
	for _, f := range created {
		fmt.Fprintln(out, s.dim("  + "+f))
	}
	if o.Runtime == "api" {
		env := o.API.KeyEnv
		if env == "" {
			env = "PIPESPEC_API_KEY"
		}
		fmt.Fprintf(out, "\n%s %s\n", s.bold("Key:"), s.cyan("export "+env+"=..."))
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
	if o.OpenSpec != "" {
		step(3, tx["n.change"], "pipespec change")
		return
	}
	step(3, tx["n.run"], `pipespec run TASK-1 -m "..."`)
}

// qwenModels lists the models configured in ~/.qwen/settings.json (or
// ~/.gigacode/...): the current model and the ids under modelProviders.
// Only names are read, never keys.
func qwenModels(runtime string) []choice {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(home, "."+runtime, "settings.json"))
	if err != nil {
		return nil
	}
	var cfg struct {
		Model struct {
			Name string `json:"name"`
		} `json:"model"`
		Providers map[string][]struct {
			ID string `json:"id"`
		} `json:"modelProviders"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return nil
	}
	var out []choice
	seen := map[string]bool{}
	add := func(id, hint string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, choice{Label: id, Hint: hint, Value: id})
		}
	}
	add(cfg.Model.Name, "current in ~/."+runtime)
	provs := make([]string, 0, len(cfg.Providers))
	for p := range cfg.Providers {
		provs = append(provs, p)
	}
	sort.Strings(provs)
	for _, p := range provs {
		for _, m := range cfg.Providers[p] {
			add(m.ID, p)
		}
	}
	return out
}
