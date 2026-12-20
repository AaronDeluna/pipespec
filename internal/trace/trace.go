// Package trace writes and reads trace.jsonl — the full history of a task.
//
// Every line is one JSON event: a step started, an agent finished, a gate
// passed or failed, the task was escalated, and so on. The file is meant for
// machines; people read it through `pipespec trace`.
package trace

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// Event names. Keep them short and stable: other tools may grep for them.
const (
	TaskCreated     = "task_created"
	StepStarted     = "step_started"
	StepContinued   = "step_continued" // an attempt cut off by Ctrl+C or a crash goes on
	GateStarted     = "gate_started"
	AgentFinished   = "agent_finished"
	GatePassed      = "gate_passed"
	GateFailed      = "gate_failed"
	StepRetried     = "step_retried"
	StepReturned    = "step_returned"
	WaitingApproval = "waiting_approval"
	Approved        = "approved"
	Rejected        = "rejected"
	Escalated       = "escalated"
	Resumed         = "resumed"
	TaskDone        = "task_done"
	TaskArchived    = "task_archived"
	Message         = "message"
	Permission      = "permission" // an agent asked to perform an action
)

// Event is one line of trace.jsonl.
type Event struct {
	Time         time.Time `json:"time"`
	Event        string    `json:"event"`
	Step         int       `json:"step,omitempty"` // 1-based, as in stage folder names
	Agent        string    `json:"agent,omitempty"`
	Attempt      int       `json:"attempt,omitempty"`
	Detail       string    `json:"detail,omitempty"`
	DurationMs   int64     `json:"duration_ms,omitempty"`
	InputTokens  int       `json:"input_tokens,omitempty"`
	OutputTokens int       `json:"output_tokens,omitempty"`
}

// Append adds one event to the end of the file. The file is created if needed.
func Append(path string, ev Event) error {
	if ev.Time.IsZero() {
		ev.Time = time.Now()
	}
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// Read returns all events from the file in order.
func Read(path string) ([]Event, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var events []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for n := 1; sc.Scan(); n++ {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var ev Event
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, n, err)
		}
		events = append(events, ev)
	}
	return events, sc.Err()
}
