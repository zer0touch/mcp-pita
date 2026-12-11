package server

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/network"
	"github.com/zer0touch/mcp-pita/internal/store"
)

func (s *Server) handleListPeers(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	peers, err := s.cfg.Store.ListPeers(r.Context())
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list peers: %v", err))
		return
	}
	if peers == nil {
		peers = []models.SyncPeer{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"peers": peers,
		"items": peers,
	})
}

type createPeerRequest struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	APIToken string `json:"api_token"`
	AutoSync bool   `json:"auto_sync"`
}

func (s *Server) handleAddPeer(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req createPeerRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeErrorJSON(w, http.StatusBadRequest, "peer name is required")
		return
	}
	cleanURL, err := validateHTTPURL(req.URL)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	peer := models.SyncPeer{
		Name:     name,
		URL:      cleanURL,
		APIToken: strings.TrimSpace(req.APIToken),
		AutoSync: req.AutoSync,
	}
	if err := s.cfg.Store.AddPeer(r.Context(), &peer); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			writeErrorJSON(w, http.StatusConflict, fmt.Sprintf("peer with name %q or url %q already exists", name, cleanURL))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("add peer: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "peer_add", peer.Name, peer.URL)

	writeJSON(w, http.StatusCreated, peer)
}

func (s *Server) handleDeletePeer(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	id := r.PathValue("id")
	if err := s.cfg.Store.DeletePeer(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("peer %q not found", id))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("delete peer: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "peer_delete", id, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted": true,
		"id":      id,
	})
}

func (s *Server) handleSyncPeer(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	id := r.PathValue("id")
	res, err := network.PullFromSavedPeerWithEmbedder(r.Context(), s.cfg.Store, id, s.embedder())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("peer %q not found", id))
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error":  err.Error(),
			"result": res,
		})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type networkPullRequest struct {
	URL      string `json:"url"`
	APIToken string `json:"api_token"`
}

func (s *Server) handleNetworkPull(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req networkPullRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	cleanURL, err := validateHTTPURL(req.URL)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	res, err := network.PullFromPeerWithEmbedder(r.Context(), s.cfg.Store, cleanURL, strings.TrimSpace(req.APIToken), s.embedder())
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error":  err.Error(),
			"result": res,
		})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleNetworkInfo(w http.ResponseWriter, r *http.Request) {
	shareURLs := network.LocalShareURLs(s.cfg.BindAddr)
	if shareURLs == nil {
		shareURLs = []string{}
	}
	var meshSt models.MeshStatus
	if s.cfg.AutoSync != nil {
		meshSt = s.cfg.AutoSync.Status(r.Context())
	} else if s.cfg.Discovery != nil {
		meshSt = s.cfg.Discovery.Status()
		network.AnnotateSavedPeers(r.Context(), s.cfg.Store, &meshSt)
	}
	resp := map[string]any{
		"node_name":             s.cfg.NodeName,
		"node_id":               meshSt.NodeID,
		"bind_addr":             s.cfg.BindAddr,
		"share_urls":            shareURLs,
		"token_required":        s.cfg.ShareToken != "",
		"discovery_enabled":     meshSt.Enabled,
		"discovery_port":        meshSt.DiscoveryPort,
		"mdns_enabled":          meshSt.MDNSEnabled,
		"auto_sync":             meshSt.AutoSync,
		"sync_interval_sec":     meshSt.SyncIntervalSec,
		"discovered_peer_count": len(meshSt.DiscoveredPeers),
	}
	if s.cfg.LANReachability != nil {
		if checked, ok, warn := s.cfg.LANReachability(); checked {
			resp["lan_reachable"] = ok
			if warn != "" {
				resp["lan_warning"] = warn
			}
		}
	}
	if len(shareURLs) > 0 {
		resp["cli_command"] = "mcp-pita sync pull " + shareURLs[0]
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleNetworkDiscover(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Discovery != nil && parseBoolQuery(r.URL.Query().Get("probe")) {
		timeoutMs := parsePositiveIntQuery(r.URL.Query().Get("timeout_ms"), 1500)
		if timeoutMs < 100 {
			timeoutMs = 100
		}
		if timeoutMs > 5000 {
			timeoutMs = 5000
		}
		_, _ = s.cfg.Discovery.Scan(r.Context(), time.Duration(timeoutMs)*time.Millisecond)
	}

	var status models.MeshStatus
	if s.cfg.AutoSync != nil {
		status = s.cfg.AutoSync.Status(r.Context())
	} else if s.cfg.Discovery != nil {
		status = s.cfg.Discovery.Status()
		network.AnnotateSavedPeers(r.Context(), s.cfg.Store, &status)
	} else {
		status = models.MeshStatus{
			Enabled:         false,
			NodeName:        s.cfg.NodeName,
			DiscoveredPeers: []models.DiscoveredPeer{},
		}
	}
	writeJSON(w, http.StatusOK, status)
}

type meshSyncRequest struct {
	APIToken string `json:"api_token"`
}

func (s *Server) handleNetworkMeshSync(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req meshSyncRequest
	if err := decodeOptionalJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	var res models.MeshSyncResult
	if s.cfg.AutoSync != nil && strings.TrimSpace(req.APIToken) == "" {
		res = s.cfg.AutoSync.SyncNow(r.Context())
	} else {
		mgr := network.NewAutoSyncManager(network.AutoSyncConfig{
			Store:          s.cfg.Store,
			Embedder:       s.embedder(),
			Discovery:      s.cfg.Discovery,
			MeshToken:      strings.TrimSpace(req.APIToken),
			SyncDiscovered: s.cfg.Discovery != nil,
			SyncSavedAuto:  true,
			SelfURLs:       network.LocalShareURLs(s.cfg.BindAddr),
		})
		res = mgr.SyncNow(r.Context())
	}
	writeJSON(w, http.StatusOK, res)
}

type networkShareAllRequest struct {
	MCPs     *bool `json:"mcps,omitempty"`
	Skills   *bool `json:"skills,omitempty"`
	Plugins  *bool `json:"plugins,omitempty"`
	Roles    *bool `json:"roles,omitempty"`
	Memories *bool `json:"memories,omitempty"`
}

func (s *Server) handleNetworkShareAll(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req networkShareAllRequest
	if err := decodeOptionalJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	includeMCPs := req.MCPs == nil || *req.MCPs
	includeSkills := req.Skills == nil || *req.Skills
	includePlugins := req.Plugins == nil || *req.Plugins
	includeRoles := req.Roles == nil || *req.Roles
	includeMemories := req.Memories != nil && *req.Memories // default false to avoid unexpectedly sharing local memories

	ctx := r.Context()
	var (
		mcpsUpdated, skillsUpdated, pluginsUpdated, rolesUpdated, memoriesUpdated int
		mcpsSkipped, skillsSkipped, pluginsSkipped, memoriesSkipped               int
		shareableMCPs, shareableSkills, shareablePlugins                          int
		shareableRoles, shareableMemories                                         int
	)

	allMCPs, err := s.cfg.Store.ListMCPs(ctx, models.MCPFilter{})
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list mcps: %v", err))
		return
	}
	for _, m := range allMCPs {
		if !m.Validated {
			mcpsSkipped++
			continue
		}
		if includeMCPs && !m.Shareable {
			m.Shareable = true
			if err := s.cfg.Store.UpsertMCP(ctx, &m); err != nil {
				writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("share mcp %q: %v", m.Slug, err))
				return
			}
			mcpsUpdated++
		}
		if m.Shareable {
			shareableMCPs++
		}
	}

	allSkills, err := s.cfg.Store.ListSkills(ctx, models.SkillFilter{})
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list skills: %v", err))
		return
	}
	for _, sk := range allSkills {
		safe := sk.ValidationStatus == models.StatusPass || sk.ValidationStatus == models.StatusWarn
		if !safe {
			skillsSkipped++
			continue
		}
		if includeSkills && !sk.Shareable {
			sk.Shareable = true
			if err := s.cfg.Store.UpsertSkill(ctx, &sk); err != nil {
				writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("share skill %q: %v", sk.Slug, err))
				return
			}
			skillsUpdated++
		}
		if sk.Shareable {
			shareableSkills++
		}
	}

	allPlugins, err := s.cfg.Store.ListPlugins(ctx, models.PluginFilter{})
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list plugins: %v", err))
		return
	}
	for _, plug := range allPlugins {
		safe := plug.ValidationStatus == models.StatusPass || plug.ValidationStatus == models.StatusWarn
		if !safe {
			pluginsSkipped++
			continue
		}
		if includePlugins && !plug.Shareable {
			plug.Shareable = true
			if err := s.cfg.Store.UpsertPlugin(ctx, &plug); err != nil {
				writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("share plugin %q: %v", plug.Slug, err))
				return
			}
			pluginsUpdated++
		}
		if plug.Shareable {
			shareablePlugins++
		}
	}

	allRoles, err := s.cfg.Store.ListRoles(ctx, models.RoleFilter{})
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list roles: %v", err))
		return
	}
	for _, rl := range allRoles {
		if includeRoles && !rl.Shareable {
			rl.Shareable = true
			if err := s.cfg.Store.UpsertRole(ctx, &rl); err != nil {
				writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("share role %q: %v", rl.Slug, err))
				return
			}
			rolesUpdated++
		}
		if rl.Shareable {
			shareableRoles++
		}
	}

	allMemories, err := s.cfg.Store.ListMemories(ctx, models.MemoryFilter{})
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list memories: %v", err))
		return
	}
	now := time.Now().UTC()
	for _, mem := range allMemories {
		expired := mem.ExpiresAt != nil && !mem.ExpiresAt.IsZero() && mem.ExpiresAt.Before(now)
		if expired {
			memoriesSkipped++
			continue
		}
		if includeMemories && !mem.Shareable {
			mem.Shareable = true
			if err := s.cfg.Store.UpsertMemory(ctx, &mem); err != nil {
				writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("share memory %q: %v", mem.Slug, err))
				return
			}
			memoriesUpdated++
		}
		if mem.Shareable {
			shareableMemories++
		}
	}

	totalUpdated := mcpsUpdated + skillsUpdated + pluginsUpdated + rolesUpdated + memoriesUpdated
	if totalUpdated > 0 {
		_ = s.cfg.Store.AppendAudit(
			ctx,
			"network_share_all",
			"catalogue",
			fmt.Sprintf("mcps=%d skills=%d plugins=%d roles=%d memories=%d", mcpsUpdated, skillsUpdated, pluginsUpdated, rolesUpdated, memoriesUpdated),
		)
		s.cfg.Discovery.BroadcastNow(ctx)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"mcps_updated":       mcpsUpdated,
		"skills_updated":     skillsUpdated,
		"plugins_updated":    pluginsUpdated,
		"roles_updated":      rolesUpdated,
		"memories_updated":   memoriesUpdated,
		"total_updated":      totalUpdated,
		"mcps_skipped":       mcpsSkipped,
		"skills_skipped":     skillsSkipped,
		"plugins_skipped":    pluginsSkipped,
		"memories_skipped":   memoriesSkipped,
		"shareable_mcps":     shareableMCPs,
		"shareable_skills":   shareableSkills,
		"shareable_plugins":  shareablePlugins,
		"shareable_roles":    shareableRoles,
		"shareable_memories": shareableMemories,
	})
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	limit := parsePositiveIntQuery(r.URL.Query().Get("limit"), 100)
	entries, err := s.cfg.Store.ListAudit(r.Context(), limit)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list audit: %v", err))
		return
	}
	if entries == nil {
		entries = []models.AuditEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"entries": entries,
		"items":   entries,
	})
}

func (s *Server) shareAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expected := s.cfg.ShareToken
		if expected != "" {
			token, ok := extractBearerToken(r.Header.Get("Authorization"))
			if !ok || subtle.ConstantTimeCompare([]byte(token), []byte(expected)) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				writeErrorJSON(w, http.StatusUnauthorized, "unauthorized: valid bearer token required")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func extractBearerToken(header string) (string, bool) {
	fields := strings.Fields(header)
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return "", false
	}
	if fields[1] == "" {
		return "", false
	}
	return fields[1], true
}

func (s *Server) handleShareManifest(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	bundle, err := network.BuildShareBundle(r.Context(), s.cfg.Store, s.cfg.NodeName, s.cfg.Version)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("build share manifest: %v", err))
		return
	}
	manifest := map[string]any{
		"version":        bundle.Version,
		"node_name":      bundle.NodeName,
		"generated_at":   bundle.GeneratedAt,
		"mcp_count":      len(bundle.MCPServers),
		"skill_count":    len(bundle.Skills),
		"plugin_count":   len(bundle.Plugins),
		"role_count":     len(bundle.Roles),
		"memory_count":   len(bundle.Memories),
		"token_required": s.cfg.ShareToken != "",
	}
	if s.cfg.Discovery != nil {
		manifest["node_id"] = s.cfg.Discovery.NodeID()
	}
	writeJSON(w, http.StatusOK, manifest)
}

func (s *Server) handleShareCatalogue(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	bundle, err := network.BuildShareBundle(r.Context(), s.cfg.Store, s.cfg.NodeName, s.cfg.Version)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("build share catalogue: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, bundle)
}

func (s *Server) handleShareMCPs(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	bundle, err := network.BuildShareBundle(r.Context(), s.cfg.Store, s.cfg.NodeName, s.cfg.Version)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("build share mcps: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mcps": bundle.MCPServers,
	})
}

func (s *Server) handleShareSkills(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	bundle, err := network.BuildShareBundle(r.Context(), s.cfg.Store, s.cfg.NodeName, s.cfg.Version)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("build share skills: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"skills": bundle.Skills,
	})
}

func (s *Server) handleSharePlugins(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	bundle, err := network.BuildShareBundle(r.Context(), s.cfg.Store, s.cfg.NodeName, s.cfg.Version)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("build share plugins: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"plugins": bundle.Plugins,
	})
}

func validateHTTPURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", errors.New("url is required")
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("invalid url %q (must be http:// or https://)", raw)
	}
	return trimmed, nil
}
