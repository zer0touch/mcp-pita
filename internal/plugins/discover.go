package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
)

const (
	maxPluginTextFileBytes = 512 * 1024 // 512 KiB
)

// GlobalPluginsDir returns Antigravity's global user plugin installation root (~/.gemini/config/plugins).
func GlobalPluginsDir(env harness.Env) string {
	env = harness.NormalizeEnv(env)
	if env.HomeDir == "" {
		return ""
	}
	return filepath.Join(env.HomeDir, ".gemini", "config", "plugins")
}

// BuiltinPluginsDir returns Antigravity's read-only built-in plugins directory (~/.gemini/antigravity/builtin/plugins).
func BuiltinPluginsDir(env harness.Env) string {
	env = harness.NormalizeEnv(env)
	if env.HomeDir == "" {
		return ""
	}
	return filepath.Join(env.HomeDir, ".gemini", "antigravity", "builtin", "plugins")
}

// ProjectPluginsDir returns a project's Antigravity plugin root (<project>/.agents/plugins).
func ProjectPluginsDir(projectDir string) string {
	if strings.TrimSpace(projectDir) == "" {
		return ""
	}
	return filepath.Join(projectDir, ".agents", "plugins")
}

// ConfigJSONPath returns ~/.gemini/config/config.json (read-only toggle lookup).
func ConfigJSONPath(env harness.Env) string {
	env = harness.NormalizeEnv(env)
	if env.HomeDir == "" {
		return ""
	}
	return filepath.Join(env.HomeDir, ".gemini", "config", "config.json")
}

// DiscoverInstalled scans Antigravity's global, project, and optionally builtin plugin directories
// without mutating ~/.gemini/config/config.json.
func DiscoverInstalled(env harness.Env, projectDir string, includeBuiltin bool) ([]models.InstalledAntigravityPlugin, error) {
	env = harness.NormalizeEnv(env)
	disabledOverrides := readPluginEnabledOverrides(ConfigJSONPath(env))

	type rootSpec struct {
		dir      string
		scope    string
		readOnly bool
	}
	var roots []rootSpec
	if g := GlobalPluginsDir(env); g != "" {
		roots = append(roots, rootSpec{dir: g, scope: "global"})
	}
	if p := ProjectPluginsDir(projectDir); p != "" {
		roots = append(roots, rootSpec{dir: p, scope: "project"})
	}
	if includeBuiltin {
		if b := BuiltinPluginsDir(env); b != "" {
			roots = append(roots, rootSpec{dir: b, scope: "builtin", readOnly: true})
		}
	}

	var out []models.InstalledAntigravityPlugin
	for _, root := range roots {
		entries, err := os.ReadDir(root.dir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("read plugins directory %s: %w", root.dir, err)
		}

		for _, ent := range entries {
			dirName := ent.Name()
			if strings.HasPrefix(dirName, ".") {
				continue
			}
			fullDir := filepath.Join(root.dir, dirName)
			info, err := os.Stat(fullDir)
			if err != nil || !info.IsDir() {
				continue
			}
			plug, loadErr := LoadFromDir(fullDir)
			if loadErr != nil {
				continue
			}

			enabled := !plug.DisabledByDefault
			if ov, ok := disabledOverrides[dirName]; ok {
				enabled = ov
			}

			item := models.InstalledAntigravityPlugin{
				DirName:     dirName,
				Name:        plug.Name,
				DisplayName: plug.DisplayName,
				Version:     plug.Version,
				Description: plug.Description,
				Scope:       root.scope,
				Path:        fullDir,
				Enabled:     enabled,
				ReadOnly:    root.readOnly,
				HasHooks:    strings.TrimSpace(plug.HooksJSON) != "",
				CatalogSlug: plug.Slug,
			}
			for _, sk := range plug.Skills {
				item.Skills = append(item.Skills, sk.Slug)
			}
			for _, m := range plug.MCPServers {
				item.MCPServers = append(item.MCPServers, m.Slug)
			}
			for k := range plug.Agents {
				item.Agents = append(item.Agents, k)
			}
			for k := range plug.Rules {
				item.Rules = append(item.Rules, k)
			}
			sort.Strings(item.Agents)
			sort.Strings(item.Rules)
			out = append(out, item)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Scope == out[j].Scope {
			return out[i].DirName < out[j].DirName
		}
		return out[i].Scope < out[j].Scope
	})
	return out, nil
}

// readPluginEnabledOverrides inspects ~/.gemini/config/config.json read-only for plugins.<dir>.enabled booleans.
func readPluginEnabledOverrides(configPath string) map[string]bool {
	out := make(map[string]bool)
	if configPath == "" {
		return out
	}
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return out
	}
	var root map[string]any
	if err := json.Unmarshal(harness.StripJSONC(raw), &root); err != nil {
		return out
	}
	pluginsRaw, ok := root["plugins"].(map[string]any)
	if !ok {
		return out
	}
	for k, v := range pluginsRaw {
		if entry, ok := v.(map[string]any); ok {
			if en, ok := entry["enabled"].(bool); ok {
				out[k] = en
			}
		}
	}
	return out
}

// findManifestPath resolves plugin.json inside dir or standard extension metadata folders.
func findManifestPath(dir string) (string, error) {
	candidates := []string{
		filepath.Join(dir, "plugin.json"),
		filepath.Join(dir, ".antigravity-plugin", "plugin.json"),
		filepath.Join(dir, ".gemini-plugin", "plugin.json"),
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("plugin manifest (plugin.json) not found in %s", dir)
}

// LoadFromDir reads an Antigravity plugin bundle from a directory on disk without executing any scripts or hooks.
func LoadFromDir(dir string) (*models.AntigravityPlugin, error) {
	cleanDir := filepath.Clean(dir)
	st, err := os.Stat(cleanDir)
	if err != nil {
		return nil, fmt.Errorf("stat plugin dir %s: %w", cleanDir, err)
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", cleanDir)
	}

	manifestPath, err := findManifestPath(cleanDir)
	if err != nil {
		return nil, err
	}
	manifestRaw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read manifest %s: %w", manifestPath, err)
	}

	parsed, err := ParseManifest(manifestRaw)
	if err != nil {
		// Allow malformed manifest to still populate a basic plugin struct when validating? No, parse fail returns error for LoadFromDir.
		return nil, fmt.Errorf("%s: %w", manifestPath, err)
	}

	dirBase := filepath.Base(cleanDir)
	name := parsed.Name
	if name == "" {
		name = dirBase
	}
	slug := models.NormalizeSlug(name)
	if slug == "" {
		slug = models.NormalizeSlug(dirBase)
	}

	plug := &models.AntigravityPlugin{
		Slug:              slug,
		Name:              name,
		DisplayName:       parsed.DisplayName,
		Version:           parsed.Version,
		Description:       parsed.Description,
		Author:            parsed.Author,
		AuthorURL:         parsed.AuthorURL,
		Homepage:          parsed.Homepage,
		Repository:        parsed.Repository,
		Logo:              parsed.Logo,
		SuggestedPrompts:  parsed.SuggestedPrompts,
		DisabledByDefault: parsed.Disabled,
		ManifestJSON:      string(manifestRaw),
		Source:            cleanDir,
		ValidationStatus:  models.StatusPending,
	}

	if readmeRaw, err := os.ReadFile(filepath.Join(cleanDir, "README.md")); err == nil && utf8.Valid(readmeRaw) {
		plug.Readme = string(readmeRaw)
	}

	for _, mcpName := range []string{"mcp_config.json", "mcp.json"} {
		if mcpRaw, err := os.ReadFile(filepath.Join(cleanDir, mcpName)); err == nil {
			plug.MCPConfig = string(mcpRaw)
			if srvs, parseErr := harness.ParseStandardMCPConfig(mcpRaw, mcpName); parseErr == nil {
				plug.MCPServers = srvs
			}
			break
		}
	}
	if len(plug.MCPServers) == 0 && len(parsed.InlineMCPServers) > 0 {
		plug.MCPServers = parsed.InlineMCPServers
		if plug.MCPConfig == "" {
			if rendered, err := harness.RenderStandardMCPConfig(plug.MCPServers); err == nil {
				plug.MCPConfig = string(rendered)
			}
		}
	}

	if hooksRaw, err := os.ReadFile(filepath.Join(cleanDir, "hooks.json")); err == nil && utf8.Valid(hooksRaw) {
		plug.HooksJSON = string(hooksRaw)
	} else if hooksRaw, err := os.ReadFile(filepath.Join(cleanDir, "hooks", "hooks.json")); err == nil && utf8.Valid(hooksRaw) {
		plug.HooksJSON = string(hooksRaw)
	}

	rules, err := readTextTree(cleanDir, "rules")
	if err != nil {
		return nil, err
	}
	if len(rules) > 0 {
		plug.Rules = rules
	}

	agents, err := readTextTree(cleanDir, "agents")
	if err != nil {
		return nil, err
	}
	if len(agents) > 0 {
		plug.Agents = agents
	}

	if skills, err := harness.ScanSkillsDir(filepath.Join(cleanDir, "skills"), "antigravity"); err == nil && len(skills) > 0 {
		plug.Skills = skills
	}

	extra, err := readExtraTextFiles(cleanDir)
	if err != nil {
		return nil, err
	}
	if len(extra) > 0 {
		plug.ExtraFiles = extra
	}

	plug.SHA256 = models.ComputePluginSHA256(*plug)
	return plug, nil
}

func readTextTree(pluginDir, subDir string) (map[string]string, error) {
	root := filepath.Join(pluginDir, subDir)
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return nil, nil
	}
	out := make(map[string]string)
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxPluginTextFileBytes {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil || !utf8.Valid(raw) || strings.ContainsRune(string(raw), '\x00') {
			return nil
		}
		rel, err := filepath.Rel(pluginDir, path)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = string(raw)
		return nil
	})
	return out, walkErr
}

func readExtraTextFiles(pluginDir string) (map[string]string, error) {
	skipTop := map[string]bool{
		"plugin.json":     true,
		"README.md":       true,
		"mcp_config.json": true,
		"mcp.json":        true,
		"hooks.json":      true,
		"skills":          true,
		"rules":           true,
		"agents":          true,
	}
	out := make(map[string]string)
	walkErr := filepath.WalkDir(pluginDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == pluginDir {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(pluginDir, path)
		if err != nil {
			return err
		}
		slashRel := filepath.ToSlash(rel)
		top := strings.SplitN(slashRel, "/", 2)[0]
		if strings.HasPrefix(d.Name(), ".") || skipTop[top] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if slashRel == "hooks/hooks.json" {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxPluginTextFileBytes {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil || !utf8.Valid(raw) || strings.ContainsRune(string(raw), '\x00') {
			return nil
		}
		out[slashRel] = string(raw)
		return nil
	})
	return out, walkErr
}
