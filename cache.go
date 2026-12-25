package main

import (
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// IMAP counts cost a STATUS per mailbox. Keep the slow pass independent
// of foreground commands and ignore results superseded by refresh or edits.
type countRequest struct{ changed map[*group]bool }
type countsReady struct {
	request *countRequest
	groups  []*group
	err     error
}

func (m *model) fetchCounts() tea.Cmd {
	if !slices.ContainsFunc(m.groups, func(g *group) bool { return g.Unread == nil || g.Total == nil }) {
		return nil
	}
	req := &countRequest{changed: map[*group]bool{}}
	m.counts = req
	h := m.backend.on(countLane)
	return func() tea.Msg {
		groups, err := h.listGroups(true)
		return countsReady{req, groups, err}
	}
}

func (m *model) selectGroup(old *group) {
	visible := m.visible()
	m.groupPos = min(m.groupPos, max(0, len(visible)-1))
	for i, g := range visible {
		if old != nil && g.mailbox() == old.mailbox() {
			m.groupPos = i
			break
		}
	}
}

func (m *model) applyCounts(msg countsReady) {
	if msg.request != m.counts || m.counts == nil {
		return
	}
	m.counts = nil
	if msg.err != nil {
		if m.active == nil && !m.busy && m.status == "" {
			m.status = "Counts unavailable · g to retry"
		}
		return
	}
	old := m.group()
	byID := map[string]*group{}
	for _, g := range msg.groups {
		byID[g.mailbox()] = g
	}
	for _, g := range m.groups {
		if fresh := byID[g.mailbox()]; fresh != nil && !msg.request.changed[g] {
			g.Total, g.Unread = fresh.Total, fresh.Unread
		}
	}
	m.selectGroup(old)
}

func (m *model) changed(g *group, updated *envelope) {
	if m.counts != nil {
		m.counts.changed[g] = true
	}
	// When the cached page shares this envelope it already sees flag
	// changes. Moves and edits through another view invalidate the page.
	key := cacheKey{g.mailbox(), ""}
	if updated == nil || !slices.Contains(m.cache[key].rows, updated) {
		delete(m.cache, key)
	}
	delete(m.cache, cacheKey{g.mailbox(), unreadQuery})
	// A search can cover another folder that holds the same message.
	if o := m.origin; o != nil && o.group != g {
		delete(m.cache, cacheKey{o.group.mailbox(), ""})
		delete(m.cache, cacheKey{o.group.mailbox(), unreadQuery})
	}
}

type cacheKey struct{ box, query string }
type cachedPage struct {
	at   time.Time
	rows []*envelope
}
type summaryCache map[cacheKey]cachedPage

const cacheLifetime = 60 * time.Second

func (c summaryCache) lookup(box, query string) ([]*envelope, bool) {
	key := cacheKey{box, query}
	p, ok := c[key]
	if !ok || time.Since(p.at) >= cacheLifetime {
		delete(c, key)
		return nil, false
	}
	return slices.Clone(p.rows), true
}

func (m *model) remember(box, query string, rows []*envelope) {
	if m.cache == nil {
		m.cache = summaryCache{}
	}
	key := cacheKey{box, query}
	delete(m.cache, key)
	if len(m.cache) >= 8 {
		oldest := key
		for k, p := range m.cache {
			if m.cache[oldest].at.IsZero() || p.at.Before(m.cache[oldest].at) {
				oldest = k
			}
		}
		delete(m.cache, oldest)
	}
	m.cache[key] = cachedPage{time.Now(), slices.Clone(rows)}
}
