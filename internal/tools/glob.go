package tools

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// fileGlob matches files by name or, when the pattern has a slash, by path.
type fileGlob struct {
	re     *regexp.Regexp
	byPath bool
}

// compileFileGlob understands what people and models write: *.go, **/*.go,
// src/**/*.ts, *.{ts,tsx}, [a-z]*.md. A comma outside braces separates
// alternatives too.
func compileFileGlob(pattern string) (*fileGlob, error) {
	pattern = strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(pattern), `\`, "/"), "./")
	var out strings.Builder
	out.WriteString("^(?:")
	depth := 0
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '*':
			if strings.HasPrefix(pattern[i:], "**/") {
				out.WriteString("(?:.*/)?")
				i += 2
			} else if strings.HasPrefix(pattern[i:], "**") {
				out.WriteString(".*")
				i++
			} else {
				out.WriteString("[^/]*")
			}
		case '?':
			out.WriteString("[^/]")
		case '{':
			depth++
			out.WriteString("(?:")
		case '}':
			if depth == 0 {
				return nil, fmt.Errorf("file_glob %q closes a brace it did not open", pattern)
			}
			depth--
			out.WriteString(")")
		case ',':
			out.WriteString("|")
		case '[':
			end := strings.IndexByte(pattern[i+1:], ']')
			if end <= 0 {
				return nil, fmt.Errorf("file_glob %q has an unfinished [", pattern)
			}
			class := pattern[i+1 : i+1+end]
			if class[0] == '!' {
				class = "^" + class[1:]
			}
			out.WriteString("[" + strings.ReplaceAll(class, `\`, `\\`) + "]")
			i += end + 1
		default:
			out.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	if depth > 0 {
		return nil, fmt.Errorf("file_glob %q has an unfinished {", pattern)
	}
	out.WriteString(")$")
	re, err := regexp.Compile(out.String())
	if err != nil {
		return nil, fmt.Errorf("file_glob %q cannot be used: %w", pattern, err)
	}
	return &fileGlob{re: re, byPath: strings.Contains(pattern, "/")}, nil
}

// match takes the slash-separated paths a file may be known by.
func (g *fileGlob) match(paths ...string) bool {
	if g == nil {
		return true
	}
	for _, p := range paths {
		if !g.byPath {
			p = path.Base(p)
		}
		if g.re.MatchString(p) {
			return true
		}
	}
	return false
}
