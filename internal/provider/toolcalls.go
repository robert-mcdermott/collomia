package provider

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// maxQuotedArguments bounds how much of an unreadable argument text is shown
// back to the model.
const maxQuotedArguments = 200

// finishedCall builds a tool call from the arguments a model sent. Arguments
// that are not JSON are the model's mistake to correct, and it can only do so
// if it hears about it, so they become the call's error and not the turn's.
func finishedCall(id, name, args string) ToolCall {
	args = strings.TrimSpace(args)
	if args == "" {
		args = "{}"
	}
	if id == "" {
		id = newCallID()
	}
	call := ToolCall{ID: id, Name: name, Arguments: json.RawMessage(args)}
	var decoded any
	if err := json.Unmarshal([]byte(args), &decoded); err != nil {
		call.Arguments = json.RawMessage(`{}`)
		call.ArgumentError = argumentError(args, err)
	}
	return call
}

func argumentError(args string, err error) string {
	message := "the arguments are not valid JSON (" + err.Error() + ")"
	var syntax *json.SyntaxError
	if !errors.As(err, &syntax) {
		return message
	}
	// Quote the text around the fault: the end of it when the arguments were
	// cut short, which is the usual case.
	at := min(int(syntax.Offset), len(args))
	from := max(0, at-maxQuotedArguments/2)
	to := min(len(args), from+maxQuotedArguments)
	quoted := strings.ToValidUTF8(args[from:to], "")
	return message + fmt.Sprintf(" at character %d of %d, near: %s", at, len(args), quoted)
}

// newCallID names a call the provider left unnamed. Names have to differ
// across the whole conversation, not only within one response: results are
// matched to calls by name alone.
func newCallID() string {
	var raw [6]byte
	_, _ = rand.Read(raw[:])
	return "call_" + hex.EncodeToString(raw[:])
}

// toolStream collects the tool calls of one streamed OpenAI-style response.
type toolStream struct {
	calls   []*toolAccumulator
	current map[int]*toolAccumulator
}

// at returns the call that a fragment belongs to. Fragments are matched by
// index, but some servers give every call of a batch the same index and tell
// them apart by identifier only; joining those would produce one call with
// two names. A new identifier that comes with a name starts a new call. One
// without a name does not, because other servers send a fresh identifier with
// every fragment.
func (t *toolStream) at(index int, id, name string) *toolAccumulator {
	acc := t.current[index]
	if acc == nil || (id != "" && name != "" && acc.id != "" && acc.name != "" && id != acc.id) {
		if t.current == nil {
			t.current = map[int]*toolAccumulator{}
		}
		next := index
		if acc != nil {
			// The index is taken, so number this one after all the others.
			for _, other := range t.calls {
				next = max(next, other.index+1)
			}
		}
		acc = &toolAccumulator{index: next}
		t.current[index] = acc
		t.calls = append(t.calls, acc)
	}
	if id != "" {
		acc.id = id
	}
	if name != "" && name != acc.name {
		acc.name += name
	}
	return acc
}

func (t *toolStream) finished() []*toolAccumulator {
	sort.SliceStable(t.calls, func(i, j int) bool { return t.calls[i].index < t.calls[j].index })
	return t.calls
}
