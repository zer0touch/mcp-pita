// Package orca implements discovery and configuration of Orca projects,
// repositories, and workspaces for mcp-pita.
package orca

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
)

const defaultDarwinOrcaBin = "/Applications/Orca.app/Contents/Resources/bin/orca"

// RunnerFunc executes an Orca CLI command and returns its raw stdout bytes.
type RunnerFunc func(ctx context.Context, bin string, args ...string) ([]byte, error)

// Client discovers Orca projects, repositories, and workspaces using the Orca
// CLI when available and falling back to local filesystem scanning inside Env.
type Client struct {
	Env     harness.Env
	OrcaBin string
	Runner  RunnerFunc
}

// DiscoverOptions controls filtering behavior for Client.Discover.
type DiscoverOptions struct {
	ProjectFilter   string
	IncludeArchived bool
	LocalOnly       bool
}

// NewClient constructs a Client bound to env. It looks for the `orca` binary in
// PATH, and only falls back to /Applications/Orca.app/Contents/Resources/bin/orca
// when env.HomeDir matches the current user's real home directory so tests using
// t.TempDir() remain isolated from any live Orca runtime.
func NewClient(env harness.Env) *Client {
	norm := harness.NormalizeEnv(env)
	var orcaBin string

	if bin, err := exec.LookPath("orca"); err == nil {
		orcaBin = bin
	} else if isRealHomeDir(norm.HomeDir) && isExecutableFile(defaultDarwinOrcaBin) {
		orcaBin = defaultDarwinOrcaBin
	}

	return &Client{
		Env:     norm,
		OrcaBin: orcaBin,
	}
}

func isRealHomeDir(homeDir string) bool {
	if strings.TrimSpace(homeDir) == "" {
		return false
	}
	realHome, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(realHome) == "" {
		return false
	}
	return samePath(homeDir, realHome)
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0o111 != 0
}

func defaultRunner(ctx context.Context, bin string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return out, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return out, err
	}
	return out, nil
}

// Discover enumerates Orca projects, repositories, and workspaces by querying
// the Orca CLI (when OrcaBin or Runner is configured) and merging local
// ~/orca/projects and ~/orca/workspaces entries from c.Env.HomeDir.
func (c *Client) Discover(ctx context.Context, opts DiscoverOptions) (models.OrcaDiscovery, error) {
	if c == nil {
		c = NewClient(harness.Env{})
	}
	if ctx == nil {
		ctx = context.Background()
	}

	env := harness.NormalizeEnv(c.Env)
	discovery := models.OrcaDiscovery{
		OrcaCLIPath:  c.OrcaBin,
		DiscoveredAt: time.Now().UTC(),
	}

	var (
		projects []models.OrcaProject
		repos    []models.OrcaRepo
		wsList   []models.OrcaWorkspace
	)

	cliSucceeded := false
	if c.OrcaBin != "" || c.Runner != nil {
		cliSucceeded = c.discoverFromCLI(ctx, &discovery, &projects, &repos, &wsList)
	}
	discovery.OrcaCLIAvailable = cliSucceeded

	fsAdded := discoverFromFilesystem(env, &projects, &repos, &wsList, &discovery.Warnings)
	resolveWorkspaceProjectNames(env, projects, repos, wsList)

	reg := harness.NewRegistry(env)
	for i := range wsList {
		if wsList[i].IsLocal && wsList[i].Path != "" {
			populateWorkspaceCapabilities(reg, &wsList[i], &discovery.Warnings)
		}
	}

	projects, repos, wsList = applyDiscoveryFilters(opts, projects, repos, wsList)
	assignProjectWorkspaceCounts(projects, wsList)
	sortDiscoveryEntities(projects, repos, wsList)

	switch {
	case !cliSucceeded:
		discovery.DiscoveryMode = "filesystem"
	case fsAdded > 0:
		discovery.DiscoveryMode = "cli+fs"
	default:
		discovery.DiscoveryMode = "cli"
	}

	discovery.Projects = projects
	discovery.Repos = repos
	discovery.Workspaces = wsList
	return discovery, nil
}

type cliEnvelope struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

type cliProjectResult struct {
	Projects []cliProject `json:"projects"`
}

type cliProject struct {
	ID                string                `json:"id"`
	DisplayName       string                `json:"displayName"`
	Kind              string                `json:"kind"`
	ProviderIdentity  *cliProviderIdentity  `json:"providerIdentity"`
	GitRemoteIdentity *cliGitRemoteIdentity `json:"gitRemoteIdentity"`
	SourceRepoIDs     []string              `json:"sourceRepoIds"`
}

type cliProviderIdentity struct {
	Provider string `json:"provider"`
	Owner    string `json:"owner"`
	Repo     string `json:"repo"`
}

type cliGitRemoteIdentity struct {
	RemoteURL string `json:"remoteUrl"`
}

type cliRepoResult struct {
	Repos []cliRepo `json:"repos"`
}

type cliRepo struct {
	ID                string                `json:"id"`
	Path              string                `json:"path"`
	DisplayName       string                `json:"displayName"`
	Kind              string                `json:"kind"`
	ConnectionID      string                `json:"connectionId"`
	ExecutionHostID   string                `json:"executionHostId"`
	GitRemoteIdentity *cliGitRemoteIdentity `json:"gitRemoteIdentity"`
}

type cliWorktreeResult struct {
	Worktrees []cliWorktree `json:"worktrees"`
}

type cliWorktree struct {
	ID               string `json:"id"`
	RepoID           string `json:"repoId"`
	ProjectID        string `json:"projectId"`
	HostID           string `json:"hostId"`
	Path             string `json:"path"`
	Branch           string `json:"branch"`
	DisplayName      string `json:"displayName"`
	WorkspaceStatus  string `json:"workspaceStatus"`
	CreatedWithAgent string `json:"createdWithAgent"`
	IsMainWorktree   bool   `json:"isMainWorktree"`
	IsArchived       bool   `json:"isArchived"`
}

type cliMCPListResult struct {
	Servers []json.RawMessage `json:"servers"`
}

type cliSkillsInstalledResult struct {
	Skills []json.RawMessage `json:"skills"`
}

func (c *Client) runCLIJSON(ctx context.Context, args []string, dst any) error {
	bin := c.OrcaBin
	if bin == "" {
		bin = "orca"
	}
	runner := c.Runner
	if runner == nil {
		runner = defaultRunner
	}

	raw, runErr := runner(ctx, bin, args...)
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 {
		var env cliEnvelope
		if jsonErr := json.Unmarshal(trimmed, &env); jsonErr == nil {
			if !env.OK {
				errDetail := formatCLIEnvelopeError(env.Error)
				if errDetail == "" && runErr != nil {
					errDetail = runErr.Error()
				}
				if errDetail == "" {
					errDetail = "command returned ok=false"
				}
				return errors.New(errDetail)
			}
			if runErr != nil {
				return runErr
			}
			if len(env.Result) == 0 || string(bytes.TrimSpace(env.Result)) == "null" {
				return nil
			}
			if unmarshalErr := json.Unmarshal(env.Result, dst); unmarshalErr != nil {
				return fmt.Errorf("decode result: %w", unmarshalErr)
			}
			return nil
		}
	}

	if runErr != nil {
		return runErr
	}
	return errors.New("empty or invalid JSON response from orca CLI")
}

func formatCLIEnvelopeError(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var asStr string
	if err := json.Unmarshal(raw, &asStr); err == nil {
		return strings.TrimSpace(asStr)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err == nil {
		for _, key := range []string{"message", "error", "detail"} {
			if s, ok := obj[key].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return trimmed
}

func (c *Client) discoverFromCLI(
	ctx context.Context,
	discovery *models.OrcaDiscovery,
	projects *[]models.OrcaProject,
	repos *[]models.OrcaRepo,
	workspaces *[]models.OrcaWorkspace,
) bool {
	succeeded := false

	var projRes cliProjectResult
	if err := c.runCLIJSON(ctx, []string{"project", "list", "--json"}, &projRes); err != nil {
		discovery.Warnings = append(discovery.Warnings, fmt.Sprintf("orca project list --json: %v", err))
	} else {
		succeeded = true
		for _, p := range projRes.Projects {
			item := models.OrcaProject{
				ID:            p.ID,
				DisplayName:   firstNonEmpty(p.DisplayName, p.ID),
				Kind:          p.Kind,
				SourceRepoIDs: append([]string(nil), p.SourceRepoIDs...),
			}
			if p.ProviderIdentity != nil {
				item.Provider = p.ProviderIdentity.Provider
				item.Owner = p.ProviderIdentity.Owner
				item.Repo = p.ProviderIdentity.Repo
			}
			if p.GitRemoteIdentity != nil {
				item.RemoteURL = p.GitRemoteIdentity.RemoteURL
			}
			*projects = append(*projects, item)
		}
	}

	repoByID := make(map[string]models.OrcaRepo)
	var repoRes cliRepoResult
	if err := c.runCLIJSON(ctx, []string{"repo", "list", "--json"}, &repoRes); err != nil {
		discovery.Warnings = append(discovery.Warnings, fmt.Sprintf("orca repo list --json: %v", err))
	} else {
		succeeded = true
		for _, r := range repoRes.Repos {
			isLocal := isLocalHost(r.ExecutionHostID, r.ConnectionID)
			hostID := firstNonEmpty(r.ExecutionHostID, r.ConnectionID)
			if hostID == "" && isLocal {
				hostID = "local"
			}
			repoPath := r.Path
			if isLocal && repoPath != "" {
				repoPath = filepath.Clean(repoPath)
			}
			item := models.OrcaRepo{
				ID:          r.ID,
				Path:        repoPath,
				DisplayName: firstNonEmpty(r.DisplayName, filepath.Base(repoPath), r.ID),
				Kind:        r.Kind,
				HostID:      hostID,
				IsLocal:     isLocal,
			}
			if r.GitRemoteIdentity != nil {
				item.RemoteURL = r.GitRemoteIdentity.RemoteURL
			}
			*repos = append(*repos, item)
			if item.ID != "" {
				repoByID[item.ID] = item
			}
		}
	}

	var wtRes cliWorktreeResult
	if err := c.runCLIJSON(ctx, []string{"worktree", "list", "--json"}, &wtRes); err != nil {
		discovery.Warnings = append(discovery.Warnings, fmt.Sprintf("orca worktree list --json: %v", err))
	} else {
		succeeded = true
		for _, wt := range wtRes.Worktrees {
			isLocal := isLocalHost(wt.HostID, "")
			hostID := wt.HostID
			if hostID == "" {
				if repo, ok := repoByID[wt.RepoID]; ok && !repo.IsLocal {
					isLocal = false
					hostID = repo.HostID
				} else {
					hostID = "local"
				}
			}
			wsPath := wt.Path
			if isLocal && wsPath != "" {
				wsPath = filepath.Clean(wsPath)
			}
			*workspaces = append(*workspaces, models.OrcaWorkspace{
				ID:               wt.ID,
				ProjectID:        wt.ProjectID,
				RepoID:           wt.RepoID,
				HostID:           hostID,
				IsLocal:          isLocal,
				Path:             wsPath,
				Branch:           wt.Branch,
				DisplayName:      firstNonEmpty(wt.DisplayName, filepath.Base(wsPath), wt.ID),
				Status:           wt.WorkspaceStatus,
				CreatedWithAgent: wt.CreatedWithAgent,
				IsMainWorktree:   wt.IsMainWorktree,
				IsArchived:       wt.IsArchived,
			})
		}
	}

	var mcpRes cliMCPListResult
	if err := c.runCLIJSON(ctx, []string{"mcp", "list", "--json"}, &mcpRes); err != nil {
		discovery.Warnings = append(discovery.Warnings, fmt.Sprintf("orca mcp list --json: %v", err))
	} else {
		succeeded = true
		discovery.HostMCPCount = len(mcpRes.Servers)
	}

	var skillsRes cliSkillsInstalledResult
	if err := c.runCLIJSON(ctx, []string{"skills", "installed", "--json"}, &skillsRes); err != nil {
		discovery.Warnings = append(discovery.Warnings, fmt.Sprintf("orca skills installed --json: %v", err))
	} else {
		succeeded = true
		discovery.InstalledSkillCount = len(skillsRes.Skills)
	}

	return succeeded
}

func isLocalHost(hostID, connectionID string) bool {
	if h := strings.TrimSpace(hostID); h != "" && !strings.EqualFold(h, "local") {
		return false
	}
	if c := strings.TrimSpace(connectionID); c != "" && !strings.EqualFold(c, "local") {
		return false
	}
	return true
}

func discoverFromFilesystem(
	env harness.Env,
	projects *[]models.OrcaProject,
	repos *[]models.OrcaRepo,
	workspaces *[]models.OrcaWorkspace,
	warnings *[]string,
) int {
	if strings.TrimSpace(env.HomeDir) == "" {
		return 0
	}

	added := 0
	repoByID := make(map[string]models.OrcaRepo, len(*repos))
	for _, r := range *repos {
		if r.ID != "" {
			repoByID[r.ID] = r
		}
	}

	findProjectIndex := func(projName, projPath string) int {
		for i, p := range *projects {
			if strings.EqualFold(p.DisplayName, projName) ||
				strings.EqualFold(p.Repo, projName) ||
				strings.EqualFold(p.ID, projName) ||
				strings.EqualFold(p.ID, "fs:"+projName) {
				return i
			}
			for _, repoID := range p.SourceRepoIDs {
				if r, ok := repoByID[repoID]; ok && r.IsLocal {
					if (projPath != "" && samePath(r.Path, projPath)) || strings.EqualFold(filepath.Base(r.Path), projName) {
						return i
					}
				}
			}
		}
		return -1
	}

	hasLocalRepoPath := func(path string) (string, bool) {
		for _, r := range *repos {
			if r.IsLocal && r.Path != "" && samePath(r.Path, path) {
				return r.ID, true
			}
		}
		return "", false
	}

	hasLocalWorkspacePath := func(path string) bool {
		for _, ws := range *workspaces {
			if ws.IsLocal && ws.Path != "" && samePath(ws.Path, path) {
				return true
			}
		}
		return false
	}

	projectsRoot := filepath.Join(env.HomeDir, "orca", "projects")
	projEntries, err := readVisibleDirs(projectsRoot)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("scan %s: %v", projectsRoot, err))
	} else {
		for _, entry := range projEntries {
			projName := entry.Name()
			projPath := filepath.Clean(filepath.Join(projectsRoot, projName))

			repoID, repoExists := hasLocalRepoPath(projPath)
			if !repoExists {
				repoKind := "folder"
				if _, gitErr := os.Stat(filepath.Join(projPath, ".git")); gitErr == nil {
					repoKind = "git"
				}
				repoID = "fs:" + projName
				repo := models.OrcaRepo{
					ID:          repoID,
					Path:        projPath,
					DisplayName: projName,
					Kind:        repoKind,
					HostID:      "local",
					IsLocal:     true,
				}
				*repos = append(*repos, repo)
				repoByID[repoID] = repo
			}

			if idx := findProjectIndex(projName, projPath); idx < 0 {
				*projects = append(*projects, models.OrcaProject{
					ID:            "fs:" + projName,
					DisplayName:   projName,
					Kind:          "local",
					SourceRepoIDs: []string{repoID},
				})
				added++
			}
		}
	}

	workspacesRoot := filepath.Join(env.HomeDir, "orca", "workspaces")
	wsProjectEntries, err := readVisibleDirs(workspacesRoot)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("scan %s: %v", workspacesRoot, err))
		return added
	}

	for _, projEntry := range wsProjectEntries {
		projName := projEntry.Name()
		projDir := filepath.Join(workspacesRoot, projName)
		wsEntries, wsErr := readVisibleDirs(projDir)
		if wsErr != nil {
			*warnings = append(*warnings, fmt.Sprintf("scan %s: %v", projDir, wsErr))
			continue
		}
		if len(wsEntries) == 0 {
			continue
		}

		projIdx := findProjectIndex(projName, filepath.Join(projectsRoot, projName))
		if projIdx < 0 {
			*projects = append(*projects, models.OrcaProject{
				ID:          "fs:" + projName,
				DisplayName: projName,
				Kind:        "local",
			})
			projIdx = len(*projects) - 1
			added++
		}
		proj := (*projects)[projIdx]

		var matchedRepoID string
		for _, rid := range proj.SourceRepoIDs {
			if r, ok := repoByID[rid]; ok && r.IsLocal {
				matchedRepoID = r.ID
				break
			}
		}

		for _, wsEntry := range wsEntries {
			wsName := wsEntry.Name()
			wsPath := filepath.Clean(filepath.Join(projDir, wsName))
			if hasLocalWorkspacePath(wsPath) {
				continue
			}

			*workspaces = append(*workspaces, models.OrcaWorkspace{
				ID:          "fs:" + projName + "/" + wsName,
				ProjectID:   proj.ID,
				ProjectName: firstNonEmpty(proj.DisplayName, projName),
				RepoID:      matchedRepoID,
				HostID:      "local",
				IsLocal:     true,
				Path:        wsPath,
				DisplayName: wsName,
			})
			added++
		}
	}

	return added
}

func readVisibleDirs(root string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var dirs []os.DirEntry
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		info, statErr := os.Stat(filepath.Join(root, name))
		if statErr != nil || !info.IsDir() {
			continue
		}
		dirs = append(dirs, entry)
	}
	return dirs, nil
}

func resolveWorkspaceProjectNames(
	env harness.Env,
	projects []models.OrcaProject,
	repos []models.OrcaRepo,
	workspaces []models.OrcaWorkspace,
) {
	projectByID := make(map[string]models.OrcaProject, len(projects))
	for _, p := range projects {
		projectByID[p.ID] = p
	}
	repoByID := make(map[string]models.OrcaRepo, len(repos))
	for _, r := range repos {
		repoByID[r.ID] = r
	}

	wsRoot := ""
	if strings.TrimSpace(env.HomeDir) != "" {
		wsRoot = filepath.Clean(filepath.Join(env.HomeDir, "orca", "workspaces"))
	}

	for i := range workspaces {
		if workspaces[i].ProjectName != "" {
			continue
		}
		if p, ok := projectByID[workspaces[i].ProjectID]; ok {
			workspaces[i].ProjectName = firstNonEmpty(p.DisplayName, p.ID)
			continue
		}
		if r, ok := repoByID[workspaces[i].RepoID]; ok && r.DisplayName != "" {
			workspaces[i].ProjectName = r.DisplayName
			continue
		}
		if wsRoot != "" && workspaces[i].IsLocal && workspaces[i].Path != "" {
			if rel, err := filepath.Rel(wsRoot, workspaces[i].Path); err == nil && !strings.HasPrefix(rel, "..") {
				parts := strings.Split(filepath.ToSlash(rel), "/")
				if len(parts) >= 2 && parts[0] != "" && parts[0] != "." {
					workspaces[i].ProjectName = parts[0]
				}
			}
		}
	}
}

func populateWorkspaceCapabilities(reg *harness.Registry, ws *models.OrcaWorkspace, warnings *[]string) {
	if ws == nil || !ws.IsLocal || strings.TrimSpace(ws.Path) == "" {
		return
	}
	info, err := os.Stat(ws.Path)
	if err != nil || !info.IsDir() {
		return
	}

	detected := reg.DetectProject(ws.Path)
	ws.DetectedHarnesses = detected

	// Always scan "orca" (covers .orca/mcp.json and .agents/skills), plus any
	// detected harnesses supporting project scope.
	scanIDs := []string{"orca"}
	seenHarness := map[string]bool{"orca": true}
	for _, hID := range detected {
		if seenHarness[hID] {
			continue
		}
		adapter, ok := reg.Get(hID)
		if !ok || !adapter.SupportsScope(models.ScopeProject) {
			continue
		}
		seenHarness[hID] = true
		scanIDs = append(scanIDs, hID)
	}

	mcpSet := make(map[string]struct{})
	skillSet := make(map[string]struct{})
	for _, hID := range scanIDs {
		mcps, skills, scanErr := reg.ScanHarness(hID, models.ScopeProject, ws.Path)
		if scanErr != nil {
			if warnings != nil {
				*warnings = append(*warnings, fmt.Sprintf("scan %s in %s: %v", hID, ws.Path, scanErr))
			}
			continue
		}
		for _, m := range mcps {
			if slug := strings.TrimSpace(m.Slug); slug != "" {
				mcpSet[slug] = struct{}{}
			}
		}
		for _, sk := range skills {
			if slug := strings.TrimSpace(sk.Slug); slug != "" {
				skillSet[slug] = struct{}{}
			}
		}
	}

	ws.ConfiguredMCPs = sortedKeys(mcpSet)
	ws.InstalledSkills = sortedKeys(skillSet)
}

func applyDiscoveryFilters(
	opts DiscoverOptions,
	projects []models.OrcaProject,
	repos []models.OrcaRepo,
	workspaces []models.OrcaWorkspace,
) ([]models.OrcaProject, []models.OrcaRepo, []models.OrcaWorkspace) {
	filter := strings.ToLower(strings.TrimSpace(opts.ProjectFilter))

	var filteredWorkspaces []models.OrcaWorkspace
	keptRepoIDs := make(map[string]bool)
	for _, ws := range workspaces {
		if !opts.IncludeArchived && ws.IsArchived {
			continue
		}
		if opts.LocalOnly && !ws.IsLocal {
			continue
		}
		if filter != "" && !matchesProjectFilter(filter, ws.ProjectID, ws.ProjectName) {
			continue
		}
		filteredWorkspaces = append(filteredWorkspaces, ws)
		if ws.RepoID != "" {
			keptRepoIDs[ws.RepoID] = true
		}
	}

	var filteredProjects []models.OrcaProject
	for _, p := range projects {
		if filter != "" && !matchesProjectFilter(filter, p.ID, p.DisplayName) {
			continue
		}
		filteredProjects = append(filteredProjects, p)
		for _, rid := range p.SourceRepoIDs {
			keptRepoIDs[rid] = true
		}
	}

	var filteredRepos []models.OrcaRepo
	for _, r := range repos {
		if opts.LocalOnly && !r.IsLocal {
			continue
		}
		if filter != "" && !keptRepoIDs[r.ID] && !matchesProjectFilter(filter, r.ID, r.DisplayName) {
			continue
		}
		filteredRepos = append(filteredRepos, r)
	}

	return filteredProjects, filteredRepos, filteredWorkspaces
}

func matchesProjectFilter(needle string, fields ...string) bool {
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), needle) {
			return true
		}
	}
	return false
}

func assignProjectWorkspaceCounts(projects []models.OrcaProject, workspaces []models.OrcaWorkspace) {
	countsByID := make(map[string]int, len(projects))
	countsByName := make(map[string]int, len(projects))
	for _, ws := range workspaces {
		if ws.ProjectID != "" {
			countsByID[ws.ProjectID]++
		} else if ws.ProjectName != "" {
			countsByName[strings.ToLower(ws.ProjectName)]++
		}
	}
	for i := range projects {
		count := countsByID[projects[i].ID]
		if projects[i].DisplayName != "" {
			count += countsByName[strings.ToLower(projects[i].DisplayName)]
		}
		projects[i].WorkspaceCount = count
	}
}

func sortDiscoveryEntities(projects []models.OrcaProject, repos []models.OrcaRepo, workspaces []models.OrcaWorkspace) {
	sort.Slice(projects, func(i, j int) bool {
		di, dj := strings.ToLower(projects[i].DisplayName), strings.ToLower(projects[j].DisplayName)
		if di != dj {
			return di < dj
		}
		return projects[i].ID < projects[j].ID
	})
	sort.Slice(repos, func(i, j int) bool {
		di, dj := strings.ToLower(repos[i].DisplayName), strings.ToLower(repos[j].DisplayName)
		if di != dj {
			return di < dj
		}
		if repos[i].Path != repos[j].Path {
			return repos[i].Path < repos[j].Path
		}
		return repos[i].ID < repos[j].ID
	})
	sort.Slice(workspaces, func(i, j int) bool {
		pi, pj := strings.ToLower(workspaces[i].ProjectName), strings.ToLower(workspaces[j].ProjectName)
		if pi != pj {
			return pi < pj
		}
		di, dj := strings.ToLower(workspaces[i].DisplayName), strings.ToLower(workspaces[j].DisplayName)
		if di != dj {
			return di < dj
		}
		if workspaces[i].Path != workspaces[j].Path {
			return workspaces[i].Path < workspaces[j].Path
		}
		return workspaces[i].ID < workspaces[j].ID
	})
}

func sortedKeys(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func samePath(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if ca == cb {
		return true
	}
	ea, errA := filepath.EvalSymlinks(ca)
	eb, errB := filepath.EvalSymlinks(cb)
	if errA == nil && errB == nil {
		return ea == eb
	}
	return false
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
