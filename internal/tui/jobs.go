package tui

import (
	"context"
	"errors"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// localJobMsg is a finished piece of local work. apply puts its outcome on
// screen, on the interface's own goroutine.
type localJobMsg struct{ apply func(*Model) }

// startJob runs work that may take a while, or that may need an answer from
// the person, without holding the interface. Work run inside Update stops the
// screen for as long as it lasts, and if it asks for an approval it waits
// forever for a dialog that cannot be drawn.
//
// It counts as the running turn: esc cancels it, and nothing else that needs
// the agent can start meanwhile.
func (m *Model) startJob(label string, work func(ctx context.Context) func(*Model)) tea.Cmd {
	ctx, cancel := context.WithCancel(m.runContext)
	m.busy = true
	m.job = label
	m.turnStarted = time.Now()
	m.cancel = cancel
	m.runLifetime.Add(1)
	lifetime := m.runLifetime
	return tea.Batch(func() tea.Msg {
		defer lifetime.Done()
		defer cancel()
		apply := work(ctx)
		if ctx.Err() != nil {
			// The error a cancelled call returns says how it was interrupted,
			// which is not what the person wants to know.
			return localJobMsg{apply: func(m *Model) {
				m.addSystem(label + " was cancelled.")
			}}
		}
		return localJobMsg{apply: apply}
	}, m.progressTick())
}

// showError is the outcome of a job that failed.
func showError(err error) func(*Model) {
	return func(m *Model) { m.addError(err) }
}

func (m *Model) finishJob(msg localJobMsg) {
	m.settleBusy()
	msg.apply(m)
	m.layout()
	m.refresh()
}

// settleBusy returns the session to idle.
func (m *Model) settleBusy() {
	m.busy = false
	m.job = ""
	m.cancel = nil
	m.cancelling = false
	m.input.Focus()
}

// interrupt stops whatever is running. A dialog the work was waiting on is
// answered with a refusal first, so nothing is left on screen asking about
// something that is no longer going to happen.
func (m *Model) interrupt() tea.Cmd {
	if !m.cancelling {
		m.cancelling = true
		m.cancel()
	}
	return m.dismissDialogs()
}

// dismissDialogs refuses a waiting approval or question and listens for the
// next one.
func (m *Model) dismissDialogs() tea.Cmd {
	waiting := false
	m.hunkReview = nil
	if m.pending != nil {
		if m.approvalEntry != "" {
			m.endApprovalEntry()
		}
		m.pending.reply <- permissionRefused
		m.pending = nil
		waiting = true
	}
	if m.question != nil {
		m.question.reply <- ""
		m.question = nil
		m.setComposerValue(m.questionDraft)
		m.questionDraft = ""
		waiting = true
	}
	if !waiting {
		return nil
	}
	m.input.Focus()
	m.layout()
	return m.broker.wait()
}

// handleInterruptKey is ctrl+c. It works everywhere, including over a dialog
// and while an earlier cancel has not finished.
func (m Model) handleInterruptKey() (tea.Model, tea.Cmd) {
	if m.busy && m.cancel != nil {
		if m.cancelling {
			return m, tea.Quit
		}
		cmd := m.interrupt()
		m.addSystem("Cancelling current turn… press ctrl+c again to quit without waiting.")
		m.refresh()
		return m, cmd
	}
	if m.agentIntegration != nil {
		return m.handleAgentIntegrationKey(tea.KeyMsg{Type: tea.KeyEsc})
	}
	if m.picker != nil {
		cmd, _ := m.handlePickerKey(tea.KeyMsg{Type: tea.KeyEsc})
		return m, cmd
	}
	if !m.quitArmed && (m.input.Value() != "" || len(m.pendingAttachments) > 0) {
		m.quitArmed = true
		return m, m.flash("unsent prompt · ctrl+c again quits")
	}
	return m, tea.Quit
}

var errJobBusy = errors.New("wait for the current turn to finish first")

// flashFor is how long a passing notice stays in the status bar.
const flashFor = 4 * time.Second

type flashDoneMsg struct{ id int }

// flash shows a short notice in the status bar for a few seconds. It is for
// things worth saying and not worth a line in the transcript.
func (m *Model) flash(text string) tea.Cmd {
	m.flashText = text
	m.flashID++
	id := m.flashID
	return tea.Tick(flashFor, func(time.Time) tea.Msg { return flashDoneMsg{id: id} })
}

// typingWindow is how recently a key must have been pressed for the person to
// count as typing when a dialog opens over them, and approvalPause is how long
// they must stop before a key is taken as an answer.
const (
	typingWindow  = time.Second
	approvalPause = 700 * time.Millisecond
)

// isTyping reports a key that produces or edits text.
func isTyping(key tea.KeyMsg) bool {
	switch key.Type {
	case tea.KeyRunes, tea.KeySpace, tea.KeyBackspace, tea.KeyEnter:
		return true
	}
	return false
}

// guardApproval starts the pause for a dialog that opened while the person
// was typing.
func (m *Model) guardApproval() {
	m.approvalArmed = time.Time{}
	if now := time.Now(); now.Sub(m.lastTyped) < typingWindow {
		m.approvalArmed = now.Add(approvalPause)
	}
}

// strayApprovalKey reports a key that belongs to the sentence the person was
// writing when the dialog appeared. It goes into the draft instead of
// answering, so a prompt containing a y approves nothing.
func (m *Model) strayApprovalKey(key tea.KeyMsg) bool {
	if m.approvalArmed.IsZero() || m.approvalEntry != "" || !isTyping(key) {
		return false
	}
	now := time.Now()
	if !now.Before(m.approvalArmed) {
		m.approvalArmed = time.Time{}
		return false
	}
	m.approvalArmed = now.Add(approvalPause)
	if key.Type == tea.KeyRunes || key.Type == tea.KeySpace {
		m.input.InsertString(string(key.Runes))
	}
	return true
}
