package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/slash"
)

func newCommandsCmd(opts *options) *cobra.Command {
	var remove bool
	cmd := &cobra.Command{
		Use:   "commands [tool...]",
		Short: "Install /pipe: slash commands for the AI you chat with in this project",
		Long: "Writes /pipe: slash commands and a pipespec skill into the project, so that\n" +
			"the AI you chat with here can run tasks, approve steps, explain a trace,\n" +
			"change the flow and create agents:\n\n" +
			"  /pipe:status  /pipe:run  /pipe:approve  /pipe:reject\n" +
			"  /pipe:trace   /pipe:change  /pipe:flow  /pipe:agent\n\n" +
			"Tools: " + toolList() + ".\n" +
			"Without arguments it refreshes the commands already installed, or installs\n" +
			"them for the tools whose folder the project has (.claude, .qwen, ...).\n" +
			"Only files PipeSpec generated are ever rewritten or removed.",
		Example: "  pipespec commands                 # refresh, or install for the tools found\n" +
			"  pipespec commands claude qwen     # these tools\n" +
			"  pipespec commands --remove        # remove every generated command",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			root, err := projectRoot(opts.dir)
			if err != nil {
				return err
			}
			tools := args
			if remove {
				if len(tools) == 0 {
					tools = slash.Installed(root)
				}
				res, err := slash.Remove(root, tools)
				if err != nil {
					return err
				}
				if len(res.Removed) == 0 {
					fmt.Fprintln(out, "No generated commands found.")
				}
				for _, f := range res.Removed {
					fmt.Fprintln(out, "  - "+filepath.ToSlash(f))
				}
				return nil
			}
			if len(tools) == 0 {
				tools = slash.Installed(root)
			}
			if len(tools) == 0 {
				tools = slash.Detect(root)
			}
			if len(tools) == 0 {
				return fmt.Errorf("no AI tool folder found here (.claude, .qwen, ...): name the tools, e.g. `pipespec commands claude`; known: %s", toolList())
			}
			return installCommands(out, root, tools)
		},
	}
	cmd.Flags().BoolVar(&remove, "remove", false, "remove the generated commands (of the named tools, or of all)")
	return cmd
}

func toolList() string { return strings.Join(slash.IDs(), ", ") }

// projectRoot is the folder that holds pipespec/: found upwards from dir,
// or dir itself.
func projectRoot(dir string) (string, error) {
	if root, err := flow.Find(dir); err == nil {
		return root, nil
	}
	return filepath.Abs(dir)
}

func installCommands(out io.Writer, root string, tools []string) error {
	res, err := slash.Install(root, tools)
	if err != nil {
		return err
	}
	for _, f := range res.Written {
		fmt.Fprintln(out, "  + "+filepath.ToSlash(f))
	}
	for _, f := range res.Removed {
		fmt.Fprintln(out, "  - "+filepath.ToSlash(f))
	}
	for _, f := range res.Kept {
		fmt.Fprintln(out, "  ! "+filepath.ToSlash(f)+": your own file, not touched")
	}
	fmt.Fprintln(out, typedHint(tools, projectLang(root)))
	return nil
}

// typedHint says how to call the commands in the chat, in the language of
// the project's texts.
func typedHint(tools []string, lang string) string {
	var order []string
	names := map[string][]string{}
	for _, id := range tools {
		if t, ok := slash.Lookup(id); ok {
			if names[t.Typed] == nil {
				order = append(order, t.Typed)
			}
			names[t.Typed] = append(names[t.Typed], t.Name)
		}
	}
	var parts []string
	for _, typed := range order {
		what := "<what to do>"
		if lang == "ru" {
			what = "<что сделать>"
		}
		parts = append(parts, typed+" TASK-1 "+what+" ("+strings.Join(names[typed], ", ")+")")
	}
	if lang == "ru" {
		return "В чате: " + strings.Join(parts, "; ") + ". Если инструмент открыт, перезапусти его."
	}
	return "In the chat: " + strings.Join(parts, "; ") + ". Restart the tool if it is open."
}

// projectLang is the lang of the project's pipespec.yaml, "en" if unknown.
func projectLang(root string) string {
	p, err := flow.Load(root)
	if err != nil || p.Config.Lang == "" {
		return "en"
	}
	return p.Config.Lang
}

// initTools picks the tools init installs commands for: the agent CLI chosen
// and the tools whose folder the project already has.
func initTools(root, runtime, flag string) []string {
	if flag == "none" {
		return nil
	}
	if flag != "" {
		return splitList(flag)
	}
	seen := map[string]bool{}
	var ids []string
	add := func(id string) {
		if _, ok := slash.Lookup(id); ok && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	add(runtime)
	for _, id := range slash.Detect(root) {
		add(id)
	}
	return ids
}

// insideStep refuses commands that move a task when an agent of a running
// step calls them: a step must not start or judge tasks.
func insideStep(cmd *cobra.Command) error {
	if os.Getenv("PIPESPEC_TASK_ID") == "" {
		return nil
	}
	switch cmd.Name() {
	case "run", "change", "approve", "reject", "archive":
		return fmt.Errorf("pipespec %s cannot run inside a step of task %s: it is for the user, not for an agent", cmd.Name(), os.Getenv("PIPESPEC_TASK_ID"))
	}
	return nil
}
