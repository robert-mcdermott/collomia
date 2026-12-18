package permission

import (
	"context"
	"errors"
	"strings"
	"testing"

	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// opaque is a command the analyzer could not read, as the command tool
// reports it when the OS sandbox will confine the run.
func opaque(change func(*tools.Action)) tools.Action {
	action := tools.Action{Risk: tools.RiskExecute, Summary: `run: python3 -c "print(6*7)"`, Command: `python3 -c "print(6*7)"`,
		Executables: []string{"python3"}, Uninspectable: true, AnalysisReasons: []string{"python3 runs an inline code payload"}, Sandboxed: true}
	if change != nil {
		change(&action)
	}
	return action
}

func TestSandboxStandsInForAnUnanalyzedCommandInAutopilot(t *testing.T) {
	// No approver: a prompt here is a refusal, as in a headless run.
	m := New(appconfig.Permissions{Mode: "autopilot"}, nil)
	grant, err := m.Authorize(t.Context(), "run_command", opaque(nil))
	if err != nil {
		t.Fatalf("a sandboxed unanalyzed command was refused in autopilot: %v", err)
	}
	if grant.Source != SandboxGrant || !strings.Contains(grant.Rule, "python3 runs an inline code payload") {
		t.Fatalf("grant=%+v; the record must say the sandbox decided and why the command was unread", grant)
	}
}

// Each of these is a reason the sandbox is not a sufficient answer. All must
// reach a person, which with no approver means a refusal.
func TestSandboxDoesNotStandInWhenItsPremiseFails(t *testing.T) {
	cases := []struct {
		name   string
		config appconfig.Permissions
		action tools.Action
	}{
		{"the command will not be sandboxed", appconfig.Permissions{Mode: "autopilot"}, opaque(func(a *tools.Action) { a.Sandboxed = false })},
		{"ask mode", appconfig.Permissions{Mode: "ask"}, opaque(nil)},
		{"workspace mode", appconfig.Permissions{Mode: "workspace"}, opaque(nil)},
		{"the setting asks for a prompt", appconfig.Permissions{Mode: "autopilot", UnanalyzedCommands: "prompt"}, opaque(nil)},
		{"command allowlist posture", appconfig.Permissions{Mode: "autopilot", Commands: "allowlist"}, opaque(nil)},
		{"scoped network posture", appconfig.Permissions{Mode: "autopilot", Network: "scoped"}, opaque(nil)},
		{"reaches outside the workspace", appconfig.Permissions{Mode: "autopilot"}, opaque(func(a *tools.Action) { a.Outside = true })},
		{"AppleScript drives applications outside the sandbox", appconfig.Permissions{Mode: "autopilot"}, opaque(func(a *tools.Action) { a.Executables = []string{"osascript"} })},
		{"a destructive operation was read out of it", appconfig.Permissions{Mode: "autopilot"}, opaque(func(a *tools.Action) {
			a.ConfirmReasons = []string{"recursive rm target cannot be resolved statically: ."}
		})},
		{"a credential store was read out of it", appconfig.Permissions{Mode: "autopilot"}, opaque(func(a *tools.Action) { a.CredentialTargets = []string{"SSH private key material: ~/.ssh/id_rsa"} })},
		{"a publishing operation was read out of it", appconfig.Permissions{Mode: "autopilot"}, opaque(func(a *tools.Action) {
			a.PublicationTargets = []string{"source remote: git push"}
			a.Operations = []string{"git push"}
		})},
		{"a catastrophic outcome was read out of it", appconfig.Permissions{Mode: "autopilot"}, opaque(func(a *tools.Action) { a.HardDenyReasons = []string{"recursive removal of the home directory"} })},
		{"a blanket allow rule does not widen it outside autopilot", appconfig.Permissions{Mode: "workspace", Rules: []appconfig.Rule{{Action: "allow", Tool: "run_command", Command: "*"}}}, opaque(nil)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := New(tc.config, nil)
			grant, err := m.Authorize(t.Context(), "run_command", tc.action)
			if !errors.Is(err, ErrDenied) {
				t.Fatalf("allowed without a person: grant=%+v err=%v", grant, err)
			}
			if grant.Source == SandboxGrant {
				t.Fatalf("refused, but recorded as a sandbox grant: %+v", grant)
			}
		})
	}
}

func TestUnanalyzedCommandOutsideTheWorkspaceFollowsAllowOutside(t *testing.T) {
	m := New(appconfig.Permissions{Mode: "autopilot", AllowOutsideWorkspace: true}, nil)
	if _, err := m.Authorize(t.Context(), "run_command", opaque(func(a *tools.Action) { a.Outside = true })); err != nil {
		t.Fatalf("allow_outside_workspace was not honored: %v", err)
	}
}

// A prompt that remains for a destructive unanalyzed command is the safety
// prompt, so the dialog says what was actually found.
func TestDestructiveUnanalyzedCommandGetsTheSafetyPrompt(t *testing.T) {
	var asked Request
	m := New(appconfig.Permissions{Mode: "autopilot"}, func(_ context.Context, r Request) (Decision, error) {
		asked = r
		return Decision{Allow: true}, nil
	})
	action := opaque(func(a *tools.Action) {
		a.ConfirmReasons = []string{"recursive rm target cannot be resolved statically: ."}
	})
	grant, err := m.Authorize(t.Context(), "run_command", action)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked.Reason, "one-time confirmation required") || grant.Source == SandboxGrant {
		t.Fatalf("reason=%q grant=%+v", asked.Reason, grant)
	}
}

// A delegated agent restricted to a stricter mode does not inherit the
// parent's autopilot for this purpose either.
func TestStricterAgentProfileKeepsThePrompt(t *testing.T) {
	m := New(appconfig.Permissions{Mode: "autopilot"}, nil)
	if err := m.SetProfile(appconfig.AgentPermissions{Mode: "ask"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Authorize(t.Context(), "run_command", opaque(nil)); !errors.Is(err, ErrDenied) {
		t.Fatalf("an ask-mode agent ran an unanalyzed command without a person: %v", err)
	}
}

// The built-in web tools read the public internet through a guarded client.
// Autopilot approves them as it approves curl; every other mode, and every
// other external action, still reaches a person.
func TestAutopilotApprovesPublicWebReadsAndNothingElseExternal(t *testing.T) {
	fetch := tools.Action{Risk: tools.RiskExternal, Summary: "fetch https://pkg.go.dev/net/http", Network: true, Hosts: []string{"pkg.go.dev"}, PublicRead: true}
	mcp := tools.Action{Risk: tools.RiskExternal, Summary: "call MCP tool time/get_current_time", Server: "time"}
	cases := []struct {
		name    string
		config  appconfig.Permissions
		tool    string
		action  tools.Action
		allowed bool
	}{
		{"autopilot fetch", appconfig.Permissions{Mode: "autopilot"}, "web_fetch", fetch, true},
		{"workspace fetch", appconfig.Permissions{Mode: "workspace"}, "web_fetch", fetch, false},
		{"ask fetch", appconfig.Permissions{Mode: "ask"}, "web_fetch", fetch, false},
		{"autopilot MCP call", appconfig.Permissions{Mode: "autopilot"}, "mcp_time_get_current_time", mcp, false},
		{"autopilot fetch under scoped network", appconfig.Permissions{Mode: "autopilot", Network: "scoped"}, "web_fetch", fetch, false},
		{"autopilot fetch with a prompt rule", appconfig.Permissions{Mode: "autopilot", Rules: []appconfig.Rule{{Action: "prompt", Tool: "web_fetch"}}}, "web_fetch", fetch, false},
		{"autopilot fetch of a denied host", appconfig.Permissions{Mode: "autopilot", Rules: []appconfig.Rule{{Action: "deny", Host: "pkg.go.dev"}}}, "web_fetch", fetch, false},
	}
	for _, tc := range cases {
		_, err := New(tc.config, nil).Authorize(t.Context(), tc.tool, tc.action)
		if (err == nil) != tc.allowed {
			t.Errorf("%s: err=%v, want allowed=%v", tc.name, err, tc.allowed)
		}
	}
}
