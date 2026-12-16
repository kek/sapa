package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func outline(entries []entry) string {
	var b strings.Builder
	for _, e := range entries {
		fmt.Fprint(&b, e.ID, e.depth)
	}
	return b.String()
}

func TestThreadEvidence(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []*envelope
		want string
	}{
		{"closest available ancestor", []*envelope{
			{ID: "c", InReplyTo: []string{"missing"}, References: []string{"a", "<b>", "missing"}},
			{ID: "b", MessageID: "b", InReplyTo: []string{" <a> "}},
			{ID: "a", MessageID: "a"},
		}, "a0b1c2"},
		{"shared absent parent", []*envelope{
			{ID: "c", InReplyTo: []string{"parent"}, Subject: "Changed"},
			{ID: "x"}, {ID: "b", InReplyTo: []string{"<parent>"}},
		}, "b0c1x0"},
		{"reply subject", []*envelope{
			{ID: "c", Subject: "SV: Re[2]:   Meeting  notes"},
			{ID: "b", Subject: "AW: Meeting notes", InReplyTo: []string{"missing"}},
			{ID: "a", Subject: "Meeting Notes"},
		}, "a0b1c1"},
		{"ambiguous subjects", []*envelope{
			{ID: "c", Subject: "Re: Status"},
			{ID: "b", Subject: "Status"},
			{ID: "a", Subject: "Status"},
		}, "c0b0a0"},
		{"explicit links win", []*envelope{
			{ID: "c", Subject: "Re: Status", InReplyTo: []string{"b"}},
			{ID: "b", MessageID: "b", Subject: "Other"},
			{ID: "a", Subject: "Status"},
		}, "b0c1a0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := outline(threads(tc.rows, nil)); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestThreadPageContext(t *testing.T) {
	pages := [][]*envelope{
		{{ID: "c", InReplyTo: []string{"a"}}, {ID: "x"}},
		{{ID: "b", InReplyTo: []string{"a"}, seen: true}, {ID: "a", MessageID: "a", seen: true}},
	}
	list := func(box string, page, size int, q string) ([]*envelope, error) { return pages[page-1], nil }
	m := newModel(himalaya{}, 2)
	for _, page := range []int{1, 2, 1} {
		s := summary{page: page, pages: m.pages}
		if err := s.fetch(list, "inbox", 2, false); err != nil {
			t.Fatal(err)
		}
		m.summary = s
		m.rebuild("")
	}
	if got := outline(m.entries); got != "a0b1c1x0" {
		t.Fatal(got)
	}
	if m.entries[1].connector != "├─" || m.entries[2].connector != "└─" {
		t.Fatal("missing tree lines")
	}
	m.summaryKey("tab")
	if got := outline(m.entries); got != "a0x0" {
		t.Fatal(got)
	}
	if line := m.entries[0].line(80, true); !strings.Contains(line, "+2 (1 new)") {
		t.Fatal(line)
	}
	m.summaryKey("t")
	if got := outline(m.entries); got != "b0a0" || m.current().ID != "a" || m.page != 2 {
		t.Fatal(got)
	}
	m.summaryKey("t")
	m.rebuild("b")
	if got := outline(m.entries); got != "a0b1c1" || m.current().ID != "b" {
		t.Fatal(got)
	}
}

func TestThreadedMaildir(t *testing.T) {
	h, dir := testMailbox(t)
	for i, headers := range []string{"", "In-Reply-To: <parent@example.org>\r\n"} {
		id := []string{"parent", "child"}[i]
		raw := fmt.Sprintf("From: a@example.org\r\nTo: me@example.org\r\nMessage-ID: <%s@example.org>\r\n%sSubject: %s\r\nDate: Wed, 16 Dec 2026 10:0%d:00 +0000\r\n\r\nBody", id, headers, id, i)
		if err := os.WriteFile(filepath.Join(dir, "inbox", "new", id), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newModel(h, 1)
	run := func(cmd tea.Cmd) {
		for cmd != nil {
			_, cmd = m.Update(cmd())
		}
		if m.status != "" {
			t.Fatal(m.status)
		}
	}
	run(m.Init())
	run(m.load(1, "", false))
	run(m.summaryKey("]"))
	if got := outline(m.entries); got != "parent0child1" {
		t.Fatal(got)
	}
	run(m.summaryKey("["))
	if got := outline(m.entries); got != "parent0child1" {
		t.Fatal(got)
	}
	rows, err := h.list("inbox", 1, 10, unreadQuery)
	if err != nil || len(rows) != 2 {
		t.Fatalf("unread count %d, error %v", len(rows), err)
	}
	// The parent is on page two and the visible reply belongs to page one.
	run(m.summaryKey("]"))
	run(m.summaryKey("enter"))
	if m.openID != "parent" {
		t.Fatal(m.openID)
	}
	run(press(m, "a"))
	run(m.key(tea.KeyMsg{Type: tea.KeyEnter}))
	if m.openID != "child" || m.body == "" || m.page != 1 {
		t.Fatalf("expected reply open on page one, got %q on page %d", m.openID, m.page)
	}
}
