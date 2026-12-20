package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestCloseReadingPane(t *testing.T) {
	for _, key := range []tea.KeyMsg{{Type: tea.KeyEsc}, {Type: tea.KeyRunes, Runes: []rune("q")}} {
		m := newModel(himalaya{}, 10)
		m.busy = false
		m.active = &group{Name: "inbox"}
		m.rows = []*envelope{{ID: "first"}, {ID: "second"}}
		m.rebuild("second")
		m.body, m.openID = "text", "second"
		m.Update(key)
		if m.active == nil || m.body != "" || m.current().ID != "second" {
			t.Fatalf("%v left the summary or lost selection", key)
		}
		press(m, "q")
		if m.active != nil {
			t.Fatal("second q should return to groups")
		}
	}
}

func TestPageKeysStayInMessage(t *testing.T) {
	m := newModel(himalaya{}, 10)
	m.busy = false
	m.active = &group{Name: "inbox"}
	m.rows = []*envelope{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	m.rebuild("b")
	m.openID, m.body = "b", strings.Repeat("line\n", 50)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	for _, cursor := range []int{1, 2} { // on the open message, then elsewhere
		m.pos = cursor
		for _, tc := range []struct {
			key  tea.KeyType
			want int
		}{{tea.KeyPgDown, m.bottom()}, {tea.KeyPgUp, 0}} {
			for range 20 {
				if _, cmd := m.Update(tea.KeyMsg{Type: tc.key}); cmd != nil || m.busy {
					t.Fatal("page key opened a message")
				}
			}
			if m.offset != tc.want || m.openID != "b" || m.pos != cursor {
				t.Fatalf("offset %d, want %d; open %s, cursor %d", m.offset, tc.want, m.openID, m.pos)
			}
		}
	}
	m.pos, m.offset = 1, m.bottom()
	if press(m, " ") == nil {
		t.Fatal("space should still read the next message")
	}
}
func TestPageKeysMoveInSummary(t *testing.T) {
	m := newModel(himalaya{}, 100)
	m.busy = false
	m.active = &group{Name: "inbox"}
	for i := range 50 {
		m.rows = append(m.rows, &envelope{ID: fmt.Sprint(i)})
	}
	m.threaded = false
	m.rebuild("")
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24}) // 21 rows
	for i, tc := range []struct {
		key  tea.KeyType
		want int
	}{
		{tea.KeyPgDown, 20}, {tea.KeyPgDown, 40}, {tea.KeyPgDown, 49}, {tea.KeyPgDown, 49},
		{tea.KeyPgUp, 29}, {tea.KeyPgUp, 9}, {tea.KeyPgUp, 0}, {tea.KeyPgUp, 0},
	} {
		if _, cmd := m.Update(tea.KeyMsg{Type: tc.key}); cmd != nil || m.busy || m.body != "" || m.pos != tc.want {
			t.Fatalf("key %d: at %d, want %d", i, m.pos, tc.want)
		}
	}
}
func TestReadingPaneMaildir(t *testing.T) {
	for _, tc := range []struct {
		name, query string
		size        int
	}{
		{"normal", "", 3}, {"page boundary", "", 1}, {"unread", unreadQuery, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, root := testMailbox(t)
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			for i, id := range []string{"first", "second", "third"} {
				raw := fmt.Sprintf("From: a@example.org\r\nTo: me@example.org\r\nMessage-ID: <%s@example.org>\r\nSubject: %s\r\nDate: Wed, 16 Dec 2026 10:0%d:00 +0000\r\n\r\n%s", id, id, 3-i, strings.Repeat("line\r\n", 20))
				if err := os.WriteFile(filepath.Join(root, "inbox", "new", id), []byte(raw), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.query == "" {
				if err := h.flag("inbox", "second", "seen", true); err != nil {
					t.Fatal(err)
				}
			}
			m := newModel(h, tc.size)
			m.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
			run := func(cmd tea.Cmd) {
				t.Helper()
				for cmd != nil {
					_, cmd = m.Update(cmd())
				}
				if m.status != "" && m.status != "Archived · no next message" {
					t.Fatal(m.status)
				}
			}
			run(m.Init())
			run(m.load(1, tc.query, false))
			run(m.summaryKey("enter"))
			if m.openID != "first" {
				t.Fatalf("unexpected first message %s", m.openID)
			}
			if tc.size == 3 {
				run(m.summaryKey(" "))
				if m.offset == 0 || m.openID != "first" {
					t.Fatal("space should page through the article")
				}
				m.offset = m.bottom()
				run(m.summaryKey(" "))
				if m.openID != "third" {
					t.Fatal("space should skip previously read mail")
				}
				run(press(m, "<"))
				run(m.summaryKey("enter"))
				m.Update(tea.KeyMsg{Type: tea.KeyDown}) // move only the summary cursor
			}
			run(press(m, "a"))
			if m.picker == nil || m.body == "" {
				t.Fatal("expected folder picker over reader")
			}
			run(m.key(tea.KeyMsg{Type: tea.KeyEnter}))
			for _, want := range []string{"second", "third"} {
				if m.openID != want || m.body == "" || m.current().ID != want || m.offset != 0 {
					t.Fatalf("want %s open at top, got %s at offset %d (%s)", want, m.openID, m.offset, m.status)
				}
				run(press(m, "a"))
			}
			if m.body != "" || m.active == nil || len(m.entries) != 0 {
				t.Fatal("expected empty summary after last archive")
			}
			rows, err := h.list("archive", 1, 10, "")
			if err != nil || len(rows) != 3 {
				t.Fatalf("archived %d messages: %v", len(rows), err)
			}
		})
	}
}

func TestReaderNavigation(t *testing.T) {
	h, root := testMailbox(t)
	for _, id := range []string{"left", "middle", "right"} {
		raw := fmt.Sprintf("From: a@example.org\r\nTo: me@example.org\r\nSubject: %s\r\n\r\nBody %s", id, id)
		if err := os.WriteFile(filepath.Join(root, "inbox", "new", id), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ key, start, want string }{
		{"n", "left", "right"}, {"p", "right", "left"},
		{"N", "left", "middle"}, {"P", "right", "middle"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			m := newModel(h, 10)
			m.busy = false
			m.active = &group{Name: "inbox"}
			m.rows = []*envelope{{ID: "left"}, {ID: "middle", seen: true}, {ID: "right"}}
			m.rebuild(tc.start)
			if cmd := press(m, tc.key); cmd != nil || m.current().ID != tc.want || m.body != "" || m.current().seen != (tc.want == "middle") {
				t.Fatal("closed pane should only move selection")
			}
			// Leave the cursor on the target to verify navigation starts from the reader.
			m.openID, m.body, m.offset = tc.start, "old body", 5
			cmd := press(m, tc.key)
			if cmd == nil || m.body == "" {
				t.Fatal("expected read with the pane still open")
			}
			m.Update(cmd())
			if m.openID != tc.want || m.current().ID != tc.want || !m.current().seen || m.offset != 0 || !strings.Contains(m.body, "Body "+tc.want) {
				t.Fatalf("expected %s at top, got %s: %s", tc.want, m.openID, m.status)
			}
			if tc.key == "p" || tc.key == "n" {
				if cmd := press(m, tc.key); cmd != nil || m.openID != tc.want || m.body == "" {
					t.Fatal("boundary should leave the reader alone")
				}
			}
		})
	}
}
