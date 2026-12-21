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
	allowed := []string{"cat /etc/hosts", "ls -la " + home + "/Downloads", "grep -rn error /var/log/app", "head -5 /etc/hosts | wc -l", "cat $HOME/notes.txt", "cd /etc && head -3 hosts", "for f in /etc/hosts; do wc -l $f; done", "find " + home + " -name '*.pdf'"}
	refused := []string{
		"cat " + home + "/.ssh/id_rsa", "grep -r token " + home, "rg secret " + home + "/.config", "cat " + home + "/.a*/cred*",
		"cp /etc/hosts .", "cat /etc/hosts > copy.txt", "git -C /srv/repo status", "cat $HOME/.netrc", "cd ~ && cat .netrc", "cat $SOMEWHERE/notes.txt",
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

func outsideWrite(path string) tools.Action {
	return tools.Action{Risk: tools.RiskWrite, Summary: "write " + path, Outside: true, Paths: []string{path}}
}

func folderCapability(m *Manager, action tools.Action) *Capability {
	for _, capability := range m.Capabilities(action) {
		if capability.Kind == CapabilityFolder {
			return &capability
		}
	}
	return nil
}

// An outside write asks, offers the folder, and after the grant the folder
// is decided as the workspace is.
func TestFolderGrantExtendsTheWorkspaceForTheSession(t *testing.T) {
	home := fakeHome(t)
	reports := filepath.Join(home, "Documents", "reports")
	first, second := filepath.Join(reports, "q4.md"), filepath.Join(reports, "data", "q4.csv")
	for _, mode := range []string{"workspace", "autopilot"} {
		m := New(appconfig.Permissions{Mode: mode}, nil)
		m.SetOutsideReads(true)
		var told []string
		m.OnFolderGrant(func(dir string) { told = append(told, dir) })
		if _, decision := m.Evaluate("write_file", outsideWrite(first)); decision != "prompt" {
			t.Fatalf("%s: an outside write got %q before any grant", mode, decision)
		}
		capability := folderCapability(m, outsideWrite(first))
		if capability == nil || !capability.Grantable || capability.Granted || len(capability.Values) != 1 || capability.Values[0] != reports {
			t.Fatalf("%s: folder capability = %+v", mode, capability)
		}
		m.applyGrants(outsideWrite(first), []string{CapabilityFolder})
		if len(told) != 1 || told[0] != reports {
			t.Fatalf("%s: the file tools were not told about the folder: %v", mode, told)
		}
		for _, path := range []string{first, second} {
			grant, decision := m.Evaluate("write_file", outsideWrite(path))
			if decision != "allow" {
				t.Errorf("%s: %s got %q after the folder was allowed (%s)", mode, path, decision, grant.Source)
			}
		}
		if capability := folderCapability(m, outsideWrite(second)); capability == nil || !capability.Granted {
			t.Errorf("%s: the dialog would not show the folder as already granted", mode)
		}
		// Beside the folder, and a credential file inside it, still ask.
		if _, decision := m.Evaluate("write_file", outsideWrite(filepath.Join(home, "Documents", "other.md"))); decision != "prompt" {
			t.Errorf("%s: a sibling of the allowed folder got %q", mode, decision)
		}
		if _, decision := m.Evaluate("write_file", outsideWrite(filepath.Join(home, "Documents", "reports-old", "x.md"))); decision != "prompt" {
			t.Errorf("%s: a folder with the same prefix got %q", mode, decision)
		}
		if _, decision := m.Evaluate("write_file", outsideWrite(filepath.Join(reports, ".env"))); decision != "prompt" {
			t.Errorf("%s: a credential file in the allowed folder got %q", mode, decision)
		}
		if got := m.GrantedFolders(); len(got) != 1 || got[0] != reports {
			t.Errorf("%s: GrantedFolders = %v", mode, got)
		}
	}
	// In ask mode an allowed folder is asked about like the workspace is.
	ask := New(appconfig.Permissions{Mode: "ask"}, nil)
	ask.SetOutsideReads(true)
	ask.GrantFolder(reports)
	if _, decision := ask.Evaluate("write_file", outsideWrite(first)); decision != "prompt" {
		t.Errorf("ask: a write in an allowed folder got %q; ask mode asks about every write", decision)
	}
}

func TestFolderGrantIsNotOfferedWhereItWouldBeTooWide(t *testing.T) {
	home := fakeHome(t)
	m := New(appconfig.Permissions{Mode: "workspace"}, nil)
	m.SetOutsideReads(true)
	for _, path := range []string{
		filepath.Join(home, "notes.txt"),               // the home directory itself
		filepath.Join(home, ".ssh", "authorized_keys"), // a key directory
		filepath.Join(home, ".config", "tool.toml"),    // holds token caches
		filepath.Join(filepath.Dir(home), "x.txt"),     // a parent of home
		"/x.txt", // a filesystem root
	} {
		action := outsideWrite(path)
		capability := folderCapability(m, action)
		if capability == nil {
			t.Errorf("%s: the dialog should still show which folder the write reaches", path)
			continue
		}
		if capability.Grantable {
			t.Errorf("%s: a grant for %v was offered", path, capability.Values)
		}
		m.applyGrants(action, []string{CapabilityFolder})
		if _, decision := m.Evaluate("write_file", action); decision == "allow" {
			t.Errorf("%s: a grant that was not offered was recorded", path)
		}
	}
	if len(m.GrantedFolders()) != 0 {
		t.Errorf("folders were granted: %v", m.GrantedFolders())
	}
	// Without reach there is no folder grant at all: Developer, and anyone
	// using allow_outside_workspace, keep the prompt they have always had.
	plain := New(appconfig.Permissions{Mode: "workspace"}, nil)
	action := outsideWrite(filepath.Join(home, "Documents", "reports", "q4.md"))
	if folderCapability(plain, action) != nil {
		t.Error("a folder grant was offered to a session that does not read outside its workspace")
	}
	plain.applyGrants(action, []string{CapabilityFolder})
	if _, decision := plain.Evaluate("write_file", action); decision != "prompt" {
		t.Errorf("a folder grant was recorded without reach: %q", decision)
	}
}

// A command handed to the person's own terminal is confined by nothing, so
// nothing but a person may approve it: not autopilot, not an allow rule, not
// an earlier "always" for the tool.
func TestTerminalHandoffAlwaysAsks(t *testing.T) {
	tool := tools.HandoffTool{Workspace: t.TempDir()}
	action, err := tool.Assess([]byte(`{"command":"sudo softwareupdate --install --all","reason":"needs an administrator password"}`))
	if err != nil {
		t.Fatal(err)
	}
	rules := []appconfig.Rule{{Action: "allow", Tool: tools.HandoffToolName}, {Action: "allow", Command: "sudo"}}
	for name, m := range map[string]*Manager{
		"autopilot":    New(appconfig.Permissions{Mode: "autopilot"}, nil),
		"allow rule":   New(appconfig.Permissions{Mode: "autopilot", Rules: rules}, nil),
		"frictionless": New(appconfig.Permissions{Mode: "autopilot", ProtectCredentials: "off", Publication: "off"}, nil),
		"outside reads": func() *Manager {
			m := New(appconfig.Permissions{Mode: "autopilot"}, nil)
			m.SetOutsideReads(true)
			return m
		}(),
	} {
		if grant, decision := m.Evaluate(tools.HandoffToolName, action); decision != "prompt" {
			t.Errorf("%s: a terminal hand-off got %q (%s)", name, decision, grant.Source)
		}
		for _, capability := range m.Capabilities(action) {
			if capability.Grantable {
				t.Errorf("%s: a session grant (%s) was offered for a terminal hand-off", name, capability.Kind)
			}
		}
	}
	denied := New(appconfig.Permissions{Mode: "autopilot", Rules: []appconfig.Rule{{Action: "deny", Tool: tools.HandoffToolName}}}, nil)
	if _, decision := denied.Evaluate(tools.HandoffToolName, action); decision != "deny" {
		t.Errorf("a deny rule did not turn the hand-off off: %q", decision)
	}
}
