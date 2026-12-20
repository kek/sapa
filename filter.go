package main

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// origin is the list to return to from search results.
type origin struct {
	group *group
	query string
	page  int
	keep  string
}

// The unread view is a list of its own, not a search.
func (s summary) searching() bool { return s.query != "" && s.query != unreadQuery }

// noteOrigin runs before next replaces the current list. Refining a search
// keeps the first origin.
func (m *model) noteOrigin(next summary) {
	if !next.searching() {
		m.origin = nil
	} else if m.active != nil && !m.searching() {
		m.origin = &origin{group: m.active, query: m.query, page: m.page}
		if r := m.current(); r != nil {
			m.origin.keep = r.ID
		}
	}
}

func (m *model) leaveSearch() tea.Cmd {
	o := *m.origin
	box := o.group.mailbox()
	next := summary{page: o.page, query: o.query}
	if o.page == 1 {
		if rows, ok := m.cache.lookup(box, o.query); ok {
			next.rows, next.pages = rows, [][]*envelope{rows}
			m.showSummary(o.group, next, o.keep)
			return nil
		}
	}
	return request(m, "Fetching summary", func() (summary, error) {
		err := next.fetch(m.backend.list, box, m.size, true)
		return next, err
	}, func(s summary) tea.Cmd {
		if s.page == 1 {
			m.remember(box, s.query, s.rows)
		}
		m.showSummary(o.group, s, o.keep)
		return nil
	})
}

// splitUnread separates the unread filter, which l toggles, from a search.
func splitUnread(query string) (search string, unread bool) {
	if query == unreadQuery {
		return "", true
	}
	inner, ok := strings.CutPrefix(query, "(")
	inner, end := strings.CutSuffix(inner, ") "+unreadQuery)
	if !ok || !end {
		return query, false
	}
	// "(a) or (b) is:unread" only looks like a search in parentheses.
	depth, quoted := 0, false
	for _, r := range inner {
		switch {
		case r == '"':
			quoted = !quoted
		case quoted:
		case r == '(':
			depth++
		case r == ')':
			if depth--; depth < 0 {
				return query, false
			}
		}
	}
	return inner, true
}
func joinUnread(search string, unread bool) string {
	switch {
	case !unread:
		return search
	case search == "":
		return unreadQuery
	}
	return "(" + search + ") " + unreadQuery
}
func unreadOnly(query string) bool {
	_, unread := splitUnread(query)
	return unread
}
