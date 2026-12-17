// Package flow describes pipespec.yaml: agents, runtimes and the flow itself.
//
// Load reads and parses the file, Validate checks it against the project
// folder. Parsing only catches malformed YAML; everything that needs context
// (does the agent exist, is there an adapter) is checked in Validate, so that
// `pipespec flow validate` can report all problems at once.
package flow

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the parsed pipespec.yaml.
type Config struct {
	Runtime  string              `yaml:"runtime"`
	Lang     string              `yaml:"lang"`     // language of agent texts: en (default) or ru
	OpenSpec string              `yaml:"openspec"` // OpenSpec folder relative to the project root; "": not connected
	API      *APIDefaults        `yaml:"api"`      // the api runtime: endpoint shared by agents and the judge
	Agents   map[string]AgentDef `yaml:"agents"`
	Flows    *Flows              `yaml:"flows"`
}

// APIDefaults is the `api:` block: the OpenAI-compatible endpoint that
// agents on the api runtime use unless their api.json says otherwise.
type APIDefaults struct {
	BaseURL   string `yaml:"base_url"`
	APIKeyEnv string `yaml:"api_key_env"` // the variable with the key; the key is never stored
	Model     string `yaml:"model"`       // used by the judge and agents without a model
}

// AgentDef is one entry under `agents:`.
type AgentDef struct {
	Description string `yaml:"description"`
	Runtime     string `yaml:"runtime"`
	Source      string `yaml:"source"` // where the agent came from: "default" or "<git-url>@<commit>"; "" for your own
}

// Flows holds exactly one of Pipeline or Orchestrated. Both present or both
// absent is a validation error, not a parse error.
type Flows struct {
	Pipeline     []Step
	Orchestrated *Orchestrated

	hasPipeline bool
	line        int
}

// Step is one step of a pipeline.
type Step struct {
	Agent   string
	Gate    *Gate         // nil: no gate, the step passes as soon as the agent finishes
	Retry   int           // how many times to rerun the step after a failure
	OnFail  string        // agent to return the task to once retries are spent
	Timeout time.Duration // 0: no timeout

	Line int // line in pipespec.yaml, for error messages
}

// GateKind is the type of a gate.
type GateKind string

const (
	GateHuman GateKind = "human"
	GateShell GateKind = "shell"
	GateJudge GateKind = "judge"
)

// Gate is the check at the end of a step.
type Gate struct {
	Kind      GateKind
	Command   string // shell: command to run, pass on exit code 0
	Checklist string // judge: path to the checklist, relative to pipespec/
	Runtime   string // judge: runtime of the judge; empty means the project default
}

// Orchestrated is the mode where a lead agent picks the route at run time.
type Orchestrated struct {
	Orchestrator string   `yaml:"orchestrator"`
	Delegates    []string `yaml:"delegates"`
	Limits       struct {
		MaxSteps int `yaml:"max_steps"`
	} `yaml:"limits"`
}

// AgentNames returns the agents from `agents:` in alphabetical order.
func (c *Config) AgentNames() []string {
	names := make([]string, 0, len(c.Agents))
	for n := range c.Agents {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// RuntimeOf returns the runtime of an agent: its own override or the default.
func (c *Config) RuntimeOf(agent string) string {
	if def, ok := c.Agents[agent]; ok && def.Runtime != "" {
		return def.Runtime
	}
	return c.Runtime
}

// Parse decodes pipespec.yaml content.
func Parse(data []byte) (*Config, error) {
	var cfg Config
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		if err.Error() == "EOF" {
			return &cfg, nil // empty file: Validate will say what is missing
		}
		return nil, err
	}
	return &cfg, nil
}

// UnmarshalYAML reads `flows:` and remembers which blocks were present.
func (f *Flows) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return errAt(n, "flows: expected a pipeline or orchestrated block")
	}
	f.line = n.Line
	for i := 0; i < len(n.Content); i += 2 {
		key, val := n.Content[i], n.Content[i+1]
		switch key.Value {
		case "pipeline":
			f.hasPipeline = true
			if err := val.Decode(&f.Pipeline); err != nil {
				return err
			}
		case "orchestrated":
			if err := checkKeys(val, "orchestrated", "orchestrator", "delegates", "limits"); err != nil {
				return err
			}
			for j := 0; j+1 < len(val.Content); j += 2 {
				if val.Content[j].Value == "limits" {
					if err := checkKeys(val.Content[j+1], "limits", "max_steps"); err != nil {
						return err
					}
				}
			}
			f.Orchestrated = &Orchestrated{}
			if err := val.Decode(f.Orchestrated); err != nil {
				return err
			}
		default:
			return errAt(key, "flows: unknown key %q (allowed: pipeline, orchestrated)", key.Value)
		}
	}
	return nil
}

// UnmarshalYAML accepts the short form `- analyst` and the long form
// `- developer: {gate: ..., retry: 3}`.
func (s *Step) UnmarshalYAML(n *yaml.Node) error {
	s.Line = n.Line
	switch n.Kind {
	case yaml.ScalarNode:
		s.Agent = n.Value
		return nil
	case yaml.MappingNode:
		if len(n.Content) != 2 {
			return errAt(n, "a pipeline step must name exactly one agent")
		}
		s.Agent = n.Content[0].Value
		opts := n.Content[1]
		if opts.Tag == "!!null" {
			return nil
		}
		if opts.Kind != yaml.MappingNode {
			return errAt(opts, "step %s: expected settings gate, retry, on_fail, timeout", s.Agent)
		}
		return s.decodeOptions(opts)
	default:
		return errAt(n, "pipeline step: expected an agent name")
	}
}

func (s *Step) decodeOptions(n *yaml.Node) error {
	for i := 0; i < len(n.Content); i += 2 {
		key, val := n.Content[i], n.Content[i+1]
		switch key.Value {
		case "gate":
			s.Gate = &Gate{}
			if err := val.Decode(s.Gate); err != nil {
				return err
			}
		case "retry":
			if err := val.Decode(&s.Retry); err != nil {
				return errAt(val, "step %s: retry must be a number", s.Agent)
			}
		case "on_fail":
			s.OnFail = val.Value
		case "timeout":
			d, err := time.ParseDuration(val.Value)
			if err != nil {
				return errAt(val, "step %s: timeout %q is not a duration (examples: 30m, 1h)", s.Agent, val.Value)
			}
			s.Timeout = d
		default:
			return errAt(key, "step %s: unknown key %q (allowed: gate, retry, on_fail, timeout)", s.Agent, key.Value)
		}
	}
	return nil
}

// UnmarshalYAML accepts:
//
//	gate: human
//	gate: ./gradlew test                 (any other string is a shell command)
//	gate: { judge: checklists/mr.md }    (optionally with runtime: claude)
func (g *Gate) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		if strings.TrimSpace(n.Value) == "" {
			return errAt(n, "gate: empty value")
		}
		if n.Value == "human" {
			g.Kind = GateHuman
		} else {
			g.Kind = GateShell
			g.Command = n.Value
		}
		return nil
	case yaml.MappingNode:
		for i := 0; i < len(n.Content); i += 2 {
			key, val := n.Content[i], n.Content[i+1]
			switch key.Value {
			case "judge":
				g.Kind = GateJudge
				g.Checklist = val.Value
			case "runtime":
				g.Runtime = val.Value
			default:
				return errAt(key, "gate: unknown key %q (allowed: judge, runtime)", key.Value)
			}
		}
		if g.Kind != GateJudge {
			return errAt(n, "gate: the block form needs a judge key")
		}
		return nil
	default:
		return errAt(n, "gate: expected human, a shell command or {judge: <checklist>}")
	}
}

// checkKeys reports the first key of a mapping that is not in allowed.
func checkKeys(n *yaml.Node, where string, allowed ...string) error {
	if n.Kind != yaml.MappingNode {
		return errAt(n, "%s: expected a block with keys %s", where, strings.Join(allowed, ", "))
	}
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		ok := false
		for _, a := range allowed {
			ok = ok || key.Value == a
		}
		if !ok {
			return errAt(key, "%s: unknown key %q (allowed: %s)", where, key.Value, strings.Join(allowed, ", "))
		}
	}
	return nil
}

func errAt(n *yaml.Node, format string, args ...any) error {
	return fmt.Errorf("line %d: %s", n.Line, fmt.Sprintf(format, args...))
}
