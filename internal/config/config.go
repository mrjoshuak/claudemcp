package config

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/pflag"
)

// PermissionMode controls how Claude CLI is invoked with respect to permissions.
type PermissionMode string

const (
	PermissionDefault PermissionMode = "default"
	PermissionSkip    PermissionMode = "skip"
	PermissionPlan    PermissionMode = "plan"
)

// Config holds all configuration for the MCP server.
type Config struct {
	Permissions   PermissionMode
	Timeout       time.Duration
	ClaudePath    string
	AllowedDirs   []string
	Model         string
	LogFile       string
	MaxConcurrent int
	SystemPrompt  string
}

// Load parses configuration from flags, environment variables, and defaults.
// Flag values take precedence over env vars, which take precedence over defaults.
func Load(args []string) (*Config, error) {
	fs := pflag.NewFlagSet("claudemcp", pflag.ContinueOnError)

	permissions := fs.String("permissions", "", "Permission mode: default, skip, plan")
	timeout := fs.String("timeout", "", "Max execution time per invocation (e.g. 10m)")
	claudePath := fs.String("claude-path", "", "Path to claude binary")
	allowedDirs := fs.String("allowed-dirs", "", "Comma-separated directory whitelist for workFolder")
	model := fs.String("model", "", "Default model (sonnet, opus, haiku)")
	logFile := fs.String("log-file", "", "Log file path (stdout reserved for MCP protocol)")
	maxConcurrent := fs.Int("max-concurrent", 0, "Max parallel Claude invocations")
	systemPrompt := fs.String("system-prompt", "", "Prepended to every prompt for guardrails")

	if err := fs.Parse(args); err != nil {
		return nil, fmt.Errorf("parsing flags: %w", err)
	}

	cfg := &Config{}

	// Permissions: flag > env > default
	cfg.Permissions = PermissionDefault
	if v := os.Getenv("CLAUDE_MCP_PERMISSIONS"); v != "" {
		cfg.Permissions = PermissionMode(v)
	}
	if *permissions != "" {
		cfg.Permissions = PermissionMode(*permissions)
	}
	if err := validatePermissions(cfg.Permissions); err != nil {
		return nil, err
	}

	// Timeout: flag > env > default
	cfg.Timeout = 10 * time.Minute
	if v := os.Getenv("CLAUDE_MCP_TIMEOUT"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return nil, fmt.Errorf("invalid CLAUDE_MCP_TIMEOUT %q: %w", v, err)
		}
		cfg.Timeout = d
	}
	if *timeout != "" {
		d, err := time.ParseDuration(*timeout)
		if err != nil {
			return nil, fmt.Errorf("invalid --timeout %q: %w", *timeout, err)
		}
		cfg.Timeout = d
	}

	// Claude path: flag > env > auto-detect
	cfg.ClaudePath = ""
	if v := os.Getenv("CLAUDE_MCP_CLI"); v != "" {
		cfg.ClaudePath = v
	}
	if *claudePath != "" {
		cfg.ClaudePath = *claudePath
	}
	if cfg.ClaudePath == "" {
		p, err := exec.LookPath("claude")
		if err != nil {
			return nil, fmt.Errorf("claude binary not found in PATH; set --claude-path or CLAUDE_MCP_CLI")
		}
		cfg.ClaudePath = p
	}

	// Allowed dirs: flag > env > default ($HOME)
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "/"
	}
	cfg.AllowedDirs = []string{home}
	if v := os.Getenv("CLAUDE_MCP_ALLOWED_DIRS"); v != "" {
		cfg.AllowedDirs = splitAndClean(v)
	}
	if *allowedDirs != "" {
		cfg.AllowedDirs = splitAndClean(*allowedDirs)
	}
	for i, d := range cfg.AllowedDirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			return nil, fmt.Errorf("invalid allowed dir %q: %w", d, err)
		}
		cfg.AllowedDirs[i] = abs
	}

	// Model: flag > env > none
	if v := os.Getenv("CLAUDE_MCP_MODEL"); v != "" {
		cfg.Model = v
	}
	if *model != "" {
		cfg.Model = *model
	}

	// Log file: flag > env > none (stderr discarded)
	if v := os.Getenv("CLAUDE_MCP_LOG_FILE"); v != "" {
		cfg.LogFile = v
	}
	if *logFile != "" {
		cfg.LogFile = *logFile
	}

	// Max concurrent: flag > env > default
	cfg.MaxConcurrent = 2
	if v := os.Getenv("CLAUDE_MCP_MAX_CONCURRENT"); v != "" {
		n := 0
		if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n < 1 {
			return nil, fmt.Errorf("invalid CLAUDE_MCP_MAX_CONCURRENT %q: must be positive integer", v)
		}
		cfg.MaxConcurrent = n
	}
	if *maxConcurrent > 0 {
		cfg.MaxConcurrent = *maxConcurrent
	}

	// System prompt: flag > env > none
	if v := os.Getenv("CLAUDE_MCP_SYSTEM_PROMPT"); v != "" {
		cfg.SystemPrompt = v
	}
	if *systemPrompt != "" {
		cfg.SystemPrompt = *systemPrompt
	}

	return cfg, nil
}

// IsAllowedDir checks if the given directory is within the allowed directory list.
func (c *Config) IsAllowedDir(dir string) bool {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	// Resolve symlinks for both the candidate and allowed dirs.
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		// If the path doesn't exist yet, use the cleaned abs path.
		resolved = abs
	}
	for _, allowed := range c.AllowedDirs {
		allowedResolved, err := filepath.EvalSymlinks(allowed)
		if err != nil {
			allowedResolved = allowed
		}
		if resolved == allowedResolved || strings.HasPrefix(resolved, allowedResolved+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func validatePermissions(p PermissionMode) error {
	switch p {
	case PermissionDefault, PermissionSkip, PermissionPlan:
		return nil
	default:
		return fmt.Errorf("invalid permission mode %q: must be default, skip, or plan", p)
	}
}

func splitAndClean(s string) []string {
	parts := strings.Split(s, ",")
	var result []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}
