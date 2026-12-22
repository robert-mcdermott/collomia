//go:build !windows

package webterminal

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestPTYProcessStopsOnContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	proc, err := startPTY(ctx, processSpec{
		Executable: "/bin/sh",
		Args:       []string{"-c", "trap 'exit 0' TERM; while :; do sleep 30; done"},
		Dir:        t.TempDir(),
		Cols:       80,
		Rows:       24,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitDone := make(chan error, 1)
	go func() {
		_, err := proc.Wait()
		waitDone <- err
	}()
	cancel()
	select {
	case <-waitDone:
		_ = proc.Close()
	case <-time.After(3 * time.Second):
		_ = proc.Close()
		t.Fatal("PTY process survived context cancellation")
	}
}

// lastWords is a program that prints more than once after it is told to stop.
// Collomia does: it restores the terminal, then says how to carry on.
var lastWords = []string{"-c", "trap 'echo restored; sleep 0.3; echo goodbye; exit 0' TERM; echo ready; while :; do sleep 1; done"}

func TestPTYProcessStopsWithOutputNobodyReads(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	proc, err := startPTY(ctx, processSpec{Executable: "/bin/sh", Args: lastWords, Dir: t.TempDir(), Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	defer proc.Close()
	if line, err := bufio.NewReader(proc).ReadString('\n'); err != nil || !strings.Contains(line, "ready") {
		t.Fatalf("PTY did not become ready: line=%q err=%v", line, err)
	}
	waitDone := make(chan struct{})
	go func() { _, _ = proc.Wait(); close(waitDone) }()
	cancel()
	select {
	case <-waitDone:
	case <-time.After(10 * time.Second):
		t.Fatal("the process cannot exit while its last output is unread")
	}
}

func TestClosingTheBrowserEndsTheTerminal(t *testing.T) {
	h := newServerHarness(t)
	h.server.start = startPTY
	h.server.spec = processSpec{Executable: "/bin/sh", Args: lastWords, Dir: t.TempDir(), Cols: 80, Rows: 24}
	conn, _, err := h.dial(h.httpServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	authenticate(t, conn, "test-token")
	for seen := ""; !strings.Contains(seen, "ready"); {
		_, data, err := conn.Read(t.Context())
		if err != nil {
			t.Fatalf("after %q: %v", seen, err)
		}
		seen += string(data)
	}
	_ = conn.CloseNow()
	select {
	case <-h.server.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the terminal outlived the browser")
	}
}

func TestPTYProcessForwardsInterruptSignal(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	proc, err := startPTY(ctx, processSpec{
		Executable: os.Args[0],
		Args:       []string{"-test.run=^TestPTYSignalHelper$"},
		Dir:        t.TempDir(),
		Env:        append(os.Environ(), "COLLO_WEB_SIGNAL_HELPER=1"),
		Cols:       80,
		Rows:       24,
	})
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(proc).ReadString('\n')
	if err != nil || !strings.Contains(line, "ready") {
		_ = proc.Close()
		t.Fatalf("PTY did not become ready: line=%q err=%v", line, err)
	}
	cancel(&terminationCause{signal: syscall.SIGINT})
	waitDone := make(chan int, 1)
	go func() {
		code, _ := proc.Wait()
		waitDone <- code
	}()
	select {
	case code := <-waitDone:
		_ = proc.Close()
		if code != 42 {
			t.Fatalf("SIGINT was not forwarded to the PTY group: exit=%d", code)
		}
	case <-time.After(3 * time.Second):
		_ = proc.Close()
		t.Fatal("PTY process did not handle forwarded SIGINT")
	}
}

func TestPTYSignalHelper(t *testing.T) {
	if os.Getenv("COLLO_WEB_SIGNAL_HELPER") != "1" {
		return
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	fmt.Println("ready")
	received := <-signals
	if received == os.Interrupt {
		os.Exit(42)
	}
	os.Exit(43)
}
