package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/robert-mcdermott/collomia/internal/tools"
)

// The broker carries the command to the TUI and the result back, and a
// cancelled turn does not wait forever for a terminal nobody is at.
func TestBrokerHandsACommandToTheTerminalAndReturnsItsResult(t *testing.T) {
	broker := NewApprovalBroker()
	done := make(chan struct{})
	var result tools.HandoffResult
	var err error
	go func() {
		result, err = broker.Handoff(context.Background(), "sudo true")
		close(done)
	}()
	msg, ok := broker.wait()().(handoffMsg)
	if !ok || msg.envelope.command != "sudo true" {
		t.Fatalf("the TUI received %#v", msg)
	}
	msg.envelope.reply <- handoffReply{result: tools.HandoffResult{Output: "ok\n", ExitCode: 0}}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the tool call never got its result")
	}
	if err != nil || result.Output != "ok\n" {
		t.Fatalf("result = %+v, %v", result, err)
	}

	failed := make(chan error, 1)
	go func() {
		_, failure := broker.Handoff(context.Background(), "sudo false")
		failed <- failure
	}()
	failing := broker.wait()().(handoffMsg)
	failing.envelope.reply <- handoffReply{err: errors.New("did not run")}
	select {
	case failure := <-failed:
		if failure == nil {
			t.Fatal("a hand-off that did not run was reported as a result")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the failing hand-off never returned")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, cancelErr := broker.Handoff(ctx, "sudo true"); !errors.Is(cancelErr, context.Canceled) {
		t.Fatalf("a cancelled turn should not wait for the terminal: %v", cancelErr)
	}
}

// When the command returns, the waiting tool call gets its output and exit
// status, and the transcript records that something ran outside it.
func TestFinishedHandoffReachesTheToolCallAndTheTranscript(t *testing.T) {
	if !tools.HandoffSupported() {
		t.Skip("not supported on this platform")
	}
	m := newTestModel(t)
	handoff, err := tools.PrepareHandoff(m.runtime.Workspace, "echo from-the-terminal; exit 4")
	if err != nil {
		t.Fatal(err)
	}
	env := handoffEnvelope{command: "echo from-the-terminal; exit 4", reply: make(chan handoffReply, 1)}
	(&m).finishHandoff(handoffDoneMsg{envelope: env, handoff: handoff, err: handoff.Cmd.Run()})
	reply := <-env.reply
	if reply.err != nil || reply.result.ExitCode != 4 || !strings.Contains(reply.result.Output, "from-the-terminal") {
		t.Fatalf("reply = %+v", reply)
	}
	last := m.blocks[len(m.blocks)-1].content
	if !strings.Contains(last, "You ran in your terminal: echo from-the-terminal") || !strings.Contains(last, "Exit status 4") {
		t.Fatalf("transcript = %q", last)
	}
	// A hand-off whose command never ran reports that, and says so on screen.
	broken, err := tools.PrepareHandoff(m.runtime.Workspace, "true")
	if err != nil {
		t.Fatal(err)
	}
	env = handoffEnvelope{command: "true", reply: make(chan handoffReply, 1)}
	(&m).finishHandoff(handoffDoneMsg{envelope: env, handoff: broken, err: errors.New("terminal unavailable")})
	if reply = <-env.reply; reply.err == nil {
		t.Fatalf("a command that never ran was reported as a result: %+v", reply)
	}
	if last = m.blocks[len(m.blocks)-1].content; !strings.Contains(last, "could not be read") {
		t.Fatalf("transcript = %q", last)
	}
}
