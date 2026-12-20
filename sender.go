package main

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// findSender lists mail from the sender of the displayed message, or of the
// selected one if the pane is closed. It searches the folder that holds all
// mail if the server has one, and the current folder otherwise.
func (m *model) findSender() tea.Cmd {
	row := m.current()
	from, keep := row.From, row.ID
	if m.body != "" {
		from, keep = m.opened.Headers.From, m.openID
	}
	if len(from) == 0 || from[0].Email == "" || strings.ContainsAny(from[0].Email, `"\`) {
		m.status = "Cannot search for this sender"
		return nil
	}
	target := m.active
	for _, g := range m.groups {
		if g.Role == "all" && g.mailbox() != target.mailbox() {
			// The same message has another ID there.
			target, keep = g, ""
			break
		}
	}
	next := summary{page: 1, query: `from:"` + from[0].Email + `"`}
	return request(m, "Finding mail from "+from[0].Email, func() (summary, error) {
		err := next.fetch(m.backend.list, target.mailbox(), m.size, true)
		return next, err
	}, func(s summary) tea.Cmd {
		m.showSummary(target, s, keep)
		return nil
	})
}
