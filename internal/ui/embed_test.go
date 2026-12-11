package ui_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zer0touch/mcp-pita/internal/ui"
)

func TestHandlerServesEmbeddedAssets(t *testing.T) {
	t.Parallel()

	h := ui.Handler()
	pngMagic := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

	tests := []struct {
		name        string
		method      string
		path        string
		wantCode    int
		wantType    string
		wantContain string
		wantPrefix  []byte
	}{
		{
			name:        "root index",
			method:      http.MethodGet,
			path:        "/",
			wantCode:    http.StatusOK,
			wantType:    "text/html",
			wantContain: "MCP PITA",
		},
		{
			name:        "explicit index.html",
			method:      http.MethodGet,
			path:        "/index.html",
			wantCode:    http.StatusOK,
			wantType:    "text/html",
			wantContain: "Because MCP is a Pain In The Ass",
		},
		{
			name:        "styles.css",
			method:      http.MethodGet,
			path:        "/styles.css",
			wantCode:    http.StatusOK,
			wantType:    "text/css",
			wantContain: "backdrop-filter",
		},
		{
			name:        "app.js",
			method:      http.MethodGet,
			path:        "/app.js",
			wantCode:    http.StatusOK,
			wantType:    "javascript",
			wantContain: "escapeHtml",
		},
		{
			name:       "icon.png",
			method:     http.MethodGet,
			path:       "/icon.png",
			wantCode:   http.StatusOK,
			wantType:   "image/png",
			wantPrefix: pngMagic,
		},
		{
			name:        "favicon.svg",
			method:      http.MethodGet,
			path:        "/favicon.svg",
			wantCode:    http.StatusOK,
			wantType:    "image/svg+xml",
			wantContain: "<svg",
		},
		{
			name:        "spa route fallback",
			method:      http.MethodGet,
			path:        "/skills/my-skill",
			wantCode:    http.StatusOK,
			wantType:    "text/html",
			wantContain: "MCP PITA",
		},
		{
			name:        "spa roles route fallback",
			method:      http.MethodGet,
			path:        "/roles",
			wantCode:    http.StatusOK,
			wantType:    "text/html",
			wantContain: `data-nav="roles"`,
		},
		{
			name:        "spa memories route fallback",
			method:      http.MethodGet,
			path:        "/memories",
			wantCode:    http.StatusOK,
			wantType:    "text/html",
			wantContain: `data-nav="memories"`,
		},
		{
			name:        "spa orca route fallback",
			method:      http.MethodGet,
			path:        "/orca",
			wantCode:    http.StatusOK,
			wantType:    "text/html",
			wantContain: `data-nav="orca"`,
		},
		{
			name:        "spa plugins route fallback",
			method:      http.MethodGet,
			path:        "/plugins",
			wantCode:    http.StatusOK,
			wantType:    "text/html",
			wantContain: `data-nav="plugins"`,
		},
		{
			name:        "app.js includes plugins view and deps modal",
			method:      http.MethodGet,
			path:        "/app.js",
			wantCode:    http.StatusOK,
			wantType:    "javascript",
			wantContain: "openMCPDepsModal",
		},
		{
			name:     "api route not masked by spa fallback",
			method:   http.MethodGet,
			path:     "/api/v1/unknown",
			wantCode: http.StatusNotFound,
		},
		{
			name:     "mcp route not masked by spa fallback",
			method:   http.MethodGet,
			path:     "/mcp",
			wantCode: http.StatusNotFound,
		},
		{
			name:     "missing static script returns 404",
			method:   http.MethodGet,
			path:     "/missing.js",
			wantCode: http.StatusNotFound,
		},
		{
			name:     "head root",
			method:   http.MethodHead,
			path:     "/",
			wantCode: http.StatusOK,
			wantType: "text/html",
		},
		{
			name:     "post disallowed",
			method:   http.MethodPost,
			path:     "/",
			wantCode: http.StatusMethodNotAllowed,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(tc.method, tc.path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("%s %s: status = %d, want %d (body=%q)", tc.method, tc.path, rec.Code, tc.wantCode, rec.Body.String())
			}

			if tc.wantType != "" {
				ct := rec.Header().Get("Content-Type")
				if !strings.Contains(ct, tc.wantType) {
					t.Fatalf("%s %s: Content-Type = %q, want substring %q", tc.method, tc.path, ct, tc.wantType)
				}
			}

			body := rec.Body.Bytes()
			if tc.wantContain != "" && !strings.Contains(string(body), tc.wantContain) {
				t.Fatalf("%s %s: body missing %q", tc.method, tc.path, tc.wantContain)
			}

			if len(tc.wantPrefix) > 0 && !bytes.HasPrefix(body, tc.wantPrefix) {
				t.Fatalf("%s %s: body prefix = %x, want %x", tc.method, tc.path, body[:min(len(body), len(tc.wantPrefix))], tc.wantPrefix)
			}

			if tc.method == http.MethodHead && len(body) != 0 {
				t.Fatalf("HEAD %s: expected empty body, got %d bytes", tc.path, len(body))
			}
		})
	}
}

func TestV2AssetsContainRequiredFeatures(t *testing.T) {
	t.Parallel()

	h := ui.Handler()

	fetch := func(path string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: status = %d, want 200", path, rec.Code)
		}
		return rec.Body.String()
	}

	indexHTML := fetch("/index.html")
	for _, want := range []string{
		`data-nav="roles"`,
		`data-nav="memories"`,
		`id="db-driver-badge"`,
		`id="scanner-status-badge"`,
		"SurrealDB",
		"libghostty",
	} {
		if !strings.Contains(indexHTML, want) {
			t.Fatalf("index.html missing %q", want)
		}
	}

	stylesCSS := fetch("/styles.css")
	for _, want := range []string{
		".ghostty-terminal-card",
		".ghostty-iframe",
		".dual-scan-grid",
		".stats-grid-4",
	} {
		if !strings.Contains(stylesCSS, want) {
			t.Fatalf("styles.css missing %q", want)
		}
	}

	appJS := fetch("/app.js")
	for _, want := range []string{
		"/api/v1/scanner/agents",
		"/api/v1/roles",
		"/api/v1/memories",
		"/api/v1/memories/search",
		"/api/v1/relations",
		"/api/v1/discover",
		"/api/v1/bootstrap",
		"skip_agent_scan",
		`sandbox=""`,
		"sanitizeGhosttyHtml",
		"discover_capabilities",
		"bootstrap_agent_context",
		"search_roles",
		"memory_store",
		"memory_search",
		"memory_link",
	} {
		if !strings.Contains(appJS, want) {
			t.Fatalf("app.js missing %q", want)
		}
	}
}

func TestV3AssetsContainRequiredFeatures(t *testing.T) {
	t.Parallel()

	h := ui.Handler()

	fetch := func(path string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: status = %d, want 200", path, rec.Code)
		}
		return rec.Body.String()
	}

	indexHTML := fetch("/index.html")
	for _, want := range []string{
		`data-nav="orca"`,
		`<span class="rail-text">Orca</span>`,
		`data-nav="plugins"`,
		`<span class="rail-text">Plugins</span>`,
	} {
		if !strings.Contains(indexHTML, want) {
			t.Fatalf("index.html missing %q", want)
		}
	}

	stylesCSS := fetch("/styles.css")
	for _, want := range []string{
		".stats-grid-6",
		".orca-projects-strip",
		".orca-workspace-card",
		".import-result-card",
		".dep-row",
		".plugin-comp-row",
		"repeat(10,",
	} {
		if !strings.Contains(stylesCSS, want) {
			t.Fatalf("styles.css missing %q", want)
		}
	}

	appJS := fetch("/app.js")
	for _, want := range []string{
		"Import from GitHub / npx",
		"/api/v1/skills/import",
		"/api/v1/orca/discover",
		"/api/v1/orca/workspaces/configure",
		"/api/v1/plugins",
		"/api/v1/system/deps-env",
		`id: "orca"`,
		"~/.orca/mcp.json",
		".orca/mcp.json",
		`"orca"`,
		"Inspect Ghostty Transcript",
		"allow_unsafe",
		"scan_only",
		"skill_filter",
		"include_workspace_agent",
		"import_skill_from_source",
		"discover_orca_workspaces",
		"configure_orca_workspace",
		"Frontier Agent Harnesses",
		"/api/v1/network/share-all",
		"share-all-btn",
		"Share All Validated Items",
		"mcps_skipped",
		"sync share-all",
		"check_mcp_dependencies",
		"search_antigravity_plugins",
		"openMCPDepsModal",
		"install_deps",
	} {
		if !strings.Contains(appJS, want) {
			t.Fatalf("app.js missing %q", want)
		}
	}

	for _, unwanted := range []string{
		"Across 12 Harnesses",
		"Inspect 12 Harnesses",
		"12 Frontier Agent Harnesses",
	} {
		if strings.Contains(appJS, unwanted) {
			t.Fatalf("app.js still contains stale harness count %q", unwanted)
		}
	}
}
