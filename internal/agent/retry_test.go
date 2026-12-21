package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/robert-mcdermott/collomia/internal/completionpolicy"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/taskmode"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// The real waits between provider retries add up to nearly two minutes. Tests
// that are not about them should not sit through them.
func init() {
	for i := range providerRetryDelays {
		providerRetryDelays[i] = time.Millisecond
	}
}

type streamed struct {
	text     string
	response provider.Response
	err      error
}

// scriptedStream plays one reply per request, streaming its text first.
type scriptedStream struct {
	replies  []streamed
	requests []provider.Request
}

func (c *scriptedStream) Name() string { return "scripted" }
func (c *scriptedStream) Chat(_ context.Context, request provider.Request, emit func(provider.Delta)) (provider.Response, error) {
	c.requests = append(c.requests, request)
	reply := c.replies[min(len(c.requests), len(c.replies))-1]
	if emit != nil && reply.text != "" {
		emit(provider.Delta{Text: reply.text})
	}
	return reply.response, reply.err
}

func leanAgent(t *testing.T, client provider.Client, config appconfig.Provider, items ...tools.Tool) *Agent {
	t.Helper()
	return New(Options{Client: client, ProviderName: "scripted", Model: "model", ProviderConfig: config, Workspace: t.TempDir(),
		Registry: tools.NewRegistry(items...), Permissions: permission.New(appconfig.Permissions{Mode: "autopilot"}, nil),
		TaskMode: taskmode.Work, Completion: completionpolicy.Trust, MaxIterations: 20, MaxTurnIterations: 60, MaxToolOutput: 32 * 1024})
}

func readTool(name string, run func(context.Context, json.RawMessage) (string, error)) tools.Tool {
	return tools.Function{Def: provider.ToolDefinition{Name: name, InputSchema: json.RawMessage(`{"type":"object"}`)}, Action: tools.Action{Risk: tools.RiskRead}, Run: run}
}

func answered(t *testing.T, messages []provider.Message) {
	t.Helper()
	for i, message := range messages {
		for j, call := range message.ToolCalls {
			if at := i + 1 + j; at >= len(messages) || messages[at].Role != "tool" || messages[at].ToolCallID != call.ID {
				t.Fatalf("call %s of message %d has no answer in %+v", call.ID, i, messages)
			}
		}
	}
}

func overloaded() error {
	return &provider.Error{Provider: "scripted", Operation: "chat", Kind: provider.ErrorUnavailable, StatusCode: 529, Message: "Overloaded", Retryable: true}
}

func TestPassingProviderFailureDoesNotEndTheTurn(t *testing.T) {
	client := &scriptedStream{replies: []streamed{
		{err: overloaded()},
		{text: "Half of the ans", err: &provider.Error{Kind: provider.ErrorProtocol, Err: provider.ErrStreamInterrupted}},
		{text: "Half of", response: provider.Response{Content: "Half of", Stop: "incomplete"}},
		{text: "The whole answer.", response: provider.Response{Content: "The whole answer.", Stop: "stop"}},
	}}
	a := leanAgent(t, client, appconfig.Provider{})
	var waits []time.Duration
	a.pause = func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	var notices []string
	answer, err := a.Run(t.Context(), "question", func(e event.Event) {
		if e.Kind == event.KindWarning && e.Provider != nil {
			notices = append(notices, e.Text)
			if !e.Provider.Retryable || e.Provider.Name != "scripted" {
				t.Errorf("provider detail: %+v", e.Provider)
			}
		}
	})
	if err != nil || answer != "The whole answer." {
		t.Fatalf("answer=%q err=%v", answer, err)
	}
	if len(waits) != 3 || len(notices) != 3 {
		t.Fatalf("waits=%v notices=%q", waits, notices)
	}
	if !strings.Contains(notices[0], "HTTP 529: Overloaded") || !strings.Contains(notices[0], "(1 of 5)") || strings.Contains(notices[0], "starts over") {
		t.Errorf("first notice: %s", notices[0])
	}
	for _, notice := range notices[1:] {
		if !strings.Contains(notice, "connection dropped") || !strings.Contains(notice, "starts over") {
			t.Errorf("notice for a cut reply: %s", notice)
		}
	}
	if messages := a.messages; len(messages) != 2 || messages[1].Content != "The whole answer." {
		t.Fatalf("the failed tries are in the conversation: %+v", messages)
	}
}

func TestProviderRetriesHaveLimits(t *testing.T) {
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	for name, test := range map[string]struct {
		err   error
		calls int
	}{
		"keeps failing":           {overloaded(), 1 + len(providerRetryDelays)},
		"nothing is listening":    {&provider.Error{Kind: provider.ErrorUnavailable, Retryable: true, Err: refused}, 1},
		"asks for an hour":        {&provider.Error{Kind: provider.ErrorRateLimit, StatusCode: 429, RetryAfter: time.Hour}, 1},
		"the allowance is spent":  {&provider.Error{Kind: provider.ErrorRateLimit, StatusCode: 429, Message: "You exceeded your current quota"}, 1},
		"the key is wrong":        {&provider.Error{Kind: provider.ErrorAuthentication, StatusCode: 401}, 1},
		"the request is not good": {&provider.Error{Kind: provider.ErrorInvalidRequest, StatusCode: 400}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			client := &scriptedStream{replies: []streamed{{err: test.err}}}
			a := leanAgent(t, client, appconfig.Provider{})
			_, err := a.Run(t.Context(), "question", nil)
			if !errors.Is(err, test.err) || len(client.requests) != test.calls {
				t.Fatalf("calls=%d, want %d; err=%v", len(client.requests), test.calls, err)
			}
			if test.calls > 1 && !strings.Contains(err.Error(), "tried again 5 times") {
				t.Fatalf("the error does not say it was tried again: %v", err)
			}
		})
	}
}

func TestCancelWhileWaitingToRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	a := leanAgent(t, &scriptedStream{replies: []streamed{{err: overloaded()}}}, appconfig.Provider{})
	a.pause = func(ctx context.Context, _ time.Duration) error { cancel(); return pauseFor(ctx, time.Hour) }
	if _, err := a.Run(ctx, "question", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func TestUnreadableArgumentsGoBackToTheModel(t *testing.T) {
	ran := 0
	look := readTool("look", func(context.Context, json.RawMessage) (string, error) { ran++; return "seen", nil })
	client := &scriptedStream{replies: []streamed{
		{response: provider.Response{Stop: "tool_calls", ToolCalls: []provider.ToolCall{
			{ID: "bad", Name: "look", Arguments: json.RawMessage(`{}`), ArgumentError: "the arguments are not valid JSON"},
			{ID: "good", Name: "look", Arguments: json.RawMessage(`{}`)}}}},
		{response: provider.Response{Content: "done", Stop: "stop"}},
	}}
	a := leanAgent(t, client, appconfig.Provider{}, look)
	if answer, err := a.Run(t.Context(), "look", nil); err != nil || answer != "done" {
		t.Fatalf("answer=%q err=%v", answer, err)
	}
	messages := a.messages
	answered(t, messages)
	if ran != 1 || !strings.Contains(messages[2].Content, "not valid JSON") || messages[3].Content != "seen" || !messages[2].ToolFailed || messages[3].ToolFailed {
		t.Fatalf("ran=%d messages=%+v", ran, messages)
	}
}

func TestCancelStopsTheRestOfABatch(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	ran := 0
	look := readTool("look", func(context.Context, json.RawMessage) (string, error) { ran++; cancel(); return "seen", nil })
	client := &scriptedStream{replies: []streamed{{response: provider.Response{Stop: "tool_calls", ToolCalls: []provider.ToolCall{
		{ID: "one", Name: "look", Arguments: json.RawMessage(`{}`)},
		{ID: "two", Name: "look", Arguments: json.RawMessage(`{}`)},
		{ID: "three", Name: "look", Arguments: json.RawMessage(`{}`)}}}}}}
	a := leanAgent(t, client, appconfig.Provider{}, look)
	if _, err := a.Run(ctx, "look", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
	if ran != 1 {
		t.Fatalf("%d calls ran after the turn was cancelled", ran-1)
	}
	answered(t, a.messages)
}

func TestTheSameResultThreeTimesIsPointedOut(t *testing.T) {
	watch := repeatWatch{}
	call := provider.ToolCall{Name: "run_command", Arguments: json.RawMessage(`{"command":"go test ./..."}`)}
	for i, result := range []string{"FAIL 1.21s", "FAIL 1.4s", "FAIL 980ms", "FAIL 2s", "ok 1s", "FAIL 1s"} {
		if noted := watch.note(call, result) != ""; noted != (i == 2 || i == 3) {
			t.Errorf("result %d (%s): noted=%v", i+1, result, noted)
		}
	}
	poll := provider.ToolCall{Name: "process_output", Arguments: json.RawMessage(`{"id":1}`)}
	for range 5 {
		if note := watch.note(poll, "still running"); note != "" {
			t.Fatalf("watching a process was called a repeat: %s", note)
		}
	}
}
