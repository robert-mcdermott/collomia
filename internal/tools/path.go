package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/robert-mcdermott/collomia/internal/safefile"
)

type PathGuard struct {
	Workspace    string
	AllowOutside bool
	// ReadRoots are directories outside the workspace whose contents may be
	// read but never written. They exist because Collomia itself tells the
	// model about files it then could not open: a loaded skill's own
	// documentation names its reference files, and refusing to read them makes
	// the agent look broken over material the user installed deliberately.
	//
	// This is a read allowance only. Writes resolve through MutationTarget,
	// which uses the strict path, so nothing here can be modified.
	ReadRoots []string
	// reach, when set, lets read-only tools resolve any path. Writes still
	// resolve through the strict path. It is shared by pointer so a tool
	// holding a copy of the guard sees a change of task profile.
	reach *atomic.Bool
	// writeRoots are directories outside the workspace that this session may
	// write: a scratch directory, and folders the user allowed for the
	// session. Shared by pointer, like reach.
	writeRoots  *rootSet
	workspaceID safefile.RootIdentity
}

// rootSet is a small concurrent set of directories.
type rootSet struct {
	mu    sync.RWMutex
	roots []string
}

func (s *rootSet) add(dir string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.roots {
		if existing == dir {
			return false
		}
	}
	s.roots = append(s.roots, dir)
	return true
}

func (s *rootSet) list() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]string(nil), s.roots...)
}

func (s *rootSet) contains(resolved string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, root := range s.roots {
		if within(root, resolved) {
			return true
		}
	}
	return false
}

// within reports whether resolved is root or lies beneath it.
func within(root, resolved string) bool {
	rel, err := filepath.Rel(root, resolved)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// AddWriteRoot lets this session write beneath a directory outside the
// workspace. The directory is resolved through symlinks now, and a request is
// checked against the real path it resolves to, so a link planted inside it
// later cannot widen the allowance. It reports the resolved directory, or ""
// when dir does not name one.
func (g *PathGuard) AddWriteRoot(dir string) string {
	if g == nil || g.writeRoots == nil || strings.TrimSpace(dir) == "" {
		return ""
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	if real, evalErr := filepath.EvalSymlinks(abs); evalErr == nil {
		abs = real
	}
	abs = filepath.Clean(abs)
	if info, statErr := os.Stat(abs); statErr != nil || !info.IsDir() {
		return ""
	}
	g.writeRoots.add(abs)
	return abs
}

// WriteRoots lists the directories outside the workspace this session may
// write. The command sandbox admits the same list.
func (g *PathGuard) WriteRoots() []string {
	if g == nil || g.writeRoots == nil {
		return nil
	}
	return g.writeRoots.list()
}

// ResolveWrite resolves the target of a file write. It is Resolve, except
// that a path outside the workspace resolves, marked outside, when it lies in
// a write root or when the session may reach outside its workspace.
//
// Resolving is not permission. The permission layer sees the action marked
// outside and asks about it unless the folder was allowed, which is the same
// division allow_outside_workspace has always used. Only the tools that write
// a file the user named call this; everything else stays on Resolve.
func (g *PathGuard) ResolveWrite(requested string) (resolved string, outside bool, err error) {
	return g.resolveKind(requested, false, true)
}

// SetReadAnywhere turns reading outside the workspace on or off for the
// read-only tools. It is how Work reaches /etc, a log directory or
// ~/Downloads without the user copying files into the workspace first. The
// permission layer still decides whether such a read needs asking about, and
// a credential store always does.
func (g *PathGuard) SetReadAnywhere(on bool) {
	if g != nil && g.reach != nil {
		g.reach.Store(on)
	}
}

// ReadsAnywhere reports whether read-only tools may resolve paths outside the
// workspace.
func (g *PathGuard) ReadsAnywhere() bool {
	return g != nil && g.reach != nil && g.reach.Load()
}

// MutationTarget resolves policy exactly as Resolve does, then anchors the
// resulting path to an os.Root-backed safe mutation target. Workspace paths
// cannot escape through a symlink swap between authorization and execution.
// Explicitly allowed outside paths are anchored to their resolved parent.
func (g *PathGuard) MutationTarget(requested string) (*safefile.Target, bool, error) {
	resolved, outside, err := g.ResolveWrite(requested)
	if err != nil {
		return nil, outside, err
	}
	root := g.Workspace
	if outside {
		root = filepath.Dir(resolved)
	}
	target, err := safefile.Open(root, resolved)
	if err != nil {
		return nil, outside, err
	}
	if !outside && g.workspaceID.Valid() {
		opened, identityErr := target.RootIdentity()
		if identityErr != nil || !g.workspaceID.Same(opened) {
			_ = target.Close()
			if identityErr != nil {
				return nil, outside, fmt.Errorf("verify workspace mutation root: %w", identityErr)
			}
			return nil, outside, fmt.Errorf("workspace mutation root changed since startup")
		}
	}
	return target, outside, nil
}

func NewPathGuard(workspace string, allowOutside bool) (*PathGuard, error) {
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err == nil {
		abs = real
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("workspace %s is not a directory", abs)
	}
	identity, err := safefile.CaptureRootIdentity(abs)
	if err != nil {
		return nil, fmt.Errorf("capture workspace mutation root: %w", err)
	}
	return &PathGuard{Workspace: filepath.Clean(abs), AllowOutside: allowOutside, workspaceID: identity, reach: new(atomic.Bool), writeRoots: &rootSet{}}, nil
}

// ResolveRead is Resolve plus the read-only roots. Only genuinely read-only
// tools may call it; every mutation path stays on Resolve.
func (g *PathGuard) ResolveRead(requested string) (resolved string, outside bool, err error) {
	return g.resolve(requested, true)
}

func (g *PathGuard) Resolve(requested string) (resolved string, outside bool, err error) {
	return g.resolve(requested, false)
}

// AddReadRoot registers a directory whose contents may be read. The path is
// resolved through symlinks at registration, so a link planted inside it later
// still cannot widen the allowance: containment is checked against the real
// path a request resolves to.
func (g *PathGuard) AddReadRoot(dir string) {
	if g == nil || strings.TrimSpace(dir) == "" {
		return
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return
	}
	if real, evalErr := filepath.EvalSymlinks(abs); evalErr == nil {
		abs = real
	}
	abs = filepath.Clean(abs)
	if info, statErr := os.Stat(abs); statErr != nil || !info.IsDir() {
		return
	}
	for _, existing := range g.ReadRoots {
		if existing == abs {
			return
		}
	}
	g.ReadRoots = append(g.ReadRoots, abs)
}

// readableOutside reports whether an already-symlink-resolved path lies inside
// a registered read root.
func (g *PathGuard) readableOutside(resolved string) bool {
	if g == nil {
		return false
	}
	for _, root := range g.ReadRoots {
		if within(root, resolved) {
			return true
		}
	}
	return false
}

func (g *PathGuard) resolve(requested string, read bool) (resolved string, outside bool, err error) {
	return g.resolveKind(requested, read, false)
}

func (g *PathGuard) resolveKind(requested string, read, write bool) (resolved string, outside bool, err error) {
	if requested == "" {
		requested = "."
	}
	if !filepath.IsAbs(requested) {
		requested = filepath.Join(g.Workspace, requested)
	}
	resolved, err = filepath.Abs(requested)
	if err != nil {
		return "", false, err
	}
	resolved = filepath.Clean(resolved)
	if real, evalErr := filepath.EvalSymlinks(resolved); evalErr == nil {
		resolved = real
	} else if os.IsNotExist(evalErr) {
		parent := filepath.Dir(resolved)
		if realParent, parentErr := filepath.EvalSymlinks(parent); parentErr == nil {
			resolved = filepath.Join(realParent, filepath.Base(resolved))
		}
	}
	rel, relErr := filepath.Rel(g.Workspace, resolved)
	if relErr != nil {
		return "", false, relErr
	}
	outside = rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel)
	if outside && !g.AllowOutside {
		if read && (g.ReadsAnywhere() || g.readableOutside(resolved)) {
			return resolved, true, nil
		}
		if g.writeRoots != nil && g.writeRoots.contains(resolved) && (read || write) {
			return resolved, true, nil
		}
		if write && g.ReadsAnywhere() {
			return resolved, true, nil
		}
		return "", true, fmt.Errorf("path %q is outside workspace %s; keep scratch files inside the workspace (for example under .collomia-tmp/) or set permissions.allow_outside_workspace to grant file-tool access; command-sandbox access to an OS temp directory does not grant file tools access there", requested, g.Workspace)
	}
	return resolved, outside, nil
}
