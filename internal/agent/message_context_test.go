package agent

import (
	"strings"
	"testing"
	"time"

	"github.com/robert-mcdermott/collomia/internal/completionpolicy"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/taskmode"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

func fixClock(t *testing.T) {
	t.Helper()
	previous := timeNow
	timeNow = func() time.Time { return time.Date(2026, 12, 20, 15, 4, 0, 0, time.UTC) }
	t.Cleanup(func() { timeNow = previous })
}

// The model is told the date, the folder, and how much it may do without
// asking, with the message those were true for. The conversation keeps what
// the user typed.
func TestUserMessageCarriesAContextBlock(t *testing.T) {
	fixClock(t)
	workspace := t.TempDir()
	registry, _, _, err := tools.Builtins(workspace, appconfig.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	var requests []provider.Request
	client := &fakeClient{chat: func(_ int, request provider.Request) (provider.Response, error) {
		requests = append(requests, request)
		return provider.Response{Content: "done"}, nil
	}}
	a := New(Options{Client: client, ProviderName: "fake", Model: "model", ProviderConfig: appconfig.Provider{MaxTokens: 100}, Workspace: workspace, Registry: registry, Permissions: permission.New(appconfig.Permissions{Mode: "workspace"}, nil), TaskMode: taskmode.Work, Completion: completionpolicy.Auto})
	for _, prompt := range []string{"what day is it?", "and tomorrow?"} {
		if _, err := a.Run(t.Context(), prompt, nil); err != nil {
			t.Fatal(err)
		}
	}
	first := userMessages(requests[0].Messages)
	if len(first) != 1 {
		t.Fatalf("first request: %d user messages", len(first))
	}
	for _, want := range []string{"<context>\n", "date: Sunday 2026-12-20 15:04 UTC", "folder: " + workspace, "autonomy: workspace", "sandbox: ", "</context>\n\nwhat day is it?"} {
		if !strings.Contains(first[0].Content, want) {
			t.Errorf("the request's user message lacks %q:\n%s", want, first[0].Content)
		}
	}
	if first[0].Context != "" {
		t.Error("the context field reached the provider as well as the text")
	}
	// The second request repeats the first message byte for byte, which is
	// what keeps a cached prefix usable.
	second := userMessages(requests[1].Messages)
	if len(second) != 2 || second[0].Content != first[0].Content {
		t.Fatalf("an earlier message changed between requests:\n%q\n%q", first[0].Content, second[0].Content)
	}
	if !strings.HasSuffix(second[1].Content, "</context>\n\nand tomorrow?") {
		t.Errorf("the second message has no context block: %q", second[1].Content)
	}
	for _, message := range a.messages {
		if message.Role == "user" && strings.Contains(message.Content, "<context>") {
			t.Errorf("the conversation records the block as something the user said: %q", message.Content)
		}
	}
}

func TestContextBlockIsLeftOutWhereThePromptShapeIsFixed(t *testing.T) {
	fixClock(t)
	base := Options{ProviderName: "fake", Model: "model", ProviderConfig: appconfig.Provider{MaxTokens: 100}, Workspace: t.TempDir(), Registry: tools.NewRegistry(), Permissions: permission.New(appconfig.Permissions{Mode: "ask"}, nil)}
	strict := base
	strict.Completion = completionpolicy.Strict
	if got := New(strict).messageContext(); got != "" {
		t.Errorf("the strict controller's requests gained a context block: %q", got)
	}
	sub := base
	sub.Completion, sub.Subagent = completionpolicy.Auto, true
	if got := New(sub).messageContext(); got != "" {
		t.Errorf("a delegate's runtime-authored prompt gained a context block: %q", got)
	}
	lean := base
	lean.Completion = completionpolicy.Auto
	got := New(lean).messageContext()
	if !strings.Contains(got, "autonomy: ask") || strings.Contains(got, "sandbox:") {
		t.Errorf("with no command tool there is nothing to say about a sandbox: %q", got)
	}
	untouched := []provider.Message{{Role: "user", Content: "hi"}, {Role: "assistant", Content: "hello"}}
	if out := withMessageContext(untouched); &out[0] != &untouched[0] {
		t.Error("a conversation with no context block was copied for nothing")
	}
}

func userMessages(messages []provider.Message) []provider.Message {
	var out []provider.Message
	for _, message := range messages {
		if message.Role == "user" && !message.Pinned && !message.Volatile {
			out = append(out, message)
		}
	}
	return out
}

// A session started over SSH says which machine it is on; a local one keeps
// the host name to itself.
func TestContextBlockSaysWhenTheSessionIsRemote(t *testing.T) {
	fixClock(t)
	options := Options{ProviderName: "fake", Model: "model", ProviderConfig: appconfig.Provider{MaxTokens: 100}, Workspace: t.TempDir(), Registry: tools.NewRegistry(), Permissions: permission.New(appconfig.Permissions{Mode: "ask"}, nil), Completion: completionpolicy.Auto}
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("SSH_TTY", "")
	if got := New(options).messageContext(); strings.Contains(got, "host:") {
		t.Fatalf("a local session named its host: %q", got)
	}
	t.Setenv("SSH_CONNECTION", "203.0.113.5 50000 10.0.0.8 22")
	got := New(options).messageContext()
	if !strings.Contains(got, "host: ") || !strings.Contains(got, "reached over SSH") {
		t.Fatalf("a session over SSH did not say so: %q", got)
	}
}
