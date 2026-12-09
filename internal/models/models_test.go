package models

import (
	"encoding/json"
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
