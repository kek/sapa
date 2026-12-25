package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestAlertStaysUntilEsc(t *testing.T) {
	m := writesModel(t, `echo '{"error":"Offline"}'; exit 1`)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	settle(m, press(m, "!"))
	settle(m, press(m, "u"))
	press(m, "N")
	m.body = "open"
	view := m.View()
	if m.alert != "Cannot update flags: Offline" || !strings.Contains(view, "(+1 more) · Esc dismisses") {
		t.Fatal("the alert should stay through other keys", m.alert, view)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.alert != "" || m.body == "" {
		t.Fatal("the first Esc should only dismiss the alert")
	}
	if strings.Contains(m.View(), "Esc dismisses") {
		t.Fatal("alert still shown")
	}
}

// heldWrites makes Himalaya wait for a file before answering.
func heldWrites(t *testing.T) (*model, string) {
	t.Helper()
	dir := t.TempDir()
	m := writesModel(t, `while [ ! -e '`+dir+`/go' ]; do sleep 0.01; done
[ -e '`+dir+`/fail' ] && { echo '{"error":"Offline"}'; exit 1; }
echo '{"errors":[]}'`)
	m.active = nil
	return m, dir
}
func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestQuitWaitsForChanges(t *testing.T) {
	m, dir := heldWrites(t)
	m.write("Archive: Hello", func() error { return m.backend.move("inbox", "1", "archive") }, func(error) tea.Cmd { return nil })
	cmd := press(m, "q")
	if !m.quitting || !strings.Contains(m.status, "Sending 1 change") {
		t.Fatal("quit should wait for the change", m.status)
	}
	touch(t, dir, "go")
	_, next := m.Update(cmd())
	if !isQuit(next) {
		t.Fatal("quit once the change is sent")
	}
}

func TestQuitStoppedByFailure(t *testing.T) {
	m, dir := heldWrites(t)
	done := m.write("Archive: Hello", func() error { return m.backend.move("inbox", "1", "archive") }, func(err error) tea.Cmd {
		m.warn("Cannot archive: " + err.Error())
		return nil
	})
	cmd := press(m, "q")
	touch(t, dir, "fail")
	touch(t, dir, "go")
	m.Update(done())
	_, next := m.Update(cmd())
	if isQuit(next) || m.quitting || !strings.HasSuffix(m.alert, "quit stopped") {
		t.Fatal("a failed change should stop the quit", m.alert)
	}
}

func TestQuitAskedWhenStuck(t *testing.T) {
	quitWait = 50 * time.Millisecond
	defer func() { quitWait = 5 * time.Second }()
	for _, answer := range []string{"n", "y"} {
		m, dir := heldWrites(t)
		m.write("Archive: Hello", func() error { return m.backend.move("inbox", "1", "archive") }, func(error) tea.Cmd { return nil })
		cmd := press(m, "q")
		m.Update(cmd())
		if m.prompt == nil || !strings.Contains(m.prompt.label, "1 change not sent yet") {
			t.Fatal("expected a question")
		}
		press(m, answer)
		_, next := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if isQuit(next) != (answer == "y") || m.abandoned != (answer == "y") {
			t.Fatal(answer, m.abandoned)
		}
		var out bytes.Buffer
		reportUnsent(&out, m.writes.unsent())
		if !strings.Contains(out.String(), "may not have reached the server:\n  Archive: Hello\n") {
			t.Fatal(out.String())
		}
		touch(t, dir, "go")
		m.writes.wait()
		if os.Remove(filepath.Join(dir, "go")) != nil {
			t.Fatal("cleanup")
		}
	}
}

func TestQuitAgainQuitsNow(t *testing.T) {
	m, dir := heldWrites(t)
	defer touch(t, dir, "go")
	m.write("Archive: Hello", func() error { return m.backend.move("inbox", "1", "archive") }, func(error) tea.Cmd { return nil })
	press(m, "q")
	if !isQuit(press(m, "q")) || !m.abandoned {
		t.Fatal("a second q should quit at once")
	}
}

func TestChangeLabels(t *testing.T) {
	m, dir := heldWrites(t)
	defer touch(t, dir, "go")
	m.active = m.groups[0]
	m.rows[0].Subject, m.rows[1].Subject = "Hello", "World"
	m.rebuild("")
	press(m, ":!")
	m.pos = 0
	press(m, "Bm")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := strings.Join(m.writes.unsent(), "\n")
	if got != "Flag: 2 messages, starting Hello\nMove to archive: Hello" {
		t.Fatal(got)
	}
}
