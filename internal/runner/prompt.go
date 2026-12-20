package runner

import (
	"fmt"
	"strings"
)

// stepInput is everything the runner tells an agent about its step.
type stepInput struct {
	TaskID      string
	Agent       string
	Step, Total int
	Description string // task.md
	Input       string // handoff of the previous step
	InputFrom   string // which stage the input came from
	Feedback    string // why the step is redone
	TaskDir     string
	StageDir    string
	HandoffPath string
	AskTargets  []string // earlier steps the agent may ask through the bus
	Lang        string   // language of the person watching the run
	Interrupted bool     // the last run of this attempt was cut off
}

// maxInline limits how much of a file goes into the prompt.
const maxInline = 32 * 1024

func stepPrompt(in stepInput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are the agent \"%s\", stage %d of %d in a PipeSpec pipeline. Task %s.\n\n", in.Agent, in.Step, in.Total, in.TaskID)

	b.WriteString("## Task\n\n")
	b.WriteString(clip(in.Description))
	b.WriteString("\n\n")

	if in.Input != "" {
		fmt.Fprintf(&b, "## Result of the previous stage (%s)\n\n%s\n\n", in.InputFrom, clip(in.Input))
	} else if in.Step == 1 {
		b.WriteString("This is the first stage: there is no input from other agents.\n\n")
	}

	if in.Feedback != "" {
		fmt.Fprintf(&b, "## This is another attempt: the previous result was not accepted\n\n%s\n\n", clip(in.Feedback))
	}

	if in.Interrupted {
		b.WriteString("## Your previous run of this stage was cut off\n\nIt stopped before it finished: Ctrl+C, a crash or a power cut. What it did is in the working tree and in your stage folder. Look at them first and continue from there: do not start over, do not redo what is already done.\n\n")
	}

	b.WriteString("## Rules\n\n")
	fmt.Fprintf(&b, "- Task folder: %s. You may read it, but change only your own stage folder there.\n", in.TaskDir)
	fmt.Fprintf(&b, "- Your stage folder: %s. Put your working artifacts there.\n", in.StageDir)
	if len(in.AskTargets) > 0 {
		fmt.Fprintf(&b, "- If you cannot continue without clarification, ask with the ask tool of the pipespec server. You can ask: %s.\n",
			strings.Join(in.AskTargets, ", "))
	}
	b.WriteString("- Give every shell command a short description of what it does and why. A person may have to approve the command and reads this description.\n")
	if in.Lang == "ru" {
		b.WriteString("- The person watching the run reads Russian: write your messages while you work and the descriptions of your commands in Russian. Files keep the language your instructions ask for.\n")
	}
	fmt.Fprintf(&b, "- When you finish, you must write %s: what was done, what the next stage needs to know, what is still open. Without this file the stage does not count.\n", in.HandoffPath)
	return b.String()
}

func answerPrompt(agent, taskID, question, asker, handoff, description string) string {
	return fmt.Sprintf(`You are the agent "%s" in a PipeSpec pipeline, task %s. You have already finished your stage.
The agent "%s" asks you a question. Answer briefly and to the point, based on your result below.
Do not contradict your result. If it has no answer, say so. Do not change any files.

## Task

%s

## Your result (handoff.md)

%s

## Question

%s
`, agent, taskID, asker, clip(description), clip(handoff), question)
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxInline {
		return s
	}
	return s[:maxInline] + "\n\n[…truncated, the full text is in the file]"
}
