package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/robert-mcdermott/collomia/internal/completionpolicy"
	"github.com/robert-mcdermott/collomia/internal/hooks"
	"github.com/robert-mcdermott/collomia/internal/plan"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/taskmode"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// maxStopHookContinuations bounds how often a stop hook may send one turn
// back to work. A hook that always objects must not become an endless loop.
const maxStopHookContinuations = 3

// nudgePrefix opens the single reminder Nudge may add to a turn. The TUI and
// activity view recognize it to show one quiet line instead of the full text.
const nudgePrefix = "Collomia reminder: "

// stopHookPrefix opens feedback a stop hook returned to continue a turn.
const stopHookPrefix = "Stop hook feedback (from the user's configured hook; continue the task): "

// SetCompletion changes who decides that a Standard turn is finished. It
// takes effect at the next turn.
func (a *Agent) SetCompletion(setting completionpolicy.Policy) {
	a.mu.Lock()
	a.completionSetting = setting
	a.mu.Unlock()
}

// CompletionSetting reports the configured value, which may be Auto.
func (a *Agent) CompletionSetting() completionpolicy.Policy {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.completionSetting
}

// CompletionPolicy reports the policy the next Standard turn will use.
//
// An approved Orchestrated Goal and its workers always run Strict: the graph
// owns acceptance there, and its prompts and tools assume the full contract.
// An agent constructed without a setting also keeps Strict, which is what
// every embedder and test written before the setting existed expects.
func (a *Agent) CompletionPolicy() completionpolicy.Policy {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.completionPolicyLocked()
}

// completionPolicyLocked is CompletionPolicy for callers that already hold
// a.mu, such as prompt assembly during a context estimate. Taking the read
// lock twice would deadlock behind a waiting writer.
func (a *Agent) completionPolicyLocked() completionpolicy.Policy {
	if a.completionSetting == "" || a.goalGraph != nil || a.graphWorker {
		return completionpolicy.Strict
	}
	return completionpolicy.Resolve(a.completionSetting, a.taskMode)
}

// lean reports whether the model, not the runtime, decides completion. Lean
// turns get the short prompt and tool descriptions and none of the evidence
// bookkeeping.
func (a *Agent) lean() bool { return a.CompletionPolicy() != completionpolicy.Strict }

// turnLedger records what one lean turn did so the runtime can say it plainly
// afterwards. It never blocks anything and costs no provider call: it is the
// observation half of the strict controller without the enforcement half.
type turnLedger struct {
	workspace string
	// scratchDir is the session's scratch directory outside the workspace,
	// when it has one.
	scratchDir string
	mode       taskmode.Mode
	seq        int
	changed    map[string]struct{}
	order      []string
	// Sequence numbers place events relative to the last tracked write, which
	// is what "checked since the last change" means.
	lastWrite   int
	lastCommand int
	passed      string
	passedAt    int
	failed      string
	failedAt    int
	// passedArtifact is set when the passing check was validate_artifact, so
	// the summary names a file instead of pretending it was a command.
	passedArtifact bool
	// ran is a build or test whose own exit status the shell hid, for example
	// behind a pipe to tail. It did run, so "nothing was run" would be false;
	// it cannot be called passed either.
	ran   string
	ranAt int
	// lastFailed is the most recent command when that command failed. An
	// earlier failure followed by other successful commands is ordinary work
	// and is not reported: only the strict controller keeps that kind of debt.
	lastFailed string
	uncertain  []string
	nudged     bool
}

func newTurnLedger(workspace string, mode taskmode.Mode) *turnLedger {
	return &turnLedger{workspace: workspace, mode: mode, changed: map[string]struct{}{}}
}

func (l *turnLedger) observe(o toolObservation) {
	if l == nil || o.ExecutionPrevented {
		// A denied, blocked or malformed call changed nothing.
		return
	}
	l.seq++
	if !o.Failed && (trackedFileMutationTool(o.Name) || o.Action.Risk == tools.RiskWrite) && len(o.Action.Paths) > 0 {
		for _, path := range o.Action.Paths {
			if l.scratch(path) {
				// Throwaway helpers are not what the user asked for; counting
				// them would make every analysis look like a larger change.
				continue
			}
			if _, seen := l.changed[path]; !seen {
				l.changed[path] = struct{}{}
				l.order = append(l.order, path)
			}
		}
		l.lastWrite = l.seq
		return
	}
	switch {
	case o.Name == "run_command":
		command := strings.TrimSpace(o.Action.Command)
		// Name the check itself where there is one: the setup a model puts in
		// front of it (a cache directory, an environment variable) is noise
		// in a one-line summary.
		check := checkWithin(command, l.workspace)
		label := command
		if check != "" {
			label = check
		}
		switch {
		case o.StillRunning:
			// Nothing is known about how it ends, so it is neither the check
			// that passed nor one that failed.
		case !o.Failed:
			l.lastFailed = ""
			l.lastCommand = l.seq
			if o.Verification || len(o.ScopedFiles) > 0 {
				l.passed, l.passedAt, l.passedArtifact = label, l.seq, false
			} else if check != "" {
				l.ran, l.ranAt = check, l.seq
			}
		case o.CommandExited:
			l.lastFailed = label
			// A composition can fail for a reason other than the check in it,
			// but a failure with a test in the command line is what the
			// reader needs to hear about.
			if check != "" || o.VerificationCheck.Recognized {
				l.failed, l.failedAt = label, l.seq
			}
		default:
			// Timed out, interrupted or never started cleanly.
			l.uncertain = append(l.uncertain, command)
		}
	case o.Name == "validate_artifact" && !o.Failed:
		name := filepath.Base(o.ArtifactPath)
		if o.ArtifactPath == "" {
			name = "artifact"
		}
		l.passed, l.passedAt, l.passedArtifact = name, l.seq, true
		l.lastCommand = l.seq
	case o.Failed && o.Effects.Unknown:
		l.uncertain = append(l.uncertain, o.Action.Summary)
	}
}

// shouldNudge reports whether the one reminder applies: source files changed,
// nothing at all ran afterwards, and the project has a build or test command
// the model could have used. Documentation-only edits and folders with no
// recognizable check are left alone, because a reminder there only costs a
// round trip.
func (l *turnLedger) shouldNudge() bool {
	if l == nil || l.nudged || len(l.changed) == 0 || l.lastCommand > l.lastWrite {
		return false
	}
	if !slices.ContainsFunc(l.order, func(path string) bool { return !proseFile(path) }) {
		return false
	}
	commands, _ := tools.DetectVerificationCommands(l.workspace)
	return len(commands) > 0
}

func (l *turnLedger) nudge() string {
	l.nudged = true
	return fmt.Sprintf("%syou changed %s (%s) and ran nothing afterwards. If a quick build or test would catch a mistake, run it now. Otherwise finish, and say what you did not check. This is the only reminder; your next answer ends the turn.", nudgePrefix, plural(len(l.order), "file"), l.pathList(3))
}

// checkWithin returns the build, lint or test invocation inside a shell
// command line, or "" when there is none. It is deliberately looser than the
// strict controller's recognizer, which must prove that the reported exit
// status is the check's own: `go test ./... 2>&1 | tail` and
// `cat go.mod; go test ./...` both ran the tests, and a summary that said
// nothing was run would be false. Because the status may belong to another
// part of the line, the caller reports such a command as "ran", never as
// "passed".
func checkWithin(command, workspace string) string {
	segments := strings.FieldsFunc(command, func(r rune) bool { return r == ';' || r == '|' || r == '&' || r == '\n' })
	for _, segment := range segments {
		fields := strings.Fields(segment)
		// Drop redirections such as 2>&1, whose "&" split them above.
		kept := fields[:0]
		for _, field := range fields {
			if strings.ContainsAny(field, "<>") || field == "1" || field == "2" {
				continue
			}
			kept = append(kept, field)
		}
		candidate := strings.Join(kept, " ")
		if candidate != "" && directVerificationCommand(candidate, workspace) {
			// Name the check itself, without the environment it was given.
			for len(kept) > 1 && shellEnvironmentAssignment(kept[0]) {
				kept = kept[1:]
			}
			return strings.Join(kept, " ")
		}
	}
	return ""
}

// scratch reports whether a path is inside the workspace's throwaway
// directory.
func (l *turnLedger) scratch(path string) bool {
	if l.scratchDir != "" {
		if rel, err := filepath.Rel(l.scratchDir, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	rel, err := filepath.Rel(l.workspace, path)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	return rel == ".collomia-tmp" || strings.HasPrefix(rel, ".collomia-tmp/")
}

func proseFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".txt", ".rst", ".adoc":
		return true
	}
	return false
}

func (l *turnLedger) pathList(limit int) string {
	names := make([]string, 0, limit)
	for _, path := range l.order {
		if len(names) == limit {
			break
		}
		name := path
		if rel, err := filepath.Rel(l.workspace, path); err == nil && !strings.HasPrefix(rel, "..") {
			name = rel
		}
		names = append(names, filepath.ToSlash(name))
	}
	if extra := len(l.order) - len(names); extra > 0 {
		names = append(names, fmt.Sprintf("+%d more", extra))
	}
	return strings.Join(names, ", ")
}

// summary is the one line shown under a finished answer, or empty when the
// turn changed nothing and left nothing failing. It states observations only:
// a passing command is named, an unchecked change is called unchecked.
func (l *turnLedger) summary(current *plan.Plan) string {
	if l == nil {
		return ""
	}
	var parts []string
	if n := len(l.order); n > 0 {
		parts = append(parts, plural(n, "file")+" changed")
	}
	// A failed check is news only while it is the latest word: not once the
	// files changed again, and not once a later run superseded it.
	checkFailed := l.failed != "" && l.failedAt > l.passedAt && l.failedAt > l.ranAt && l.failedAt > l.lastWrite
	switch {
	case checkFailed:
		parts = append(parts, "`"+clipCommand(l.failed)+"` failed")
	case len(l.order) > 0 && l.passedAt > l.lastWrite && l.passedArtifact:
		parts = append(parts, l.passed+" validated")
	case len(l.order) > 0 && l.passedAt > l.lastWrite:
		parts = append(parts, "`"+clipCommand(l.passed)+"` passed")
	case len(l.order) > 0 && l.ranAt > l.lastWrite:
		parts = append(parts, "`"+clipCommand(l.ran)+"` ran, exit status not captured")
	case len(l.order) > 0 && l.mode != taskmode.Work:
		// Work often has no machine check at all, so its absence is not news
		// there. In Developer it is the thing a reader most needs to know.
		if l.lastCommand > l.lastWrite {
			parts = append(parts, "no test or build run since the last change")
		} else {
			parts = append(parts, "nothing run since the last change")
		}
	}
	if l.lastFailed != "" && !(checkFailed && l.lastFailed == l.failed) {
		parts = append(parts, "last command failed: `"+clipCommand(l.lastFailed)+"`")
	}
	if n := len(l.uncertain); n > 0 {
		parts = append(parts, plural(n, "command")+" with unknown outcome")
	}
	if current != nil && len(parts) > 0 {
		open := 0
		for _, step := range current.Steps {
			if step.Status == "pending" || step.Status == "in_progress" {
				open++
			}
		}
		if open > 0 {
			parts = append(parts, plural(open, "plan step")+" open")
		}
	}
	return strings.Join(parts, " · ")
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func clipCommand(command string) string {
	command = strings.Join(strings.Fields(command), " ")
	return clipUTF8(command, 60)
}

// gateStop gives a configured stop hook the chance to send a finished turn
// back to work. The hook's reason becomes the next thing the model reads.
// This is where a project puts "do not finish until make test passes": a
// rule its owner chose, not one every task pays for.
func (a *Agent) gateStop(ctx context.Context, iteration int, used int) (feedback string, ran bool) {
	if a.lifecycle == nil || used >= maxStopHookContinuations {
		return "", false
	}
	err := a.lifecycle.Gate(ctx, hooks.Payload{Event: "stop", Workspace: a.workspace, Subject: "stop", Detail: map[string]any{"iterations": iteration, "outcome": string(GoalDone), "continuation": used}})
	if err == nil {
		return "", true
	}
	reason := strings.TrimSpace(err.Error())
	if reason == "" {
		return "", true
	}
	return stopHookPrefix + clipUTF8(reason, 4096), true
}

// discardCompletionState drops obligations a strict turn saved earlier. A
// lean turn does not honor them, and leaving them behind would let a later
// profile switch or /recovery report debts nothing is tracking any more.
func discardCompletionState(store CompletionStore) error {
	if store == nil {
		return nil
	}
	state, err := decodeCompletion(store.LoadCompletion())
	if err != nil {
		// Unreadable state cannot be honored either; replace it.
		return store.SaveCompletion(json.RawMessage(`{"schema_version":1}`))
	}
	if !state.Dirty && len(state.Roles) == 0 && len(state.Failures) == 0 && state.Pending == nil && len(state.Paths) == 0 {
		return nil
	}
	return store.SaveCompletion(json.RawMessage(`{"schema_version":1}`))
}

// leanToolDefinitions replaces the two descriptions that exist mostly to
// teach the strict evidence protocol. Everything else is passed through.
func leanToolDefinitions(defs []provider.ToolDefinition) []provider.ToolDefinition {
	out := make([]provider.ToolDefinition, len(defs))
	copy(out, defs)
	for i := range out {
		switch out[i].Name {
		case "run_command":
			out[i].Description = leanRunCommandDescription
			out[i].InputSchema = leanRunCommandSchema
		case "update_plan":
			out[i].Description = leanPlanDescription
			out[i].InputSchema = leanPlanSchema
		}
	}
	return out
}

const leanRunCommandDescription = "Run one shell command in the workspace and return its combined stdout and stderr and exit status. The command starts in the workspace directory. The default timeout is 120 seconds: pass timeout_seconds (up to 1800) for slow commands, and use start_process for servers and anything long-running. A command still running at its timeout is not killed: it carries on as a background process and the result gives its id for process_output and stop_process. Set pty=true for programs that need a terminal; those are terminated at the timeout. An OS sandbox may deny writes outside the workspace; the error will say so."

var leanRunCommandSchema = json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"},"timeout_seconds":{"type":"integer","minimum":1,"maximum":1800},"pty":{"type":"boolean","description":"Run attached to a pseudo-terminal"}},"required":["command"],"additionalProperties":false}`)

const leanPlanDescription = "Keep a short task list for multi-step work so the user can follow progress. Each step has an id, a title and a status: pending, in_progress, done, skipped or blocked. Updates merge by step id, so send only the steps that changed; set replace=true to start a new list. A step may carry a short note. Skip this tool for simple tasks."

var leanPlanSchema = json.RawMessage(`{"type":"object","properties":{"replace":{"type":"boolean","description":"Start a new list instead of merging by step id"},"goal":{"type":"string"},"steps":{"type":"array","minItems":1,"items":{"type":"object","properties":{"id":{"type":"integer"},"title":{"type":"string"},"status":{"type":"string","enum":["pending","in_progress","done","skipped","blocked"]},"evidence":{"type":"string","description":"Optional short note"}},"required":["id"],"additionalProperties":false}}},"required":["steps"],"additionalProperties":false}`)

// stripVerification removes the strict-only verification scope from a
// run_command call. A lean turn does not advertise the field, but a model
// that learned it earlier in the session may still send it, and honoring it
// would bring back the pre-execution refusals the lean path exists to avoid.
func stripVerification(args json.RawMessage) json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(args, &fields) != nil {
		return args
	}
	if _, ok := fields["verification"]; !ok {
		return args
	}
	delete(fields, "verification")
	out, err := json.Marshal(fields)
	if err != nil {
		return args
	}
	return out
}
