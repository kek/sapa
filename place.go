package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
)

// place is where the user was, saved on exit to continue from next time.
type place struct {
	Account       string
	Folder        string
	UnreadFolders bool
	Flat          bool
	// List is nil in the folder list.
	List *listPlace
}
type listPlace struct {
	Query string
	Page  int
	// Keep starts with the selected message. The others stand in if it has
	// left the list, as read mail does in the unread view.
	Keep []string
	// Open is the displayed message, if any.
	Open   string
	Offset int
	// Origin is where Esc leads from a search.
	Origin *originPlace
}
type originPlace struct {
	Folder, Query string
	Page          int
	Keep          string
}

const maxKeep = 50

// here describes the current screen. It is nil before any folders load.
func (m *model) here() *place {
	g := m.group()
	if g == nil {
		return nil
	}
	p := &place{Account: m.backend.account, Folder: g.mailbox(), UnreadFolders: m.onlyUnread, Flat: !m.threaded}
	if m.active == nil {
		return p
	}
	l := &listPlace{Query: m.query, Page: m.page, Open: m.openID, Offset: m.offset}
	if len(m.entries) > 0 {
		for _, e := range m.entries[m.pos:min(len(m.entries), m.pos+maxKeep)] {
			l.Keep = append(l.Keep, e.ID)
		}
		if m.pos > 0 {
			l.Keep = append(l.Keep, m.entries[m.pos-1].ID)
		}
	}
	if o := m.origin; o != nil {
		l.Origin = &originPlace{o.group.mailbox(), o.query, o.page, o.keep}
	}
	p.List = l
	return p
}

// noteLeaving remembers the place before a run of q presses, which closes the
// message and the folder on the way out.
func (m *model) noteLeaving(k string) {
	if k != "q" && k != "ctrl+c" {
		m.leaving = nil
	} else if m.leaving == nil {
		m.leaving = m.here()
	}
}

func (m *model) folder(box string) *group {
	for _, g := range m.groups {
		if g.mailbox() == box {
			return g
		}
	}
	return nil
}

// resumePlace runs once the folders are known. If the folder is gone, the
// folder list stays open.
func (m *model) resumePlace(p *place) tea.Cmd {
	m.threaded = !p.Flat
	m.onlyUnread = p.UnreadFolders
	g := m.folder(p.Folder)
	if g == nil {
		return nil
	}
	m.selectGroup(g)
	l := p.List
	if l == nil {
		return nil
	}
	next := summary{page: max(1, l.Page), query: l.Query}
	return request(m, "Opening "+g.Name, func() (summary, error) {
		err := next.fetch(m.backend.list, g.mailbox(), m.size, true)
		return next, err
	}, func(s summary) tea.Cmd {
		if s.page == 1 && !s.searching() {
			m.remember(g.mailbox(), s.query, s.rows)
		}
		m.showSummary(g, s, "")
		for _, id := range l.Keep {
			if i := m.position(id); i >= 0 {
				m.pos = i
				break
			}
		}
		if o := l.Origin; o != nil && s.searching() {
			if from := m.folder(o.Folder); from != nil {
				m.origin = &origin{group: from, query: o.Query, page: max(1, o.Page), keep: o.Keep}
			}
		}
		// Opening marks mail read, so leave it if the user marked it unread.
		open := m.position(l.Open)
		if open < 0 || !m.entries[open].seen {
			return nil
		}
		cursor := m.pos
		return andThen(m.readAt(open), func() tea.Cmd {
			m.pos = cursor
			m.offset = max(0, min(l.Offset, m.bottom()))
			return nil
		})
	})
}
func (m *model) position(id string) int {
	return slices.IndexFunc(m.entries, func(e entry) bool { return e.ID == id })
}

// andThen runs next once cmd has succeeded. A nil cmd is already done.
func andThen(cmd tea.Cmd, next func() tea.Cmd) tea.Cmd {
	if cmd == nil {
		return next()
	}
	return func() tea.Msg {
		msg := cmd()
		if done, ok := msg.(completed); ok {
			return completed(func() tea.Cmd {
				done()
				return next()
			})
		}
		return msg
	}
}

// placePath depends on the configuration but not on the account, so that sapa
// reopens the account last used.
func placePath(config string) (string, error) {
	root := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(root) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(home, ".local", "state")
	}
	key := sha256.Sum256([]byte(absConfig(config)))
	return filepath.Join(root, "sapa", fmt.Sprintf("place-%x.json", key[:16])), nil
}
func savePlace(config string, p *place) error {
	path, err := placePath(config)
	if err != nil {
		return err
	}
	return writeJSON(path, p)
}

// loadPlace returns nil if there is nothing usable, which is not worth an
// error at startup.
func loadPlace(config string) (*place, error) {
	path, err := placePath(config)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p *place
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	return p, nil
}

// resume continues from p unless the user asked for another account.
func (m *model) resume(p *place) {
	if p == nil || m.backend.account != "" && m.backend.account != p.Account {
		return
	}
	m.backend.account = p.Account
	m.resuming = p
}

// exitPlace is what to save when the program ends.
func (m *model) exitPlace() *place {
	if m.resuming != nil {
		return nil // never got as far as the saved place, so keep it
	}
	if m.leaving != nil {
		return m.leaving
	}
	return m.here()
}
