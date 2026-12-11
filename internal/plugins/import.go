package plugins

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
)

const (
	maxZipEntries    = 200
	maxZipTotalBytes = 10 << 20 // 10 MiB
	gitCloneTimeout  = 45 * time.Second
)

// ImportFromSource loads one or more Antigravity plugins from a local plugin directory,
// plugin.json/marketplace.json file, local .zip archive, or GitHub repository URL (`owner/repo`,
// `https://github.com/owner/repo`, or `https://github.com/owner/repo/tree/<branch>/<subpath>`).
func ImportFromSource(ctx context.Context, source string) ([]models.AntigravityPlugin, string, error) {
	trimmed := strings.TrimSpace(source)
	if trimmed == "" {
		return nil, "", errors.New("plugin source is required")
	}

	// 1. Check local filesystem path first (dir, plugin.json, marketplace.json, or .zip).
	if info, err := os.Stat(trimmed); err == nil {
		if info.IsDir() {
			plugs, discoverErr := discoverPluginsInTree(trimmed, trimmed)
			return plugs, "local_dir", discoverErr
		}
		lower := strings.ToLower(trimmed)
		switch filepath.Base(lower) {
		case "plugin.json":
			parent := filepath.Dir(trimmed)
			if filepath.Base(parent) == ".antigravity-plugin" || filepath.Base(parent) == ".gemini-plugin" {
				parent = filepath.Dir(parent)
			}
			p, err := LoadFromDir(parent)
			if err != nil {
				return nil, "local_manifest", err
			}
			return []models.AntigravityPlugin{*p}, "local_manifest", nil
		case "marketplace.json":
			plugs, err := loadFromMarketplaceJSON(trimmed, trimmed)
			return plugs, "marketplace", err
		}
		if strings.HasSuffix(lower, ".zip") {
			tmpDir, err := os.MkdirTemp("", "mcp-pita-plugin-zip-*")
			if err != nil {
				return nil, "zip", fmt.Errorf("create zip temp dir: %w", err)
			}
			defer func() { _ = os.RemoveAll(tmpDir) }()
			if err := extractZipSafe(trimmed, tmpDir); err != nil {
				return nil, "zip", err
			}
			plugs, err := discoverPluginsInTree(tmpDir, trimmed)
			return plugs, "zip", err
		}
		return nil, "local", fmt.Errorf("unsupported local plugin file %q (expected directory, plugin.json, marketplace.json, or .zip)", trimmed)
	}

	// 2. Parse GitHub repo URL or shorthand.
	cloneURL, branch, subpath, err := parseGitHubSource(trimmed)
	if err != nil {
		return nil, "", err
	}

	if ctx == nil {
		ctx = context.Background()
	}
	cloneCtx, cancel := context.WithTimeout(ctx, gitCloneTimeout)
	defer cancel()

	tmpRepo, err := os.MkdirTemp("", "mcp-pita-plugin-git-*")
	if err != nil {
		return nil, "github", fmt.Errorf("create temp dir for git clone: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpRepo) }()

	if err := gitShallowClone(cloneCtx, cloneURL, branch, tmpRepo); err != nil {
		return nil, "github", err
	}

	scanRoot := tmpRepo
	if subpath != "" {
		joined := filepath.Join(tmpRepo, filepath.FromSlash(subpath))
		rel, rerr := filepath.Rel(tmpRepo, joined)
		if rerr != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			return nil, "github", fmt.Errorf("unsafe repository subpath %q", subpath)
		}
		scanRoot = joined
	}

	plugs, err := discoverPluginsInTree(scanRoot, trimmed)
	return plugs, "github", err
}

func discoverPluginsInTree(rootDir, sourceLabel string) ([]models.AntigravityPlugin, error) {
	if _, err := findManifestPath(rootDir); err == nil {
		p, err := LoadFromDir(rootDir)
		if err != nil {
			return nil, err
		}
		p.Source = sourceLabel
		return []models.AntigravityPlugin{*p}, nil
	}

	if plugs, err := loadFromMarketplaceJSON(filepath.Join(rootDir, "marketplace.json"), sourceLabel); err == nil && len(plugs) > 0 {
		return plugs, nil
	}

	var out []models.AntigravityPlugin
	seenDirs := make(map[string]bool)

	checkDir := func(candidate string) {
		clean := filepath.Clean(candidate)
		if seenDirs[clean] {
			return
		}
		if _, err := findManifestPath(clean); err != nil {
			return
		}
		if p, err := LoadFromDir(clean); err == nil {
			seenDirs[clean] = true
			p.Source = sourceLabel
			out = append(out, *p)
		}
	}

	for _, parent := range []string{filepath.Join(rootDir, "plugins"), rootDir} {
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() && !strings.HasPrefix(ent.Name(), ".") {
				checkDir(filepath.Join(parent, ent.Name()))
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Slug < out[j].Slug
	})
	if len(out) == 0 {
		return nil, fmt.Errorf("no Antigravity plugin (plugin.json) discovered under %s", sourceLabel)
	}
	return out, nil
}

func loadFromMarketplaceJSON(mpPath, sourceLabel string) ([]models.AntigravityPlugin, error) {
	raw, err := os.ReadFile(mpPath)
	if err != nil {
		return nil, err
	}
	var mp struct {
		Plugins []struct {
			Path   string `json:"path"`
			Source string `json:"source"`
			Dir    string `json:"dir"`
			Name   string `json:"name"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(harness.StripJSONC(raw), &mp); err != nil {
		return nil, fmt.Errorf("parse marketplace.json: %w", err)
	}
	baseDir := filepath.Dir(mpPath)
	var out []models.AntigravityPlugin
	for _, item := range mp.Plugins {
		rel := strings.TrimSpace(item.Path)
		if rel == "" {
			rel = strings.TrimSpace(item.Source)
		}
		if rel == "" {
			rel = strings.TrimSpace(item.Dir)
		}
		if rel == "" && item.Name != "" {
			rel = filepath.Join("plugins", item.Name)
		}
		if rel == "" {
			continue
		}
		target := filepath.Join(baseDir, filepath.FromSlash(rel))
		relCheck, rerr := filepath.Rel(baseDir, target)
		if rerr != nil || strings.HasPrefix(relCheck, "..") || filepath.IsAbs(relCheck) {
			continue
		}
		if p, lerr := LoadFromDir(target); lerr == nil {
			p.Source = sourceLabel
			out = append(out, *p)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("marketplace %s contained no loadable local plugins", mpPath)
	}
	return out, nil
}

func extractZipSafe(zipPath, dstDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open plugin zip %s: %w", zipPath, err)
	}
	defer zr.Close()

	if len(zr.File) > maxZipEntries {
		return fmt.Errorf("zip archive contains too many entries (%d > %d)", len(zr.File), maxZipEntries)
	}

	var totalBytes int64
	cleanDst := filepath.Clean(dstDir)

	for _, f := range zr.File {
		relSlash := filepath.ToSlash(f.Name)
		target, err := harness.ValidateSkillRelPath(cleanDst, relSlash)
		if err != nil {
			// Directory entries may end with "/"; trim trailing slash before checking containment.
			trimmedRel := strings.TrimSuffix(relSlash, "/")
			if trimmedRel == "" {
				continue
			}
			target, err = harness.ValidateSkillRelPath(cleanDst, trimmedRel)
			if err != nil {
				return fmt.Errorf("unsafe zip entry %q: %w", f.Name, err)
			}
		}

		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("zip symlinks are not allowed (%q)", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("open zip entry %q: %w", f.Name, err)
		}
		remaining := maxZipTotalBytes - totalBytes
		if remaining <= 0 {
			_ = rc.Close()
			return errors.New("zip archive exceeds maximum uncompressed size limit")
		}

		outFile, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return err
		}
		n, copyErr := io.Copy(outFile, io.LimitReader(rc, remaining+1))
		closeOutErr := outFile.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeOutErr != nil {
			return closeOutErr
		}
		totalBytes += n
		if totalBytes > maxZipTotalBytes {
			return errors.New("zip archive exceeds maximum uncompressed size limit")
		}
	}
	return nil
}

func parseGitHubSource(src string) (cloneURL, branch, subpath string, err error) {
	if strings.Contains(src, "://") {
		u, err := url.Parse(src)
		if err != nil {
			return "", "", "", fmt.Errorf("invalid plugin URL %q: %w", src, err)
		}
		if !strings.EqualFold(u.Scheme, "https") && !strings.EqualFold(u.Scheme, "http") {
			return "", "", "", fmt.Errorf("unsupported plugin URL scheme %q (expected https://)", u.Scheme)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 {
			return "", "", "", fmt.Errorf("invalid GitHub repository URL %q", src)
		}
		owner := parts[0]
		repo := strings.TrimSuffix(parts[1], ".git")
		if len(parts) >= 4 && parts[2] == "tree" {
			branch = parts[3]
			if len(parts) > 4 {
				subpath = strings.Join(parts[4:], "/")
			}
		}
		cloneURL = fmt.Sprintf("%s://%s/%s/%s.git", u.Scheme, u.Host, owner, repo)
		return cloneURL, branch, subpath, nil
	}

	parts := strings.Split(strings.Trim(src, "/"), "/")
	if len(parts) >= 2 && !strings.Contains(parts[0], ".") && !strings.HasPrefix(parts[0], "-") {
		owner, repo := parts[0], strings.TrimSuffix(parts[1], ".git")
		if len(parts) > 2 {
			subpath = strings.Join(parts[2:], "/")
		}
		return fmt.Sprintf("https://github.com/%s/%s.git", owner, repo), "", subpath, nil
	}
	return "", "", "", fmt.Errorf("unrecognized plugin source %q (expected local dir, .zip, or GitHub URL)", src)
}

func gitShallowClone(ctx context.Context, cloneURL, branch, dstDir string) error {
	args := []string{"clone", "--depth", "1"}
	if strings.TrimSpace(branch) != "" {
		args = append(args, "--branch", strings.TrimSpace(branch))
	}
	args = append(args, cloneURL, dstDir)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git clone %s: %v (%s)", cloneURL, err, strings.TrimSpace(string(out)))
	}
	return nil
}
