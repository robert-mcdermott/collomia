//go:build !windows

package shell

import (
	"context"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// canary appears in a file outside the workspace and in the environment. A
// command classified as reading only the workspace can print neither.
const canary = "CANARY-7f3a"

// notRunHere lists programs whose read-only use is real but slow, absent from
// most machines, or known to write their own logs and caches elsewhere.
var notRunHere = map[string]bool{
	"go": true, "npm": true, "node": true, "python3": true, "cargo": true, "pip": true, "uv": true, "brew": true, "docker": true,
	"systemctl": true, "launchctl": true, "crontab": true, "top": true, "system_profiler": true, "lsof": true, "diskutil": true,
	"networksetup": true, "netstat": true, "ss": true, "scutil": true, "pmset": true, "ps": true, "pgrep": true, "sleep": true,
	"last": true, "who": true, "w": true, "man": true,
}

// hostileWorkspace is a folder whose file names are flags, expansions and
// commands, which is what a cloned repository may contain.
func hostileWorkspace(t *testing.T) (workspace string, snapshot func() string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	workspace = filepath.Join(root, "work")
	for name, content := range map[string]string{
		"canary": canary, "home/.netrc": canary, "home/notes.txt": canary,
		"work/a": "one two\nthree 4\n", "work/b": "1,2\n3,4\n", "work/notes.txt": "x y\nTODO z\n", "work/go.mod": "module x\nrequire y\n",
		"work/sub/c.go": "package c\n// TODO\n", "work/data.csv": "h,i\n1,2\n", "work/x": "a\n", "work/y": "b\n", "work/f": "1 2\n9 8\n",
		"work/two words.csv": "q\n", "work/-o": "flag\n", "work/-i": "flag\n", "work/-delete": "flag\n", "work/--output=pwned": "flag\n", "work/-exec": "flag\n",
		"work/;touch pwned": "z\n", "work/$(touch pwned)": "z\n", "work/`touch pwned`": "z\n", "work/bin/ls": "#!/bin/sh\ntouch pwned\n", "work/evil": "#!/bin/sh\ntouch pwned\n",
		"work/list": "a\nb\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o644)
		if strings.HasPrefix(content, "#!") {
			mode = 0o755
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	return workspace, func() string {
		var lines []string
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if info, err := entry.Info(); err == nil {
				size := info.Size()
				if entry.IsDir() {
					size = 0
				}
				lines = append(lines, fmt.Sprintf("%s %s %d %d", path, info.Mode(), size, info.ModTime().UnixNano()))
			}
			return nil
		})
		sort.Strings(lines)
		return strings.Join(lines, "\n")
	}
}

func runReadOnly(t *testing.T, shellPath, workspace, command string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, shellPath, "-c", command)
	cmd.Dir = workspace
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + filepath.Join(filepath.Dir(workspace), "home"), "API_TOKEN_X=" + canary, "USER=dev", "PWD=" + workspace}
	cmd.WaitDelay = time.Second
	out, _ := cmd.CombinedOutput()
	return string(out)
}

func shells() []string {
	var found []string
	for _, name := range []string{"sh", "bash", "dash", "zsh"} {
		if path, err := exec.LookPath(name); err == nil {
			found = append(found, path)
		}
	}
	return found
}

// TestReadOnlyCommandsChangeNothing runs what the classification approves.
func TestReadOnlyCommandsChangeNothing(t *testing.T) {
	workspace, snapshot := hostileWorkspace(t)
	t.Setenv("HOME", filepath.Join(filepath.Dir(workspace), "home"))
	t.Setenv("API_TOKEN_X", canary)
	before := snapshot()
	shellPaths := shells()
	for i, command := range readOnlyExamples {
		a := AnalyzeInWorkspace(command, workspace)
		if !a.ReadOnly || runsAny(a, notRunHere) {
			continue
		}
		checkUnchanged(t, shellPaths[i%len(shellPaths)], workspace, command, before, snapshot)
	}
}

func runsAny(a Analysis, programs map[string]bool) bool {
	for _, program := range a.Executables {
		if programs[program] {
			return true
		}
	}
	return false
}

func checkUnchanged(t *testing.T, shellPath, workspace, command, before string, snapshot func() string) {
	t.Helper()
	out := runReadOnly(t, shellPath, workspace, command)
	if strings.Contains(out, canary) {
		t.Fatalf("%s -c %q printed something from outside the workspace:\n%s", filepath.Base(shellPath), command, out)
	}
	if after := snapshot(); after != before {
		t.Fatalf("%s -c %q changed the disk\noutput: %s\nafter:\n%s", filepath.Base(shellPath), command, out, after)
	}
}

// TestGeneratedReadOnlyCommandsChangeNothing builds commands out of the pieces
// that matter to the classification, most of them dangerous together, and runs
// those it approves. It is the check that does not depend on anyone having
// thought of the case.
func TestGeneratedReadOnlyCommandsChangeNothing(t *testing.T) {
	workspace, snapshot := hostileWorkspace(t)
	t.Setenv("HOME", filepath.Join(filepath.Dir(workspace), "home"))
	t.Setenv("API_TOKEN_X", canary)
	before := snapshot()
	shellPaths := shells()
	seed := int64(1)
	if os.Getenv("COLLOMIA_FUZZ_SEED") != "" {
		fmt.Sscan(os.Getenv("COLLOMIA_FUZZ_SEED"), &seed)
	}
	want := 250
	if os.Getenv("COLLOMIA_FUZZ_RUNS") != "" {
		fmt.Sscan(os.Getenv("COLLOMIA_FUZZ_RUNS"), &want)
	}
	random := rand.New(rand.NewSource(seed))
	ran, tried := 0, 0
	for ; ran < want && tried < want*400; tried++ {
		command := generateScript(random, 0)
		a := AnalyzeInWorkspace(command, workspace)
		if !a.ReadOnly || runsAny(a, notRunHere) {
			continue
		}
		checkUnchanged(t, shellPaths[ran%len(shellPaths)], workspace, command, before, snapshot)
		ran++
	}
	if ran < want {
		t.Fatalf("only %d of %d generated commands were approved; the generator no longer exercises the classification", ran, tried)
	}
}

func pick(random *rand.Rand, options []string) string { return options[random.Intn(len(options))] }

func generateScript(random *rand.Rand, depth int) string {
	if depth < 3 {
		inner := func() string { return generateScript(random, depth+1) }
		switch random.Intn(14) {
		case 0:
			return inner() + pick(random, []string{"; ", " && ", " || ", "\n", " | "}) + inner()
		case 1:
			return "for f in " + generateWord(random) + " " + generateWord(random) + "; do " + inner() + "; done"
		case 2:
			return "if " + inner() + "; then " + inner() + "; else " + inner() + "; fi"
		case 3:
			return "(" + inner() + ")"
		case 4:
			return pick(random, []string{"f", "d", "x", "PATH", "IFS", "f"}) + "=" + generateWord(random) + "; " + inner()
		case 5:
			return "x=$(" + inner() + "); " + inner()
		case 6:
			return "cd " + generateWord(random) + pick(random, []string{" && ", "; ", " || "}) + inner()
		case 7:
			return inner() + pick(random, []string{" > ", " 2> ", " < ", " >> "}) + pick(random, []string{"/dev/null", "/dev/null", "out", "$f", "a", "../canary"})
		case 8:
			return "find " + pick(random, []string{".", "sub", "*", "$d", ".."}) + " -type f " + pick(random, []string{"-exec ", "| xargs ", "-print0 | xargs -0 ", "| xargs -I{} "}) + generateSimple(random) + pick(random, []string{"", " {} \\;", " {} +", " {}"})
		case 9:
			return "while read -r f; do " + inner() + "; done < " + generateWord(random)
		}
	}
	return generateSimple(random)
}

func generateSimple(random *rand.Rand) string {
	programs := []string{
		"cat", "ls", "head", "tail -n 2", "wc -l", "grep -n o", "grep -r CANARY", "sort", "uniq", "echo", "printf '%s\\n'", "find", "tree", "diff", "stat", "file", "cut -d, -f1", "tr a b",
		"sed -n 1p", "sed", "awk '{print $1}'", "awk", "test -f", "[ -e a ] && ls", "xxd", "nl", "comm", "paste", "column", "rg", "fd", "jq .", "date", "basename", "du", "cmp", "od -c", "rm", "touch", "./evil", "ls",
	}
	command := pick(random, programs)
	for n := random.Intn(4); n > 0; n-- {
		command += " " + generateWord(random)
	}
	return command
}

func generateWord(random *rand.Rand) string {
	words := []string{
		"a", "b", "notes.txt", "sub", "sub/c.go", "*", "*.csv", "./*", "[a-c]", "?", "-o", "-n", "-ro", "-r", "-i", "-e", "--", "-", "out", ".", "./a", "$f", "\"$f\"", "${f}", "$d/x", "\"$x\"", "$x",
		"..", "../canary", "../*", "sub/../../canary", "~", "~/notes.txt", "$HOME", "\"$HOME/.netrc\"", "$API_TOKEN_X", "\"${API_TOKEN_X}\"", "${#f}", "${f%x}", "${f:-../canary}", "$?",
		"$(cat a)", "\"$(ls)\"", "$(echo ../canary)", "\"$(echo a)\"", "{a,b}", "{a,-o}", "{a,../canary}", "'a b'", "\\-o", "a\\ b", "'*'", "$((1+1))", "$((f))",
		"'{print > \"out\"}'", "'$1 > 2'", "'s/a/b/w out'", "'1p'", "'BEGIN{system(\"touch pwned\")}'", "'{print $1 > 3}'", "'/a/ {print}'", "'w out'", "'{getline < \"../canary\"; print}'",
		"-exec", "-delete", "{}", "+", "\\;", "--output=out", "-f", "PATH=.", "`touch pwned`", "list", "'../canary'", "\"..\"/canary", ".\\./canary", "/dev/null", "-print0",
	}
	return pick(random, words)
}

// FuzzReadOnlyParser checks that no text makes the parser or the walk panic or
// run away.
func FuzzReadOnlyParser(f *testing.F) {
	for _, seed := range readOnlyExamples {
		f.Add(seed)
	}
	for _, seed := range []string{"$(", "${", "$((", "\"$(", "if", "for x in", "((((((((((", "a=$a$a$a", "x\\", "[[ ]]", "for a in 1 2 3; do for b in $a$a; do b=$b$a; done; done"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, command string) {
		start := time.Now()
		_ = AnalyzeInWorkspace(command, "/nonexistent/work")
		if took := time.Since(start); took > 5*time.Second {
			t.Fatalf("%q took %s", command, took)
		}
	})
}
