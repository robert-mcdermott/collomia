package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func clickAt(t *testing.T, m Model, x, y int) Model {
	t.Helper()
	updated, _ := m.Update(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	return updated.(Model)
}

// statusColumn finds where text was actually drawn on the status bar.
func statusColumn(t *testing.T, m Model, text string) int {
	t.Helper()
	bar := ansi.Strip(m.renderStatusBar())
	index := strings.Index(bar, text)
	if index < 0 {
		t.Fatalf("%q is not on the status bar: %q", text, bar)
	}
	return ansi.StringWidth(bar[:index])
}

// clickRow clicks the picker row whose title is title.
func clickRow(t *testing.T, m Model, title string) Model {
	t.Helper()
	if m.picker == nil {
		t.Fatalf("no picker is open to click %q in", title)
	}
	for i, item := range m.picker.matches {
		if item.title == title {
			return clickAt(t, m, 6, 2+m.viewport.Height+2+i)
		}
	}
	t.Fatalf("picker %q has no row %q: %+v", m.picker.title, title, m.picker.matches)
	return m
}

func TestStatusBadgesOpenTheirControls(t *testing.T) {
	m := newTestModel(t)
	bottom := m.height - 1
	cases := []struct{ badge, picker string }{
		{"✿ ▾", "Session controls"},
		{"ollama/qwen3-coder", "Switch provider"},
		{"ASK", "Autonomy"},
	}
	for _, tc := range cases {
		opened := clickAt(t, m, statusColumn(t, m, tc.badge)+1, bottom)
		if opened.picker == nil || opened.picker.title != tc.picker {
			t.Errorf("clicking %q opened %+v, want %q", tc.badge, opened.picker, tc.picker)
		}
	}
	// Badges that only report, and the hints on the right, are not controls.
	for _, text := range []string{"ctx", "commands"} {
		if after := clickAt(t, m, statusColumn(t, m, text)+1, bottom); after.picker != nil {
			t.Errorf("clicking %q opened %q", text, after.picker.title)
		}
	}
	// The same column one row up is the composer, not a control.
	if after := clickAt(t, m, statusColumn(t, m, "ASK")+1, bottom-1); after.picker != nil {
		t.Error("a click above the status bar opened a control")
	}
}

// The gate for this wave: with the mouse alone, change every session control
// and see the runtime take the new value.
func TestEverySessionControlIsReachableByMouse(t *testing.T) {
	m := newTestModel(t)
	menu := func(m Model) Model {
		return clickAt(t, m, statusColumn(t, m, "✿")+1, m.height-1)
	}

	m = clickRow(t, clickRow(t, menu(m), "Autonomy"), "autopilot")
	if got := m.runtime.Permissions.Mode(); got != "autopilot" || m.picker != nil {
		t.Fatalf("autonomy=%q picker=%v", got, m.picker)
	}
	m = clickRow(t, clickRow(t, menu(m), "Task mode"), "work")
	if got := m.runtime.TaskMode.String(); got != "work" {
		t.Fatalf("task mode=%q", got)
	}
	m = clickRow(t, clickRow(t, menu(m), "Completion"), "strict")
	if setting, _ := m.runtime.Completion(); setting != "strict" {
		t.Fatalf("completion=%q", setting)
	}
	m = clickRow(t, clickRow(t, menu(m), "Plan mode"), "on")
	if !m.runtime.Agent.Plan() {
		t.Fatal("plan mode did not turn on")
	}
	m = clickRow(t, clickRow(t, menu(m), "Reasoning effort"), "high")
	if got := m.runtime.EffortStatus(); got.Effective != "high" || !got.Override {
		t.Fatalf("effort=%+v", got)
	}
	if opened := clickRow(t, menu(m), "Model"); opened.picker == nil || opened.picker.title != "Switch provider" {
		t.Fatalf("model row opened %+v", opened.picker)
	}

	// Badges that appeared because of those choices are controls too.
	for badge, picker := range map[string]string{"WORK": "Task mode", "PLAN": "Plan mode", "AUTOPILOT": "Autonomy"} {
		if opened := clickAt(t, m, statusColumn(t, m, badge)+1, m.height-1); opened.picker == nil || opened.picker.title != picker {
			t.Errorf("clicking %s opened %+v, want %q", badge, opened.picker, picker)
		}
	}

	// The last row releases the mouse, which is the one thing a click cannot
	// undo: the anchor stops advertising a menu.
	m = clickRow(t, menu(m), "Mouse")
	if m.mouseOn || strings.Contains(ansi.Strip(m.renderStatusBar()), "▾") {
		t.Fatal("mouse was not released, or the bar still offers a menu")
	}
}

func TestPickerMouseSelectsCurrentAndDismisses(t *testing.T) {
	m := newTestModel(t)
	m = clickAt(t, m, statusColumn(t, m, "ASK")+1, m.height-1)
	if m.picker == nil || m.picker.matches[m.picker.sel].id != "ask" || !strings.Contains(m.picker.matches[m.picker.sel].desc, "(current)") {
		t.Fatalf("the current value is not marked and selected: %+v", m.picker)
	}
	// The wheel moves the selection and stops at the ends.
	for range 5 {
		updated, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
		m = updated.(Model)
	}
	if m.picker.sel != len(m.picker.matches)-1 {
		t.Fatalf("wheel left selection at %d", m.picker.sel)
	}
	// The picker's own header is neither a choice nor a way out.
	if same := clickAt(t, m, 6, 2+m.viewport.Height+1); same.picker == nil {
		t.Fatal("clicking the picker header dismissed it")
	}
	// Anywhere outside dismisses, changing nothing.
	m = clickAt(t, m, 6, 3)
	if m.picker != nil || m.runtime.Permissions.Mode() != "ask" {
		t.Fatalf("picker=%v mode=%q", m.picker, m.runtime.Permissions.Mode())
	}
}

func TestControlsAreRefusedWhileATurnRuns(t *testing.T) {
	m := newTestModel(t)
	m.busy = true
	m = clickAt(t, m, statusColumn(t, m, "ASK")+1, m.height-1)
	if m.picker != nil {
		t.Fatal("a control opened during a running turn")
	}
	if last := m.blocks[len(m.blocks)-1]; last.role != "error" || !strings.Contains(last.content, "unavailable while the current turn is running") {
		t.Fatalf("no explanation was given: %+v", last)
	}
}

// A badge dropped for width must not leave a click target behind, and the
// ones that remain must be where they were drawn.
func TestClickTargetsFollowTheBarAtEveryWidth(t *testing.T) {
	for _, width := range []int{200, 100, 80, 60, 44, 40, 30} {
		m := newTestModel(t)
		updated, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		m = updated.(Model)
		bar := ansi.Strip(m.renderStatusBar())
		for text, control := range map[string]string{"✿": controlMenu, "ollama/qwen3-coder": controlModel, "ASK": controlAutonomy} {
			index := strings.Index(bar, text)
			if index < 0 {
				continue // dropped at this width
			}
			if got := m.statusControlAt(ansi.StringWidth(bar[:index])); got != control {
				t.Errorf("width %d: %q is drawn at column %d but that column is %q", width, text, ansi.StringWidth(bar[:index]), got)
			}
		}
		if !strings.Contains(bar, "ollama/qwen3-coder") {
			for x := 0; x < width; x++ {
				if m.statusControlAt(x) == controlModel {
					t.Errorf("width %d: the model badge was dropped but column %d still opens it", width, x)
				}
			}
		}
	}
}

func TestControlsCommandOpensTheSameMenu(t *testing.T) {
	m := newTestModel(t)
	(&m).slash("/controls")
	if m.picker == nil || m.picker.title != "Session controls" || len(m.picker.matches) != 7 {
		t.Fatalf("picker=%+v", m.picker)
	}
	for _, item := range m.picker.matches {
		if item.desc == "" {
			t.Errorf("%s does not show its current value", item.title)
		}
	}
}

// The click handler takes the bottom row to be the status bar and the row
// under the transcript to be the picker's top border. Both are properties of
// the drawn screen, so they are checked against it.
func TestControlGeometryMatchesTheDrawnScreen(t *testing.T) {
	for _, size := range [][2]int{{100, 40}, {80, 24}, {60, 16}, {44, 20}, {120, 18}} {
		m := newTestModel(t)
		updated, _ := m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m = updated.(Model)
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		if len(lines) != m.height || !strings.Contains(lines[m.height-1], "ASK") {
			t.Fatalf("%dx%d: %d lines drawn; last is %q", size[0], size[1], len(lines), lines[len(lines)-1])
		}
		(&m).slash("/controls")
		lines = strings.Split(ansi.Strip(m.View()), "\n")
		top := 2 + m.viewport.Height
		if len(lines) != m.height || !strings.HasPrefix(lines[top], "╭") || !strings.Contains(lines[top+1], "Session controls") {
			t.Fatalf("%dx%d: picker is not where clicks expect it:\n%s", size[0], size[1], strings.Join(lines, "\n"))
		}
		shown := (&m).pickerRows()
		if shown < len(m.picker.matches) && !strings.Contains(lines[top+2+shown], "more") {
			t.Fatalf("%dx%d: %d of %d rows shown without saying so:\n%s", size[0], size[1], shown, len(m.picker.matches), strings.Join(lines, "\n"))
		}
		for i, item := range m.picker.matches[:shown] {
			if !strings.Contains(lines[top+2+i], item.title) {
				t.Fatalf("%dx%d: row %d should be %q, drew %q", size[0], size[1], i, item.title, lines[top+2+i])
			}
		}
		// The last visible row is the one a miscounted height would move.
		chosen := clickAt(t, m, 6, top+2+shown-1)
		if want := m.picker.matches[shown-1].id; want != controlMouse && (chosen.picker == nil || chosen.picker.title == "Session controls") {
			t.Fatalf("%dx%d: clicking the last visible row (%s) did not open it", size[0], size[1], want)
		}
	}
}
