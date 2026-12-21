package app

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"
)

// Work reaches outside its folder and gets a scratch directory of its own;
// Developer does neither, and switching profile switches both.
func TestWorkProfileTurnsOnReachAndScratch(t *testing.T) {
	home := isolateGlobalFiles(t)
	workspace := t.TempDir()
	runtime, err := New(t.Context(), Options{Workspace: workspace, TaskMode: "work"})
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	guard := runtime.Registry.Guard()
	if !runtime.ReadsAnywhere() || !guard.ReadsAnywhere() || !runtime.Permissions.OutsideReads() {
		t.Fatal("a Work session does not read outside its workspace")
	}
	scratchRoot, _ := filepath.EvalSymlinks(filepath.Join(home, ".collomia", "scratch"))
	roots := guard.WriteRoots()
	if len(roots) != 1 || filepath.Dir(roots[0]) != scratchRoot {
		t.Fatalf("scratch directory not under %s: %v", scratchRoot, roots)
	}
	info, err := os.Stat(roots[0])
	if err != nil || !info.IsDir() {
		t.Fatalf("scratch directory missing: %v %v", info, err)
	}
	// Windows has no permission bits to read back: access there is the
	// profile directory's ACL, which the folder inherits.
	if goruntime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Fatalf("scratch directory is not private: %v", info.Mode().Perm())
	}
	if granted := runtime.Permissions.GrantedFolders(); len(granted) != 1 || granted[0] != roots[0] {
		t.Fatalf("the scratch directory is not writable without a prompt: %v", granted)
	}
	if entries, _ := os.ReadDir(workspace); len(entries) != 0 {
		t.Fatalf("starting Work left something in the folder: %v", entries)
	}
	// A folder allowed in the approval dialog reaches the file tools.
	allowed := t.TempDir()
	action, err := runtime.Registry.Assess("write_file", []byte(`{"path":`+quote(filepath.Join(allowed, "out.txt"))+`,"content":"x"}`))
	if err != nil || !action.Outside {
		t.Fatalf("an outside write should assess as outside, not fail: outside=%v err=%v", action.Outside, err)
	}
	if _, decision := runtime.Permissions.Evaluate("write_file", action); decision != "prompt" {
		t.Fatalf("an outside write got %q", decision)
	}

	// A real file in another folder, named by a path that is absolute on
	// every platform: "/etc/hosts" has no drive letter on Windows, so there
	// it is a path inside the workspace.
	elsewhere := filepath.Join(allowed, "elsewhere.txt")
	if err := os.WriteFile(elsewhere, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if read, err := runtime.Registry.Assess("read_file", []byte(`{"path":`+quote(elsewhere)+`}`)); err != nil || !read.Outside {
		t.Fatalf("Work should resolve an outside read and mark it outside: outside=%v err=%v", read.Outside, err)
	}

	if err := runtime.SetTaskMode("developer"); err != nil {
		t.Fatal(err)
	}
	if runtime.ReadsAnywhere() || guard.ReadsAnywhere() || runtime.Permissions.OutsideReads() {
		t.Fatal("Developer reads outside its workspace")
	}
	if _, err := runtime.Registry.Assess("read_file", []byte(`{"path":`+quote(elsewhere)+`}`)); err == nil {
		t.Fatal("Developer resolved a path outside the workspace")
	}
	if err := runtime.SetTaskMode("work"); err != nil {
		t.Fatal(err)
	}
	if again := guard.WriteRoots(); len(again) != 1 || again[0] != roots[0] {
		t.Fatalf("returning to Work made a second scratch directory: %v", again)
	}
}

// permissions.work_reach "workspace" and a sandbox that confines reads both
// keep Work in its folder, with no scratch directory outside it.
func TestWorkReachCanBeTurnedOff(t *testing.T) {
	for name, permissions := range map[string]string{
		"work_reach":    `"work_reach":"workspace"`,
		"sandbox reads": `"sandbox_allow_read_outside_workspace":false`,
		"hardened":      `"preset":"hardened"`,
	} {
		home := isolateGlobalFiles(t)
		config := `{"default_provider":"ollama","default_model":"qwen3-coder","providers":{"ollama":{"type":"openai-compatible","base_url":"http://127.0.0.1:11434/v1","model":"qwen3-coder","context_window":32768,"max_tokens":8192}},"permissions":{` + permissions + `}}`
		writeGlobalConfig(t, home, config)
		runtime, err := New(t.Context(), Options{Workspace: t.TempDir(), TaskMode: "work"})
		if err != nil {
			if name == "hardened" && strings.Contains(err.Error(), "sandbox") {
				continue // no enforcing sandbox on this machine
			}
			t.Fatalf("%s: %v", name, err)
		}
		if runtime.ReadsAnywhere() || runtime.Registry.Guard().ReadsAnywhere() || runtime.Permissions.OutsideReads() {
			t.Errorf("%s: Work still reads outside its workspace", name)
		}
		if roots := runtime.Registry.Guard().WriteRoots(); len(roots) != 0 {
			t.Errorf("%s: a scratch directory was made outside the workspace: %v", name, roots)
		}
		runtime.Close()
	}
}

func quote(value string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(value, `\`, `\\`), `"`, `\"`) + `"`
}

// Two sessions started in the same second each get a scratch directory of
// their own, and directories nothing has written for a month are removed.
func TestScratchDirectoriesAreSeparateAndPruned(t *testing.T) {
	home := isolateGlobalFiles(t)
	root := filepath.Join(home, ".collomia", "scratch")
	stale, recent, staleWithNewFile := filepath.Join(root, "stale"), filepath.Join(root, "recent"), filepath.Join(root, "stale-dir-new-file")
	for _, dir := range []string{stale, recent, staleWithNewFile} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "helper.py"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-45 * 24 * time.Hour)
	for _, path := range []string{filepath.Join(stale, "helper.py"), stale, staleWithNewFile} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	keep := filepath.Join(root, "notes.txt") // a stray file is left alone
	if err := os.WriteFile(keep, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(keep, old, old); err != nil {
		t.Fatal(err)
	}

	first, err := New(t.Context(), Options{Workspace: t.TempDir(), TaskMode: "work", Ephemeral: true})
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := New(t.Context(), Options{Workspace: t.TempDir(), TaskMode: "work", Ephemeral: true})
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	a, b := first.Registry.Guard().WriteRoots(), second.Registry.Guard().WriteRoots()
	if len(a) != 1 || len(b) != 1 || a[0] == b[0] {
		t.Fatalf("two sessions share a scratch directory: %v %v", a, b)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("a scratch directory untouched for 45 days was kept: %v", err)
	}
	for _, path := range []string{recent, staleWithNewFile, keep} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s should have been left alone: %v", filepath.Base(path), err)
		}
	}
}
