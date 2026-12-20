package main

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// allMailModel shows a search in All Mail, started from News. Message "a1" is
// also in Inbox and News, "a2" in Inbox and "a3" in neither.
func allMailModel(t *testing.T) (*model, string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	fakeHimalaya(t, fmt.Sprintf(`echo "$*" >> '%s/log'
case "$*" in
*'search --mailbox=Inbox '*'mid:"m1"') echo '{"envelopes":[{"id":"i1","messageId":"m1"},{"id":"i8","messageId":"xm1"}]}' ;;
*'search --mailbox=Inbox '*'mid:"m2"') echo '{"envelopes":[{"id":"i2","messageId":"m2"}]}' ;;
*'search --mailbox=News '*'mid:"m1"') echo '{"envelopes":[{"id":"n1","messageId":"m1"}]}' ;;
*'search --mailbox=All '*'-p 1 '*) echo '{"envelopes":[{"id":"a1","messageId":"m1"},{"id":"a2","messageId":"m2"},{"id":"a3","messageId":"m3"}]}' ;;
*search*|*list*) echo '{"envelopes":[]}' ;;
*) echo '{"text":"Hello"}' ;;
esac`, dir))
	m := newModel(himalaya{}, 10)
	m.busy, m.status = false, ""
	m.groups = []*group{{Name: "Inbox", Role: "inbox"}, {Name: "News"}, {Name: "All", Role: "all"}, {Name: "Archive"}}
	m.archiveID = "Archive"
	m.active, m.page = m.groups[1], 1
	m.rows = []*envelope{{ID: "1", From: []address{{Email: "a@example.org"}}}}
	m.rebuild("")
	m.threaded = false
	settle(m, press(m, "f"))
	if !m.allMail() || len(m.rows) != 3 || m.status != "" {
		t.Fatal(m.status, len(m.rows))
	}
	return m, dir
}
func shown(m *model) string {
	var ids []string
	for _, e := range m.entries {
		ids = append(ids, e.ID)
	}
	return strings.Join(ids, " ")
}
func moves(t *testing.T, dir string) string {
	t.Helper()
	var found []string
	for _, line := range strings.Split(calls(t, dir), "\n") {
		if _, move, ok := strings.Cut(line, "message move "); ok {
			found = append(found, move)
		}
	}
	return strings.Join(found, "\n")
}

const (
	fromInbox1 = "--from=Inbox --to=Archive -- i1"
	fromNews1  = "--from=News --to=Archive -- n1"
	fromInbox2 = "--from=Inbox --to=Archive -- i2"
	fromAll3   = "--from=All --to=Archive -- a3"
)

func TestArchiveInAllMail(t *testing.T) {
	m, dir := allMailModel(t)
	want := []string{"a2 a3", "a3", ""}
	for _, left := range want {
		settle(m, press(m, "a"))
		if shown(m) != left || m.status != "" || !m.searching() {
			t.Fatalf("shows %q, want %q; %s", shown(m), left, m.status)
		}
	}
	if got := moves(t, dir); got != strings.Join([]string{fromInbox1, fromNews1, fromInbox2, fromAll3}, "\n") {
		t.Fatal(got)
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	settle(m, cmd)
	if m.active.Name != "News" || !strings.Contains(calls(t, dir), "envelope list --mailbox=News") {
		t.Fatal("expected a fresh list of the first folder")
	}
}
func TestArchiveWhileReadingAllMail(t *testing.T) {
	m, dir := allMailModel(t)
	settle(m, m.read())
	for _, next := range []string{"a2", "a3", ""} {
		settle(m, press(m, "a"))
		if m.openID != next || (m.body == "") != (next == "") {
			t.Fatalf("opened %q, want %q; %s", m.openID, next, m.status)
		}
	}
	if shown(m) != "" || m.status != "Archived · no next message" {
		t.Fatal("archived mail came back: ", shown(m), m.status)
	}
	if got := strings.Count(moves(t, dir), "\n") + 1; got != 4 {
		t.Fatal(moves(t, dir))
	}
}
func TestArchiveToAllMail(t *testing.T) {
	m, dir := allMailModel(t)
	m.archiveID = "All"
	for range 3 {
		settle(m, press(m, "a"))
	}
	want := strings.ReplaceAll(strings.Join([]string{fromInbox1, fromNews1, fromInbox2}, "\n"), "to=Archive", "to=All")
	if got := moves(t, dir); got != want || shown(m) != "" {
		t.Fatal(got, shown(m))
	}
}
func TestArchiveInAllMailFails(t *testing.T) {
	m, dir := allMailModel(t)
	m.rows[0].MessageID = ""
	settle(m, press(m, "a"))
	if shown(m) != "a1 a2 a3" || moves(t, dir) != "" || !strings.Contains(m.status, "Cannot find") {
		t.Fatal(shown(m), m.status)
	}
}
