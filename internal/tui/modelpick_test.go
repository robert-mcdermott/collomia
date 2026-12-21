package tui

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/provider"
)

// withProviders gives a test session two providers on local endpoints.
func withProviders(t *testing.T) Model {
	t.Helper()
	m := newTestModel(t)
	url := gateway(t, "", http.StatusOK)
	m.runtime.Config.Providers = map[string]appconfig.Provider{
		"local": {Type: "openai-compatible", BaseURL: url, Model: "alpha-large", Context: 100000, MaxTokens: 1000,
			Models: map[string]appconfig.ModelSettings{"alpha-small": {Context: 32000}}},
		"other": {Type: "openai-compatible", BaseURL: url, Model: "beta-large", Context: 100000, MaxTokens: 1000},
	}
	m.runtime.Config.DefaultProvider, m.runtime.Config.DefaultModel = "local", "alpha-large"
	if err := m.runtime.Select("local", "alpha-large"); err != nil {
		t.Fatal(err)
	}
	return m
}

func pickerTitles(m Model) []string {
	var titles []string
	for _, item := range m.picker.matches {
		titles = append(titles, item.title)
	}
	return titles
}

func TestModelPickerOffersSavedModelsDirectly(t *testing.T) {
	m := withProviders(t)
	if err := m.runtime.Select("other", ""); err != nil {
		t.Fatal(err)
	}
	m.openModelPicker()
	want := []string{"local/alpha-large", "local/alpha-small", "other/beta-large", "More models on local…", "More models on other…", "Add or change a provider…"}
	if got := pickerTitles(m); !slices.Equal(got, want) {
		t.Fatalf("rows = %q", got)
	}
	if m.picker.matches[m.picker.sel].title != "other/beta-large" {
		t.Fatal("the picker should open on the model in use")
	}
	if view := stripANSI(m.renderPicker()); !strings.Contains(view, "in use") || !strings.Contains(view, "default · context 100K") {
		t.Fatalf("picker:\n%s", view)
	}
	m = press(t, m, tea.KeyUp)
	m = press(t, m, tea.KeyEnter)
	if name, model := m.runtime.Agent.Selection(); name != "local" || model != "alpha-small" {
		t.Fatalf("selected %s/%s", name, model)
	}
	if !strings.Contains(lastBlock(m).content, "for this session") {
		t.Fatalf("message = %q", lastBlock(m).content)
	}
}

func TestModelPickerListsMoreOnlyWhenAsked(t *testing.T) {
	m := withProviders(t)
	m, _ = send(t, m, (&m).listModelsNow("other"))
	if m.picker == nil || !slices.Contains(pickerTitles(m), "alpha-small") {
		t.Fatal("the provider's models did not open")
	}
	if titles := pickerTitles(m); titles[len(titles)-1] != "nomic-embed-text" {
		t.Fatalf("models that cannot chat go last: %q", titles)
	}
	m.picker = nil
	m, _ = send(t, m, modelListMsg{provider: "other", err: &provider.Error{Kind: provider.ErrorAuthentication, StatusCode: 401, Message: "bad key"}})
	if text := lastBlock(m).content; !strings.Contains(text, "rejected the credential") || !strings.Contains(text, "/providers other") {
		t.Fatalf("failure = %q", text)
	}
}

func (m *Model) listModelsNow(name string) tea.Msg {
	batch := m.listModels(name)().(tea.BatchMsg)
	return batch[len(batch)-1]()
}

func TestModelCommandReadsWhatWasTyped(t *testing.T) {
	m := withProviders(t)
	for typed, want := range map[string]string{
		"other":             "other/",
		"local/anything":    "local/anything",
		"alpha-small":       "local/alpha-small",
		"beta-large":        "other/beta-large",
		"vendor/some-model": "local/vendor/some-model",
	} {
		if name, model := m.resolveModel(typed); name+"/"+model != want {
			t.Errorf("/model %s = %s/%s, want %s", typed, name, model, want)
		}
	}
}

func TestModelCommandWarnsAboutAnUnknownModel(t *testing.T) {
	m := withProviders(t)
	cmd := m.modelCommand([]string{"alfa-large"})
	if cmd == nil {
		t.Fatal("a typed model should be checked")
	}
	m, _ = send(t, m, cmd())
	if text := lastBlock(m).content; !strings.Contains(text, "does not list a model called alfa-large") {
		t.Fatalf("message = %q", text)
	}
	before := len(m.blocks)
	if cmd := m.modelCommand([]string{"alpha-small"}); cmd != nil || len(m.blocks) != before+1 {
		t.Fatal("a saved model needs no check")
	}
}

func TestModelSaveMakesItTheDefault(t *testing.T) {
	m := withProviders(t)
	path, err := appconfig.GlobalPath()
	if err != nil {
		t.Fatal(err)
	}
	config := `{"default_provider":"local","default_model":"alpha-large","providers":{"local":{"type":"openai-compatible","base_url":"` + m.runtime.Config.Providers["local"].BaseURL + `","model":"alpha-large","context_window":100000,"max_tokens":1000,"temperature":0.2}}}`
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.runtime.Select("local", "beta-large"); err != nil {
		t.Fatal(err)
	}
	m, _ = send(t, m, m.modelCommand([]string{"save"})().(tea.BatchMsg)[0]())
	if m.busy {
		t.Fatal("the job did not finish")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved appconfig.Config
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.DefaultModel != "beta-large" || saved.Providers["local"].Model != "beta-large" || saved.Providers["local"].Temperature == nil {
		t.Fatalf("file:\n%s", data)
	}
	if text := lastBlock(m).content; !strings.Contains(text, "New sessions start with local/beta-large") {
		t.Fatalf("message = %q", text)
	}
}

func TestProviderFailureSaysWhatToDo(t *testing.T) {
	m := withProviders(t)
	for kind, want := range map[provider.ErrorKind]string{
		provider.ErrorAuthentication: "/providers local changes its key",
		provider.ErrorNotFound:       "/model picks another model",
		provider.ErrorUnavailable:    "Send “continue”",
	} {
		if got := m.providerAdvice(&provider.Error{Kind: kind, Message: "x"}); !strings.Contains(got, want) {
			t.Errorf("%s: %q", kind, got)
		}
	}
	if got := m.providerAdvice(os.ErrNotExist); got != "" {
		t.Errorf("advice for something else: %q", got)
	}
}
