package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// promptFiles bounds how many earlier sessions are read for their prompts.
const promptFiles = 25

// RecentPrompts returns up to limit prompts a person sent in earlier
// sessions of this workspace, oldest first and each one once, leaving out the
// session with the given ID. They are read from the sessions themselves, so
// deleting a session also removes what was typed in it from here.
func (s *Store) RecentPrompts(limit int, except string) []string {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil
	}
	type file struct {
		path    string
		changed time.Time
	}
	var files []file
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".jsonl")
		if info, err := entry.Info(); ok && err == nil && info.Mode().IsRegular() && id != except {
			files = append(files, file{filepath.Join(s.dir, entry.Name()), info.ModTime()})
		}
	}
	slices.SortFunc(files, func(a, b file) int { return b.changed.Compare(a.changed) })

	var newestFirst []string
	seen := map[string]bool{}
	for _, file := range files[:min(len(files), promptFiles)] {
		prompts := promptsIn(file.path)
		for i := len(prompts) - 1; i >= 0 && len(newestFirst) < limit; i-- {
			if !seen[prompts[i]] {
				seen[prompts[i]] = true
				newestFirst = append(newestFirst, prompts[i])
			}
		}
	}
	slices.Reverse(newestFirst)
	return newestFirst
}

// promptsIn reads the prompts of one session. A user_request record names the
// message a person wrote; other messages in the same role are the program's.
func promptsIn(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var prompts []string
	messages := map[int]string{}
	count := 0
	for line := range strings.SplitSeq(string(data), "\n") {
		// Most of a log is tool output and events. Look before decoding.
		message, request := strings.Contains(line, `"type":"message"`), strings.Contains(line, `"type":"user_request"`)
		if !message && !request {
			continue
		}
		var record struct {
			Type    string `json:"type"`
			Message *struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			UserRequest int `json:"user_request"`
		}
		if json.Unmarshal([]byte(line), &record) != nil {
			continue
		}
		switch {
		case record.Type == "message" && record.Message != nil:
			count++
			if record.Message.Role == "user" {
				messages[count] = record.Message.Content
			}
		case record.Type == "user_request":
			if text := messages[record.UserRequest]; strings.TrimSpace(text) != "" {
				prompts = append(prompts, text)
			}
		}
	}
	return prompts
}
