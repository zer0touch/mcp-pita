package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/agentscan"
	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/plugins"
	"github.com/zer0touch/mcp-pita/internal/store"
	"github.com/zer0touch/mcp-pita/internal/terminal"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

func (s *Server) handleScannerAgents(w http.ResponseWriter, r *http.Request) {
	agents := agentscan.DetectAgents()
	if agents == nil {
		agents = []agentscan.DetectedAgent{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"agents":          agents,
		"ghostty_version": terminal.GhosttyVersion(),
	})
}

func (s *Server) handleListRoles(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	q := r.URL.Query()
	filter := models.RoleFilter{
		Query:         q.Get("query"),
		Tag:           q.Get("tag"),
		ShareableOnly: parseBoolQuery(q.Get("shareable")),
	}
	roles, err := s.cfg.Store.ListRoles(r.Context(), filter)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list roles: %v", err))
		return
	}
	if roles == nil {
		roles = []models.Role{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"roles": roles,
		"items": roles,
	})
}

func (s *Server) handleCreateRole(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var role models.Role
	if err := decodeJSONBody(w, r, &role); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	normSlug, err := resolveSlugInput(role.Slug, role.Name, "role")
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	role.Slug = normSlug
	if strings.TrimSpace(role.Name) == "" {
		role.Name = role.Slug
	}

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForRole(role))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed role: %v", err))
		return
	}
	role.Embedding = vec
	role.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertRole(r.Context(), &role); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("save role: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "role_upsert", role.Slug, fmt.Sprintf("harness=%s shareable=%t", role.DefaultHarness, role.Shareable))

	writeJSON(w, http.StatusCreated, role)
}

func (s *Server) handleGetRole(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	role, err := s.cfg.Store.GetRoleBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("role %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get role: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, role)
}

func (s *Server) handleUpdateRole(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	pathSlug := r.PathValue("slug")
	existing, err := s.cfg.Store.GetRoleBySlug(r.Context(), pathSlug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("role %q not found", pathSlug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get role: %v", err))
		return
	}

	var role models.Role
	if err := decodeJSONBody(w, r, &role); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	role.Slug = existing.Slug
	if strings.TrimSpace(role.Name) == "" {
		role.Name = existing.Name
	}
	if strings.TrimSpace(role.Source) == "" {
		role.Source = existing.Source
	}

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForRole(role))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed role: %v", err))
		return
	}
	role.Embedding = vec
	role.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertRole(r.Context(), &role); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("update role: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "role_update", role.Slug, fmt.Sprintf("harness=%s shareable=%t", role.DefaultHarness, role.Shareable))

	writeJSON(w, http.StatusOK, role)
}

func (s *Server) handleDeleteRole(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	if err := s.cfg.Store.DeleteRole(r.Context(), slug); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("role %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("delete role: %v", err))
		return
	}
	normSlug := models.NormalizeSlug(slug)
	_ = s.cfg.Store.AppendAudit(r.Context(), "role_delete", normSlug, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted": true,
		"slug":    normSlug,
	})
}

type memoryInputRequest struct {
	Slug        string            `json:"slug"`
	Title       string            `json:"title"`
	Content     string            `json:"content"`
	Summary     string            `json:"summary"`
	Kind        string            `json:"kind"`
	Scope       string            `json:"scope"`
	ProjectPath string            `json:"project_path"`
	RoleSlug    string            `json:"role_slug"`
	AgentID     string            `json:"agent_id"`
	Tags        []string          `json:"tags"`
	Metadata    map[string]string `json:"metadata"`
	Importance  *float64          `json:"importance"`
	Confidence  *float64          `json:"confidence"`
	Source      string            `json:"source"`
	Shareable   bool              `json:"shareable"`
	ExpiresAt   *time.Time        `json:"expires_at"`
}

func (s *Server) handleListMemories(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	q := r.URL.Query()
	kind := models.MemoryKind(strings.ToLower(strings.TrimSpace(q.Get("kind"))))
	if kind != "" && !isValidMemoryKind(kind) {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("invalid memory kind %q", q.Get("kind")))
		return
	}
	scope := models.MemoryScope(strings.ToLower(strings.TrimSpace(q.Get("scope"))))
	if scope != "" && !isValidMemoryScope(scope) {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("invalid memory scope %q", q.Get("scope")))
		return
	}

	projPath := strings.TrimSpace(q.Get("project_path"))
	if projPath == "" {
		projPath = strings.TrimSpace(q.Get("project"))
	}
	roleSlug := strings.TrimSpace(q.Get("role_slug"))
	if roleSlug == "" {
		roleSlug = strings.TrimSpace(q.Get("role"))
	}

	filter := models.MemoryFilter{
		Query:         q.Get("query"),
		Kind:          kind,
		Scope:         scope,
		ProjectPath:   projPath,
		RoleSlug:      models.NormalizeSlug(roleSlug),
		Tag:           q.Get("tag"),
		ShareableOnly: parseBoolQuery(q.Get("shareable")),
		Limit:         parsePositiveIntQuery(q.Get("limit"), 0),
	}
	memories, err := s.cfg.Store.ListMemories(r.Context(), filter)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list memories: %v", err))
		return
	}
	if memories == nil {
		memories = []models.Memory{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"memories": memories,
		"items":    memories,
	})
}

func (s *Server) handleCreateMemory(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req memoryInputRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	normSlug, err := resolveSlugInput(req.Slug, req.Title, "memory")
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = normSlug
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		writeErrorJSON(w, http.StatusBadRequest, "memory content is required")
		return
	}

	kind := models.MemoryKind(strings.ToLower(strings.TrimSpace(req.Kind)))
	if kind != "" && !isValidMemoryKind(kind) {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("invalid memory kind %q", req.Kind))
		return
	}
	if kind == "" {
		kind = models.MemoryContext
	}

	scope := models.MemoryScope(strings.ToLower(strings.TrimSpace(req.Scope)))
	if scope != "" && !isValidMemoryScope(scope) {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("invalid memory scope %q", req.Scope))
		return
	}

	importance := 0.5
	if req.Importance != nil {
		importance = clampUnit(*req.Importance)
	}
	confidence := 1.0
	if req.Confidence != nil {
		confidence = clampUnit(*req.Confidence)
	}

	mem := models.Memory{
		Slug:        normSlug,
		Title:       title,
		Content:     content,
		Summary:     strings.TrimSpace(req.Summary),
		Kind:        kind,
		Scope:       scope,
		ProjectPath: strings.TrimSpace(req.ProjectPath),
		RoleSlug:    models.NormalizeSlug(req.RoleSlug),
		AgentID:     strings.TrimSpace(req.AgentID),
		Tags:        req.Tags,
		Metadata:    req.Metadata,
		Importance:  importance,
		Confidence:  confidence,
		Source:      strings.TrimSpace(req.Source),
		Shareable:   req.Shareable,
		ExpiresAt:   req.ExpiresAt,
	}

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForMemory(mem))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed memory: %v", err))
		return
	}
	mem.Embedding = vec
	mem.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertMemory(r.Context(), &mem); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("save memory: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "memory_upsert", mem.Slug, fmt.Sprintf("kind=%s scope=%s", mem.Kind, mem.Scope))

	writeJSON(w, http.StatusCreated, mem)
}

func (s *Server) handleGetMemory(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	mem, err := s.cfg.Store.GetMemoryBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("memory %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get memory: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, mem)
}

func (s *Server) handleUpdateMemory(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	pathSlug := r.PathValue("slug")
	existing, err := s.cfg.Store.GetMemoryBySlug(r.Context(), pathSlug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("memory %q not found", pathSlug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get memory: %v", err))
		return
	}

	var req memoryInputRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = existing.Title
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		content = existing.Content
	}
	kind := models.MemoryKind(strings.ToLower(strings.TrimSpace(req.Kind)))
	if kind != "" && !isValidMemoryKind(kind) {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("invalid memory kind %q", req.Kind))
		return
	}
	if kind == "" {
		kind = existing.Kind
	}
	scope := models.MemoryScope(strings.ToLower(strings.TrimSpace(req.Scope)))
	if scope != "" && !isValidMemoryScope(scope) {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("invalid memory scope %q", req.Scope))
		return
	}
	if scope == "" {
		scope = existing.Scope
	}

	importance := existing.Importance
	if req.Importance != nil {
		importance = clampUnit(*req.Importance)
	}
	confidence := existing.Confidence
	if req.Confidence != nil {
		confidence = clampUnit(*req.Confidence)
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = existing.Source
	}

	mem := models.Memory{
		Slug:        existing.Slug,
		Title:       title,
		Content:     content,
		Summary:     strings.TrimSpace(req.Summary),
		Kind:        kind,
		Scope:       scope,
		ProjectPath: strings.TrimSpace(req.ProjectPath),
		RoleSlug:    models.NormalizeSlug(req.RoleSlug),
		AgentID:     strings.TrimSpace(req.AgentID),
		Tags:        req.Tags,
		Metadata:    req.Metadata,
		Importance:  importance,
		Confidence:  confidence,
		Source:      source,
		Shareable:   req.Shareable,
		AccessCount: existing.AccessCount,
		ExpiresAt:   req.ExpiresAt,
	}

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForMemory(mem))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed memory: %v", err))
		return
	}
	mem.Embedding = vec
	mem.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertMemory(r.Context(), &mem); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("update memory: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "memory_update", mem.Slug, fmt.Sprintf("kind=%s scope=%s", mem.Kind, mem.Scope))

	writeJSON(w, http.StatusOK, mem)
}

func (s *Server) handleDeleteMemory(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	if err := s.cfg.Store.DeleteMemory(r.Context(), slug); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("memory %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("delete memory: %v", err))
		return
	}
	normSlug := models.NormalizeSlug(slug)
	_ = s.cfg.Store.AppendAudit(r.Context(), "memory_delete", normSlug, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted": true,
		"slug":    normSlug,
	})
}

type memorySearchRequest struct {
	Query       string `json:"query"`
	Kind        string `json:"kind"`
	Scope       string `json:"scope"`
	ProjectPath string `json:"project_path"`
	RoleSlug    string `json:"role_slug"`
	Tag         string `json:"tag"`
	Limit       int    `json:"limit"`
}

func (s *Server) handleSearchMemories(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req memorySearchRequest
	if err := decodeOptionalJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	kind := models.MemoryKind(strings.ToLower(strings.TrimSpace(req.Kind)))
	if kind != "" && !isValidMemoryKind(kind) {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("invalid memory kind %q", req.Kind))
		return
	}
	scope := models.MemoryScope(strings.ToLower(strings.TrimSpace(req.Scope)))
	if scope != "" && !isValidMemoryScope(scope) {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("invalid memory scope %q", req.Scope))
		return
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}

	filter := models.MemoryFilter{
		Kind:        kind,
		Scope:       scope,
		ProjectPath: strings.TrimSpace(req.ProjectPath),
		RoleSlug:    models.NormalizeSlug(req.RoleSlug),
		Tag:         strings.TrimSpace(req.Tag),
	}

	query := strings.TrimSpace(req.Query)
	var matched []models.Memory
	var hits []models.SemanticHit

	if query == "" {
		filter.Limit = limit
		var err error
		matched, err = s.cfg.Store.ListMemories(r.Context(), filter)
		if err != nil {
			writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("search memories: %v", err))
			return
		}
		hits = make([]models.SemanticHit, 0, len(matched))
		for _, mem := range matched {
			hits = append(hits, memoryToSemanticHit(mem, 1.0))
		}
	} else {
		filtered, err := s.cfg.Store.ListMemories(r.Context(), filter)
		if err != nil {
			writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list memories for search: %v", err))
			return
		}
		if len(filtered) > 0 {
			bySlug := make(map[string]models.Memory, len(filtered))
			for _, mem := range filtered {
				bySlug[mem.Slug] = mem
			}

			searchLimit := limit
			if filter.Kind != "" || filter.Scope != "" || filter.ProjectPath != "" || filter.RoleSlug != "" || filter.Tag != "" {
				searchLimit = limit * 10
				if searchLimit < 200 {
					searchLimit = 200
				}
				if len(filtered)*4 > searchLimit {
					searchLimit = len(filtered) * 4
				}
			}

			vec, embErr := s.embedder().Embed(r.Context(), query)
			if embErr != nil {
				writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed memory search query: %v", embErr))
				return
			}
			disc, searchErr := s.cfg.Store.SemanticSearch(r.Context(), vec, query, []string{"memory"}, searchLimit)
			if searchErr != nil {
				writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("semantic memory search: %v", searchErr))
				return
			}

			matched = make([]models.Memory, 0, minInt(limit, len(filtered)))
			hits = make([]models.SemanticHit, 0, minInt(limit, len(filtered)))
			for _, hit := range disc.Memories {
				mem, ok := bySlug[hit.Slug]
				if !ok {
					continue
				}
				matched = append(matched, mem)
				hits = append(hits, hit)
				if len(matched) >= limit {
					break
				}
			}
		}
	}

	for i := range matched {
		if err := s.cfg.Store.TouchMemoryAccess(r.Context(), matched[i].Slug); err != nil {
			writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("touch memory access %q: %v", matched[i].Slug, err))
			return
		}
		matched[i].AccessCount++
		if i < len(hits) && hits[i].Metadata != nil {
			hits[i].Metadata["access_count"] = matched[i].AccessCount
		}
	}

	if matched == nil {
		matched = []models.Memory{}
	}
	if hits == nil {
		hits = []models.SemanticHit{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"memories": matched,
		"hits":     hits,
	})
}

func (s *Server) handleListRelations(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	q := r.URL.Query()
	fromType := strings.TrimSpace(q.Get("from_type"))
	if fromType == "" {
		fromType = strings.TrimSpace(q.Get("type"))
	}
	fromSlug := strings.TrimSpace(q.Get("from_slug"))
	if fromSlug == "" {
		fromSlug = strings.TrimSpace(q.Get("slug"))
	}

	rels, err := s.cfg.Store.ListRelations(r.Context(), fromType, fromSlug)
	if err != nil {
		if strings.Contains(err.Error(), "invalid relation entity type") {
			writeErrorJSON(w, http.StatusBadRequest, err.Error())
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list relations: %v", err))
		return
	}
	if rels == nil {
		rels = []models.MemoryRelation{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"relations": rels,
		"items":     rels,
	})
}

type relationInputRequest struct {
	FromType string   `json:"from_type"`
	FromSlug string   `json:"from_slug"`
	Relation string   `json:"relation"`
	ToType   string   `json:"to_type"`
	ToSlug   string   `json:"to_slug"`
	Weight   *float64 `json:"weight"`
	Note     string   `json:"note"`
}

func (s *Server) handleCreateRelation(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req relationInputRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	weight := 1.0
	if req.Weight != nil {
		weight = *req.Weight
	}
	rel := models.MemoryRelation{
		FromType: req.FromType,
		FromSlug: req.FromSlug,
		Relation: req.Relation,
		ToType:   req.ToType,
		ToSlug:   req.ToSlug,
		Weight:   weight,
		Note:     strings.TrimSpace(req.Note),
	}
	if err := s.cfg.Store.AddRelation(r.Context(), &rel); err != nil {
		if strings.Contains(err.Error(), "invalid relation") || strings.Contains(err.Error(), "cannot be empty") {
			writeErrorJSON(w, http.StatusBadRequest, err.Error())
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("create relation: %v", err))
		return
	}

	target := fmt.Sprintf("%s:%s->%s:%s", rel.FromType, rel.FromSlug, rel.ToType, rel.ToSlug)
	_ = s.cfg.Store.AppendAudit(r.Context(), "memory_link", target, fmt.Sprintf("relation=%s weight=%.2f", rel.Relation, rel.Weight))

	writeJSON(w, http.StatusCreated, rel)
}

func (s *Server) handleDeleteRelation(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	id := r.PathValue("id")
	if err := s.cfg.Store.DeleteRelation(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("relation %q not found", id))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("delete relation: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "memory_unlink", id, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted": true,
		"id":      id,
	})
}

type discoverRequest struct {
	Query string   `json:"query"`
	Types []string `json:"types"`
	Limit int      `json:"limit"`
}

func (s *Server) handleDiscover(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req discoverRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	query := strings.TrimSpace(req.Query)
	if query == "" {
		writeErrorJSON(w, http.StatusBadRequest, "query is required")
		return
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 8
	}

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), query)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed discover query: %v", err))
		return
	}

	res, err := s.cfg.Store.SemanticSearch(r.Context(), vec, query, req.Types, limit)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("semantic search: %v", err))
		return
	}
	res.Provider = emb.Provider()
	res.Model = emb.Model()

	// Defense in depth: never return fail or pending skills.
	if len(res.Skills) > 0 {
		safeSkills := make([]models.SemanticHit, 0, len(res.Skills))
		for _, hit := range res.Skills {
			if status, ok := hit.Metadata["validation_status"].(string); ok {
				if !isAllowedSkillStatus(models.ValidationStatus(status)) {
					continue
				}
			}
			safeSkills = append(safeSkills, hit)
		}
		res.Skills = safeSkills
	}
	if len(res.Plugins) > 0 {
		safePlugins := make([]models.SemanticHit, 0, len(res.Plugins))
		for _, hit := range res.Plugins {
			if status, ok := hit.Metadata["validation_status"].(string); ok {
				if !isAllowedSkillStatus(models.ValidationStatus(status)) {
					continue
				}
			}
			safePlugins = append(safePlugins, hit)
		}
		res.Plugins = safePlugins
	}

	writeJSON(w, http.StatusOK, res)
}

type bootstrapRequest struct {
	ProjectPath string `json:"project_path"`
	Task        string `json:"task"`
	RoleSlug    string `json:"role_slug"`
	Limit       int    `json:"limit"`
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req bootstrapRequest
	if err := decodeOptionalJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	projectPath := strings.TrimSpace(req.ProjectPath)
	if projectPath == "" {
		projectPath = strings.TrimSpace(s.cfg.ProjectDir)
	}
	if projectPath == "" {
		projectPath = "."
	}
	task := strings.TrimSpace(req.Task)
	roleSlug := strings.TrimSpace(req.RoleSlug)
	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}

	detectedHarnesses := s.cfg.Registry.DetectProject(projectPath)
	embedText := task
	if embedText == "" {
		embedText = strings.TrimSpace(projectPath + " " + roleSlug)
	}

	var queryVec []float32
	if embedText != "" {
		var err error
		queryVec, err = s.embedder().Embed(r.Context(), embedText)
		if err != nil {
			writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed bootstrap context: %v", err))
			return
		}
	}

	boot, err := s.cfg.Store.BootstrapContext(r.Context(), projectPath, task, queryVec, roleSlug, detectedHarnesses, limit)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("bootstrap context: %v", err))
		return
	}
	for i := range boot.ValidatedMCPs {
		boot.ValidatedMCPs[i] = validator.RedactMCPForSharing(boot.ValidatedMCPs[i])
	}
	for i := range boot.ValidatedPlugins {
		boot.ValidatedPlugins[i] = plugins.RedactPluginForSharing(boot.ValidatedPlugins[i])
	}

	writeJSON(w, http.StatusOK, boot)
}

func resolveSlugInput(slug, fallbackName, itemType string) (string, error) {
	source := strings.TrimSpace(slug)
	if source == "" {
		source = strings.TrimSpace(fallbackName)
	}
	norm := models.NormalizeSlug(source)
	if norm == "" {
		return "", fmt.Errorf("%s slug or name is required", itemType)
	}
	return norm, nil
}

func isValidMemoryKind(kind models.MemoryKind) bool {
	switch kind {
	case models.MemoryFact,
		models.MemoryDecision,
		models.MemoryPreference,
		models.MemoryArchitecture,
		models.MemoryConvention,
		models.MemoryGotcha,
		models.MemoryContext,
		models.MemorySession:
		return true
	default:
		return false
	}
}

func isValidMemoryScope(scope models.MemoryScope) bool {
	switch scope {
	case models.MemoryScopeGlobal,
		models.MemoryScopeProject,
		models.MemoryScopeRole,
		models.MemoryScopeSession:
		return true
	default:
		return false
	}
}

func clampUnit(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func memoryToSemanticHit(m models.Memory, score float64) models.SemanticHit {
	desc := strings.TrimSpace(m.Summary)
	if desc == "" {
		desc = strings.TrimSpace(m.Content)
		if len(desc) > 200 {
			desc = strings.TrimSpace(desc[:200]) + "..."
		}
	}
	return models.SemanticHit{
		ItemType:    "memory",
		Slug:        m.Slug,
		Name:        m.Title,
		Description: desc,
		Score:       score,
		Tags:        m.Tags,
		Scope:       string(m.Scope),
		Kind:        string(m.Kind),
		Metadata: map[string]any{
			"project_path": m.ProjectPath,
			"role_slug":    m.RoleSlug,
			"importance":   m.Importance,
			"confidence":   m.Confidence,
			"access_count": m.AccessCount,
		},
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
