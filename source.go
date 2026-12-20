package main

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// layout is how the reading pane shows the open message.
type layout int

const (
	article layout = iota
	allHeaders
	rawSource
)

// Wrapping a message with large attachments would freeze the screen.
const maxRawView = 1 << 20

func (l layout) String() string { return [...]string{"Article", "Headers", "Raw"}[l] }

func (h himalaya) fetchRaw(box, id string) (string, error) {
	data, err := h.run(true, nil, "message", "read", "--raw", "--mailbox="+box, "--", id)
	return string(data), err
}

// headerBlock returns everything before the first blank line, as sent.
func headerBlock(raw string) string {
	var out strings.Builder
	for line := range strings.Lines(raw) {
		if strings.TrimRight(line, "\r\n") == "" {
			break
		}
		out.WriteString(line)
	}
	return out.String()
}

// toggleLayout acts on the displayed message. With the pane closed, it
// opens the selected message first.
func (m *model) toggleLayout(l layout) tea.Cmd {
	if m.body == "" {
		read := m.read()
		if read == nil {
			return m.showLayout(l)
		}
		return func() tea.Msg {
			msg := read()
			if done, ok := msg.(completed); ok {
				return completed(func() tea.Cmd {
					done()
					return m.showLayout(l)
				})
			}
			return msg
		}
	}
	if m.layout == l {
		l = article
	}
	return m.showLayout(l)
}
func (m *model) showLayout(l layout) tea.Cmd {
	if l != article && m.raw == "" {
		box, id := m.active.mailbox(), m.openID
		return request(m, "Fetching source", func() (string, error) {
			return m.backend.fetchRaw(box, id)
		}, func(raw string) tea.Cmd {
			if raw == "" {
				m.status = "The message is empty"
				return nil
			}
			m.raw = raw
			return m.showLayout(l)
		})
	}
	m.layout = l
	switch l {
	case article:
		m.body = m.opened.article()
	case allHeaders:
		headers := strings.TrimRight(headerBlock(m.raw), "\r\n")
		if headers == "" {
			headers = "(no headers)"
		}
		m.body = headers + "\n" + m.opened.content()
	case rawSource:
		m.body = m.raw
		if len(m.raw) > maxRawView {
			m.body = m.raw[:maxRawView]
			m.status = "Showing the first 1 MB of the source"
		}
	}
	m.offset = 0
	m.reflow()
	return nil
}
