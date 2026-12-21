package tui

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/robert-mcdermott/collomia/internal/app"
	runtimeevent "github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

func newTestModelAt(t *testing.T, url string) Model {
	t.Helper()
	configureTestProvider(t)
	path := filepath.Join(os.Getenv("HOME"), ".collomia", "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), "http://127.0.0.1:11434", url, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime, err := app.New(context.Background(), app.Options{Workspace: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.Close)
	m := New(runtime, NewApprovalBroker(), "")
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	return updated.(Model)
}

func send(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	updated, cmd := m.Update(msg)
	return updated.(Model), cmd
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, quit := cmd().(tea.QuitMsg)
	return quit
}

func approvalFor(command string) approvalMsg {
	return approvalMsg{envelope: approvalEnvelope{
		request: permission.Request{Tool: "run_command", Action: tools.Action{Summary: command, Command: command, Risk: tools.RiskExecute}},
		reply:   make(chan permission.Decision, 1),
	}}
}

func lastBlock(m Model) block { return m.blocks[len(m.blocks)-1] }

// A cancelled turn used to be able to lose its own outcome and be reported as
// complete.
func TestCancelledTurnIsReportedAsCancelled(t *testing.T) {
	started := make(chan struct{}, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/chat/completions") {
			_, _ = io.Copy(io.Discard, r.Body)
			started <- struct{}{}
			<-r.Context().Done()
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	m := newTestModelAt(t, server.URL)
	m.setComposerValue("do something slow")
	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.busy {
		t.Fatal("the turn did not start")
	}
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("the provider was never called")
	}
	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if !m.cancelling || !strings.Contains(m.renderStatusBar(), "cancelling") {
		t.Fatalf("esc should say the turn is being cancelled, status bar: %q", m.renderStatusBar())
	}
	deadline := time.After(10 * time.Second)
	for m.busy {
		select {
		case <-deadline:
			t.Fatal("the cancelled turn never ended")
		default:
		}
		m, _ = send(t, m, waitRun(m.runEvents)())
	}
	found := false
	for _, b := range m.blocks {
		if strings.Contains(b.content, "turn complete") {
			t.Fatalf("a cancelled turn was reported as complete: %q", b.content)
		}
		found = found || strings.HasPrefix(b.content, "Cancelled")
	}
	if !found || m.cancelling {
		t.Fatalf("cancelled=%v cancelling=%v blocks=%+v", found, m.cancelling, m.blocks)
	}
}

func TestInterruptKey(t *testing.T) {
	t.Run("empty and idle quits", func(t *testing.T) {
		m := newTestModel(t)
		if _, cmd := send(t, m, tea.KeyMsg{Type: tea.KeyCtrlC}); !quits(cmd) {
			t.Fatal("ctrl+c should quit an idle session with nothing typed")
		}
	})
	t.Run("a draft needs a second press", func(t *testing.T) {
		m := newTestModel(t)
		m.setComposerValue("half a thought")
		m, cmd := send(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
		if cmd == nil || !m.quitArmed || !strings.Contains(m.renderStatusBar(), "ctrl+c again quits") {
			t.Fatalf("the first press should warn, status bar: %q", m.renderStatusBar())
		}
		typed := typeKeys(t, m, "x")
		if typed.quitArmed {
			t.Fatal("typing should disarm the quit")
		}
		if _, cmd := send(t, m, tea.KeyMsg{Type: tea.KeyCtrlC}); !quits(cmd) {
			t.Fatal("the second press should quit")
		}
	})
	t.Run("over an approval it refuses and cancels, then quits", func(t *testing.T) {
		m := newTestModel(t)
		ctx, cancel := context.WithCancel(context.Background())
		m.busy, m.cancel = true, cancel
		request := approvalFor("rm -rf build")
		m, _ = send(t, m, request)
		m, cmd := send(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
		if m.pending != nil || ctx.Err() == nil || cmd == nil {
			t.Fatalf("pending=%v ctx=%v", m.pending, ctx.Err())
		}
		if decision := <-request.envelope.reply; decision.Allow {
			t.Fatal("interrupting must not approve")
		}
		if _, cmd := send(t, m, tea.KeyMsg{Type: tea.KeyCtrlC}); !quits(cmd) {
			t.Fatal("a second press should quit while the cancel is stuck")
		}
	})
}

func TestDialogsCloseWithTheTurnThatOpenedThem(t *testing.T) {
	m := newTestModel(t)
	m.busy, m.cancel = true, func() {}
	request := approvalFor("make")
	m, _ = send(t, m, request)
	m, _ = send(t, m, runMsg{done: true, err: context.Canceled})
	if m.pending != nil {
		t.Fatal("an approval outlived its turn")
	}
	if decision := <-request.envelope.reply; decision.Allow {
		t.Fatal("ending the turn must not approve")
	}
}

// Someone writing the next prompt when a dialog opens has not answered it.
func TestTypingDoesNotAnswerAnApprovalThatJustOpened(t *testing.T) {
	m := newTestModel(t)
	m.busy, m.cancel = true, func() {}
	m = typeKeys(t, m, "wh")
	request := approvalFor("rm -rf build")
	m, _ = send(t, m, request)
	m = typeKeys(t, m, "y a")
	m = press(t, m, tea.KeyEnter)
	if m.pending == nil || len(request.envelope.reply) != 0 {
		t.Fatal("keys typed into a prompt answered the approval")
	}
	if got := m.input.Value(); got != "why a" {
		t.Fatalf("draft = %q, want the typing kept", got)
	}
	// After a pause the same key is an answer.
	m.approvalArmed = time.Now().Add(-time.Millisecond)
	m = typeKeys(t, m, "y")
	if decision := <-request.envelope.reply; !decision.Allow || m.pending != nil {
		t.Fatal("the approval should be answerable after a pause")
	}
	// Someone who was not typing is not slowed down.
	m.lastTyped = time.Now().Add(-time.Minute)
	request = approvalFor("make")
	m, _ = send(t, m, request)
	m = typeKeys(t, m, "y")
	if m.pending != nil {
		t.Fatal("an approval nobody was typing over should answer at once")
	}
	// Escape always refuses, mid-sentence or not.
	m.lastTyped = time.Now()
	request = approvalFor("make")
	m, _ = send(t, m, request)
	m = press(t, m, tea.KeyEsc)
	if decision := <-request.envelope.reply; decision.Allow || m.pending != nil {
		t.Fatal("escape should refuse at once")
	}
}

func TestJobsLeaveTheInterfaceRunning(t *testing.T) {
	m := newTestModel(t)
	release := make(chan struct{})
	cmd := m.startJob("Compacting", func(ctx context.Context) func(*Model) {
		select {
		case <-release:
			return func(m *Model) { m.addSystem("done with it") }
		case <-ctx.Done():
			return showError(ctx.Err())
		}
	})
	if !m.busy || !strings.Contains(m.renderStatusBar(), "compacting") {
		t.Fatalf("status bar = %q", m.renderStatusBar())
	}
	results := make(chan tea.Msg, 8)
	run := func(cmd tea.Cmd) {
		for _, each := range cmd().(tea.BatchMsg) {
			if each != nil {
				go func() { results <- each() }()
			}
		}
	}
	await := func() localJobMsg {
		for {
			select {
			case msg := <-results:
				if done, ok := msg.(localJobMsg); ok {
					return done
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the job never finished")
			}
		}
	}
	run(cmd)
	close(release)
	m, _ = send(t, m, await())
	if m.busy || lastBlock(m).content != "done with it" {
		t.Fatalf("busy=%v last=%+v", m.busy, lastBlock(m))
	}
	run(m.startJob("Compacting", func(ctx context.Context) func(*Model) {
		<-ctx.Done()
		return showError(errors.New("context canceled"))
	}))
	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	m, _ = send(t, m, await())
	if m.busy || !strings.Contains(lastBlock(m).content, "was cancelled") {
		t.Fatalf("busy=%v last=%+v", m.busy, lastBlock(m))
	}
}

// Commands that wait for a network, a model or an approval run as jobs. Run
// inside Update they held the screen, and an approval could never be shown.
func TestSlowCommandsRunInTheBackground(t *testing.T) {
	for _, line := range []string{"/compact", "/orchestrate verify", "/orchestrate integrate 1", "/mcp ping x", "/mcp reconnect x", "/mcp refresh x", "/mcp enable x", "/mcp prompts x", "/mcp resources x", "/mcp add x y"} {
		m := newTestModel(t)
		quit, cmd := m.slash(line)
		if quit || cmd == nil || !m.busy || m.cancel == nil {
			t.Errorf("%s: quit=%v cmd=%v busy=%v", line, quit, cmd != nil, m.busy)
		}
		if m.cancel != nil {
			m.cancel()
		}
		// The job was never run, so nothing will release this.
		m.runLifetime.Done()
	}
}

func TestSmallCommandRepairs(t *testing.T) {
	t.Run("verify does not quit", func(t *testing.T) {
		m := newTestModel(t)
		if quit, _ := m.slash("/agents verify nobody"); quit {
			t.Fatal("/agents verify quit Collomia")
		}
	})
	t.Run("an exact name comes first", func(t *testing.T) {
		for _, command := range slashCommands {
			if got := matchCommands(command.name)[0].name; got != command.name {
				t.Errorf("typing %s and Enter runs %s", command.name, got)
			}
		}
	})
	t.Run("r is a letter once something is typed", func(t *testing.T) {
		m := newTestModel(t)
		m.switchTab(tabSession)
		m = typeKeys(t, m, "for r")
		if got := m.input.Value(); got != "for r" {
			t.Fatalf("draft = %q", got)
		}
	})
	t.Run("security", func(t *testing.T) {
		m := newTestModel(t)
		m.slash("/security")
		if b := lastBlock(m); b.role != "panel" || b.title != "Security" || !strings.Contains(b.content, "Autonomy") && !strings.Contains(b.content, "autonomy") {
			t.Fatalf("block = %+v", b)
		}
	})
	t.Run("a path is not a command", func(t *testing.T) {
		m := newTestModel(t)
		for value, want := range map[string]bool{
			"/help": true, "/HELP": true, "/no-such-command now": true, "/var/log/app.log is growing": false,
			os.TempDir() + " is full": false, "why /help": false, "//": false,
		} {
			if got := isCommandLine(value); got != want {
				t.Errorf("isCommandLine(%q) = %v, want %v", value, got, want)
			}
		}
		m.slash("/no-such-command and a long explanation")
		if got := m.input.Value(); got != "/no-such-command and a long explanation" {
			t.Fatalf("the text was lost: %q", got)
		}
	})
	t.Run("sending follows the answer", func(t *testing.T) {
		m := newTestModel(t)
		for range 80 {
			m.addSystem("line")
		}
		m.refresh()
		m = press(t, m, tea.KeyPgUp)
		if m.chatFollow {
			t.Fatal("paging up should stop following")
		}
		m.startTurn("next question")
		m.refresh()
		if !m.chatFollow || !m.viewport.AtBottom() {
			t.Fatal("sending a prompt should show it")
		}
		m.cancel()
	})
}

func TestToolOutputIsSafeAndKeepsItsEnd(t *testing.T) {
	m := newTestModel(t)
	m.busy = true
	m.handleEvent(toolStartEvent("run_command", "go test\x1b]0;owned\x07"))
	stream := runtimeevent.New(runtimeevent.KindToolOutput)
	for _, piece := range []string{"\x1b[3", "1mred\x1b[0m\n", "10%\r", "55%\r100%\n"} {
		stream.Tool = &runtimeevent.Tool{Name: "run_command", Output: piece}
		m.handleEvent(stream)
	}
	if got := lastBlock(m).content; got != "red\n100%\n" {
		t.Fatalf("live output = %q", got)
	}
	result := toolResultEvent("run_command", strings.Repeat("ok line\n", 20000)+"\x1b[31mFAIL: the reason\x1b[0m\x1b]52;c;cHduZWQ=\x07")
	result.Tool.IsError = true
	m.handleEvent(result)
	m.handleEvent(deltaEvent("I see\x1b]0;owned\x07 the problem."))
	content := m.chatContent()
	if !strings.Contains(content, "FAIL: the reason") {
		t.Fatal("the end of a failed command should stay visible after the agent moves on")
	}
	if strings.Contains(content, "\x1b]") || strings.Contains(content, "\x07") {
		t.Fatal("a terminal control sequence from a tool or the model reached the screen")
	}
	if size := len(m.blocks[1].content); size > toolOutputKept+200 {
		t.Fatalf("the transcript holds %d bytes of one result", size)
	}
}

func TestKeepEnds(t *testing.T) {
	var b strings.Builder
	for i := range 1000 {
		b.WriteString(strings.Repeat("x", 9) + string(rune('0'+i%10)) + "\n")
	}
	text := "first\n" + b.String() + "last"
	short := keepEnds(text, 400)
	if len(short) > 460 || !strings.HasPrefix(short, "first\n") || !strings.HasSuffix(short, "\nlast") || !strings.Contains(short, "lines not shown") {
		t.Fatalf("keepEnds = %q", short)
	}
	if keepEnds("short", 400) != "short" {
		t.Fatal("short text should be untouched")
	}
}

// The person approving a command must see the command that will run.
func TestApprovalShowsHiddenCharacters(t *testing.T) {
	m := newTestModel(t)
	m, _ = send(t, m, approvalFor("echo safe\x1b[2K\rrm -rf ~ \u202etxt.exe"))
	view := m.renderApproval()
	for _, want := range []string{"<U+001B>", "<U+000D>", "<U+202E>"} {
		if !strings.Contains(view, want) {
			t.Errorf("the dialog hides %s:\n%s", want, view)
		}
	}
	if got := m.pending.request.Action.Command; !strings.Contains(got, "\x1b") {
		t.Errorf("the command itself must not be rewritten: %q", got)
	}
}
