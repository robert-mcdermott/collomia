package tools

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/secrets"
)

const (
	// maxSearchBytes is the largest file searched. Larger ones are data, and
	// a result says so.
	maxSearchBytes = 64 << 20
	// maxSearchLine is how much of a matching line is shown. One minified
	// file would otherwise fill the whole result.
	maxSearchLine = 400
)

type SearchFilesTool struct{ Guard *PathGuard }

func (t SearchFilesTool) Definition() provider.ToolDefinition {
	return provider.ToolDefinition{Name: "search_files", Description: "Search source text using a Go regular expression. Returns matching file paths, line numbers, and text without invoking grep; skips VCS metadata, dependencies, build output, caches, and virtual environments unless path names one. Says when it left something out.", InputSchema: schema(`{"type":"object","properties":{"pattern":{"type":"string"},"path":{"type":"string"},"file_glob":{"type":"string","description":"Optional file name or path pattern, such as *.go, src/**/*.ts or *.{ts,tsx}"},"max_results":{"type":"integer","minimum":1,"maximum":1000}},"required":["pattern"],"additionalProperties":false}`)}
}

func (t SearchFilesTool) Assess(raw json.RawMessage) (Action, error) {
	var a struct {
		Pattern string `json:"pattern"`
		Path    string `json:"path"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return Action{}, err
	}
	p, o, e := t.Guard.ResolveRead(a.Path)
	return Action{Risk: RiskRead, Summary: "search " + p + " for " + clipPattern(a.Pattern), Outside: o, Paths: []string{p}}, e
}

// fileSearch is one search and what it had to leave out. An answer of "no
// matches" is acted on, so it has to say when it is not the whole answer.
type fileSearch struct {
	re          *regexp.Regexp
	limit       int
	matches     []string
	searched    int
	folders     []string
	credentials int
	large       []string
	links       int
	unreadable  int
}

var errSearchFull = errors.New("enough matches")

func (t SearchFilesTool) Execute(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Pattern    string `json:"pattern"`
		Path       string `json:"path"`
		FileGlob   string `json:"file_glob"`
		MaxResults int    `json:"max_results"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", err
	}
	re, err := regexp.Compile(a.Pattern)
	if err != nil {
		return "", fmt.Errorf("pattern is not a valid Go regular expression (escape characters such as ( and { with a backslash to match them): %w", err)
	}
	var glob *fileGlob
	if strings.TrimSpace(a.FileGlob) != "" {
		if glob, err = compileFileGlob(a.FileGlob); err != nil {
			return "", err
		}
	}
	root, outsideRoot, err := t.Guard.ResolveRead(a.Path)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(root); err != nil {
		return "", err
	}
	if a.MaxResults <= 0 {
		a.MaxResults = 200
	}
	search := &fileSearch{re: re, limit: a.MaxResults}
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e != nil {
			search.unreadable++
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		fromRoot := slashRel(root, p)
		if d.IsDir() {
			// The folder that was asked for is searched whatever it is called.
			if p != root && skipGeneratedTree(d.Name()) {
				if d.Name() != ".git" {
					search.folders = append(search.folders, fromRoot)
				}
				return filepath.SkipDir
			}
			return nil
		}
		link := d.Type()&os.ModeSymlink != 0
		if !glob.match(fromRoot, slashRel(t.Guard.Workspace, p)) || !d.Type().IsRegular() && !link {
			return nil
		}
		real := p
		if link {
			resolved, outside, err := t.Guard.ResolveRead(p)
			if err != nil || outside && !outsideRoot {
				search.links++
				return nil
			}
			real = resolved
		}
		if outsideRoot && (secrets.Classify(p) != "" || secrets.Classify(real) != "") {
			// A search that starts outside the workspace was approved for
			// the folder it names, not for the key files it walks past.
			// read_file on one of them asks.
			search.credentials++
			return nil
		}
		shown := p
		if !outsideRoot {
			shown = slashRel(t.Guard.Workspace, p)
		}
		return search.file(ctx, p, filepath.ToSlash(shown))
	})
	if err != nil && !errors.Is(err, errSearchFull) {
		return "", err
	}
	return search.report(a.FileGlob, errors.Is(err, errSearchFull)), nil
}

func slashRel(base, p string) string {
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}

func (s *fileSearch) file(ctx context.Context, p, shown string) error {
	info, err := os.Stat(p)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	if info.Size() > maxSearchBytes {
		s.large = append(s.large, shown)
		return nil
	}
	f, err := os.Open(p)
	if err != nil {
		s.unreadable++
		return nil
	}
	defer f.Close()
	s.searched++
	lines := bufio.NewReaderSize(f, 64*1024)
	for number := 1; ; number++ {
		if number%4096 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		line, err := lines.ReadBytes('\n')
		if len(line) > 0 {
			line = trimLineEnd(line)
			if slices.Contains(line, 0) {
				// Not text.
				return nil
			}
			if at := s.re.FindIndex(line); at != nil {
				if len(s.matches) == s.limit {
					return errSearchFull
				}
				s.matches = append(s.matches, fmt.Sprintf("%s:%d:%s", shown, number, clipLine(string(line), at[0], at[1])))
			}
		}
		if err != nil {
			if err != io.EOF {
				s.unreadable++
			}
			return nil
		}
	}
}

func trimLineEnd(line []byte) []byte {
	if n := len(line); n > 0 && line[n-1] == '\n' {
		line = line[:n-1]
	}
	if n := len(line); n > 0 && line[n-1] == '\r' {
		line = line[:n-1]
	}
	return line
}

// clipLine shows the part of a long line around its match.
func clipLine(line string, start, end int) string {
	if len(line) <= maxSearchLine {
		return line
	}
	from := max(0, start-maxSearchLine/4)
	to := min(len(line), max(from+maxSearchLine, min(end, from+2*maxSearchLine)))
	for from > 0 && !utf8.RuneStart(line[from]) {
		from--
	}
	for to < len(line) && !utf8.RuneStart(line[to]) {
		to++
	}
	out := line[from:to]
	if from > 0 {
		out = "…" + out
	}
	if to < len(line) {
		out += fmt.Sprintf("… (line of %d characters)", len(line))
	}
	return out
}

func (s *fileSearch) report(glob string, full bool) string {
	var notes []string
	if full {
		notes = append(notes, fmt.Sprintf("stopped at %d matches; there are more, so narrow the pattern, path or file_glob to see them", s.limit))
	}
	if len(s.matches) == 0 && s.searched == 0 && glob != "" {
		notes = append(notes, fmt.Sprintf("no file matches file_glob %q", glob))
	}
	if len(s.large) > 0 {
		notes = append(notes, fmt.Sprintf("not searched, larger than %d MB: %s", maxSearchBytes>>20, someOf(s.large)))
	}
	if len(s.folders) > 0 && len(s.matches) == 0 {
		notes = append(notes, "not searched, usually generated or installed: "+someOf(s.folders)+"; give one as path to search it")
	}
	if s.credentials > 0 {
		notes = append(notes, fmt.Sprintf("%d credential file(s) were not searched; read_file asks before opening one", s.credentials))
	}
	if s.links > 0 {
		notes = append(notes, fmt.Sprintf("%d link(s) that lead outside the workspace were not followed", s.links))
	}
	if s.unreadable > 0 {
		notes = append(notes, fmt.Sprintf("%d file(s) or folder(s) could not be read", s.unreadable))
	}
	out := strings.Join(s.matches, "\n")
	if len(s.matches) == 0 {
		out = "(no matches)"
	}
	for _, note := range notes {
		out += "\n(" + note + ")"
	}
	return out
}

func someOf(names []string) string {
	const show = 5
	if len(names) <= show {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:show], ", "), len(names)-show)
}

// clipPattern is a pattern as a summary shows it.
func clipPattern(pattern string) string {
	if runes := []rune(pattern); len(runes) > 80 {
		pattern = string(runes[:80]) + "…"
	}
	return strconv.Quote(pattern)
}
