package claude

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrjoshuak/claudemcp/internal/config"
)

func TestBuildArgsDefault(t *testing.T) {
	r := NewRunner(&config.Config{
		ClaudePath:    "claude",
		Permissions:   config.PermissionDefault,
		MaxConcurrent: 2,
	})

	args := r.buildArgs("hello world", "", "")
	expected := []string{"-p", "hello world"}
	assertArgs(t, args, expected)
}

func TestBuildArgsSkipPermissions(t *testing.T) {
	r := NewRunner(&config.Config{
		ClaudePath:    "claude",
		Permissions:   config.PermissionSkip,
		MaxConcurrent: 2,
	})

	args := r.buildArgs("do stuff", "", "")
	expected := []string{"-p", "--dangerously-skip-permissions", "do stuff"}
	assertArgs(t, args, expected)
}

func TestBuildArgsPlanMode(t *testing.T) {
	r := NewRunner(&config.Config{
		ClaudePath:    "claude",
		Permissions:   config.PermissionPlan,
		MaxConcurrent: 2,
	})

	args := r.buildArgs("plan this", "", "")
	expected := []string{"-p", "--permission-mode", "plan", "plan this"}
	assertArgs(t, args, expected)
}

func TestBuildArgsWithModel(t *testing.T) {
	r := NewRunner(&config.Config{
		ClaudePath:    "claude",
		Permissions:   config.PermissionDefault,
		Model:         "sonnet",
		MaxConcurrent: 2,
	})

	// Config model used when no override.
	args := r.buildArgs("test", "", "")
	assertContains(t, args, "--model", "sonnet")

	// Tool param overrides config.
	args = r.buildArgs("test", "", "opus")
	assertContains(t, args, "--model", "opus")
}

func TestBuildArgsWithSystemPrompt(t *testing.T) {
	r := NewRunner(&config.Config{
		ClaudePath:    "claude",
		Permissions:   config.PermissionDefault,
		SystemPrompt:  "Be safe.",
		MaxConcurrent: 2,
	})

	args := r.buildArgs("do something", "", "")
	// The last arg should be the combined prompt.
	last := args[len(args)-1]
	if last != "Be safe.\n\ndo something" {
		t.Errorf("prompt = %q, want %q", last, "Be safe.\n\ndo something")
	}
}

func TestRunWithRealProcess(t *testing.T) {
	// Use "echo" as a stand-in for claude to verify subprocess execution works.
	echoPath, err := findEcho()
	if err != nil {
		t.Skip("echo not found:", err)
	}

	r := NewRunner(&config.Config{
		ClaudePath:    echoPath,
		Permissions:   config.PermissionDefault,
		MaxConcurrent: 2,
		Timeout:       5 * time.Second,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// echo will print all args including "-p" and the prompt.
	result, err := r.Run(ctx, "hello", "", "")
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if result == "" {
		t.Error("expected non-empty result from echo")
	}
}

func TestRunTimeout(t *testing.T) {
	r := NewRunner(&config.Config{
		ClaudePath:    "sleep",
		Permissions:   config.PermissionDefault,
		MaxConcurrent: 2,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := r.Run(ctx, "10", "", "")
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestConcurrencyLimit(t *testing.T) {
	// Create a runner with max 1 concurrent execution.
	r := NewRunner(&config.Config{
		ClaudePath:    "sleep",
		Permissions:   config.PermissionDefault,
		MaxConcurrent: 1,
	})

	// First invocation takes the slot.
	ctx1, cancel1 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel1()

	done := make(chan struct{})
	go func() {
		r.Run(ctx1, "1", "", "")
		close(done)
	}()

	// Give the goroutine time to acquire the semaphore.
	time.Sleep(50 * time.Millisecond)

	// Second invocation should block and then timeout.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel2()

	_, err := r.Run(ctx2, "1", "", "")
	if err == nil {
		t.Fatal("expected error due to concurrency limit")
	}

	cancel1()
	<-done
}

func findEcho() (string, error) {
	// Try common paths.
	for _, p := range []string{"/bin/echo", "/usr/bin/echo"} {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return filepath.EvalSymlinks("/bin/echo")
}

func assertArgs(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("args len = %d, want %d\ngot:  %v\nwant: %v", len(got), len(want), got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("args[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func assertContains(t *testing.T, args []string, key, value string) {
	t.Helper()
	for i, a := range args {
		if a == key && i+1 < len(args) && args[i+1] == value {
			return
		}
	}
	t.Errorf("args %v does not contain %q %q", args, key, value)
}
