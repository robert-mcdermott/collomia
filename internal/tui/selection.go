package tui

import (
	"cmp"
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Selecting text with the mouse. A program that reads the mouse takes the
// terminal's own selection away, so it has to give one back. Positions are
// kept as a line and a column of the content, not of the screen, so a
// selection survives scrolling and can be longer than the window.

type cell struct{ line, col int }

func (c cell) before(o cell) bool { return c.line < o.line || c.line == o.line && c.col < o.col }

type selectionUnit int

const (
	selectCells selectionUnit = iota
	selectWords
	selectLines
)

type selection struct {
	// surface says which view the positions belong to.
	surface int
	unit    selectionUnit
	// anchor is where the drag began and head is where it is now.
	anchor, head cell
	dragging     bool
	// moved is set once there is something to show. A plain click selects
	// nothing.
	moved bool
	// seen is the text the selection was made on. Content that changes under
	// a selection ends it.
	seen []string
	// edge is the direction to scroll while the mouse is held past the top or
	// the bottom, and ticking says a timer is doing so.
	edge    int
	ticking bool

	clicks    int
	clickedAt time.Time
	clicked   cell
}

const (
	doubleClick    = 400 * time.Millisecond
	edgeScrollRate = 40 * time.Millisecond
)

type edgeScrollMsg struct{}

// The surfaces text can be selected on. The tabs come first and are numbered
// as they are in tabNames.
const (
	surfaceTranscript = tabCount + iota
	surfaceDiff
	surfaceActivity
)

// surface is the view under the mouse and the row its content starts on.
func (m *Model) surface() (view *scrollView, top, id int) {
	switch {
	case m.transcript != nil:
		return &m.transcript.viewport, 1, surfaceTranscript
	case m.diffView != nil:
		return &m.diffView.viewport, 1, surfaceDiff
	case m.activityView != nil:
		return &m.activityView.viewport, 1, surfaceActivity
	}
	return &m.viewport, 2, m.tab
}

// span is the selected range: from the first cell up to and not including the
// last. ok is false when nothing is selected on the view now showing.
func (m *Model) span() (from, to cell, ok bool) {
	view, _, id := m.surface()
	s := m.selection
	if !s.moved || s.surface != id || len(view.lines) == 0 {
		return from, to, false
	}
	from, to = s.anchor, s.head
	if to.before(from) {
		from, to = to, from
	}
	line := func(n int) string { return view.lines[min(max(n, 0), len(view.lines)-1)] }
	switch s.unit {
	case selectWords:
		from.col, _ = wordAt(line(from.line), from.col)
		_, to.col = wordAt(line(to.line), to.col)
	case selectLines:
		from.col, to.col = 0, ansi.StringWidth(line(to.line))
	default:
		to.col++
	}
	return from, to, true
}

// handleSelectionMouse takes the left button over content. handled is false
// for everything else.
func (m *Model) handleSelectionMouse(msg tea.MouseMsg) (cmd tea.Cmd, handled bool) {
	view, top, id := m.surface()
	inside := msg.Y >= top && msg.Y < top+view.Height && msg.X < view.Width
	at := cell{line: view.YOffset + msg.Y - top, col: max(0, msg.X)}
	s := &m.selection
	switch msg.Action {
	case tea.MouseActionPress:
		if msg.Button != tea.MouseButtonLeft {
			return nil, false
		}
		clicks, clickedAt, clicked := s.clicks, s.clickedAt, s.clicked
		*s = selection{}
		if !inside || at.line >= len(view.lines) {
			return nil, false
		}
		if time.Since(clickedAt) > doubleClick || clicked != at {
			clicks = 0
		}
		*s = selection{surface: id, anchor: at, head: at, dragging: true, clicks: clicks%3 + 1, clickedAt: time.Now(), clicked: at}
		s.unit = selectionUnit(s.clicks - 1)
		s.moved = s.unit != selectCells
		m.rememberSelection()
		return nil, true
	case tea.MouseActionMotion:
		if !s.dragging || s.surface != id {
			return nil, false
		}
		s.edge = 0
		if msg.Y < top {
			s.edge = -1
		} else if msg.Y >= top+view.Height {
			s.edge = 1
		}
		at.line = min(max(at.line, view.YOffset), min(view.YOffset+view.Height, len(view.lines))-1)
		at.col = min(at.col, max(0, view.Width-1))
		if at != s.head || at != s.anchor {
			s.head, s.moved = at, true
		}
		m.rememberSelection()
		if s.edge != 0 && !s.ticking {
			s.ticking = true
			return edgeTick(), true
		}
		return nil, true
	case tea.MouseActionRelease:
		if !s.dragging {
			return nil, false
		}
		s.dragging, s.edge = false, 0
		if !s.moved {
			return nil, true
		}
		text := m.selectedText()
		if strings.TrimSpace(text) == "" {
			*s = selection{}
			return nil, true
		}
		return m.copyInBackground(text, describeSelection(text)), true
	}
	return nil, false
}

func describeSelection(text string) string {
	if lines := strings.Count(text, "\n") + 1; lines > 1 {
		return fmt.Sprintf("%d lines", lines)
	}
	count := len([]rune(text))
	if count == 1 {
		return "1 character"
	}
	return fmt.Sprintf("%d characters", count)
}

func edgeTick() tea.Cmd {
	return tea.Tick(edgeScrollRate, func(time.Time) tea.Msg { return edgeScrollMsg{} })
}

// scrollAtEdge carries a selection past the window while the mouse is held
// beyond it.
func (m *Model) scrollAtEdge() tea.Cmd {
	s := &m.selection
	view, _, id := m.surface()
	if !s.dragging || s.edge == 0 || s.surface != id || len(view.lines) == 0 {
		s.ticking = false
		return nil
	}
	if s.edge < 0 {
		view.LineUp(1)
		s.head.line = view.YOffset
	} else {
		view.LineDown(1)
		s.head.line = min(view.YOffset+view.Height, len(view.lines)) - 1
	}
	s.moved = true
	if id < tabCount {
		m.tabOffsets[m.tab] = view.YOffset
		if id == tabChat {
			m.chatFollow = view.AtBottom()
		}
	}
	m.rememberSelection()
	return edgeTick()
}

func (m *Model) clearSelection() { m.selection = selection{} }

// rememberSelection keeps the lines the selection covers.
func (m *Model) rememberSelection() {
	view, _, _ := m.surface()
	first, last := m.selection.anchor.line, m.selection.head.line
	if last < first {
		first, last = last, first
	}
	last = min(last, len(view.lines)-1)
	if first > last {
		m.selection.seen = nil
		return
	}
	m.selection.seen = append([]string(nil), view.lines[first:last+1]...)
}

// checkSelection drops a selection whose text is no longer where it was: a
// result above it collapsed, the window changed width, the theme changed.
func (m *Model) checkSelection() {
	s := &m.selection
	view, _, id := m.surface()
	if s.surface != id || len(s.seen) == 0 {
		return
	}
	first := min(s.anchor.line, s.head.line)
	if first+len(s.seen) > len(view.lines) {
		m.clearSelection()
		return
	}
	for i, line := range s.seen {
		if view.lines[first+i] != line && ansi.Strip(view.lines[first+i]) != ansi.Strip(line) {
			m.clearSelection()
			return
		}
	}
}

// withSelection draws the selection over the rows on screen.
func (m *Model) withSelection(rows []string) []string {
	view, _, _ := m.surface()
	from, to, ok := m.span()
	if !ok {
		return rows
	}
	style := m.styles.selection
	for i := range rows {
		line := view.YOffset + i
		if line < from.line || line > to.line || line >= len(view.lines) {
			continue
		}
		width := ansi.StringWidth(strings.TrimRight(ansi.Strip(view.lines[line]), " "))
		start, end := 0, width
		if line == from.line {
			start = min(from.col, width)
		}
		if line == to.line {
			end = min(to.col, width)
		}
		if width == 0 {
			// An empty line inside a selection still shows that it is in it.
			end = 1
		}
		if start >= end {
			continue
		}
		text := ansi.Strip(ansi.Cut(rows[i], start, end))
		rows[i] = ansi.Cut(rows[i], 0, start) + style.Render(text) + ansi.Cut(rows[i], end, view.Width)
	}
	return rows
}

func selectionStyle(t Theme) lipgloss.Style {
	// Reversed video follows whatever colours are in use, in every terminal
	// and with none.
	return lipgloss.NewStyle().Reverse(true)
}

// wordAt is the extent of the word at a column. Paths, addresses and options
// count as one word, as they do in a terminal.
func wordAt(line string, col int) (from, to int) {
	line = ansi.Strip(line)
	var cells []rune
	for _, r := range line {
		for range max(1, ansi.StringWidth(string(r))) {
			cells = append(cells, r)
		}
	}
	if col >= len(cells) {
		return col, col
	}
	class := func(r rune) int {
		switch {
		case unicode.IsSpace(r):
			return 0
		case unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_-./~:@%+#=?&$\\", r):
			return 1
		}
		return 2
	}
	kind := class(cells[col])
	from, to = col, col+1
	if kind == 2 {
		return from, to
	}
	for from > 0 && class(cells[from-1]) == kind {
		from--
	}
	for to < len(cells) && class(cells[to]) == kind {
		to++
	}
	// The full stop that ends a sentence is not part of the word before it.
	for kind == 1 && to-1 > from && to-1 > col && strings.ContainsRune(".:?", cells[to-1]) {
		to--
	}
	return from, to
}

// selectedText is what was selected as it was written, not as it was laid
// out: without the frame around a panel or the bar beside tool output, and
// with lines the window wrapped joined up again.
func (m *Model) selectedText() string {
	view, _, id := m.surface()
	from, to, ok := m.span()
	if !ok {
		return ""
	}
	to.line = min(to.line, len(view.lines)-1)
	var out strings.Builder
	for line := from.line; line <= to.line; {
		part := m.partAt(id, line)
		last := min(to.line, part.first+len(part.rows)-1)
		breaks := joinWrapped(part.rows, part.source)
		if part.dedent {
			dedent(part.rows[line-part.first : last-part.first+1])
		}
		var lines []string
		current := ""
		for ; line <= last; line++ {
			row := part.rows[line-part.first]
			if row.skip {
				continue
			}
			start, end := row.start, ansi.StringWidth(row.text)
			if line == from.line {
				start = max(start, from.col)
			}
			if line == to.line {
				end = min(end, to.col)
			}
			text := ""
			if start < end {
				text = strings.TrimRight(ansi.Cut(row.text, start, end), " ")
			}
			if current != "" || len(lines) > 0 {
				if previous := line - 1 - part.first; previous >= 0 && breaks[previous] != "\n" {
					text = strings.TrimLeft(text, " ")
				}
			}
			current += text
			if line == last || breaks[line-part.first] == "\n" {
				lines = append(lines, current)
				current = ""
			} else {
				current += breaks[line-part.first]
			}
		}
		if current != "" {
			lines = append(lines, current)
		}
		if len(lines) == 0 {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString(strings.Join(lines, "\n"))
	}
	return strings.Trim(out.String(), "\n")
}

// selectablePart is a run of lines that came from one piece of text.
type selectablePart struct {
	first int
	rows  []selectableRow
	// source is the text before it was wrapped, one line each, when known.
	source []string
	dedent bool
}

type selectableRow struct {
	text string
	// start is the column the text begins at, after any decoration.
	start int
	// skip marks a row that is only decoration.
	skip bool
}

// partAt finds the part a line belongs to.
func (m *Model) partAt(id, line int) selectablePart {
	view, _, _ := m.surface()
	switch id {
	case tabChat:
		for i := len(m.rendered) - 1; i >= 0; i-- {
			if m.rendered[i].first <= line && line < m.rendered[i].first+len(m.rendered[i].lines) {
				return m.blockPart(i)
			}
		}
	case surfaceTranscript:
		offsets := m.transcript.offsets
		for i := len(offsets) - 1; i >= 0; i-- {
			end := len(view.lines)
			if i+1 < len(offsets) {
				end = offsets[i+1]
			}
			if offsets[i] < line && line < end && i < len(m.blocks) {
				return selectablePart{first: offsets[i] + 1, rows: plainRows(view.lines[offsets[i]+1 : end]), source: strings.Split(rawBlockText(m.blocks[i]), "\n")}
			}
		}
	}
	return selectablePart{first: line, rows: plainRows(view.lines[line : line+1])}
}

func plainRows(lines []string) []selectableRow {
	rows := make([]selectableRow, len(lines))
	for i, line := range lines {
		rows[i].text = ansi.Strip(line)
	}
	return rows
}

const toolGutter = "  │ "

// blockPart describes a transcript block as it is drawn in the chat.
func (m *Model) blockPart(i int) selectablePart {
	entry := m.rendered[i]
	part := selectablePart{first: entry.first, rows: plainRows(entry.lines)}
	switch entry.block.role {
	case "tool-result":
		for r, row := range part.rows {
			if strings.HasPrefix(row.text, toolGutter) {
				part.rows[r].start = ansi.StringWidth(toolGutter)
			}
		}
		part.source = strings.Split(expandTabs(cmp.Or(entry.block.diff, entry.block.content)), "\n")
	case "panel":
		for r, row := range part.rows {
			switch {
			case strings.HasPrefix(row.text, "│"):
				part.rows[r].text = strings.TrimSuffix(strings.TrimRight(row.text, " "), "│")
				part.rows[r].start = 2
			case strings.HasPrefix(row.text, "╭"), strings.HasPrefix(row.text, "╰"):
				part.rows[r].skip = true
			}
		}
		part.source = strings.Split(expandTabs(entry.block.content), "\n")
	case "error":
		part.source = strings.Split("✖ "+expandTabs(entry.block.content), "\n")
	case "system":
		part.source = strings.Split("· "+expandTabs(entry.block.content), "\n")
	case "assistant":
		part.source = strings.Split(ansi.Strip(m.unwrappedMarkdown(entry.block.content)), "\n")
		part.dedent = true
	default:
		part.source = strings.Split(expandTabs(entry.block.content), "\n")
	}
	return part
}

// joinWrapped works out, for each row, what separated it from the next one in
// the text it was laid out from: a line break, a space, or nothing where a
// long word was cut. Rows it cannot find in the source end in a line break.
func joinWrapped(rows []selectableRow, source []string) []string {
	breaks := make([]string, len(rows))
	for i := range breaks {
		breaks[i] = "\n"
	}
	at := 0
	for r := 0; r < len(rows); r++ {
		if strings.TrimSpace(rowText(rows[r])) == "" {
			continue
		}
		for s := at; s < len(source); s++ {
			text := []rune(source[s])
			position, matched := consume(text, 0, rowText(rows[r]))
			if !matched {
				continue
			}
			at = s + 1
			for {
				next, spaced := position, false
				for next < len(text) && unicode.IsSpace(text[next]) {
					next, spaced = next+1, true
				}
				if next >= len(text) || r+1 >= len(rows) {
					break
				}
				after, continues := consume(text, next, rowText(rows[r+1]))
				if !continues {
					break
				}
				if breaks[r] = ""; spaced {
					breaks[r] = " "
				}
				position = after
				r++
			}
			break
		}
	}
	return breaks
}

func rowText(row selectableRow) string {
	if row.skip {
		return ""
	}
	return ansi.Cut(row.text, row.start, ansi.StringWidth(row.text))
}

// consume matches a row against text from a position, ignoring how either is
// spaced, and returns the position after it.
func consume(text []rune, position int, row string) (int, bool) {
	matched := false
	for _, r := range row {
		if unicode.IsSpace(r) {
			continue
		}
		for position < len(text) && unicode.IsSpace(text[position]) {
			position++
		}
		if position >= len(text) || text[position] != r {
			return position, false
		}
		position++
		matched = true
	}
	return position, matched
}

// dedent starts every row after the indentation they all share, which for a
// code block is the margin it is drawn with.
func dedent(rows []selectableRow) {
	common := -1
	for _, row := range rows {
		trimmed := strings.TrimLeft(row.text, " ")
		if spaces := len(row.text) - len(trimmed); trimmed != "" && (common < 0 || spaces < common) {
			common = spaces
		}
	}
	for i := range rows {
		rows[i].start = max(rows[i].start, common)
	}
}
