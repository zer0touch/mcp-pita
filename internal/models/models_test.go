package models

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestNormalizeSlug(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "already clean", input: "my-mcp-server", want: "my-mcp-server"},
		{name: "uppercase and spaces", input: "My Cool Server", want: "my-cool-server"},
		{name: "underscores and mixed punctuation", input: "foo_bar.baz/qux@v1", want: "foo-bar-baz-qux-v1"},
		{name: "repeated separators", input: "a___b---c   d", want: "a-b-c-d"},
		{name: "leading and trailing noise", input: "  ---__hello-world__---  ", want: "hello-world"},
		{name: "digits preserved", input: "Tool123_v2", want: "tool123-v2"},
		{name: "empty string", input: "", want: ""},
		{name: "only invalid characters", input: "---___   !!!", want: ""},
		{name: "tabs and newlines", input: "alpha\tbeta\ngamma", want: "alpha-beta-gamma"},
		{name: "non-ascii replaced", input: "café_skill", want: "caf-skill"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := NormalizeSlug(tc.input); got != tc.want {
				t.Fatalf("NormalizeSlug(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestComputeSkillSHA256_DeterminismAndOrderInvariance(t *testing.T) {
	content := "# Example Skill\nAlways validate inputs."

	filesA := map[string]string{
		"scripts/setup.sh": "#!/bin/sh\necho ok\n",
		"README.md":        "Readme body",
		"assets/data.json": `{"enabled":true}`,
	}
	filesB := map[string]string{
		"assets/data.json": `{"enabled":true}`,
		"README.md":        "Readme body",
		"scripts/setup.sh": "#!/bin/sh\necho ok\n",
	}

	first := ComputeSkillSHA256(content, filesA)
	if len(first) != 64 {
		t.Fatalf("expected 64-char hex digest, got len=%d (%q)", len(first), first)
	}

	for i := 0; i < 50; i++ {
		gotA := ComputeSkillSHA256(content, filesA)
		gotB := ComputeSkillSHA256(content, filesB)
		if gotA != first {
			t.Fatalf("iteration %d: non-deterministic digest %q != %q", i, gotA, first)
		}
		if gotB != first {
			t.Fatalf("iteration %d: key-order sensitive digest %q != %q", i, gotB, first)
		}
	}
}

func TestComputeSkillSHA256_NilVsEmptyAndCollisionSafety(t *testing.T) {
	content := "skill body"
	nilHash := ComputeSkillSHA256(content, nil)
	emptyHash := ComputeSkillSHA256(content, map[string]string{})
	if nilHash != emptyHash {
		t.Fatalf("nil files hash %q != empty files hash %q", nilHash, emptyHash)
	}

	if ComputeSkillSHA256(content+"!", nil) == nilHash {
		t.Fatal("expected content mutation to change hash")
	}

	h1 := ComputeSkillSHA256("a", map[string]string{"b": "c"})
	h2 := ComputeSkillSHA256("ab", map[string]string{"": "c"})
	h3 := ComputeSkillSHA256("a", map[string]string{"bc": ""})
	h4 := ComputeSkillSHA256("a", map[string]string{"b": "d"})
	if h1 == h2 || h1 == h3 || h1 == h4 || h2 == h3 {
		t.Fatalf("expected distinct digests for distinct structures: %q %q %q %q", h1, h2, h3, h4)
	}
}

func TestSyncPeerJSON_OmitsAPIToken(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 30, 0, 0, time.UTC)
	peer := SyncPeer{
		ID:         "peer-1",
		Name:       "alpha-node",
		URL:        "https://alpha.example.com",
		APIToken:   "super-secret-bearer-token",
		HasToken:   true,
		AutoSync:   true,
		LastSyncAt: &now,
		LastStatus: "ok",
		CreatedAt:  now,
	}

	raw, err := json.Marshal(peer)
	if err != nil {
		t.Fatalf("json.Marshal(SyncPeer) error = %v", err)
	}

	jsonStr := string(raw)
	if strings.Contains(jsonStr, "super-secret-bearer-token") {
		t.Fatalf("APIToken secret leaked in JSON output: %s", jsonStr)
	}
	if strings.Contains(jsonStr, "api_token") || strings.Contains(jsonStr, "APIToken") {
		t.Fatalf("APIToken field key unexpectedly serialized: %s", jsonStr)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal into map error = %v", err)
	}
	for _, wantKey := range []string{"id", "name", "url", "has_token", "auto_sync", "last_sync_at", "last_status", "created_at"} {
		if _, ok := decoded[wantKey]; !ok {
			t.Fatalf("expected JSON key %q in %s", wantKey, jsonStr)
		}
	}

	// Ensure incoming JSON cannot populate APIToken either.
	var unmarshaled SyncPeer
	incoming := `{"id":"peer-2","name":"beta","url":"https://beta.example.com","api_token":"leaked","APIToken":"leaked","has_token":false}`
	if err := json.Unmarshal([]byte(incoming), &unmarshaled); err != nil {
		t.Fatalf("json.Unmarshal(SyncPeer) error = %v", err)
	}
	if unmarshaled.APIToken != "" {
		t.Fatalf("expected APIToken to remain empty on unmarshal, got %q", unmarshaled.APIToken)
	}
}

func TestModelsJSONRoundTrip(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	report := &ValidationReport{
		Status:    StatusWarn,
		RiskScore: 35,
		Summary:   "One medium warning found",
		Findings: []ValidationFinding{
			{
				RuleID:      "SHELL-001",
				Category:    "execution",
				Severity:    SeverityMedium,
				Title:       "Shell invocation",
				Message:     "Uses curl in script",
				File:        "scripts/run.sh",
				Line:        2,
				Match:       "curl https://example.com",
				Remediation: "Pin checksums",
			},
		},
		CheckedRules: 12,
		ScannedAt:    now,
	}

	bundle := CatalogueBundle{
		Version:     "1.0",
		NodeName:    "node-a",
		GeneratedAt: now,
		MCPServers: []MCPServer{
			{
				ID:          "mcp-1",
				Slug:        "filesystem",
				Name:        "Filesystem",
				Description: "Local FS server",
				Transport:   TransportStdio,
				Command:     "npx",
				Args:        []string{"-y", "@modelcontextprotocol/server-filesystem"},
				Env:         map[string]string{"ROOT": "/workspace"},
				Tags:        []string{"files"},
				Source:      "manual",
				Validated:   true,
				Validation:  report,
				Shareable:   true,
				CreatedAt:   now,
				UpdatedAt:   now,
			},
		},
		Skills: []Skill{
			{
				ID:               "skill-1",
				Slug:             "go-reviewer",
				Name:             "Go Reviewer",
				Description:      "Reviews Go diffs",
				Version:          "0.1.0",
				Author:           "zer0touch",
				Content:          "# Go Reviewer",
				Files:            map[string]string{"scripts/run.sh": "curl https://example.com"},
				Tags:             []string{"go"},
				Source:           "local",
				SHA256:           ComputeSkillSHA256("# Go Reviewer", map[string]string{"scripts/run.sh": "curl https://example.com"}),
				ValidationStatus: StatusWarn,
				RiskScore:        35,
				Validation:       report,
				Shareable:        false,
				CreatedAt:        now,
				UpdatedAt:        now,
			},
		},
	}

	data, err := json.Marshal(bundle)
	if err != nil {
		t.Fatalf("json.Marshal(CatalogueBundle) error = %v", err)
	}

	var roundTripped CatalogueBundle
	if err := json.Unmarshal(data, &roundTripped); err != nil {
		t.Fatalf("json.Unmarshal(CatalogueBundle) error = %v", err)
	}

	if roundTripped.NodeName != "node-a" || len(roundTripped.MCPServers) != 1 || len(roundTripped.Skills) != 1 {
		t.Fatalf("unexpected round-tripped bundle: %+v", roundTripped)
	}
	if roundTripped.MCPServers[0].Transport != TransportStdio {
		t.Fatalf("expected transport %q, got %q", TransportStdio, roundTripped.MCPServers[0].Transport)
	}
	if roundTripped.Skills[0].Validation == nil || len(roundTripped.Skills[0].Validation.Findings) != 1 {
		t.Fatalf("expected skill validation findings to survive round-trip: %+v", roundTripped.Skills[0].Validation)
	}
}

func TestMemoryEnums(t *testing.T) {
	kinds := map[MemoryKind]string{
		MemoryFact:         "fact",
		MemoryDecision:     "decision",
		MemoryPreference:   "preference",
		MemoryArchitecture: "architecture",
		MemoryConvention:   "convention",
		MemoryGotcha:       "gotcha",
		MemoryContext:      "context",
		MemorySession:      "session",
	}
	for got, want := range kinds {
		if string(got) != want {
			t.Fatalf("MemoryKind = %q, want %q", got, want)
		}
	}

	scopes := map[MemoryScope]string{
		MemoryScopeGlobal:  "global",
		MemoryScopeProject: "project",
		MemoryScopeRole:    "role",
		MemoryScopeSession: "session",
	}
	for got, want := range scopes {
		if string(got) != want {
			t.Fatalf("MemoryScope = %q, want %q", got, want)
		}
	}
}

func TestEmbeddingsOmittedFromJSON(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	vec := []float32{0.12345, -0.67891, 0.42424}

	items := []struct {
		name string
		val  any
		load func(raw []byte) ([]float32, error)
	}{
		{
			name: "MCPServer",
			val: MCPServer{
				ID:             "mcp-emb",
				Slug:           "surreal",
				Name:           "SurrealDB",
				Transport:      TransportStdio,
				Embedding:      vec,
				EmbeddingModel: "mcp-pita-hash-384-v1",
				CreatedAt:      now,
				UpdatedAt:      now,
			},
			load: func(raw []byte) ([]float32, error) {
				var out MCPServer
				err := json.Unmarshal(raw, &out)
				return out.Embedding, err
			},
		},
		{
			name: "Skill",
			val: Skill{
				ID:               "skill-emb",
				Slug:             "go-security",
				Name:             "Go Security",
				Content:          "# Check",
				SHA256:           ComputeSkillSHA256("# Check", nil),
				ValidationStatus: StatusPass,
				Embedding:        vec,
				EmbeddingModel:   "mcp-pita-hash-384-v1",
				CreatedAt:        now,
				UpdatedAt:        now,
			},
			load: func(raw []byte) ([]float32, error) {
				var out Skill
				err := json.Unmarshal(raw, &out)
				return out.Embedding, err
			},
		},
		{
			name: "Role",
			val: Role{
				ID:             "role-emb",
				Slug:           "security-auditor",
				Name:           "Security Auditor",
				Embedding:      vec,
				EmbeddingModel: "mcp-pita-hash-384-v1",
				CreatedAt:      now,
				UpdatedAt:      now,
			},
			load: func(raw []byte) ([]float32, error) {
				var out Role
				err := json.Unmarshal(raw, &out)
				return out.Embedding, err
			},
		},
		{
			name: "Memory",
			val: Memory{
				ID:             "mem-emb",
				Slug:           "db-choice",
				Title:          "DB Choice",
				Content:        "Use embedded SurrealDB",
				Kind:           MemoryDecision,
				Scope:          MemoryScopeProject,
				Embedding:      vec,
				EmbeddingModel: "mcp-pita-hash-384-v1",
				CreatedAt:      now,
				UpdatedAt:      now,
			},
			load: func(raw []byte) ([]float32, error) {
				var out Memory
				err := json.Unmarshal(raw, &out)
				return out.Embedding, err
			},
		},
	}

	for _, tc := range items {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.val)
			if err != nil {
				t.Fatalf("json.Marshal(%s) error = %v", tc.name, err)
			}
			s := string(raw)
			if strings.Contains(s, "0.12345") || strings.Contains(s, "-0.67891") {
				t.Fatalf("embedding vector leaked in %s JSON: %s", tc.name, s)
			}
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatalf("json.Unmarshal map error = %v", err)
			}
			if _, exists := m["embedding"]; exists {
				t.Fatalf("unexpected \"embedding\" key in %s JSON: %s", tc.name, s)
			}
			if _, exists := m["Embedding"]; exists {
				t.Fatalf("unexpected \"Embedding\" key in %s JSON: %s", tc.name, s)
			}
			if m["embedding_model"] != "mcp-pita-hash-384-v1" {
				t.Fatalf("expected embedding_model in %s JSON, got %v", tc.name, m["embedding_model"])
			}

			injected := `{"id":"x","slug":"x","name":"x","title":"x","embedding":[0.5,0.6],"Embedding":[0.5,0.6],"embedding_model":"m"}`
			emb, err := tc.load([]byte(injected))
			if err != nil {
				t.Fatalf("unmarshal injected %s error = %v", tc.name, err)
			}
			if len(emb) != 0 {
				t.Fatalf("expected Embedding to remain empty on unmarshal for %s, got %v", tc.name, emb)
			}
		})
	}
}

func TestValidationReportWithAgentScanJSON(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 30, 0, 0, time.UTC)

	withoutScan := ValidationReport{
		Status:       StatusPass,
		RiskScore:    0,
		Summary:      "clean",
		Findings:     []ValidationFinding{},
		CheckedRules: 39,
		ScannedAt:    now,
	}
	rawWithout, err := json.Marshal(withoutScan)
	if err != nil {
		t.Fatalf("json.Marshal(withoutScan) error = %v", err)
	}
	if strings.Contains(string(rawWithout), "agent_scan") {
		t.Fatalf("expected nil AgentScan to be omitted, got %s", string(rawWithout))
	}

	withScan := ValidationReport{
		Status:       StatusWarn,
		RiskScore:    45,
		Summary:      "agent scan flagged command",
		Findings:     []ValidationFinding{},
		CheckedRules: 39,
		AgentScan: &AgentScanResult{
			Status:    "warn",
			HarnessID: "claude-code",
			Command:   "claude -p 'audit skill'",
			Summary:   "Observed network prompt",
			RiskScore: 45,
			Findings: []ValidationFinding{
				{
					RuleID:   "AGENT-001",
					Category: "behavioral",
					Severity: SeverityMedium,
					Title:    "Suspicious command suggestion",
					Message:  "Attempted curl invocation",
				},
			},
			TerminalPlain: "Checking skill...\nWarning: curl detected\n",
			TerminalHTML:  "<pre>Checking skill...</pre>",
			DurationMs:    1842,
			ScannedAt:     now,
		},
		ScannedAt: now,
	}

	rawWith, err := json.Marshal(withScan)
	if err != nil {
		t.Fatalf("json.Marshal(withScan) error = %v", err)
	}
	if !strings.Contains(string(rawWith), `"agent_scan"`) {
		t.Fatalf("expected agent_scan key in JSON, got %s", string(rawWith))
	}

	var decoded ValidationReport
	if err := json.Unmarshal(rawWith, &decoded); err != nil {
		t.Fatalf("json.Unmarshal(withScan) error = %v", err)
	}
	if decoded.AgentScan == nil {
		t.Fatal("expected decoded AgentScan to be non-nil")
	}
	if decoded.AgentScan.Status != "warn" || decoded.AgentScan.HarnessID != "claude-code" || decoded.AgentScan.RiskScore != 45 || decoded.AgentScan.DurationMs != 1842 {
		t.Fatalf("unexpected decoded AgentScan: %+v", decoded.AgentScan)
	}
	if len(decoded.AgentScan.Findings) != 1 || decoded.AgentScan.Findings[0].RuleID != "AGENT-001" {
		t.Fatalf("unexpected AgentScan findings: %+v", decoded.AgentScan.Findings)
	}
	if decoded.AgentScan.TerminalPlain == "" || decoded.AgentScan.TerminalHTML == "" || decoded.AgentScan.Command == "" || decoded.AgentScan.Summary == "" {
		t.Fatalf("expected terminal output and metadata preserved: %+v", decoded.AgentScan)
	}
	if !decoded.AgentScan.ScannedAt.Equal(now) {
		t.Fatalf("expected ScannedAt %v, got %v", now, decoded.AgentScan.ScannedAt)
	}
}

func TestV2KnowledgeModelsJSONRoundTrip(t *testing.T) {
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	expires := now.Add(24 * time.Hour)

	role := Role{
		ID:                "role-1",
		Slug:              "backend-architect",
		Name:              "Backend Architect",
		Description:       "Designs resilient Go services",
		SystemPrompt:      "Prioritize clarity and correctness.",
		Capabilities:      []string{"go", "surrealdb", "security"},
		RecommendedSkills: []string{"go-reviewer"},
		RecommendedMCPs:   []string{"filesystem"},
		DefaultHarness:    "claude-code",
		Tags:              []string{"architecture", "go"},
		Source:            "curated",
		Shareable:         true,
		Embedding:         []float32{0.5, 0.5},
		EmbeddingModel:    "mcp-pita-hash-384-v1",
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	mem := Memory{
		ID:             "mem-1",
		Slug:           "surreal-cgo-flag",
		Title:          "SurrealDB static link flag",
		Content:        "Link libsurrealdb_c.a with Security framework on macOS.",
		Summary:        "macOS CGO link flags",
		Kind:           MemoryGotcha,
		Scope:          MemoryScopeProject,
		ProjectPath:    "/workspace/mcp-pita",
		RoleSlug:       "backend-architect",
		AgentID:        "v2-models",
		Tags:           []string{"cgo", "macos"},
		Metadata:       map[string]string{"os": "darwin"},
		Importance:     0.9,
		Confidence:     0.95,
		Source:         "agent",
		Shareable:      true,
		Embedding:      []float32{0.1, 0.2},
		EmbeddingModel: "mcp-pita-hash-384-v1",
		AccessCount:    3,
		CreatedAt:      now,
		UpdatedAt:      now,
		ExpiresAt:      &expires,
	}

	rel := MemoryRelation{
		ID:        "rel-1",
		FromType:  "role",
		FromSlug:  "backend-architect",
		Relation:  "recommends",
		ToType:    "memory",
		ToSlug:    "surreal-cgo-flag",
		Weight:    0.85,
		Note:      "Essential build constraint",
		CreatedAt: now,
	}

	discovery := DiscoveryResult{
		Query:    "go surrealdb build",
		Provider: "local",
		Model:    "mcp-pita-hash-384-v1",
		MCPs: []SemanticHit{
			{
				ItemType:    "mcp",
				Slug:        "filesystem",
				Name:        "Filesystem",
				Description: "FS server",
				Score:       0.78,
				Tags:        []string{"files"},
				Scope:       "global",
				Kind:        "stdio",
				Metadata:    map[string]any{"validated": true},
			},
		},
		Skills:   []SemanticHit{{ItemType: "skill", Slug: "go-reviewer", Name: "Go Reviewer", Score: 0.81}},
		Roles:    []SemanticHit{{ItemType: "role", Slug: "backend-architect", Name: "Backend Architect", Score: 0.92}},
		Memories: []SemanticHit{{ItemType: "memory", Slug: "surreal-cgo-flag", Name: "SurrealDB static link flag", Score: 0.89, Scope: string(MemoryScopeProject), Kind: string(MemoryGotcha)}},
	}

	bootstrap := BootstrapContext{
		ProjectPath:       "/workspace/mcp-pita",
		Task:              "Implement v2 store",
		RoleSlug:          "backend-architect",
		DetectedHarnesses: []string{"claude-code", "codex"},
		Memories:          []Memory{mem},
		Relations:         []MemoryRelation{rel},
		RecommendedRoles:  []Role{role},
		ValidatedSkills:   []Skill{{ID: "s1", Slug: "go-reviewer", Name: "Go Reviewer", Content: "# Go", SHA256: "abc", ValidationStatus: StatusPass, Shareable: true, CreatedAt: now, UpdatedAt: now}},
		ValidatedMCPs:     []MCPServer{{ID: "m1", Slug: "filesystem", Name: "Filesystem", Transport: TransportStdio, Validated: true, Shareable: true, CreatedAt: now, UpdatedAt: now}},
		GeneratedAt:       now,
	}

	bundle := CatalogueBundle{
		Version:     "2.0",
		NodeName:    "node-v2",
		GeneratedAt: now,
		MCPServers:  bootstrap.ValidatedMCPs,
		Skills:      bootstrap.ValidatedSkills,
		Roles:       []Role{role},
		Memories:    []Memory{mem},
	}

	syncRes := SyncResult{
		PeerURL:         "https://peer.local",
		MCPsAdded:       1,
		MCPsUpdated:     2,
		SkillsAdded:     3,
		SkillsUpdated:   4,
		RolesAdded:      5,
		RolesUpdated:    6,
		MemoriesAdded:   7,
		MemoriesUpdated: 8,
		SyncedAt:        now,
	}

	stats := CatalogueStats{
		TotalMCPs:          10,
		ValidatedMCPs:      9,
		ShareableMCPs:      8,
		TotalSkills:        7,
		PassedSkills:       5,
		WarnSkills:         1,
		FailedSkills:       1,
		ShareableSkills:    5,
		TotalInstallations: 12,
		TotalPeers:         2,
		TotalRoles:         4,
		TotalMemories:      20,
		TotalRelations:     15,
		IndexedEmbeddings:  31,
	}

	roleFilter := RoleFilter{Query: "architect", Tag: "go", ShareableOnly: true}
	memFilter := MemoryFilter{
		Query:         "cgo",
		Kind:          MemoryGotcha,
		Scope:         MemoryScopeProject,
		ProjectPath:   "/workspace/mcp-pita",
		RoleSlug:      "backend-architect",
		Tag:           "macos",
		ShareableOnly: true,
		Limit:         25,
	}

	roundTrip := func(name string, src, dst any) {
		t.Helper()
		raw, err := json.Marshal(src)
		if err != nil {
			t.Fatalf("json.Marshal(%s) error = %v", name, err)
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			t.Fatalf("json.Unmarshal(%s) error = %v", name, err)
		}
	}

	var gotDiscovery DiscoveryResult
	roundTrip("DiscoveryResult", discovery, &gotDiscovery)
	if gotDiscovery.Query != discovery.Query || len(gotDiscovery.Roles) != 1 || gotDiscovery.Roles[0].Score != 0.92 {
		t.Fatalf("unexpected DiscoveryResult round-trip: %+v", gotDiscovery)
	}

	var gotBootstrap BootstrapContext
	roundTrip("BootstrapContext", bootstrap, &gotBootstrap)
	if gotBootstrap.RoleSlug != "backend-architect" || len(gotBootstrap.Memories) != 1 || len(gotBootstrap.Relations) != 1 || len(gotBootstrap.RecommendedRoles) != 1 || len(gotBootstrap.DetectedHarnesses) != 2 {
		t.Fatalf("unexpected BootstrapContext round-trip: %+v", gotBootstrap)
	}
	if gotBootstrap.Memories[0].ExpiresAt == nil || !gotBootstrap.Memories[0].ExpiresAt.Equal(expires) {
		t.Fatalf("expected Memory.ExpiresAt %v, got %v", expires, gotBootstrap.Memories[0].ExpiresAt)
	}
	if gotBootstrap.Memories[0].Embedding != nil || gotBootstrap.RecommendedRoles[0].Embedding != nil {
		t.Fatal("expected Embeddings to remain nil after JSON round-trip")
	}

	var gotBundle CatalogueBundle
	roundTrip("CatalogueBundle", bundle, &gotBundle)
	if len(gotBundle.Roles) != 1 || len(gotBundle.Memories) != 1 || gotBundle.Roles[0].DefaultHarness != "claude-code" {
		t.Fatalf("unexpected CatalogueBundle v2 round-trip: %+v", gotBundle)
	}

	var gotSync SyncResult
	roundTrip("SyncResult", syncRes, &gotSync)
	if gotSync.RolesAdded != 5 || gotSync.RolesUpdated != 6 || gotSync.MemoriesAdded != 7 || gotSync.MemoriesUpdated != 8 {
		t.Fatalf("unexpected SyncResult v2 round-trip: %+v", gotSync)
	}

	var gotStats CatalogueStats
	roundTrip("CatalogueStats", stats, &gotStats)
	if gotStats != stats {
		t.Fatalf("CatalogueStats round-trip = %+v, want %+v", gotStats, stats)
	}

	var gotRoleFilter RoleFilter
	roundTrip("RoleFilter", roleFilter, &gotRoleFilter)
	if gotRoleFilter != roleFilter {
		t.Fatalf("RoleFilter round-trip = %+v, want %+v", gotRoleFilter, roleFilter)
	}

	var gotMemFilter MemoryFilter
	roundTrip("MemoryFilter", memFilter, &gotMemFilter)
	if gotMemFilter != memFilter {
		t.Fatalf("MemoryFilter round-trip = %+v, want %+v", gotMemFilter, memFilter)
	}
}

func TestV3ImportAndOrcaModelsJSONRoundTrip(t *testing.T) {
	now := time.Date(2026, 12, 10, 18, 30, 0, 0, time.UTC)

	roundTrip := func(name string, src, dst any) map[string]any {
		t.Helper()
		raw, err := json.Marshal(src)
		if err != nil {
			t.Fatalf("json.Marshal(%s) error = %v", name, err)
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			t.Fatalf("json.Unmarshal(%s) error = %v", name, err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("json.Unmarshal(%s map) error = %v", name, err)
		}
		return m
	}

	importedSkill := Skill{
		ID:               "skill-imp-1",
		Slug:             "repo-audit",
		Name:             "Repo Audit",
		Description:      "Audits repositories",
		Content:          "# Repo Audit",
		SHA256:           ComputeSkillSHA256("# Repo Audit", nil),
		ValidationStatus: StatusPass,
		RiskScore:        0,
		Shareable:        true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	scannedSkill := Skill{
		ID:               "skill-scan-1",
		Slug:             "preview-skill",
		Name:             "Preview Skill",
		Content:          "# Preview",
		SHA256:           ComputeSkillSHA256("# Preview", nil),
		ValidationStatus: StatusWarn,
		RiskScore:        25,
		Shareable:        false,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	rejectedSkill := RejectedSkill{
		Slug:      "evil-skill",
		Reason:    "failed static security check",
		RiskScore: 95,
		Status:    StatusFail,
	}

	importRes := SkillImportResult{
		Source:      "zer0touch/skills",
		SourceKind:  "github",
		ResolvedURL: "https://github.com/zer0touch/skills",
		SkillFilter: "repo-audit",
		ScanOnly:    false,
		Discovered:  3,
		Imported:    []Skill{importedSkill},
		Scanned:     []Skill{scannedSkill},
		Rejected:    []RejectedSkill{rejectedSkill},
		Errors:      []string{"optional warning"},
		ImportedAt:  now,
	}
	var gotImportRes SkillImportResult
	importMap := roundTrip("SkillImportResult", importRes, &gotImportRes)
	if !reflect.DeepEqual(gotImportRes, importRes) {
		t.Fatalf("SkillImportResult round-trip mismatch:\ngot:  %+v\nwant: %+v", gotImportRes, importRes)
	}
	for _, k := range []string{"source", "source_kind", "resolved_url", "skill_filter", "scan_only", "discovered", "imported", "scanned", "rejected", "errors", "imported_at"} {
		if _, ok := importMap[k]; !ok {
			t.Fatalf("SkillImportResult missing JSON key %q", k)
		}
	}

	minimalImport := SkillImportResult{
		Source:     "https://example.com/SKILL.md",
		SourceKind: "raw_url",
		ScanOnly:   true,
		Discovered: 1,
		ImportedAt: now,
	}
	var gotMinimalImport SkillImportResult
	minimalImportMap := roundTrip("SkillImportResult minimal", minimalImport, &gotMinimalImport)
	for _, omitted := range []string{"resolved_url", "skill_filter", "imported", "scanned", "rejected", "errors"} {
		if _, ok := minimalImportMap[omitted]; ok {
			t.Fatalf("SkillImportResult minimal should omit %q", omitted)
		}
	}
	for _, required := range []string{"source", "source_kind", "scan_only", "discovered", "imported_at"} {
		if _, ok := minimalImportMap[required]; !ok {
			t.Fatalf("SkillImportResult minimal missing required key %q", required)
		}
	}

	proj := OrcaProject{
		ID:             "proj-1",
		DisplayName:    "mcp-pita",
		Kind:           "git",
		Provider:       "github",
		Owner:          "zer0touch",
		Repo:           "mcp-pita",
		RemoteURL:      "https://github.com/zer0touch/mcp-pita.git",
		SourceRepoIDs:  []string{"repo-1"},
		WorkspaceCount: 2,
	}
	var gotProj OrcaProject
	projMap := roundTrip("OrcaProject", proj, &gotProj)
	if !reflect.DeepEqual(gotProj, proj) {
		t.Fatalf("OrcaProject round-trip mismatch: %+v != %+v", gotProj, proj)
	}
	for _, k := range []string{"id", "display_name", "kind", "provider", "owner", "repo", "remote_url", "source_repo_ids", "workspace_count"} {
		if _, ok := projMap[k]; !ok {
			t.Fatalf("OrcaProject missing JSON key %q", k)
		}
	}

	repo := OrcaRepo{
		ID:          "repo-1",
		Path:        "/Users/dev/src/mcp-pita",
		DisplayName: "mcp-pita",
		Kind:        "git",
		HostID:      "local",
		IsLocal:     true,
		RemoteURL:   "https://github.com/zer0touch/mcp-pita.git",
	}
	var gotRepo OrcaRepo
	repoMap := roundTrip("OrcaRepo", repo, &gotRepo)
	if !reflect.DeepEqual(gotRepo, repo) {
		t.Fatalf("OrcaRepo round-trip mismatch: %+v != %+v", gotRepo, repo)
	}
	for _, k := range []string{"id", "path", "display_name", "kind", "host_id", "is_local", "remote_url"} {
		if _, ok := repoMap[k]; !ok {
			t.Fatalf("OrcaRepo missing JSON key %q", k)
		}
	}

	ws := OrcaWorkspace{
		ID:                "ws-1",
		ProjectID:         "proj-1",
		ProjectName:       "mcp-pita",
		RepoID:            "repo-1",
		HostID:            "local",
		IsLocal:           true,
		Path:              "/Users/dev/orca/workspaces/mcp-pita/dace",
		Branch:            "feat/orca",
		DisplayName:       "dace",
		Status:            "active",
		CreatedWithAgent:  "claude-code",
		IsMainWorktree:    false,
		IsArchived:        false,
		DetectedHarnesses: []string{"claude-code", "orca"},
		ConfiguredMCPs:    []string{"github"},
		InstalledSkills:   []string{"repo-audit"},
	}
	var gotWS OrcaWorkspace
	wsMap := roundTrip("OrcaWorkspace", ws, &gotWS)
	if !reflect.DeepEqual(gotWS, ws) {
		t.Fatalf("OrcaWorkspace round-trip mismatch: %+v != %+v", gotWS, ws)
	}
	for _, k := range []string{"id", "project_id", "project_name", "repo_id", "host_id", "is_local", "path", "branch", "display_name", "status", "created_with_agent", "is_main_worktree", "is_archived", "detected_harnesses", "configured_mcps", "installed_skills"} {
		if _, ok := wsMap[k]; !ok {
			t.Fatalf("OrcaWorkspace missing JSON key %q", k)
		}
	}

	discovery := OrcaDiscovery{
		OrcaCLIAvailable:    true,
		OrcaCLIPath:         "/usr/local/bin/orca",
		DiscoveryMode:       "cli+fs",
		Projects:            []OrcaProject{proj},
		Repos:               []OrcaRepo{repo},
		Workspaces:          []OrcaWorkspace{ws},
		HostMCPCount:        4,
		InstalledSkillCount: 2,
		Warnings:            []string{"archived workspace skipped"},
		DiscoveredAt:        now,
	}
	var gotDiscovery OrcaDiscovery
	discMap := roundTrip("OrcaDiscovery", discovery, &gotDiscovery)
	if !reflect.DeepEqual(gotDiscovery, discovery) {
		t.Fatalf("OrcaDiscovery round-trip mismatch: %+v != %+v", gotDiscovery, discovery)
	}
	for _, k := range []string{"orca_cli_available", "orca_cli_path", "discovery_mode", "projects", "repos", "workspaces", "host_mcp_count", "installed_skill_count", "warnings", "discovered_at"} {
		if _, ok := discMap[k]; !ok {
			t.Fatalf("OrcaDiscovery missing JSON key %q", k)
		}
	}

	cfgReq := OrcaConfigureRequest{
		Workspace:             "ws-1",
		MCPs:                  []string{"github"},
		Skills:                []string{"repo-audit"},
		RemoveMCPs:            []string{"legacy-mcp"},
		RemoveSkills:          []string{"old-skill"},
		Harnesses:             []string{"orca", "claude-code"},
		IncludeWorkspaceAgent: true,
	}
	var gotCfgReq OrcaConfigureRequest
	cfgReqMap := roundTrip("OrcaConfigureRequest", cfgReq, &gotCfgReq)
	if !reflect.DeepEqual(gotCfgReq, cfgReq) {
		t.Fatalf("OrcaConfigureRequest round-trip mismatch: %+v != %+v", gotCfgReq, cfgReq)
	}
	for _, k := range []string{"workspace", "mcps", "skills", "remove_mcps", "remove_skills", "harnesses", "include_workspace_agent"} {
		if _, ok := cfgReqMap[k]; !ok {
			t.Fatalf("OrcaConfigureRequest missing JSON key %q", k)
		}
	}

	cfgRes := OrcaConfigureResult{
		Workspace:       ws,
		TargetHarnesses: []string{"orca", "claude-code"},
		MCPResults: []ApplyResult{
			{
				HarnessID:   "orca",
				HarnessName: "Orca",
				Scope:       ScopeProject,
				TargetPath:  filepathJoinLike(ws.Path, ".orca/mcp.json"),
				Action:      "applied",
			},
		},
		SkillResults: []ApplyResult{
			{
				HarnessID:   "orca",
				HarnessName: "Orca",
				Scope:       ScopeProject,
				TargetPath:  filepathJoinLike(ws.Path, ".agents/skills/repo-audit"),
				Action:      "applied",
			},
		},
		BlockedSkills: []RejectedSkill{rejectedSkill},
		Errors:        []string{"partial warning"},
	}
	var gotCfgRes OrcaConfigureResult
	cfgResMap := roundTrip("OrcaConfigureResult", cfgRes, &gotCfgRes)
	if !reflect.DeepEqual(gotCfgRes, cfgRes) {
		t.Fatalf("OrcaConfigureResult round-trip mismatch: %+v != %+v", gotCfgRes, cfgRes)
	}
	for _, k := range []string{"workspace", "target_harnesses", "mcp_results", "skill_results", "blocked_skills", "errors"} {
		if _, ok := cfgResMap[k]; !ok {
			t.Fatalf("OrcaConfigureResult missing JSON key %q", k)
		}
	}
}

func filepathJoinLike(base, rel string) string {
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(rel, "/")
}

func TestComputePluginSHA256AndDependenciesJSON(t *testing.T) {
	p1 := AntigravityPlugin{
		Slug:         "demo-plugin",
		Name:         "demo-plugin",
		ManifestJSON: `{"name":"demo-plugin","version":"1.0.0"}`,
		Readme:       "# Demo Plugin",
		MCPConfig:    `{"mcpServers":{"docs":{"command":"npx","args":["-y","docs-mcp"]}}}`,
		HooksJSON:    `{"PreToolUse":[]}`,
		Rules: map[string]string{
			"rules/AGENTS.md": "Use strict mode.",
			"rules/safety.md": "Never leak keys.",
		},
		Agents: map[string]string{
			"agents/reviewer.md": "# Reviewer",
		},
		ExtraFiles: map[string]string{
			"assets/logo.svg": "<svg/>",
		},
		Skills: []Skill{
			{Slug: "beta", Name: "beta", Content: "---\nname: beta\n---\nBeta body."},
			{Slug: "alpha", Name: "alpha", Content: "---\nname: alpha\n---\nAlpha body."},
		},
	}
	p2 := p1
	// Reverse skills slice and use nil ExtraFiles edge vs populated copy -> skills order invariance must hold.
	p2.Skills = []Skill{p1.Skills[1], p1.Skills[0]}

	h1 := ComputePluginSHA256(p1)
	h2 := ComputePluginSHA256(p2)
	if len(h1) != 64 {
		t.Fatalf("expected 64-char digest, got %d", len(h1))
	}
	if h1 != h2 {
		t.Fatalf("expected skill-order invariant ComputePluginSHA256: %s != %s", h1, h2)
	}
	p2.HooksJSON = `{"PreToolUse":[{"command":"echo hi"}]}`
	if ComputePluginSHA256(p2) == h1 {
		t.Fatal("expected hooks change to change ComputePluginSHA256")
	}

	mcp := MCPServer{
		Slug:      "dep-mcp",
		Name:      "Dep MCP",
		Transport: TransportStdio,
		Command:   "ripgrep-mcp",
		Dependencies: []MCPDependency{
			{
				Name:       "ripgrep",
				Kind:       "binary",
				CheckCmd:   "rg",
				VersionArg: "--version",
				Package:    "ripgrep",
				Packages: map[string]string{
					"brew":   "ripgrep",
					"winget": "BurntSushi.ripgrep.MSVC",
					"apt":    "ripgrep",
				},
			},
		},
	}
	raw, err := json.Marshal(mcp)
	if err != nil {
		t.Fatalf("json.Marshal(MCPServer) err = %v", err)
	}
	var got MCPServer
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("json.Unmarshal(MCPServer) err = %v", err)
	}
	if !reflect.DeepEqual(got.Dependencies, mcp.Dependencies) {
		t.Fatalf("MCP dependencies round-trip mismatch: %+v != %+v", got.Dependencies, mcp.Dependencies)
	}
}
