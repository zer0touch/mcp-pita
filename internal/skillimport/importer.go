package skillimport

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/agentscan"
	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

// ImportOptions configures external skill parsing, filtering, scanning, and persistence.
type ImportOptions struct {
	Source        string   `json:"source"`
	SkillFilter   string   `json:"skill_filter,omitempty"`
	ScanOnly      bool     `json:"scan_only"`
	SkipAgentScan bool     `json:"skip_agent_scan"`
	AgentScanner  string   `json:"agent_scanner,omitempty"`
	AllowUnsafe   bool     `json:"allow_unsafe"`
	Shareable     *bool    `json:"shareable,omitempty"`
	Tags          []string `json:"tags,omitempty"`
}

// Import parses opts.Source, safely fetches the skill payload without executing
// arbitrary scripts or npm hooks, discovers SKILL.md packages, runs static and
// optional Ghostty PTY agent validation, and persists safe skills to the store.
func (imp *Importer) Import(ctx context.Context, opts ImportOptions) (models.SkillImportResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if imp == nil {
		imp = NewImporter(nil, nil, nil)
	}

	now := time.Now().UTC()
	parsed, err := ParseSource(opts.Source)
	if err != nil {
		return models.SkillImportResult{
			Source:     opts.Source,
			ScanOnly:   opts.ScanOnly,
			ImportedAt: now,
		}, err
	}

	skillFilter := strings.TrimSpace(opts.SkillFilter)
	if skillFilter == "" {
		skillFilter = strings.TrimSpace(parsed.SkillFilter)
	}

	result := models.SkillImportResult{
		Source:      opts.Source,
		SourceKind:  parsed.Kind,
		ResolvedURL: parsed.ResolvedURL,
		SkillFilter: skillFilter,
		ScanOnly:    opts.ScanOnly,
		ImportedAt:  now,
	}

	if !opts.ScanOnly && imp.Store == nil {
		return result, errors.New("store is required when scan_only is false")
	}

	stageDir, err := os.MkdirTemp("", "mcp-pita-import-*")
	if err != nil {
		return result, fmt.Errorf("create staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(stageDir) }()

	fallbackName, subpath, err := imp.fetchSourceToDir(ctx, parsed, stageDir)
	if err != nil {
		return result, err
	}

	discovered, err := discoverSkillsInDir(stageDir, subpath, fallbackName)
	if err != nil {
		return result, err
	}
	if len(discovered) == 0 {
		return result, fmt.Errorf("no SKILL.md files found in %s", describeParsedSource(parsed))
	}

	selected, err := filterDiscoveredSkills(discovered, skillFilter)
	if err != nil {
		return result, err
	}
	result.Discovered = len(selected)

	shareable := true
	if opts.Shareable != nil {
		shareable = *opts.Shareable
	}

	sourceStr := strings.TrimSpace(parsed.ResolvedURL)
	if sourceStr == "" {
		sourceStr = strings.TrimSpace(opts.Source)
	}

	var scanner *agentscan.Scanner
	if !opts.SkipAgentScan {
		scanner = imp.scannerForOptions(opts.AgentScanner)
	}
	emb := imp.embedder()

	for _, item := range selected {
		sk := item.skill
		sk.Tags = mergeUniqueTags(sk.Tags, opts.Tags)
		sk.Source = sourceStr
		sk.Shareable = shareable
		sk.SHA256 = models.ComputeSkillSHA256(sk.Content, sk.Files)

		staticReport := validator.ValidateSkill(&sk)
		if !opts.SkipAgentScan && scanner != nil {
			agentRes := scanner.ScanSkill(ctx, &sk)
			agentscan.MergeValidation(staticReport, agentRes, &sk)
		}
		if sk.ValidationStatus == models.StatusFail {
			sk.Shareable = false
		}

		if opts.ScanOnly {
			result.Scanned = append(result.Scanned, sk)
			continue
		}

		if sk.ValidationStatus == models.StatusFail && !opts.AllowUnsafe {
			reason := "skill failed security validation"
			if sk.Validation != nil && strings.TrimSpace(sk.Validation.Summary) != "" {
				reason = sk.Validation.Summary
			}
			result.Rejected = append(result.Rejected, models.RejectedSkill{
				Slug:      sk.Slug,
				Reason:    reason,
				RiskScore: sk.RiskScore,
				Status:    sk.ValidationStatus,
			})
			continue
		}

		vec, embErr := emb.Embed(ctx, embeddings.TextForSkill(sk))
		if embErr != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("embed skill %q: %v", sk.Slug, embErr))
			continue
		}
		sk.Embedding = vec
		sk.EmbeddingModel = emb.Model()

		if err := imp.Store.UpsertSkill(ctx, &sk); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("save skill %q: %v", sk.Slug, err))
			continue
		}
		result.Imported = append(result.Imported, sk)
	}

	if !opts.ScanOnly && imp.Store != nil {
		auditDetails := fmt.Sprintf(
			"kind=%s discovered=%d imported=%d rejected=%d allow_unsafe=%t errors=%d",
			result.SourceKind,
			result.Discovered,
			len(result.Imported),
			len(result.Rejected),
			opts.AllowUnsafe,
			len(result.Errors),
		)
		if err := imp.Store.AppendAudit(ctx, "skill_import", sourceStr, auditDetails); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("append audit: %v", err))
		}
	}

	return result, nil
}

func (imp *Importer) scannerForOptions(spec string) *agentscan.Scanner {
	base := imp.AgentScanner
	if base == nil {
		base = agentscan.NewScanner("", "", 0)
	}
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" {
		return base
	}
	if strings.EqualFold(trimmed, "custom") {
		return agentscan.NewScanner("custom", base.CustomCmd, base.Timeout)
	}
	if isKnownAgentHarnessID(trimmed) {
		return agentscan.NewScanner(trimmed, "", base.Timeout)
	}
	return agentscan.NewScanner("", trimmed, base.Timeout)
}

func isKnownAgentHarnessID(id string) bool {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "claude", "claude-code", "codex", "opencode", "agy", "antigravity", "gemini", "gemini-cli", "cursor", "cursor-agent":
		return true
	default:
		return false
	}
}

func filterDiscoveredSkills(items []discoveredSkill, filter string) ([]discoveredSkill, error) {
	trimmed := strings.TrimSpace(filter)
	if trimmed == "" {
		return items, nil
	}

	normFilter := models.NormalizeSlug(trimmed)
	var matched []discoveredSkill
	for _, item := range items {
		if matchesSkillFilter(item, trimmed, normFilter) {
			matched = append(matched, item)
		}
	}
	if len(matched) > 0 {
		return matched, nil
	}

	discoveredNames := make([]string, 0, len(items))
	for _, item := range items {
		label := item.skill.Slug
		if item.dirBase != "" && !strings.EqualFold(item.dirBase, item.skill.Slug) {
			label = fmt.Sprintf("%s (%s)", item.skill.Slug, item.dirBase)
		}
		discoveredNames = append(discoveredNames, label)
	}
	return nil, fmt.Errorf("skill %q not found in source (discovered: %s)", trimmed, strings.Join(discoveredNames, ", "))
}

func matchesSkillFilter(item discoveredSkill, rawFilter, normFilter string) bool {
	if strings.EqualFold(item.skill.Slug, rawFilter) {
		return true
	}
	if strings.EqualFold(item.skill.Name, rawFilter) {
		return true
	}
	if strings.EqualFold(item.dirBase, rawFilter) {
		return true
	}
	if normFilter != "" {
		if item.skill.Slug == normFilter {
			return true
		}
		if models.NormalizeSlug(item.skill.Name) == normFilter {
			return true
		}
		if models.NormalizeSlug(item.dirBase) == normFilter {
			return true
		}
	}
	return false
}

func describeParsedSource(parsed ParsedSource) string {
	if parsed.ResolvedURL != "" {
		return parsed.ResolvedURL
	}
	return parsed.Raw
}
