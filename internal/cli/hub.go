package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/hub"
)

func newHubCmd(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hub",
		Short: "Connect ready-made agents: the default ones or from git",
		Long: "Opens a menu with the default agents that ship with PipeSpec and the agents\n" +
			"of your project. ✓ marks a connected agent. From the menu you can connect a\n" +
			"default agent, add one from a git repository, change an agent's model or\n" +
			"disconnect it. Without a terminal it prints the list.\n\n" +
			"Connecting copies the agent into pipespec/agents/ and adds it to agents: in\n" +
			"pipespec.yaml. The flow is not changed: put the agent into flows yourself.\n\n" +
			"An agent from git is fetched with your own git and keys, so private\n" +
			"repositories work if you have access. Before it is connected, PipeSpec shows\n" +
			"its files and flags what can run code, reach the network or read secrets.",
		Example: "  pipespec hub\n" +
			"  pipespec hub add verifier\n" +
			"  pipespec hub add git@github.com:team/agents.git test-writer\n" +
			"  pipespec hub remove verifier",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if !isTerminal(os.Stdin) {
				printHub(out, style{}, p)
				return nil
			}
			return hubMenu(cmd, newTUI(os.Stdin, out), p)
		},
	}
	cmd.AddCommand(newHubAddCmd(opts), newHubRemoveCmd(opts))
	return cmd
}

func newHubAddCmd(opts *options) *cobra.Command {
	var replace, yes bool
	cmd := &cobra.Command{
		Use:   "add <default-agent | git-url [agent]>",
		Short: "Connect a default agent, or an agent from a git repository",
		Example: "  pipespec hub add verifier\n" +
			"  pipespec hub add https://github.com/team/agents.git test-writer\n" +
			"  pipespec hub add ../shared-agents                 # a local repository",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if !isRepo(args[0]) {
				if len(args) > 1 {
					return fmt.Errorf("%s is not a repository address; a default agent takes no second argument", args[0])
				}
				if err := hub.ConnectDefault(p, args[0], replace); err != nil {
					return takenHint(err)
				}
				printConnected(out, style{}, args[0])
				return nil
			}
			repo, err := hub.Fetch(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			defer repo.Close()
			if len(args) == 1 {
				fmt.Fprintf(out, "Agents in %s:\n", args[0])
				for _, a := range repo.Agents {
					fmt.Fprintf(out, "  %-18s %s\n", a.Name, a.Description)
				}
				return fmt.Errorf("pick one: pipespec hub add %s <agent>", args[0])
			}
			rep, err := repo.Scan(args[1])
			if err != nil {
				return err
			}
			printScan(out, style{}, args[1], repo, rep)
			if len(rep.Findings) > 0 && !yes {
				return errors.New("the agent has findings, read them; connect anyway with --yes")
			}
			if err := repo.Connect(p, args[1], replace); err != nil {
				return takenHint(err)
			}
			printConnected(out, style{}, args[1])
			return nil
		},
	}
	cmd.Flags().BoolVar(&replace, "replace", false, "replace an agent with the same name (its folder is deleted)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "connect an agent from git even if the scan has findings")
	return cmd
}

func newHubRemoveCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "remove <agent>",
		Short: "Disconnect an agent from the hub: delete its folder and its entry",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			if _, ok := p.Config.Agents[args[0]]; !ok {
				return fmt.Errorf("there is no agent %s in pipespec.yaml", args[0])
			}
			if err := hub.Disconnect(p, args[0], false); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "✓ %s disconnected\n", args[0])
			return nil
		},
	}
}

// isRepo tells a repository address or path from a default agent's name.
func isRepo(s string) bool {
	return strings.Contains(s, "://") || strings.Contains(s, "@") || strings.HasSuffix(s, ".git") ||
		strings.HasPrefix(s, "/") || strings.HasPrefix(s, ".") || strings.HasPrefix(s, "~")
}

func takenHint(err error) error {
	if errors.Is(err, hub.ErrTaken) {
		return fmt.Errorf("%w; replace it with --replace (its folder is deleted)", err)
	}
	return err
}

func printConnected(out io.Writer, s style, name string) {
	fmt.Fprintf(out, "%s %s connected: pipespec/agents/%s\n", s.green("✓"), s.bold(name), name)
	fmt.Fprintf(out, "%s\n", s.dim("  Put it into the flow in pipespec/pipespec.yaml, for example:  - "+name))
}

func printHub(out io.Writer, s style, p *flow.Project) {
	entries := hub.List(p)
	fmt.Fprintln(out, s.bold("Default agents"))
	for _, e := range entries {
		if e.Default {
			fmt.Fprintf(out, "  %s %-14s %s\n", mark(s, e), e.Name, s.dim(entryHint(e)))
		}
	}
	first := true
	for _, e := range entries {
		if e.Default {
			continue
		}
		if first {
			fmt.Fprintln(out, s.bold("\nYour agents"))
			first = false
		}
		fmt.Fprintf(out, "  %s %-14s %s\n", mark(s, e), e.Name, s.dim(entryHint(e)))
	}
	fmt.Fprintln(out, s.dim("\nConnect: pipespec hub add <agent>   From git: pipespec hub add <git-url> <agent>"))
}

func mark(s style, e hub.Entry) string {
	switch {
	case e.Connected:
		return s.green("✓")
	case e.Taken:
		return s.yellow("•")
	}
	return " "
}

func entryHint(e hub.Entry) string {
	h := e.Description
	switch {
	case e.Taken:
		h = "the name is taken by another agent of yours · " + h
	case !e.Default && e.Source != "":
		h += " · from " + e.Source
	}
	return h
}

func printScan(out io.Writer, s style, name string, repo *hub.Repo, rep hub.Report) {
	fmt.Fprintf(out, "%s %s from %s, commit %s\n", s.bold("Agent"), s.cyan(name), repo.URL, shortCommit(repo.Commit))
	fmt.Fprintf(out, "  files: %s\n", strings.Join(rep.Files, ", "))
	if len(rep.Findings) == 0 {
		fmt.Fprintf(out, "  %s nothing runs code, reaches the network or reads secrets\n", s.green("✓"))
		return
	}
	fmt.Fprintf(out, "  %s %d to look at:\n", s.yellow("⚠"), len(rep.Findings))
	for _, f := range rep.Findings {
		fmt.Fprintf(out, "    %s\n", f)
	}
}

func shortCommit(c string) string {
	if len(c) > 12 {
		return c[:12]
	}
	return c
}

// hubMenu is the interactive hub.
func hubMenu(cmd *cobra.Command, t *tui, p *flow.Project) error {
	out := t.out
	pos := 0
	for {
		entries := hub.List(p)
		var items []choice
		for _, e := range entries {
			label := mark(t.s, e) + " " + pad(e.Name, 13)
			hint := entryHint(e)
			if e.Default && !e.Connected && !e.Taken {
				hint = "connect · " + hint
			}
			items = append(items, choice{Label: label, Hint: hint, Value: e.Name})
		}
		gitPos, newPos, exitPos := len(items), len(items)+1, len(items)+2
		items = append(items,
			choice{Label: "+ Add an agent from git…", Hint: "a repository with agents/<name>/AGENT.md"},
			choice{Label: "+ Create a new agent…", Hint: "your own: instructions, CLI or API, model"},
			choice{Label: "Exit"})
		i, err := t.menu("PipeSpec hub · ✓ connected", items, min(pos, len(items)-1))
		if errors.Is(err, errCancelled) || i == exitPos {
			return nil
		}
		if err != nil {
			return err
		}
		pos = i
		if i == gitPos {
			if err := hubGit(cmd, t, p); err != nil && !errors.Is(err, errCancelled) {
				fmt.Fprintf(out, "%s %v\n", t.s.yellow("✗"), err)
			}
			continue
		}
		if i == newPos {
			var n hub.NewAgent
			err := askNewAgent(t, p, &n, func(string) bool { return false })
			if err == nil {
				var done []string
				if done, err = hub.Create(p, n); err == nil {
					printCreated(out, t.s, n, done)
				}
			}
			if err != nil && !errors.Is(err, errCancelled) {
				fmt.Fprintf(out, "%s %v\n", t.s.yellow("✗"), err)
			}
			continue
		}
		e := entries[i]
		switch {
		case e.Default && !e.Connected:
			if e.Taken && !confirmMenu(t, fmt.Sprintf("You have your own %s. Replace it with the default one? Its folder is deleted.", e.Name), false) {
				continue
			}
			if err := hub.ConnectDefault(p, e.Name, e.Taken); err != nil {
				fmt.Fprintf(out, "%s %v\n", t.s.yellow("✗"), err)
				continue
			}
			printConnected(out, t.s, e.Name)
		default:
			hubAgentMenu(t, p, e)
		}
	}
}

// hubAgentMenu configures one connected agent.
func hubAgentMenu(t *tui, p *flow.Project, e hub.Entry) {
	out := t.out
	tx := initText[p.Config.Lang]
	if tx == nil {
		tx = initText["en"]
	}
	for {
		runtime := p.Config.RuntimeOf(e.Name)
		model := hub.Model(p, e.Name)
		if model == "" {
			model = tx["cli.default"]
		}
		items := []choice{{Label: pad("Model", 10) + model, Hint: runtimeNames[runtime]}}
		if e.Source != "" {
			items = append(items, choice{Label: "Disconnect", Hint: "delete pipespec/agents/" + e.Name + " and its entry"})
		}
		items = append(items, choice{Label: "Back"})
		i, err := t.menu(e.Name+" · "+e.Description, items, 0)
		if err != nil || items[i].Label == "Back" {
			return
		}
		switch items[i].Label {
		case "Disconnect":
			if !confirmMenu(t, "Disconnect "+e.Name+"? Its folder is deleted, with any edits you made.", false) {
				continue
			}
			if err := hub.Disconnect(p, e.Name, false); err != nil {
				fmt.Fprintf(out, "%s %v\n", t.s.yellow("✗"), err)
				continue
			}
			fmt.Fprintf(out, "%s %s disconnected\n", t.s.green("✓"), e.Name)
			return
		default:
			if runtime == "script" {
				continue
			}
			m, err := askModel(t, tx, runtime, hub.Model(p, e.Name), false)
			if err != nil {
				continue
			}
			if err := hub.SetModel(p, e.Name, m); err != nil {
				fmt.Fprintf(out, "%s %v\n", t.s.yellow("✗"), err)
			}
		}
	}
}

// hubGit fetches a repository, lets the person pick an agent, shows the scan
// and connects the agent if they agree.
func hubGit(cmd *cobra.Command, t *tui, p *flow.Project) error {
	url, err := t.input("Repository (URL or path):")
	if err != nil || url == "" {
		return errCancelled
	}
	fmt.Fprintln(t.out, t.s.dim("  fetching…"))
	repo, err := hub.Fetch(cmd.Context(), url)
	if err != nil {
		return err
	}
	defer repo.Close()
	var items []choice
	for _, a := range repo.Agents {
		items = append(items, choice{Label: a.Name, Hint: a.Description})
	}
	i, err := t.selectOne("Which agent?", items, 0)
	if err != nil {
		return err
	}
	name := repo.Agents[i].Name
	rep, err := repo.Scan(name)
	if err != nil {
		return err
	}
	printScan(t.out, t.s, name, repo, rep)
	q, def := "Connect "+name+"?", true
	if len(rep.Findings) > 0 {
		q, def = "Connect "+name+" anyway? Read the findings above first.", false
	}
	if !confirmMenu(t, q, def) {
		return nil
	}
	_, inConfig := p.Config.Agents[name]
	replace := false
	if inConfig {
		if !confirmMenu(t, "You already have "+name+". Replace it? Its folder is deleted.", false) {
			return nil
		}
		replace = true
	}
	if err := repo.Connect(p, name, replace); err != nil {
		return takenHint(err)
	}
	printConnected(t.out, t.s, name)
	return nil
}

// confirmMenu asks yes or no with the arrow menu.
func confirmMenu(t *tui, question string, def bool) bool {
	items := []choice{{Label: "Yes"}, {Label: "No"}}
	d := 1
	if def {
		d = 0
	}
	i, err := t.selectOne(question, items, d)
	return err == nil && i == 0
}
