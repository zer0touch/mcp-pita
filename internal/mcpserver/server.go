// Package mcpserver implements a Model Context Protocol (MCP) JSON-RPC 2.0 server
// over Streamable HTTP (/mcp, /mcp/sse) and line-delimited stdio transports.
package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/agentscan"
	"github.com/zer0touch/mcp-pita/internal/deps"
	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/network"
	"github.com/zer0touch/mcp-pita/internal/orca"
	"github.com/zer0touch/mcp-pita/internal/plugins"
	"github.com/zer0touch/mcp-pita/internal/skillimport"
	"github.com/zer0touch/mcp-pita/internal/store"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

const (
	// ProtocolVersionLatest is the newest MCP protocol version supported by this server.
	ProtocolVersionLatest = "2025-03-26"
	// ProtocolVersion2024 is the baseline MCP protocol version supported by this server.
	ProtocolVersion2024 = "2024-11-05"

	maxRPCBodyBytes      = 4 << 20 // 4 MiB
	maxBatchSize         = 128
	sseKeepaliveInterval = 15 * time.Second

	errCodeParseError     = -32700
	errCodeInvalidRequest = -32600
	errCodeMethodNotFound = -32601
	errCodeInvalidParams  = -32602
	errCodeInternalError  = -32603
	errCodeResourceNotFnd = -32002
)

// Config configures an MCP Server instance.
type Config struct {
	Store             *store.Store
	Registry          *harness.Registry
	Embedder          embeddings.Embedder       // defaults to LocalEmbedder if nil in New(cfg)
	AgentScanner      *agentscan.Scanner        // optional; used by validate_skill_content & skill import if requested
	Orca              *orca.Client              // optional; defaults to orca.NewClient(env) if nil in New(cfg)
	Importer          *skillimport.Importer     // optional; defaults to skillimport.NewImporter if nil in New(cfg)
	DepsRunner        *deps.Runner              // optional; defaults to deps.NewDefaultRunner() if nil in New(cfg)
	Discovery         *network.DiscoveryService // optional; populated by serve/ui when LAN discovery is active
	AutoSync          *network.AutoSyncManager  // optional; populated by serve/ui when mesh auto-sync is active
	Version           string
	AllowInstall      bool
	DefaultProjectDir string
}

// Server exposes validated MCP servers, validated skills, roles, memories, and harness
// management via the Model Context Protocol (JSON-RPC 2.0) over HTTP/SSE and stdio.
type Server struct {
	cfg               Config
	keepaliveInterval time.Duration
}

// New constructs an MCP Server from cfg.
func New(cfg Config) *Server {
	if cfg.Registry == nil {
		cfg.Registry = harness.NewDefaultRegistry()
	}
	if cfg.Embedder == nil {
		cfg.Embedder = embeddings.NewLocalEmbedder(embeddings.DefaultDimensions)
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
	return &Server{
		cfg:               cfg,
		keepaliveInterval: sseKeepaliveInterval,
	}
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
	return skillimport.NewImporter(s.cfg.Store, s.embedder(), s.cfg.AgentScanner)
}

func (s *Server) depsRunner() *deps.Runner {
	if s.cfg.DepsRunner != nil {
		return s.cfg.DepsRunner
	}
	return deps.NewDefaultRunner()
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any
	Error   *rpcError
}

// MarshalJSON ensures JSON-RPC 2.0 mutual exclusivity between result and error
// while preserving empty objects such as {} for ping results.
func (r rpcResponse) MarshalJSON() ([]byte, error) {
	id := normalizeResponseID(r.ID)
	if r.Error != nil {
		wire := struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      json.RawMessage `json:"id"`
			Error   *rpcError       `json:"error"`
		}{
			JSONRPC: "2.0",
			ID:      id,
			Error:   r.Error,
		}
		return marshalJSONNoEscape(wire)
	}
	wire := struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Result  any             `json:"result"`
	}{
		JSONRPC: "2.0",
		ID:      id,
		Result:  r.Result,
	}
	return marshalJSONNoEscape(wire)
}

// ToolDefinition describes an advertised MCP tool and its JSON Schema parameters.
type ToolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// ResourceDefinition describes an advertised MCP resource URI.
type ResourceDefinition struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
}

// ToolContent represents a single content block returned by tools/call.
type ToolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// CallToolResult is the MCP response envelope returned by tools/call.
type CallToolResult struct {
	Content []ToolContent `json:"content"`
	IsError bool          `json:"isError"`
}

// ServeHTTP handles MCP Streamable HTTP and SSE requests (POST, GET, DELETE).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.handleHTTPPost(w, r)
	case http.MethodGet:
		s.handleHTTPGetSSE(w, r)
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	case http.MethodOptions:
		w.Header().Set("Allow", "GET, POST, DELETE, OPTIONS")
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE, OPTIONS")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleHTTPPost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRPCBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSONRPCStatus(w, http.StatusRequestEntityTooLarge, errorResponse(nil, errCodeInvalidRequest, "request body too large"))
			return
		}
		writeJSONRPCStatus(w, http.StatusBadRequest, errorResponse(nil, errCodeParseError, "failed to read request body"))
		return
	}

	payload, isNotif, status := s.processJSONPayload(r.Context(), body)
	if isNotif {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeRawJSONStatus(w, status, payload)
}

func (s *Server) handleHTTPGetSSE(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	if _, err := io.WriteString(w, "event: endpoint\ndata: /mcp\n\n"); err != nil {
		return
	}
	flusher, hasFlusher := w.(http.Flusher)
	if hasFlusher {
		flusher.Flush()
	}

	interval := s.keepaliveInterval
	if interval <= 0 {
		interval = sseKeepaliveInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			if hasFlusher {
				flusher.Flush()
			}
		}
	}
}

type stdioLine struct {
	data []byte
	err  error
}

// ServeStdio reads line-delimited JSON-RPC 2.0 messages from r and writes JSON-RPC
// responses to w until EOF or ctx cancellation.
func (s *Server) ServeStdio(ctx context.Context, r io.Reader, w io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}

	lines := make(chan stdioLine)
	go func() {
		defer close(lines)
		reader := bufio.NewReader(r)
		for {
			line, err := reader.ReadBytes('\n')
			if len(line) > 0 {
				select {
				case lines <- stdioLine{data: line}:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					select {
					case lines <- stdioLine{err: err}:
					case <-ctx.Done():
					}
				}
				return
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg, ok := <-lines:
			if !ok {
				return nil
			}
			if msg.err != nil {
				return msg.err
			}

			trimmed := bytes.TrimSpace(msg.data)
			if len(trimmed) == 0 {
				continue
			}
			if len(trimmed) > maxRPCBodyBytes {
				respBytes, err := marshalJSONNoEscape(errorResponse(nil, errCodeInvalidRequest, "request line exceeds max size"))
				if err != nil {
					return err
				}
				if err := writeLine(w, respBytes); err != nil {
					return err
				}
				continue
			}

			payload, isNotif, _ := s.processJSONPayload(ctx, trimmed)
			if isNotif {
				continue
			}
			if err := writeLine(w, payload); err != nil {
				return err
			}
		}
	}
}

func writeLine(w io.Writer, data []byte) error {
	if _, err := w.Write(append(data, '\n')); err != nil {
		return err
	}
	return nil
}

func (s *Server) processJSONPayload(ctx context.Context, raw []byte) (payload []byte, isNotification bool, httpStatus int) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || !json.Valid(trimmed) {
		b, _ := marshalJSONNoEscape(errorResponse(nil, errCodeParseError, "invalid JSON payload"))
		return b, false, http.StatusBadRequest
	}

	if trimmed[0] == '[' {
		var batch []json.RawMessage
		if err := json.Unmarshal(trimmed, &batch); err != nil {
			b, _ := marshalJSONNoEscape(errorResponse(nil, errCodeParseError, "invalid JSON-RPC batch"))
			return b, false, http.StatusBadRequest
		}
		if len(batch) == 0 || len(batch) > maxBatchSize {
			b, _ := marshalJSONNoEscape(errorResponse(nil, errCodeInvalidRequest, "JSON-RPC batch must contain between 1 and 128 items"))
			return b, false, http.StatusBadRequest
		}

		responses := make([]rpcResponse, 0, len(batch))
		for _, item := range batch {
			if resp, hasResp := s.handleSingleRaw(ctx, item); hasResp {
				responses = append(responses, resp)
			}
		}
		if len(responses) == 0 {
			return nil, true, http.StatusAccepted
		}
		b, err := marshalJSONNoEscape(responses)
		if err != nil {
			errResp, _ := marshalJSONNoEscape(errorResponse(nil, errCodeInternalError, "failed to encode response"))
			return errResp, false, http.StatusInternalServerError
		}
		return b, false, http.StatusOK
	}

	if trimmed[0] != '{' {
		b, _ := marshalJSONNoEscape(errorResponse(nil, errCodeInvalidRequest, "JSON-RPC request must be an object or array"))
		return b, false, http.StatusBadRequest
	}

	resp, hasResp := s.handleSingleRaw(ctx, trimmed)
	if !hasResp {
		return nil, true, http.StatusAccepted
	}
	b, err := marshalJSONNoEscape(resp)
	if err != nil {
		errResp, _ := marshalJSONNoEscape(errorResponse(nil, errCodeInternalError, "failed to encode response"))
		return errResp, false, http.StatusInternalServerError
	}
	return b, false, http.StatusOK
}

func (s *Server) handleSingleRaw(ctx context.Context, raw json.RawMessage) (rpcResponse, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errorResponse(nil, errCodeInvalidRequest, "JSON-RPC request must be a JSON object"), true
	}

	var req rpcRequest
	if err := json.Unmarshal(trimmed, &req); err != nil {
		return errorResponse(extractRawID(trimmed), errCodeInvalidRequest, "malformed JSON-RPC request"), true
	}
	if req.JSONRPC != "2.0" || strings.TrimSpace(req.Method) == "" {
		return errorResponse(req.ID, errCodeInvalidRequest, "invalid JSON-RPC 2.0 envelope: jsonrpc=\"2.0\" and non-empty method are required"), true
	}
	if !isValidIDToken(req.ID) {
		return errorResponse(nil, errCodeInvalidRequest, "invalid JSON-RPC request id"), true
	}

	if isNotificationRequest(req) {
		return rpcResponse{}, false
	}

	result, rpcErr := s.dispatchMethod(ctx, req.Method, req.Params)
	if rpcErr != nil {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   rpcErr,
		}, true
	}
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  result,
	}, true
}

func isNotificationRequest(req rpcRequest) bool {
	if req.Method == "notifications/initialized" {
		return true
	}
	id := bytes.TrimSpace(req.ID)
	if len(id) == 0 {
		return true
	}
	if strings.HasPrefix(req.Method, "notifications/") && bytes.Equal(id, []byte("null")) {
		return true
	}
	return false
}

func isValidIDToken(id json.RawMessage) bool {
	trimmed := bytes.TrimSpace(id)
	if len(trimmed) == 0 {
		return true
	}
	switch trimmed[0] {
	case '{', '[':
		return false
	default:
		return true
	}
}

func extractRawID(raw []byte) json.RawMessage {
	var probe struct {
		ID json.RawMessage `json:"id"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil || !isValidIDToken(probe.ID) {
		return nil
	}
	return probe.ID
}

func normalizeResponseID(id json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(id)
	if len(trimmed) == 0 || !isValidIDToken(trimmed) {
		return json.RawMessage("null")
	}
	return trimmed
}

func errorResponse(id json.RawMessage, code int, msg string) rpcResponse {
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &rpcError{
			Code:    code,
			Message: msg,
		},
	}
}

func (s *Server) dispatchMethod(ctx context.Context, method string, rawParams json.RawMessage) (any, *rpcError) {
	switch method {
	case "initialize":
		return s.handleInitialize(rawParams)
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": s.toolDefinitions()}, nil
	case "tools/call":
		return s.handleToolsCall(ctx, rawParams)
	case "resources/list":
		return map[string]any{"resources": s.resourceDefinitions()}, nil
	case "resources/read":
		return s.handleResourcesRead(ctx, rawParams)
	default:
		return nil, &rpcError{
			Code:    errCodeMethodNotFound,
			Message: fmt.Sprintf("method not found: %s", method),
		}
	}
}

func (s *Server) handleInitialize(rawParams json.RawMessage) (any, *rpcError) {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err := decodeOptionalParams(rawParams, &params); err != nil {
		return nil, &rpcError{Code: errCodeInvalidParams, Message: err.Error()}
	}

	proto := ProtocolVersion2024
	switch strings.TrimSpace(params.ProtocolVersion) {
	case ProtocolVersionLatest:
		proto = ProtocolVersionLatest
	case ProtocolVersion2024:
		proto = ProtocolVersion2024
	}

	return map[string]any{
		"protocolVersion": proto,
		"capabilities": map[string]any{
			"tools":     map[string]any{},
			"resources": map[string]any{},
		},
		"serverInfo": map[string]any{
			"name":    "mcp-pita",
			"version": s.cfg.Version,
		},
	}, nil
}

func (s *Server) resourceDefinitions() []ResourceDefinition {
	return []ResourceDefinition{
		{
			URI:         "pita://catalogue/mcps",
			Name:        "Validated MCP Servers",
			Description: "Validated and secret-redacted MCP server definitions.",
			MimeType:    "application/json",
		},
		{
			URI:         "pita://catalogue/skills",
			Name:        "Validated Agent Skills",
			Description: "Validated agent skills (pass or warn status only; fail and pending excluded).",
			MimeType:    "application/json",
		},
		{
			URI:         "pita://plugins",
			Name:        "Validated Antigravity Plugins",
			Description: "Validated Antigravity plugin bundles (pass or warn status only, with bundled MCP secrets redacted).",
			MimeType:    "application/json",
		},
		{
			URI:         "pita://catalogue/roles",
			Name:        "Agent Role Personas",
			Description: "Configured agent role personas and recommended skills/MCPs.",
			MimeType:    "application/json",
		},
		{
			URI:         "pita://memory/global",
			Name:        "Global Agent Memories",
			Description: "Non-expired global-scope memories shared across projects.",
			MimeType:    "application/json",
		},
		{
			URI:         "pita://bootstrap",
			Name:        "Default Project Bootstrap Context",
			Description: "Curated bootstrap context (memories, relations, roles, validated skills, and redacted MCPs) for the server default project directory.",
			MimeType:    "application/json",
		},
		{
			URI:         "pita://harnesses",
			Name:        "Supported Coding Harnesses",
			Description: "Supported AI coding harnesses and detected configuration paths.",
			MimeType:    "application/json",
		},
		{
			URI:         "pita://orca/workspaces",
			Name:        "Orca Projects & Workspaces",
			Description: "Discovered Orca projects, repositories, local/remote workspaces, and configured MCPs/skills.",
			MimeType:    "application/json",
		},
	}
}

func (s *Server) handleResourcesRead(ctx context.Context, rawParams json.RawMessage) (any, *rpcError) {
	var params struct {
		URI string `json:"uri"`
	}
	if err := decodeRequiredParams(rawParams, &params); err != nil {
		return nil, &rpcError{Code: errCodeInvalidParams, Message: err.Error()}
	}

	uri := strings.TrimSpace(params.URI)
	if uri == "" {
		return nil, &rpcError{Code: errCodeInvalidParams, Message: "resource uri is required"}
	}

	var payload any
	switch uri {
	case "pita://catalogue/mcps":
		if s.cfg.Store == nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: "store is not configured"}
		}
		mcps, err := s.listRedactedValidatedMCPs(ctx, models.MCPFilter{ValidatedOnly: true})
		if err != nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: err.Error()}
		}
		payload = mcps

	case "pita://catalogue/skills":
		if s.cfg.Store == nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: "store is not configured"}
		}
		skills, err := s.listSafeValidatedSkills(ctx, models.SkillFilter{ValidatedOnly: true})
		if err != nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: err.Error()}
		}
		payload = skills

	case "pita://plugins":
		if s.cfg.Store == nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: "store is not configured"}
		}
		plugs, err := s.listSafeValidatedPlugins(ctx, models.PluginFilter{ValidatedOnly: true})
		if err != nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: err.Error()}
		}
		payload = plugs

	case "pita://catalogue/roles":
		if s.cfg.Store == nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: "store is not configured"}
		}
		roles, err := s.cfg.Store.ListRoles(ctx, models.RoleFilter{})
		if err != nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: err.Error()}
		}
		payload = roles

	case "pita://memory/global":
		if s.cfg.Store == nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: "store is not configured"}
		}
		memories, err := s.cfg.Store.ListMemories(ctx, models.MemoryFilter{Scope: models.MemoryScopeGlobal})
		if err != nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: err.Error()}
		}
		payload = memories

	case "pita://bootstrap":
		if s.cfg.Store == nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: "store is not configured"}
		}
		boot, err := s.buildBootstrapContext(ctx, s.cfg.DefaultProjectDir, "", "", 10)
		if err != nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: err.Error()}
		}
		payload = boot

	case "pita://harnesses":
		payload = s.cfg.Registry.List(s.cfg.DefaultProjectDir)

	case "pita://orca/workspaces":
		disc, err := s.orcaClient().Discover(ctx, orca.DiscoverOptions{LocalOnly: false})
		if err != nil {
			return nil, &rpcError{Code: errCodeInternalError, Message: err.Error()}
		}
		payload = disc

	default:
		return nil, &rpcError{Code: errCodeResourceNotFnd, Message: fmt.Sprintf("resource not found: %s", uri)}
	}

	encoded, err := marshalJSONPrettyNoEscape(payload)
	if err != nil {
		return nil, &rpcError{Code: errCodeInternalError, Message: fmt.Sprintf("encode resource %s: %v", uri, err)}
	}

	return map[string]any{
		"contents": []map[string]any{
			{
				"uri":      uri,
				"mimeType": "application/json",
				"text":     string(encoded),
			},
		},
	}, nil
}

func (s *Server) toolDefinitions() []ToolDefinition {
	tools := []ToolDefinition{
		{
			Name:        "search_validated_mcps",
			Description: "Search validated MCP servers in the catalogue with secret values automatically redacted.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":     map[string]any{"type": "string", "description": "Substring filter on slug, name, or description."},
					"tag":       map[string]any{"type": "string", "description": "Filter by tag."},
					"transport": map[string]any{"type": "string", "enum": []string{"stdio", "http", "sse"}, "description": "Filter by transport."},
				},
			},
		},
		{
			Name:        "get_mcp_config",
			Description: "Fetch a single validated MCP server (secret-redacted), optionally rendered for a specific coding harness.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug":    map[string]any{"type": "string", "description": "MCP server slug."},
					"harness": map[string]any{"type": "string", "description": "Optional target harness ID for config snippet rendering."},
				},
				"required": []string{"slug"},
			},
		},
		{
			Name:        "search_validated_skills",
			Description: "Search validated skills (pass or warn only; fail and pending skills are never returned).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Substring filter on slug, name, or description."},
					"tag":   map[string]any{"type": "string", "description": "Filter by tag."},
				},
			},
		},
		{
			Name:        "get_validated_skill",
			Description: "Retrieve a validated skill's full content, files, SHA256 digest, and validation report. Refuses fail or pending skills.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"slug"},
				"properties": map[string]any{
					"slug": map[string]any{"type": "string", "description": "Skill slug."},
				},
			},
		},
		{
			Name:        "validate_skill_content",
			Description: "Run the static security & data-harvesting scanner on candidate SKILL.md content and auxiliary files.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug":       map[string]any{"type": "string", "description": "Skill slug."},
					"name":       map[string]any{"type": "string", "description": "Skill display name."},
					"content":    map[string]any{"type": "string", "description": "SKILL.md content."},
					"files":      map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "Optional map of relative auxiliary file paths to contents."},
					"agent_scan": map[string]any{"type": "boolean", "description": "Optional: when true and an agent scanner is configured, also run isolated PTY agent scanning."},
				},
			},
		},
		{
			Name:        "list_supported_harnesses",
			Description: "List all supported AI coding harnesses and their config/skills paths and detection state.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_dir": map[string]any{"type": "string", "description": "Optional project directory for project-level path/marker checks."},
				},
			},
		},
		{
			Name:        "detect_project_harnesses",
			Description: "Detect which AI coding harnesses are configured in a project directory.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_dir": map[string]any{"type": "string", "description": "Project directory to scan (defaults to server default project dir or '.')."},
				},
			},
		},
		{
			Name:        "discover_capabilities",
			Description: "Semantic discovery across validated MCP servers, validated skills (pass/warn only), roles, and memories.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Natural-language search query."},
					"types": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string", "enum": []string{"mcp", "skill", "plugin", "role", "memory"}},
						"description": "Optional item types to search (defaults to all types).",
					},
					"limit": map[string]any{"type": "integer", "description": "Maximum results per type (default 8)."},
				},
			},
		},
		{
			Name:        "search_roles",
			Description: "Search agent role personas by query (lexical and semantic when embedded) and/or tag.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Search text for role name, capabilities, prompt, or semantic similarity."},
					"tag":   map[string]any{"type": "string", "description": "Filter by tag."},
				},
			},
		},
		{
			Name:        "get_role",
			Description: "Retrieve an agent role persona by slug along with its linked knowledge graph relations.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"slug"},
				"properties": map[string]any{
					"slug": map[string]any{"type": "string", "description": "Role slug."},
				},
			},
		},
		{
			Name:        "memory_store",
			Description: "Persist or update an agent memory record with automatic semantic embedding and audit logging.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"title", "content"},
				"properties": map[string]any{
					"slug":         map[string]any{"type": "string", "description": "Optional slug (normalized from title if omitted)."},
					"title":        map[string]any{"type": "string", "description": "Short memory title."},
					"content":      map[string]any{"type": "string", "description": "Detailed memory content."},
					"summary":      map[string]any{"type": "string", "description": "Optional concise summary."},
					"kind":         map[string]any{"type": "string", "enum": []string{"fact", "decision", "preference", "architecture", "convention", "gotcha", "context", "session"}, "description": "Memory classification."},
					"scope":        map[string]any{"type": "string", "enum": []string{"global", "project", "role", "session"}, "description": "Visibility scope."},
					"project_path": map[string]any{"type": "string", "description": "Project path for project/session-scoped memories."},
					"role_slug":    map[string]any{"type": "string", "description": "Associated role slug."},
					"agent_id":     map[string]any{"type": "string", "description": "Originating agent identifier."},
					"tags":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Categorization tags."},
					"importance":   map[string]any{"type": "number", "description": "Importance weight in [0, 1]."},
					"confidence":   map[string]any{"type": "number", "description": "Confidence score in [0, 1]."},
					"shareable":    map[string]any{"type": "boolean", "description": "Whether this memory can be shared with peers."},
				},
			},
		},
		{
			Name:        "memory_search",
			Description: "Search or list agent memories (semantic vector search when query is provided) and record access counts.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":        map[string]any{"type": "string", "description": "Semantic search query (if empty, lists filtered memories)."},
					"kind":         map[string]any{"type": "string", "enum": []string{"fact", "decision", "preference", "architecture", "convention", "gotcha", "context", "session"}, "description": "Filter by memory kind."},
					"scope":        map[string]any{"type": "string", "enum": []string{"global", "project", "role", "session"}, "description": "Filter by memory scope."},
					"project_path": map[string]any{"type": "string", "description": "Filter by project path."},
					"role_slug":    map[string]any{"type": "string", "description": "Filter by role slug."},
					"tag":          map[string]any{"type": "string", "description": "Filter by tag."},
					"limit":        map[string]any{"type": "integer", "description": "Maximum memories to return (default 10)."},
				},
			},
		},
		{
			Name:        "memory_link",
			Description: "Create or update a directed weighted knowledge graph relation between two catalogue or memory items.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"from_type", "from_slug", "relation", "to_type", "to_slug"},
				"properties": map[string]any{
					"from_type": map[string]any{"type": "string", "enum": []string{"memory", "role", "skill", "mcp"}, "description": "Source entity type."},
					"from_slug": map[string]any{"type": "string", "description": "Source entity slug."},
					"relation":  map[string]any{"type": "string", "description": "Relationship verb (e.g. applies_to, depends_on, recommends)."},
					"to_type":   map[string]any{"type": "string", "enum": []string{"memory", "role", "skill", "mcp"}, "description": "Target entity type."},
					"to_slug":   map[string]any{"type": "string", "description": "Target entity slug."},
					"weight":    map[string]any{"type": "number", "description": "Edge weight (default 1.0)."},
					"note":      map[string]any{"type": "string", "description": "Optional relationship note."},
				},
			},
		},
		{
			Name:        "memory_delete",
			Description: "Delete a stored memory record by slug.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"slug"},
				"properties": map[string]any{
					"slug": map[string]any{"type": "string", "description": "Memory slug."},
				},
			},
		},
		{
			Name:        "bootstrap_agent_context",
			Description: "Assemble relevant memories, graph relations, recommended roles, validated skills, secret-redacted MCPs, and detected harnesses for an agent session.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_path": map[string]any{"type": "string", "description": "Target project path (defaults to server default project dir or '.')."},
					"task":         map[string]any{"type": "string", "description": "Task description used for semantic relevance ranking."},
					"role_slug":    map[string]any{"type": "string", "description": "Optional role persona slug."},
					"limit":        map[string]any{"type": "integer", "description": "Maximum items per section (default 10)."},
				},
			},
		},
		{
			Name:        "import_skill_from_source",
			Description: "Safely import or preview-scan skills from a GitHub repo/URL, owner/repo shorthand, skills.sh URL, npx skills add command, raw SKILL.md URL, or npm package without executing postinstall scripts or git hooks, with automatic Static + Ghostty PTY Dual Security Scanning.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"source"},
				"properties": map[string]any{
					"source":          map[string]any{"type": "string", "description": "GitHub URL/shorthand, skills.sh URL, raw SKILL.md URL, npx skills add command, or npm:<pkg>."},
					"skill_filter":    map[string]any{"type": "string", "description": "Optional skill name/slug filter when source contains multiple skills."},
					"scan_only":       map[string]any{"type": "boolean", "description": "When true, fetch and dual-scan skills without persisting to the catalogue."},
					"skip_agent_scan": map[string]any{"type": "boolean", "description": "Skip Ghostty PTY agent-harness scan and run static rules only."},
					"agent_scanner":   map[string]any{"type": "string", "description": "Optional preferred agent scanner ID or custom command."},
					"allow_unsafe":    map[string]any{"type": "boolean", "description": "When true, persist FAIL skills as quarantined (shareable=false, deployment-blocked) instead of rejecting."},
					"shareable":       map[string]any{"type": "boolean", "default": true, "description": "Whether imported safe skills can be shared with peers (default true; forced false on FAIL)."},
					"tags":            map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Additional tags to attach to imported skills."},
				},
			},
		},
		{
			Name:        "discover_orca_workspaces",
			Description: "Discover Orca projects, repositories, and local/remote workspaces along with detected harnesses, configured MCPs, and installed skills.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_filter":   map[string]any{"type": "string", "description": "Case-insensitive substring filter on project ID or display name."},
					"local_only":       map[string]any{"type": "boolean", "description": "When true, include only local workspaces and repositories."},
					"include_archived": map[string]any{"type": "boolean", "description": "When true, include archived Orca workspaces."},
				},
			},
		},
		{
			Name:        "discover_lan_peers",
			Description: "Discover other mcp-pita hosts on the local network via UDP multicast/broadcast and mDNS, and optionally run a zero-trust mesh sync across discovered LAN peers.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"probe":      map[string]any{"type": "boolean", "description": "Actively broadcast a discovery probe before reading live peers."},
					"timeout_ms": map[string]any{"type": "integer", "description": "Probe wait window in milliseconds (100..5000, default 1500)."},
					"sync":       map[string]any{"type": "boolean", "description": "When true, synchronize validated MCPs, pass/warn skills, plugins, roles, and memories from discovered peers."},
				},
			},
		},
		{
			Name:        "check_mcp_dependencies",
			Description: "Inspect host OS, architecture, installed package managers (brew, apt, dnf, pacman, winget, scoop, choco, npm, uv, etc.), and required/inferred prerequisites for an MCP server.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"slug"},
				"properties": map[string]any{
					"slug": map[string]any{"type": "string", "description": "MCP server slug."},
				},
			},
		},
		{
			Name:        "search_antigravity_plugins",
			Description: "Search validated Antigravity plugins in the catalogue (pass or warn only; bundled MCP secrets automatically redacted).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Substring filter on slug, name, displayName, or description."},
					"tag":   map[string]any{"type": "string", "description": "Filter by tag."},
				},
			},
		},
		{
			Name:        "get_antigravity_plugin",
			Description: "Retrieve a single validated Antigravity plugin bundle (pass or warn only, with bundled MCP secrets redacted).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"slug"},
				"properties": map[string]any{
					"slug": map[string]any{"type": "string", "description": "Antigravity plugin slug."},
				},
			},
		},
		{
			Name:        "discover_installed_plugins",
			Description: "Discover Antigravity plugins installed on disk across global (~/.gemini/config/plugins), project (.agents/plugins), and optionally built-in plugins.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_dir":     map[string]any{"type": "string", "description": "Optional project directory for .agents/plugins discovery."},
					"include_builtin": map[string]any{"type": "boolean", "description": "Include read-only built-in Antigravity plugins."},
				},
			},
		},
	}

	if s.cfg.AllowInstall {
		tools = append(tools,
			ToolDefinition{
				Name:        "install_mcp_dependencies",
				Description: "Dynamically resolve and install (or dry-run) missing dependencies for an MCP server using safe native argv-only commands for macOS, Linux, or Windows.",
				InputSchema: map[string]any{
					"type":     "object",
					"required": []string{"slug"},
					"properties": map[string]any{
						"slug":             map[string]any{"type": "string", "description": "MCP server slug."},
						"dry_run":          map[string]any{"type": "boolean", "default": true, "description": "When true (default), return resolved native install plans without executing commands."},
						"names":            map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional subset of dependency names to install."},
						"include_optional": map[string]any{"type": "boolean", "description": "Also install optional dependencies."},
					},
				},
			},
			ToolDefinition{
				Name:        "install_antigravity_plugin",
				Description: "Install a validated Antigravity plugin (pass or warn only) into ~/.gemini/config/plugins/<slug> (global) or <project>/.agents/plugins/<slug> (project).",
				InputSchema: map[string]any{
					"type":     "object",
					"required": []string{"slug", "scope"},
					"properties": map[string]any{
						"slug":        map[string]any{"type": "string", "description": "Validated plugin slug."},
						"scope":       map[string]any{"type": "string", "enum": []string{"global", "project"}, "description": "Target installation scope."},
						"project_dir": map[string]any{"type": "string", "description": "Project directory (required for project scope if server has no default)."},
					},
				},
			},
			ToolDefinition{
				Name:        "install_catalogue_item",
				Description: "Deploy a validated MCP server or skill to one or more target coding harnesses.",
				InputSchema: map[string]any{
					"type":     "object",
					"required": []string{"item_type", "slug", "scope", "harnesses"},
					"properties": map[string]any{
						"item_type":   map[string]any{"type": "string", "enum": []string{"mcp", "skill"}, "description": "Catalogue item type ('mcp' or 'skill')."},
						"slug":        map[string]any{"type": "string", "description": "Item slug."},
						"scope":       map[string]any{"type": "string", "enum": []string{"global", "project"}, "description": "Target scope."},
						"harnesses":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Target harness IDs, 'auto', or 'all'."},
						"project_dir": map[string]any{"type": "string", "description": "Project directory (required for project scope if server has no default)."},
					},
				},
			},
			ToolDefinition{
				Name:        "configure_orca_workspace",
				Description: "Deploy or remove validated MCP servers and pass/warn skills inside a local Orca workspace across .orca/mcp.json, .agents/skills, the workspace agent harness, and detected project harnesses.",
				InputSchema: map[string]any{
					"type":     "object",
					"required": []string{"workspace"},
					"properties": map[string]any{
						"workspace":               map[string]any{"type": "string", "description": "Orca workspace ID, path, project/workspace, or display name."},
						"mcps":                    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Validated MCP server slugs to apply."},
						"skills":                  map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Validated skill slugs to apply (FAIL skills are strictly blocked)."},
						"remove_mcps":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "MCP server slugs to remove from target workspace harnesses."},
						"remove_skills":           map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Skill slugs to remove from target workspace harnesses."},
						"harnesses":               map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Explicit target project-scoped harness IDs (defaults to orca, workspace agent, and detected harnesses)."},
						"include_workspace_agent": map[string]any{"type": "boolean", "description": "When harnesses is empty, also target the harness matching the workspace's created_with_agent."},
					},
				},
			},
		)
	}

	return tools
}

func (s *Server) handleToolsCall(ctx context.Context, rawParams json.RawMessage) (any, *rpcError) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := decodeRequiredParams(rawParams, &params); err != nil {
		return nil, &rpcError{Code: errCodeInvalidParams, Message: err.Error()}
	}

	name := strings.TrimSpace(params.Name)
	if name == "" {
		return nil, &rpcError{Code: errCodeInvalidParams, Message: "tool name is required"}
	}

	args := bytes.TrimSpace(params.Arguments)
	if len(args) == 0 || bytes.Equal(args, []byte("null")) {
		args = json.RawMessage("{}")
	} else if args[0] != '{' {
		return nil, &rpcError{Code: errCodeInvalidParams, Message: "tool arguments must be a JSON object"}
	}

	switch name {
	case "search_validated_mcps":
		return s.toolSearchValidatedMCPs(ctx, args), nil
	case "get_mcp_config":
		return s.toolGetMCPConfig(ctx, args), nil
	case "search_validated_skills":
		return s.toolSearchValidatedSkills(ctx, args), nil
	case "get_validated_skill":
		return s.toolGetValidatedSkill(ctx, args), nil
	case "validate_skill_content":
		return s.toolValidateSkillContent(ctx, args), nil
	case "list_supported_harnesses":
		return s.toolListSupportedHarnesses(args), nil
	case "detect_project_harnesses":
		return s.toolDetectProjectHarnesses(args), nil
	case "discover_capabilities":
		return s.toolDiscoverCapabilities(ctx, args), nil
	case "search_roles":
		return s.toolSearchRoles(ctx, args), nil
	case "get_role":
		return s.toolGetRole(ctx, args), nil
	case "memory_store":
		return s.toolMemoryStore(ctx, args), nil
	case "memory_search":
		return s.toolMemorySearch(ctx, args), nil
	case "memory_link":
		return s.toolMemoryLink(ctx, args), nil
	case "memory_delete":
		return s.toolMemoryDelete(ctx, args), nil
	case "bootstrap_agent_context":
		return s.toolBootstrapAgentContext(ctx, args), nil
	case "import_skill_from_source":
		return s.toolImportSkillFromSource(ctx, args), nil
	case "discover_orca_workspaces":
		return s.toolDiscoverOrcaWorkspaces(ctx, args), nil
	case "discover_lan_peers":
		return s.toolDiscoverLANPeers(ctx, args), nil
	case "check_mcp_dependencies":
		return s.toolCheckMCPDependencies(ctx, args), nil
	case "search_antigravity_plugins":
		return s.toolSearchAntigravityPlugins(ctx, args), nil
	case "get_antigravity_plugin":
		return s.toolGetAntigravityPlugin(ctx, args), nil
	case "discover_installed_plugins":
		return s.toolDiscoverInstalledPlugins(args), nil
	case "install_mcp_dependencies":
		if !s.cfg.AllowInstall {
			return toolErrorResult("install_mcp_dependencies is disabled (AllowInstall is false)"), nil
		}
		return s.toolInstallMCPDependencies(ctx, args), nil
	case "install_antigravity_plugin":
		if !s.cfg.AllowInstall {
			return toolErrorResult("install_antigravity_plugin is disabled (AllowInstall is false)"), nil
		}
		return s.toolInstallAntigravityPlugin(ctx, args), nil
	case "install_catalogue_item":
		if !s.cfg.AllowInstall {
			return toolErrorResult("install_catalogue_item is disabled (AllowInstall is false)"), nil
		}
		return s.toolInstallCatalogueItem(ctx, args), nil
	case "configure_orca_workspace":
		if !s.cfg.AllowInstall {
			return toolErrorResult("configure_orca_workspace is disabled (AllowInstall is false)"), nil
		}
		return s.toolConfigureOrcaWorkspace(ctx, args), nil
	default:
		return nil, &rpcError{
			Code:    errCodeInvalidParams,
			Message: fmt.Sprintf("unknown tool: %s", name),
		}
	}
}

func (s *Server) toolSearchValidatedMCPs(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Query     string `json:"query"`
		Tag       string `json:"tag"`
		Transport string `json:"transport"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	filter := models.MCPFilter{
		Query:         args.Query,
		Tag:           args.Tag,
		Transport:     models.TransportType(strings.ToLower(strings.TrimSpace(args.Transport))),
		ValidatedOnly: true,
	}
	mcps, err := s.listRedactedValidatedMCPs(ctx, filter)
	if err != nil {
		return toolErrorResult(err.Error())
	}
	return toolJSONResult(mcps, false)
}

func (s *Server) toolGetMCPConfig(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Slug    string `json:"slug"`
		Harness string `json:"harness"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	slug := strings.TrimSpace(args.Slug)
	if slug == "" {
		return toolErrorResult("slug is required")
	}

	m, err := s.cfg.Store.GetMCPBySlug(ctx, slug)
	if err != nil {
		return toolErrorResult(fmt.Sprintf("mcp server %q not found: %v", slug, err))
	}
	if !m.Validated {
		return toolErrorResult(fmt.Sprintf("mcp server %q is not validated and cannot be served", m.Slug))
	}

	redacted := validator.RedactMCPForSharing(*m)
	resp := struct {
		MCP     models.MCPServer `json:"mcp"`
		Harness string           `json:"harness,omitempty"`
		Format  string           `json:"format,omitempty"`
		Snippet string           `json:"snippet,omitempty"`
	}{
		MCP: redacted,
	}

	harnessID := strings.TrimSpace(args.Harness)
	if harnessID != "" {
		format, snippet, renderErr := s.cfg.Registry.RenderMCPConfig(harnessID, redacted)
		if renderErr != nil {
			return toolErrorResult(renderErr.Error())
		}
		resp.Harness = harnessID
		resp.Format = format
		resp.Snippet = snippet
	}

	return toolJSONResult(resp, false)
}

func (s *Server) toolSearchValidatedSkills(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Query string `json:"query"`
		Tag   string `json:"tag"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	skills, err := s.listSafeValidatedSkills(ctx, models.SkillFilter{
		Query:         args.Query,
		Tag:           args.Tag,
		ValidatedOnly: true,
	})
	if err != nil {
		return toolErrorResult(err.Error())
	}
	return toolJSONResult(skills, false)
}

func (s *Server) toolGetValidatedSkill(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Slug string `json:"slug"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	slug := strings.TrimSpace(args.Slug)
	if slug == "" {
		return toolErrorResult("slug is required")
	}

	sk, err := s.cfg.Store.GetSkillBySlug(ctx, slug)
	if err != nil {
		return toolErrorResult(fmt.Sprintf("skill %q not found: %v", slug, err))
	}
	if !isAllowedSkillStatus(sk.ValidationStatus) {
		return toolErrorResult(fmt.Sprintf("skill %q refused: validation status is %q (pass or warn required)", sk.Slug, sk.ValidationStatus))
	}
	return toolJSONResult(sk, false)
}

func (s *Server) toolValidateSkillContent(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	var args struct {
		Slug      string            `json:"slug"`
		Name      string            `json:"name"`
		Content   string            `json:"content"`
		Files     map[string]string `json:"files"`
		AgentScan bool              `json:"agent_scan"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	skill := models.Skill{
		Slug:    args.Slug,
		Name:    args.Name,
		Content: args.Content,
		Files:   args.Files,
	}
	report := validator.ValidateSkill(&skill)
	if args.AgentScan && s.cfg.AgentScanner != nil {
		agentRes := s.cfg.AgentScanner.ScanSkill(ctx, &skill)
		report = agentscan.MergeValidation(report, agentRes, &skill)
	}
	return toolJSONResult(report, false)
}

func (s *Server) toolListSupportedHarnesses(rawArgs json.RawMessage) CallToolResult {
	var args struct {
		ProjectDir string `json:"project_dir"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	projectDir := strings.TrimSpace(args.ProjectDir)
	if projectDir == "" {
		projectDir = s.cfg.DefaultProjectDir
	}
	return toolJSONResult(s.cfg.Registry.List(projectDir), false)
}

func (s *Server) toolDetectProjectHarnesses(rawArgs json.RawMessage) CallToolResult {
	var args struct {
		ProjectDir string `json:"project_dir"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	projectDir := strings.TrimSpace(args.ProjectDir)
	if projectDir == "" {
		projectDir = strings.TrimSpace(s.cfg.DefaultProjectDir)
	}
	if projectDir == "" {
		projectDir = "."
	}

	ids := s.cfg.Registry.DetectProject(projectDir)
	if ids == nil {
		ids = []string{}
	}
	idSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}

	allHarnesses := s.cfg.Registry.List(projectDir)
	matched := make([]models.HarnessInfo, 0, len(ids))
	for _, info := range allHarnesses {
		if idSet[info.ID] {
			matched = append(matched, info)
		}
	}

	resp := struct {
		ProjectDir  string               `json:"project_dir"`
		DetectedIDs []string             `json:"detected_ids"`
		Harnesses   []models.HarnessInfo `json:"harnesses"`
	}{
		ProjectDir:  projectDir,
		DetectedIDs: ids,
		Harnesses:   matched,
	}
	return toolJSONResult(resp, false)
}

func (s *Server) toolInstallCatalogueItem(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		ItemType   string   `json:"item_type"`
		Slug       string   `json:"slug"`
		Scope      string   `json:"scope"`
		Harnesses  []string `json:"harnesses"`
		ProjectDir string   `json:"project_dir"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	itemType := strings.ToLower(strings.TrimSpace(args.ItemType))
	slug := strings.TrimSpace(args.Slug)
	scope := models.Scope(strings.ToLower(strings.TrimSpace(args.Scope)))
	projectDir := strings.TrimSpace(args.ProjectDir)
	if projectDir == "" && scope == models.ScopeProject {
		projectDir = strings.TrimSpace(s.cfg.DefaultProjectDir)
	}

	if itemType != "mcp" && itemType != "skill" {
		return toolErrorResult(fmt.Sprintf("invalid item_type %q: must be 'mcp' or 'skill'", args.ItemType))
	}
	if slug == "" {
		return toolErrorResult("slug is required")
	}

	var (
		mcpItem   *models.MCPServer
		skillItem *models.Skill
		err       error
	)
	if itemType == "mcp" {
		mcpItem, err = s.cfg.Store.GetMCPBySlug(ctx, slug)
		if err != nil {
			return toolErrorResult(fmt.Sprintf("mcp server %q not found: %v", slug, err))
		}
		if !mcpItem.Validated {
			return toolErrorResult(fmt.Sprintf("mcp server %q is not validated and cannot be installed", mcpItem.Slug))
		}
	} else {
		skillItem, err = s.cfg.Store.GetSkillBySlug(ctx, slug)
		if err != nil {
			return toolErrorResult(fmt.Sprintf("skill %q not found: %v", slug, err))
		}
		if !isAllowedSkillStatus(skillItem.ValidationStatus) {
			return toolErrorResult(fmt.Sprintf("skill %q refused: validation status is %q (pass or warn required)", skillItem.Slug, skillItem.ValidationStatus))
		}
	}

	adapters, err := s.cfg.Registry.ResolveTargets(args.Harnesses, scope, projectDir)
	if err != nil {
		return toolErrorResult(err.Error())
	}

	results := make([]models.ApplyResult, 0, len(adapters))
	appliedIDs := make([]string, 0, len(adapters))
	hasError := false

	instProjectPath := ""
	if scope == models.ScopeProject {
		instProjectPath = projectDir
	}

	var itemSlug string
	var itemHash string
	if itemType == "mcp" {
		itemSlug = mcpItem.Slug
		itemHash = computeMCPHash(*mcpItem)
	} else {
		itemSlug = skillItem.Slug
		itemHash = skillItem.SHA256
		if itemHash == "" {
			itemHash = models.ComputeSkillSHA256(skillItem.Content, skillItem.Files)
		}
	}

	for _, adapter := range adapters {
		var res models.ApplyResult
		var applyErr error
		if itemType == "mcp" {
			res, applyErr = s.cfg.Registry.ApplyMCP(adapter.ID(), *mcpItem, scope, projectDir)
		} else {
			res, applyErr = s.cfg.Registry.ApplySkill(adapter.ID(), *skillItem, scope, projectDir)
		}

		if applyErr != nil {
			hasError = true
			if res.Action == "" {
				res.Action = "error"
			}
			if res.Error == "" {
				res.Error = applyErr.Error()
			}
		} else if res.Action == "applied" {
			inst := &models.Installation{
				ItemType:      itemType,
				ItemSlug:      itemSlug,
				HarnessID:     adapter.ID(),
				Scope:         scope,
				ProjectPath:   instProjectPath,
				TargetPath:    res.TargetPath,
				InstalledHash: itemHash,
			}
			if recErr := s.cfg.Store.RecordInstallation(ctx, inst); recErr != nil {
				hasError = true
				res.Action = "error"
				res.Error = fmt.Sprintf("record installation: %v", recErr)
			} else {
				appliedIDs = append(appliedIDs, adapter.ID())
			}
		}
		results = append(results, res)
	}

	details := fmt.Sprintf("scope=%s harnesses=[%s] applied=%d", scope, strings.Join(appliedIDs, ","), len(appliedIDs))
	if auditErr := s.cfg.Store.AppendAudit(ctx, "mcp_install", itemType+":"+itemSlug, details); auditErr != nil {
		hasError = true
	}

	return toolJSONResult(results, hasError)
}

func (s *Server) toolDiscoverCapabilities(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Query string   `json:"query"`
		Types []string `json:"types"`
		Limit int      `json:"limit"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	query := strings.TrimSpace(args.Query)
	if query == "" {
		return toolErrorResult("query is required")
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 8
	}

	emb := s.embedder()
	vec, err := emb.Embed(ctx, query)
	if err != nil {
		return toolErrorResult(fmt.Sprintf("embed query: %v", err))
	}

	res, err := s.cfg.Store.SemanticSearch(ctx, vec, query, args.Types, limit)
	if err != nil {
		return toolErrorResult(err.Error())
	}
	res.Provider = emb.Provider()
	res.Model = emb.Model()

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

	return toolJSONResult(res, false)
}

func (s *Server) toolSearchRoles(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Query string `json:"query"`
		Tag   string `json:"tag"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	query := strings.TrimSpace(args.Query)
	tag := strings.TrimSpace(args.Tag)
	if query == "" {
		roles, err := s.cfg.Store.ListRoles(ctx, models.RoleFilter{Tag: tag})
		if err != nil {
			return toolErrorResult(err.Error())
		}
		return toolJSONResult(roles, false)
	}

	tagRoles, err := s.cfg.Store.ListRoles(ctx, models.RoleFilter{Tag: tag})
	if err != nil {
		return toolErrorResult(err.Error())
	}
	lexRoles, err := s.cfg.Store.ListRoles(ctx, models.RoleFilter{Query: query, Tag: tag})
	if err != nil {
		return toolErrorResult(err.Error())
	}

	hasEmbeddings := false
	bySlug := make(map[string]models.Role, len(tagRoles))
	for _, r := range tagRoles {
		bySlug[r.Slug] = r
		if len(r.Embedding) > 0 {
			hasEmbeddings = true
		}
	}
	if !hasEmbeddings || len(tagRoles) == 0 {
		return toolJSONResult(lexRoles, false)
	}

	lexSet := make(map[string]bool, len(lexRoles))
	for _, r := range lexRoles {
		lexSet[r.Slug] = true
	}

	qVec, err := s.embedder().Embed(ctx, query)
	if err != nil {
		return toolErrorResult(fmt.Sprintf("embed query: %v", err))
	}
	searchLimit := len(tagRoles)
	if searchLimit < 20 {
		searchLimit = 20
	}
	disc, err := s.cfg.Store.SemanticSearch(ctx, qVec, query, []string{"role"}, searchLimit)
	if err != nil {
		return toolErrorResult(err.Error())
	}

	out := make([]models.Role, 0, len(tagRoles))
	seen := make(map[string]bool, len(tagRoles))
	for _, hit := range disc.Roles {
		r, ok := bySlug[hit.Slug]
		if !ok {
			continue
		}
		if !lexSet[hit.Slug] && hit.Score < 0.10 {
			continue
		}
		seen[hit.Slug] = true
		out = append(out, r)
	}
	for _, r := range lexRoles {
		if !seen[r.Slug] {
			seen[r.Slug] = true
			out = append(out, r)
		}
	}
	return toolJSONResult(out, false)
}

func (s *Server) toolGetRole(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Slug string `json:"slug"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	slug := strings.TrimSpace(args.Slug)
	if slug == "" {
		return toolErrorResult("slug is required")
	}

	role, err := s.cfg.Store.GetRoleBySlug(ctx, slug)
	if err != nil {
		return toolErrorResult(fmt.Sprintf("role %q not found: %v", slug, err))
	}
	rels, err := s.cfg.Store.ListRelations(ctx, "role", role.Slug)
	if err != nil {
		return toolErrorResult(err.Error())
	}
	if rels == nil {
		rels = []models.MemoryRelation{}
	}

	resp := struct {
		Role      models.Role             `json:"role"`
		Relations []models.MemoryRelation `json:"relations"`
	}{
		Role:      *role,
		Relations: rels,
	}
	return toolJSONResult(resp, false)
}

func (s *Server) toolMemoryStore(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Slug        string   `json:"slug"`
		Title       string   `json:"title"`
		Content     string   `json:"content"`
		Summary     string   `json:"summary"`
		Kind        string   `json:"kind"`
		Scope       string   `json:"scope"`
		ProjectPath string   `json:"project_path"`
		RoleSlug    string   `json:"role_slug"`
		AgentID     string   `json:"agent_id"`
		Tags        []string `json:"tags"`
		Importance  *float64 `json:"importance"`
		Confidence  *float64 `json:"confidence"`
		Shareable   bool     `json:"shareable"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	title := strings.TrimSpace(args.Title)
	if title == "" {
		return toolErrorResult("title is required")
	}
	content := strings.TrimSpace(args.Content)
	if content == "" {
		return toolErrorResult("content is required")
	}

	slugSource := strings.TrimSpace(args.Slug)
	if slugSource == "" {
		slugSource = title
	}
	slug := models.NormalizeSlug(slugSource)
	if slug == "" {
		return toolErrorResult("slug (or alphanumeric title) is required")
	}

	kind := models.MemoryKind(strings.ToLower(strings.TrimSpace(args.Kind)))
	if kind != "" && !isValidMemoryKind(kind) {
		return toolErrorResult(fmt.Sprintf("invalid memory kind %q", args.Kind))
	}
	if kind == "" {
		kind = models.MemoryContext
	}

	scope := models.MemoryScope(strings.ToLower(strings.TrimSpace(args.Scope)))
	if scope != "" && !isValidMemoryScope(scope) {
		return toolErrorResult(fmt.Sprintf("invalid memory scope %q", args.Scope))
	}

	importance := 0.5
	if args.Importance != nil {
		importance = clampUnit(*args.Importance)
	}
	confidence := 1.0
	if args.Confidence != nil {
		confidence = clampUnit(*args.Confidence)
	}

	mem := models.Memory{
		Slug:        slug,
		Title:       title,
		Content:     content,
		Summary:     strings.TrimSpace(args.Summary),
		Kind:        kind,
		Scope:       scope,
		ProjectPath: strings.TrimSpace(args.ProjectPath),
		RoleSlug:    models.NormalizeSlug(args.RoleSlug),
		AgentID:     strings.TrimSpace(args.AgentID),
		Tags:        args.Tags,
		Importance:  importance,
		Confidence:  confidence,
		Shareable:   args.Shareable,
	}

	emb := s.embedder()
	vec, err := emb.Embed(ctx, embeddings.TextForMemory(mem))
	if err != nil {
		return toolErrorResult(fmt.Sprintf("embed memory: %v", err))
	}
	mem.Embedding = vec
	mem.EmbeddingModel = emb.Model()

	if err := s.cfg.Store.UpsertMemory(ctx, &mem); err != nil {
		return toolErrorResult(err.Error())
	}

	details := fmt.Sprintf("kind=%s scope=%s", mem.Kind, mem.Scope)
	if err := s.cfg.Store.AppendAudit(ctx, "memory_store", "memory:"+mem.Slug, details); err != nil {
		return toolErrorResult(fmt.Sprintf("append audit: %v", err))
	}

	return toolJSONResult(mem, false)
}

func (s *Server) toolMemorySearch(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Query       string `json:"query"`
		Kind        string `json:"kind"`
		Scope       string `json:"scope"`
		ProjectPath string `json:"project_path"`
		RoleSlug    string `json:"role_slug"`
		Tag         string `json:"tag"`
		Limit       int    `json:"limit"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	kind := models.MemoryKind(strings.ToLower(strings.TrimSpace(args.Kind)))
	if kind != "" && !isValidMemoryKind(kind) {
		return toolErrorResult(fmt.Sprintf("invalid memory kind %q", args.Kind))
	}
	scope := models.MemoryScope(strings.ToLower(strings.TrimSpace(args.Scope)))
	if scope != "" && !isValidMemoryScope(scope) {
		return toolErrorResult(fmt.Sprintf("invalid memory scope %q", args.Scope))
	}

	limit := args.Limit
	if limit <= 0 {
		limit = 10
	}

	filter := models.MemoryFilter{
		Kind:        kind,
		Scope:       scope,
		ProjectPath: strings.TrimSpace(args.ProjectPath),
		RoleSlug:    models.NormalizeSlug(args.RoleSlug),
		Tag:         strings.TrimSpace(args.Tag),
	}

	query := strings.TrimSpace(args.Query)
	var matched []models.Memory
	if query == "" {
		filter.Limit = limit
		var err error
		matched, err = s.cfg.Store.ListMemories(ctx, filter)
		if err != nil {
			return toolErrorResult(err.Error())
		}
	} else {
		filtered, err := s.cfg.Store.ListMemories(ctx, filter)
		if err != nil {
			return toolErrorResult(err.Error())
		}
		if len(filtered) == 0 {
			return toolJSONResult([]models.Memory{}, false)
		}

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

		vec, err := s.embedder().Embed(ctx, query)
		if err != nil {
			return toolErrorResult(fmt.Sprintf("embed query: %v", err))
		}
		disc, err := s.cfg.Store.SemanticSearch(ctx, vec, query, []string{"memory"}, searchLimit)
		if err != nil {
			return toolErrorResult(err.Error())
		}

		capHint := limit
		if len(filtered) < capHint {
			capHint = len(filtered)
		}
		matched = make([]models.Memory, 0, capHint)
		for _, hit := range disc.Memories {
			mem, ok := bySlug[hit.Slug]
			if !ok {
				continue
			}
			matched = append(matched, mem)
			if len(matched) >= limit {
				break
			}
		}
	}

	for i := range matched {
		if err := s.cfg.Store.TouchMemoryAccess(ctx, matched[i].Slug); err != nil {
			return toolErrorResult(fmt.Sprintf("touch memory access %q: %v", matched[i].Slug, err))
		}
		matched[i].AccessCount++
	}

	return toolJSONResult(matched, false)
}

func (s *Server) toolMemoryLink(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		FromType string   `json:"from_type"`
		FromSlug string   `json:"from_slug"`
		Relation string   `json:"relation"`
		ToType   string   `json:"to_type"`
		ToSlug   string   `json:"to_slug"`
		Weight   *float64 `json:"weight"`
		Note     string   `json:"note"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	weight := 1.0
	if args.Weight != nil {
		weight = *args.Weight
	}

	rel := models.MemoryRelation{
		FromType: args.FromType,
		FromSlug: args.FromSlug,
		Relation: args.Relation,
		ToType:   args.ToType,
		ToSlug:   args.ToSlug,
		Weight:   weight,
		Note:     strings.TrimSpace(args.Note),
	}
	if err := s.cfg.Store.AddRelation(ctx, &rel); err != nil {
		return toolErrorResult(err.Error())
	}

	target := fmt.Sprintf("%s:%s->%s:%s", rel.FromType, rel.FromSlug, rel.ToType, rel.ToSlug)
	details := fmt.Sprintf("relation=%s weight=%.2f", rel.Relation, rel.Weight)
	if err := s.cfg.Store.AppendAudit(ctx, "memory_link", target, details); err != nil {
		return toolErrorResult(fmt.Sprintf("append audit: %v", err))
	}

	return toolJSONResult(rel, false)
}

func (s *Server) toolMemoryDelete(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Slug string `json:"slug"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	slug := strings.TrimSpace(args.Slug)
	if slug == "" {
		return toolErrorResult("slug is required")
	}
	normSlug := models.NormalizeSlug(slug)
	if err := s.cfg.Store.DeleteMemory(ctx, slug); err != nil {
		return toolErrorResult(fmt.Sprintf("delete memory %q: %v", slug, err))
	}
	if err := s.cfg.Store.AppendAudit(ctx, "memory_delete", "memory:"+normSlug, ""); err != nil {
		return toolErrorResult(fmt.Sprintf("append audit: %v", err))
	}

	return toolJSONResult(map[string]any{
		"deleted": true,
		"slug":    normSlug,
	}, false)
}

func (s *Server) toolBootstrapAgentContext(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		ProjectPath string `json:"project_path"`
		Task        string `json:"task"`
		RoleSlug    string `json:"role_slug"`
		Limit       int    `json:"limit"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	boot, err := s.buildBootstrapContext(ctx, args.ProjectPath, args.Task, args.RoleSlug, args.Limit)
	if err != nil {
		return toolErrorResult(err.Error())
	}
	return toolJSONResult(boot, false)
}

func (s *Server) toolImportSkillFromSource(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	var args struct {
		Source        string   `json:"source"`
		SkillFilter   string   `json:"skill_filter"`
		ScanOnly      bool     `json:"scan_only"`
		SkipAgentScan bool     `json:"skip_agent_scan"`
		AgentScanner  string   `json:"agent_scanner"`
		AllowUnsafe   bool     `json:"allow_unsafe"`
		Shareable     *bool    `json:"shareable"`
		Tags          []string `json:"tags"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	source := strings.TrimSpace(args.Source)
	if source == "" {
		return toolErrorResult("source is required")
	}

	shareable := true
	if args.Shareable != nil {
		shareable = *args.Shareable
	}

	imp := s.skillImporter()
	if !args.ScanOnly && imp.Store == nil && s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}

	res, err := imp.Import(ctx, skillimport.ImportOptions{
		Source:        source,
		SkillFilter:   args.SkillFilter,
		ScanOnly:      args.ScanOnly,
		SkipAgentScan: args.SkipAgentScan,
		AgentScanner:  args.AgentScanner,
		AllowUnsafe:   args.AllowUnsafe,
		Shareable:     &shareable,
		Tags:          args.Tags,
	})
	if err != nil {
		return toolErrorResult(err.Error())
	}
	return toolJSONResult(res, len(res.Errors) > 0)
}

func (s *Server) toolDiscoverOrcaWorkspaces(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	var args struct {
		ProjectFilter   string `json:"project_filter"`
		LocalOnly       bool   `json:"local_only"`
		IncludeArchived bool   `json:"include_archived"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}

	disc, err := s.orcaClient().Discover(ctx, orca.DiscoverOptions{
		ProjectFilter:   args.ProjectFilter,
		LocalOnly:       args.LocalOnly,
		IncludeArchived: args.IncludeArchived,
	})
	if err != nil {
		return toolErrorResult(err.Error())
	}
	return toolJSONResult(disc, false)
}

func (s *Server) toolConfigureOrcaWorkspace(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var req models.OrcaConfigureRequest
	if err := json.Unmarshal(rawArgs, &req); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}
	if strings.TrimSpace(req.Workspace) == "" {
		return toolErrorResult("workspace is required")
	}

	res, err := orca.ConfigureWorkspace(ctx, s.cfg.Store, s.cfg.Registry, s.orcaClient(), req)
	if err != nil {
		return toolErrorResult(err.Error())
	}
	return toolJSONResult(res, len(res.Errors) > 0)
}

func (s *Server) toolDiscoverLANPeers(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	var args struct {
		Probe     bool `json:"probe"`
		TimeoutMs int  `json:"timeout_ms"`
		Sync      bool `json:"sync"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}
	timeout := 1500 * time.Millisecond
	if args.TimeoutMs > 0 {
		ms := args.TimeoutMs
		if ms < 100 {
			ms = 100
		}
		if ms > 5000 {
			ms = 5000
		}
		timeout = time.Duration(ms) * time.Millisecond
	}

	var status models.MeshStatus
	switch {
	case s.cfg.Discovery != nil:
		if args.Probe {
			_, _ = s.cfg.Discovery.Scan(ctx, timeout)
		}
		if s.cfg.AutoSync != nil {
			status = s.cfg.AutoSync.Status(ctx)
		} else {
			status = s.cfg.Discovery.Status()
			network.AnnotateSavedPeers(ctx, s.cfg.Store, &status)
		}
	case args.Probe:
		peers, err := network.DiscoverOnce(ctx, network.DiscoveryConfig{}, timeout)
		if err != nil {
			return toolErrorResult(fmt.Sprintf("lan discovery failed: %v", err))
		}
		status = models.MeshStatus{
			Enabled:         true,
			DiscoveryPort:   network.DefaultDiscoveryPort,
			MulticastGroup:  network.DefaultMulticastGroup,
			DiscoveredPeers: peers,
		}
		network.AnnotateSavedPeers(ctx, s.cfg.Store, &status)
	default:
		status = models.MeshStatus{
			Enabled:         false,
			DiscoveredPeers: []models.DiscoveredPeer{},
		}
	}

	resp := map[string]any{
		"mesh": status,
	}
	if args.Sync {
		if s.cfg.Store == nil {
			return toolErrorResult("store is not configured for sync")
		}
		var syncRes models.MeshSyncResult
		if s.cfg.AutoSync != nil {
			syncRes = s.cfg.AutoSync.SyncNow(ctx)
		} else {
			mgr := network.NewAutoSyncManager(network.AutoSyncConfig{
				Store:          s.cfg.Store,
				Embedder:       s.embedder(),
				Discovery:      s.cfg.Discovery,
				SyncDiscovered: s.cfg.Discovery != nil,
				SyncSavedAuto:  true,
			})
			syncRes = mgr.SyncNow(ctx)
		}
		resp["mesh_sync"] = syncRes
	}
	return toolJSONResult(resp, false)
}

func (s *Server) toolCheckMCPDependencies(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Slug string `json:"slug"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}
	slug := strings.TrimSpace(args.Slug)
	if slug == "" {
		return toolErrorResult("slug is required")
	}
	m, err := s.cfg.Store.GetMCPBySlug(ctx, slug)
	if err != nil {
		return toolErrorResult(fmt.Sprintf("mcp server %q not found: %v", slug, err))
	}
	return toolJSONResult(s.depsRunner().CheckMCP(ctx, *m), false)
}

func (s *Server) toolInstallMCPDependencies(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Slug            string   `json:"slug"`
		DryRun          *bool    `json:"dry_run"`
		Names           []string `json:"names"`
		IncludeOptional bool     `json:"include_optional"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}
	slug := strings.TrimSpace(args.Slug)
	if slug == "" {
		return toolErrorResult("slug is required")
	}
	m, err := s.cfg.Store.GetMCPBySlug(ctx, slug)
	if err != nil {
		return toolErrorResult(fmt.Sprintf("mcp server %q not found: %v", slug, err))
	}
	dryRun := true
	if args.DryRun != nil {
		dryRun = *args.DryRun
	}
	report := s.depsRunner().InstallMCP(ctx, *m, deps.InstallOptions{
		DryRun:          dryRun,
		Names:           args.Names,
		IncludeOptional: args.IncludeOptional,
	})
	if !dryRun {
		_ = s.cfg.Store.AppendAudit(
			ctx,
			"mcp_deps_install",
			m.Slug,
			fmt.Sprintf("all_satisfied=%t results=%d", report.AllSatisfied, len(report.Results)),
		)
	}
	return toolJSONResult(report, len(report.Errors) > 0)
}

func (s *Server) toolSearchAntigravityPlugins(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Query string `json:"query"`
		Tag   string `json:"tag"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}
	plugs, err := s.listSafeValidatedPlugins(ctx, models.PluginFilter{
		Query:         args.Query,
		Tag:           args.Tag,
		ValidatedOnly: true,
	})
	if err != nil {
		return toolErrorResult(err.Error())
	}
	return toolJSONResult(plugs, false)
}

func (s *Server) toolGetAntigravityPlugin(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Slug string `json:"slug"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}
	slug := strings.TrimSpace(args.Slug)
	if slug == "" {
		return toolErrorResult("slug is required")
	}
	p, err := s.cfg.Store.GetPluginBySlug(ctx, slug)
	if err != nil {
		return toolErrorResult(fmt.Sprintf("plugin %q not found: %v", slug, err))
	}
	if !isAllowedSkillStatus(p.ValidationStatus) {
		return toolErrorResult(fmt.Sprintf("plugin %q refused: validation status is %q (pass or warn required)", p.Slug, p.ValidationStatus))
	}
	return toolJSONResult(plugins.RedactPluginForSharing(*p), false)
}

func (s *Server) toolDiscoverInstalledPlugins(rawArgs json.RawMessage) CallToolResult {
	var args struct {
		ProjectDir     string `json:"project_dir"`
		IncludeBuiltin bool   `json:"include_builtin"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}
	projectDir := strings.TrimSpace(args.ProjectDir)
	if projectDir == "" {
		projectDir = strings.TrimSpace(s.cfg.DefaultProjectDir)
	}
	installed, err := plugins.DiscoverInstalled(s.cfg.Registry.Env(), projectDir, args.IncludeBuiltin)
	if err != nil {
		return toolErrorResult(err.Error())
	}
	if installed == nil {
		installed = []models.InstalledAntigravityPlugin{}
	}
	return toolJSONResult(installed, false)
}

func (s *Server) toolInstallAntigravityPlugin(ctx context.Context, rawArgs json.RawMessage) CallToolResult {
	if s.cfg.Store == nil {
		return toolErrorResult("store is not configured")
	}
	var args struct {
		Slug       string `json:"slug"`
		Scope      string `json:"scope"`
		ProjectDir string `json:"project_dir"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult(fmt.Sprintf("invalid arguments: %v", err))
	}
	slug := strings.TrimSpace(args.Slug)
	if slug == "" {
		return toolErrorResult("slug is required")
	}
	scope := models.Scope(strings.ToLower(strings.TrimSpace(args.Scope)))
	if scope != models.ScopeGlobal && scope != models.ScopeProject {
		return toolErrorResult(fmt.Sprintf("invalid scope %q: must be 'global' or 'project'", args.Scope))
	}
	projectDir := strings.TrimSpace(args.ProjectDir)
	if projectDir == "" && scope == models.ScopeProject {
		projectDir = strings.TrimSpace(s.cfg.DefaultProjectDir)
	}
	if scope == models.ScopeProject && projectDir == "" {
		return toolErrorResult("project_dir is required for project scope")
	}

	p, err := s.cfg.Store.GetPluginBySlug(ctx, slug)
	if err != nil {
		return toolErrorResult(fmt.Sprintf("plugin %q not found: %v", slug, err))
	}
	if !isAllowedSkillStatus(p.ValidationStatus) {
		return toolErrorResult(fmt.Sprintf("plugin %q refused: validation status is %q (pass or warn required)", p.Slug, p.ValidationStatus))
	}

	res, applyErr := plugins.InstallPlugin(s.cfg.Registry.Env(), *p, scope, projectDir)
	if applyErr != nil {
		return toolErrorResult(applyErr.Error())
	}

	instProjectPath := ""
	if scope == models.ScopeProject {
		instProjectPath = projectDir
	}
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
	if recErr := s.cfg.Store.RecordInstallation(ctx, inst); recErr != nil {
		res.Action = "error"
		res.Error = fmt.Sprintf("record installation: %v", recErr)
		return toolJSONResult(res, true)
	}
	_ = s.cfg.Store.AppendAudit(ctx, "plugin_install", p.Slug, fmt.Sprintf("scope=%s target=%s", scope, res.TargetPath))
	return toolJSONResult(res, false)
}

func (s *Server) buildBootstrapContext(ctx context.Context, rawProjectPath, rawTask, rawRoleSlug string, limit int) (models.BootstrapContext, error) {
	projectPath := s.resolveProjectDir(rawProjectPath)
	task := strings.TrimSpace(rawTask)
	roleSlug := strings.TrimSpace(rawRoleSlug)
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
		queryVec, err = s.embedder().Embed(ctx, embedText)
		if err != nil {
			return models.BootstrapContext{}, fmt.Errorf("embed bootstrap context: %w", err)
		}
	}

	boot, err := s.cfg.Store.BootstrapContext(ctx, projectPath, task, queryVec, roleSlug, detectedHarnesses, limit)
	if err != nil {
		return models.BootstrapContext{}, err
	}
	for i := range boot.ValidatedMCPs {
		boot.ValidatedMCPs[i] = validator.RedactMCPForSharing(boot.ValidatedMCPs[i])
	}
	for i := range boot.ValidatedPlugins {
		boot.ValidatedPlugins[i] = plugins.RedactPluginForSharing(boot.ValidatedPlugins[i])
	}
	return boot, nil
}

func (s *Server) resolveProjectDir(raw string) string {
	dir := strings.TrimSpace(raw)
	if dir == "" {
		dir = strings.TrimSpace(s.cfg.DefaultProjectDir)
	}
	if dir == "" {
		dir = "."
	}
	return dir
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

func (s *Server) listRedactedValidatedMCPs(ctx context.Context, filter models.MCPFilter) ([]models.MCPServer, error) {
	filter.ValidatedOnly = true
	raw, err := s.cfg.Store.ListMCPs(ctx, filter)
	if err != nil {
		return nil, err
	}
	out := make([]models.MCPServer, 0, len(raw))
	for _, m := range raw {
		if !m.Validated {
			continue
		}
		out = append(out, validator.RedactMCPForSharing(m))
	}
	return out, nil
}

func (s *Server) listSafeValidatedSkills(ctx context.Context, filter models.SkillFilter) ([]models.Skill, error) {
	filter.ValidatedOnly = true
	raw, err := s.cfg.Store.ListSkills(ctx, filter)
	if err != nil {
		return nil, err
	}
	out := make([]models.Skill, 0, len(raw))
	for _, sk := range raw {
		if !isAllowedSkillStatus(sk.ValidationStatus) {
			continue
		}
		out = append(out, sk)
	}
	return out, nil
}

func (s *Server) listSafeValidatedPlugins(ctx context.Context, filter models.PluginFilter) ([]models.AntigravityPlugin, error) {
	filter.ValidatedOnly = true
	raw, err := s.cfg.Store.ListPlugins(ctx, filter)
	if err != nil {
		return nil, err
	}
	out := make([]models.AntigravityPlugin, 0, len(raw))
	for _, p := range raw {
		if !isAllowedSkillStatus(p.ValidationStatus) {
			continue
		}
		out = append(out, plugins.RedactPluginForSharing(p))
	}
	return out, nil
}

func isAllowedSkillStatus(status models.ValidationStatus) bool {
	return status != models.StatusFail &&
		status != models.StatusPending &&
		(status == models.StatusPass || status == models.StatusWarn)
}

func decodeOptionalParams(raw json.RawMessage, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if trimmed[0] != '{' {
		return errors.New("params must be a JSON object")
	}
	return json.Unmarshal(trimmed, dst)
}

func decodeRequiredParams(raw json.RawMessage, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("params must be a JSON object")
	}
	return json.Unmarshal(trimmed, dst)
}

func toolJSONResult(v any, isError bool) CallToolResult {
	b, err := marshalJSONPrettyNoEscape(v)
	if err != nil {
		return toolErrorResult(fmt.Sprintf("failed to encode tool result: %v", err))
	}
	return CallToolResult{
		Content: []ToolContent{{Type: "text", Text: string(b)}},
		IsError: isError,
	}
}

func toolErrorResult(msg string) CallToolResult {
	return CallToolResult{
		Content: []ToolContent{{Type: "text", Text: msg}},
		IsError: true,
	}
}

func computeMCPHash(m models.MCPServer) string {
	redacted := validator.RedactMCPForSharing(m)
	redacted.ID = ""
	redacted.Validation = nil
	redacted.CreatedAt = time.Time{}
	redacted.UpdatedAt = time.Time{}
	b, err := marshalJSONNoEscape(redacted)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func marshalJSONNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func marshalJSONPrettyNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func writeJSONRPCStatus(w http.ResponseWriter, status int, resp rpcResponse) {
	b, err := marshalJSONNoEscape(resp)
	if err != nil {
		http.Error(w, "internal json error", http.StatusInternalServerError)
		return
	}
	writeRawJSONStatus(w, status, b)
}

func writeRawJSONStatus(w http.ResponseWriter, status int, payload []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}
