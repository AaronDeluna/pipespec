package cli

import (
	"fmt"
	"os"
	"strings"
)

// The PipeSpec wordmark as in the README banner: "Pipe" white, "Spec" with a
// teal → indigo gradient. Drawn from pixel glyphs with half-block characters,
// two pixel rows per text line.
var logoGlyphs = map[rune][]string{
	'P': {"####.", "#...#", "#...#", "####.", "#....", "#....", "#....", ".....", "....."},
	'i': {"#", ".", "#", "#", "#", "#", "#", ".", "."},
	'p': {"....", "....", "###.", "#..#", "#..#", "###.", "#...", "#...", "#..."},
	'e': {"....", "....", ".##.", "#..#", "####", "#...", ".###", "....", "...."},
	'S': {".####", "#....", "#....", ".###.", "....#", "....#", "####.", ".....", "....."},
	'c': {"....", "....", ".###", "#...", "#...", "#...", ".###", "....", "...."},
}

// logoLines renders the wordmark. Without color it is still readable.
func logoLines(s style) []string {
	const word, split = "PipeSpec", 4 // letters before split are "Pipe"
	rows := len(logoGlyphs['P'])
	// pixel grid and which letter each column belongs to
	grid := make([][]bool, rows+rows%2)
	var colLetter []int
	for i, r := range word {
		g := logoGlyphs[r]
		for x := 0; x < len(g[0]); x++ {
			for y := range grid {
				grid[y] = append(grid[y], y < rows && g[y][x] == '#')
			}
			colLetter = append(colLetter, i)
		}
		for y := range grid { // one column between letters
			grid[y] = append(grid[y], false)
		}
		colLetter = append(colLetter, i)
	}
	specStart := -1
	for x, l := range colLetter {
		if l >= split {
			specStart = x
			break
		}
	}
	width := len(colLetter) - specStart

	var lines []string
	for y := 0; y < len(grid); y += 2 {
		var b strings.Builder
		for x := range grid[y] {
			ch := " "
			switch top, bot := grid[y][x], grid[y+1][x]; {
			case top && bot:
				ch = "█"
			case top:
				ch = "▀"
			case bot:
				ch = "▄"
			}
			if ch == " " || !s.on {
				b.WriteString(ch)
				continue
			}
			if x < specStart {
				b.WriteString("\x1b[1;97m" + ch + "\x1b[0m")
			} else {
				b.WriteString(gradient(float64(x-specStart)/float64(width-1)) + ch + "\x1b[0m")
			}
		}
		lines = append(lines, strings.TrimRight(b.String(), " "))
	}
	return lines
}

// gradient goes from teal #5eead4 to indigo #818cf8, in true color when the
// terminal says it supports it, else in the 256-color palette.
func gradient(t float64) string {
	ct := os.Getenv("COLORTERM")
	if ct == "truecolor" || ct == "24bit" {
		mix := func(a, b int) int { return a + int(float64(b-a)*t+0.5) }
		return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", mix(0x5e, 0x81), mix(0xea, 0x8c), mix(0xd4, 0xf8))
	}
	steps := []int{86, 80, 81, 75, 111, 105}
	i := int(t*float64(len(steps)-1) + 0.5)
	return fmt.Sprintf("\x1b[38;5;%dm", steps[i])
}
