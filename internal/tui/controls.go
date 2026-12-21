package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/robert-mcdermott/collomia/internal/completionpolicy"
	"github.com/robert-mcdermott/collomia/internal/provider"
)

// Session controls reachable by a click. Each opens the same picker the
// keyboard uses, and each choice runs the slash command a user would have
// typed, so the mouse can do nothing the keyboard cannot and every guard,
// confirmation line and error message is shared.
const (
	controlMenu       = "menu"
	controlModel      = "model"
	controlMode       = "mode"
	controlAutonomy   = "autonomy"
	controlEffort     = "effort"
	controlPlan       = "plan"
	controlCompletion = "completion"
	controlMouse      = "mouse"
)

// statusControlAt reports which control, if any, was drawn at column x of the
// status bar. It lays the bar out exactly as renderStatusBar does, so badges
// dropped for width are not clickable ghosts.
func (m Model) statusControlAt(x int) string {
	segments, controls := m.statusBarParts()
	kept, tier := m.fitStatusBar(segments, controls)
	if tier < 0 {
		// The bar was truncated mid-badge; positions are no longer reliable.
		return ""
	}
	column := 0
	for _, segment := range kept {
		width := lipgloss.Width(segment.text)
		if x >= column && x < column+width {
			return segment.control
		}
		column += width + 1 // the separator renderSegments puts between badges
	}
	return ""
}

// clickStatusBar opens the control under a click on the bottom row.
func (m Model) clickStatusBar(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	control := m.statusControlAt(msg.X)
	if control == "" {
		return m, nil
	}
	cmd := m.openControl(control)
	m.layout()
	m.refresh()
	return m, cmd
}

// openControl opens one control's picker. While a turn is running the
// controls are refused in the same words a typed command would be.
func (m *Model) openControl(control string) tea.Cmd {
	if m.busy {
		m.addError(fmt.Errorf("session controls are unavailable while the current turn is running; esc cancels it"))
		return nil
	}
	if m.tab != tabChat {
		m.switchTab(tabChat)
	}
	m.paletteOn = false
	switch control {
	case controlMenu:
		m.openControlsMenu()
	case controlModel:
		m.openModelPicker()
	case controlMode:
		m.openChoicePicker("Task mode", m.runtime.TaskMode.String(), "/mode", []pickerItem{
			{id: "developer", title: "developer", desc: "software and repository work"},
			{id: "work", title: "work", desc: "general-purpose tasks in any folder; Git is optional"},
		})
	case controlAutonomy:
		m.openChoicePicker("Autonomy", m.runtime.Permissions.Mode(), "/autonomy", []pickerItem{
			{id: "ask", title: "ask", desc: "ask before writes and commands"},
			{id: "workspace", title: "workspace", desc: "edit files in the workspace without asking; ask before commands"},
			{id: "autopilot", title: "autopilot", desc: "run workspace tools without asking; hard safety denials still apply"},
		})
	case controlPlan:
		current := "off"
		if m.runtime.Agent.Plan() {
			current = "on"
		}
		m.openChoicePicker("Plan mode", current, "/plan", []pickerItem{
			{id: "off", title: "off", desc: "carry out the work"},
			{id: "on", title: "on", desc: "read and propose a plan; change nothing"},
		})
	case controlCompletion:
		setting, effective := m.runtime.Completion()
		items := []pickerItem{
			{id: string(completionpolicy.Auto), title: "auto", desc: "nudge in Developer, trust in Work"},
			{id: string(completionpolicy.Trust), title: "trust", desc: "the turn ends when the model stops"},
			{id: string(completionpolicy.Nudge), title: "nudge", desc: "one reminder when changes went unchecked"},
			{id: string(completionpolicy.Strict), title: "strict", desc: "hold the answer until every check is accounted for"},
		}
		title := "Completion"
		if setting != effective {
			title += " (now " + effective + ")"
		}
		m.openChoicePicker(title, setting, "/completion", items)
	case controlEffort:
		m.openEffortPicker()
	case controlMouse:
		updated, cmd := m.toggleMouse()
		*m = updated.(Model)
		return cmd
	}
	return nil
}

// openControlsMenu lists every session control with its current value. It is
// what the status bar's anchor opens, and /controls opens it from the
// keyboard.
func (m *Model) openControlsMenu() {
	providerName, model := m.runtime.Agent.Selection()
	plan := "off"
	if m.runtime.Agent.Plan() {
		plan = "on"
	}
	effort := m.runtime.EffortStatus()
	effortText := orNone(effort.Effective)
	if effort.Support.Unsupported() {
		effortText = "no effort control for this model"
	}
	setting, effective := m.runtime.Completion()
	completion := effective
	if setting != effective {
		completion += " (" + setting + ")"
	}
	mouse := "off"
	if m.mouseOn {
		mouse = "on"
	}
	items := []pickerItem{
		{id: controlModel, title: "Model", desc: providerName + "/" + model},
		{id: controlMode, title: "Task mode", desc: m.runtime.TaskMode.String()},
		{id: controlAutonomy, title: "Autonomy", desc: m.runtime.Permissions.Mode()},
		{id: controlEffort, title: "Reasoning effort", desc: effortText},
		{id: controlPlan, title: "Plan mode", desc: plan},
		{id: controlCompletion, title: "Completion", desc: completion},
		{id: controlMouse, title: "Mouse", desc: mouse + " — turn off to select text with the terminal"},
	}
	m.picker = newPicker("Session controls", items, func(m *Model, item pickerItem) tea.Cmd {
		return m.openControl(item.id)
	})
	m.layout()
}

// openChoicePicker offers a fixed set of values for one setting, with the
// current one marked and selected, and applies the choice through command.
func (m *Model) openChoicePicker(title, current, command string, items []pickerItem) {
	selected := 0
	for i := range items {
		if items[i].id == current {
			items[i].desc += "  (current)"
			selected = i
		}
	}
	m.picker = newPicker(title, items, func(m *Model, item pickerItem) tea.Cmd {
		_, cmd := m.slash(command + " " + item.id)
		return cmd
	})
	m.picker.sel = selected
	m.layout()
}

// openEffortPicker lists the levels this model accepts. A model whose levels
// are not published is offered every level, as /effort would accept them.
func (m *Model) openEffortPicker() {
	status := m.runtime.EffortStatus()
	if status.Support.Unsupported() {
		m.addSystem(status.Model + " has no reasoning-effort control.")
		return
	}
	levels := status.Support.Levels
	title := "Reasoning effort"
	if !status.Support.Known() {
		levels = provider.EffortLevels
		title += " (levels not published for this model)"
	}
	items := make([]pickerItem, 0, len(levels)+2)
	for _, level := range levels {
		desc := ""
		if level == status.Support.Default {
			desc = "the model's own default"
		}
		items = append(items, pickerItem{id: level, title: level, desc: desc})
	}
	items = append(items,
		pickerItem{id: "default", title: "default", desc: "send no effort; the model decides"},
		pickerItem{id: "reset", title: "reset", desc: "follow configuration again"},
	)
	current := status.Effective
	if current == "" {
		current = "default"
	}
	m.openChoicePicker(title, current, "/effort", items)
}

// clickPicker handles a click while a picker is open: on a row it chooses
// that row, anywhere else it dismisses the picker, as esc would.
func (m Model) clickPicker(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	p := m.picker
	rows := min(len(p.matches), (&m).pickerRows())
	start := 0
	if p.sel >= rows && rows > 0 {
		start = p.sel - rows + 1
	}
	// The picker sits directly under the transcript: border, header, rows.
	top := 2 + m.viewport.Height
	index := start + msg.Y - (top + 2)
	inside := msg.Y >= top && msg.Y < top+(&m).pickerHeight()
	if inside && (msg.Y < top+2 || index >= start+rows || index >= len(p.matches)) {
		// The header, hint or border: neither a choice nor a dismissal.
		return m, nil
	}
	if !inside {
		cmd, _ := (&m).handlePickerKey(tea.KeyMsg{Type: tea.KeyEsc})
		return m, cmd
	}
	p.sel = index
	cmd, _ := (&m).handlePickerKey(tea.KeyMsg{Type: tea.KeyEnter})
	return m, cmd
}

// controlsHint is the one-line reminder of what the mouse can do.
func controlsHint() string {
	return strings.Join([]string{"drag copies", "right-click pastes", "wheel scrolls", "✿ opens all controls"}, " · ")
}
