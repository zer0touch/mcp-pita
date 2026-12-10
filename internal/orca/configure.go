package orca

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/store"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

// ConfigureWorkspace resolves the target local Orca workspace, selects target
// project-scoped harnesses, applies or removes validated MCP servers and skills
// while strictly blocking StatusFail skills, updates Store installation and audit
// records, and refreshes workspace capabilities in the returned result.
func ConfigureWorkspace(
	ctx context.Context,
	st *store.Store,
	reg *harness.Registry,
	client *Client,
	req models.OrcaConfigureRequest,
) (models.OrcaConfigureResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if st == nil {
		return models.OrcaConfigureResult{}, errors.New("store is required")
	}
	if client == nil {
		var env harness.Env
		if reg != nil {
			env = reg.Env()
		}
		client = NewClient(env)
	}
	if reg == nil {
		reg = harness.NewRegistry(client.Env)
	}

	ws, err := resolveTargetWorkspace(ctx, reg, client, req.Workspace)
	if err != nil {
		return models.OrcaConfigureResult{}, err
	}

	targetHarnesses, err := resolveTargetHarnesses(reg, ws, req)
	if err != nil {
		return models.OrcaConfigureResult{}, err
	}

	res := models.OrcaConfigureResult{
		Workspace:       ws,
		TargetHarnesses: targetHarnesses,
	}

	mcpsApplied, mcpsRemoved := applyAndRemoveMCPs(ctx, st, reg, ws, targetHarnesses, req, &res)
	skillsApplied, skillsRemoved := applyAndRemoveSkills(ctx, st, reg, ws, targetHarnesses, req, &res)

	details := fmt.Sprintf(
		"workspace=%s harnesses=%s mcps_applied=%d skills_applied=%d mcps_removed=%d skills_removed=%d blocked_skills=%d",
		firstNonEmpty(ws.DisplayName, ws.ID),
		strings.Join(targetHarnesses, ","),
		mcpsApplied,
		skillsApplied,
		mcpsRemoved,
		skillsRemoved,
		len(res.BlockedSkills),
	)
	if auditErr := st.AppendAudit(ctx, "orca_configure", ws.Path, details); auditErr != nil {
		res.Errors = append(res.Errors, fmt.Sprintf("append audit: %v", auditErr))
	}

	populateWorkspaceCapabilities(reg, &ws, &res.Errors)
	res.Workspace = ws
	return res, nil
}

func resolveTargetWorkspace(
	ctx context.Context,
	reg *harness.Registry,
	client *Client,
	rawSelector string,
) (models.OrcaWorkspace, error) {
	selector := strings.TrimSpace(rawSelector)
	if selector == "" {
		return models.OrcaWorkspace{}, errors.New("workspace is required")
	}

	discovery, err := client.Discover(ctx, DiscoverOptions{
		IncludeArchived: true,
		LocalOnly:       true,
	})
	if err != nil {
		return models.OrcaWorkspace{}, fmt.Errorf("discover workspaces: %w", err)
	}

	ws, matched, err := matchWorkspaceSelector(discovery.Workspaces, selector)
	if err != nil {
		return models.OrcaWorkspace{}, err
	}

	if !matched {
		// Fallback: accept an existing local directory path directly.
		if absPath, ok := existingDirAbsPath(selector); ok {
			ws = models.OrcaWorkspace{
				ID:          absPath,
				HostID:      "local",
				IsLocal:     true,
				Path:        absPath,
				DisplayName: filepath.Base(absPath),
			}
			single := []models.OrcaWorkspace{ws}
			resolveWorkspaceProjectNames(harness.NormalizeEnv(client.Env), nil, nil, single)
			ws = single[0]
			populateWorkspaceCapabilities(reg, &ws, nil)
			return ws, nil
		}

		// Distinguish remote workspaces from non-existent ones.
		allDisc, allErr := client.Discover(ctx, DiscoverOptions{
			IncludeArchived: true,
			LocalOnly:       false,
		})
		if allErr == nil {
			if remoteWS, remoteMatch, _ := matchWorkspaceSelector(allDisc.Workspaces, selector); remoteMatch && !remoteWS.IsLocal {
				return models.OrcaWorkspace{}, fmt.Errorf("workspace %q is remote (host %q) and cannot be configured locally", selector, remoteWS.HostID)
			}
		}
		return models.OrcaWorkspace{}, fmt.Errorf("workspace %q not found", selector)
	}

	if !ws.IsLocal {
		return models.OrcaWorkspace{}, fmt.Errorf("workspace %q is remote (host %q) and cannot be configured locally", selector, ws.HostID)
	}
	info, statErr := os.Stat(ws.Path)
	if statErr != nil || !info.IsDir() {
		return models.OrcaWorkspace{}, fmt.Errorf("workspace %q path %q does not exist locally", selector, ws.Path)
	}
	return ws, nil
}

func matchWorkspaceSelector(workspaces []models.OrcaWorkspace, selector string) (models.OrcaWorkspace, bool, error) {
	cleanSelector := filepath.Clean(selector)
	slashSelector := filepath.ToSlash(cleanSelector)

	// 1. Exact ID match.
	for _, ws := range workspaces {
		if ws.ID == selector {
			return ws, true, nil
		}
	}

	// 2. Exact path match.
	for _, ws := range workspaces {
		if ws.Path != "" && samePath(ws.Path, cleanSelector) {
			return ws, true, nil
		}
	}

	// 3. project/workspace match (exact, then case-insensitive).
	var projWSMatches []models.OrcaWorkspace
	var projWSMatchesCI []models.OrcaWorkspace
	for _, ws := range workspaces {
		if ws.ProjectName == "" {
			continue
		}
		candidates := workspaceQualifiedNames(ws)
		exactHit := false
		ciHit := false
		for _, cand := range candidates {
			if cand == selector || cand == cleanSelector || filepath.ToSlash(cand) == slashSelector {
				exactHit = true
				break
			}
			if strings.EqualFold(cand, selector) || strings.EqualFold(filepath.ToSlash(cand), slashSelector) {
				ciHit = true
			}
		}
		if exactHit {
			projWSMatches = append(projWSMatches, ws)
		} else if ciHit {
			projWSMatchesCI = append(projWSMatchesCI, ws)
		}
	}
	if len(projWSMatches) == 1 {
		return projWSMatches[0], true, nil
	}
	if len(projWSMatches) > 1 {
		return models.OrcaWorkspace{}, false, fmt.Errorf("ambiguous workspace %q matched %d workspaces; specify workspace ID or full path", selector, len(projWSMatches))
	}
	if len(projWSMatchesCI) == 1 {
		return projWSMatchesCI[0], true, nil
	}
	if len(projWSMatchesCI) > 1 {
		return models.OrcaWorkspace{}, false, fmt.Errorf("ambiguous workspace %q matched %d workspaces; specify workspace ID or full path", selector, len(projWSMatchesCI))
	}

	// 4. DisplayName (or directory basename) match.
	var nameMatches []models.OrcaWorkspace
	var nameMatchesCI []models.OrcaWorkspace
	for _, ws := range workspaces {
		base := ""
		if ws.Path != "" {
			base = filepath.Base(ws.Path)
		}
		if ws.DisplayName == selector || (base != "" && base == selector) {
			nameMatches = append(nameMatches, ws)
		} else if strings.EqualFold(ws.DisplayName, selector) || (base != "" && strings.EqualFold(base, selector)) {
			nameMatchesCI = append(nameMatchesCI, ws)
		}
	}
	if len(nameMatches) == 1 {
		return nameMatches[0], true, nil
	}
	if len(nameMatches) > 1 {
		return models.OrcaWorkspace{}, false, fmt.Errorf("ambiguous workspace %q matched %d workspaces; specify project/workspace or full path", selector, len(nameMatches))
	}
	if len(nameMatchesCI) == 1 {
		return nameMatchesCI[0], true, nil
	}
	if len(nameMatchesCI) > 1 {
		return models.OrcaWorkspace{}, false, fmt.Errorf("ambiguous workspace %q matched %d workspaces; specify project/workspace or full path", selector, len(nameMatchesCI))
	}

	return models.OrcaWorkspace{}, false, nil
}

func workspaceQualifiedNames(ws models.OrcaWorkspace) []string {
	var out []string
	if ws.DisplayName != "" {
		out = append(out, filepath.Join(ws.ProjectName, ws.DisplayName))
		out = append(out, ws.ProjectName+"/"+ws.DisplayName)
	}
	if ws.Path != "" {
		base := filepath.Base(ws.Path)
		if base != "" && base != ws.DisplayName {
			out = append(out, filepath.Join(ws.ProjectName, base))
			out = append(out, ws.ProjectName+"/"+base)
		}
	}
	return out
}

func existingDirAbsPath(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return "", false
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path), true
	}
	return filepath.Clean(absPath), true
}

func resolveTargetHarnesses(reg *harness.Registry, ws models.OrcaWorkspace, req models.OrcaConfigureRequest) ([]string, error) {
	seen := make(map[string]bool)
	var targets []string
	addHarness := func(raw string) error {
		adapter, ok := reg.Get(raw)
		if !ok {
			return fmt.Errorf("unknown harness %q; supported harness IDs: %s", raw, strings.Join(reg.IDs(), ", "))
		}
		if !adapter.SupportsScope(models.ScopeProject) {
			return fmt.Errorf("harness %q does not support %s scope", adapter.ID(), models.ScopeProject)
		}
		if !seen[adapter.ID()] {
			seen[adapter.ID()] = true
			targets = append(targets, adapter.ID())
		}
		return nil
	}

	if len(req.Harnesses) > 0 {
		for _, raw := range req.Harnesses {
			if strings.TrimSpace(raw) == "" {
				return nil, fmt.Errorf("empty harness target; supported harness IDs: %s", strings.Join(reg.IDs(), ", "))
			}
			if err := addHarness(raw); err != nil {
				return nil, err
			}
		}
		return targets, nil
	}

	if err := addHarness("orca"); err != nil {
		return nil, err
	}
	if req.IncludeWorkspaceAgent && ws.CreatedWithAgent != "" {
		if mapped := mapAgentToHarness(reg, ws.CreatedWithAgent); mapped != "" {
			_ = addHarness(mapped)
		}
	}
	for _, hID := range ws.DetectedHarnesses {
		if adapter, ok := reg.Get(hID); ok && adapter.SupportsScope(models.ScopeProject) {
			_ = addHarness(adapter.ID())
		}
	}

	return targets, nil
}

func mapAgentToHarness(reg *harness.Registry, agent string) string {
	norm := strings.ToLower(strings.TrimSpace(agent))
	switch norm {
	case "antigravity":
		return "antigravity"
	case "claude", "claude-code", "claude code":
		return "claude-code"
	case "codex":
		return "codex"
	case "gemini", "gemini-cli", "gemini cli":
		return "gemini-cli"
	case "cursor":
		return "cursor"
	case "opencode":
		return "opencode"
	default:
		if a, ok := reg.Get(norm); ok && a.SupportsScope(models.ScopeProject) {
			return a.ID()
		}
		return ""
	}
}

func applyAndRemoveMCPs(
	ctx context.Context,
	st *store.Store,
	reg *harness.Registry,
	ws models.OrcaWorkspace,
	targetHarnesses []string,
	req models.OrcaConfigureRequest,
	res *models.OrcaConfigureResult,
) (appliedCount int, removedCount int) {
	for _, rawSlug := range dedupeSlugs(req.MCPs) {
		m, err := st.GetMCPBySlug(ctx, rawSlug)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("mcp %q: %v", rawSlug, err))
			continue
		}
		if !m.Validated {
			res.Errors = append(res.Errors, fmt.Sprintf("mcp %q is not validated and cannot be deployed", m.Slug))
			continue
		}

		itemHash := computeMCPHash(*m)
		for _, hID := range targetHarnesses {
			applyRes, applyErr := reg.ApplyMCP(hID, *m, models.ScopeProject, ws.Path)
			if applyErr != nil {
				if applyRes.Action == "" {
					applyRes.Action = "error"
				}
				if applyRes.Error == "" {
					applyRes.Error = applyErr.Error()
				}
				res.Errors = append(res.Errors, fmt.Sprintf("apply mcp %q to %s: %v", m.Slug, hID, applyErr))
			} else if applyRes.Action == "applied" {
				inst := &models.Installation{
					ItemType:      "mcp",
					ItemSlug:      m.Slug,
					HarnessID:     hID,
					Scope:         models.ScopeProject,
					ProjectPath:   ws.Path,
					TargetPath:    applyRes.TargetPath,
					InstalledHash: itemHash,
				}
				if recErr := st.RecordInstallation(ctx, inst); recErr != nil {
					applyRes.Action = "error"
					applyRes.Error = fmt.Sprintf("record installation: %v", recErr)
					res.Errors = append(res.Errors, applyRes.Error)
				} else {
					appliedCount++
				}
			}
			res.MCPResults = append(res.MCPResults, applyRes)
		}
	}

	for _, rawSlug := range dedupeSlugs(req.RemoveMCPs) {
		normSlug := models.NormalizeSlug(rawSlug)
		if normSlug == "" {
			res.Errors = append(res.Errors, fmt.Sprintf("invalid mcp slug %q", rawSlug))
			continue
		}
		trimmedRaw := strings.TrimSpace(rawSlug)
		for _, hID := range targetHarnesses {
			remRes, remErr := reg.RemoveMCP(hID, normSlug, models.ScopeProject, ws.Path)
			if remErr == nil && remRes.Action == "skipped" && trimmedRaw != "" && trimmedRaw != normSlug {
				if rawRes, rawErr := reg.RemoveMCP(hID, trimmedRaw, models.ScopeProject, ws.Path); rawErr == nil && rawRes.Action == "removed" {
					remRes = rawRes
				}
			}
			if remErr != nil {
				if remRes.Action == "" {
					remRes.Action = "error"
				}
				if remRes.Error == "" {
					remRes.Error = remErr.Error()
				}
				res.Errors = append(res.Errors, fmt.Sprintf("remove mcp %q from %s: %v", normSlug, hID, remErr))
			} else {
				if delErr := st.DeleteInstallation(ctx, "mcp", normSlug, hID, models.ScopeProject, ws.Path); delErr != nil && !errors.Is(delErr, store.ErrNotFound) {
					remRes.Action = "error"
					remRes.Error = fmt.Sprintf("delete installation: %v", delErr)
					res.Errors = append(res.Errors, remRes.Error)
				} else if remRes.Action == "removed" {
					removedCount++
				}
			}
			res.MCPResults = append(res.MCPResults, remRes)
		}
	}

	return appliedCount, removedCount
}

func applyAndRemoveSkills(
	ctx context.Context,
	st *store.Store,
	reg *harness.Registry,
	ws models.OrcaWorkspace,
	targetHarnesses []string,
	req models.OrcaConfigureRequest,
	res *models.OrcaConfigureResult,
) (appliedCount int, removedCount int) {
	for _, rawSlug := range dedupeSlugs(req.Skills) {
		sk, err := st.GetSkillBySlug(ctx, rawSlug)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("skill %q: %v", rawSlug, err))
			continue
		}

		if sk.ValidationStatus == models.StatusFail {
			res.BlockedSkills = append(res.BlockedSkills, buildRejectedSkill(sk))
			continue
		}
		if sk.ValidationStatus == "" || sk.ValidationStatus == models.StatusPending {
			validator.ValidateSkill(sk)
		}
		if sk.ValidationStatus == models.StatusFail || (sk.ValidationStatus != models.StatusPass && sk.ValidationStatus != models.StatusWarn) {
			res.BlockedSkills = append(res.BlockedSkills, buildRejectedSkill(sk))
			continue
		}

		itemHash := sk.SHA256
		if itemHash == "" {
			itemHash = models.ComputeSkillSHA256(sk.Content, sk.Files)
		}

		for _, hID := range targetHarnesses {
			applyRes, applyErr := reg.ApplySkill(hID, *sk, models.ScopeProject, ws.Path)
			if applyErr != nil {
				if applyRes.Action == "" {
					applyRes.Action = "error"
				}
				if applyRes.Error == "" {
					applyRes.Error = applyErr.Error()
				}
				res.Errors = append(res.Errors, fmt.Sprintf("apply skill %q to %s: %v", sk.Slug, hID, applyErr))
			} else if applyRes.Action == "applied" {
				inst := &models.Installation{
					ItemType:      "skill",
					ItemSlug:      sk.Slug,
					HarnessID:     hID,
					Scope:         models.ScopeProject,
					ProjectPath:   ws.Path,
					TargetPath:    applyRes.TargetPath,
					InstalledHash: itemHash,
				}
				if recErr := st.RecordInstallation(ctx, inst); recErr != nil {
					applyRes.Action = "error"
					applyRes.Error = fmt.Sprintf("record installation: %v", recErr)
					res.Errors = append(res.Errors, applyRes.Error)
				} else {
					appliedCount++
				}
			}
			res.SkillResults = append(res.SkillResults, applyRes)
		}
	}

	for _, rawSlug := range dedupeSlugs(req.RemoveSkills) {
		normSlug := models.NormalizeSlug(rawSlug)
		if normSlug == "" {
			res.Errors = append(res.Errors, fmt.Sprintf("invalid skill slug %q", rawSlug))
			continue
		}
		for _, hID := range targetHarnesses {
			remRes, remErr := reg.RemoveSkill(hID, normSlug, models.ScopeProject, ws.Path)
			if remErr != nil {
				if remRes.Action == "" {
					remRes.Action = "error"
				}
				if remRes.Error == "" {
					remRes.Error = remErr.Error()
				}
				res.Errors = append(res.Errors, fmt.Sprintf("remove skill %q from %s: %v", normSlug, hID, remErr))
			} else {
				if delErr := st.DeleteInstallation(ctx, "skill", normSlug, hID, models.ScopeProject, ws.Path); delErr != nil && !errors.Is(delErr, store.ErrNotFound) {
					remRes.Action = "error"
					remRes.Error = fmt.Sprintf("delete installation: %v", delErr)
					res.Errors = append(res.Errors, remRes.Error)
				} else if remRes.Action == "removed" {
					removedCount++
				}
			}
			res.SkillResults = append(res.SkillResults, remRes)
		}
	}

	return appliedCount, removedCount
}

func buildRejectedSkill(sk *models.Skill) models.RejectedSkill {
	reason := fmt.Sprintf("skill %q blocked: validation status is %s", sk.Slug, sk.ValidationStatus)
	if sk.Validation != nil && strings.TrimSpace(sk.Validation.Summary) != "" {
		reason = sk.Validation.Summary
	}
	return models.RejectedSkill{
		Slug:      sk.Slug,
		Reason:    reason,
		RiskScore: sk.RiskScore,
		Status:    sk.ValidationStatus,
	}
}

func dedupeSlugs(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		key := models.NormalizeSlug(trimmed)
		if key == "" {
			key = trimmed
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, trimmed)
		}
	}
	return out
}

func computeMCPHash(m models.MCPServer) string {
	redacted := validator.RedactMCPForSharing(m)
	redacted.ID = ""
	redacted.Validation = nil
	redacted.CreatedAt = time.Time{}
	redacted.UpdatedAt = time.Time{}
	b, err := json.Marshal(redacted)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
