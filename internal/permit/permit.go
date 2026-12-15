// Package permit forwards an agent's permission requests ("may I run this
// command?") to the person at the terminal.
//
// The agent's CLI asks the bus MCP server, which runs as a child process of
// the agent and has no terminal. The bus forwards the request over a local
// unix socket to the Broker inside `pipespec run`, which owns the terminal and
// asks the person. One request is asked at a time.
package permit

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
)

// Request is one action an agent wants to take.
type Request struct {
	Agent string          `json:"agent"`
	Tool  string          `json:"tool"`  // for example Bash, Edit, WebFetch
	Input json.RawMessage `json:"input"` // the tool's arguments as the CLI sent them
}

// Decision is the answer to a Request.
type Decision struct {
	Allow   bool   `json:"allow"`
	Message string `json:"message,omitempty"` // why it was denied; the agent sees it
}

// Decider answers a request, usually by asking a person.
type Decider func(Request) Decision

// Broker listens for requests and answers them with a Decider.
type Broker struct {
	ln     net.Listener
	dir    string
	decide Decider
	mu     sync.Mutex // one question at a time
	wg     sync.WaitGroup
}

// Listen starts a broker on a fresh unix socket in a temp folder.
func Listen(decide Decider) (*Broker, error) {
	dir, err := os.MkdirTemp("", "pipespec-")
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("unix", filepath.Join(dir, "permit.sock"))
	if err != nil {
		os.Remove(dir)
		return nil, err
	}
	b := &Broker{ln: ln, dir: dir, decide: decide}
	b.wg.Add(1)
	go b.serve()
	return b, nil
}

// Addr is what the bus needs to reach the broker.
func (b *Broker) Addr() string { return b.ln.Addr().String() }

// Close stops the broker and removes its socket.
func (b *Broker) Close() error {
	err := b.ln.Close()
	b.wg.Wait()
	os.RemoveAll(b.dir)
	return err
}

func (b *Broker) serve() {
	defer b.wg.Done()
	for {
		conn, err := b.ln.Accept()
		if err != nil {
			return // closed
		}
		b.wg.Add(1)
		go func() {
			defer b.wg.Done()
			defer conn.Close()
			var req Request
			if err := json.NewDecoder(conn).Decode(&req); err != nil {
				return
			}
			b.mu.Lock()
			d := b.decide(req)
			b.mu.Unlock()
			json.NewEncoder(conn).Encode(d)
		}()
	}
}

// Ask sends a request to the broker at addr and waits for the answer.
func Ask(ctx context.Context, addr string, req Request) (Decision, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", addr)
	if err != nil {
		return Decision{}, fmt.Errorf("cannot reach pipespec run: %w", err)
	}
	defer conn.Close()
	go func() { // unblock the read when the agent gives up
		<-ctx.Done()
		conn.Close()
	}()
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return Decision{}, err
	}
	var d Decision
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&d); err != nil {
		return Decision{}, fmt.Errorf("no answer from pipespec run: %w", err)
	}
	return d, nil
}
