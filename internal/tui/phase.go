package tui

import (
	"fmt"
	"io"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	runtimeevent "github.com/robert-mcdermott/collomia/internal/event"
)

// phase is what a turn is doing at the moment, for the status line. A single
// "working" cannot be told apart from being stuck: a model that is thinking, a
// test run in its third minute and a provider that has stopped answering all
// looked the same.
type phase struct {
	name  string
	since time.Time
	// until is set while waiting to try a provider again.
	until time.Time
}

const waitingForModel = "waiting for the model"

func (m *Model) enterPhase(name string) {
	if m.phase.name != name || !m.phase.until.IsZero() {
		m.phase = phase{name: name, since: time.Now()}
	}
}

// followPhase works out from an event what the turn is doing now.
func (m *Model) followPhase(e runtimeevent.Event) {
	switch e.Kind {
	case runtimeevent.KindReasoningDelta:
		m.enterPhase("thinking")
	case runtimeevent.KindTextDelta:
		m.enterPhase("answering")
	case runtimeevent.KindToolCallDelta:
		if e.ToolCall != nil && e.ToolCall.Name != "" {
			m.enterPhase(preparing(e.ToolCall.Name))
		}
	case runtimeevent.KindToolStart:
		if e.Tool != nil {
			// Two in a row are two things, each with its own clock.
			m.phase = phase{name: running(e.Tool.Name), since: time.Now()}
		}
	case runtimeevent.KindToolResult:
		m.enterPhase(waitingForModel)
	case runtimeevent.KindWarning:
		if e.Provider != nil && e.Provider.Retryable && e.Provider.RetryAfterMS > 0 {
			now := time.Now()
			m.phase = phase{name: waitingForModel, since: now, until: now.Add(time.Duration(e.Provider.RetryAfterMS) * time.Millisecond)}
		}
	}
}

func preparing(tool string) string {
	switch tool {
	case "write_file", "edit_file", "apply_patch":
		return "preparing a file"
	case "run_command", "start_process":
		return "preparing a command"
	}
	return "preparing " + tool
}

func running(tool string) string {
	switch tool {
	case "run_command":
		return "running a command"
	case "delegate":
		return "waiting for agents"
	case "ask_user":
		return "waiting for you"
	}
	return "running " + tool
}

// describe is the phase and how long it has lasted.
func (p phase) describe(now time.Time) string {
	if wait := p.until.Sub(now); wait > 0 {
		return fmt.Sprintf("trying again in %s", (wait + time.Second - 1).Truncate(time.Second))
	}
	name, since := p.name, p.since
	if !p.until.IsZero() {
		since = p.until
	}
	return fmt.Sprintf("%s %s", name, max(0, now.Sub(since)).Truncate(time.Second))
}

// clockMsg redraws the status line once a second where nothing else moves.
type clockMsg struct{}

func clockTick() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return clockMsg{} })
}

// windowTitle names the folder in the terminal's title or tab, and marks it
// while a turn runs or waits, which is what someone in another tab wants to
// know.
func (m *Model) windowTitle() tea.Cmd {
	title := "collo · " + filepath.Base(m.runtime.Workspace)
	switch {
	case m.modalActive():
		title = "? " + title
	case m.busy:
		title = "● " + title
	}
	if title == m.title {
		return nil
	}
	m.title = title
	return tea.SetWindowTitle(notifyText(title))
}

// KeepWindowTitle asks the terminal to remember its title, and
// RestoreWindowTitle to go back to it. Terminals without the feature ignore
// both.
func KeepWindowTitle(output io.Writer)    { _, _ = io.WriteString(output, "\x1b[22;2t") }
func RestoreWindowTitle(output io.Writer) { _, _ = io.WriteString(output, "\x1b[23;2t") }
