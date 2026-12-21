package session

import (
	"strings"
	"testing"

	"github.com/robert-mcdermott/collomia/internal/provider"
)

func TestRecentPromptsAreWhatPeopleTyped(t *testing.T) {
	store, err := OpenAt(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	type sent struct {
		text   string
		typed  bool
		answer string
	}
	add := func(messages ...sent) string {
		sess, err := store.New("fake", "model")
		if err != nil {
			t.Fatal(err)
		}
		defer sess.Close()
		for _, message := range messages {
			sess.AppendMessage(provider.Message{Role: "user", Content: message.text})
			if message.typed {
				sess.RecordUserRequest()
			}
			sess.AppendMessage(provider.Message{Role: "assistant", Content: message.answer})
		}
		return sess.Meta.ID
	}
	first := add(sent{"fix the build", true, "ok"}, sent{"[a reminder from the program]", false, "ok"}, sent{"now test it", true, `"type":"message"`})
	current := add(sent{"in this session", true, "ok"})
	if got := strings.Join(store.RecentPrompts(10, current), "|"); got != "fix the build|now test it" {
		t.Errorf("prompts: %q", got)
	}
	if got := strings.Join(store.RecentPrompts(1, current), "|"); got != "now test it" {
		t.Errorf("limited: %q", got)
	}
	if err := store.Delete(first); err != nil {
		t.Fatal(err)
	}
	if got := store.RecentPrompts(10, current); len(got) != 0 {
		t.Errorf("a deleted session is still remembered: %q", got)
	}
}
