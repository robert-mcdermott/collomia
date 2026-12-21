package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// runHandoff runs a prepared hand-off the way the terminal would, minus the
// terminal: with no tty the closing "press Enter" returns at once.
func runHandoff(t *testing.T, workspace, command string) (HandoffResult, error) {
	t.Helper()
	handoff, err := PrepareHandoff(workspace, command)
	if err != nil {
		t.Fatal(err)
	}
	handoff.Cmd.Stdout, handoff.Cmd.Stderr = os.Stderr, os.Stderr
	if testing.Verbose() {
		t.Logf("handing off: %s", command)
	} else {
		handoff.Cmd.Stdout, handoff.Cmd.Stderr = nil, nil
	}
	return handoff.Finish(handoff.Cmd.Run())
}

func TestHandoffCapturesOutputAndExitStatus(t *testing.T) {
	if !HandoffSupported() {
		t.Skip("not supported on this platform")
	}
	workspace := t.TempDir()
	result, err := runHandoff(t, workspace, "echo to-stdout; echo to-stderr 1>&2; pwd")
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 0 || !strings.Contains(result.Output, "to-stdout") || !strings.Contains(result.Output, "to-stderr") {
		t.Fatalf("output or status lost: %+v", result)
	}
	if strings.Contains(result.Output, "Collomia is handing") || strings.Contains(result.Output, "Press Enter") {
		t.Fatalf("the banner the person reads was returned to the model as command output:\n%s", result.Output)
	}
	// A failing command, one that exits its shell, and a multi-line one.
	if result, err = runHandoff(t, workspace, "echo before; false"); err != nil || result.ExitCode != 1 || !strings.Contains(result.Output, "before") {
		t.Fatalf("a failing command: %+v %v", result, err)
	}
	if result, err = runHandoff(t, workspace, "echo leaving; exit 7"); err != nil || result.ExitCode != 7 {
		t.Fatalf("`exit` inside the command lost the status: %+v %v", result, err)
	}
	if result, err = runHandoff(t, workspace, "cat <<'EOT'\nline one\nline two\nEOT\necho after"); err != nil || !strings.Contains(result.Output, "line two") || !strings.Contains(result.Output, "after") {
		t.Fatalf("a multi-line command: %+v %v", result, err)
	}
	// The wrapper's own variables are not handed to the command.
	if result, err = runHandoff(t, workspace, "env | grep -c COLLO_HANDOFF || true"); err != nil || strings.TrimSpace(result.Output) != "0" {
		t.Fatalf("the command saw the wrapper's variables: %+v %v", result, err)
	}
	// Text that breaks the wrapper is reported as not having run, not as success.
	if result, err = runHandoff(t, workspace, "echo hi )"); err == nil {
		t.Fatalf("a command that broke the wrapper was reported as run: %+v", result)
	}
	entries, _ := os.ReadDir(os.TempDir())
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "collo-handoff-") {
			t.Errorf("temporary files were left behind: %s", entry.Name())
		}
	}
}

func TestHandoffToolAlwaysNeedsAPersonAndReportsTruthfully(t *testing.T) {
	workspace := t.TempDir()
	var ran []string
	tool := HandoffTool{Workspace: workspace, Run: func(_ context.Context, command string) (HandoffResult, error) {
		ran = append(ran, command)
		if strings.Contains(command, "fail") {
			return HandoffResult{Output: "sudo: a password is required\n", ExitCode: 1}, nil
		}
		return HandoffResult{Output: "installed\n"}, nil
	}}
	args := json.RawMessage(`{"command":"sudo softwareupdate --install --all","reason":"installing updates needs an administrator password"}`)
	action, err := tool.Assess(args)
	if err != nil {
		t.Fatal(err)
	}
	if len(action.ConfirmReasons) == 0 || !strings.Contains(action.ConfirmReasons[0], "outside the sandbox") || !strings.Contains(action.ConfirmReasons[0], "administrator password") {
		t.Fatalf("the approval must say what this is and why: %v", action.ConfirmReasons)
	}
	if action.Risk != RiskExecute || action.Sandboxed || action.ReadOnly || action.ReadOnlyOutside || action.Command != "sudo softwareupdate --install --all" {
		t.Fatalf("action = %+v", action)
	}
	// Even a command that would be read-only elsewhere asks here.
	listing, err := tool.Assess(json.RawMessage(`{"command":"ls","reason":"x"}`))
	if err != nil || listing.ReadOnly || len(listing.ConfirmReasons) == 0 {
		t.Fatalf("a hand-off was classified as a read-only command: %+v %v", listing, err)
	}
	out, err := tool.Execute(context.Background(), args)
	if err != nil || !strings.Contains(out, "exited with status 0") || !strings.Contains(out, "installed") {
		t.Fatalf("success: %q %v", out, err)
	}
	out, err = tool.Execute(context.Background(), json.RawMessage(`{"command":"sudo fail","reason":"x"}`))
	if err == nil || !CommandExitedNormally(err) || !strings.Contains(out, "a password is required") {
		t.Fatalf("a nonzero exit should be an ordinary command failure with its output: %q %v", out, err)
	}
	if len(ran) != 2 {
		t.Fatalf("ran %v", ran)
	}
	for _, bad := range []string{`{"command":"","reason":"x"}`, `{"command":"ls","reason":" "}`, `{"command":"ls"}`} {
		if _, err := tool.Assess(json.RawMessage(bad)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	// With no terminal the model is told to ask, and nothing runs.
	if _, err := (HandoffTool{Workspace: workspace}).Execute(context.Background(), args); err == nil || !strings.Contains(err.Error(), "ask the user") {
		t.Fatalf("without a terminal: %v", err)
	}
	declined := HandoffTool{Workspace: workspace, Run: func(context.Context, string) (HandoffResult, error) {
		return HandoffResult{}, errors.New("the command did not run to completion in the terminal")
	}}
	if _, err := declined.Execute(context.Background(), args); err == nil {
		t.Fatal("an unfinished hand-off was reported as a result")
	}
}
