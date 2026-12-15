package bus

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Default limits. Where they will live in pipespec.yaml is an open question,
// see docs/decisions.md.
const (
	MaxQuestionsPerStage = 5
	MaxAskDepth          = 2
)

// Asker is the agent that started this bus server.
type Asker struct {
	Agent string
	Step  int    // 1-based step of the asker in the pipeline
	Stage string // stage folder name of the asker
	Depth int    // 0 for an agent run by the runner, +1 for each nested question
}

// AnswerFunc wakes up another agent to answer a question. It is provided by
// the runner, which knows how to start agents.
type AnswerFunc func(ctx context.Context, to string, question string, asker Asker) (string, error)

// Server is the bus as seen by one agent.
type Server struct {
	Store    Store
	Asker    Asker
	Pipeline []string // agent names in pipeline order
	Answer   AnswerFunc
}

// AskInput is the input of the ask tool.
type AskInput struct {
	To       string `json:"to" jsonschema:"имя агента предыдущего этапа"`
	Question string `json:"question" jsonschema:"вопрос, понятный без контекста твоего этапа"`
}

// AskOutput is the result of the ask tool.
type AskOutput struct {
	Answer string `json:"answer"`
}

// InboxOutput is the result of the read_inbox tool.
type InboxOutput struct {
	Messages []InboxMessage `json:"messages"`
}

// InboxMessage is one message in the inbox.
type InboxMessage struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
	From string `json:"from"`
	Body string `json:"body"`
}

// Serve runs the MCP server over stdio until the client disconnects.
func (s *Server) Serve(ctx context.Context, version string) error {
	srv := mcp.NewServer(&mcp.Implementation{Name: "pipespec-bus", Version: version}, nil)
	mcp.AddTool(srv, &mcp.Tool{
		Name: "ask",
		Description: "Задать вопрос агенту одного из предыдущих этапов. " +
			"Он ответит, опираясь на свой handoff. Используй, только если без ответа нельзя продолжить.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in AskInput) (*mcp.CallToolResult, AskOutput, error) {
		answer, err := s.Ask(ctx, in.To, in.Question)
		return nil, AskOutput{Answer: answer}, err
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "read_inbox",
		Description: "Прочитать сообщения, адресованные тебе.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, InboxOutput, error) {
		msgs, err := s.Store.Inbox(s.Asker.Agent)
		out := InboxOutput{Messages: []InboxMessage{}}
		for _, m := range msgs {
			out.Messages = append(out.Messages, InboxMessage{ID: m.ID, Type: string(m.Type), From: m.From, Body: m.Body})
		}
		return nil, out, err
	})
	return srv.Run(ctx, &mcp.StdioTransport{})
}

// Ask checks the route and limits, records the question, gets the answer and
// records it too.
func (s *Server) Ask(ctx context.Context, to, question string) (string, error) {
	if err := s.CheckAsk(to); err != nil {
		return "", err
	}
	q, err := s.Store.Append(Message{Type: Question, From: s.Asker.Agent, To: to, Stage: s.Asker.Stage, Body: question})
	if err != nil {
		return "", err
	}
	answer, err := s.Answer(ctx, to, question, s.Asker)
	if err != nil {
		return "", fmt.Errorf("агент %s не смог ответить: %w", to, err)
	}
	_, err = s.Store.Append(Message{Type: Answer, From: to, To: s.Asker.Agent, ReplyTo: q.ID, Body: answer})
	return answer, err
}

// CheckAsk enforces the default route rule (ask only earlier steps) and the
// limits.
func (s *Server) CheckAsk(to string) error {
	if s.Asker.Depth >= MaxAskDepth {
		return fmt.Errorf("достигнута максимальная глубина вопросов (%d): ответь сам, опираясь на то, что знаешь", MaxAskDepth)
	}
	allowed := s.Pipeline
	if s.Asker.Step-1 < len(allowed) {
		allowed = allowed[:s.Asker.Step-1]
	}
	ok := false
	for _, a := range allowed {
		ok = ok || a == to
	}
	if !ok {
		if len(allowed) == 0 {
			return fmt.Errorf("на первом этапе спрашивать некого")
		}
		return fmt.Errorf("спрашивать можно только предыдущие этапы: %s", strings.Join(unique(allowed), ", "))
	}
	msgs, err := s.Store.List()
	if err != nil {
		return err
	}
	asked := 0
	for _, m := range msgs {
		if m.Type == Question && m.From == s.Asker.Agent && m.Stage == s.Asker.Stage {
			asked++
		}
	}
	if asked >= MaxQuestionsPerStage {
		return fmt.Errorf("лимит вопросов на этап исчерпан (%d)", MaxQuestionsPerStage)
	}
	return nil
}

func unique(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}
