package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/zer0touch/mcp-pita/internal/models"
)

func openTestStores(t *testing.T, fn func(t *testing.T, st *Store)) {
	t.Helper()

	t.Run("memory", func(t *testing.T) {
		st, err := Open(":memory:", "")
		if err != nil {
			t.Fatalf("Open(:memory:) error = %v", err)
		}
		defer st.Close()
		fn(t, st)
	})

	t.Run("file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "nested", "pita.db")
		st, err := Open(path, "")
		if err != nil {
			t.Fatalf("Open(%q) error = %v", path, err)
		}
		defer st.Close()
		fn(t, st)
	})
}

func assertRegisteredDriver(t *testing.T, target string) {
	t.Helper()
	for _, d := range sql.Drivers() {
		if d == target {
			return
		}
	}
	t.Fatalf("expected SQL driver %q to be registered, registered=%v", target, sql.Drivers())
}

func TestOpen_DefaultsPragmasAndDrivers(t *testing.T) {
	assertRegisteredDriver(t, "sqlite")
	assertRegisteredDriver(t, "libsql")

	t.Run("memory pragmas", func(t *testing.T) {
		st, err := Open(":memory:", "")
		if err != nil {
			t.Fatalf("Open(:memory:) error = %v", err)
		}
		defer st.Close()

		if st.DriverName() != "sqlite" {
			t.Fatalf("DriverName() = %q, want sqlite", st.DriverName())
		}
		if st.DSN() != ":memory:" {
			t.Fatalf("DSN() = %q, want :memory:", st.DSN())
		}

		var fk, busy int
		var journal string
		if err := st.db.QueryRow("PRAGMA foreign_keys;").Scan(&fk); err != nil {
			t.Fatalf("PRAGMA foreign_keys scan error = %v", err)
		}
		if err := st.db.QueryRow("PRAGMA busy_timeout;").Scan(&busy); err != nil {
			t.Fatalf("PRAGMA busy_timeout scan error = %v", err)
		}
		if err := st.db.QueryRow("PRAGMA journal_mode;").Scan(&journal); err != nil {
			t.Fatalf("PRAGMA journal_mode scan error = %v", err)
		}
		if fk != 1 {
			t.Fatalf("foreign_keys = %d, want 1", fk)
		}
		if busy != 5000 {
			t.Fatalf("busy_timeout = %d, want 5000", busy)
		}
		if journal != "memory" {
			t.Fatalf("journal_mode = %q, want memory", journal)
		}
	})

	t.Run("file pragmas and persistence", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "catalogue.db")
		st, err := Open(dbPath, "")
		if err != nil {
			t.Fatalf("Open(%q) error = %v", dbPath, err)
		}

		var fk, busy int
		var journal string
		if err := st.db.QueryRow("PRAGMA foreign_keys;").Scan(&fk); err != nil {
			t.Fatalf("PRAGMA foreign_keys error = %v", err)
		}
		if err := st.db.QueryRow("PRAGMA busy_timeout;").Scan(&busy); err != nil {
			t.Fatalf("PRAGMA busy_timeout error = %v", err)
		}
		if err := st.db.QueryRow("PRAGMA journal_mode;").Scan(&journal); err != nil {
			t.Fatalf("PRAGMA journal_mode error = %v", err)
		}
		if fk != 1 || busy != 5000 || journal != "wal" {
			t.Fatalf("unexpected pragmas fk=%d busy=%d journal=%q", fk, busy, journal)
		}

		ctx := context.Background()
		err = st.UpsertMCP(ctx, &models.MCPServer{
			Slug:      "persisted",
			Name:      "Persisted",
			Transport: models.TransportStdio,
			Command:   "echo",
		})
		if err != nil {
			t.Fatalf("UpsertMCP error = %v", err)
		}
		if err := st.Close(); err != nil {
			t.Fatalf("Close error = %v", err)
		}
		// Closing twice should be harmless.
		if err := st.Close(); err != nil {
			t.Fatalf("second Close error = %v", err)
		}

		reopened, err := Open(dbPath, "")
		if err != nil {
			t.Fatalf("reopen Open(%q) error = %v", dbPath, err)
		}
		defer reopened.Close()

		got, err := reopened.GetMCPBySlug(ctx, "persisted")
		if err != nil {
			t.Fatalf("GetMCPBySlug after reopen error = %v", err)
		}
		if got.Name != "Persisted" {
			t.Fatalf("got Name = %q, want Persisted", got.Name)
		}
	})

	t.Run("default empty dsn uses home .mcp-pita/pita.db", func(t *testing.T) {
		tempHome := t.TempDir()
		t.Setenv("HOME", tempHome)

		st, err := Open("", "")
		if err != nil {
			t.Fatalf("Open(\"\", \"\") error = %v", err)
		}
		defer st.Close()

		wantPath := filepath.Join(tempHome, ".mcp-pita", "pita.db")
		if st.DSN() != wantPath {
			t.Fatalf("DSN() = %q, want %q", st.DSN(), wantPath)
		}
		info, err := os.Stat(filepath.Dir(wantPath))
		if err != nil || !info.IsDir() {
			t.Fatalf("expected parent dir %q to exist: err=%v", filepath.Dir(wantPath), err)
		}
	})

	t.Run("mode=memory uri skips WAL", func(t *testing.T) {
		st, err := Open("file:pita_mode_mem?mode=memory&cache=shared", "")
		if err != nil {
			t.Fatalf("Open(mode=memory) error = %v", err)
		}
		defer st.Close()

		var fk, busy int
		var journal string
		if err := st.db.QueryRow("PRAGMA foreign_keys;").Scan(&fk); err != nil {
			t.Fatalf("PRAGMA foreign_keys error = %v", err)
		}
		if err := st.db.QueryRow("PRAGMA busy_timeout;").Scan(&busy); err != nil {
			t.Fatalf("PRAGMA busy_timeout error = %v", err)
		}
		if err := st.db.QueryRow("PRAGMA journal_mode;").Scan(&journal); err != nil {
			t.Fatalf("PRAGMA journal_mode error = %v", err)
		}
		if fk != 1 || busy != 5000 || journal != "memory" {
			t.Fatalf("unexpected pragmas fk=%d busy=%d journal=%q", fk, busy, journal)
		}
	})

	t.Run("remote libsql driver and auth header", func(t *testing.T) {
		var mu sync.Mutex
		var seenAuth []string
		var pipelineCalls int

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v2/pipeline" {
				http.NotFound(w, r)
				return
			}
			mu.Lock()
			seenAuth = append(seenAuth, r.Header.Get("Authorization"))
			pipelineCalls++
			mu.Unlock()

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"baton":"test-baton","results":[{"type":"ok","response":{"type":"execute","result":{"cols":[],"rows":[],"affected_row_count":0,"last_insert_rowid":null}}}]}`))
		}))
		defer srv.Close()

		st, err := Open(srv.URL, "remote-token")
		if err != nil {
			t.Fatalf("Open(remote) error = %v", err)
		}
		defer st.Close()

		if st.DriverName() != "turso/libsql" {
			t.Fatalf("DriverName() = %q, want turso/libsql", st.DriverName())
		}
		if st.DSN() != srv.URL {
			t.Fatalf("DSN() = %q, want %q", st.DSN(), srv.URL)
		}

		mu.Lock()
		defer mu.Unlock()
		if pipelineCalls < 2 {
			t.Fatalf("expected ping + migration pipeline calls, got %d", pipelineCalls)
		}
		for _, auth := range seenAuth {
			if auth != "Bearer remote-token" {
				t.Fatalf("Authorization header = %q, want %q", auth, "Bearer remote-token")
			}
		}
	})

	t.Run("remote libsql failure returns error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		}))
		defer srv.Close()

		if _, err := Open(srv.URL, "bad-token"); err == nil {
			t.Fatal("expected error when remote libsql server returns 401")
		}
	})
}

func TestResolveLibSQLDSN(t *testing.T) {
	tests := []struct {
		name         string
		dsn          string
		token        string
		wantDriver   string
		wantRemote   bool
		wantToken    string
		wantExactDSN string
		wantErr      bool
	}{
		{
			name:       "libsql with token",
			dsn:        "libsql://pita-org.turso.io",
			token:      "secret-jwt",
			wantDriver: "libsql",
			wantRemote: true,
			wantToken:  "secret-jwt",
		},
		{
			name:       "https with token and existing query",
			dsn:        "https://pita-org.turso.io?tls=1",
			token:      "tok-https",
			wantDriver: "libsql",
			wantRemote: true,
			wantToken:  "tok-https",
		},
		{
			name:         "http without token",
			dsn:          "http://127.0.0.1:8080",
			token:        "",
			wantDriver:   "libsql",
			wantRemote:   true,
			wantExactDSN: "http://127.0.0.1:8080",
		},
		{
			name:       "wss with token",
			dsn:        "wss://pita-org.turso.io",
			token:      "tok-wss",
			wantDriver: "libsql",
			wantRemote: true,
			wantToken:  "tok-wss",
		},
		{
			name:         "existing authToken is preserved without duplication",
			dsn:          "libsql://pita-org.turso.io?authToken=existing-tok",
			token:        "new-tok",
			wantDriver:   "libsql",
			wantRemote:   true,
			wantExactDSN: "libsql://pita-org.turso.io?authToken=existing-tok",
			wantToken:    "existing-tok",
		},
		{
			name:         "existing auth_token is preserved without adding authToken",
			dsn:          "libsql://pita-org.turso.io?auth_token=snake-tok",
			token:        "new-tok",
			wantDriver:   "libsql",
			wantRemote:   true,
			wantExactDSN: "libsql://pita-org.turso.io?auth_token=snake-tok",
		},
		{
			name:         "local file path",
			dsn:          "/var/lib/mcp-pita/pita.db",
			token:        "ignored-token",
			wantDriver:   "sqlite",
			wantRemote:   false,
			wantExactDSN: "/var/lib/mcp-pita/pita.db",
		},
		{
			name:         "in-memory sqlite",
			dsn:          ":memory:",
			token:        "ignored-token",
			wantDriver:   "sqlite",
			wantRemote:   false,
			wantExactDSN: ":memory:",
		},
		{
			name:         "sqlite file URI mode=memory",
			dsn:          "file:pita?mode=memory&cache=shared",
			token:        "",
			wantDriver:   "sqlite",
			wantRemote:   false,
			wantExactDSN: "file:pita?mode=memory&cache=shared",
		},
		{
			name:    "invalid remote url",
			dsn:     "https://[::1",
			token:   "tok",
			wantErr: true,
		},
		{
			name:    "remote url missing host",
			dsn:     "libsql://",
			token:   "tok",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			driver, finalDSN, isRemote, err := ResolveLibSQLDSN(tc.dsn, tc.token)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for dsn=%q, got nil (finalDSN=%q)", tc.dsn, finalDSN)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveLibSQLDSN(%q, %q) unexpected error = %v", tc.dsn, tc.token, err)
			}
			if driver != tc.wantDriver {
				t.Fatalf("driver = %q, want %q", driver, tc.wantDriver)
			}
			if isRemote != tc.wantRemote {
				t.Fatalf("isRemote = %v, want %v", isRemote, tc.wantRemote)
			}
			if tc.wantExactDSN != "" && finalDSN != tc.wantExactDSN {
				t.Fatalf("finalDSN = %q, want %q", finalDSN, tc.wantExactDSN)
			}
			if tc.wantToken != "" {
				parsed, err := url.Parse(finalDSN)
				if err != nil {
					t.Fatalf("parse finalDSN %q error = %v", finalDSN, err)
				}
				vals := parsed.Query()["authToken"]
				if len(vals) != 1 || vals[0] != tc.wantToken {
					t.Fatalf("authToken query values = %v, want [%q]", vals, tc.wantToken)
				}
			}
		})
	}
}

func TestMCP_CRUDAndFilters(t *testing.T) {
	openTestStores(t, func(t *testing.T, st *Store) {
		ctx := context.Background()

		if _, err := st.GetMCPBySlug(ctx, "does-not-exist"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("GetMCPBySlug missing error = %v, want ErrNotFound", err)
		}
		if err := st.DeleteMCP(ctx, "does-not-exist"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("DeleteMCP missing error = %v, want ErrNotFound", err)
		}

		// Invalid empty slug must error.
		if err := st.UpsertMCP(ctx, &models.MCPServer{Slug: "---!!!"}); err == nil {
			t.Fatal("expected error when slug normalizes to empty")
		}

		scannedAt := time.Date(2026, 12, 9, 10, 0, 0, 123456000, time.UTC)
		fs := &models.MCPServer{
			Slug:        "  My_FileSystem.MCP  ",
			Name:        "Filesystem Server",
			Description: "Reads workspace files safely",
			Transport:   models.TransportStdio,
			Command:     "npx",
			Args:        []string{"-y", "@modelcontextprotocol/server-filesystem", "/workspace"},
			Env:         map[string]string{"NODE_ENV": "production"},
			Cwd:         "/workspace",
			Tags:        []string{"files", "local"},
			Source:      "manual",
			Validated:   true,
			Validation: &models.ValidationReport{
				Status:       models.StatusPass,
				RiskScore:    0,
				Summary:      "Clean",
				Findings:     []models.ValidationFinding{},
				CheckedRules: 5,
				ScannedAt:    scannedAt,
			},
			Shareable: true,
		}
		if err := st.UpsertMCP(ctx, fs); err != nil {
			t.Fatalf("UpsertMCP(fs) error = %v", err)
		}
		if fs.Slug != "my-filesystem-mcp" {
			t.Fatalf("normalized Slug = %q, want my-filesystem-mcp", fs.Slug)
		}
		if fs.ID == "" || fs.CreatedAt.IsZero() || fs.UpdatedAt.IsZero() {
			t.Fatalf("expected ID/CreatedAt/UpdatedAt to be populated: %+v", fs)
		}

		origID := fs.ID
		origCreated := fs.CreatedAt

		got, err := st.GetMCPBySlug(ctx, "My_FileSystem.MCP")
		if err != nil {
			t.Fatalf("GetMCPBySlug error = %v", err)
		}
		if !reflect.DeepEqual(got, fs) {
			t.Fatalf("round-tripped MCPServer mismatch:\n got: %+v\nwant: %+v", got, fs)
		}

		// Wait briefly so UpdatedAt advances strictly on update.
		time.Sleep(2 * time.Millisecond)

		updated := &models.MCPServer{
			Slug:        "my-filesystem-mcp",
			Name:        "Filesystem Server v2",
			Description: "Updated description",
			Transport:   models.TransportStdio,
			Command:     "uvx",
			Args:        []string{"mcp-fs"},
			Tags:        []string{"files", "updated"},
			Validated:   true,
			Shareable:   false,
		}
		if err := st.UpsertMCP(ctx, updated); err != nil {
			t.Fatalf("UpsertMCP(update) error = %v", err)
		}
		if updated.ID != origID {
			t.Fatalf("update changed ID from %q to %q", origID, updated.ID)
		}
		if !updated.CreatedAt.Equal(origCreated) {
			t.Fatalf("update did not preserve CreatedAt: got=%v want=%v", updated.CreatedAt, origCreated)
		}
		if !updated.UpdatedAt.After(origCreated) {
			t.Fatalf("expected UpdatedAt (%v) > CreatedAt (%v)", updated.UpdatedAt, origCreated)
		}

		// Add additional MCP servers to test filtering & deterministic sorting.
		remoteHTTP := &models.MCPServer{
			Slug:        "alpha-search",
			Name:        "Alpha Search",
			Description: "Web search over HTTP",
			Transport:   models.TransportHTTP,
			URL:         "https://search.example.com/mcp",
			Headers:     map[string]string{"Authorization": "Bearer xyz"},
			Tags:        []string{"search", "web"},
			Validated:   true,
			Shareable:   true,
		}
		sseServer := &models.MCPServer{
			Slug:        "zeta-events",
			Name:        "Zeta Events",
			Description: "SSE event stream",
			Transport:   models.TransportSSE,
			URL:         "https://events.example.com/sse",
			Tags:        []string{"events", "Web"},
			Validated:   false,
			Shareable:   true,
		}
		if err := st.UpsertMCP(ctx, remoteHTTP); err != nil {
			t.Fatalf("UpsertMCP(remoteHTTP) error = %v", err)
		}
		if err := st.UpsertMCP(ctx, sseServer); err != nil {
			t.Fatalf("UpsertMCP(sseServer) error = %v", err)
		}

		all, err := st.ListMCPs(ctx, models.MCPFilter{})
		if err != nil {
			t.Fatalf("ListMCPs(all) error = %v", err)
		}
		if len(all) != 3 {
			t.Fatalf("len(all) = %d, want 3", len(all))
		}
		if all[0].Slug != "alpha-search" || all[1].Slug != "my-filesystem-mcp" || all[2].Slug != "zeta-events" {
			t.Fatalf("unexpected deterministic order: %q, %q, %q", all[0].Slug, all[1].Slug, all[2].Slug)
		}

		byQuery, err := st.ListMCPs(ctx, models.MCPFilter{Query: "SEARCH"})
		if err != nil || len(byQuery) != 1 || byQuery[0].Slug != "alpha-search" {
			t.Fatalf("ListMCPs(Query) = %+v, err=%v", byQuery, err)
		}

		byTag, err := st.ListMCPs(ctx, models.MCPFilter{Tag: "web"})
		if err != nil || len(byTag) != 2 {
			t.Fatalf("ListMCPs(Tag=web) len=%d err=%v", len(byTag), err)
		}
		// Partial tag should not match.
		byPartialTag, err := st.ListMCPs(ctx, models.MCPFilter{Tag: "file"})
		if err != nil || byPartialTag == nil || len(byPartialTag) != 0 {
			t.Fatalf("ListMCPs(Tag=file) = %#v, err=%v", byPartialTag, err)
		}

		byTransport, err := st.ListMCPs(ctx, models.MCPFilter{Transport: models.TransportSSE})
		if err != nil || len(byTransport) != 1 || byTransport[0].Slug != "zeta-events" {
			t.Fatalf("ListMCPs(Transport=sse) = %+v, err=%v", byTransport, err)
		}

		validatedOnly, err := st.ListMCPs(ctx, models.MCPFilter{ValidatedOnly: true})
		if err != nil || len(validatedOnly) != 2 {
			t.Fatalf("ListMCPs(ValidatedOnly) len=%d err=%v", len(validatedOnly), err)
		}

		shareableAndValidated, err := st.ListMCPs(ctx, models.MCPFilter{ValidatedOnly: true, ShareableOnly: true})
		if err != nil || len(shareableAndValidated) != 1 || shareableAndValidated[0].Slug != "alpha-search" {
			t.Fatalf("ListMCPs(ValidatedOnly+ShareableOnly) = %+v, err=%v", shareableAndValidated, err)
		}

		if err := st.DeleteMCP(ctx, "alpha-search"); err != nil {
			t.Fatalf("DeleteMCP error = %v", err)
		}
		if _, err := st.GetMCPBySlug(ctx, "alpha-search"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("GetMCPBySlug after delete = %v, want ErrNotFound", err)
		}
		if err := st.DeleteMCP(ctx, "alpha-search"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("second DeleteMCP = %v, want ErrNotFound", err)
		}
	})
}

func TestSkill_CRUDFiltersAndValidationRoundTrip(t *testing.T) {
	openTestStores(t, func(t *testing.T, st *Store) {
		ctx := context.Background()

		if _, err := st.GetSkillBySlug(ctx, "missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("GetSkillBySlug missing = %v, want ErrNotFound", err)
		}
		if err := st.DeleteSkill(ctx, "missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("DeleteSkill missing = %v, want ErrNotFound", err)
		}

		scannedAt := time.Date(2026, 12, 9, 11, 15, 30, 500000000, time.UTC)
		files := map[string]string{
			"scripts/check.sh": "#!/bin/sh\necho ok\n",
			"templates/pr.md":  "## Checklist\n",
		}
		report := &models.ValidationReport{
			Status:    models.StatusWarn,
			RiskScore: 25,
			Summary:   "Minor warning in script",
			Findings: []models.ValidationFinding{
				{
					RuleID:      "NET-001",
					Category:    "network",
					Severity:    models.SeverityMedium,
					Title:       "Outbound call",
					Message:     "Uses curl head request",
					File:        "scripts/check.sh",
					Line:        2,
					Match:       "curl -I https://example.com",
					Remediation: "Document endpoint",
				},
			},
			CheckedRules: 24,
			ScannedAt:    scannedAt,
		}

		sk := &models.Skill{
			Slug:             "Go_Code.Reviewer",
			Name:             "Go Code Reviewer",
			Description:      "Reviews Go patches for idioms",
			Version:          "1.2.0",
			Author:           "zer0touch",
			Content:          "# Go Code Reviewer\nReview thoroughly.",
			Files:            files,
			Tags:             []string{"go", "review"},
			Source:           "local",
			ValidationStatus: models.StatusWarn,
			RiskScore:        25,
			Validation:       report,
			Shareable:        true,
		}
		if err := st.UpsertSkill(ctx, sk); err != nil {
			t.Fatalf("UpsertSkill error = %v", err)
		}
		if sk.Slug != "go-code-reviewer" {
			t.Fatalf("Slug = %q, want go-code-reviewer", sk.Slug)
		}
		wantSHA := models.ComputeSkillSHA256(sk.Content, files)
		if sk.SHA256 != wantSHA {
			t.Fatalf("SHA256 = %q, want %q", sk.SHA256, wantSHA)
		}

		got, err := st.GetSkillBySlug(ctx, "go-code-reviewer")
		if err != nil {
			t.Fatalf("GetSkillBySlug error = %v", err)
		}
		if !reflect.DeepEqual(got, sk) {
			t.Fatalf("round-tripped Skill mismatch:\n got: %+v\nwant: %+v", got, sk)
		}

		origCreated := sk.CreatedAt
		origID := sk.ID
		time.Sleep(2 * time.Millisecond)

		updated := &models.Skill{
			Slug:             "go-code-reviewer",
			Name:             "Go Code Reviewer v2",
			Content:          "# Updated",
			Files:            map[string]string{"README.md": "hi"},
			Tags:             []string{"go"},
			ValidationStatus: models.StatusPass,
			RiskScore:        0,
			Shareable:        true,
		}
		if err := st.UpsertSkill(ctx, updated); err != nil {
			t.Fatalf("UpsertSkill(update) error = %v", err)
		}
		if updated.ID != origID || !updated.CreatedAt.Equal(origCreated) {
			t.Fatalf("expected ID and CreatedAt preserved on update: got (%q, %v), want (%q, %v)",
				updated.ID, updated.CreatedAt, origID, origCreated)
		}
		if !updated.UpdatedAt.After(origCreated) {
			t.Fatalf("expected UpdatedAt > CreatedAt")
		}
		if updated.SHA256 != models.ComputeSkillSHA256(updated.Content, updated.Files) {
			t.Fatalf("expected SHA256 recomputed when empty on update")
		}

		// Insert warn, fail, and pending skills for filter verification.
		warnSkill := &models.Skill{
			Slug:             "warn-skill",
			Name:             "Warn Skill",
			Description:      "Has a medium warning",
			Content:          "# warn",
			Tags:             []string{"security"},
			ValidationStatus: models.StatusWarn,
			RiskScore:        25,
			Shareable:        false,
		}
		failSkill := &models.Skill{
			Slug:             "fail-skill",
			Name:             "Malicious Skill",
			Description:      "Fails security scan",
			Content:          "# bad",
			Tags:             []string{"security"},
			ValidationStatus: models.StatusFail,
			RiskScore:        95,
			Shareable:        false,
		}
		pendingSkill := &models.Skill{
			Slug:        "pending-skill",
			Name:        "Pending Skill",
			Description: "Not yet scanned",
			Content:     "# pending",
			Tags:        []string{"draft"},
			Shareable:   false,
		}
		for _, item := range []*models.Skill{warnSkill, failSkill, pendingSkill} {
			if err := st.UpsertSkill(ctx, item); err != nil {
				t.Fatalf("UpsertSkill(%s) error = %v", item.Slug, err)
			}
		}

		validatedOnly, err := st.ListSkills(ctx, models.SkillFilter{ValidatedOnly: true})
		if err != nil {
			t.Fatalf("ListSkills(ValidatedOnly) error = %v", err)
		}
		if len(validatedOnly) != 2 || validatedOnly[0].Slug != "go-code-reviewer" || validatedOnly[1].Slug != "warn-skill" {
			t.Fatalf("unexpected ValidatedOnly results: %+v", validatedOnly)
		}

		failOnly, err := st.ListSkills(ctx, models.SkillFilter{Status: models.StatusFail})
		if err != nil || len(failOnly) != 1 || failOnly[0].Slug != "fail-skill" {
			t.Fatalf("ListSkills(StatusFail) = %+v, err=%v", failOnly, err)
		}

		conflictFilter, err := st.ListSkills(ctx, models.SkillFilter{Status: models.StatusFail, ValidatedOnly: true})
		if err != nil || len(conflictFilter) != 0 {
			t.Fatalf("ListSkills(StatusFail+ValidatedOnly) = %+v, err=%v", conflictFilter, err)
		}

		shareableOnly, err := st.ListSkills(ctx, models.SkillFilter{ShareableOnly: true})
		if err != nil || len(shareableOnly) != 1 || shareableOnly[0].Slug != "go-code-reviewer" {
			t.Fatalf("ListSkills(ShareableOnly) = %+v, err=%v", shareableOnly, err)
		}

		byQueryAndTag, err := st.ListSkills(ctx, models.SkillFilter{Query: "MEDIUM", Tag: "security"})
		if err != nil || len(byQueryAndTag) != 1 || byQueryAndTag[0].Slug != "warn-skill" {
			t.Fatalf("ListSkills(Query+Tag) = %+v, err=%v", byQueryAndTag, err)
		}

		if err := st.DeleteSkill(ctx, "fail-skill"); err != nil {
			t.Fatalf("DeleteSkill error = %v", err)
		}
		if _, err := st.GetSkillBySlug(ctx, "fail-skill"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("GetSkillBySlug after delete = %v, want ErrNotFound", err)
		}
	})
}

func TestInstallations_UpsertFilterDelete(t *testing.T) {
	openTestStores(t, func(t *testing.T, st *Store) {
		ctx := context.Background()

		inst1 := &models.Installation{
			ItemType:      "mcp",
			ItemSlug:      "FileSystem",
			HarnessID:     "antigravity",
			Scope:         models.ScopeGlobal,
			TargetPath:    "/home/user/.gemini/antigravity/mcp_config.json",
			InstalledHash: "hash-v1",
		}
		if err := st.RecordInstallation(ctx, inst1); err != nil {
			t.Fatalf("RecordInstallation(inst1) error = %v", err)
		}
		if inst1.ID == "" || inst1.ItemSlug != "filesystem" || inst1.InstalledAt.IsZero() {
			t.Fatalf("unexpected recorded inst1: %+v", inst1)
		}

		origID := inst1.ID
		origInstalledAt := inst1.InstalledAt
		time.Sleep(2 * time.Millisecond)

		// Upsert same tuple should update target/hash/updated_at without creating duplicate.
		inst1Upsert := &models.Installation{
			ItemType:      "mcp",
			ItemSlug:      "filesystem",
			HarnessID:     "antigravity",
			Scope:         models.ScopeGlobal,
			TargetPath:    "/home/user/.gemini/antigravity/mcp_config.json",
			InstalledHash: "hash-v2",
		}
		if err := st.RecordInstallation(ctx, inst1Upsert); err != nil {
			t.Fatalf("RecordInstallation(upsert) error = %v", err)
		}
		if inst1Upsert.ID != origID || !inst1Upsert.InstalledAt.Equal(origInstalledAt) {
			t.Fatalf("expected ID and InstalledAt preserved on upsert: got (%q, %v), want (%q, %v)",
				inst1Upsert.ID, inst1Upsert.InstalledAt, origID, origInstalledAt)
		}
		if !inst1Upsert.UpdatedAt.After(origInstalledAt) {
			t.Fatalf("expected UpdatedAt (%v) > InstalledAt (%v)", inst1Upsert.UpdatedAt, origInstalledAt)
		}

		// Record distinct project installation and skill installation.
		inst2 := &models.Installation{
			ItemType:      "mcp",
			ItemSlug:      "filesystem",
			HarnessID:     "claude-code",
			Scope:         models.ScopeProject,
			ProjectPath:   "/work/repo-a",
			TargetPath:    "/work/repo-a/.mcp.json",
			InstalledHash: "hash-proj",
		}
		inst3 := &models.Installation{
			ItemType:      "skill",
			ItemSlug:      "go-reviewer",
			HarnessID:     "antigravity",
			Scope:         models.ScopeGlobal,
			TargetPath:    "/home/user/.agents/skills/go-reviewer",
			InstalledHash: "sha-skill",
		}
		if err := st.RecordInstallation(ctx, inst2); err != nil {
			t.Fatalf("RecordInstallation(inst2) error = %v", err)
		}
		if err := st.RecordInstallation(ctx, inst3); err != nil {
			t.Fatalf("RecordInstallation(inst3) error = %v", err)
		}

		all, err := st.ListInstallations(ctx, models.InstallFilter{})
		if err != nil || len(all) != 3 {
			t.Fatalf("ListInstallations(all) len=%d err=%v", len(all), err)
		}

		byHarness, err := st.ListInstallations(ctx, models.InstallFilter{HarnessID: "antigravity"})
		if err != nil || len(byHarness) != 2 {
			t.Fatalf("ListInstallations(antigravity) len=%d err=%v", len(byHarness), err)
		}

		byProject, err := st.ListInstallations(ctx, models.InstallFilter{
			ItemType:    "mcp",
			ItemSlug:    "filesystem",
			Scope:       models.ScopeProject,
			ProjectPath: "/work/repo-a",
		})
		if err != nil || len(byProject) != 1 || byProject[0].InstalledHash != "hash-proj" {
			t.Fatalf("ListInstallations(project) = %+v, err=%v", byProject, err)
		}

		if err := st.DeleteInstallation(ctx, "mcp", "filesystem", "antigravity", models.ScopeGlobal, ""); err != nil {
			t.Fatalf("DeleteInstallation error = %v", err)
		}
		if err := st.DeleteInstallation(ctx, "mcp", "filesystem", "antigravity", models.ScopeGlobal, ""); !errors.Is(err, ErrNotFound) {
			t.Fatalf("second DeleteInstallation = %v, want ErrNotFound", err)
		}
	})
}

func TestPeers_CRUDAndUniqueConstraints(t *testing.T) {
	openTestStores(t, func(t *testing.T, st *Store) {
		ctx := context.Background()

		if _, err := st.GetPeer(ctx, "missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("GetPeer missing = %v, want ErrNotFound", err)
		}
		if _, err := st.GetPeerByNameOrURL(ctx, "https://missing.example.com"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("GetPeerByNameOrURL missing = %v, want ErrNotFound", err)
		}
		if err := st.DeletePeer(ctx, "missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("DeletePeer missing = %v, want ErrNotFound", err)
		}

		p1 := &models.SyncPeer{
			Name:     "alpha",
			URL:      "https://alpha.example.com:8443",
			APIToken: "secret-peer-token",
			AutoSync: true,
		}
		p2 := &models.SyncPeer{
			Name:     "beta",
			URL:      "http://192.168.1.50:7337",
			AutoSync: false,
		}
		if err := st.AddPeer(ctx, p1); err != nil {
			t.Fatalf("AddPeer(p1) error = %v", err)
		}
		if err := st.AddPeer(ctx, p2); err != nil {
			t.Fatalf("AddPeer(p2) error = %v", err)
		}
		if !p1.HasToken || p2.HasToken {
			t.Fatalf("unexpected HasToken flags: p1=%v p2=%v", p1.HasToken, p2.HasToken)
		}

		// Duplicate name and duplicate URL must fail.
		if err := st.AddPeer(ctx, &models.SyncPeer{Name: "alpha", URL: "https://other.example.com"}); err == nil {
			t.Fatal("expected error for duplicate peer name")
		}
		if err := st.AddPeer(ctx, &models.SyncPeer{Name: "gamma", URL: "https://alpha.example.com:8443"}); err == nil {
			t.Fatal("expected error for duplicate peer URL")
		}

		gotByID, err := st.GetPeer(ctx, p1.ID)
		if err != nil || gotByID.Name != "alpha" || !gotByID.HasToken || gotByID.APIToken != "secret-peer-token" {
			t.Fatalf("GetPeer(ID) = %+v, err=%v", gotByID, err)
		}
		gotByName, err := st.GetPeer(ctx, "beta")
		if err != nil || gotByName.ID != p2.ID || gotByName.HasToken {
			t.Fatalf("GetPeer(Name) = %+v, err=%v", gotByName, err)
		}

		gotByURL, err := st.GetPeerByNameOrURL(ctx, "https://alpha.example.com:8443/")
		if err != nil || gotByURL.ID != p1.ID {
			t.Fatalf("GetPeerByNameOrURL(URL with slash) = %+v, err=%v", gotByURL, err)
		}

		syncTime := time.Date(2026, 12, 9, 12, 30, 0, 0, time.UTC)
		if err := st.UpdatePeerSyncStatus(ctx, p1.ID, syncTime, "ok: 3 mcps, 2 skills"); err != nil {
			t.Fatalf("UpdatePeerSyncStatus error = %v", err)
		}
		if err := st.UpdatePeerSyncStatus(ctx, "unknown-id", syncTime, "err"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("UpdatePeerSyncStatus missing = %v, want ErrNotFound", err)
		}

		peers, err := st.ListPeers(ctx)
		if err != nil || len(peers) != 2 {
			t.Fatalf("ListPeers = %+v, err=%v", peers, err)
		}
		if peers[0].Name != "alpha" || !peers[0].HasToken || peers[0].LastSyncAt == nil || !peers[0].LastSyncAt.Equal(syncTime) || peers[0].LastStatus != "ok: 3 mcps, 2 skills" {
			t.Fatalf("unexpected alpha peer state: %+v", peers[0])
		}
		if peers[1].Name != "beta" || peers[1].HasToken || peers[1].LastSyncAt != nil {
			t.Fatalf("unexpected beta peer state: %+v", peers[1])
		}

		if err := st.DeletePeer(ctx, "beta"); err != nil {
			t.Fatalf("DeletePeer error = %v", err)
		}
		if _, err := st.GetPeer(ctx, p2.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("GetPeer after delete = %v, want ErrNotFound", err)
		}
	})
}

func TestAuditAndStats(t *testing.T) {
	openTestStores(t, func(t *testing.T, st *Store) {
		ctx := context.Background()

		emptyStats, err := st.Stats(ctx)
		if err != nil {
			t.Fatalf("Stats(empty) error = %v", err)
		}
		if emptyStats != (models.CatalogueStats{}) {
			t.Fatalf("expected all-zero stats on empty DB, got %+v", emptyStats)
		}

		// Verify default limit (100) and newest-first ordering.
		for i := 1; i <= 105; i++ {
			if err := st.AppendAudit(ctx, "test_action", fmt.Sprintf("target-%03d", i), "details"); err != nil {
				t.Fatalf("AppendAudit(%d) error = %v", i, err)
			}
		}

		defaultEntries, err := st.ListAudit(ctx, 0)
		if err != nil {
			t.Fatalf("ListAudit(0) error = %v", err)
		}
		if len(defaultEntries) != 100 {
			t.Fatalf("len(defaultEntries) = %d, want 100", len(defaultEntries))
		}
		if defaultEntries[0].Target != "target-105" || defaultEntries[99].Target != "target-006" {
			t.Fatalf("unexpected newest-first ordering: first=%q last=%q", defaultEntries[0].Target, defaultEntries[99].Target)
		}

		limited, err := st.ListAudit(ctx, 3)
		if err != nil || len(limited) != 3 {
			t.Fatalf("ListAudit(3) len=%d err=%v", len(limited), err)
		}
		if limited[0].Target != "target-105" || limited[1].Target != "target-104" || limited[2].Target != "target-103" {
			t.Fatalf("unexpected ListAudit(3) targets: %+v", limited)
		}

		// Populate catalogue entities and verify Stats().
		mcps := []*models.MCPServer{
			{Slug: "m1", Name: "M1", Transport: models.TransportStdio, Command: "a", Validated: true, Shareable: true},
			{Slug: "m2", Name: "M2", Transport: models.TransportHTTP, URL: "https://m2", Validated: true, Shareable: false},
			{Slug: "m3", Name: "M3", Transport: models.TransportSSE, URL: "http://m3", Validated: false, Shareable: true},
		}
		for _, m := range mcps {
			if err := st.UpsertMCP(ctx, m); err != nil {
				t.Fatalf("UpsertMCP(%s) error = %v", m.Slug, err)
			}
		}

		skills := []*models.Skill{
			{Slug: "s1", Name: "S1", Content: "1", ValidationStatus: models.StatusPass, Shareable: true},
			{Slug: "s2", Name: "S2", Content: "2", ValidationStatus: models.StatusPass, Shareable: false},
			{Slug: "s3", Name: "S3", Content: "3", ValidationStatus: models.StatusWarn, Shareable: true},
			{Slug: "s4", Name: "S4", Content: "4", ValidationStatus: models.StatusFail, Shareable: false},
			{Slug: "s5", Name: "S5", Content: "5", ValidationStatus: models.StatusPending, Shareable: false},
		}
		for _, sk := range skills {
			if err := st.UpsertSkill(ctx, sk); err != nil {
				t.Fatalf("UpsertSkill(%s) error = %v", sk.Slug, err)
			}
		}

		if err := st.RecordInstallation(ctx, &models.Installation{
			ItemType: "mcp", ItemSlug: "m1", HarnessID: "cursor", Scope: models.ScopeGlobal, TargetPath: "/tmp/mcp.json",
		}); err != nil {
			t.Fatalf("RecordInstallation error = %v", err)
		}
		if err := st.AddPeer(ctx, &models.SyncPeer{Name: "peer-1", URL: "https://peer1.example.com"}); err != nil {
			t.Fatalf("AddPeer error = %v", err)
		}

		stats, err := st.Stats(ctx)
		if err != nil {
			t.Fatalf("Stats() error = %v", err)
		}
		wantStats := models.CatalogueStats{
			TotalMCPs:          3,
			ValidatedMCPs:      2,
			ShareableMCPs:      2,
			TotalSkills:        5,
			PassedSkills:       2,
			WarnSkills:         1,
			FailedSkills:       1,
			ShareableSkills:    2,
			TotalInstallations: 1,
			TotalPeers:         1,
		}
		if stats != wantStats {
			t.Fatalf("Stats() = %+v, want %+v", stats, wantStats)
		}
	})
}

func TestConcurrency_Race(t *testing.T) {
	openTestStores(t, func(t *testing.T, st *Store) {
		ctx := context.Background()

		const workers = 12
		const iterations = 10

		var wg sync.WaitGroup
		errCh := make(chan error, workers*iterations*4)

		for w := 0; w < workers; w++ {
			w := w
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < iterations; i++ {
					mcpSlug := fmt.Sprintf("mcp-%d-%d", w, i%3)
					if err := st.UpsertMCP(ctx, &models.MCPServer{
						Slug:      mcpSlug,
						Name:      "Concurrent MCP",
						Transport: models.TransportStdio,
						Command:   "npx",
						Args:      []string{"pkg"},
						Tags:      []string{"concurrent"},
						Validated: true,
						Shareable: true,
					}); err != nil {
						errCh <- err
						return
					}

					skSlug := fmt.Sprintf("skill-%d-%d", w, i%3)
					if err := st.UpsertSkill(ctx, &models.Skill{
						Slug:             skSlug,
						Name:             "Concurrent Skill",
						Content:          fmt.Sprintf("content %d-%d", w, i),
						Tags:             []string{"concurrent"},
						ValidationStatus: models.StatusPass,
						Shareable:        true,
					}); err != nil {
						errCh <- err
						return
					}

					if err := st.RecordInstallation(ctx, &models.Installation{
						ItemType:      "mcp",
						ItemSlug:      mcpSlug,
						HarnessID:     "antigravity",
						Scope:         models.ScopeGlobal,
						TargetPath:    "/tmp/mcp_config.json",
						InstalledHash: fmt.Sprintf("h-%d", i),
					}); err != nil {
						errCh <- err
						return
					}

					if err := st.AppendAudit(ctx, "concurrent_write", mcpSlug, "ok"); err != nil {
						errCh <- err
						return
					}

					if _, err := st.GetMCPBySlug(ctx, mcpSlug); err != nil {
						errCh <- err
						return
					}
					if _, err := st.ListMCPs(ctx, models.MCPFilter{Tag: "concurrent"}); err != nil {
						errCh <- err
						return
					}
					if _, err := st.ListSkills(ctx, models.SkillFilter{ValidatedOnly: true}); err != nil {
						errCh <- err
						return
					}
					if _, err := st.ListAudit(ctx, 20); err != nil {
						errCh <- err
						return
					}
					if _, err := st.Stats(ctx); err != nil {
						errCh <- err
						return
					}
				}
			}()
		}

		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatalf("concurrent store operation failed: %v", err)
		}

		stats, err := st.Stats(ctx)
		if err != nil {
			t.Fatalf("final Stats() error = %v", err)
		}
		if stats.TotalMCPs != workers*3 || stats.TotalSkills != workers*3 || stats.TotalInstallations != workers*3 {
			t.Fatalf("unexpected concurrent stats: %+v", stats)
		}
	})
}
