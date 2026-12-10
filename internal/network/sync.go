// Package network implements peer-to-peer catalogue bundle construction,
// zero-trust peer synchronization, and local share URL discovery.
package network

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/models"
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

	return models.CatalogueBundle{
		Version:     version,
		NodeName:    nodeName,
		GeneratedAt: now,
		MCPServers:  mcps,
		Skills:      skills,
		Roles:       roles,
		Memories:    memories,
	}, nil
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
	if st == nil {
		return models.SyncResult{}, errors.New("store cannot be nil")
	}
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

	client := &http.Client{Timeout: peerHTTPTimeout}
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

		_, getErr := st.GetSkillBySlug(ctx, sk.Slug)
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

		_, getErr := st.GetMCPBySlug(ctx, m.Slug)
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

		_, getErr := st.GetRoleBySlug(ctx, r.Slug)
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

		_, getErr := st.GetMemoryBySlug(ctx, mem.Slug)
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

	auditDetails := fmt.Sprintf("mcps_added=%d mcps_updated=%d skills_added=%d skills_updated=%d roles_added=%d roles_updated=%d memories_added=%d memories_updated=%d skills_rejected=%d errors=%d",
		result.MCPsAdded, result.MCPsUpdated, result.SkillsAdded, result.SkillsUpdated,
		result.RolesAdded, result.RolesUpdated, result.MemoriesAdded, result.MemoriesUpdated,
		len(result.SkillsRejected), len(result.Errors))
	if err := st.AppendAudit(ctx, "sync_pull", trimmedURL, auditDetails); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("append audit: %v", err))
	}

	return result, nil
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
