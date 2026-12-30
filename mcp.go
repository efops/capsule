package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// A tool server for an agent: `capsule mcp <dir>` speaks the Model Context
// Protocol on its standard input and output and offers one tool, which runs
// the sealed capsule with what the agent gives it as input. It is a child of
// whatever started it and ends with it; it listens on nothing. Every call is
// a `capsule run` of its own, so each is checked as any run is (seal, trust,
// policy, revocation) and is in the host's signed log, with the digest of
// what it was given.
//
// It speaks the revisions of the protocol that begin with "initialize":
// 2024-11-05, 2025-03-26 and 2025-06-18.

var mcpVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"} // newest first

const (
	mcpLineMax  = 8 << 20 // the longest message read
	mcpInputMax = 4 << 20 // the most one call may give the capsule
	mcpQueue    = 32      // calls that may wait for the one that is running
)

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcReply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// toolRun is what one call came to.
type toolRun struct {
	stdout, stderr     []byte
	droppedOut, moreIn int64 // bytes of output beyond the limit, which were not kept
	exit               int
	record             *logEntry // the host's signed entry for the run's end, if it got that far
	failure            string    // it could not be run at all
}

type mcpServer struct {
	name    string
	about   string // what the tool is, for the agent that reads its description
	run     func(ctx context.Context, input string) toolRun
	out     io.Writer
	outLock sync.Mutex

	lock    sync.Mutex
	cancels map[string]context.CancelFunc // by request id, for calls that are waiting or running
}

func (s *mcpServer) send(reply rpcReply) {
	reply.JSONRPC = "2.0"
	raw, err := json.Marshal(reply) // one line: Marshal writes no newline, and escapes those in strings
	if err != nil {
		return
	}
	s.outLock.Lock()
	defer s.outLock.Unlock()
	s.out.Write(append(raw, '\n'))
}

func (s *mcpServer) fail(id json.RawMessage, code int, format string, a ...any) {
	if id == nil {
		id = json.RawMessage("null")
	}
	s.send(rpcReply{ID: id, Error: &rpcError{code, fmt.Sprintf(format, a...)}})
}

type toolCall struct {
	id    json.RawMessage
	input string
	ctx   context.Context
}

// serve reads messages until the input ends. Calls of the tool are run one
// at a time, in the order they came: two runs would share one workspace.
// When the input ends, the calls already read are still answered.
func (s *mcpServer) serve(in io.Reader) error {
	s.cancels = map[string]context.CancelFunc{}
	calls := make(chan toolCall, mcpQueue)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for c := range calls {
			s.answer(c)
		}
	}()
	defer func() {
		close(calls)
		<-done
	}()

	r := bufio.NewReaderSize(in, 64<<10)
	for {
		line, err := readLine(r, mcpLineMax)
		if err == io.EOF {
			return nil
		} else if err != nil {
			s.fail(nil, -32700, "%v", err)
			return err
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if bytes.HasPrefix(bytes.TrimSpace(line), []byte("[")) {
			s.fail(nil, -32600, "a batch of messages is not taken: send them one to a line")
			continue
		}
		var m rpcMessage
		if err := json.Unmarshal(line, &m); err != nil {
			s.fail(nil, -32700, "not JSON: %v", err)
			continue
		}
		if m.Method == "" {
			continue // an answer to something: this server asks nothing
		}
		if m.ID == nil { // a notification
			if m.Method == "notifications/cancelled" {
				var p struct {
					RequestID json.RawMessage `json:"requestId"`
				}
				if json.Unmarshal(m.Params, &p) == nil {
					s.lock.Lock()
					if cancel := s.cancels[string(p.RequestID)]; cancel != nil {
						cancel()
					}
					s.lock.Unlock()
				}
			}
			continue
		}
		switch m.Method {
		case "initialize":
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			json.Unmarshal(m.Params, &p)
			version := mcpVersions[0]
			if slices.Contains(mcpVersions, p.ProtocolVersion) {
				version = p.ProtocolVersion
			}
			s.send(rpcReply{ID: m.ID, Result: map[string]any{
				"protocolVersion": version,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "capsule", "title": "capsule: " + s.name, "version": versionString()},
				"instructions":    s.about,
			}})
		case "ping":
			s.send(rpcReply{ID: m.ID, Result: map[string]any{}})
		case "tools/list":
			s.send(rpcReply{ID: m.ID, Result: map[string]any{"tools": []any{map[string]any{
				"name":        "run",
				"title":       "Run in the sealed capsule " + s.name,
				"description": s.about,
				"inputSchema": map[string]any{
					"type": "object",
					"properties": map[string]any{"input": map[string]any{
						"type":        "string",
						"description": "What the capsule's command reads on its standard input.",
					}},
					"required": []string{"input"},
				},
			}}}})
		case "tools/call":
			var p struct {
				Name      string `json:"name"`
				Arguments struct {
					Input *string `json:"input"`
				} `json:"arguments"`
			}
			switch err := json.Unmarshal(m.Params, &p); {
			case err != nil:
				s.fail(m.ID, -32602, "tools/call: %v", err)
			case p.Name != "run":
				s.fail(m.ID, -32602, "Unknown tool: %s", p.Name)
			case p.Arguments.Input == nil:
				s.fail(m.ID, -32602, `run: the argument "input", a string, is missing`)
			case len(*p.Arguments.Input) > mcpInputMax:
				s.fail(m.ID, -32602, "run: input is %d bytes, and at most %d are taken", len(*p.Arguments.Input), mcpInputMax)
			default:
				ctx, cancel := context.WithCancel(context.Background())
				s.lock.Lock()
				s.cancels[string(m.ID)] = cancel
				s.lock.Unlock()
				select {
				case calls <- toolCall{m.ID, *p.Arguments.Input, ctx}:
				default:
					s.forget(m.ID)
					s.fail(m.ID, -32000, "run: %d calls are waiting already", mcpQueue)
				}
			}
		default:
			s.fail(m.ID, -32601, "Method not found: %s", m.Method)
		}
	}
}

func (s *mcpServer) forget(id json.RawMessage) {
	s.lock.Lock()
	if cancel := s.cancels[string(id)]; cancel != nil {
		cancel()
		delete(s.cancels, string(id))
	}
	s.lock.Unlock()
}

// stop ends every call that is waiting or running.
func (s *mcpServer) stop() {
	s.lock.Lock()
	for _, cancel := range s.cancels {
		cancel()
	}
	s.lock.Unlock()
}

// answer runs one call and sends what came of it. A run that ended badly is
// an answer too, marked as an error of the tool: the agent is to see it.
func (s *mcpServer) answer(c toolCall) {
	defer s.forget(c.id)
	var r toolRun
	if c.ctx.Err() != nil {
		r.failure = "the call was cancelled before it ran"
	} else {
		r = s.run(c.ctx, c.input)
	}
	s.send(rpcReply{ID: c.id, Result: map[string]any{
		"content": []any{map[string]any{"type": "text", "text": r.text()}},
		"isError": r.failure != "" || r.exit != 0,
	}})
}

// text is what the agent is shown: what the run printed, what it wrote to
// its error output, and how it ended, with the digests the host signed.
func (r toolRun) text() string {
	var b strings.Builder
	if r.failure != "" {
		fmt.Fprintf(&b, "capsule: %s\n", r.failure)
	}
	b.WriteString(strings.ToValidUTF8(string(r.stdout), "\uFFFD"))
	if len(r.stdout) > 0 && !bytes.HasSuffix(r.stdout, []byte("\n")) {
		b.WriteString("\n")
	}
	if r.droppedOut > 0 {
		fmt.Fprintf(&b, "[output cut here: %d bytes more were not kept]\n", r.droppedOut)
	}
	if len(r.stderr) > 0 {
		b.WriteString("--- error output ---\n")
		b.WriteString(strings.ToValidUTF8(string(r.stderr), "\uFFFD"))
		if !bytes.HasSuffix(r.stderr, []byte("\n")) {
			b.WriteString("\n")
		}
		if r.moreIn > 0 {
			fmt.Fprintf(&b, "[error output cut here: %d bytes more were not kept]\n", r.moreIn)
		}
	}
	if r.failure == "" {
		fmt.Fprintf(&b, "--- capsule ---\nexit status %d\n", r.exit)
	}
	if e := r.record; e != nil {
		if e.Ended != "" {
			fmt.Fprintf(&b, "ended: %s\n", e.Ended)
		}
		if e.Input != "" {
			fmt.Fprintf(&b, "input %s\n", e.Input)
		}
		if e.Output != "" {
			fmt.Fprintf(&b, "output %s\n", e.Output)
		}
		fmt.Fprintf(&b, "log entry %d of host %s\n", e.Seq, e.Host)
	}
	return b.String()
}

// readLine reads one line of at most max bytes, without its end.
func readLine(r *bufio.Reader, max int) ([]byte, error) {
	var line []byte
	for {
		part, more, err := r.ReadLine()
		if err != nil {
			if err == io.EOF && len(line) > 0 {
				return line, nil
			}
			return nil, err
		}
		if len(line)+len(part) > max {
			return nil, fmt.Errorf("a message of more than %d bytes", max)
		}
		line = append(line, part...)
		if !more {
			return line, nil
		}
	}
}

// capped keeps the first bytes written to it, up to a limit, and counts the rest.
type capped struct {
	buf     bytes.Buffer
	limit   int64
	dropped int64
}

func (c *capped) Write(p []byte) (int, error) {
	room := c.limit - int64(c.buf.Len())
	if room >= int64(len(p)) {
		c.buf.Write(p)
	} else {
		if room > 0 {
			c.buf.Write(p[:room])
		}
		c.dropped += int64(len(p)) - max(room, 0)
	}
	return len(p), nil // the capsule is not stopped for printing much: the rest is dropped
}

type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

func cmdMCP(args []string) error {
	fl := flag.NewFlagSet("mcp", flag.ExitOnError)
	var trust trustFlag
	fl.Var(&trust, "trust", "extra trusted public key file")
	var secrets listFlag
	fl.Var(&secrets, "secret", "NAME=<file>, or NAME: handed to every call's run, as run -secret")
	instance := fl.String("instance", "", "a label: the calls use the workspace of this instance, apart from any other")
	maxOutput := fl.String("max-output", "64K", "the most of what one call printed that is returned; the rest is dropped")
	fl.Parse(args)
	if fl.NArg() != 1 {
		return errors.New("usage: capsule mcp [-trust <pub>]... [-secret NAME[=<file>]]... [-instance <label>] [-max-output <size>] <dir>")
	}
	dir, err := filepath.Abs(fl.Arg(0))
	if err != nil {
		return err
	}
	limit, err := parseSizeText(*maxOutput)
	if err != nil || limit < 1024 || limit > 16<<20 {
		return errors.New("-max-output must be a size from 1K to 16M")
	}
	keys, err := loadTrust(trust)
	if err != nil {
		return err
	}
	sc, err := openCapsule(dir, keys)
	if err != nil {
		return fmt.Errorf("refusing to serve: %w", err)
	}
	m := sc.Manifest
	switch {
	case m.Kind == "data":
		return errors.New("refusing to serve: it holds only data and has no command")
	case m.Scale != nil:
		return errors.New("refusing to serve: a capsule with scale is a service, not a tool that is run for each call")
	case m.Limits.Time == "":
		return errors.New("refusing to serve: the capsule has no limits.time, and a call an agent makes must end (seal it with a time limit, such as \"limits\": {\"time\": \"10m\"})")
	}
	for _, s := range secrets {
		name, _, _ := strings.Cut(s, "=")
		if !slices.Contains(m.Secrets, name) {
			return fmt.Errorf("refusing to serve: secret %s: the manifest does not name it under secrets", name)
		}
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	runArgs := []string{"run"}
	for _, t := range trust {
		runArgs = append(runArgs, "-trust", t)
	}
	for _, s := range secrets {
		runArgs = append(runArgs, "-secret", s)
	}
	if *instance != "" {
		runArgs = append(runArgs, "-instance", *instance)
	}

	network := "It has no network."
	switch {
	case m.Network == "host":
		network = "It uses the host's network."
	case m.Network == "mesh" || m.Network == "cell":
		network = "It reaches only the capsules its manifest names."
	case len(m.Egress) > 0:
		var to []string
		for _, e := range m.Egress {
			to = append(to, fmt.Sprintf("%s:%d", e.Host, e.Port))
		}
		network = "Of the network it reaches only " + strings.Join(to, ", ") + "."
	}
	kept := "Nothing it writes is kept between calls."
	if len(m.Volumes) > 0 {
		var paths []string
		for _, v := range m.Volumes {
			paths = append(paths, v.Path)
		}
		kept = "What it writes under " + strings.Join(paths, ", ") + " is kept between calls; nothing else is."
	}
	command, _ := json.Marshal(m.Command)
	about := fmt.Sprintf("Runs the sealed capsule %q once and returns what it printed and its exit status. "+
		"Its command is fixed: %s. The argument `input` is given to that command on its standard input. "+
		"%s %s A call is ended after %s, and at most %s of its output is returned. Calls run one at a time.",
		m.Name, command, network, kept, m.Limits.Time, *maxOutput)

	s := &mcpServer{name: m.Name, about: about, out: os.Stdout}
	s.run = func(ctx context.Context, input string) toolRun {
		var r toolRun
		tmp, err := os.MkdirTemp("", "capsule-mcp-")
		if err != nil {
			r.failure = err.Error()
			return r
		}
		defer os.RemoveAll(tmp)
		receiptFile := filepath.Join(tmp, "receipt.json")
		cmd := exec.CommandContext(ctx, self, append(slices.Clone(runArgs), "-receipt", receiptFile, dir)...)
		// Stopping the run is asking it to stop: it then stops the capsule
		// and clears up after it, which killing it outright would not.
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		cmd.WaitDelay = 20 * time.Second
		stdout, stderr := &capped{limit: limit}, &capped{limit: limit}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(input), stdout, stderr
		err = cmd.Run()
		r.stdout, r.droppedOut = stdout.buf.Bytes(), stdout.dropped
		r.stderr, r.moreIn = stderr.buf.Bytes(), stderr.dropped
		var exit *exec.ExitError
		switch {
		case errors.As(err, &exit):
			r.exit = exit.ExitCode()
		case err != nil:
			r.failure = err.Error()
		}
		if ctx.Err() != nil {
			r.failure = "the call was cancelled, and the run was stopped"
		}
		var signed receipt
		if raw, err := os.ReadFile(receiptFile); err == nil && json.Unmarshal(raw, &signed) == nil {
			r.record = &signed.Entry
		}
		return r
	}

	// Asked to stop, it stops what is running and goes. When its input
	// ends, it first answers the calls it had already been given.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigs
		s.stop()
		time.Sleep(100 * time.Millisecond) // let the run that was stopped be answered
		os.Stdin.Close()
	}()
	fmt.Fprintf(os.Stderr, "capsule: mcp: serving the tool \"run\" for capsule %s on standard input and output\n", m.Name)
	return s.serve(os.Stdin)
}
