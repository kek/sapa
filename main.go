package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type model struct {
	backend             himalaya
	size, width, height int
	groups              []*group
	active              *group
	archiveID           string
	picker              *folderPicker
	groupPos            int
	onlyUnread          bool

	summary
	entries             []entry
	pos                 int
	threaded            bool
	folded              map[string]bool
	body, openID, title string
	lines               []string
	offset              int

	help, prefix, busy bool
	helpTop            int
	status             string
	prompt             *prompt
	draft              *draft
	pending            []tea.KeyMsg
}

func newModel(h himalaya, size int) *model {
	return &model{backend: h, size: size, threaded: true, folded: map[string]bool{}, busy: true, status: "Checking mail…"}
}
func (m *model) visible() []*group {
	if !m.onlyUnread {
		return m.groups
	}
	var groups []*group
	for _, g := range m.groups {
		if g.Unread == nil || *g.Unread != 0 {
			groups = append(groups, g)
		}
	}
	return groups
}
func (m *model) group() *group {
	if m.active != nil {
		return m.active
	}
	groups := m.visible()
	if len(groups) == 0 {
		return nil
	}
	return groups[m.groupPos]
}
func (m *model) current() *envelope {
	if len(m.entries) == 0 {
		return nil
	}
	return m.entries[m.pos].envelope
}

// Commands do I/O off the UI loop. Only Update applies results to the model.
type completed func() tea.Cmd
type failure struct{ error }

func request[T any](m *model, label string, work func() (T, error), apply func(T) tea.Cmd) tea.Cmd {
	m.busy = true
	m.status = label + "…"
	return func() tea.Msg {
		value, err := work()
		if err != nil {
			return failure{err}
		}
		return completed(func() tea.Cmd { return apply(value) })
	}
}
func (m *model) change(label string, work func() error, apply func() tea.Cmd) tea.Cmd {
	return request(m, label, func() (struct{}, error) { return struct{}{}, work() }, func(struct{}) tea.Cmd { return apply() })
}
func (m *model) Init() tea.Cmd { return m.checkMail() }
func (m *model) checkMail() tea.Cmd {
	old := m.group()
	return request(m, "Checking mail", m.backend.groups, func(groups []*group) tea.Cmd {
		sort.SliceStable(groups, func(i, j int) bool {
			return strings.EqualFold(groups[i].Name, "inbox") && !strings.EqualFold(groups[j].Name, "inbox")
		})
		m.groups = groups
		var err error
		m.archiveID, err = m.backend.loadArchive()
		if err != nil {
			m.status = "Cannot load archive folder: " + err.Error()
		}
		m.groupPos = 0
		for i, g := range m.visible() {
			if old != nil && g.ID == old.ID {
				m.groupPos = i
				break
			}
		}
		return nil
	})
}
func (m *model) load(page int, query string, refresh bool) tea.Cmd {
	g := m.group()
	if g == nil {
		return nil
	}
	next := summary{page: page, query: query}
	if m.query == unreadQuery && query == unreadQuery {
		next.pages = slices.Clone(m.pages)
	}
	return request(m, "Fetching summary", func() (summary, error) {
		err := next.fetch(m.backend.list, g.mailbox(), m.size, refresh)
		return next, err
	}, func(s summary) tea.Cmd {
		if len(s.rows) == 0 && s.page > 1 && !refresh {
			m.status = "No older articles"
			return nil
		}
		keep := ""
		if r := m.current(); refresh && r != nil {
			keep = r.ID
		}
		m.active = g
		m.summary = s
		clear(m.folded)
		m.hide()
		m.rebuild(keep)
		return nil
	})
}
func (m *model) hide() { m.body = ""; m.lines = nil; m.offset = 0 }
func (m *model) seen(r *envelope, on bool) {
	if r.seen == on {
		return
	}
	r.seen = on
	if count := m.active.Unread; count != nil {
		if on {
			*count = max(0, *count-1)
		} else {
			*count++
		}
	}
}
func (m *model) read() tea.Cmd {
	r := m.current()
	box := m.active.mailbox()
	return request(m, "Reading", func() (string, error) { return m.backend.read(box, r.ID) }, func(body string) tea.Cmd {
		m.seen(r, true)
		m.body = body
		m.title = r.title()
		m.openID = r.ID
		m.offset = 0
		m.reflow()
		return nil
	})
}
func (m *model) mark(k string) tea.Cmd {
	r := m.current()
	box := m.active.mailbox()
	name, on := "seen", k == "d"
	if k == "!" {
		name, on = "flagged", !r.flagged
	}
	return m.change("Updating flags", func() error { return m.backend.flag(box, r.ID, name, on) }, func() tea.Cmd {
		if name == "seen" {
			m.seen(r, on)
		} else {
			r.flagged = on
		}
		if k == "d" {
			m.pos = min(m.pos+1, len(m.entries)-1)
		}
		return nil
	})
}
func (m *model) move(target string) tea.Cmd {
	if target == "" {
		return nil
	}
	box, r := m.active.mailbox(), m.current()
	label := "Moving"
	if target == m.archiveID {
		label = "Archiving"
	}
	return m.change(label, func() error { return m.backend.move(box, r.ID, target) }, func() tea.Cmd {
		pos := m.pos
		m.rows = slices.DeleteFunc(m.rows, func(e *envelope) bool { return e == r })
		m.pages = nil
		m.rebuild("")
		m.pos = min(pos, max(0, len(m.entries)-1))
		m.hide()
		for _, g := range m.groups {
			if g == m.active || g.Name == target || g.mailbox() == target {
				g.Unread = nil
				g.Total = nil
			}
		}
		return m.load(m.page, m.query, true)
	})
}
func (m *model) navigate(delta int, unread bool) tea.Cmd {
	if m.active != nil {
		for i := m.pos + delta; i >= 0 && i < len(m.entries); i += delta {
			if unread && m.entries[i].seen {
				continue
			}
			m.pos = i
			if unread {
				return m.read()
			}
			return nil
		}
		m.status = "No more matching rows on this page"
	} else {
		groups := m.visible()
		for i := m.groupPos + delta; i >= 0 && i < len(groups); i += delta {
			if n := groups[i].Unread; unread && n != nil && *n == 0 {
				continue
			}
			m.groupPos = i
			return nil
		}
		m.status = "No more matching rows"
	}
	return nil
}
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.reflow()
	case tea.KeyMsg:
		// A terminal read can contain several rapid keystrokes, e.g. B m.
		if msg.Type == tea.KeyRunes && !msg.Paste && !msg.Alt && len(msg.Runes) > 1 {
			for _, r := range msg.Runes {
				m.pending = append(m.pending, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
			}
		} else {
			m.pending = append(m.pending, msg)
		}
	case completed:
		m.busy = false
		m.status = ""
		if cmd := msg(); cmd != nil {
			return m, cmd
		}
	case failure:
		m.busy = false
		m.status = msg.Error()
		if m.draft != nil {
			m.status += " · m resumes draft"
		}
		m.pending = nil
	}
	for !m.busy && len(m.pending) > 0 {
		key := m.pending[0]
		m.pending = m.pending[1:]
		m.status = ""
		if cmd := m.key(key); cmd != nil {
			return m, cmd
		}
	}
	return m, nil
}
func (m *model) key(key tea.KeyMsg) tea.Cmd {
	k := key.String()
	if m.picker != nil {
		return m.pickFolder(key)
	}
	if m.prompt != nil {
		return m.input(key)
	}
	if m.prefix {
		m.prefix = false
		if k == "m" {
			m.ask("Move to mailbox: ", "", m.move)
		}
		return nil
	}
	if m.help {
		switch k {
		case "q", "?", "esc", "ctrl+g":
			m.help = false
		case "n", " ", "down":
			m.helpTop = min(m.maxHelp(), m.helpTop+1)
		case "p", "up":
			m.helpTop = max(0, m.helpTop-1)
		}
		return nil
	}
	switch k {
	case "?":
		m.help = true
		m.helpTop = 0
	case "q", "ctrl+c":
		if m.active != nil {
			m.active = nil
			m.summary = summary{}
			m.entries = nil
			m.hide()
			m.groupPos = min(m.groupPos, max(0, len(m.visible())-1))
		} else if m.draft == nil {
			return tea.Quit
		} else {
			m.ask("Discard unsent draft and quit? [y/N] ", "", func(s string) tea.Cmd {
				if s == "y" {
					return tea.Quit
				}
				return nil
			})
		}
	case "A":
		m.openPicker(false)
	case "m":
		return m.compose(k)
	case "n", "N", "down", "ctrl+n":
		return m.navigate(1, k == "n")
	case "p", "P", "up", "ctrl+p":
		return m.navigate(-1, k == "p")
	case "<", "home", ">", "end":
		last := k == ">" || k == "end"
		if m.active != nil {
			m.pos = 0
			if last {
				m.pos = max(0, len(m.entries)-1)
			}
		} else {
			m.groupPos = 0
			if last {
				m.groupPos = max(0, len(m.visible())-1)
			}
		}
	default:
		if m.active != nil {
			return m.summaryKey(k)
		}
		switch k {
		case "g":
			return m.checkMail()
		case "l", "L":
			m.onlyUnread = k == "l"
			m.groupPos = 0
		case "enter", "ctrl+j":
			return m.load(1, "", false)
		case " ":
			return m.load(1, unreadQuery, false)
		}
	}
	return nil
}
func (m *model) summaryKey(k string) tea.Cmd {
	switch k {
	case "g":
		return m.load(m.page, m.query, true)
	case "/":
		m.ask("Search: ", m.query, func(q string) tea.Cmd { return m.load(1, q, true) })
	case "]":
		return m.load(m.page+1, m.query, false)
	case "[":
		if m.page > 1 {
			return m.load(m.page-1, m.query, false)
		}
	}
	r := m.current()
	if r == nil {
		return nil
	}
	step := max(1, m.bodyHeight()-1)
	switch k {
	case "enter", "ctrl+j":
		return m.read()
	case " ", "pgdown":
		if m.body == "" || r.ID != m.openID {
			return m.read()
		}
		if m.offset >= m.bottom() {
			return m.navigate(1, true)
		}
		m.offset = min(m.bottom(), m.offset+step)
	case "b", "backspace", "ctrl+h", "pgup":
		m.offset = max(0, m.offset-step)
	case "h":
		m.hide()
	case "d", "u", "!":
		return m.mark(k)
	case "t", "tab":
		if k == "t" {
			m.threaded = !m.threaded
			clear(m.folded)
		} else if m.entries[m.pos].branch {
			m.folded[r.ID] = !m.folded[r.ID]
		}
		m.rebuild(r.ID)
	case "a":
		return m.archive()
	case "B":
		m.prefix = true
		m.status = "B-   m move to mailbox"
	case "r", "R":
		return m.compose(k)
	}
	return nil
}

func main() {
	var h himalaya
	var size int
	flag.StringVar(&h.account, "a", "", "Himalaya account")
	flag.StringVar(&h.account, "account", "", "Himalaya account")
	flag.StringVar(&h.config, "c", "", "Himalaya config file")
	flag.StringVar(&h.config, "config", "", "Himalaya config file")
	flag.IntVar(&size, "s", 100, "Maximum messages per page")
	flag.IntVar(&size, "page-size", 100, "Maximum messages per page")
	flag.Parse()
	if size < 1 || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if _, err := tea.NewProgram(newModel(h, size), tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
