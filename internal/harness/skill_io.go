package harness

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/models"
	"gopkg.in/yaml.v3"
)

func resolveSkillSlug(skill models.Skill) (string, error) {
	slug := skill.Slug
	if slug == "" && skill.Name != "" {
		slug = models.NormalizeSlug(skill.Name)
	}
	if err := validateSkillSlug(slug); err != nil {
		return "", err
	}
	return slug, nil
}

func validateSkillSlug(slug string) error {
	if slug == "" {
		return errors.New("skill slug is required")
	}
	if strings.TrimSpace(slug) != slug {
		return fmt.Errorf("invalid skill slug %q: leading or trailing whitespace is not allowed", slug)
	}
	if strings.ContainsRune(slug, '\x00') {
		return fmt.Errorf("invalid skill slug %q: null byte is not allowed", slug)
	}
	if strings.ContainsAny(slug, "/\\:") {
		return fmt.Errorf("invalid skill slug %q: path separators are not allowed", slug)
	}
	if slug == "." || slug == ".." || strings.Contains(slug, "..") {
		return fmt.Errorf("invalid skill slug %q: traversal segments are not allowed", slug)
	}
	if filepath.IsAbs(slug) {
		return fmt.Errorf("invalid skill slug %q: absolute paths are not allowed", slug)
	}
	if filepath.Clean(slug) != slug || filepath.Base(slug) != slug {
		return fmt.Errorf("invalid skill slug %q", slug)
	}
	return nil
}

// ValidateSkillRelPath validates that relPath stays strictly inside baseDir without traversal.
func ValidateSkillRelPath(baseDir, relPath string) (string, error) {
	return validateSkillRelPath(baseDir, relPath)
}

func validateSkillRelPath(skillDir, relPath string) (string, error) {
	if relPath == "" {
		return "", errors.New("skill file path cannot be empty")
	}
	if strings.ContainsRune(relPath, '\x00') {
		return "", fmt.Errorf("invalid skill file path %q: null byte is not allowed", relPath)
	}
	if strings.ContainsRune(relPath, '\\') {
		return "", fmt.Errorf("invalid skill file path %q: backslashes are not allowed", relPath)
	}
	if strings.HasPrefix(relPath, "/") || filepath.IsAbs(relPath) {
		return "", fmt.Errorf("invalid skill file path %q: absolute paths are not allowed", relPath)
	}
	if len(relPath) >= 2 && relPath[1] == ':' {
		return "", fmt.Errorf("invalid skill file path %q: drive prefixes are not allowed", relPath)
	}

	segments := strings.Split(relPath, "/")
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("invalid skill file path %q: invalid path segment %q", relPath, seg)
		}
	}

	cleaned := filepath.Clean(filepath.FromSlash(relPath))
	if cleaned == "." || cleaned == ".." || filepath.IsAbs(cleaned) {
		return "", fmt.Errorf("invalid skill file path %q: escapes skill directory", relPath)
	}

	target := filepath.Join(skillDir, cleaned)
	rel, err := filepath.Rel(skillDir, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("invalid skill file path %q: escapes skill directory", relPath)
	}
	return target, nil
}

func validateSkillDirPath(skillsDir, slug string) (string, error) {
	if err := validateSkillSlug(slug); err != nil {
		return "", err
	}
	cleanSkillsDir := filepath.Clean(skillsDir)
	targetDir := filepath.Join(cleanSkillsDir, slug)
	rel, err := filepath.Rel(cleanSkillsDir, targetDir)
	if err != nil || rel != slug || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("skill slug %q escapes skills directory", slug)
	}
	return targetDir, nil
}

// RenderSkillMarkdown serializes skill markdown content or generates YAML frontmatter when empty.
func RenderSkillMarkdown(skill models.Skill) string {
	return renderSkillMarkdown(skill)
}

func renderSkillMarkdown(skill models.Skill) string {
	if skill.Content != "" {
		return skill.Content
	}
	if content, ok := skill.Files["SKILL.md"]; ok && content != "" {
		return content
	}
	name := skill.Name
	if name == "" {
		name = skill.Slug
	}
	fm := struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description,omitempty"`
		Version     string `yaml:"version,omitempty"`
		Author      string `yaml:"author,omitempty"`
	}{
		Name:        name,
		Description: skill.Description,
		Version:     skill.Version,
		Author:      skill.Author,
	}
	yamlBytes, err := yaml.Marshal(&fm)
	if err != nil {
		return fmt.Sprintf("---\nname: %q\n---\n\n# %s\n", name, name)
	}
	return fmt.Sprintf("---\n%s---\n\n# %s\n", string(yamlBytes), name)
}

func installSkillDirAtomic(skillsDir, slug string, skill models.Skill) (string, error) {
	targetDir, err := validateSkillDirPath(skillsDir, slug)
	if err != nil {
		return "", err
	}

	// Pre-validate every file path against targetDir before creating anything on disk.
	fileKeys := make([]string, 0, len(skill.Files))
	for relPath := range skill.Files {
		if _, err := validateSkillRelPath(targetDir, relPath); err != nil {
			return "", err
		}
		fileKeys = append(fileKeys, relPath)
	}
	sort.Strings(fileKeys)

	if err := os.MkdirAll(skillsDir, 0o755); err != nil {
		return "", fmt.Errorf("create skills directory %s: %w", skillsDir, err)
	}

	stageDir, err := os.MkdirTemp(skillsDir, ".mcp-pita-skill-"+slug+"-*")
	if err != nil {
		return "", fmt.Errorf("create skill staging dir: %w", err)
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stageDir)
		}
	}()

	if err := os.Chmod(stageDir, 0o755); err != nil {
		return "", fmt.Errorf("chmod staging dir: %w", err)
	}

	for _, relPath := range fileKeys {
		if relPath == "SKILL.md" {
			continue
		}
		dst, err := validateSkillRelPath(stageDir, relPath)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", fmt.Errorf("create subdir for %s: %w", relPath, err)
		}
		if err := os.WriteFile(dst, []byte(skill.Files[relPath]), 0o644); err != nil {
			return "", fmt.Errorf("write skill file %s: %w", relPath, err)
		}
	}

	skillMD := renderSkillMarkdown(skill)
	if err := os.WriteFile(filepath.Join(stageDir, "SKILL.md"), []byte(skillMD), 0o644); err != nil {
		return "", fmt.Errorf("write SKILL.md: %w", err)
	}

	// Atomically swap staging dir into targetDir.
	if _, err := os.Stat(targetDir); err == nil {
		backupDir, err := os.MkdirTemp(skillsDir, ".mcp-pita-backup-"+slug+"-*")
		if err != nil {
			return "", fmt.Errorf("create backup path: %w", err)
		}
		// Remove empty backup placeholder so Rename(targetDir, backupDir) succeeds.
		if err := os.Remove(backupDir); err != nil {
			return "", fmt.Errorf("prepare backup path: %w", err)
		}
		if err := os.Rename(targetDir, backupDir); err != nil {
			return "", fmt.Errorf("backup existing skill dir %s: %w", targetDir, err)
		}
		if err := os.Rename(stageDir, targetDir); err != nil {
			_ = os.Rename(backupDir, targetDir)
			return "", fmt.Errorf("install skill dir %s: %w", targetDir, err)
		}
		cleanupStage = false
		_ = os.RemoveAll(backupDir)
		return targetDir, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("stat skill dir %s: %w", targetDir, err)
	}

	if err := os.Rename(stageDir, targetDir); err != nil {
		return "", fmt.Errorf("install skill dir %s: %w", targetDir, err)
	}
	cleanupStage = false
	return targetDir, nil
}

func removeSkillDir(skillsDir, slug string) (string, bool, error) {
	targetDir, err := validateSkillDirPath(skillsDir, slug)
	if err != nil {
		return "", false, err
	}
	if _, err := os.Stat(targetDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return targetDir, false, nil
		}
		return targetDir, false, fmt.Errorf("stat skill dir %s: %w", targetDir, err)
	}
	if err := os.RemoveAll(targetDir); err != nil {
		return targetDir, false, fmt.Errorf("remove skill dir %s: %w", targetDir, err)
	}
	return targetDir, true, nil
}

// ScanSkillsDir scans skillsDir for skill packages (<slug>/SKILL.md + auxiliary files).
func ScanSkillsDir(skillsDir, harnessID string) ([]models.Skill, error) {
	return scanSkillsDir(skillsDir, harnessID)
}

func scanSkillsDir(skillsDir, harnessID string) ([]models.Skill, error) {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read skills directory %s: %w", skillsDir, err)
	}

	var skills []models.Skill
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		skillDir := filepath.Join(skillsDir, name)
		info, err := os.Stat(skillDir)
		if err != nil || !info.IsDir() {
			continue
		}

		skillMDPath := filepath.Join(skillDir, "SKILL.md")
		mdBytes, err := os.ReadFile(skillMDPath)
		if err != nil {
			continue
		}

		content := string(mdBytes)
		fmName, fmDesc, fmVer, fmAuthor := parseSkillFrontmatter(content)
		if fmName == "" {
			fmName = name
		}

		files := make(map[string]string)
		walkErr := filepath.WalkDir(skillDir, func(path string, d fs.DirEntry, err error) error {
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
				if path != skillDir && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Name() == ".DS_Store" {
				return nil
			}
			rel, err := filepath.Rel(skillDir, path)
			if err != nil {
				return err
			}
			slashRel := filepath.ToSlash(rel)
			if slashRel == "SKILL.md" {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			files[slashRel] = string(raw)
			return nil
		})
		if walkErr != nil {
			return nil, fmt.Errorf("walk skill dir %s: %w", skillDir, walkErr)
		}
		if len(files) == 0 {
			files = nil
		}

		skills = append(skills, models.Skill{
			Slug:             name,
			Name:             fmName,
			Description:      fmDesc,
			Version:          fmVer,
			Author:           fmAuthor,
			Content:          content,
			Files:            files,
			Source:           harnessID,
			SHA256:           models.ComputeSkillSHA256(content, files),
			ValidationStatus: models.StatusPending,
		})
	}

	sort.Slice(skills, func(i, j int) bool {
		return skills[i].Slug < skills[j].Slug
	})
	return skills, nil
}

func parseSkillFrontmatter(content string) (name, description, version, author string) {
	norm := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return "", "", "", ""
	}
	rest := norm[len("---\n"):]

	var fmBlock string
	if idx := strings.Index(rest, "\n---\n"); idx >= 0 {
		fmBlock = rest[:idx]
	} else if strings.HasSuffix(rest, "\n---") {
		fmBlock = rest[:len(rest)-len("\n---")]
	} else if rest == "---" {
		return "", "", "", ""
	} else {
		return "", "", "", ""
	}

	var fm struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		Version     string `yaml:"version"`
		Author      string `yaml:"author"`
		Metadata    struct {
			Version string `yaml:"version"`
			Author  string `yaml:"author"`
		} `yaml:"metadata"`
	}
	if err := yaml.Unmarshal([]byte(fmBlock), &fm); err != nil {
		return "", "", "", ""
	}
	ver := fm.Version
	if ver == "" {
		ver = fm.Metadata.Version
	}
	auth := fm.Author
	if auth == "" {
		auth = fm.Metadata.Author
	}
	return strings.TrimSpace(fm.Name), strings.TrimSpace(fm.Description), strings.TrimSpace(ver), strings.TrimSpace(auth)
}
