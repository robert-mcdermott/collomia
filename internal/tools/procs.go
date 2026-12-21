package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/robert-mcdermott/collomia/internal/egress"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/sandbox"
	"github.com/robert-mcdermott/collomia/internal/shell"
)

// procOutputCap bounds how much output each background process retains.
const procOutputCap = 64 * 1024

// stopWait and stopAllWait bound how long stopping processes may take. Ending
// a process tree takes a moment on Windows, where each step starts a program
// of its own, and giving up early leaves servers holding their ports.
const (
	stopWait    = 10 * time.Second
	stopAllWait = 15 * time.Second
)

// Process is one agent-started background job: a dev server, a watcher, a
// long test run. It runs in its own process group, its output is retained
// in a bounded buffer, and it never outlives the session.
type Process struct {
	ID      int
	Command string
	Started time.Time

	mu       sync.Mutex
	output   *outputBuffer
	cancel   context.CancelFunc
	doneCh   chan struct{}
	done     bool
	exitErr  error
	finished time.Time
	// sandboxWarning is returned when auto mode could apply only part of the
	// requested policy or had to run without OS enforcement.
	sandboxWarning string
	// stdin is the write end of the process's standard input when it was
	// started with stdin kept open, and nil otherwise. Guarded by mu.
	stdin io.WriteCloser
	// adopted marks a run_command that outlived its timeout and was handed
	// to the manager. Its broker is then closed when it exits.
	adopted bool
	// broker routes this process's egress while it runs. It is closed when the
	// process exits, so a long-lived server keeps its brokered route for its
	// whole life and releases the loopback port immediately afterwards.
	broker *egress.Broker
}

func (p *Process) status() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.done {
		return "running"
	}
	if p.exitErr != nil {
		return "exited: " + p.exitErr.Error()
	}
	return "exited: ok"
}

// snapshot returns the output retained so far.
func (p *Process) snapshot() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.output.String()
}

func (p *Process) running() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.done
}

// ProcessManager owns every background process started by the agent this
// session. StopAll must run at shutdown so nothing outlives Collomia.
type ProcessManager struct {
	mu    sync.Mutex
	procs map[int]*Process
	next  int
}

func NewProcessManager() *ProcessManager {
	return &ProcessManager{procs: map[int]*Process{}}
}

// ProcessInfo is a snapshot for UI display.
type ProcessInfo struct {
	ID      int
	Command string
	Status  string
	Running bool
	Started time.Time
}

// Snapshot lists every tracked process, oldest first.
func (m *ProcessManager) Snapshot() []ProcessInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]int, 0, len(m.procs))
	for id := range m.procs {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	out := make([]ProcessInfo, 0, len(ids))
	for _, id := range ids {
		p := m.procs[id]
		out = append(out, ProcessInfo{ID: p.ID, Command: p.Command, Status: p.status(), Running: p.running(), Started: p.Started})
	}
	return out
}

// Running counts processes still alive.
func (m *ProcessManager) Running() int {
	n := 0
	for _, p := range m.Snapshot() {
		if p.Running {
			n++
		}
	}
	return n
}

func (m *ProcessManager) get(id int) (*Process, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.procs[id]
	if !ok {
		return nil, fmt.Errorf("no background process with id %d", id)
	}
	return p, nil
}

// StopAll terminates every still-running background process. Safe to call
// more than once.
func (m *ProcessManager) StopAll() {
	m.mu.Lock()
	processes := make([]*Process, 0, len(m.procs))
	for _, process := range m.procs {
		processes = append(processes, process)
	}
	m.mu.Unlock()
	for _, process := range processes {
		process.mu.Lock()
		cancel := process.cancel
		running := !process.done
		process.mu.Unlock()
		if running && cancel != nil {
			cancel()
		}
	}
	deadline := time.Now().Add(stopAllWait)
	for _, process := range processes {
		process.mu.Lock()
		done := process.done
		doneCh := process.doneCh
		process.mu.Unlock()
		if done || doneCh == nil {
			continue
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return
		}
		timer := time.NewTimer(remaining)
		select {
		case <-doneCh:
			timer.Stop()
		case <-timer.C:
			return
		}
	}
}

// adopt registers a process that something else started, so the process
// tools can read and stop it and StopAll ends it with the session.
func (m *ProcessManager) adopt(p *Process) {
	m.mu.Lock()
	m.next++
	p.ID = m.next
	m.procs[p.ID] = p
	m.mu.Unlock()
}

// start launches a command detached from the tool call that created it.
// The command config (denied patterns, sandbox, environment) mirrors
// run_command exactly.
func (m *ProcessManager) start(runner *RunCommandTool, command string, keepStdin bool) (*Process, error) {
	argv := shellArgv(command)
	sandboxWarning := ""
	// A background process must be brokered on the same terms as a foreground
	// one. Skipping it here would leave start_process as a documented way
	// around scoped egress, which is the kind of hole a policy layer cannot
	// afford. The broker's lifetime therefore follows the process, not the
	// tool call that created it.
	plan := runner.planEgress()
	if plan.err != nil {
		return nil, plan.err
	}
	var broker *egress.Broker
	if plan.broker {
		started, err := egress.Start(runner.EgressAllowlist, runner.EgressObserve)
		if err != nil {
			if runner.SandboxMode == sandbox.ModeRequire {
				return nil, fmt.Errorf("scoped egress required but the broker could not start: %w", err)
			}
			plan.degraded = "scoped egress broker could not start, so command networking followed sandbox_allow_network instead: " + err.Error()
		} else {
			broker = started
		}
	}
	if runner.SandboxMode == sandbox.ModeAuto || runner.SandboxMode == sandbox.ModeRequire {
		prepared, err := sandbox.Prepare(runner.Backend, runner.SandboxMode, argv, runner.sandboxPolicy(broker != nil))
		if err != nil {
			if broker != nil {
				_ = broker.Close()
			}
			return nil, err
		}
		argv = prepared.Argv
		sandboxWarning = prepared.Degraded
	}
	if plan.degraded != "" {
		sandboxWarning = strings.TrimSpace(plan.degraded + "\n" + sandboxWarning)
	}
	// The process lifetime is owned by the manager, not the tool call's
	// context: cancelling the turn must not kill a deliberately-started
	// background server.
	procCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(procCtx, argv[0], argv[1:]...)
	cmd.Dir = runner.Workspace
	cmd.Env = runner.commandEnv(broker)
	setProcessGroup(cmd)
	p := &Process{Command: command, Started: time.Now(), output: newRecentBuffer(procOutputCap), cancel: cancel, doneCh: make(chan struct{}), sandboxWarning: sandboxWarning, broker: broker}
	cmd.Stdout = syncWriter{p}
	cmd.Stderr = syncWriter{p}
	if keepStdin {
		// Only when asked for. A program handed a pipe where it expected
		// nothing can change what it does: ripgrep searches its standard
		// input, a reader waits for an end that never comes.
		stdin, err := cmd.StdinPipe()
		if err != nil {
			cancel()
			if broker != nil {
				_ = broker.Close()
			}
			return nil, err
		}
		p.stdin = stdin
	}
	if err := cmd.Start(); err != nil {
		cancel()
		if broker != nil {
			_ = broker.Close()
		}
		return nil, err
	}
	m.mu.Lock()
	m.next++
	p.ID = m.next
	m.procs[p.ID] = p
	m.mu.Unlock()
	go func() {
		err := cmd.Wait()
		cancel()
		if broker != nil {
			_ = broker.Close()
		}
		p.mu.Lock()
		p.done = true
		p.exitErr = err
		p.finished = time.Now()
		p.stdin = nil // cmd.Wait closed it
		p.mu.Unlock()
		close(p.doneCh)
	}()
	return p, nil
}

// syncWriter serializes concurrent stdout/stderr writes into the process's
// bounded buffer.
type syncWriter struct{ p *Process }

func (w syncWriter) Write(b []byte) (int, error) {
	w.p.mu.Lock()
	defer w.p.mu.Unlock()
	return w.p.output.Write(b)
}

// StartProcessTool launches a background process. It shares the
// RunCommandTool's safety configuration: denied patterns, conservative
// shell analysis, sandbox wrapping, and minimal environment.
type StartProcessTool struct {
	Manager *ProcessManager
	Runner  *RunCommandTool
}

func (t StartProcessTool) Definition() provider.ToolDefinition {
	return provider.ToolDefinition{Name: "start_process", Description: "Start a long-running command (dev server, watcher, long test run) in the background and return its process id immediately. Use process_output to read its output, list_processes to see status, and stop_process to stop it. Background processes are killed when the session ends. For commands that finish quickly, use run_command instead. Set stdin=true only for a program that will ask questions you intend to answer with send_input; without it the program has no standard input.", InputSchema: schema(`{"type":"object","properties":{"command":{"type":"string"},"stdin":{"type":"boolean","description":"Keep standard input open so send_input can answer the program's prompts"}},"required":["command"],"additionalProperties":false}`)}
}

func (t StartProcessTool) Assess(raw json.RawMessage) (Action, error) {
	var a struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return Action{}, err
	}
	if strings.TrimSpace(a.Command) == "" {
		return Action{}, errors.New("command must not be empty")
	}
	analysis := shell.AnalyzeInWorkspace(a.Command, t.Runner.Workspace)
	return ActionFromAnalysis("start background process: "+a.Command, a.Command, analysis), nil
}

func (t StartProcessTool) Execute(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Command string `json:"command"`
		Stdin   bool   `json:"stdin"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", err
	}
	if err := t.Runner.checkCommandSafety(a.Command); err != nil {
		return "", err
	}
	p, err := t.Manager.start(t.Runner, a.Command, a.Stdin)
	if err != nil {
		return "", err
	}
	result := fmt.Sprintf("started background process %d: %s\nUse process_output with id %d to read its output; stop_process to stop it.", p.ID, a.Command, p.ID)
	if a.Stdin {
		result += fmt.Sprintf(" Its standard input is open: send_input with id %d answers its prompts.", p.ID)
	}
	if p.sandboxWarning != "" {
		result += "\nSandbox warning: " + p.sandboxWarning
	}
	return result, nil
}

// ListProcessesTool reports every background process and its status.
type ListProcessesTool struct{ Manager *ProcessManager }

func (t ListProcessesTool) Definition() provider.ToolDefinition {
	return provider.ToolDefinition{Name: "list_processes", Description: "List background processes started this session with their ids, commands, status, and uptime.", InputSchema: schema(`{"type":"object","properties":{},"additionalProperties":false}`)}
}
func (t ListProcessesTool) Assess(json.RawMessage) (Action, error) {
	return Action{Risk: RiskRead, Summary: "list background processes"}, nil
}
func (t ListProcessesTool) Execute(context.Context, json.RawMessage) (string, error) {
	infos := t.Manager.Snapshot()
	if len(infos) == 0 {
		return "No background processes have been started this session.", nil
	}
	var b strings.Builder
	for _, info := range infos {
		fmt.Fprintf(&b, "[%d] %s — %s (started %s ago)\n", info.ID, info.Command, info.Status, time.Since(info.Started).Round(time.Second))
	}
	return b.String(), nil
}

// ProcessOutputTool returns a background process's recent output.
type ProcessOutputTool struct{ Manager *ProcessManager }

func (t ProcessOutputTool) Definition() provider.ToolDefinition {
	return provider.ToolDefinition{Name: "process_output", Description: "Read the output of a background process: how it started and the most recent part, 64 KiB in all. Optionally limit to the last N lines with tail_lines.", InputSchema: schema(`{"type":"object","properties":{"id":{"type":"integer","minimum":1},"tail_lines":{"type":"integer","minimum":1,"maximum":2000}},"required":["id"],"additionalProperties":false}`)}
}
func (t ProcessOutputTool) Assess(raw json.RawMessage) (Action, error) {
	return Action{Risk: RiskRead, Summary: "read background process output"}, nil
}
func (t ProcessOutputTool) Execute(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		ID        int `json:"id"`
		TailLines int `json:"tail_lines"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", err
	}
	p, err := t.Manager.get(a.ID)
	if err != nil {
		return "", err
	}
	p.mu.Lock()
	out := p.output.String()
	p.mu.Unlock()
	if a.TailLines > 0 {
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if len(lines) > a.TailLines {
			lines = lines[len(lines)-a.TailLines:]
		}
		out = strings.Join(lines, "\n")
	}
	status := p.status()
	if strings.TrimSpace(out) == "" {
		return fmt.Sprintf("[%d] %s — no output yet", a.ID, status), nil
	}
	return fmt.Sprintf("[%d] %s\n%s", a.ID, status, out), nil
}

// StopProcessTool terminates one background process (and its whole process
// group). It can only affect processes this session started, so it carries
// read-level risk.
type StopProcessTool struct{ Manager *ProcessManager }

func (t StopProcessTool) Definition() provider.ToolDefinition {
	return provider.ToolDefinition{Name: "stop_process", Description: "Stop a background process started this session. Kills the whole process group so descendants do not linger.", InputSchema: schema(`{"type":"object","properties":{"id":{"type":"integer","minimum":1}},"required":["id"],"additionalProperties":false}`)}
}
func (t StopProcessTool) Assess(json.RawMessage) (Action, error) {
	return Action{Risk: RiskRead, Summary: "stop a background process this session started"}, nil
}
func (t StopProcessTool) Execute(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", err
	}
	p, err := t.Manager.get(a.ID)
	if err != nil {
		return "", err
	}
	if !p.running() {
		return fmt.Sprintf("process %d already exited (%s)", a.ID, p.status()), nil
	}
	p.mu.Lock()
	cancel := p.cancel
	p.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	// Wait on the command's completion signal rather than polling. The bound
	// keeps a broken platform kill primitive from hanging the TUI.
	p.mu.Lock()
	doneCh := p.doneCh
	p.mu.Unlock()
	if doneCh != nil {
		timer := time.NewTimer(stopWait)
		select {
		case <-doneCh:
			timer.Stop()
		case <-timer.C:
			return "", fmt.Errorf("timed out waiting for process %d to stop", a.ID)
		}
	}
	return fmt.Sprintf("stopped process %d (%s)", a.ID, p.Command), nil
}

// SendInputTool writes to the standard input of a background process that
// was started with it kept open. It is how a program's own question ("Proceed?
// [y/N]", "Enter a name:") gets an answer without a terminal.
//
// It is not how a password is supplied. The model must never hold one; a
// step that needs one goes to the person through the terminal hand-off.
type SendInputTool struct {
	Manager *ProcessManager
	Runner  *RunCommandTool
}

func (t SendInputTool) Definition() provider.ToolDefinition {
	return provider.ToolDefinition{Name: "send_input", Description: "Send text to the standard input of a background process started with start_process and stdin=true, to answer a question it asked. A newline is added unless newline=false. Returns the output the process produced in the next moment. Set end_input=true to close its input when it should read no more. Never send a password or other secret: use " + HandoffToolName + " for a step that needs one.", InputSchema: schema(`{"type":"object","properties":{"id":{"type":"integer","minimum":1},"text":{"type":"string"},"newline":{"type":"boolean","description":"Append a newline (default true)"},"end_input":{"type":"boolean","description":"Close standard input after sending"}},"required":["id","text"],"additionalProperties":false}`)}
}

type sendInput struct {
	ID       int    `json:"id"`
	Text     string `json:"text"`
	Newline  *bool  `json:"newline"`
	EndInput bool   `json:"end_input"`
}

// Assess reports the input as the command the process is running, built the
// way every command action is. An answer of "y" to a program's confirmation
// is that program acting, so the rules, credential and publication checks and
// one-time confirmations that applied to starting it apply to feeding it.
func (t SendInputTool) Assess(raw json.RawMessage) (Action, error) {
	var a sendInput
	if err := json.Unmarshal(raw, &a); err != nil {
		return Action{}, err
	}
	p, err := t.Manager.get(a.ID)
	if err != nil {
		return Action{}, err
	}
	shown := strings.TrimSpace(a.Text)
	if len(shown) > 80 {
		shown = shown[:80] + "…"
	}
	if shown == "" {
		shown = "(empty line)"
	}
	workspace := ""
	if t.Runner != nil {
		workspace = t.Runner.Workspace
	}
	action := ActionFromAnalysis(fmt.Sprintf("send input to background process %d (%s): %s", a.ID, p.Command, shown), p.Command, shell.AnalyzeInWorkspace(p.Command, workspace))
	// Feeding a program is never the read-only use of it.
	action.ReadOnly, action.ReadOnlyOutside = false, false
	return action, nil
}

func (t SendInputTool) Execute(ctx context.Context, raw json.RawMessage) (string, error) {
	var a sendInput
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", err
	}
	p, err := t.Manager.get(a.ID)
	if err != nil {
		return "", err
	}
	text := a.Text
	if a.Newline == nil || *a.Newline {
		text += "\n"
	}
	p.mu.Lock()
	stdin, done, before := p.stdin, p.done, p.output.Written()
	p.mu.Unlock()
	if done {
		return "", fmt.Errorf("process %d has exited (%s); there is nothing to send input to", a.ID, p.status())
	}
	if stdin == nil {
		return "", fmt.Errorf("process %d has no open standard input: start it with start_process and stdin=true to answer its prompts", a.ID)
	}
	if _, err := io.WriteString(stdin, text); err != nil {
		return "", fmt.Errorf("send input to process %d: %w", a.ID, err)
	}
	if a.EndInput {
		p.mu.Lock()
		p.stdin = nil
		p.mu.Unlock()
		_ = stdin.Close()
	}
	// Give the program a moment to respond, so the answer usually comes
	// back with the call that asked for it.
	timer := time.NewTimer(700 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-p.doneCh:
	case <-timer.C:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	p.mu.Lock()
	out := p.output.since(before)
	p.mu.Unlock()
	status := p.status()
	if strings.TrimSpace(out) == "" {
		return fmt.Sprintf("[%d] %s — input sent; no new output yet (process_output shows more)", a.ID, status), nil
	}
	return fmt.Sprintf("[%d] %s — input sent; new output:\n%s", a.ID, status, strings.TrimRight(out, "\n")), nil
}
