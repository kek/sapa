package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestFindSenderMaildir(t *testing.T) {
	h, root := testMailbox(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for i, from := range []string{"Ann <ann+news@example.org>", "bob@example.org", "Other Name <ann+news@example.org>", "ann@example.org"} {
		raw := fmt.Sprintf("From: %s\r\nMessage-ID: <%d@example.org>\r\nSubject: Mail %d\r\nDate: Wed, 16 Dec 2026 10:0%d:00 +0000\r\n\r\nBody", from, i, i, i)
		if err := os.WriteFile(filepath.Join(root, "inbox", "new", fmt.Sprint(i)), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, reading := range []bool{false, true} {
		m := newModel(h, 10)
		settle(m, m.Init())
		settle(m, m.load(1, "", false))
		m.rebuild("0")
		if reading {
			settle(m, m.read())
			m.rebuild("1") // the displayed message counts, not the cursor
		}
		settle(m, press(m, "f"))
		if m.status != "" || len(m.rows) != 2 || m.current().ID != "0" || m.body != "" {
			t.Fatalf("reading %v: %d rows, status %q", reading, len(m.rows), m.status)
		}
		for _, r := range m.rows {
			if r.From[0].Email != "ann+news@example.org" {
				t.Fatal("wrong sender", r.From)
			}
		}
	}
}
func TestFindSenderInAllMail(t *testing.T) {
	dir := t.TempDir()
	fakeHimalaya(t, fmt.Sprintf(`echo "$*" >> '%s/log'
echo '{"envelopes":[{"id":"9","from":[{"email":"a@example.org"}]}]}'`, dir))
	m := newModel(himalaya{}, 10)
	m.busy, m.status = false, ""
	m.groups = []*group{{Name: "Inbox", Role: "inbox"}, {ID: "everything", Name: "All Mail", Role: "all"}}
	m.active = m.groups[0]
	m.rows = []*envelope{{ID: "1", From: []address{{Email: "a@example.org"}}}, {ID: "2"}}
	m.rebuild("")
	settle(m, press(m, "f"))
	if m.active != m.groups[1] || m.current().ID != "9" || !strings.Contains(calls(t, dir), `envelope search --mailbox=everything -p 1 -s 10 -- from:"a@example.org"`) {
		t.Fatal(m.active.Name, m.status, calls(t, dir))
	}
	press(m, "q")
	if m.active != nil || m.group().Name != "Inbox" {
		t.Fatal("q should return to the folder list where we left it")
	}
}
func TestFindSenderWithoutAddress(t *testing.T) {
	for _, from := range [][]address{nil, {{Name: "Ann"}}, {{Email: `"a b"@example.org`}}} {
		m := newModel(himalaya{}, 10)
		m.busy = false
		m.active = &group{Name: "inbox"}
		m.rows = []*envelope{{ID: "1", From: from}}
		m.rebuild("")
		if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")}); cmd != nil || m.busy || m.status != "Cannot search for this sender" {
			t.Fatal(from, m.status)
		}
	}
}
