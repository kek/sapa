package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type shortcut struct{ key, label string }

func (s shortcut) width() int { return ansi.StringWidth(s.key) + 1 + ansi.StringWidth(s.label) }

// shortcuts lists the keys for what is on screen, most important first.
// The bottom row shows the start of the list and ? shows all of it.
func (m *model) shortcuts() []shortcut {
	if m.active == nil {
		return []shortcut{
			{"↵", "open"}, {"SPC", "open unread"}, {"m", "mail"}, {"s", "account"},
			{"g", "refresh"}, {"A", "archive folder"}, {"q", "quit"},
			{"n/p", "next/prev unread"}, {"N/P", "next/prev"}, {"↑/↓", "next/prev"},
			{"l", "unread folders"}, {"L", "all folders"}, {"</>", "first/last"},
		}
	}
	toggle := "unread mail"
	if unreadOnly(m.query) {
		toggle = "all mail"
	}
	threads := "threads"
	if m.threaded {
		threads = "flat list"
	}
	headers, raw := "all headers", "raw source"
	switch m.layout {
	case allHeaders:
		headers = "article"
	case rawSource:
		raw = "article"
	}
	common := []shortcut{
		{"d", "mark read"}, {"u", "mark unread"}, {"!", "flag"}, {"B m", "move to folder"}, {"X", "spam"},
		{".", "mark for next command"}, {":", "mark all"},
		{"A", "archive folder"}, {"/", "search"}, {"f", "mail from sender"}, {"[/]", "newer/older page"},
		{"TAB", "fold thread"}, {"t", threads}, {"L", "all mail"},
		{"</>", "first/last"}, {"s", "account"}, {"g", "refresh"},
		{"v", headers}, {"V", raw}, {"H", "HTML, no web images"},
	}
	if m.body == "" {
		var search []shortcut
		if m.origin != nil {
			search = []shortcut{{"ESC", "end search"}}
		}
		return append(append(search, []shortcut{
			{"SPC", "read"}, {"a", "archive"}, {"l", toggle}, {"r", "reply"},
			{"n/p", "next/prev unread"}, {"m", "mail"}, {"h", "HTML"}, {"q", "folders"},
			{"N/P", "next/prev"}, {"↑/↓", "next/prev"}, {"↵", "read"}, {"R", "reply all"},
		}...), common...)
	}
	return append([]shortcut{
		{"SPC", "more/next unread"}, {"a", "archive"}, {"q", "close"}, {"r", "reply"},
		{"n/p", "next/prev unread"}, {"b", "page up"}, {"h", "HTML"},
		{"N/P", "next/prev"}, {"↑/↓", "move cursor"}, {"↵", "read at cursor"},
		{"R", "reply all"}, {"m", "mail"}, {"l", toggle},
	}, common...)
}

// footer returns the bottom row, or all shortcuts when help is open.
func (m *model) footer() []string {
	keys := m.shortcuts()
	if !m.help {
		return []string{shortRow(m.width, keys)}
	}
	// Leave a row for the list and one for the article.
	room := m.height - 3
	if m.body != "" {
		room = m.height - 5
	}
	lines := grid(m.width, append(keys, shortcut{"?", "less"}))
	if room = max(1, room); len(lines) > room {
		lines = append(lines[:room-1], notice.Render(fit(" Enlarge the window for more · ? closes", m.width, false)))
	}
	return lines
}

// shortRow always has room for the ? that shows the rest.
func shortRow(w int, keys []shortcut) string {
	more := shortcut{"?", "more"}
	room := w - more.width() - 2
	var pairs []string
	for _, s := range keys {
		if room -= s.width() + 2; room < 0 {
			break
		}
		pairs = append(pairs, s.key, s.label)
	}
	return hints(w, append(pairs, more.key, more.label)...)
}

// grid uses as many aligned columns as fit.
func grid(w int, keys []shortcut) []string {
	for cols := len(keys); cols > 0; cols-- {
		keyWidth, labelWidth := make([]int, cols), make([]int, cols)
		for i, s := range keys {
			c := i % cols
			keyWidth[c] = max(keyWidth[c], ansi.StringWidth(s.key))
			labelWidth[c] = max(labelWidth[c], ansi.StringWidth(s.label))
		}
		total := 1 + 2*(cols-1)
		for c := range cols {
			total += keyWidth[c] + 1 + labelWidth[c]
		}
		if total > w && cols > 1 {
			continue
		}
		var lines []string
		for start := 0; start < len(keys); start += cols {
			var b strings.Builder
			for c, s := range keys[start:min(start+cols, len(keys))] {
				if c > 0 {
					b.WriteByte(' ')
				}
				fmt.Fprintf(&b, " %s %s", keyStyle.Render(fit(s.key, keyWidth[c], true)), fit(s.label, labelWidth[c], true))
			}
			lines = append(lines, strings.TrimRight(b.String(), " "))
		}
		return lines
	}
	return nil
}
