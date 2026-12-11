package server

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

func (s *Server) handleListHarnesses(w http.ResponseWriter, r *http.Request) {
	projectDir := strings.TrimSpace(r.URL.Query().Get("project"))
	if projectDir == "" {
		projectDir = s.cfg.ProjectDir
	}
	harnesses := s.cfg.Registry.List(projectDir)
	writeJSON(w, http.StatusOK, map[string]any{
		"harnesses": harnesses,
		"items":     harnesses,
	})
}

type harnessScanRequest struct {
	HarnessID  string       `json:"harness_id"`
	Targets    []string     `json:"targets"`
	Scope      models.Scope `json:"scope"`
	ProjectDir string       `json:"project_dir"`
	Import     bool         `json:"import"`
	Shareable  *bool        `json:"shareable,omitempty"`
}

func (s *Server) handleScanHarnesses(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}

	var req harnessScanRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	scope := models.Scope(strings.ToLower(strings.TrimSpace(string(req.Scope))))
	if scope == "" {
		scope = models.ScopeGlobal
	}
	if scope != models.ScopeGlobal && scope != models.ScopeProject {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("unsupported scope %q (must be global or project)", scope))
		return
	}

	projectDir := s.resolveProjectDir(req.ProjectDir, scope)
	targets := req.Targets
	if len(targets) == 0 && strings.TrimSpace(req.HarnessID) != "" {
		targets = []string{strings.TrimSpace(req.HarnessID)}
	}
	if len(targets) == 0 {
		targets = []string{"auto"}
	}

	var adapters []*harness.Adapter
	if isSingleAutoTarget(targets) {
		detected := s.detectScopeAdapters(scope, projectDir)
		if len(detected) == 0 {
			writeJSON(w, http.StatusOK, map[string]any{
				"scope":             scope,
				"project_dir":       projectDir,
				"scanned_harnesses": []string{},
				"imported":          req.Import,
				"mcps":              []models.MCPServer{},
				"skills":            []models.Skill{},
				"mcps_discovered":   0,
				"skills_discovered": 0,
				"mcps_imported":     0,
				"skills_imported":   0,
				"message":           fmt.Sprintf("No harnesses detected for %s scope.", scope),
			})
			return
		}
		adapters = detected
	} else {
		var err error
		adapters, err = s.cfg.Registry.ResolveTargets(targets, scope, projectDir)
		if err != nil {
			writeErrorJSON(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	scannedIDs := make([]string, 0, len(adapters))
	discoveredMCPs := make([]models.MCPServer, 0)
	discoveredSkills := make([]models.Skill, 0)
	scanErrors := make([]string, 0)
	mcpsImported := 0
	skillsImported := 0
	wantShareable := true
	if req.Shareable != nil {
		wantShareable = *req.Shareable
	}

	for _, adapter := range adapters {
		scannedIDs = append(scannedIDs, adapter.ID())
		mcps, skills, scanErr := s.cfg.Registry.ScanHarness(adapter.ID(), scope, projectDir)
		if scanErr != nil {
			scanErrors = append(scanErrors, fmt.Sprintf("%s: %v", adapter.ID(), scanErr))
			continue
		}

		for _, m := range mcps {
			if norm := models.NormalizeSlug(m.Slug); norm != "" {
				m.Slug = norm
			} else if norm := models.NormalizeSlug(m.Name); norm != "" {
				m.Slug = norm
			}
			if m.Name == "" {
				m.Name = m.Slug
			}
			validator.ValidateMCP(&m)
			m.Shareable = wantShareable && m.Validated
			if req.Import {
				emb := s.embedder()
				vec, embErr := emb.Embed(r.Context(), embeddings.TextForMCP(m))
				if embErr != nil {
					scanErrors = append(scanErrors, fmt.Sprintf("embed mcp %q: %v", m.Slug, embErr))
					continue
				}
				m.Embedding = vec
				m.EmbeddingModel = emb.Model()
				if err := s.cfg.Store.UpsertMCP(r.Context(), &m); err != nil {
					scanErrors = append(scanErrors, fmt.Sprintf("import mcp %q: %v", m.Slug, err))
					continue
				}
				mcpsImported++
			}
			discoveredMCPs = append(discoveredMCPs, m)
		}

		for _, sk := range skills {
			if norm := models.NormalizeSlug(sk.Slug); norm != "" {
				sk.Slug = norm
			} else if norm := models.NormalizeSlug(sk.Name); norm != "" {
				sk.Slug = norm
			}
			if sk.Name == "" {
				sk.Name = sk.Slug
			}
			sk.SHA256 = models.ComputeSkillSHA256(sk.Content, sk.Files)
			validator.ValidateSkill(&sk)
			sk.Shareable = wantShareable && (sk.ValidationStatus == models.StatusPass || sk.ValidationStatus == models.StatusWarn)
			if req.Import {
				emb := s.embedder()
				vec, embErr := emb.Embed(r.Context(), embeddings.TextForSkill(sk))
				if embErr != nil {
					scanErrors = append(scanErrors, fmt.Sprintf("embed skill %q: %v", sk.Slug, embErr))
					continue
				}
				sk.Embedding = vec
				sk.EmbeddingModel = emb.Model()
				if err := s.cfg.Store.UpsertSkill(r.Context(), &sk); err != nil {
					scanErrors = append(scanErrors, fmt.Sprintf("import skill %q: %v", sk.Slug, err))
					continue
				}
				skillsImported++
			}
			discoveredSkills = append(discoveredSkills, sk)
		}
	}

	if req.Import {
		_ = s.cfg.Store.AppendAudit(
			r.Context(),
			"harness_scan",
			strings.Join(scannedIDs, ","),
			fmt.Sprintf("scope=%s mcps_imported=%d skills_imported=%d shareable=%t", scope, mcpsImported, skillsImported, wantShareable),
		)
		if mcpsImported+skillsImported > 0 {
			s.cfg.Discovery.BroadcastNow(r.Context())
		}
	}

	msg := fmt.Sprintf("Scanned %d harness(es): discovered %d MCP(s) and %d skill(s)", len(scannedIDs), len(discoveredMCPs), len(discoveredSkills))
	if req.Import {
		msg = fmt.Sprintf("Scanned %d harness(es): imported %d MCP(s) and %d skill(s)", len(scannedIDs), mcpsImported, skillsImported)
	}

	resp := map[string]any{
		"scope":             scope,
		"project_dir":       projectDir,
		"scanned_harnesses": scannedIDs,
		"imported":          req.Import,
		"mcps":              discoveredMCPs,
		"skills":            discoveredSkills,
		"mcps_discovered":   len(discoveredMCPs),
		"skills_discovered": len(discoveredSkills),
		"mcps_imported":     mcpsImported,
		"skills_imported":   skillsImported,
		"message":           msg,
	}
	if len(scanErrors) > 0 {
		resp["errors"] = scanErrors
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) detectScopeAdapters(scope models.Scope, projectDir string) []*harness.Adapter {
	var ids []string
	if scope == models.ScopeProject {
		if strings.TrimSpace(projectDir) == "" {
			return nil
		}
		ids = s.cfg.Registry.DetectProject(projectDir)
	} else {
		ids = s.cfg.Registry.DetectGlobal()
	}

	adapters := make([]*harness.Adapter, 0, len(ids))
	for _, id := range ids {
		if a, ok := s.cfg.Registry.Get(id); ok && a.SupportsScope(scope) {
			adapters = append(adapters, a)
		}
	}
	return adapters
}

func isSingleAutoTarget(targets []string) bool {
	return len(targets) == 1 && strings.EqualFold(strings.TrimSpace(targets[0]), "auto")
}

func (s *Server) handleListInstallations(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	q := r.URL.Query()
	filter := models.InstallFilter{
		ItemType:    strings.TrimSpace(q.Get("item_type")),
		ItemSlug:    strings.TrimSpace(q.Get("item_slug")),
		HarnessID:   strings.TrimSpace(q.Get("harness_id")),
		Scope:       models.Scope(strings.ToLower(strings.TrimSpace(q.Get("scope")))),
		ProjectPath: strings.TrimSpace(q.Get("project_path")),
	}
	installations, err := s.cfg.Store.ListInstallations(r.Context(), filter)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("list installations: %v", err))
		return
	}
	if installations == nil {
		installations = []models.Installation{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"installations": installations,
		"items":         installations,
	})
}
