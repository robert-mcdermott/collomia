package permission

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"

	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/shell"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// command builds the action the command tool would, from real analysis, so
// these tests cover the analysis and the decision together.
func command(t *testing.T, text string) tools.Action {
	t.Helper()
	return tools.ActionFromAnalysis("run: "+text, text, shell.AnalyzeInWorkspace(text, t.TempDir()))
}

func TestReadOnlyCommandsRunWithoutAskingInEveryMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nothing is classified read-only on Windows")
	}
	for _, mode := range []string{"ask", "workspace", "autopilot"} {
		// No approver: a prompt would be a refusal.
		m := New(appconfig.Permissions{Mode: mode}, nil)
		for _, text := range []string{"ls -la", "git status", "grep -rn TODO .", "git log --oneline | head -20"} {
			grant, err := m.Authorize(t.Context(), "run_command", command(t, text))
			if err != nil {
				t.Errorf("%s: %q was refused: %v", mode, text, err)
				continue
			}
			if mode != "autopilot" && grant.Source != ReadOnlyGrant {
				t.Errorf("%s: %q allowed by %q; the record must say it was read-only", mode, text, grant.Source)
			}
		}
	}
}

// What must still reach a person in ask mode, which with no approver means a
// refusal.
func TestReadOnlyDoesNotCoverWhatItShouldNot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nothing is classified read-only on Windows")
	}
	home := fakeHome(t)
	cases := []struct {
		name   string
		config appconfig.Permissions
		text   string
	}{
		{"a write", appconfig.Permissions{Mode: "ask"}, "touch notes.txt"},
		{"a redirection", appconfig.Permissions{Mode: "ask"}, "ls > listing.txt"},
		{"a path outside the workspace", appconfig.Permissions{Mode: "ask"}, "cat /etc/hosts"},
		{"the environment", appconfig.Permissions{Mode: "ask"}, "printenv"},
		{"a variable", appconfig.Permissions{Mode: "ask"}, "echo $OPENAI_API_KEY"},
		{"a credential store in the workspace", appconfig.Permissions{Mode: "ask"}, "cat .env"},
		{"a credential store in the home directory", appconfig.Permissions{Mode: "ask"}, "cat " + home + "/.ssh/id_rsa"},
		{"the setting asks for a prompt", appconfig.Permissions{Mode: "ask", ReadOnlyCommands: "prompt"}, "ls"},
		{"the allowlist posture", appconfig.Permissions{Mode: "ask", Commands: "allowlist"}, "ls"},
		{"a prompt rule", appconfig.Permissions{Mode: "ask", Rules: []appconfig.Rule{{Action: "prompt", Command: "git"}}}, "git status"},
		{"a deny rule", appconfig.Permissions{Mode: "ask", Rules: []appconfig.Rule{{Action: "deny", Command: "git"}}}, "git status"},
		{"a denied tool", appconfig.Permissions{Mode: "ask", DeniedTools: []string{"run_command"}}, "ls"},
		{"a program run through a reader", appconfig.Permissions{Mode: "ask"}, "find . -exec cat {} ;"},
	}
	for _, tc := range cases {
		m := New(tc.config, nil)
		if _, err := m.Authorize(t.Context(), "run_command", command(t, tc.text)); !errors.Is(err, ErrDenied) {
			t.Errorf("%s: %q was allowed without asking (err=%v)", tc.name, tc.text, err)
		}
	}
}

func mcpCall(server, tool string) (string, tools.Action) {
	return "mcp__" + server + "__" + tool, tools.Action{Risk: tools.RiskExternal, Summary: "call " + server + "/" + tool, Server: server}
}

func TestOneAnswerCoversEveryToolOfAnMCPServerForTheSession(t *testing.T) {
	asked := 0
	m := New(appconfig.Permissions{Mode: "ask"}, func(_ context.Context, request Request) (Decision, error) {
		asked++
		kinds := GrantableKinds(request.Capabilities)
		if len(kinds) != 1 || kinds[0] != CapabilityServer {
			t.Errorf("an MCP call should offer exactly the server grant, got %v", kinds)
		}
		return Decision{Allow: true, Grants: kinds}, nil
	})
	for _, tool := range []string{"open_structure", "describe_structure", "render_image"} {
		name, action := mcpCall("proteoscope", tool)
		grant, err := m.Authorize(t.Context(), name, action)
		if err != nil {
			t.Fatal(err)
		}
		if tool != "open_structure" && (grant.Source != "session-scope" || !strings.Contains(grant.Rule, "proteoscope")) {
			t.Errorf("%s: grant=%+v", tool, grant)
		}
	}
	if asked != 1 {
		t.Fatalf("asked %d times for three tools of one server", asked)
	}
	if _, _, _, _, servers := m.SessionGrants(); len(servers) != 1 || servers[0] != "proteoscope" {
		t.Fatalf("session server grants = %v", servers)
	}
	// Another server is another decision.
	name, action := mcpCall("filesystem", "write_file")
	if _, err := m.Authorize(t.Context(), name, action); err != nil || asked != 2 {
		t.Fatalf("a grant for one server covered another: asked=%d err=%v", asked, err)
	}
}

// A rule is read before any session grant, so a server grant cannot undo a
// written-down exception for one of its tools.
func TestServerGrantDoesNotOverrideARule(t *testing.T) {
	approve := func(_ context.Context, request Request) (Decision, error) {
		return Decision{Allow: true, Grants: GrantableKinds(request.Capabilities)}, nil
	}
	m := New(appconfig.Permissions{Mode: "ask", Rules: []appconfig.Rule{{Action: "deny", Tool: "mcp__files__delete"}}}, approve)
	name, action := mcpCall("files", "read")
	if _, err := m.Authorize(t.Context(), name, action); err != nil {
		t.Fatal(err)
	}
	name, action = mcpCall("files", "delete")
	if _, err := m.Authorize(t.Context(), name, action); !errors.Is(err, ErrDenied) {
		t.Fatalf("a server grant overrode a deny rule: %v", err)
	}
}
