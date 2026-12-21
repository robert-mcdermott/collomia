package tui

import (
	"context"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/robert-mcdermott/collomia/internal/setup"
)

const lightThemeName = "collomia-light"

// startingTheme is the theme for a preference that may be empty. With none,
// a light terminal gets the light theme: the dark one would repaint the
// window of someone who chose otherwise for everything else.
func startingTheme(name string, darkTerminal func() bool) Theme {
	if name == "" && !darkTerminal() {
		name = lightThemeName
	}
	return resolveTheme(name)
}

// codeFormatter names the Chroma formatter for the colours this terminal
// has. Lip Gloss reduces everything else to them, but Chroma writes its own
// escapes, and a terminal without 24-bit colour shows those as anything from
// the wrong shade to blinking text.
func codeFormatter() string {
	switch lipgloss.ColorProfile() {
	case termenv.ANSI256:
		return "terminal256"
	case termenv.ANSI:
		return "terminal16"
	case termenv.Ascii:
		return "noop"
	}
	return "terminal16m"
}

// saveTheme keeps the theme in use for new sessions.
func (m *Model) saveTheme() tea.Cmd {
	name := m.theme.Name
	return m.startJob("saving the theme", func(context.Context) func(*Model) {
		path, err := setup.GlobalPath()
		if err == nil {
			err = setup.SaveTheme(path, name)
		}
		return func(m *Model) {
			if err != nil {
				m.addError(fmt.Errorf("save the theme: %w", err))
				return
			}
			m.addSystem("New sessions start with the " + name + " theme.")
		}
	})
}

// placeholder is what an empty prompt suggests, in the words of the mode.
func (m Model) placeholder() string {
	if m.runtime.TaskMode.String() == "work" {
		return "Ask Collomia to find out, analyze, write, fix…  (/ for commands)"
	}
	return "Ask Collomia to build, debug, explain…  (/ for commands)"
}

// withNewOutput marks the last row when more has arrived below what is on
// screen. Someone reading further up otherwise cannot tell a finished answer
// from a silent one.
func (m Model) withNewOutput(rows []string) []string {
	if !m.unseenOutput || m.tab != tabChat || len(rows) == 0 || m.viewport.AtBottom() {
		return rows
	}
	key := m.binding("scroll_bottom")
	if m.input.Value() != "" {
		key = "ctrl+end"
	}
	label := badge("↓ new output · "+key, m.theme.Accent)
	width := m.viewport.Width - lipgloss.Width(label) - 1
	if width < 1 {
		return rows
	}
	last := len(rows) - 1
	rows[last] = fitLine(ansi.Truncate(rows[last], width-1, ""), width) + label
	return rows
}

// earlierPromptsMsg brings the prompts of earlier sessions in this folder.
type earlierPromptsMsg struct{ prompts []string }

const earlierPrompts = 200

func (m Model) loadEarlierPrompts() tea.Cmd {
	store, sess := m.runtime.Sessions, m.runtime.Session
	if store == nil {
		return nil
	}
	except := ""
	if sess != nil {
		except = sess.Meta.ID
	}
	return func() tea.Msg { return earlierPromptsMsg{store.RecentPrompts(earlierPrompts, except)} }
}

// recallEarlier puts the prompts of earlier sessions before this one's.
func (m *Model) recallEarlier(prompts []string) {
	m.promptHistory = append(append([]string{}, prompts...), m.promptHistory[m.earlier:]...)
	m.historyIndex += len(prompts) - m.earlier
	m.earlier = len(prompts)
}
