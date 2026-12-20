// Package task keeps the state of one task: its folder, status.yaml and
// trace.jsonl.
//
// All state changes go through Task.Apply. It updates status.yaml and writes
// the matching event to trace.jsonl in one call, so the two never disagree.
package task

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/AaronDeluna/pipespec/internal/trace"
)

// File and folder names inside a task folder.
const (
	DescriptionFile = "task.md"
	StatusFile      = "status.yaml"
	TraceFile       = "trace.jsonl"
	MessagesDir     = "messages"
	HandoffFile     = "handoff.md"
	ArchiveDir      = "archive"
)

// State of a task.
type State string

const (
	Running         State = "running"          // a step is in progress or can be started
	WaitingApproval State = "waiting_approval" // a human gate waits for `pipespec approve`
	Escalated       State = "escalated"        // the runner gave up; a human has to look
	Done            State = "done"             // the last step passed
)

// Status is the content of status.yaml.
type Status struct {
	Task     string         `yaml:"task"`
	State    State          `yaml:"state"`
	Step     int            `yaml:"step"` // 1-based, matches the stage folder prefix
	Agent    string         `yaml:"agent"`
	Attempt  int            `yaml:"attempt"`            // attempts made at the current step
	Phase    Phase          `yaml:"phase,omitempty"`    // what the current attempt is doing; kept when the run stops
	Input    string         `yaml:"input,omitempty"`    // handoff given to the current step, relative to the task folder
	Feedback string         `yaml:"feedback,omitempty"` // why the step is being redone, relative to the task folder
	Returns  map[string]int `yaml:"returns,omitempty"`  // on_fail returns per step agent
	Reason   string         `yaml:"reason,omitempty"`   // why the task is escalated
	Updated  time.Time      `yaml:"updated"`
}

// Phase is where an attempt of a step is. It is written before the work
// starts, so after Ctrl+C or a crash the next run knows what was cut off.
type Phase string

const (
	PhaseAgent Phase = "agent" // the agent works
	PhaseGate  Phase = "gate"  // the agent finished, the gate checks its result
)

// Task is an open task folder.
type Task struct {
	ID     string
	Dir    string
	Status Status
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// CheckID rejects ids that are not safe as folder names.
func CheckID(id string) error {
	if !idPattern.MatchString(id) || id == ArchiveDir {
		return fmt.Errorf("invalid task id %q: use letters, digits, '.', '_' and '-'", id)
	}
	return nil
}

// ErrNotFound means there is no task with this id, active or archived.
var ErrNotFound = errors.New("task not found")

// Create makes a new task folder with task.md and an initial status.
func Create(tasksDir, id, description string, first string) (*Task, error) {
	if err := CheckID(id); err != nil {
		return nil, err
	}
	dir := filepath.Join(tasksDir, id)
	if _, err := os.Stat(filepath.Join(dir, StatusFile)); err == nil {
		return nil, fmt.Errorf("task %s already exists", id)
	}
	descPath := filepath.Join(dir, DescriptionFile)
	if _, err := os.Stat(descPath); err != nil && description == "" {
		return nil, fmt.Errorf("no task description: create %s or pass it with --from", descPath)
	}
	if err := os.MkdirAll(filepath.Join(dir, MessagesDir), 0o755); err != nil {
		return nil, err
	}
	if description != "" {
		if err := os.WriteFile(descPath, []byte(description), 0o644); err != nil {
			return nil, err
		}
	}
	t := &Task{ID: id, Dir: dir}
	err := t.Apply(trace.Event{Event: trace.TaskCreated, Step: 1, Agent: first}, func(s *Status) {
		*s = Status{Task: id, State: Running, Step: 1, Agent: first}
	})
	return t, err
}

// Open finds a task by id: first among active tasks, then in the archive.
func Open(tasksDir, id string) (*Task, error) {
	if err := CheckID(id); err != nil {
		return nil, err
	}
	dir := filepath.Join(tasksDir, id)
	if _, err := os.Stat(filepath.Join(dir, StatusFile)); err != nil {
		matches, _ := filepath.Glob(filepath.Join(tasksDir, ArchiveDir, "*", id, StatusFile))
		if len(matches) == 0 {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		sort.Strings(matches)
		dir = filepath.Dir(matches[len(matches)-1])
	}
	t := &Task{ID: id, Dir: dir}
	data, err := os.ReadFile(filepath.Join(dir, StatusFile))
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, &t.Status); err != nil {
		return nil, fmt.Errorf("%s: %w", StatusFile, err)
	}
	return t, nil
}

// Exists reports whether an active task with this id exists.
func Exists(tasksDir, id string) bool {
	_, err := os.Stat(filepath.Join(tasksDir, id, StatusFile))
	return err == nil
}

// Apply changes the status and records the event in the trace. change may be
// nil when the event does not change the status (for example agent_finished).
func (t *Task) Apply(ev trace.Event, change func(*Status)) error {
	if change != nil {
		next := t.Status
		if next.Returns != nil { // do not share the map with the old value
			next.Returns = make(map[string]int, len(t.Status.Returns))
			for k, v := range t.Status.Returns {
				next.Returns[k] = v
			}
		}
		change(&next)
		next.Updated = time.Now().UTC().Truncate(time.Second)
		if err := writeStatus(filepath.Join(t.Dir, StatusFile), next); err != nil {
			return err
		}
		t.Status = next
	}
	return trace.Append(t.TracePath(), ev)
}

// TracePath returns the path to trace.jsonl.
func (t *Task) TracePath() string { return filepath.Join(t.Dir, TraceFile) }

// StageDir returns the folder of a step, for example 02-developer.
func (t *Task) StageDir(step int, agent string) string {
	return filepath.Join(t.Dir, StageName(step, agent))
}

// StageName returns the folder name of a step, for example 02-developer.
func StageName(step int, agent string) string {
	return fmt.Sprintf("%02d-%s", step, agent)
}

// Rel returns path relative to the task folder, for status.yaml.
func (t *Task) Rel(path string) string {
	if rel, err := filepath.Rel(t.Dir, path); err == nil {
		return filepath.ToSlash(rel)
	}
	return path
}

// Abs turns a path from status.yaml back into an absolute one.
func (t *Task) Abs(rel string) string {
	if rel == "" {
		return ""
	}
	return filepath.Join(t.Dir, filepath.FromSlash(rel))
}

// Archive moves a task folder to tasks/archive/<yyyy-mm>/<id>.
func (t *Task) Archive(tasksDir string, now time.Time) error {
	if filepath.Base(filepath.Dir(filepath.Dir(t.Dir))) == ArchiveDir {
		return fmt.Errorf("task %s is already archived", t.ID)
	}
	dest := filepath.Join(tasksDir, ArchiveDir, now.Format("2006-01"), t.ID)
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("%s already exists in the archive", dest)
	}
	rel, _ := filepath.Rel(tasksDir, dest)
	if err := t.Apply(trace.Event{Event: trace.TaskArchived, Detail: filepath.ToSlash(rel)}, nil); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if err := os.Rename(t.Dir, dest); err != nil {
		return err
	}
	t.Dir = dest
	return nil
}

func writeStatus(path string, s Status) error {
	data, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// List returns active tasks (not archived), sorted by id.
func List(tasksDir string) ([]*Task, error) {
	entries, err := os.ReadDir(tasksDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var tasks []*Task
	for _, e := range entries {
		if !e.IsDir() || e.Name() == ArchiveDir || !Exists(tasksDir, e.Name()) {
			continue
		}
		t, err := Open(tasksDir, e.Name())
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

// Queue returns what `pipespec run` without an id should take, sorted by id:
// new task folders that have only task.md, and active tasks that are running
// or wait for approval. Escalated tasks are returned apart: a human has to
// look at them first, so they run only when named explicitly.
func Queue(tasksDir string) (ready, escalated []string, err error) {
	entries, err := os.ReadDir(tasksDir)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		id := e.Name()
		if !e.IsDir() || id == ArchiveDir || CheckID(id) != nil {
			continue
		}
		if !Exists(tasksDir, id) {
			if _, err := os.Stat(filepath.Join(tasksDir, id, DescriptionFile)); err == nil {
				ready = append(ready, id) // a new task, described but never started
			}
			continue
		}
		t, err := Open(tasksDir, id)
		if err != nil {
			return nil, nil, err
		}
		switch t.Status.State {
		case Running, WaitingApproval:
			ready = append(ready, id)
		case Escalated:
			escalated = append(escalated, id)
		}
	}
	return ready, escalated, nil
}
