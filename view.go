package main

import (
	"fmt"

	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
}
func fit(s string, w int, pad bool) string {
	s = ansi.Truncate(clean(s), w, "")
	if pad {
		s += strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
	}
	return s
}
func wrap(body string, width int) []string {
	var lines []string
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	for _, line := range strings.Split(strings.TrimSuffix(body, "\n"), "\n") {
		var b strings.Builder
		col := 0
		for _, r := range line {
			if r == '\t' {
				n := 4 - col%4
				b.WriteString(strings.Repeat(" ", n))
				col += n
			} else {
				b.WriteRune(r)
				col++
			}
		}
		lines = append(lines, strings.Split(ansi.Hardwrap(clean(b.String()), width, true), "\n")...)
	}
	return lines
}
func (m *model) count() int {
	rows := m.height - 2 - len(m.footer())
	if m.body != "" {
		return max(1, rows/3)
	}
	return rows
}
func (m *model) bodyHeight() int { return max(1, m.height-m.count()-3-len(m.footer())) }
func (m *model) bottom() int     { return max(0, len(m.lines)-m.bodyHeight()) }
func (m *model) reflow() {
	if m.body != "" && m.width >= 32 {
		m.lines = wrap(m.body, m.width)
		m.offset = min(m.offset, m.bottom())
	}
}
func (e entry) line(width int, folded bool) string {
	mark := " "
	if e.flagged {
		mark = "!"
	}
	if e.seen {
		mark += " "
	} else {
		mark += "•"
	}
	date := ""
	if width >= 62 {
		date = fmt.Sprintf("%.10s", e.Date)
	}
	name := addresses(e.From, true)
	if name == "" {
		name = "—"
	}
	author := fit(name, min(24, width/4), true)
	tree := e.connector
	if e.branch {
		if folded {
			tree += fmt.Sprintf("▸ +%d ", e.descendants)
			if e.unread > 0 {
				tree += fmt.Sprintf("(%d new) ", e.unread)
			}
		} else {
			tree += fmt.Sprintf("▾ %d ", e.descendants+1)
		}
	} else if e.depth > 0 {
		tree += " "
	}
	return fmt.Sprintf("%s %s [%s] %s%s", mark, date, author, tree, e.title())
}
func (g *group) line() string {
	n := "?"
	if g.Unread != nil {
		n = strconv.Itoa(*g.Unread)
	}
	line := fmt.Sprintf("%6s: %s", n, g.Name)
	if g.Total != nil {
		line += fmt.Sprintf("  (%d)", *g.Total)
	}
	return line
}

var (
	violet   = lipgloss.Color("141")
	mint     = lipgloss.Color("86")
	ink      = lipgloss.Color("235")
	ice      = lipgloss.Color("159")
	muted    = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	accent   = lipgloss.NewStyle().Foreground(mint).Bold(true)
	keyStyle = lipgloss.NewStyle().Foreground(violet).Bold(true)
	selected = lipgloss.NewStyle().Foreground(ice).Background(lipgloss.Color("60")).Bold(true)
	notice   = lipgloss.NewStyle().Foreground(lipgloss.Color("215")).Bold(true)
	strip    = lipgloss.NewStyle().Foreground(lipgloss.Color("253")).Background(ink)
	quote    = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	alarm    = lipgloss.NewStyle().Foreground(ink).Background(lipgloss.Color("209")).Bold(true)
)

func ribbon(width int, label, detail, right string, color lipgloss.Color) string {
	tag := fit(" "+label+" ", width, false)
	left := strip.Foreground(ink).Background(color).Bold(true).Render(tag)
	room := width - ansi.StringWidth(tag)
	if ansi.StringWidth(right)+6 > room {
		right = ""
	} else if right != "" {
		right = " " + clean(right) + " "
	}
	return left + strip.Render(fit(" "+detail, room-ansi.StringWidth(right), true)) + strip.Foreground(color).Render(right)
}
func hints(w int, pairs ...string) string {
	var parts []string
	for i := 0; i < len(pairs); i += 2 {
		part := keyStyle.Render(pairs[i]) + " " + pairs[i+1]
		if ansi.StringWidth(part)+2 > w {
			break
		}
		parts = append(parts, part)
		w -= ansi.StringWidth(part) + 2
	}
	return " " + strings.Join(parts, "  ")
}
func (m *model) pickerView(lines []string) string {
	p := m.picker
	w, h := m.width, m.height
	title, action, kind := "Choose archive folder", "save", "folders"
	switch p.mode {
	case archiveTo:
		title, action = "Archive to", "archive"
	case moveTo:
		title, action = "Move to mailbox", "move"
	case switchAccount:
		title, action, kind = "Switch account", "switch", "accounts"
	}
	lines[0] = ribbon(w, "◆ "+title, fmt.Sprintf("%d %s", len(p.folders), kind), "", mint)
	lines[1] = keyStyle.Render(" / ") + fit(p.filter+"▏", w-3, false)
	count := h - 3
	top := max(0, min(p.index-count/2, len(p.folders)-count))
	if len(p.folders) == 0 {
		lines[2] = muted.Render("   No matching " + kind)
	}
	for i := top; i < min(len(p.folders), top+count); i++ {
		g := p.folders[i]
		name := g.Name
		checked := p.mode != moveTo && g.mailbox() == m.archiveID
		if p.mode == switchAccount {
			checked = g.Name == p.currentAccount
		}
		if checked {
			name += "  ✓"
		}
		if i == p.index {
			lines[2+i-top] = selected.Render(fit(" ▸ "+name, w, true))
		} else {
			lines[2+i-top] = fit("   "+name, w, false)
		}
	}
	lines[h-1] = hints(w, "↵", action, "esc", "cancel", "↑↓", "select", "type", "filter")
	return strings.Join(lines, "\n")
}
func (m *model) View() string {
	w, h := m.width, m.height
	if h < 7 || w < 32 {
		return fit("Resize to at least 32 × 7", w, false)
	}
	if m.splash {
		return m.splashView()
	}
	lines := make([]string, h)
	if m.picker != nil {
		return m.pickerView(lines)
	}
	account := m.backend.account
	if account == "" {
		account = "default"
	}
	groups := m.visible()
	n, index := len(groups), m.groupPos
	mode, detail := "Groups", "All folders"
	if m.onlyUnread {
		detail = "Unread folders"
	}
	empty := "  No groups"
	if m.active != nil {
		n, index = len(m.entries), m.pos
		mode, detail = "Summary", m.active.Name
		search, unread := splitUnread(m.query)
		if search != "" {
			detail += "  / " + search
		}
		if unread {
			detail += "  · Unread"
		} else if search == "" {
			detail += "  · All mail"
		}
		empty = "  No matching articles"
	}
	lines[0] = ribbon(w, "✉ sapa", detail, account, violet)
	footer := m.footer()
	count := m.count()
	top := max(0, min(index-count/2, n-count))
	if n == 0 {
		lines[1] = muted.Render(empty)
	}
	for i := top; i < min(n, top+count); i++ {
		var line string
		var unread, marked bool
		if m.active != nil {
			e := m.entries[i]
			line = e.line(w, m.folded[e.ID])
			marked = m.marked[e.ID]
			unread = !e.seen || (m.folded[e.ID] && e.unread > 0)
		} else {
			g := groups[i]
			line = g.line()
			if g.mailbox() == m.archiveID {
				line += "  ◆ archive"
			}
			unread = g.Unread != nil && *g.Unread != 0
		}
		y := 1 + i - top
		cursor, mark := " ", " "
		if i == index {
			cursor = "▸"
		}
		if marked {
			mark = "*"
		}
		line = " " + cursor + mark + line
		switch {
		case i == index:
			lines[y] = selected.Render(fit(line, w, true))
		case marked:
			lines[y] = notice.Render(fit(line, w, false))
		case unread:
			lines[y] = accent.Render(fit(line, w, false))
		default:
			lines[y] = fit(line, w, false)
		}
	}
	info := fmt.Sprintf("%d/%d", min(index+1, n), n)
	if m.active != nil {
		info += fmt.Sprintf("   page %d", m.page)
		if n := len(m.marked); n > 0 {
			info += fmt.Sprintf("   %d marked", n)
		}
	}
	threadMode := ""
	if m.active != nil {
		threadMode = "t threads"
		if m.threaded {
			threadMode = "Tab fold · t flat"
		}
	}
	if m.active == nil && m.counts != nil {
		threadMode = "Updating counts…"
	}
	lines[count+1] = ribbon(w, mode, info, threadMode, mint)
	if m.body != "" {
		for i, line := range m.lines[m.offset:] {
			if i == m.bodyHeight() {
				break
			}
			y := count + 2 + i
			switch {
			case strings.HasPrefix(strings.TrimSpace(line), ">"):
				lines[y] = quote.Render(line)
			case strings.HasPrefix(line, "Subject: "):
				lines[y] = accent.Render(line)
			default:
				lines[y] = line
			}
		}
		progress := "End"
		if m.offset < m.bottom() {
			progress = fmt.Sprintf("%d%%", 100*m.offset/m.bottom())
		}
		lines[h-1-len(footer)] = ribbon(w, m.layout.String(), m.title, progress, violet)
	}
	copy(lines[h-len(footer):], footer)
	if p := m.prompt; p != nil {
		if p.recipients != "" {
			lines[h-2] = ribbon(w, "To", p.recipients, "", mint)
		}
		text := clean(p.label + p.value + "▏")
		lines[h-1] = accent.Render(ansi.TruncateLeft(text, max(0, ansi.StringWidth(text)-w+1), ""))
	} else if m.alert != "" {
		lines[h-1] = alarm.Render(fit(" "+m.alertLine(), w, true))
	} else if m.status != "" {
		lines[h-1] = notice.Render(fit(" "+m.status, w, false))
	}
	return strings.Join(lines, "\n")
}
