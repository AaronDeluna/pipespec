package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/runner"
	"github.com/AaronDeluna/pipespec/internal/scaffold"
	"github.com/AaronDeluna/pipespec/internal/task"
	"github.com/AaronDeluna/pipespec/internal/trace"
)

func newInitCmd(opts *options) *cobra.Command {
	var runtime string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Создать pipespec/ с примером флоу",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir := filepath.Join(opts.dir, flow.DirName)
			created, err := scaffold.Init(dir, runtime)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			for _, f := range created {
				fmt.Fprintln(out, "  +", f)
			}
			fmt.Fprintf(out, "\nГотово. Поправь флоу в %s и проверь: pipespec flow validate\n", filepath.Join(flow.DirName, flow.ConfigFile))
			return nil
		},
	}
	cmd.Flags().StringVar(&runtime, "runtime", "claude", "рантайм агентов: "+strings.Join(scaffold.Runtimes, ", "))
	return cmd
}

func newFlowCmd(opts *options) *cobra.Command {
	cmd := &cobra.Command{Use: "flow", Short: "Работа с флоу"}
	cmd.AddCommand(&cobra.Command{
		Use:   "validate",
		Short: "Проверить pipespec.yaml и папки агентов",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			issues := flow.Validate(p, adapter.Has)
			out := cmd.OutOrStdout()
			for _, i := range issues {
				fmt.Fprintln(out, i)
			}
			if flow.HasErrors(issues) {
				return &ExitError{Code: 1, Msg: "флоу с ошибками"}
			}
			fmt.Fprintln(out, "✓ флоу в порядке")
			return nil
		},
	})
	return cmd
}

func newRunCmd(opts *options) *cobra.Command {
	var from, text string
	var noBus bool
	cmd := &cobra.Command{
		Use:   "run <task-id>",
		Short: "Запустить новую задачу или продолжить начатую",
		Long: "Запускает задачу по флоу или продолжает её с того места, где она остановилась.\n" +
			"Описание новой задачи берётся из --from, -m или из готового pipespec/tasks/<id>/task.md.",
		Example: "  pipespec run PVATF-123 --from ticket.md\n  pipespec run PVATF-123",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.validProject()
			if err != nil {
				return err
			}
			desc := text
			if from != "" {
				data, err := os.ReadFile(from)
				if err != nil {
					return err
				}
				desc = string(data)
			}
			r := runner.New(p, cmd.OutOrStdout())
			if !noBus {
				if r.BusCommand, err = os.Executable(); err != nil {
					return err
				}
			}
			state, err := r.Run(cmd.Context(), args[0], desc)
			if err != nil {
				return err
			}
			if state == task.Escalated {
				return &ExitError{Code: 2, Msg: "задача эскалирована"}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "файл с описанием новой задачи")
	cmd.Flags().StringVarP(&text, "message", "m", "", "описание новой задачи текстом")
	cmd.Flags().BoolVar(&noBus, "no-bus", false, "не подключать агентам шину (тул ask)")
	cmd.MarkFlagsMutuallyExclusive("from", "message")
	return cmd
}

func newStatusCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "status <task-id>",
		Short: "Показать, где сейчас задача",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			t, err := task.Open(p.TasksDir(), args[0])
			if err != nil {
				return err
			}
			s := t.Status
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Задача:    %s\n", s.Task)
			fmt.Fprintf(out, "Состояние: %s\n", stateText(s.State))
			fmt.Fprintf(out, "Шаг:       %d (%s), попытка %d\n", s.Step, s.Agent, s.Attempt)
			if s.Reason != "" {
				fmt.Fprintf(out, "Причина:   %s\n", s.Reason)
			}
			if s.Feedback != "" {
				fmt.Fprintf(out, "Замечания: %s\n", s.Feedback)
			}
			fmt.Fprintf(out, "Папка:     %s\n", t.Dir)
			fmt.Fprintf(out, "Обновлено: %s\n", s.Updated.Local().Format("2006-01-02 15:04:05"))
			return nil
		},
	}
}

func newApproveCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "approve <task-id>",
		Short: "Принять шаг, который ждёт человека",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.validProject()
			if err != nil {
				return err
			}
			return runner.New(p, cmd.OutOrStdout()).Approve(args[0])
		},
	}
}

func newRejectCmd(opts *options) *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:     "reject <task-id> -m <причина>",
		Short:   "Отклонить шаг, который ждёт человека",
		Example: `  pipespec reject PVATF-123 -m "в плане нет отката миграции"`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(reason) == "" {
				return errors.New("укажи причину: -m \"...\" — агент получит её как замечание")
			}
			p, err := opts.validProject()
			if err != nil {
				return err
			}
			return runner.New(p, cmd.OutOrStdout()).Reject(args[0], reason)
		},
	}
	cmd.Flags().StringVarP(&reason, "message", "m", "", "что не так (уйдёт агенту)")
	return cmd
}

func newTraceCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "trace <task-id>",
		Short: "Показать историю задачи: шаги, гейты, токены",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			t, err := task.Open(p.TasksDir(), args[0])
			if err != nil {
				return err
			}
			events, err := trace.Read(t.TracePath())
			if err != nil {
				return err
			}
			printTrace(cmd, events)
			return nil
		},
	}
}

func newArchiveCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "archive <task-id>",
		Short: "Убрать задачу в tasks/archive/<год-месяц>/",
		Long:  "Выполненные задачи уходят в архив сами. Команда нужна для брошенных или эскалированных задач.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			t, err := task.Open(p.TasksDir(), args[0])
			if err != nil {
				return err
			}
			if err := t.Archive(p.TasksDir(), time.Now()); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "✓ %s → %s\n", t.ID, t.Dir)
			return nil
		},
	}
}

func printTrace(cmd *cobra.Command, events []trace.Event) {
	out := cmd.OutOrStdout()
	var in, outTok int
	for _, e := range events {
		line := e.Time.Local().Format("01-02 15:04:05") + "  " + fmt.Sprintf("%-17s", e.Event)
		if e.Step > 0 {
			line += fmt.Sprintf(" %d", e.Step)
		}
		if e.Agent != "" {
			line += " " + e.Agent
		}
		if e.Attempt > 0 {
			line += fmt.Sprintf(" #%d", e.Attempt)
		}
		if e.Detail != "" {
			line += "  " + e.Detail
		}
		if e.DurationMs > 0 {
			line += fmt.Sprintf("  %s", (time.Duration(e.DurationMs) * time.Millisecond).Round(time.Second))
		}
		if e.InputTokens+e.OutputTokens > 0 {
			line += fmt.Sprintf("  токены %d/%d", e.InputTokens, e.OutputTokens)
		}
		in += e.InputTokens
		outTok += e.OutputTokens
		fmt.Fprintln(out, line)
	}
	if in+outTok > 0 {
		fmt.Fprintf(out, "\nВсего токенов: вход %d, выход %d\n", in, outTok)
	}
}

func stateText(s task.State) string {
	switch s {
	case task.Running:
		return "в работе"
	case task.WaitingApproval:
		return "ждёт апрува (pipespec approve / reject)"
	case task.Escalated:
		return "эскалирована, нужен человек"
	case task.Done:
		return "выполнена"
	}
	return string(s)
}
