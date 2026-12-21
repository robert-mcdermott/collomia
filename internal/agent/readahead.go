package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// maxReadsAtOnce bounds how many read-only calls run at the same time.
const maxReadsAtOnce = 6

// readAhead holds the results of calls that were started early. A model that
// asks for six files and two web pages in one response has said that none of
// them depends on another, so they need not wait for each other.
//
// Only the running is early. Each call still goes through assessment,
// permission, hooks and events in its turn and in order, and picks up the
// result there. If one of those refuses it, the result is thrown away.
type readAhead struct {
	pending map[string]*earlyResult
}

type earlyResult struct {
	args   json.RawMessage
	done   chan struct{}
	result tools.Result
	err    error
}

type readAheadKey struct{}

// startReads starts the run of independent read-only calls at the head of
// calls, if there is more than one.
func (r *readAhead) startReads(ctx context.Context, a *Agent, calls []provider.ToolCall, plan bool) {
	if len(calls) == 0 || r.pending[calls[0].ID] != nil {
		return
	}
	run := 0
	for run < len(calls) && a.mayReadEarly(calls[run], plan) {
		run++
	}
	if run < 2 {
		return
	}
	if r.pending == nil {
		r.pending = map[string]*earlyResult{}
	}
	slots := make(chan struct{}, maxReadsAtOnce)
	for _, call := range calls[:run] {
		if r.pending[call.ID] != nil {
			continue
		}
		early := &earlyResult{args: call.Arguments, done: make(chan struct{})}
		r.pending[call.ID] = early
		go func() {
			defer close(early.done)
			defer func() {
				if failure := recover(); failure != nil {
					early.err = fmt.Errorf("%s failed unexpectedly: %v", call.Name, failure)
				}
			}()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				early.err = ctx.Err()
				return
			}
			early.result, early.err = a.registry.ExecuteResultStream(ctx, call.Name, call.Arguments, nil)
		}()
	}
}

// mayReadEarly reports whether running a call before its turn could make no
// difference to anyone: it only reads, it is one of the tools that keep no
// state, and it is already allowed without asking a person, a reviewer or a
// hook.
func (a *Agent) mayReadEarly(call provider.ToolCall, plan bool) bool {
	switch call.Name {
	case "read_file", "list_files", "search_files", "git_status", "git_diff", "git_log", "git_blame", "web_fetch", "web_search":
	default:
		return false
	}
	if call.ArgumentError != "" || a.graphEnabled() || a.graphWorker || a.lifecycle.Watches("tool_start") {
		return false
	}
	item, ok := a.registry.Get(call.Name)
	if !ok || !a.toolAvailable(item, plan) {
		return false
	}
	action, err := item.Assess(call.Arguments)
	if err != nil {
		return false
	}
	if content, _ := a.planningRefusal(item, action, plan); content != "" {
		return false
	}
	return a.permissions.AllowsUnasked(call.Name, action)
}

// execute runs a tool call, or waits for it if it was started early.
func (a *Agent) execute(ctx context.Context, call provider.ToolCall, args json.RawMessage, onOutput func(string)) (tools.Result, error) {
	if ahead, ok := ctx.Value(readAheadKey{}).(*readAhead); ok {
		if early := ahead.pending[call.ID]; early != nil && bytes.Equal(early.args, args) {
			<-early.done
			return early.result, early.err
		}
	}
	return a.registry.ExecuteResultStream(ctx, call.Name, args, onOutput)
}
