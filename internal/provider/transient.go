package provider

import (
	"errors"
	"net"
	"strings"
)

// ErrStreamInterrupted reports a response that stopped arriving before the
// provider said it was complete.
var ErrStreamInterrupted = errors.New("the provider's response stopped before it was complete")

// ErrContextTooLong reports a request the provider refused because the
// conversation does not fit the model.
var ErrContextTooLong = errors.New("the conversation is too long for this model")

// Interrupted reports a response whose stream ended without a completion
// status, as opposed to one the provider itself called incomplete.
func (r Response) Interrupted() bool {
	return r.Stop == "incomplete" && r.StopDetail == ""
}

// Transient reports a failure that may well be gone if the same request is
// sent again a little later: the provider is overloaded, limiting the rate,
// or the connection was lost. It is a separate question from Error.Retryable,
// which says whether an adapter may replay a request on its own; by the time
// a stream fails, part of its reply may already be on screen, and only the
// caller can start it over cleanly.
func Transient(err error) bool {
	if err == nil {
		return false
	}
	failure, ok := AsError(err)
	if ok && failure.Kind == ErrorCancelled {
		return false
	}
	if errors.Is(err, ErrStreamInterrupted) || errors.Is(err, errStreamIdleTimeout) {
		return true
	}
	if !ok {
		return false
	}
	switch failure.Kind {
	case ErrorUnavailable, ErrorTimeout:
		return true
	case ErrorRateLimit:
		return !spentAllowance(failure.Message)
	}
	return false
}

// spentAllowance recognizes a refusal that waiting a minute will not lift.
// Providers send these with the same status as an ordinary rate limit.
func spentAllowance(message string) bool {
	message = strings.ToLower(message)
	for _, sign := range []string{"quota", "billing", "credit", "usage limit", "spending limit", "upgrade"} {
		if strings.Contains(message, sign) {
			return true
		}
	}
	return false
}

// Unreachable reports that no connection could be made at all: nothing is
// listening at the address, or the address has no host. A program that was
// never started looks like this, and so does a lost network.
func Unreachable(err error) bool {
	var dns *net.DNSError
	var op *net.OpError
	return errors.As(err, &dns) || (errors.As(err, &op) && op.Op == "dial")
}

// ContextTooLong reports a request refused for its length. There is no common
// status or code for it, so the wording is what there is to go by.
func ContextTooLong(err error) bool {
	if errors.Is(err, ErrContextTooLong) {
		return true
	}
	failure, ok := AsError(err)
	if !ok || (failure.Kind != ErrorInvalidRequest && failure.Kind != ErrorProtocol && failure.Kind != ErrorUnknown && failure.Kind != ErrorUnavailable) {
		return false
	}
	if failure.StatusCode == 413 {
		return true
	}
	message := strings.ToLower(failure.Message)
	for _, sign := range []string{
		"context length", "context_length", "context window", "context size", "maximum context",
		"prompt is too long", "input is too long", "too many tokens", "too many input tokens",
		"exceeds the maximum number of tokens", "exceed_context_size", "input token count",
		"reduce the length of the messages", "request too large",
	} {
		if strings.Contains(message, sign) {
			return true
		}
	}
	return false
}
