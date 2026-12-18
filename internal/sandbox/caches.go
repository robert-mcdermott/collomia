package sandbox

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ToolCacheRoots lists the per-user cache directories that ordinary
// toolchains write on every run: the platform cache directory, npm's, and the
// Go and Cargo download and build caches.
//
// Without them a sandboxed `go test`, `uv run` or `npm install` fails on its
// first write, and the agent spends requests discovering a workspace-local
// cache variable for each tool in turn.
//
// What granting them costs: a cache is trusted by the tool that reads it. A
// command inside the sandbox can replace a cached build object or package,
// and a later build outside the sandbox may use it. permissions.
// sandbox_tool_caches turns the grant off for anyone who would rather keep
// that boundary and pay for it in configuration.
//
// Only caches are listed. A directory that holds programs on PATH
// (~/.cargo/bin, ~/go/bin, ~/.local/bin) or configuration is never included,
// and neither is anything outside macOS and Linux: on Windows a writable root
// is granted by changing the directory's access-control list, which is not
// something to do to a user's cache directories by default.
func ToolCacheRoots() []string {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return nil
	}
	home = filepath.Clean(home)
	var roots []string
	seen := map[string]bool{}
	add := func(path string) {
		if path == "" || !filepath.IsAbs(path) {
			return
		}
		path = filepath.Clean(path)
		// An environment variable can point a "cache" anywhere. One that
		// names the home directory, a parent of it, or the filesystem root
		// would hand over far more than a cache.
		if path == home || path == string(filepath.Separator) || strings.HasPrefix(home+string(filepath.Separator), path+string(filepath.Separator)) {
			return
		}
		if !seen[path] {
			seen[path] = true
			roots = append(roots, path)
		}
	}
	if runtime.GOOS == "darwin" {
		add(filepath.Join(home, "Library", "Caches"))
	}
	if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
		add(xdg)
	}
	add(filepath.Join(home, ".cache"))
	add(filepath.Join(home, ".npm"))
	add(filepath.Join(home, ".cargo", "registry"))
	add(filepath.Join(home, ".cargo", "git"))
	add(os.Getenv("GOCACHE"))
	switch {
	case os.Getenv("GOMODCACHE") != "":
		add(os.Getenv("GOMODCACHE"))
	case os.Getenv("GOPATH") != "":
		if first := filepath.SplitList(os.Getenv("GOPATH")); len(first) > 0 {
			add(filepath.Join(first[0], "pkg", "mod"))
		}
	default:
		add(filepath.Join(home, "go", "pkg", "mod"))
	}
	return roots
}
