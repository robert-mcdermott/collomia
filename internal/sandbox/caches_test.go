package sandbox

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func cacheHome(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("tool caches are granted on macOS and Linux only")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, name := range []string{"XDG_CACHE_HOME", "GOCACHE", "GOMODCACHE", "GOPATH"} {
		t.Setenv(name, "")
	}
	return home
}

func TestToolCacheRootsAreCachesAndNothingElse(t *testing.T) {
	home := cacheHome(t)
	roots := ToolCacheRoots()
	want := []string{".cache", ".npm", filepath.Join(".cargo", "registry"), filepath.Join(".cargo", "git"), filepath.Join("go", "pkg", "mod")}
	if runtime.GOOS == "darwin" {
		want = append(want, filepath.Join("Library", "Caches"))
	}
	for _, name := range want {
		if !slices.Contains(roots, filepath.Join(home, name)) {
			t.Errorf("%s is not granted: %v", name, roots)
		}
	}
	if len(roots) != len(want) {
		t.Errorf("unexpected roots: %v", roots)
	}
	// A writable directory of programs on PATH would let a sandboxed command
	// plant something the user later runs outside the sandbox.
	for _, root := range roots {
		for _, forbidden := range []string{filepath.Join(".cargo", "bin"), filepath.Join("go", "bin"), filepath.Join(".local", "bin"), ".ssh", ".config"} {
			target := filepath.Join(home, forbidden)
			if root == target || strings.HasPrefix(target+string(filepath.Separator), root+string(filepath.Separator)) {
				t.Errorf("granting %s makes %s writable", root, forbidden)
			}
		}
	}
}

func TestToolCacheRootsFollowTheToolsOwnVariables(t *testing.T) {
	home := cacheHome(t)
	elsewhere := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(elsewhere, "xdg"))
	t.Setenv("GOCACHE", filepath.Join(elsewhere, "gocache"))
	t.Setenv("GOPATH", filepath.Join(elsewhere, "gopath")+string(filepath.ListSeparator)+filepath.Join(elsewhere, "second"))
	roots := ToolCacheRoots()
	for _, want := range []string{filepath.Join(elsewhere, "xdg"), filepath.Join(elsewhere, "gocache"), filepath.Join(elsewhere, "gopath", "pkg", "mod")} {
		if !slices.Contains(roots, want) {
			t.Errorf("%s is not granted: %v", want, roots)
		}
	}
	if slices.Contains(roots, filepath.Join(home, "go", "pkg", "mod")) {
		t.Errorf("GOPATH was set, so the default module cache should not be granted: %v", roots)
	}
	t.Setenv("GOMODCACHE", filepath.Join(elsewhere, "mods"))
	if roots := ToolCacheRoots(); !slices.Contains(roots, filepath.Join(elsewhere, "mods")) || slices.Contains(roots, filepath.Join(elsewhere, "gopath", "pkg", "mod")) {
		t.Errorf("GOMODCACHE should win over GOPATH: %v", roots)
	}
}

// An environment variable names a "cache". It must not be able to name the
// home directory, something above it, the filesystem root, or a relative
// path, any of which would hand a sandboxed command far more than a cache.
func TestToolCacheRootsRefuseAVariableThatIsNotACache(t *testing.T) {
	home := cacheHome(t)
	for _, value := range []string{home, filepath.Dir(home), string(filepath.Separator), home + string(filepath.Separator), "relative/cache", "."} {
		t.Setenv("XDG_CACHE_HOME", value)
		t.Setenv("GOCACHE", value)
		t.Setenv("GOMODCACHE", value)
		for _, root := range ToolCacheRoots() {
			if !filepath.IsAbs(root) || root == home || root == string(filepath.Separator) || strings.HasPrefix(home+string(filepath.Separator), root+string(filepath.Separator)) {
				t.Errorf("with a cache variable set to %q, %q became writable", value, root)
			}
		}
	}
}

func TestCreateToolCachesMakesWhatIsNeededAndNoMore(t *testing.T) {
	home := cacheHome(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	explicit := filepath.Join(t.TempDir(), "go-build")
	t.Setenv("GOCACHE", explicit)
	CreateToolCaches()
	cache := filepath.Join(home, ".cache")
	if runtime.GOOS == "darwin" {
		cache = filepath.Join(home, "Library", "Caches")
	}
	for _, want := range []string{cache, filepath.Join(home, "go", "pkg", "mod"), explicit} {
		if info, err := os.Stat(want); err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
			t.Errorf("%s: %v %v", want, info, err)
		}
	}
	for _, unwanted := range []string{".npm", ".cargo"} {
		if _, err := os.Stat(filepath.Join(home, unwanted)); err == nil {
			t.Errorf("%s was made although its tool is not installed", unwanted)
		}
	}
}
