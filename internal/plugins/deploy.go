package plugins

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
)

// InstallPlugin atomically writes an Antigravity plugin bundle to ~/.gemini/config/plugins/<slug>
// (global) or <project>/.agents/plugins/<slug> (project). StatusFail plugins are strictly blocked.
func InstallPlugin(env harness.Env, p models.AntigravityPlugin, scope models.Scope, projectDir string) (models.ApplyResult, error) {
	res := models.ApplyResult{
		HarnessID:   "antigravity",
		HarnessName: "Google Antigravity",
		Scope:       scope,
	}

	if p.ValidationStatus == models.StatusFail {
		err := fmt.Errorf("plugin %q failed validation (risk %d) and cannot be deployed", p.Slug, p.RiskScore)
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	pluginsDir, err := resolveScopePluginsDir(env, scope, projectDir)
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	slug := models.NormalizeSlug(p.Slug)
	if slug == "" {
		slug = models.NormalizeSlug(p.Name)
	}
	if slug == "" {
		err := errors.New("plugin slug is required")
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	cleanRoot := filepath.Clean(pluginsDir)
	targetDir := filepath.Join(cleanRoot, slug)
	relTarget, err := filepath.Rel(cleanRoot, targetDir)
	if err != nil || relTarget != slug || strings.HasPrefix(relTarget, "..") || filepath.IsAbs(relTarget) {
		err := fmt.Errorf("plugin slug %q escapes target directory", slug)
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	res.TargetPath = targetDir

	// Validate all file relative paths up front before touching disk.
	writeFiles := make(map[string]string)
	manifest := strings.TrimSpace(p.ManifestJSON)
	if manifest == "" {
		manifest = RenderManifest(p)
	}
	writeFiles["plugin.json"] = manifest + "\n"

	if strings.TrimSpace(p.Readme) != "" {
		writeFiles["README.md"] = p.Readme
	}
	if strings.TrimSpace(p.MCPConfig) != "" {
		writeFiles["mcp_config.json"] = p.MCPConfig
	} else if len(p.MCPServers) > 0 {
		if rendered, rerr := harness.RenderStandardMCPConfig(p.MCPServers); rerr == nil {
			writeFiles["mcp_config.json"] = string(rendered)
		}
	}
	if strings.TrimSpace(p.HooksJSON) != "" {
		// Runtime plugin discovery strictly requires hooks.json at plugin root.
		writeFiles["hooks.json"] = p.HooksJSON
	}

	addNormalizedMap := func(src map[string]string, defaultPrefix string) {
		for k, v := range src {
			relKey := strings.TrimPrefix(filepath.ToSlash(k), "./")
			if defaultPrefix != "" && !strings.HasPrefix(relKey, defaultPrefix+"/") {
				relKey = defaultPrefix + "/" + relKey
			}
			writeFiles[relKey] = v
		}
	}
	addNormalizedMap(p.Rules, "rules")
	addNormalizedMap(p.Agents, "agents")
	for k, v := range p.ExtraFiles {
		writeFiles[strings.TrimPrefix(filepath.ToSlash(k), "./")] = v
	}

	for relPath := range writeFiles {
		if _, err := harness.ValidateSkillRelPath(targetDir, relPath); err != nil {
			res.Action = "error"
			res.Error = err.Error()
			return res, err
		}
	}

	if err := os.MkdirAll(cleanRoot, 0o755); err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, fmt.Errorf("create plugins dir %s: %w", cleanRoot, err)
	}

	stageDir, err := os.MkdirTemp(cleanRoot, ".mcp-pita-plugin-"+slug+"-*")
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stageDir)
		}
	}()
	_ = os.Chmod(stageDir, 0o755)

	keys := sortedStringMapKeys(writeFiles)
	for _, relPath := range keys {
		dst, err := harness.ValidateSkillRelPath(stageDir, relPath)
		if err != nil {
			res.Action = "error"
			res.Error = err.Error()
			return res, err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			res.Action = "error"
			res.Error = err.Error()
			return res, err
		}
		if err := os.WriteFile(dst, []byte(writeFiles[relPath]), 0o644); err != nil {
			res.Action = "error"
			res.Error = err.Error()
			return res, err
		}
	}

	if len(p.Skills) > 0 {
		skillsRoot := filepath.Join(stageDir, "skills")
		if err := os.MkdirAll(skillsRoot, 0o755); err != nil {
			res.Action = "error"
			res.Error = err.Error()
			return res, err
		}
		for _, sk := range p.Skills {
			skCopy := sk
			if skCopy.Slug == "" {
				skCopy.Slug = models.NormalizeSlug(skCopy.Name)
			}
			skDir := filepath.Join(skillsRoot, skCopy.Slug)
			if err := os.MkdirAll(skDir, 0o755); err != nil {
				res.Action = "error"
				res.Error = err.Error()
				return res, err
			}
			for fRel, fBody := range skCopy.Files {
				if fRel == "SKILL.md" {
					continue
				}
				dst, verr := harness.ValidateSkillRelPath(skDir, fRel)
				if verr != nil {
					res.Action = "error"
					res.Error = verr.Error()
					return res, verr
				}
				if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
					res.Action = "error"
					res.Error = err.Error()
					return res, err
				}
				if err := os.WriteFile(dst, []byte(fBody), 0o644); err != nil {
					res.Action = "error"
					res.Error = err.Error()
					return res, err
				}
			}
			md := harness.RenderSkillMarkdown(skCopy)
			if err := os.WriteFile(filepath.Join(skDir, "SKILL.md"), []byte(md), 0o644); err != nil {
				res.Action = "error"
				res.Error = err.Error()
				return res, err
			}
		}
	}

	// Atomically swap staging dir into targetDir.
	if _, err := os.Stat(targetDir); err == nil {
		backupDir, err := os.MkdirTemp(cleanRoot, ".mcp-pita-backup-"+slug+"-*")
		if err != nil {
			res.Action = "error"
			res.Error = err.Error()
			return res, err
		}
		if err := os.Remove(backupDir); err != nil {
			res.Action = "error"
			res.Error = err.Error()
			return res, err
		}
		if err := os.Rename(targetDir, backupDir); err != nil {
			res.Action = "error"
			res.Error = err.Error()
			return res, err
		}
		if err := os.Rename(stageDir, targetDir); err != nil {
			_ = os.Rename(backupDir, targetDir)
			res.Action = "error"
			res.Error = err.Error()
			return res, err
		}
		cleanupStage = false
		_ = os.RemoveAll(backupDir)
	} else if errors.Is(err, os.ErrNotExist) {
		if err := os.Rename(stageDir, targetDir); err != nil {
			res.Action = "error"
			res.Error = err.Error()
			return res, err
		}
		cleanupStage = false
	} else {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	sort.Strings(keys)
	res.Action = "applied"
	return res, nil
}

// RemovePlugin removes an installed user plugin directory from global or project scope.
// Built-in plugins cannot be uninstalled through this function.
func RemovePlugin(env harness.Env, slug string, scope models.Scope, projectDir string) (models.ApplyResult, error) {
	res := models.ApplyResult{
		HarnessID:   "antigravity",
		HarnessName: "Google Antigravity",
		Scope:       scope,
	}

	pluginsDir, err := resolveScopePluginsDir(env, scope, projectDir)
	if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	normSlug := models.NormalizeSlug(slug)
	if normSlug == "" {
		err := errors.New("plugin slug is required")
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	cleanRoot := filepath.Clean(pluginsDir)
	targetDir := filepath.Join(cleanRoot, normSlug)
	relTarget, err := filepath.Rel(cleanRoot, targetDir)
	if err != nil || relTarget != normSlug || strings.HasPrefix(relTarget, "..") || filepath.IsAbs(relTarget) {
		err := fmt.Errorf("plugin slug %q escapes plugins directory", normSlug)
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	res.TargetPath = targetDir

	if _, err := os.Stat(targetDir); errors.Is(err, os.ErrNotExist) {
		res.Action = "skipped"
		return res, nil
	} else if err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}

	if err := os.RemoveAll(targetDir); err != nil {
		res.Action = "error"
		res.Error = err.Error()
		return res, err
	}
	res.Action = "removed"
	return res, nil
}

func resolveScopePluginsDir(env harness.Env, scope models.Scope, projectDir string) (string, error) {
	env = harness.NormalizeEnv(env)
	switch scope {
	case models.ScopeGlobal, "":
		d := GlobalPluginsDir(env)
		if d == "" {
			return "", errors.New("could not resolve global Antigravity plugins directory")
		}
		return d, nil
	case models.ScopeProject:
		if strings.TrimSpace(projectDir) == "" {
			return "", errors.New("project_dir is required for project-scoped plugin operations")
		}
		return ProjectPluginsDir(projectDir), nil
	default:
		return "", fmt.Errorf("unsupported plugin scope %q (must be global or project)", scope)
	}
}
