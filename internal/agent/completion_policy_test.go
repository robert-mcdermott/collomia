package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/robert-mcdermott/collomia/internal/completionpolicy"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/goalgraph"
	"github.com/robert-mcdermott/collomia/internal/hooks"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/plan"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/taskmode"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// leanFixture builds a primary agent the way the application does: a plan
// board, a durable completion store and a real command runner, with the
// completion policy under test.
func leanFixture(t *testing.T, mode taskmode.Mode, policy completionpolicy.Policy, extra ...tools.Tool) (*Agent, *plan.Board, *memoryCompletionStore, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX command fixture")
	}
	dir := t.TempDir()
	guard, err := tools.NewPathGuard(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	command, err := tools.NewRunCommandTool(dir, nil, 4096)
	if err != nil {
		t.Fatal(err)
	}
	command.Guard = guard
	board := plan.NewBoard()
	registry := tools.NewRegistry(command, tools.WriteFileTool{Guard: guard}, tools.EditFileTool{Guard: guard}, tools.ReadFileTool{Guard: guard}, plan.Tool(board))
	for _, tool := range extra {
		registry.Add(tool)
	}
	store := &memoryCompletionStore{}
	a := New(Options{Workspace: dir, Registry: registry, Permissions: permission.New(appconfig.Permissions{Mode: "autopilot"}, nil), TaskMode: mode, CompletionPlan: board, CompletionStore: store, Completion: policy})
	return a, board, store, dir
}

func call(id, name, args string) provider.ToolCall {
	return provider.ToolCall{ID: id, Name: name, Arguments: json.RawMessage(args)}
}

// scripted returns each response in turn and then the final answer forever.
func scripted(final string, steps ...provider.Response) *fakeClient {
	return &fakeClient{chat: func(n int, _ provider.Request) (provider.Response, error) {
		if n <= len(steps) {
			return steps[n-1], nil
		}
		return provider.Response{Content: final}, nil
	}}
}

type turnRecord struct {
	kinds     []event.Kind
	warnings  []string
	summary   string
	streamed  strings.Builder
	userNotes []string
}

func (r *turnRecord) handle(e event.Event) {
	r.kinds = append(r.kinds, e.Kind)
	switch e.Kind {
	case event.KindWarning:
		r.warnings = append(r.warnings, e.Text)
	case event.KindTextDelta:
		r.streamed.WriteString(e.Text)
	case event.KindTurnEnd:
		r.summary = e.Text
	}
}

func TestCompletionPolicyResolution(t *testing.T) {
	cases := []struct {
		name    string
		setting completionpolicy.Policy
		mode    taskmode.Mode
		want    completionpolicy.Policy
	}{
		{"embedder default stays strict", "", taskmode.Developer, completionpolicy.Strict},
		{"auto developer nudges", completionpolicy.Auto, taskmode.Developer, completionpolicy.Nudge},
		{"auto work trusts", completionpolicy.Auto, taskmode.Work, completionpolicy.Trust},
		{"explicit strict in work", completionpolicy.Strict, taskmode.Work, completionpolicy.Strict},
		{"explicit trust in developer", completionpolicy.Trust, taskmode.Developer, completionpolicy.Trust},
	}
	for _, tc := range cases {
		a := New(Options{TaskMode: tc.mode, Completion: tc.setting})
		if got := a.CompletionPolicy(); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	// Auto follows a profile switch without another setting.
	a := New(Options{TaskMode: taskmode.Developer, Completion: completionpolicy.Auto})
	a.SetTaskMode(taskmode.Work)
	if got := a.CompletionPolicy(); got != completionpolicy.Trust {
		t.Errorf("auto after switching to Work: got %q", got)
	}
	// The graph owns acceptance, whatever the setting says.
	a = New(Options{TaskMode: taskmode.Developer, Completion: completionpolicy.Trust, GraphWorker: true})
	if got := a.CompletionPolicy(); got != completionpolicy.Strict {
		t.Errorf("graph worker: got %q, want strict", got)
	}
	a = New(Options{TaskMode: taskmode.Developer, Completion: completionpolicy.Trust, GoalGraph: &goalgraph.Graph{}})
	if got := a.CompletionPolicy(); got != completionpolicy.Strict {
		t.Errorf("attached graph: got %q, want strict", got)
	}
}

// The case the strict controller sends back twice and then blocks: a file
// written, a tool call that failed along the way, and a plan step left open.
// Under trust the model's answer ends the turn in one more request, and the
// runtime says what it saw instead of refusing.
func TestTrustEndsTheTurnWhenTheModelStops(t *testing.T) {
	for _, mode := range []taskmode.Mode{taskmode.Developer, taskmode.Work} {
		t.Run(string(mode), func(t *testing.T) {
			a, board, store, dir := leanFixture(t, mode, completionpolicy.Trust)
			client := scripted("Wrote the report.",
				provider.Response{ToolCalls: []provider.ToolCall{call("plan", "update_plan", `{"goal":"report","steps":[{"id":1,"title":"write","status":"in_progress"},{"id":2,"title":"polish","status":"pending"}]}`)}},
				provider.Response{ToolCalls: []provider.ToolCall{call("miss", "read_file", `{"path":"absent.txt"}`)}},
				provider.Response{ToolCalls: []provider.ToolCall{call("fail", "run_command", `{"command":"exit 3"}`)}},
				provider.Response{ToolCalls: []provider.ToolCall{call("write", "write_file", `{"path":"report.txt","content":"done\n"}`)}},
			)
			a.client = client
			var record turnRecord
			final, err := a.Run(t.Context(), "write a report", record.handle)
			if err != nil {
				t.Fatalf("turn ended with %v", err)
			}
			if final != "Wrote the report." || client.calls != 5 {
				t.Fatalf("final=%q calls=%d; want one request after the last tool", final, client.calls)
			}
			if len(record.warnings) != 0 {
				t.Fatalf("trust injected notices: %q", record.warnings)
			}
			if !strings.Contains(record.streamed.String(), "Wrote the report.") {
				t.Fatalf("answer was not streamed: %q", record.streamed.String())
			}
			if !strings.Contains(record.summary, "1 file changed") || !strings.Contains(record.summary, "last command failed: `exit 3`") || !strings.Contains(record.summary, "1 plan step open") && !strings.Contains(record.summary, "2 plan steps open") {
				t.Fatalf("summary=%q", record.summary)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "report.txt")); statErr != nil {
				t.Fatal(statErr)
			}
			if len(store.raw) != 0 {
				t.Fatalf("trust persisted completion obligations: %s", store.raw)
			}
			if current := board.Current(); current == nil || len(current.Steps) != 2 {
				t.Fatalf("plan was not kept as a task list: %+v", current)
			}
			for _, message := range a.messages {
				if message.Role == "user" && strings.Contains(message.Content, "completion controller") {
					t.Fatalf("controller notice reached the model: %q", message.Content)
				}
			}
		})
	}
}

// A command that outlives its timeout is killed, so nothing can say what it
// did. Strict turns that into a lock only the user can release. Lean returns
// the uncertainty as an ordinary result and lets the model carry on.
func TestLeanTimeoutDoesNotLockTheSession(t *testing.T) {
	a, _, store, dir := leanFixture(t, taskmode.Work, completionpolicy.Trust)
	client := scripted("Recovered.",
		provider.Response{ToolCalls: []provider.ToolCall{call("slow", "run_command", `{"command":"sleep 5","timeout_seconds":1}`)}},
		provider.Response{ToolCalls: []provider.ToolCall{call("next", "write_file", `{"path":"after.txt","content":"ok"}`)}},
	)
	a.client = client
	var record turnRecord
	final, err := a.Run(t.Context(), "run it", record.handle)
	if err != nil || final != "Recovered." {
		t.Fatalf("final=%q err=%v", final, err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "after.txt")); statErr != nil {
		t.Fatalf("the write after the timeout did not run: %v", statErr)
	}
	var timeoutResult string
	for _, message := range a.messages {
		if message.Role == "tool" && message.ToolCallID == "slow" {
			timeoutResult = message.Content
		}
	}
	if !strings.Contains(timeoutResult, "The outcome is unknown: check the current state before repeating this.") {
		t.Fatalf("timeout result did not say the outcome is unknown: %q", timeoutResult)
	}
	if strings.Contains(timeoutResult, "/recovery") {
		t.Fatalf("timeout result still sends the user to /recovery: %q", timeoutResult)
	}
	if !strings.Contains(record.summary, "1 command with unknown outcome") {
		t.Fatalf("summary=%q", record.summary)
	}
	if uncertain, _ := CompletionUncertain(store); uncertain {
		t.Fatal("a lean turn left an uncertain-outcome lock behind")
	}
}

// The same sequence under strict is the lock this wave removes from the
// default path. It stays available, unchanged, for anyone who selects it.
func TestStrictStillLocksOnAnUncertainOutcome(t *testing.T) {
	a, _, store, _ := leanFixture(t, taskmode.Work, completionpolicy.Strict)
	a.client = scripted("unreachable",
		provider.Response{ToolCalls: []provider.ToolCall{call("slow", "run_command", `{"command":"sleep 5","timeout_seconds":1}`)}},
		provider.Response{ToolCalls: []provider.ToolCall{call("next", "write_file", `{"path":"after.txt","content":"ok"}`)}},
	)
	_, err := a.Run(t.Context(), "run it", func(event.Event) {})
	if err == nil || !strings.Contains(err.Error(), "/recovery acknowledge") {
		t.Fatalf("strict no longer stops on an uncertain outcome: %v", err)
	}
	if uncertain, _ := CompletionUncertain(store); !uncertain {
		t.Fatal("strict did not persist the uncertain outcome")
	}
}

func TestNudgeRemindsOnceThenAccepts(t *testing.T) {
	a, _, _, dir := leanFixture(t, taskmode.Developer, completionpolicy.Nudge)
	// go.mod is what makes a build or test command discoverable.
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.test\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var sawReminder bool
	client := &fakeClient{chat: func(n int, req provider.Request) (provider.Response, error) {
		switch n {
		case 1:
			return provider.Response{ToolCalls: []provider.ToolCall{call("write", "write_file", `{"path":"main.go","content":"package main\n\nfunc main() {}\n"}`)}}, nil
		case 2:
			return provider.Response{Content: "Added main.go."}, nil
		default:
			last := req.Messages[len(req.Messages)-1]
			sawReminder = sawReminder || strings.HasPrefix(last.Content, nudgePrefix)
			return provider.Response{Content: "Added main.go. I did not run the build."}, nil
		}
	}}
	a.client = client
	var record turnRecord
	final, err := a.Run(t.Context(), "add main.go", record.handle)
	if err != nil {
		t.Fatal(err)
	}
	if client.calls != 3 || !sawReminder {
		t.Fatalf("calls=%d reminder=%v; want exactly one reminder round", client.calls, sawReminder)
	}
	if final != "Added main.go. I did not run the build." {
		t.Fatalf("final=%q", final)
	}
	if len(record.warnings) != 1 || event.CompletionNoticeSummary(record.warnings[0]) == "" {
		t.Fatalf("reminder should surface as one quiet notice: %q", record.warnings)
	}
	if !strings.Contains(record.summary, "nothing run since the last change") {
		t.Fatalf("summary=%q", record.summary)
	}
}

func TestNudgeStaysQuietWhenAReminderWouldOnlyCostARoundTrip(t *testing.T) {
	cases := []struct {
		name  string
		goMod bool
		steps []provider.Response
	}{
		{"documentation only", true, []provider.Response{
			{ToolCalls: []provider.ToolCall{call("w", "write_file", `{"path":"README.md","content":"# hi\n"}`)}},
		}},
		{"no build or test to run", false, []provider.Response{
			{ToolCalls: []provider.ToolCall{call("w", "write_file", `{"path":"notes.py","content":"print(1)\n"}`)}},
		}},
		{"something ran after the change", true, []provider.Response{
			{ToolCalls: []provider.ToolCall{call("w", "write_file", `{"path":"main.go","content":"package main\n"}`)}},
			{ToolCalls: []provider.ToolCall{call("c", "run_command", `{"command":"true"}`)}},
		}},
		{"nothing changed", true, []provider.Response{
			{ToolCalls: []provider.ToolCall{call("c", "run_command", `{"command":"true"}`)}},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, _, _, dir := leanFixture(t, taskmode.Developer, completionpolicy.Nudge)
			if tc.goMod {
				if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.test\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			client := scripted("Done.", tc.steps...)
			a.client = client
			var record turnRecord
			if _, err := a.Run(t.Context(), "go", record.handle); err != nil {
				t.Fatal(err)
			}
			if client.calls != len(tc.steps)+1 || len(record.warnings) != 0 {
				t.Fatalf("calls=%d warnings=%q; want no reminder", client.calls, record.warnings)
			}
		})
	}
}

func TestLeanToolSurfaceDropsTheEvidenceProtocol(t *testing.T) {
	a, _, _, _ := leanFixture(t, taskmode.Developer, completionpolicy.Trust)
	strict, _, _, _ := leanFixture(t, taskmode.Developer, completionpolicy.Strict)
	size := func(defs []provider.ToolDefinition) (total int, byName map[string]provider.ToolDefinition) {
		byName = map[string]provider.ToolDefinition{}
		for _, def := range defs {
			total += len(def.Description) + len(def.InputSchema)
			byName[def.Name] = def
		}
		return
	}
	leanTotal, lean := size(a.toolDefinitions(false))
	strictTotal, full := size(strict.toolDefinitions(false))
	for _, name := range []string{"run_command", "update_plan"} {
		text := lean[name].Description + string(lean[name].InputSchema)
		for _, term := range []string{"verification", "resolved_failures", "artifacts", "validation_note", "receipt"} {
			if strings.Contains(text, term) {
				t.Errorf("lean %s still mentions %q", name, term)
			}
		}
		if !strings.Contains(full[name].Description+string(full[name].InputSchema), "verification") {
			t.Errorf("strict %s lost its verification contract", name)
		}
	}
	if leanTotal*2 > strictTotal {
		t.Errorf("lean tool text is %d bytes against %d strict; expected under half", leanTotal, strictTotal)
	}
	if prompt := a.systemPrompt(false); strings.Contains(prompt, "resolved_failures") || len(prompt) > 4096 {
		t.Errorf("lean system prompt is %d bytes or mentions the strict protocol", len(prompt))
	}
	if prompt := strict.systemPrompt(false); !strings.Contains(prompt, "resolved_failures") {
		t.Error("strict system prompt lost the recovery protocol")
	}
}

// A model that learned the verification field earlier in a session may keep
// sending it. Lean must run the command rather than refuse it for its shape.
func TestLeanIgnoresAVerificationScope(t *testing.T) {
	a, _, _, _ := leanFixture(t, taskmode.Work, completionpolicy.Trust)
	client := scripted("Checked.",
		provider.Response{ToolCalls: []provider.ToolCall{call("piped", "run_command", `{"command":"printf ok | cat","verification":{"paths":["missing.txt"],"purpose":"check"}}`)}},
	)
	a.client = client
	if _, err := a.Run(t.Context(), "check", func(event.Event) {}); err != nil {
		t.Fatal(err)
	}
	for _, message := range a.messages {
		if message.Role == "tool" && message.ToolCallID == "piped" {
			if strings.Contains(message.Content, "Tool error") || !strings.Contains(message.Content, "ok") {
				t.Fatalf("lean refused or mangled a scoped command: %q", message.Content)
			}
			return
		}
	}
	t.Fatal("command result missing")
}

func TestLeanDiscardsObligationsAStrictTurnLeftBehind(t *testing.T) {
	a, _, store, _ := leanFixture(t, taskmode.Work, completionpolicy.Trust)
	// Saved under Developer, with an uncertain action pending: strict would
	// refuse to start a Work turn at all.
	store.raw = json.RawMessage(`{"schema_version":1,"task_mode":"developer","dirty":true,"paths":["a.go"],"Pending":{"Tool":"run_command","Summary":"npm install","Unknown":true}}`)
	a.client = scripted("Hello.")
	if _, err := a.Run(t.Context(), "hi", func(event.Event) {}); err != nil {
		t.Fatalf("lean turn was stopped by old obligations: %v", err)
	}
	if uncertain, _ := CompletionUncertain(store); uncertain {
		t.Fatal("old uncertain-outcome lock survived a lean turn")
	}
	state, err := decodeCompletion(store.raw)
	if err != nil || state.Dirty || len(state.Paths) != 0 {
		t.Fatalf("old obligations survived: %s (%v)", store.raw, err)
	}
	for _, message := range a.messages {
		if strings.Contains(message.Content, "Runtime recovery state") {
			t.Fatal("recovery notice was injected into a lean turn")
		}
	}
}

func TestStopHookCanSendAFinishedTurnBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX hook fixture")
	}
	a, _, _, dir := leanFixture(t, taskmode.Developer, completionpolicy.Trust)
	// Objects until the marker exists, the way "tests must pass" would.
	script := filepath.Join(dir, "stop.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncat >/dev/null\nif [ -f \"$COLLO_WORKSPACE/ok\" ]; then exit 0; fi\necho 'make test has not passed'\nexit 2\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	a.lifecycle = hooks.NewRunner(dir, map[string][]appconfig.Hook{"stop": {{Command: script}}}, nil)
	var fedBack bool
	client := &fakeClient{chat: func(n int, req provider.Request) (provider.Response, error) {
		switch n {
		case 1:
			return provider.Response{Content: "Finished."}, nil
		case 2:
			last := req.Messages[len(req.Messages)-1]
			fedBack = strings.HasPrefix(last.Content, stopHookPrefix) && strings.Contains(last.Content, "make test has not passed")
			return provider.Response{ToolCalls: []provider.ToolCall{call("fix", "write_file", `{"path":"ok","content":"1"}`)}}, nil
		default:
			return provider.Response{Content: "Finished, tests pass."}, nil
		}
	}}
	a.client = client
	final, err := a.Run(t.Context(), "do it", func(event.Event) {})
	if err != nil {
		t.Fatal(err)
	}
	if !fedBack || client.calls != 3 || final != "Finished, tests pass." {
		t.Fatalf("fedBack=%v calls=%d final=%q", fedBack, client.calls, final)
	}
}

// A hook that never relents must not keep a turn alive forever.
func TestStopHookContinuationsAreBounded(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX hook fixture")
	}
	a, _, _, dir := leanFixture(t, taskmode.Developer, completionpolicy.Trust)
	script := filepath.Join(dir, "never.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncat >/dev/null\necho no\nexit 2\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	a.lifecycle = hooks.NewRunner(dir, map[string][]appconfig.Hook{"stop": {{Command: script}}}, nil)
	client := scripted("Still finished.")
	a.client = client
	if _, err := a.Run(t.Context(), "do it", func(event.Event) {}); err != nil {
		t.Fatal(err)
	}
	if client.calls != maxStopHookContinuations+1 {
		t.Fatalf("calls=%d, want %d", client.calls, maxStopHookContinuations+1)
	}
}

func TestTurnLedgerSummary(t *testing.T) {
	write := func(path string) toolObservation {
		return toolObservation{Name: "write_file", Action: tools.Action{Risk: tools.RiskWrite, Paths: []string{path}}}
	}
	command := func(text string, failed, exited, recognized bool) toolObservation {
		o := toolObservation{Name: "run_command", Action: tools.Action{Risk: tools.RiskExecute, Command: text}, Failed: failed, CommandExited: exited, Effects: toolEffects{Unknown: true}}
		o.Verification = recognized
		o.VerificationCheck.Recognized = recognized
		return o
	}
	cases := []struct {
		name string
		mode taskmode.Mode
		seen []toolObservation
		want string
	}{
		{"question only", taskmode.Developer, []toolObservation{command("ls", false, false, false)}, ""},
		{"checked after the change", taskmode.Developer, []toolObservation{write("/w/a.go"), command("go test ./...", false, false, true)}, "1 file changed · `go test ./...` passed"},
		{"changed again after the check", taskmode.Developer, []toolObservation{write("/w/a.go"), command("go test ./...", false, false, true), write("/w/b.go")}, "2 files changed · nothing run since the last change"},
		{"only an unrecognized command ran", taskmode.Developer, []toolObservation{write("/w/a.go"), command("ls", false, false, false)}, "1 file changed · no test or build run since the last change"},
		{"check failed last", taskmode.Developer, []toolObservation{write("/w/a.go"), command("go test ./...", true, true, true)}, "1 file changed · `go test ./...` failed"},
		{"failed then fixed", taskmode.Developer, []toolObservation{write("/w/a.go"), command("go test ./...", true, true, true), write("/w/a.go"), command("go test ./...", false, false, true)}, "1 file changed · `go test ./...` passed"},
		{"work does not report a missing build", taskmode.Work, []toolObservation{write("/w/report.md")}, "1 file changed"},
		{"denied calls change nothing", taskmode.Developer, []toolObservation{{Name: "write_file", ExecutionPrevented: true, Failed: true, Action: tools.Action{Risk: tools.RiskWrite, Paths: []string{"/w/a.go"}}}}, ""},
		{"a test run behind a pipe ran but did not prove a pass", taskmode.Developer, []toolObservation{write("/w/a.go"), command("GOCACHE=$PWD/.collomia-tmp/gocache GOFLAGS=-mod=mod go test ./... -v 2>&1 | head -30", false, false, false)}, "1 file changed · `go test ./... -v` ran, exit status not captured"},
		{"a test run after another command ran", taskmode.Developer, []toolObservation{write("/w/a.go"), command("cat go.mod; go test ./... 2>&1 | tail -3", false, false, false), command("rm -rf .collomia-tmp && ls -a", false, false, false)}, "1 file changed · `go test ./...` ran, exit status not captured"},
		{"a composed test run that failed", taskmode.Developer, []toolObservation{write("/w/a.go"), command("cd . && go test ./...", true, true, false)}, "1 file changed · `go test ./...` failed"},
		{"a failure before the fix is not reported after it", taskmode.Developer, []toolObservation{command("mkdir -p .collomia-tmp/gocache && GOCACHE=$PWD/.collomia-tmp/gocache go test ./...", true, true, true), write("/w/a.go"), command("GOCACHE=$PWD/.collomia-tmp/gocache go test ./... 2>&1; echo done", false, false, false), command("rm -rf .collomia-tmp && ls -a", false, false, false)}, "1 file changed · `go test ./...` ran, exit status not captured"},
		{"a failing test with nothing changed", taskmode.Developer, []toolObservation{command("GOCACHE=/tmp/c go test ./...", true, true, true)}, "`go test ./...` failed"},
		{"setup in front of a passing check is not shown", taskmode.Developer, []toolObservation{write("/w/a.go"), command("mkdir -p .collomia-tmp/gocache && GOCACHE=$PWD/.collomia-tmp/gocache go test ./...", false, false, true)}, "1 file changed · `go test ./...` passed"},
		{"timeout", taskmode.Work, []toolObservation{command("npm install", true, false, false)}, "1 command with unknown outcome"},
		{"an earlier failure that was worked around is not a debt", taskmode.Work, []toolObservation{write("/w/out.md"), command("uv run x.py", true, true, false), command("UV_CACHE_DIR=.c uv run x.py", false, false, false)}, "1 file changed"},
		{"the last command failed", taskmode.Work, []toolObservation{write("/w/out.md"), command("python x.py", true, true, false)}, "1 file changed · last command failed: `python x.py`"},
		{"scratch helpers are not counted", taskmode.Work, []toolObservation{write("/w/.collomia-tmp/calc.py"), write("/w/out.md")}, "1 file changed"},
		{"validated artifact", taskmode.Work, []toolObservation{write("/w/out.md"), {Name: "validate_artifact", ArtifactPath: "out.md"}}, "1 file changed · out.md validated"},
	}
	for _, tc := range cases {
		ledger := newTurnLedger("/w", tc.mode)
		for _, o := range tc.seen {
			ledger.observe(o)
		}
		if got := ledger.summary(nil); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestLenientPlanIsATaskList(t *testing.T) {
	board := plan.NewBoard()
	update := json.RawMessage(`{"steps":[{"id":1,"title":"look","status":"done"},{"id":2,"title":"fix","status":"in_progress","depends_on":[3]},{"id":3,"title":"later","status":"pending"}],"resolved_failures":[{"failure_id":"x"}]}`)
	if err := board.Update(update); err == nil {
		t.Fatal("strict plan accepted a done step without evidence and no goal")
	}
	board.SetLenient(true)
	if err := board.Update(update); err != nil {
		t.Fatalf("lenient plan refused an ordinary task list: %v", err)
	}
	if current := board.Current(); len(current.Steps) != 3 || len(current.ResolvedFailures) != 0 {
		t.Fatalf("plan=%+v", current)
	}
	if err := board.Update(json.RawMessage(`{"steps":[{"id":1,"status":"sideways"}]}`)); err == nil {
		t.Fatal("lenient plan accepted an unknown status")
	}
}
