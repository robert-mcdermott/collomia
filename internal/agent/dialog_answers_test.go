package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/robert-mcdermott/collomia/internal/completionpolicy"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/sandbox"
	"github.com/robert-mcdermott/collomia/internal/taskmode"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// dialogRun sends one run_command call through an agent whose approval dialog
// gives the stated answer, and returns the tool result the model then saw.
//
// Every command in this file only creates an empty file inside the test's
// temporary directory, so a defect in what is being tested can do no more
// than create one.
func dialogRun(t *testing.T, proposed string, approver permission.Approver, settings appconfig.Permissions) (result string, decisions []*event.Permission, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX command fixture")
	}
	dir = t.TempDir()
	command, err := tools.NewRunCommandTool(dir, nil, 4096)
	if err != nil {
		t.Fatal(err)
	}
	command.SandboxMode = sandbox.ModeOff
	settings.Mode = "ask"
	a := New(Options{Workspace: dir, Registry: tools.NewRegistry(command), Permissions: permission.New(settings, approver), TaskMode: taskmode.Work, Completion: completionpolicy.Trust})
	arguments, err := json.Marshal(map[string]string{"command": proposed})
	if err != nil {
		t.Fatal(err)
	}
	a.client = scripted("Done.", provider.Response{ToolCalls: []provider.ToolCall{call("one", "run_command", string(arguments))}})
	if _, err := a.Run(t.Context(), "go", func(e event.Event) {
		if e.Kind == event.KindPermissionDecision {
			decisions = append(decisions, e.Permission)
		}
	}); err != nil {
		t.Fatal(err)
	}
	for _, message := range a.messages {
		if message.Role == "tool" && message.ToolCallID == "one" {
			result = message.Content
		}
	}
	return result, decisions, dir
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func TestGuidanceOnADenialReachesTheModel(t *testing.T) {
	result, decisions, dir := dialogRun(t, "touch made.txt", func(context.Context, permission.Request) (permission.Decision, error) {
		return permission.Decision{Guidance: "write it under build/ instead"}, nil
	}, appconfig.Permissions{})
	if !strings.Contains(result, "Tool denied by the user, who said: write it under build/ instead") {
		t.Fatalf("tool result = %q", result)
	}
	if len(decisions) != 1 || decisions[0].Allowed {
		t.Fatalf("decisions = %+v", decisions)
	}
	if exists(dir, "made.txt") {
		t.Fatal("the denied command ran")
	}
}

func TestAnEditedCommandIsWhatRuns(t *testing.T) {
	edited := "touch edited.txt && echo ran-the-edit"
	editable := false
	result, decisions, dir := dialogRun(t, "touch proposed.txt", func(_ context.Context, request permission.Request) (permission.Decision, error) {
		editable = request.Editable
		return permission.Decision{Allow: true, Command: &edited}, nil
	}, appconfig.Permissions{})
	if !editable {
		t.Fatal("a native command was not offered for editing")
	}
	if exists(dir, "proposed.txt") {
		t.Fatal("the proposed command ran")
	}
	if !exists(dir, "edited.txt") {
		t.Fatal("the edited command did not run")
	}
	// The model must be told, before the output, that what ran is not what
	// it asked for.
	if !strings.HasPrefix(result, "The user edited this command before approving it. What ran was:\n"+edited) || !strings.Contains(result, "ran-the-edit") {
		t.Fatalf("tool result = %q", result)
	}
	// The record shows the proposal as not run and the edit as what was.
	if len(decisions) != 2 {
		t.Fatalf("decisions = %d, want the proposal and the edit", len(decisions))
	}
	proposal, final := decisions[0], decisions[1]
	if proposal.Allowed || !strings.Contains(proposal.Summary, "proposed.txt") {
		t.Fatalf("proposal recorded as %+v", proposal)
	}
	if !final.Allowed || final.Source != permission.EditedGrant || !strings.Contains(final.Summary, "edited.txt") {
		t.Fatalf("edit recorded as %+v", final)
	}
}

// An edited command goes back through policy. A deny rule stands in here for
// everything a person cannot waive at a dialog; the permission package tests
// the rest without running anything.
func TestAnEditedCommandIsStillSubjectToADenyRule(t *testing.T) {
	edited := "touch refused.txt"
	result, decisions, dir := dialogRun(t, "mkdir proposed", func(context.Context, permission.Request) (permission.Decision, error) {
		return permission.Decision{Allow: true, Command: &edited}, nil
	}, appconfig.Permissions{Rules: []appconfig.Rule{{Action: "deny", Command: "touch"}}})
	if !strings.HasPrefix(result, "Tool denied") {
		t.Fatalf("tool result = %q", result)
	}
	if exists(dir, "refused.txt") || exists(dir, "proposed") {
		t.Fatal("a command ran after the edited one was refused")
	}
	if final := decisions[len(decisions)-1]; final.Allowed || final.Source != "rule" {
		t.Fatalf("final decision = %+v", final)
	}
}
