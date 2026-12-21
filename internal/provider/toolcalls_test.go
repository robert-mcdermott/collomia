package provider

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func openAIStream(t *testing.T, deltas ...string) Response {
	t.Helper()
	var stream strings.Builder
	for _, delta := range deltas {
		fmt.Fprintf(&stream, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[%s]}}]}\n\n", delta)
	}
	stream.WriteString("data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\ndata: [DONE]\n\n")
	response, err := parseOpenAIStream(strings.NewReader(stream.String()), func(Delta) {})
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func TestStreamedCallsAreToldApart(t *testing.T) {
	names := func(r Response) (out []string) {
		for _, call := range r.ToolCalls {
			out = append(out, call.Name+string(call.Arguments))
		}
		return out
	}
	for name, test := range map[string]struct {
		deltas []string
		want   []string
	}{
		"one index for every call": {[]string{
			`{"index":0,"id":"a","function":{"name":"read_file","arguments":"{\"path\":\"x\"}"}}`,
			`{"index":0,"id":"b","function":{"name":"list_files","arguments":"{}"}}`},
			[]string{`read_file{"path":"x"}`, `list_files{}`}},
		"the same tool twice, one index": {[]string{
			`{"index":0,"id":"a","function":{"name":"read_file","arguments":"{\"path\":\"x\"}"}}`,
			`{"index":0,"id":"b","function":{"name":"read_file","arguments":"{\"path\":\"y\"}"}}`},
			[]string{`read_file{"path":"x"}`, `read_file{"path":"y"}`}},
		"a new identifier with every fragment": {[]string{
			`{"index":0,"id":"a","function":{"name":"read_file","arguments":"{\"pa"}}`,
			`{"index":0,"id":"b","function":{"arguments":"th\":\"x\"}"}}`},
			[]string{`read_file{"path":"x"}`}},
		"the name with every fragment": {[]string{
			`{"index":0,"id":"a","function":{"name":"read_file","arguments":"{\"pa"}}`,
			`{"index":0,"id":"a","function":{"name":"read_file","arguments":"th\":\"x\"}"}}`},
			[]string{`read_file{"path":"x"}`}},
		"a name in two pieces": {[]string{
			`{"index":0,"id":"a","function":{"name":"read_"}}`, `{"index":0,"function":{"name":"file","arguments":"{}"}}`},
			[]string{`read_file{}`}},
		"interleaved": {[]string{
			`{"index":1,"id":"b","function":{"name":"list_files","arguments":"{"}}`,
			`{"index":0,"id":"a","function":{"name":"read_file","arguments":"{"}}`,
			`{"index":1,"function":{"arguments":"}"}}`, `{"index":0,"function":{"arguments":"}"}}`},
			[]string{`read_file{}`, `list_files{}`}},
	} {
		if got := names(openAIStream(t, test.deltas...)); fmt.Sprint(got) != fmt.Sprint(test.want) {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
	first := openAIStream(t, `{"index":0,"function":{"name":"list_files","arguments":"{}"}}`)
	second := openAIStream(t, `{"index":0,"function":{"name":"list_files","arguments":"{}"}}`)
	if a, b := first.ToolCalls[0].ID, second.ToolCalls[0].ID; a == "" || a == b {
		t.Errorf("calls of two responses are both named %q", a)
	}
}

func TestUnreadableArgumentsKeepTheCall(t *testing.T) {
	const broken = `{"path":"a.txt","content":"cut sho`
	quoted, _ := json.Marshal(broken)
	partial, _ := json.Marshal(map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "input_json_delta", "partial_json": broken}})
	bedrockDelta, _ := json.Marshal(map[string]any{"contentBlockIndex": 0, "delta": map[string]any{"toolUse": map[string]any{"input": broken}}})
	for name, parse := range map[string]func() (Response, error){
		"OpenAI stream": func() (Response, error) {
			return parseOpenAIStream(strings.NewReader(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c","function":{"name":"write_file","arguments":`+string(quoted)+`}}]},"finish_reason":"tool_calls"}]}`+"\n\n"), nil)
		},
		"OpenAI": func() (Response, error) {
			return parseOpenAINonStream(strings.NewReader(`{"choices":[{"message":{"tool_calls":[{"id":"c","function":{"name":"write_file","arguments":`+string(quoted)+`}}]},"finish_reason":"tool_calls"}]}`), nil)
		},
		"Responses": func() (Response, error) {
			return parseResponsesResponse(strings.NewReader(`{"status":"completed","output":[{"type":"function_call","call_id":"c","name":"write_file","arguments":`+string(quoted)+`}]}`), "fixture", nil)
		},
		"Anthropic stream": func() (Response, error) {
			return parseAnthropicStream(strings.NewReader("data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"tool_use\",\"id\":\"c\",\"name\":\"write_file\",\"input\":{}}}\n\ndata: "+string(partial)+"\n\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"tool_use\"}}\n\n"), nil)
		},
		"Bedrock stream": func() (Response, error) {
			return parseBedrockStream(bytes.NewReader(bedrockEventStream(t,
				bedrockEvent{"contentBlockStart", `{"contentBlockIndex":0,"start":{"toolUse":{"toolUseId":"c","name":"write_file"}}}`},
				bedrockEvent{"contentBlockDelta", string(bedrockDelta)}, bedrockEvent{"messageStop", `{"stopReason":"tool_use"}`})), "fixture", "", nil)
		},
	} {
		response, err := parse()
		if err != nil || len(response.ToolCalls) != 1 {
			t.Errorf("%s: %+v %v", name, response, err)
			continue
		}
		call := response.ToolCalls[0]
		if call.ID != "c" || call.Name != "write_file" || string(call.Arguments) != "{}" || !strings.Contains(call.ArgumentError, "cut sho") {
			t.Errorf("%s: %+v", name, call)
		}
	}
}

type brokenPipe struct{ r io.Reader }

func (b brokenPipe) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err == io.EOF {
		err = &net.OpError{Op: "read", Err: errors.New("connection reset by peer")}
	}
	return n, err
}

func TestWhichFailuresPass(t *testing.T) {
	_, cut := parseOpenAIStream(brokenPipe{strings.NewReader("data: {\"choices\":[{\"delta\":{\"content\":\"half\"}}]}\n\n")}, nil)
	_, busy := parseOpenAIStream(strings.NewReader("data: {\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}\n\n"), nil)
	_, garbled := parseOpenAIStream(strings.NewReader("data: {not json\n\n"), nil)
	for name, test := range map[string]struct {
		err  error
		want bool
	}{
		"connection lost mid-reply": {protocolError("p", "chat", cut), true},
		"overloaded mid-reply":      {protocolError("p", "chat", busy), true},
		"not understood":            {protocolError("p", "chat", garbled), false},
		"rate limit":                {&Error{Kind: ErrorRateLimit, Message: "Too many requests"}, true},
		"spent quota":               {&Error{Kind: ErrorRateLimit, Message: "You exceeded your current quota, please check your plan and billing details."}, false},
		"wrong key":                 {&Error{Kind: ErrorAuthentication}, false},
		"cancelled":                 {&Error{Kind: ErrorCancelled, Err: ErrStreamInterrupted}, false},
		"no error":                  {nil, false},
	} {
		if got := Transient(test.err); got != test.want {
			t.Errorf("%s: %v, want %v (%v)", name, got, test.want, test.err)
		}
	}
	for message, want := range map[string]bool{
		"This model's maximum context length is 8192 tokens.":                            true,
		"prompt is too long: 210000 tokens > 200000 maximum":                             true,
		"the request exceeds the available context size, try increasing it":              true,
		"Invalid value for 'temperature'":                                                false,
		"max_tokens: 64000 > 8192, which is the maximum allowed number of output tokens": false,
	} {
		if got := ContextTooLong(&Error{Kind: ErrorInvalidRequest, StatusCode: 400, Message: message}); got != want {
			t.Errorf("%q: %v, want %v", message, got, want)
		}
	}
	if ContextTooLong(&Error{Kind: ErrorRateLimit, Message: "context length"}) {
		t.Error("a rate limit was taken for a length limit")
	}
	for value, want := range map[string]time.Duration{"2": 2 * time.Second, "0.5": 500 * time.Millisecond, " 1.25 ": 1250 * time.Millisecond, "soon": 0, "-3": 0, "": 0} {
		if got := parseRetryAfter(value); got != want {
			t.Errorf("Retry-After %q: %v, want %v", value, got, want)
		}
	}
}
