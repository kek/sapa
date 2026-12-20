package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func splashModel() *model {
	m := newModel(himalaya{}, 10)
	m.splash = true
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return m
}
func TestSplashLayout(t *testing.T) {
	m := splashModel()
	for _, w := range []int{32, 80, 120} {
		for _, h := range []int{7, 20, 21, 22, 50} {
			m.Update(tea.WindowSizeMsg{Width: w, Height: h})
			view := ansi.Strip(m.View())
			lines := strings.Split(view, "\n")
			if len(lines) != h || !strings.Contains(view, "Sa Pa backpacker") || !strings.Contains(view, "rice hat") || !strings.Contains(view, "You got mail") {
				t.Fatalf("bad splash at %d × %d:\n%s", w, h, view)
			}
			need := 21
			if w == 32 {
				need = 22 // The title wraps.
			}
			if strings.Contains(view, mascotLines()[4]) != (h >= need) {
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
	m := splashModel()
	m.Update(loaded)
	if m.splash {
		t.Fatal("splash stayed after loading")
	}
	m = splashModel()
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

func TestMascotLines(t *testing.T) {
	for _, row := range mascot {
		if len(row) != 32 {
			t.Fatalf("row is %d wide: %s", len(row), row)
		}
		for _, c := range []byte(row) {
			if c != '.' && palette[c] == "" {
				t.Fatalf("no color for %c", c)
			}
		}
	}
	old := lipgloss.ColorProfile()
	defer lipgloss.SetColorProfile(old)
	for _, profile := range []termenv.Profile{termenv.Ascii, termenv.ANSI, termenv.ANSI256, termenv.TrueColor} {
		lipgloss.SetColorProfile(profile)
		lines := mascotLines()
		if len(lines) != 16 || strings.Contains(strings.Join(lines, ""), "\x1b") == (profile == termenv.Ascii) {
			t.Fatal("wrong output for color profile", profile)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) != 32 {
				t.Fatalf("width %d: %q", ansi.StringWidth(line), line)
			}
		}
	}
}

var update = flag.Bool("update", false, "rewrite assets/mascot.svg")

// The README image is drawn from the same pixels as the splash screen.
func TestMascotImage(t *testing.T) {
	var svg strings.Builder
	svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" shape-rendering="crispEdges" role="img" aria-label="Sa Pa backpacker mascot">` + "\n")
	for y, row := range mascot {
		for x := 0; x < len(row); {
			end := x + 1
			for end < len(row) && row[end] == row[x] {
				end++
			}
			if row[x] != '.' {
				fmt.Fprintf(&svg, `<rect x="%d" y="%d" width="%d" height="1" fill="%s"/>`+"\n", x, y, end-x, palette[row[x]])
			}
			x = end
		}
	}
	svg.WriteString("</svg>\n")
	const path = "assets/mascot.svg"
	if *update {
		if err := os.WriteFile(path, []byte(svg.String()), 0644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skip("the Nix build has only the Go files")
	}
	if err != nil || string(data) != svg.String() {
		t.Fatal("assets/mascot.svg is out of date, run go test -run TestMascotImage -update", err)
	}
}
