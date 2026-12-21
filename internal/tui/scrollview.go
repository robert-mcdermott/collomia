package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// scrollView shows a window onto a list of lines. It does what the bubbles
// viewport did here and keeps its lines in reach, for two reasons: selecting
// text needs to know what is on a row, and the viewport measured every line of
// the session each time one word of an answer arrived.
type scrollView struct {
	Width, Height int
	YOffset       int
	lines         []string
}

func newScrollView(width, height int) scrollView { return scrollView{Width: width, Height: height} }

func (v *scrollView) SetContent(content string) {
	v.SetLines(strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n"))
}

func (v *scrollView) SetLines(lines []string) {
	v.lines = lines
	if v.YOffset > len(lines)-1 {
		v.GotoBottom()
	}
}

func (v scrollView) bottom() int { return max(0, len(v.lines)-v.Height) }

func (v *scrollView) SetYOffset(offset int) { v.YOffset = min(max(offset, 0), v.bottom()) }
func (v *scrollView) GotoTop()              { v.YOffset = 0 }
func (v *scrollView) GotoBottom()           { v.YOffset = v.bottom() }
func (v *scrollView) LineUp(n int)          { v.SetYOffset(v.YOffset - n) }
func (v *scrollView) LineDown(n int)        { v.SetYOffset(v.YOffset + n) }
func (v *scrollView) PageUp()               { v.LineUp(v.Height) }
func (v *scrollView) PageDown()             { v.LineDown(v.Height) }
func (v scrollView) AtTop() bool            { return v.YOffset <= 0 }
func (v scrollView) AtBottom() bool         { return v.YOffset >= v.bottom() }

// rows is what is on screen, each padded or cut to the width of the view.
func (v scrollView) rows() []string {
	rows := make([]string, max(0, v.Height))
	for i := range rows {
		if at := v.YOffset + i; at >= 0 && at < len(v.lines) {
			rows[i] = v.lines[at]
		}
		switch width := ansi.StringWidth(rows[i]); {
		case width > v.Width:
			rows[i] = ansi.Truncate(rows[i], v.Width, "")
		case width < v.Width:
			rows[i] += strings.Repeat(" ", v.Width-width)
		}
	}
	return rows
}

func (v scrollView) View() string { return strings.Join(v.rows(), "\n") }
