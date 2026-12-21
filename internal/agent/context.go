package agent

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/provider"
)

const (
	// trimAtPercent is how full the context has to be before old tool
	// results are shortened. Shortening changes earlier messages, which ends
	// the use of whatever the provider had cached after them, so it is done
	// rarely and all at once.
	trimAtPercent = 60
	// trimWorthPercent is the share of the window a trim has to give back to
	// be worth that.
	trimWorthPercent = 10
	// trimKeepRounds is how many of the latest rounds of tool calls keep
	// their whole results. What the model is working from now is in them.
	trimKeepRounds = 4
	// trimmedResult and squeezedResult are how much of a tool result is left
	// by an ordinary trim, and by one made because the provider refused the
	// request for its length.
	trimmedResult  = 1024
	squeezedResult = 4096
	// compactAtPercent is where the conversation is summarized instead.
	compactAtPercent = 80
)

var artifactReference = regexp.MustCompile(`session artifact ([A-Za-z0-9_-]+)`)

// compactionThreshold is the estimated size at which the conversation is
// summarized. The reply needs room as well, and a provider counts what it may
// be asked to write against the window, so a large output limit brings the
// point forward. It never falls below half the window: an output limit that
// large is a setting to respect, not a reason to summarize all the time.
func compactionThreshold(window, maxTokens int) int {
	threshold := window * compactAtPercent / 100
	if maxTokens > 0 {
		threshold = min(threshold, window-maxTokens-window/50)
	}
	return max(threshold, window/2)
}

// shortenResult leaves the beginning and the end of a tool result. A result
// that was already kept as a session artifact says where the rest is.
func shortenResult(content string, limit int) string {
	if len(content) <= limit+limit/4 {
		return content
	}
	note := "run the call again if it is needed"
	if match := artifactReference.FindStringSubmatch(content); match != nil {
		note = "read_tool_result with id " + match[1] + " has it"
	}
	return clipMiddle(content, limit, func(omitted int) string {
		return fmt.Sprintf("[%d bytes of this earlier result were removed to save space; %s]", omitted, note)
	})
}

// clipMiddle keeps the first three fifths and the last two fifths of limit
// bytes, with a note on its own line between them. The end is kept because it
// is where a build or a test says what went wrong.
func clipMiddle(value string, limit int, note func(omitted int) string) string {
	if len(value) <= limit {
		return value
	}
	head := clipUTF8(value, limit*3/5)
	tail := tailUTF8(value, limit-limit*3/5)
	return strings.TrimRight(head, "\n") + "\n… " + note(len(value)-len(head)-len(tail)) + " …\n" + strings.TrimLeft(tail, "\n")
}

// tailUTF8 returns at most the last limit bytes without splitting a rune.
func tailUTF8(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	start := len(value) - limit
	for start < len(value) && (value[start]&0xc0) == 0x80 {
		start++
	}
	return value[start:]
}

// shortenOldResults shortens the tool results older than the last keepRounds
// rounds of calls, if that gives back at least worth bytes, and returns how
// many bytes it did. Only what is sent to the model changes. The saved
// session keeps every result whole.
func (a *Agent) shortenOldResults(keepRounds, limit, worth int) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	end := len(a.messages)
	for rounds := 0; end > 0 && rounds < keepRounds; {
		end--
		if a.messages[end].Role == "assistant" && len(a.messages[end].ToolCalls) > 0 {
			rounds++
		}
	}
	saved := 0
	shorter := map[int]string{}
	for i := range end {
		if message := a.messages[i]; message.Role == "tool" {
			if content := shortenResult(message.Content, limit); len(content) < len(message.Content) {
				shorter[i] = content
				saved += len(message.Content) - len(content)
			}
		}
	}
	if saved == 0 || saved < worth {
		return 0
	}
	messages := append([]provider.Message(nil), a.messages...)
	for i := range messages {
		if content, ok := shorter[i]; ok {
			messages[i].Content = content
		}
		// Signed reasoning vouches for the conversation before it, and that
		// has just changed.
		messages[i].ReasoningState = nil
	}
	a.messages = messages
	a.lastInputTokens, a.usageWatermark = 0, 0
	return saved
}

// makeRoom keeps the context within the window before a request is made. Old
// tool results go first: they are most of a long conversation and the least
// likely part to be needed again, and shortening them costs no request.
func (a *Agent) makeRoom(ctx context.Context, send Emit) {
	a.mu.RLock()
	graph := a.goalGraph != nil
	a.mu.RUnlock()
	if estimated, window := a.ContextEstimate(); !graph && window > 0 && estimated > window*trimAtPercent/100 {
		if saved := a.shortenOldResults(trimKeepRounds, trimmedResult, window*trimWorthPercent/100*4); saved > 0 {
			notice := event.New(event.KindCompaction)
			notice.Text = fmt.Sprintf("shortened older tool results to make room (about %d tokens)", saved/4)
			send(notice)
		}
	}
	if !a.shouldCompact() {
		return
	}
	a.clearGoalBoundaryCompaction()
	if _, err := a.compact(ctx, "", send); err != nil {
		// Each try is a request that has to be paid for. Wait until there is
		// noticeably more to summarize before trying again.
		estimated, window := a.ContextEstimate()
		a.mu.Lock()
		a.compactionRetryAt = estimated + window/20
		a.mu.Unlock()
		reportError(send, fmt.Errorf("automatic compaction failed: %w", err))
	}
}

// recoverFromLength handles a request the provider refused as too long, which
// happens when the configured window is wrong or a single result was huge. It
// shortens every tool result, summarizes if there is anything to summarize,
// and reports whether the request is worth sending again.
func (a *Agent) recoverFromLength(ctx context.Context, recovery *turnRecovery, failure error, send Emit) bool {
	if recovery.shortened || !provider.ContextTooLong(failure) {
		return false
	}
	recovery.shortened = true
	notice := event.New(event.KindWarning)
	notice.Text = "The conversation is too long for this model. Making it shorter and trying again."
	send(notice)
	saved := a.shortenOldResults(0, squeezedResult, 0)
	if _, err := a.compact(ctx, "", send); err != nil {
		if ctx.Err() != nil {
			return false
		}
		return saved > 0
	}
	return true
}

// compactionCut returns how many of the oldest messages to summarize, or zero
// if there is nothing to gain. A call is never separated from its results:
// the cut moves past them, or, when they run to the end of the conversation,
// back to before the call.
func compactionCut(messages []provider.Message) int {
	cut := len(messages) - compactKeepRecent
	if cut < 2 {
		return 0
	}
	forward := cut
	for forward < len(messages) && messages[forward].Role == "tool" {
		forward++
	}
	if forward < len(messages) {
		return forward
	}
	for cut > 0 && messages[cut].Role == "tool" {
		cut--
	}
	if cut < 2 {
		return 0
	}
	return cut
}

// transcriptForSummary writes out messages for the model to summarize. The
// request has to fit the same window, so results are shortened, further if it
// takes that, until it does.
func transcriptForSummary(messages []provider.Message, window int) string {
	limits := []int{squeezedResult, trimmedResult, 256}
	for i, limit := range limits {
		text := writeTranscript(messages, limit)
		if i == len(limits)-1 || window <= 0 || len(text)/4 <= window*trimAtPercent/100 {
			return text
		}
	}
	return ""
}

func writeTranscript(messages []provider.Message, limit int) string {
	var out strings.Builder
	for _, m := range messages {
		content := m.Content
		if m.Role == "tool" {
			content = shortenResult(content, limit)
		}
		fmt.Fprintf(&out, "[%s] %s\n", m.Role, content)
		for _, part := range m.Parts {
			if part.Type == provider.ContentImage {
				fmt.Fprintf(&out, "[attached image] %s (%s, %d bytes; binary remains in the durable transcript)\n", part.Name, part.MediaType, part.Size)
			}
		}
		for _, call := range m.ToolCalls {
			arguments := string(call.Arguments)
			if len(arguments) > limit {
				arguments = shortenResult(arguments, limit)
			}
			fmt.Fprintf(&out, "[tool-call] %s %s\n", call.Name, arguments)
		}
	}
	return out.String()
}

// noteDefinitions records how large the tool definitions of a request are.
// They are sent every time and can outweigh the system prompt, so an estimate
// made before the provider has reported any usage has to include them.
func (a *Agent) noteDefinitions(definitions []provider.ToolDefinition) {
	chars := 0
	for _, definition := range definitions {
		chars += len(definition.Name) + len(definition.Description) + len(definition.InputSchema)
	}
	a.mu.Lock()
	a.definitionChars = chars
	a.mu.Unlock()
}
