package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// displayOutput makes a program's output safe and sensible to show. A command
// may print colours, move the cursor, set the window title or write to the
// clipboard; shown raw, those act on the terminal Collomia is drawing in. A
// carriage return means "write this line again", so only the last version of a
// progress line is kept.
func displayOutput(text string) string {
	if strings.IndexByte(text, 0x1b) >= 0 {
		text = ansi.Strip(text)
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if strings.IndexByte(text, '\r') >= 0 {
		lines := strings.Split(text, "\n")
		for i, line := range lines {
			line = strings.TrimRight(line, "\r")
			if at := strings.LastIndexByte(line, '\r'); at >= 0 {
				line = line[at+1:]
			}
			lines[i] = line
		}
		text = strings.Join(lines, "\n")
	}
	return displayProse(text)
}

// displayProse drops control characters from text that is written as text: a
// model's answer, a summary. What follows an escape character is then only
// characters.
func displayProse(text string) string {
	if strings.IndexFunc(text, isControl) < 0 {
		return text
	}
	return strings.Map(func(r rune) rune {
		if isControl(r) {
			return -1
		}
		return r
	}, text)
}

func isControl(r rune) bool {
	return r < 0x20 && r != '\n' && r != '\t' || r >= 0x7f && r < 0xa0
}

// displayForApproval shows what would otherwise be invisible. Someone deciding
// whether to allow a command must not be shown a different one, and control
// characters and direction overrides are how the two are made to differ.
func displayForApproval(text string) string {
	hidden := func(r rune) bool {
		return isControl(r) || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == 0x200e || r == 0x200f || r >= 0x200b && r <= 0x200d || r == 0xfeff
	}
	if strings.IndexFunc(text, hidden) < 0 {
		return text
	}
	var b strings.Builder
	for _, r := range text {
		if hidden(r) {
			fmt.Fprintf(&b, "<U+%04X>", r)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// toolOutputKept bounds what the transcript holds of one tool result. The
// whole of it is in the session log and in the artifact the agent was given.
const toolOutputKept = 64 << 10

// keepEnds shortens text to its beginning and its end, on line boundaries,
// and says how much is missing. A build prints its command first and its
// error last.
func keepEnds(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	head := text[:limit/4]
	if at := strings.LastIndexByte(head, '\n'); at > 0 {
		head = head[:at]
	}
	tail := keepEnd(text, limit-limit/4)
	missing := text[len(head) : len(text)-len(tail)]
	return head + fmt.Sprintf("\n… %d lines not shown …\n", max(1, strings.Count(strings.Trim(missing, "\n"), "\n")+1)) + tail
}

// keepEnd is the last part of text, starting at a line.
func keepEnd(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	tail := text[len(text)-limit:]
	if at := strings.IndexByte(tail, '\n'); at >= 0 && at < len(tail)-1 {
		return tail[at+1:]
	}
	return strings.ToValidUTF8(tail, "")
}
