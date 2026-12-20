package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func placeMailbox(t *testing.T) himalaya {
	t.Helper()
	h, root := testMailbox(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for i := range 6 {
		raw := fmt.Sprintf("From: %s@example.org\r\nMessage-ID: <%d@example.org>\r\nSubject: Mail %d\r\nDate: Wed, 16 Dec 2026 10:0%d:00 +0000\r\n\r\n%s", []string{"ann", "bob"}[i%2], i, i, i, strings.Repeat("line\r\n", 60))
		if err := os.WriteFile(filepath.Join(root, "archive", "new", fmt.Sprint(i)), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return h
}
func named(m *model, name string) *group {
	for _, g := range m.groups {
		if g.Name == name {
			return g
		}
	}
	return nil
}
func startAt(t *testing.T, h himalaya, size int) *model {
	t.Helper()
	p, err := loadPlace(h.config)
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(h, size)
	m.resume(p)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	settle(m, m.Init())
	if m.status != "" || m.busy {
		t.Fatal("start: ", m.status)
	}
	return m
}
func typeKeys(m *model, keys string) {
	for _, r := range keys {
		key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
		switch r {
		case '\r':
			key = tea.KeyMsg{Type: tea.KeyEnter}
		case '\x1b':
			key = tea.KeyMsg{Type: tea.KeyEsc}
		case '↓':
			key = tea.KeyMsg{Type: tea.KeyDown}
		}
		_, cmd := m.Update(key)
		settle(m, cmd)
	}
}

// screen is what the user sees, apart from marks on messages.
func screen(m *model) string {
	row := ""
	if r := m.current(); r != nil {
		row = r.ID
	}
	return fmt.Sprintf("%s|%v|%s|%d|%s|%s|%d|%v|%v", m.group().Name, m.active != nil, m.query, m.page, row, m.openID, m.offset, m.threaded, m.layout)
}
func TestResumeMaildir(t *testing.T) {
	for _, tc := range []struct {
		name, keys string
		size       int
	}{
		{"folder list", "", 10}, {"summary", "\r↓↓", 10}, {"second page", "\r]↓", 2},
		{"reading", "\r↓\r  ", 10}, {"reading, cursor elsewhere", "\r\r ↓↓", 10},
		{"sender", "\r↓f↓", 10}, {"flat list", "\rt↓", 10}, {"search", "\r/from:bob\r\r", 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := placeMailbox(t)
			m := startAt(t, h, tc.size)
			m.selectGroup(named(m, "archive"))
			typeKeys(m, tc.keys)
			if named(m, "archive") != m.group() || m.status != "" {
				t.Fatal("setup: ", m.status)
			}
			want := screen(m)
			typeKeys(m, strings.Repeat("q", 2)) // leave the way users do
			if err := savePlace(h.config, m.exitPlace()); err != nil {
				t.Fatal(err)
			}
			next := startAt(t, h, tc.size)
			if got := screen(next); got != want {
				t.Fatalf("got  %s\nwant %s", got, want)
			}
			if next.searching() {
				typeKeys(next, "\x1b\x1b")
				if next.searching() || next.active == nil {
					t.Fatal("Esc should still leave the search")
				}
			}
		})
	}
}

// The message just read is no longer in the unread view.
func TestResumeUnreadMaildir(t *testing.T) {
	h := placeMailbox(t)
	m := startAt(t, h, 10)
	m.selectGroup(named(m, "archive"))
	typeKeys(m, " ↓↓\r")
	next := m.entries[m.pos+1].ID
	if err := savePlace(h.config, m.exitPlace()); err != nil {
		t.Fatal(err)
	}
	m = startAt(t, h, 10)
	if m.query != unreadQuery || m.current().ID != next || m.body != "" || m.current().seen {
		t.Fatal(screen(m), next)
	}
}
func TestResumeLeavesUnreadMail(t *testing.T) {
	h := placeMailbox(t)
	m := startAt(t, h, 10)
	m.selectGroup(named(m, "archive"))
	typeKeys(m, "\r\ru")
	if err := savePlace(h.config, m.exitPlace()); err != nil {
		t.Fatal(err)
	}
	if m = startAt(t, h, 10); m.body != "" || m.current().seen {
		t.Fatal("marked mail read at startup")
	}
}
func TestLeavingPlace(t *testing.T) {
	h := placeMailbox(t)
	m := startAt(t, h, 10)
	m.selectGroup(named(m, "archive"))
	typeKeys(m, "\r\rqq")
	if p := m.exitPlace(); p.List == nil || p.List.Open == "" {
		t.Fatal("a run of q should count as leaving from the message")
	}
	typeKeys(m, "P")
	if p := m.exitPlace(); p.List != nil || p.Folder != named(m, "inbox").mailbox() {
		t.Fatal("moving on should forget the folder", p)
	}
}
func TestResumeAccountAndMissingFolder(t *testing.T) {
	h := placeMailbox(t)
	p := &place{Account: "other", Folder: "archive"}
	m := newModel(h, 10)
	if m.resume(p); m.backend.account != "test" || m.resuming != nil {
		t.Fatal("-a should win")
	}
	m = newModel(himalaya{config: h.config}, 10)
	if m.resume(p); m.backend.account != "other" || m.exitPlace() != nil {
		t.Fatal("expected the saved account, kept until it has loaded")
	}
	if err := savePlace(h.config, &place{Account: "test", Folder: "gone", List: &listPlace{Page: 1}}); err != nil {
		t.Fatal(err)
	}
	if m = startAt(t, h, 10); m.active != nil || m.group() == nil {
		t.Fatal("expected the folder list")
	}
}
func TestPlaceFile(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if p, err := loadPlace(""); p != nil || err != nil {
		t.Fatal(p, err)
	}
	want := &place{Account: "a", Folder: "b", List: &listPlace{Query: "q", Page: 2, Keep: []string{"1"}, Origin: &originPlace{"c", "", 1, "2"}}}
	if err := savePlace("", want); err != nil {
		t.Fatal(err)
	}
	if got, err := loadPlace(""); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	path, _ := placePath("")
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if p, err := loadPlace(""); p != nil || err == nil {
		t.Fatal("expected an error for a damaged file")
	}
}
func TestResumeKeepsSplash(t *testing.T) {
	h := placeMailbox(t)
	box := named(startAt(t, h, 10), "archive").mailbox()
	m := newModel(h, 10)
	m.splash = true
	m.resume(&place{Account: "test", Folder: box, List: &listPlace{Page: 1}})
	_, cmd := m.Update(m.Init()())
	if !m.splash || !m.busy {
		t.Fatal("showed the folder list on the way")
	}
	settle(m, cmd)
	if m.splash || m.active == nil {
		t.Fatal("splash screen stayed")
	}
}
