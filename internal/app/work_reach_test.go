package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if info, err := os.Stat(roots[0]); err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Fatalf("scratch directory missing or not private: %v %v", info, err)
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

	if err := runtime.SetTaskMode("developer"); err != nil {
		t.Fatal(err)
	}
	if runtime.ReadsAnywhere() || guard.ReadsAnywhere() || runtime.Permissions.OutsideReads() {
		t.Fatal("Developer reads outside its workspace")
	}
	if _, err := runtime.Registry.Assess("read_file", []byte(`{"path":"/etc/hosts"}`)); err == nil {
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
