package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestMarkAll(t *testing.T) {
	m := newModel(himalaya{}, 10)
	m.busy = false
	m.threaded = false
	m.groups = []*group{{Name: "Inbox"}}
	m.active = m.groups[0]
	m.rows = []*envelope{{ID: "1"}, {ID: "2"}, {ID: "3"}}
	m.rebuild("")
	press(m, ".")
	if !m.marked["1"] || m.pos != 1 {
		t.Fatal(". should mark and advance")
	}
	press(m, ":")
	if len(m.marked) != 3 {
		t.Fatal(": should mark every row")
	}
	press(m, ":")
	if len(m.marked) != 0 {
		t.Fatal(": should clear marks when all are marked")
	}
	m.pos = 0
	press(m, "..")
	m.pos = 1
	press(m, ".")
	if len(m.marked) != 1 || !m.marked["1"] {
		t.Fatal(". should unmark a marked row", m.marked)
	}
	m.showSummary(&group{Name: "Other"}, summary{}, "")
	if len(m.marked) != 0 {
		t.Fatal("marks should not follow into another folder")
	}
}

func TestMarkedMaildir(t *testing.T) {
	h, root := testMailbox(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := h.saveArchive(filepath.Join(root, "archive")); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 4; i++ {
		data := fmt.Sprintf("From: a@example.org\r\nSubject: Note %d\r\nMessage-ID: <%d@example.org>\r\nDate: Mon, %d Dec 2026 10:00:00 +0000\r\n\r\nHello", i, i, i)
		if err := os.WriteFile(filepath.Join(root, "inbox", "new", fmt.Sprint(i)), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	m := newModel(h, 10)
	m.threaded = false
	run := func(cmd tea.Cmd) {
		t.Helper()
		for cmd != nil {
			_, cmd = m.Update(cmd())
		}
		if m.status != "" {
			t.Fatal(m.status)
		}
	}
	run(m.Init())
	run(m.load(1, "", false))
	if len(m.entries) != 4 {
		t.Fatal(len(m.entries))
	}
	first := m.current().ID
	run(press(m, ".."))
	marked := []string{m.entries[0].ID, m.entries[1].ID}
	run(press(m, "d"))
	if len(m.marked) != 0 || m.pos != 2 {
		t.Fatal("d should act on the marks, clear them and keep the cursor")
	}
	for _, e := range m.entries {
		if e.seen != (e.ID == marked[0] || e.ID == marked[1]) {
			t.Fatal("d marked the wrong messages read")
		}
	}
	unread, err := h.list("inbox", 1, 10, unreadQuery)
	if err != nil || len(unread) != 2 {
		t.Fatal("expected two unread on disk", err, len(unread))
	}
	m.pos = 0
	run(press(m, ".."))
	run(press(m, "!"))
	if !m.entries[0].flagged || !m.entries[1].flagged || m.entries[2].flagged {
		t.Fatal("! should flag the marked messages only")
	}
	m.pos = 0
	run(press(m, ".:"))
	if len(m.marked) != 4 {
		t.Fatal(": with some marked should mark all")
	}
	run(press(m, ":"))
	// Mark the first and third.
	m.pos = 0
	run(press(m, ".N."))
	if !m.marked[first] || len(m.marked) != 2 {
		t.Fatal(m.marked)
	}
	run(press(m, "a"))
	if len(m.entries) != 2 || len(m.marked) != 0 {
		t.Fatal("archive should move only the marked messages", len(m.entries))
	}
	for _, e := range m.entries {
		if e.ID == first {
			t.Fatal("archived message still listed")
		}
	}
	for name, want := range map[string]int{"inbox": 2, "archive": 2} {
		rows, err := h.list(name, 1, 10, "")
		if err != nil || len(rows) != want {
			t.Fatalf("%s: %d rows, %v", name, len(rows), err)
		}
	}
}
