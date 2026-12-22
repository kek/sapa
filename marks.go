package main

import (
	"fmt"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
)

// Rows marked with . or : are what the next d, u, !, a or B m acts on,
// instead of the selected message. Marks are kept by ID and belong to the
// open folder.

func (m *model) toggleMark() {
	r := m.current()
	if r == nil {
		return
	}
	if m.marked[r.ID] {
		delete(m.marked, r.ID)
	} else {
		m.marked[r.ID] = true
	}
	m.pos = min(m.pos+1, len(m.entries)-1)
}

// markAll marks every row in the summary, or clears the marks if every row
// already has one.
func (m *model) markAll() {
	all := len(m.entries) > 0
	for _, e := range m.entries {
		all = all && m.marked[e.ID]
	}
	clear(m.marked)
	if !all {
		for _, e := range m.entries {
			m.marked[e.ID] = true
		}
	}
}

// markedRows returns the marked messages in summary order, including those
// on other loaded pages.
func (m *model) markedRows() []*envelope {
	if len(m.marked) == 0 {
		return nil
	}
	found := map[string]bool{}
	var rows []*envelope
	add := func(r *envelope) {
		if m.marked[r.ID] && !found[r.ID] {
			found[r.ID] = true
			rows = append(rows, r)
		}
	}
	for _, e := range m.entries {
		add(e.envelope)
	}
	for _, r := range m.rows {
		add(r)
	}
	for _, page := range m.pages {
		for _, r := range page {
			add(r)
		}
	}
	return rows
}
func (m *model) unmark(rows []*envelope) {
	for _, r := range rows {
		delete(m.marked, r.ID)
	}
}
func idsOf(rows []*envelope) []string {
	var list []string
	for _, r := range rows {
		list = append(list, r.ID)
	}
	return list
}
func plural(n int, label string) string {
	if n == 1 {
		return "1 " + label
	}
	return fmt.Sprintf("%d %ss", n, label)
}

// movedOut forgets counts and cached pages of the folders a move touched.
func (m *model) movedOut(target string, sources []*group) {
	for _, g := range m.groups {
		if g == m.active || g.Name == target || g.mailbox() == target || slices.Contains(sources, g) {
			m.changed(g, nil)
			g.Unread = nil
			g.Total = nil
		}
	}
}

// moveMarked moves the marked messages and stays in the summary.
func (m *model) moveMarked(rows []*envelope, target string, archive bool) tea.Cmd {
	label := "Moving "
	if archive {
		label = "Archiving "
	}
	box, list := m.active.mailbox(), idsOf(rows)
	work := func() error { return m.backend.moveMany(box, list, target) }
	var sources []*group
	if m.allMail() {
		sources = m.sources()
		var boxes []string
		for _, g := range sources {
			boxes = append(boxes, g.mailbox())
		}
		work = func() error {
			for _, r := range rows {
				if err := m.backend.moveCopies(box, r, boxes, target); err != nil {
					return err
				}
			}
			return nil
		}
	}
	return m.change(label+plural(len(rows), "message"), work, func() tea.Cmd {
		m.movedOut(target, sources)
		m.unmark(rows)
		moved := func(e *envelope) bool { return slices.Contains(list, e.ID) }
		keep, pos := "", m.pos
		if r := m.current(); r != nil && !moved(r) {
			keep = r.ID
		}
		m.hide()
		if m.allMail() {
			// The messages are still in this folder, so a fresh list
			// would bring them back.
			for _, id := range list {
				m.forget(id)
			}
		} else {
			m.rows = slices.DeleteFunc(slices.Clone(m.rows), moved)
			m.pages = nil
		}
		m.rebuild(keep)
		if keep == "" {
			m.pos = min(pos, max(0, len(m.entries)-1))
		}
		if m.allMail() {
			return nil
		}
		return m.load(m.page, m.query, true)
	})
}
