package main

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
)

// The summary cursor can move independently of the displayed article.
func (m *model) openPosition() int {
	return slices.IndexFunc(m.entries, func(e entry) bool { return e.ID == m.openID })
}

// Capture the successor before removing a parent can reorder the thread.
// Remove the archived ID from every cached page, including thread context.
func (m *model) afterArchive(pos int) tea.Cmd {
	nextID := ""
	if pos+1 < len(m.entries) {
		nextID = m.entries[pos+1].ID
	}
	removed := m.openID
	// Keep the split layout while loading, without showing archived mail.
	m.openID, m.title, m.body = "", "", "Loading next message…"
	m.layout, m.raw = article, ""
	m.offset = 0
	m.reflow()
	drop := func(e *envelope) bool { return e.ID == removed }
	// The current page and rows can share their backing array.
	m.rows = slices.DeleteFunc(slices.Clone(m.rows), drop)
	for i, batch := range m.pages {
		m.pages[i] = slices.DeleteFunc(batch, drop)
	}
	delete(m.folded, removed)
	// Removing a parent can detach a reply that was only displayed as
	// context. Follow it to its own page before rebuilding the thread.
	if nextID != "" {
		isNext := func(r *envelope) bool { return r.ID == nextID }
		if !slices.ContainsFunc(m.rows, isNext) {
			for i, batch := range m.pages {
				if slices.ContainsFunc(batch, isNext) {
					m.page, m.rows = i+1, batch
					m.rebuild(nextID)
					if m.current() != nil && m.current().ID == nextID {
						return m.read()
					}
					break
				}
			}
		}
	}
	m.rebuild(nextID)
	if nextID == "" {
		m.pos = min(pos, max(0, len(m.entries)-1))
	}
	// Unread pages are snapshots. Refreshing here would discard messages
	// already marked seen and restart at the first page.
	page := m.page
	if m.query == unreadQuery {
		if nextID != "" && m.current() != nil && m.current().ID == nextID {
			return m.read()
		}
		page++
	}
	// A normal listing shifts the next page's first row onto this page.
	// Avoid wrapping back to earlier messages if we just archived the last.
	known := map[string]bool{}
	for _, r := range m.rows {
		known[r.ID] = true
	}
	for _, e := range m.entries {
		known[e.ID] = true
	}
	box := m.active.mailbox()
	next := summary{page: page, query: m.query, pages: slices.Clone(m.pages)}
	return request(m, "Fetching summary", func() (summary, error) {
		err := next.fetch(m.backend.list, box, m.size, false)
		return next, err
	}, func(s summary) tea.Cmd {
		if len(s.rows) > 0 {
			m.summary = s
			m.rebuild(nextID)
			if nextID != "" && m.current() != nil && m.current().ID == nextID {
				return m.read()
			}
			for i, e := range m.entries {
				if !known[e.ID] && slices.Contains(m.rows, e.envelope) {
					m.pos = i
					return m.read()
				}
			}
		}
		m.hide()
		m.pos = min(pos, max(0, len(m.entries)-1))
		m.status = "Archived · no next message"
		return nil
	})
}
