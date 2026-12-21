package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

const answer = `Some **bold words that go on for long enough to be wrapped somewhere in the middle** and a well-known, even-length, case.

- A list item that is long enough to need a second line, which belongs under its text.
  - A nested one that is also long enough to need a second line and maybe a third one.
- short

1. A numbered item that is long enough to need a second line under its own text too.

> A quotation that is long enough to need a second line, which keeps the bar beside it.

| Name | What it does | Notes |
| --- | --- | --- |
| alpha | first of the letters, described at some length | yes |

` + "```\na | b\n--- | ---\n```\n"

func TestAnswersLineUp(t *testing.T) {
	m := resized(t, newTestModel(t), 48, 40)
	got := ansi.Strip(m.renderMarkdown(answer))
	lines := strings.Split(got, "\n")
	for _, line := range lines {
		if width := ansi.StringWidth(line); width > 46 {
			t.Errorf("%d columns: %q", width, line)
		}
	}
	for first, second := range map[string]string{"• A list item": "  ", "  • A nested": "    ", "1. A numbered": "   ", "│ A quotation": "│ "} {
		found := false
		for i, line := range lines {
			if strings.HasPrefix(line, first) {
				found = true
				if next := lines[i+1]; !strings.HasPrefix(next, second) || strings.HasPrefix(strings.TrimPrefix(next, second), " ") {
					t.Errorf("under %q: %q", line, next)
				}
			}
		}
		if !found {
			t.Errorf("no line begins %q in\n%s", first, got)
		}
	}
	for i, line := range lines {
		if line == "even-" || strings.HasSuffix(line, " even-") && ansi.StringWidth(line) < 30 {
			t.Errorf("line %d is broken at a hyphen: %q", i, line)
		}
	}
	if !strings.Contains(got, "a | b") {
		t.Errorf("a fence was taken for a table:\n%s", got)
	}
	if t.Failed() {
		t.Log("\n" + got)
	}
}

func TestWrappedStylesStandOnTheirOwn(t *testing.T) {
	inTrueColor(t)
	m := resized(t, newTestModel(t), 48, 40)
	for _, line := range strings.Split(m.renderMarkdown(answer), "\n") {
		if sequences := graphicRendition.FindAllString(line, -1); len(sequences) > 0 {
			if last := sequences[len(sequences)-1]; last != "\x1b[0m" && last != "\x1b[m" {
				t.Errorf("a style is left on at the end of %q", line)
			}
		}
	}
}

func TestSelectingAWrappedListItemJoinsIt(t *testing.T) {
	m := chatOf(t, block{role: "assistant", content: answer})
	m = resized(t, m, 48, 60)
	view, _, _ := (&m).surface()
	var first, last int
	for i, line := range view.lines {
		switch plain := ansi.Strip(line); {
		case strings.HasPrefix(plain, "• A list"):
			first = i
		case strings.HasPrefix(plain, "  • A nested"):
			last = i - 1
		}
	}
	m.selection = selection{moved: true, anchor: cell{line: first}, head: cell{line: last, col: 48}, surface: tabChat}
	if got := m.selectedText(); got != "• A list item that is long enough to need a second line, which belongs under its text." {
		t.Fatalf("copied %q", got)
	}
}

func TestALineIsNotBrokenInsideAnOption(t *testing.T) {
	m := newTestModel(t)
	for width := 42; width < 70; width++ {
		m = resized(t, m, width, 40)
		for _, line := range strings.Split(ansi.Strip(m.renderMarkdown("Sizes were measured with `du -sk` and `ls --all` in a well-known folder, twice.")), "\n") {
			if strings.HasSuffix(line, " -") || strings.HasSuffix(line, "--") || strings.Contains(line, boundDash) {
				t.Fatalf("at %d columns: %q", width, line)
			}
		}
	}
}
