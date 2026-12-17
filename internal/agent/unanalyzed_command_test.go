package agent

import (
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

// passThroughSandbox stands for a working OS sandbox without needing one: it
// reports write confinement and runs the command as given.
type passThroughSandbox struct{ wrapped int }

func (*passThroughSandbox) Name() string { return "fixture" }
func (*passThroughSandbox) Capabilities() sandbox.Capabilities {
	return sandbox.Capabilities{WriteIsolation: true, NetworkIsolation: sandbox.NetworkFull}
}
func (*passThroughSandbox) Available() error { return nil }
func (b *passThroughSandbox) Wrap(argv []string, _ sandbox.Policy) ([]string, error) {
	b.wrapped++
	return argv, nil
}

type brokenSandbox struct{}

func (brokenSandbox) Name() string                       { return "broken" }
func (brokenSandbox) Capabilities() sandbox.Capabilities { return sandbox.Capabilities{} }
func (brokenSandbox) Available() error                   { return os.ErrNotExist }
func (brokenSandbox) Wrap([]string, sandbox.Policy) ([]string, error) {
	return nil, os.ErrNotExist
}

// The whole path, with no approver as in a headless run: the model sends
// inline code, the permission layer lets the sandbox stand in, and the command
// runs inside it. Before this the turn stopped at "requires interactive
// approval".
func TestAutopilotRunsAnUnanalyzedCommandInsideTheSandbox(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX command fixture")
	}
	run := func(t *testing.T, backend sandbox.Backend, settings appconfig.Permissions) (string, *event.Permission, string) {
		dir := t.TempDir()
		command, err := tools.NewRunCommandTool(dir, nil, 4096)
		if err != nil {
			t.Fatal(err)
		}
		command.SandboxMode, command.Backend = sandbox.ModeAuto, backend
		a := New(Options{Workspace: dir, Registry: tools.NewRegistry(command), Permissions: permission.New(settings, nil), TaskMode: taskmode.Work, Completion: completionpolicy.Trust})
		a.client = scripted("Done.", provider.Response{ToolCalls: []provider.ToolCall{call("inline", "run_command", `{"command":"sh -c 'echo made > out.txt; echo $((6*7))'"}`)}})
		var decision *event.Permission
		if _, err := a.Run(t.Context(), "compute", func(e event.Event) {
			if e.Kind == event.KindPermissionDecision {
				decision = e.Permission
			}
		}); err != nil {
			t.Fatal(err)
		}
		var result string
		for _, message := range a.messages {
			if message.Role == "tool" && message.ToolCallID == "inline" {
				result = message.Content
			}
		}
		return result, decision, dir
	}

	t.Run("sandbox available", func(t *testing.T) {
		backend := &passThroughSandbox{}
		result, decision, dir := run(t, backend, appconfig.Permissions{Mode: "autopilot"})
		if decision == nil || !decision.Allowed || decision.Source != permission.SandboxGrant {
			t.Fatalf("decision=%+v", decision)
		}
		if !strings.Contains(result, "42") || backend.wrapped != 1 {
			t.Fatalf("result=%q wrapped=%d; the command should have run once, inside the sandbox", result, backend.wrapped)
		}
		if _, err := os.Stat(filepath.Join(dir, "out.txt")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("no sandbox", func(t *testing.T) {
		result, decision, dir := run(t, brokenSandbox{}, appconfig.Permissions{Mode: "autopilot"})
		if decision == nil || decision.Allowed || decision.Source != "analysis" {
			t.Fatalf("decision=%+v; without a sandbox the command needs a person", decision)
		}
		if !strings.Contains(result, "requires interactive approval") {
			t.Fatalf("result=%q", result)
		}
		if _, err := os.Stat(filepath.Join(dir, "out.txt")); err == nil {
			t.Fatal("the command ran unconfined")
		}
	})
	t.Run("prompt setting", func(t *testing.T) {
		_, decision, _ := run(t, &passThroughSandbox{}, appconfig.Permissions{Mode: "autopilot", UnanalyzedCommands: "prompt"})
		if decision == nil || decision.Allowed {
			t.Fatalf("decision=%+v; the setting asked for a prompt", decision)
		}
	})
	t.Run("workspace mode", func(t *testing.T) {
		_, decision, _ := run(t, &passThroughSandbox{}, appconfig.Permissions{Mode: "workspace"})
		if decision == nil || decision.Allowed {
			t.Fatalf("decision=%+v; only autopilot lets the sandbox stand in", decision)
		}
	})
}
