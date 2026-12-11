// Package server provides the HTTP management REST API, LAN peer sharing
// endpoints, MCP HTTP/SSE mount, and embedded Web UI handler for mcp-pita.
package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/agentscan"
	"github.com/zer0touch/mcp-pita/internal/deps"
	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/mcpserver"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/network"
	"github.com/zer0touch/mcp-pita/internal/orca"
	"github.com/zer0touch/mcp-pita/internal/skillimport"
	"github.com/zer0touch/mcp-pita/internal/store"
	"github.com/zer0touch/mcp-pita/internal/terminal"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

const maxAPIRequestBytes = 8 << 20 // 8 MiB

// Config configures an HTTP Server instance.
type Config struct {
	Store           *store.Store
	Registry        *harness.Registry
	MCPServer       *mcpserver.Server
	UIHandler       http.Handler
	Embedder        embeddings.Embedder   // defaults to LocalEmbedder when nil in New
	AgentScanner    *agentscan.Scanner    // defaults to agentscan.NewScanner("", "", 0) when nil in New
	Orca            *orca.Client          // defaults to orca.NewClient(cfg.Registry.Env()) when nil in New
	Importer        *skillimport.Importer // defaults to skillimport.NewImporter(...) when nil in New
	DepsRunner      *deps.Runner          // defaults to deps.NewDefaultRunner() when nil in New
	Version         string
	NodeName        string
	BindAddr        string
	ShareToken      string // if non-empty, protects /share/v1/* with Bearer token
	ProjectDir      string // default project directory
	Discovery       *network.DiscoveryService
	AutoSync        *network.AutoSyncManager
	LANReachability func() (checked bool, reachable bool, warning string)
}

// Server serves the management REST API, peer sharing API, MCP endpoint, and Web UI.
type Server struct {
	cfg Config
}

// New constructs a Server with normalized defaults from cfg.
func New(cfg Config) *Server {
	if cfg.Registry == nil {
		cfg.Registry = harness.NewDefaultRegistry()
	}
	if cfg.Embedder == nil {
		cfg.Embedder = embeddings.NewLocalEmbedder(embeddings.DefaultDimensions)
	}
	if cfg.AgentScanner == nil {
		cfg.AgentScanner = agentscan.NewScanner("", "", 0)
	}
	if cfg.Orca == nil {
		cfg.Orca = orca.NewClient(cfg.Registry.Env())
	}
	if cfg.Importer == nil {
		cfg.Importer = skillimport.NewImporter(cfg.Store, cfg.Embedder, cfg.AgentScanner)
	}
	if cfg.DepsRunner == nil {
		cfg.DepsRunner = deps.NewDefaultRunner()
	}
	if strings.TrimSpace(cfg.Version) == "" {
		cfg.Version = "dev"
	}
	if strings.TrimSpace(cfg.NodeName) == "" {
		if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
			cfg.NodeName = host
		} else {
			cfg.NodeName = "mcp-pita"
		}
	}
	if cfg.MCPServer == nil {
		cfg.MCPServer = mcpserver.New(mcpserver.Config{
			Store:             cfg.Store,
			Registry:          cfg.Registry,
			Embedder:          cfg.Embedder,
			AgentScanner:      cfg.AgentScanner,
			Orca:              cfg.Orca,
			Importer:          cfg.Importer,
			DepsRunner:        cfg.DepsRunner,
			Discovery:         cfg.Discovery,
			AutoSync:          cfg.AutoSync,
			Version:           cfg.Version,
			DefaultProjectDir: cfg.ProjectDir,
		})
	}
	return &Server{cfg: cfg}
}

func (s *Server) embedder() embeddings.Embedder {
	if s.cfg.Embedder != nil {
		return s.cfg.Embedder
	}
	return embeddings.NewLocalEmbedder(embeddings.DefaultDimensions)
}

func (s *Server) orcaClient() *orca.Client {
	if s.cfg.Orca != nil {
		return s.cfg.Orca
	}
	if s.cfg.Registry != nil {
		return orca.NewClient(s.cfg.Registry.Env())
	}
	return orca.NewClient(harness.DefaultEnv())
}

func (s *Server) skillImporter() *skillimport.Importer {
	if s.cfg.Importer != nil {
		return s.cfg.Importer
	}
	return skillimport.NewImporter(s.cfg.Store, s.embedder(), s.scannerForRequest(""))
}

func (s *Server) depsRunner() *deps.Runner {
	if s.cfg.DepsRunner != nil {
		return s.cfg.DepsRunner
	}
	return deps.NewDefaultRunner()
}

func (s *Server) scannerForRequest(agentScanner string) *agentscan.Scanner {
	base := s.cfg.AgentScanner
	if base == nil {
		base = agentscan.NewScanner("", "", 0)
	}
	pref := strings.TrimSpace(agentScanner)
	if pref == "" {
		return base
	}
	if strings.EqualFold(pref, "custom") {
		return agentscan.NewScanner("custom", base.CustomCmd, base.Timeout)
	}
	return agentscan.NewScanner(pref, "", base.Timeout)
}

// Handler builds and returns the root http.Handler with Go 1.22 routing and middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Management API (/api/v1/*)
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)

	mux.HandleFunc("GET /api/v1/mcps", s.handleListMCPs)
	mux.HandleFunc("POST /api/v1/mcps", s.handleCreateMCP)
	mux.HandleFunc("GET /api/v1/mcps/{slug}", s.handleGetMCP)
	mux.HandleFunc("PUT /api/v1/mcps/{slug}", s.handleUpdateMCP)
	mux.HandleFunc("DELETE /api/v1/mcps/{slug}", s.handleDeleteMCP)
	mux.HandleFunc("GET /api/v1/mcps/{slug}/snippets", s.handleMCPSnippets)
	mux.HandleFunc("GET /api/v1/mcps/{slug}/deps", s.handleCheckMCPDeps)
	mux.HandleFunc("POST /api/v1/mcps/{slug}/deps/install", s.handleInstallMCPDeps)
	mux.HandleFunc("POST /api/v1/mcps/{slug}/apply", s.handleApplyMCP)
	mux.HandleFunc("POST /api/v1/mcps/{slug}/remove", s.handleRemoveMCP)
	mux.HandleFunc("GET /api/v1/system/deps-env", s.handleDepsEnv)

	mux.HandleFunc("GET /api/v1/skills", s.handleListSkills)
	mux.HandleFunc("POST /api/v1/skills", s.handleCreateSkill)
	mux.HandleFunc("POST /api/v1/skills/validate", s.handleValidateSkill)
	mux.HandleFunc("POST /api/v1/skills/import", s.handleImportSkills)
	mux.HandleFunc("GET /api/v1/skills/{slug}", s.handleGetSkill)
	mux.HandleFunc("PUT /api/v1/skills/{slug}", s.handleUpdateSkill)
	mux.HandleFunc("DELETE /api/v1/skills/{slug}", s.handleDeleteSkill)
	mux.HandleFunc("POST /api/v1/skills/{slug}/revalidate", s.handleRevalidateSkill)
	mux.HandleFunc("POST /api/v1/skills/{slug}/apply", s.handleApplySkill)
	mux.HandleFunc("POST /api/v1/skills/{slug}/remove", s.handleRemoveSkill)

	mux.HandleFunc("GET /api/v1/plugins", s.handleListPlugins)
	mux.HandleFunc("POST /api/v1/plugins", s.handleCreatePlugin)
	mux.HandleFunc("POST /api/v1/plugins/build", s.handleBuildPlugin)
	mux.HandleFunc("POST /api/v1/plugins/import", s.handleImportPlugin)
	mux.HandleFunc("POST /api/v1/plugins/validate", s.handleValidatePlugin)
	mux.HandleFunc("GET /api/v1/plugins/installed", s.handleListInstalledPlugins)
	mux.HandleFunc("POST /api/v1/plugins/scan", s.handleScanPlugins)
	mux.HandleFunc("GET /api/v1/plugins/{slug}", s.handleGetPlugin)
	mux.HandleFunc("PUT /api/v1/plugins/{slug}", s.handleUpdatePlugin)
	mux.HandleFunc("DELETE /api/v1/plugins/{slug}", s.handleDeletePlugin)
	mux.HandleFunc("POST /api/v1/plugins/{slug}/revalidate", s.handleRevalidatePlugin)
	mux.HandleFunc("POST /api/v1/plugins/{slug}/apply", s.handleApplyPlugin)
	mux.HandleFunc("POST /api/v1/plugins/{slug}/remove", s.handleRemovePlugin)

	mux.HandleFunc("GET /api/v1/harnesses", s.handleListHarnesses)
	mux.HandleFunc("POST /api/v1/harnesses/scan", s.handleScanHarnesses)
	mux.HandleFunc("GET /api/v1/installations", s.handleListInstallations)

	mux.HandleFunc("GET /api/v1/orca/discover", s.handleOrcaDiscover)
	mux.HandleFunc("POST /api/v1/orca/workspaces/configure", s.handleOrcaConfigure)

	mux.HandleFunc("GET /api/v1/scanner/agents", s.handleScannerAgents)

	mux.HandleFunc("GET /api/v1/roles", s.handleListRoles)
	mux.HandleFunc("POST /api/v1/roles", s.handleCreateRole)
	mux.HandleFunc("GET /api/v1/roles/{slug}", s.handleGetRole)
	mux.HandleFunc("PUT /api/v1/roles/{slug}", s.handleUpdateRole)
	mux.HandleFunc("DELETE /api/v1/roles/{slug}", s.handleDeleteRole)

	mux.HandleFunc("GET /api/v1/memories", s.handleListMemories)
	mux.HandleFunc("POST /api/v1/memories", s.handleCreateMemory)
	mux.HandleFunc("POST /api/v1/memories/search", s.handleSearchMemories)
	mux.HandleFunc("GET /api/v1/memories/{slug}", s.handleGetMemory)
	mux.HandleFunc("PUT /api/v1/memories/{slug}", s.handleUpdateMemory)
	mux.HandleFunc("DELETE /api/v1/memories/{slug}", s.handleDeleteMemory)

	mux.HandleFunc("GET /api/v1/relations", s.handleListRelations)
	mux.HandleFunc("POST /api/v1/relations", s.handleCreateRelation)
	mux.HandleFunc("DELETE /api/v1/relations/{id}", s.handleDeleteRelation)

	mux.HandleFunc("POST /api/v1/discover", s.handleDiscover)
	mux.HandleFunc("POST /api/v1/bootstrap", s.handleBootstrap)

	mux.HandleFunc("GET /api/v1/peers", s.handleListPeers)
	mux.HandleFunc("POST /api/v1/peers", s.handleAddPeer)
	mux.HandleFunc("DELETE /api/v1/peers/{id}", s.handleDeletePeer)
	mux.HandleFunc("POST /api/v1/peers/{id}/sync", s.handleSyncPeer)
	mux.HandleFunc("POST /api/v1/network/pull", s.handleNetworkPull)
	mux.HandleFunc("GET /api/v1/network/info", s.handleNetworkInfo)
	mux.HandleFunc("GET /api/v1/network/discover", s.handleNetworkDiscover)
	mux.HandleFunc("POST /api/v1/network/mesh/sync", s.handleNetworkMeshSync)
	mux.HandleFunc("POST /api/v1/network/share-all", s.handleNetworkShareAll)
	mux.HandleFunc("GET /api/v1/audit", s.handleListAudit)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErrorJSON(w, http.StatusNotFound, "api endpoint not found")
	})

	// Network Sharing API (/share/v1/*)
	mux.Handle("GET /share/v1/manifest", s.shareAuthMiddleware(http.HandlerFunc(s.handleShareManifest)))
	mux.Handle("GET /share/v1/catalogue", s.shareAuthMiddleware(http.HandlerFunc(s.handleShareCatalogue)))
	mux.Handle("GET /share/v1/mcps", s.shareAuthMiddleware(http.HandlerFunc(s.handleShareMCPs)))
	mux.Handle("GET /share/v1/skills", s.shareAuthMiddleware(http.HandlerFunc(s.handleShareSkills)))
	mux.Handle("GET /share/v1/plugins", s.shareAuthMiddleware(http.HandlerFunc(s.handleSharePlugins)))
	mux.Handle("/share/", s.shareAuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeErrorJSON(w, http.StatusNotFound, "share endpoint not found")
	})))

	// MCP Streamable HTTP & SSE endpoints
	mux.Handle("/mcp", s.cfg.MCPServer)
	mux.Handle("/mcp/sse", s.cfg.MCPServer)

	// Embedded Web UI
	if s.cfg.UIHandler != nil {
		mux.Handle("/", s.cfg.UIHandler)
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			writeErrorJSON(w, http.StatusNotFound, "not found")
		})
	}

	return recoveryMiddleware(loggingMiddleware(corsMiddleware(mux)))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if !s.requireStore(w) {
		return
	}
	stats, err := s.cfg.Store.Stats(r.Context())
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, fmt.Sprintf("query stats: %v", err))
		return
	}
	emb := s.embedder()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":          "ok",
		"version":         s.cfg.Version,
		"driver":          s.cfg.Store.DriverName(),
		"node_name":       s.cfg.NodeName,
		"project_dir":     s.cfg.ProjectDir,
		"ghostty_version": terminal.GhosttyVersion(),
		"embed_provider":  emb.Provider(),
		"embed_model":     emb.Model(),
		"stats":           stats,
	})
}

func (s *Server) requireStore(w http.ResponseWriter) bool {
	if s.cfg.Store == nil {
		writeErrorJSON(w, http.StatusServiceUnavailable, "store is not configured")
		return false
	}
	return true
}

func (s *Server) resolveProjectDir(requested string, scope models.Scope) string {
	p := strings.TrimSpace(requested)
	if p == "" && scope == models.ScopeProject {
		p = strings.TrimSpace(s.cfg.ProjectDir)
	}
	return p
}

func effectiveInstallProjectPath(scope models.Scope, projectDir string) string {
	if scope == models.ScopeProject {
		return projectDir
	}
	return ""
}

func (s *Server) executeRemove(w http.ResponseWriter, r *http.Request, itemType, slug string) {
	if !s.requireStore(w) {
		return
	}
	normSlug := models.NormalizeSlug(slug)
	if normSlug == "" {
		writeErrorJSON(w, http.StatusBadRequest, fmt.Sprintf("%s slug cannot be empty", itemType))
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
	results := make([]models.ApplyResult, 0, len(adapters))
	removedIDs := make([]string, 0, len(adapters))

	for _, adapter := range adapters {
		var (
			res    models.ApplyResult
			remErr error
		)
		if itemType == "mcp" {
			res, remErr = s.cfg.Registry.RemoveMCP(adapter.ID(), normSlug, scope, projectDir)
		} else {
			res, remErr = s.cfg.Registry.RemoveSkill(adapter.ID(), normSlug, scope, projectDir)
		}
		if remErr != nil {
			if res.Action == "" {
				res.Action = "error"
			}
			if res.Error == "" {
				res.Error = remErr.Error()
			}
		} else {
			if delErr := s.cfg.Store.DeleteInstallation(r.Context(), itemType, normSlug, adapter.ID(), scope, instProjectPath); delErr != nil && !errors.Is(delErr, store.ErrNotFound) {
				res.Action = "error"
				res.Error = fmt.Sprintf("delete installation record: %v", delErr)
			} else if res.Action == "removed" {
				removedIDs = append(removedIDs, adapter.ID())
			}
		}
		results = append(results, res)
	}

	_ = s.cfg.Store.AppendAudit(
		r.Context(),
		itemType+"_remove",
		normSlug,
		fmt.Sprintf("scope=%s targets=%s", scope, strings.Join(removedIDs, ",")),
	)

	writeJSON(w, http.StatusOK, map[string]any{
		"results": results,
	})
}

type applyRequest struct {
	Targets     []string     `json:"targets"`
	Harnesses   []string     `json:"harnesses"`
	Scope       models.Scope `json:"scope"`
	ProjectDir  string       `json:"project_dir"`
	InstallDeps bool         `json:"install_deps,omitempty"`
}

func (r applyRequest) effectiveTargets() []string {
	if len(r.Targets) > 0 {
		return r.Targets
	}
	return r.Harnesses
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxAPIRequestBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return fmt.Errorf("request body exceeds %d bytes", maxAPIRequestBytes)
		}
		if errors.Is(err, io.EOF) {
			return errors.New("request body cannot be empty")
		}
		return fmt.Errorf("invalid JSON payload: %w", err)
	}
	return nil
}

func decodeOptionalJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAPIRequestBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return fmt.Errorf("request body exceeds %d bytes", maxAPIRequestBytes)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		return fmt.Errorf("invalid JSON payload: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func writeErrorJSON(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{
		"error": msg,
	})
}

func parseBoolQuery(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func isAllowedSkillStatus(status models.ValidationStatus) bool {
	return status == models.StatusPass || status == models.StatusWarn
}

func computeMCPHash(m models.MCPServer) string {
	redacted := validator.RedactMCPForSharing(m)
	redacted.ID = ""
	redacted.Validation = nil
	redacted.CreatedAt = time.Time{}
	redacted.UpdatedAt = time.Time{}
	b, err := json.Marshal(redacted)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wrote {
		w.status = code
		w.wrote = true
		w.ResponseWriter.WriteHeader(code)
	}
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if !w.wrote {
		w.status = http.StatusOK
		w.wrote = true
	}
	return w.ResponseWriter.Write(p)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("http panic on %s %s: %v", r.Method, r.URL.Path, rec)
				if !sw.wrote {
					writeErrorJSON(sw, http.StatusInternalServerError, "internal server error")
				}
			}
		}()
		next.ServeHTTP(sw, r)
	})
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw, ok := w.(*statusWriter)
		if !ok {
			sw = &statusWriter{ResponseWriter: w, status: http.StatusOK}
		}
		next.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/share/") || r.URL.Path == "/mcp" || r.URL.Path == "/mcp/sse" {
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), sw.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept")

		if r.Method == http.MethodOptions && r.URL.Path != "/mcp" && r.URL.Path != "/mcp/sse" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func parsePositiveIntQuery(raw string, defaultVal int) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultVal
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n <= 0 {
		return defaultVal
	}
	return n
}
