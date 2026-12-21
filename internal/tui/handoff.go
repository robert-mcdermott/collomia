package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// handoffDoneMsg reports that a command the person ran in their own terminal
// has returned.
type handoffDoneMsg struct {
	envelope handoffEnvelope
	handoff  *tools.Handoff
	err      error
}

// startHandoff releases the terminal to one command. The person approved it
// in the dialog a moment ago; from here it is their terminal, and anything
// they type goes to the program. The TUI comes back when it returns.
func (m Model) startHandoff(env handoffEnvelope) (tea.Model, tea.Cmd) {
	handoff, err := tools.PrepareHandoff(m.runtime.Workspace, env.command)
	if err != nil {
		env.reply <- handoffReply{err: err}
		m.addError(fmt.Errorf("could not hand the command to the terminal: %w", err))
		m.refresh()
		return m, m.broker.wait()
	}
	return m, tea.ExecProcess(handoff.Cmd, func(err error) tea.Msg {
		return handoffDoneMsg{envelope: env, handoff: handoff, err: err}
	})
}

// finishHandoff sends the result back to the waiting tool call and leaves a
// line in the transcript, so the record shows a command ran outside it.
func (m *Model) finishHandoff(msg handoffDoneMsg) {
	result, err := msg.handoff.Finish(msg.err)
	msg.envelope.reply <- handoffReply{result: result, err: err}
	m.input.Focus()
	if err != nil {
		m.addSystem("You ran in your terminal: " + msg.envelope.command + "\nIts result could not be read: " + err.Error())
	} else {
		m.addSystem(fmt.Sprintf("You ran in your terminal: %s\nExit status %d. The output was returned to the model.", msg.envelope.command, result.ExitCode))
	}
	m.layout()
	m.refresh()
}
