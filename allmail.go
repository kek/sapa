package main

import (
	"errors"
	"slices"
	"strings"
)

// allMail reports whether the open folder holds a copy of mail in other
// folders, as on Gmail. Moving a message out of it changes nothing there, so
// the copies in the folders it came from must be moved instead.
func (m *model) allMail() bool { return m.active != nil && m.active.Role == "all" }

// sources lists the folders that a message in all mail should leave.
func (m *model) sources() []*group {
	var found []*group
	for _, g := range m.groups {
		if g.Role == "inbox" || m.origin != nil && g == m.origin.group && g != m.active {
			found = append(found, g)
		}
	}
	return found
}

// moveCopies moves the copies in sources. A message in none of them is moved
// from box, which files it in the target.
func (h himalaya) moveCopies(box string, r *envelope, sources []string, target string) error {
	if r.MessageID == "" || strings.ContainsAny(r.MessageID, `"\`) {
		return errors.New("Cannot find this message in its own folder · open that folder to move it")
	}
	found := false
	for _, source := range sources {
		if source == target {
			continue
		}
		rows, err := h.list(source, 1, 10, `mid:"`+r.MessageID+`"`)
		if err != nil {
			return err
		}
		for _, row := range rows {
			// Some servers match part of the ID.
			if row.MessageID != r.MessageID {
				continue
			}
			if err := h.move(source, row.ID, target); err != nil {
				return err
			}
			found = true
		}
	}
	if found || box == target {
		return nil
	}
	return h.move(box, r.ID, target)
}

// forget removes a row from the loaded pages. They can share backing arrays.
func (m *model) forget(id string) {
	drop := func(e *envelope) bool { return e.ID == id }
	m.rows = slices.DeleteFunc(slices.Clone(m.rows), drop)
	pages := slices.Clone(m.pages)
	for i, page := range pages {
		pages[i] = slices.DeleteFunc(slices.Clone(page), drop)
	}
	m.pages = pages
	delete(m.folded, id)
}
