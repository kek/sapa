package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestHelpExpands(t *testing.T) {
	for _, tc := range []struct {
		name            string
		reading, inside bool
		has, not        string
	}{
		{"groups", false, false, "unread folders", "reply all"},
		{"summary", false, true, "reply all", "page up"},
		{"reading", true, true, "page up", "unread folders"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newModel(himalaya{}, 10)
			m.busy, m.status = false, ""
			m.groups = []*group{{Name: "Inbox"}}
			if tc.inside {
				m.active = m.groups[0]
				m.rows = []*envelope{{ID: "x", Subject: "Hello"}}
				m.rebuild("")
			}
			if tc.reading {
				m.openID, m.title, m.body = "x", "Hello", strings.Repeat("Text\n", 50)
			}
			for _, w := range []int{32, 48, 80, 120} {
				for _, h := range []int{7, 12, 24, 40} {
					m.Update(tea.WindowSizeMsg{Width: w, Height: h})
					m.offset = m.bottom()
					closed := m.View()
					if !strings.HasSuffix(strings.TrimRight(ansi.Strip(closed), " "), "? more") {
						t.Fatalf("no ? at width %d:\n%s", w, closed)
					}
					press(m, "?")
					view := ansi.Strip(m.View())
					lines := strings.Split(view, "\n")
					if len(lines) != h {
						t.Fatalf("%d lines at %d × %d", len(lines), w, h)
					}
					for _, line := range lines {
						if ansi.StringWidth(line) > w {
							t.Fatalf("overflow at width %d: %q", w, line)
						}
					}
					if !strings.Contains(view, "Inbox") || tc.inside && !strings.Contains(view, "Hello") || tc.reading && !strings.Contains(view, "Text") {
						t.Fatalf("help hid the content at %d × %d:\n%s", w, h, view)
					}
					partial := strings.Contains(view, "Enlarge the window")
					if partial && w >= 80 && h >= 24 {
						t.Fatalf("shortcuts do not fit at %d × %d:\n%s", w, h, view)
					}
					if !partial {
						for _, s := range m.shortcuts() {
							if !strings.Contains(view, s.key+" ") || !strings.Contains(view, s.label) {
								t.Errorf("missing %q at %d × %d:\n%s", s.label, w, h, view)
							}
						}
						if !strings.Contains(view, tc.has) || strings.Contains(view, tc.not) {
							t.Fatalf("wrong context:\n%s", view)
						}
					}
					m.offset = m.bottom()
					press(m, "?")
					if m.help || m.offset > m.bottom() {
						t.Fatal("? did not restore the layout")
					}
				}
			}
		})
	}
}
func TestKeysWorkWithHelpOpen(t *testing.T) {
	m := newModel(himalaya{}, 10)
	m.busy = false
	m.active = &group{Name: "inbox"}
	m.rows = []*envelope{{ID: "a"}, {ID: "b"}}
	m.rebuild("")
	m.openID, m.body = "a", "text"
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	press(m, "?")
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if !m.help || m.current().ID != "b" {
		t.Fatal("help blocked navigation")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.help || m.body == "" {
		t.Fatal("Esc should close only the help")
	}
	press(m, "?q")
	if !m.help || m.body != "" || m.active == nil {
		t.Fatal("q should close the pane and leave the help open")
	}
}
