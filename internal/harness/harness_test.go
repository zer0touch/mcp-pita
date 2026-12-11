package harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/zer0touch/mcp-pita/internal/models"
)

func newTestEnv(t *testing.T, goos string) (Env, string) {
	t.Helper()
	home := t.TempDir()
	return Env{
		HomeDir: home,
		GOOS:    goos,
	}, home
}

func TestRegistryRegistrationsAndOrder(t *testing.T) {
	env, _ := newTestEnv(t, "darwin")
	r := NewRegistry(env)

	wantOrder := []string{
		"antigravity",
		"claude-code",
		"claude-desktop",
		"codex",
		"gemini-cli",
		"cursor",
		"windsurf",
		"vscode-copilot",
		"opencode",
		"cline",
		"roo-code",
		"zed",
		"orca",
	}

	gotIDs := r.IDs()
	if !reflect.DeepEqual(gotIDs, wantOrder) {
		t.Fatalf("IDs() = %v, want %v", gotIDs, wantOrder)
	}

	infos := r.List("")
	if len(infos) != 13 {
		t.Fatalf("List(\"\") returned %d harnesses, want 13", len(infos))
	}
	for i, info := range infos {
		if info.ID != wantOrder[i] {
			t.Errorf("infos[%d].ID = %q, want %q", i, info.ID, wantOrder[i])
		}
		if !info.SupportsGlobal {
			t.Errorf("harness %q should support global scope", info.ID)
		}
		if info.ID == "antigravity" {
			if !info.SupportsPlugins || info.GlobalPluginsDir == "" || info.ProjectPluginsDir == "" {
				t.Errorf("antigravity should expose plugin paths in Info, got %+v", info)
			}
		} else if info.SupportsPlugins {
			t.Errorf("unexpected SupportsPlugins=true on harness %q", info.ID)
		}
		if info.ID == "claude-desktop" {
			if info.SupportsProject || info.SupportsSkills {
				t.Errorf("claude-desktop should have SupportsProject=false, SupportsSkills=false, got %+v", info)
			}
			if info.ProjectMCPPath != "" || info.GlobalSkillsDir != "" || info.ProjectSkillsDir != "" {
				t.Errorf("claude-desktop should omit project/skills paths, got %+v", info)
			}
		} else {
			if !info.SupportsProject || !info.SupportsSkills {
				t.Errorf("harness %q should support project and skills, got %+v", info.ID, info)
			}
			if info.ProjectMCPPath == "" || info.GlobalSkillsDir == "" || info.ProjectSkillsDir == "" {
				t.Errorf("harness %q missing paths in Info: %+v", info.ID, info)
			}
		}
		if info.ID == "codex" {
			if info.ConfigFormat != "toml" {
				t.Errorf("codex ConfigFormat = %q, want toml", info.ConfigFormat)
			}
		} else if info.ConfigFormat != "json" {
			t.Errorf("%s ConfigFormat = %q, want json", info.ID, info.ConfigFormat)
		}
	}

	// Verify metadata expectations for specific vendors/names.
	if a, ok := r.Get("vscode-copilot"); !ok || a.Name() != "VS Code / GitHub Copilot" || a.Vendor() != "Microsoft / GitHub" {
		t.Fatalf("unexpected vscode-copilot adapter: ok=%v, adapter=%+v", ok, a)
	}
	if a, ok := r.Get("opencode"); !ok || a.Name() != "OpenCode" || a.Vendor() != "SST / Anomaly" {
		t.Fatalf("unexpected opencode adapter: ok=%v, adapter=%+v", ok, a)
	}
	if a, ok := r.Get("zed"); !ok || a.Name() != "Zed" || a.Vendor() != "Zed Industries" {
		t.Fatalf("unexpected zed adapter: ok=%v, adapter=%+v", ok, a)
	}
	if a, ok := r.Get("orca"); !ok || a.Name() != "Orca" || a.Vendor() != "Orca" {
		t.Fatalf("unexpected orca adapter: ok=%v, adapter=%+v", ok, a)
	} else if markers := a.ProjectMarkers(); !reflect.DeepEqual(markers, []string{".orca", "orca.yaml", ".orca/mcp.json"}) {
		t.Fatalf("unexpected orca project markers: %v", markers)
	}
}

func TestOSSpecificPaths(t *testing.T) {
	home := t.TempDir()
	customWinAppData := filepath.Join(t.TempDir(), "CustomRoaming")
	proj := filepath.Join(t.TempDir(), "my-project")

	tests := []struct {
		name           string
		env            Env
		harnessID      string
		wantGlobalMCP  string
		wantProjectMCP string
		wantGlobalSk   string
		wantProjectSk  string
	}{
		{
			name:           "antigravity darwin",
			env:            Env{HomeDir: home, GOOS: "darwin"},
			harnessID:      "antigravity",
			wantGlobalMCP:  filepath.Join(home, ".gemini", "antigravity", "mcp_config.json"),
			wantProjectMCP: filepath.Join(proj, ".agents", "mcp_config.json"),
			wantGlobalSk:   filepath.Join(home, ".agents", "skills"),
			wantProjectSk:  filepath.Join(proj, ".agents", "skills"),
		},
		{
			name:           "claude-code linux",
			env:            Env{HomeDir: home, GOOS: "linux"},
			harnessID:      "claude-code",
			wantGlobalMCP:  filepath.Join(home, ".claude.json"),
			wantProjectMCP: filepath.Join(proj, ".mcp.json"),
			wantGlobalSk:   filepath.Join(home, ".claude", "skills"),
			wantProjectSk:  filepath.Join(proj, ".claude", "skills"),
		},
		{
			name:          "claude-desktop darwin",
			env:           Env{HomeDir: home, GOOS: "darwin"},
			harnessID:     "claude-desktop",
			wantGlobalMCP: filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json"),
		},
		{
			name:          "claude-desktop windows default appdata",
			env:           Env{HomeDir: home, GOOS: "windows"},
			harnessID:     "claude-desktop",
			wantGlobalMCP: filepath.Join(home, "AppData", "Roaming", "Claude", "claude_desktop_config.json"),
		},
		{
			name:          "claude-desktop windows custom appdata",
			env:           Env{HomeDir: home, AppDataDir: customWinAppData, GOOS: "windows"},
			harnessID:     "claude-desktop",
			wantGlobalMCP: filepath.Join(customWinAppData, "Claude", "claude_desktop_config.json"),
		},
		{
			name:          "claude-desktop linux",
			env:           Env{HomeDir: home, GOOS: "linux"},
			harnessID:     "claude-desktop",
			wantGlobalMCP: filepath.Join(home, ".config", "Claude", "claude_desktop_config.json"),
		},
		{
			name:           "codex darwin",
			env:            Env{HomeDir: home, GOOS: "darwin"},
			harnessID:      "codex",
			wantGlobalMCP:  filepath.Join(home, ".codex", "config.toml"),
			wantProjectMCP: filepath.Join(proj, ".codex", "config.toml"),
			wantGlobalSk:   filepath.Join(home, ".codex", "skills"),
			wantProjectSk:  filepath.Join(proj, ".codex", "skills"),
		},
		{
			name:           "gemini-cli darwin",
			env:            Env{HomeDir: home, GOOS: "darwin"},
			harnessID:      "gemini-cli",
			wantGlobalMCP:  filepath.Join(home, ".gemini", "settings.json"),
			wantProjectMCP: filepath.Join(proj, ".gemini", "settings.json"),
			wantGlobalSk:   filepath.Join(home, ".gemini", "skills"),
			wantProjectSk:  filepath.Join(proj, ".gemini", "skills"),
		},
		{
			name:           "cursor darwin",
			env:            Env{HomeDir: home, GOOS: "darwin"},
			harnessID:      "cursor",
			wantGlobalMCP:  filepath.Join(home, ".cursor", "mcp.json"),
			wantProjectMCP: filepath.Join(proj, ".cursor", "mcp.json"),
			wantGlobalSk:   filepath.Join(home, ".cursor", "skills"),
			wantProjectSk:  filepath.Join(proj, ".cursor", "skills"),
		},
		{
			name:           "windsurf darwin",
			env:            Env{HomeDir: home, GOOS: "darwin"},
			harnessID:      "windsurf",
			wantGlobalMCP:  filepath.Join(home, ".codeium", "windsurf", "mcp_config.json"),
			wantProjectMCP: filepath.Join(proj, ".windsurf", "mcp_config.json"),
			wantGlobalSk:   filepath.Join(home, ".codeium", "windsurf", "skills"),
			wantProjectSk:  filepath.Join(proj, ".windsurf", "skills"),
		},
		{
			name:           "vscode-copilot darwin",
			env:            Env{HomeDir: home, GOOS: "darwin"},
			harnessID:      "vscode-copilot",
			wantGlobalMCP:  filepath.Join(home, "Library", "Application Support", "Code", "User", "mcp.json"),
			wantProjectMCP: filepath.Join(proj, ".vscode", "mcp.json"),
			wantGlobalSk:   filepath.Join(home, ".copilot", "skills"),
			wantProjectSk:  filepath.Join(proj, ".github", "skills"),
		},
		{
			name:           "vscode-copilot windows custom appdata",
			env:            Env{HomeDir: home, AppDataDir: customWinAppData, GOOS: "windows"},
			harnessID:      "vscode-copilot",
			wantGlobalMCP:  filepath.Join(customWinAppData, "Code", "User", "mcp.json"),
			wantProjectMCP: filepath.Join(proj, ".vscode", "mcp.json"),
			wantGlobalSk:   filepath.Join(home, ".copilot", "skills"),
			wantProjectSk:  filepath.Join(proj, ".github", "skills"),
		},
		{
			name:           "vscode-copilot linux",
			env:            Env{HomeDir: home, GOOS: "linux"},
			harnessID:      "vscode-copilot",
			wantGlobalMCP:  filepath.Join(home, ".config", "Code", "User", "mcp.json"),
			wantProjectMCP: filepath.Join(proj, ".vscode", "mcp.json"),
			wantGlobalSk:   filepath.Join(home, ".copilot", "skills"),
			wantProjectSk:  filepath.Join(proj, ".github", "skills"),
		},
		{
			name:           "opencode darwin",
			env:            Env{HomeDir: home, GOOS: "darwin"},
			harnessID:      "opencode",
			wantGlobalMCP:  filepath.Join(home, ".config", "opencode", "opencode.json"),
			wantProjectMCP: filepath.Join(proj, "opencode.json"),
			wantGlobalSk:   filepath.Join(home, ".config", "opencode", "skills"),
			wantProjectSk:  filepath.Join(proj, ".opencode", "skills"),
		},
		{
			name:           "cline windows custom appdata",
			env:            Env{HomeDir: home, AppDataDir: customWinAppData, GOOS: "windows"},
			harnessID:      "cline",
			wantGlobalMCP:  filepath.Join(customWinAppData, "Code", "User", "globalStorage", "saoudrizwan.claude-dev", "settings", "cline_mcp_settings.json"),
			wantProjectMCP: filepath.Join(proj, ".cline", "mcp.json"),
			wantGlobalSk:   filepath.Join(home, ".cline", "skills"),
			wantProjectSk:  filepath.Join(proj, ".cline", "skills"),
		},
		{
			name:           "roo-code linux",
			env:            Env{HomeDir: home, GOOS: "linux"},
			harnessID:      "roo-code",
			wantGlobalMCP:  filepath.Join(home, ".config", "Code", "User", "globalStorage", "rooveterinaryinc.roo-cline", "settings", "mcp_settings.json"),
			wantProjectMCP: filepath.Join(proj, ".roo", "mcp.json"),
			wantGlobalSk:   filepath.Join(home, ".roo", "skills"),
			wantProjectSk:  filepath.Join(proj, ".roo", "skills"),
		},
		{
			name:           "zed darwin",
			env:            Env{HomeDir: home, GOOS: "darwin"},
			harnessID:      "zed",
			wantGlobalMCP:  filepath.Join(home, ".config", "zed", "settings.json"),
			wantProjectMCP: filepath.Join(proj, ".zed", "settings.json"),
			wantGlobalSk:   filepath.Join(home, ".config", "zed", "skills"),
			wantProjectSk:  filepath.Join(proj, ".zed", "skills"),
		},
		{
			name:           "orca darwin",
			env:            Env{HomeDir: home, GOOS: "darwin"},
			harnessID:      "orca",
			wantGlobalMCP:  filepath.Join(home, ".orca", "mcp.json"),
			wantProjectMCP: filepath.Join(proj, ".orca", "mcp.json"),
			wantGlobalSk:   filepath.Join(home, ".agents", "skills"),
			wantProjectSk:  filepath.Join(proj, ".agents", "skills"),
		},
		{
			name:           "orca linux",
			env:            Env{HomeDir: home, GOOS: "linux"},
			harnessID:      "orca",
			wantGlobalMCP:  filepath.Join(home, ".orca", "mcp.json"),
			wantProjectMCP: filepath.Join(proj, ".orca", "mcp.json"),
			wantGlobalSk:   filepath.Join(home, ".agents", "skills"),
			wantProjectSk:  filepath.Join(proj, ".agents", "skills"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := NewRegistry(tc.env)
			a, ok := r.Get(tc.harnessID)
			if !ok {
				t.Fatalf("missing adapter %q", tc.harnessID)
			}

			gotGlobalMCP, err := a.MCPPath(r.Env(), models.ScopeGlobal, "")
			if err != nil {
				t.Fatalf("MCPPath(global): %v", err)
			}
			if gotGlobalMCP != tc.wantGlobalMCP {
				t.Errorf("GlobalMCP = %q, want %q", gotGlobalMCP, tc.wantGlobalMCP)
			}

			if tc.wantProjectMCP != "" {
				gotProjMCP, err := a.MCPPath(r.Env(), models.ScopeProject, proj)
				if err != nil {
					t.Fatalf("MCPPath(project): %v", err)
				}
				if gotProjMCP != tc.wantProjectMCP {
					t.Errorf("ProjectMCP = %q, want %q", gotProjMCP, tc.wantProjectMCP)
				}
			} else {
				if _, err := a.MCPPath(r.Env(), models.ScopeProject, proj); err == nil {
					t.Errorf("expected error for project MCPPath on %q", tc.harnessID)
				}
			}

			if tc.wantGlobalSk != "" {
				gotGlobalSk, err := a.SkillsDir(r.Env(), models.ScopeGlobal, "")
				if err != nil {
					t.Fatalf("SkillsDir(global): %v", err)
				}
				if gotGlobalSk != tc.wantGlobalSk {
					t.Errorf("GlobalSkills = %q, want %q", gotGlobalSk, tc.wantGlobalSk)
				}
			} else {
				if _, err := a.SkillsDir(r.Env(), models.ScopeGlobal, ""); err == nil {
					t.Errorf("expected error for global SkillsDir on %q", tc.harnessID)
				}
			}

			if tc.wantProjectSk != "" {
				gotProjSk, err := a.SkillsDir(r.Env(), models.ScopeProject, proj)
				if err != nil {
					t.Fatalf("SkillsDir(project): %v", err)
				}
				if gotProjSk != tc.wantProjectSk {
					t.Errorf("ProjectSkills = %q, want %q", gotProjSk, tc.wantProjectSk)
				}
			}
		})
	}
}

func TestDetectionAndResolveTargets(t *testing.T) {
	env, home := newTestEnv(t, "darwin")
	r := NewRegistry(env)

	// Clean environment: nothing detected globally or in empty project.
	emptyProj := t.TempDir()
	if got := r.DetectGlobal(); len(got) != 0 {
		t.Fatalf("expected no global harnesses in clean TempDir, got %v", got)
	}
	if got := r.DetectProject(emptyProj); len(got) != 0 {
		t.Fatalf("expected no project harnesses in empty dir, got %v", got)
	}

	// Auto resolution with nothing detected should return descriptive error listing supported IDs.
	if _, err := r.ResolveTargets([]string{"auto"}, models.ScopeProject, emptyProj); err == nil {
		t.Fatal("expected error for auto project resolve when nothing detected")
	} else if !strings.Contains(err.Error(), "antigravity") || !strings.Contains(err.Error(), "zed") || !strings.Contains(err.Error(), "orca") {
		t.Fatalf("expected error to list supported harness IDs, got: %v", err)
	}
	if _, err := r.ResolveTargets([]string{"auto"}, models.ScopeGlobal, ""); err == nil {
		t.Fatal("expected error for auto global resolve when nothing detected")
	}

	// Populate project markers for Antigravity, Claude Code, Codex, Cursor, OpenCode, VS Code Copilot.
	proj := t.TempDir()
	mustMkdir := func(rel string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(proj, rel), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite := func(rel, content string) {
		t.Helper()
		p := filepath.Join(proj, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustMkdir(".agents")
	mustWrite(".mcp.json", `{"mcpServers":{}}`)
	mustMkdir(".codex")
	mustMkdir(".cursor")
	mustWrite("opencode.json", `{}`)
	mustWrite(".github/copilot-instructions.md", "# instructions")

	detected := r.DetectProject(proj)
	wantProj := []string{"antigravity", "claude-code", "codex", "cursor", "vscode-copilot", "opencode"}
	if !reflect.DeepEqual(detected, wantProj) {
		t.Fatalf("DetectProject = %v, want %v", detected, wantProj)
	}

	resolvedAuto, err := r.ResolveTargets([]string{"auto"}, models.ScopeProject, proj)
	if err != nil {
		t.Fatalf("ResolveTargets(auto, project): %v", err)
	}
	if len(resolvedAuto) != len(wantProj) {
		t.Fatalf("ResolveTargets(auto) returned %d adapters, want %d", len(resolvedAuto), len(wantProj))
	}

	// Global detection: creating ~/.gemini/antigravity should detect antigravity without false-positive gemini-cli or claude-code.
	if err := os.MkdirAll(filepath.Join(home, ".gemini", "antigravity"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := r.DetectGlobal(); !reflect.DeepEqual(got, []string{"antigravity"}) {
		t.Fatalf("DetectGlobal with only ~/.gemini/antigravity = %v, want [antigravity]", got)
	}

	// Add ~/.claude.json, ~/.codex, and Claude Desktop dir.
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "Library", "Application Support", "Claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	wantGlobal := []string{"antigravity", "claude-code", "claude-desktop", "codex"}
	if got := r.DetectGlobal(); !reflect.DeepEqual(got, wantGlobal) {
		t.Fatalf("DetectGlobal = %v, want %v", got, wantGlobal)
	}

	// ResolveTargets "all": 13 for global, 12 for project.
	allGlobal, err := r.ResolveTargets([]string{"all"}, models.ScopeGlobal, "")
	if err != nil || len(allGlobal) != 13 {
		t.Fatalf("ResolveTargets(all, global) = (%d, %v), want 13", len(allGlobal), err)
	}
	allProject, err := r.ResolveTargets([]string{"all"}, models.ScopeProject, proj)
	if err != nil || len(allProject) != 12 {
		t.Fatalf("ResolveTargets(all, project) = (%d, %v), want 12", len(allProject), err)
	}

	// Unsupported scope & unknown ID errors.
	if _, err := r.ResolveTargets([]string{"claude-desktop"}, models.ScopeProject, proj); err == nil {
		t.Fatal("expected error for claude-desktop in project scope")
	}
	if _, err := r.ResolveTargets([]string{"nonexistent"}, models.ScopeGlobal, ""); err == nil {
		t.Fatal("expected error for unknown harness ID")
	}
	// Deduplication.
	dedup, err := r.ResolveTargets([]string{"cursor", "antigravity", "cursor"}, models.ScopeProject, proj)
	if err != nil || len(dedup) != 2 || dedup[0].ID() != "cursor" || dedup[1].ID() != "antigravity" {
		t.Fatalf("unexpected dedup result: %v, err=%v", dedup, err)
	}
}

func TestApplyAndRemoveMCPPreservingConfigs(t *testing.T) {
	env, home := newTestEnv(t, "darwin")
	r := NewRegistry(env)
	proj := t.TempDir()

	stdioServer := models.MCPServer{
		Slug:      "github",
		Name:      "GitHub",
		Transport: models.TransportStdio,
		Command:   "npx",
		Args:      []string{"-y", "@modelcontextprotocol/server-github"},
		Env:       map[string]string{"GITHUB_TOKEN": "${GITHUB_TOKEN}"},
		Cwd:       "/tmp/work",
	}
	remoteServer := models.MCPServer{
		Slug:      "docs-sse",
		Name:      "Docs SSE",
		Transport: models.TransportSSE,
		URL:       "https://mcp.example.com/sse?v=1&mode=read",
		Headers:   map[string]string{"Authorization": "Bearer ${DOCS_TOKEN}"},
	}

	// 1. Antigravity global + project preserving existing keys.
	agGlobalPath := filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")
	if err := os.MkdirAll(filepath.Dir(agGlobalPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agGlobalPath, []byte(`{
  "theme": "dark",
  "mcpServers": {
    "other-server": {"command": "uvx", "args": ["mcp-other"]}
  }
}`), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := r.ApplyMCP("antigravity", stdioServer, models.ScopeGlobal, "")
	if err != nil || res.Action != "applied" || res.TargetPath != agGlobalPath {
		t.Fatalf("ApplyMCP(antigravity global) = (%+v, %v)", res, err)
	}
	// Verify permissions preserved (0600).
	if st, err := os.Stat(agGlobalPath); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("expected file mode 0600 preserved, got %v (err=%v)", st.Mode().Perm(), err)
	}

	agRoot := mustReadJSONMap(t, agGlobalPath)
	if agRoot["theme"] != "dark" {
		t.Fatalf("lost unrelated key 'theme': %+v", agRoot)
	}
	agServers := agRoot["mcpServers"].(map[string]any)
	if _, ok := agServers["other-server"]; !ok {
		t.Fatalf("lost existing server 'other-server': %+v", agServers)
	}
	if _, ok := agServers["github"]; !ok {
		t.Fatalf("missing applied server 'github': %+v", agServers)
	}

	// Antigravity project scope + RemoveMCP.
	if res, err := r.ApplyMCP("antigravity", remoteServer, models.ScopeProject, proj); err != nil || res.Action != "applied" {
		t.Fatalf("ApplyMCP(antigravity project) = (%+v, %v)", res, err)
	}
	// Ensure HTML escaping is disabled for URL query '&'.
	rawAGProj, _ := os.ReadFile(filepath.Join(proj, ".agents", "mcp_config.json"))
	if strings.Contains(string(rawAGProj), `\u0026`) {
		t.Fatalf("unexpected escaped ampersand in JSON output: %s", string(rawAGProj))
	}

	if res, err := r.RemoveMCP("antigravity", "github", models.ScopeGlobal, ""); err != nil || res.Action != "removed" {
		t.Fatalf("RemoveMCP(antigravity global) = (%+v, %v)", res, err)
	}
	agRootAfter := mustReadJSONMap(t, agGlobalPath)
	if agRootAfter["theme"] != "dark" {
		t.Fatalf("RemoveMCP clobbered unrelated key 'theme': %+v", agRootAfter)
	}
	if _, ok := agRootAfter["mcpServers"].(map[string]any)["other-server"]; !ok {
		t.Fatalf("RemoveMCP clobbered 'other-server': %+v", agRootAfter)
	}
	if _, ok := agRootAfter["mcpServers"].(map[string]any)["github"]; ok {
		t.Fatalf("github should have been removed: %+v", agRootAfter)
	}

	// 2. Claude Code global (~/.claude.json) + project (.mcp.json).
	claudeGlobal := filepath.Join(home, ".claude.json")
	if err := os.WriteFile(claudeGlobal, []byte(`{
  "numStartups": 17,
  "projects": {"/work/app": {"allowedTools": ["Bash"]}},
  "mcpServers": {"other-server": {"command": "node", "args": ["srv.js"]}}
}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err := r.ApplyMCP("claude-code", stdioServer, models.ScopeGlobal, ""); err != nil || res.Action != "applied" {
		t.Fatalf("ApplyMCP(claude-code global) = (%+v, %v)", res, err)
	}
	claudeRoot := mustReadJSONMap(t, claudeGlobal)
	if claudeRoot["numStartups"] == nil || claudeRoot["projects"] == nil {
		t.Fatalf("claude-code global metadata lost: %+v", claudeRoot)
	}
	if len(claudeRoot["mcpServers"].(map[string]any)) != 2 {
		t.Fatalf("expected 2 servers in ~/.claude.json, got %+v", claudeRoot["mcpServers"])
	}
	if res, err := r.ApplyMCP("claude-code", stdioServer, models.ScopeProject, proj); err != nil || res.Action != "applied" {
		t.Fatalf("ApplyMCP(claude-code project) = (%+v, %v)", res, err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".mcp.json")); err != nil {
		t.Fatalf("expected .mcp.json created: %v", err)
	}

	// 3. Codex (TOML) preserving top-level model, projects, and existing server.
	codexPath := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(codexPath), 0o755); err != nil {
		t.Fatal(err)
	}
	existingTOML := `model = "o3"
approval_mode = "suggest"

[projects."/tmp/demo"]
trust_level = "trusted"

[mcp_servers.other-server]
command = "python3"
args = ["-m", "other"]
enabled = true
`
	if err := os.WriteFile(codexPath, []byte(existingTOML), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err := r.ApplyMCP("codex", stdioServer, models.ScopeGlobal, ""); err != nil || res.Action != "applied" {
		t.Fatalf("ApplyMCP(codex stdio) = (%+v, %v)", res, err)
	}
	if res, err := r.ApplyMCP("codex", remoteServer, models.ScopeGlobal, ""); err != nil || res.Action != "applied" {
		t.Fatalf("ApplyMCP(codex remote) = (%+v, %v)", res, err)
	}

	var codexMap map[string]any
	if _, err := toml.DecodeFile(codexPath, &codexMap); err != nil {
		t.Fatalf("decode codex config.toml: %v", err)
	}
	if codexMap["model"] != "o3" || codexMap["approval_mode"] != "suggest" {
		t.Fatalf("codex top-level keys lost: %+v", codexMap)
	}
	if _, ok := codexMap["projects"].(map[string]any)["/tmp/demo"]; !ok {
		t.Fatalf("codex [projects] table lost: %+v", codexMap)
	}
	codexServers := codexMap["mcp_servers"].(map[string]any)
	if _, ok := codexServers["other-server"]; !ok {
		t.Fatalf("codex other-server lost: %+v", codexServers)
	}
	ghEntry := codexServers["github"].(map[string]any)
	if ghEntry["command"] != "npx" || ghEntry["enabled"] != true || ghEntry["cwd"] != "/tmp/work" {
		t.Fatalf("unexpected codex github entry: %+v", ghEntry)
	}
	if ghEnv := ghEntry["env"].(map[string]any); ghEnv["GITHUB_TOKEN"] != "${GITHUB_TOKEN}" {
		t.Fatalf("unexpected codex env: %+v", ghEnv)
	}
	sseEntry := codexServers["docs-sse"].(map[string]any)
	if sseEntry["url"] != remoteServer.URL || sseEntry["http_headers"].(map[string]any)["Authorization"] != "Bearer ${DOCS_TOKEN}" {
		t.Fatalf("unexpected codex remote entry: %+v", sseEntry)
	}

	if res, err := r.RemoveMCP("codex", "github", models.ScopeGlobal, ""); err != nil || res.Action != "removed" {
		t.Fatalf("RemoveMCP(codex) = (%+v, %v)", res, err)
	}
	var codexAfter map[string]any
	if _, err := toml.DecodeFile(codexPath, &codexAfter); err != nil {
		t.Fatal(err)
	}
	if codexAfter["model"] != "o3" {
		t.Fatalf("codex model lost after RemoveMCP: %+v", codexAfter)
	}
	if _, ok := codexAfter["mcp_servers"].(map[string]any)["github"]; ok {
		t.Fatalf("codex github not removed")
	}
	if _, ok := codexAfter["mcp_servers"].(map[string]any)["other-server"]; !ok {
		t.Fatalf("codex other-server lost after RemoveMCP")
	}

	// 4. OpenCode (root key "mcp", type: "local", command: [cmd, ...args]).
	ocPath := filepath.Join(proj, "opencode.json")
	if err := os.WriteFile(ocPath, []byte(`{"theme":"dark","model":"anthropic/claude-sonnet-4","mcp":{"other-server":{"type":"remote","url":"https://other.local","enabled":true}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err := r.ApplyMCP("opencode", stdioServer, models.ScopeProject, proj); err != nil || res.Action != "applied" {
		t.Fatalf("ApplyMCP(opencode) = (%+v, %v)", res, err)
	}
	ocRoot := mustReadJSONMap(t, ocPath)
	if ocRoot["theme"] != "dark" || ocRoot["model"] != "anthropic/claude-sonnet-4" {
		t.Fatalf("opencode unrelated keys lost: %+v", ocRoot)
	}
	ocGitHub := ocRoot["mcp"].(map[string]any)["github"].(map[string]any)
	if ocGitHub["type"] != "local" || ocGitHub["enabled"] != true {
		t.Fatalf("unexpected opencode entry: %+v", ocGitHub)
	}
	wantCmd := []any{"npx", "-y", "@modelcontextprotocol/server-github"}
	if !reflect.DeepEqual(ocGitHub["command"], wantCmd) {
		t.Fatalf("opencode command = %#v, want %#v", ocGitHub["command"], wantCmd)
	}
	if ocGitHub["environment"].(map[string]any)["GITHUB_TOKEN"] != "${GITHUB_TOKEN}" {
		t.Fatalf("unexpected opencode environment: %+v", ocGitHub["environment"])
	}

	// 5. VS Code Copilot (root key "servers").
	vscPath := filepath.Join(proj, ".vscode", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(vscPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vscPath, []byte(`{"inputs":[{"id":"token","type":"promptString"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err := r.ApplyMCP("vscode-copilot", stdioServer, models.ScopeProject, proj); err != nil || res.Action != "applied" {
		t.Fatalf("ApplyMCP(vscode stdio) = (%+v, %v)", res, err)
	}
	if res, err := r.ApplyMCP("vscode-copilot", remoteServer, models.ScopeProject, proj); err != nil || res.Action != "applied" {
		t.Fatalf("ApplyMCP(vscode remote) = (%+v, %v)", res, err)
	}
	vscRoot := mustReadJSONMap(t, vscPath)
	if vscRoot["inputs"] == nil {
		t.Fatalf("vscode inputs preserved check failed: %+v", vscRoot)
	}
	vscServers := vscRoot["servers"].(map[string]any)
	if vscServers["github"].(map[string]any)["type"] != "stdio" {
		t.Fatalf("vscode stdio missing type=stdio: %+v", vscServers["github"])
	}
	if vscServers["docs-sse"].(map[string]any)["type"] != "sse" {
		t.Fatalf("vscode sse missing type=sse: %+v", vscServers["docs-sse"])
	}

	// 6. Zed (root key "context_servers", JSONC comments & trailing commas).
	zedPath := filepath.Join(home, ".config", "zed", "settings.json")
	if err := os.MkdirAll(filepath.Dir(zedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	zedJSONC := `{
  // Zed user settings
  "theme": "One Dark", /* block comment */
  "telemetry": {"metrics": false,},
  "context_servers": {
    "other-server": {
      "url": "https://other.example.com/mcp", // URL has // inside string!
    },
  },
}`
	if err := os.WriteFile(zedPath, []byte(zedJSONC), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err := r.ApplyMCP("zed", stdioServer, models.ScopeGlobal, ""); err != nil || res.Action != "applied" {
		t.Fatalf("ApplyMCP(zed) = (%+v, %v)", res, err)
	}
	zedRoot := mustReadJSONMap(t, zedPath)
	if zedRoot["theme"] != "One Dark" {
		t.Fatalf("zed theme lost: %+v", zedRoot)
	}
	zedServers := zedRoot["context_servers"].(map[string]any)
	if zedServers["other-server"].(map[string]any)["url"] != "https://other.example.com/mcp" {
		t.Fatalf("zed JSONC string URL corrupted or lost: %+v", zedServers["other-server"])
	}
	zedGH := zedServers["github"].(map[string]any)
	if zedGH["command"].(map[string]any)["path"] != "npx" {
		t.Fatalf("unexpected zed command schema: %+v", zedGH)
	}
	if _, ok := zedGH["settings"].(map[string]any); !ok {
		t.Fatalf("zed missing settings object: %+v", zedGH)
	}
}

func TestConfigSafetyEmptyAndCorruptedFiles(t *testing.T) {
	env, home := newTestEnv(t, "linux")
	r := NewRegistry(env)

	srv := models.MCPServer{
		Slug:      "fs",
		Transport: models.TransportStdio,
		Command:   "npx",
		Args:      []string{"-y", "@modelcontextprotocol/server-filesystem", "/tmp"},
	}

	// Empty whitespace JSON file -> initializes {} cleanly.
	cursorPath := filepath.Join(home, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(cursorPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cursorPath, []byte("   \n\t  "), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err := r.ApplyMCP("cursor", srv, models.ScopeGlobal, ""); err != nil || res.Action != "applied" {
		t.Fatalf("ApplyMCP on whitespace JSON failed: %+v, %v", res, err)
	}

	// Empty whitespace TOML file -> initializes cleanly.
	codexPath := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(codexPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(codexPath, []byte("  \n  "), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err := r.ApplyMCP("codex", srv, models.ScopeGlobal, ""); err != nil || res.Action != "applied" {
		t.Fatalf("ApplyMCP on whitespace TOML failed: %+v, %v", res, err)
	}

	// Corrupted JSON file -> must error and NOT overwrite!
	geminiPath := filepath.Join(home, ".gemini", "settings.json")
	if err := os.MkdirAll(filepath.Dir(geminiPath), 0o755); err != nil {
		t.Fatal(err)
	}
	badJSON := "{ invalid json !!!"
	if err := os.WriteFile(geminiPath, []byte(badJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err := r.ApplyMCP("gemini-cli", srv, models.ScopeGlobal, ""); err == nil || res.Action != "error" {
		t.Fatalf("expected error on corrupted JSON, got (%+v, %v)", res, err)
	}
	after, _ := os.ReadFile(geminiPath)
	if string(after) != badJSON {
		t.Fatalf("corrupted JSON file was modified: %q", string(after))
	}

	// Corrupted TOML file -> must error and NOT overwrite!
	badTOML := "model = [unterminated"
	if err := os.WriteFile(codexPath, []byte(badTOML), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err := r.ApplyMCP("codex", srv, models.ScopeGlobal, ""); err == nil || res.Action != "error" {
		t.Fatalf("expected error on corrupted TOML, got (%+v, %v)", res, err)
	}
	afterTOML, _ := os.ReadFile(codexPath)
	if string(afterTOML) != badTOML {
		t.Fatalf("corrupted TOML file was modified: %q", string(afterTOML))
	}

	// RemoveMCP on non-existent file -> skipped.
	if res, err := r.RemoveMCP("windsurf", "fs", models.ScopeGlobal, ""); err != nil || res.Action != "skipped" {
		t.Fatalf("expected skipped on missing config file, got (%+v, %v)", res, err)
	}
}

func TestRenderMCPConfig(t *testing.T) {
	env, _ := newTestEnv(t, "darwin")
	r := NewRegistry(env)

	srv := models.MCPServer{
		Slug:      "pita",
		Transport: models.TransportHTTP,
		URL:       "http://127.0.0.1:8787/mcp",
		Headers:   map[string]string{"Authorization": "Bearer abc"},
	}

	format, snippet, err := r.RenderMCPConfig("codex", srv)
	if err != nil || format != "toml" || !strings.Contains(snippet, "[mcp_servers") || !strings.Contains(snippet, "http_headers") {
		t.Fatalf("RenderMCPConfig(codex) = (%q, %q, %v)", format, snippet, err)
	}

	format, snippet, err = r.RenderMCPConfig("opencode", srv)
	if err != nil || format != "json" || !strings.Contains(snippet, `"mcp"`) || !strings.Contains(snippet, `"remote"`) {
		t.Fatalf("RenderMCPConfig(opencode) = (%q, %q, %v)", format, snippet, err)
	}

	format, snippet, err = r.RenderMCPConfig("vscode-copilot", srv)
	if err != nil || format != "json" || !strings.Contains(snippet, `"servers"`) {
		t.Fatalf("RenderMCPConfig(vscode-copilot) = (%q, %q, %v)", format, snippet, err)
	}
}

func TestApplyAndRemoveSkillWithTraversalValidation(t *testing.T) {
	env, home := newTestEnv(t, "darwin")
	r := NewRegistry(env)
	proj := t.TempDir()

	skill := models.Skill{
		Slug:        "go-review",
		Name:        "Go Code Review",
		Description: "Checks Go idioms and race safety",
		Version:     "1.2.0",
		Author:      "zer0touch",
		Content:     "---\nname: Go Code Review\ndescription: Checks Go idioms and race safety\nversion: 1.2.0\nauthor: zer0touch\n---\n\nRun `go test -race ./...`.\n",
		Files: map[string]string{
			"scripts/helper.sh":   "#!/bin/sh\ngo vet ./...\n",
			"references/guide.md": "# Guide\n",
		},
	}

	// Install globally to Antigravity and project-locally to Claude Code.
	res, err := r.ApplySkill("antigravity", skill, models.ScopeGlobal, "")
	if err != nil || res.Action != "applied" {
		t.Fatalf("ApplySkill(antigravity) = (%+v, %v)", res, err)
	}
	wantDir := filepath.Join(home, ".agents", "skills", "go-review")
	if res.TargetPath != wantDir {
		t.Fatalf("TargetPath = %q, want %q", res.TargetPath, wantDir)
	}
	if b, err := os.ReadFile(filepath.Join(wantDir, "SKILL.md")); err != nil || string(b) != skill.Content {
		t.Fatalf("SKILL.md mismatch: err=%v, content=%q", err, string(b))
	}
	if b, err := os.ReadFile(filepath.Join(wantDir, "scripts", "helper.sh")); err != nil || string(b) != skill.Files["scripts/helper.sh"] {
		t.Fatalf("helper.sh mismatch: err=%v, content=%q", err, string(b))
	}

	// Re-apply with modified Files (old file should not linger after atomic directory swap).
	updated := skill
	updated.Files = map[string]string{"scripts/new.sh": "#!/bin/sh\necho ok\n"}
	if res, err := r.ApplySkill("antigravity", updated, models.ScopeGlobal, ""); err != nil || res.Action != "applied" {
		t.Fatalf("ApplySkill update failed: (%+v, %v)", res, err)
	}
	if _, err := os.Stat(filepath.Join(wantDir, "scripts", "helper.sh")); !os.IsNotExist(err) {
		t.Fatalf("expected old helper.sh removed on atomic swap, got err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(wantDir, "scripts", "new.sh")); err != nil {
		t.Fatalf("expected new.sh installed: %v", err)
	}

	// Empty Content synthesizes minimal YAML frontmatter.
	noContent := models.Skill{
		Slug:        "minimal",
		Name:        "Minimal Skill",
		Description: "Auto frontmatter",
	}
	if res, err := r.ApplySkill("claude-code", noContent, models.ScopeProject, proj); err != nil || res.Action != "applied" {
		t.Fatalf("ApplySkill(minimal) = (%+v, %v)", res, err)
	}
	minBytes, err := os.ReadFile(filepath.Join(proj, ".claude", "skills", "minimal", "SKILL.md"))
	if err != nil || !strings.HasPrefix(string(minBytes), "---\n") || !strings.Contains(string(minBytes), "Minimal Skill") {
		t.Fatalf("unexpected synthesized SKILL.md: err=%v, content=%q", err, string(minBytes))
	}

	// Traversal & invalid path rejections for Slug.
	badSlugs := []string{"../../evil", "../evil", "a/b", `a\b`, "/etc/pwn", ".", "..", ""}
	for _, bad := range badSlugs {
		s := skill
		s.Slug = bad
		s.Name = "" // force slug check without fallback
		if res, err := r.ApplySkill("antigravity", s, models.ScopeGlobal, ""); err == nil || res.Action != "error" {
			t.Errorf("expected ApplySkill to reject bad slug %q, got (%+v, %v)", bad, res, err)
		}
		if res, err := r.RemoveSkill("antigravity", bad, models.ScopeGlobal, ""); err == nil || res.Action != "error" {
			t.Errorf("expected RemoveSkill to reject bad slug %q, got (%+v, %v)", bad, res, err)
		}
	}

	// Traversal & invalid path rejections for Files.
	badFiles := []string{
		"../../evil",
		"scripts/../../evil.sh",
		"/etc/passwd",
		`scripts\evil.sh`,
		`C:\evil.sh`,
		"./scripts/a.sh",
		"",
		"scripts//a.sh",
	}
	for _, badFile := range badFiles {
		s := skill
		s.Slug = "safe-slug"
		s.Files = map[string]string{badFile: "pwn"}
		if res, err := r.ApplySkill("antigravity", s, models.ScopeGlobal, ""); err == nil || res.Action != "error" {
			t.Errorf("expected ApplySkill to reject bad file path %q, got (%+v, %v)", badFile, res, err)
		}
		if _, err := os.Stat(filepath.Join(home, ".agents", "skills", "safe-slug")); !os.IsNotExist(err) {
			t.Errorf("rejected ApplySkill left behind directory for %q", badFile)
		}
	}

	// Claude Desktop does not support skills.
	if res, err := r.ApplySkill("claude-desktop", skill, models.ScopeGlobal, ""); err == nil || res.Action != "error" {
		t.Fatalf("expected error applying skill to claude-desktop, got (%+v, %v)", res, err)
	}

	// RemoveSkill removes existing and skips missing.
	if res, err := r.RemoveSkill("antigravity", "go-review", models.ScopeGlobal, ""); err != nil || res.Action != "removed" {
		t.Fatalf("RemoveSkill = (%+v, %v)", res, err)
	}
	if _, err := os.Stat(wantDir); !os.IsNotExist(err) {
		t.Fatalf("skill dir still exists after RemoveSkill: %v", err)
	}
	if res, err := r.RemoveSkill("antigravity", "go-review", models.ScopeGlobal, ""); err != nil || res.Action != "skipped" {
		t.Fatalf("RemoveSkill second call = (%+v, %v), want skipped", res, err)
	}
}

func TestScanHarnessReverseImport(t *testing.T) {
	env, home := newTestEnv(t, "darwin")
	r := NewRegistry(env)
	proj := t.TempDir()

	// Seed standard JSON (Antigravity), TOML (Codex), OpenCode, VS Code, and Zed.
	stdioMCP := models.MCPServer{
		Slug:      "filesystem",
		Transport: models.TransportStdio,
		Command:   "npx",
		Args:      []string{"-y", "@modelcontextprotocol/server-filesystem", "/tmp"},
		Env:       map[string]string{"LOG_LEVEL": "info"},
		Cwd:       "/tmp",
	}
	httpMCP := models.MCPServer{
		Slug:      "remote-api",
		Transport: models.TransportHTTP,
		URL:       "https://api.example.com/mcp",
		Headers:   map[string]string{"X-Api-Key": "secret"},
	}

	for _, id := range []string{"antigravity", "codex", "opencode", "vscode-copilot", "zed"} {
		if _, err := r.ApplyMCP(id, stdioMCP, models.ScopeProject, proj); err != nil {
			t.Fatalf("ApplyMCP(%s stdio): %v", id, err)
		}
		if _, err := r.ApplyMCP(id, httpMCP, models.ScopeProject, proj); err != nil {
			t.Fatalf("ApplyMCP(%s http): %v", id, err)
		}
	}

	// Also apply a skill with frontmatter + auxiliary file to Antigravity global.
	skill := models.Skill{
		Slug:    "security-audit",
		Content: "---\nname: Security Audit\ndescription: Audits repos\nversion: 2.0.1\nauthor: Alice\n---\n\n# Security Audit\nInspect carefully.\n",
		Files: map[string]string{
			"scripts/check.sh": "#!/bin/sh\necho check\n",
		},
	}
	if _, err := r.ApplySkill("antigravity", skill, models.ScopeGlobal, ""); err != nil {
		t.Fatalf("ApplySkill: %v", err)
	}
	// Create an unrelated dir without SKILL.md that ScanHarness should ignore.
	if err := os.MkdirAll(filepath.Join(home, ".agents", "skills", "not-a-skill"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Scan project MCPs for all 5 different schemas.
	for _, id := range []string{"antigravity", "codex", "opencode", "vscode-copilot", "zed"} {
		mcps, skills, err := r.ScanHarness(id, models.ScopeProject, proj)
		if err != nil {
			t.Fatalf("ScanHarness(%s): %v", id, err)
		}
		if len(skills) != 0 {
			t.Errorf("ScanHarness(%s project) expected 0 skills, got %d", id, len(skills))
		}
		if len(mcps) != 2 {
			t.Fatalf("ScanHarness(%s) returned %d MCPs, want 2: %+v", id, len(mcps), mcps)
		}

		// Sorted by slug: filesystem, remote-api.
		fsSrv := mcps[0]
		if fsSrv.Slug != "filesystem" || fsSrv.Transport != models.TransportStdio || fsSrv.Command != "npx" {
			t.Errorf("%s scanned stdio mismatch: %+v", id, fsSrv)
		}
		if !reflect.DeepEqual(fsSrv.Args, stdioMCP.Args) {
			t.Errorf("%s scanned args = %v, want %v", id, fsSrv.Args, stdioMCP.Args)
		}
		if fsSrv.Env["LOG_LEVEL"] != "info" {
			t.Errorf("%s scanned env = %v", id, fsSrv.Env)
		}

		remSrv := mcps[1]
		if remSrv.Slug != "remote-api" || remSrv.Transport != models.TransportHTTP || remSrv.URL != httpMCP.URL {
			t.Errorf("%s scanned remote mismatch: %+v", id, remSrv)
		}
		if remSrv.Headers["X-Api-Key"] != "secret" {
			t.Errorf("%s scanned headers = %v", id, remSrv.Headers)
		}
	}

	// Scan Antigravity global skills.
	_, scannedSkills, err := r.ScanHarness("antigravity", models.ScopeGlobal, "")
	if err != nil {
		t.Fatalf("ScanHarness(antigravity global): %v", err)
	}
	if len(scannedSkills) != 1 {
		t.Fatalf("expected 1 skill, got %d: %+v", len(scannedSkills), scannedSkills)
	}
	gotSkill := scannedSkills[0]
	if gotSkill.Slug != "security-audit" ||
		gotSkill.Name != "Security Audit" ||
		gotSkill.Description != "Audits repos" ||
		gotSkill.Version != "2.0.1" ||
		gotSkill.Author != "Alice" {
		t.Fatalf("scanned skill metadata mismatch: %+v", gotSkill)
	}
	if gotSkill.Content != skill.Content || !reflect.DeepEqual(gotSkill.Files, skill.Files) {
		t.Fatalf("scanned skill content/files mismatch: %+v", gotSkill)
	}
	wantSHA := models.ComputeSkillSHA256(skill.Content, skill.Files)
	if gotSkill.SHA256 != wantSHA {
		t.Fatalf("scanned SHA256 = %q, want %q", gotSkill.SHA256, wantSHA)
	}

	// Scan Claude Desktop (global only, no skills).
	if _, _, err := r.ScanHarness("claude-desktop", models.ScopeProject, proj); err == nil {
		t.Fatal("expected error scanning claude-desktop in project scope")
	}
	if mcps, skills, err := r.ScanHarness("claude-desktop", models.ScopeGlobal, ""); err != nil || len(mcps) != 0 || len(skills) != 0 {
		t.Fatalf("unexpected ScanHarness(claude-desktop global) = (%v, %v, %v)", mcps, skills, err)
	}

	// Scan legacy URL aliases (serverUrl/httpUrl) and skill without YAML frontmatter.
	geminiProjPath := filepath.Join(proj, ".gemini", "settings.json")
	if err := os.MkdirAll(filepath.Dir(geminiProjPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(geminiProjPath, []byte(`{"mcpServers":{"legacy-ag":{"serverUrl":"https://ag.example/mcp"},"legacy-gem":{"httpUrl":"https://gem.example/mcp"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	plainSkillDir := filepath.Join(proj, ".gemini", "skills", "plain-skill")
	if err := os.MkdirAll(plainSkillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plainSkillDir, "SKILL.md"), []byte("# Plain Skill\nNo frontmatter.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gemMCPs, gemSkills, err := r.ScanHarness("gemini-cli", models.ScopeProject, proj)
	if err != nil {
		t.Fatalf("ScanHarness(gemini-cli): %v", err)
	}
	if len(gemMCPs) != 2 || gemMCPs[0].URL != "https://ag.example/mcp" || gemMCPs[1].URL != "https://gem.example/mcp" {
		t.Fatalf("unexpected legacy URL scan result: %+v", gemMCPs)
	}
	if len(gemSkills) != 1 || gemSkills[0].Name != "plain-skill" || gemSkills[0].Slug != "plain-skill" {
		t.Fatalf("unexpected plain skill scan result: %+v", gemSkills)
	}
}

func TestRemainingHarnessesAndListDetectionFlags(t *testing.T) {
	env, _ := newTestEnv(t, "linux")
	r := NewRegistry(env)
	proj := t.TempDir()

	srv := models.MCPServer{
		Slug:      "memory",
		Transport: models.TransportStdio,
		Command:   "npx",
		Args:      []string{"-y", "@modelcontextprotocol/server-memory"},
	}

	for _, id := range []string{"claude-desktop", "gemini-cli", "cursor", "windsurf", "cline", "roo-code"} {
		if res, err := r.ApplyMCP(id, srv, models.ScopeGlobal, ""); err != nil || res.Action != "applied" {
			t.Fatalf("ApplyMCP(%s global) = (%+v, %v)", id, res, err)
		}
		if id != "claude-desktop" {
			if res, err := r.ApplyMCP(id, srv, models.ScopeProject, proj); err != nil || res.Action != "applied" {
				t.Fatalf("ApplyMCP(%s project) = (%+v, %v)", id, res, err)
			}
		}
	}

	infos := r.List(proj)
	byID := make(map[string]models.HarnessInfo, len(infos))
	for _, info := range infos {
		byID[info.ID] = info
	}
	for _, id := range []string{"claude-desktop", "gemini-cli", "cursor", "windsurf", "cline", "roo-code"} {
		if !byID[id].DetectedGlobal {
			t.Errorf("expected %s DetectedGlobal=true after ApplyMCP", id)
		}
		if id != "claude-desktop" && !byID[id].DetectedProject {
			t.Errorf("expected %s DetectedProject=true after ApplyMCP", id)
		}
	}

	// Invalid rootKey type in config must return error without overwriting.
	badRootPath := filepath.Join(proj, ".cursor", "mcp.json")
	if err := os.WriteFile(badRootPath, []byte(`{"mcpServers": ["wrong"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApplyMCP("cursor", srv, models.ScopeProject, proj); err == nil {
		t.Fatal("expected error when mcpServers is an array")
	}

	// Smoke-check NewDefaultRegistry without writing anything.
	def := NewDefaultRegistry()
	if len(def.IDs()) != 13 {
		t.Fatalf("NewDefaultRegistry IDs = %d, want 13", len(def.IDs()))
	}
}

func TestOrcaHarness(t *testing.T) {
	t.Run("global and workspace MCP apply/remove preserving keys", func(t *testing.T) {
		env, home := newTestEnv(t, "darwin")
		r := NewRegistry(env)
		ws := t.TempDir()

		stdioMCP := models.MCPServer{
			Slug:      "filesystem",
			Name:      "Filesystem",
			Transport: models.TransportStdio,
			Command:   "npx",
			Args:      []string{"-y", "@modelcontextprotocol/server-filesystem", ws},
			Env:       map[string]string{"ROOT": ws},
		}
		httpMCP := models.MCPServer{
			Slug:      "orca-remote",
			Name:      "Orca Remote",
			Transport: models.TransportHTTP,
			URL:       "https://mcp.example.com/v1?a=1&b=2",
			Headers:   map[string]string{"Authorization": "Bearer ${TOKEN}"},
		}

		globalCfg := filepath.Join(home, ".orca", "mcp.json")
		if err := os.MkdirAll(filepath.Dir(globalCfg), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(globalCfg, []byte(`{
  "workspaceDefaults": {"agent": "claude-code"},
  "mcpServers": {
    "existing": {"command": "uvx", "args": ["mcp-existing"]}
  }
}`), 0o600); err != nil {
			t.Fatal(err)
		}

		res, err := r.ApplyMCP("orca", stdioMCP, models.ScopeGlobal, "")
		if err != nil || res.Action != "applied" || res.TargetPath != globalCfg {
			t.Fatalf("ApplyMCP(orca global) = (%+v, %v)", res, err)
		}
		if st, err := os.Stat(globalCfg); err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("expected 0600 file mode preserved, got %v (err=%v)", st.Mode().Perm(), err)
		}
		globalRoot := mustReadJSONMap(t, globalCfg)
		if globalRoot["workspaceDefaults"] == nil {
			t.Fatalf("lost unrelated key workspaceDefaults: %+v", globalRoot)
		}
		globalServers := globalRoot["mcpServers"].(map[string]any)
		if _, ok := globalServers["existing"]; !ok {
			t.Fatalf("lost existing server in ~/.orca/mcp.json: %+v", globalServers)
		}
		if _, ok := globalServers["filesystem"]; !ok {
			t.Fatalf("missing applied filesystem server in ~/.orca/mcp.json: %+v", globalServers)
		}

		wsCfg := filepath.Join(ws, ".orca", "mcp.json")
		if err := os.MkdirAll(filepath.Dir(wsCfg), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(wsCfg, []byte(`{"customKey":"keep","mcpServers":{"ws-keep":{"command":"node","args":["s.js"]}}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if res, err := r.ApplyMCP("orca", stdioMCP, models.ScopeProject, ws); err != nil || res.Action != "applied" || res.TargetPath != wsCfg {
			t.Fatalf("ApplyMCP(orca project stdio) = (%+v, %v)", res, err)
		}
		if res, err := r.ApplyMCP("orca", httpMCP, models.ScopeProject, ws); err != nil || res.Action != "applied" {
			t.Fatalf("ApplyMCP(orca project http) = (%+v, %v)", res, err)
		}
		wsRoot := mustReadJSONMap(t, wsCfg)
		if wsRoot["customKey"] != "keep" {
			t.Fatalf("lost unrelated key customKey in .orca/mcp.json: %+v", wsRoot)
		}
		wsServers := wsRoot["mcpServers"].(map[string]any)
		if _, ok := wsServers["ws-keep"]; !ok {
			t.Fatalf("lost existing ws-keep in .orca/mcp.json: %+v", wsServers)
		}
		if _, ok := wsServers["filesystem"]; !ok {
			t.Fatalf("missing filesystem in .orca/mcp.json: %+v", wsServers)
		}
		if _, ok := wsServers["orca-remote"]; !ok {
			t.Fatalf("missing orca-remote in .orca/mcp.json: %+v", wsServers)
		}

		// RenderMCPConfig produces standard mcpServers JSON snippet.
		format, snippet, err := r.RenderMCPConfig("orca", httpMCP)
		if err != nil || format != "json" || !strings.Contains(snippet, `"mcpServers"`) || !strings.Contains(snippet, `"orca-remote"`) {
			t.Fatalf("RenderMCPConfig(orca) = (%q, %q, %v)", format, snippet, err)
		}

		// RemoveMCP removes target server and preserves remaining keys/servers.
		if res, err := r.RemoveMCP("orca", "filesystem", models.ScopeGlobal, ""); err != nil || res.Action != "removed" {
			t.Fatalf("RemoveMCP(orca global) = (%+v, %v)", res, err)
		}
		globalAfter := mustReadJSONMap(t, globalCfg)
		if globalAfter["workspaceDefaults"] == nil {
			t.Fatalf("RemoveMCP global clobbered workspaceDefaults: %+v", globalAfter)
		}
		if _, ok := globalAfter["mcpServers"].(map[string]any)["filesystem"]; ok {
			t.Fatalf("filesystem should have been removed from ~/.orca/mcp.json")
		}
		if _, ok := globalAfter["mcpServers"].(map[string]any)["existing"]; !ok {
			t.Fatalf("RemoveMCP global clobbered existing server")
		}

		if res, err := r.RemoveMCP("orca", "orca-remote", models.ScopeProject, ws); err != nil || res.Action != "removed" {
			t.Fatalf("RemoveMCP(orca project) = (%+v, %v)", res, err)
		}
		wsAfter := mustReadJSONMap(t, wsCfg)
		if wsAfter["customKey"] != "keep" {
			t.Fatalf("RemoveMCP project clobbered customKey")
		}
		if _, ok := wsAfter["mcpServers"].(map[string]any)["orca-remote"]; ok {
			t.Fatalf("orca-remote should have been removed from .orca/mcp.json")
		}
		if _, ok := wsAfter["mcpServers"].(map[string]any)["ws-keep"]; !ok {
			t.Fatalf("RemoveMCP project clobbered ws-keep")
		}
	})

	t.Run("global and workspace skill apply/remove and ScanHarness", func(t *testing.T) {
		env, home := newTestEnv(t, "darwin")
		r := NewRegistry(env)
		ws := t.TempDir()

		skill := models.Skill{
			Slug:        "orca-helper",
			Name:        "Orca Helper",
			Description: "Manages Orca workspace conventions",
			Version:     "1.0.0",
			Author:      "zer0touch",
			Content:     "---\nname: Orca Helper\ndescription: Manages Orca workspace conventions\nversion: 1.0.0\nauthor: zer0touch\n---\n\n# Orca Helper\nFollow workspace rules.\n",
			Files: map[string]string{
				"references/notes.md": "# Notes\n",
			},
		}

		// Apply globally and into workspace.
		gRes, err := r.ApplySkill("orca", skill, models.ScopeGlobal, "")
		if err != nil || gRes.Action != "applied" {
			t.Fatalf("ApplySkill(orca global) = (%+v, %v)", gRes, err)
		}
		wantGlobalDir := filepath.Join(home, ".agents", "skills", "orca-helper")
		if gRes.TargetPath != wantGlobalDir {
			t.Fatalf("global TargetPath = %q, want %q", gRes.TargetPath, wantGlobalDir)
		}
		if b, err := os.ReadFile(filepath.Join(wantGlobalDir, "SKILL.md")); err != nil || string(b) != skill.Content {
			t.Fatalf("global SKILL.md mismatch: err=%v", err)
		}

		pRes, err := r.ApplySkill("orca", skill, models.ScopeProject, ws)
		if err != nil || pRes.Action != "applied" {
			t.Fatalf("ApplySkill(orca project) = (%+v, %v)", pRes, err)
		}
		wantProjDir := filepath.Join(ws, ".agents", "skills", "orca-helper")
		if pRes.TargetPath != wantProjDir {
			t.Fatalf("project TargetPath = %q, want %q", pRes.TargetPath, wantProjDir)
		}
		if b, err := os.ReadFile(filepath.Join(wantProjDir, "SKILL.md")); err != nil || string(b) != skill.Content {
			t.Fatalf("project SKILL.md mismatch: err=%v", err)
		}
		if b, err := os.ReadFile(filepath.Join(wantProjDir, "references", "notes.md")); err != nil || string(b) != "# Notes\n" {
			t.Fatalf("project auxiliary file mismatch: err=%v", err)
		}

		// Seed MCPs in both scopes and ScanHarness both scopes.
		mcpSrv := models.MCPServer{
			Slug:      "git-mcp",
			Transport: models.TransportStdio,
			Command:   "uvx",
			Args:      []string{"mcp-server-git"},
		}
		if _, err := r.ApplyMCP("orca", mcpSrv, models.ScopeGlobal, ""); err != nil {
			t.Fatalf("ApplyMCP(orca global): %v", err)
		}
		if _, err := r.ApplyMCP("orca", mcpSrv, models.ScopeProject, ws); err != nil {
			t.Fatalf("ApplyMCP(orca project): %v", err)
		}

		for _, tc := range []struct {
			name  string
			scope models.Scope
			dir   string
		}{
			{name: "global", scope: models.ScopeGlobal, dir: ""},
			{name: "project", scope: models.ScopeProject, dir: ws},
		} {
			mcps, skills, err := r.ScanHarness("orca", tc.scope, tc.dir)
			if err != nil {
				t.Fatalf("ScanHarness(orca %s): %v", tc.name, err)
			}
			if len(mcps) != 1 || mcps[0].Slug != "git-mcp" || mcps[0].Source != "orca" || mcps[0].Command != "uvx" {
				t.Fatalf("ScanHarness(orca %s) MCPs = %+v", tc.name, mcps)
			}
			if len(skills) != 1 || skills[0].Slug != "orca-helper" || skills[0].Source != "orca" || skills[0].Name != "Orca Helper" {
				t.Fatalf("ScanHarness(orca %s) Skills = %+v", tc.name, skills)
			}
			wantSHA := models.ComputeSkillSHA256(skill.Content, skill.Files)
			if skills[0].SHA256 != wantSHA {
				t.Fatalf("ScanHarness(orca %s) SHA256 = %q, want %q", tc.name, skills[0].SHA256, wantSHA)
			}
		}

		// RemoveSkill in both scopes.
		if res, err := r.RemoveSkill("orca", "orca-helper", models.ScopeProject, ws); err != nil || res.Action != "removed" {
			t.Fatalf("RemoveSkill(orca project) = (%+v, %v)", res, err)
		}
		if _, err := os.Stat(wantProjDir); !os.IsNotExist(err) {
			t.Fatalf("expected project skill dir removed, got err=%v", err)
		}
		if res, err := r.RemoveSkill("orca", "orca-helper", models.ScopeGlobal, ""); err != nil || res.Action != "removed" {
			t.Fatalf("RemoveSkill(orca global) = (%+v, %v)", res, err)
		}
		if _, err := os.Stat(wantGlobalDir); !os.IsNotExist(err) {
			t.Fatalf("expected global skill dir removed, got err=%v", err)
		}
	})

	t.Run("project marker detection", func(t *testing.T) {
		env, _ := newTestEnv(t, "darwin")
		r := NewRegistry(env)
		adapter, ok := r.Get("orca")
		if !ok {
			t.Fatal("missing orca adapter")
		}

		empty := t.TempDir()
		if adapter.DetectProject(empty) {
			t.Fatal("expected empty dir not to detect orca")
		}
		// .agents alone belongs to antigravity, not orca project markers.
		onlyAgents := t.TempDir()
		if err := os.MkdirAll(filepath.Join(onlyAgents, ".agents", "skills"), 0o755); err != nil {
			t.Fatal(err)
		}
		if adapter.DetectProject(onlyAgents) {
			t.Fatal("expected .agents alone not to trigger orca project detection")
		}

		for _, marker := range []string{".orca", "orca.yaml", ".orca/mcp.json"} {
			t.Run(marker, func(t *testing.T) {
				dir := t.TempDir()
				full := filepath.Join(dir, filepath.FromSlash(marker))
				if marker == ".orca" {
					if err := os.MkdirAll(full, 0o755); err != nil {
						t.Fatal(err)
					}
				} else {
					if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(full, []byte("{}"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				if !adapter.DetectProject(dir) {
					t.Fatalf("expected DetectProject to detect marker %q", marker)
				}
				detected := r.DetectProject(dir)
				if !containsString(detected, "orca") {
					t.Fatalf("Registry.DetectProject = %v, expected to include orca", detected)
				}
			})
		}
	})

	t.Run("hermetic global detection inside TempDir", func(t *testing.T) {
		// Even on hosts where ~/.orca or /Applications/Orca.app exist, an empty TempDir
		// must report DetectedGlobal=false for orca.
		cleanEnv, cleanHome := newTestEnv(t, "darwin")
		cleanReg := NewRegistry(cleanEnv)
		if got := cleanReg.DetectGlobal(); len(got) != 0 {
			t.Fatalf("expected empty DetectGlobal in clean TempDir, got %v", got)
		}
		// Creating ~/.agents alone must detect antigravity, NOT orca.
		if err := os.MkdirAll(filepath.Join(cleanHome, ".agents", "skills"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := cleanReg.DetectGlobal(); containsString(got, "orca") {
			t.Fatalf("expected ~/.agents alone not to detect orca, got %v", got)
		}

		cases := []struct {
			name   string
			goos   string
			create func(t *testing.T, env Env)
		}{
			{
				name: "dot-orca directory",
				goos: "darwin",
				create: func(t *testing.T, env Env) {
					if err := os.MkdirAll(filepath.Join(env.HomeDir, ".orca"), 0o755); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "orca workspaces directory",
				goos: "darwin",
				create: func(t *testing.T, env Env) {
					if err := os.MkdirAll(filepath.Join(env.HomeDir, "orca", "workspaces"), 0o755); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "orca projects directory",
				goos: "linux",
				create: func(t *testing.T, env Env) {
					if err := os.MkdirAll(filepath.Join(env.HomeDir, "orca", "projects"), 0o755); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "appdata orca directory",
				goos: "linux",
				create: func(t *testing.T, env Env) {
					norm := NormalizeEnv(env)
					if err := os.MkdirAll(filepath.Join(norm.AppDataDir, "orca"), 0o755); err != nil {
						t.Fatal(err)
					}
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				env, _ := newTestEnv(t, tc.goos)
				r := NewRegistry(env)
				if containsString(r.DetectGlobal(), "orca") {
					t.Fatal("expected clean TempDir not to detect orca")
				}
				tc.create(t, env)
				if !containsString(r.DetectGlobal(), "orca") {
					t.Fatalf("expected DetectGlobal to detect orca for %s, got %v", tc.name, r.DetectGlobal())
				}
				if !OrcaGlobalDetected(env) {
					t.Fatalf("expected OrcaGlobalDetected(env) = true for %s", tc.name)
				}
			})
		}
	})
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func mustReadJSONMap(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal %s: %v\nraw:\n%s", path, err, string(b))
	}
	return m
}
