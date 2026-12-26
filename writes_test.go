package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func writesModel(t *testing.T, script string) *model {
	t.Helper()
	fakeHimalaya(t, script)
	m := newModel(himalaya{}, 10)
	m.busy, m.status, m.threaded = false, "", false
	unread := 2
	m.groups = []*group{{Name: "inbox", Unread: &unread}, {Name: "archive"}}
	m.active = m.groups[0]
	m.archiveID = "archive"
	m.rows = []*envelope{{ID: "1"}, {ID: "2"}}
	m.pages = [][]*envelope{m.rows}
	m.page = 1
	m.rebuild("")
	return m
}

func TestFailedFlagsUndone(t *testing.T) {
	m := writesModel(t, `echo '{"error":"Offline"}'; exit 1`)
	cmd := press(m, ".!")
	if m.busy || !m.rows[0].flagged || m.rows[1].flagged {
		t.Fatal("the flag should show at once without holding up the keyboard")
	}
	settle(m, cmd)
	if m.rows[0].flagged || m.alert != "Cannot update flags: Offline" {
		t.Fatal(m.rows[0].flagged, m.alert)
	}
	m.pos = 0
	cmd = press(m, "d")
	if !m.rows[0].seen || *m.groups[0].Unread != 1 {
		t.Fatal("mark read should show at once")
	}
	settle(m, cmd)
	if m.rows[0].seen || *m.groups[0].Unread != 2 {
		t.Fatal("a refused mark should be undone")
	}
}

func TestFailedMoveReloads(t *testing.T) {
	m := writesModel(t, `case "$*" in
*"message move"*) echo '{"error":"Offline"}'; exit 1 ;;
*"envelope list"*) echo '{"envelopes":[{"id":"1"},{"id":"2"}],"errors":[]}' ;;
esac`)
	cmd := press(m, "a")
	if m.busy || len(m.entries) != 1 || m.current().ID != "2" {
		t.Fatal("the message should leave at once")
	}
	settle(m, cmd)
	if len(m.entries) != 2 || m.alert != "Cannot archive: Offline" {
		t.Fatal("a failed move should show the real list", len(m.entries), m.alert)
	}
}

func TestQuietRefresh(t *testing.T) {
	m := writesModel(t, `case "$*" in
*"envelope list"*) echo '{"envelopes":[{"id":"2"},{"id":"3"}],"errors":[]}' ;;
*) echo '{"errors":[]}' ;;
esac`)
	cmd := press(m, "a")
	settle(m, cmd)
	if m.busy || len(m.entries) != 2 || m.entries[1].ID != "3" || m.current().ID != "2" {
		t.Fatal("the refresh should fill the page and keep the cursor", m.entries)
	}
	// A change made while the refresh runs makes its result stale.
	refresh := m.refreshQuietly(false)
	msg := refresh()
	m.rows[0].flagged = true
	m.edits++
	m.Update(msg)
	if !m.rows[0].flagged {
		t.Fatal("a stale refresh replaced newer changes")
	}
	if _, ok := msg.(quietly); !ok || strings.Contains(m.status, "…") {
		t.Fatal("a quiet refresh should not show progress", m.status)
	}
}

func TestLeaveSearchAtOnce(t *testing.T) {
	m := writesModel(t, `case "$*" in
*search*) echo '{"envelopes":[{"id":"2"}],"errors":[]}' ;;
*"envelope list"*) echo '{"envelopes":[{"id":"1"},{"id":"3"}],"errors":[]}' ;;
*) echo '{"errors":[]}' ;;
esac`)
	m.page = 2
	m.pages = [][]*envelope{{{ID: "0"}}, m.rows}
	m.folded["1"] = true
	m.pos = 1
	settle(m, press(m, "/"))
	press(m, "x")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	settle(m, cmd)
	if !m.searching() || len(m.entries) != 1 {
		t.Fatal("expected search results")
	}
	// Archive the result: it is message 2 of the folder.
	settle(m, press(m, "a"))
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.busy || m.searching() || m.page != 2 || !m.folded["1"] || len(m.entries) != 1 || m.current().ID != "1" {
		t.Fatal("the folder should show at once without the archived mail", m.page, m.folded, len(m.entries))
	}
	settle(m, cmd)
	if len(m.entries) != 2 || m.entries[1].ID != "3" {
		t.Fatal("the folder should then be updated", m.entries)
	}
}

func TestReopenFolderAtOnce(t *testing.T) {
	m := writesModel(t, `echo '{"envelopes":[{"id":"1"},{"id":"9"}],"errors":[]}'`)
	m.remember("inbox", "", m.rows)
	m.cache.stale(cacheKey{"inbox", ""})
	m.gone[goneKey{"inbox", "2"}] = true
	settle(m, press(m, "q"))
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.busy || m.active == nil || len(m.entries) != 1 {
		t.Fatal("the kept page should show at once, without moved mail")
	}
	settle(m, cmd)
	if len(m.entries) != 2 || m.entries[1].ID != "9" {
		t.Fatal("the page should then be updated", m.entries)
	}
}

func TestSpam(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls")
	m := writesModel(t, `echo "$*" >> `+log+`
case "$*" in
*"message move"*) [ -n "$FAIL" ] && { echo '{"error":"Offline"}'; exit 1; } ; echo '{}' ;;
*"envelope list"*) echo '{"envelopes":[{"id":"2"}],"errors":[]}' ;;
esac`)
	if press(m, "X") != nil || len(m.entries) != 2 || !strings.HasPrefix(m.status, "No spam folder") {
		t.Fatal("without a junk folder nothing should move", m.status)
	}
	m.groups = append(m.groups, &group{Name: "Junk", Role: "junk"})
	settle(m, press(m, ".X"))
	if len(m.entries) != 1 || m.current().ID != "2" || m.alert != "" {
		t.Fatal("the marked message should leave at once", len(m.entries), m.alert)
	}
	calls, _ := os.ReadFile(log)
	if !strings.Contains(string(calls), "message move --from=inbox --to=Junk -- 1") {
		t.Fatal(string(calls))
	}
	t.Setenv("FAIL", "1")
	settle(m, press(m, "X"))
	if m.alert != "Cannot move to spam: Offline" {
		t.Fatal(m.alert)
	}
	m.active = m.groups[2]
	if press(m, "X") != nil || m.status != "Already in Junk" {
		t.Fatal(m.status)
	}
}
