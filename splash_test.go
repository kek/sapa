package main

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func splashModel() *model {
	m := newModel(himalaya{}, 10)
	m.splash, m.splashHold = true, true
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return m
}
func TestSplashLayout(t *testing.T) {
	m := splashModel()
	for _, w := range []int{32, 80, 120} {
		for _, h := range []int{7, 22, 23, 24, 50} {
			m.Update(tea.WindowSizeMsg{Width: w, Height: h})
			view := ansi.Strip(m.View())
			lines := strings.Split(view, "\n")
			if len(lines) != h || !strings.Contains(view, "Sa Pa backpacker") || !strings.Contains(view, "rice hat") || !strings.Contains(view, "You got mail") {
				t.Fatalf("bad splash at %d × %d:\n%s", w, h, view)
			}
			need := 23
			if w == 32 {
				need = 24 // The title wraps.
			}
			if strings.Contains(view, backpacker[4]) != (h >= need) {
				t.Fatalf("wrong backpacker visibility at height %d", h)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > w {
					t.Fatalf("overflow at width %d: %q", w, line)
				}
			}
		}
	}
}
func TestSplashDismissal(t *testing.T) {
	loaded := completed(func() tea.Cmd { return nil })
	for _, order := range [][]tea.Msg{{loaded, splashElapsed{}}, {splashElapsed{}, loaded}} {
		m := splashModel()
		m.Update(order[0])
		if !m.splash {
			t.Fatal("splash ended early")
		}
		m.Update(order[1])
		if m.splash {
			t.Fatal("splash stayed after loading")
		}
	}
	m := splashModel()
	m.Update(failure{errors.New("offline")})
	if m.splash || !strings.Contains(m.View(), "offline") {
		t.Fatal("splash hid the error")
	}
	m = splashModel()
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	if m.splash {
		t.Fatal("key did not skip splash")
	}
	m.Update(loaded)
	if !m.help {
		t.Fatal("splash swallowed the key")
	}
}
func TestLegacyArchive(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	h := himalaya{account: "test"}
	old, err := h.archivePath("tuimail")
	if err != nil {
		t.Fatal(err)
	}
	if err = writeArchive(old, "old"); err != nil {
		t.Fatal(err)
	}
	if id, err := h.loadArchive(); err != nil || id != "old" {
		t.Fatal(id, err)
	}
	if err = h.saveArchive("new"); err != nil {
		t.Fatal(err)
	}
	if id, err := h.loadArchive(); err != nil || id != "new" {
		t.Fatal(id, err)
	}
}
