package tools

import (
	"fmt"
	"io"
	"unicode/utf8"
)

// outputBuffer retains the beginning and the end of a command's output and
// drops the middle when there is more than fits. The end is where a build or
// a test says what went wrong, and where a server that has been running for
// an hour says what it is doing now.
type outputBuffer struct {
	// head and tail are how many bytes to keep from each end.
	head, tail int
	// onChunk, when set, observes output as it arrives, up to streamLimit
	// bytes.
	onChunk     func(string)
	streamLimit int

	first    []byte
	last     []byte
	written  int
	streamed int
}

// newOutputBuffer keeps limit bytes, more of the beginning than of the end.
func newOutputBuffer(limit int) *outputBuffer {
	return &outputBuffer{head: limit * 3 / 5, tail: limit - limit*3/5}
}

// newRecentBuffer keeps limit bytes, nearly all of them the most recent.
func newRecentBuffer(limit int) *outputBuffer {
	return &outputBuffer{head: limit / 8, tail: limit - limit/8}
}

func (b *outputBuffer) Write(p []byte) (int, error) {
	if b.onChunk != nil {
		if room := b.streamLimit - b.streamed; room > 0 {
			chunk := p[:min(len(p), room)]
			b.onChunk(string(chunk))
			b.streamed += len(chunk)
		}
	}
	n := len(p)
	b.written += n
	if room := b.head - len(b.first); room > 0 {
		take := min(room, len(p))
		b.first = append(b.first, p[:take]...)
		p = p[take:]
	}
	if len(p) >= b.tail {
		b.last = append(b.last[:0], p[len(p)-b.tail:]...)
		return n, nil
	}
	b.last = append(b.last, p...)
	if len(b.last) > 2*b.tail {
		// Moving the end down only now and then keeps many small writes cheap.
		b.last = b.last[:copy(b.last, b.last[len(b.last)-b.tail:])]
	}
	return n, nil
}

// String returns what was kept, saying how much is missing.
func (b *outputBuffer) String() string { return b.since(0) }

// Written is how many bytes have been written in all, kept or not.
func (b *outputBuffer) Written() int { return b.written }

// since returns the kept output that was written after the first n bytes.
func (b *outputBuffer) since(n int) string {
	last := b.last
	if len(last) > b.tail {
		last = last[len(last)-b.tail:]
	}
	lastFrom := b.written - len(last)
	out := ""
	if n < len(b.first) {
		out = string(b.first[n:])
	}
	dropped := lastFrom - max(n, len(b.first))
	if dropped > 0 {
		out = trimPartialRune(out)
		for len(last) > 0 && !utf8.RuneStart(last[0]) {
			last = last[1:]
			dropped++
		}
		out += fmt.Sprintf("\n… output truncated: %d bytes omitted here …\n", dropped)
	} else if n > lastFrom {
		last = last[min(n-lastFrom, len(last)):]
	}
	return out + string(last)
}

// trimPartialRune removes a character cut in half at the end of s.
func trimPartialRune(s string) string {
	for i := 1; i <= min(utf8.UTFMax, len(s)); i++ {
		if utf8.RuneStart(s[len(s)-i]) {
			if !utf8.FullRuneInString(s[len(s)-i:]) {
				return s[:len(s)-i]
			}
			break
		}
	}
	return s
}

var _ io.Writer = (*outputBuffer)(nil)
