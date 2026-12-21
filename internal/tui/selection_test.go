package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func mouse(x, y int, button tea.MouseButton, action tea.MouseAction) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Button: button, Action: action}
}

// find is where text is drawn on the screen, in cells.
func find(t *testing.T, m Model, text string) (x, y int) {
	t.Helper()
	for y, row := range strings.Split(ansi.Strip(m.View()), "\n") {
		if at := strings.Index(row, text); at >= 0 {
			return ansi.StringWidth(row[:at]), y
		}
	}
	t.Fatalf("%q is not on screen:\n%s", text, ansi.Strip(m.View()))
	return 0, 0
}

// drag selects from one cell to another, both included, and returns what was
// put on the clipboard.
func drag(t *testing.T, m Model, x0, y0, x1, y1 int) (Model, string) {
	t.Helper()
	board := useClipboard(t, "")
	m, _ = send(t, m, mouse(x0, y0, tea.MouseButtonLeft, tea.MouseActionPress))
	m, _ = send(t, m, mouse(x1, y1, tea.MouseButtonLeft, tea.MouseActionMotion))
	m, cmd := send(t, m, mouse(x1, y1, tea.MouseButtonNone, tea.MouseActionRelease))
	if cmd == nil {
		return m, ""
	}
	m, _ = send(t, m, cmd())
	return m, board.text
}

func chatOf(t *testing.T, blocks ...block) Model {
	t.Helper()
	m := newTestModel(t)
	m.blocks = blocks
	m.refresh()
	return m
}

func TestDragSelectsAndCopies(t *testing.T) {
	m := chatOf(t, block{role: "user", content: "alpha beta gamma"})
	x, y := find(t, m, "beta")
	m, got := drag(t, m, x, y, x+3, y)
	if got != "beta" {
		t.Fatalf("copied %q, want beta", got)
	}
	if !strings.Contains(m.renderStatusBar(), "copied 4 characters") {
		t.Fatalf("status bar = %q", ansi.Strip(m.renderStatusBar()))
	}
	if !strings.Contains(m.View(), m.styles.selection.Render("beta")) {
		t.Fatal("the selection is not shown")
	}
	// Backwards selects the same thing.
	if _, got := drag(t, m, x+3, y, x, y); got != "beta" {
		t.Fatalf("a backwards drag copied %q", got)
	}
	// The next key clears it and still does its own work.
	m = typeKeys(t, m, "z")
	if m.selection.moved || m.input.Value() != "z" {
		t.Fatalf("selection=%v draft=%q", m.selection.moved, m.input.Value())
	}
}

func TestPlainClickSelectsNothing(t *testing.T) {
	m := chatOf(t, block{role: "user", content: "alpha beta gamma"})
	before := m.View()
	board := useClipboard(t, "keep me")
	x, y := find(t, m, "beta")
	m, _ = send(t, m, mouse(x, y, tea.MouseButtonLeft, tea.MouseActionPress))
	m, cmd := send(t, m, mouse(x, y, tea.MouseButtonNone, tea.MouseActionRelease))
	if cmd != nil || board.text != "keep me" || m.View() != before {
		t.Fatal("a plain click changed something")
	}
}

func TestDoubleAndTripleClick(t *testing.T) {
	m := chatOf(t, block{role: "user", content: "look at internal/tui/model.go:42. Then stop"})
	x, y := find(t, m, "tui/model")
	board := useClipboard(t, "")
	click := func() {
		m, _ = send(t, m, mouse(x, y, tea.MouseButtonLeft, tea.MouseActionPress))
		var cmd tea.Cmd
		m, cmd = send(t, m, mouse(x, y, tea.MouseButtonNone, tea.MouseActionRelease))
		if cmd != nil {
			m, _ = send(t, m, cmd())
		}
	}
	click()
	click()
	if board.text != "internal/tui/model.go:42" {
		t.Fatalf("double-click copied %q", board.text)
	}
	click()
	if board.text != "look at internal/tui/model.go:42. Then stop" {
		t.Fatalf("triple-click copied %q", board.text)
	}
}

// What is copied is the text, not the way it was drawn.
func TestCopiedTextIsWhatWasWritten(t *testing.T) {
	long := "This sentence is long enough that the window has to fold it over at least two rows before it comes to an end, which it does here."
	path := "/a/very/long/path/" + strings.Repeat("component/", 14) + "end.txt"
	code := "func main() {\n\tif ok {\n\t\treturn\n\t}\n}"
	for name, test := range map[string]struct {
		block      block
		start, end string
		want       string
	}{
		"prompt":      {block{role: "user", content: long + "\nsecond line"}, "This sentence", "second line", long + "\nsecond line"},
		"answer":      {block{role: "assistant", content: long + "\n\nNext **bold** paragraph."}, "This sentence", "paragraph.", long + "\n\nNext bold paragraph."},
		"list":        {block{role: "assistant", content: "- " + long + "\n- item 2"}, "• This", "item 2", "• " + long + "\n• item 2"},
		"tool output": {block{role: "tool-result", content: path + "\nok 1\nok 2"}, "/a/very", "ok 2", path + "\nok 1\nok 2"},
		"code":        {block{role: "assistant", content: "```go\n" + code + "\n```"}, "func main", "return", "func main() {\n    if ok {\n        return"},
		"panel":       {block{role: "panel", title: "Notes", content: long + "\nlast"}, "This sentence", "last", long + "\nlast"},
		"error":       {block{role: "error", content: long}, "This sentence", "does here.", long},
	} {
		t.Run(name, func(t *testing.T) {
			m := chatOf(t, test.block)
			x0, y0 := find(t, m, test.start)
			x1, y1 := find(t, m, test.end)
			if _, got := drag(t, m, x0, y0, x1+ansi.StringWidth(test.end)-1, y1); got != test.want {
				t.Errorf("copied\n%q\nwant\n%q", got, test.want)
			}
		})
	}
}

func TestSelectionAcrossMessagesLeavesDecorationOut(t *testing.T) {
	m := chatOf(t,
		block{role: "panel", title: "Notes", content: "inside"},
		block{role: "tool-result", content: "out"},
		block{role: "user", content: "after"})
	x0, y0 := find(t, m, "│ inside")
	x1, y1 := find(t, m, "after")
	_, got := drag(t, m, x0, y0, x1+4, y1)
	if got != "inside\n\nout\n\nYOU\nafter" && got != "inside\n\nout\n\n YOU\nafter" {
		t.Fatalf("copied %q", got)
	}
}

func TestSelectionStaysOutOfTheRail(t *testing.T) {
	m := chatOf(t, block{role: "user", content: "alpha\nbeta"})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 160, Height: 40})
	if !m.railVisible() {
		t.Skip("no rail at this width")
	}
	x0, y0 := find(t, m, "alpha")
	_, y1 := find(t, m, "beta")
	if _, got := drag(t, m, x0, y0, 158, y1); got != "alpha\nbeta" {
		t.Fatalf("copied %q", got)
	}
}

func TestDraggingPastTheEdgeScrolls(t *testing.T) {
	var lines []string
	for i := range 200 {
		lines = append(lines, "row "+string(rune('a'+i%26))+strings.Repeat("!", i%7))
	}
	m := chatOf(t, block{role: "user", content: strings.Join(lines, "\n")})
	bottom := m.viewport.YOffset
	if bottom == 0 {
		t.Fatal("the content should not fit")
	}
	board := useClipboard(t, "")
	m, _ = send(t, m, mouse(3, 20, tea.MouseButtonLeft, tea.MouseActionPress))
	m, cmd := send(t, m, mouse(0, 1, tea.MouseButtonLeft, tea.MouseActionMotion))
	if cmd == nil {
		t.Fatal("holding the mouse above the text should start scrolling")
	}
	for range 30 {
		m, cmd = send(t, m, edgeScrollMsg{})
	}
	if m.viewport.YOffset != bottom-30 || cmd == nil || m.chatFollow {
		t.Fatalf("offset = %d, want %d; follow=%v", m.viewport.YOffset, bottom-30, m.chatFollow)
	}
	// Text arriving meanwhile must not move what is being selected.
	m.addSystem("something new")
	m.refresh()
	if m.viewport.YOffset != bottom-30 {
		t.Fatal("new text scrolled the view during a drag")
	}
	m, cmd = send(t, m, mouse(0, 1, tea.MouseButtonNone, tea.MouseActionRelease))
	m, _ = send(t, m, cmd())
	if got := strings.Count(board.text, "\n") + 1; got != 49 {
		t.Fatalf("copied %d lines, want 49 (18 on screen and 30 scrolled to, and the first)", got)
	}
	if m, cmd = send(t, m, edgeScrollMsg{}); cmd != nil {
		t.Fatal("scrolling should stop with the drag")
	}
}

func TestSelectionEndsWhenItsTextMoves(t *testing.T) {
	m := chatOf(t, block{role: "user", content: "alpha"}, block{role: "assistant", content: "beta"})
	x, y := find(t, m, "alpha")
	m, _ = drag(t, m, x, y, x+4, y)
	m.blocks[1].content = "beta and more"
	m.refresh()
	if !m.selection.moved {
		t.Fatal("text arriving below should leave the selection alone")
	}
	m.blocks = append([]block{{role: "system", content: "pushed down"}}, m.blocks...)
	m.refresh()
	if m.selection.moved {
		t.Fatal("a selection must not end up over different text")
	}
}

func TestCtrlCCopiesASelection(t *testing.T) {
	m := chatOf(t, block{role: "user", content: "alpha beta"})
	x, y := find(t, m, "beta")
	m, _ = drag(t, m, x, y, x+3, y)
	board := useClipboard(t, "")
	m, cmd := send(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c over a selection should copy")
	}
	if _, copied := cmd().(copiedMsg); !copied || board.text != "beta" || m.selection.moved {
		t.Fatalf("clipboard = %q selected = %v", board.text, m.selection.moved)
	}
	// With a turn running it means stop, whatever is selected.
	m, _ = drag(t, m, x, y, x+3, y)
	stopped := false
	m.busy, m.cancel = true, func() { stopped = true }
	if send(t, m, tea.KeyMsg{Type: tea.KeyCtrlC}); !stopped {
		t.Fatal("ctrl+c did not cancel the turn")
	}
}

func TestSelectionInTheFullScreenViews(t *testing.T) {
	m := chatOf(t, block{role: "user", content: "first message"}, block{role: "tool-result", tool: "run_command", content: strings.Repeat("word ", 40) + "end"})
	m.openTranscriptView()
	x0, y0 := find(t, m, "word word")
	x1, y1 := find(t, m, "end")
	m, got := drag(t, m, x0, y0, x1+2, y1)
	if want := strings.Repeat("word ", 40) + "end"; got != want {
		t.Fatalf("copied %q", got)
	}
	if m.transcript.notice != "copied 203 characters" {
		t.Fatalf("notice = %q", m.transcript.notice)
	}
}

func TestClickPastes(t *testing.T) {
	m := chatOf(t, block{role: "user", content: "hello"})
	long := strings.Repeat("a line\r\n", 40) + "tail\x1b[31m"
	useClipboard(t, long)
	for _, button := range []tea.MouseButton{tea.MouseButtonRight, tea.MouseButtonMiddle} {
		m.input.Reset()
		_, cmd := send(t, m, mouse(10, 10, button, tea.MouseActionPress))
		if cmd == nil {
			t.Fatal("a right or middle click should paste")
		}
		pasted, _ := send(t, m, cmd())
		if got, want := pasted.input.Value(), strings.Repeat("a line\n", 40)+"tail[31m"; got != want {
			t.Fatalf("pasted %d lines, want 41: %q", strings.Count(got, "\n")+1, got)
		}
		if pasted.busy {
			t.Fatal("a paste must not send itself")
		}
	}
	// A paste never answers an approval.
	useClipboard(t, "y")
	request := approvalFor("rm -rf build")
	m, _ = send(t, m, request)
	m, _ = send(t, m, pasteFromClipboard())
	if m.pending == nil || len(request.envelope.reply) != 0 {
		t.Fatal("a paste approved a command")
	}
}

func TestCopyCommand(t *testing.T) {
	m := chatOf(t, block{role: "assistant", content: "# The answer\n\nuse `x`"}, block{role: "system", content: "· 1 file changed"})
	board := useClipboard(t, "")
	if _, cmd := m.slash("/copy"); cmd == nil {
		t.Fatal("/copy did nothing")
	} else {
		cmd()
	}
	if board.text != "# The answer\n\nuse `x`" {
		t.Fatalf("copied %q", board.text)
	}
	if _, cmd := chatPointer(chatOf(t)).slash("/copy"); cmd != nil {
		t.Fatal("/copy with no answer should say so")
	}
}

func chatPointer(m Model) *Model { return &m }
