package main

import "slices"

const unreadQuery = "not flag seen"

type entry struct {
	*envelope
	depth  int
	branch bool
}

// Conversations appear in order of latest activity, with parents above replies.
func threads(rows []*envelope, folded map[string]bool) []entry {
	byID := map[string]*envelope{}
	for _, r := range rows {
		if r.MessageID != "" {
			byID[r.MessageID] = r
		}
	}
	parent := map[*envelope]*envelope{}
	children := map[*envelope][]*envelope{}
	for _, r := range rows {
		for _, id := range slices.Backward(r.InReplyTo) {
			if p := byID[id]; p != nil {
				parent[r] = p
				children[p] = append(children[p], r)
				break
			}
		}
	}
	var entries []entry
	visited := map[*envelope]bool{}
	var walk func(*envelope, int, bool)
	walk = func(r *envelope, depth int, hidden bool) {
		if visited[r] {
			return
		}
		visited[r] = true
		if !hidden {
			entries = append(entries, entry{r, depth, len(children[r]) > 0})
		}
		for _, child := range slices.Backward(children[r]) {
			walk(child, depth+1, hidden || folded[r.ID])
		}
	}
	for _, r := range rows {
		if visited[r] {
			continue
		}
		path := map[*envelope]bool{}
		for parent[r] != nil && !path[r] {
			path[r] = true
			r = parent[r]
		}
		walk(r, 0, false)
	}
	return entries
}

type summary struct {
	page  int
	query string
	rows  []*envelope
	pages [][]*envelope
}
type fetchPage func(box string, page, size int, query string) ([]*envelope, error)

func (s *summary) fetch(list fetchPage, box string, size int, refresh bool) error {
	if s.query != unreadQuery {
		rows, err := list(box, s.page, size, s.query)
		if err == nil && refresh && len(rows) == 0 && s.page > 1 {
			s.page--
			rows, err = list(box, s.page, size, s.query)
		}
		s.rows = rows
		return err
	}
	// Seen articles leave the search results. Count only those still matching
	// when finding the boundary between the cached and next unread pages.
	if refresh {
		s.page = 1
		s.pages = nil
	}
	if s.page <= len(s.pages) {
		s.rows = s.pages[s.page-1]
		return nil
	}
	earlier := map[string]bool{}
	for _, batch := range s.pages {
		for _, r := range batch {
			if !r.seen {
				earlier[r.ID] = true
			}
		}
	}
	start := len(earlier)/size + 1
	rows, err := list(box, start, size, s.query)
	if err != nil {
		return err
	}
	if len(earlier)%size != 0 && len(rows) == size {
		more, err := list(box, start+1, size, s.query)
		if err != nil {
			return err
		}
		rows = append(rows, more...)
	}
	for _, r := range rows {
		if !earlier[r.ID] {
			s.rows = append(s.rows, r)
			if len(s.rows) == size {
				break
			}
		}
	}
	s.pages = append(s.pages, s.rows)
	return nil
}
func (m *model) rebuild(keep string) {
	m.entries = nil
	if m.threaded {
		m.entries = threads(m.rows, m.folded)
	} else {
		for _, r := range m.rows {
			m.entries = append(m.entries, entry{envelope: r})
		}
	}
	m.pos = 0
	for i, e := range m.entries {
		if e.ID == keep {
			m.pos = i
			break
		}
	}
}
