// Package network implements peer-to-peer catalogue bundle construction,
// zero-trust peer synchronization, and local share URL discovery.
package network

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/plugins"
	"github.com/zer0touch/mcp-pita/internal/store"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

const (
	peerHTTPTimeout    = 30 * time.Second
	maxBundleBodyBytes = 32 << 20 // 32 MiB
	maxErrorBodyBytes  = 4096
)

// BuildShareBundle constructs a shareable CatalogueBundle containing only validated,
// shareable MCP servers (with secrets redacted), validated skills (pass or warn only),
// validated Antigravity plugins (pass or warn only, with bundled MCP secrets redacted),
// shareable roles, and shareable non-expired memories.
func BuildShareBundle(ctx context.Context, st *store.Store, nodeName, version string) (models.CatalogueBundle, error) {
	if st == nil {
		return models.CatalogueBundle{}, errors.New("store cannot be nil")
	}

	rawMCPs, err := st.ListMCPs(ctx, models.MCPFilter{
		ShareableOnly: true,
		ValidatedOnly: true,
	})
	if err != nil {
		return models.CatalogueBundle{}, fmt.Errorf("list shareable mcps: %w", err)
	}

	mcps := make([]models.MCPServer, 0, len(rawMCPs))
	for _, m := range rawMCPs {
		if !m.Shareable || !m.Validated {
			continue
		}
		mcps = append(mcps, validator.RedactMCPForSharing(m))
	}

	rawSkills, err := st.ListSkills(ctx, models.SkillFilter{
		ShareableOnly: true,
		ValidatedOnly: true,
	})
	if err != nil {
		return models.CatalogueBundle{}, fmt.Errorf("list shareable skills: %w", err)
	}

	skills := make([]models.Skill, 0, len(rawSkills))
	for _, sk := range rawSkills {
		if !sk.Shareable {
			continue
		}
		if sk.ValidationStatus == models.StatusFail || sk.ValidationStatus == models.StatusPending {
			continue
		}
		if sk.ValidationStatus != models.StatusPass && sk.ValidationStatus != models.StatusWarn {
			continue
		}
		if strings.TrimSpace(sk.SHA256) == "" {
			sk.SHA256 = models.ComputeSkillSHA256(sk.Content, sk.Files)
		}
		skills = append(skills, sk)
	}

	rawRoles, err := st.ListRoles(ctx, models.RoleFilter{ShareableOnly: true})
	if err != nil {
		return models.CatalogueBundle{}, fmt.Errorf("list shareable roles: %w", err)
	}
	roles := make([]models.Role, 0, len(rawRoles))
	for _, r := range rawRoles {
		if !r.Shareable {
			continue
		}
		roles = append(roles, r)
	}

	rawMemories, err := st.ListMemories(ctx, models.MemoryFilter{ShareableOnly: true})
	if err != nil {
		return models.CatalogueBundle{}, fmt.Errorf("list shareable memories: %w", err)
	}
	now := time.Now().UTC()
	memories := make([]models.Memory, 0, len(rawMemories))
	for _, mem := range rawMemories {
		if !mem.Shareable {
			continue
		}
		if mem.ExpiresAt != nil && !mem.ExpiresAt.IsZero() && mem.ExpiresAt.Before(now) {
			continue
		}
		memories = append(memories, mem)
	}

	rawPlugins, err := st.ListPlugins(ctx, models.PluginFilter{ShareableOnly: true, ValidatedOnly: true})
	if err != nil {
		return models.CatalogueBundle{}, fmt.Errorf("list shareable plugins: %w", err)
	}
	pluginsOut := make([]models.AntigravityPlugin, 0, len(rawPlugins))
	for _, p := range rawPlugins {
		if !p.Shareable || (p.ValidationStatus != models.StatusPass && p.ValidationStatus != models.StatusWarn) {
			continue
		}
		pluginsOut = append(pluginsOut, plugins.RedactPluginForSharing(p))
	}

	return models.CatalogueBundle{
		Version:     version,
		NodeName:    nodeName,
		GeneratedAt: now,
		MCPServers:  mcps,
		Skills:      skills,
		Plugins:     pluginsOut,
		Roles:       roles,
		Memories:    memories,
	}, nil
}

// PullOptions configures peer catalogue pull behavior.
type PullOptions struct {
	Embedder              embeddings.Embedder
	PreserveNewer         bool // Skip unchanged items and keep local items with newer UpdatedAt
	QuietAuditIfUnchanged bool // Omit sync_pull audit row when nothing changed and no errors occurred
}

// PullFromPeer fetches a remote peer's share bundle from <peerURL>/share/v1/catalogue,
// verifies SHA256 integrity, re-validates every skill and MCP locally (zero-trust),
// redacts MCP secrets, recomputes local embeddings, upserts safe items, and records an audit log entry.
func PullFromPeer(ctx context.Context, st *store.Store, peerURL, apiToken string) (models.SyncResult, error) {
	return PullFromPeerWithEmbedder(ctx, st, peerURL, apiToken, embeddings.NewLocalEmbedder(embeddings.DefaultDimensions))
}

// PullFromPeerWithEmbedder behaves like PullFromPeer while computing local vector embeddings
// for imported MCPs, skills, roles, and memories using emb (defaulting to LocalEmbedder if nil).
func PullFromPeerWithEmbedder(ctx context.Context, st *store.Store, peerURL, apiToken string, emb embeddings.Embedder) (models.SyncResult, error) {
	return PullFromPeerWithOptions(ctx, st, peerURL, apiToken, PullOptions{Embedder: emb})
}

// PullFromPeerWithOptions pulls a peer's share bundle with configurable conflict-preservation and audit controls.
func PullFromPeerWithOptions(ctx context.Context, st *store.Store, peerURL, apiToken string, opts PullOptions) (models.SyncResult, error) {
	if st == nil {
		return models.SyncResult{}, errors.New("store cannot be nil")
	}
	emb := opts.Embedder
	if emb == nil {
		emb = embeddings.NewLocalEmbedder(embeddings.DefaultDimensions)
	}
	trimmedURL := strings.TrimRight(strings.TrimSpace(peerURL), "/")
	if trimmedURL == "" {
		return models.SyncResult{}, errors.New("peer url cannot be empty")
	}

	parsedURL, err := url.Parse(trimmedURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return models.SyncResult{}, fmt.Errorf("invalid peer url %q", peerURL)
	}

	result := models.SyncResult{
		PeerURL:  trimmedURL,
		SyncedAt: time.Now().UTC(),
	}

	endpoint := trimmedURL + "/share/v1/catalogue"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return result, fmt.Errorf("build peer request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if tok := strings.TrimSpace(apiToken); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	tr := &http.Transport{Proxy: nil}
	defer tr.CloseIdleConnections()
	client := &http.Client{Timeout: peerHTTPTimeout, Transport: tr}
	resp, err := client.Do(req)
	if err != nil {
		return result, fmt.Errorf("fetch peer catalogue from %s: %w", trimmedURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
		msg := strings.TrimSpace(string(errBody))
		if msg != "" {
			return result, fmt.Errorf("peer %s returned HTTP %d: %s", trimmedURL, resp.StatusCode, msg)
		}
		return result, fmt.Errorf("peer %s returned HTTP %d", trimmedURL, resp.StatusCode)
	}

	var bundle models.CatalogueBundle
	dec := json.NewDecoder(io.LimitReader(resp.Body, maxBundleBodyBytes))
	if err := dec.Decode(&bundle); err != nil {
		return result, fmt.Errorf("decode peer catalogue from %s: %w", trimmedURL, err)
	}

	for _, sk := range bundle.Skills {
		slugSource := sk.Slug
		if strings.TrimSpace(slugSource) == "" {
			slugSource = sk.Name
		}
		normSlug := models.NormalizeSlug(slugSource)
		if normSlug == "" {
			result.SkillsRejected = append(result.SkillsRejected, models.RejectedSkill{
				Slug:      sk.Slug,
				Reason:    "empty or invalid skill slug",
				RiskScore: 100,
				Status:    models.StatusFail,
			})
			continue
		}
		sk.Slug = normSlug

		computedSHA := models.ComputeSkillSHA256(sk.Content, sk.Files)
		remoteSHA := strings.TrimSpace(sk.SHA256)
		if remoteSHA != "" && !strings.EqualFold(remoteSHA, computedSHA) {
			result.SkillsRejected = append(result.SkillsRejected, models.RejectedSkill{
				Slug:      sk.Slug,
				Reason:    "sha256 mismatch",
				RiskScore: 100,
				Status:    models.StatusFail,
			})
			continue
		}
		sk.SHA256 = computedSHA

		// Never trust remote validation verdicts; always re-scan locally.
		report := validator.ValidateSkill(&sk)
		if report.Status == models.StatusFail {
			result.SkillsRejected = append(result.SkillsRejected, models.RejectedSkill{
				Slug:      sk.Slug,
				Reason:    formatSkillRejectReason(report),
				RiskScore: report.RiskScore,
				Status:    report.Status,
			})
			continue
		}

		existingSkill, getErr := st.GetSkillBySlug(ctx, sk.Slug)
		var exists bool
		switch {
		case getErr == nil:
			exists = true
		case errors.Is(getErr, store.ErrNotFound):
			exists = false
		default:
			result.Errors = append(result.Errors, fmt.Sprintf("lookup skill %q: %v", sk.Slug, getErr))
			continue
		}

		if exists && opts.PreserveNewer {
			if skillsEquivalent(*existingSkill, sk) || isLocalNewer(existingSkill.UpdatedAt, sk.UpdatedAt) {
				result.SkillsSkipped++
				continue
			}
		}

		vec, embErr := emb.Embed(ctx, embeddings.TextForSkill(sk))
		if embErr != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("embed skill %q: %v", sk.Slug, embErr))
			continue
		}
		sk.Embedding = vec
		sk.EmbeddingModel = emb.Model()
		sk.ID = ""
		sk.Source = trimmedURL
		if err := st.UpsertSkill(ctx, &sk); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("upsert skill %q: %v", sk.Slug, err))
			continue
		}
		if exists {
			result.SkillsUpdated++
		} else {
			result.SkillsAdded++
		}
	}

	for _, p := range bundle.Plugins {
		slug := models.NormalizeSlug(p.Slug)
		if slug == "" {
			slug = models.NormalizeSlug(p.Name)
		}
		if slug == "" {
			result.Errors = append(result.Errors, "skipping plugin with empty slug/name")
			result.PluginsRejected = append(result.PluginsRejected, models.RejectedSkill{
				Slug:      p.Slug,
				Reason:    "empty or invalid plugin slug",
				RiskScore: 100,
				Status:    models.StatusFail,
			})
			continue
		}
		p.Slug = slug
		if p.Name == "" {
			p.Name = slug
		}

		computedSHA := models.ComputePluginSHA256(p)
		if strings.TrimSpace(p.SHA256) != "" && !strings.EqualFold(strings.TrimSpace(p.SHA256), computedSHA) {
			result.PluginsRejected = append(result.PluginsRejected, models.RejectedSkill{
				Slug:      slug,
				Reason:    "sha256 mismatch",
				RiskScore: 100,
				Status:    models.StatusFail,
			})
			result.Errors = append(result.Errors, fmt.Sprintf("plugin %q rejected: sha256 mismatch (got %s, computed %s)", slug, p.SHA256, computedSHA))
			continue
		}

		p = plugins.RedactPluginForSharing(p)
		report := plugins.ValidatePlugin(&p)
		if report.Status == models.StatusFail {
			result.PluginsRejected = append(result.PluginsRejected, models.RejectedSkill{
				Slug:      slug,
				Reason:    formatSkillRejectReason(report),
				RiskScore: report.RiskScore,
				Status:    report.Status,
			})
			continue
		}
		p.ID = ""
		p.Source = trimmedURL
		p.Shareable = true

		existingPlug, err := st.GetPluginBySlug(ctx, slug)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			result.Errors = append(result.Errors, fmt.Sprintf("lookup plugin %q: %v", slug, err))
			continue
		}
		exists := err == nil && existingPlug != nil
		if exists && opts.PreserveNewer {
			if pluginsEquivalent(*existingPlug, p) || isLocalNewer(existingPlug.UpdatedAt, p.UpdatedAt) {
				result.PluginsSkipped++
				continue
			}
		}

		if emb != nil {
			vec, embErr := emb.Embed(ctx, embeddings.TextForPlugin(p))
			if embErr != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("embed plugin %q: %v", slug, embErr))
			} else if len(vec) > 0 {
				p.Embedding = vec
				p.EmbeddingModel = emb.Model()
			}
		}

		if err := st.UpsertPlugin(ctx, &p); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("upsert plugin %q: %v", slug, err))
			continue
		}
		if exists {
			result.PluginsUpdated++
		} else {
			result.PluginsAdded++
		}
	}

	for _, m := range bundle.MCPServers {
		m = validator.RedactMCPForSharing(m)

		slugSource := m.Slug
		if strings.TrimSpace(slugSource) == "" {
			slugSource = m.Name
		}
		normSlug := models.NormalizeSlug(slugSource)
		if normSlug == "" {
			result.Errors = append(result.Errors, fmt.Sprintf("mcp %q rejected: empty or invalid slug", m.Slug))
			continue
		}
		m.Slug = normSlug

		report := validator.ValidateMCP(&m)
		if report.Status == models.StatusFail {
			result.Errors = append(result.Errors, fmt.Sprintf("mcp %q rejected: %s", m.Slug, report.Summary))
			continue
		}

		existingMCP, getErr := st.GetMCPBySlug(ctx, m.Slug)
		var exists bool
		switch {
		case getErr == nil:
			exists = true
		case errors.Is(getErr, store.ErrNotFound):
			exists = false
		default:
			result.Errors = append(result.Errors, fmt.Sprintf("lookup mcp %q: %v", m.Slug, getErr))
			continue
		}

		if exists && opts.PreserveNewer {
			if mcpsEquivalent(*existingMCP, m) || isLocalNewer(existingMCP.UpdatedAt, m.UpdatedAt) {
				result.MCPsSkipped++
				continue
			}
			// Preserve concrete local env/header credentials when remote sent redacted placeholders.
			m = preserveLocalMCPSecrets(*existingMCP, m)
		}

		vec, embErr := emb.Embed(ctx, embeddings.TextForMCP(m))
		if embErr != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("embed mcp %q: %v", m.Slug, embErr))
			continue
		}
		m.Embedding = vec
		m.EmbeddingModel = emb.Model()
		m.ID = ""
		m.Source = trimmedURL
		if err := st.UpsertMCP(ctx, &m); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("upsert mcp %q: %v", m.Slug, err))
			continue
		}
		if exists {
			result.MCPsUpdated++
		} else {
			result.MCPsAdded++
		}
	}

	for _, r := range bundle.Roles {
		slugSource := r.Slug
		if strings.TrimSpace(slugSource) == "" {
			slugSource = r.Name
		}
		normSlug := models.NormalizeSlug(slugSource)
		if normSlug == "" {
			continue
		}
		r.Slug = normSlug

		existingRole, getErr := st.GetRoleBySlug(ctx, r.Slug)
		var exists bool
		switch {
		case getErr == nil:
			exists = true
		case errors.Is(getErr, store.ErrNotFound):
			exists = false
		default:
			result.Errors = append(result.Errors, fmt.Sprintf("lookup role %q: %v", r.Slug, getErr))
			continue
		}

		if exists && opts.PreserveNewer {
			if rolesEquivalent(*existingRole, r) || isLocalNewer(existingRole.UpdatedAt, r.UpdatedAt) {
				result.RolesSkipped++
				continue
			}
		}

		vec, embErr := emb.Embed(ctx, embeddings.TextForRole(r))
		if embErr != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("embed role %q: %v", r.Slug, embErr))
			continue
		}
		r.Embedding = vec
		r.EmbeddingModel = emb.Model()
		r.ID = ""
		r.Source = trimmedURL
		if err := st.UpsertRole(ctx, &r); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("upsert role %q: %v", r.Slug, err))
			continue
		}
		if exists {
			result.RolesUpdated++
		} else {
			result.RolesAdded++
		}
	}

	now := time.Now().UTC()
	for _, mem := range bundle.Memories {
		if mem.ExpiresAt != nil && !mem.ExpiresAt.IsZero() && mem.ExpiresAt.Before(now) {
			continue
		}
		slugSource := mem.Slug
		if strings.TrimSpace(slugSource) == "" {
			slugSource = mem.Title
		}
		normSlug := models.NormalizeSlug(slugSource)
		if normSlug == "" {
			continue
		}
		mem.Slug = normSlug

		existingMem, getErr := st.GetMemoryBySlug(ctx, mem.Slug)
		var exists bool
		switch {
		case getErr == nil:
			exists = true
		case errors.Is(getErr, store.ErrNotFound):
			exists = false
		default:
			result.Errors = append(result.Errors, fmt.Sprintf("lookup memory %q: %v", mem.Slug, getErr))
			continue
		}

		if exists && opts.PreserveNewer {
			if memoriesEquivalent(*existingMem, mem) || isLocalNewer(existingMem.UpdatedAt, mem.UpdatedAt) {
				result.MemoriesSkipped++
				continue
			}
		}

		vec, embErr := emb.Embed(ctx, embeddings.TextForMemory(mem))
		if embErr != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("embed memory %q: %v", mem.Slug, embErr))
			continue
		}
		mem.Embedding = vec
		mem.EmbeddingModel = emb.Model()
		mem.ID = ""
		mem.AccessCount = 0
		mem.Source = trimmedURL
		if err := st.UpsertMemory(ctx, &mem); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("upsert memory %q: %v", mem.Slug, err))
			continue
		}
		if exists {
			result.MemoriesUpdated++
		} else {
			result.MemoriesAdded++
		}
	}

	changed := result.MCPsAdded+result.MCPsUpdated+
		result.SkillsAdded+result.SkillsUpdated+
		result.PluginsAdded+result.PluginsUpdated+
		result.RolesAdded+result.RolesUpdated+
		result.MemoriesAdded+result.MemoriesUpdated+
		len(result.SkillsRejected)+len(result.PluginsRejected)+len(result.Errors) > 0

	if changed || !opts.QuietAuditIfUnchanged {
		auditDetails := fmt.Sprintf("mcps_added=%d mcps_updated=%d skills_added=%d skills_updated=%d plugins_added=%d plugins_updated=%d roles_added=%d roles_updated=%d memories_added=%d memories_updated=%d skills_rejected=%d plugins_rejected=%d errors=%d",
			result.MCPsAdded, result.MCPsUpdated, result.SkillsAdded, result.SkillsUpdated,
			result.PluginsAdded, result.PluginsUpdated,
			result.RolesAdded, result.RolesUpdated, result.MemoriesAdded, result.MemoriesUpdated,
			len(result.SkillsRejected), len(result.PluginsRejected), len(result.Errors))
		if err := st.AppendAudit(ctx, "sync_pull", trimmedURL, auditDetails); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("append audit: %v", err))
		}
	}

	return result, nil
}

func isLocalNewer(localUpdated, remoteUpdated time.Time) bool {
	if localUpdated.IsZero() || remoteUpdated.IsZero() {
		return false
	}
	return localUpdated.UTC().After(remoteUpdated.UTC())
}

func skillsEquivalent(a, b models.Skill) bool {
	return a.Slug == b.Slug &&
		a.Name == b.Name &&
		a.Description == b.Description &&
		a.Version == b.Version &&
		a.Author == b.Author &&
		a.SHA256 == b.SHA256 &&
		a.Shareable == b.Shareable &&
		slices.Equal(a.Tags, b.Tags)
}

func mcpsEquivalent(local, remote models.MCPServer) bool {
	ra := validator.RedactMCPForSharing(local)
	rb := validator.RedactMCPForSharing(remote)
	return ra.Slug == rb.Slug &&
		ra.Name == rb.Name &&
		ra.Description == rb.Description &&
		ra.Transport == rb.Transport &&
		ra.Command == rb.Command &&
		slices.Equal(ra.Args, rb.Args) &&
		ra.URL == rb.URL &&
		maps.Equal(ra.Headers, rb.Headers) &&
		maps.Equal(ra.Env, rb.Env) &&
		ra.Cwd == rb.Cwd &&
		slices.Equal(ra.Tags, rb.Tags) &&
		dependenciesEqual(ra.Dependencies, rb.Dependencies) &&
		ra.Validated == rb.Validated &&
		ra.Shareable == rb.Shareable
}

func dependenciesEqual(a, b []models.MCPDependency) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name ||
			a[i].Kind != b[i].Kind ||
			a[i].CheckCmd != b[i].CheckCmd ||
			a[i].VersionArg != b[i].VersionArg ||
			a[i].MinVersion != b[i].MinVersion ||
			a[i].Package != b[i].Package ||
			a[i].InstallHint != b[i].InstallHint ||
			a[i].Optional != b[i].Optional ||
			!maps.Equal(a[i].Packages, b[i].Packages) {
			return false
		}
	}
	return true
}

func pluginsEquivalent(local, remote models.AntigravityPlugin) bool {
	ra := plugins.RedactPluginForSharing(local)
	rb := plugins.RedactPluginForSharing(remote)
	return ra.Slug == rb.Slug &&
		ra.Name == rb.Name &&
		ra.DisplayName == rb.DisplayName &&
		ra.Version == rb.Version &&
		ra.Description == rb.Description &&
		ra.Author == rb.Author &&
		ra.Homepage == rb.Homepage &&
		ra.Repository == rb.Repository &&
		ra.SHA256 == rb.SHA256 &&
		ra.ValidationStatus == rb.ValidationStatus &&
		ra.Shareable == rb.Shareable &&
		slices.Equal(ra.Tags, rb.Tags) &&
		slices.Equal(ra.SuggestedPrompts, rb.SuggestedPrompts)
}

func preserveLocalMCPSecrets(local, incoming models.MCPServer) models.MCPServer {
	if len(incoming.Env) > 0 && len(local.Env) > 0 {
		merged := maps.Clone(incoming.Env)
		for k, v := range merged {
			if isPlaceholderRef(v) && local.Env[k] != "" && !isPlaceholderRef(local.Env[k]) {
				merged[k] = local.Env[k]
			}
		}
		incoming.Env = merged
	}
	if len(incoming.Headers) > 0 && len(local.Headers) > 0 {
		merged := maps.Clone(incoming.Headers)
		for k, v := range merged {
			if isPlaceholderRef(v) && local.Headers[k] != "" && !isPlaceholderRef(local.Headers[k]) {
				merged[k] = local.Headers[k]
			}
		}
		incoming.Headers = merged
	}
	return incoming
}

func isPlaceholderRef(v string) bool {
	return len(v) > 3 && strings.HasPrefix(v, "${") && strings.HasSuffix(v, "}")
}

func rolesEquivalent(a, b models.Role) bool {
	return a.Slug == b.Slug &&
		a.Name == b.Name &&
		a.Description == b.Description &&
		a.SystemPrompt == b.SystemPrompt &&
		slices.Equal(a.Capabilities, b.Capabilities) &&
		slices.Equal(a.RecommendedSkills, b.RecommendedSkills) &&
		slices.Equal(a.RecommendedMCPs, b.RecommendedMCPs) &&
		a.DefaultHarness == b.DefaultHarness &&
		slices.Equal(a.Tags, b.Tags) &&
		a.Shareable == b.Shareable
}

func memoriesEquivalent(a, b models.Memory) bool {
	return a.Slug == b.Slug &&
		a.Title == b.Title &&
		a.Content == b.Content &&
		a.Summary == b.Summary &&
		a.Kind == b.Kind &&
		a.Scope == b.Scope &&
		a.ProjectPath == b.ProjectPath &&
		a.RoleSlug == b.RoleSlug &&
		a.AgentID == b.AgentID &&
		slices.Equal(a.Tags, b.Tags) &&
		maps.Equal(a.Metadata, b.Metadata) &&
		a.Importance == b.Importance &&
		a.Confidence == b.Confidence &&
		a.Shareable == b.Shareable &&
		equalTimePtr(a.ExpiresAt, b.ExpiresAt)
}

func equalTimePtr(a, b *time.Time) bool {
	aEmpty := a == nil || a.IsZero()
	bEmpty := b == nil || b.IsZero()
	if aEmpty && bEmpty {
		return true
	}
	if aEmpty || bEmpty {
		return false
	}
	return a.UTC().Equal(b.UTC())
}

// PullFromSavedPeer looks up a configured peer by ID or Name, pulls its catalogue,
// and updates its last sync timestamp and status in the store.
func PullFromSavedPeer(ctx context.Context, st *store.Store, idOrName string) (models.SyncResult, error) {
	return PullFromSavedPeerWithEmbedder(ctx, st, idOrName, embeddings.NewLocalEmbedder(embeddings.DefaultDimensions))
}

// PullFromSavedPeerWithEmbedder looks up a configured peer by ID or Name, pulls its
// catalogue using emb for local embedding generation, and updates its sync status in st.
func PullFromSavedPeerWithEmbedder(ctx context.Context, st *store.Store, idOrName string, emb embeddings.Embedder) (models.SyncResult, error) {
	if st == nil {
		return models.SyncResult{}, errors.New("store cannot be nil")
	}

	peer, err := st.GetPeer(ctx, idOrName)
	if err != nil {
		return models.SyncResult{}, err
	}

	res, pullErr := PullFromPeerWithEmbedder(ctx, st, peer.URL, peer.APIToken, emb)
	syncedAt := res.SyncedAt
	if syncedAt.IsZero() {
		syncedAt = time.Now().UTC()
	}

	status := "ok"
	if pullErr != nil {
		status = truncateStatus("error: "+pullErr.Error(), 512)
		_ = st.UpdatePeerSyncStatus(ctx, peer.ID, syncedAt, status)
		return res, pullErr
	}
	if len(res.Errors) > 0 {
		status = truncateStatus("partial: "+strings.Join(res.Errors, "; "), 512)
	}

	if updateErr := st.UpdatePeerSyncStatus(ctx, peer.ID, syncedAt, status); updateErr != nil {
		return res, updateErr
	}
	return res, nil
}

// LocalShareURLs builds shareable HTTP base URLs from a server listen address.
// Wildcard hosts ("", "0.0.0.0", "::", "[::]") expand to http://localhost:<port>
// plus active non-loopback IPv4 interface addresses.
func LocalShareURLs(bindAddr string) []string {
	trimmed := strings.TrimSpace(bindAddr)
	if trimmed == "" {
		return nil
	}

	host, port, ok := splitBindHostPort(trimmed)
	if !ok || port == "" {
		return []string{"http://" + trimmed}
	}

	if isWildcardHost(host) {
		urls := []string{fmt.Sprintf("http://localhost:%s", port)}
		seen := map[string]bool{urls[0]: true}

		for _, ip := range activeNonLoopbackIPv4s() {
			u := fmt.Sprintf("http://%s:%s", ip, port)
			if !seen[u] {
				seen[u] = true
				urls = append(urls, u)
			}
		}
		return urls
	}

	cleanHost := strings.Trim(host, "[]")
	return []string{"http://" + net.JoinHostPort(cleanHost, port)}
}

func splitBindHostPort(addr string) (host, port string, ok bool) {
	h, p, err := net.SplitHostPort(addr)
	if err == nil {
		return h, p, true
	}
	if strings.HasPrefix(addr, ":::") {
		return "::", strings.TrimPrefix(addr, ":::"), true
	}
	if isNumericString(addr) {
		return "", addr, true
	}
	return "", "", false
}

func isWildcardHost(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "", "0.0.0.0", "::", "[::]":
		return true
	default:
		return false
	}
}

func isNumericString(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func activeNonLoopbackIPv4s() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	var ips []string
	seen := make(map[string]bool)
	for _, iface := range ifaces {
		if (iface.Flags&net.FlagUp) == 0 || (iface.Flags&net.FlagLoopback) != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil {
				continue
			}
			ip4 := ip.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsUnspecified() || ip4.IsLinkLocalUnicast() || ip4.IsLinkLocalMulticast() {
				continue
			}
			s := ip4.String()
			if !seen[s] {
				seen[s] = true
				ips = append(ips, s)
			}
		}
	}
	sort.Strings(ips)
	return ips
}

func formatSkillRejectReason(report models.ValidationReport) string {
	seen := make(map[string]bool, len(report.Findings))
	rules := make([]string, 0, len(report.Findings))
	for _, f := range report.Findings {
		if f.RuleID != "" && !seen[f.RuleID] {
			seen[f.RuleID] = true
			rules = append(rules, f.RuleID)
		}
	}
	if len(rules) == 0 {
		return report.Summary
	}
	return fmt.Sprintf("%s [rules: %s]", report.Summary, strings.Join(rules, ", "))
}

func truncateStatus(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}
