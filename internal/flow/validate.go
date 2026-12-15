package flow

import (
	"fmt"
	"os"
	"path/filepath"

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
		v.errorf("agents: не удалось прочитать папку agents/: %v", err)
	}
	onDisk := map[string]bool{}
	for _, d := range dirs {
		onDisk[d] = true
		if _, ok := v.cfg.Agents[d]; !ok {
			v.errorf("agents: папка agents/%s есть, но агент не описан в %s", d, ConfigFile)
		}
	}

	for _, name := range v.cfg.AgentNames() {
		if !onDisk[name] {
			v.errorf("agents: агент %s описан в %s, но папки agents/%s нет", name, ConfigFile, name)
			continue
		}
		if _, err := os.Stat(filepath.Join(v.p.Dir, AgentsDir, name, agent.InstructionsFile)); err != nil {
			v.warnf("agents: у агента %s нет %s — он получит только задачу и handoff", name, agent.InstructionsFile)
		}
		rt := v.cfg.RuntimeOf(name)
		switch {
		case rt == "":
			v.errorf("agents: у агента %s не указан runtime, и нет runtime по умолчанию", name)
		case !v.hasAdapter(rt):
			v.errorf("agents: для рантайма %q (агент %s) нет адаптера", rt, name)
		}
	}
}

func (v *validator) flows() {
	f := v.cfg.Flows
	switch {
	case f == nil:
		v.errorf("flows: флоу не описан — добавь блок flows в %s", ConfigFile)
		return
	case f.hasPipeline && f.Orchestrated != nil:
		v.errorf("flows: указаны и pipeline, и orchestrated — выбери один режим")
		return
	case !f.hasPipeline && f.Orchestrated == nil:
		v.errorf("flows: не указан ни pipeline, ни orchestrated")
		return
	case f.hasPipeline:
		v.pipeline(f.Pipeline)
	default:
		v.orchestrated(f.Orchestrated)
	}
}

func (v *validator) pipeline(steps []Step) {
	if len(steps) == 0 {
		v.errorf("pipeline: нет ни одного шага")
		return
	}
	inPipeline := map[string]bool{}
	for _, s := range steps {
		inPipeline[s.Agent] = true
	}
	for _, s := range steps {
		where := fmt.Sprintf("pipeline (строка %d)", s.Line)
		if _, ok := v.cfg.Agents[s.Agent]; !ok {
			v.errorf("%s: агент %s не описан в agents", where, s.Agent)
		}
		if s.Retry < 0 {
			v.errorf("%s: у шага %s retry меньше нуля", where, s.Agent)
		}
		if s.OnFail != "" {
			switch {
			case s.OnFail == s.Agent:
				v.errorf("%s: on_fail шага %s указывает на него самого — для повтора используй retry", where, s.Agent)
			case !inPipeline[s.OnFail]:
				v.errorf("%s: on_fail шага %s указывает на %s, но такого шага нет в pipeline", where, s.Agent, s.OnFail)
			}
		}
		if s.Gate == nil {
			v.warnf("pipeline: у шага %s нет гейта", s.Agent)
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
		v.errorf("pipeline: у шага %s judge-гейт без чек-листа", s.Agent)
	} else if _, err := os.Stat(filepath.Join(v.p.Dir, g.Checklist)); err != nil {
		v.errorf("pipeline: у шага %s чек-лист %s не найден (путь считается от папки pipespec/)", s.Agent, g.Checklist)
	}
	rt := g.Runtime
	if rt == "" {
		rt = v.cfg.Runtime
	}
	switch {
	case rt == "":
		v.errorf("pipeline: у judge-гейта шага %s не задан runtime, и нет runtime по умолчанию", s.Agent)
	case !v.hasAdapter(rt):
		v.errorf("pipeline: для рантайма %q (judge-гейт шага %s) нет адаптера", rt, s.Agent)
	}
}

func (v *validator) orchestrated(o *Orchestrated) {
	if o.Orchestrator == "" {
		v.errorf("orchestrated: не указан orchestrator")
	} else if _, ok := v.cfg.Agents[o.Orchestrator]; !ok {
		v.errorf("orchestrated: оркестратор %s не описан в agents", o.Orchestrator)
	}
	for _, d := range o.Delegates {
		if _, ok := v.cfg.Agents[d]; !ok {
			v.errorf("orchestrated: делегат %s не описан в agents", d)
		}
		if d == o.Orchestrator {
			v.errorf("orchestrated: оркестратор %s не может быть своим делегатом", d)
		}
	}
	if o.Limits.MaxSteps <= 0 {
		v.warnf("orchestrated: не задан limits.max_steps — оркестратор может крутиться бесконечно")
	}
}
