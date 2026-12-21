package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/robert-mcdermott/collomia/internal/diffmodel"
	runtimeevent "github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/setup"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

func resized(t *testing.T, m Model, width, height int) Model {
	t.Helper()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return updated.(Model)
}

func TestStatusLineSaysWhatTheTurnIsDoing(t *testing.T) {
	m := newTestModel(t)
	m.busy, m.turnStarted = true, time.Now()
	call := runtimeevent.New(runtimeevent.KindToolCallDelta)
	call.ToolCall = &runtimeevent.ToolCallDelta{Name: "write_file"}
	retry := runtimeevent.New(runtimeevent.KindWarning)
	retry.Text = "The provider is overloaded."
	retry.Provider = &runtimeevent.ProviderFailure{Retryable: true, RetryAfterMS: 14_500}
	thinking := runtimeevent.New(runtimeevent.KindReasoningDelta)
	thinking.Text = "hmm"
	for _, step := range []struct {
		event runtimeevent.Event
		want  string
	}{
		{thinking, "thinking 0s"},
		{deltaEvent("Well"), "answering 0s"},
		{call, "preparing a file 0s"},
		{toolStartEvent("run_command", "run: make"), "running a command 0s"},
		{toolResultEvent("run_command", "ok"), "waiting for the model 0s"},
		{retry, "trying again in 15s"},
		{deltaEvent("Again"), "answering 0s"},
	} {
		m.handleEvent(step.event)
		if bar := ansi.Strip(m.renderStatusBar()); !strings.Contains(bar, step.want) || !strings.Contains(bar, "esc cancel") {
			t.Errorf("want %q in %q", step.want, bar)
		}
	}
	m.phase = phase{name: "running a command", since: time.Now().Add(-95 * time.Second)}
	m.turnStarted = time.Now().Add(-10 * time.Minute)
	if bar := ansi.Strip(resized(t, m, 160, 40).renderStatusBar()); !strings.Contains(bar, "running a command 1m35s · 10m0s in all") {
		t.Errorf("bar %q", bar)
	}
}

func TestFinishedCallsAreOneRowEach(t *testing.T) {
	m := newTestModel(t)
	workspace := m.runtime.Workspace
	long := strings.TrimSuffix(strings.Repeat("a line\n", 30), "\n")
	for _, name := range []string{"one.go", "two.go"} {
		m.handleEvent(toolStartEvent("read_file", "read "+filepath.Join(workspace, "internal", name)))
		m.handleEvent(toolResultEvent("read_file", long))
	}
	m.handleEvent(toolStartEvent("run_command", "run: cd web\nnpm test"))
	m.handleEvent(toolResultEvent("run_command", long))
	m.handleEvent(deltaEvent("All good."))
	lines := strings.Split(ansi.Strip(m.chatContent()), "\n")
	at := -1
	for i, line := range lines {
		if strings.Contains(line, "one.go") {
			at = i
		}
	}
	if at < 0 || len(lines) < at+5 {
		t.Fatalf("rows:\n%s", strings.Join(lines, "\n"))
	}
	for i, want := range []string{"read_file  " + filepath.Join("internal", "one.go"), "read_file  " + filepath.Join("internal", "two.go"), "run_command  cd web ↵ npm test"} {
		if got := lines[at+i]; !strings.Contains(got, want) || !strings.HasSuffix(got, "30 lines") {
			t.Errorf("row %d is %q", i, got)
		}
	}
	if strings.TrimSpace(lines[at+3]) != "" || !strings.Contains(lines[at+4], "COLLOMIA") {
		t.Errorf("after the rows: %q %q", lines[at+3], lines[at+4])
	}
	m.expandTools = true
	if content := ansi.Strip(m.chatContent()); strings.Count(content, "a line") != 90 || !strings.Contains(content, "    npm test") {
		t.Errorf("expanded:\n%s", content)
	}
}

func TestAFailedReadIsShown(t *testing.T) {
	m := newTestModel(t)
	m.handleEvent(toolStartEvent("read_file", "read gone.go"))
	failed := toolResultEvent("read_file", "no such file")
	failed.Tool.IsError = true
	m.handleEvent(failed)
	if content := m.chatContent(); !strings.Contains(content, "no such file") {
		t.Fatalf("chat:\n%s", content)
	}
}

func TestAnEditShowsItsChange(t *testing.T) {
	m := newTestModel(t)
	path := filepath.Join(m.runtime.Workspace, "main.go")
	before, after := "package main\n\nvar a = 1\n", "package main\n\nvar a = 2\nvar b = 3\n"
	mark := m.runtime.Changes.Mark()
	if err := os.WriteFile(path, []byte(after), 0o644); err != nil {
		t.Fatal(err)
	}
	m.runtime.Changes.Record(path, "edit", &before, &after)
	m.handleEvent(toolStartEvent("edit_file", "edit "+path))
	m.handleToolEvent(toolResultEvent("edit_file", "edited"), m.runtime.Changes.ChangedSince(mark, m.runtime.Workspace))
	m.handleEvent(deltaEvent("Done."))
	content := ansi.Strip(m.chatContent())
	for _, want := range []string{"edit_file  main.go", "+2 −1", "-var a = 1", "+var a = 2", "+var b = 3"} {
		if !strings.Contains(content, want) {
			t.Errorf("no %q in\n%s", want, content)
		}
	}
	if strings.Contains(content, "+++") || strings.Contains(content, "│ edited") {
		t.Errorf("the change is drawn with more than it needs:\n%s", content)
	}
}

func TestALongChangeIsCutInTheChat(t *testing.T) {
	change := diffmodel.FileDiff{Name: "a.txt", After: strings.Repeat("x\n", 60)}
	change.Unified = diffmodel.Unified("a.txt", "", change.After)
	header, result := block{role: "tool", content: "write_file\x00write a.txt"}, block{role: "tool-result", tool: "write_file", summary: "write a.txt", content: "wrote"}
	settleResult(&header, &result, []diffmodel.FileDiff{change})
	m := chatOf(t, header, result)
	content := ansi.Strip(m.chatContent())
	if got := strings.Count(content, "+x"); got == 0 || got > chatDiffLines || !strings.Contains(content, "more · ctrl+o to expand") || !strings.Contains(content, "+60 −0") {
		t.Errorf("%d added lines shown:\n%s", got, content)
	}
	m.expandTools = true
	if got := strings.Count(ansi.Strip(m.chatContent()), "+x"); got != 60 {
		t.Errorf("%d added lines shown when expanded", got)
	}
}

func longApproval() approvalMsg {
	command := "set -e\n" + strings.Repeat("echo building part of the project with quite a long line here\n", 30) + "rm -rf ./last-step"
	return approvalMsg{envelope: approvalEnvelope{reply: make(chan permission.Decision, 1), request: permission.Request{
		Tool: "run_command", Reason: "ask mode requires approval", Editable: true, PostureGated: true,
		Action: tools.Action{Summary: "run: " + command, Command: command, Executables: []string{"echo", "rm"}},
		Capabilities: []permission.Capability{
			{Kind: permission.CapabilityExecutable, Values: []string{"echo", "rm"}, Grantable: true},
			{Kind: permission.CapabilityFilesystem, Values: []string{"/a/folder/that/is/long"}},
		},
	}}}
}

func TestAnApprovalFitsAndShowsEverything(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}, {60, 20}, {160, 50}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m := resized(t, newTestModel(t), size[0], size[1])
			updated, _ := m.Update(longApproval())
			m = updated.(Model)
			dialog := m.renderApproval()
			if height := lipgloss.Height(dialog); height > size[1] {
				t.Errorf("the dialog is %d lines high", height)
			}
			view := ansi.Strip(m.View())
			for _, want := range []string{"Y  Approve", "N  Deny", "T  Deny, say why", "set -e"} {
				if !strings.Contains(view, want) {
					t.Errorf("no %q in\n%s", want, view)
				}
			}
			if strings.Contains(view, "a always") {
				t.Error("the status line offers an answer the dialog does not")
			}
			seen := view
			for range 200 {
				m = press(t, m, tea.KeyDown)
				seen += ansi.Strip(m.View())
			}
			if !strings.Contains(seen, "rm -rf ./last-step") || m.pending == nil {
				t.Error("the end of the command cannot be read")
			}
			if again := m.renderApproval(); lipgloss.Height(again) != lipgloss.Height(dialog) {
				t.Error("the dialog changes size as it scrolls")
			}
		})
	}
}

func TestAnApprovalScrollsThroughALongDiff(t *testing.T) {
	var after strings.Builder
	for i := range 80 {
		fmt.Fprintf(&after, "line %d\n", i)
	}
	m := resized(t, newTestModel(t), 90, 28)
	updated, _ := m.Update(approvalMsg{envelope: approvalEnvelope{reply: make(chan permission.Decision, 1), request: permission.Request{
		Tool: "write_file", AllowsAlways: true, Action: tools.Action{Summary: "write new.txt", Paths: []string{"new.txt"}, Preview: diffmodel.Unified("new.txt", "", after.String())},
	}}})
	m = updated.(Model)
	if view := ansi.Strip(m.View()); !strings.Contains(view, "+line 0") || strings.Contains(view, "line 79") || !strings.Contains(view, "a always") {
		t.Fatalf("top:\n%s", view)
	}
	updated, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if m = updated.(Model); m.approvalOffset != mouseScrollLines {
		t.Fatalf("the wheel moved it by %d", m.approvalOffset)
	}
	m = press(t, m, tea.KeyEnd)
	if view := ansi.Strip(m.View()); !strings.Contains(view, "+line 79") {
		t.Fatalf("bottom:\n%s", view)
	}
}

func TestHelpIsNotCutOff(t *testing.T) {
	for _, width := range []int{50, 80, 120} {
		m := resized(t, newTestModel(t), width, 40)
		content := ansi.Strip(m.helpContent())
		for _, line := range strings.Split(content, "\n") {
			if got := ansi.StringWidth(line); got > width {
				t.Fatalf("at %d columns a line is %d wide: %q", width, got, line)
			}
		}
		joined := strings.Join(strings.Fields(content), " ")
		for _, cmd := range slashCommands {
			if !strings.Contains(joined, strings.Join(strings.Fields(cmd.desc), " ")) {
				t.Errorf("at %d columns %s is cut off", width, cmd.name)
			}
		}
	}
}

func TestALightTerminalStartsWithTheLightTheme(t *testing.T) {
	light, dark := func() bool { return false }, func() bool { return true }
	for _, tc := range []struct {
		name string
		dark func() bool
		want string
	}{{"", light, lightThemeName}, {"", dark, defaultThemeName}, {"nord", light, "nord"}} {
		if got := startingTheme(tc.name, tc.dark).Name; got != tc.want {
			t.Errorf("%q: got %s, want %s", tc.name, got, tc.want)
		}
	}
	t.Setenv("NO_COLOR", "1")
	if got := startingTheme("", light).Name; got != "plain" {
		t.Errorf("NO_COLOR: %s", got)
	}
}

func TestCodeColoursSuitTheTerminal(t *testing.T) {
	before := lipgloss.ColorProfile()
	defer lipgloss.SetColorProfile(before)
	for profile, want := range map[termenv.Profile]string{termenv.TrueColor: "\x1b[38;2;", termenv.ANSI256: "\x1b[38;5;"} {
		lipgloss.SetColorProfile(profile)
		m := chatOf(t, block{role: "assistant", content: "```go\nfunc main() {}\n```"})
		if content := m.chatContent(); !strings.Contains(content, want) || profile == termenv.ANSI256 && strings.Contains(content, "\x1b[38;2;") {
			t.Errorf("%v: %q", profile, content[max(0, len(content)-300):])
		}
	}
}

func TestEarlierPromptsComeBeforeThisSessions(t *testing.T) {
	m := newTestModel(t)
	m.recordPrompt("from now")
	m.recallEarlier([]string{"older", "old"})
	for _, want := range []string{"from now", "old", "older", "older"} {
		m = press(t, m, tea.KeyUp)
		if got := m.input.Value(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	m.resetPromptHistory([]provider.Message{{Role: "user", Content: "another session"}})
	if got := strings.Join(m.promptHistory, ","); got != "older,old,another session" {
		t.Fatalf("history %q", got)
	}
}

func TestNewOutputIsAnnouncedToSomeoneReadingFurtherUp(t *testing.T) {
	m := newTestModel(t)
	m.handleEvent(deltaEvent(strings.Repeat("A paragraph.\n\n", 60)))
	m.refresh()
	m = press(t, press(t, m, tea.KeyEnd), tea.KeyHome)
	if view := ansi.Strip(m.View()); strings.Contains(view, "new output") {
		t.Fatal("announced with nothing new")
	}
	event := deltaEvent("more")
	m.runEvents = make(chan runMsg, 1)
	updated, _ := m.Update(runMsg{event: &event})
	m = updated.(Model)
	if view := ansi.Strip(m.View()); !strings.Contains(view, "↓ new output · end") {
		t.Fatalf("not announced:\n%s", view)
	}
	m = press(t, m, tea.KeyEnd)
	if view := ansi.Strip(m.View()); strings.Contains(view, "new output") || !strings.Contains(view, "more") {
		t.Fatal("still announced at the end")
	}
}

func TestHomeAndEndBelongToADraft(t *testing.T) {
	m := typeKeys(t, newTestModel(t), "bcd")
	m = typeKeys(t, press(t, m, tea.KeyHome), "a")
	m = typeKeys(t, press(t, m, tea.KeyEnd), "e")
	if got := m.input.Value(); got != "abcde" {
		t.Fatalf("draft %q", got)
	}
}

func TestAPasteOfSeveralLinesIsAllShown(t *testing.T) {
	m := newTestModel(t)
	for _, text := range []string{"first line\nsecond\nthird\nfourth", strings.Repeat("many words ", 30) + "end"} {
		m.setComposerValue("")
		updated, _ := m.Update(pasteMsg{text: text})
		m = updated.(Model)
		view := ansi.Strip(m.renderComposer())
		if first := strings.Fields(text)[0]; !strings.Contains(strings.Split(view, "\n")[1], "❯ "+first) || !strings.Contains(view, text[len(text)-3:]) {
			t.Errorf("the box shows\n%s", view)
		}
		m = typeKeys(t, m, "!")
		if m.input.Value() != text+"!" {
			t.Errorf("the cursor moved: %q", m.input.Value())
		}
	}
}

func TestAnAddedLineIsTintedThroughout(t *testing.T) {
	inTrueColor(t)
	m := newTestModel(t)
	line := m.renderDiffPreview([]string{"@@ -0,0 +1 @@", "+func main() { return 1 }"}, "main.go", 60)[1]
	background := ""
	for _, piece := range regexp.MustCompile("\x1b\\[[0-9;]*m|[^\x1b]+").FindAllString(line, -1) {
		switch {
		case piece == "\x1b[0m":
			background = ""
		case strings.Contains(piece, "48;2;"):
			background = piece
		case !strings.HasPrefix(piece, "\x1b") && background == "":
			t.Errorf("%q has no background", piece)
		}
	}
}

func TestAnArgumentTypedInFullIsTheOneChosen(t *testing.T) {
	m := newTestModel(t)
	for _, line := range []string{"/theme save", "/theme nord", "/model save"} {
		m = typeKeys(t, m, line)
		if !m.paletteOn || m.palette[m.paletteSel].name != line {
			t.Errorf("%s: the palette would choose %q", line, m.palette[m.paletteSel].name)
		}
		m.setComposerValue("")
	}
}

func TestSavingAThemeKeepsTheRestOfTheConfiguration(t *testing.T) {
	m := newTestModel(t)
	path, err := setup.GlobalPath()
	if err != nil {
		t.Fatal(err)
	}
	(&m).slash("/theme nord")
	done := (&m).saveTheme()().(tea.BatchMsg)[0]().(localJobMsg)
	(&m).finishJob(done)
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), `"theme": "nord"`) || !strings.Contains(string(data), "qwen3-coder") {
		t.Fatalf("err=%v configuration:\n%s", err, data)
	}
	if last := m.blocks[len(m.blocks)-1].content; !strings.Contains(last, "nord") || m.busy {
		t.Fatalf("busy=%v notice=%q", m.busy, last)
	}
}
