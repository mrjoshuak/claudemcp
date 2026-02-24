package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	// Clear env vars that would interfere.
	for _, k := range []string{
		"CLAUDE_MCP_PERMISSIONS", "CLAUDE_MCP_TIMEOUT", "CLAUDE_MCP_CLI",
		"CLAUDE_MCP_ALLOWED_DIRS", "CLAUDE_MCP_MODEL", "CLAUDE_MCP_LOG_FILE",
		"CLAUDE_MCP_MAX_CONCURRENT", "CLAUDE_MCP_SYSTEM_PROMPT",
	} {
		t.Setenv(k, "")
	}

	cfg, err := Load([]string{"--claude-path", "/usr/bin/true"})
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Permissions != PermissionDefault {
		t.Errorf("Permissions = %q, want %q", cfg.Permissions, PermissionDefault)
	}
	if cfg.Timeout.Minutes() != 10 {
		t.Errorf("Timeout = %v, want 10m", cfg.Timeout)
	}
	if cfg.MaxConcurrent != 2 {
		t.Errorf("MaxConcurrent = %d, want 2", cfg.MaxConcurrent)
	}
	home, _ := os.UserHomeDir()
	if len(cfg.AllowedDirs) != 1 || cfg.AllowedDirs[0] != home {
		t.Errorf("AllowedDirs = %v, want [%s]", cfg.AllowedDirs, home)
	}
}

func TestLoadFlagsOverrideEnv(t *testing.T) {
	t.Setenv("CLAUDE_MCP_PERMISSIONS", "skip")
	t.Setenv("CLAUDE_MCP_TIMEOUT", "5m")
	t.Setenv("CLAUDE_MCP_MAX_CONCURRENT", "4")

	cfg, err := Load([]string{
		"--permissions", "plan",
		"--timeout", "2m",
		"--max-concurrent", "1",
		"--claude-path", "/usr/bin/true",
	})
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Permissions != PermissionPlan {
		t.Errorf("Permissions = %q, want %q", cfg.Permissions, PermissionPlan)
	}
	if cfg.Timeout.Minutes() != 2 {
		t.Errorf("Timeout = %v, want 2m", cfg.Timeout)
	}
	if cfg.MaxConcurrent != 1 {
		t.Errorf("MaxConcurrent = %d, want 1", cfg.MaxConcurrent)
	}
}

func TestLoadEnvVars(t *testing.T) {
	t.Setenv("CLAUDE_MCP_PERMISSIONS", "skip")
	t.Setenv("CLAUDE_MCP_TIMEOUT", "3m")
	t.Setenv("CLAUDE_MCP_MODEL", "opus")
	t.Setenv("CLAUDE_MCP_SYSTEM_PROMPT", "Be careful")

	cfg, err := Load([]string{"--claude-path", "/usr/bin/true"})
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Permissions != PermissionSkip {
		t.Errorf("Permissions = %q, want %q", cfg.Permissions, PermissionSkip)
	}
	if cfg.Timeout.Minutes() != 3 {
		t.Errorf("Timeout = %v, want 3m", cfg.Timeout)
	}
	if cfg.Model != "opus" {
		t.Errorf("Model = %q, want %q", cfg.Model, "opus")
	}
	if cfg.SystemPrompt != "Be careful" {
		t.Errorf("SystemPrompt = %q, want %q", cfg.SystemPrompt, "Be careful")
	}
}

func TestInvalidPermissions(t *testing.T) {
	_, err := Load([]string{"--permissions", "yolo", "--claude-path", "/usr/bin/true"})
	if err == nil {
		t.Fatal("expected error for invalid permissions")
	}
}

func TestInvalidTimeout(t *testing.T) {
	_, err := Load([]string{"--timeout", "notaduration", "--claude-path", "/usr/bin/true"})
	if err == nil {
		t.Fatal("expected error for invalid timeout")
	}
}

func TestIsAllowedDir(t *testing.T) {
	tmp := t.TempDir()
	sub := filepath.Join(tmp, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := &Config{
		AllowedDirs: []string{tmp},
	}

	if !cfg.IsAllowedDir(tmp) {
		t.Error("expected root allowed dir to pass")
	}
	if !cfg.IsAllowedDir(sub) {
		t.Error("expected subdirectory to pass")
	}
	if cfg.IsAllowedDir("/etc") {
		t.Error("expected /etc to be rejected")
	}
}

func TestAllowedDirsFlag(t *testing.T) {
	tmp1 := t.TempDir()
	tmp2 := t.TempDir()

	cfg, err := Load([]string{
		"--allowed-dirs", tmp1 + "," + tmp2,
		"--claude-path", "/usr/bin/true",
	})
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if len(cfg.AllowedDirs) != 2 {
		t.Fatalf("AllowedDirs len = %d, want 2", len(cfg.AllowedDirs))
	}
	if !cfg.IsAllowedDir(tmp1) {
		t.Error("expected tmp1 to be allowed")
	}
	if !cfg.IsAllowedDir(tmp2) {
		t.Error("expected tmp2 to be allowed")
	}
}
