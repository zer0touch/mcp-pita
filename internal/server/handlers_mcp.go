package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/deps"
	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/store"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

func (s *Server) handleListMCPs(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	q := r.URL.Query()
	filter := models.MCPFilter{
		Query:         q.Get("query"),
		Tag:           q.Get("tag"),
		Transport:     models.TransportType(strings.ToLower(strings.TrimSpace(q.Get("transport")))),
		ValidatedOnly: parseBoolQuery(q.Get("validated")),
		ShareableOnly: parseBoolQuery(q.Get("shareable")),
	}
	mcps, err := s.cfg.Store.ListMCPs(r.Context(), filter)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list mcps: %v", err))
		return
	}
	if mcps == nil {
		mcps = []models.MCPServer{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mcps":  mcps,
		"items": mcps,
	})
}

func (s *Server) handleCreateMCP(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var m models.MCPServer
	if err := decodeJSONBody(w, r, &m); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	normSlug, err := resolveMCPSlugInput(m.Slug, m.Name)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	m.Slug = normSlug
	if strings.TrimSpace(m.Name) == "" {
		m.Name = m.Slug
	}
	m.Transport = models.TransportType(strings.ToLower(strings.TrimSpace(string(m.Transport))))

	validator.ValidateMCP(&m)
	if !m.Validated {
		m.Shareable = false
	}

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForMCP(m))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed mcp: %v", err))
		return
	}
	m.Embedding = vec
	m.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertMCP(r.Context(), &m); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("save mcp: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "mcp_upsert", m.Slug, fmt.Sprintf("transport=%s validated=%t", m.Transport, m.Validated))
	s.cfg.Discovery.BroadcastNow(r.Context())

	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) handleGetMCP(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	m, err := s.cfg.Store.GetMCPBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("mcp server %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get mcp: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleUpdateMCP(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	pathSlug := r.PathValue("slug")
	existing, err := s.cfg.Store.GetMCPBySlug(r.Context(), pathSlug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("mcp server %q not found", pathSlug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get mcp: %v", err))
		return
	}

	var m models.MCPServer
	if err := decodeJSONBody(w, r, &m); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	m.Slug = existing.Slug
	if strings.TrimSpace(m.Name) == "" {
		m.Name = existing.Name
	}
	if strings.TrimSpace(m.Source) == "" {
		m.Source = existing.Source
	}
	m.Transport = models.TransportType(strings.ToLower(strings.TrimSpace(string(m.Transport))))

	validator.ValidateMCP(&m)
	if !m.Validated {
		m.Shareable = false
	}

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForMCP(m))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed mcp: %v", err))
		return
	}
	m.Embedding = vec
	m.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertMCP(r.Context(), &m); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("update mcp: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "mcp_update", m.Slug, fmt.Sprintf("transport=%s validated=%t", m.Transport, m.Validated))
	s.cfg.Discovery.BroadcastNow(r.Context())

	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleDeleteMCP(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	if err := s.cfg.Store.DeleteMCP(r.Context(), slug); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("mcp server %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("delete mcp: %v", err))
		return
	}
	normSlug := models.NormalizeSlug(slug)
	_ = s.cfg.Store.AppendAudit(r.Context(), "mcp_delete", normSlug, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted": true,
		"slug":    normSlug,
	})
}

func (s *Server) handleMCPSnippets(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	m, err := s.cfg.Store.GetMCPBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("mcp server %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get mcp: %v", err))
		return
	}

	type snippetPayload struct {
		Format  string `json:"format"`
		Snippet string `json:"snippet"`
	}
	snippets := make(map[string]snippetPayload)
	for _, id := range s.cfg.Registry.IDs() {
		format, code, renderErr := s.cfg.Registry.RenderMCPConfig(id, *m)
		if renderErr == nil {
			snippets[id] = snippetPayload{Format: format, Snippet: code}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"slug":     m.Slug,
		"snippets": snippets,
	})
}

func (s *Server) handleApplyMCP(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	m, err := s.cfg.Store.GetMCPBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("mcp server %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get mcp: %v", err))
		return
	}

	if !m.Validated {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":      fmt.Sprintf("mcp server %q is not validated and cannot be deployed", m.Slug),
			"slug":       m.Slug,
			"validated":  m.Validated,
			"validation": m.Validation,
		})
		return
	}

	var req applyRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	scope := models.Scope(strings.ToLower(strings.TrimSpace(string(req.Scope))))
	projectDir := s.resolveProjectDir(req.ProjectDir, scope)
	adapters, err := s.cfg.Registry.ResolveTargets(req.effectiveTargets(), scope, projectDir)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	var depInstall *models.DependencyInstallReport
	if req.InstallDeps {
		rep := s.depsRunner().InstallMCP(r.Context(), *m, deps.InstallOptions{DryRun: false})
		depInstall = &rep
		_ = s.cfg.Store.AppendAudit(
			r.Context(),
			"mcp_deps_install",
			m.Slug,
			fmt.Sprintf("all_satisfied=%t results=%d", rep.AllSatisfied, len(rep.Results)),
		)
	}

	instProjectPath := effectiveInstallProjectPath(scope, projectDir)
	itemHash := computeMCPHash(*m)
	results := make([]models.ApplyResult, 0, len(adapters))
	appliedIDs := make([]string, 0, len(adapters))

	for _, adapter := range adapters {
		res, applyErr := s.cfg.Registry.ApplyMCP(adapter.ID(), *m, scope, projectDir)
		if applyErr != nil {
			if res.Action == "" {
				res.Action = "error"
			}
			if res.Error == "" {
				res.Error = applyErr.Error()
			}
		} else if res.Action == "applied" {
			inst := &models.Installation{
				ItemType:      "mcp",
				ItemSlug:      m.Slug,
				HarnessID:     adapter.ID(),
				Scope:         scope,
				ProjectPath:   instProjectPath,
				TargetPath:    res.TargetPath,
				InstalledHash: itemHash,
			}
			if recErr := s.cfg.Store.RecordInstallation(r.Context(), inst); recErr != nil {
				res.Action = "error"
				res.Error = fmt.Sprintf("record installation: %v", recErr)
			} else {
				appliedIDs = append(appliedIDs, adapter.ID())
			}
		}
		results = append(results, res)
	}

	_ = s.cfg.Store.AppendAudit(
		r.Context(),
		"mcp_apply",
		m.Slug,
		fmt.Sprintf("scope=%s targets=%s", scope, strings.Join(appliedIDs, ",")),
	)

	resp := map[string]any{
		"results": results,
	}
	if depInstall != nil {
		resp["dep_install"] = depInstall
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleRemoveMCP(w http.ResponseWriter, r *http.Request) {
	s.executeRemove(w, r, "mcp", r.PathValue("slug"))
}

func resolveMCPSlugInput(slug, name string) (string, error) {
	source := strings.TrimSpace(slug)
	if source == "" {
		source = strings.TrimSpace(name)
	}
	norm := models.NormalizeSlug(source)
	if norm == "" {
		return "", errors.New("mcp slug or name is required")
	}
	return norm, nil
}
