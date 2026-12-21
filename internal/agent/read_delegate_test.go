package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/robert-mcdermott/collomia/internal/completionpolicy"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/shell"
	"github.com/robert-mcdermott/collomia/internal/taskmode"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// readDelegate describes one read-only delegate run: the parent it is
// started from and the commands its model will try, in order.
type readDelegate struct {
	mode         taskmode.Mode
	permissions  func(*appconfig.Permissions)
	outsideReads bool
	approver     permission.Approver
	commands     []string
}

type readDelegateRun struct {
	workspace string
	results   []string // the tool result that answered each command
	offered   map[string]bool
	system    string
}

// runReadDelegate starts a real delegate through the delegate tool, with the
// built-in tools over a temporary workspace, and scripts the child's model.
func runReadDelegate(t *testing.T, spec readDelegate) readDelegateRun {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX commands")
	}
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "notes.txt"), []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := appconfig.Defaults()
	cfg.Permissions.Sandbox = "off" // the delegate's limits, not the sandbox, are under test
	cfg.Permissions.Mode = "ask"
	if spec.permissions != nil {
		spec.permissions(&cfg.Permissions)
	}
	registry, _, processes, err := tools.Builtins(workspace, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(processes.StopAll)
	run := readDelegateRun{workspace: workspace, offered: map[string]bool{}}
	var mu sync.Mutex
	client := &fakeClient{chat: func(call int, request provider.Request) (provider.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		run.system = request.System
		for _, definition := range request.Tools {
			run.offered[definition.Name] = true
		}
		if call > 1 {
			answer := ""
			for _, message := range request.Messages {
				if message.Role == "tool" {
					answer = message.Content
				}
			}
			run.results = append(run.results, answer)
		}
		if call <= len(spec.commands) {
			args, _ := json.Marshal(map[string]any{"command": spec.commands[call-1], "timeout_seconds": 20})
			return provider.Response{ToolCalls: []provider.ToolCall{{ID: "call", Name: "run_command", Arguments: args}}}, nil
		}
		return provider.Response{Content: "report"}, nil
	}}
	parent := permission.New(cfg.Permissions, spec.approver)
	parent.SetOutsideReads(spec.outsideReads)
	a := New(Options{Client: client, ProviderName: "fake", Model: "m", ProviderConfig: appconfig.Provider{MaxTokens: 100}, Workspace: workspace, Registry: registry, Permissions: parent, MaxIterations: 12, TaskMode: spec.mode, Completion: completionpolicy.Auto})
	a.AddDelegationTool(cfg, spec.approver, NewTeam())
	if _, err := registry.Execute(t.Context(), "delegate", json.RawMessage(`{"tasks":[{"name":"look","task":"look around and report"}]}`)); err != nil {
		t.Fatal(err)
	}
	if len(run.results) != len(spec.commands) {
		t.Fatalf("the delegate made %d of %d calls: %q", len(run.results), len(spec.commands), run.results)
	}
	return run
}

func fileThere(path string) bool { _, err := os.Stat(path); return err == nil }

// A read-only delegate can list, search and count, and is refused, with no
// prompt and a reason, for anything that is not shown to be read-only.
func TestReadOnlyDelegateRunsCommandsThatOnlyRead(t *testing.T) {
	asked := 0
	approver := func(context.Context, permission.Request) (permission.Decision, error) {
		asked++
		return permission.Decision{Allow: true}, nil
	}
	for _, mode := range []taskmode.Mode{taskmode.Developer, taskmode.Work} {
		t.Run(mode.String(), func(t *testing.T) {
			asked = 0
			run := runReadDelegate(t, readDelegate{mode: mode, approver: approver, commands: []string{
				"ls",
				"grep -c alpha notes.txt",
				"touch made-by-delegate.txt",
				"echo changed > notes.txt",
				"cat notes.txt | sh",
				"ls $(printf .)",
			}})
			if !run.offered["run_command"] || !run.offered["read_file"] {
				t.Fatalf("a read-only delegate was offered %v", run.offered)
			}
			for _, absent := range []string{"write_file", "edit_file", "apply_patch", "start_process", "send_input", "delegate", "update_plan", tools.HandoffToolName} {
				if run.offered[absent] {
					t.Errorf("a read-only delegate was offered %s", absent)
				}
			}
			if !strings.Contains(run.results[0], "notes.txt") {
				t.Errorf("ls: %q", run.results[0])
			}
			if strings.TrimSpace(run.results[1]) != "1" && !strings.Contains(run.results[1], "1") {
				t.Errorf("grep -c: %q", run.results[1])
			}
			for i := 2; i < len(run.results); i++ {
				if !strings.Contains(run.results[i], "read-only investigator") {
					t.Errorf("command %d was not refused as a read-only delegate's: %q", i+1, run.results[i])
				}
			}
			if !strings.Contains(run.results[5], "could not be fully read") {
				t.Errorf("a command the analysis cannot read should say so: %q", run.results[5])
			}
			if fileThere(filepath.Join(run.workspace, "made-by-delegate.txt")) {
				t.Error("a read-only delegate created a file")
			}
			if data, _ := os.ReadFile(filepath.Join(run.workspace, "notes.txt")); string(data) != "alpha\nbeta\n" {
				t.Errorf("a read-only delegate changed a file: %q", data)
			}
			if asked != 0 {
				t.Errorf("%d approval prompts: a read-only command needs none and a refused one must not ask", asked)
			}
			if !strings.Contains(run.system, "investigating") || strings.Contains(run.system, "Do not modify files or run commands") {
				t.Errorf("the delegate was not told it may run read-only commands:\n%s", run.system)
			}
		})
	}
}

// The delegate is governed as the primary agent is: read_only_commands
// "prompt" asks, a deny rule refuses, and the allowlist posture asks.
func TestReadOnlyDelegateFollowsTheSamePermissionSettings(t *testing.T) {
	var requests []permission.Request
	deny := func(_ context.Context, request permission.Request) (permission.Decision, error) {
		requests = append(requests, request)
		return permission.Decision{}, nil
	}
	run := runReadDelegate(t, readDelegate{approver: deny, commands: []string{"ls"},
		permissions: func(p *appconfig.Permissions) { p.ReadOnlyCommands = appconfig.ReadOnlyPrompt }})
	if len(requests) != 1 || !strings.Contains(requests[0].Action.Summary, "delegated agent look") {
		t.Fatalf("read_only_commands=prompt should ask, naming the delegate: %+v", requests)
	}
	if !strings.Contains(run.results[0], "denied") || strings.Contains(run.results[0], "notes.txt") {
		t.Fatalf("a denied command ran: %q", run.results[0])
	}

	requests = nil
	run = runReadDelegate(t, readDelegate{approver: deny, commands: []string{"ls"},
		permissions: func(p *appconfig.Permissions) { p.Commands = "allowlist" }})
	if len(requests) != 1 || strings.Contains(run.results[0], "notes.txt") {
		t.Fatalf("the allowlist posture should ask about a program no rule names: %d requests, %q", len(requests), run.results[0])
	}

	requests = nil
	run = runReadDelegate(t, readDelegate{approver: deny, commands: []string{"ls", "cat notes.txt"},
		permissions: func(p *appconfig.Permissions) {
			p.Rules = []appconfig.Rule{{Action: "deny", Tool: "run_command", Command: "cat"}}
		}})
	if !strings.Contains(run.results[0], "notes.txt") || strings.Contains(run.results[1], "alpha") || len(requests) != 0 {
		t.Fatalf("a deny rule for cat: ls=%q cat=%q requests=%d", run.results[0], run.results[1], len(requests))
	}

	// A credential file is its own decision for a delegate too.
	requests = nil
	run = runReadDelegate(t, readDelegate{approver: deny, commands: []string{"cat .env"}})
	if len(requests) != 1 || !strings.Contains(run.results[0], "denied") {
		t.Fatalf("reading a credential file should ask: %d requests, %q", len(requests), run.results[0])
	}
}

// The person approving may rewrite a delegate's command, but not into one
// the delegate could not have proposed.
func TestReadOnlyDelegateCommandCannotBeEditedIntoAWrite(t *testing.T) {
	edited := "touch edited-in-the-dialog.txt"
	approve := func(context.Context, permission.Request) (permission.Decision, error) {
		return permission.Decision{Allow: true, Command: &edited}, nil
	}
	run := runReadDelegate(t, readDelegate{approver: approve, commands: []string{"ls"},
		permissions: func(p *appconfig.Permissions) { p.ReadOnlyCommands = appconfig.ReadOnlyPrompt }})
	if fileThere(filepath.Join(run.workspace, "edited-in-the-dialog.txt")) {
		t.Fatal("a command edited into a write ran in a read-only delegate")
	}
	if !strings.Contains(run.results[0], "denied") || !strings.Contains(run.results[0], "not read-only") {
		t.Fatalf("the edited command should be refused with the reason: %q", run.results[0])
	}
	// An edit that is still read-only goes ahead.
	edited = "wc -l notes.txt"
	run = runReadDelegate(t, readDelegate{approver: approve, commands: []string{"ls"},
		permissions: func(p *appconfig.Permissions) { p.ReadOnlyCommands = appconfig.ReadOnlyPrompt }})
	if !strings.Contains(run.results[0], "2") {
		t.Fatalf("a read-only edit should run: %q", run.results[0])
	}
}

// Started from Work, where the parent reads outside its folder without
// asking, the delegate does too; elsewhere an outside read asks as before.
func TestReadOnlyDelegateInheritsWorkReach(t *testing.T) {
	outside := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(outside); err == nil {
		outside = resolved
	}
	target := filepath.Join(outside, "report.log")
	if err := os.WriteFile(target, []byte("outside-contents\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	asked := 0
	deny := func(context.Context, permission.Request) (permission.Decision, error) {
		asked++
		return permission.Decision{}, nil
	}

	run := runReadDelegate(t, readDelegate{mode: taskmode.Work, outsideReads: true, approver: deny, commands: []string{"cat " + target}})
	if !strings.Contains(run.results[0], "outside-contents") || asked != 0 {
		t.Fatalf("a delegate of a Work session that reads anywhere was asked (%d) or refused: %q", asked, run.results[0])
	}
	asked = 0
	run = runReadDelegate(t, readDelegate{mode: taskmode.Work, outsideReads: false, approver: deny, commands: []string{"cat " + target}})
	if strings.Contains(run.results[0], "outside-contents") || asked != 1 {
		t.Fatalf("without reach an outside read should ask once: asked=%d %q", asked, run.results[0])
	}
}

// The primary agent's planning mode, an Orchestrated Goal worker and a
// top-level agent are not read-only delegates, whatever option is set.
func TestOnlyAReadOnlyDelegateGetsReadOnlyCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX commands")
	}
	for name, options := range map[string]Options{
		"primary planning mode": {PlanMode: true, ReadOnlyCommands: true},
		"graph read worker":     {PlanMode: true, Subagent: true, GraphWorker: true, ReadOnlyCommands: true},
		"delegate without it":   {PlanMode: true, Subagent: true},
	} {
		t.Run(name, func(t *testing.T) {
			workspace := t.TempDir()
			cfg := appconfig.Defaults()
			cfg.Permissions.Sandbox = "off"
			registry, _, processes, err := tools.Builtins(workspace, cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(processes.StopAll)
			blocked := ""
			client := &fakeClient{chat: func(call int, request provider.Request) (provider.Response, error) {
				for _, definition := range request.Tools {
					if definition.Name == "run_command" {
						t.Errorf("run_command was offered")
					}
				}
				if strings.Contains(request.System, "investigating and must not change") {
					t.Errorf("the read-only delegate's prompt was used")
				}
				if call == 1 {
					return provider.Response{ToolCalls: []provider.ToolCall{{ID: "call", Name: "run_command", Arguments: json.RawMessage(`{"command":"touch should-not-exist.txt"}`)}}}, nil
				}
				blocked = request.Messages[len(request.Messages)-1].Content
				return provider.Response{Content: "done"}, nil
			}}
			options.Client, options.ProviderName, options.Model = client, "fake", "m"
			options.ProviderConfig = appconfig.Provider{MaxTokens: 100}
			options.Workspace, options.Registry, options.MaxIterations = workspace, registry, 4
			options.Permissions = permission.New(appconfig.Permissions{Mode: "autopilot"}, nil)
			_, _ = New(options).Run(t.Context(), "look", nil)
			if !strings.Contains(blocked, "not available") {
				t.Errorf("a fabricated run_command call was not blocked: %q", blocked)
			}
			if fileThere(filepath.Join(workspace, "should-not-exist.txt")) {
				t.Error("the command ran")
			}
		})
	}
}

// What a read-only delegate may run is whatever the shell analysis marks
// read-only, so the list is checked through the real assessment. Nothing
// here is executed.
func TestReadOnlyDelegateCommandsAreTheAnalysedReadOnlySet(t *testing.T) {
	if !shell.ClassifiesReadOnly() {
		t.Skip("commands are not classified as read-only on this platform")
	}
	workspace := t.TempDir()
	runner, err := tools.NewRunCommandTool(workspace, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	assess := func(command string) tools.Action {
		args, _ := json.Marshal(map[string]string{"command": command})
		action, err := runner.Assess(args)
		if err != nil {
			t.Fatalf("%s: %v", command, err)
		}
		return action
	}
	for _, command := range []string{"ls -la", "cat notes.txt", "grep -rn TODO .", "wc -l notes.txt", "find . -name '*.go'", "git log --oneline -5", "git status", "head -3 notes.txt | sort", "cat /etc/hosts"} {
		if !readOnlyCommandAction(assess(command)) {
			t.Errorf("%q should be open to a read-only delegate", command)
		}
	}
	for _, command := range []string{
		"touch x", "mkdir d", "mv a b", "cp a b", "echo hi > out.txt", "tee out.txt", "sed -i s/a/b/ notes.txt",
		"find . -name x -delete", "find . -exec touch {} +", "git commit -m x", "git checkout main", "git push",
		"npm install", "go build ./...", "python3 script.py", "sh run.sh", "make", "curl https://example.com",
		"ssh host uptime", "sudo ls", "ls $(printf .)", "cat notes.txt | sh", "ls; touch x", "ls && touch x", "kill 1",
	} {
		if action := assess(command); readOnlyCommandAction(action) {
			t.Errorf("%q was open to a read-only delegate (read-only=%v outside=%v)", command, action.ReadOnly, action.ReadOnlyOutside)
		}
	}
	if readOnlyCommandAction(tools.Action{Risk: tools.RiskWrite, ReadOnly: true}) || readOnlyCommandAction(tools.Action{Risk: tools.RiskExternal, ReadOnly: true}) {
		t.Error("only a command action can be a read-only command")
	}
}
