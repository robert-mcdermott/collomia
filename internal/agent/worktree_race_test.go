package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// worktreeRepo makes a Git repository with one commit, which is all a
// worktree needs to branch from.
func worktreeRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "file.txt")
	run("commit", "-q", "-m", "base")
	return repo
}

func worktreeAgent(repo string) *Agent {
	return New(Options{ProviderName: "fake", Model: "m", ProviderConfig: appconfig.Provider{MaxTokens: 100}, Workspace: repo, Registry: tools.NewRegistry(), Permissions: permission.New(appconfig.Permissions{Mode: "ask"}, nil)})
}

func gitOutput(t *testing.T, repo string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// Removing a worktree waits for the lock that creating one holds.
//
// Removing the last worktree makes Git delete .git/worktrees, and an add in
// progress has already checked that the directory is there. One writer
// failing while its sibling was being set up hit exactly that, in CI, and
// the healthy writer was reported as blocked. The window is two system calls
// wide inside Git, so this tests the serialization itself.
func TestWorktreeRemovalWaitsForCreation(t *testing.T) {
	repo := worktreeRepo(t)
	a := worktreeAgent(repo)
	wt, err := a.addWorktree(context.Background(), repo, "first", "")
	if err != nil {
		t.Fatal(err)
	}
	// Stand in for a second writer's worktree being created.
	a.worktreeMu.Lock()
	removed := make(chan struct{})
	go func() {
		a.removeWorktree(context.Background(), wt)
		close(removed)
	}()
	select {
	case <-removed:
		a.worktreeMu.Unlock()
		t.Fatal("a worktree was removed while another was being created")
	case <-time.After(300 * time.Millisecond):
	}
	if _, err := os.Stat(wt.path); err != nil {
		a.worktreeMu.Unlock()
		t.Fatalf("the worktree was touched before its turn: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "worktrees")); err != nil {
		a.worktreeMu.Unlock()
		t.Fatalf("Git's worktree directory was removed under a creation in progress: %v", err)
	}
	a.worktreeMu.Unlock()
	select {
	case <-removed:
	case <-time.After(30 * time.Second):
		t.Fatal("the removal never ran")
	}
	if _, err := os.Stat(wt.path); !os.IsNotExist(err) {
		t.Fatalf("the worktree is still there: %v", err)
	}
	if branches := gitOutput(t, repo, "branch", "--list", "collomia/*"); branches != "" {
		t.Fatalf("the removed worktree's branch is still there: %s", branches)
	}
}

// Two writers, each creating a worktree and removing it when it turns out
// empty, never trip over one another. This is the shape that failed.
func TestConcurrentWritersCreateAndRemoveWorktrees(t *testing.T) {
	repo := worktreeRepo(t)
	a := worktreeAgent(repo)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failures []string
	for worker := 0; worker < 2; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 12; i++ {
				wt, err := a.addWorktree(context.Background(), repo, fmt.Sprintf("writer-%d", worker), "")
				if err != nil {
					mu.Lock()
					failures = append(failures, err.Error())
					mu.Unlock()
					continue
				}
				a.removeWorktree(context.Background(), wt)
			}
		}(worker)
	}
	wg.Wait()
	if len(failures) > 0 {
		t.Fatalf("%d of 24 worktrees could not be created: %s", len(failures), failures[0])
	}
	if branches := gitOutput(t, repo, "branch", "--list", "collomia/*"); branches != "" {
		t.Fatalf("branches were left behind: %s", branches)
	}
}

// Git creates the branch before the tree. A creation that fails must not
// leave that branch in the user's repository.
func TestFailedWorktreeCreationLeavesNoBranch(t *testing.T) {
	repo := worktreeRepo(t)
	// A file where Git keeps its worktree records makes every add fail.
	if err := os.WriteFile(filepath.Join(repo, ".git", "worktrees"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a := worktreeAgent(repo)
	wt, err := a.addWorktree(context.Background(), repo, "doomed", "")
	if err == nil {
		a.removeWorktree(context.Background(), wt)
		t.Fatal("the worktree was created; the test no longer forces a failure")
	}
	if !strings.Contains(err.Error(), "git worktree add") {
		t.Fatalf("unexpected failure: %v", err)
	}
	if branches := gitOutput(t, repo, "branch", "--list", "collomia/*"); branches != "" {
		t.Fatalf("a failed creation left its branch behind: %s", branches)
	}
}
