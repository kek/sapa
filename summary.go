package main

const unreadQuery = "not flag seen"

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
		if err != nil {
			return err
		}
		s.rows = rows
		for len(s.pages) < s.page {
			s.pages = append(s.pages, nil)
		}
		s.pages[s.page-1] = rows
		return nil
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
		m.entries = m.threadedPage(m.folded)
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
