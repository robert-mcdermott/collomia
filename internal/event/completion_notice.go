package event

import "strings"

// CompletionNoticeSummary recognizes the stable controller diagnostic preamble
// for presentation only, including older session messages. The full text remains
// in events and model context; this grants no authority or completion evidence.
func CompletionNoticeSummary(text string) string {
	if strings.HasPrefix(text, "Collomia completion controller (intervention ") && strings.Contains(text, "): this response cannot finish the turn yet.\nRecorded gaps:\n") {
		return "Checking remaining work."
	}
	// The single reminder a nudge turn may add, and feedback from a stop hook
	// the user configured. Both are sent to the model in full; the transcript
	// shows one quiet line and keeps the text behind the details toggle.
	if strings.HasPrefix(text, "Collomia reminder: ") {
		return "Reminded to check the changes."
	}
	if strings.HasPrefix(text, "Stop hook feedback (from the user's configured hook; continue the task): ") {
		return "Stop hook sent the turn back."
	}
	return ""
}
