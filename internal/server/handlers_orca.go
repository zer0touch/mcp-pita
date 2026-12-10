package server

import (
	"net/http"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/orca"
)

func (s *Server) handleOrcaDiscover(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	projectFilter := strings.TrimSpace(q.Get("project"))
	if projectFilter == "" {
		projectFilter = strings.TrimSpace(q.Get("project_filter"))
	}
	opts := orca.DiscoverOptions{
		ProjectFilter:   projectFilter,
		LocalOnly:       parseBoolQuery(q.Get("local_only")),
		IncludeArchived: parseBoolQuery(q.Get("include_archived")),
	}

	disc, err := s.orcaClient().Discover(r.Context(), opts)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, disc)
}

func (s *Server) handleOrcaConfigure(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}

	var req models.OrcaConfigureRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Workspace) == "" {
		writeErrorJSON(w, http.StatusBadRequest, "workspace is required")
		return
	}

	res, err := orca.ConfigureWorkspace(r.Context(), s.cfg.Store, s.cfg.Registry, s.orcaClient(), req)
	if err != nil {
		writeErrorJSON(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}
