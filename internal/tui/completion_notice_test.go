package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/provider"
)

func TestCompletionNoticeIsCollapsibleAndRestored(t *testing.T) {
	detail := "Collomia completion controller (intervention 1 of 2): this response cannot finish the turn yet.\nRecorded gaps:\n- PRIVATE_DIAGNOSTIC"
	m := newTestModel(t)
	m.handleEvent(event.Event{Kind: event.KindWarning, Text: detail})
	if got := m.chatContent(); !strings.Contains(got, "Checking remaining work") || strings.Contains(got, "PRIVATE_DIAGNOSTIC") {
		t.Fatalf("not collapsed: %s", got)
	}
	m.expandTools = true
	if got := m.chatContent(); !strings.Contains(got, "PRIVATE_DIAGNOSTIC") {
		t.Fatal("details missing on expansion")
	}
	entry := m.blocks[len(m.blocks)-1]
	if rawBlockText(entry) != detail {
		t.Fatal("diagnostics lost from searchable/copyable transcript")
	}
	restored := restoredBlocks([]provider.Message{{Role: "user", Content: detail}})
	if len(restored) != 1 || restored[0].role != "status-detail" || restored[0].content != detail {
		t.Fatalf("resume: %+v", restored)
	}
	m.handleEvent(event.Event{Kind: event.KindWarning, Text: "Real warning needs attention"})
	if m.blocks[len(m.blocks)-1].role != "system" {
		t.Fatal("ordinary warning collapsed")
	}
	m.addError(errors.New("Actual blocked outcome"))
	if m.blocks[len(m.blocks)-1].role != "error" {
		t.Fatal("block hidden")
	}
}

// Under trust and nudge the runtime speaks twice at most: one reminder the
// model sees, and one summary only the reader sees.
func TestLeanTurnNoticesAreOneQuietLineEach(t *testing.T) {
	m := newTestModel(t)
	reminder := "Collomia reminder: you changed main.go and nothing has been run since."
	m.handleEvent(event.Event{Kind: event.KindWarning, Text: reminder})
	hook := "Stop hook feedback (from the user's configured hook; continue the task): make test has not passed"
	m.handleEvent(event.Event{Kind: event.KindWarning, Text: hook})
	got := m.chatContent()
	if !strings.Contains(got, "Reminded to check the changes") || !strings.Contains(got, "Stop hook sent the turn back") {
		t.Fatalf("notices not summarized: %s", got)
	}
	if strings.Contains(got, "nothing has been run since") || strings.Contains(got, "make test has not passed") {
		t.Fatalf("notice bodies shown while collapsed: %s", got)
	}
	// Both were sent to the model as user messages, so a resumed session
	// must not show them as something the user typed.
	restored := restoredBlocks([]provider.Message{{Role: "user", Content: reminder}, {Role: "user", Content: hook}})
	if len(restored) != 2 || restored[0].role != "status-detail" || restored[1].role != "status-detail" {
		t.Fatalf("resume: %+v", restored)
	}

	before := len(m.blocks)
	m.handleEvent(event.Event{Kind: event.KindTurnEnd})
	if len(m.blocks) != before {
		t.Fatal("a turn with nothing to report added a line")
	}
	m.handleEvent(event.Event{Kind: event.KindTurnEnd, Text: "2 files changed · `go test ./...` passed"})
	if got := m.chatContent(); !strings.Contains(got, "2 files changed") || !strings.Contains(got, "passed") {
		t.Fatalf("summary missing: %s", got)
	}
}
