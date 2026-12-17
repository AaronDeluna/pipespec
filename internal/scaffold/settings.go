package scaffold

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"github.com/AaronDeluna/pipespec/internal/flow"
)

// Settings are the project-wide choices of `pipespec init`, changed later by
// `pipespec settings`.
type Settings struct {
	Lang    string // language of agent texts
	Runtime string // the default agent CLI (`runtime:` in pipespec.yaml)
	Model   string // model of the agents on the default runtime; "" is the CLI default

	OpenSpec string // OpenSpec folder relative to the project root; "": not connected

	apiURL, apiKeyEnv string // the api block, read only: to translate its comments
}

// Current reads the settings of a project. mixed is true when the agents on
// the default runtime use different models; Model is then the first one.
func Current(p *flow.Project) (s Settings, mixed bool) {
	s = Settings{Lang: p.Config.Lang, Runtime: p.Config.Runtime, OpenSpec: p.Config.OpenSpec}
	if a := p.Config.API; a != nil {
		s.apiURL, s.apiKeyEnv = a.BaseURL, a.APIKeyEnv
	}
	if s.Lang == "" {
		s.Lang = "en"
	}
	first := true
	for _, name := range defaultRuntimeAgents(p) {
		m := ReadModel(filepath.Join(p.Dir, flow.AgentsDir, name), s.Runtime)
		if first {
			s.Model, first = m, false
		} else if m != s.Model {
			mixed = true
		}
	}
	return s, mixed
}

// defaultRuntimeAgents are the agents without their own `runtime:`.
func defaultRuntimeAgents(p *flow.Project) []string {
	var out []string
	for _, name := range p.Config.AgentNames() {
		if p.Config.Agents[name].Runtime == "" {
			out = append(out, name)
		}
	}
	return out
}

var (
	codexModelLine = regexp.MustCompile(`(?m)^[ \t]*#?[ \t]*model[ \t]*=.*$`)
	codexModelSet  = regexp.MustCompile(`(?m)^[ \t]*model[ \t]*=[ \t]*"([^"]*)"`)
	yamlRuntime    = regexp.MustCompile(`(?m)^runtime:.*$`)
	yamlLang       = regexp.MustCompile(`(?m)^lang:.*\n?`)
	yamlLangLine   = regexp.MustCompile(`(?m)^lang:.*$`)
	yamlOpenSpec   = regexp.MustCompile(`(?m)^openspec:.*\n?`)
)

// ReadModel returns the model in an agent's native config, "" if none is set.
func ReadModel(agentDir, runtime string) string {
	switch runtime {
	case "claude":
		var cfg struct {
			Model string `json:"model"`
		}
		data, _ := os.ReadFile(filepath.Join(agentDir, "settings.json"))
		_ = json.Unmarshal(data, &cfg)
		return cfg.Model
	case "qwen", "gigacode":
		var cfg struct {
			Model struct {
				Name string `json:"name"`
			} `json:"model"`
		}
		data, _ := os.ReadFile(filepath.Join(agentDir, "settings.json"))
		_ = json.Unmarshal(data, &cfg)
		return cfg.Model.Name
	case "codex":
		data, _ := os.ReadFile(filepath.Join(agentDir, "config.toml"))
		if m := codexModelSet.FindSubmatch(data); m != nil {
			return string(m[1])
		}
	case "api":
		var cfg struct {
			Model string `json:"model"`
		}
		data, _ := os.ReadFile(filepath.Join(agentDir, "api.json"))
		_ = json.Unmarshal(data, &cfg)
		return cfg.Model
	}
	return ""
}

// WriteAgentConfig creates or updates the native config of one agent with
// the given model. It returns what it did ("created", "model" or "").
func WriteAgentConfig(agentDir, runtime, lang, model string) (string, error) {
	return writeModel(agentDir, runtime, lang, model)
}

// writeModel sets the model in an agent's native config, creating the config
// from the template when the agent has none for this runtime yet.
func writeModel(agentDir, runtime, lang, model string) (string, error) {
	switch runtime {
	case "claude", "qwen", "gigacode":
		file := filepath.Join(agentDir, "settings.json")
		data, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			return "created", renderTo(file, "templates/runtime/"+runtime+"/settings.json.tmpl", lang, runtime, model, 0o644)
		}
		if err != nil {
			return "", err
		}
		cfg := map[string]any{}
		if err := json.Unmarshal(data, &cfg); err != nil {
			return "", fmt.Errorf("%s: %w", file, err)
		}
		setModel(cfg, runtime, model)
		out, _ := json.MarshalIndent(cfg, "", "  ")
		return "model", os.WriteFile(file, append(out, '\n'), 0o644)
	case "codex":
		file := filepath.Join(agentDir, "config.toml")
		data, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			return "created", renderTo(file, "templates/runtime/codex/config.toml.tmpl", lang, runtime, model, 0o644)
		}
		if err != nil {
			return "", err
		}
		line := `model = "` + model + `"`
		if model == "" {
			line = `# model = "gpt-6-luna"`
		}
		if loc := codexModelLine.FindIndex(data); loc != nil {
			data = append(data[:loc[0]:loc[0]], append([]byte(line), data[loc[1]:]...)...)
		} else {
			data = append(bytes.TrimRight(data, "\n"), []byte("\n"+line+"\n")...)
		}
		return "model", os.WriteFile(file, data, 0o644)
	case "api":
		file := filepath.Join(agentDir, "api.json")
		data, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			api := ProjectAPI(filepath.Dir(filepath.Dir(agentDir)), siblings(agentDir))
			return "created", WriteAPIConfig(agentDir, model, api)
		}
		if err != nil {
			return "", err
		}
		cfg := map[string]any{}
		if err := json.Unmarshal(data, &cfg); err != nil {
			return "", fmt.Errorf("%s: %w", file, err)
		}
		if model == "" {
			delete(cfg, "model")
		} else {
			cfg["model"] = model
		}
		out, _ := json.MarshalIndent(cfg, "", "  ")
		return "model", os.WriteFile(file, append(out, '\n'), 0o644)
	case "script":
		file := filepath.Join(agentDir, "run")
		if _, err := os.Stat(file); err == nil {
			return "", nil
		}
		b, err := templates.ReadFile("templates/runtime/script/run")
		if err != nil {
			return "", err
		}
		return "created", os.WriteFile(file, b, 0o755)
	}
	return "", nil
}

// setModel puts the model into a parsed settings.json. Claude Code keeps it
// in "model"; Qwen Code and its forks in "model": {"name": ...}.
func setModel(cfg map[string]any, runtime, model string) {
	if runtime == "claude" {
		if model == "" {
			delete(cfg, "model")
		} else {
			cfg["model"] = model
		}
		return
	}
	m, _ := cfg["model"].(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	if model == "" {
		delete(m, "name")
	} else {
		m["name"] = model
	}
	if len(m) == 0 {
		delete(cfg, "model")
	} else {
		cfg["model"] = m
	}
}

func renderTo(file, tmpl, lang, runtime, model string, mode os.FileMode) error {
	b, err := renderTemplate(tmpl, Options{Lang: lang, Runtime: runtime, Model: model})
	if err != nil {
		return err
	}
	return os.WriteFile(file, b, mode)
}

func renderTemplate(name string, o Options) ([]byte, error) {
	t, err := template.ParseFS(templates, name)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = t.Execute(&b, map[string]any{
		"Runtime": o.Runtime, "Lang": o.Lang, "Model": o.Model,
		"Ru": o.Lang == "ru", "ModelHint": modelHint(o), "OpenSpec": o.OpenSpec,
		"APIBaseURL": o.API.BaseURL, "APIKeyEnv": apiKeyEnv(o.API),
	})
	return b.Bytes(), err
}

// Apply changes a project from settings old to new and returns what it did,
// one line per file. Files the user edited are not overwritten: a language
// change translates only texts that are still exactly as init wrote them.
func Apply(p *flow.Project, old, new Settings) ([]string, error) {
	if !slices.Contains(Runtimes, new.Runtime) {
		return nil, fmt.Errorf("unknown runtime %q, available: %s", new.Runtime, strings.Join(Runtimes, ", "))
	}
	if !slices.Contains(Languages, new.Lang) {
		return nil, fmt.Errorf("unknown language %q, available: %s", new.Lang, strings.Join(Languages, ", "))
	}
	if new.Runtime == "script" {
		new.Model = ""
	}
	var done []string
	cfgPath := filepath.Join(p.Dir, flow.ConfigFile)
	cfg, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, err
	}
	orig := cfg

	if new.Lang != old.Lang {
		cfg = translateLines(cfg, old, new)
	}
	if new.Runtime != old.Runtime || !yamlRuntime.Match(cfg) {
		if yamlRuntime.Match(cfg) {
			cfg = yamlRuntime.ReplaceAll(cfg, []byte("runtime: "+new.Runtime))
		} else {
			cfg = append([]byte("runtime: "+new.Runtime+"\n"), cfg...)
		}
	}
	if new.Lang != old.Lang || !bytes.Contains(cfg, []byte("\nlang:")) {
		cfg = yamlLang.ReplaceAll(cfg, nil)
		loc := yamlRuntime.FindIndex(cfg)
		cfg = append(cfg[:loc[1]:loc[1]], append([]byte("\nlang: "+new.Lang), cfg[loc[1]:]...)...)
	}
	if new.OpenSpec != old.OpenSpec {
		cfg = yamlOpenSpec.ReplaceAll(cfg, nil)
		if new.OpenSpec != "" {
			loc := yamlLangLine.FindIndex(cfg)
			cfg = append(cfg[:loc[1]:loc[1]], append([]byte("\n"+OpenSpecLine(new.Lang, new.OpenSpec)), cfg[loc[1]:]...)...)
		}
	}
	if !bytes.Equal(cfg, orig) {
		if _, err := flow.Parse(cfg); err != nil {
			return nil, fmt.Errorf("the new pipespec.yaml would not parse, nothing changed: %w", err)
		}
		if err := os.WriteFile(cfgPath, cfg, 0o644); err != nil {
			return nil, err
		}
		line := fmt.Sprintf("pipespec.yaml: runtime %s, lang %s", new.Runtime, new.Lang)
		if new.OpenSpec != "" {
			line += ", openspec " + new.OpenSpec
		}
		done = append(done, line)
	}

	// Model and native config of every agent on the default runtime.
	if new.Runtime != old.Runtime || new.Model != old.Model {
		for _, name := range defaultRuntimeAgents(p) {
			what, err := writeModel(filepath.Join(p.Dir, flow.AgentsDir, name), new.Runtime, new.Lang, new.Model)
			if err != nil {
				return done, err
			}
			if what != "" {
				done = append(done, fmt.Sprintf("agents/%s: %s %s", name, what, modelLabel(new)))
			}
		}
	}

	// Texts that are still exactly as init wrote them.
	if new.Lang != old.Lang {
		err := walkTemplates(path.Join("templates", old.Lang), func(rel string, oldText []byte) error {
			file := filepath.Join(p.Dir, filepath.FromSlash(rel))
			cur, err := os.ReadFile(file)
			if err != nil {
				return nil // the user removed it: fine
			}
			if !bytes.Equal(cur, oldText) {
				done = append(done, rel+": kept, you edited it")
				return nil
			}
			newText, err := templates.ReadFile(path.Join("templates", new.Lang, rel))
			if err != nil {
				return nil
			}
			done = append(done, rel+": translated")
			return os.WriteFile(file, newText, 0o644)
		})
		if err != nil {
			return done, err
		}
	}
	return done, nil
}

func modelLabel(s Settings) string {
	switch {
	case s.Runtime == "script":
		return "(no model)"
	case s.Model == "":
		return "(CLI default)"
	}
	return s.Model
}

// walkTemplates calls fn for every plain (non-template) file under dir in templates.
func walkTemplates(dir string, fn func(rel string, data []byte) error) error {
	var walk func(d string) error
	walk = func(d string) error {
		entries, err := templates.ReadDir(d)
		if err != nil {
			return err
		}
		for _, e := range entries {
			p := path.Join(d, e.Name())
			if e.IsDir() {
				if err := walk(p); err != nil {
					return err
				}
				continue
			}
			if strings.HasSuffix(p, ".tmpl") {
				continue
			}
			data, err := templates.ReadFile(p)
			if err != nil {
				return err
			}
			if err := fn(strings.TrimPrefix(p, dir+"/"), data); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(dir)
}

// translateLines swaps lines of pipespec.yaml that init wrote in the old
// language (descriptions, comments) for the same lines in the new one.
// Lines the user wrote or changed stay as they are.
func translateLines(cfg []byte, old, new Settings) []byte {
	for _, tmpl := range []string{"pipespec.yaml.tmpl", "empty.yaml.tmpl"} {
		a, err1 := renderTemplate(path.Join("templates", old.Lang, tmpl), Options{Lang: old.Lang, Runtime: old.Runtime, Model: old.Model, OpenSpec: old.OpenSpec, API: API{BaseURL: old.apiURL, KeyEnv: old.apiKeyEnv}})
		b, err2 := renderTemplate(path.Join("templates", new.Lang, tmpl), Options{Lang: new.Lang, Runtime: old.Runtime, Model: old.Model, OpenSpec: old.OpenSpec, API: API{BaseURL: old.apiURL, KeyEnv: old.apiKeyEnv}})
		if err1 != nil || err2 != nil {
			continue
		}
		al, bl := strings.Split(string(a), "\n"), strings.Split(string(b), "\n")
		if len(al) != len(bl) {
			continue
		}
		lines := strings.Split(string(cfg), "\n")
		for i := range lines {
			if j := slices.Index(al, lines[i]); j >= 0 && al[j] != bl[j] && strings.TrimSpace(lines[i]) != "" {
				lines[i] = bl[j]
			}
		}
		cfg = []byte(strings.Join(lines, "\n"))
	}
	return cfg
}

// OpenSpecLine is the `openspec:` line of pipespec.yaml, as init writes it.
func OpenSpecLine(lang, dir string) string {
	b, err := renderTemplate(path.Join("templates", lang, "empty.yaml.tmpl"), Options{Lang: lang, Runtime: "script", OpenSpec: dir})
	if err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "openspec:") {
				return l
			}
		}
	}
	return "openspec: " + dir
}

// siblings lists the other agent folders next to agentDir.
func siblings(agentDir string) []string {
	entries, _ := os.ReadDir(filepath.Dir(agentDir))
	var out []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != filepath.Base(agentDir) {
			out = append(out, e.Name())
		}
	}
	return out
}
