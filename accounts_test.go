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

// twoAccounts holds a message with the same ID in each account.
func twoAccounts(t *testing.T) *model {
	t.Helper()
	h, root := testMailbox(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	other := filepath.Join(filepath.Dir(root), "other")
	for dir, text := range map[string]string{root: "First account", other: "Second account"} {
		for _, part := range []string{"cur", "new", "tmp"} {
			if err := os.MkdirAll(filepath.Join(dir, "inbox", part), 0700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "inbox", "new", "1"), []byte("From: a@example.org\r\nSubject: Hi\r\n\r\n"+text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	config, err := os.ReadFile(h.config)
	if err != nil {
		t.Fatal(err)
	}
	config = append(config, fmt.Sprintf("[accounts.work]\nemail=\"me@work.example\"\nmaildir.root=%q\n[accounts.broken]\nemail=\"x@example.org\"\nmaildir.root=%q\n", other, filepath.Join(root, "missing"))...)
	if err := os.WriteFile(h.config, config, 0600); err != nil {
		t.Fatal(err)
	}
	m := newModel(himalaya{config: h.config}, 10)
	m.maxFetching = 2
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	settle(m, m.Init())
	openInbox(t, m)
	return m
}
func enter(m *model) {
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	settle(m, cmd)
}
func openInbox(t *testing.T, m *model) {
	t.Helper()
	for i, g := range m.visible() {
		if g.Name == "inbox" {
			m.groupPos = i
		}
	}
	enter(m)
	if m.current() == nil {
		t.Fatal("no messages: ", m.status)
	}
}
func TestSwitchAccount(t *testing.T) {
	m := twoAccounts(t)
	enter(m)
	if !strings.Contains(m.body, "First account") {
		t.Fatal(m.body)
	}
	if err := m.backend.saveArchive("archive"); err != nil {
		t.Fatal(err)
	}
	m.archiveID = "archive"
	settle(m, press(m, "s"))
	if m.picker == nil || m.picker.mode != switchAccount || len(m.picker.folders) != 3 {
		t.Fatal("expected account picker: ", m.status)
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Switch account") || !strings.Contains(view, "3 accounts") || !strings.Contains(view, "test  ✓") {
		t.Fatal(view)
	}
	press(m, "work")
	enter(m)
	if m.backend.account != "work" || m.active != nil || m.body != "" || m.archiveID != "" || m.status != "Account · work" {
		t.Fatal(m.backend, m.archiveID, m.status)
	}
	openInbox(t, m)
	if m.current().seen {
		t.Fatal("read state leaked between accounts")
	}
	enter(m)
	if !strings.Contains(m.body, "Second account") {
		t.Fatal("wrong message: ", m.body)
	}
	settle(m, press(m, "s"))
	press(m, "test")
	enter(m)
	if m.backend.account != "" || m.archiveID != "archive" {
		t.Fatal("default account lost its archive folder")
	}
}
func TestSwitchAccountKeepsState(t *testing.T) {
	m := twoAccounts(t)
	enter(m)
	before := m.backend
	same := func(what string) {
		t.Helper()
		if m.backend != before || m.active == nil || m.picker != nil || !strings.Contains(m.body, "First account") {
			t.Fatal(what, m.status)
		}
	}
	settle(m, press(m, "s"))
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	same("cancel")
	settle(m, press(m, "s"))
	press(m, "test")
	enter(m)
	same("current account")
	settle(m, press(m, "s"))
	press(m, "broken")
	enter(m)
	if m.status == "" {
		t.Fatal("no error shown")
	}
	same("failed switch")
	m.draft = &draft{}
	if press(m, "s") != nil || !strings.Contains(m.status, "draft") {
		t.Fatal("switched with a draft")
	}
	same("draft")
}
func TestSingleAccount(t *testing.T) {
	fakeHimalaya(t, `echo '{"accounts":[{"name":"only","default":true}]}'`)
	m := newModel(himalaya{}, 10)
	m.busy = false
	settle(m, press(m, "s"))
	if m.picker != nil || m.status != "No other account is configured" {
		t.Fatal(m.status)
	}
}
