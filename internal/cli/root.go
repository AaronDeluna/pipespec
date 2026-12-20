// Package cli wires the pipespec commands together. Commands stay thin: they
// parse flags, load the project and call the packages that do the work.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/spf13/cobra"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/flow"
)

// Version is set at build time: -ldflags "-X .../internal/cli.Version=v0.1.0".
// Without it, the module version from `go install ...@v0.1.0` is used.
var Version = "dev"

func init() {
	if Version != "dev" {
		return
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		Version = info.Main.Version
	}
}

// ExitError carries a specific exit code up to main.
type ExitError struct {
	Code int
	Msg  string
}

func (e *ExitError) Error() string { return e.Msg }

// interrupted reports a run stopped with Ctrl+C: nothing is lost, the step
// starts again next time.
func interrupted(out io.Writer, lang, again string) error {
	say(out, lang, "\n⏹ stopped. Continue from the same step: %s\n", again)
	return &ExitError{Code: 130, Msg: "interrupted"}
}

type options struct {
	dir string // -C: where to start looking for pipespec/
}

// NewRoot builds the command tree.
func NewRoot() *cobra.Command {
	opts := &options{}
	root := &cobra.Command{
		Use:           "pipespec",
		Short:         "Runs a task through a chain of isolated AI agents",
		Long:          "PipeSpec runs a task through a flow: a chain of isolated agents with a gate after every step.\nThe flow is described in pipespec/pipespec.yaml.",
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return insideStep(cmd)
		},
	}
	root.PersistentFlags().StringVarP(&opts.dir, "dir", "C", ".", "project folder (default: current)")

	root.AddCommand(
		newInitCmd(opts),
		newSettingsCmd(opts),
		newHubCmd(opts),
		newAgentCmd(opts),
		newCommandsCmd(opts),
		newFlowCmd(opts),
		newRunCmd(opts),
		newChangeCmd(opts),
		newStatusCmd(opts),
		newApproveCmd(opts),
		newRejectCmd(opts),
		newTraceCmd(opts),
		newArchiveCmd(opts),
		newBusCmd(),
	)
	return root
}

// project finds and loads the project.
func (o *options) project() (*flow.Project, error) {
	root, err := flow.Find(o.dir)
	if err != nil {
		return nil, err
	}
	return flow.Load(root)
}

// validProject loads the project and refuses to work with an invalid config.
func (o *options) validProject() (*flow.Project, error) {
	p, err := o.project()
	if err != nil {
		return nil, err
	}
	issues := flow.Validate(p, adapter.Has)
	if flow.HasErrors(issues) {
		for _, i := range issues {
			if i.Level == flow.Error {
				fmt.Fprintln(os.Stderr, i)
			}
		}
		return nil, errors.New("config has errors, details: pipespec flow validate")
	}
	return p, nil
}
