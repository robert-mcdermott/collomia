package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/robert-mcdermott/collomia/internal/diffmodel"
)

// chatDiffLines is how much of one change is shown in the chat. The rest is a
// keystroke away, there and in the diff view.
const chatDiffLines = 14

// quietTool reports a tool whose result says nothing that its row does not,
// unless something went wrong: what a file contains, or that it was written.
func quietTool(name string) bool {
	switch name {
	case "read_file", "list_files", "search_files", "write_file", "edit_file", "apply_patch", "format_file",
		"load_skill", "view_image", "web_fetch", "web_search", "update_plan", "read_tool_result":
		return true
	}
	return false
}

// settleResult fills in what is known once a call has finished: how long its
// output is, what it changed, and the short form of both for its row.
func settleResult(header, result *block, changes []diffmodel.FileDiff) {
	result.lines = strings.Count(result.content, "\n") + 1
	if result.failed {
		return
	}
	result.quiet = quietTool(result.tool)
	if len(changes) > 0 {
		added, deleted := 0, 0
		for _, change := range changes {
			a, d := diffCounts(change)
			added, deleted = added+a, deleted+d
		}
		result.diff, result.path = joinDiffs(changes), changes[0].Name
		if header != nil {
			header.note = fmt.Sprintf("+%d −%d", added, deleted)
		}
		return
	}
	if header != nil && (result.lines > toolCollapseThreshold || result.quiet && result.lines > 1) {
		header.note = fmt.Sprintf("%d lines", result.lines)
	}
}

// joinDiffs is the changes without the names, which the row already gives
// unless there is more than one.
func joinDiffs(changes []diffmodel.FileDiff) string {
	var out []string
	for _, change := range changes {
		lines := strings.Split(strings.TrimRight(change.Unified, "\n"), "\n")
		for len(lines) > 0 && (strings.HasPrefix(lines[0], "--- ") || strings.HasPrefix(lines[0], "+++ ")) {
			lines = lines[1:]
		}
		if len(changes) > 1 {
			out = append(out, "diff "+change.Name)
		}
		out = append(out, lines...)
	}
	return strings.Join(out, "\n")
}

// folded reports a result that its row stands for, so that it takes no lines
// of its own.
func (m *Model) folded(i int) bool {
	entry := m.blocks[i]
	if entry.role != "tool-result" || m.expandTools || entry.failed || entry.diff != "" || entry.lines == 0 {
		return false
	}
	if i == 0 || m.blocks[i-1].role != "tool" || blockToolName(m.blocks[i-1]) != entry.tool {
		return false
	}
	return entry.quiet || entry.lines > toolCollapseThreshold && !m.currentBlock(i)
}

func (m *Model) currentBlock(i int) bool { return m.busy && i == len(m.blocks)-1 }

// closed reports whether a result is followed by another call, in which case
// a folded one leaves no gap and the rows form a list.
func (m *Model) closed(i int) bool {
	return i+1 >= len(m.blocks) || m.blocks[i+1].role != "tool" && m.blocks[i+1].role != "reasoning"
}

// brief reports a finished thinking summary that is one row in a list of
// calls. On its own it is followed by a gap like anything else.
func (m *Model) brief(i int) bool { return !m.expandTools && !m.currentBlock(i) && !m.closed(i) }

// renderChange draws what a call changed.
func (m *Model) renderChange(entry block) string {
	lines := strings.Split(entry.diff, "\n")
	hidden := 0
	if !m.expandTools && len(lines) > chatDiffLines+1 {
		hidden = len(lines) - chatDiffLines
		lines = lines[:chatDiffLines]
	}
	gutter := m.styles.toolResult.Render(toolGutter)
	drawn := m.renderDiffPreview(lines, entry.path, m.transcriptMeasure(ansi.StringWidth(toolGutter)))
	for i := range drawn {
		drawn[i] = gutter + drawn[i]
	}
	if hidden > 0 {
		drawn = append(drawn, m.styles.toolResult.Render(toolGutter)+m.styles.tool.Render(fmt.Sprintf("%d more · ", hidden))+
			m.styles.toolName.Render(m.binding("toggle_tool_output"))+m.styles.tool.Render(" to expand"))
	}
	return strings.Join(drawn, "\n")
}

// rowSummary is the summary of a call as its row shows it: without the verb
// the tool's name already gives, on one line, and with paths as someone in
// the folder would write them.
func (m *Model) rowSummary(tool, summary string) string {
	verb := map[string]string{"read_file": "read ", "list_files": "list ", "search_files": "search ", "write_file": "write ",
		"edit_file": "edit ", "run_command": "run: ", "start_process": "start: ", "git_status": "git status", "git_diff": "git diff",
		"git_log": "git log", "git_blame": "git blame"}[tool]
	summary = strings.TrimSpace(strings.TrimPrefix(summary, verb))
	if patch, ok := strings.CutPrefix(summary, "apply patch ("); ok && tool == "apply_patch" {
		summary = strings.TrimSuffix(patch, ")")
	}
	if tool == "run_command" || tool == "start_process" {
		// Models begin many commands by going where they already are.
		if rest, ok := strings.CutPrefix(summary, "cd "+m.runtime.Workspace+" && "); ok {
			summary = rest
		}
	} else {
		summary = shortPaths(summary, m.runtime.Workspace)
	}
	return strings.Join(strings.FieldsFunc(summary, func(r rune) bool { return r == '\n' || r == '\r' }), " ↵ ")
}

// shortPaths writes paths under the workspace relative to it, and others
// relative to the home folder.
func shortPaths(text, workspace string) string {
	separator := string(os.PathSeparator)
	if len(workspace) > 1 {
		text = strings.ReplaceAll(text, strings.TrimSuffix(workspace, separator)+separator, "")
		if rest, ok := strings.CutPrefix(text, workspace); ok && (rest == "" || rest[0] == ' ') {
			text = "." + rest
		}
	}
	if home, err := os.UserHomeDir(); err == nil && len(home) > 1 {
		text = strings.ReplaceAll(text, strings.TrimSuffix(home, separator)+separator, "~"+separator)
	}
	return text
}
