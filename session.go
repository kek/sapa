package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Starting Himalaya logs in to the server again, which costs far more than
// most commands. A pool keeps a `himalaya repl` running for each lane, so
// only the first command in a lane pays for the login. Commands that print
// raw text or read input still start a process of their own.

// lane separates work that should not wait behind other work.
type lane int

const (
	// foreground runs what the user is waiting for.
	foreground lane = iota
	// prefetchLane fetches messages ahead of the reader.
	prefetchLane
	// countLane runs the slow unread count pass.
	countLane
	lanes
)

const (
	commandTimeout = 90 * time.Second
	// A server can drop a connection that has been quiet for a while. Start
	// a fresh session rather than find out with a failed command.
	idleLimit = 3 * time.Minute
)

type pool struct {
	mu       sync.Mutex
	sessions [lanes]*session
	closed   bool
}

func newPool() *pool { return &pool{} }

// close ends every session. Later commands start processes instead.
func (p *pool) close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	for i, s := range p.sessions {
		if s != nil {
			s.stop()
			p.sessions[i] = nil
		}
	}
}

// session returns the lane's session, starting one if needed. It returns nil
// once the pool is closed.
func (p *pool) session(h himalaya) *session {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	if s := p.sessions[h.lane]; s != nil && s.account == h.account && s.config == h.config {
		return s
	} else if s != nil {
		s.stop()
	}
	s := &session{account: h.account, config: h.config}
	p.sessions[h.lane] = s
	return s
}

type session struct {
	account, config string
	// mu lets one command at a time use the process.
	mu      sync.Mutex
	cmd     *exec.Cmd
	in      io.WriteCloser
	replies chan reply
	stderr  *limitedWriter
	used    time.Time
	stopped bool
}
type reply struct {
	data []byte
	err  error
}

func (s *session) start() error {
	var opts []string
	if s.account != "" {
		opts = append(opts, "--account", s.account)
	}
	for _, path := range filepath.SplitList(s.config) {
		opts = append(opts, "--config", path)
	}
	cmd := exec.Command("himalaya", append(opts, "--json", "repl")...)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr := &limitedWriter{max: 4096}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	replies := make(chan reply)
	go func() {
		r := bufio.NewReader(out)
		for {
			line, err := r.ReadBytes('\n')
			if err != nil {
				replies <- reply{err: err}
				close(replies)
				cmd.Wait()
				return
			}
			replies <- reply{data: line}
		}
	}()
	s.cmd, s.in, s.replies, s.stderr = cmd, in, replies, stderr
	s.used = time.Now()
	return nil
}

// kill ends the process. The caller holds s.mu.
func (s *session) kill() { s.release(true) }

// release lets the process go: closing its input ends the repl politely.
func (s *session) release(kill bool) {
	if s.cmd == nil {
		return
	}
	s.in.Close()
	if kill {
		s.cmd.Process.Kill()
	}
	// Let the reader finish and reap the process.
	go func(replies chan reply) {
		for range replies {
		}
	}(s.replies)
	s.cmd = nil
}

// stop ends the session once its current command has finished.
func (s *session) stop() {
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.stopped = true
		s.release(false)
	}()
}

var errSessionGone = errors.New("session ended")

// call runs one command line and returns its JSON reply.
func (s *session) call(line string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return nil, errSessionGone
	}
	if s.cmd != nil && time.Since(s.used) > idleLimit {
		s.kill()
	}
	fresh := s.cmd == nil
	if fresh {
		if err := s.start(); err != nil {
			return nil, err
		}
	}
	if _, err := io.WriteString(s.in, line+"\n"); err != nil {
		s.kill()
		return nil, s.lost(fresh, err)
	}
	timer := time.NewTimer(commandTimeout)
	defer timer.Stop()
	select {
	case r, ok := <-s.replies:
		if !ok || r.err != nil {
			s.kill()
			return nil, s.lost(fresh, r.err)
		}
		s.used = time.Now()
		return r.data, nil
	case <-timer.C:
		s.kill()
		return nil, errors.New("Himalaya timed out after 90 seconds")
	}
}

// lost explains a session that ended. A session that was already running may
// only have lost its connection, which a retry on a fresh one can fix.
func (s *session) lost(fresh bool, err error) error {
	if !fresh {
		return errSessionGone
	}
	if text := strings.TrimSpace(s.stderr.String()); text != "" {
		return errors.New(text)
	}
	if err == nil || err == io.EOF {
		return errors.New("Himalaya exited unexpectedly")
	}
	return err
}

// runInSession runs a JSON command in the lane's session. It reports false
// when the command must run in a process of its own.
func (h himalaya) runInSession(args []string) ([]byte, bool, error) {
	if h.pool == nil {
		return nil, false, nil
	}
	var line strings.Builder
	for i, arg := range args {
		if strings.ContainsAny(arg, "\r\n\x00") {
			return nil, false, nil
		}
		if i > 0 {
			line.WriteByte(' ')
		}
		line.WriteString(shellQuote(arg))
	}
	for attempt := 0; ; attempt++ {
		s := h.pool.session(h)
		if s == nil {
			return nil, false, nil
		}
		data, err := s.call(line.String())
		// A move that was cut off may have happened, so never repeat it.
		if err == errSessionGone && attempt == 0 && !(len(args) > 1 && args[0] == "message" && args[1] == "move") {
			continue
		}
		if err == errSessionGone {
			err = errors.New("Lost the connection to Himalaya · press g to reload")
		}
		if err != nil {
			return nil, true, err
		}
		data, err = replyError(data)
		return data, true, err
	}
}

// replyError turns an error reply into an error, as the exit status of a
// process would. A reply listing some failures is a partial result.
func replyError(data []byte) ([]byte, error) {
	var info struct {
		Code    *string
		Error   string
		Sources []string
	}
	if json.Unmarshal(data, &info) == nil && info.Code != nil && info.Error != "" {
		return nil, errors.New(strings.Join(append([]string{info.Error}, info.Sources...), " · "))
	}
	var p partial
	if json.Unmarshal(data, &p) == nil && len(p.Errors) > 0 {
		return data, &p
	}
	return data, nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// limitedWriter keeps the start of the output, enough to explain a failure.
type limitedWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if room := w.max - w.buf.Len(); room > 0 {
		w.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
func (w *limitedWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}
