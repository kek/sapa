package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestHTMLDocument(t *testing.T) {
	msg := message{HTML: `<html><head><meta http-equiv="refresh" content="0;url=https://bad.example"><style>p{color:red}</style></head>
 <body><script>alert(1)</script><iframe src="https://bad.example"></iframe>
 <p style="color:teal" onclick="alert(1)">A &amp; B</p>
 <a href="javascript:alert(1)">bad</a><a href="https://example.org/">good</a>
 <img src="javascript:bad()" srcset="https://bad.example" onerror="bad()">
 <form action="https://bad.example"><input></form></body></html>`, Text: "plain fallback"}
	msg.Headers.Subject = "Hello <img>"
	out := msg.document()
	for _, s := range []string{"Hello &lt;img&gt;", `<p style="color:teal">A &amp; B</p>`, `href="https://example.org/"`, "default-src 'none'"} {
		if !strings.Contains(out, s) {
			t.Errorf("missing %s", s)
		}
	}
	for _, s := range []string{"bad.example", "<script", "alert(", "javascript:", "onerror", "onclick", "<iframe", "<form", "plain fallback"} {
		if strings.Contains(out, s) {
			t.Errorf("unexpected %s", s)
		}
	}
	msg.HTML = ""
	msg.Text = "<b>literal</b> & text"
	if !strings.Contains(msg.document(), "<pre>&lt;b&gt;literal&lt;/b&gt; &amp; text</pre>") {
		t.Fatal("unescaped plain text")
	}
}

const multipartMail = "From: Jo <jo@example.org>\r\nTo: me@example.org\r\nSubject: Thursday planning\r\nDate: Thu, 17 Dec 2026 10:00:00 +0000\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=part\r\n\r\n" +
	"--part\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nPlain version\r\n" +
	"--part\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + `<h2 style="color:#6040bc">Team sync</h2><p>Meet at <b>10:00</b> in the library.</p><a href="https://example.org/">Agenda</a><img src="https://tracker.invalid/pixel"><script>alert('unsafe')</script>` + "\r\n--part--\r\n"

func TestHTMLMaildir(t *testing.T) {
	h, root := testMailbox(t)
	path := filepath.Join(root, "inbox", "new", "1234")
	if err := os.WriteFile(path, []byte(multipartMail), 0600); err != nil {
		t.Fatal(err)
	}
	m := newModel(h, 10)
	m.busy = false
	m.active = &group{Name: "inbox"}
	m.rows = []*envelope{{ID: "1234"}}
	m.rebuild("")
	run := func(cmd tea.Cmd) {
		settle(m, cmd)
	}
	run(m.openHTML(func(*message) error { return errors.New("viewer unavailable") }, true))
	unread, err := h.list("inbox", 1, 10, unreadQuery)
	if err != nil || len(unread) != 1 || m.current().seen {
		t.Fatalf("failure marked message read: %v", err)
	}
	var shown *message
	show := func(msg *message) error { shown = msg; return nil }
	run(m.openHTML(show, true))
	if shown == nil || !strings.Contains(shown.document(), "Team sync") || !m.current().seen || m.body != "" {
		t.Fatalf("HTML failed: %s", m.status)
	}
	unread, err = h.list("inbox", 1, 10, unreadQuery)
	if err != nil || len(unread) != 0 {
		t.Fatal("read flag missing", err)
	}
	run(m.read())
	if !strings.Contains(m.body, "Plain version") {
		t.Fatal("missing plain part")
	}
	m.entries = append(m.entries, entry{envelope: &envelope{ID: "other"}})
	m.pos = 1
	run(m.openHTML(show, true))
	if shown.HTML != m.opened.HTML || !shown.remote || m.current().seen || m.openID != "1234" {
		t.Fatal("viewer did not reuse open message")
	}
}

func TestViewerEnv(t *testing.T) {
	saved := [2]string{gioModules, schemaDirs}
	defer func() { gioModules, schemaDirs = saved[0], saved[1] }()

	gioModules, schemaDirs = "", ""
	if env := viewerEnv([]string{"A=1"}); env != nil {
		t.Fatalf("without build paths the viewer should inherit, got %q", env)
	}

	gioModules, schemaDirs = "/gio", "/schemas"
	last := func(env []string, key string) string {
		v := ""
		for _, kv := range env {
			if k, val, ok := strings.Cut(kv, "="); ok && k == key {
				v = val
			}
		}
		return v
	}
	env := viewerEnv([]string{"XDG_DATA_DIRS=/a:/b", "GIO_EXTRA_MODULES=/m"})
	if got := last(env, "XDG_DATA_DIRS"); got != "/schemas:/a:/b" {
		t.Errorf("XDG_DATA_DIRS = %q", got)
	}
	if got := last(env, "GIO_EXTRA_MODULES"); got != "/gio:/m" {
		t.Errorf("GIO_EXTRA_MODULES = %q", got)
	}
	env = viewerEnv([]string{"HOME=/h"})
	if got := last(env, "XDG_DATA_DIRS"); got != "/schemas:/usr/local/share:/usr/share" {
		t.Errorf("unset XDG_DATA_DIRS = %q", got)
	}
	if got := last(env, "GIO_EXTRA_MODULES"); got != "/gio" {
		t.Errorf("unset GIO_EXTRA_MODULES = %q", got)
	}
}
