// Package bus is how agents talk to each other: typed messages stored as
// files in tasks/<id>/messages/, and an MCP server that agents call.
//
// There is no free chat. An agent can only ask an earlier step of the
// pipeline, within limits on how many questions a stage may ask and how deep
// a chain of questions may go.
package bus

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Type of a message.
type Type string

const (
	Handoff  Type = "handoff"  // a step passed its result to the next one
	Question Type = "question" // an agent asks an earlier step
	Answer   Type = "answer"   // the reply to a question
	Reject   Type = "reject"   // a step was returned to an earlier one
)

// Message is one file in messages/. The header is YAML, the body is plain text.
type Message struct {
	ID      int       `yaml:"id"`
	Type    Type      `yaml:"type"`
	From    string    `yaml:"from"`
	To      string    `yaml:"to"`
	Stage   string    `yaml:"stage,omitempty"` // stage of the sender, for example 02-developer
	ReplyTo int       `yaml:"reply_to,omitempty"`
	Time    time.Time `yaml:"time"`
	Body    string    `yaml:"-"`
}

// Store is the messages/ folder of one task.
type Store struct{ Dir string }

// Append saves a message and returns it with its id. Ids are sequential; two
// processes writing at once get different ids thanks to exclusive create.
func (s Store) Append(m Message) (Message, error) {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return m, err
	}
	if m.Time.IsZero() {
		m.Time = time.Now().UTC().Truncate(time.Second)
	}
	existing, err := s.List()
	if err != nil {
		return m, err
	}
	m.ID = len(existing) + 1
	for tries := 0; tries < 100; tries, m.ID = tries+1, m.ID+1 {
		name := fmt.Sprintf("%04d-%s-%s-to-%s.md", m.ID, m.Type, m.From, m.To)
		f, err := os.OpenFile(filepath.Join(s.Dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return m, err
		}
		defer f.Close()
		_, err = f.Write(encode(m))
		return m, err
	}
	return m, fmt.Errorf("не удалось выбрать номер сообщения в %s", s.Dir)
}

// List returns all messages in id order.
func (s Store) List() ([]Message, error) {
	paths, err := filepath.Glob(filepath.Join(s.Dir, "*.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var msgs []Message
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		m, err := decode(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		msgs = append(msgs, m)
	}
	sort.SliceStable(msgs, func(i, j int) bool { return msgs[i].ID < msgs[j].ID })
	return msgs, nil
}

// Inbox returns messages addressed to an agent.
func (s Store) Inbox(agent string) ([]Message, error) {
	all, err := s.List()
	if err != nil {
		return nil, err
	}
	var out []Message
	for _, m := range all {
		if m.To == agent {
			out = append(out, m)
		}
	}
	return out, nil
}

func encode(m Message) []byte {
	head, _ := yaml.Marshal(m)
	var b bytes.Buffer
	b.WriteString("---\n")
	b.Write(head)
	b.WriteString("---\n")
	b.WriteString(strings.TrimRight(m.Body, "\n"))
	b.WriteString("\n")
	return b.Bytes()
}

func decode(data []byte) (Message, error) {
	var m Message
	text := string(data)
	if !strings.HasPrefix(text, "---\n") {
		return m, errors.New("нет заголовка сообщения")
	}
	head, body, ok := strings.Cut(text[4:], "\n---\n")
	if !ok {
		return m, errors.New("заголовок сообщения не закрыт")
	}
	if err := yaml.Unmarshal([]byte(head), &m); err != nil {
		return m, err
	}
	m.Body = strings.TrimRight(body, "\n")
	return m, nil
}
