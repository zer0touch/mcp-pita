package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/plugins"
	"github.com/zer0touch/mcp-pita/internal/store"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

func (s *Server) handleListPlugins(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	q := r.URL.Query()
	filter := models.PluginFilter{
		Query:         q.Get("query"),
		Tag:           q.Get("tag"),
		Status:        models.ValidationStatus(strings.ToLower(strings.TrimSpace(q.Get("status")))),
		ShareableOnly: parseBoolQuery(q.Get("shareable")),
		ValidatedOnly: parseBoolQuery(q.Get("validated")),
	}
	items, err := s.cfg.Store.ListPlugins(r.Context(), filter)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list plugins: %v", err))
		return
	}
	if items == nil {
		items = []models.AntigravityPlugin{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"plugins": items,
		"items":   items,
	})
}

func (s *Server) handleCreatePlugin(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var p models.AntigravityPlugin
	if err := decodeJSONBody(w, r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	normSlug, err := resolveSlugInput(p.Slug, p.Name, "plugin")
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	p.Slug = normSlug
	if strings.TrimSpace(p.Name) == "" {
		p.Name = p.Slug
	}

	plugins.ValidatePlugin(&p)

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForPlugin(p))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed plugin: %v", err))
		return
	}
	p.Embedding = vec
	p.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertPlugin(r.Context(), &p); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("save plugin: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "plugin_upsert", p.Slug, fmt.Sprintf("status=%s risk=%d shareable=%t", p.ValidationStatus, p.RiskScore, p.Shareable))
	s.cfg.Discovery.BroadcastNow(r.Context())

	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleGetPlugin(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	p, err := s.cfg.Store.GetPluginBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("plugin %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get plugin: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleUpdatePlugin(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	pathSlug := r.PathValue("slug")
	existing, err := s.cfg.Store.GetPluginBySlug(r.Context(), pathSlug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("plugin %q not found", pathSlug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get plugin: %v", err))
		return
	}

	var p models.AntigravityPlugin
	if err := decodeJSONBody(w, r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	p.Slug = existing.Slug
	if strings.TrimSpace(p.Name) == "" {
		p.Name = existing.Name
	}
	if strings.TrimSpace(p.Source) == "" {
		p.Source = existing.Source
	}

	plugins.ValidatePlugin(&p)

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForPlugin(p))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed plugin: %v", err))
		return
	}
	p.Embedding = vec
	p.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertPlugin(r.Context(), &p); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("update plugin: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "plugin_update", p.Slug, fmt.Sprintf("status=%s risk=%d shareable=%t", p.ValidationStatus, p.RiskScore, p.Shareable))
	s.cfg.Discovery.BroadcastNow(r.Context())

	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeletePlugin(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	if err := s.cfg.Store.DeletePlugin(r.Context(), slug); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("plugin %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("delete plugin: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "plugin_delete", models.NormalizeSlug(slug), "")
	s.cfg.Discovery.BroadcastNow(r.Context())

	writeJSON(w, http.StatusOK, map[string]any{
		"deleted": true,
		"slug":    models.NormalizeSlug(slug),
	})
}

func (s *Server) handleBuildPlugin(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req models.PluginBuildRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	plug, err := plugins.BuildFromCatalogue(r.Context(), s.cfg.Store, req)
	if err != nil {
		status := http.StatusBadRequest
		msg := err.Error()
		switch {
		case errors.Is(err, store.ErrNotFound):
			status = http.StatusNotFound
		case strings.Contains(msg, "not validated") || strings.Contains(msg, "blocked"):
			status = http.StatusUnprocessableEntity
		}
		writeErrorJSON(w, status, msg)
		return
	}

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForPlugin(*plug))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed built plugin: %v", err))
		return
	}
	plug.Embedding = vec
	plug.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertPlugin(r.Context(), plug); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("save built plugin: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(
		r.Context(),
		"plugin_build",
		plug.Slug,
		fmt.Sprintf("mcps=%d skills=%d agents=%d status=%s", len(plug.MCPServers), len(plug.Skills), len(plug.Agents), plug.ValidationStatus),
	)
	s.cfg.Discovery.BroadcastNow(r.Context())

	writeJSON(w, http.StatusCreated, plug)
}

type importPluginRequest struct {
	Source      string   `json:"source"`
	Save        *bool    `json:"save,omitempty"`
	Shareable   *bool    `json:"shareable,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	AgyValidate bool     `json:"agy_validate,omitempty"`
}

func (s *Server) handleImportPlugin(w http.ResponseWriter, r *http.Request) {
	var req importPluginRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		writeErrorJSON(w, http.StatusBadRequest, "source is required")
		return
	}
	saveEnabled := req.Save == nil || *req.Save
	if saveEnabled && !s.requireStore(w) {
		return
	}

	imported, sourceKind, err := plugins.ImportFromSource(r.Context(), source)
	if err != nil {
		status := http.StatusUnprocessableEntity
		if isUpstreamPluginImportError(err) {
			status = http.StatusBadGateway
		} else if strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "unsupported") || strings.Contains(err.Error(), "required") {
			status = http.StatusBadRequest
		}
		writeErrorJSON(w, status, err.Error())
		return
	}

	wantShareable := req.Shareable == nil || *req.Shareable
	emb := s.embedder()
	out := make([]models.AntigravityPlugin, 0, len(imported))
	blocked := make([]string, 0)
	errs := make([]string, 0)
	saved := 0

	for _, p := range imported {
		p.Tags = mergeUniqueStrings(p.Tags, req.Tags)
		p.Shareable = wantShareable
		rep := plugins.ValidatePlugin(&p)
		if req.AgyValidate && sourceKind == "local_dir" {
			if extra, ok := plugins.ValidateWithAgyCLI(r.Context(), source); ok && len(extra) > 0 {
				combined := append([]models.ValidationFinding{}, rep.Findings...)
				combined = append(combined, extra...)
				merged := validator.FinalizeReport(combined, rep.CheckedRules)
				p.ValidationStatus = merged.Status
				p.RiskScore = merged.RiskScore
				p.Validation = &merged
				if merged.Status == models.StatusFail {
					p.Shareable = false
				}
				rep = merged
			}
		}

		if rep.Status == models.StatusFail {
			blocked = append(blocked, p.Slug)
			out = append(out, p)
			continue
		}

		if saveEnabled {
			vec, embErr := emb.Embed(r.Context(), embeddings.TextForPlugin(p))
			if embErr != nil {
				errs = append(errs, fmt.Sprintf("embed %s: %v", p.Slug, embErr))
			} else {
				p.Embedding = vec
				p.EmbeddingModel = emb.Model()
			}
			if saveErr := s.cfg.Store.UpsertPlugin(r.Context(), &p); saveErr != nil {
				errs = append(errs, fmt.Sprintf("save %s: %v", p.Slug, saveErr))
			} else {
				saved++
			}
		}
		out = append(out, p)
	}

	if saveEnabled && saved > 0 {
		_ = s.cfg.Store.AppendAudit(
			r.Context(),
			"plugin_import",
			sourceKind,
			fmt.Sprintf("source=%s discovered=%d saved=%d blocked=%d", source, len(out), saved, len(blocked)),
		)
		s.cfg.Discovery.BroadcastNow(r.Context())
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"source_kind": sourceKind,
		"plugins":     out,
		"saved":       saved,
		"blocked":     blocked,
		"errors":      errs,
	})
}

func isUpstreamPluginImportError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "git clone ") ||
		strings.Contains(msg, "remote ") ||
		strings.Contains(msg, "fetch ")
}

type validatePluginRequest struct {
	Plugin      *models.AntigravityPlugin `json:"plugin,omitempty"`
	Dir         string                    `json:"dir,omitempty"`
	AgyValidate bool                      `json:"agy_validate,omitempty"`
}

func (s *Server) handleValidatePlugin(w http.ResponseWriter, r *http.Request) {
	var raw json.RawMessage
	if err := decodeJSONBody(w, r, &raw); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	var wrapper validatePluginRequest
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON payload: %v", err))
		return
	}

	var p models.AntigravityPlugin
	if wrapper.Plugin != nil {
		p = *wrapper.Plugin
	} else if strings.TrimSpace(wrapper.Dir) != "" {
		loaded, err := plugins.LoadFromDir(strings.TrimSpace(wrapper.Dir))
		if err != nil {
			writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("load plugin dir: %v", err))
			return
		}
		p = *loaded
	} else {
		if err := json.Unmarshal(raw, &p); err != nil {
			writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("invalid plugin payload: %v", err))
			return
		}
	}

	rep := plugins.ValidatePlugin(&p)
	if wrapper.AgyValidate && strings.TrimSpace(wrapper.Dir) != "" {
		if extra, ok := plugins.ValidateWithAgyCLI(r.Context(), strings.TrimSpace(wrapper.Dir)); ok && len(extra) > 0 {
			combined := append([]models.ValidationFinding{}, rep.Findings...)
			combined = append(combined, extra...)
			merged := validator.FinalizeReport(combined, rep.CheckedRules)
			p.ValidationStatus = merged.Status
			p.RiskScore = merged.RiskScore
			p.Validation = &merged
			if merged.Status == models.StatusFail {
				p.Shareable = false
			}
			rep = merged
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"report": rep,
		"plugin": p,
	})
}

func (s *Server) handleRevalidatePlugin(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	p, err := s.cfg.Store.GetPluginBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("plugin %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get plugin: %v", err))
		return
	}

	rep := plugins.ValidatePlugin(p)
	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForPlugin(*p))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed plugin: %v", err))
		return
	}
	p.Embedding = vec
	p.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertPlugin(r.Context(), p); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("save revalidated plugin: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(r.Context(), "plugin_revalidate", p.Slug, fmt.Sprintf("status=%s risk=%d", p.ValidationStatus, p.RiskScore))
	s.cfg.Discovery.BroadcastNow(r.Context())

	writeJSON(w, http.StatusOK, map[string]any{
		"plugin": p,
		"report": rep,
	})
}

func (s *Server) handleListInstalledPlugins(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	projectDir := strings.TrimSpace(q.Get("project_dir"))
	if projectDir == "" {
		projectDir = strings.TrimSpace(s.cfg.ProjectDir)
	}
	includeBuiltin := parseBoolQuery(q.Get("include_builtin"))

	installed, err := plugins.DiscoverInstalled(s.cfg.Registry.Env(), projectDir, includeBuiltin)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("discover installed plugins: %v", err))
		return
	}
	if installed == nil {
		installed = []models.InstalledAntigravityPlugin{}
	}

	if s.cfg.Store != nil {
		for i := range installed {
			for _, cand := range []string{installed[i].Name, installed[i].DirName} {
				norm := models.NormalizeSlug(cand)
				if norm == "" {
					continue
				}
				if matched, getErr := s.cfg.Store.GetPluginBySlug(r.Context(), norm); getErr == nil && matched != nil {
					installed[i].CatalogSlug = matched.Slug
					break
				}
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"plugins": installed,
		"items":   installed,
	})
}

type scanPluginsRequest struct {
	ProjectDir string `json:"project_dir,omitempty"`
	Shareable  *bool  `json:"shareable,omitempty"`
}

func (s *Server) handleScanPlugins(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req scanPluginsRequest
	if err := decodeOptionalJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	projectDir := strings.TrimSpace(req.ProjectDir)
	if projectDir == "" {
		projectDir = strings.TrimSpace(s.cfg.ProjectDir)
	}
	wantShareable := req.Shareable == nil || *req.Shareable

	discovered, err := plugins.DiscoverInstalled(s.cfg.Registry.Env(), projectDir, false)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("discover plugins: %v", err))
		return
	}

	emb := s.embedder()
	imported := 0
	skipped := 0
	blocked := 0
	scanned := make([]models.AntigravityPlugin, 0, len(discovered))
	errs := make([]string, 0)

	for _, item := range discovered {
		loaded, loadErr := plugins.LoadFromDir(item.Path)
		if loadErr != nil {
			errs = append(errs, fmt.Sprintf("load %s: %v", item.Path, loadErr))
			continue
		}
		loaded.Shareable = wantShareable
		rep := plugins.ValidatePlugin(loaded)
		if rep.Status == models.StatusFail {
			blocked++
			continue
		}

		if existing, getErr := s.cfg.Store.GetPluginBySlug(r.Context(), loaded.Slug); getErr == nil && existing != nil {
			if existing.SHA256 == loaded.SHA256 && existing.Shareable == loaded.Shareable && existing.ValidationStatus == loaded.ValidationStatus {
				skipped++
				continue
			}
		}

		vec, embErr := emb.Embed(r.Context(), embeddings.TextForPlugin(*loaded))
		if embErr != nil {
			errs = append(errs, fmt.Sprintf("embed %s: %v", loaded.Slug, embErr))
		} else {
			loaded.Embedding = vec
			loaded.EmbeddingModel = emb.Model()
		}

		if saveErr := s.cfg.Store.UpsertPlugin(r.Context(), loaded); saveErr != nil {
			errs = append(errs, fmt.Sprintf("save %s: %v", loaded.Slug, saveErr))
			continue
		}
		imported++
		scanned = append(scanned, *loaded)
	}

	if imported > 0 {
		_ = s.cfg.Store.AppendAudit(
			r.Context(),
			"plugin_scan",
			"antigravity",
			fmt.Sprintf("imported=%d skipped=%d blocked=%d", imported, skipped, blocked),
		)
		s.cfg.Discovery.BroadcastNow(r.Context())
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"imported": imported,
		"skipped":  skipped,
		"blocked":  blocked,
		"plugins":  scanned,
		"errors":   errs,
	})
}

func (s *Server) handleApplyPlugin(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	p, err := s.cfg.Store.GetPluginBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("plugin %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get plugin: %v", err))
		return
	}

	if p.ValidationStatus == models.StatusFail || p.ValidationStatus == models.StatusPending || !isAllowedSkillStatus(p.ValidationStatus) {
		var findings []models.ValidationFinding
		summary := fmt.Sprintf("status is %s", p.ValidationStatus)
		if p.Validation != nil {
			findings = p.Validation.Findings
			if p.Validation.Summary != "" {
				summary = p.Validation.Summary
			}
		}
		if findings == nil {
			findings = []models.ValidationFinding{}
		}
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":      fmt.Sprintf("plugin %q blocked from deployment: %s", p.Slug, summary),
			"slug":       p.Slug,
			"status":     p.ValidationStatus,
			"risk_score": p.RiskScore,
			"validation": p.Validation,
			"findings":   findings,
		})
		return
	}

	var req applyRequest
	if err := decodeOptionalJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	scope := models.Scope(strings.ToLower(strings.TrimSpace(string(req.Scope))))
	if scope == "" {
		scope = models.ScopeGlobal
	}
	if scope != models.ScopeGlobal && scope != models.ScopeProject {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("invalid scope %q (must be 'global' or 'project')", req.Scope))
		return
	}
	projectDir := s.resolveProjectDir(req.ProjectDir, scope)
	if scope == models.ScopeProject && strings.TrimSpace(projectDir) == "" {
		writeErrorJSON(w, http.StatusBadRequest, "project_dir is required for project-scoped plugin installation")
		return
	}

	res, installErr := plugins.InstallPlugin(s.cfg.Registry.Env(), *p, scope, projectDir)
	if installErr != nil {
		if res.Action == "" {
			res.Action = "error"
		}
		if res.Error == "" {
			res.Error = installErr.Error()
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":   res.Error,
			"result":  res,
			"results": []models.ApplyResult{res},
		})
		return
	}

	instProjectPath := effectiveInstallProjectPath(scope, projectDir)
	itemHash := p.SHA256
	if itemHash == "" {
		itemHash = models.ComputePluginSHA256(*p)
	}
	inst := &models.Installation{
		ItemType:      "plugin",
		ItemSlug:      p.Slug,
		HarnessID:     "antigravity",
		Scope:         scope,
		ProjectPath:   instProjectPath,
		TargetPath:    res.TargetPath,
		InstalledHash: itemHash,
	}
	if recErr := s.cfg.Store.RecordInstallation(r.Context(), inst); recErr != nil {
		res.Action = "error"
		res.Error = fmt.Sprintf("record installation: %v", recErr)
	}

	_ = s.cfg.Store.AppendAudit(
		r.Context(),
		"plugin_apply",
		p.Slug,
		fmt.Sprintf("scope=%s target=%s", scope, res.TargetPath),
	)

	writeJSON(w, http.StatusOK, map[string]any{
		"result":  res,
		"results": []models.ApplyResult{res},
	})
}

func (s *Server) handleRemovePlugin(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	normSlug := models.NormalizeSlug(r.PathValue("slug"))
	if normSlug == "" {
		writeErrorJSON(w, http.StatusBadRequest, "plugin slug cannot be empty")
		return
	}

	var req applyRequest
	if err := decodeOptionalJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	scope := models.Scope(strings.ToLower(strings.TrimSpace(string(req.Scope))))
	if scope == "" {
		scope = models.ScopeGlobal
	}
	if scope != models.ScopeGlobal && scope != models.ScopeProject {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("invalid scope %q (must be 'global' or 'project')", req.Scope))
		return
	}
	projectDir := s.resolveProjectDir(req.ProjectDir, scope)
	if scope == models.ScopeProject && strings.TrimSpace(projectDir) == "" {
		writeErrorJSON(w, http.StatusBadRequest, "project_dir is required for project-scoped plugin removal")
		return
	}

	res, remErr := plugins.RemovePlugin(s.cfg.Registry.Env(), normSlug, scope, projectDir)
	if remErr != nil {
		if res.Action == "" {
			res.Action = "error"
		}
		if res.Error == "" {
			res.Error = remErr.Error()
		}
	} else {
		instProjectPath := effectiveInstallProjectPath(scope, projectDir)
		if delErr := s.cfg.Store.DeleteInstallation(r.Context(), "plugin", normSlug, "antigravity", scope, instProjectPath); delErr != nil && !errors.Is(delErr, store.ErrNotFound) {
			res.Action = "error"
			res.Error = fmt.Sprintf("delete installation record: %v", delErr)
		}
	}

	_ = s.cfg.Store.AppendAudit(
		r.Context(),
		"plugin_remove",
		normSlug,
		fmt.Sprintf("scope=%s action=%s", scope, res.Action),
	)

	writeJSON(w, http.StatusOK, map[string]any{
		"result":  res,
		"results": []models.ApplyResult{res},
	})
}

func mergeUniqueStrings(base, extra []string) []string {
	if len(extra) == 0 {
		return base
	}
	seen := make(map[string]struct{}, len(base)+len(extra))
	out := make([]string, 0, len(base)+len(extra))
	for _, s := range base {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; !ok {
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	for _, s := range extra {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; !ok {
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}
