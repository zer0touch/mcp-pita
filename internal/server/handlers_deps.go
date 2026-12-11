package server

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/zer0touch/mcp-pita/internal/deps"
	"github.com/zer0touch/mcp-pita/internal/store"
)

type installMCPDepsRequest struct {
	DryRun          bool     `json:"dry_run"`
	Names           []string `json:"names,omitempty"`
	IncludeOptional bool     `json:"include_optional,omitempty"`
}

func (s *Server) handleDepsEnv(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.depsRunner().DetectEnvironment())
}

func (s *Server) handleCheckMCPDeps(w http.ResponseWriter, r *http.Request) {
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

	report := s.depsRunner().CheckMCP(r.Context(), *m)
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleInstallMCPDeps(w http.ResponseWriter, r *http.Request) {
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

	var req installMCPDepsRequest
	if err := decodeOptionalJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	report := s.depsRunner().InstallMCP(r.Context(), *m, deps.InstallOptions{
		DryRun:          req.DryRun,
		Names:           req.Names,
		IncludeOptional: req.IncludeOptional,
	})

	if !req.DryRun {
		installedCount := 0
		failedCount := 0
		for _, item := range report.Results {
			switch item.Status {
			case "installed":
				installedCount++
			case "failed":
				failedCount++
			}
		}
		_ = s.cfg.Store.AppendAudit(
			r.Context(),
			"mcp_deps_install",
			m.Slug,
			fmt.Sprintf("installed=%d failed=%d all_satisfied=%t", installedCount, failedCount, report.AllSatisfied),
		)
	}

	writeJSON(w, http.StatusOK, report)
}
