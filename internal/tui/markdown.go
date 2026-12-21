package tui

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/x/ansi"
)

// renderMarkdown lays out an answer. Glamour draws it, but only tables are
// given a width: its own wrapping puts the second line of a list item under
// the bullet, and breaks a line at a hyphen it then has room after.
func (m *Model) renderMarkdown(value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	// The body's width and not the terminal's: laying out to the terminal and
	// then drawing the rail over the result cut the end off every long line.
	width := max(20, m.bodyWidth()-2)
	if m.renderer == nil || m.rendererWidth != width {
		tables, err := m.markdownRenderer(width)
		if err != nil {
			return value
		}
		prose, err := m.markdownRenderer(0)
		if err != nil {
			return value
		}
		m.tableRenderer, m.renderer = tables, prose
		m.rendererWidth = width
	}
	var out []string
	for _, part := range splitTables(value) {
		if part.table {
			out = append(out, drawMarkdown(m.tableRenderer, part.text))
			continue
		}
		lines := strings.Split(drawMarkdown(m.renderer, part.text), "\n")
		for i, line := range lines {
			lines[i] = wrapHanging(line, width)
		}
		out = append(out, strings.Join(lines, "\n"))
	}
	return strings.Join(out, "\n\n")
}

func (m *Model) markdownRenderer(width int) (*glamour.TermRenderer, error) {
	return glamour.NewTermRenderer(
		glamour.WithStyles(m.theme.markdownStyle()),
		glamour.WithChromaFormatter(codeFormatter()),
		glamour.WithWordWrap(width),
	)
}

func drawMarkdown(renderer *glamour.TermRenderer, value string) string {
	// A tab has no width of its own here and eight columns on screen, which
	// pushes the end of the line over whatever is beside it.
	rendered, err := renderer.Render(expandTabs(value))
	if err != nil {
		return value
	}
	return strings.Trim(rendered, "\n")
}

// unwrappedMarkdown is an answer laid out on lines of any length: the same
// text the reader sees, before the window's width had a say.
func (m *Model) unwrappedMarkdown(value string) string {
	renderer, err := m.markdownRenderer(0)
	if err != nil {
		return value
	}
	return drawMarkdown(renderer, value)
}

type markdownPart struct {
	text  string
	table bool
}

var (
	tableRule = regexp.MustCompile(`^ {0,3}\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$`)
	fence     = regexp.MustCompile("^ {0,3}(```+|~~~+)")
)

// splitTables separates the tables of a document from the rest of it.
func splitTables(value string) []markdownPart {
	lines := strings.Split(value, "\n")
	var parts []markdownPart
	start, fenced := 0, ""
	add := func(end int, table bool) {
		if text := strings.Join(lines[start:end], "\n"); strings.TrimSpace(text) != "" {
			parts = append(parts, markdownPart{text: text, table: table})
		}
		start = end
	}
	for i := 0; i < len(lines); i++ {
		if mark := fence.FindStringSubmatch(lines[i]); mark != nil {
			if fenced == "" {
				fenced = mark[1]
			} else if strings.HasPrefix(mark[1], fenced) {
				fenced = ""
			}
			continue
		}
		if fenced != "" || i+1 >= len(lines) || !strings.Contains(lines[i], "|") || strings.HasPrefix(lines[i], "    ") ||
			!strings.Contains(lines[i+1], "|") || !tableRule.MatchString(lines[i+1]) {
			continue
		}
		add(i, false)
		end := i + 2
		for end < len(lines) && strings.TrimSpace(lines[end]) != "" {
			end++
		}
		add(end, true)
		i = end - 1
	}
	add(len(lines), false)
	return parts
}

// hang is what the first line of a paragraph may begin with: indentation,
// the bars of a quotation, and the mark of a list item.
var hang = regexp.MustCompile(`^( *(?:│ ?)*)((?:• |\d+\. |\[[ ✓x]\] )*)`)

// wrapHanging folds one line, putting what follows under the text of the
// first and not under its bullet.
func wrapHanging(line string, width int) string {
	plain := strings.TrimRight(ansi.Strip(line), " ")
	if total := ansi.StringWidth(plain); total <= width {
		return ansi.Truncate(line, total, "")
	}
	lead := hang.FindStringSubmatch(plain)
	bars, bullet := lead[1], ansi.StringWidth(lead[2])
	indent := ansi.StringWidth(bars) + bullet
	if indent > width/2 {
		bars, bullet, indent = "", 0, 0
	}
	rest := ansi.Wrap(bindDashes(ansi.TruncateLeft(line, indent, "")), width-indent, "")
	rows := carryStyles(strings.Split(strings.ReplaceAll(rest, boundDash, "-"), "\n"))
	under := bars + strings.Repeat(" ", bullet)
	for i := range rows {
		if i == 0 {
			rows[i] = ansi.Truncate(line, indent, "") + rows[i]
			continue
		}
		rows[i] = under + rows[i]
	}
	return strings.Join(rows, "\n")
}

// boundDash stands in for a hyphen that a line may not be broken after. It is
// a private-use character, one column wide.
const boundDash = "\uE0AD"

// bindDashes marks the hyphens that begin a word, as in "du -sk" or "--all".
// Only one inside a word is a place to break it.
func bindDashes(line string) string {
	var out strings.Builder
	inWord := false
	for line != "" {
		if at := graphicRendition.FindStringIndex(line); at != nil && at[0] == 0 {
			out.WriteString(line[:at[1]])
			line = line[at[1]:]
			continue
		}
		r, size := utf8.DecodeRuneInString(line)
		if r == '-' && !inWord {
			out.WriteString(boundDash)
		} else {
			out.WriteString(line[:size])
		}
		inWord = unicode.IsLetter(r) || unicode.IsDigit(r)
		line = line[size:]
	}
	return out.String()
}

var graphicRendition = regexp.MustCompile("\x1b\\[[0-9;:]*m")

// carryStyles ends the styles in force at the end of each row and takes them
// up again on the next. Rows are drawn one at a time, with others between
// them, so none may depend on the one before.
func carryStyles(rows []string) []string {
	active := ""
	for i, row := range rows {
		before := active
		for _, sequence := range graphicRendition.FindAllString(row, -1) {
			if sequence == "\x1b[0m" || sequence == "\x1b[m" {
				active = ""
			} else {
				active += sequence
			}
		}
		rows[i] = before + row
		if active != "" {
			rows[i] += "\x1b[0m"
		}
	}
	return rows
}
