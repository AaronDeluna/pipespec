package bus

import (
	"context"
	"strings"
	"testing"
)

func TestStoreRoundTrip(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	m1, err := s.Append(Message{Type: Question, From: "dev", To: "an", Stage: "02-dev", Body: "сколько?\nи где?"})
	if err != nil {
		t.Fatal(err)
	}
	m2, _ := s.Append(Message{Type: Answer, From: "an", To: "dev", ReplyTo: m1.ID, Body: "три"})
	if m1.ID != 1 || m2.ID != 2 {
		t.Fatalf("ids = %d, %d", m1.ID, m2.ID)
	}
	msgs, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[0].Body != "сколько?\nи где?" || msgs[1].ReplyTo != 1 {
		t.Fatalf("got %+v", msgs)
	}
	inbox, _ := s.Inbox("dev")
	if len(inbox) != 1 || inbox[0].From != "an" {
		t.Fatalf("inbox = %+v", inbox)
	}
}

func TestAskRoutesAndLimits(t *testing.T) {
	answered := 0
	srv := &Server{
		Store:    Store{Dir: t.TempDir()},
		Asker:    Asker{Agent: "dev", Step: 2, Stage: "02-dev"},
		Pipeline: []string{"an", "dev", "rev"},
		Answer: func(ctx context.Context, to, q string, a Asker) (string, error) {
			answered++
			return "ответ", nil
		},
	}
	ctx := context.Background()

	if _, err := srv.Ask(ctx, "rev", "?"); err == nil || !strings.Contains(err.Error(), "предыдущие этапы") {
		t.Errorf("asking a later step must fail, got %v", err)
	}
	for i := 0; i < MaxQuestionsPerStage; i++ {
		if a, err := srv.Ask(ctx, "an", "?"); err != nil || a != "ответ" {
			t.Fatalf("ask %d: %q %v", i, a, err)
		}
	}
	if _, err := srv.Ask(ctx, "an", "?"); err == nil {
		t.Error("question limit per stage must apply")
	}
	if answered != MaxQuestionsPerStage {
		t.Errorf("answered = %d", answered)
	}

	srv.Asker.Depth = MaxAskDepth
	if err := srv.CheckAsk("an"); err == nil {
		t.Error("depth limit must apply")
	}
}
