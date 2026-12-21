package agent

import (
	"strings"
	"testing"

	"github.com/robert-mcdermott/collomia/internal/completionpolicy"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/taskmode"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

func workProfileAgent(t *testing.T, mode taskmode.Mode) (*Agent, *permission.Manager) {
	t.Helper()
	workspace := t.TempDir()
	registry, _, _, err := tools.Builtins(workspace, appconfig.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	permissions := permission.New(appconfig.Permissions{Mode: "ask"}, nil)
	return New(Options{ProviderName: "fake", Model: "model", ProviderConfig: appconfig.Provider{MaxTokens: 100}, Workspace: workspace, Registry: registry, Permissions: permissions, TaskMode: mode, Completion: completionpolicy.Auto}), permissions
}

func offered(a *Agent) map[string]bool {
	names := map[string]bool{}
	for _, definition := range a.toolDefinitions(false) {
		names[definition.Name] = true
	}
	return names
}

// Work leaves out the repository and language-server tools, and keeps
// everything a general task uses.
func TestWorkOffersNoRepositoryTools(t *testing.T) {
	developer, _ := workProfileAgent(t, taskmode.Developer)
	work, _ := workProfileAgent(t, taskmode.Work)
	inDeveloper, inWork := offered(developer), offered(work)
	for _, name := range []string{"git_status", "git_diff", "git_log", "git_blame", "git_commit", "git_branch", "diagnostics", "find_definition", "find_references", "format_file", "detect_verification", "search_symbols"} {
		if tool, ok := developer.registry.Get(name); !ok || !developer.toolAvailable(tool, false) {
			t.Errorf("Developer no longer has %s; the list in developerTool is stale", name)
		}
		if inWork[name] {
			t.Errorf("Work offers %s", name)
		}
		tool, ok := work.registry.Get(name)
		if ok && work.toolAvailable(tool, false) {
			t.Errorf("Work would still run %s if the model called it by name", name)
		}
	}
	for _, name := range []string{"read_file", "list_files", "search_files", "write_file", "edit_file", "apply_patch", "run_command", "web_search", "web_fetch", "view_image"} {
		if !inWork[name] {
			t.Errorf("Work no longer offers %s", name)
		}
	}
	if len(inWork) >= len(inDeveloper) {
		t.Errorf("Work offers %d tools and Developer %d", len(inWork), len(inDeveloper))
	}
}

// An agent profile that names a repository tool keeps it in Work: the list
// is a default, and a profile is someone saying what they want.
func TestWorkKeepsARepositoryToolAProfileNames(t *testing.T) {
	work, _ := workProfileAgent(t, taskmode.Work)
	work.ApplyProfile(ProfileSettings{Tools: []string{"read_file", "git_status"}})
	names := offered(work)
	if !names["git_status"] || !names["read_file"] {
		t.Fatalf("a named tool was dropped: %v", names)
	}
	if names["git_diff"] {
		t.Fatal("a tool the profile did not name was offered")
	}
}

// The prompt says Work can read anywhere only while that is true.
func TestWorkPromptMentionsReachOnlyWhenItApplies(t *testing.T) {
	const claim = "You can read anywhere on this machine"
	work, permissions := workProfileAgent(t, taskmode.Work)
	if strings.Contains(work.systemPrompt(false), claim) {
		t.Fatal("the prompt claims reach before it was turned on")
	}
	permissions.SetOutsideReads(true)
	prompt := work.systemPrompt(false)
	if !strings.Contains(prompt, claim) || !strings.Contains(prompt, "credential store") || !strings.Contains(prompt, "can allow the folder for the session") {
		t.Fatalf("the Work prompt does not describe reach and its limits:\n%s", prompt)
	}
	if len(prompt) > 4096 {
		t.Errorf("the Work prompt is %d bytes; keep it under 4096", len(prompt))
	}
	developer, developerPermissions := workProfileAgent(t, taskmode.Developer)
	developerPermissions.SetOutsideReads(true)
	if strings.Contains(developer.systemPrompt(false), claim) {
		t.Fatal("the Developer prompt claims reach")
	}
}

// A session with a scratch directory of its own is told to use it, in Work
// only; everywhere else throwaway files stay in the workspace's own folder.
func TestWorkPromptNamesTheSessionScratchDirectory(t *testing.T) {
	work, _ := workProfileAgent(t, taskmode.Work)
	if !strings.Contains(work.systemPrompt(false), ".collomia-tmp/ in the workspace") {
		t.Fatal("without a scratch directory the prompt should name the workspace's own")
	}
	work.SetScratchDir("/home/dev/.collomia/scratch/abc")
	prompt := work.systemPrompt(false)
	if !strings.Contains(prompt, "scratch files in /home/dev/.collomia/scratch/abc") || strings.Contains(prompt, ".collomia-tmp/ in the workspace") {
		t.Fatalf("the Work prompt does not name the session scratch directory:\n%s", prompt)
	}
	developer, _ := workProfileAgent(t, taskmode.Developer)
	developer.SetScratchDir("/home/dev/.collomia/scratch/abc")
	if strings.Contains(developer.systemPrompt(false), "/home/dev/.collomia/scratch/abc") {
		t.Fatal("Developer was pointed at a scratch directory outside the workspace")
	}
	ledger := newTurnLedger("/home/dev/work", taskmode.Work)
	ledger.scratchDir = "/home/dev/.collomia/scratch/abc"
	if !ledger.scratch("/home/dev/.collomia/scratch/abc/helper.py") || !ledger.scratch("/home/dev/work/.collomia-tmp/x.py") {
		t.Fatal("a file in either scratch location should not count as a change the user asked for")
	}
	if ledger.scratch("/home/dev/.collomia/scratch/abcd/helper.py") || ledger.scratch("/home/dev/work/report.md") {
		t.Fatal("a file outside the scratch locations was treated as scratch")
	}
}
