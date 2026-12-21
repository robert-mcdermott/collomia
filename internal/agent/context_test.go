package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/provider"
)

// round is an assistant message with calls and their results of size bytes.
func round(name string, calls, size int) []provider.Message {
	message := provider.Message{Role: "assistant"}
	var results []provider.Message
	for i := range calls {
		id := fmt.Sprintf("%s-%d", name, i)
		message.ToolCalls = append(message.ToolCalls, provider.ToolCall{ID: id, Name: "look", Arguments: json.RawMessage(`{}`)})
		results = append(results, provider.Message{Role: "tool", ToolCallID: id, Content: "first line\n" + strings.Repeat("x", size) + "\nlast line"})
	}
	return append([]provider.Message{message}, results...)
}

func TestCompactionNeverSeparatesACallFromItsResults(t *testing.T) {
	user := provider.Message{Role: "user", Content: "do it"}
	said := provider.Message{Role: "assistant", Content: "working"}
	for name, test := range map[string]struct {
		messages []provider.Message
		want     int
	}{
		"plain talk":              {[]provider.Message{user, said, user, said, user, said, user, said, user, said}, 4},
		"past the results":        {append(append([]provider.Message{user, said}, round("a", 3, 1)...), user, said, user, said), 6},
		"ends with a large batch": {append([]provider.Message{user, said, user, said}, round("a", 9, 1)...), 4},
		"only a large batch":      {append([]provider.Message{user}, round("a", 9, 1)...), 0},
		"too short":               {[]provider.Message{user, said, user}, 0},
	} {
		cut := compactionCut(test.messages)
		if cut != test.want {
			t.Errorf("%s: cut at %d, want %d", name, cut, test.want)
		}
		if cut > 0 && test.messages[cut].Role == "tool" {
			t.Errorf("%s: the kept part starts with a result", name)
		}
	}
}

func TestCompactionLeavesRoomForTheReply(t *testing.T) {
	for _, test := range []struct{ window, maxTokens, want int }{
		{200_000, 0, 160_000}, {200_000, 8_000, 160_000}, {128_000, 32_000, 93_440}, {32_000, 32_000, 16_000},
	} {
		if got := compactionThreshold(test.window, test.maxTokens); got != test.want {
			t.Errorf("window %d with %d for the reply: %d, want %d", test.window, test.maxTokens, got, test.want)
		}
	}
}

func TestShortenedResultKeepsBothEnds(t *testing.T) {
	long := "START " + strings.Repeat("é", 5000) + " saved as session artifact art_12 (1 of 2) " + strings.Repeat("é", 5000) + " END"
	short := shortenResult(long, 1024)
	if len(short) > 1400 || !strings.HasPrefix(short, "START") || !strings.HasSuffix(short, "END") || !utf8.ValidString(short) {
		t.Fatalf("%d bytes: %s", len(short), short)
	}
	if !strings.Contains(short, "read_tool_result with id art_12") {
		t.Fatalf("lost where the whole result is: %s", short)
	}
	if again := shortenResult(short, 1024); again != short {
		t.Fatal("shortening a shortened result changed it")
	}
}

func TestOldResultsAreShortenedBeforeAnythingIsSummarized(t *testing.T) {
	client := &scriptedStream{replies: []streamed{{response: provider.Response{Content: "done", Stop: "stop"}}}}
	a := leanAgent(t, client, appconfig.Provider{Context: 40_000})
	messages := []provider.Message{{Role: "user", Content: "start"}}
	for i := range 8 {
		messages = append(messages, round(fmt.Sprint(i), 1, 14_000)...)
	}
	a.SetMessages(messages)
	var notices []string
	if _, err := a.Run(t.Context(), "carry on", func(e event.Event) {
		if e.Kind == event.KindCompaction {
			notices = append(notices, e.Text)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if len(notices) != 1 || !strings.Contains(notices[0], "shortened older tool results") || len(client.requests) != 1 {
		t.Fatalf("notices=%q requests=%d", notices, len(client.requests))
	}
	short, whole := 0, 0
	for _, message := range client.requests[0].Messages {
		if message.Role == "tool" {
			if len(message.Content) < 2000 {
				short++
			} else {
				whole++
			}
		}
	}
	if short != 4 || whole != trimKeepRounds {
		t.Fatalf("%d shortened and %d whole results", short, whole)
	}
	if len(messages[2].Content) < 14_000 {
		t.Fatal("the caller's copy, which is what the session keeps, was changed")
	}
}

func TestTooLongForTheModelIsShortenedOnce(t *testing.T) {
	tooLong := &provider.Error{Kind: provider.ErrorInvalidRequest, StatusCode: 400, Message: "This model's maximum context length is 8192 tokens."}
	client := &scriptedStream{replies: []streamed{
		{err: tooLong},
		{response: provider.Response{Content: "summary of the work", Stop: "stop"}},
		{response: provider.Response{Content: "done", Stop: "stop"}},
	}}
	a := leanAgent(t, client, appconfig.Provider{})
	a.SetMessages(append(append([]provider.Message{{Role: "user", Content: "start"}}, round("a", 2, 50_000)...), round("b", 6, 50_000)...))
	if answer, err := a.Run(t.Context(), "carry on", nil); err != nil || answer != "done" {
		t.Fatalf("answer=%q err=%v", answer, err)
	}
	size := func(request provider.Request) (n int) {
		for _, message := range request.Messages {
			n += len(message.Content)
		}
		return n
	}
	if before, after := size(client.requests[0]), size(client.requests[2]); after > before/5 {
		t.Fatalf("the second try was %d bytes, the first %d", after, before)
	}
	if !strings.Contains(client.requests[2].Messages[0].Content, "summary of the work") {
		t.Fatal("the summary is not in the second try")
	}
	answered(t, client.requests[2].Messages[1:])

	client = &scriptedStream{replies: []streamed{{err: tooLong}}}
	a = leanAgent(t, client, appconfig.Provider{})
	a.SetMessages(round("a", 2, 50_000))
	if _, err := a.Run(context.Background(), "carry on", nil); err == nil || len(client.requests) != 2 {
		t.Fatalf("requests=%d err=%v", len(client.requests), err)
	}
}

func TestFailedCompactionIsNotPaidForEveryTime(t *testing.T) {
	client := &scriptedStream{replies: []streamed{{err: &provider.Error{Kind: provider.ErrorInvalidRequest, Message: "no"}}}}
	a := leanAgent(t, client, appconfig.Provider{Context: 10_000})
	var messages []provider.Message
	for range 20 {
		messages = append(messages, provider.Message{Role: "user", Content: strings.Repeat("word ", 400)})
	}
	a.SetMessages(messages)
	for range 3 {
		a.makeRoom(t.Context(), func(event.Event) {})
	}
	if len(client.requests) != 1 {
		t.Fatalf("%d summary requests, want 1", len(client.requests))
	}
}
