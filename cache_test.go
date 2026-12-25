package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestCountsDoNotBlockOpeningInbox(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	const fake = `#!/bin/sh
case "$*" in
 "--json mailbox list") echo '{"mailboxes":[{"name":"inbox"}],"errors":[]}' ;;
 "--json mailbox list --counts") echo '{"mailboxes":[{"name":"inbox","unread":4,"total":12}],"errors":[]}' ;;
 "--json envelope list "*) echo '{"envelopes":[{"id":"message"}]}' ;;
 *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "himalaya"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	m := newModel(himalaya{}, 10)
	_, counts := m.Update(m.Init()())
	if counts == nil || m.busy || m.group() == nil || m.group().Unread != nil {
		t.Fatal("expected folders before count request")
	}
	_, open := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if open == nil || !m.busy {
		t.Fatal("could not enter inbox before counts")
	}
	m.Update(counts())
	if !m.busy || m.group().Unread == nil || *m.group().Unread != 4 {
		t.Fatal("counts disrupted foreground load")
	}
	m.Update(open())
	if m.current() == nil || m.current().ID != "message" {
		t.Fatal("missing summary")
	}
	m.seen(m.current(), true)
	press(m, "q")
	_, reopen := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if reopen != nil || m.busy || m.current() == nil || !m.current().seen {
		t.Fatal("expected immediate updated summary")
	}
	if press(m, "g") == nil || !m.busy {
		t.Fatal("manual refresh used cache")
	}
}

func TestIgnoreStaleCounts(t *testing.T) {
	m := newModel(himalaya{}, 10)
	m.groups = []*group{{Name: "inbox"}, {Name: "work"}}
	m.onlyUnread = true
	m.groupPos = 1
	m.fetchCounts()
	old := m.counts
	m.fetchCounts()
	zero := 0
	counts := []*group{{Name: "inbox", Unread: &zero}, {Name: "work", Unread: &zero}}
	m.applyCounts(countsReady{request: old, groups: counts})
	if m.groupPos != 1 || m.group().Unread != nil {
		t.Fatal("stale counts applied")
	}
	m.changed(m.groups[1], nil)
	m.applyCounts(countsReady{request: m.counts, groups: counts})
	if m.groupPos != 0 || m.group() != m.groups[1] || m.group().Unread != nil {
		t.Fatal("selection lost or edited count overwritten")
	}
}

func TestSummaryCache(t *testing.T) {
	m := newModel(himalaya{}, 10)
	g := &group{Name: "inbox"}
	rows := []*envelope{{ID: "one"}}
	m.remember("inbox", "", rows)
	if _, _, ok := m.cache.lookup("other", ""); ok {
		t.Fatal("wrong mailbox")
	}
	if _, _, ok := m.cache.lookup("inbox", unreadQuery); ok {
		t.Fatal("wrong query")
	}
	if _, fresh, ok := m.cache.lookup("inbox", ""); !ok || !fresh {
		t.Fatal("new page should be fresh")
	}
	m.remember("inbox", unreadQuery, rows)
	m.changed(g, nil)
	for _, query := range []string{"", unreadQuery} {
		if kept, fresh, ok := m.cache.lookup("inbox", query); !ok || fresh || len(kept) != 1 {
			t.Fatal("a move should keep the page to show while updating it")
		}
	}
	m.cache[cacheKey{"inbox", ""}] = cachedPage{at: time.Now().Add(-cacheLifetime), rows: rows}
	if _, fresh, ok := m.cache.lookup("inbox", ""); !ok || fresh {
		t.Fatal("an expired page should be shown while updating it")
	}
}

func TestToggleUnread(t *testing.T) {
	h, root := testMailbox(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, id := range []string{"read", "new"} {
		if err := os.WriteFile(filepath.Join(root, "inbox", "new", id), []byte("From: a@example.org\r\nSubject: "+id+"\r\n\r\nHi"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.flag("inbox", "read", "seen", true); err != nil {
		t.Fatal(err)
	}
	m := newModel(h, 10)
	run := func(cmd tea.Cmd) {
		t.Helper()
		settle(m, cmd)
		if m.status != "" {
			t.Fatal(m.status)
		}
	}
	run(m.Init())
	run(m.load(1, "", false))
	run(press(m, "l"))
	if m.query != unreadQuery || len(m.entries) != 1 || m.current().ID != "new" {
		t.Fatal("expected only unread mail")
	}
	if cmd := press(m, "l"); cmd != nil || m.query != "" || len(m.entries) != 2 || m.current().ID != "new" {
		t.Fatal("expected cached all mail with selection retained")
	}
	run(press(m, "d"))
	run(press(m, "l"))
	if m.query != unreadQuery || len(m.entries) != 0 {
		t.Fatal("expected empty unread view after marking read")
	}
	run(press(m, "L"))
	if m.query != "" || len(m.entries) != 2 {
		t.Fatal("could not exit empty unread view")
	}
}
