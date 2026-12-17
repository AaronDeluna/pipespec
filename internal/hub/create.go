package hub

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	defaults "github.com/AaronDeluna/pipespec/agents"
	"github.com/AaronDeluna/pipespec/internal/agent"
	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/scaffold"
)

// NewAgent says what `pipespec agent new` creates.
type NewAgent struct {
	Name        string
	Description string
	Runtime     string       // "": the project's default runtime
	Model       string       // "": the CLI default (api: $PIPESPEC_API_MODEL)
	API         scaffold.API // the api runtime only
	From        string       // a default agent to start from; "": the empty layout
	AddToFlow   bool         // append the agent as the last pipeline step
}

// Create makes a new agent of your own: its folder with AGENT.md and the
// native config of its runtime, and its entry in `agents:`. It returns what
// it did, one line each.
func Create(p *flow.Project, n NewAgent) ([]string, error) {
	if !namePattern.MatchString(n.Name) {
		return nil, fmt.Errorf("invalid agent name %q: use letters, digits, '.', '_' and '-'", n.Name)
	}
	dir := agentDir(p, n.Name)
	if _, ok := p.Config.Agents[n.Name]; ok || dirExists(dir) {
		return nil, fmt.Errorf("%w: %s", ErrTaken, n.Name)
	}
	runtime := n.Runtime
	if runtime == "" {
		runtime = p.Config.Runtime
	}
	if runtime == "" {
		return nil, fmt.Errorf("no runtime: pass one, the project has no default runtime")
	}
	var done []string
	cleanup := func(err error) ([]string, error) { os.RemoveAll(dir); return nil, err }

	if n.From != "" {
		sub, err := fs.Sub(defaults.FS, n.From)
		if err == nil {
			_, err = fs.Stat(sub, agent.InstructionsFile)
		}
		if err != nil {
			return nil, fmt.Errorf("no default agent %q to start from, available: %s", n.From, strings.Join(DefaultNames(), ", "))
		}
		if err := copyFS(sub, dir); err != nil {
			return cleanup(err)
		}
		done = append(done, fmt.Sprintf("agents/%s/%s: copied from the default %s, edit it to your needs", n.Name, agent.InstructionsFile, n.From))
	} else {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return cleanup(err)
		}
		if err := os.WriteFile(filepath.Join(dir, agent.InstructionsFile), []byte(skeleton(n.Name, n.Description)), 0o644); err != nil {
			return cleanup(err)
		}
		done = append(done, fmt.Sprintf("agents/%s/%s: fill in the parts in <angle brackets>", n.Name, agent.InstructionsFile))
	}

	cur, _ := scaffold.Current(p)
	if runtime == "api" {
		api := n.API
		if api.BaseURL == "" && api.KeyEnv == "" && p.Config.API == nil {
			// No api block in pipespec.yaml: talk to the endpoint the other agents use.
			api = scaffold.ProjectAPI(p.Dir, p.Config.AgentNames())
			if n.API.Tools != nil {
				api.Tools = n.API.Tools
			}
		}
		if err := scaffold.WriteAPIConfig(dir, n.Model, api); err != nil {
			return cleanup(err)
		}
		done = append(done, fmt.Sprintf("agents/%s/api.json: endpoint, model and tools", n.Name))
	} else if what, err := scaffold.WriteAgentConfig(dir, runtime, cur.Lang, n.Model); err != nil {
		return cleanup(err)
	} else if what != "" {
		done = append(done, fmt.Sprintf("agents/%s: native config of %s", n.Name, runtime))
	}

	rt := ""
	if runtime != p.Config.Runtime {
		rt = runtime
	}
	fields := [][2]string{{"description", n.Description}, {"runtime", rt}}
	if err := editConfig(p, func(cfg []byte) ([]byte, error) { return addAgent(cfg, n.Name, fields) }); err != nil {
		return cleanup(err)
	}
	done = append(done, "pipespec.yaml: added to agents")

	if n.AddToFlow {
		if err := editConfig(p, func(cfg []byte) ([]byte, error) { return appendStep(cfg, n.Name) }); err != nil {
			done = append(done, "flows: not changed ("+err.Error()+")")
		} else {
			done = append(done, "pipespec.yaml: added as the last step of the pipeline, without a gate yet")
		}
	}
	return done, nil
}

// appendStep adds `- name` at the end of the pipeline block.
func appendStep(cfg []byte, name string) ([]byte, error) {
	lines := strings.SplitAfter(string(cfg), "\n")
	inFlows, start := false, -1
	for i, l := range lines {
		t := strings.TrimRight(l, "\r\n")
		if strings.HasPrefix(t, "flows:") {
			inFlows = true
			continue
		}
		if inFlows && t != "" && t[0] != ' ' && t[0] != '#' {
			break
		}
		if inFlows && strings.TrimSpace(t) == "pipeline:" {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, fmt.Errorf("no pipeline block, add the step yourself")
	}
	indent := len(lines[start]) - len(strings.TrimLeft(lines[start], " "))
	itemIndent := ""
	end := start + 1
	for i := start + 1; i < len(lines); i++ {
		t := strings.TrimRight(lines[i], "\r\n")
		if strings.TrimSpace(t) == "" {
			continue
		}
		in := len(t) - len(strings.TrimLeft(t, " "))
		if in <= indent && !strings.HasPrefix(strings.TrimSpace(t), "- ") {
			break
		}
		if in < indent {
			break
		}
		if itemIndent == "" && strings.HasPrefix(strings.TrimSpace(t), "- ") {
			itemIndent = t[:in]
		}
		end = i + 1
	}
	if itemIndent == "" {
		itemIndent = strings.Repeat(" ", indent+2)
	}
	if !strings.HasSuffix(lines[end-1], "\n") {
		lines[end-1] += "\n"
	}
	out := strings.Join(lines[:end], "") + itemIndent + "- " + name + "\n" + strings.Join(lines[end:], "")
	c, err := flow.Parse([]byte(out))
	if err != nil {
		return nil, err
	}
	if c.Flows == nil || len(c.Flows.Pipeline) == 0 || c.Flows.Pipeline[len(c.Flows.Pipeline)-1].Agent != name {
		return nil, fmt.Errorf("cannot find where the pipeline ends, add the step yourself")
	}
	return []byte(out), nil
}

// skeleton is AGENT.md of a new agent in the layout of the default agents.
func skeleton(name, desc string) string {
	title := strings.ToUpper(name[:1]) + strings.ReplaceAll(name[1:], "-", " ")
	if desc == "" {
		desc = "<What you do, in one sentence>"
	}
	desc = strings.TrimSuffix(strings.TrimSpace(desc), ".")
	return fmt.Sprintf(`# %s

%s. You do not <what this agent must never do, for example: edit code>.

## Where you are

You are one stage of a PipeSpec pipeline. <Which stages come before and after you, and what happens to your result: who reads it, what checks it.>

## Input

- The task: the "Task" section of your prompt.
- The result of the previous stage, if there is one.
- <Files to read first, for example: the module README, the existing tests.>
- On a retry: the reasons the previous attempt was not accepted. Fix exactly those.

## Steps

1. <First concrete step.>
2. <Next step.>
3. <Last step: check your own result before you finish.>

## Rules

- <What you must not touch or do.>
- Do not invent facts: if something is unclear, say so under "Open questions".

## handoff.md

`+"```markdown"+`
## Summary
What you did, in two or three sentences.

## Details
<What the next stage needs: files, decisions, results.>

## Open questions
Questions you could not answer. "None" if there are none.
`+"```"+`

<If a gate reads your result, put what it reads on a fixed line, for example the last line: VERDICT: PASS or VERDICT: FAIL.>

## Done when

<A condition someone can check, for example: the tests pass and handoff.md is written.>
`, title, desc)
}
