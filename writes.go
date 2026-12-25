package main

import (
	"fmt"
	"io"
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
	queue   []job
	running bool
	// current is the change being sent, if any.
	current string
	pending sync.WaitGroup
}

// A job's label says what it changes, for the user to check if it is
// cut off on exit.
type job struct {
	label string
	run   func()
}

func (w *writer) add(label string, run func()) {
	w.pending.Add(1)
	w.mu.Lock()
	w.queue = append(w.queue, job{label, run})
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
			w.running, w.current = false, ""
			w.mu.Unlock()
			return
		}
		next := w.queue[0]
		w.queue = w.queue[1:]
		w.current = next.label
		w.mu.Unlock()
		next.run()
		w.pending.Done()
	}
}
func (w *writer) wait() { w.pending.Wait() }

// unsent lists the changes that have not finished, in order.
func (w *writer) unsent() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var labels []string
	if w.running && w.current != "" {
		labels = append(labels, w.current)
	}
	for _, j := range w.queue {
		labels = append(labels, j.label)
	}
	return labels
}

// finish waits up to limit for the changes to reach the server, and reports
// whether they all did.
func (w *writer) finish(limit time.Duration) bool {
	done := make(chan struct{})
	go func() {
		w.wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(limit):
		return false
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
func (m *model) write(label string, work func() error, fail func(error) tea.Cmd) tea.Cmd {
	m.edits++
	result := make(chan error, 1)
	m.writes.add(label, func() { result <- work() })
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

// warn shows a failed change until the user presses Esc, since it arrives
// after the keys that made it. A failure stops a quit waiting for changes.
func (m *model) warn(text string) {
	if m.alert != "" {
		m.alerts++
	}
	m.alert = text
	if m.quitting {
		m.quitting = false
		m.status = ""
		m.alert += " · quit stopped"
	}
}
func (m *model) alertLine() string {
	text := m.alert
	if m.alerts > 0 {
		text += fmt.Sprintf(" (+%d more)", m.alerts)
	}
	return text + " · Esc dismisses"
}

// quitWait is how long quitting waits for changes before asking.
var quitWait = 5 * time.Second

type quitReady struct{ sent bool }

// quit waits for changes still on their way to the server. If they take too
// long, it asks before quitting without them.
func (m *model) quit() tea.Cmd {
	n := len(m.writes.unsent())
	if n == 0 {
		return tea.Quit
	}
	m.quitting = true
	m.status = "Sending " + plural(n, "change") + " before quitting… q quits now"
	return func() tea.Msg { return quitReady{m.writes.finish(quitWait)} }
}
func (m *model) quitWhenReady(msg quitReady) tea.Cmd {
	if !m.quitting {
		return nil
	}
	m.quitting = false
	m.status = ""
	if msg.sent {
		return tea.Quit
	}
	n := len(m.writes.unsent())
	if n == 0 {
		return tea.Quit
	}
	m.ask(plural(n, "change")+" not sent yet. Quit anyway? [y/N] ", "", func(s string) tea.Cmd {
		if s == "y" {
			m.abandoned = true
			return tea.Quit
		}
		return nil
	})
	return nil
}

// reportUnsent tells the user, after the screen is gone, which changes may
// not have reached the server.
func reportUnsent(w io.Writer, labels []string) {
	if len(labels) == 0 {
		return
	}
	fmt.Fprintln(w, "These changes may not have reached the server:")
	for _, label := range labels {
		fmt.Fprintln(w, "  "+label)
	}
}
