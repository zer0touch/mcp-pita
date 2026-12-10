package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/models"
)

// Env injects filesystem and OS context into harness path resolution and detection.
// Tests should provide an isolated TempDir in HomeDir (and optionally AppDataDir) so
// the real $HOME is never touched; all global detection (including Orca's ~/.orca,
// ~/orca/workspaces, ~/orca/projects, and <AppData>/orca) stays scoped to Env.
type Env struct {
	HomeDir    string
	AppDataDir string // defaults on windows/mac/linux appropriately when empty
	GOOS       string // defaults to runtime.GOOS when empty
}

// NormalizeEnv returns a copy of env with empty GOOS, HomeDir, and AppDataDir fields
// populated from OS defaults while keeping explicit overrides intact.
func NormalizeEnv(env Env) Env {
	if env.GOOS == "" {
		env.GOOS = runtime.GOOS
	}
	if env.HomeDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			env.HomeDir = home
		}
	}
	if env.AppDataDir == "" && env.HomeDir != "" {
		switch env.GOOS {
		case "darwin":
			env.AppDataDir = filepath.Join(env.HomeDir, "Library", "Application Support")
		case "windows":
			env.AppDataDir = filepath.Join(env.HomeDir, "AppData", "Roaming")
		default:
			env.AppDataDir = filepath.Join(env.HomeDir, ".config")
		}
	}
	return env
}

// DefaultEnv returns a normalized Env bound to the current user's OS and home/config directories.
func DefaultEnv() Env {
	home, _ := os.UserHomeDir()
	appData := ""
	if runtime.GOOS == "windows" {
		appData = os.Getenv("APPDATA")
	} else if cfgDir, err := os.UserConfigDir(); err == nil {
		appData = cfgDir
	}
	return NormalizeEnv(Env{
		HomeDir:    home,
		AppDataDir: appData,
		GOOS:       runtime.GOOS,
	})
}

// Registry manages all supported AI coding harness adapters for a given Env.
type Registry struct {
	env      Env
	adapters []*Adapter
	byID     map[string]*Adapter
}

// NewRegistry creates a Registry configured with all 13 frontier coding harnesses
// in deterministic order using the provided Env.
func NewRegistry(env Env) *Registry {
	norm := NormalizeEnv(env)
	adapters := defaultAdapters()
	byID := make(map[string]*Adapter, len(adapters))
	for _, a := range adapters {
		byID[a.id] = a
	}
	return &Registry{
		env:      norm,
		adapters: adapters,
		byID:     byID,
	}
}

// NewDefaultRegistry creates a Registry bound to the current user's OS and home/config directories.
func NewDefaultRegistry() *Registry {
	return NewRegistry(DefaultEnv())
}

// Env returns the normalized environment used by the Registry.
func (r *Registry) Env() Env {
	return r.env
}

// IDs returns all supported harness IDs in deterministic registration order.
func (r *Registry) IDs() []string {
	ids := make([]string, len(r.adapters))
	for i, a := range r.adapters {
		ids[i] = a.id
	}
	return ids
}

// Get looks up a harness adapter by its canonical ID.
func (r *Registry) Get(id string) (*Adapter, bool) {
	a, ok := r.byID[strings.ToLower(strings.TrimSpace(id))]
	return a, ok
}

// List returns HarnessInfo metadata and detection status for all registered harnesses.
func (r *Registry) List(projectDir string) []models.HarnessInfo {
	out := make([]models.HarnessInfo, len(r.adapters))
	for i, a := range r.adapters {
		out[i] = a.Info(r.env, projectDir)
	}
	return out
}

// DetectProject returns the IDs of harnesses whose project markers exist in projectDir.
func (r *Registry) DetectProject(projectDir string) []string {
	if strings.TrimSpace(projectDir) == "" {
		return nil
	}
	var detected []string
	for _, a := range r.adapters {
		if a.DetectProject(projectDir) {
			detected = append(detected, a.id)
		}
	}
	return detected
}

// DetectGlobal returns the IDs of harnesses whose global directories or config files exist.
func (r *Registry) DetectGlobal() []string {
	var detected []string
	for _, a := range r.adapters {
		if a.DetectGlobal(r.env) {
			detected = append(detected, a.id)
		}
	}
	return detected
}

// ResolveTargets resolves target specifications ("auto", "all", or explicit harness IDs)
// for the requested scope, validating unknown IDs, unsupported scopes, and empty auto-detection.
func (r *Registry) ResolveTargets(targets []string, scope models.Scope, projectDir string) ([]*Adapter, error) {
	if scope != models.ScopeGlobal && scope != models.ScopeProject {
		return nil, fmt.Errorf("unsupported scope %q (must be global or project)", scope)
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("no target harnesses specified; use 'auto', 'all', or one of: %s", strings.Join(r.IDs(), ", "))
	}

	seen := make(map[string]bool, len(r.adapters))
	var resolved []*Adapter
	addAdapter := func(a *Adapter) {
		if !seen[a.id] {
			seen[a.id] = true
			resolved = append(resolved, a)
		}
	}

	for _, rawTarget := range targets {
		target := strings.ToLower(strings.TrimSpace(rawTarget))
		switch target {
		case "":
			return nil, fmt.Errorf("empty harness target; supported harness IDs: %s", strings.Join(r.IDs(), ", "))
		case "all":
			for _, a := range r.adapters {
				if a.SupportsScope(scope) {
					addAdapter(a)
				}
			}
		case "auto":
			var ids []string
			switch scope {
			case models.ScopeProject:
				if strings.TrimSpace(projectDir) == "" {
					return nil, fmt.Errorf("project directory is required for auto-detection in project scope; supported harness IDs: %s", strings.Join(r.IDs(), ", "))
				}
				ids = r.DetectProject(projectDir)
				if len(ids) == 0 {
					return nil, fmt.Errorf("no supported harnesses detected in project %q; supported harness IDs: %s", projectDir, strings.Join(r.IDs(), ", "))
				}
			case models.ScopeGlobal:
				ids = r.DetectGlobal()
				if len(ids) == 0 {
					return nil, fmt.Errorf("no supported harnesses detected globally; supported harness IDs: %s", strings.Join(r.IDs(), ", "))
				}
			}
			for _, id := range ids {
				if a, ok := r.Get(id); ok && a.SupportsScope(scope) {
					addAdapter(a)
				}
			}
		default:
			a, ok := r.Get(target)
			if !ok {
				return nil, fmt.Errorf("unknown harness %q; supported harness IDs: %s", rawTarget, strings.Join(r.IDs(), ", "))
			}
			if !a.SupportsScope(scope) {
				return nil, fmt.Errorf("harness %q does not support %s scope", a.id, scope)
			}
			addAdapter(a)
		}
	}

	if len(resolved) == 0 {
		return nil, fmt.Errorf("no harnesses matched targets %v for %s scope; supported harness IDs: %s", targets, scope, strings.Join(r.IDs(), ", "))
	}
	return resolved, nil
}

// RenderMCPConfig produces a formatted, copy-pasteable MCP configuration snippet
// using the target harness's native format ("json" or "toml") and schema.
func (r *Registry) RenderMCPConfig(harnessID string, mcp models.MCPServer) (format string, snippet string, err error) {
	adapter, ok := r.Get(harnessID)
	if !ok {
		return "", "", fmt.Errorf("unknown harness %q; supported harness IDs: %s", harnessID, strings.Join(r.IDs(), ", "))
	}
	slug, err := resolveMCPSlug(mcp)
	if err != nil {
		return "", "", err
	}
	mcp.Slug = slug

	entry, err := adapter.buildMCPEntry(mcp)
	if err != nil {
		return "", "", err
	}

	root := map[string]any{
		adapter.rootKey: map[string]any{
			slug: entry,
		},
	}
	encoded, err := encodeConfigMap(adapter.configFormat, root)
	if err != nil {
		return "", "", err
	}
	return adapter.configFormat, string(encoded), nil
}

// ApplyMCP atomically writes or updates a single MCP server entry in the target harness config,
// preserving all unrelated top-level keys and existing servers.
func (r *Registry) ApplyMCP(harnessID string, mcp models.MCPServer, scope models.Scope, projectDir string) (models.ApplyResult, error) {
	res := models.ApplyResult{
		HarnessID: harnessID,
		Scope:     scope,
	}

	adapter, ok := r.Get(harnessID)
	if !ok {
		err := fmt.Errorf("unknown harness %q; supported harness IDs: %s", harnessID, strings.Join(r.IDs(), ", "))
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	res.HarnessID = adapter.id
	res.HarnessName = adapter.name

	targetPath, err := adapter.MCPPath(r.env, scope, projectDir)
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	res.TargetPath = targetPath

	slug, err := resolveMCPSlug(mcp)
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	mcp.Slug = slug

	entry, err := adapter.buildMCPEntry(mcp)
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	root, _, mode, err := readConfigMap(targetPath, adapter.configFormat)
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	var servers map[string]any
	if rawSection, exists := root[adapter.rootKey]; exists && rawSection != nil {
		existing, ok := rawSection.(map[string]any)
		if !ok {
			err := fmt.Errorf("invalid config in %s: expected object/table for %q", targetPath, adapter.rootKey)
			res.Action = "error"
			res.Error = err.Error()
			return res, err
		}
		servers = existing
	} else {
		servers = map[string]any{}
	}

	servers[slug] = entry
	root[adapter.rootKey] = servers

	if err := writeConfigMapAtomic(targetPath, adapter.configFormat, root, mode); err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	res.Action = "applied"
	return res, nil
}

// RemoveMCP atomically removes an MCP server entry by slug from the target harness config,
// preserving all other top-level keys and servers.
func (r *Registry) RemoveMCP(harnessID string, slug string, scope models.Scope, projectDir string) (models.ApplyResult, error) {
	res := models.ApplyResult{
		HarnessID: harnessID,
		Scope:     scope,
	}

	adapter, ok := r.Get(harnessID)
	if !ok {
		err := fmt.Errorf("unknown harness %q; supported harness IDs: %s", harnessID, strings.Join(r.IDs(), ", "))
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	res.HarnessID = adapter.id
	res.HarnessName = adapter.name

	targetPath, err := adapter.MCPPath(r.env, scope, projectDir)
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	res.TargetPath = targetPath

	slug = strings.TrimSpace(slug)
	if slug == "" {
		err := fmt.Errorf("mcp server slug is required")
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	root, existed, mode, err := readConfigMap(targetPath, adapter.configFormat)
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	if !existed {
		res.Action = "skipped"
		return res, nil
	}

	rawSection, exists := root[adapter.rootKey]
	if !exists || rawSection == nil {
		res.Action = "skipped"
		return res, nil
	}
	servers, ok := rawSection.(map[string]any)
	if !ok {
		err := fmt.Errorf("invalid config in %s: expected object/table for %q", targetPath, adapter.rootKey)
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	if _, found := servers[slug]; !found {
		res.Action = "skipped"
		return res, nil
	}

	delete(servers, slug)
	if adapter.configFormat == formatTOML && len(servers) == 0 {
		delete(root, adapter.rootKey)
	}

	if err := writeConfigMapAtomic(targetPath, adapter.configFormat, root, mode); err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	res.Action = "removed"
	return res, nil
}

// ApplySkill validates skill slug and relative file paths strictly and installs
// SKILL.md and auxiliary files atomically into <skillsDir>/<slug>/.
func (r *Registry) ApplySkill(harnessID string, skill models.Skill, scope models.Scope, projectDir string) (models.ApplyResult, error) {
	res := models.ApplyResult{
		HarnessID: harnessID,
		Scope:     scope,
	}

	adapter, ok := r.Get(harnessID)
	if !ok {
		err := fmt.Errorf("unknown harness %q; supported harness IDs: %s", harnessID, strings.Join(r.IDs(), ", "))
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	res.HarnessID = adapter.id
	res.HarnessName = adapter.name

	skillsDir, err := adapter.SkillsDir(r.env, scope, projectDir)
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	slug, err := resolveSkillSlug(skill)
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	skill.Slug = slug

	targetDir, err := installSkillDirAtomic(skillsDir, slug, skill)
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	res.TargetPath = targetDir
	res.Action = "applied"
	return res, nil
}

// RemoveSkill validates slug strictly and removes <skillsDir>/<slug>/ if present.
func (r *Registry) RemoveSkill(harnessID string, slug string, scope models.Scope, projectDir string) (models.ApplyResult, error) {
	res := models.ApplyResult{
		HarnessID: harnessID,
		Scope:     scope,
	}

	adapter, ok := r.Get(harnessID)
	if !ok {
		err := fmt.Errorf("unknown harness %q; supported harness IDs: %s", harnessID, strings.Join(r.IDs(), ", "))
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	res.HarnessID = adapter.id
	res.HarnessName = adapter.name

	skillsDir, err := adapter.SkillsDir(r.env, scope, projectDir)
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	targetDir, removed, err := removeSkillDir(skillsDir, slug)
	res.TargetPath = targetDir
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	if !removed {
		res.Action = "skipped"
		return res, nil
	}
	res.Action = "removed"
	return res, nil
}

// ScanHarness inspects an existing harness config and skills directory for the given scope
// and reverse-imports all configured MCP servers and skill packages.
func (r *Registry) ScanHarness(harnessID string, scope models.Scope, projectDir string) ([]models.MCPServer, []models.Skill, error) {
	adapter, ok := r.Get(harnessID)
	if !ok {
		return nil, nil, fmt.Errorf("unknown harness %q; supported harness IDs: %s", harnessID, strings.Join(r.IDs(), ", "))
	}
	if !adapter.SupportsScope(scope) {
		return nil, nil, fmt.Errorf("harness %q does not support %s scope", adapter.id, scope)
	}

	mcpPath, err := adapter.MCPPath(r.env, scope, projectDir)
	if err != nil {
		return nil, nil, err
	}

	root, existed, _, err := readConfigMap(mcpPath, adapter.configFormat)
	if err != nil {
		return nil, nil, err
	}

	var mcps []models.MCPServer
	if existed {
		mcps, err = adapter.parseMCPMap(root, mcpPath)
		if err != nil {
			return nil, nil, err
		}
	}

	var skills []models.Skill
	if adapter.SupportsSkills() {
		skillsDir, err := adapter.SkillsDir(r.env, scope, projectDir)
		if err != nil {
			return nil, nil, err
		}
		skills, err = scanSkillsDir(skillsDir, adapter.id)
		if err != nil {
			return nil, nil, err
		}
	}

	return mcps, skills, nil
}
