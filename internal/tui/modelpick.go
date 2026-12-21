package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/robert-mcdermott/collomia/internal/app"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/setup"
)

// Choosing a model in a session: /model, and the model badge.

// savedModels are the models a provider's configuration names, its own first.
func savedModels(p appconfig.Provider) []string {
	var names []string
	for id := range p.Models {
		if id != p.Model {
			names = append(names, id)
		}
	}
	sort.Strings(names)
	if p.Model != "" {
		names = append([]string{p.Model}, names...)
	}
	return names
}

// Rows of the model picker that are not a model.
const (
	pickMoreModels  = "more models:"
	pickAddProvider = "add provider"
)

// openModelPicker lists every configured model of every provider, so that one
// choice is enough, and asks a provider for its full list only when told to.
func (m *Model) openModelPicker() {
	currentProvider, currentModel := m.runtime.Agent.Selection()
	defaultProvider, _, defaultModel, _ := m.runtime.Config.Selected(m.runtime.Config.DefaultProvider, "")
	var items, more []pickerItem
	selected := 0
	for _, name := range m.runtime.Config.ProviderNames() {
		p := m.runtime.Config.Providers[name]
		models := savedModels(p)
		if name == currentProvider && !slices.Contains(models, currentModel) {
			models = append(models, currentModel)
		}
		for _, model := range models {
			var notes []string
			if name == currentProvider && model == currentModel {
				selected = len(items)
				notes = append(notes, "in use")
			}
			if name == defaultProvider && model == defaultModel {
				notes = append(notes, "default")
			}
			if limits := app.ProviderForModel(p, model, provider.Limits{}); limits.Context > 0 {
				notes = append(notes, "context "+compactTokens(limits.Context))
			}
			items = append(items, pickerItem{id: name + "/" + model, title: name + "/" + model, desc: strings.Join(notes, " · ")})
		}
		if caps, err := provider.CapabilitiesFor(p.Type, p.Model, p.Context); err == nil && caps.ModelDiscovery != provider.CapabilityUnsupported {
			more = append(more, pickerItem{id: pickMoreModels + name, title: "More models on " + name + "…", desc: "ask it what it offers"})
		}
	}
	items = append(items, more...)
	items = append(items, pickerItem{id: pickAddProvider, title: "Add or change a provider…", desc: "same as /providers"})
	m.picker = newPicker("Choose a model", items, func(m *Model, item pickerItem) tea.Cmd {
		if item.id == pickAddProvider {
			return m.openProviderSetup(nil)
		}
		if name, ok := strings.CutPrefix(item.id, pickMoreModels); ok {
			return m.listModels(name)
		}
		name, model, _ := strings.Cut(item.id, "/")
		return m.useModel(name, model)
	})
	m.picker.sel = selected
	m.layout()
	m.refresh()
}

// listModels asks a provider for its models and opens them when they arrive.
func (m *Model) listModels(name string) tea.Cmd {
	runtime := m.runtime
	return tea.Batch(m.flash("asking "+name+" for its models…"), func() tea.Msg {
		models, err := runtime.ListModels(context.Background(), name)
		return modelListMsg{provider: name, models: models, err: err}
	})
}

// modelListMsg carries a provider's model catalog. used is set when the list
// was asked for only to check a model that is already in use.
type modelListMsg struct {
	provider string
	models   []provider.ModelInfo
	err      error
	used     string
}

func (m *Model) showModels(msg modelListMsg) {
	if msg.used != "" {
		m.checkUsedModel(msg)
		return
	}
	if msg.err != nil {
		m.addError(fmt.Errorf("%s did not list its models. %s", msg.provider, m.diagnosis(msg.provider, "", msg.err)))
		m.refresh()
		return
	}
	if len(msg.models) == 0 {
		m.addSystem(msg.provider + " has no models to list. /model " + msg.provider + "/<model> uses one by name.")
		m.refresh()
		return
	}
	if m.modalActive() || m.picker != nil {
		// Something else was opened meanwhile. It is not worth interrupting.
		return
	}
	currentProvider, currentModel := m.runtime.Agent.Selection()
	sort.SliceStable(msg.models, func(i, j int) bool {
		return !setup.LooksLikeEmbeddingModel(msg.models[i].ID) && setup.LooksLikeEmbeddingModel(msg.models[j].ID)
	})
	items := make([]pickerItem, 0, len(msg.models))
	selected := 0
	for i, info := range msg.models {
		var notes []string
		if msg.provider == currentProvider && info.ID == currentModel {
			selected = i
			notes = append(notes, "in use")
		}
		if info.DisplayName != "" && info.DisplayName != info.ID {
			notes = append(notes, info.DisplayName)
		}
		if note := modelNote(info); note != "" {
			notes = append(notes, note)
		}
		items = append(items, pickerItem{id: info.ID, title: info.ID, desc: strings.Join(notes, " · ")})
	}
	m.picker = newPicker("Choose a model on "+msg.provider, items, func(m *Model, item pickerItem) tea.Cmd {
		return m.useModel(msg.provider, item.id)
	})
	m.picker.sel = selected
	m.layout()
	m.refresh()
}

// useModel switches the session's model.
func (m *Model) useModel(name, model string) tea.Cmd {
	if err := m.runtime.Select(name, model); err != nil {
		m.addError(err)
		m.refresh()
		return nil
	}
	name, model = m.runtime.Agent.Selection()
	defaultProvider, _, defaultModel, _ := m.runtime.Config.Selected(m.runtime.Config.DefaultProvider, "")
	if name == defaultProvider && model == defaultModel {
		m.addSystem(fmt.Sprintf("Switched to %s/%s, your default.", name, model))
	} else {
		m.addSystem(fmt.Sprintf("Switched to %s/%s for this session. /model save makes it the default.", name, model))
	}
	m.refresh()
	return nil
}

// modelCommand is /model with an argument.
func (m *Model) modelCommand(args []string) tea.Cmd {
	if len(args) == 1 && args[0] == "save" {
		return m.saveModel()
	}
	name, model := m.resolveModel(strings.Join(args, " "))
	cmd := m.useModel(name, model)
	active, used := m.runtime.Agent.Selection()
	if model == "" || slices.Contains(savedModels(m.runtime.Config.Providers[active]), used) {
		return cmd
	}
	// The name was typed. A model that does not exist would otherwise be
	// found out only by the next prompt failing.
	runtime := m.runtime
	return tea.Batch(cmd, func() tea.Msg {
		models, err := runtime.ListModels(context.Background(), active)
		return modelListMsg{provider: active, models: models, err: err, used: used}
	})
}

// resolveModel reads what was typed after /model: a provider, a model on the
// current provider, provider/model, or a saved model of another provider.
func (m *Model) resolveModel(text string) (name, model string) {
	providers := m.runtime.Config.Providers
	if _, ok := providers[text]; ok {
		return text, ""
	}
	if prefix, rest, ok := strings.Cut(text, "/"); ok {
		if _, exists := providers[prefix]; exists {
			return prefix, rest
		}
	}
	current, _ := m.runtime.Agent.Selection()
	if slices.Contains(savedModels(providers[current]), text) {
		return current, text
	}
	var owners []string
	for _, other := range m.runtime.Config.ProviderNames() {
		if slices.Contains(savedModels(providers[other]), text) {
			owners = append(owners, other)
		}
	}
	if len(owners) == 1 {
		return owners[0], text
	}
	return current, text
}

// checkUsedModel says so when a model typed by hand is not one the provider
// lists. The choice stands: a list may be incomplete.
func (m *Model) checkUsedModel(msg modelListMsg) {
	if active, used := m.runtime.Agent.Selection(); active != msg.provider || used != msg.used || msg.err != nil || len(msg.models) == 0 {
		return
	}
	ids := setup.ModelIDs(msg.models)
	if slices.Contains(ids, msg.used) {
		return
	}
	text := fmt.Sprintf("%s does not list a model called %s, so the next prompt may fail.", msg.provider, msg.used)
	if near := matchNames(msg.used, ids); len(near) > 0 {
		var names []string
		for _, at := range near[:min(4, len(near))] {
			names = append(names, ids[at])
		}
		text += " It does list " + strings.Join(names, ", ") + "."
	}
	m.addSystem(text + " /model picks from the list.")
	m.refresh()
}

// saveModel is /model save: the model in use becomes what sessions start with.
func (m *Model) saveModel() tea.Cmd {
	name, model := m.runtime.Agent.Selection()
	return m.startJob("saving the default model", func(ctx context.Context) func(*Model) {
		path, err := setup.GlobalPath()
		if err == nil {
			err = setup.SaveModel(ctx, path, name, model)
		}
		return func(m *Model) {
			if err == nil {
				_, err = m.runtime.ReloadProviders(app.ProviderChange{Name: name, Model: model})
			}
			if err != nil {
				m.addError(fmt.Errorf("save %s/%s as the default: %w", name, model, err))
				return
			}
			text := fmt.Sprintf("New sessions start with %s/%s.", name, model)
			if project := m.runtime.Config.DefaultProvider; project != name {
				text += " Not in this folder, whose own configuration chooses " + project + "."
			}
			m.addSystem(text)
		}
	})
}

// diagnosis explains a provider failure and what to do about it, on a line or
// two.
func (m *Model) diagnosis(name, model string, err error) string {
	d := setup.Diagnose(m.runtime.Config.Providers[name], model, nil, err)
	parts := []string{d.Summary}
	if d.Detail != "" && !strings.Contains(d.Summary, d.Detail) {
		parts = append(parts, strings.TrimRight(truncate(d.Detail, 300), ".")+".")
	}
	if d.Credential {
		return strings.Join(append(parts, "/providers "+name+" changes its key."), " ")
	}
	if len(d.Fixes) > 0 {
		parts = append(parts, d.Fixes[0])
	}
	return strings.Join(parts, " ")
}

// providerAdvice is what to do after a turn that a provider failure ended.
func (m *Model) providerAdvice(err error) string {
	var failure *provider.Error
	if !errors.As(err, &failure) {
		return ""
	}
	name, model := m.runtime.Agent.Selection()
	d := setup.Diagnose(m.runtime.Config.Providers[name], model, nil, err)
	next := "Send “continue” to carry on from here, or use /model to switch."
	switch {
	case d.Credential:
		next = "/providers " + name + " changes its key; then send “continue”."
	case failure.Kind == provider.ErrorNotFound:
		next = "/model picks another model; then send “continue”."
	}
	advice := d.Summary
	if !d.Credential && len(d.Fixes) > 0 && failure.Kind != provider.ErrorRateLimit {
		advice += " " + d.Fixes[0]
	}
	return advice + " " + next
}
