package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/robert-mcdermott/collomia/internal/egress"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/sandbox"
	"github.com/robert-mcdermott/collomia/internal/shell"
)

type RunCommandTool struct {
	Guard *PathGuard // shared file-read policy for explicit verification scope
	// Processes takes over a command that is still running when its timeout
	// passes, when the caller asked for that. Nil keeps the old behavior of
	// terminating it.
	Processes      *ProcessManager
	Workspace      string
	DeniedPatterns []*regexp.Regexp
	MaxOutputBytes int
	// StreamOutputBytes can be lower than MaxOutputBytes when the runtime is
	// retaining a larger bounded result as a session artifact. Live UI output
	// remains at the configured preview size while the returned string carries
	// enough data for the agent layer to create the artifact.
	StreamOutputBytes int
	// SandboxMode selects OS enforcement: off, auto, or require.
	SandboxMode sandbox.Mode
	// AllowNetwork permits network egress inside the sandbox.
	AllowNetwork bool
	// AllowReadOutsideWorkspace preserves broad command reads. Set false to
	// request OS-enforced user-data read confinement.
	AllowReadOutsideWorkspace bool
	// ExtraReadableRoots grants explicit additional read locations to the OS
	// sandbox, commonly for dependency stores or read-only SDKs.
	ExtraReadableRoots []string
	// ExtraWritableRoots grants explicit additional write locations to the OS
	// sandbox, commonly for build or package-manager caches.
	ExtraWritableRoots []string
	// ToolCaches additionally grants write access to the per-user cache
	// directories that ordinary toolchains need; see sandbox.ToolCacheRoots.
	ToolCaches bool
	// MinimalEnv strips the parent environment down to basics so parent
	// secrets are not inherited by agent commands.
	MinimalEnv bool
	// FilteredEnv passes the parent environment without the variables that
	// look like they hold a secret. MinimalEnv wins when both are set.
	FilteredEnv bool
	// Secrets are the credentials the configuration itself uses, which the
	// filtered environment drops whatever their variables are called.
	Secrets KnownSecrets
	Backend sandbox.Backend
	// EgressScoped requests brokered per-host egress instead of the
	// all-or-nothing AllowNetwork switch. It is honored only where the sandbox
	// backend can deny direct remote traffic while leaving loopback reachable;
	// elsewhere it fails closed under require and degrades visibly under auto.
	EgressScoped bool
	// EgressAllowlist names the destinations the broker may dial. It is built
	// from the same host-scoped allow rules the policy layer matches.
	EgressAllowlist egress.Allowlist
	// EgressObserve receives each brokered decision for the audit ledger.
	EgressObserve func(egress.Decision)
}

// completedCommandError records an observed nonzero process exit. It says
// nothing about successful work, rollback, or whether repeating effects is safe.
// Only the native runner creates this marker; tool output text is not evidence.
type completedCommandError struct{ error }

func (e *completedCommandError) Unwrap() error { return e.error }

func CommandExitedNormally(err error) bool {
	var completed *completedCommandError
	return errors.As(err, &completed)
}

// egressPlan is the resolved decision about brokering one command: whether to
// start a broker, and what to tell the user when the answer is no.
type egressPlan struct {
	broker   bool
	degraded string
	err      error
}

// planEgress decides whether scoped egress applies to this command.
//
// Scoped egress is only ever enforcement in combination with a sandbox that
// denies direct remote traffic. Every path that cannot provide that half
// refuses to start a broker rather than injecting proxy variables anyway: a
// proxy the user believes is a boundary, which any program that ignores
// HTTP_PROXY walks straight past, is worse than an honest coarse control.
func (t RunCommandTool) planEgress() egressPlan {
	if !t.EgressScoped {
		return egressPlan{}
	}
	if t.SandboxMode == sandbox.ModeOff {
		return egressPlan{degraded: "permissions.sandbox_egress is \"scoped\" but the OS sandbox is off, so nothing stops a command from bypassing the broker; command networking followed sandbox_allow_network instead"}
	}
	if supported, why := egress.Supported(); !supported {
		if t.SandboxMode == sandbox.ModeRequire {
			return egressPlan{err: fmt.Errorf("permissions.sandbox_egress is \"scoped\" and permissions.sandbox is \"require\", but this platform cannot enforce it: %s", why)}
		}
		return egressPlan{degraded: "permissions.sandbox_egress is \"scoped\" but this platform cannot enforce it, so command networking followed sandbox_allow_network instead: " + why}
	}
	if t.EgressAllowlist.Empty() {
		// Strictly correct and almost always a mistake, so it is stated up
		// front rather than surfacing as a wall of refused connections.
		return egressPlan{broker: true, degraded: "permissions.sandbox_egress is \"scoped\" but no allow rule names a host, so every outbound connection will be refused; add {\"action\":\"allow\",\"host\":\"…\"} to permissions.rules"}
	}
	return egressPlan{broker: true}
}

func NewRunCommandTool(workspace string, patterns []string, maxOutput int) (*RunCommandTool, error) {
	t := &RunCommandTool{Workspace: workspace, MaxOutputBytes: maxOutput, SandboxMode: sandbox.ModeOff, AllowReadOutsideWorkspace: true, Backend: sandbox.ForPlatform()}
	if t.MaxOutputBytes <= 0 {
		t.MaxOutputBytes = 64 * 1024
	}
	for _, pattern := range patterns {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, err
		}
		t.DeniedPatterns = append(t.DeniedPatterns, re)
	}
	return t, nil
}

func (t RunCommandTool) Definition() provider.ToolDefinition {
	return provider.ToolDefinition{Name: "run_command", Description: "Run one shell command in the workspace and return combined stdout/stderr. The process already starts in the workspace; run verification directly without a trailing shell status wrapper so its result can be recognized as evidence. For a nested project, use cd frontend && npm run build (with the actual subdirectory); keep working-directory and environment setup when retrying. Commands have a timeout and output cap. Destructive system commands are denied even in autopilot mode. OS sandbox policy may deny outside-workspace reads or writes and command networking; required read-only dependencies belong in permissions.sandbox_readable_roots, writable external caches in sandbox_writable_roots, and outbound access is controlled by sandbox_allow_network. For uv under the sandbox, prefer a workspace-local cache prefix such as UV_CACHE_DIR=\"$PWD/.uv-cache\" uv run …. Provider and remote MCP traffic are unaffected. In Standard execution, plain recognized project builds automatically capture their project-input scope when verification is omitted. Explicit scopes remain unchanged. For other task-specific checks, set verification with file or project-directory paths and a purpose: the runtime records a passing exit against unchanged file bytes or project inputs, so no extra validate_artifact call is needed. For an application, scope source directories (for example app, frontend, tests) instead of enumerating files. Directory checks exclude common dependency, cache and build-output directories; explicitly scope an excluded deliverable separately. Nested symlinks are not followed. Use a direct check command or script that exits nonzero on failure. This scope does not replace Orchestrated Goal verification. Set pty=true for programs that need a terminal — interactive-only CLIs, or tools whose output depends on isatty.", InputSchema: schema(`{"type":"object","properties":{"command":{"type":"string"},"timeout_seconds":{"type":"integer","minimum":1,"maximum":1800},"verification":{"type":"object","description":"Optional Standard-only task-specific check; file/project input scope is intent, passing status and freshness are runtime-observed","properties":{"paths":{"type":"array","minItems":1,"maxItems":16,"items":{"type":"string"}},"purpose":{"type":"string","minLength":1,"maxLength":512}},"required":["paths","purpose"],"additionalProperties":false},"pty":{"type":"boolean","description":"Run attached to a pseudo-terminal"}},"required":["command"],"additionalProperties":false}`)}
}
func (t RunCommandTool) Assess(raw json.RawMessage) (Action, error) {
	var a struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return Action{}, err
	}
	if strings.TrimSpace(a.Command) == "" {
		return Action{}, errors.New("command must not be empty")
	}
	analysis := shell.AnalyzeInWorkspace(a.Command, t.Workspace)
	action := ActionFromAnalysis("run: "+a.Command, a.Command, analysis)
	action.Sandboxed = t.confinesWrites()
	verification, err := ParseCommandVerification(raw)
	if err != nil {
		return action, err
	}
	if verification != nil {
		guard := t.Guard
		if guard == nil {
			guard, err = NewPathGuard(t.Workspace, false)
			if err != nil {
				return action, err
			}
		}
		for _, path := range verification.Paths {
			target, outside, err := guard.ResolveRead(path)
			if err != nil {
				return action, err
			}
			action.Paths = append(action.Paths, target)
			action.Outside = action.Outside || outside
		}
	}
	return action, nil
}

// ActionFromAnalysis builds the permission-facing description of a shell
// command from its static analysis.
//
// Every caller that evaluates a command must go through here rather than
// assembling an Action by hand. A second construction site is how the host
// matcher once shipped inert — documented, validated, and never populated —
// and a hand-written copy in "collo policy check" reported the wrong decision
// for a credential-reaching command for the same reason. Adding a field to
// Analysis should require changing one function, not finding every caller.
func ActionFromAnalysis(summary, command string, analysis shell.Analysis) Action {
	return Action{
		Risk:               RiskExecute,
		Summary:            summary,
		Command:            command,
		Executables:        analysis.Executables,
		Operations:         analysis.Operations,
		Hosts:              analysis.Hosts,
		Network:            analysis.NetworkCommand,
		HostsUndetermined:  analysis.UndeterminedHosts,
		HostReasons:        analysis.HostReasons,
		Uninspectable:      !analysis.Inspectable,
		AnalysisReasons:    analysis.Reasons,
		HardDenyReasons:    analysis.HardDenyReasons,
		ConfirmReasons:     analysis.ConfirmReasons,
		CredentialTargets:  analysis.CredentialTargets,
		PublicationTargets: analysis.PublicationTargets,
		ReadOnly:           analysis.ReadOnly,
		ReadOnlyOutside:    analysis.ReadOnlyOutside,
	}
}
func (t RunCommandTool) Execute(ctx context.Context, raw json.RawMessage) (string, error) {
	return t.run(ctx, raw, nil)
}

// ExecuteStream runs the command while forwarding output chunks as they
// arrive, so the UI can show long builds and test runs live.
func (t RunCommandTool) ExecuteStream(ctx context.Context, raw json.RawMessage, onOutput func(string)) (string, error) {
	return t.run(ctx, raw, onOutput)
}

func (t RunCommandTool) run(ctx context.Context, raw json.RawMessage, onOutput func(string)) (string, error) {
	var a struct {
		Command string `json:"command"`
		Timeout int    `json:"timeout_seconds"`
		PTY     bool   `json:"pty"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", err
	}
	if a.PTY && !ptySupported {
		return "", errors.New("pty execution is not supported on this platform; run the command without pty")
	}
	if err := t.checkCommandSafety(a.Command); err != nil {
		return "", err
	}
	if a.Timeout <= 0 {
		a.Timeout = 120
	}
	if a.Timeout > 1800 {
		a.Timeout = 1800
	}
	argv := shellArgv(a.Command)
	sandboxed := false
	sandboxWarning := ""
	plan := t.planEgress()
	if plan.err != nil {
		return "", plan.err
	}
	var broker *egress.Broker
	if plan.broker {
		started, err := egress.Start(t.EgressAllowlist, t.EgressObserve)
		if err != nil {
			if t.SandboxMode == sandbox.ModeRequire {
				return "", fmt.Errorf("scoped egress required but the broker could not start: %w", err)
			}
			plan.broker = false
			plan.degraded = "scoped egress broker could not start, so command networking followed sandbox_allow_network instead: " + err.Error()
		} else {
			broker = started
		}
	}
	// A command handed to the process manager keeps its brokered route for
	// as long as it runs, so the broker is closed here only when that did
	// not happen.
	handedOff := false
	defer func() {
		if broker != nil && !handedOff {
			_ = broker.Close()
		}
	}()
	if t.SandboxMode == sandbox.ModeAuto || t.SandboxMode == sandbox.ModeRequire {
		prepared, err := sandbox.Prepare(t.Backend, t.SandboxMode, argv, t.sandboxPolicy(broker != nil))
		if err != nil {
			return "", err
		}
		argv = prepared.Argv
		sandboxed = prepared.Active
		sandboxWarning = prepared.Degraded
	}
	// A command approved because the sandbox would confine it must not run
	// without one. Under "auto" a failed setup otherwise continues with a
	// warning, which is right for a command a person or a rule approved and
	// wrong for one nobody looked at.
	if sandboxRequired(ctx) && !sandboxed {
		return "", errors.New("this command was approved only because the OS sandbox would confine it, and the sandbox could not be applied, so it was not run; approve it explicitly or fix the sandbox (collo doctor)")
	}
	if plan.degraded != "" {
		sandboxWarning = strings.TrimSpace(plan.degraded + "\n" + sandboxWarning)
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(a.Timeout)*time.Second)
	defer cancel()
	streamLimit := t.StreamOutputBytes
	if streamLimit <= 0 {
		streamLimit = t.MaxOutputBytes
	}
	buffer := &limitedBuffer{limit: t.MaxOutputBytes, streamLimit: streamLimit, onChunk: onOutput}
	if sandboxWarning != "" {
		_, _ = buffer.Write([]byte("sandbox warning: " + sandboxWarning + "\n"))
	}
	var err error
	// keeping is set when the command was run so that it could outlive its
	// timeout. It then never ran under runCtx, and whether the tool call was
	// cancelled is the only context question left.
	keeping := false
	if a.PTY {
		var extra []string
		if t.MinimalEnv {
			extra = append(extra, "TERM=xterm-256color")
		}
		err = runUnderPTY(runCtx, argv, t.Workspace, t.commandEnv(broker, extra...), buffer)
	} else if t.Processes != nil && keepRunningOnTimeout(ctx) {
		keeping = true
		var running *Process
		running, err = t.runKeeping(ctx, argv, a.Command, time.Duration(a.Timeout)*time.Second, buffer, broker, sandboxWarning)
		if running != nil {
			handedOff = true
			out := running.snapshot()
			if out != "" && !strings.HasSuffix(out, "\n") {
				out += "\n"
			}
			return out, &StillRunningError{ID: running.ID, Seconds: a.Timeout}
		}
	} else {
		cmd := exec.CommandContext(runCtx, argv[0], argv[1:]...)
		cmd.Dir = t.Workspace
		cmd.Env = t.commandEnv(broker)
		// The command runs in its own process group so cancellation and
		// timeout target the group, not only the shell.
		setProcessGroup(cmd)
		// One writer instance serves both streams so os/exec serializes writes.
		cmd.Stdout = buffer
		cmd.Stderr = buffer
		err = cmd.Run()
	}
	out := buffer.String()
	refusedEgress := false
	if broker != nil {
		// A refusal is reported whether or not the command failed: a build that
		// quietly skipped an optional download still needs to say which host it
		// could not reach.
		if refused := broker.Refused(); len(refused) > 0 {
			refusedEgress = true
			out += "\n(scoped egress refused " + strings.Join(refused, ", ") + "; permissions.sandbox_egress is \"scoped\" and no allow rule names " + plural(len(refused), "that host", "those hosts") + ". Add {\"action\":\"allow\",\"host\":\"" + refused[0] + "\"} to permissions.rules)"
		}
	}
	if sandboxed && err != nil && !refusedEgress && mentionsAccessDenial(out) {
		// The generic hint is suppressed after an egress refusal: that message
		// already names the host and the rule to add, and pointing at
		// sandbox_allow_network would send the user to the switch scoped egress
		// exists to replace.
		out += "\n(command ran inside the OS sandbox; it may also have failed normally. If access was denied, use permissions.sandbox_readable_roots for required read-only dependencies, permissions.sandbox_writable_roots for caches, " + networkHint(broker != nil) + ", or permissions.command_env=full for deliberately inherited environment variables. To opt out of OS containment entirely, set permissions.preset=frictionless; inspect `collo doctor` and docs/SECURITY.md)"
		if hint := uvSandboxCacheHint(a.Command, t.Workspace); hint != "" {
			out += "\n" + hint
		}
	}
	ctxErr := runCtx.Err()
	if keeping {
		ctxErr = ctx.Err()
	}
	if errors.Is(ctxErr, context.DeadlineExceeded) {
		return out, fmt.Errorf("command timed out after %d seconds; its process group was terminated", a.Timeout)
	}
	if err != nil {
		var exit interface {
			error
			ExitCode() int
		}
		// Shells often encode a child signal as 128+signal. Keep those, direct
		// signals, cancellation, timeouts, and launch/wait failures uncertain.
		if ctxErr == nil && errors.As(err, &exit) && ordinaryCommandExit(exit.ExitCode()) {
			return out, &completedCommandError{fmt.Errorf("command failed: %w", err)}
		}
		return out, fmt.Errorf("command failed: %w", err)
	}
	if out == "" {
		out = "(command completed with no output)"
	}
	return out, nil
}

// runKeeping runs a command and, if it is still running when the timeout
// passes, hands it to the process manager and returns it. Otherwise it
// returns nil and the command's own result, as cmd.Run would.
//
// A command that takes longer than expected has usually not gone wrong: an
// install, a migration, a test suite. Killing it leaves its effects half
// done and unknown, and the only thing the caller can do is run it again.
// Leaving it running lets the caller read the rest of its output and decide.
//
// The command is not started under the tool call's context, because that
// ends when the call returns. Until the hand-off, cancelling the call still
// kills it.
func (t RunCommandTool) runKeeping(ctx context.Context, argv []string, command string, timeout time.Duration, buffer *limitedBuffer, broker *egress.Broker, sandboxWarning string) (*Process, error) {
	procCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(procCtx, argv[0], argv[1:]...)
	cmd.Dir = t.Workspace
	cmd.Env = t.commandEnv(broker)
	setProcessGroup(cmd)
	p := &Process{Command: command, Started: time.Now(), output: buffer, cancel: cancel, doneCh: make(chan struct{}), sandboxWarning: sandboxWarning, broker: broker}
	// Every write takes the process lock, so the buffer can be read and its
	// stream turned off while the command is still writing.
	cmd.Stdout = syncWriter{p}
	cmd.Stderr = syncWriter{p}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	finished := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		cancel()
		p.mu.Lock()
		p.done = true
		p.exitErr = err
		p.finished = time.Now()
		adopted := p.adopted
		p.mu.Unlock()
		if adopted && broker != nil {
			_ = broker.Close()
		}
		close(p.doneCh)
		finished <- err
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-finished:
		return nil, err
	case <-ctx.Done():
		cancel()
		<-finished
		return nil, ctx.Err()
	case <-timer.C:
	}
	p.mu.Lock()
	if p.done {
		// It finished as the timer fired.
		p.mu.Unlock()
		return nil, <-finished
	}
	p.adopted = true
	// The tool call that was streaming this output is about to return.
	buffer.onChunk = nil
	p.mu.Unlock()
	t.Processes.adopt(p)
	return p, nil
}

// Failed tests and package metadata errors do not establish a containment
// problem. Only offer access troubleshooting when the output names one.
func mentionsAccessDenial(output string) bool {
	output = strings.ToLower(output)
	for _, text := range []string{"operation not permitted", "permission denied", "access is denied", "access denied", "read-only file system", "sandbox denial", "sandbox: deny"} {
		if strings.Contains(output, text) {
			return true
		}
	}
	return false
}

func uvSandboxCacheHint(command, workspace string) string {
	if strings.Contains(command, "UV_CACHE_DIR") {
		return ""
	}
	analysis := shell.AnalyzeInWorkspace(command, workspace)
	usesUV := false
	for _, executable := range analysis.Executables {
		if strings.EqualFold(filepath.Base(executable), "uv") || strings.EqualFold(filepath.Base(executable), "uv.exe") {
			usesUV = true
			break
		}
	}
	if !usesUV {
		return ""
	}
	return "uv sandbox cache recovery (the sandbox is not granting uv's cache; permissions.sandbox_tool_caches may be false): retry with UV_CACHE_DIR=\"$PWD/.uv-cache\" before the uv command so downloads and package metadata stay in the writable workspace (for example, UV_CACHE_DIR=\"$PWD/.uv-cache\" uv run --with <package> …)."
}

// checkCommandSafety repeats non-overridable checks immediately before
// execution. Authorization and execution are deliberately separate; this
// closes any future call path that might execute a command without Assess.
func (t RunCommandTool) checkCommandSafety(command string) error {
	analysis := shell.AnalyzeInWorkspace(command, t.Workspace)
	if len(analysis.HardDenyReasons) > 0 {
		return fmt.Errorf("command denied by built-in catastrophic-command protection: %s", strings.Join(analysis.HardDenyReasons, "; "))
	}
	for _, re := range t.DeniedPatterns {
		if re.MatchString(command) {
			return fmt.Errorf("command denied by safety policy (%s)", re.String())
		}
	}
	return nil
}

func (t RunCommandTool) resolvedWritableRoots() []string {
	roots := t.resolvedRoots(t.ExtraWritableRoots)
	if t.ToolCaches {
		roots = append(roots, sandbox.ToolCacheRoots()...)
	}
	// Folders the user allowed for this session, and the session's scratch
	// directory. Already resolved, and read at each command so a folder
	// allowed a moment ago is writable by the next one.
	roots = append(roots, t.Guard.WriteRoots()...)
	return roots
}

func (t RunCommandTool) resolvedReadableRoots() []string {
	return t.resolvedRoots(t.ExtraReadableRoots)
}

func (t RunCommandTool) resolvedRoots(configured []string) []string {
	roots := make([]string, 0, len(configured))
	for _, root := range configured {
		root = os.ExpandEnv(strings.TrimSpace(root))
		if root == "" {
			continue
		}
		if !filepath.IsAbs(root) {
			root = filepath.Join(t.Workspace, root)
		}
		if abs, err := filepath.Abs(root); err == nil {
			root = abs
		}
		if real, err := filepath.EvalSymlinks(root); err == nil {
			root = real
		}
		roots = append(roots, root)
	}
	return roots
}

// confinesWrites reports whether a command run now would be wrapped by a
// backend that confines its writes. It mirrors what Prepare will do, so the
// permission layer can be told before the decision what the run will get.
func (t RunCommandTool) confinesWrites() bool {
	if t.SandboxMode != sandbox.ModeAuto && t.SandboxMode != sandbox.ModeRequire {
		return false
	}
	if t.Backend == nil || t.Backend.Available() != nil {
		return false
	}
	return t.Backend.Capabilities().WriteIsolation
}

type keepRunningKey struct{}

// KeepRunningOnTimeout marks ctx so that a command still running when its
// timeout passes is left running as a background process, not killed. The
// agent sets it where the model can be told what happened and act on it.
func KeepRunningOnTimeout(ctx context.Context) context.Context {
	return context.WithValue(ctx, keepRunningKey{}, true)
}

func keepRunningOnTimeout(ctx context.Context) bool {
	keep, _ := ctx.Value(keepRunningKey{}).(bool)
	return keep
}

// StillRunningError reports that a command outlived its timeout and was left
// running as a background process. It is not a failure: nothing is known yet
// about how the command will end.
type StillRunningError struct {
	ID      int
	Seconds int
}

func (e *StillRunningError) Error() string {
	return fmt.Sprintf("command still running after %d seconds; it continues as background process %d", e.Seconds, e.ID)
}

// StillRunning reports whether err says a command was left running in the
// background, and which process it became.
func StillRunning(err error) (*StillRunningError, bool) {
	var running *StillRunningError
	if errors.As(err, &running) {
		return running, true
	}
	return nil, false
}

type sandboxRequiredKey struct{}

// RequireSandbox marks ctx so that a command run under it refuses to start
// unless the OS sandbox is actually applied. The agent sets it for a command
// whose approval rested on that sandbox.
func RequireSandbox(ctx context.Context) context.Context {
	return context.WithValue(ctx, sandboxRequiredKey{}, true)
}

func sandboxRequired(ctx context.Context) bool {
	required, _ := ctx.Value(sandboxRequiredKey{}).(bool)
	return required
}

// sandboxPolicy builds the OS policy for one command. When a broker is in
// play, network is denied at the OS level regardless of AllowNetwork: that
// denial is what turns the broker from a convention into a boundary, because
// a backend that denies remote traffic while leaving loopback reachable leaves
// the broker as the only way out.
func (t RunCommandTool) sandboxPolicy(brokered bool) sandbox.Policy {
	allowNetwork := t.AllowNetwork
	if brokered {
		allowNetwork = false
	}
	return sandbox.Policy{
		WorkspaceRoot:      t.Workspace,
		ExtraReadableRoots: t.resolvedReadableRoots(),
		ExtraWritableRoots: t.resolvedWritableRoots(),
		AllowNetwork:       allowNetwork,
		ConstrainReads:     !t.AllowReadOutsideWorkspace,
	}
}

// commandEnv builds the child environment, returning nil when the child should
// simply inherit the parent's — the common case, kept free of a snapshot that
// could drift from os.Environ.
//
// Any inherited proxy variable is dropped before the broker's are added. That
// is deliberate rather than relying on os/exec resolving duplicate keys in the
// caller's favor: routing a sandboxed command's traffic is not a detail to
// leave to a library's de-duplication order.
func (t RunCommandTool) commandEnv(broker *egress.Broker, extra ...string) []string {
	if !t.MinimalEnv && !t.FilteredEnv && broker == nil && len(extra) == 0 {
		return nil
	}
	var env []string
	switch {
	case t.MinimalEnv:
		env = minimalEnv()
	case t.FilteredEnv:
		env = filteredEnv(t.Secrets)
	default:
		env = os.Environ()
	}
	env = append(env, extra...)
	if broker != nil {
		kept := env[:0]
		for _, entry := range env {
			if !proxyVariable(entry) {
				kept = append(kept, entry)
			}
		}
		env = append(kept, broker.Environ()...)
	}
	return env
}

// proxyVariable reports an environment entry that configures an HTTP proxy.
func proxyVariable(entry string) bool {
	name, _, ok := strings.Cut(entry, "=")
	if !ok {
		return false
	}
	switch strings.ToLower(name) {
	case "http_proxy", "https_proxy", "all_proxy", "no_proxy", "ftp_proxy":
		return true
	}
	return false
}

// networkHint names the setting that actually governs this command's egress.
// Under scoped egress sandbox_allow_network is not the relevant switch, and
// sending a user to it would suggest turning off the narrower control rather
// than naming the host it needs.
func networkHint(brokered bool) string {
	if brokered {
		return "a host-scoped allow rule in permissions.rules for outbound access (permissions.sandbox_egress is \"scoped\")"
	}
	return "permissions.sandbox_allow_network=true for outbound access"
}

// plural picks the singular or plural phrasing for a count.
func plural(n int, singular, many string) string {
	if n == 1 {
		return singular
	}
	return many
}

// minimalEnv keeps only the variables a build needs, so credentials in the
// parent environment never reach agent commands.
func minimalEnv() []string {
	keep := []string{"PATH", "HOME", "USER", "LOGNAME", "SHELL", "TMPDIR", "TEMP", "TMP", "TERM", "LANG", "LC_ALL", "LC_CTYPE", "COLUMNS", "LINES", "SYSTEMROOT", "COMSPEC", "PATHEXT", "USERPROFILE", "LOCALAPPDATA", "GOCACHE", "GOROOT"}
	var env []string
	for _, key := range keep {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}

func shellArgv(command string) []string {
	if runtime.GOOS == "windows" {
		return []string{"cmd.exe", "/d", "/s", "/c", command}
	}
	// A login shell can rewrite PATH and reload credentials that minimalEnv
	// deliberately removed. Commands inherit the environment Collo launched in.
	return []string{"/bin/sh", "-c", command}
}

type limitedBuffer struct {
	bytes.Buffer
	limit       int
	truncated   bool
	streamLimit int
	streamed    int
	// onChunk, when set, observes every accepted chunk for live streaming.
	onChunk func(string)
}

// ReadFrom overrides the embedded bytes.Buffer promotion: io.Copy (which
// os/exec uses to drain pipes) prefers ReadFrom, and the embedded version
// would bypass Write — defeating both the output cap and live streaming.
func (b *limitedBuffer) ReadFrom(r io.Reader) (int64, error) {
	buf := make([]byte, 32*1024)
	var total int64
	for {
		n, err := r.Read(buf)
		if n > 0 {
			total += int64(n)
			_, _ = b.Write(buf[:n])
		}
		if err == io.EOF {
			return total, nil
		}
		if err != nil {
			return total, err
		}
	}
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	original := len(p)
	if b.onChunk != nil {
		streamLimit := b.streamLimit
		if streamLimit <= 0 {
			streamLimit = b.limit
		}
		remaining := streamLimit - b.streamed
		if remaining > 0 {
			chunk := p
			if len(chunk) > remaining {
				chunk = chunk[:remaining]
			}
			b.onChunk(string(chunk))
			b.streamed += len(chunk)
		}
	}
	remaining := b.limit - b.Len()
	if remaining > 0 {
		if len(p) > remaining {
			p = p[:remaining]
		}
		_, _ = b.Buffer.Write(p)
	}
	if original > remaining {
		b.truncated = true
	}
	return original, nil
}
func (b *limitedBuffer) String() string {
	s := b.Buffer.String()
	if b.truncated {
		s += "\n… output truncated …"
	}
	return s
}
