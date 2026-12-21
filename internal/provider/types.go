package provider

import (
	"context"
	"encoding/json"
)

type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
}

type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
	// ArgumentError says why the arguments the model sent could not be read.
	// Arguments is then an empty object, so the conversation stays one a
	// provider accepts, and the call must be answered with this error and not
	// run. It is not saved: a call that was answered needs no second reading.
	ArgumentError string `json:"-"`
}

// ContentPart is an optional typed part attached to a message. Text-only
// callers continue to use Message.Content. Image bytes are deliberately not
// serialized into durable session JSONL: AttachmentID and the integrity
// metadata are persisted, while the session attachment store resolves Data
// immediately before a provider request.
type ContentPart struct {
	Type         string `json:"type"`
	Text         string `json:"text,omitempty"`
	AttachmentID string `json:"attachment_id,omitempty"`
	Name         string `json:"name,omitempty"`
	MediaType    string `json:"media_type,omitempty"`
	Size         int    `json:"size,omitempty"`
	SHA256       string `json:"sha256,omitempty"`
	Data         []byte `json:"-"`
}

const (
	ContentText  = "text"
	ContentImage = "image"
)

type Message struct {
	Role       string        `json:"role"`
	Content    string        `json:"content,omitempty"`
	Parts      []ContentPart `json:"parts,omitempty"`
	ToolCalls  []ToolCall    `json:"tool_calls,omitempty"`
	ToolCallID string        `json:"tool_call_id,omitempty"`
	// ToolFailed marks the result of a tool call that failed, for providers
	// that have a field for it. The others learn it from the text.
	ToolFailed bool `json:"tool_failed,omitempty"`
	// Reasoning is the readable thinking the provider streamed for this
	// assistant message, kept so a reopened session can show it. It is
	// display text only: no adapter sends it back, and it carries no
	// provider-bound signature or opaque state.
	Reasoning string `json:"reasoning,omitempty"`
	// ReasoningState is the provider-bound reasoning an adapter replays to
	// the endpoint that issued it (see ReasoningState). Never rendered.
	ReasoningState *ReasoningState `json:"reasoning_state,omitempty"`
	// Context holds facts about the moment a user message was sent: the
	// date, the folder, the platform, the autonomy level. The agent places
	// it ahead of Content when it builds a request and clears this field, so
	// no adapter sees it. It is model context, not something the user said,
	// and is not displayed. Stored with the message so every later request
	// repeats it byte for byte.
	Context string `json:"context,omitempty"`
	// Pinned marks a runtime-authored snapshot of the session's pinned state
	// (the live plan), recorded into the conversation for providers whose
	// reasoning is bound to the exact conversation prefix. It is model
	// context, not something the user said, and is not displayed as such.
	Pinned bool `json:"pinned,omitempty"`
	// Volatile marks a message the caller regenerates for every request
	// rather than retaining in the conversation. Adapters with explicit
	// prompt caching must not place a cache breakpoint at or after one: the
	// cached prefix would differ on every request and never be read back.
	//
	// Deliberately not serialized. A volatile message is by definition not
	// part of the durable conversation, so a persisted copy would be a stale
	// duplicate of state the caller rebuilds anyway.
	Volatile bool `json:"-"`
}

// HasImages reports whether a request carries any typed image content.
func (m Message) HasImages() bool {
	for _, part := range m.Parts {
		if part.Type == ContentImage {
			return true
		}
	}
	return false
}

type Request struct {
	Model       string
	System      string
	Messages    []Message
	Tools       []ToolDefinition
	MaxTokens   int
	Temperature *float64
	// ReasoningEffort is opt-in. An empty value must not alter the provider
	// request, preserving compatibility with models that have no such control.
	ReasoningEffort string
}

type Usage struct {
	// InputTokens is every prompt token the request consumed, including any
	// served from or written to the provider cache.
	//
	// Adapters must normalize to this. Providers do not agree: OpenAI's
	// prompt_tokens already includes cached tokens, while Anthropic reports
	// input_tokens net of both cache counters, so passing the raw number
	// through would make the context gauge collapse the moment a cache went
	// warm and would price most of the prompt at zero.
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	// CachedTokens counts prompt tokens served from the provider cache
	// (a subset of InputTokens), when the provider reports it.
	CachedTokens int `json:"cached_tokens,omitempty"`
	// CacheWriteTokens counts prompt tokens written to the provider cache
	// (also a subset of InputTokens), when the provider reports it. Writes
	// are billed above the ordinary input rate, so they are tracked
	// separately rather than folded into CachedTokens.
	CacheWriteTokens int `json:"cache_write_tokens,omitempty"`
	// ReasoningTokens counts hidden reasoning output, when reported.
	ReasoningTokens int `json:"reasoning_tokens,omitempty"`
	// CostUSD is an estimate derived only from user-configured pricing.
	CostUSD float64 `json:"cost_usd,omitempty"`
	// CostAvailable distinguishes a genuine zero-cost estimate from absent
	// pricing or absent usage.
	CostAvailable bool `json:"cost_available,omitempty"`
	// CostEstimated is true for Collomia-calculated costs rather than an
	// authoritative charge returned by a provider.
	CostEstimated bool `json:"cost_estimated,omitempty"`
}

type Response struct {
	Content   string
	ToolCalls []ToolCall
	// ReasoningState is set by adapters that return signed reasoning, for
	// the caller to keep on the assistant message it belongs to.
	ReasoningState *ReasoningState
	Usage          Usage
	Stop           string
	// StopDetail retains an explicit incomplete reason, independently of text.
	StopDetail string
	Refused    bool
}

// ToolCallDelta is the provider-neutral streaming representation of a tool
// request. Arguments is an incremental JSON fragment, not necessarily a valid
// document until Done is true. Index preserves provider ordering when several
// tool calls are emitted in parallel.
type ToolCallDelta struct {
	Index     int
	ID        string
	Name      string
	Arguments string
	Done      bool
}

// Delta is one normalized provider stream event. Adapters populate only the
// fields represented by the upstream event. Usage is a complete snapshot, not
// an increment, so consumers can replace a displayed counter without guessing.
type Delta struct {
	Text      string
	Reasoning string
	Warning   string
	// OutputCeiling accompanies a warning that the provider rejected max_tokens
	// and stated the largest it accepts, so a caller can offer to save it rather
	// than parse the warning's words.
	OutputCeiling int
	ToolCall      *ToolCallDelta
	Usage         *Usage
}

type Client interface {
	Chat(ctx context.Context, req Request, onDelta func(Delta)) (Response, error)
	Name() string
}

// ModelInfo describes one model a provider reports as available.
type ModelInfo struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name,omitempty"`
	// Capabilities describes Collomia's effective adapter support for this
	// model. Catalog APIs that do not publish per-model metadata inherit the
	// adapter declaration and retain unknown model-dependent facts.
	Capabilities Capabilities `json:"capabilities"`
	// Limits are this model's own context and output ceilings where the
	// catalog published them. Most do not, and the zero value says so rather
	// than carrying a number the endpoint never stated.
	Limits Limits `json:"limits,omitzero"`
	// Reasoning is this model's own effort support where the catalog
	// published it. The zero value means unknown, not unsupported.
	Reasoning ReasoningSupport `json:"reasoning,omitzero"`
}

// ModelLister is an optional Client capability: providers whose APIs expose
// a model catalog implement it so the UI can offer live discovery.
type ModelLister interface {
	ListModels(ctx context.Context) ([]ModelInfo, error)
}
