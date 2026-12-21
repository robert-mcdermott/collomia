package provider

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAFailedToolCallIsReportedAsFailed(t *testing.T) {
	image := []ContentPart{{Type: ContentText, Text: "[image]"}}
	for name, test := range map[string]struct {
		message Message
		failed  bool
	}{
		"succeeded":       {Message{Content: "ok"}, false},
		"failed":          {Message{Content: "no such file", ToolFailed: true}, true},
		"failed silently": {Message{ToolFailed: true}, false},
		"with parts":      {Message{Content: "x", Parts: image, ToolFailed: true}, false},
	} {
		test.message.Role, test.message.ToolCallID = "tool", "call-1"
		messages, err := anthropicMessagesFor([]Message{test.message}, "")
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(messages)
		if got := strings.Contains(string(encoded), `"is_error":true`); got != test.failed {
			t.Errorf("%s, Anthropic: %s", name, encoded)
		}
		result, err := bedrockToolResult(test.message)
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ = json.Marshal(result)
		if got := strings.Contains(string(encoded), `"status":"error"`); got != test.failed {
			t.Errorf("%s, Bedrock: %s", name, encoded)
		}
		plain, err := openAIMessages(Request{Messages: []Message{test.message}})
		if err != nil {
			t.Fatal(err)
		}
		if encoded, _ = json.Marshal(plain); strings.Contains(string(encoded), "tool_failed") || strings.Contains(string(encoded), "is_error") {
			t.Errorf("%s, OpenAI: %s", name, encoded)
		}
	}
}
