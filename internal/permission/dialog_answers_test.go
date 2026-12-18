package permission

import (
	"context"
	"errors"
	"strings"
	"testing"

	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

func answer(decision Decision) Approver {
	return func(context.Context, Request) (Decision, error) { return decision, nil }
}

// described builds an action by hand. Nothing in this file runs a command:
// the permission layer only reads the description.
func described(command string, change func(*tools.Action)) tools.Action {
	action := tools.Action{Risk: tools.RiskExecute, Summary: "run: " + command, Command: command, Executables: []string{strings.Fields(command)[0]}}
	if change != nil {
		change(&action)
	}
	return action
}

func TestADenialCarriesWhatThePersonSaid(t *testing.T) {
	m := New(appconfig.Permissions{Mode: "ask"}, answer(Decision{Guidance: "  use the staging database  "}))
	_, err := m.Authorize(t.Context(), "run_command", described("psql prod", nil))
	var denial *Denial
	if !errors.Is(err, ErrDenied) || !errors.As(err, &denial) {
		t.Fatalf("err = %v, want a Denial that is ErrDenied", err)
	}
	if denial.Guidance != "use the staging database" {
		t.Fatalf("guidance = %q", denial.Guidance)
	}
	// A plain refusal keeps the message callers and transcripts already match.
	m = New(appconfig.Permissions{Mode: "ask"}, answer(Decision{}))
	_, err = m.Authorize(t.Context(), "run_command", described("make", nil))
	if err == nil || err.Error() != "permission denied: run: make" {
		t.Fatalf("plain denial = %v", err)
	}
}

func TestAnEditedCommandIsOfferedOnlyToACallerThatWillRunIt(t *testing.T) {
	edited := "make test"
	action := described("make deploy", nil)
	var offered []bool
	approver := func(_ context.Context, request Request) (Decision, error) {
		offered = append(offered, request.Editable)
		return Decision{Allow: true, Always: true, Grants: GrantableKinds(request.Capabilities), Command: &edited}, nil
	}

	// A caller that cannot run a different command is not offered the edit,
	// and an edit sent anyway is ignored: the approval is for what was shown.
	m := New(appconfig.Permissions{Mode: "ask"}, approver)
	grant, err := m.Authorize(t.Context(), "run_command", action)
	if err != nil || grant.CommandOverride != nil {
		t.Fatalf("grant=%+v err=%v", grant, err)
	}

	m = New(appconfig.Permissions{Mode: "ask"}, approver)
	grant, err = m.AuthorizeEditable(t.Context(), "run_command", action)
	if err != nil || grant.CommandOverride == nil || *grant.CommandOverride != "make test" {
		t.Fatalf("grant=%+v err=%v", grant, err)
	}
	if offered[0] || !offered[1] {
		t.Fatalf("editable offered = %v, want [false true]", offered)
	}
	// The proposed command will not run, so nothing may be remembered for it.
	m.mu.RLock()
	always, commands := m.allowed["run_command"], len(m.allowedCommands)
	m.mu.RUnlock()
	if always || commands != 0 {
		t.Fatalf("an edit recorded a grant for the command it replaced: always=%v commands=%d", always, commands)
	}

	// An edit that changes nothing is an ordinary approval.
	same := " make deploy "
	m = New(appconfig.Permissions{Mode: "ask"}, answer(Decision{Allow: true, Command: &same}))
	if grant, err := m.AuthorizeEditable(t.Context(), "run_command", action); err != nil || grant.CommandOverride != nil {
		t.Fatalf("unchanged edit: grant=%+v err=%v", grant, err)
	}
}

// Typing a command is the approval for it, so what would only have prompted
// does not ask a second time.
func TestAnEditedCommandDoesNotAskAgain(t *testing.T) {
	m := New(appconfig.Permissions{Mode: "ask"}, nil)
	for _, action := range []tools.Action{
		described("make test", nil),
		described("cleanup build", func(a *tools.Action) { a.ConfirmReasons = []string{"needs one-time confirmation"} }),
		described("cat .env", func(a *tools.Action) { a.CredentialTargets = []string{"environment file: .env"} }),
		described("sh -c x", func(a *tools.Action) { a.Uninspectable = true }),
	} {
		grant, err := m.AuthorizeEdited("run_command", "make deploy", action)
		if err != nil || grant.Source != EditedGrant || !strings.Contains(grant.Rule, "make deploy") {
			t.Errorf("%s: grant=%+v err=%v", action.Summary, grant, err)
		}
	}
}

// What a person cannot waive at a dialog still applies to what they typed:
// a catastrophic classification, a deny rule, a disabled tool, and a
// protection set to deny.
func TestAnEditedCommandIsStillRuledOn(t *testing.T) {
	cases := []struct {
		name   string
		config appconfig.Permissions
		action tools.Action
	}{
		{"classified catastrophic", appconfig.Permissions{Mode: "autopilot"},
			described("fixture", func(a *tools.Action) { a.HardDenyReasons = []string{"classified catastrophic by the analyzer"} })},
		{"a deny rule", appconfig.Permissions{Mode: "autopilot", Rules: []appconfig.Rule{{Action: "deny", Command: "terraform"}}},
			described("terraform plan", nil)},
		{"a disabled tool", appconfig.Permissions{Mode: "autopilot", DeniedTools: []string{"run_command"}},
			described("make", nil)},
		{"credential protection set to deny", appconfig.Permissions{Mode: "autopilot", ProtectCredentials: "deny"},
			described("cat .env", func(a *tools.Action) { a.CredentialTargets = []string{"environment file: .env"} })},
		{"publication set to deny", appconfig.Permissions{Mode: "autopilot", Publication: "deny"},
			described("git push", func(a *tools.Action) {
				a.Operations = []string{"git push"}
				a.PublicationTargets = []string{"source remote: git push"}
			})},
	}
	for _, tc := range cases {
		m := New(tc.config, nil)
		if _, err := m.AuthorizeEdited("run_command", "make", tc.action); !errors.Is(err, ErrDenied) {
			t.Errorf("%s: allowed because the user typed it (err=%v)", tc.name, err)
		}
	}
}
