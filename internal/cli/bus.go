package cli

import (
	"context"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/AaronDeluna/pipespec/internal/bus"
	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/runner"
	"github.com/AaronDeluna/pipespec/internal/task"
)

// newBusCmd is started by agent CLIs as an MCP server, not by people.
func newBusCmd() *cobra.Command {
	var projectDir, taskID, agentName string
	var permitAddr string
	var step, depth int
	serve := &cobra.Command{
		Use:   "serve",
		Short: "Bus MCP server for one agent (started by the runner)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := flow.Load(projectDir)
			if err != nil {
				return err
			}
			t, err := task.Open(p.TasksDir(), taskID)
			if err != nil {
				return err
			}
			var names []string
			if p.Config.Flows != nil {
				for _, s := range p.Config.Flows.Pipeline {
					names = append(names, s.Agent)
				}
			}
			r := runner.New(p, nil)
			if r.BusCommand, err = os.Executable(); err != nil { // nested questions need the bus too
				return err
			}
			r.PermitAddr = permitAddr
			srv := &bus.Server{
				Store:     bus.Store{Dir: filepath.Join(t.Dir, task.MessagesDir)},
				Asker:     bus.Asker{Agent: agentName, Step: step, Stage: task.StageName(step, agentName), Depth: depth},
				Pipeline:  names,
				Permit:    permitAddr,
				TracePath: t.TracePath(),
				Answer: func(ctx context.Context, to, question string, asker bus.Asker) (string, error) {
					return r.Answer(ctx, taskID, to, question, asker)
				},
			}
			return srv.Serve(cmd.Context(), Version)
		},
	}
	serve.Flags().StringVar(&projectDir, "project", ".", "project root")
	serve.Flags().StringVar(&taskID, "task", "", "task id")
	serve.Flags().StringVar(&agentName, "agent", "", "agent the server serves")
	serve.Flags().IntVar(&step, "step", 1, "agent's step number")
	serve.Flags().IntVar(&depth, "depth", 0, "question chain depth")
	serve.Flags().StringVar(&permitAddr, "permit", "", "permission broker address")
	for _, f := range []string{"task", "agent"} {
		_ = serve.MarkFlagRequired(f)
	}

	cmd := &cobra.Command{Use: "bus", Short: "Agent message bus", Hidden: true}
	cmd.AddCommand(serve)
	return cmd
}
