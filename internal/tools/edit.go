package tools

import (
	"errors"
	"fmt"
	"strings"
)

// replaceOnce replaces old with new in text, where old must occur exactly
// once. When it does not, the error says what is there instead: a model that
// is only told "not found" reads the whole file again or guesses.
func replaceOnce(text, old, new string) (string, error) {
	if old == "" {
		return "", errors.New("old_text must not be empty")
	}
	if old == new {
		return "", errors.New("old_text and new_text are the same, so there is nothing to change")
	}
	count := strings.Count(text, old)
	if count == 0 && strings.Contains(text, "\r\n") && !strings.Contains(old, "\r\n") {
		// The file has Windows line endings. They are not visible to the model
		// and are not its mistake, and the replacement should have them too.
		windows := strings.ReplaceAll(old, "\n", "\r\n")
		if strings.Contains(text, windows) {
			old, new = windows, strings.ReplaceAll(strings.ReplaceAll(new, "\r\n", "\n"), "\n", "\r\n")
			count = strings.Count(text, old)
		}
	}
	switch count {
	case 1:
		return strings.Replace(text, old, new, 1), nil
	case 0:
		return "", errors.New("old_text must match exactly once (found 0)" + nearMiss(text, old))
	default:
		return "", fmt.Errorf("old_text must match exactly once (found %d, at lines %s); include more of the surrounding lines so that it matches only the one to change", count, matchLines(text, old))
	}
}

func matchLines(text, old string) string {
	const show = 10
	var lines []string
	for from := 0; len(lines) < show; {
		at := strings.Index(text[from:], old)
		if at < 0 {
			return strings.Join(lines, ", ")
		}
		lines = append(lines, fmt.Sprint(1+strings.Count(text[:from+at], "\n")))
		from += at + len(old)
	}
	return strings.Join(lines, ", ") + " and more"
}

// nearMiss describes the place in text that old was most likely meant for.
func nearMiss(text, old string) string {
	have := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	want := strings.Split(strings.Trim(strings.ReplaceAll(old, "\r\n", "\n"), "\n"), "\n")
	squeezed := func(line string) string { return strings.Join(strings.Fields(line), " ") }
	first := squeezed(want[0])
	if first == "" {
		return "; read the file again before editing it"
	}
	best, bestAt := 0, 0
	for i := range have {
		run := 0
		for run < len(want) && i+run < len(have) && squeezed(have[i+run]) == squeezed(want[run]) {
			run++
		}
		if run > best {
			best, bestAt = run, i
		}
	}
	switch {
	case best == len(want):
		return fmt.Sprintf(". Lines %d-%d differ from it only in spaces or indentation. The file has:\n%s", bestAt+1, bestAt+best, excerpt(have, bestAt, best))
	case best > 0:
		at := bestAt + best
		found := "the end of the file"
		if at < len(have) {
			found = fmt.Sprintf("%q", clipLine(have[at], 0, 0))
		}
		return fmt.Sprintf(". It matches from line %d, but where old_text goes on with %q, line %d is %s", bestAt+1, clipLine(want[best], 0, 0), at+1, found)
	}
	for i, line := range have {
		if len(first) >= 8 && strings.Contains(squeezed(line), first) {
			return fmt.Sprintf(". Its first line is only part of line %d: %q", i+1, clipLine(line, 0, 0))
		}
	}
	return "; its first line is not in the file, so read the file again before editing it"
}

func excerpt(lines []string, from, count int) string {
	const show = 30
	out := strings.Join(lines[from:from+min(count, show)], "\n")
	if count > show {
		out += fmt.Sprintf("\n… %d more lines", count-show)
	}
	return out
}
