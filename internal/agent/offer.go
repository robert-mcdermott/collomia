package agent

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/robert-mcdermott/collomia/internal/shell"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// longConversation is how many messages make a conversation one that is worth
// keeping notes on.
const longConversation = 40

// toolOffered reports whether an available tool is worth describing to the
// model now. Every definition is sent with every request and is one more thing
// to choose between, so tools that have nothing to act on wait until they do.
//
// This is about attention, not authority: toolAvailable decides what may run,
// and a tool that is available runs if the model calls it unprompted. Each
// condition turns from false to true at most once in a session, because the
// definitions come first in a request and changing them discards whatever the
// provider had cached.
func (a *Agent) toolOffered(tool tools.Tool, plan bool) bool {
	name := tool.Definition().Name
	a.mu.RLock()
	named, graph := a.allowedTools[name], a.goalGraph != nil || a.graphWorker
	a.mu.RUnlock()
	if named || graph || !a.lean() {
		return true
	}
	switch name {
	case "process_output", "stop_process", "list_processes", "send_input":
		return a.startedProcess()
	case "read_session", "search_session", "read_task_context", "update_task_context":
		return a.keepsNotes()
	case "inspect_environment":
		// A command answers this better, where commands may run.
		return plan
	case "git_status", "git_diff", "git_log", "git_blame", "git_branch":
		// The same, where the shell analysis lets git commands that only read
		// run without asking.
		return a.inRepository() && (plan || !shell.ClassifiesReadOnly())
	case "git_commit":
		return a.inRepository()
	}
	return true
}

// startedProcess reports whether the session has started a background process.
func (a *Agent) startedProcess() bool {
	tool, _ := a.registry.Get("list_processes")
	list, ok := tool.(tools.ListProcessesTool)
	return !ok || list.Manager == nil || len(list.Manager.Snapshot()) > 0
}

// keepsNotes reports whether the conversation is long enough that part of it
// may be, or already is, out of the model's sight.
func (a *Agent) keepsNotes() bool {
	estimated, window := a.ContextEstimate()
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.notesOffered {
		a.notesOffered = len(a.messages) >= longConversation || window > 0 && estimated > window*2/5 ||
			len(a.messages) > 0 && strings.HasPrefix(a.messages[0].Content, "[Context summary")
	}
	return a.notesOffered
}

// inRepository reports whether the workspace is in a Git repository.
func (a *Agent) inRepository() bool {
	for dir := a.workspace; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		if dir == "" || filepath.Dir(dir) == dir {
			return false
		}
	}
}
