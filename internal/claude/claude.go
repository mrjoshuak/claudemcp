package claude

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/mrjoshuak/claudemcp/internal/config"
)

// Runner manages Claude CLI subprocess execution.
type Runner struct {
	cfg *config.Config
	sem chan struct{}
}

// NewRunner creates a Runner with the given config.
func NewRunner(cfg *config.Config) *Runner {
	return &Runner{
		cfg: cfg,
		sem: make(chan struct{}, cfg.MaxConcurrent),
	}
}

// Run executes a Claude CLI subprocess with the given prompt and options.
// It blocks until the subprocess completes or the context is cancelled.
// workFolder and model may be empty to use defaults.
func (r *Runner) Run(ctx context.Context, prompt, workFolder, model string) (string, error) {
	// Acquire semaphore slot.
	select {
	case r.sem <- struct{}{}:
		defer func() { <-r.sem }()
	case <-ctx.Done():
		return "", fmt.Errorf("cancelled waiting for execution slot: %w", ctx.Err())
	}

	args := r.buildArgs(prompt, workFolder, model)

	cmd := exec.CommandContext(ctx, r.cfg.ClaudePath, args...)
	if workFolder != "" {
		cmd.Dir = workFolder
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		stderrStr := strings.TrimSpace(stderr.String())
		if stderrStr != "" {
			return "", fmt.Errorf("claude exited with error: %w\nstderr: %s", err, stderrStr)
		}
		return "", fmt.Errorf("claude exited with error: %w", err)
	}

	return stdout.String(), nil
}

func (r *Runner) buildArgs(prompt, workFolder, model string) []string {
	var args []string

	// Print mode — non-interactive.
	args = append(args, "-p")

	// Permission mode.
	switch r.cfg.Permissions {
	case config.PermissionSkip:
		args = append(args, "--dangerously-skip-permissions")
	case config.PermissionPlan:
		args = append(args, "--permission-mode", "plan")
	case config.PermissionDefault:
		// No extra flags — use default permission model.
	}

	// Model: tool param > config default.
	m := r.cfg.Model
	if model != "" {
		m = model
	}
	if m != "" {
		args = append(args, "--model", m)
	}

	// Build the final prompt with optional system prompt prefix.
	finalPrompt := prompt
	if r.cfg.SystemPrompt != "" {
		finalPrompt = r.cfg.SystemPrompt + "\n\n" + prompt
	}

	args = append(args, finalPrompt)

	return args
}
