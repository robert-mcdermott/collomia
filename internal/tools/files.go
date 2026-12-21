package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/robert-mcdermott/collomia/internal/diffmodel"
	"github.com/robert-mcdermott/collomia/internal/provider"
)

const maxReadBytes = 1024 * 1024

func readFileDefinition() json.RawMessage {
	return schema(`{"type":"object","properties":{"path":{"type":"string","description":"Workspace-relative or absolute file path"},"offset":{"type":"integer","minimum":1,"description":"First 1-based line to return"},"limit":{"type":"integer","minimum":1,"maximum":5000}},"required":["path"],"additionalProperties":false}`)
}

type ReadFileTool struct{ Guard *PathGuard }

func (t ReadFileTool) Definition() provider.ToolDefinition {
	return provider.ToolDefinition{Name: "read_file", Description: "Read a UTF-8 text file with line numbers. Use offset and limit for large files; the 1 MiB output cap applies to each page, not to the input file. Follow the returned next offset when a page is limited. A single returned line must fit within 1 MiB.", InputSchema: readFileDefinition()}
}
func (t ReadFileTool) Assess(raw json.RawMessage) (Action, error) {
	var a struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return Action{}, err
	}
	p, o, e := t.Guard.ResolveRead(a.Path)
	return Action{Risk: RiskRead, Summary: "read " + p, Outside: o, Paths: []string{p}}, e
}
func (t ReadFileTool) Execute(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Path   string `json:"path"`
		Offset int    `json:"offset"`
		Limit  int    `json:"limit"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", err
	}
	p, _, err := t.Guard.ResolveRead(a.Path)
	if err != nil {
		return "", err
	}
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if a.Offset < 1 {
		a.Offset = 1
	}
	if a.Limit <= 0 {
		a.Limit = 400
	}
	if a.Limit > 5000 {
		a.Limit = 5000
	}
	return readFilePage(ctx, f, a.Offset, a.Limit)
}

type ListFilesTool struct{ Guard *PathGuard }

func (t ListFilesTool) Definition() provider.ToolDefinition {
	return provider.ToolDefinition{Name: "list_files", Description: "List a directory tree without invoking a shell. Hidden source files are included; VCS metadata, dependency trees, build output, caches, virtual environments, and Collomia session data are skipped.", InputSchema: schema(`{"type":"object","properties":{"path":{"type":"string"},"max_depth":{"type":"integer","minimum":1,"maximum":8}},"additionalProperties":false}`)}
}
func (t ListFilesTool) Assess(raw json.RawMessage) (Action, error) {
	var a struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return Action{}, err
	}
	p, o, e := t.Guard.ResolveRead(a.Path)
	return Action{Risk: RiskRead, Summary: "list " + p, Outside: o, Paths: []string{p}}, e
}
func (t ListFilesTool) Execute(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Path     string `json:"path"`
		MaxDepth int    `json:"max_depth"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", err
	}
	if a.MaxDepth <= 0 {
		a.MaxDepth = 3
	}
	root, _, err := t.Guard.ResolveRead(a.Path)
	if err != nil {
		return "", err
	}
	var lines []string
	full := errors.New("listing is full")
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			if p == root {
				return e
			}
			// One unreadable folder should not fail the listing of
			// everything beside it; a home directory always has some.
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if rel == "." {
			return nil
		}
		depth := len(strings.Split(rel, string(filepath.Separator)))
		if d.IsDir() && (skipGeneratedTree(d.Name()) || d.Name() == "sessions" && filepath.Base(filepath.Dir(p)) == ".collomia") {
			return filepath.SkipDir
		}
		if depth > a.MaxDepth {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		suffix := ""
		if d.IsDir() {
			suffix = "/"
		}
		lines = append(lines, filepath.ToSlash(rel)+suffix)
		if len(lines) >= 5000 {
			return full
		}
		return nil
	})
	if err != nil && !errors.Is(err, full) {
		return "", err
	}
	sort.Strings(lines)
	if err != nil {
		lines = append(lines, "(stopped at 5000 entries; there are more, so list a narrower path or a smaller max_depth)")
	}
	return strings.Join(lines, "\n"), nil
}

// GeneratedFolder reports a folder that tools make and fill, which searches
// and listings leave out.
func GeneratedFolder(name string) bool { return skipGeneratedTree(name) }

func skipGeneratedTree(name string) bool {
	switch name {
	case ".git", ".venv", "venv", ".uv-cache", ".pytest_cache", ".mypy_cache", ".ruff_cache", "__pycache__", "node_modules", "vendor", "dist", "build", "target":
		return true
	default:
		return false
	}
}

type WriteFileTool struct {
	Guard   *PathGuard
	Tracker *diffmodel.Tracker
}

func (t WriteFileTool) Definition() provider.ToolDefinition {
	return provider.ToolDefinition{Name: "write_file", Description: "Create or replace a text file. Parent directories are created. Prefer edit_file for focused changes to an existing file.", InputSchema: schema(`{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}},"required":["path","content"],"additionalProperties":false}`)}
}
func (t WriteFileTool) Assess(raw json.RawMessage) (Action, error) {
	var a struct{ Path, Content string }
	if err := decodeFileInput(raw, &a, "path", "content"); err != nil {
		return Action{}, err
	}
	p, o, e := t.Guard.ResolveWrite(a.Path)
	action := Action{Risk: RiskWrite, Summary: "write " + p, Outside: o, Paths: []string{p}}
	if e == nil {
		before := ""
		if data, readErr := os.ReadFile(p); readErr == nil {
			before = string(data)
		}
		action.Preview = diffmodel.Unified(displayName(t.Guard.Workspace, p), before, a.Content)
	}
	return action, e
}
func (t WriteFileTool) Execute(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct{ Path, Content string }
	if err := decodeFileInput(raw, &a, "path", "content"); err != nil {
		return "", err
	}
	target, _, err := t.Guard.MutationTarget(a.Path)
	if err != nil {
		return "", err
	}
	defer target.Close()
	p := target.Path()
	mode := os.FileMode(0o644)
	var before *string
	beforeMode := os.FileMode(0)
	if info, e := target.Stat(); e == nil {
		mode = info.Mode().Perm()
		beforeMode = mode
		data, readErr := target.ReadFile()
		if readErr != nil {
			return "", fmt.Errorf("read existing target before replacement: %w", readErr)
		}
		text := string(data)
		before = &text
	} else if !errors.Is(e, os.ErrNotExist) {
		return "", fmt.Errorf("inspect write target: %w", e)
	}
	if err = target.Replace([]byte(a.Content), mode); err != nil {
		return "", err
	}
	if t.Tracker != nil {
		after := a.Content
		// Record the mode the filesystem actually retained (Windows does not
		// preserve Unix permission bits), not merely the requested mode.
		info, statErr := target.Stat()
		if statErr != nil {
			return "", fmt.Errorf("inspect completed write for checkpoint: %w", statErr)
		}
		t.Tracker.RecordWithMode(p, "write", before, &after, beforeMode, info.Mode().Perm())
	}
	return fmt.Sprintf("wrote %d bytes to %s", len(a.Content), p), nil
}

func displayName(workspace, path string) string {
	if rel, err := filepath.Rel(workspace, path); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return path
}

type EditFileTool struct {
	Guard   *PathGuard
	Tracker *diffmodel.Tracker
}

func (t EditFileTool) Definition() provider.ToolDefinition {
	return provider.ToolDefinition{Name: "edit_file", Description: "Replace one exact, unique text fragment in a workspace file. Keep scratch files inside the workspace (for example under .collomia-tmp/); OS command-sandbox access to /tmp does not grant this file tool access there. The operation fails if old_text is missing or appears more than once, preventing ambiguous edits.", InputSchema: schema(`{"type":"object","properties":{"path":{"type":"string"},"old_text":{"type":"string"},"new_text":{"type":"string"}},"required":["path","old_text","new_text"],"additionalProperties":false}`)}
}
func (t EditFileTool) Assess(raw json.RawMessage) (Action, error) {
	var a struct {
		Path string `json:"path"`
		Old  string `json:"old_text"`
		New  string `json:"new_text"`
	}
	if err := decodeFileInput(raw, &a, "path", "old_text", "new_text"); err != nil {
		return Action{}, err
	}
	p, o, e := t.Guard.ResolveWrite(a.Path)
	action := Action{Risk: RiskWrite, Summary: "edit " + p, Outside: o, Paths: []string{p}}
	if e == nil {
		if data, readErr := os.ReadFile(p); readErr == nil {
			if updated, replaceErr := replaceOnce(string(data), a.Old, a.New); replaceErr == nil {
				action.Preview = diffmodel.Unified(displayName(t.Guard.Workspace, p), string(data), updated)
			}
		}
	}
	return action, e
}
func (t EditFileTool) Execute(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Path string `json:"path"`
		Old  string `json:"old_text"`
		New  string `json:"new_text"`
	}
	if err := decodeFileInput(raw, &a, "path", "old_text", "new_text"); err != nil {
		return "", err
	}
	target, _, err := t.Guard.MutationTarget(a.Path)
	if err != nil {
		return "", err
	}
	defer target.Close()
	p := target.Path()
	data, err := target.ReadFile()
	if err != nil {
		return "", err
	}
	updated, err := replaceOnce(string(data), a.Old, a.New)
	if err != nil {
		return "", err
	}
	info, err := target.Stat()
	if err != nil {
		return "", err
	}
	if err = target.Replace([]byte(updated), info.Mode().Perm()); err != nil {
		return "", err
	}
	if t.Tracker != nil {
		before := string(data)
		t.Tracker.RecordWithMode(p, "edit", &before, &updated, info.Mode().Perm(), info.Mode().Perm())
	}
	return fmt.Sprintf("edited %s", p), nil
}
