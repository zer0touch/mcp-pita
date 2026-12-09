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
