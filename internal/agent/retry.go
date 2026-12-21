package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/provider"
)

// providerRetryDelays are the waits between tries of one request that failed
// for a reason likely to pass. The adapters have already tried three times
// within a couple of seconds by then, so these are longer: together they
// outlast the usual overload or a network that drops for a minute, and work
// that has been going for an hour is not lost to it.
var providerRetryDelays = []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second, 60 * time.Second}

// longestProviderWait is the most a provider may ask for before it is better
// to stop and say so than to sit there.
const longestProviderWait = 5 * time.Minute

// turnRecovery remembers what one turn has already done to get past provider
// failures. Retries are counted in a row; shortening the context is allowed
// once until a request succeeds again.
type turnRecovery struct {
	retries   int
	answered  bool
	shortened bool
}

func (r *turnRecovery) succeeded() {
	r.retries, r.answered, r.shortened = 0, true, false
}

// retryProvider decides whether a failed request is sent again and, if so,
// waits first. partial says that some of the failed reply was already shown.
// It returns false when the failure should end the turn, which includes being
// cancelled while waiting.
func (a *Agent) retryProvider(ctx context.Context, recovery *turnRecovery, failure error, partial bool, send Emit) bool {
	if !provider.Transient(failure) || recovery.retries >= len(providerRetryDelays) {
		return false
	}
	if !recovery.answered && provider.Unreachable(failure) {
		// Nothing has answered since the turn began. That is a server that is
		// not running far more often than one that will be back in a minute,
		// and the person can fix it sooner if told now.
		return false
	}
	a.mu.RLock()
	providerName, onAction, pause := a.providerName, a.onAction, a.pause
	a.mu.RUnlock()
	delay := providerRetryDelays[recovery.retries]
	report := event.ProviderFailure{Name: providerName, Kind: string(provider.ErrorUnavailable)}
	if known, ok := provider.AsError(failure); ok {
		if known.RetryAfter > longestProviderWait {
			return false
		}
		delay = max(delay, known.RetryAfter)
		report.Kind, report.StatusCode, report.RequestID = string(known.Kind), known.StatusCode, known.RequestID
	}
	recovery.retries++
	report.Retryable, report.RetryAfterMS = true, delay.Milliseconds()
	notice := event.New(event.KindWarning)
	notice.Provider = &report
	notice.Text = fmt.Sprintf("%s. Trying again in %s (%d of %d).", retryReason(failure), delay.Round(time.Second), recovery.retries, len(providerRetryDelays))
	if partial {
		notice.Text += " The reply starts over."
	}
	send(notice)
	if onAction != nil {
		onAction("waiting " + delay.Round(time.Second).String() + " to try the provider again")
	}
	if pause == nil {
		pause = pauseFor
	}
	return pause(ctx, delay) == nil
}

// spent adds how often a request was tried to the error that ends the turn.
func (r *turnRecovery) spent(failure error) error {
	if r.retries == 0 {
		return failure
	}
	return fmt.Errorf("%w (tried again %d times)", failure, r.retries)
}

func pauseFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func retryReason(failure error) string {
	known, ok := provider.AsError(failure)
	reason := "The provider is not available"
	switch {
	case errors.Is(failure, provider.ErrStreamInterrupted):
		return "The connection dropped before the reply was complete"
	case ok && known.Kind == provider.ErrorRateLimit:
		reason = "The provider is limiting how often it can be asked"
	case ok && known.Kind == provider.ErrorTimeout:
		reason = "The provider did not answer in time"
	}
	if !ok {
		return reason
	}
	var detail []string
	if known.StatusCode > 0 {
		detail = append(detail, fmt.Sprintf("HTTP %d", known.StatusCode))
	}
	if message := strings.TrimRight(strings.TrimSpace(known.Message), "."); message != "" {
		if short := clipUTF8(message, 160); short != message {
			message = short + "…"
		}
		detail = append(detail, message)
	}
	if len(detail) == 0 {
		return reason
	}
	return reason + " (" + strings.Join(detail, ": ") + ")"
}

// answerUnrun answers tool calls that will not be made because the turn ended
// first. Every call in a response needs an answer: providers refuse a
// conversation that has one without, so the next prompt would fail too.
func (a *Agent) answerUnrun(calls []provider.ToolCall) {
	for _, call := range calls {
		a.appendMessage(provider.Message{Role: "tool", ToolCallID: call.ID, ToolFailed: true, Content: "Tool call not run: the turn was stopped first."})
	}
}
