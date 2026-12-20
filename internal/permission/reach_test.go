package permission

import (
	"path/filepath"
	"runtime"
	"testing"

	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// read builds the action a read-only file tool declares for a path outside
// the workspace.
func read(path string) tools.Action {
	return tools.Action{Risk: tools.RiskRead, Summary: "read " + path, Outside: true, Paths: []string{path}}
}

// With no approver a prompt is a refusal, so "allowed" below means no prompt.
func TestOutsideReadsNeedNoPromptOnceTurnedOn(t *testing.T) {
	home := fakeHome(t)
	for _, mode := range []string{"ask", "workspace", "autopilot"} {
		m := New(appconfig.Permissions{Mode: mode}, nil)
		if _, err := m.Authorize(t.Context(), "read_file", read("/etc/hosts")); err == nil {
			t.Fatalf("%s: an outside read was allowed before reach was turned on", mode)
		}
		m.SetOutsideReads(true)
		for _, path := range []string{"/etc/hosts", filepath.Join(home, "Downloads", "report.csv"), filepath.Join(home, ".ssh", "config"), home} {
			grant, err := m.Authorize(t.Context(), "read_file", read(path))
			if err != nil {
				t.Errorf("%s: reading %s was refused: %v", mode, path, err)
				continue
			}
			if grant.Source != OutsideReadGrant {
				t.Errorf("%s: reading %s allowed by %q; the record must say it was an outside read", mode, path, grant.Source)
			}
		}
		m.SetOutsideReads(false)
		if _, err := m.Authorize(t.Context(), "read_file", read("/etc/hosts")); err == nil {
			t.Errorf("%s: turning reach off did not bring the prompt back", mode)
		}
	}
}

func TestOutsideReadsStillAskAboutCredentialStores(t *testing.T) {
	home := fakeHome(t)
	for _, mode := range []string{"ask", "workspace", "autopilot"} {
		m := New(appconfig.Permissions{Mode: mode}, nil)
		m.SetOutsideReads(true)
		for _, path := range []string{filepath.Join(home, ".ssh", "id_ed25519"), filepath.Join(home, ".aws", "credentials"), "/srv/app/.env", "/srv/app/server.key"} {
			if _, err := m.Authorize(t.Context(), "read_file", read(path)); err == nil {
				t.Errorf("%s: %s was read without asking", mode, path)
			}
		}
	}
	denied := New(appconfig.Permissions{Mode: "autopilot", ProtectCredentials: appconfig.ProtectCredentialsDeny}, nil)
	denied.SetOutsideReads(true)
	if _, decision := denied.Evaluate("read_file", read(filepath.Join(home, ".netrc"))); decision != "deny" {
		t.Errorf("protect_credentials=deny gave %q for an outside credential read", decision)
	}
}

func TestOutsideReadsDoNotCoverWrites(t *testing.T) {
	m := New(appconfig.Permissions{Mode: "workspace"}, nil)
	m.SetOutsideReads(true)
	write := tools.Action{Risk: tools.RiskWrite, Summary: "write /etc/hosts", Outside: true, Paths: []string{"/etc/hosts"}}
	if _, err := m.Authorize(t.Context(), "write_file", write); err == nil {
		t.Fatal("an outside write was allowed by the read allowance")
	}
}

func TestOutsideReadsObeyPathRules(t *testing.T) {
	rules := []appconfig.Rule{{Action: "deny", Path: "/srv/payroll/**"}, {Action: "prompt", Path: "/var/log/**"}}
	m := New(appconfig.Permissions{Mode: "autopilot", Rules: rules}, nil)
	m.SetOutsideReads(true)
	if _, decision := m.Evaluate("read_file", read("/srv/payroll/2026.csv")); decision != "deny" {
		t.Errorf("a deny rule was not applied to an outside read: %q", decision)
	}
	if _, decision := m.Evaluate("read_file", read("/var/log/app.log")); decision != "prompt" {
		t.Errorf("a prompt rule was not applied to an outside read: %q", decision)
	}
	if runtime.GOOS == "windows" {
		return
	}
	// A path rule cannot see inside a shell command, so the command form of
	// the same read is withheld, as it is inside the workspace.
	ask := New(appconfig.Permissions{Mode: "ask", Rules: rules}, nil)
	ask.SetOutsideReads(true)
	if grant, decision := ask.Evaluate("run_command", command(t, "cat /var/log/app.log")); decision == "allow" {
		t.Errorf("a command reading a rule-guarded path ran without asking (%s)", grant.Source)
	}
}

func TestOutsideReadOnlyCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nothing is classified read-only on Windows")
	}
	home := fakeHome(t)
	allowed := []string{"cat /etc/hosts", "ls -la " + home + "/Downloads", "grep -rn error /var/log/app", "head -5 /etc/hosts | wc -l", "find " + home + " -name '*.pdf'"}
	refused := []string{
		"cat " + home + "/.ssh/id_rsa", "grep -r token " + home, "rg secret " + home + "/.config", "cat " + home + "/.a*/cred*",
		"cp /etc/hosts .", "cat /etc/hosts > copy.txt", "git -C /srv/repo status", "cat $HOME/notes.txt",
	}
	for _, mode := range []string{"ask", "workspace"} {
		off := New(appconfig.Permissions{Mode: mode}, nil)
		on := New(appconfig.Permissions{Mode: mode}, nil)
		on.SetOutsideReads(true)
		for _, text := range allowed {
			if _, err := off.Authorize(t.Context(), "run_command", command(t, text)); err == nil {
				t.Errorf("%s: %q ran without asking with reach off", mode, text)
			}
			grant, err := on.Authorize(t.Context(), "run_command", command(t, text))
			if err != nil {
				t.Errorf("%s: %q was refused with reach on: %v", mode, text, err)
			} else if grant.Source != OutsideReadGrant {
				t.Errorf("%s: %q allowed by %q", mode, text, grant.Source)
			}
		}
		for _, text := range refused {
			if grant, err := on.Authorize(t.Context(), "run_command", command(t, text)); err == nil {
				t.Errorf("%s: %q ran without asking (%s)", mode, text, grant.Source)
			}
		}
	}
	prompt := New(appconfig.Permissions{Mode: "ask", ReadOnlyCommands: appconfig.ReadOnlyPrompt}, nil)
	prompt.SetOutsideReads(true)
	if _, err := prompt.Authorize(t.Context(), "run_command", command(t, "cat /etc/hosts")); err == nil {
		t.Error("read_only_commands=prompt did not bring the prompt back for an outside read-only command")
	}
	allowlist := New(appconfig.Permissions{Mode: "ask", Commands: "allowlist"}, nil)
	allowlist.SetOutsideReads(true)
	if _, err := allowlist.Authorize(t.Context(), "run_command", command(t, "cat /etc/hosts")); err == nil {
		t.Error("commands=allowlist did not ask about an outside read-only command")
	}
}
