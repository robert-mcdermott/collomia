package tui

import (
	"encoding/json"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/robert-mcdermott/collomia/internal/setup"
)

// settle runs a setup model's requests until it waits for a person again.
func settle(t *testing.T, m setupModel, cmd tea.Cmd) setupModel {
	t.Helper()
	for steps := 0; cmd != nil && steps < 20; steps++ {
		queue := []tea.Msg{cmd()}
		cmd = nil
		for len(queue) > 0 {
			msg := queue[0]
			queue = queue[1:]
			switch msg := msg.(type) {
			case tea.BatchMsg:
				for _, c := range msg {
					if c != nil {
						queue = append(queue, c())
					}
				}
			case catalogMsg, verifiedMsg, directEditMsg, wroteMsg, probesDoneMsg:
				next, c := m.Update(msg)
				m, cmd = next.(setupModel), c
			}
		}
	}
	return m
}

func setupKey(t *testing.T, m setupModel, key tea.KeyMsg) setupModel {
	t.Helper()
	next, cmd := m.Update(key)
	return settle(t, next.(setupModel), cmd)
}

func setupType(t *testing.T, m setupModel, text string) setupModel {
	t.Helper()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)})
	return next.(setupModel)
}

// gateway is an OpenAI-compatible endpoint that wants a key.
func gateway(t *testing.T, key string, catalogStatus int) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		if key != "" && r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"bad key"}}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/models") {
			if catalogStatus != http.StatusOK {
				w.WriteHeader(catalogStatus)
				_, _ = w.Write([]byte(`{"error":{"message":"no such route"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"alpha-large"},{"id":"alpha-small"},{"id":"beta-large"},{"id":"nomic-embed-text"}]}`))
			return
		}
		if body["stream"] == true {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],"usage":{}}`))
	}))
	t.Cleanup(server.Close)
	return server.URL + "/v1"
}

// customForm is the "Something else" form filled in for one endpoint.
func customForm(t *testing.T, url string) setupModel {
	t.Helper()
	t.Setenv("MY_GATEWAY_API_KEY", "")
	m := newTestSetupModel(t)
	m.opts.ConfigPath = filepath.Join(t.TempDir(), "config.json")
	m = withProbes(m, nil)
	for i, choice := range m.choices {
		if choice.manual != nil && choice.manual.Key == "custom" {
			m.cursor = i
		}
	}
	m = setupKey(t, m, enterKey)
	m.form.values["name"], m.form.values["base_url"] = "my-gateway", url
	m.input = m.form.syncInto(m.input)
	return setupKey(t, m, enterKey)
}

func TestSetupReportsAFailureToListModels(t *testing.T) {
	m := customForm(t, gateway(t, "good-key", http.StatusOK))
	if m.stage != stageCredential || !strings.Contains(stripANSI(m.View()), "(optional)") {
		t.Fatalf("stage = %d:\n%s", m.stage, stripANSI(m.View()))
	}
	m = setupKey(t, setupType(t, m, "wrong"), enterKey)
	if m.stage != stageStorage || m.envVar != "MY_GATEWAY_API_KEY" {
		t.Fatalf("stage = %d, variable = %q", m.stage, m.envVar)
	}
	m = setupKey(t, m, enterKey)
	view := stripANSI(m.View())
	if m.stage != stageFailed || !strings.Contains(view, "rejected the credential") || strings.Contains(view, "no list of models") {
		t.Fatalf("a rejected key must be reported as that:\n%s", view)
	}
	// Another key, without starting again.
	m = setupKey(t, m, typed("k"))
	if m.stage != stageCredential || m.input.Value() != "" {
		t.Fatalf("stage = %d, field = %q", m.stage, m.input.Value())
	}
	m = setupKey(t, setupKey(t, setupType(t, m, "good-key"), enterKey), enterKey)
	if m.stage != stageChooseModel || len(m.shown) != 4 {
		t.Fatalf("stage = %d with %d models:\n%s", m.stage, len(m.shown), stripANSI(m.View()))
	}
	if last := m.catalog[3].ID; last != "nomic-embed-text" {
		t.Fatalf("last model = %q; models that cannot chat go last", last)
	}
}

func TestSetupDeadAddressIsReportedAndRetried(t *testing.T) {
	m := customForm(t, "http://127.0.0.1:1/v1")
	next, _ := m.Update(enterKey)
	next, _ = next.(setupModel).Update(catalogMsg{err: &provider.Error{Kind: provider.ErrorUnavailable, Message: "connection refused"}})
	m = next.(setupModel)
	if view := stripANSI(m.View()); m.stage != stageFailed || !strings.Contains(view, "Could not reach the endpoint") {
		t.Fatalf("stage = %d:\n%s", m.stage, view)
	}
	next, cmd := m.Update(typed("r"))
	if next.(setupModel).stage != stageScanning || cmd == nil {
		t.Fatal("r should ask for the models again, not try a model nobody chose")
	}
	// Back is the form, with the address still in it.
	m = setupKey(t, m, escKey)
	if m.stage != stageForm || m.form.values["base_url"] != "http://127.0.0.1:1/v1" {
		t.Fatalf("stage = %d, address = %q", m.stage, m.form.values["base_url"])
	}
}

func TestSetupWithoutAKey(t *testing.T) {
	m := customForm(t, gateway(t, "", http.StatusOK))
	m = setupKey(t, m, enterKey)
	if m.stage != stageChooseModel || m.credPlan != setup.CredentialNone {
		t.Fatalf("a blank key where none is needed should go on; stage = %d plan = %s", m.stage, m.credPlan)
	}
}

func TestSetupEndpointWithoutACatalog(t *testing.T) {
	m := setupKey(t, customForm(t, gateway(t, "", http.StatusNotFound)), enterKey)
	if m.stage != stageManualModel || !strings.Contains(stripANSI(m.View()), "check the address") {
		t.Fatalf("stage = %d:\n%s", m.stage, stripANSI(m.View()))
	}
	m = setupKey(t, setupType(t, m, "alpha-large"), enterKey)
	if m.stage != stageLimits {
		t.Fatalf("stage = %d:\n%s", m.stage, stripANSI(m.View()))
	}
	// Going back finds the model that was typed.
	if m = setupKey(t, m, escKey); m.stage != stageManualModel || m.input.Value() != "alpha-large" {
		t.Fatalf("stage = %d, field = %q", m.stage, m.input.Value())
	}
}

func TestSetupModelListFilters(t *testing.T) {
	m := setupKey(t, customForm(t, gateway(t, "", http.StatusOK)), enterKey)
	m = setupType(t, m, "large")
	if view := stripANSI(m.View()); !strings.Contains(view, "2 of 4") || !strings.Contains(view, "beta-large") || strings.Contains(view, "alpha-small") {
		t.Fatalf("filtered list:\n%s", view)
	}
	picked := setupKey(t, setupKey(t, m, downKey), enterKey)
	if picked.model != "beta-large" {
		t.Fatalf("picked %q", picked.model)
	}
	// A model the endpoint does not list can still be used.
	m = setupType(t, m, "-preview")
	if len(m.shown) != 1 || m.shown[0] != typedID {
		t.Fatalf("shown = %v", m.shown)
	}
	if typed := setupKey(t, m, enterKey); typed.model != "large-preview" {
		t.Fatalf("model = %q", typed.model)
	}
	// Esc clears the filter first.
	if m = setupKey(t, m, escKey); m.stage != stageChooseModel || len(m.shown) != 4 {
		t.Fatalf("stage = %d, %d models", m.stage, len(m.shown))
	}
}

func TestSetupIgnoresAnswersToStepsThatWereLeft(t *testing.T) {
	m := setupKey(t, customForm(t, gateway(t, "", http.StatusOK)), enterKey)
	next, cmd := m.Update(enterKey)
	m = next.(setupModel)
	if m.stage != stageVerifying {
		t.Fatalf("stage = %d", m.stage)
	}
	m = setupKey(t, m, escKey)
	if m.quitting || m.stage != stageChooseModel {
		t.Fatalf("esc while verifying should return to the models; stage = %d quitting = %v", m.stage, m.quitting)
	}
	if m = settle(t, m, cmd); m.stage != stageChooseModel {
		t.Fatalf("a late answer moved the screen to %d", m.stage)
	}
}

// "Switch model without re-verifying" for one provider used to stay in force
// for the next one chosen, which was then written without a single request.
func TestSwitchModelDoesNotLeakToAnotherProvider(t *testing.T) {
	m := actionsModel(t, "a", "b")
	m.choices = m.buildChoices()
	m, _ = choose(t, m, "switch")
	m = setupKey(t, setupKey(t, m, escKey), escKey)
	if m.stage != stageChooseProvider {
		t.Fatalf("stage = %d", m.stage)
	}
	for i, choice := range m.choices {
		if choice.manual != nil && choice.manual.Key == "custom" {
			m.cursor = i
		}
	}
	m = setupKey(t, m, enterKey)
	if m.intent != intentReverify || m.fromMenu || m.catalog != nil || m.opts.Reconfigure != "" {
		t.Fatalf("intent = %d fromMenu = %v; the last provider's choices are still in force", m.intent, m.fromMenu)
	}
}

func TestChangingAKeyVerifiesAndTouchesNothingElse(t *testing.T) {
	url := gateway(t, "new-key", http.StatusOK)
	path := filepath.Join(t.TempDir(), "config.json")
	config := `{"default_provider":"g","default_model":"alpha-large","providers":{"g":{"type":"openai-compatible","base_url":"` + url + `","model":"alpha-large","api_key_env":"OLD_KEY","temperature":0.3}}}`
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	existing, err := setup.ReadExisting(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("OLD_KEY", "stale")
	m := newSetupModel(SetupOptions{ConfigPath: path, Existing: existing, Embedded: true, Reconfigure: "g"})
	m.width, m.height = 100, 40
	if view := stripANSI(m.View()); !strings.Contains(view, "environment variable $OLD_KEY") {
		t.Fatalf("the menu should say where the key comes from:\n%s", view)
	}
	next, _ := choose(t, m, "key")
	next = setupKey(t, setupType(t, next, "new-key"), enterKey)
	// The environment variable, so that no test writes to a real keychain.
	next.cursor = next.listLength() - 1
	next = setupKey(t, next, enterKey)
	if next.stage != stageDone || next.outcome.Result.Secret != "new-key" {
		t.Fatalf("stage = %d:\n%s", next.stage, stripANSI(next.View()))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if text := string(data); strings.Contains(text, "new-key") || !strings.Contains(text, `"temperature": 0.3`) || !strings.Contains(text, `"api_key_env": "OLD_KEY"`) {
		t.Fatalf("file:\n%s", text)
	}
}

func TestSetupFieldsTakeAPaste(t *testing.T) {
	m := newTestModel(t)
	hosted := customForm(t, gateway(t, "", http.StatusOK))
	m.providerSetup = &hosted
	useClipboard(t, "sk-pasted")
	m, cmd := send(t, m, mouse(5, 5, tea.MouseButtonRight, tea.MouseActionPress))
	m, _ = send(t, m, cmd())
	if got := m.providerSetup.input.Value(); got != "sk-pasted" {
		t.Fatalf("right-click pasted %q", got)
	}
	if m.input.Value() != "" {
		t.Fatal("a key pasted into setup must not reach the prompt")
	}
}

func TestMatchNames(t *testing.T) {
	names := []string{"gpt-5-mini", "claude-opus", "openai/gpt-5"}
	for query, want := range map[string]int{"": 3, "gpt 5": 2, "opus": 1, "cldops": 1, "zzz": 0} {
		if got := matchNames(query, names); len(got) != want {
			t.Errorf("matchNames(%q) = %v, want %d", query, got, want)
		}
	}
	p := newPicker("t", []pickerItem{{title: "alpha", desc: "the quick brown fox"}, {title: "tqb"}}, nil)
	p.query = "tqb"
	if p.filter(); len(p.matches) != 1 {
		t.Errorf("scattered letters in a description matched: %v", p.matches)
	}
}
