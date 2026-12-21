package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

type approvalEnvelope struct {
	request permission.Request
	reply   chan permission.Decision
}

// permissionRefused is a plain no.
var permissionRefused = permission.Decision{}

type approvalMsg struct{ envelope approvalEnvelope }

// Question is a typed pause: the agent asks, the user answers, the run
// continues without ending the turn.
type Question struct {
	Text    string
	Options []string
}
type questionEnvelope struct {
	question Question
	reply    chan string
}
type questionMsg struct{ envelope questionEnvelope }

// handoffEnvelope carries a command the person has approved running in their
// own terminal, and the channel its result goes back on.
type handoffEnvelope struct {
	command string
	reply   chan handoffReply
}
type handoffReply struct {
	result tools.HandoffResult
	err    error
}
type handoffMsg struct{ envelope handoffEnvelope }

type ApprovalBroker struct {
	requests  chan approvalEnvelope
	questions chan questionEnvelope
	handoffs  chan handoffEnvelope
}

func NewApprovalBroker() *ApprovalBroker {
	return &ApprovalBroker{requests: make(chan approvalEnvelope), questions: make(chan questionEnvelope), handoffs: make(chan handoffEnvelope)}
}

// Handoff asks the TUI to release the terminal to one command and blocks for
// its result. The command has already been approved by the time this is
// called; this is the running of it.
func (b *ApprovalBroker) Handoff(ctx context.Context, command string) (tools.HandoffResult, error) {
	reply := make(chan handoffReply, 1)
	select {
	case b.handoffs <- handoffEnvelope{command: command, reply: reply}:
	case <-ctx.Done():
		return tools.HandoffResult{}, ctx.Err()
	}
	select {
	case answer := <-reply:
		return answer.result, answer.err
	case <-ctx.Done():
		return tools.HandoffResult{}, ctx.Err()
	}
}

// Ask delivers a question to the TUI and blocks for the user's answer.
func (b *ApprovalBroker) Ask(ctx context.Context, question Question) (string, error) {
	reply := make(chan string, 1)
	env := questionEnvelope{question: question, reply: reply}
	select {
	case b.questions <- env:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	select {
	case answer := <-reply:
		return answer, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
func (b *ApprovalBroker) Approve(ctx context.Context, request permission.Request) (permission.Decision, error) {
	reply := make(chan permission.Decision, 1)
	env := approvalEnvelope{request: request, reply: reply}
	select {
	case b.requests <- env:
	case <-ctx.Done():
		return permission.Decision{}, ctx.Err()
	}
	select {
	case decision := <-reply:
		return decision, nil
	case <-ctx.Done():
		return permission.Decision{}, ctx.Err()
	}
}
func (b *ApprovalBroker) wait() tea.Cmd {
	return func() tea.Msg {
		select {
		case env := <-b.requests:
			return approvalMsg{envelope: env}
		case env := <-b.questions:
			return questionMsg{envelope: env}
		case env := <-b.handoffs:
			return handoffMsg{envelope: env}
		}
	}
}
