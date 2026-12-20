package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

// mascot is pixel art, 32 pixels square. Each letter is a color in palette
// and a dot is transparent. After editing it, update the README image with
//
//	go test -run TestMascotImage -update
var mascot = []string{
	"..............OOOO..............",
	"............OOhhhhOO............",
	"..........OOhhHhhHhhOO..........",
	"........OOhhHhhhhhhHhhOO........",
	".......OyyyyyyyyyyyyyyyyO.......",
	"....OOOOOOOOOOOOOOOOOOOOOOOO....",
	"..OOddDddOddDddDDddDddOddDddOO..",
	".OddDddDdOddDddDDddDddOdDddDddO.",
	".dddDDdOOsddSddSSddSddsOOdDDddd.",
	"OddDddDOssSdsSSssSSsdSssODddDddO",
	"ODDDddDOsssSssssssssSsssODddDDDO",
	"OddDDDDOssswksssssssssssODDDDddO",
	"OddDddDOsssiksssssskkkssODddDddO",
	"ODDDddDOsssiissppsssssssODddDDDO",
	"OddDDDDOBppssksssskssppBODDDDddO",
	"OddDddDOBBsssskkkkssssBBODddDddO",
	"ODDDddDOBBBBssBBBBssBBBBODddDDDO",
	"OmmDDDOOOBBBBBBBBBBBBBBOOODDDmmO",
	"OddDddObbOObbBBBBBBbbOObbOddDddO",
	"OOOOrrObmbbbbbobbobbbbbmbOrrOOOO",
	".OgODDObbObbmbbbbbbmbbObbODDOgO.",
	".OgOOOObOOOOOOOOOOOOOOOObOOOOgO.",
	".OggObbmOewwwwwwwwwwwweOmbbOggO.",
	".OGgOObbOwewwwwwwwwwwewObbOOgGO.",
	".OGGOOssOwwewwwrrwwwewwOssOOGGO.",
	"OnnnNOssOwwwewwrrwwewwwOssONnnnO",
	"OnnNNOOOOwwwwwwwwwwwwwwOOOONNnnO",
	".OOOO..OOOOOOOOOOOOOOOOOO..OOOO.",
	".......OjjjjjjjOOjjjjjjjO.......",
	"........OssSOOO..OOOSssO........",
	".......OllllO......OllllO.......",
	".......OOOOOO......OOOOOO.......",
}

var palette = map[byte]string{
	'O': "#3b2a24", // outline
	'h': "#f7ebc4", // straw
	'H': "#dcc48c",
	'y': "#c08a3a", // brim
	'd': "#f0c65c", // dreads
	'D': "#a9742f",
	'B': "#d39a45", // beard
	's': "#ffe6d8", // skin
	'S': "#f3bfa9",
	'k': "#2b2230", // eyes and mouth
	'i': "#3f8fe0", // blue eye
	'p': "#f78f88", // sunburn
	'w': "#ffffff", // letter
	'e': "#b9c6de",
	'r': "#e5484d", // seal
	'b': "#1f9fa3", // batik
	'm': "#f06bb0",
	'o': "#ffc04d",
	'g': "#5aa552", // backpack
	'G': "#3a7a3f",
	'n': "#f39344", // sleeping mat
	'N': "#c8662b",
	'j': "#5468b8", // shorts
	'l': "#7a4a2a", // shoes
}

// mascotLines draws two pixels per cell, one above the other.
func mascotLines() []string {
	color := func(c byte) lipgloss.Color { return lipgloss.Color(palette[c]) }
	plain := lipgloss.ColorProfile() == termenv.Ascii
	var lines []string
	for y := 0; y < len(mascot); y += 2 {
		var b strings.Builder
		for x := range mascot[y] {
			top, bottom := mascot[y][x], mascot[y+1][x]
			if plain {
				// Without color, leave the dark pixels empty.
				top, bottom = light(top), light(bottom)
			}
			style := lipgloss.NewStyle()
			switch {
			case top == '.' && bottom == '.':
				b.WriteByte(' ')
			case top == bottom:
				b.WriteString(style.Foreground(color(top)).Render("█"))
			case bottom == '.':
				b.WriteString(style.Foreground(color(top)).Render("▀"))
			case top == '.':
				b.WriteString(style.Foreground(color(bottom)).Render("▄"))
			default:
				b.WriteString(style.Foreground(color(top)).Background(color(bottom)).Render("▀"))
			}
		}
		lines = append(lines, b.String())
	}
	return lines
}
func light(c byte) byte {
	if strings.IndexByte(".OkiyDBSpreGN", c) >= 0 {
		return '.'
	}
	return 'w'
}

func (m *model) splashView() string {
	var body, caption []string
	for _, line := range []string{"Sa Pa backpacker", "with dreads, batik t-shirt and rice hat"} {
		for _, part := range strings.Split(ansi.Wordwrap(line, m.width, ""), "\n") {
			caption = append(caption, keyStyle.Render(part))
		}
	}
	caption = append(caption, accent.Render("You got mail."), muted.Render(fit(m.status, m.width, false)))
	if art := mascotLines(); m.height >= len(art)+1+len(caption) {
		body = append(art, "")
	}
	body = append(body, caption...)
	lines := make([]string, m.height)
	top := (m.height - len(body)) / 2
	for i, line := range body {
		lines[top+i] = strings.Repeat(" ", max(0, (m.width-ansi.StringWidth(line))/2)) + line
	}
	return strings.Join(lines, "\n")
}
