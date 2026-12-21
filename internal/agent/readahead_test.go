package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/hooks"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/taskmode"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// slowReads answers read_file after a moment and records how many ran at once.
type slowReads struct{ running, most, ran atomic.Int32 }

func (s *slowReads) tool() tools.Tool {
	return readTool("read_file", func(ctx context.Context, raw json.RawMessage) (string, error) {
		now := s.running.Add(1)
		defer s.running.Add(-1)
		s.ran.Add(1)
		for most := s.most.Load(); now > most && !s.most.CompareAndSwap(most, now); most = s.most.Load() {
		}
		select {
		case <-time.After(30 * time.Millisecond):
		case <-ctx.Done():
			return "", ctx.Err()
		}
		if strings.Contains(string(raw), "panic") {
			panic("broken tool")
		}
		return "contents of " + string(raw), nil
	})
}

func batch(names ...string) provider.Response {
	response := provider.Response{Stop: "tool_calls"}
	for i, name := range names {
		response.ToolCalls = append(response.ToolCalls, provider.ToolCall{ID: fmt.Sprintf("c%d", i), Name: name, Arguments: json.RawMessage(fmt.Sprintf(`{"path":"%d"}`, i))})
	}
	return response
}

func TestIndependentReadsRunTogetherAndAnswerInOrder(t *testing.T) {
	var reads slowReads
	written := false
	write := tools.Function{Def: provider.ToolDefinition{Name: "write_file"}, Action: tools.Action{Risk: tools.RiskWrite}, Run: func(context.Context, json.RawMessage) (string, error) {
		if reads.running.Load() != 0 || reads.ran.Load() != 8 {
			t.Errorf("the write ran beside a read (%d running, %d done)", reads.running.Load(), reads.ran.Load())
		}
		written = true
		return "wrote", nil
	}}
	names := []string{"read_file", "read_file", "read_file", "read_file", "read_file", "read_file", "read_file", "read_file", "write_file", "read_file", "read_file"}
	client := &scriptedStream{replies: []streamed{{response: batch(names...)}, {response: provider.Response{Content: "done", Stop: "stop"}}}}
	a := leanAgent(t, client, appconfig.Provider{}, reads.tool(), write)
	open, order := "", 0
	if _, err := a.Run(t.Context(), "look", func(e event.Event) {
		switch e.Kind {
		case event.KindToolStart:
			if open != "" {
				t.Errorf("%s started before %s was reported", e.Tool.Name, open)
			}
			open = e.Tool.Name
		case event.KindToolResult:
			open = ""
			order++
		}
	}); err != nil {
		t.Fatal(err)
	}
	if most := reads.most.Load(); most < 2 || most > maxReadsAtOnce {
		t.Errorf("%d reads ran at once", most)
	}
	if reads.ran.Load() != 10 || !written || order != len(names) {
		t.Errorf("reads=%d written=%v results=%d", reads.ran.Load(), written, order)
	}
	answered(t, a.messages)
	for i, message := range a.messages[2 : 2+len(names)] {
		if names[i] == "read_file" && !strings.Contains(message.Content, fmt.Sprintf(`"path":"%d"`, i)) {
			t.Errorf("answer %d is %q", i, message.Content)
		}
	}
}

func TestReadsAreNotStartedEarlyWhereSomeoneHasASay(t *testing.T) {
	for name, prepare := range map[string]func(*Agent){
		"a hook watches tools": func(a *Agent) {
			a.lifecycle = hooks.NewRunner(a.workspace, map[string][]appconfig.Hook{"tool_start": {{Command: "true"}}}, nil)
		},
		"the tool is not available": func(a *Agent) { a.disabled["read_file"] = true },
	} {
		t.Run(name, func(t *testing.T) {
			var reads slowReads
			client := &scriptedStream{replies: []streamed{{response: batch("read_file", "read_file", "read_file")}, {response: provider.Response{Content: "done", Stop: "stop"}}}}
			a := leanAgent(t, client, appconfig.Provider{}, reads.tool())
			prepare(a)
			if _, err := a.Run(t.Context(), "look", nil); err != nil {
				t.Fatal(err)
			}
			if most := reads.most.Load(); most > 1 {
				t.Fatalf("%d reads ran at once", most)
			}
		})
	}
}

func TestAPanicInAnEarlyReadIsAnError(t *testing.T) {
	var reads slowReads
	response := batch("read_file", "read_file")
	response.ToolCalls[1].Arguments = json.RawMessage(`{"path":"panic"}`)
	client := &scriptedStream{replies: []streamed{{response: response}, {response: provider.Response{Content: "done", Stop: "stop"}}}}
	a := leanAgent(t, client, appconfig.Provider{}, reads.tool())
	if _, err := a.Run(t.Context(), "look", nil); err != nil {
		t.Fatal(err)
	}
	if got := a.messages[3].Content; !strings.Contains(got, "failed unexpectedly") {
		t.Fatalf("answer: %q", got)
	}
}

func TestToolsAreOfferedWhenThereIsSomethingToUseThemOn(t *testing.T) {
	developer, _ := workProfileAgent(t, taskmode.Developer)
	names := offered(developer)
	for _, name := range []string{"git_commit", "git_status", "process_output", "stop_process", "send_input"} {
		if names[name] {
			t.Errorf("%s is offered in a new session outside a repository", name)
		}
		if tool, ok := developer.registry.Get(name); !ok || !developer.toolAvailable(tool, false) {
			t.Errorf("%s would not run if the model called it", name)
		}
	}
	if err := os.Mkdir(filepath.Join(developer.workspace, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !offered(developer)["git_commit"] {
		t.Error("git_commit is not offered in a repository")
	}
	manager := func() *tools.ProcessManager {
		tool, _ := developer.registry.Get("list_processes")
		return tool.(tools.ListProcessesTool).Manager
	}()
	start, _ := developer.registry.Get("start_process")
	if _, err := start.Execute(t.Context(), json.RawMessage(`{"command":"echo hello"}`)); err != nil {
		t.Fatal(err)
	}
	defer manager.StopAll()
	if names := offered(developer); !names["process_output"] || !names["stop_process"] {
		t.Error("the process tools are not offered after a process was started")
	}
	developer.workspace = filepath.Join(developer.workspace, "missing")
	if !developer.inRepository() {
		t.Error("a folder below the repository is not recognized as part of it")
	}
}
