package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/shell"
)

// HandoffToolName is the tool that hands a command to the user's terminal.
const HandoffToolName = "run_in_user_terminal"

// handoffOutputCap bounds how much of a handed-off command's output returns
// to the model.
const handoffOutputCap = 64 * 1024

// HandoffResult is what comes back from a command the user ran themselves.
type HandoffResult struct {
	Output   string
	ExitCode int
	// Clipped reports that Output is the end of a longer transcript.
	Clipped bool
}

// HandoffSupported reports whether this platform can hand a command to the
// user's terminal. The script that captures output is POSIX shell.
func HandoffSupported() bool { return runtime.GOOS != "windows" }

// HandoffTool hands one command to the user to run in their own terminal.
//
// Some steps cannot be done by an agent and should not be: `sudo`, an
// interactive sign-in, anything that asks for a password or a second factor.
// The model must never be given a password to type, and a sandboxed command
// with no terminal cannot answer the prompt anyway. So the runtime shows the
// exact command, the person approves it, and it runs attached to their
// terminal, outside the sandbox, with their environment and privileges. What
// they type goes to the program and nowhere else; the model receives the
// output and the exit status.
//
// Run is supplied by the interactive application. Without one the tool is not
// registered: a headless run has no terminal and nobody to type.
type HandoffTool struct {
	Workspace string
	Run       func(ctx context.Context, command string) (HandoffResult, error)
}

func (t HandoffTool) Definition() provider.ToolDefinition {
	return provider.ToolDefinition{
		Name:        HandoffToolName,
		Description: "Hand ONE command to the user to run in their own terminal, outside the sandbox, with their privileges. Use it only for a step you cannot do yourself because it needs the user's password or their own sign-in: sudo, an interactive login, a prompt for a second factor. The user is shown the exact command and must approve it every time; whatever they type goes to the program, never to you. You receive the command's output and exit status. Never put a password or secret in the command. Keep it to the one privileged step, and do everything else with run_command.",
		InputSchema: schema(`{"type":"object","properties":{"command":{"type":"string","description":"The exact command the user will run"},"reason":{"type":"string","description":"One sentence telling the user why this needs them"}},"required":["command","reason"],"additionalProperties":false}`),
	}
}

type handoffInput struct {
	Command string `json:"command"`
	Reason  string `json:"reason"`
}

func (t HandoffTool) parse(raw json.RawMessage) (handoffInput, error) {
	var input handoffInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return input, err
	}
	input.Command = strings.TrimSpace(input.Command)
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Command == "" {
		return input, errors.New("command must not be empty")
	}
	if input.Reason == "" {
		return input, errors.New("reason must say why the user has to run this")
	}
	return input, nil
}

// Assess describes the command exactly as run_command would, then marks it
// as needing a person every time. Nothing confines this command, so no
// autonomy mode, rule or session grant may approve it on someone's behalf;
// a deny rule and the catastrophic-command refusals still apply.
func (t HandoffTool) Assess(raw json.RawMessage) (Action, error) {
	input, err := t.parse(raw)
	if err != nil {
		return Action{}, err
	}
	action := ActionFromAnalysis("you run, in your terminal: "+input.Command, input.Command, shell.AnalyzeInWorkspace(input.Command, t.Workspace))
	action.ReadOnly, action.ReadOnlyOutside, action.Sandboxed = false, false, false
	action.ConfirmReasons = append([]string{"runs in your terminal, outside the sandbox, with your privileges (" + input.Reason + ")"}, action.ConfirmReasons...)
	return action, nil
}

func (t HandoffTool) Execute(ctx context.Context, raw json.RawMessage) (string, error) {
	input, err := t.parse(raw)
	if err != nil {
		return "", err
	}
	if t.Run == nil {
		return "", errors.New("no terminal is attached to hand this command to; ask the user to run it and tell you the result")
	}
	result, err := t.Run(ctx, input.Command)
	if err != nil {
		return "", err
	}
	out := strings.TrimRight(result.Output, "\n")
	if out == "" {
		out = "(the command printed nothing)"
	}
	if result.Clipped {
		out = "… earlier output omitted …\n" + out
	}
	if result.ExitCode != 0 {
		return out, &completedCommandError{fmt.Errorf("the command the user ran exited with status %d", result.ExitCode)}
	}
	return "The user ran the command in their terminal. It exited with status 0.\n" + out, nil
}

// Handoff is a command prepared to run attached to the user's terminal.
type Handoff struct {
	// Cmd is ready to be started with the terminal as its standard streams.
	Cmd *exec.Cmd
	dir string
}

// PrepareHandoff builds the process that runs command for the user. The
// caller starts Cmd with the terminal attached, then calls Finish.
//
// The command's output is copied to a file as it is shown, so the model can
// be told what happened. Standard input stays the terminal, and a program
// such as sudo that reads a password does so from the terminal device, so
// nothing the person types is captured.
func PrepareHandoff(workspace, command string) (*Handoff, error) {
	if !HandoffSupported() {
		return nil, errors.New("handing a command to the terminal is not supported on this platform")
	}
	dir, err := os.MkdirTemp("", "collo-handoff-")
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("/bin/sh", "-c", handoffScript(command))
	cmd.Dir = workspace
	cmd.Env = append(os.Environ(),
		"COLLO_HANDOFF_COMMAND_TEXT="+command,
		"COLLO_HANDOFF_OUTPUT="+filepath.Join(dir, "output"),
		"COLLO_HANDOFF_STATUS="+filepath.Join(dir, "status"))
	return &Handoff{Cmd: cmd, dir: dir}, nil
}

// handoffScript wraps the command so that its output is kept and its exit
// status survives the pipe to tee. The command runs in a subshell: an `exit`
// in it must not skip recording the status.
func handoffScript(command string) string {
	return `printf '\n── Collomia is handing this command to you. It runs as you, outside the sandbox. ──\n$ %s\n\n' "$COLLO_HANDOFF_COMMAND_TEXT"
{ (
unset COLLO_HANDOFF_COMMAND_TEXT COLLO_HANDOFF_OUTPUT COLLO_HANDOFF_STATUS
` + command + `
)
echo $? > "$COLLO_HANDOFF_STATUS"
} 2>&1 | tee "$COLLO_HANDOFF_OUTPUT"
printf '\n── Finished with exit status %s. Press Enter to return to Collomia. ──' "$(cat "$COLLO_HANDOFF_STATUS" 2>/dev/null || echo unknown)"
read -r _ </dev/tty 2>/dev/null || true
`
}

// Finish reads back what the command printed and how it exited, and removes
// the temporary files. runErr is the error from running Cmd.
func (h *Handoff) Finish(runErr error) (HandoffResult, error) {
	defer os.RemoveAll(h.dir)
	status, statusErr := os.ReadFile(filepath.Join(h.dir, "status"))
	if statusErr != nil {
		if runErr != nil {
			return HandoffResult{}, fmt.Errorf("the command did not run to completion in the terminal: %w", runErr)
		}
		return HandoffResult{}, errors.New("the command did not run to completion in the terminal, so its result is unknown: check the current state before repeating it")
	}
	code, err := strconv.Atoi(strings.TrimSpace(string(status)))
	if err != nil {
		return HandoffResult{}, fmt.Errorf("the command's exit status could not be read: %q", strings.TrimSpace(string(status)))
	}
	data, _ := os.ReadFile(filepath.Join(h.dir, "output"))
	result := HandoffResult{ExitCode: code}
	if len(data) > handoffOutputCap {
		data = data[len(data)-handoffOutputCap:]
		result.Clipped = true
	}
	result.Output = strings.ToValidUTF8(string(data), "\uFFFD")
	return result, nil
}

// Discard removes the temporary files of a hand-off that was never run.
func (h *Handoff) Discard() { _ = os.RemoveAll(h.dir) }
