package harness

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/models"
)

type schemaKind int

const (
	schemaStandard schemaKind = iota
	schemaVSCode
	schemaOpenCode
	schemaZed
	schemaCodex
)

// Adapter describes a specific AI coding harness, its config/skill paths,
// detection markers, and config schema serialization behavior.
type Adapter struct {
	id                string
	name              string
	vendor            string
	configFormat      string
	rootKey           string
	schema            schemaKind
	supportsGlobal    bool
	supportsProject   bool
	supportsSkills    bool
	supportsPlugins   bool
	projectMCPPath    string
	projectSkillDir   string
	projectPluginsDir string
	projectMarkers    []string

	globalMCPPathFn    func(env Env) string
	globalSkillsDirFn  func(env Env) string
	globalPluginsDirFn func(env Env) string
	detectGlobalCustom func(env Env) bool
}

// ID returns the canonical identifier for the harness.
func (a *Adapter) ID() string { return a.id }

// Name returns the human-readable display name of the harness.
func (a *Adapter) Name() string { return a.name }

// Vendor returns the harness vendor or maintainer name.
func (a *Adapter) Vendor() string { return a.vendor }

// ConfigFormat returns "json" or "toml".
func (a *Adapter) ConfigFormat() string { return a.configFormat }

// SupportsSkills reports whether this harness supports Agent Skills.
func (a *Adapter) SupportsSkills() bool { return a.supportsSkills }

// SupportsPlugins reports whether this harness supports bundled plugins (e.g. Antigravity plugins).
func (a *Adapter) SupportsPlugins() bool { return a.supportsPlugins }

// SupportsGlobal reports whether this harness supports global scope.
func (a *Adapter) SupportsGlobal() bool { return a.supportsGlobal }

// SupportsProject reports whether this harness supports project scope.
func (a *Adapter) SupportsProject() bool { return a.supportsProject }

// SupportsScope reports whether this harness supports the requested scope.
func (a *Adapter) SupportsScope(scope models.Scope) bool {
	switch scope {
	case models.ScopeGlobal:
		return a.supportsGlobal
	case models.ScopeProject:
		return a.supportsProject
	default:
		return false
	}
}

// ProjectMarkers returns a copy of the harness's project detection marker paths.
func (a *Adapter) ProjectMarkers() []string {
	if len(a.projectMarkers) == 0 {
		return nil
	}
	out := make([]string, len(a.projectMarkers))
	copy(out, a.projectMarkers)
	return out
}

// MCPPath resolves the MCP configuration file path for the given scope and environment.
func (a *Adapter) MCPPath(env Env, scope models.Scope, projectDir string) (string, error) {
	env = NormalizeEnv(env)
	switch scope {
	case models.ScopeGlobal:
		if !a.supportsGlobal || a.globalMCPPathFn == nil {
			return "", fmt.Errorf("harness %q does not support global scope", a.id)
		}
		return a.globalMCPPathFn(env), nil
	case models.ScopeProject:
		if !a.supportsProject || a.projectMCPPath == "" {
			return "", fmt.Errorf("harness %q does not support project scope", a.id)
		}
		if strings.TrimSpace(projectDir) == "" {
			return "", fmt.Errorf("project directory is required for project scope on harness %q", a.id)
		}
		return filepath.Join(projectDir, filepath.FromSlash(a.projectMCPPath)), nil
	default:
		return "", fmt.Errorf("unsupported scope %q (must be global or project)", scope)
	}
}

// SkillsDir resolves the skills directory path for the given scope and environment.
func (a *Adapter) SkillsDir(env Env, scope models.Scope, projectDir string) (string, error) {
	env = NormalizeEnv(env)
	if !a.supportsSkills {
		return "", fmt.Errorf("harness %q does not support skills", a.id)
	}
	switch scope {
	case models.ScopeGlobal:
		if !a.supportsGlobal || a.globalSkillsDirFn == nil {
			return "", fmt.Errorf("harness %q does not support global skills", a.id)
		}
		return a.globalSkillsDirFn(env), nil
	case models.ScopeProject:
		if !a.supportsProject || a.projectSkillDir == "" {
			return "", fmt.Errorf("harness %q does not support project skills", a.id)
		}
		if strings.TrimSpace(projectDir) == "" {
			return "", fmt.Errorf("project directory is required for project scope on harness %q", a.id)
		}
		return filepath.Join(projectDir, filepath.FromSlash(a.projectSkillDir)), nil
	default:
		return "", fmt.Errorf("unsupported scope %q (must be global or project)", scope)
	}
}

// PluginsDir resolves the plugins directory path for harnesses supporting bundled plugins.
func (a *Adapter) PluginsDir(env Env, scope models.Scope, projectDir string) (string, error) {
	env = NormalizeEnv(env)
	if !a.supportsPlugins {
		return "", fmt.Errorf("harness %q does not support plugins", a.id)
	}
	switch scope {
	case models.ScopeGlobal:
		if !a.supportsGlobal || a.globalPluginsDirFn == nil {
			return "", fmt.Errorf("harness %q does not support global plugins", a.id)
		}
		return a.globalPluginsDirFn(env), nil
	case models.ScopeProject:
		if !a.supportsProject || a.projectPluginsDir == "" {
			return "", fmt.Errorf("harness %q does not support project plugins", a.id)
		}
		if strings.TrimSpace(projectDir) == "" {
			return "", fmt.Errorf("project directory is required for project scope on harness %q", a.id)
		}
		return filepath.Join(projectDir, filepath.FromSlash(a.projectPluginsDir)), nil
	default:
		return "", fmt.Errorf("unsupported scope %q (must be global or project)", scope)
	}
}

// DetectProject reports whether any of the harness's markers exist in projectDir.
func (a *Adapter) DetectProject(projectDir string) bool {
	if !a.supportsProject || strings.TrimSpace(projectDir) == "" {
		return false
	}
	for _, marker := range a.projectMarkers {
		if pathExists(filepath.Join(projectDir, filepath.FromSlash(marker))) {
			return true
		}
	}
	return false
}

// DetectGlobal reports whether the harness's global directories or config files exist in env.
func (a *Adapter) DetectGlobal(env Env) bool {
	if !a.supportsGlobal {
		return false
	}
	env = NormalizeEnv(env)
	if a.detectGlobalCustom != nil {
		return a.detectGlobalCustom(env)
	}
	if a.globalMCPPathFn != nil {
		mcpPath := a.globalMCPPathFn(env)
		if pathExists(mcpPath) || pathExists(filepath.Dir(mcpPath)) {
			return true
		}
	}
	if a.supportsSkills && a.globalSkillsDirFn != nil {
		skillsDir := a.globalSkillsDirFn(env)
		if pathExists(skillsDir) || pathExists(filepath.Dir(skillsDir)) {
			return true
		}
	}
	return false
}

// Info builds a models.HarnessInfo snapshot for the given environment and project directory.
func (a *Adapter) Info(env Env, projectDir string) models.HarnessInfo {
	env = NormalizeEnv(env)

	info := models.HarnessInfo{
		ID:              a.id,
		Name:            a.name,
		Vendor:          a.vendor,
		ConfigFormat:    a.configFormat,
		SupportsGlobal:  a.supportsGlobal,
		SupportsProject: a.supportsProject,
		SupportsSkills:  a.supportsSkills,
		SupportsPlugins: a.supportsPlugins,
		DetectedGlobal:  a.DetectGlobal(env),
		DetectedProject: a.DetectProject(projectDir),
		ProjectMarkers:  a.ProjectMarkers(),
	}

	if a.supportsGlobal && a.globalMCPPathFn != nil {
		info.GlobalMCPPath = a.globalMCPPathFn(env)
	}
	if a.supportsGlobal && a.supportsSkills && a.globalSkillsDirFn != nil {
		info.GlobalSkillsDir = a.globalSkillsDirFn(env)
	}
	if a.supportsGlobal && a.supportsPlugins && a.globalPluginsDirFn != nil {
		info.GlobalPluginsDir = a.globalPluginsDirFn(env)
	}
	if a.supportsProject {
		if strings.TrimSpace(projectDir) != "" {
			info.ProjectMCPPath = filepath.Join(projectDir, filepath.FromSlash(a.projectMCPPath))
			if a.supportsSkills {
				info.ProjectSkillsDir = filepath.Join(projectDir, filepath.FromSlash(a.projectSkillDir))
			}
			if a.supportsPlugins && a.projectPluginsDir != "" {
				info.ProjectPluginsDir = filepath.Join(projectDir, filepath.FromSlash(a.projectPluginsDir))
			}
		} else {
			info.ProjectMCPPath = filepath.FromSlash(a.projectMCPPath)
			if a.supportsSkills {
				info.ProjectSkillsDir = filepath.FromSlash(a.projectSkillDir)
			}
			if a.supportsPlugins && a.projectPluginsDir != "" {
				info.ProjectPluginsDir = filepath.FromSlash(a.projectPluginsDir)
			}
		}
	}

	return info
}

func pathExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func defaultAdapters() []*Adapter {
	return []*Adapter{
		{
			id:                "antigravity",
			name:              "Google Antigravity",
			vendor:            "Google",
			configFormat:      formatJSON,
			rootKey:           "mcpServers",
			schema:            schemaStandard,
			supportsGlobal:    true,
			supportsProject:   true,
			supportsSkills:    true,
			supportsPlugins:   true,
			projectMCPPath:    ".agents/mcp_config.json",
			projectSkillDir:   ".agents/skills",
			projectPluginsDir: ".agents/plugins",
			projectMarkers:    []string{".agents", ".agent", ".antigravity"},
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".gemini", "antigravity", "mcp_config.json")
			},
			globalSkillsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".agents", "skills")
			},
			globalPluginsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".gemini", "config", "plugins")
			},
			detectGlobalCustom: func(env Env) bool {
				return pathExists(filepath.Join(env.HomeDir, ".gemini", "antigravity")) ||
					pathExists(filepath.Join(env.HomeDir, ".gemini", "antigravity", "mcp_config.json")) ||
					pathExists(filepath.Join(env.HomeDir, ".gemini", "config", "plugins")) ||
					pathExists(filepath.Join(env.HomeDir, ".agents")) ||
					pathExists(filepath.Join(env.HomeDir, ".agents", "skills"))
			},
		},
		{
			id:              "claude-code",
			name:            "Claude Code",
			vendor:          "Anthropic",
			configFormat:    formatJSON,
			rootKey:         "mcpServers",
			schema:          schemaStandard,
			supportsGlobal:  true,
			supportsProject: true,
			supportsSkills:  true,
			projectMCPPath:  ".mcp.json",
			projectSkillDir: ".claude/skills",
			projectMarkers:  []string{".claude", ".mcp.json", "CLAUDE.md"},
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".claude.json")
			},
			globalSkillsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".claude", "skills")
			},
			detectGlobalCustom: func(env Env) bool {
				// Never check HomeDir itself (parent of ~/.claude.json).
				return pathExists(filepath.Join(env.HomeDir, ".claude.json")) ||
					pathExists(filepath.Join(env.HomeDir, ".claude")) ||
					pathExists(filepath.Join(env.HomeDir, ".claude", "skills"))
			},
		},
		{
			id:              "claude-desktop",
			name:            "Claude Desktop",
			vendor:          "Anthropic",
			configFormat:    formatJSON,
			rootKey:         "mcpServers",
			schema:          schemaStandard,
			supportsGlobal:  true,
			supportsProject: false,
			supportsSkills:  false,
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.AppDataDir, "Claude", "claude_desktop_config.json")
			},
			detectGlobalCustom: func(env Env) bool {
				claudeDir := filepath.Join(env.AppDataDir, "Claude")
				return pathExists(claudeDir) || pathExists(filepath.Join(claudeDir, "claude_desktop_config.json"))
			},
		},
		{
			id:              "codex",
			name:            "OpenAI Codex CLI",
			vendor:          "OpenAI",
			configFormat:    formatTOML,
			rootKey:         "mcp_servers",
			schema:          schemaCodex,
			supportsGlobal:  true,
			supportsProject: true,
			supportsSkills:  true,
			projectMCPPath:  ".codex/config.toml",
			projectSkillDir: ".codex/skills",
			projectMarkers:  []string{".codex", "AGENTS.md"},
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".codex", "config.toml")
			},
			globalSkillsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".codex", "skills")
			},
		},
		{
			id:              "gemini-cli",
			name:            "Gemini CLI",
			vendor:          "Google",
			configFormat:    formatJSON,
			rootKey:         "mcpServers",
			schema:          schemaStandard,
			supportsGlobal:  true,
			supportsProject: true,
			supportsSkills:  true,
			projectMCPPath:  ".gemini/settings.json",
			projectSkillDir: ".gemini/skills",
			projectMarkers:  []string{".gemini", "GEMINI.md"},
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".gemini", "settings.json")
			},
			globalSkillsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".gemini", "skills")
			},
			detectGlobalCustom: func(env Env) bool {
				geminiDir := filepath.Join(env.HomeDir, ".gemini")
				if pathExists(filepath.Join(geminiDir, "settings.json")) ||
					pathExists(filepath.Join(geminiDir, "skills")) {
					return true
				}
				entries, err := os.ReadDir(geminiDir)
				if err != nil {
					return false
				}
				// Avoid false positive when ~/.gemini only holds antigravity/.
				if len(entries) == 1 && entries[0].Name() == "antigravity" {
					return false
				}
				return true
			},
		},
		{
			id:              "cursor",
			name:            "Cursor",
			vendor:          "Anysphere",
			configFormat:    formatJSON,
			rootKey:         "mcpServers",
			schema:          schemaStandard,
			supportsGlobal:  true,
			supportsProject: true,
			supportsSkills:  true,
			projectMCPPath:  ".cursor/mcp.json",
			projectSkillDir: ".cursor/skills",
			projectMarkers:  []string{".cursor", ".cursorrules"},
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".cursor", "mcp.json")
			},
			globalSkillsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".cursor", "skills")
			},
		},
		{
			id:              "windsurf",
			name:            "Windsurf",
			vendor:          "Codeium",
			configFormat:    formatJSON,
			rootKey:         "mcpServers",
			schema:          schemaStandard,
			supportsGlobal:  true,
			supportsProject: true,
			supportsSkills:  true,
			projectMCPPath:  ".windsurf/mcp_config.json",
			projectSkillDir: ".windsurf/skills",
			projectMarkers:  []string{".windsurf", ".windsurfrules"},
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".codeium", "windsurf", "mcp_config.json")
			},
			globalSkillsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".codeium", "windsurf", "skills")
			},
		},
		{
			id:              "vscode-copilot",
			name:            "VS Code / GitHub Copilot",
			vendor:          "Microsoft / GitHub",
			configFormat:    formatJSON,
			rootKey:         "servers",
			schema:          schemaVSCode,
			supportsGlobal:  true,
			supportsProject: true,
			supportsSkills:  true,
			projectMCPPath:  ".vscode/mcp.json",
			projectSkillDir: ".github/skills",
			projectMarkers:  []string{".vscode", ".github/copilot-instructions.md"},
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.AppDataDir, "Code", "User", "mcp.json")
			},
			globalSkillsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".copilot", "skills")
			},
			detectGlobalCustom: func(env Env) bool {
				userDir := filepath.Join(env.AppDataDir, "Code", "User")
				return pathExists(filepath.Join(userDir, "mcp.json")) ||
					pathExists(userDir) ||
					pathExists(filepath.Join(env.HomeDir, ".copilot")) ||
					pathExists(filepath.Join(env.HomeDir, ".copilot", "skills"))
			},
		},
		{
			id:              "opencode",
			name:            "OpenCode",
			vendor:          "SST / Anomaly",
			configFormat:    formatJSON,
			rootKey:         "mcp",
			schema:          schemaOpenCode,
			supportsGlobal:  true,
			supportsProject: true,
			supportsSkills:  true,
			projectMCPPath:  "opencode.json",
			projectSkillDir: ".opencode/skills",
			projectMarkers:  []string{"opencode.json", ".opencode"},
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".config", "opencode", "opencode.json")
			},
			globalSkillsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".config", "opencode", "skills")
			},
		},
		{
			id:              "cline",
			name:            "Cline",
			vendor:          "Cline",
			configFormat:    formatJSON,
			rootKey:         "mcpServers",
			schema:          schemaStandard,
			supportsGlobal:  true,
			supportsProject: true,
			supportsSkills:  true,
			projectMCPPath:  ".cline/mcp.json",
			projectSkillDir: ".cline/skills",
			projectMarkers:  []string{".cline", ".clinerules"},
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.AppDataDir, "Code", "User", "globalStorage", "saoudrizwan.claude-dev", "settings", "cline_mcp_settings.json")
			},
			globalSkillsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".cline", "skills")
			},
			detectGlobalCustom: func(env Env) bool {
				extDir := filepath.Join(env.AppDataDir, "Code", "User", "globalStorage", "saoudrizwan.claude-dev")
				return pathExists(extDir) ||
					pathExists(filepath.Join(extDir, "settings", "cline_mcp_settings.json")) ||
					pathExists(filepath.Join(env.HomeDir, ".cline")) ||
					pathExists(filepath.Join(env.HomeDir, ".cline", "skills"))
			},
		},
		{
			id:              "roo-code",
			name:            "Roo Code",
			vendor:          "Roo Code",
			configFormat:    formatJSON,
			rootKey:         "mcpServers",
			schema:          schemaStandard,
			supportsGlobal:  true,
			supportsProject: true,
			supportsSkills:  true,
			projectMCPPath:  ".roo/mcp.json",
			projectSkillDir: ".roo/skills",
			projectMarkers:  []string{".roo", ".roorules"},
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.AppDataDir, "Code", "User", "globalStorage", "rooveterinaryinc.roo-cline", "settings", "mcp_settings.json")
			},
			globalSkillsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".roo", "skills")
			},
			detectGlobalCustom: func(env Env) bool {
				extDir := filepath.Join(env.AppDataDir, "Code", "User", "globalStorage", "rooveterinaryinc.roo-cline")
				return pathExists(extDir) ||
					pathExists(filepath.Join(extDir, "settings", "mcp_settings.json")) ||
					pathExists(filepath.Join(env.HomeDir, ".roo")) ||
					pathExists(filepath.Join(env.HomeDir, ".roo", "skills"))
			},
		},
		{
			id:              "zed",
			name:            "Zed",
			vendor:          "Zed Industries",
			configFormat:    formatJSON,
			rootKey:         "context_servers",
			schema:          schemaZed,
			supportsGlobal:  true,
			supportsProject: true,
			supportsSkills:  true,
			projectMCPPath:  ".zed/settings.json",
			projectSkillDir: ".zed/skills",
			projectMarkers:  []string{".zed"},
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".config", "zed", "settings.json")
			},
			globalSkillsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".config", "zed", "skills")
			},
		},
		{
			id:              "orca",
			name:            "Orca",
			vendor:          "Orca",
			configFormat:    formatJSON,
			rootKey:         "mcpServers",
			schema:          schemaStandard,
			supportsGlobal:  true,
			supportsProject: true,
			supportsSkills:  true,
			projectMCPPath:  ".orca/mcp.json",
			projectSkillDir: ".agents/skills",
			projectMarkers:  []string{".orca", "orca.yaml", ".orca/mcp.json"},
			globalMCPPathFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".orca", "mcp.json")
			},
			globalSkillsDirFn: func(env Env) string {
				return filepath.Join(env.HomeDir, ".agents", "skills")
			},
			detectGlobalCustom: OrcaGlobalDetected,
		},
	}
}

// OrcaGlobalDetected reports whether Orca's global user directories (~/.orca,
// ~/orca/workspaces, ~/orca/projects, or <AppData>/orca) exist inside env without
// inspecting host-level paths outside Env.
func OrcaGlobalDetected(env Env) bool {
	env = NormalizeEnv(env)
	if env.HomeDir != "" {
		if pathExists(filepath.Join(env.HomeDir, ".orca")) ||
			pathExists(filepath.Join(env.HomeDir, ".orca", "mcp.json")) ||
			pathExists(filepath.Join(env.HomeDir, "orca", "workspaces")) ||
			pathExists(filepath.Join(env.HomeDir, "orca", "projects")) {
			return true
		}
	}
	if env.AppDataDir != "" && pathExists(filepath.Join(env.AppDataDir, "orca")) {
		return true
	}
	return false
}

func resolveMCPSlug(mcp models.MCPServer) (string, error) {
	slug := strings.TrimSpace(mcp.Slug)
	if slug == "" && mcp.Name != "" {
		slug = models.NormalizeSlug(mcp.Name)
	}
	if slug == "" {
		return "", errors.New("mcp server slug is required")
	}
	return slug, nil
}

func resolveTransport(mcp models.MCPServer) (models.TransportType, error) {
	t := mcp.Transport
	if t == "" {
		switch {
		case strings.TrimSpace(mcp.Command) != "":
			t = models.TransportStdio
		case strings.TrimSpace(mcp.URL) != "":
			t = models.TransportHTTP
		default:
			return "", fmt.Errorf("mcp server %q requires either command (stdio) or url (http/sse)", mcp.Slug)
		}
	}

	switch t {
	case models.TransportStdio:
		if strings.TrimSpace(mcp.Command) == "" {
			return "", fmt.Errorf("stdio mcp server %q requires a non-empty command", mcp.Slug)
		}
	case models.TransportHTTP, models.TransportSSE:
		if strings.TrimSpace(mcp.URL) == "" {
			return "", fmt.Errorf("%s mcp server %q requires a non-empty url", t, mcp.Slug)
		}
	default:
		return "", fmt.Errorf("unsupported mcp transport %q", t)
	}
	return t, nil
}

func (a *Adapter) buildMCPEntry(mcp models.MCPServer) (map[string]any, error) {
	transport, err := resolveTransport(mcp)
	if err != nil {
		return nil, err
	}

	switch a.schema {
	case schemaStandard:
		if transport == models.TransportStdio {
			entry := map[string]any{
				"command": mcp.Command,
			}
			if len(mcp.Args) > 0 {
				entry["args"] = cloneStrings(mcp.Args)
			}
			if len(mcp.Env) > 0 {
				entry["env"] = cloneStringMap(mcp.Env)
			}
			if mcp.Cwd != "" {
				entry["cwd"] = mcp.Cwd
			}
			return entry, nil
		}
		entry := map[string]any{
			"type": string(transport),
			"url":  mcp.URL,
		}
		if len(mcp.Headers) > 0 {
			entry["headers"] = cloneStringMap(mcp.Headers)
		}
		return entry, nil

	case schemaVSCode:
		if transport == models.TransportStdio {
			entry := map[string]any{
				"type":    "stdio",
				"command": mcp.Command,
			}
			if len(mcp.Args) > 0 {
				entry["args"] = cloneStrings(mcp.Args)
			}
			if len(mcp.Env) > 0 {
				entry["env"] = cloneStringMap(mcp.Env)
			}
			if mcp.Cwd != "" {
				entry["cwd"] = mcp.Cwd
			}
			return entry, nil
		}
		entry := map[string]any{
			"type": string(transport),
			"url":  mcp.URL,
		}
		if len(mcp.Headers) > 0 {
			entry["headers"] = cloneStringMap(mcp.Headers)
		}
		return entry, nil

	case schemaOpenCode:
		if transport == models.TransportStdio {
			cmd := make([]string, 0, 1+len(mcp.Args))
			cmd = append(cmd, mcp.Command)
			cmd = append(cmd, mcp.Args...)
			entry := map[string]any{
				"type":    "local",
				"command": cmd,
				"enabled": true,
			}
			if len(mcp.Env) > 0 {
				entry["environment"] = cloneStringMap(mcp.Env)
			}
			return entry, nil
		}
		entry := map[string]any{
			"type":    "remote",
			"url":     mcp.URL,
			"enabled": true,
		}
		if len(mcp.Headers) > 0 {
			entry["headers"] = cloneStringMap(mcp.Headers)
		}
		return entry, nil

	case schemaZed:
		if transport == models.TransportStdio {
			cmdObj := map[string]any{
				"path": mcp.Command,
			}
			if len(mcp.Args) > 0 {
				cmdObj["args"] = cloneStrings(mcp.Args)
			}
			if len(mcp.Env) > 0 {
				cmdObj["env"] = cloneStringMap(mcp.Env)
			}
			return map[string]any{
				"command":  cmdObj,
				"settings": map[string]any{},
			}, nil
		}
		entry := map[string]any{
			"url": mcp.URL,
		}
		if len(mcp.Headers) > 0 {
			entry["headers"] = cloneStringMap(mcp.Headers)
		}
		return entry, nil

	case schemaCodex:
		if transport == models.TransportStdio {
			entry := map[string]any{
				"command": mcp.Command,
				"enabled": true,
			}
			if len(mcp.Args) > 0 {
				entry["args"] = cloneStrings(mcp.Args)
			}
			if mcp.Cwd != "" {
				entry["cwd"] = mcp.Cwd
			}
			if len(mcp.Env) > 0 {
				entry["env"] = cloneStringMap(mcp.Env)
			}
			return entry, nil
		}
		entry := map[string]any{
			"url":     mcp.URL,
			"enabled": true,
		}
		if len(mcp.Headers) > 0 {
			entry["http_headers"] = cloneStringMap(mcp.Headers)
		}
		return entry, nil

	default:
		return nil, fmt.Errorf("unknown schema for harness %q", a.id)
	}
}

func (a *Adapter) parseMCPMap(root map[string]any, path string) ([]models.MCPServer, error) {
	rawSection, exists := root[a.rootKey]
	if !exists || rawSection == nil {
		return nil, nil
	}
	serversMap, ok := rawSection.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid config in %s: expected object/table for %q", path, a.rootKey)
	}

	keys := make([]string, 0, len(serversMap))
	for k := range serversMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var out []models.MCPServer
	for _, slug := range keys {
		entryMap, ok := serversMap[slug].(map[string]any)
		if !ok {
			continue
		}
		srv, ok := a.parseMCPEntry(slug, entryMap)
		if !ok {
			continue
		}
		out = append(out, srv)
	}
	return out, nil
}

func (a *Adapter) parseMCPEntry(slug string, raw map[string]any) (models.MCPServer, bool) {
	srv := models.MCPServer{
		Slug:   slug,
		Name:   slug,
		Source: a.id,
	}

	switch a.schema {
	case schemaStandard, schemaVSCode:
		typ := strings.ToLower(asString(raw["type"]))
		cmd := asString(raw["command"])
		url := firstNonEmpty(asString(raw["url"]), asString(raw["serverUrl"]), asString(raw["httpUrl"]))
		srv.Args = asStringSlice(raw["args"])
		srv.Env = asStringMap(raw["env"])
		srv.Headers = asStringMap(raw["headers"])
		srv.Cwd = asString(raw["cwd"])

		switch {
		case typ == "sse":
			srv.Transport = models.TransportSSE
			srv.URL = url
		case typ == "http" || typ == "streamablehttp" || typ == "streamable-http":
			srv.Transport = models.TransportHTTP
			srv.URL = url
		case typ == "stdio" || cmd != "":
			srv.Transport = models.TransportStdio
			srv.Command = cmd
		case url != "":
			srv.Transport = models.TransportHTTP
			srv.URL = url
		default:
			return models.MCPServer{}, false
		}
		return srv, true

	case schemaOpenCode:
		typ := strings.ToLower(asString(raw["type"]))
		cmdSlice := asStringSlice(raw["command"])
		url := asString(raw["url"])
		env := asStringMap(raw["environment"])
		if len(env) == 0 {
			env = asStringMap(raw["env"])
		}
		if typ == "local" || len(cmdSlice) > 0 {
			if len(cmdSlice) == 0 {
				return models.MCPServer{}, false
			}
			srv.Transport = models.TransportStdio
			srv.Command = cmdSlice[0]
			if len(cmdSlice) > 1 {
				srv.Args = append([]string(nil), cmdSlice[1:]...)
			}
			srv.Env = env
			return srv, true
		}
		if typ == "remote" || url != "" {
			if url == "" {
				return models.MCPServer{}, false
			}
			srv.Transport = models.TransportHTTP
			srv.URL = url
			srv.Headers = asStringMap(raw["headers"])
			return srv, true
		}
		return models.MCPServer{}, false

	case schemaZed:
		if cmdMap, ok := raw["command"].(map[string]any); ok {
			path := firstNonEmpty(asString(cmdMap["path"]), asString(cmdMap["command"]))
			if path == "" {
				return models.MCPServer{}, false
			}
			srv.Transport = models.TransportStdio
			srv.Command = path
			srv.Args = asStringSlice(cmdMap["args"])
			srv.Env = asStringMap(cmdMap["env"])
			return srv, true
		}
		if cmdStr := asString(raw["command"]); cmdStr != "" {
			srv.Transport = models.TransportStdio
			srv.Command = cmdStr
			srv.Args = asStringSlice(raw["args"])
			srv.Env = asStringMap(raw["env"])
			return srv, true
		}
		if url := asString(raw["url"]); url != "" {
			srv.Transport = models.TransportHTTP
			if strings.ToLower(asString(raw["type"])) == "sse" {
				srv.Transport = models.TransportSSE
			}
			srv.URL = url
			srv.Headers = asStringMap(raw["headers"])
			return srv, true
		}
		return models.MCPServer{}, false

	case schemaCodex:
		if cmd := asString(raw["command"]); cmd != "" {
			srv.Transport = models.TransportStdio
			srv.Command = cmd
			srv.Args = asStringSlice(raw["args"])
			srv.Cwd = asString(raw["cwd"])
			srv.Env = asStringMap(raw["env"])
			return srv, true
		}
		if url := asString(raw["url"]); url != "" {
			srv.Transport = models.TransportHTTP
			if strings.ToLower(asString(raw["type"])) == "sse" {
				srv.Transport = models.TransportSSE
			}
			srv.URL = url
			srv.Headers = asStringMap(raw["http_headers"])
			if len(srv.Headers) == 0 {
				srv.Headers = asStringMap(raw["headers"])
			}
			return srv, true
		}
		return models.MCPServer{}, false

	default:
		return models.MCPServer{}, false
	}
}

func cloneStrings(src []string) []string {
	if len(src) == 0 {
		return nil
	}
	dst := make([]string, len(src))
	copy(dst, src)
	return dst
}

func cloneStringMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func asString(v any) string {
	s, ok := v.(string)
	if ok {
		return s
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func asStringSlice(v any) []string {
	switch arr := v.(type) {
	case []string:
		return cloneStrings(arr)
	case []any:
		if len(arr) == 0 {
			return nil
		}
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			out = append(out, fmt.Sprint(item))
		}
		return out
	default:
		return nil
	}
}

func asStringMap(v any) map[string]string {
	switch m := v.(type) {
	case map[string]string:
		return cloneStringMap(m)
	case map[string]any:
		if len(m) == 0 {
			return nil
		}
		out := make(map[string]string, len(m))
		for k, val := range m {
			out[k] = fmt.Sprint(val)
		}
		return out
	default:
		return nil
	}
}

var standardMCPAdapter = &Adapter{
	id:     "plugin",
	schema: schemaStandard,
}

// ParseStandardMCPConfig parses a JSON/JSONC `mcpServers` (or flat server-map) configuration payload.
func ParseStandardMCPConfig(raw []byte, source string) ([]models.MCPServer, error) {
	trimmed := bytes.TrimSpace(stripJSONC(raw))
	if len(trimmed) == 0 {
		return nil, nil
	}
	root, err := parseJSONConfig(source, raw)
	if err != nil {
		return nil, err
	}
	a := &Adapter{
		id:      source,
		rootKey: "mcpServers",
		schema:  schemaStandard,
	}
	if _, ok := root["mcpServers"]; ok {
		return a.parseMCPMap(root, source)
	}
	var servers []models.MCPServer
	keys := make([]string, 0, len(root))
	for k := range root {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if entry, ok := root[k].(map[string]any); ok {
			if srv, valid := a.parseMCPEntry(k, entry); valid {
				servers = append(servers, srv)
			}
		}
	}
	return servers, nil
}

// RenderStandardMCPConfig encodes servers into Antigravity `mcp_config.json` format (`{"mcpServers":{...}}`).
func RenderStandardMCPConfig(servers []models.MCPServer) ([]byte, error) {
	mcpMap := make(map[string]any, len(servers))
	for _, srv := range servers {
		key := strings.TrimSpace(srv.Slug)
		if key == "" {
			key = models.NormalizeSlug(srv.Name)
		}
		if key == "" {
			continue
		}
		entry, err := standardMCPAdapter.buildMCPEntry(srv)
		if err != nil {
			return nil, fmt.Errorf("encode mcp %q: %w", key, err)
		}
		mcpMap[key] = entry
	}
	return encodeConfigMap(formatJSON, map[string]any{"mcpServers": mcpMap})
}
