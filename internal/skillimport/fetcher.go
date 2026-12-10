package skillimport

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zer0touch/mcp-pita/internal/agentscan"
	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/store"
	"gopkg.in/yaml.v3"
)

const (
	defaultHTTPTimeout    = 30 * time.Second
	defaultGitHubBaseURL  = "https://github.com"
	defaultGitHubRawURL   = "https://raw.githubusercontent.com"
	defaultNPMRegistryURL = "https://registry.npmjs.org"

	maxRawSkillBytes     = 2 << 20  // 2 MiB
	maxAuxSkillFileBytes = 1 << 20  // 1 MiB
	maxNPMMetadataBytes  = 10 << 20 // 10 MiB
	maxNPMTarballBytes   = 20 << 20 // 20 MiB
	maxTarFiles          = 200
	maxTarFileBytes      = 2 << 20  // 2 MiB
	maxTarTotalBytes     = 10 << 20 // 10 MiB
)

// Importer safely fetches, discovers, validates, scans, embeds, and imports skills
// from GitHub, skills.sh, raw markdown URLs, and npm tarballs without executing arbitrary code.
type Importer struct {
	Store            *store.Store
	Embedder         embeddings.Embedder
	AgentScanner     *agentscan.Scanner
	HTTPClient       *http.Client
	GitCloneFn       func(ctx context.Context, cloneURL, ref, dstDir string) error
	GitHubBaseURL    string
	GitHubRawBaseURL string
	NPMRegistryURL   string
}

// NewImporter constructs an Importer with safe defaults for HTTP timeout, local embeddings,
// agent scanner, git cloning, and upstream base URLs.
func NewImporter(st *store.Store, emb embeddings.Embedder, scanner *agentscan.Scanner) *Importer {
	if emb == nil {
		emb = embeddings.NewLocalEmbedder(0)
	}
	if scanner == nil {
		scanner = agentscan.NewScanner("", "", 0)
	}
	return &Importer{
		Store:            st,
		Embedder:         emb,
		AgentScanner:     scanner,
		HTTPClient:       &http.Client{Timeout: defaultHTTPTimeout},
		GitCloneFn:       defaultGitClone,
		GitHubBaseURL:    defaultGitHubBaseURL,
		GitHubRawBaseURL: defaultGitHubRawURL,
		NPMRegistryURL:   defaultNPMRegistryURL,
	}
}

func (imp *Importer) httpClient() *http.Client {
	if imp != nil && imp.HTTPClient != nil {
		return imp.HTTPClient
	}
	return &http.Client{Timeout: defaultHTTPTimeout}
}

func (imp *Importer) embedder() embeddings.Embedder {
	if imp != nil && imp.Embedder != nil {
		return imp.Embedder
	}
	return embeddings.NewLocalEmbedder(0)
}

func (imp *Importer) gitCloneFn() func(ctx context.Context, cloneURL, ref, dstDir string) error {
	if imp != nil && imp.GitCloneFn != nil {
		return imp.GitCloneFn
	}
	return defaultGitClone
}

func (imp *Importer) githubBaseURL() string {
	if imp != nil && strings.TrimSpace(imp.GitHubBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(imp.GitHubBaseURL), "/")
	}
	return defaultGitHubBaseURL
}

func (imp *Importer) githubRawBaseURL() string {
	if imp != nil && strings.TrimSpace(imp.GitHubRawBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(imp.GitHubRawBaseURL), "/")
	}
	return defaultGitHubRawURL
}

func (imp *Importer) npmRegistryURL() string {
	if imp != nil && strings.TrimSpace(imp.NPMRegistryURL) != "" {
		return strings.TrimRight(strings.TrimSpace(imp.NPMRegistryURL), "/")
	}
	return defaultNPMRegistryURL
}

func defaultGitClone(ctx context.Context, cloneURL, ref, dstDir string) error {
	trimmedURL := strings.TrimSpace(cloneURL)
	if trimmedURL == "" {
		return errors.New("git clone URL cannot be empty")
	}
	if strings.HasPrefix(trimmedURL, "-") {
		return fmt.Errorf("invalid git clone URL %q: leading '-' is not allowed", cloneURL)
	}
	trimmedRef := strings.TrimSpace(ref)
	if strings.HasPrefix(trimmedRef, "-") {
		return fmt.Errorf("invalid git ref %q: leading '-' is not allowed", ref)
	}

	args := []string{
		"clone",
		"--depth", "1",
		"--single-branch",
		"-c", "core.hooksPath=/dev/null",
		"-c", "submodule.recurse=false",
	}
	if trimmedRef != "" && trimmedRef != "HEAD" {
		args = append(args, "--branch", trimmedRef)
	}
	args = append(args, "--", trimmedURL, dstDir)

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("git clone %s: %w: %s", trimmedURL, err, msg)
		}
		return fmt.Errorf("git clone %s: %w", trimmedURL, err)
	}
	return nil
}

func (imp *Importer) fetchSourceToDir(ctx context.Context, parsed ParsedSource, stageDir string) (fallbackName string, subpath string, err error) {
	switch {
	case parsed.Package != "":
		if err := imp.fetchNPMTarball(ctx, parsed, stageDir); err != nil {
			return "", "", err
		}
		fallback := strings.TrimPrefix(parsed.Package, "@")
		if idx := strings.LastIndexByte(fallback, '/'); idx >= 0 {
			fallback = fallback[idx+1:]
		}
		return fallback, "", nil

	case isRawSkillSource(parsed):
		if err := imp.fetchRawSkill(ctx, parsed, stageDir); err != nil {
			return "", "", err
		}
		return parsed.Repo, "", nil

	default:
		if err := imp.fetchGitHubRepo(ctx, parsed, stageDir); err != nil {
			return "", "", err
		}
		return parsed.Repo, parsed.Subpath, nil
	}
}

func isRawSkillSource(parsed ParsedSource) bool {
	if parsed.Kind == KindRawURL {
		return true
	}
	if parsed.Kind == KindNPXSkills {
		if strings.HasPrefix(parsed.ResolvedURL, defaultGitHubRawURL+"/") {
			return true
		}
		if strings.HasSuffix(strings.ToLower(parsed.Subpath), ".md") {
			return true
		}
		if parsed.Owner == "" && parsed.Repo == "" && strings.HasSuffix(strings.ToLower(parsed.ResolvedURL), ".md") {
			return true
		}
	}
	return false
}

func (imp *Importer) fetchGitHubRepo(ctx context.Context, parsed ParsedSource, stageDir string) error {
	if parsed.Owner == "" || parsed.Repo == "" {
		return fmt.Errorf("missing GitHub owner/repository for source %q", parsed.Raw)
	}

	base := imp.githubBaseURL()
	cloneURL := fmt.Sprintf("%s/%s/%s.git", base, parsed.Owner, parsed.Repo)

	// For local file:// test repositories, support bare directories named either <repo>.git or <repo>.
	if strings.HasPrefix(strings.ToLower(base), "file://") {
		if u, err := url.Parse(base); err == nil {
			gitDir := filepath.Join(u.Path, parsed.Owner, parsed.Repo+".git")
			plainDir := filepath.Join(u.Path, parsed.Owner, parsed.Repo)
			if _, statErr := os.Stat(gitDir); errors.Is(statErr, os.ErrNotExist) {
				if _, plainErr := os.Stat(plainDir); plainErr == nil {
					cloneURL = fmt.Sprintf("%s/%s/%s", base, parsed.Owner, parsed.Repo)
				}
			}
		}
	}

	return imp.gitCloneFn()(ctx, cloneURL, parsed.Ref, stageDir)
}

func (imp *Importer) fetchRawSkill(ctx context.Context, parsed ParsedSource, stageDir string) error {
	fetchURL := parsed.ResolvedURL
	if parsed.Owner != "" && parsed.Repo != "" && parsed.Ref != "" && parsed.Subpath != "" {
		fetchURL = fmt.Sprintf("%s/%s/%s/%s/%s",
			imp.githubRawBaseURL(),
			parsed.Owner,
			parsed.Repo,
			parsed.Ref,
			strings.TrimLeft(parsed.Subpath, "/"),
		)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fetchURL, nil)
	if err != nil {
		return fmt.Errorf("build raw skill request: %w", err)
	}
	req.Header.Set("User-Agent", "mcp-pita/3.0")

	resp, err := imp.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("fetch raw skill %s: %w", fetchURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodySnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("fetch raw skill %s returned HTTP %d: %s", fetchURL, resp.StatusCode, strings.TrimSpace(string(bodySnippet)))
	}

	data, err := readAllWithLimit(resp.Body, maxRawSkillBytes)
	if err != nil {
		return fmt.Errorf("read raw skill %s: %w", fetchURL, err)
	}
	if bytes.Contains(data, []byte{0}) {
		return fmt.Errorf("raw skill %s contains disallowed null bytes", fetchURL)
	}

	dirName := deriveRawSkillDirName(parsed, fetchURL)
	skillDir := filepath.Join(stageDir, dirName)
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		return fmt.Errorf("stage raw skill directory: %w", err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), data, 0o644); err != nil {
		return fmt.Errorf("write staged SKILL.md: %w", err)
	}
	return nil
}

func deriveRawSkillDirName(parsed ParsedSource, fetchURL string) string {
	var candidate string
	if parsed.Subpath != "" {
		dir := path.Dir(strings.TrimLeft(parsed.Subpath, "/"))
		if dir != "." && dir != "/" && dir != "" {
			candidate = path.Base(dir)
		} else {
			base := path.Base(parsed.Subpath)
			if !strings.EqualFold(base, "SKILL.md") {
				candidate = strings.TrimSuffix(base, path.Ext(base))
			} else {
				candidate = parsed.Repo
			}
		}
	} else if u, err := url.Parse(fetchURL); err == nil {
		dir := path.Dir(u.Path)
		base := path.Base(u.Path)
		if !strings.EqualFold(base, "SKILL.md") && base != "" && base != "/" && base != "." {
			candidate = strings.TrimSuffix(base, path.Ext(base))
		} else if dir != "." && dir != "/" && dir != "" {
			candidate = path.Base(dir)
		}
	}
	if candidate == "" {
		candidate = parsed.Repo
	}
	slug := models.NormalizeSlug(candidate)
	if slug == "" {
		return "imported-skill"
	}
	return slug
}

type npmPackument struct {
	Name     string                     `json:"name"`
	DistTags map[string]string          `json:"dist-tags"`
	Versions map[string]npmVersionEntry `json:"versions"`
}

type npmVersionEntry struct {
	Version string `json:"version"`
	Dist    struct {
		Tarball string `json:"tarball"`
	} `json:"dist"`
}

func (imp *Importer) fetchNPMTarball(ctx context.Context, parsed ParsedSource, stageDir string) error {
	metaURL := imp.npmRegistryURL() + "/" + url.PathEscape(parsed.Package)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metaURL, nil)
	if err != nil {
		return fmt.Errorf("build npm metadata request: %w", err)
	}
	req.Header.Set("User-Agent", "mcp-pita/3.0")
	req.Header.Set("Accept", "application/json")

	resp, err := imp.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("fetch npm package metadata %s: %w", metaURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("npm package %q not found", parsed.Package)
	}
	if resp.StatusCode != http.StatusOK {
		bodySnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("npm registry returned HTTP %d for %q: %s", resp.StatusCode, parsed.Package, strings.TrimSpace(string(bodySnippet)))
	}

	metaBytes, err := readAllWithLimit(resp.Body, maxNPMMetadataBytes)
	if err != nil {
		return fmt.Errorf("read npm metadata for %q: %w", parsed.Package, err)
	}

	var pack npmPackument
	if err := json.Unmarshal(metaBytes, &pack); err != nil {
		return fmt.Errorf("decode npm metadata for %q: %w", parsed.Package, err)
	}

	targetVer := strings.TrimSpace(parsed.Version)
	if targetVer == "" {
		targetVer = strings.TrimSpace(pack.DistTags["latest"])
		if targetVer == "" {
			return fmt.Errorf("npm package %q has no latest dist-tag", parsed.Package)
		}
	} else if _, ok := pack.Versions[targetVer]; !ok {
		if resolvedTag, tagOK := pack.DistTags[targetVer]; tagOK {
			targetVer = resolvedTag
		} else {
			return fmt.Errorf("version %q not found for npm package %q", parsed.Version, parsed.Package)
		}
	}

	verEntry, ok := pack.Versions[targetVer]
	if !ok {
		return fmt.Errorf("version %q metadata missing for npm package %q", targetVer, parsed.Package)
	}

	tarballURL := strings.TrimSpace(verEntry.Dist.Tarball)
	if tarballURL == "" {
		return fmt.Errorf("npm package %q@%s missing dist.tarball URL", parsed.Package, targetVer)
	}
	tu, err := url.Parse(tarballURL)
	if err != nil || (strings.ToLower(tu.Scheme) != "http" && strings.ToLower(tu.Scheme) != "https") || tu.Host == "" {
		return fmt.Errorf("invalid npm tarball URL %q", tarballURL)
	}

	dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, tarballURL, nil)
	if err != nil {
		return fmt.Errorf("build npm tarball request: %w", err)
	}
	dlReq.Header.Set("User-Agent", "mcp-pita/3.0")

	dlResp, err := imp.httpClient().Do(dlReq)
	if err != nil {
		return fmt.Errorf("download npm tarball %s: %w", tarballURL, err)
	}
	defer dlResp.Body.Close()

	if dlResp.StatusCode != http.StatusOK {
		bodySnippet, _ := io.ReadAll(io.LimitReader(dlResp.Body, 512))
		return fmt.Errorf("download npm tarball %s returned HTTP %d: %s", tarballURL, dlResp.StatusCode, strings.TrimSpace(string(bodySnippet)))
	}

	limitedTar := &strictLimitReader{
		r:   dlResp.Body,
		max: maxNPMTarballBytes,
		err: fmt.Errorf("npm tarball exceeds %d byte download limit", maxNPMTarballBytes),
	}
	return unpackTarGzSafe(limitedTar, stageDir)
}

type strictLimitReader struct {
	r    io.Reader
	read int64
	max  int64
	err  error
}

func (l *strictLimitReader) Read(p []byte) (int, error) {
	if l.read >= l.max {
		var probe [1]byte
		n, err := l.r.Read(probe[:])
		if n > 0 {
			return 0, l.err
		}
		if err != nil {
			return 0, err
		}
		return 0, io.EOF
	}
	rem := l.max - l.read
	if int64(len(p)) > rem {
		p = p[:rem]
	}
	n, err := l.r.Read(p)
	l.read += int64(n)
	return n, err
}

func readAllWithLimit(r io.Reader, maxBytes int64) ([]byte, error) {
	lr := io.LimitReader(r, maxBytes+1)
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("payload exceeds %d byte size limit", maxBytes)
	}
	return data, nil
}

func unpackTarGzSafe(r io.Reader, dstDir string) error {
	gzr, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("open gzip stream: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	var (
		fileCount  int
		dirCount   int
		totalBytes int64
	)

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar header: %w", err)
		}

		cleanRel, err := validateTarEntryPath(hdr.Name)
		if err != nil {
			return err
		}
		if cleanRel == "." {
			continue
		}

		switch hdr.Typeflag {
		case tar.TypeSymlink, tar.TypeLink:
			return fmt.Errorf("tar archive contains disallowed link entry %q", hdr.Name)

		case tar.TypeDir:
			dirCount++
			if dirCount > maxTarFiles*2 {
				return fmt.Errorf("tar archive exceeds maximum directory entry limit")
			}
			targetDir, err := safeJoinUnder(dstDir, cleanRel)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(targetDir, 0o755); err != nil {
				return fmt.Errorf("create tar directory %q: %w", cleanRel, err)
			}

		case tar.TypeReg, tar.TypeRegA:
			fileCount++
			if fileCount > maxTarFiles {
				return fmt.Errorf("tar archive exceeds maximum of %d files", maxTarFiles)
			}
			if hdr.Size < 0 || hdr.Size > maxTarFileBytes {
				return fmt.Errorf("tar entry %q (%d bytes) exceeds %d byte per-file limit", hdr.Name, hdr.Size, maxTarFileBytes)
			}
			if totalBytes+hdr.Size > maxTarTotalBytes {
				return fmt.Errorf("tar archive exceeds %d byte total uncompressed limit", maxTarTotalBytes)
			}

			targetFile, err := safeJoinUnder(dstDir, cleanRel)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(targetFile), 0o755); err != nil {
				return fmt.Errorf("create parent dir for %q: %w", cleanRel, err)
			}

			data, err := readAllWithLimit(tr, maxTarFileBytes)
			if err != nil {
				return fmt.Errorf("read tar file %q: %w", hdr.Name, err)
			}
			totalBytes += int64(len(data))
			if totalBytes > maxTarTotalBytes {
				return fmt.Errorf("tar archive exceeds %d byte total uncompressed limit", maxTarTotalBytes)
			}

			if err := os.WriteFile(targetFile, data, 0o644); err != nil {
				return fmt.Errorf("write tar file %q: %w", cleanRel, err)
			}

		default:
			return fmt.Errorf("tar archive contains unsupported entry type %q for %q", hdr.Typeflag, hdr.Name)
		}
	}

	return nil
}

func validateTarEntryPath(rawName string) (string, error) {
	if rawName == "" {
		return "", errors.New("tar entry has empty path")
	}
	if strings.ContainsRune(rawName, '\x00') {
		return "", fmt.Errorf("tar entry %q contains null byte", rawName)
	}
	if strings.ContainsRune(rawName, '\\') {
		return "", fmt.Errorf("tar entry %q contains disallowed backslash", rawName)
	}
	if strings.HasPrefix(rawName, "/") || filepath.IsAbs(rawName) {
		return "", fmt.Errorf("tar entry %q uses disallowed absolute path", rawName)
	}
	if len(rawName) >= 2 && isASCIIAlpha(rawName[0]) && rawName[1] == ':' {
		return "", fmt.Errorf("tar entry %q uses disallowed drive prefix", rawName)
	}

	trimmed := strings.TrimSuffix(rawName, "/")
	if trimmed == "" || trimmed == "." {
		return ".", nil
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == ".." {
			return "", fmt.Errorf("tar entry %q contains path traversal '..'", rawName)
		}
	}

	cleaned := path.Clean(trimmed)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("tar entry %q escapes extraction root", rawName)
	}
	return cleaned, nil
}

func safeJoinUnder(rootDir, slashRel string) (string, error) {
	cleanRoot := filepath.Clean(rootDir)
	target := filepath.Join(cleanRoot, filepath.FromSlash(slashRel))
	rel, err := filepath.Rel(cleanRoot, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path %q escapes root directory", slashRel)
	}
	return target, nil
}

type discoveredSkill struct {
	skill   models.Skill
	dirBase string
	relPath string
}

func discoverSkillsInDir(rootDir, subpath, fallbackName string) ([]discoveredSkill, error) {
	searchRoot := filepath.Clean(rootDir)
	if strings.TrimSpace(subpath) != "" {
		resolved, err := resolveSafeSubpath(searchRoot, subpath)
		if err != nil {
			return nil, err
		}
		searchRoot = resolved
	}

	info, err := os.Lstat(searchRoot)
	if err != nil {
		if subpath != "" {
			return nil, fmt.Errorf("subpath %q not found in source: %w", subpath, err)
		}
		return nil, fmt.Errorf("inspect staged source: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("subpath %q resolves to a disallowed symlink", subpath)
	}

	if !info.IsDir() {
		if filepath.Base(searchRoot) == "SKILL.md" || strings.HasSuffix(strings.ToLower(searchRoot), ".md") {
			skillDir := filepath.Dir(searchRoot)
			d, err := loadSingleDiscoveredSkill(rootDir, skillDir, searchRoot, fallbackName, nil)
			if err != nil {
				return nil, err
			}
			return []discoveredSkill{d}, nil
		}
		return nil, fmt.Errorf("subpath %q is not a directory or SKILL.md file", subpath)
	}

	var skillMDs []string
	skillDirs := make(map[string]bool)

	walkErr := filepath.WalkDir(searchRoot, func(p string, d fs.DirEntry, err error) error {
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
			name := d.Name()
			if name == ".git" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "SKILL.md" {
			skillDir := filepath.Dir(p)
			skillMDs = append(skillMDs, p)
			skillDirs[skillDir] = true
		}
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("walk staged directory: %w", walkErr)
	}

	sort.Strings(skillMDs)
	out := make([]discoveredSkill, 0, len(skillMDs))
	for _, mdPath := range skillMDs {
		skillDir := filepath.Dir(mdPath)
		d, err := loadSingleDiscoveredSkill(rootDir, skillDir, mdPath, fallbackName, skillDirs)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}

	return out, nil
}

func resolveSafeSubpath(rootDir, subpath string) (string, error) {
	if strings.ContainsRune(subpath, '\x00') || strings.ContainsRune(subpath, '\\') {
		return "", fmt.Errorf("invalid subpath %q", subpath)
	}
	trimmed := strings.Trim(subpath, "/")
	if trimmed == "" {
		return rootDir, nil
	}
	segs := strings.Split(trimmed, "/")
	cur := rootDir
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("invalid subpath segment %q in %q", seg, subpath)
		}
		cur = filepath.Join(cur, seg)
		st, err := os.Lstat(cur)
		if err != nil {
			return "", fmt.Errorf("subpath %q not found in source: %w", subpath, err)
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("subpath %q traverses a disallowed symlink", subpath)
		}
	}
	return cur, nil
}

func loadSingleDiscoveredSkill(rootDir, skillDir, skillMDPath, fallbackName string, allSkillDirs map[string]bool) (discoveredSkill, error) {
	info, err := os.Lstat(skillMDPath)
	if err != nil {
		return discoveredSkill{}, fmt.Errorf("stat %s: %w", skillMDPath, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return discoveredSkill{}, fmt.Errorf("SKILL.md at %s is a disallowed symlink", skillMDPath)
	}
	if info.Size() > maxRawSkillBytes {
		return discoveredSkill{}, fmt.Errorf("SKILL.md exceeds %d byte size limit", maxRawSkillBytes)
	}

	mdBytes, err := os.ReadFile(skillMDPath)
	if err != nil {
		return discoveredSkill{}, fmt.Errorf("read %s: %w", skillMDPath, err)
	}
	if bytes.Contains(mdBytes, []byte{0}) {
		return discoveredSkill{}, fmt.Errorf("SKILL.md contains disallowed null bytes")
	}
	content := string(mdBytes)

	files := make(map[string]string)
	walkErr := filepath.WalkDir(skillDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if p == skillDir {
			return nil
		}

		rel, err := filepath.Rel(skillDir, p)
		if err != nil {
			return err
		}
		slashRel := filepath.ToSlash(rel)
		name := d.Name()

		if d.IsDir() {
			if name == ".git" || name == "node_modules" {
				return filepath.SkipDir
			}
			if allSkillDirs != nil && allSkillDirs[p] {
				return filepath.SkipDir
			}
			if strings.HasPrefix(name, ".") && !isAllowedHiddenSubpath(slashRel) {
				return filepath.SkipDir
			}
			return nil
		}

		if slashRel == "SKILL.md" || name == ".DS_Store" || name == "Thumbs.db" {
			return nil
		}
		if strings.HasPrefix(name, ".") && !isAllowedHiddenSubpath(slashRel) {
			return nil
		}

		finfo, err := d.Info()
		if err != nil {
			return nil
		}
		if finfo.Size() > maxAuxSkillFileBytes {
			return nil
		}

		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if len(raw) > maxAuxSkillFileBytes || bytes.Contains(raw, []byte{0}) || !utf8.Valid(raw) {
			return nil
		}
		files[slashRel] = string(raw)
		return nil
	})
	if walkErr != nil {
		return discoveredSkill{}, fmt.Errorf("walk skill directory %s: %w", skillDir, walkErr)
	}
	if len(files) == 0 {
		files = nil
	}

	fm := parseSkillFrontmatter(content)

	dirBase := filepath.Base(skillDir)
	if filepath.Clean(skillDir) == filepath.Clean(rootDir) || dirBase == "package" {
		if strings.TrimSpace(fallbackName) != "" {
			dirBase = strings.TrimSpace(fallbackName)
		}
	}

	name := fm.Name
	if name == "" {
		name = dirBase
	}
	slug := models.NormalizeSlug(fm.Name)
	if slug == "" {
		slug = models.NormalizeSlug(dirBase)
	}
	if slug == "" {
		slug = models.NormalizeSlug(fallbackName)
	}
	if slug == "" {
		slug = "imported-skill"
	}

	relDir, err := filepath.Rel(rootDir, skillDir)
	if err != nil {
		relDir = dirBase
	}

	sk := models.Skill{
		Slug:             slug,
		Name:             name,
		Description:      fm.Description,
		Version:          fm.Version,
		Author:           fm.Author,
		Content:          content,
		Files:            files,
		Tags:             fm.Tags,
		SHA256:           models.ComputeSkillSHA256(content, files),
		ValidationStatus: models.StatusPending,
	}

	return discoveredSkill{
		skill:   sk,
		dirBase: dirBase,
		relPath: filepath.ToSlash(relDir),
	}, nil
}

func isAllowedHiddenSubpath(slashRel string) bool {
	return strings.HasPrefix(slashRel, "scripts/") || strings.HasPrefix(slashRel, "references/")
}

type skillFrontmatter struct {
	Name        string
	Description string
	Version     string
	Author      string
	Tags        []string
}

type yamlTags []string

func (t *yamlTags) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.SequenceNode:
		var items []string
		if err := value.Decode(&items); err != nil {
			return err
		}
		*t = items
		return nil
	case yaml.ScalarNode:
		var raw string
		if err := value.Decode(&raw); err != nil {
			return err
		}
		parts := strings.Split(raw, ",")
		items := make([]string, 0, len(parts))
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				items = append(items, trimmed)
			}
		}
		*t = items
		return nil
	default:
		return nil
	}
}

func parseSkillFrontmatter(content string) skillFrontmatter {
	trimmedBOM := strings.TrimPrefix(content, "\uFEFF")
	norm := strings.ReplaceAll(trimmedBOM, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return skillFrontmatter{}
	}
	rest := norm[len("---\n"):]

	var fmBlock string
	if idx := strings.Index(rest, "\n---\n"); idx >= 0 {
		fmBlock = rest[:idx]
	} else if strings.HasSuffix(rest, "\n---") {
		fmBlock = rest[:len(rest)-len("\n---")]
	} else if idx := strings.Index(rest, "\n...\n"); idx >= 0 {
		fmBlock = rest[:idx]
	} else if strings.HasSuffix(rest, "\n...") {
		fmBlock = rest[:len(rest)-len("\n...")]
	} else {
		return skillFrontmatter{}
	}

	var parsed struct {
		Name        string   `yaml:"name"`
		Description string   `yaml:"description"`
		Version     string   `yaml:"version"`
		Author      string   `yaml:"author"`
		Tags        yamlTags `yaml:"tags"`
		Metadata    struct {
			Version string   `yaml:"version"`
			Author  string   `yaml:"author"`
			Tags    yamlTags `yaml:"tags"`
		} `yaml:"metadata"`
	}
	if err := yaml.Unmarshal([]byte(fmBlock), &parsed); err != nil {
		return skillFrontmatter{}
	}

	ver := strings.TrimSpace(parsed.Version)
	if ver == "" {
		ver = strings.TrimSpace(parsed.Metadata.Version)
	}
	auth := strings.TrimSpace(parsed.Author)
	if auth == "" {
		auth = strings.TrimSpace(parsed.Metadata.Author)
	}
	tags := mergeUniqueTags(parsed.Tags, parsed.Metadata.Tags)

	return skillFrontmatter{
		Name:        strings.TrimSpace(parsed.Name),
		Description: strings.TrimSpace(parsed.Description),
		Version:     ver,
		Author:      auth,
		Tags:        tags,
	}
}

func mergeUniqueTags(groups ...[]string) []string {
	var out []string
	seen := make(map[string]struct{})
	for _, group := range groups {
		for _, tag := range group {
			trimmed := strings.TrimSpace(tag)
			if trimmed == "" {
				continue
			}
			key := strings.ToLower(trimmed)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
