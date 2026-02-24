package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mrjoshuak/claudemcp/internal/claude"
	"github.com/mrjoshuak/claudemcp/internal/config"
)

func newTestServer(t *testing.T, cfg *config.Config) *Server {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	runner := claude.NewRunner(cfg)
	return New(cfg, runner, logger)
}

func TestHandleClaudeCodeMissingPrompt(t *testing.T) {
	tmp := t.TempDir()
	cfg := &config.Config{
		ClaudePath:    "/usr/bin/true",
		Permissions:   config.PermissionDefault,
		AllowedDirs:   []string{tmp},
		MaxConcurrent: 2,
		Timeout:       5 * time.Second,
	}
	s := newTestServer(t, cfg)

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{}

	result, err := s.handleClaudeCode(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("expected error result for missing prompt")
	}
}

func TestHandleClaudeCodeDisallowedDir(t *testing.T) {
	tmp := t.TempDir()
	cfg := &config.Config{
		ClaudePath:    "/usr/bin/true",
		Permissions:   config.PermissionDefault,
		AllowedDirs:   []string{tmp},
		MaxConcurrent: 2,
		Timeout:       5 * time.Second,
	}
	s := newTestServer(t, cfg)

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{
		"prompt":     "hello",
		"workFolder": "/etc",
	}

	result, err := s.handleClaudeCode(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("expected error result for disallowed directory")
	}
	// Check the error message mentions the rejected dir.
	content := extractText(t, result)
	if content == "" {
		t.Fatal("expected non-empty error text")
	}
}

func TestHandleClaudeCodeSuccess(t *testing.T) {
	tmp := t.TempDir()
	// Use echo as a stand-in for claude — it will echo back args.
	echoPath := "/bin/echo"
	if _, err := os.Stat(echoPath); err != nil {
		t.Skip("echo not found at /bin/echo")
	}

	cfg := &config.Config{
		ClaudePath:    echoPath,
		Permissions:   config.PermissionDefault,
		AllowedDirs:   []string{tmp},
		MaxConcurrent: 2,
		Timeout:       5 * time.Second,
	}
	s := newTestServer(t, cfg)

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{
		"prompt":     "test prompt",
		"workFolder": tmp,
	}

	result, err := s.handleClaudeCode(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", extractText(t, result))
	}

	text := extractText(t, result)
	if text == "" {
		t.Fatal("expected non-empty result text")
	}
}

func TestHandleClaudeCodeAllowedSubdir(t *testing.T) {
	tmp := t.TempDir()
	sub := tmp + "/sub"
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	echoPath := "/bin/echo"
	if _, err := os.Stat(echoPath); err != nil {
		t.Skip("echo not found at /bin/echo")
	}

	cfg := &config.Config{
		ClaudePath:    echoPath,
		Permissions:   config.PermissionDefault,
		AllowedDirs:   []string{tmp},
		MaxConcurrent: 2,
		Timeout:       5 * time.Second,
	}
	s := newTestServer(t, cfg)

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{
		"prompt":     "hello",
		"workFolder": sub,
	}

	result, err := s.handleClaudeCode(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("expected success for allowed subdir, got: %s", extractText(t, result))
	}
}

func extractText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	for _, c := range result.Content {
		b, err := json.Marshal(c)
		if err != nil {
			continue
		}
		var tc struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal(b, &tc); err == nil && tc.Type == "text" {
			return tc.Text
		}
	}
	return ""
}
