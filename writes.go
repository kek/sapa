package main

import (
	"slices"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Changes to the server, such as flags and moves, show on screen at once and
// reach the server in the background, without holding up the keyboard.
// writer sends them one at a time in the order they were made, so a flag
// cannot land after a move took its message away. Commands that read the
// server wait for every change queued before them.
type writer struct {
	mu      sync.Mutex
	queue   []func()
	running bool
	pending sync.WaitGroup
}

func (w *writer) add(job func()) {
	w.pending.Add(1)
	w.mu.Lock()
	w.queue = append(w.queue, job)
	start := !w.running
	w.running = true
	w.mu.Unlock()
	if start {
		go w.run()
	}
}
func (w *writer) run() {
	for {
		w.mu.Lock()
		if len(w.queue) == 0 {
			w.running = false
			w.mu.Unlock()
			return
		}
		job := w.queue[0]
		w.queue = w.queue[1:]
		w.mu.Unlock()
		job()
		w.pending.Done()
	}
}
func (w *writer) wait() { w.pending.Wait() }

// finish gives the last changes time to reach the server on exit.
func (w *writer) finish(limit time.Duration) {
	done := make(chan struct{})
	go func() {
		w.wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(limit):
	}
}

// written reports a change that reached the server, or failed to.
type written struct {
	err  error
	fail func(error) tea.Cmd
}

// write queues work, which starts now rather than in the returned command so
// that it also runs when the user quits straight away. fail runs in Update if
// the work fails, to put the screen right.
func (m *model) write(work func() error, fail func(error) tea.Cmd) tea.Cmd {
	m.edits++
	result := make(chan error, 1)
	m.writes.add(func() { result <- work() })
	return func() tea.Msg { return written{<-result, fail} }
}

type goneKey struct{ box, id string }

// present leaves out messages moved out of box since the rows were listed.
// Mail moved out of a folder of all mail stays there, so it reappears only
// when the user reloads with g.
func (m *model) present(box string, rows []*envelope) []*envelope {
	return slices.DeleteFunc(slices.Clone(rows), func(r *envelope) bool { return m.gone[goneKey{box, r.ID}] })
}

// quietly is a result applied without the busy state of a request, so the
// keyboard stays free while it runs.
type quietly func() tea.Cmd

// refreshQuietly fetches the current page again, to fill the space that
// moved mail left or to update a list shown from memory. It gives up if the
// view changed meanwhile. After a move, unread pages are left alone, since
// they keep mail read since they were fetched, and so is a folder of all
// mail, which still holds what was moved. A list just reopened is fresh
// enough as a first page, wherever it came from.
func (m *model) refreshQuietly(reopened bool) tea.Cmd {
	g, query, page, edits := m.active, m.query, m.page, m.edits
	if g == nil || !reopened && (unreadOnly(query) || m.allMail()) || unreadOnly(query) && page > 1 {
		return nil
	}
	box, list, size := g.mailbox(), m.backend.list, m.size
	return func() tea.Msg {
		m.writes.wait()
		rows, err := list(box, page, size, query)
		return quietly(func() tea.Cmd {
			if m.active != g || m.query != query || m.page != page || m.edits != edits {
				return nil
			}
			if err != nil {
				if reopened && m.status == "" && !m.busy {
					m.status = "Showing the list from memory · cannot update it: " + err.Error()
				}
				return nil
			}
			rows = m.present(box, rows)
			keep, pos := "", m.pos
			if r := m.current(); r != nil {
				keep = r.ID
			}
			m.rows = rows
			m.pages = slices.Clone(m.pages)
			for len(m.pages) < page {
				m.pages = append(m.pages, nil)
			}
			m.pages[page-1] = rows
			if page == 1 {
				m.remember(box, query, rows)
			}
			m.rebuild(keep)
			if keep == "" || m.current() == nil || m.current().ID != keep {
				m.pos = min(pos, max(0, len(m.entries)-1))
			}
			return nil
		})
	}
}
