package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func fakeHimalaya(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(dir, "himalaya"), []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
}
func TestRejectOldHimalaya(t *testing.T) {
	fakeHimalaya(t, `echo '{"mailboxes":[{"name":"inbox"}]}'`)
	if _, err := (himalaya{}).groups(); err == nil || !strings.Contains(err.Error(), "needs Himalaya 3") {
		t.Fatal(err)
	}
}
func TestPartialResults(t *testing.T) {
	fakeHimalaya(t, `echo '{"envelopes":[{"id":"ok"}],"count":0,"errors":[{"id":"bad","error":"Cannot read it"}]}'; exit 3`)
	rows, err := (himalaya{}).list("inbox", 1, 10, "")
	if err != nil || len(rows) != 1 || rows[0].ID != "ok" {
		t.Fatal(rows, err)
	}
	if err := (himalaya{}).move("inbox", "bad", "archive"); err == nil || err.Error() != "Cannot read it" {
		t.Fatal(err)
	}
}
func TestSendOutcome(t *testing.T) {
	for _, tc := range []struct {
		script, status string
		keep           bool
	}{
		{`echo '{"sent":true,"errors":[]}'`, "Sent", false},
		{`echo '{"sent":true,"errors":[{"id":null,"error":"No copy saved"}]}'; exit 3`, "Sent, do not resend · No copy saved", false},
		{`echo '{"error":"Offline","sources":[]}'; exit 1`, "Offline · m resumes draft", true},
	} {
		fakeHimalaya(t, "cat >/dev/null\n"+tc.script)
		m := newModel(himalaya{}, 10)
		m.busy = false
		m.draft = &draft{text: "To: a@example.org\n\nHi"}
		m.confirm(nil)
		press(m, "y")
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m.Update(cmd())
		if m.status != tc.status || (m.draft != nil) != tc.keep {
			t.Fatalf("status %q, draft kept %v", m.status, m.draft != nil)
		}
	}
}
func TestConfigFiles(t *testing.T) {
	fakeHimalaya(t, `echo "$*"`)
	out, err := himalaya{config: "a.toml" + string(os.PathListSeparator) + "b.toml"}.run(true, nil, "x")
	if err != nil || strings.TrimSpace(string(out)) != "--config a.toml --config b.toml x" {
		t.Fatal(string(out), err)
	}
}
