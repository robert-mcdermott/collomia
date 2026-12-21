package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFileGlob(t *testing.T) {
	for _, test := range []struct {
		pattern, path string
		want          bool
	}{
		{"*.go", "main.go", true}, {"*.go", "internal/tools/files.go", true}, {"*.go", "main.gob", false},
		{"**/*.go", "main.go", true}, {"**/*.go", "a/b/c.go", true}, {"**/*.go", "a/b/c.py", false},
		{"*.{ts,tsx}", "src/app.tsx", true}, {"*.{ts,tsx}", "src/app.js", false},
		{"src/**/*.ts", "src/a/b.ts", true}, {"src/**/*.ts", "src/b.ts", true}, {"src/**/*.ts", "lib/b.ts", false},
		{"./src/*.ts", "src/b.ts", true}, {"src/*.ts", "src/a/b.ts", false},
		{"[A-Z]*.md", "README.md", true}, {"[!A-Z]*.md", "README.md", false}, {"*.ts,*.js", "a.js", true},
		{"file(1).txt", "file(1).txt", true}, {"a?c", "abc", true}, {"src/**", "src/x/y.z", true},
	} {
		glob, err := compileFileGlob(test.pattern)
		if err != nil {
			t.Errorf("%s: %v", test.pattern, err)
		} else if got := glob.match(test.path); got != test.want {
			t.Errorf("%s matches %s: %v, want %v", test.pattern, test.path, got, test.want)
		}
	}
	for _, pattern := range []string{"*.{ts", "a}b", "[abc"} {
		if _, err := compileFileGlob(pattern); err == nil {
			t.Errorf("%s was accepted", pattern)
		}
	}
}

func searchFixture(t *testing.T, files map[string]string) (string, func(map[string]any) string) {
	t.Helper()
	workspace := t.TempDir()
	for name, body := range files {
		p := filepath.Join(workspace, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	guard, err := NewPathGuard(workspace, false)
	if err != nil {
		t.Fatal(err)
	}
	return workspace, func(args map[string]any) string {
		t.Helper()
		raw, _ := json.Marshal(args)
		out, err := SearchFilesTool{Guard: guard}.Execute(t.Context(), raw)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
}

func TestSearchSaysWhatItLeftOut(t *testing.T) {
	big := strings.Repeat("filler line\n", 200_000) + "needle at the end\n"
	workspace, search := searchFixture(t, map[string]string{
		"src/a.go": "one needle\ntwo needle\nthree needle\r\n", "build/out.txt": "generated needle\n", "big.log": big,
		"app.min.js": strings.Repeat("x", 9000) + "minified" + strings.Repeat("y", 9000),
	})
	if out := search(map[string]any{"pattern": "at the end"}); !strings.HasPrefix(out, "big.log:200001:needle at the end") {
		t.Errorf("a file of %d bytes was passed over: %s", len(big), out)
	}
	if out := search(map[string]any{"pattern": "needle", "file_glob": "**/*.go", "max_results": 2}); !strings.Contains(out, "src/a.go:2:two needle") || strings.Contains(out, "three") || !strings.Contains(out, "stopped at 2 matches") {
		t.Errorf("a full result: %s", out)
	}
	if out := search(map[string]any{"pattern": "needle", "file_glob": "**/*.go", "max_results": 3}); strings.Contains(out, "stopped") || strings.Contains(out, "\r") {
		t.Errorf("a result that is exactly complete: %q", out)
	}
	if out := search(map[string]any{"pattern": "generated needle"}); !strings.Contains(out, "(no matches)") || !strings.Contains(out, "build") {
		t.Errorf("nothing says build was skipped: %s", out)
	}
	if out := search(map[string]any{"pattern": "generated needle", "path": "build"}); !strings.Contains(out, "build/out.txt:1:") {
		t.Errorf("a skipped folder named as path: %s", out)
	}
	if out := search(map[string]any{"pattern": "needle", "file_glob": "*.rs"}); !strings.Contains(out, `no file matches file_glob "*.rs"`) {
		t.Errorf("a pattern that matches no file: %s", out)
	}
	if out := search(map[string]any{"pattern": "minified"}); len(out) > 1000 || !strings.Contains(out, "minified") || !strings.Contains(out, "line of 18008 characters") {
		t.Errorf("a very long line: %d bytes", len(out))
	}
	if runtime.GOOS == "windows" {
		return
	}
	outside := filepath.Join(t.TempDir(), "private.txt")
	if err := os.WriteFile(outside, []byte("private needle\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(workspace, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if out := search(map[string]any{"pattern": "private needle"}); strings.Contains(out, "link.txt") || !strings.Contains(out, "1 link(s)") {
		t.Errorf("a link out of the workspace: %s", out)
	}
}

func TestListingStopsWithANote(t *testing.T) {
	workspace := t.TempDir()
	for i := range 5001 {
		if err := os.WriteFile(filepath.Join(workspace, strings.Repeat("f", 1+i%50)+string(rune('a'+i%26))+strings.Repeat("0", i/1300)+itoa(i)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	guard, err := NewPathGuard(workspace, false)
	if err != nil {
		t.Fatal(err)
	}
	out, err := ListFilesTool{Guard: guard}.Execute(t.Context(), json.RawMessage(`{}`))
	if err != nil || strings.Count(out, "\n") != 5000 || !strings.Contains(out, "stopped at 5000 entries") {
		t.Fatalf("%d lines, err=%v", strings.Count(out, "\n"), err)
	}
}

func itoa(i int) string { raw, _ := json.Marshal(i); return string(raw) }

func TestReplaceOnceExplainsItself(t *testing.T) {
	text := "package a\n\nfunc one() {\n\treturn 1\n}\n\nfunc two() {\n\treturn 2\n}\n"
	for name, test := range map[string]struct {
		old  string
		want []string
	}{
		"several places":   {"\treturn", []string{"found 2, at lines 4, 8", "surrounding lines"}},
		"indentation":      {"func one() {\n    return 1\n}", []string{"Lines 3-5 differ from it only in spaces", "\treturn 1"}},
		"parts ways later": {"func two() {\n\treturn 3\n}", []string{"matches from line 7", `"\treturn 3"`, `line 8 is "\treturn 2"`}},
		"not there":        {"func three() {", []string{"found 0", "first line is not in the file"}},
		"part of a line":   {"unc one()  {", []string{"only part of line 3"}},
	} {
		_, err := replaceOnce(text, test.old, "x")
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		for _, want := range test.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q does not say %q", name, err, want)
			}
		}
	}
	windows := "one\r\ntwo\r\nthree\r\n"
	if got, err := replaceOnce(windows, "one\ntwo", "1\n2"); err != nil || got != "1\r\n2\r\nthree\r\n" {
		t.Errorf("Windows line endings: %q %v", got, err)
	}
	if _, err := replaceOnce(text, "package a", "package a"); err == nil {
		t.Error("an edit that changes nothing was accepted")
	}
}

func TestOutputBufferKeepsBothEnds(t *testing.T) {
	b := newOutputBuffer(100)
	for i := range 1000 {
		_, _ = b.Write([]byte("line " + itoa(i) + "\n"))
	}
	out := b.String()
	if !strings.HasPrefix(out, "line 0\n") || !strings.HasSuffix(out, "line 999\n") || !strings.Contains(out, "bytes omitted here") || len(out) > 200 {
		t.Fatalf("%q", out)
	}
	whole := newOutputBuffer(100)
	for _, part := range []string{strings.Repeat("a", 59), "bé", strings.Repeat("c", 38)} {
		_, _ = whole.Write([]byte(part))
	}
	if got := whole.String(); got != strings.Repeat("a", 59)+"bé"+strings.Repeat("c", 38) {
		t.Fatalf("output that fits was changed: %q", got)
	}
	recent := newRecentBuffer(80)
	_, _ = recent.Write([]byte(strings.Repeat("old ", 100)))
	before := recent.Written()
	_, _ = recent.Write([]byte("Name? "))
	if got := recent.since(before); got != "Name? " {
		t.Fatalf("since the last write: %q", got)
	}
}

func TestWritingIntoAFolderThatDoesNotExistYet(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	workspace, granted, other := filepath.Join(base, "ws"), filepath.Join(base, "granted"), filepath.Join(base, "other")
	for _, dir := range []string{workspace, granted, other} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	guard, err := NewPathGuard(workspace, false)
	if err != nil {
		t.Fatal(err)
	}
	guard.SetReadAnywhere(true)
	report := filepath.Join(base, "reports", "2026", "summary.md")
	args, _ := json.Marshal(map[string]any{"path": report, "content": "ok"})
	if _, err := (WriteFileTool{Guard: guard}).Execute(t.Context(), args); err != nil {
		t.Fatalf("an approved write into a new folder: %v", err)
	}
	guard.SetReadAnywhere(false)
	later := filepath.Join(base, "later", "sub")
	if root := guard.CreateWriteRoot(later); root != later {
		t.Fatalf("allowing a folder that does not exist: %q", root)
	}
	if _, _, err := guard.ResolveWrite(filepath.Join(later, "x.txt")); err != nil {
		t.Fatalf("the allowed folder is not writable: %v", err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	guard.AddWriteRoot(granted)
	if err := os.Symlink(other, filepath.Join(granted, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(workspace, "link")); err != nil {
		t.Fatal(err)
	}
	for _, through := range []string{granted, workspace} {
		if resolved, outside, err := guard.ResolveWrite(filepath.Join(through, "link", "new", "file")); err == nil {
			t.Errorf("a link followed by a new folder led out of %s: %s outside=%v", through, resolved, outside)
		}
	}
	if root := guard.CreateWriteRoot(filepath.Join(granted, "link", "new")); root != "" {
		t.Errorf("a folder behind a link was made writable: %s", root)
	}
	if err := os.Rename(granted, granted+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, granted); err != nil {
		t.Fatal(err)
	}
	for _, root := range guard.WriteRoots() {
		if root == granted {
			t.Error("a folder replaced by a link is still writable")
		}
	}
	command := RunCommandTool{Workspace: workspace, Guard: guard}
	if err := command.checkCommandSafety("ls"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(workspace, workspace+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, workspace); err != nil {
		t.Fatal(err)
	}
	if err := command.checkCommandSafety("ls"); err == nil {
		t.Error("a command would run where the workspace now points")
	}
}
