package flow

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/AaronDeluna/pipespec/internal/agent"
)

// Level of a validation issue.
type Level int

const (
	Error   Level = iota // the flow cannot run
	Warning              // the flow runs, but probably not as intended
)

// Issue is one problem found by Validate.
type Issue struct {
	Level Level
	Msg   string
}

func (i Issue) String() string {
	if i.Level == Warning {
		return "⚠ " + i.Msg
	}
	return "✗ " + i.Msg
}

// HasErrors reports whether any issue is an error.
func HasErrors(issues []Issue) bool {
	for _, i := range issues {
		if i.Level == Error {
			return true
		}
	}
	return false
}

// Validate checks the config against the project folder. hasAdapter tells
// whether a runtime has an adapter.
func Validate(p *Project, hasAdapter func(runtime string) bool) []Issue {
	v := &validator{p: p, cfg: p.Config, hasAdapter: hasAdapter}
	if l := p.Config.Lang; l != "" && l != "en" && l != "ru" {
		v.errorf("lang: unknown language %q, available: en, ru", l)
	}
	if d := p.OpenSpecDir(); d != "" {
		if fi, err := os.Stat(filepath.Join(d, "changes")); err != nil || !fi.IsDir() {
			v.errorf("openspec: %s has no changes/ folder, check the path (it is relative to the project root)", p.Config.OpenSpec)
		}
	}
	v.agents()
	v.flows()
	return v.issues
}

type validator struct {
	p          *Project
	cfg        *Config
	hasAdapter func(string) bool
	issues     []Issue
}

func (v *validator) errorf(format string, args ...any) {
	v.issues = append(v.issues, Issue{Error, fmt.Sprintf(format, args...)})
}

func (v *validator) warnf(format string, args ...any) {
	v.issues = append(v.issues, Issue{Warning, fmt.Sprintf(format, args...)})
}

func (v *validator) agents() {
	dirs, err := agent.ListDirs(filepath.Join(v.p.Dir, AgentsDir))
	if err != nil {
		v.errorf("agents: cannot read agents/: %v", err)
	}
	onDisk := map[string]bool{}
	for _, d := range dirs {
		onDisk[d] = true
		if _, ok := v.cfg.Agents[d]; !ok {
			v.errorf("agents: folder agents/%s exists, but the agent is not in %s", d, ConfigFile)
		}
	}

	for _, name := range v.cfg.AgentNames() {
		if !onDisk[name] {
			v.errorf("agents: agent %s is in %s, but there is no agents/%s folder", name, ConfigFile, name)
			continue
		}
		if _, err := os.Stat(filepath.Join(v.p.Dir, AgentsDir, name, agent.InstructionsFile)); err != nil {
			v.warnf("agents: agent %s has no %s, it will get only the task and the handoff", name, agent.InstructionsFile)
		}
		if _, err := v.p.Agent(name).Skills(); err != nil {
			v.errorf("agents: %v", err)
		}
		rt := v.cfg.RuntimeOf(name)
		switch {
		case rt == "":
			v.errorf("agents: agent %s has no runtime and there is no default runtime", name)
		case !v.hasAdapter(rt):
			v.errorf("agents: no adapter for runtime %q (agent %s)", rt, name)
		case rt == "codex" && !hasCodexSandbox(filepath.Join(v.p.Dir, AgentsDir, name, "config.toml")):
			v.warnf("agents: agent %s does not set sandbox_mode in config.toml: Codex takes it from your ~/.codex/config.toml, and without it the agent can only read", name)
		}
	}
}

func (v *validator) flows() {
	f := v.cfg.Flows
	switch {
	case f == nil:
		v.errorf("flows: no flow defined, add a flows block to %s", ConfigFile)
		return
	case f.hasPipeline && f.Orchestrated != nil:
		v.errorf("flows: both pipeline and orchestrated are set, pick one mode")
		return
	case !f.hasPipeline && f.Orchestrated == nil:
		v.errorf("flows: neither pipeline nor orchestrated is set")
		return
	case f.hasPipeline:
		v.pipeline(f.Pipeline)
	default:
		v.orchestrated(f.Orchestrated)
	}
}

func (v *validator) pipeline(steps []Step) {
	if len(steps) == 0 {
		v.errorf("pipeline: no steps")
		return
	}
	inPipeline := map[string]bool{}
	for _, s := range steps {
		inPipeline[s.Agent] = true
	}
	for _, s := range steps {
		where := fmt.Sprintf("pipeline (line %d)", s.Line)
		if _, ok := v.cfg.Agents[s.Agent]; !ok {
			v.errorf("%s: agent %s is not in agents", where, s.Agent)
		}
		if s.Retry < 0 {
			v.errorf("%s: step %s has a negative retry", where, s.Agent)
		}
		if s.OnFail != "" {
			switch {
			case s.OnFail == s.Agent:
				v.errorf("%s: on_fail of step %s points to itself, use retry to repeat a step", where, s.Agent)
			case !inPipeline[s.OnFail]:
				v.errorf("%s: on_fail of step %s points to %s, but there is no such step in the pipeline", where, s.Agent, s.OnFail)
			}
		}
		if s.Gate == nil {
			v.warnf("pipeline: step %s has no gate", s.Agent)
			continue
		}
		if s.Gate.Kind == GateJudge {
			v.judge(s)
		}
	}
}

func (v *validator) judge(s Step) {
	g := s.Gate
	if g.Checklist == "" {
		v.errorf("pipeline: step %s has a judge gate without a checklist", s.Agent)
	} else if _, err := os.Stat(filepath.Join(v.p.Dir, g.Checklist)); err != nil {
		v.errorf("pipeline: step %s: checklist %s not found (the path is relative to pipespec/)", s.Agent, g.Checklist)
	}
	rt := g.Runtime
	if rt == "" {
		rt = v.cfg.Runtime
	}
	switch {
	case rt == "":
		v.errorf("pipeline: the judge gate of step %s has no runtime and there is no default runtime", s.Agent)
	case !v.hasAdapter(rt):
		v.errorf("pipeline: no adapter for runtime %q (judge gate of step %s)", rt, s.Agent)
	}
}

func (v *validator) orchestrated(o *Orchestrated) {
	if o.Orchestrator == "" {
		v.errorf("orchestrated: orchestrator is not set")
	} else if _, ok := v.cfg.Agents[o.Orchestrator]; !ok {
		v.errorf("orchestrated: orchestrator %s is not in agents", o.Orchestrator)
	}
	for _, d := range o.Delegates {
		if _, ok := v.cfg.Agents[d]; !ok {
			v.errorf("orchestrated: delegate %s is not in agents", d)
		}
		if d == o.Orchestrator {
			v.errorf("orchestrated: orchestrator %s cannot be its own delegate", d)
		}
	}
	if o.Limits.MaxSteps <= 0 {
		v.warnf("orchestrated: limits.max_steps is not set, the orchestrator may loop forever")
	}
}

// hasCodexSandbox tells whether an agent's config.toml chooses what Codex may
// do. PipeSpec does not choose it: that is up to the person.
func hasCodexSandbox(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return codexSandbox.Match(data)
}

var codexSandbox = regexp.MustCompile(`(?m)^[ \t]*sandbox_mode[ \t]*=`)
