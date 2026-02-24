package server

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/mrjoshuak/claudemcp/internal/claude"
	"github.com/mrjoshuak/claudemcp/internal/config"
)

// Server wraps the MCP server and Claude runner.
type Server struct {
	mcp    *mcpserver.MCPServer
	runner *claude.Runner
	cfg    *config.Config
	logger *slog.Logger
}

// New creates a new MCP server with the claude_code tool registered.
func New(cfg *config.Config, runner *claude.Runner, logger *slog.Logger) *Server {
	s := &Server{
		mcp:    mcpserver.NewMCPServer("claudemcp", "0.1.0"),
		runner: runner,
		cfg:    cfg,
		logger: logger,
	}
	s.registerTools()
	return s
}

// Serve starts the MCP server on stdio transport. Blocks until the connection closes.
func (s *Server) Serve() error {
	return mcpserver.ServeStdio(s.mcp)
}

func (s *Server) registerTools() {
	tool := mcp.NewTool("claude_code",
		mcp.WithDescription("Execute a task using Claude Code CLI. Returns Claude's response as text."),
		mcp.WithString("prompt",
			mcp.Required(),
			mcp.Description("The task for Claude to execute"),
		),
		mcp.WithString("workFolder",
			mcp.Description("Working directory (must be in allowed directory list)"),
		),
		mcp.WithString("model",
			mcp.Description("Model override (e.g. sonnet, opus, haiku)"),
		),
	)
	s.mcp.AddTool(tool, s.handleClaudeCode)
}

func (s *Server) handleClaudeCode(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()

	prompt, _ := args["prompt"].(string)
	if prompt == "" {
		return mcp.NewToolResultError("prompt is required"), nil
	}

	workFolder, _ := args["workFolder"].(string)
	model, _ := args["model"].(string)

	// Validate workFolder against allowed directories.
	if workFolder != "" && !s.cfg.IsAllowedDir(workFolder) {
		s.logger.Warn("rejected workFolder outside allowed dirs",
			"workFolder", workFolder,
			"allowedDirs", s.cfg.AllowedDirs,
		)
		return mcp.NewToolResultError(
			fmt.Sprintf("workFolder %q is not within allowed directories: %v", workFolder, s.cfg.AllowedDirs),
		), nil
	}

	s.logger.Info("executing claude",
		"prompt_len", len(prompt),
		"workFolder", workFolder,
		"model", model,
	)

	// Apply configured timeout to the execution context.
	execCtx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()

	result, err := s.runner.Run(execCtx, prompt, workFolder, model)
	if err != nil {
		s.logger.Error("claude execution failed", "error", err)
		return mcp.NewToolResultError(fmt.Sprintf("claude execution failed: %v", err)), nil
	}

	s.logger.Info("claude execution complete", "result_len", len(result))
	return mcp.NewToolResultText(result), nil
}
