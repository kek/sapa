package main

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// The dealer stays up for at least this long unless a key is pressed.
const splashTime = 1500 * time.Millisecond

type splashElapsed struct{}

func splashTimer() tea.Cmd {
	return tea.Tick(splashTime, func(time.Time) tea.Msg { return splashElapsed{} })
}

// Every row is 32 columns wide. dealerStyle colors cells by position.
var dealer = []string{
	`               /\               `,
	`            .-'  '-.            `,
	`         .-'        '-.         `,
	`      .-'              '-.      `,
	`   .-'____________________'-.   `,
	`       )()|  ~    ~  |()(       `,
	`       ()(|  o    -  |)()       `,
	`       )()|    __    |()(       `,
	`       ()( \  '--'  / )()       `,
	`       )()  '.____.'  ()(       `,
	`     .-()(--.|    |.--)()-.     `,
	`    /  )() @  \__/  @ ()(  \    `,
	`   / * o @ * o @@ o * @ o * \   `,
	`  /  o|@ * o @ ** @ o * @|o  \  `,
	` (____)|* .----------. *|(____) `,
	`       |o | \      / | o|       `,
	`       |@ |  '-..-'  | @|       `,
	`       |* '----------' *|       `,
}

var (
	straw  = lipgloss.NewStyle().Foreground(lipgloss.Color("222"))
	dreads = lipgloss.NewStyle().Foreground(lipgloss.Color("137"))
	skin   = lipgloss.NewStyle().Foreground(lipgloss.Color("180"))
	paper  = lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Bold(true)
	batik  = map[rune]lipgloss.Style{
		'*': lipgloss.NewStyle().Foreground(lipgloss.Color("213")),
		'o': lipgloss.NewStyle().Foreground(lipgloss.Color("215")),
		'@': lipgloss.NewStyle().Foreground(mint),
	}
)

func dealerStyle(row, col int, r rune) lipgloss.Style {
	switch {
	case row < 5:
		return straw
	case row < 12 && (col >= 7 && col < 10 || col >= 22 && col < 25) && (r == '(' || r == ')'):
		return dreads
	case row >= 14 && col >= 10 && col < 22:
		return paper
	case row < 10 || row == 14 && (col < 7 || col > 24):
		return skin
	}
	if style, ok := batik[r]; ok {
		return style
	}
	return keyStyle
}
func (m *model) splashView() string {
	var body []string
	// The caption below takes four rows.
	if m.height >= len(dealer)+4 {
		for y, row := range dealer {
			var b strings.Builder
			for x, r := range row {
				if r == ' ' {
					b.WriteRune(r)
				} else {
					b.WriteString(dealerStyle(y, x, r).Render(string(r)))
				}
			}
			body = append(body, b.String())
		}
		body = append(body, "")
	}
	body = append(body,
		keyStyle.Render("S A   P A"),
		accent.Render("psst... you got mail."),
		muted.Render(fit(m.status, m.width, false)))
	lines := make([]string, m.height)
	top := (m.height - len(body)) / 2
	for i, line := range body {
		lines[top+i] = strings.Repeat(" ", max(0, (m.width-ansi.StringWidth(line))/2)) + line
	}
	return strings.Join(lines, "\n")
}
