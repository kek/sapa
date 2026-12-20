package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestHeaderBlock(t *testing.T) {
	for raw, want := range map[string]string{
		"A: 1\r\n folded\r\nB: 2\r\n\r\nBody\r\n\r\nC: 3": "A: 1\r\n folded\r\nB: 2\r\n",
		"A: 1\n\nBody\r\n\r\nX":                           "A: 1\n",
		"A: 1":                                            "A: 1",
		"\r\nBody":                                        "",
	} {
		if got := headerBlock(raw); got != want {
			t.Errorf("%q: got %q, want %q", raw, got, want)
		}
	}
}
func TestSourceMaildir(t *testing.T) {
	h, root := testMailbox(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, id := range []string{"one", "two"} {
		raw := "Received: from relay.example.org\r\n\tby mx.example.org\r\nFrom: a@example.org\r\nMessage-ID: <" + id + "@example.org>\r\n" +
			"Subject: =?utf-8?q?Hej_" + id + "?=\r\nX-Custom: \x1b[31mred\r\nContent-Transfer-Encoding: quoted-printable\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nBody=20" + id
		if err := os.WriteFile(filepath.Join(root, "inbox", "new", id), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, prefetch := range []int{0, 2} {
		m := newModel(h, 10)
		m.maxFetching = prefetch
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
		settle(m, m.Init())
		settle(m, m.load(1, "", false))
		check := func(l layout, has, not string) {
			t.Helper()
			view := m.View()
			if m.layout != l || m.offset != 0 || m.status != "" || !strings.Contains(view, l.String()) ||
				!strings.Contains(view, has) || strings.Contains(view, not) || strings.Contains(view, "\x1b[31m") {
				t.Fatalf("prefetch %d, %s at offset %d, status %q:\n%s", prefetch, m.layout, m.offset, m.status, view)
			}
		}
		id := m.current().ID
		settle(m, press(m, "v")) // opens the closed pane
		if m.openID != id || !m.current().seen {
			t.Fatal("selected message was not opened")
		}
		check(allHeaders, "by mx.example.org", "Body=20")
		check(allHeaders, "Body "+m.openID, "Body=20")
		settle(m, press(m, "V"))
		check(rawSource, "Body=20", "Body one")
		settle(m, press(m, "V"))
		check(article, "Body ", "Received:")
		// The displayed message counts, not the cursor.
		settle(m, press(m, "V"))
		raw := m.body
		m.Update(tea.KeyMsg{Type: tea.KeyDown})
		settle(m, press(m, "v"))
		settle(m, press(m, "V"))
		if m.openID != id || m.body != raw {
			t.Fatal("followed the cursor")
		}
		// Another message starts in the normal view with its own source.
		settle(m, press(m, "N"))
		check(article, "Body ", "Received:")
		settle(m, press(m, "V"))
		if m.openID == id || m.body == raw || m.layout != rawSource {
			t.Fatal("stale source")
		}
		press(m, "q")
		if m.body != "" || m.raw != "" || m.layout != article {
			t.Fatal("closing kept the source")
		}
	}
	rows, err := h.list("inbox", 1, 10, unreadQuery)
	if err != nil || len(rows) != 0 {
		t.Fatal("not marked read", len(rows), err)
	}
}
func TestSpacePagesPastHeaders(t *testing.T) {
	m := newModel(himalaya{}, 10)
	m.busy = false
	m.active = &group{Name: "inbox"}
	m.rows = []*envelope{{ID: "one", seen: true}, {ID: "two"}}
	m.rebuild("")
	m.opened = &message{Text: strings.Repeat("text\n", 40) + "The end"}
	m.openID, m.body = "one", "text"
	m.raw = strings.Repeat("X-Header: 1\r\n", 40) + "\r\nraw"
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	press(m, "v")
	for range 50 {
		seen := strings.Contains(m.View(), "The end")
		if cmd := press(m, " "); cmd != nil {
			if !seen {
				t.Fatal("left the message before its end")
			}
			return
		}
	}
	t.Fatal("never moved on")
}
func TestSourceFailureKeepsArticle(t *testing.T) {
	fakeHimalaya(t, `case "$*" in *--raw*) echo Offline >&2; exit 1 ;; esac; echo '{"text":"Hello"}'`)
	m := newModel(himalaya{}, 10)
	m.busy = false
	m.active = &group{Name: "inbox"}
	m.rows = []*envelope{{ID: "one"}}
	m.rebuild("")
	settle(m, press(m, "V"))
	if m.busy || m.layout != article || !strings.Contains(m.body, "Hello") || m.status != "Offline" {
		t.Fatal(m.busy, m.layout, m.body, m.status)
	}
}
func TestLongSource(t *testing.T) {
	m := newModel(himalaya{}, 10)
	m.busy = false
	m.opened, m.openID, m.body = &message{}, "one", "text"
	m.raw = strings.Repeat("x", maxRawView+1)
	m.showLayout(rawSource)
	if len(m.body) != maxRawView || !strings.Contains(m.status, "first 1 MB") {
		t.Fatal(len(m.body), m.status)
	}
}
