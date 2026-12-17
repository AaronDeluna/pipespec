package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	defaults "github.com/AaronDeluna/pipespec/agents"
	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/hub"
	"github.com/AaronDeluna/pipespec/internal/scaffold"
)

func newAgentCmd(opts *options) *cobra.Command {
	cmd := &cobra.Command{Use: "agent", Short: "Create agents of your own"}
	cmd.AddCommand(newAgentNewCmd(opts))
	return cmd
}

func newAgentNewCmd(opts *options) *cobra.Command {
	var n hub.NewAgent
	var tools string
	var noInput bool
	cmd := &cobra.Command{
		Use:     "new [name]",
		Aliases: []string{"add", "create"},
		Short:   "Create an agent: its folder, instructions, CLI or API, model",
		Long: "Creates pipespec/agents/<name>/ with AGENT.md and the config of its runtime,\n" +
			"and adds the agent to agents: in pipespec.yaml. In a terminal it asks what flags\n" +
			"do not answer: name, description, where to start the instructions from, which\n" +
			"CLI runs the agent or which API it talks to, the model, and whether to put it\n" +
			"at the end of the pipeline.\n\n" +
			"Runtime api: the agent talks straight to an OpenAI-compatible API, no agent CLI.\n" +
			"PipeSpec runs the tools itself (read, write, shell). The key is never stored:\n" +
			"api.json names the environment variable that holds it.",
		Example: "  pipespec agent new\n" +
			"  pipespec agent new test-writer --description \"Writes unit tests\" --runtime codex\n" +
			"  pipespec agent new checker --runtime api --api-url https://llm.corp/v1 \\\n" +
			"      --model corp-pro --api-key-env CORP_LLM_KEY --api-tools read\n" +
			"  pipespec agent new my-reviewer --from reviewer --flow",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if len(args) == 1 {
				n.Name = args[0]
			}
			if cmd.Flags().Changed("api-tools") {
				n.API.Tools = splitList(tools)
			}
			color := false
			if !noInput && isTerminal(os.Stdin) {
				t := newTUI(os.Stdin, out)
				color = t.s.on
				if err := askNewAgent(t, p, &n, cmd.Flags().Changed); err != nil {
					if errors.Is(err, errCancelled) {
						fmt.Fprintln(out, "Cancelled, nothing created.")
						return nil
					}
					return err
				}
			}
			if n.Name == "" {
				return errors.New("give the agent a name: pipespec agent new <name>")
			}
			done, err := hub.Create(p, n)
			if err != nil {
				return takenHint(err)
			}
			printCreated(out, style{on: color}, n, done)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&n.Description, "description", "", "what the agent does, in a line")
	f.StringVar(&n.From, "from", "", "start from a default agent's instructions: "+strings.Join(hub.DefaultNames(), ", "))
	f.StringVar(&n.Runtime, "runtime", "", "who runs the agent: "+strings.Join(scaffold.Runtimes, ", ")+" (default: the project's)")
	f.StringVar(&n.Model, "model", "", "model of the agent")
	f.StringVar(&n.API.BaseURL, "api-url", "", "runtime api: base URL of an OpenAI-compatible API, e.g. https://llm.corp/v1")
	f.StringVar(&n.API.KeyEnv, "api-key-env", "", "runtime api: environment variable with the key (default PIPESPEC_API_KEY)")
	f.StringVar(&tools, "api-tools", "read,write", "runtime api: what the agent may do: read, write, shell; empty: text only")
	f.BoolVar(&n.AddToFlow, "flow", false, "put the agent at the end of the pipeline")
	f.BoolVar(&noInput, "no-input", false, "do not ask, use flags and defaults")
	return cmd
}

// askNewAgent asks what the flags did not say.
func askNewAgent(t *tui, p *flow.Project, n *hub.NewAgent, changed func(string) bool) error {
	tx := initText[p.Config.Lang]
	if tx == nil {
		tx = initText["en"]
	}
	if n.Name == "" {
		for {
			name, err := t.input("Agent name (letters, digits, -):")
			if err != nil || name == "" {
				return errCancelled
			}
			if _, ok := p.Config.Agents[name]; ok {
				fmt.Fprintln(t.out, t.s.yellow("  "+name+" already exists, pick another name"))
				continue
			}
			n.Name = name
			break
		}
	}
	if !changed("description") {
		d, err := t.input("What does it do, in a line?")
		if err != nil {
			return err
		}
		n.Description = d
	}
	if !changed("from") {
		items := []choice{{Label: "Empty layout", Hint: "role, input, steps, rules, handoff format: you fill it in"}}
		for _, a := range defaults.Catalog {
			items = append(items, choice{Label: "Copy " + a.Name, Hint: a.Description, Value: a.Name})
		}
		i, err := t.selectOne("Start the instructions from", items, 0)
		if err != nil {
			return err
		}
		n.From = items[i].Value
	}
	if !changed("runtime") {
		items := []choice{{Label: "Project default", Hint: runtimeNames[p.Config.Runtime], Value: ""}}
		for _, rt := range scaffold.Runtimes {
			if rt == p.Config.Runtime {
				continue
			}
			hint := ""
			if rt == "api" {
				hint = "an OpenAI-compatible API, no agent CLI"
			}
			items = append(items, choice{Label: runtimeNames[rt], Hint: hint, Value: rt})
		}
		i, err := t.selectOne("Who runs the agent?", items, 0)
		if err != nil {
			return err
		}
		n.Runtime = items[i].Value
	}
	rt := n.Runtime
	if rt == "" {
		rt = p.Config.Runtime
	}
	if rt == "api" && !changed("api-url") {
		known := scaffold.ProjectAPI(p.Dir, p.Config.AgentNames())
		if a := p.Config.API; a != nil {
			known = scaffold.API{BaseURL: a.BaseURL, KeyEnv: a.APIKeyEnv}
		}
		api, err := askAPI(t, known, !changed("api-tools"))
		if err != nil {
			return err
		}
		if changed("api-tools") {
			api.Tools = n.API.Tools
		}
		if p.Config.API != nil && api.BaseURL == known.BaseURL && api.KeyEnv == known.KeyEnv {
			api.BaseURL, api.KeyEnv = "", "" // inherit the api block of pipespec.yaml
		}
		n.API = api
	}
	if !changed("model") && rt != "script" {
		m, err := askModel(t, tx, rt, "", true)
		if err != nil {
			return err
		}
		n.Model = m
	}
	if !changed("flow") && p.Config.Flows != nil && len(p.Config.Flows.Pipeline) > 0 {
		n.AddToFlow = confirmMenu(t, "Put it at the end of the pipeline?", false)
	}
	fmt.Fprintln(t.out)
	return nil
}

// askAPI asks where the API is, which variable holds the key and what the
// agent may do. known is the endpoint other agents of the project use.
func askAPI(t *tui, known scaffold.API, askTools bool) (scaffold.API, error) {
	api := scaffold.API{}
	reuse := false
	if known.BaseURL != "" {
		items := []choice{
			{Label: "Same as the other agents", Hint: known.BaseURL},
			{Label: "Another endpoint…"},
		}
		i, err := t.selectOne("API endpoint", items, 0)
		if err != nil {
			return api, err
		}
		reuse = i == 0
	}
	if reuse {
		api.BaseURL, api.KeyEnv = known.BaseURL, known.KeyEnv
	} else {
		url, err := t.input("Base URL of an OpenAI-compatible API (e.g. https://llm.corp/v1):")
		if err != nil {
			return api, err
		}
		api.BaseURL = strings.TrimSpace(url)
		env, err := t.input("Environment variable with the key (empty: PIPESPEC_API_KEY):")
		if err != nil {
			return api, err
		}
		api.KeyEnv = strings.TrimSpace(env)
	}
	if askTools {
		items := []choice{
			{Label: "Read and write files", Hint: "analysis, docs, code without running it", Value: "read,write"},
			{Label: "Read, write and run commands", Hint: "builds and tests: runs shell commands in the project", Value: "read,write,shell"},
			{Label: "Read only", Hint: "reviewers, verifiers: the answer becomes handoff.md", Value: "read"},
			{Label: "Nothing, text only", Hint: "for APIs without tool calling", Value: ""},
		}
		i, err := t.selectOne("What may the agent do?", items, 0)
		if err != nil {
			return api, err
		}
		api.Tools = splitList(items[i].Value)
	}
	return api, nil
}

func splitList(s string) []string {
	out := []string{}
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func printCreated(out io.Writer, s style, n hub.NewAgent, done []string) {
	fmt.Fprintf(out, "%s %s %s\n", s.green("✔"), s.bold("Agent created:"), s.cyan("pipespec/agents/"+n.Name))
	for _, d := range done {
		fmt.Fprintln(out, s.dim("  "+d))
	}
	if n.Runtime == "api" || (n.API.BaseURL != "") {
		env := n.API.KeyEnv
		if env == "" {
			env = "PIPESPEC_API_KEY"
		}
		fmt.Fprintf(out, "\n%s export %s=... before pipespec run; the key is never written to files.\n", s.bold("Key:"), env)
	}
	fmt.Fprintf(out, "\n%s\n", s.bold("Next:"))
	fmt.Fprintf(out, "  1. Write its instructions: %s\n", s.cyan("pipespec/agents/"+n.Name+"/AGENT.md"))
	if !n.AddToFlow {
		fmt.Fprintf(out, "  2. Put it into the flow:   %s\n", s.cyan("pipespec/pipespec.yaml"))
	} else {
		fmt.Fprintf(out, "  2. Give its step a gate:   %s\n", s.cyan("pipespec/pipespec.yaml"))
	}
	fmt.Fprintf(out, "  3. Check:                  %s\n", s.cyan("pipespec flow validate"))
}
