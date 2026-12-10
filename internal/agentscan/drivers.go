// Package agentscan performs AI coding-agent assisted skill security reviews
// inside sandboxed directories via Ghostty PTY sessions.
package agentscan

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const (
	// EnvAgentScannerCmd overrides local agent CLI discovery with a shell command.
	EnvAgentScannerCmd = "MCP_PITA_AGENT_SCANNER_CMD"
	// EnvScanPrompt carries the review prompt for custom agent scanner commands.
	EnvScanPrompt = "MCP_PITA_SCAN_PROMPT"
	// EnvScanPromptFile points to a temp file containing the review prompt.
	EnvScanPromptFile = "MCP_PITA_SCAN_PROMPT_FILE"

	envInternalCustomCmd = "MCP_PITA_INTERNAL_CUSTOM_CMD"
	maxPromptEnvBytes    = 256 * 1024
)

// DetectedAgent describes a locally available coding agent CLI or custom scanner.
type DetectedAgent struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	BinaryPath string `json:"binary_path"`
	Source     string `json:"source"`
}

type agentSpec struct {
	binary string
	id     string
	name   string
}

var supportedAgentSpecs = []agentSpec{
	{binary: "claude", id: "claude-code", name: "Claude Code"},
	{binary: "gemini", id: "gemini-cli", name: "Gemini CLI"},
	{binary: "codex", id: "codex", name: "OpenAI Codex CLI"},
	{binary: "opencode", id: "opencode", name: "OpenCode"},
	{binary: "antigravity", id: "antigravity", name: "Google Antigravity"},
	{binary: "cursor-agent", id: "cursor", name: "Cursor"},
}

// DetectAgents discovers available local agent CLIs in priority order.
// MCP_PITA_AGENT_SCANNER_CMD takes highest precedence when set.
func DetectAgents() []DetectedAgent {
	var detected []DetectedAgent

	if custom := strings.TrimSpace(os.Getenv(EnvAgentScannerCmd)); custom != "" {
		detected = append(detected, DetectedAgent{
			ID:         "custom",
			Name:       "Custom Agent Scanner",
			BinaryPath: custom,
			Source:     "env:" + EnvAgentScannerCmd,
		})
	}

	for _, spec := range supportedAgentSpecs {
		path, err := exec.LookPath(spec.binary)
		if err != nil || strings.TrimSpace(path) == "" {
			continue
		}
		detected = append(detected, DetectedAgent{
			ID:         spec.id,
			Name:       spec.name,
			BinaryPath: path,
			Source:     "path",
		})
	}

	return detected
}

func normalizeAgentID(id string) string {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "claude", "claude-code":
		return "claude-code"
	case "gemini", "gemini-cli":
		return "gemini-cli"
	case "codex":
		return "codex"
	case "opencode":
		return "opencode"
	case "antigravity":
		return "antigravity"
	case "cursor", "cursor-agent":
		return "cursor"
	case "custom":
		return "custom"
	default:
		return strings.ToLower(strings.TrimSpace(id))
	}
}

func buildScanCommand(agent DetectedAgent, prompt string, workDir string) *exec.Cmd {
	cmd, _, _, _ := prepareScanCommand(agent, prompt, workDir, false)
	return cmd
}

// prepareScanCommand constructs an *exec.Cmd for the given agent, returning a
// concise display command string and a cleanup function for any temp prompt file.
// When separatePromptFile is true, the temp prompt file for custom commands is
// created outside workDir so workDir remains an empty sandbox directory.
func prepareScanCommand(agent DetectedAgent, prompt string, workDir string, separatePromptFile bool) (*exec.Cmd, string, func(), error) {
	cleanup := func() {}
	bin := strings.TrimSpace(agent.BinaryPath)

	var cmd *exec.Cmd
	var displayCmd string

	switch normalizeAgentID(agent.ID) {
	case "custom":
		promptDir := ""
		if !separatePromptFile && workDir != "" {
			promptDir = workDir
		}
		tmpFile, err := os.CreateTemp(promptDir, "mcp-pita-prompt-*.txt")
		if err != nil {
			return nil, "", cleanup, fmt.Errorf("create prompt tempfile: %w", err)
		}
		promptPath := tmpFile.Name()
		cleanup = func() { _ = os.Remove(promptPath) }

		if _, err := tmpFile.WriteString(prompt); err != nil {
			_ = tmpFile.Close()
			cleanup()
			return nil, "", func() {}, fmt.Errorf("write prompt tempfile: %w", err)
		}
		if err := tmpFile.Close(); err != nil {
			cleanup()
			return nil, "", func() {}, fmt.Errorf("close prompt tempfile: %w", err)
		}

		// Redirect stdin inside /bin/sh rather than setting cmd.Stdin so
		// creack/pty keeps fd 0 attached to the slave tty for TIOCSCTTY.
		cmd = exec.Command("/bin/sh", "-c", `/bin/sh -c "$MCP_PITA_INTERNAL_CUSTOM_CMD" < "$MCP_PITA_SCAN_PROMPT_FILE"`)
		cmd.Env = buildCustomEnv(bin, prompt, promptPath)
		displayCmd = bin

	case "claude-code":
		cmd = exec.Command(bin, "-p", prompt, "--output-format", "text")
		cmd.Env = buildAgentEnv(true)
		displayCmd = "claude -p <review-prompt> --output-format text"

	case "gemini-cli":
		cmd = exec.Command(bin, "-p", prompt, "--output-format", "text")
		cmd.Env = buildAgentEnv(false)
		displayCmd = "gemini -p <review-prompt> --output-format text"

	case "codex":
		cmd = exec.Command(bin, "exec", prompt)
		cmd.Env = buildAgentEnv(false)
		displayCmd = "codex exec <review-prompt>"

	case "opencode":
		cmd = exec.Command(bin, "run", prompt)
		cmd.Env = buildAgentEnv(false)
		displayCmd = "opencode run <review-prompt>"

	case "antigravity":
		cmd = exec.Command(bin, "-p", prompt)
		cmd.Env = buildAgentEnv(false)
		displayCmd = "antigravity -p <review-prompt>"

	case "cursor":
		cmd = exec.Command(bin, "-p", prompt, "--output-format", "text")
		cmd.Env = buildAgentEnv(false)
		displayCmd = "cursor-agent -p <review-prompt> --output-format text"

	default:
		cmd = exec.Command(bin, "-p", prompt)
		cmd.Env = buildAgentEnv(false)
		displayCmd = fmt.Sprintf("%s -p <review-prompt>", bin)
	}

	if strings.TrimSpace(workDir) != "" {
		cmd.Dir = workDir
	}
	return cmd, displayCmd, cleanup, nil
}

func buildCustomEnv(customCmd, prompt, promptPath string) []string {
	env := buildAgentEnv(false)
	env = setEnvVar(env, envInternalCustomCmd, customCmd)
	env = setEnvVar(env, EnvScanPromptFile, promptPath)
	if len(prompt) <= maxPromptEnvBytes {
		env = setEnvVar(env, EnvScanPrompt, prompt)
	}
	return env
}

func buildAgentEnv(stripClaudeSession bool) []string {
	raw := os.Environ()
	env := make([]string, 0, len(raw)+1)
	hasTerm := false

	for _, kv := range raw {
		if stripClaudeSession && strings.HasPrefix(kv, "CLAUDECODE=") {
			continue
		}
		if strings.HasPrefix(kv, "TERM=") {
			hasTerm = true
		}
		env = append(env, kv)
	}
	if !hasTerm {
		env = append(env, "TERM=xterm-256color")
	}
	return env
}

func setEnvVar(env []string, key, value string) []string {
	prefix := key + "="
	for i, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}
