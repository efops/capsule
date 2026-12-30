package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

// talk gives a server lines and returns its answers, by id.
func talk(t *testing.T, run func(context.Context, string) toolRun, lines ...string) (map[string]map[string]any, []string) {
	t.Helper()
	var out bytes.Buffer
	s := &mcpServer{name: "tool", about: "about the tool", out: &out, run: run}
	if err := s.serve(strings.NewReader(strings.Join(lines, "\n") + "\n")); err != nil {
		t.Fatal(err)
	}
	answers := map[string]map[string]any{}
	var raw []string
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		raw = append(raw, line)
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("the server wrote a line that is not JSON: %q", line)
		}
		if m["jsonrpc"] != "2.0" {
			t.Fatalf("not a JSON-RPC 2.0 message: %q", line)
		}
		id, _ := json.Marshal(m["id"])
		answers[string(id)] = m
	}
	return answers, raw
}

func TestMCPServer(t *testing.T) {
	var given []string
	run := func(_ context.Context, input string) toolRun {
		given = append(given, input)
		if input == "fail" {
			return toolRun{stdout: []byte("partial"), stderr: []byte("it broke\n"), exit: 3}
		}
		return toolRun{stdout: []byte("ran: " + input + "\n"), record: &logEntry{Seq: 7, Host: "h", Input: "sha256:aa", Output: "sha256:bb"}}
	}
	answers, raw := talk(t, run,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":"p","method":"ping"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"run","arguments":{"input":"echo one\necho two"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"run","arguments":{"input":"fail"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"other","arguments":{"input":"x"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"run","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"resources/list"}`,
		`this is not JSON`,
		`[{"jsonrpc":"2.0","id":8,"method":"ping"}]`,
		``,
		`{"jsonrpc":"2.0","id":9,"result":{}}`,
	)
	result := func(id string) map[string]any {
		t.Helper()
		r, ok := answers[id]["result"].(map[string]any)
		if !ok {
			t.Fatalf("request %s got no result: %v", id, answers[id])
		}
		return r
	}
	code := func(id string) float64 {
		t.Helper()
		e, ok := answers[id]["error"].(map[string]any)
		if !ok {
			t.Fatalf("request %s got no error: %v", id, answers[id])
		}
		return e["code"].(float64)
	}
	if v := result("1")["protocolVersion"]; v != "2025-03-26" {
		t.Errorf("a revision the server speaks must be answered with itself, got %v", v)
	}
	if _, ok := result("1")["capabilities"].(map[string]any)["tools"]; !ok {
		t.Error("initialize does not say that the server has tools")
	}
	if len(result(`"p"`)) != 0 {
		t.Error("ping must be answered with an empty result")
	}
	tools := result("2")["tools"].([]any)
	if len(tools) != 1 || tools[0].(map[string]any)["name"] != "run" || tools[0].(map[string]any)["inputSchema"] == nil {
		t.Errorf("tools/list: %v", tools)
	}
	text := func(id string) string {
		return result(id)["content"].([]any)[0].(map[string]any)["text"].(string)
	}
	if got := text("3"); !strings.HasPrefix(got, "ran: echo one\necho two\n") || !strings.Contains(got, "exit status 0") ||
		!strings.Contains(got, "input sha256:aa") || !strings.Contains(got, "log entry 7 of host h") || result("3")["isError"] != false {
		t.Errorf("a call that went well: %q, isError %v", got, result("3")["isError"])
	}
	if got := text("4"); !strings.Contains(got, "partial\n--- error output ---\nit broke\n") || !strings.Contains(got, "exit status 3") || result("4")["isError"] != true {
		t.Errorf("a call whose run failed: %q, isError %v", got, result("4")["isError"])
	}
	for id, want := range map[string]float64{"5": -32602, "6": -32602, "7": -32601} {
		if got := code(id); got != want {
			t.Errorf("request %s: error %v, want %v", id, got, want)
		}
	}
	if len(given) != 2 {
		t.Errorf("the capsule was run %d times, want 2: only a well-formed call of the tool runs it", len(given))
	}
	parse, batch := 0, 0
	for _, line := range raw {
		if strings.Contains(line, `"code":-32700`) {
			parse++
		}
		if strings.Contains(line, `"code":-32600`) {
			batch++
		}
	}
	if parse != 1 || batch != 1 {
		t.Errorf("a line that is not JSON and a batch must each get one error: got %d and %d in %v", parse, batch, raw)
	}
	if _, answered := answers["9"]; answered || len(raw) != 10 {
		t.Errorf("a notification and a stray answer must get nothing back: %d lines written, %v", len(raw), raw)
	}

	// A revision the server does not speak is answered with the newest it does.
	answers, _ = talk(t, run, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	if v := answers["1"]["result"].(map[string]any)["protocolVersion"]; v != mcpVersions[0] {
		t.Errorf("an unknown revision was answered with %v, want %s", v, mcpVersions[0])
	}
}

func TestMCPCancelAndLimits(t *testing.T) {
	// A call that is cancelled stops its run; the next one still runs.
	started := make(chan struct{}, 1)
	run := func(ctx context.Context, input string) toolRun {
		if input != "slow" {
			return toolRun{stdout: []byte("quick")}
		}
		started <- struct{}{}
		select {
		case <-ctx.Done():
			return toolRun{failure: "the call was cancelled, and the run was stopped"}
		case <-time.After(10 * time.Second):
			return toolRun{stdout: []byte("never cancelled")}
		}
	}
	var out bytes.Buffer
	s := &mcpServer{name: "tool", out: &out, run: run}
	in, feed := newPipe()
	done := make(chan error, 1)
	go func() { done <- s.serve(in) }()
	feed(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"run","arguments":{"input":"slow"}}}`)
	feed(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"run","arguments":{"input":"next"}}}`)
	<-started
	feed(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`)
	feed("")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "the call was cancelled") || strings.Contains(got, "never cancelled") || !strings.Contains(got, "quick") {
		t.Errorf("after a cancellation: %s", got)
	}
	if strings.Index(got, `"id":1`) > strings.Index(got, `"id":2`) {
		t.Errorf("calls were not answered in the order they came: %s", got)
	}

	// Output beyond the limit is dropped and counted, and the run is not stopped for it.
	c := &capped{limit: 10}
	for _, part := range []string{"12345", "6789012", "345"} {
		if n, err := c.Write([]byte(part)); n != len(part) || err != nil {
			t.Fatalf("a write past the limit must still be taken: %d, %v", n, err)
		}
	}
	if c.buf.String() != "1234567890" || c.dropped != 5 {
		t.Errorf("kept %q and dropped %d, want the first 10 bytes and 5", c.buf.String(), c.dropped)
	}
	if got := (toolRun{stdout: []byte("abc"), droppedOut: 5}).text(); !strings.Contains(got, "abc\n[output cut here: 5 bytes more were not kept]") {
		t.Errorf("a cut output must say so: %q", got)
	}
	// A line longer than the limit ends the session with an error, not with memory without end.
	if _, err := readLine(newReader(strings.Repeat("x", 100)+"\n"), 50); err == nil {
		t.Error("a line over the limit was read")
	}
}

// newPipe returns a reader for a server and a function that writes it a
// line; an empty line ends the input.
func newPipe() (*pipeReader, func(string)) {
	p := &pipeReader{lines: make(chan string, 16)}
	return p, func(line string) {
		if line == "" {
			close(p.lines)
			return
		}
		p.lines <- line + "\n"
	}
}

type pipeReader struct {
	lines chan string
	rest  []byte
}

func (p *pipeReader) Read(b []byte) (int, error) {
	if len(p.rest) == 0 {
		line, ok := <-p.lines
		if !ok {
			return 0, io.EOF
		}
		p.rest = []byte(line)
	}
	n := copy(b, p.rest)
	p.rest = p.rest[n:]
	return n, nil
}

func newReader(s string) *bufio.Reader { return bufio.NewReader(strings.NewReader(s)) }
