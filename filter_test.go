package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestEscapeLeavesSearchMaildir(t *testing.T) {
	h, root := testMailbox(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for i, from := range []string{"ann", "bob", "ann", "bob"} {
		raw := fmt.Sprintf("From: %s@example.org\r\nMessage-ID: <%d@example.org>\r\nSubject: Mail %d\r\nDate: Wed, 16 Dec 2026 10:0%d:00 +0000\r\n\r\nBody", from, i, i, i)
		if err := os.WriteFile(filepath.Join(root, "inbox", "new", fmt.Sprint(i)), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	esc := tea.KeyMsg{Type: tea.KeyEsc}
	for _, tc := range []struct {
		name, query string
		size, page  int
		search      string
	}{
		{"sender", "", 10, 1, "f"}, {"search", "", 10, 1, "/from:bob\r"}, {"nothing found", "", 10, 1, "/from:nobody\r"},
		{"unread view", unreadQuery, 10, 1, "f"}, {"second page", "", 2, 2, "f"}, {"refined", "", 10, 1, "f/ subject:Mail\r"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newModel(h, tc.size)
			m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
			settle(m, m.Init())
			settle(m, m.load(tc.page, tc.query, false))
			m.rebuild(m.entries[1].ID)
			want, rows := m.current().ID, len(m.rows)
			for _, r := range tc.search {
				key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
				if r == '\r' {
					key = tea.KeyMsg{Type: tea.KeyEnter}
				}
				_, cmd := m.Update(key)
				settle(m, cmd)
			}
			if !m.searching() || m.status != "" || !strings.Contains(ansi.Strip(m.View()), "ESC end search") {
				t.Fatalf("query %q, status %q:\n%s", m.query, m.status, m.View())
			}
			if len(m.entries) > 0 {
				settle(m, m.read())
				_, cmd := m.Update(esc)
				settle(m, cmd)
				if m.body != "" || !m.searching() {
					t.Fatal("first Esc should only close the message")
				}
				settle(m, m.mark("u")) // leave the mailbox as it was
			}
			_, cmd := m.Update(esc)
			settle(m, cmd)
			if m.query != tc.query || m.page != tc.page || len(m.rows) != rows || m.current().ID != want || m.status != "" {
				t.Fatalf("query %q, page %d, %d rows, at %s, want %s; %s", m.query, m.page, len(m.rows), m.current().ID, want, m.status)
			}
			if _, cmd := m.Update(esc); cmd != nil || m.active == nil || m.origin != nil {
				t.Fatal("Esc should do nothing outside a search")
			}
		})
	}
}
func TestSplitUnread(t *testing.T) {
	for _, search := range []string{"", "from:bob", "a or b", "(a) or (b)", `from:"a)b"`} {
		for _, unread := range []bool{false, true} {
			if s, u := splitUnread(joinUnread(search, unread)); s != search || u != unread {
				t.Errorf("%q %v became %q %v", search, unread, s, u)
			}
		}
	}
	if s, unread := splitUnread("(a) or (b) is:unread"); unread || s != "(a) or (b) is:unread" {
		t.Error("split a search that only looks like ours")
	}
}
func TestToggleUnreadInSearchMaildir(t *testing.T) {
	h, root := testMailbox(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for i, from := range []string{"ann", "bob", "ann", "bob", "cat"} {
		raw := fmt.Sprintf("From: %s@example.org\r\nMessage-ID: <%d@example.org>\r\nSubject: Mail %d\r\n\r\nBody", from, i, i)
		if err := os.WriteFile(filepath.Join(root, "inbox", "new", fmt.Sprint(i)), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"0", "1"} {
		if err := h.flag("inbox", id, "seen", true); err != nil {
			t.Fatal(err)
		}
	}
	m := newModel(h, 10)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	settle(m, m.Init())
	settle(m, m.load(1, "", false))
	m.rebuild("0")
	do := func(keys string, rows int, title string) {
		t.Helper()
		for _, r := range keys {
			key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
			if r == '\r' {
				key = tea.KeyMsg{Type: tea.KeyEnter}
			}
			_, cmd := m.Update(key)
			settle(m, cmd)
		}
		top, _, _ := strings.Cut(ansi.Strip(m.View()), "\n")
		if len(m.rows) != rows || m.status != "" || !strings.Contains(top, title+"   ") {
			t.Fatalf("%q: %d rows, want %d; %s; %s", keys, len(m.rows), rows, top, m.status)
		}
	}
	ann := `inbox  / from:"ann@example.org"`
	do("f", 2, ann)
	do("L", 2, ann)
	do("l", 1, ann+"  · Unread")
	do("l", 2, ann)
	do("l", 1, ann+"  · Unread")
	do("L", 2, ann)
	do("l", 1, ann+"  · Unread")
	do("/ or from:bob\r", 2, ann+" or from:bob  · Unread") // refining keeps it
	do("l", 4, ann+" or from:bob")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	settle(m, cmd)
	do("", 5, "inbox  · All mail")
	do("l", 3, "inbox  · Unread")
	do("/from:bob\r", 1, "inbox  / from:bob  · Unread")
	do("L", 2, "inbox  / from:bob")
}
func TestEscapeReturnsToFolder(t *testing.T) {
	for _, edit := range []bool{false, true} {
		fakeHimalaya(t, `case "$*" in
*search*) echo '{"envelopes":[{"id":"9","from":[{"email":"a@example.org"}]}]}' ;;
*) echo '{"envelopes":[{"id":"new"}]}' ;;
esac`)
		m := newModel(himalaya{}, 10)
		m.busy, m.status = false, ""
		m.groups = []*group{{Name: "Inbox"}, {Name: "All Mail", Role: "all"}}
		rows := []*envelope{{ID: "1"}, {ID: "2", From: []address{{Email: "a@example.org"}}}}
		m.remember("Inbox", "", rows)
		m.showSummary(m.groups[0], summary{page: 1, rows: rows, pages: [][]*envelope{rows}}, "2")
		settle(m, press(m, "f"))
		if m.active != m.groups[1] {
			t.Fatal("expected All Mail")
		}
		if edit {
			settle(m, m.mark("!"))
		}
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		if m.busy || m.active != m.groups[0] || m.query != "" || m.current().ID != "2" {
			t.Fatal("the folder should show at once as it was left", edit, m.active.Name, m.query, m.current().ID)
		}
		// Then it is brought up to date; the change may show there too.
		settle(m, cmd)
		if m.active != m.groups[0] || m.current().ID != "new" {
			t.Fatal(edit, m.active.Name, m.query, m.current().ID)
		}
	}
}
