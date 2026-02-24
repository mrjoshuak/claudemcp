package main

import (
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/mrjoshuak/claudemcp/internal/claude"
	"github.com/mrjoshuak/claudemcp/internal/config"
	"github.com/mrjoshuak/claudemcp/internal/server"
)

func main() {
	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	logger := setupLogger(cfg)

	logger.Info("starting claudemcp",
		"permissions", cfg.Permissions,
		"timeout", cfg.Timeout,
		"claude_path", cfg.ClaudePath,
		"allowed_dirs", cfg.AllowedDirs,
		"max_concurrent", cfg.MaxConcurrent,
	)

	runner := claude.NewRunner(cfg)
	srv := server.New(cfg, runner, logger)

	// Handle graceful shutdown.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		logger.Info("received signal, shutting down", "signal", sig)
		os.Exit(0)
	}()

	if err := srv.Serve(); err != nil {
		logger.Error("server error", "error", err)
		os.Exit(1)
	}
}

func setupLogger(cfg *config.Config) *slog.Logger {
	if cfg.LogFile == "" {
		// Discard logs — stdout is reserved for MCP protocol.
		return slog.New(slog.NewTextHandler(nopWriter{}, nil))
	}

	f, err := os.OpenFile(cfg.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: cannot open log file %q: %v (logging disabled)\n", cfg.LogFile, err)
		return slog.New(slog.NewTextHandler(nopWriter{}, nil))
	}
	return slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

type nopWriter struct{}

func (nopWriter) Write(p []byte) (int, error) { return len(p), nil }
