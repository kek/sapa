package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestThreads(t *testing.T) {
	row := func(id, parent string) *envelope {
		return &envelope{ID: id, MessageID: id, InReplyTo: []string{parent}}
	}
	rows := []*envelope{row("c", "b"), row("d", ""), row("b", "a"), row("a", "")}
	for _, tc := range []struct {
		folded string
		want   string
	}{{"", "a0b1c2d0"}, {"b", "a0b1d0"}} {
		var got string
		for _, e := range threads(rows, map[string]bool{tc.folded: true}) {
			got += fmt.Sprint(e.ID, e.depth)
		}
		if got != tc.want {
			t.Fatal(got)
		}
	}
	if len(threads([]*envelope{row("a", "b"), row("b", "a")}, nil)) != 2 {
		t.Fatal("cycle")
	}
}
func TestArticle(t *testing.T) {
	msg := message{HTML: "<style>secret</style><p>Hello &amp; welcome</p><script>hidden</script>"}
	text := msg.article()
	if !strings.HasSuffix(text, "Hello & welcome") || strings.Contains(text, "secret") {
		t.Fatal(text)
	}
	if lines := wrap("世界a\n\x1bX", 4); !slices.Equal(lines, []string{"世界", "a", " X"}) {
		t.Fatal(lines)
	}
}
func TestPlainHTML(t *testing.T) {
	for src, want := range map[string]string{
		"<div>\n  <div>\n    One\n   two </div></div>\n\n\n<p>Three</p>": "One two\n\nThree",
		"a<br>b<br><br><br><br>c": "a\nb\n\nc",
		"<table><tr><td>A</td><td>1</td></tr><tr><td>B</td></tr></table>": "A 1\nB",
		"<b>bold</b>er, <i>not</i> split":                                 "bolder, not split",
		"x<pre>a\n\n  b</pre>y":                                           "x\n\na\n\n  b\n\ny",
		"Hi&nbsp;&#847; &zwnj;&nbsp;&#8203; &shy; you":                    "Hi you",
		"\u0645\u06cc\u200c\u062e\u0648":                                  "\u0645\u06cc\u200c\u062e\u0648",
		"<ul><li>a</li><li>b</li></ul>":                                   "a\nb",
	} {
		if got := plainHTML(src); got != want {
			t.Errorf("%q: got %q, want %q", src, got, want)
		}
	}
}
func TestPageInPlainText(t *testing.T) {
	page := "Intro\n\n<!DOCTYPE html><HTML lang=en><body><p>Markup</p></body></HTML>"
	for _, tc := range []struct{ text, html, want string }{
		{page, "<p>Readable</p>", "Readable"},
		{page, "", page},            // nothing better to show
		{page, "<img src=x>", page}, // no text in the HTML
		{"Use the <html> tag", "<p>No</p>", "Use the <html> tag"},
	} {
		if got := (message{Text: tc.text, HTML: tc.html}).article(); !strings.HasSuffix(got, "\n\n"+tc.want) {
			t.Errorf("want %q, got %q", tc.want, got)
		}
	}
}
func TestUnreadPages(t *testing.T) {
	var rows []*envelope
	for i := range 5 {
		rows = append(rows, &envelope{ID: fmt.Sprint(i)})
	}
	list := func(box string, page, size int, q string) ([]*envelope, error) {
		unread := slices.DeleteFunc(slices.Clone(rows), func(r *envelope) bool { return r.seen })
		return unread[min(len(unread), (page-1)*size):min(len(unread), page*size)], nil
	}
	var pages [][]*envelope
	for i, page := range []int{1, 2, 3, 2, 2} {
		s := summary{page: page, query: unreadQuery, pages: pages}
		if err := s.fetch(list, "inbox", 2, i == 4); err != nil {
			t.Fatal(err)
		}
		var got string
		for _, r := range s.rows {
			got += r.ID
		}
		if want := []string{"01", "23", "4", "23", "12"}[i]; want != got {
			t.Fatalf("want %s got %s", want, got)
		}
		rows[0].seen = true
		pages = s.pages
	}
}
func TestFilterAndRapidKeys(t *testing.T) {
	m := newModel(himalaya{}, 10)
	m.busy = false
	count, next := 1, 2
	m.groups = []*group{{ID: "a", Unread: &count}, {ID: "b", Unread: &next}}
	m.onlyUnread = true
	m.active = m.groups[0]
	m.rows = []*envelope{{ID: "x"}}
	m.rebuild("")
	m.seen(m.current(), true)
	if m.group().ID != "a" {
		t.Fatal("changed group while reading")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Bm")})
	if m.picker == nil || m.picker.mode != moveTo {
		t.Fatal("lost move prefix")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if m.group().ID != "b" {
		t.Fatal("wrong group on exit")
	}
}
func TestDraft(t *testing.T) {
	data := []byte("From: Me <me@example.org>\r\nTo: <pat@example.org>\r\nSubject: Re: Test\r\nIn-Reply-To: <a@example.org>\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n> Original")
	d, err := parseTemplate(data)
	if err != nil {
		t.Fatal(err)
	}
	if d.text != "To: pat@example.org\nCc: \nSubject: Re: Test\n\n\n> Original" {
		t.Fatalf("%q", d.text)
	}
	m := newModel(himalaya{}, 10)
	m.draft = d
	m.busy = false
	m.confirm(nil)
	if cmd := m.input(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil || m.draft == nil {
		t.Fatal("empty response should keep draft")
	}
	m.confirm(nil)
	m.input(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if cmd := m.input(tea.KeyMsg{Type: tea.KeyEnter}); cmd == nil || !m.busy {
		t.Fatal("expected send command")
	}
	for _, text := range []string{"To: \n\nHi", "To: a@example.org\nBcc: b@example.org\n\nHi", "To: a@example.org\nHi", "To: x@example.org\nTo: y@example.org\n\nHi"} {
		d.text = text
		if _, _, err := d.build(); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
}
func TestGroupScreen(t *testing.T) {
	m := newModel(himalaya{}, 10)
	m.status = ""
	m.groups = []*group{{Name: "inbox"}}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	if len(lines) != 24 || !strings.Contains(lines[0], "✉ sapa  All folders") || strings.TrimRight(lines[1], " ") != " ▸      ?: inbox" || strings.TrimRight(lines[22], " ") != " Groups  1/1" {
		t.Fatal(lines)
	}
}

func testMailbox(t *testing.T) (himalaya, string) {
	t.Helper()
	if _, err := exec.LookPath("himalaya"); err != nil {
		t.Skip("requires Himalaya 3")
	}
	dir := t.TempDir()
	root := filepath.Join(dir, "mail")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, box := range []string{"inbox", "archive"} {
		for _, part := range []string{"cur", "new", "tmp"} {
			check(os.MkdirAll(filepath.Join(root, box, part), 0700))
		}
	}
	h := himalaya{account: "test", config: filepath.Join(dir, "config.toml"), pool: newPool()}
	t.Cleanup(h.close)
	check(os.WriteFile(h.config, []byte(fmt.Sprintf("[accounts.test]\ndefault=true\nemail=\"me@example.org\"\n[accounts.test.maildir]\nroot=%q\n", root)), 0600))
	return h, root
}

func TestMaildir(t *testing.T) {
	h, root := testMailbox(t)
	dir := filepath.Dir(root)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	groups, err := h.groups()
	check(err)
	box := ""
	for _, g := range groups {
		if g.Name == "inbox" {
			box = g.mailbox()
		}
	}
	if box == "" {
		t.Fatal("no inbox")
	}
	d, err := h.template("", "", false)
	check(err)
	d.text = "To: Pat <pat@example.org>\nCc: \nSubject: Salut\n\nHéllo"
	data, _, err := d.build()
	check(err)
	check(os.WriteFile(filepath.Join(root, "inbox/new/1234"), data, 0600))
	rows, err := h.list(box, 1, 10, unreadQuery)
	check(err)
	if len(rows) != 1 || rows[0].ID != "1234" {
		t.Fatal(rows)
	}
	msg, err := h.fetchMessage(box, "1234", true)
	check(err)
	body := msg.article()
	if !strings.Contains(body, "Héllo") {
		t.Fatal(body)
	}
	rows, err = h.list(box, 1, 10, unreadQuery)
	check(err)
	if len(rows) != 0 {
		t.Fatal("still unread")
	}
	check(h.flag(box, "1234", "flagged", true))
	check(h.flag(box, "1234", "seen", false))
	rows, err = h.list(box, 1, 10, "subject:Salut")
	check(err)
	if len(rows) != 1 || !rows[0].flagged || rows[0].seen {
		t.Fatal("flags")
	}
	reply, err := h.template(box, "1234", true)
	check(err)
	raw, _, err := reply.build()
	check(err)
	result, err := parseTemplate(raw)
	check(err)
	if !strings.Contains(result.text, "Héllo") || result.header.Get("In-Reply-To") != d.header.Get("Message-ID") {
		t.Fatal(result.text)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	m := newModel(h, 10)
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
	press(m, "a")
	if m.picker == nil || m.picker.mode != archiveTo || len(m.picker.folders) != 1 || m.picker.folders[0].Name != "archive" {
		t.Fatal("expected archive picker")
	}
	run(m.key(tea.KeyMsg{Type: tea.KeyEnter}))
	if len(m.entries) != 0 || m.archiveID == "" {
		t.Fatal("archive did not remove the message")
	}
	saved, err := h.loadArchive()
	check(err)
	if saved != m.archiveID {
		t.Fatal("archive destination not persisted")
	}
	for name, want := range map[string]int{box: 0, "archive": 1} {
		rows, err = h.list(name, 1, 10, "")
		check(err)
		if len(rows) != want {
			t.Fatalf("%s: %d", name, len(rows))
		}
	}
}

func press(m *model, keys string) tea.Cmd {
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(keys)})
	return cmd
}
func TestArchivePicker(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	h := himalaya{account: "test", config: "test.toml"}
	m := newModel(h, 10)
	m.busy = false
	m.groups = []*group{{Name: "Inbox"}, {Name: "Archive"}, {Name: "Saved"}}
	m.active = m.groups[0]
	m.rows = []*envelope{{ID: "1"}}
	m.rebuild("")
	press(m, "a")
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.picker != nil || m.archiveID != "" || m.busy {
		t.Fatal("escape should cancel")
	}
	press(m, "Asav")
	if m.picker == nil || m.picker.mode != chooseArchive || len(m.picker.folders) != 1 {
		t.Fatal("filter failed")
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.archiveID != "Saved" || m.current() == nil {
		t.Fatal("A should only set the destination")
	}
	saved, err := h.loadArchive()
	if err != nil || saved != "Saved" {
		t.Fatal(saved, err)
	}
	for _, other := range []himalaya{{account: "other", config: h.config}, {account: h.account, config: "other.toml"}} {
		if id, err := other.loadArchive(); err != nil || id != "" {
			t.Fatal("preference leaked across accounts or configurations")
		}
	}
	press(m, "Aarch")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.archiveID != "Archive" {
		t.Fatal("could not change destination")
	}
	m.active = m.groups[1]
	if press(m, "a") != nil || m.busy {
		t.Fatal("move into current mailbox")
	}
	m.active = m.groups[0]
	m.groups = m.groups[:1]
	press(m, "a")
	if m.busy {
		t.Fatal("stale destination used")
	}
	m.groups = append(m.groups, &group{Name: "Archive"})
	if press(m, "a") == nil || !m.busy {
		t.Fatal("expected immediate move")
	}
}

func TestLayout(t *testing.T) {
	m := newModel(himalaya{}, 10)
	m.busy = false
	m.groups = []*group{{Name: "Inbox"}, {Name: "Archive"}}
	m.active = m.groups[0]
	m.rows = []*envelope{{ID: "x", Subject: "消息"}}
	m.rebuild("")
	m.body = strings.Repeat("Long text 消息\n", 50)
	for _, w := range []int{32, 48, 80, 120} {
		for _, h := range []int{7, 12, 24} {
			m.Update(tea.WindowSizeMsg{Width: w, Height: h})
			for _, picker := range []bool{false, true} {
				if picker {
					m.openPicker(archiveTo)
				}
				lines := strings.Split(m.View(), "\n")
				if len(lines) != h {
					t.Fatal("wrong height", len(lines), h)
				}
				for _, line := range lines {
					if ansi.StringWidth(line) > w {
						t.Fatalf("overflow at width %d: %q", w, line)
					}
				}
				m.picker = nil
			}
		}
	}
}

func TestMovePickerMaildir(t *testing.T) {
	h, root := testMailbox(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, part := range []string{"cur", "new", "tmp"} {
		if err := os.MkdirAll(filepath.Join(root, "Projects", part), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.saveArchive(filepath.Join(root, "archive")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "inbox", "new", "1234"), []byte("From: a@example.org\r\nSubject: Move test\r\n\r\nHello"), 0600); err != nil {
		t.Fatal(err)
	}
	m := newModel(h, 10)
	run := func(cmd tea.Cmd) {
		t.Helper()
		for cmd != nil {
			_, cmd = m.Update(cmd())
		}
		if m.status != "" {
			t.Fatal(m.status)
		}
	}
	run(m.Init())
	run(m.load(1, "", false))
	saved := m.archiveID
	press(m, "Bm")
	if m.picker == nil || len(m.picker.folders) != 2 {
		t.Fatal("expected both other mailboxes")
	}
	for _, g := range m.picker.folders {
		if g == m.active {
			t.Fatal("offered source mailbox")
		}
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.picker != nil || m.current() == nil || m.busy {
		t.Fatal("cancel should leave message selected")
	}
	press(m, "BmPROJ")
	if m.picker == nil || len(m.picker.folders) != 1 || m.picker.folders[0].Name != "Projects" {
		t.Fatal("filter failed")
	}
	run(m.key(tea.KeyMsg{Type: tea.KeyEnter}))
	rows, err := h.list("Projects", 1, 10, "")
	if err != nil || len(rows) != 1 || m.current() != nil {
		t.Fatalf("move failed: %v, %d rows", err, len(rows))
	}
	if id, err := h.loadArchive(); err != nil || id != saved || m.archiveID != saved {
		t.Fatal("move changed the archive preference")
	}
}
