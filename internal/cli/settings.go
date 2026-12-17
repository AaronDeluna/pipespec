package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/AaronDeluna/pipespec/internal/openspec"
	"github.com/AaronDeluna/pipespec/internal/scaffold"
)

var langNames = map[string]string{"en": "English", "ru": "Русский"}

var runtimeNames = map[string]string{"claude": "Claude Code", "codex": "Codex", "qwen": "Qwen Code", "gigacode": "GigaCode", "api": "API", "script": "Script"}

func newSettingsCmd(opts *options) *cobra.Command {
	var want scaffold.Settings
	cmd := &cobra.Command{
		Use:   "settings",
		Short: "Change the language, the default agent CLI, the model and OpenSpec",
		Long: "Opens a menu to change the project settings that init asked about:\n" +
			"the language of agent texts, the default agent CLI, the agents' model\n" +
			"and the connected OpenSpec folder.\n" +
			"With flags it changes them without asking; without a terminal it prints them.\n\n" +
			"A language change translates only AGENT.md files and checklists you did not edit.",
		Example: "  pipespec settings\n  pipespec settings --model gpt-6-luna\n  pipespec settings --lang ru --runtime claude --model sonnet\n" +
			"  pipespec settings --openspec openspec   # connect OpenSpec\n  pipespec settings --openspec none       # disconnect it",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			cur, mixed := scaffold.Current(p)
			next := cur
			flags := false
			if cmd.Flags().Changed("lang") {
				next.Lang, flags = want.Lang, true
			}
			if cmd.Flags().Changed("runtime") {
				next.Runtime, flags = want.Runtime, true
			}
			if cmd.Flags().Changed("model") {
				next.Model, flags = want.Model, true
			}
			if cmd.Flags().Changed("openspec") {
				next.OpenSpec, flags = want.OpenSpec, true
				if next.OpenSpec == "none" {
					next.OpenSpec = ""
				}
				if err := checkOpenSpec(p.Root, next.OpenSpec); err != nil {
					return err
				}
			}

			s := style{}
			switch {
			case flags:
			case isTerminal(os.Stdin):
				t := newTUI(os.Stdin, out)
				s = t.s
				var save bool
				next, save, err = settingsMenu(t, p.Root, cur, mixed)
				if errors.Is(err, errCancelled) || (err == nil && !save) {
					return nil
				}
				if err != nil {
					return err
				}
			default:
				printSettings(out, s, cur, mixed)
				return nil
			}

			tx := initText[next.Lang]
			if next == cur && !mixed {
				fmt.Fprintln(out, tx["s.nothing"])
				return nil
			}
			if mixed && next.Model == cur.Model && next.Runtime == cur.Runtime {
				cur.Model = "\x00" // force writing the model to every agent
			}
			done, err := scaffold.Apply(p, cur, next)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%s %s\n", s.green("✔"), s.bold(tx["s.saved"]))
			for _, d := range done {
				fmt.Fprintln(out, s.dim("  "+d))
			}
			for _, a := range p.Config.AgentNames() {
				if p.Config.Agents[a].Runtime != "" {
					fmt.Fprintln(out, s.dim("  "+tx["s.note"]))
					break
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&want.Lang, "lang", "", "language of agent texts: "+strings.Join(scaffold.Languages, ", "))
	cmd.Flags().StringVar(&want.Runtime, "runtime", "", "default agent CLI: "+strings.Join(scaffold.Runtimes, ", "))
	cmd.Flags().StringVar(&want.Model, "model", "", `model of the agents ("" for the CLI default)`)
	cmd.Flags().StringVar(&want.OpenSpec, "openspec", "", "OpenSpec folder, relative to the project (none: disconnect)")
	return cmd
}

// settingsMenu lets the person change settings until they save or leave.
func settingsMenu(t *tui, root string, cur scaffold.Settings, mixed bool) (scaffold.Settings, bool, error) {
	next := cur
	pos := 0
	for {
		tx := initText[next.Lang]
		value := func(v, was string, isMixed bool) string {
			switch {
			case v != was:
				return v + "  ← " + tx["s.changed"]
			case isMixed:
				return v + "  (" + tx["s.mixed"] + ")"
			}
			return v
		}
		model := modelText(next, tx)
		items := []choice{
			{Label: pad(tx["s.lang"], 14) + value(langNames[next.Lang], langNames[cur.Lang], false)},
			{Label: pad(tx["s.cli"], 14) + value(runtimeNames[next.Runtime], runtimeNames[cur.Runtime], false)},
			{Label: pad(tx["s.model"], 14) + value(model, modelText(cur, tx), mixed && next.Model == cur.Model)},
			{Label: pad("OpenSpec", 14) + value(openSpecText(next, tx), openSpecText(cur, tx), false)},
			{Label: tx["s.save"]},
			{Label: tx["s.quit"]},
		}
		i, err := t.menu(tx["s.title"], items, pos)
		if err != nil {
			return next, false, err
		}
		pos = i
		switch i {
		case 0:
			langs := []choice{{Label: "English", Value: "en"}, {Label: "Русский", Value: "ru"}}
			j, err := t.menu("Language / Язык", langs, map[string]int{"en": 0, "ru": 1}[next.Lang])
			if err == nil {
				next.Lang = langs[j].Value
			}
		case 1:
			rts := []choice{
				{Label: "Claude Code", Value: "claude"}, {Label: "Codex", Value: "codex"},
				{Label: "Qwen Code", Value: "qwen"}, {Label: "GigaCode", Value: "gigacode"},
				{Label: "API", Hint: tx["api.hint"], Value: "api"},
				{Label: "Script", Hint: tx["script.hint"], Value: "script"},
			}
			def := 0
			for k, r := range rts {
				if r.Value == next.Runtime {
					def = k
				}
			}
			j, err := t.menu(tx["runtime"], rts, def)
			if err == nil && rts[j].Value != next.Runtime {
				next.Runtime = rts[j].Value
				next.Model = ""
				if next.Runtime != "script" { // the old model belongs to the old CLI
					if m, err := askModel(t, tx, next.Runtime, "", false); err == nil {
						next.Model = m
					}
				}
			}
		case 2:
			if next.Runtime == "script" {
				continue
			}
			if m, err := askModel(t, tx, next.Runtime, next.Model, false); err == nil {
				next.Model = m
			}
		case 3:
			if d, err := askOpenSpec(t, tx, root, next.OpenSpec); err == nil {
				next.OpenSpec = d
			}
		case 4:
			return next, true, nil
		case 5:
			return cur, false, nil
		}
	}
}

func modelText(s scaffold.Settings, tx map[string]string) string {
	switch {
	case s.Runtime == "script":
		return "—"
	case s.Model == "":
		return tx["cli.default"]
	}
	return s.Model
}

func openSpecText(s scaffold.Settings, tx map[string]string) string {
	if s.OpenSpec == "" {
		return tx["os.off"]
	}
	return s.OpenSpec
}

// askOpenSpec offers the found openspec/ folder, another path, or none.
func askOpenSpec(t *tui, tx map[string]string, root, current string) (string, error) {
	var opts []choice
	if found := openspec.Detect(root); found != "" {
		opts = append(opts, choice{Label: found, Hint: tx["os.yesHint"], Value: found})
	}
	opts = append(opts,
		choice{Label: tx["os.other"], Hint: tx["os.otherHint"], Value: "\x00other"},
		choice{Label: tx["os.off"], Value: ""})
	def := len(opts) - 1
	for i, o := range opts {
		if o.Value == current {
			def = i
		}
	}
	i, err := t.menu("OpenSpec", opts, def)
	if err != nil || opts[i].Value != "\x00other" {
		return opts[max(i, 0)].Value, err
	}
	for {
		d, err := t.input(tx["os.path"])
		if err != nil || strings.TrimSpace(d) == "" {
			return current, err
		}
		d = filepath.ToSlash(filepath.Clean(strings.TrimSpace(d)))
		if err := checkOpenSpec(root, d); err != nil {
			fmt.Fprintln(t.out, t.s.yellow("  "+err.Error()))
			continue
		}
		return d, nil
	}
}

// checkOpenSpec makes sure dir (relative to root) is an OpenSpec folder.
func checkOpenSpec(root, dir string) error {
	if dir == "" {
		return nil
	}
	full := dir
	if !filepath.IsAbs(dir) {
		full = filepath.Join(root, dir)
	}
	if !openspec.IsDir(full) {
		return fmt.Errorf("%s is not an OpenSpec folder (no changes/ or specs/ inside)", dir)
	}
	return nil
}

func pad(s string, n int) string {
	if l := len([]rune(s)); l < n {
		return s + strings.Repeat(" ", n-l)
	}
	return s + " "
}

func printSettings(out io.Writer, s style, cur scaffold.Settings, mixed bool) {
	tx := initText[cur.Lang]
	fmt.Fprintf(out, "%s%s\n", pad(tx["s.lang"], 14), langNames[cur.Lang])
	fmt.Fprintf(out, "%s%s\n", pad(tx["s.cli"], 14), runtimeNames[cur.Runtime])
	m := modelText(cur, tx)
	if mixed {
		m += " (" + tx["s.mixed"] + ")"
	}
	fmt.Fprintf(out, "%s%s\n", pad(tx["s.model"], 14), m)
	fmt.Fprintf(out, "%s%s\n", pad("OpenSpec", 14), openSpecText(cur, tx))
}
