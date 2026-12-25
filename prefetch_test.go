package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// prefetchModel logs each Himalaya call. Flag changes wait for the file
// "go" if the file "hold" exists, and fail if "fail" exists.
func prefetchModel(t *testing.T, rows ...*envelope) (*model, string) {
	t.Helper()
	dir := t.TempDir()
	fakeHimalaya(t, fmt.Sprintf(`cd '%s'
echo "start $*" >> log
case "$*" in
 *"flag add"*)
  while [ -e hold ] && [ ! -e go ]; do sleep 0.01; done
  [ -e fail ] && { echo '{"error":"Offline"}'; exit 1; } ;;
 *" -- broken") echo '{"error":"Broken"}'; exit 1 ;;
esac
echo "end $*" >> log
echo '{"text":"Hello"}'`, dir))
	m := newModel(himalaya{}, 10)
	m.busy, m.status, m.maxFetching = false, "", 2
	count := len(rows)
	m.active = &group{Name: "inbox", Unread: &count}
	m.rows = rows
	m.rebuild("")
	return m, dir
}
func calls(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "log"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}
func touch(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
		t.Fatal(err)
	}
}

// settle runs commands, including batches, until nothing is left to do.
func settle(m *model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			settle(m, c)
		}
		return
	}
	_, next := m.Update(msg)
	settle(m, next)
}
func TestPrefetch(t *testing.T) {
	big := &envelope{ID: "big", Size: maxPrefetchSize + 1}
	m, dir := prefetchModel(t, &envelope{ID: "one"}, &envelope{ID: "two"}, big, &envelope{ID: "broken"})
	settle(m, m.prefetch())
	log := calls(t, dir)
	if strings.Contains(log, "--seen") || strings.Contains(log, "flag") || m.current().seen || *m.active.Unread != 4 {
		t.Fatal("prefetch marked mail read", log)
	}
	if !strings.Contains(log, "-- one") || !strings.Contains(log, "-- two") || strings.Contains(log, "-- big") || m.fetching != 0 {
		t.Fatal(log, m.fetching)
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.busy || m.openID != "one" || !strings.Contains(m.body, "Hello") || !m.current().seen || *m.active.Unread != 3 {
		t.Fatal("message did not open at once")
	}
	settle(m, cmd)
	settle(m, press(m, "n"))
	settle(m, press(m, "P"))
	if m.openID != "one" || m.status != "" {
		t.Fatal(m.openID, m.status)
	}
	log = calls(t, dir)
	for call, want := range map[string]int{
		"end --json flag add --mailbox=inbox --flag seen -- one": 1,
		"end --json flag add --mailbox=inbox --flag seen -- two": 1,
		"-- big": 0, "start --json message read --mailbox=inbox -- broken": 1,
		"end --json message read --mailbox=inbox -- one": 1,
	} {
		if got := strings.Count(log, call); got != want {
			t.Errorf("%d × %q, want %d\n%s", got, call, want, log)
		}
	}
}
func TestRapidKeysOpenPrefetched(t *testing.T) {
	m, _ := prefetchModel(t, &envelope{ID: "one"}, &envelope{ID: "two"})
	settle(m, m.prefetch())
	settle(m, m.read())
	settle(m, press(m, "NP"))
	if m.openID != "one" || len(m.pending) != 0 || !m.rows[1].seen {
		t.Fatal("lost a key", m.openID, m.pending)
	}
}
func TestJoinPrefetch(t *testing.T) {
	m, dir := prefetchModel(t, &envelope{ID: "one"})
	fetch := m.prefetch()
	_, open := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.busy || open == nil {
		t.Fatal("expected to wait for the fetch")
	}
	result := make(chan tea.Msg, 1)
	go func() { result <- open() }()
	settle(m, fetch)
	_, mark := m.Update(<-result)
	settle(m, mark)
	if m.openID != "one" || !m.current().seen || strings.Count(calls(t, dir), "end --json message read") != 1 {
		t.Fatal(calls(t, dir))
	}
}
func TestMoveWaitsForMark(t *testing.T) {
	m, dir := prefetchModel(t, &envelope{ID: "one"})
	settle(m, m.prefetch())
	touch(t, dir, "hold")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.moveMessage("archive", false)
	if m.busy || len(m.entries) != 0 {
		t.Fatal("the move should not hold up the keyboard")
	}
	time.Sleep(100 * time.Millisecond)
	if strings.Contains(calls(t, dir), "message move") {
		t.Fatal("move overtook the mark")
	}
	touch(t, dir, "go")
	m.writes.wait()
	log := calls(t, dir)
	marked, moved := strings.Index(log, "end --json flag add"), strings.Index(log, "start --json message move")
	if marked < 0 || moved < marked {
		t.Fatal(log)
	}
}
func TestFailedMark(t *testing.T) {
	for _, leave := range []bool{false, true} {
		m, dir := prefetchModel(t, &envelope{ID: "one"}, &envelope{ID: "two"})
		g, row := m.active, m.current()
		settle(m, m.prefetch())
		touch(t, dir, "fail")
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if !row.seen {
			t.Fatal("not shown as read")
		}
		if leave {
			press(m, "q")
			press(m, "q")
		}
		settle(m, cmd)
		if row.seen || *g.Unread != 2 || m.status != "Cannot mark read: Offline" {
			t.Fatal(row.seen, *g.Unread, m.status)
		}
	}
}
func TestBodyLimit(t *testing.T) {
	m := newModel(himalaya{}, 10)
	for i := range maxBodies + 5 {
		m.keepBody(bodyKey{id: fmt.Sprint(i)}, &body{})
	}
	if len(m.bodies) != maxBodies || len(m.bodyOrder) != maxBodies || m.bodies[bodyKey{id: "0"}] != nil {
		t.Fatal(len(m.bodies), len(m.bodyOrder))
	}
}
func TestPrefetchMaildir(t *testing.T) {
	h, root := testMailbox(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, id := range []string{"one", "two"} {
		raw := "From: a@example.org\r\nMessage-ID: <" + id + "@example.org>\r\nSubject: " + id + "\r\n\r\nBody " + id
		if err := os.WriteFile(filepath.Join(root, "inbox", "new", id), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	unread := func(want int) {
		t.Helper()
		rows, err := h.list("inbox", 1, 10, unreadQuery)
		if err != nil || len(rows) != want {
			t.Fatalf("%d unread, want %d: %v", len(rows), want, err)
		}
	}
	m := newModel(h, 10)
	m.maxFetching = 2
	settle(m, m.Init())
	settle(m, m.load(1, "", false))
	unread(2)
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.busy || !strings.Contains(m.body, "Body "+m.openID) {
		t.Fatal("not opened from memory")
	}
	settle(m, cmd)
	unread(1)
}
