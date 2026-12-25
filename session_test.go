package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRepl answers each line with the script's output, counting the
// processes started in starts.
func fakeRepl(t *testing.T, script string) (himalaya, string) {
	t.Helper()
	starts := filepath.Join(t.TempDir(), "starts")
	fakeHimalaya(t, `echo started >> `+starts+`
while read -r line; do
`+script+`
done`)
	h := himalaya{pool: newPool()}
	t.Cleanup(h.close)
	return h, starts
}
func countLines(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(data), "\n")
}

func TestSessionReuse(t *testing.T) {
	h, starts := fakeRepl(t, `case "$line" in
*bad*) echo '{"code":"message-not-found","error":"Not here","sources":["inbox"]}' ;;
*part*) echo '{"envelopes":[{"id":"ok"}],"errors":[{"id":"x","error":"Cannot read it"}]}' ;;
*) echo '{"envelopes":[{"id":"1"}],"errors":[]}' ;;
esac`)
	for range 3 {
		if rows, err := h.list("inbox", 1, 10, ""); err != nil || len(rows) != 1 {
			t.Fatal(rows, err)
		}
	}
	if err := h.move("inbox", "bad", "archive"); err == nil || err.Error() != "Not here · inbox" {
		t.Fatal(err)
	}
	rows, err := h.list("inbox", 1, 10, "part")
	if err != nil || len(rows) != 1 || rows[0].ID != "ok" {
		t.Fatal("partial listing should still list", rows, err)
	}
	if n := countLines(t, starts); n != 1 {
		t.Fatalf("started %d processes, want 1", n)
	}
	// Lanes have sessions of their own.
	if _, err := h.on(prefetchLane).list("inbox", 1, 10, ""); err != nil {
		t.Fatal(err)
	}
	if n := countLines(t, starts); n != 2 {
		t.Fatalf("started %d processes, want 2", n)
	}
}

func TestSessionLost(t *testing.T) {
	// Each process answers once and then exits, like a dropped connection.
	h, starts := fakeRepl(t, `echo "{\"envelopes\":[{\"id\":\"1\"}],\"errors\":[]}"
exit 0`)
	for range 2 {
		if rows, err := h.list("inbox", 1, 10, ""); err != nil || len(rows) != 1 {
			t.Fatal("a read should retry on a fresh session", rows, err)
		}
	}
	if n := countLines(t, starts); n != 2 {
		t.Fatalf("started %d processes, want 2", n)
	}
	if err := h.move("inbox", "1", "archive"); err == nil || !strings.Contains(err.Error(), "Lost the connection") {
		t.Fatal("a cut-off move must not be repeated", err)
	}
	if n := countLines(t, starts); n != 2 {
		t.Fatalf("started %d processes, want 2", n)
	}
}

func TestSessionStartFailure(t *testing.T) {
	fakeHimalaya(t, `echo 'Cannot log in' >&2; exit 1`)
	h := himalaya{pool: newPool()}
	defer h.close()
	if _, err := h.groups(); err == nil || err.Error() != "Cannot log in" {
		t.Fatal(err)
	}
}

func TestSessionClosed(t *testing.T) {
	fakeHimalaya(t, `echo '{"mailboxes":[],"errors":[]}'`)
	h := himalaya{pool: newPool()}
	h.close()
	if _, err := h.groups(); err != nil {
		t.Fatal("a closed pool should fall back to a process", err)
	}
}

func TestSessionQuoting(t *testing.T) {
	h, root := testMailbox(t)
	box := filepath.Join(root, "My box")
	for _, part := range []string{"cur", "new", "tmp"} {
		if err := os.MkdirAll(filepath.Join(box, part), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(box, "new", "1"), []byte("From: a@example.org\r\nSubject: it's \"here\" \\o/\r\n\r\nHi"), 0600); err != nil {
		t.Fatal(err)
	}
	rows, err := h.list(box, 1, 10, `subject:"it's"`)
	if err != nil || len(rows) != 1 || rows[0].Subject != `it's "here" \o/` {
		t.Fatal(rows, err)
	}
}
