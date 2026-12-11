package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/agentscan"
	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/skillimport"
	"github.com/zer0touch/mcp-pita/internal/store"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

type skillInputRequest struct {
	models.Skill
	SkipAgentScan bool   `json:"skip_agent_scan"`
	AgentScanner  string `json:"agent_scanner"`
}

type revalidateSkillRequest struct {
	SkipAgentScan bool   `json:"skip_agent_scan"`
	AgentScanner  string `json:"agent_scanner"`
}

func (s *Server) validateSkillDual(ctx context.Context, sk *models.Skill, skipAgentScan bool, agentScanner string) models.ValidationReport {
	report := validator.ValidateSkill(sk)
	if !skipAgentScan {
		scanner := s.scannerForRequest(agentScanner)
		if scanner != nil {
			agentRes := scanner.ScanSkill(ctx, sk)
			report = agentscan.MergeValidation(report, agentRes, sk)
		}
	}
	return report
}

func (s *Server) handleListSkills(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	q := r.URL.Query()
	filter := models.SkillFilter{
		Query:         q.Get("query"),
		Tag:           q.Get("tag"),
		Status:        models.ValidationStatus(strings.ToLower(strings.TrimSpace(q.Get("status")))),
		ShareableOnly: parseBoolQuery(q.Get("shareable")),
		ValidatedOnly: parseBoolQuery(q.Get("validated")),
	}
	skills, err := s.cfg.Store.ListSkills(r.Context(), filter)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list skills: %v", err))
		return
	}
	if skills == nil {
		skills = []models.Skill{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"skills": skills,
		"items":  skills,
	})
}

func (s *Server) handleCreateSkill(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req skillInputRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	sk := req.Skill

	normSlug, err := resolveSkillSlugInput(sk.Slug, sk.Name)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	sk.Slug = normSlug
	if strings.TrimSpace(sk.Name) == "" {
		sk.Name = sk.Slug
	}
	if sk.Content == "" && sk.Files != nil {
		if md, ok := sk.Files["SKILL.md"]; ok {
			sk.Content = md
		}
	}

	sk.SHA256 = models.ComputeSkillSHA256(sk.Content, sk.Files)
	s.validateSkillDual(r.Context(), &sk, req.SkipAgentScan, req.AgentScanner)

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForSkill(sk))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed skill: %v", err))
		return
	}
	sk.Embedding = vec
	sk.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertSkill(r.Context(), &sk); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("save skill: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(
		r.Context(),
		"skill_upsert",
		sk.Slug,
		fmt.Sprintf("status=%s risk=%d shareable=%t", sk.ValidationStatus, sk.RiskScore, sk.Shareable),
	)
	s.cfg.Discovery.BroadcastNow(r.Context())

	writeJSON(w, http.StatusCreated, sk)
}

func (s *Server) handleValidateSkill(w http.ResponseWriter, r *http.Request) {
	var req skillInputRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	sk := req.Skill
	if sk.Content == "" && sk.Files != nil {
		if md, ok := sk.Files["SKILL.md"]; ok {
			sk.Content = md
		}
	}
	report := s.validateSkillDual(r.Context(), &sk, req.SkipAgentScan, req.AgentScanner)
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleImportSkills(w http.ResponseWriter, r *http.Request) {
	var req skillimport.ImportOptions
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Source = strings.TrimSpace(req.Source)
	if req.Source == "" {
		writeErrorJSON(w, http.StatusBadRequest, "source is required")
		return
	}
	if !req.ScanOnly && !s.requireStore(w) {
		return
	}

	if _, parseErr := skillimport.ParseSource(req.Source); parseErr != nil {
		writeErrorJSON(w, http.StatusBadRequest, parseErr.Error())
		return
	}

	res, err := s.skillImporter().Import(r.Context(), req)
	if err != nil {
		status := http.StatusUnprocessableEntity
		if isUpstreamImportError(err) {
			status = http.StatusBadGateway
		}
		writeErrorJSON(w, status, err.Error())
		return
	}
	if !req.ScanOnly {
		s.cfg.Discovery.BroadcastNow(r.Context())
	}
	writeJSON(w, http.StatusOK, res)
}

func isUpstreamImportError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "git clone ") ||
		strings.Contains(msg, "fetch raw skill ") ||
		strings.Contains(msg, "fetch npm package metadata ") ||
		strings.Contains(msg, "npm registry returned HTTP ") ||
		strings.Contains(msg, "download npm tarball ")
}

func (s *Server) handleGetSkill(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	sk, err := s.cfg.Store.GetSkillBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("skill %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get skill: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, sk)
}

func (s *Server) handleUpdateSkill(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	pathSlug := r.PathValue("slug")
	existing, err := s.cfg.Store.GetSkillBySlug(r.Context(), pathSlug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("skill %q not found", pathSlug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get skill: %v", err))
		return
	}

	var req skillInputRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	sk := req.Skill
	sk.Slug = existing.Slug
	if strings.TrimSpace(sk.Name) == "" {
		sk.Name = existing.Name
	}
	if strings.TrimSpace(sk.Source) == "" {
		sk.Source = existing.Source
	}
	if sk.Content == "" && sk.Files != nil {
		if md, ok := sk.Files["SKILL.md"]; ok {
			sk.Content = md
		}
	}

	sk.SHA256 = models.ComputeSkillSHA256(sk.Content, sk.Files)
	s.validateSkillDual(r.Context(), &sk, req.SkipAgentScan, req.AgentScanner)

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForSkill(sk))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed skill: %v", err))
		return
	}
	sk.Embedding = vec
	sk.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertSkill(r.Context(), &sk); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("update skill: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(
		r.Context(),
		"skill_update",
		sk.Slug,
		fmt.Sprintf("status=%s risk=%d shareable=%t", sk.ValidationStatus, sk.RiskScore, sk.Shareable),
	)
	s.cfg.Discovery.BroadcastNow(r.Context())

	writeJSON(w, http.StatusOK, sk)
}

func (s *Server) handleDeleteSkill(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	if err := s.cfg.Store.DeleteSkill(r.Context(), slug); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("skill %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("delete skill: %v", err))
		return
	}
	normSlug := models.NormalizeSlug(slug)
	_ = s.cfg.Store.AppendAudit(r.Context(), "skill_delete", normSlug, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted": true,
		"slug":    normSlug,
	})
}

func (s *Server) handleRevalidateSkill(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	var req revalidateSkillRequest
	if err := decodeOptionalJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	slug := r.PathValue("slug")
	sk, err := s.cfg.Store.GetSkillBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("skill %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get skill: %v", err))
		return
	}

	sk.SHA256 = models.ComputeSkillSHA256(sk.Content, sk.Files)
	s.validateSkillDual(r.Context(), sk, req.SkipAgentScan, req.AgentScanner)

	emb := s.embedder()
	vec, err := emb.Embed(r.Context(), embeddings.TextForSkill(*sk))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("embed skill: %v", err))
		return
	}
	sk.Embedding = vec
	sk.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertSkill(r.Context(), sk); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("save revalidated skill: %v", err))
		return
	}
	_ = s.cfg.Store.AppendAudit(
		r.Context(),
		"skill_revalidate",
		sk.Slug,
		fmt.Sprintf("status=%s risk=%d", sk.ValidationStatus, sk.RiskScore),
	)

	writeJSON(w, http.StatusOK, sk)
}

func (s *Server) handleApplySkill(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	slug := r.PathValue("slug")
	sk, err := s.cfg.Store.GetSkillBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErrorJSON(w, http.StatusNotFound, fmt.Sprintf("skill %q not found", slug))
			return
		}
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("get skill: %v", err))
		return
	}

	if sk.Validation == nil || sk.ValidationStatus == models.StatusPending {
		sk.SHA256 = models.ComputeSkillSHA256(sk.Content, sk.Files)
		s.validateSkillDual(r.Context(), sk, false, "")
		_ = s.cfg.Store.UpsertSkill(r.Context(), sk)
	}

	if sk.ValidationStatus == models.StatusFail || !isAllowedSkillStatus(sk.ValidationStatus) {
		var findings []models.ValidationFinding
		summary := fmt.Sprintf("status is %s", sk.ValidationStatus)
		if sk.Validation != nil {
			findings = sk.Validation.Findings
			if sk.Validation.Summary != "" {
				summary = sk.Validation.Summary
			}
		}
		if findings == nil {
			findings = []models.ValidationFinding{}
		}
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":      fmt.Sprintf("skill %q blocked from deployment: %s", sk.Slug, summary),
			"slug":       sk.Slug,
			"status":     sk.ValidationStatus,
			"risk_score": sk.RiskScore,
			"validation": sk.Validation,
			"findings":   findings,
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

	instProjectPath := effectiveInstallProjectPath(scope, projectDir)
	itemHash := sk.SHA256
	if itemHash == "" {
		itemHash = models.ComputeSkillSHA256(sk.Content, sk.Files)
	}
	results := make([]models.ApplyResult, 0, len(adapters))
	appliedIDs := make([]string, 0, len(adapters))

	for _, adapter := range adapters {
		res, applyErr := s.cfg.Registry.ApplySkill(adapter.ID(), *sk, scope, projectDir)
		if applyErr != nil {
			if res.Action == "" {
				res.Action = "error"
			}
			if res.Error == "" {
				res.Error = applyErr.Error()
			}
		} else if res.Action == "applied" {
			inst := &models.Installation{
				ItemType:      "skill",
				ItemSlug:      sk.Slug,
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
		"skill_apply",
		sk.Slug,
		fmt.Sprintf("scope=%s targets=%s", scope, strings.Join(appliedIDs, ",")),
	)

	writeJSON(w, http.StatusOK, map[string]any{
		"results": results,
	})
}

func (s *Server) handleRemoveSkill(w http.ResponseWriter, r *http.Request) {
	s.executeRemove(w, r, "skill", r.PathValue("slug"))
}

func resolveSkillSlugInput(slug, name string) (string, error) {
	source := strings.TrimSpace(slug)
	if source == "" {
		source = strings.TrimSpace(name)
	}
	norm := models.NormalizeSlug(source)
	if norm == "" {
		return "", errors.New("skill slug or name is required")
	}
	return norm, nil
}
