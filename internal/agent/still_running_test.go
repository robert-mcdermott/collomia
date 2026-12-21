package agent

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"github.com/robert-mcdermott/collomia/internal/completionpolicy"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/taskmode"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

func slowCommandAgent(t *testing.T, policy completionpolicy.Policy, command string, seen *[]provider.Request, summary *string) (*Agent, *tools.ProcessManager) {
	t.Helper()
	workspace := t.TempDir()
	cfg := appconfig.Defaults()
	cfg.Permissions.Sandbox = "off" // the hand-off, not the sandbox, is under test
	registry, _, processes, err := tools.Builtins(workspace, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(processes.StopAll)
	client := &fakeClient{chat: func(call int, request provider.Request) (provider.Response, error) {
		*seen = append(*seen, request)
		if call == 1 {
			return provider.Response{ToolCalls: []provider.ToolCall{{ID: "call_1", Name: "run_command", Arguments: json.RawMessage(`{"command":"` + command + `","timeout_seconds":1}`)}}}, nil
		}
		return provider.Response{Content: "The tests are still running."}, nil
	}}
	a := New(Options{Client: client, ProviderName: "fake", Model: "model", ProviderConfig: appconfig.Provider{MaxTokens: 100}, Workspace: workspace, Registry: registry, Permissions: permission.New(appconfig.Permissions{Mode: "autopilot"}, nil), TaskMode: taskmode.Developer, Completion: policy, MaxIterations: 6})
	_, _ = a.Run(t.Context(), "run the tests", func(e event.Event) {
		if e.Kind == event.KindTurnEnd {
			*summary = e.Text
		}
	})
	return a, processes
}

func toolResult(requests []provider.Request) string {
	last := requests[len(requests)-1]
	for _, message := range last.Messages {
		if message.Role == "tool" {
			return message.Content
		}
	}
	return ""
}

// Under the lean prompt a command that outlives its timeout is left running,
// the model is told it has not finished, and a test command in that state is
// not reported as having passed.
func TestLeanTurnLeavesASlowCommandRunning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell")
	}
	var requests []provider.Request
	var summary string
	// `go test` in the text makes the command one the summary would credit.
	_, processes := slowCommandAgent(t, completionpolicy.Trust, "sleep 4 && go test ./...", &requests, &summary)
	if len(requests) < 2 {
		t.Fatalf("the turn made %d requests", len(requests))
	}
	result := toolResult(requests)
	for _, want := range []string{"left running as background process 1", "NOT finished", "process_output with id 1", "stop_process with id 1"} {
		if !strings.Contains(result, want) {
			t.Errorf("the tool result lacks %q:\n%s", want, result)
		}
	}
	if strings.Contains(result, "Tool error") || strings.Contains(result, "terminated") {
		t.Errorf("a command that is still running was reported as an error:\n%s", result)
	}
	snapshot := processes.Snapshot()
	if len(snapshot) != 1 || !snapshot[0].Running {
		t.Fatalf("the command is not a running background process: %+v", snapshot)
	}
	if strings.Contains(summary, "passed") {
		t.Errorf("the turn summary credits a test run that has not finished: %q", summary)
	}
}

// The strict controller keeps the termination it reasons about.
func TestStrictTurnStillTerminatesASlowCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell")
	}
	var requests []provider.Request
	var summary string
	_, processes := slowCommandAgent(t, completionpolicy.Strict, "sleep 4", &requests, &summary)
	if len(requests) < 2 {
		t.Fatalf("the turn made %d requests", len(requests))
	}
	result := toolResult(requests)
	if !strings.Contains(result, "timed out after 1 seconds") || strings.Contains(result, "left running") {
		t.Errorf("strict should report a terminated command:\n%s", result)
	}
	if len(processes.Snapshot()) != 0 {
		t.Fatalf("strict left a command running: %+v", processes.Snapshot())
	}
}
