package agent

import (
	"crypto/sha256"
	"fmt"
	"regexp"

	"github.com/robert-mcdermott/collomia/internal/provider"
)

const (
	// responsesToEarnContinuation is how many usable responses in a row show
	// that a model which hit its output limit is over it.
	responsesToEarnContinuation = 5
	// repeatsBeforeNote is how often one call has to return one result before
	// the model is told so.
	repeatsBeforeNote = 3
)

// elapsedTime matches the part of a result that differs between two runs of
// the same thing.
var elapsedTime = regexp.MustCompile(`\d+(?:\.\d+)?\s?(?:ns|µs|ms|s|sec|secs|seconds?)\b`)

// repeatWatch notices a model going round in circles: the same call, giving
// the same result, again and again.
type repeatWatch map[string]*repeatedCall

type repeatedCall struct {
	result [sha256.Size]byte
	times  int
}

// note records one result and returns what to add to it, which is usually
// nothing.
func (w repeatWatch) note(call provider.ToolCall, content string) string {
	key := toolRetryKey(call)
	if key == "" || call.Name == "process_output" {
		// Asking a running process again is how it is watched.
		return ""
	}
	result := sha256.Sum256(elapsedTime.ReplaceAll([]byte(content), nil))
	seen := w[key]
	if seen == nil || seen.result != result {
		w[key] = &repeatedCall{result: result, times: 1}
		return ""
	}
	seen.times++
	if seen.times < repeatsBeforeNote {
		return ""
	}
	return fmt.Sprintf("\n\n[This exact call has now returned the same result %d times in this turn. Repeating it will not change that. If you expected a difference, the cause is somewhere else: look for it, try another way, or say what is in the way.]", seen.times)
}
