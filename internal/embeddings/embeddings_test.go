package embeddings

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zer0touch/mcp-pita/internal/models"
)

func l2Norm(v []float32) float64 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum)
}

func TestNormalizeAndCosineSimilarity(t *testing.T) {
	in := []float32{3, 4}
	norm := Normalize(in)
	if len(norm) != 2 || math.Abs(float64(norm[0])-0.6) > 1e-5 || math.Abs(float64(norm[1])-0.8) > 1e-5 {
		t.Fatalf("Normalize([3,4]) = %v, want [0.6, 0.8]", norm)
	}
	// Must not mutate input slice.
	if in[0] != 3 || in[1] != 4 {
		t.Fatalf("Normalize mutated input slice: %v", in)
	}

	if got := Normalize(nil); got != nil {
		t.Fatalf("Normalize(nil) = %v, want nil", got)
	}
	if got := Normalize([]float32{}); len(got) != 0 {
		t.Fatalf("Normalize([]) = %v, want empty", got)
	}
	zero := Normalize([]float32{0, 0, 0})
	if len(zero) != 3 || zero[0] != 0 || zero[1] != 0 || zero[2] != 0 {
		t.Fatalf("Normalize([0,0,0]) = %v, want [0,0,0]", zero)
	}

	if sim := CosineSimilarity([]float32{1, 0}, []float32{1, 0}); math.Abs(sim-1.0) > 1e-6 {
		t.Fatalf("identical CosineSimilarity = %v, want 1.0", sim)
	}
	if sim := CosineSimilarity([]float32{1, 0}, []float32{-1, 0}); math.Abs(sim-(-1.0)) > 1e-6 {
		t.Fatalf("opposite CosineSimilarity = %v, want -1.0", sim)
	}
	if sim := CosineSimilarity([]float32{1, 0}, []float32{0, 1}); math.Abs(sim) > 1e-6 {
		t.Fatalf("orthogonal CosineSimilarity = %v, want 0.0", sim)
	}
	if sim := CosineSimilarity([]float32{1, 0}, []float32{1}); sim != 0 {
		t.Fatalf("mismatched length CosineSimilarity = %v, want 0", sim)
	}
	if sim := CosineSimilarity(nil, nil); sim != 0 {
		t.Fatalf("nil CosineSimilarity = %v, want 0", sim)
	}
	if sim := CosineSimilarity([]float32{0, 0}, []float32{1, 0}); sim != 0 {
		t.Fatalf("zero vector CosineSimilarity = %v, want 0", sim)
	}
}

func TestLocalEmbedder_PropertiesAndDeterminism(t *testing.T) {
	emb := NewLocalEmbedder(0)
	if emb.Provider() != "local" {
		t.Fatalf("Provider() = %q, want %q", emb.Provider(), "local")
	}
	if emb.Model() != "mcp-pita-hash-384-v1" {
		t.Fatalf("Model() = %q, want %q", emb.Model(), "mcp-pita-hash-384-v1")
	}
	if emb.Dimensions() != DefaultDimensions {
		t.Fatalf("Dimensions() = %d, want %d", emb.Dimensions(), DefaultDimensions)
	}

	ctx := context.Background()
	text := "PostgreSQL MCP server for relational SQL query execution"
	first, err := emb.Embed(ctx, text)
	if err != nil {
		t.Fatalf("Embed failed: %v", err)
	}
	if len(first) != DefaultDimensions {
		t.Fatalf("len(vec) = %d, want %d", len(first), DefaultDimensions)
	}
	if norm := l2Norm(first); math.Abs(norm-1.0) > 1e-4 {
		t.Fatalf("L2 norm = %v, want ~1.0", norm)
	}

	for i := 0; i < 10; i++ {
		again, err := emb.Embed(ctx, text)
		if err != nil {
			t.Fatalf("Embed iteration %d failed: %v", i, err)
		}
		for j := range first {
			if again[j] != first[j] {
				t.Fatalf("non-deterministic output at index %d: %v != %v", j, again[j], first[j])
			}
		}
	}

	emptyVec, err := emb.Embed(ctx, "   --- ...   ")
	if err != nil {
		t.Fatalf("Embed empty punctuation failed: %v", err)
	}
	if len(emptyVec) != DefaultDimensions || l2Norm(emptyVec) != 0 {
		t.Fatalf("expected zero vector of len %d for punctuation-only input", DefaultDimensions)
	}

	batch, err := emb.EmbedBatch(ctx, []string{text, "another query"})
	if err != nil {
		t.Fatalf("EmbedBatch failed: %v", err)
	}
	if len(batch) != 2 {
		t.Fatalf("len(batch) = %d, want 2", len(batch))
	}
	if sim := CosineSimilarity(first, batch[0]); math.Abs(sim-1.0) > 1e-6 {
		t.Fatalf("batch[0] mismatch with single Embed, cosine=%v", sim)
	}

	emptyBatch, err := emb.EmbedBatch(ctx, nil)
	if err != nil || len(emptyBatch) != 0 {
		t.Fatalf("EmbedBatch(nil) = (%v, %v), want empty slice and nil err", emptyBatch, err)
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := emb.Embed(canceled, text); err == nil {
		t.Fatal("expected error for canceled context on Embed")
	}
	if _, err := emb.EmbedBatch(canceled, []string{text}); err == nil {
		t.Fatal("expected error for canceled context on EmbedBatch")
	}
}

func TestLocalEmbedder_TokenizationAndSemanticSimilarity(t *testing.T) {
	emb := NewLocalEmbedder(DefaultDimensions)
	ctx := context.Background()

	// CamelCase, PascalCase, snake_case, kebab-case tokenization.
	vCamel, err := emb.Embed(ctx, "getUserID oauthTokenValidator")
	if err != nil {
		t.Fatal(err)
	}
	vSnake, err := emb.Embed(ctx, "get_user_id oauth-token-validator")
	if err != nil {
		t.Fatal(err)
	}
	vUnrelated, err := emb.Embed(ctx, "css color picker palette")
	if err != nil {
		t.Fatal(err)
	}
	if simSame := CosineSimilarity(vCamel, vSnake); simSame < 0.85 {
		t.Fatalf("camelCase vs snake_case similarity = %v, want >= 0.85", simSame)
	}
	if simDiff := CosineSimilarity(vCamel, vUnrelated); CosineSimilarity(vCamel, vSnake) <= simDiff+0.4 {
		t.Fatalf("camelCase vs unrelated similarity too close: same=%v diff=%v", CosineSimilarity(vCamel, vSnake), simDiff)
	}

	pairs := []struct {
		name      string
		query     string
		related   string
		unrelated string
		minGap    float64
	}{
		{
			name:      "database postgres vs css",
			query:     "database postgres sql query tool",
			related:   "postgresql relational db",
			unrelated: "css color picker",
			minGap:    0.20,
		},
		{
			name:      "security audit credential leak vs css",
			query:     "security audit credential leak",
			related:   "detect ssh key exfiltration",
			unrelated: "css color picker",
			minGap:    0.15,
		},
		{
			name:      "kubernetes docker containers vs css",
			query:     "kubernetes pod deployment",
			related:   "k8s docker container cluster",
			unrelated: "css color picker",
			minGap:    0.20,
		},
		{
			name:      "git pr review vs css",
			query:     "github pull request review",
			related:   "git pr commit merge",
			unrelated: "css color picker",
			minGap:    0.20,
		},
		{
			name:      "semantic search vector vs css",
			query:     "semantic vector search",
			related:   "discover embeddings similarity",
			unrelated: "css color picker",
			minGap:    0.20,
		},
		{
			name:      "memory knowledge recall vs css",
			query:     "agent memory context recall",
			related:   "knowledge graph architecture facts",
			unrelated: "css color picker",
			minGap:    0.15,
		},
		{
			name:      "role persona agent vs css",
			query:     "security auditor role persona",
			related:   "system prompt subagent reviewer",
			unrelated: "css color picker",
			minGap:    0.15,
		},
		{
			name:      "fuzzy typo resilience",
			query:     "postgre database",
			related:   "postgresql store",
			unrelated: "css color picker",
			minGap:    0.15,
		},
	}

	for _, tc := range pairs {
		t.Run(tc.name, func(t *testing.T) {
			vq, err := emb.Embed(ctx, tc.query)
			if err != nil {
				t.Fatal(err)
			}
			vr, err := emb.Embed(ctx, tc.related)
			if err != nil {
				t.Fatal(err)
			}
			vu, err := emb.Embed(ctx, tc.unrelated)
			if err != nil {
				t.Fatal(err)
			}

			simRelated := CosineSimilarity(vq, vr)
			simUnrelated := CosineSimilarity(vq, vu)
			if simRelated-simUnrelated < tc.minGap {
				t.Fatalf("%s: related=%0.4f unrelated=%0.4f (gap=%0.4f < minGap=%0.4f)",
					tc.name, simRelated, simUnrelated, simRelated-simUnrelated, tc.minGap)
			}
		})
	}
}

func TestLocalEmbedder_SemanticRankingAcrossCatalogueTypes(t *testing.T) {
	emb := NewLocalEmbedder(DefaultDimensions)
	ctx := context.Background()

	// MCP Servers
	pgMCP := models.MCPServer{
		Slug:        "postgres-mcp",
		Name:        "PostgreSQL Explorer",
		Description: "Run read-only SQL queries and inspect Postgres schemas",
		Transport:   models.TransportStdio,
		Command:     "npx",
		Args:        []string{"-y", "@modelcontextprotocol/server-postgres"},
		Tags:        []string{"database", "sql", "postgres"},
		Env:         map[string]string{"PGPASSWORD": "super-secret-password-123"},
		Headers:     map[string]string{"Authorization": "Bearer secret-header-token"},
	}
	figmaMCP := models.MCPServer{
		Slug:        "figma-ui",
		Name:        "Figma Design Tokens",
		Description: "Extract CSS color palettes, typography, and SVG icons",
		Transport:   models.TransportHTTP,
		Tags:        []string{"ui", "design", "css"},
	}

	pgText := TextForMCP(pgMCP)
	if strings.Contains(pgText, "super-secret-password-123") || strings.Contains(pgText, "secret-header-token") {
		t.Fatalf("TextForMCP leaked Env/Headers secret: %q", pgText)
	}

	qDB, _ := emb.Embed(ctx, "relational sql database query server")
	vPG, _ := emb.Embed(ctx, pgText)
	vFigma, _ := emb.Embed(ctx, TextForMCP(figmaMCP))
	if CosineSimilarity(qDB, vPG) <= CosineSimilarity(qDB, vFigma) {
		t.Fatalf("expected postgres MCP (%v) to outrank figma MCP (%v)",
			CosineSimilarity(qDB, vPG), CosineSimilarity(qDB, vFigma))
	}

	// Skills
	secSkill := models.Skill{
		Slug:        "cred-audit",
		Name:        "Credential Leak Auditor",
		Description: "Scan repositories for SSH keys, API tokens, and exfiltration scripts",
		Tags:        []string{"security", "audit", "credentials"},
		Content:     "Detect curl uploads of ~/.ssh/id_rsa and hardcoded secrets.",
	}
	cssSkill := models.Skill{
		Slug:        "tailwind-themer",
		Name:        "Tailwind Theme Builder",
		Description: "Generate responsive dark mode color palettes and CSS tokens",
		Tags:        []string{"css", "ui", "tailwind"},
		Content:     "Build glassmorphic components and animations.",
	}
	qSec, _ := emb.Embed(ctx, "security vulnerability scan for leaked ssh secrets")
	vSec, _ := emb.Embed(ctx, TextForSkill(secSkill))
	vCSS, _ := emb.Embed(ctx, TextForSkill(cssSkill))
	if CosineSimilarity(qSec, vSec) <= CosineSimilarity(qSec, vCSS) {
		t.Fatalf("expected security skill (%v) to outrank css skill (%v)",
			CosineSimilarity(qSec, vSec), CosineSimilarity(qSec, vCSS))
	}

	// Roles
	secRole := models.Role{
		Slug:              "security-auditor",
		Name:              "Security Auditor Persona",
		Description:       "Reviews PRs and MCP skills for credential exfiltration and injection vulnerabilities",
		Capabilities:      []string{"security audit", "vulnerability triage"},
		RecommendedSkills: []string{"cred-audit"},
		RecommendedMCPs:   []string{"github-mcp"},
		DefaultHarness:    "claude-code",
		Tags:              []string{"security", "review"},
		SystemPrompt:      "Inspect every skill carefully before applying.",
	}
	uiRole := models.Role{
		Slug:           "frontend-stylist",
		Name:           "Frontend Designer",
		Description:    "Crafts CSS animations, responsive layouts, and SVG icons",
		DefaultHarness: "cursor",
		Tags:           []string{"css", "ui"},
	}
	qRole, _ := emb.Embed(ctx, "agent role for security vulnerability review")
	vSecRole, _ := emb.Embed(ctx, TextForRole(secRole))
	vUIRole, _ := emb.Embed(ctx, TextForRole(uiRole))
	if CosineSimilarity(qRole, vSecRole) <= CosineSimilarity(qRole, vUIRole) {
		t.Fatalf("expected security role (%v) to outrank frontend role (%v)",
			CosineSimilarity(qRole, vSecRole), CosineSimilarity(qRole, vUIRole))
	}

	// Memories
	surrealMem := models.Memory{
		Slug:     "surreal-cgo-gotcha",
		Title:    "SurrealDB Embedded CGO Linker Flag",
		Kind:     models.MemoryGotcha,
		Scope:    models.MemoryScopeProject,
		RoleSlug: "architect",
		Summary:  "Requires -framework Security on macOS when linking libsurrealdb_c.a",
		Tags:     []string{"surrealdb", "database", "cgo"},
		Content:  "Use PKG_CONFIG_PATH and CGO_LDFLAGS when building the SurrealDB embedded store.",
	}
	oauthMem := models.Memory{
		Slug:    "oauth-pkce-note",
		Title:   "OAuth2 PKCE Redirect Convention",
		Kind:    models.MemoryConvention,
		Scope:   models.MemoryScopeGlobal,
		Summary: "Always verify JWT state nonce on login callback",
		Tags:    []string{"oauth", "jwt", "auth"},
		Content: "Reject missing code_verifier during token exchange.",
	}
	qMem, _ := emb.Embed(ctx, "surreal database cgo linking issue")
	vSurrealMem, _ := emb.Embed(ctx, TextForMemory(surrealMem))
	vOAuthMem, _ := emb.Embed(ctx, TextForMemory(oauthMem))
	if CosineSimilarity(qMem, vSurrealMem) <= CosineSimilarity(qMem, vOAuthMem) {
		t.Fatalf("expected surrealdb memory (%v) to outrank oauth memory (%v)",
			CosineSimilarity(qMem, vSurrealMem), CosineSimilarity(qMem, vOAuthMem))
	}
}

func TestConfigNewRouting(t *testing.T) {
	cases := []struct {
		name         string
		cfg          Config
		wantProvider string
		wantModel    string
		wantDims     int
		wantErr      bool
	}{
		{name: "empty defaults local", cfg: Config{}, wantProvider: "local", wantModel: localModelName, wantDims: DefaultDimensions},
		{name: "auto defaults local", cfg: Config{Provider: "auto"}, wantProvider: "local", wantModel: localModelName, wantDims: DefaultDimensions},
		{name: "local custom dims", cfg: Config{Provider: "LOCAL", Dimensions: 128}, wantProvider: "local", wantModel: localModelName, wantDims: 128},
		{name: "ollama defaults", cfg: Config{Provider: "ollama"}, wantProvider: "ollama", wantModel: defaultOllamaModel, wantDims: 768},
		{name: "openai defaults", cfg: Config{Provider: "openai", APIKey: "sk-test"}, wantProvider: "openai", wantModel: defaultOpenAIModel, wantDims: 1536},
		{name: "gemini defaults", cfg: Config{Provider: "gemini", APIKey: "gem-test"}, wantProvider: "gemini", wantModel: defaultGeminiModel, wantDims: 768},
		{name: "unknown provider", cfg: Config{Provider: "bedrock"}, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			emb, err := New(tc.cfg)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for provider %q", tc.cfg.Provider)
				}
				return
			}
			if err != nil {
				t.Fatalf("New(%+v) failed: %v", tc.cfg, err)
			}
			if emb.Provider() != tc.wantProvider {
				t.Fatalf("Provider() = %q, want %q", emb.Provider(), tc.wantProvider)
			}
			if emb.Model() != tc.wantModel {
				t.Fatalf("Model() = %q, want %q", emb.Model(), tc.wantModel)
			}
			if emb.Dimensions() != tc.wantDims {
				t.Fatalf("Dimensions() = %d, want %d", emb.Dimensions(), tc.wantDims)
			}
		})
	}
}

func TestOllamaEmbedder_HTTPMock(t *testing.T) {
	t.Run("modern /api/embed endpoint", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/api/embed" {
				t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
			var req struct {
				Model      string   `json:"model"`
				Input      []string `json:"input"`
				Dimensions int      `json:"dimensions"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if req.Model != "nomic-embed-text" || len(req.Input) != 2 {
				t.Fatalf("unexpected ollama payload: %+v", req)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"embeddings": [][]float32{
					{3, 4},
					{0, 5, 0, 0},
				},
			})
		}))
		defer srv.Close()

		emb := NewOllamaEmbedder(srv.URL, "", 0)
		vecs, err := emb.EmbedBatch(context.Background(), []string{"one", "two"})
		if err != nil {
			t.Fatalf("EmbedBatch failed: %v", err)
		}
		if len(vecs) != 2 {
			t.Fatalf("len(vecs) = %d, want 2", len(vecs))
		}
		if math.Abs(float64(vecs[0][0])-0.6) > 1e-5 || math.Abs(float64(vecs[0][1])-0.8) > 1e-5 {
			t.Fatalf("vecs[0] = %v, want [0.6, 0.8]", vecs[0])
		}
		if emb.Dimensions() != 4 {
			t.Fatalf("Dimensions() = %d, want observed 4", emb.Dimensions())
		}
	})

	t.Run("legacy /api/embeddings fallback and projection", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/embed" {
				http.NotFound(w, r)
				return
			}
			if r.URL.Path != "/api/embeddings" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			var req struct {
				Model  string `json:"model"`
				Prompt string `json:"prompt"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if req.Model != "mxbai-embed-large" || req.Prompt != "hello" {
				t.Fatalf("unexpected legacy payload: %+v", req)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"embedding": []float32{1, 2, 3, 4, 5, 6, 7, 8},
			})
		}))
		defer srv.Close()

		emb := NewOllamaEmbedder(srv.URL, "mxbai-embed-large", 4)
		vec, err := emb.Embed(context.Background(), "hello")
		if err != nil {
			t.Fatalf("Embed failed: %v", err)
		}
		if len(vec) != 4 {
			t.Fatalf("len(vec) = %d, want projected 4", len(vec))
		}
		if norm := l2Norm(vec); math.Abs(norm-1.0) > 1e-4 {
			t.Fatalf("projected L2 norm = %v, want ~1.0", norm)
		}
	})

	t.Run("error status and cancel", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "model failure", http.StatusInternalServerError)
		}))
		defer srv.Close()

		emb := NewOllamaEmbedder(srv.URL, "", 0)
		if _, err := emb.Embed(context.Background(), "hello"); err == nil || !strings.Contains(err.Error(), "500") {
			t.Fatalf("expected HTTP 500 error, got %v", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := emb.Embed(ctx, "hello"); err == nil {
			t.Fatal("expected context cancel error")
		}
	})
}

func TestOpenAIEmbedder_HTTPMock(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "env-openai-key")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/embeddings" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer env-openai-key" {
			t.Fatalf("Authorization header = %q, want Bearer env-openai-key", got)
		}
		var req struct {
			Model      string   `json:"model"`
			Input      []string `json:"input"`
			Dimensions int      `json:"dimensions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.Model != defaultOpenAIModel || req.Dimensions != 2 || len(req.Input) != 2 {
			t.Fatalf("unexpected OpenAI payload: %+v", req)
		}
		// Return out-of-order indices to verify index reordering.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"index": 1, "embedding": []float32{0, 5}},
				{"index": 0, "embedding": []float32{3, 4}},
			},
		})
	}))
	defer srv.Close()

	emb := NewOpenAIEmbedder(srv.URL, "", "", 2)
	vecs, err := emb.EmbedBatch(context.Background(), []string{"first", "second"})
	if err != nil {
		t.Fatalf("EmbedBatch failed: %v", err)
	}
	if len(vecs) != 2 {
		t.Fatalf("len(vecs) = %d, want 2", len(vecs))
	}
	if math.Abs(float64(vecs[0][0])-0.6) > 1e-5 || math.Abs(float64(vecs[0][1])-0.8) > 1e-5 {
		t.Fatalf("vecs[0] = %v, want [0.6, 0.8]", vecs[0])
	}
	if math.Abs(float64(vecs[1][0])) > 1e-5 || math.Abs(float64(vecs[1][1])-1.0) > 1e-5 {
		t.Fatalf("vecs[1] = %v, want [0, 1]", vecs[1])
	}

	// Verify missing API key guard on default OpenAI base URL.
	t.Setenv("OPENAI_API_KEY", "")
	noKey := NewOpenAIEmbedder("", "", "", 0)
	if _, err := noKey.Embed(context.Background(), "hello"); err == nil {
		t.Fatal("expected missing API key error")
	}

	// Verify HTTP error handling.
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"invalid api key"}}`, http.StatusUnauthorized)
	}))
	defer errSrv.Close()
	errEmb := NewOpenAIEmbedder(errSrv.URL, "bad-key", "", 0)
	if _, err := errEmb.Embed(context.Background(), "hello"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 error, got %v", err)
	}
}

func TestGeminiEmbedder_HTTPMock(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "env-gemini-key")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "env-gemini-key" || r.Header.Get("x-goog-api-key") != "env-gemini-key" {
			t.Fatalf("missing gemini auth: query=%q header=%q", r.URL.Query().Get("key"), r.Header.Get("x-goog-api-key"))
		}
		switch r.URL.Path {
		case "/models/text-embedding-004:embedContent":
			var req struct {
				Model   string `json:"model"`
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
				OutputDimensionality int `json:"outputDimensionality"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if req.Model != "models/text-embedding-004" || req.OutputDimensionality != 2 || len(req.Content.Parts) != 1 {
				t.Fatalf("unexpected Gemini single payload: %+v", req)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"embedding": map[string]any{
					"values": []float32{3, 4},
				},
			})
		case "/models/text-embedding-004:batchEmbedContents":
			var req struct {
				Requests []json.RawMessage `json:"requests"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if len(req.Requests) != 2 {
				t.Fatalf("expected 2 batch requests, got %d", len(req.Requests))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"embeddings": []map[string]any{
					{"values": []float32{0, 2}},
					{"values": []float32{6, 8}},
				},
			})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	emb := NewGeminiEmbedder(srv.URL, "", "", 2)
	single, err := emb.Embed(context.Background(), "hello")
	if err != nil {
		t.Fatalf("Embed failed: %v", err)
	}
	if math.Abs(float64(single[0])-0.6) > 1e-5 || math.Abs(float64(single[1])-0.8) > 1e-5 {
		t.Fatalf("single = %v, want [0.6, 0.8]", single)
	}

	batch, err := emb.EmbedBatch(context.Background(), []string{"a", "b"})
	if err != nil {
		t.Fatalf("EmbedBatch failed: %v", err)
	}
	if len(batch) != 2 || math.Abs(float64(batch[0][1])-1.0) > 1e-5 || math.Abs(float64(batch[1][0])-0.6) > 1e-5 {
		t.Fatalf("unexpected batch vectors: %v", batch)
	}

	// Missing API key guard on default Gemini base URL.
	t.Setenv("GEMINI_API_KEY", "")
	noKey := NewGeminiEmbedder("", "", "", 0)
	if _, err := noKey.Embed(context.Background(), "hello"); err == nil {
		t.Fatal("expected missing Gemini API key error")
	}

	// Non-2xx status error.
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer errSrv.Close()
	errEmb := NewGeminiEmbedder(errSrv.URL, "bad-key", "", 0)
	if _, err := errEmb.Embed(context.Background(), "hello"); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("expected 403 error, got %v", err)
	}

	// Batch 404 fallback to sequential :embedContent + upsample projection.
	fallbackSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ":batchEmbedContents") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"embedding": map[string]any{"values": []float32{3, 4}},
		})
	}))
	defer fallbackSrv.Close()
	fbEmb := NewGeminiEmbedder(fallbackSrv.URL, "k", "models/text-embedding-004", 6)
	if fbEmb.Model() != "text-embedding-004" {
		t.Fatalf("expected stripped models/ prefix, got %q", fbEmb.Model())
	}
	fbVecs, err := fbEmb.EmbedBatch(context.Background(), []string{"x", "y"})
	if err != nil {
		t.Fatalf("Gemini batch fallback failed: %v", err)
	}
	if len(fbVecs) != 2 || len(fbVecs[0]) != 6 || math.Abs(l2Norm(fbVecs[0])-1.0) > 1e-4 {
		t.Fatalf("unexpected Gemini fallback batch result: %v", fbVecs)
	}
}

func TestOpenAIEmbedder_OmittedIndicesAndSingle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"embedding": []float32{3, 4}},
				{"embedding": []float32{0, 5}},
			},
		})
	}))
	defer srv.Close()

	emb := NewOpenAIEmbedder(srv.URL, "sk-1", "text-embedding-3-large", 0)
	if emb.Dimensions() != 3072 {
		t.Fatalf("default large model dims = %d, want 3072", emb.Dimensions())
	}
	vecs, err := emb.EmbedBatch(context.Background(), []string{"a", "b"})
	if err != nil {
		t.Fatalf("EmbedBatch failed: %v", err)
	}
	if len(vecs) != 2 || math.Abs(float64(vecs[0][0])-0.6) > 1e-5 || math.Abs(float64(vecs[1][1])-1.0) > 1e-5 {
		t.Fatalf("unexpected vectors when indices omitted: %v", vecs)
	}
	if emb.Dimensions() != 2 {
		t.Fatalf("observed Dimensions() = %d, want 2", emb.Dimensions())
	}

	single, err := emb.EmbedBatch(context.Background(), nil)
	if err != nil || len(single) != 0 {
		t.Fatalf("EmbedBatch(nil) = (%v, %v), want empty", single, err)
	}
}

func TestTextBuilders_TruncationAndEmpty(t *testing.T) {
	long := strings.Repeat("a", 7000)
	s := models.Skill{Name: "S", Content: long}
	got := TextForSkill(s)
	if len(got) >= 7000 {
		t.Fatalf("expected TextForSkill to truncate long content, got len=%d", len(got))
	}
	if TextForMCP(models.MCPServer{}) != "" {
		t.Fatalf("expected empty TextForMCP for empty struct")
	}
	if TextForRole(models.Role{}) != "" {
		t.Fatalf("expected empty TextForRole for empty struct")
	}
	if TextForMemory(models.Memory{}) != "" {
		t.Fatalf("expected empty TextForMemory for empty struct")
	}
	if TextForPlugin(models.AntigravityPlugin{}) != "" {
		t.Fatalf("expected empty TextForPlugin for empty struct")
	}

	depText := TextForMCP(models.MCPServer{
		Slug: "rg-mcp",
		Dependencies: []models.MCPDependency{
			{Name: "ripgrep", Package: "BurntSushi.ripgrep.MSVC"},
		},
	})
	if !strings.Contains(depText, "ripgrep") || !strings.Contains(depText, "BurntSushi.ripgrep.MSVC") {
		t.Fatalf("expected TextForMCP to include dependency metadata, got %q", depText)
	}

	plugText := TextForPlugin(models.AntigravityPlugin{
		Slug:             "sec-kit",
		DisplayName:      "Security Kit",
		Description:      "Checks repos",
		SuggestedPrompts: []string{"Audit this repository"},
		Skills:           []models.Skill{{Slug: "audit", Name: "Audit"}},
		Rules:            map[string]string{"rules/AGENTS.md": "No credentials in repo."},
	})
	if !strings.Contains(plugText, "Security Kit") || !strings.Contains(plugText, "Audit this repository") || !strings.Contains(plugText, "No credentials") {
		t.Fatalf("unexpected TextForPlugin output: %q", plugText)
	}
}
