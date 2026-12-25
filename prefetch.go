package main

import (
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	parallelFetches = 2
	maxBodies       = 64
	// Himalaya downloads attachments too, so leave big messages until opened.
	maxPrefetchSize = 1 << 20
)

// Some backends can reuse an ID, so check the Message-ID as well.
type bodyKey struct{ box, id, messageID string }

// body is a message that is loaded or on its way. msg is set before ready
// closes and stays nil if the fetch failed.
type body struct {
	ready chan struct{}
	msg   *message
}
type bodyFetched struct{}
type markFailed struct {
	group *group
	row   *envelope
	err   error
}

func (b *body) loaded() *message {
	if b == nil {
		return nil
	}
	select {
	case <-b.ready:
		return b.msg
	default:
		return nil
	}
}
func (m *model) bodyKey(r *envelope) bodyKey {
	return bodyKey{m.active.mailbox(), r.ID, r.MessageID}
}
func (m *model) keepBody(key bodyKey, b *body) {
	if m.bodies == nil {
		m.bodies = map[bodyKey]*body{}
	}
	if m.bodies[key] == nil {
		m.bodyOrder = append(m.bodyOrder, key)
	}
	m.bodies[key] = b
	if len(m.bodyOrder) > maxBodies {
		delete(m.bodies, m.bodyOrder[0])
		m.bodyOrder = m.bodyOrder[1:]
	}
}

// nearby lists the messages that the next key is likely to open.
func (m *model) nearby() []*envelope {
	if m.active == nil || len(m.entries) == 0 {
		return nil
	}
	rows := []*envelope{m.current()}
	start := m.pos
	if m.body != "" {
		if open := m.openPosition(); open >= 0 {
			start = open
		}
	}
	if start+1 < len(m.entries) {
		rows = append(rows, m.entries[start+1].envelope)
	}
	unread := 0
	for _, e := range m.entries[start+1:] {
		if !e.seen {
			rows = append(rows, e.envelope)
			if unread++; unread == 2 {
				break
			}
		}
	}
	if start > 0 {
		rows = append(rows, m.entries[start-1].envelope)
	}
	return rows
}

// prefetch leaves messages unread. A failed fetch is not repeated here.
// Opening the message tries again and reports the error.
func (m *model) prefetch() tea.Cmd {
	if m.busy {
		return nil
	}
	var cmds []tea.Cmd
	h := m.backend.on(prefetchLane)
	for _, r := range m.nearby() {
		if m.fetching >= m.maxFetching {
			break
		}
		key := m.bodyKey(r)
		if m.bodies[key] != nil || r.Size > maxPrefetchSize {
			continue
		}
		b := &body{ready: make(chan struct{})}
		m.keepBody(key, b)
		m.fetching++
		cmds = append(cmds, func() tea.Msg {
			if msg, err := h.fetchMessage(key.box, key.id, false); err == nil {
				b.msg = msg
			}
			close(b.ready)
			return bodyFetched{}
		})
	}
	return tea.Batch(cmds...)
}

func (m *model) readAt(pos int) tea.Cmd {
	r := m.entries[pos].envelope
	key := m.bodyKey(r)
	show := func(msg *message) {
		m.pos = pos
		m.opened = msg
		m.layout, m.raw = article, ""
		m.body = msg.article()
		m.title = r.title()
		m.openID = r.ID
		m.offset = 0
		m.reflow()
	}
	b := m.bodies[key]
	if msg := b.loaded(); msg != nil {
		show(msg)
		m.markSeen(r)
		return nil
	}
	prefetched := false
	// Reading does not depend on earlier marks, so do not wait for them.
	return start(m, "Reading", func() (*message, error) {
		if b != nil {
			<-b.ready
			if b.msg != nil {
				prefetched = true
				return b.msg, nil
			}
		}
		return m.backend.fetchMessage(key.box, key.id, true)
	}, func(msg *message) tea.Cmd {
		show(msg)
		if prefetched {
			m.markSeen(r)
			return nil
		}
		m.seen(r, true)
		done := &body{ready: make(chan struct{}), msg: msg}
		close(done.ready)
		m.keepBody(key, done)
		return nil
	})
}

// markSeen updates the screen first. The work starts here rather than in
// the command, so it also runs when the user quits straight away.
func (m *model) markSeen(r *envelope) {
	if r.seen {
		return
	}
	g, h, box, id := m.active, m.backend, m.active.mailbox(), r.ID
	m.seen(r, true)
	result := make(chan error, 1)
	m.marks.Add(1)
	go func() {
		defer m.marks.Done()
		result <- h.flag(box, id, "seen", true)
	}()
	m.background = append(m.background, func() tea.Msg {
		if err := <-result; err != nil {
			return markFailed{g, r, err}
		}
		return nil
	})
}

// finishMarks gives the last marks time to reach the server on exit.
func (m *model) finishMarks() {
	done := make(chan struct{})
	go func() {
		m.marks.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
}

// Update adds background work to whatever the message itself started.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case bodyFetched:
		m.fetching--
	case markFailed:
		m.setSeen(msg.group, msg.row, false)
		if !m.busy {
			m.status = "Cannot mark read: " + msg.err.Error()
		}
	}
	cmd := m.update(msg)
	cmds := append(slices.Clone(m.background), cmd, m.prefetch())
	m.background = nil
	return m, tea.Batch(cmds...)
}
