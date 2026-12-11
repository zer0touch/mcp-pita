// Package store provides Embedded SurrealDB v3 persistence, graph relations,
// and semantic vector search for mcp-pita.
package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	surrealdb "github.com/surrealdb/surrealdb.c.go"
	"github.com/zer0touch/mcp-pita/internal/models"
)

// ErrNotFound is returned when a requested record does not exist in the store.
var ErrNotFound = errors.New("record not found")

var errStoreClosed = errors.New("store is closed")

const (
	driverSurrealMem    = "surrealdb/mem"
	driverSurrealKV     = "surrealdb/surrealkv"
	driverSurrealRemote = "surrealdb/remote"
)

type dbHandle struct {
	db     surrealdb.Driver
	mu     sync.RWMutex
	pooled bool
	kvDir  string
}

var (
	kvRegistryMu sync.Mutex
	kvRegistry   = make(map[string]*dbHandle)
)

// Store wraps an Embedded or Remote SurrealDB v3 handle for catalogue,
// installation, peer, audit, role, memory, and graph relation persistence.
type Store struct {
	handle     *dbHandle
	driverName string
	dsn        string
	isRemote   bool
	closed     bool
}

// ResolveSurrealDSN inspects dsn and resolves it into a canonical SurrealDB v3 endpoint
// and driver display name ("surrealdb/mem", "surrealdb/surrealkv", or "surrealdb/remote").
func ResolveSurrealDSN(dsn, authToken string) (driverName string, finalDSN string, isRemote bool, err error) {
	_ = authToken
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", "", false, fmt.Errorf("resolve user home directory: %w", homeErr)
		}
		defaultPath := filepath.Join(home, ".mcp-pita", "surreal.db")
		return driverSurrealKV, "surrealkv://" + defaultPath, false, nil
	}

	lower := strings.ToLower(trimmed)
	if trimmed == ":memory:" || lower == "mem://" || strings.Contains(lower, ":memory:") || strings.Contains(lower, "mode=memory") {
		return driverSurrealMem, "mem://", false, nil
	}

	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "ws://") ||
		strings.HasPrefix(lower, "wss://") {
		u, parseErr := url.Parse(trimmed)
		if parseErr != nil {
			return "", "", false, fmt.Errorf("parse surrealdb remote dsn: %w", parseErr)
		}
		if u.Host == "" {
			return "", "", false, fmt.Errorf("invalid surrealdb remote dsn %q: missing host", dsn)
		}
		return driverSurrealRemote, trimmed, true, nil
	}

	if strings.HasPrefix(lower, "surrealkv://") {
		rawPath := extractSchemePath(trimmed[len("surrealkv://"):])
		if rawPath == "" {
			return "", "", false, fmt.Errorf("invalid surrealkv dsn %q: missing path", dsn)
		}
		return driverSurrealKV, trimmed, false, nil
	}

	if strings.HasPrefix(lower, "rocksdb://") {
		rawPath := extractSchemePath(trimmed[len("rocksdb://"):])
		if rawPath == "" {
			return "", "", false, fmt.Errorf("invalid rocksdb dsn %q: missing path", dsn)
		}
		return driverSurrealKV, trimmed, false, nil
	}

	if strings.HasPrefix(lower, "file://") {
		rawPath := extractSchemePath(trimmed[len("file://"):])
		if rawPath == "" {
			return "", "", false, fmt.Errorf("invalid file dsn %q: missing path", dsn)
		}
		return driverSurrealKV, trimmed, false, nil
	}

	if idx := strings.Index(trimmed, "://"); idx >= 0 {
		return "", "", false, fmt.Errorf("unsupported surrealdb dsn scheme %q", trimmed[:idx])
	}

	absPath, absErr := filepath.Abs(trimmed)
	if absErr != nil {
		return "", "", false, fmt.Errorf("resolve database path %q: %w", dsn, absErr)
	}
	return driverSurrealKV, "surrealkv://" + absPath, false, nil
}

func extractSchemePath(rest string) string {
	if idx := strings.IndexByte(rest, '?'); idx >= 0 {
		rest = rest[:idx]
	}
	return strings.TrimSpace(rest)
}

func canonicalKVKey(finalDSN string) (poolKey string, kvDir string, err error) {
	lower := strings.ToLower(finalDSN)
	if !strings.HasPrefix(lower, "surrealkv://") {
		return "", "", nil
	}
	rest := finalDSN[len("surrealkv://"):]
	queryPart := ""
	if idx := strings.IndexByte(rest, '?'); idx >= 0 {
		queryPart = rest[idx:]
		rest = rest[:idx]
	}
	absPath, err := filepath.Abs(rest)
	if err != nil {
		return "", "", err
	}
	parent := filepath.Dir(absPath)
	if resolvedParent, symErr := filepath.EvalSymlinks(parent); symErr == nil {
		absPath = filepath.Join(resolvedParent, filepath.Base(absPath))
	}
	return "surrealkv://" + absPath + queryPart, absPath, nil
}

// Open opens an embedded or remote SurrealDB v3 store and runs idempotent schema migrations.
// When dsn is empty, it defaults to surrealkv://~/.mcp-pita/surreal.db and creates parent directories.
func Open(dsn string, authToken string) (*Store, error) {
	return OpenContext(context.Background(), dsn, authToken)
}

// OpenContext opens an embedded or remote SurrealDB v3 store with context control.
func OpenContext(ctx context.Context, dsn string, authToken string) (*Store, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	driverName, finalDSN, isRemote, err := ResolveSurrealDSN(dsn, authToken)
	if err != nil {
		return nil, err
	}

	lower := strings.ToLower(finalDSN)
	switch {
	case strings.HasPrefix(lower, "surrealkv://"):
		kvPath := extractSchemePath(finalDSN[len("surrealkv://"):])
		if err := os.MkdirAll(filepath.Dir(kvPath), 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	case strings.HasPrefix(lower, "rocksdb://"):
		rkPath := extractSchemePath(finalDSN[len("rocksdb://"):])
		if err := os.MkdirAll(filepath.Dir(rkPath), 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	case strings.HasPrefix(lower, "file://"):
		fPath := extractSchemePath(finalDSN[len("file://"):])
		if err := os.MkdirAll(filepath.Dir(fPath), 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	if strings.HasPrefix(lower, "surrealkv://") {
		poolKey, kvDir, keyErr := canonicalKVKey(finalDSN)
		if keyErr == nil && poolKey != "" {
			kvRegistryMu.Lock()
			if existing, ok := kvRegistry[poolKey]; ok {
				if _, statErr := os.Stat(filepath.Join(existing.kvDir, "LOCK")); statErr == nil {
					kvRegistryMu.Unlock()
					s := &Store{
						handle:     existing,
						driverName: driverName,
						dsn:        finalDSN,
						isRemote:   false,
					}
					existing.mu.Lock()
					migErr := migrateDriver(ctx, existing.db)
					existing.mu.Unlock()
					if migErr != nil {
						return nil, migErr
					}
					return s, nil
				}
				delete(kvRegistry, poolKey)
			}
			db, openErr := openAndInitSurreal(ctx, finalDSN, authToken, isRemote)
			if openErr != nil {
				kvRegistryMu.Unlock()
				return nil, openErr
			}
			h := &dbHandle{
				db:     db,
				pooled: true,
				kvDir:  kvDir,
			}
			kvRegistry[poolKey] = h
			kvRegistryMu.Unlock()

			return &Store{
				handle:     h,
				driverName: driverName,
				dsn:        finalDSN,
				isRemote:   false,
			}, nil
		}
	}

	db, err := openAndInitSurreal(ctx, finalDSN, authToken, isRemote)
	if err != nil {
		return nil, err
	}

	return &Store{
		handle:     &dbHandle{db: db},
		driverName: driverName,
		dsn:        finalDSN,
		isRemote:   isRemote,
	}, nil
}

func openAndInitSurreal(ctx context.Context, finalDSN, authToken string, isRemote bool) (surrealdb.Driver, error) {
	db, err := surrealdb.Open(ctx, finalDSN)
	if err != nil {
		return nil, fmt.Errorf("open surrealdb (%s): %w", finalDSN, err)
	}

	cleanup := true
	defer func() {
		if cleanup {
			db.Close()
		}
	}()

	if isRemote && strings.TrimSpace(authToken) != "" {
		res, authErr := db.Query(ctx, "AUTHENTICATE $token", map[string]any{"token": strings.TrimSpace(authToken)})
		if authErr != nil {
			return nil, fmt.Errorf("authenticate remote surrealdb: %w", authErr)
		}
		for _, r := range res {
			if r.Err != nil {
				return nil, fmt.Errorf("authenticate remote surrealdb: %w", r.Err)
			}
		}
	}

	if err := db.Use(ctx, surrealNamespace, surrealDatabase); err != nil {
		return nil, fmt.Errorf("select surrealdb namespace/database: %w", err)
	}

	if err := migrateDriver(ctx, db); err != nil {
		return nil, err
	}

	cleanup = false
	return db, nil
}

// Close closes the store handle. Calling Close more than once is safe.
func (s *Store) Close() error {
	if s == nil || s.handle == nil {
		return nil
	}
	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if !s.handle.pooled && s.handle.db != nil {
		s.handle.db.Close()
	}
	return nil
}

// DriverName returns "surrealdb/mem", "surrealdb/surrealkv", or "surrealdb/remote".
func (s *Store) DriverName() string {
	return s.driverName
}

// DSN returns the resolved database endpoint without appended credentials.
func (s *Store) DSN() string {
	return s.dsn
}

func (s *Store) ensureOpen() error {
	if s == nil || s.handle == nil || s.closed || s.handle.db == nil {
		return errStoreClosed
	}
	return nil
}

func firstRootStmtErr(results []surrealdb.QueryResult) error {
	var fallback error
	for _, r := range results {
		if r.Err == nil {
			continue
		}
		if !strings.Contains(r.Err.Error(), "not executed due to a failed transaction") {
			return r.Err
		}
		if fallback == nil {
			fallback = r.Err
		}
	}
	return fallback
}

func queryTyped[T any](ctx context.Context, db surrealdb.Driver, sql string, vars any) ([]T, error) {
	results, err := surrealdb.Query[T](ctx, db, sql, vars)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, nil
	}
	var fallback error
	for i := range results {
		if stmtErr := results[i].Err(); stmtErr != nil {
			if !strings.Contains(stmtErr.Error(), "not executed due to a failed transaction") {
				return nil, stmtErr
			}
			if fallback == nil {
				fallback = stmtErr
			}
		}
	}
	if fallback != nil {
		return nil, fallback
	}
	return results[len(results)-1].Values(), nil
}

func execStatements(ctx context.Context, db surrealdb.Driver, sql string, vars any) ([]surrealdb.QueryResult, error) {
	results, err := db.Query(ctx, sql, vars)
	if err != nil {
		return nil, err
	}
	if stmtErr := firstRootStmtErr(results); stmtErr != nil {
		return nil, stmtErr
	}
	return results, nil
}

func deletedRowsCount(results []surrealdb.QueryResult) int {
	if len(results) == 0 {
		return 0
	}
	last := results[len(results)-1]
	if rows, ok := last.Value.([]any); ok {
		return len(rows)
	}
	return 0
}

// UpsertMCP inserts a new MCP server or updates an existing server matching the normalized slug.
// On update, existing ID and CreatedAt are preserved; updated fields are populated back onto m.
func (s *Store) UpsertMCP(ctx context.Context, m *models.MCPServer) error {
	if m == nil {
		return errors.New("mcp server cannot be nil")
	}

	slugSource := m.Slug
	if strings.TrimSpace(slugSource) == "" {
		slugSource = m.Name
	}
	slug := models.NormalizeSlug(slugSource)
	if slug == "" {
		return errors.New("mcp slug cannot be empty")
	}
	m.Slug = slug

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	rid := surrealdb.NewRecordID(tableMCPServer, slug)
	now := time.Now().UTC().Round(0)

	existing, err := queryTyped[existingMeta](ctx, s.handle.db, "SELECT uid, created_at FROM $rid", map[string]any{"rid": rid})
	if err != nil {
		return fmt.Errorf("lookup mcp server %q: %w", m.Slug, err)
	}

	if len(existing) > 0 {
		m.ID = existing[0].UID
		m.CreatedAt = existing[0].CreatedAt.UTC().Round(0)
		m.UpdatedAt = now
	} else {
		if m.ID == "" {
			id, idErr := newUUID()
			if idErr != nil {
				return idErr
			}
			m.ID = id
		}
		if m.CreatedAt.IsZero() {
			m.CreatedAt = now
		} else {
			m.CreatedAt = m.CreatedAt.UTC().Round(0)
		}
		if m.UpdatedAt.IsZero() {
			m.UpdatedAt = m.CreatedAt
		} else {
			m.UpdatedAt = m.UpdatedAt.UTC().Round(0)
		}
	}

	rec, err := mcpToRecord(m)
	if err != nil {
		return err
	}

	if _, err := execStatements(ctx, s.handle.db, "UPSERT $rid CONTENT $data", map[string]any{
		"rid":  rid,
		"data": rec,
	}); err != nil {
		return fmt.Errorf("upsert mcp server %q: %w", m.Slug, err)
	}
	return nil
}

// GetMCPBySlug retrieves an MCP server by slug (normalized via models.NormalizeSlug).
// Returns ErrNotFound if no matching record exists.
func (s *Store) GetMCPBySlug(ctx context.Context, slug string) (*models.MCPServer, error) {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return nil, ErrNotFound
	}

	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	rid := surrealdb.NewRecordID(tableMCPServer, norm)
	rows, err := queryTyped[mcpRecord](ctx, s.handle.db, "SELECT * FROM $rid", map[string]any{"rid": rid})
	if err != nil {
		return nil, fmt.Errorf("get mcp server %q: %w", norm, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	m, err := recordToMCP(rows[0])
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// ListMCPs returns all MCP servers matching f, ordered deterministically by slug.
func (s *Store) ListMCPs(ctx context.Context, f models.MCPFilter) ([]models.MCPServer, error) {
	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	var clauses []string
	vars := make(map[string]any)
	if f.Transport != "" {
		clauses = append(clauses, "transport = $transport")
		vars["transport"] = string(f.Transport)
	}
	if f.ValidatedOnly {
		clauses = append(clauses, "validated = true")
	}
	if f.ShareableOnly {
		clauses = append(clauses, "shareable = true")
	}

	sql := "SELECT * FROM mcp_server"
	if len(clauses) > 0 {
		sql += " WHERE " + strings.Join(clauses, " AND ")
	}
	sql += " ORDER BY slug ASC"

	rows, err := queryTyped[mcpRecord](ctx, s.handle.db, sql, vars)
	if err != nil {
		return nil, fmt.Errorf("list mcp servers: %w", err)
	}

	needle := strings.ToLower(strings.TrimSpace(f.Query))
	tagFilter := strings.TrimSpace(f.Tag)

	out := make([]models.MCPServer, 0, len(rows))
	for _, rec := range rows {
		m, convErr := recordToMCP(rec)
		if convErr != nil {
			return nil, convErr
		}
		if needle != "" && !matchesQuery(needle, m.Slug, m.Name, m.Description) {
			continue
		}
		if tagFilter != "" && !hasTag(m.Tags, tagFilter) {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

// DeleteMCP removes an MCP server by slug, returning ErrNotFound if it does not exist.
func (s *Store) DeleteMCP(ctx context.Context, slug string) error {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return ErrNotFound
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	rid := surrealdb.NewRecordID(tableMCPServer, norm)
	res, err := execStatements(ctx, s.handle.db, "DELETE $rid RETURN BEFORE", map[string]any{"rid": rid})
	if err != nil {
		return fmt.Errorf("delete mcp server %q: %w", norm, err)
	}
	if deletedRowsCount(res) == 0 {
		return ErrNotFound
	}
	return nil
}

// UpsertSkill inserts a new skill or updates an existing skill matching the normalized slug.
// SHA256 is automatically computed when empty, and existing ID and CreatedAt are preserved on update.
func (s *Store) UpsertSkill(ctx context.Context, sk *models.Skill) error {
	if sk == nil {
		return errors.New("skill cannot be nil")
	}

	slugSource := sk.Slug
	if strings.TrimSpace(slugSource) == "" {
		slugSource = sk.Name
	}
	slug := models.NormalizeSlug(slugSource)
	if slug == "" {
		return errors.New("skill slug cannot be empty")
	}
	sk.Slug = slug

	if strings.TrimSpace(sk.SHA256) == "" {
		sk.SHA256 = models.ComputeSkillSHA256(sk.Content, sk.Files)
	}
	if sk.ValidationStatus == "" {
		sk.ValidationStatus = models.StatusPending
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	rid := surrealdb.NewRecordID(tableSkill, slug)
	now := time.Now().UTC().Round(0)

	existing, err := queryTyped[existingMeta](ctx, s.handle.db, "SELECT uid, created_at FROM $rid", map[string]any{"rid": rid})
	if err != nil {
		return fmt.Errorf("lookup skill %q: %w", sk.Slug, err)
	}

	if len(existing) > 0 {
		sk.ID = existing[0].UID
		sk.CreatedAt = existing[0].CreatedAt.UTC().Round(0)
		sk.UpdatedAt = now
	} else {
		if sk.ID == "" {
			id, idErr := newUUID()
			if idErr != nil {
				return idErr
			}
			sk.ID = id
		}
		if sk.CreatedAt.IsZero() {
			sk.CreatedAt = now
		} else {
			sk.CreatedAt = sk.CreatedAt.UTC().Round(0)
		}
		if sk.UpdatedAt.IsZero() {
			sk.UpdatedAt = sk.CreatedAt
		} else {
			sk.UpdatedAt = sk.UpdatedAt.UTC().Round(0)
		}
	}

	rec, err := skillToRecord(sk)
	if err != nil {
		return err
	}

	if _, err := execStatements(ctx, s.handle.db, "UPSERT $rid CONTENT $data", map[string]any{
		"rid":  rid,
		"data": rec,
	}); err != nil {
		return fmt.Errorf("upsert skill %q: %w", sk.Slug, err)
	}
	return nil
}

// GetSkillBySlug retrieves a skill by normalized slug, returning ErrNotFound if missing.
func (s *Store) GetSkillBySlug(ctx context.Context, slug string) (*models.Skill, error) {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return nil, ErrNotFound
	}

	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	rid := surrealdb.NewRecordID(tableSkill, norm)
	rows, err := queryTyped[skillRecord](ctx, s.handle.db, "SELECT * FROM $rid", map[string]any{"rid": rid})
	if err != nil {
		return nil, fmt.Errorf("get skill %q: %w", norm, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	sk, err := recordToSkill(rows[0])
	if err != nil {
		return nil, err
	}
	return &sk, nil
}

// ListSkills returns all skills matching f, ordered deterministically by slug.
// When f.ValidatedOnly is true, only skills with status "pass" or "warn" are returned.
func (s *Store) ListSkills(ctx context.Context, f models.SkillFilter) ([]models.Skill, error) {
	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	var clauses []string
	vars := make(map[string]any)

	if f.Status != "" {
		clauses = append(clauses, "validation_status = $status")
		vars["status"] = string(f.Status)
	}
	if f.ShareableOnly {
		clauses = append(clauses, "shareable = true")
	}
	if f.ValidatedOnly {
		clauses = append(clauses, "validation_status IN [$pass_status, $warn_status]")
		vars["pass_status"] = string(models.StatusPass)
		vars["warn_status"] = string(models.StatusWarn)
	}

	sql := "SELECT * FROM skill"
	if len(clauses) > 0 {
		sql += " WHERE " + strings.Join(clauses, " AND ")
	}
	sql += " ORDER BY slug ASC"

	rows, err := queryTyped[skillRecord](ctx, s.handle.db, sql, vars)
	if err != nil {
		return nil, fmt.Errorf("list skills: %w", err)
	}

	needle := strings.ToLower(strings.TrimSpace(f.Query))
	tagFilter := strings.TrimSpace(f.Tag)

	out := make([]models.Skill, 0, len(rows))
	for _, rec := range rows {
		sk, convErr := recordToSkill(rec)
		if convErr != nil {
			return nil, convErr
		}
		if needle != "" && !matchesQuery(needle, sk.Slug, sk.Name, sk.Description) {
			continue
		}
		if tagFilter != "" && !hasTag(sk.Tags, tagFilter) {
			continue
		}
		out = append(out, sk)
	}
	return out, nil
}

// DeleteSkill removes a skill by slug, returning ErrNotFound if it does not exist.
func (s *Store) DeleteSkill(ctx context.Context, slug string) error {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return ErrNotFound
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	rid := surrealdb.NewRecordID(tableSkill, norm)
	res, err := execStatements(ctx, s.handle.db, "DELETE $rid RETURN BEFORE", map[string]any{"rid": rid})
	if err != nil {
		return fmt.Errorf("delete skill %q: %w", norm, err)
	}
	if deletedRowsCount(res) == 0 {
		return ErrNotFound
	}
	return nil
}

// RecordInstallation upserts an installation record keyed by (item_type, item_slug, harness_id, scope, project_path).
func (s *Store) RecordInstallation(ctx context.Context, inst *models.Installation) error {
	if inst == nil {
		return errors.New("installation cannot be nil")
	}

	normSlug := models.NormalizeSlug(inst.ItemSlug)
	if normSlug == "" {
		return errors.New("installation item_slug cannot be empty")
	}
	if strings.TrimSpace(inst.ItemType) == "" {
		return errors.New("installation item_type cannot be empty")
	}
	if strings.TrimSpace(inst.HarnessID) == "" {
		return errors.New("installation harness_id cannot be empty")
	}
	if strings.TrimSpace(string(inst.Scope)) == "" {
		return errors.New("installation scope cannot be empty")
	}
	inst.ItemSlug = normSlug

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	now := time.Now().UTC().Round(0)
	existing, err := queryTyped[existingMeta](ctx, s.handle.db, `
		SELECT uid, installed_at FROM installation
		WHERE item_type = $item_type AND item_slug = $item_slug AND harness_id = $harness_id AND scope = $scope AND project_path = $project_path
		LIMIT 1`,
		map[string]any{
			"item_type":    inst.ItemType,
			"item_slug":    inst.ItemSlug,
			"harness_id":   inst.HarnessID,
			"scope":        string(inst.Scope),
			"project_path": inst.ProjectPath,
		},
	)
	if err != nil {
		return fmt.Errorf("lookup installation: %w", err)
	}

	if len(existing) > 0 {
		inst.ID = existing[0].UID
		inst.InstalledAt = existing[0].InstalledAt.UTC().Round(0)
		inst.UpdatedAt = now
	} else {
		if inst.ID == "" {
			id, idErr := newUUID()
			if idErr != nil {
				return idErr
			}
			inst.ID = id
		}
		if inst.InstalledAt.IsZero() {
			inst.InstalledAt = now
		} else {
			inst.InstalledAt = inst.InstalledAt.UTC().Round(0)
		}
		if inst.UpdatedAt.IsZero() {
			inst.UpdatedAt = inst.InstalledAt
		} else {
			inst.UpdatedAt = inst.UpdatedAt.UTC().Round(0)
		}
	}

	rec := installationRecord{
		UID:           inst.ID,
		ItemType:      inst.ItemType,
		ItemSlug:      inst.ItemSlug,
		HarnessID:     inst.HarnessID,
		Scope:         string(inst.Scope),
		ProjectPath:   inst.ProjectPath,
		TargetPath:    inst.TargetPath,
		InstalledHash: inst.InstalledHash,
		InstalledAt:   inst.InstalledAt,
		UpdatedAt:     inst.UpdatedAt,
	}

	rid := surrealdb.NewRecordID(tableInstallation, inst.ID)
	if _, err := execStatements(ctx, s.handle.db, "UPSERT $rid CONTENT $data", map[string]any{
		"rid":  rid,
		"data": rec,
	}); err != nil {
		return fmt.Errorf("record installation: %w", err)
	}
	return nil
}

// ListInstallations returns installation records matching f in deterministic order.
func (s *Store) ListInstallations(ctx context.Context, f models.InstallFilter) ([]models.Installation, error) {
	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	var clauses []string
	vars := make(map[string]any)
	if f.ItemType != "" {
		clauses = append(clauses, "item_type = $item_type")
		vars["item_type"] = f.ItemType
	}
	if f.ItemSlug != "" {
		clauses = append(clauses, "item_slug = $item_slug")
		vars["item_slug"] = models.NormalizeSlug(f.ItemSlug)
	}
	if f.HarnessID != "" {
		clauses = append(clauses, "harness_id = $harness_id")
		vars["harness_id"] = f.HarnessID
	}
	if f.Scope != "" {
		clauses = append(clauses, "scope = $scope")
		vars["scope"] = string(f.Scope)
	}
	if f.ProjectPath != "" {
		clauses = append(clauses, "project_path = $project_path")
		vars["project_path"] = f.ProjectPath
	}

	sql := "SELECT * FROM installation"
	if len(clauses) > 0 {
		sql += " WHERE " + strings.Join(clauses, " AND ")
	}
	sql += " ORDER BY item_type ASC, item_slug ASC, harness_id ASC, scope ASC, project_path ASC"

	rows, err := queryTyped[installationRecord](ctx, s.handle.db, sql, vars)
	if err != nil {
		return nil, fmt.Errorf("list installations: %w", err)
	}

	out := make([]models.Installation, 0, len(rows))
	for _, rec := range rows {
		out = append(out, recordToInstallation(rec))
	}
	return out, nil
}

// DeleteInstallation deletes the installation record identified by the unique tuple,
// returning ErrNotFound if no record matches.
func (s *Store) DeleteInstallation(ctx context.Context, itemType, itemSlug, harnessID string, scope models.Scope, projectPath string) error {
	normSlug := models.NormalizeSlug(itemSlug)
	if normSlug == "" {
		return ErrNotFound
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	res, err := execStatements(ctx, s.handle.db, `
		DELETE FROM installation
		WHERE item_type = $item_type AND item_slug = $item_slug AND harness_id = $harness_id AND scope = $scope AND project_path = $project_path
		RETURN BEFORE`,
		map[string]any{
			"item_type":    itemType,
			"item_slug":    normSlug,
			"harness_id":   harnessID,
			"scope":        string(scope),
			"project_path": projectPath,
		},
	)
	if err != nil {
		return fmt.Errorf("delete installation: %w", err)
	}
	if deletedRowsCount(res) == 0 {
		return ErrNotFound
	}
	return nil
}

// AddPeer inserts a new synchronization peer into the store.
func (s *Store) AddPeer(ctx context.Context, p *models.SyncPeer) error {
	if p == nil {
		return errors.New("sync peer cannot be nil")
	}
	p.Name = strings.TrimSpace(p.Name)
	p.URL = strings.TrimSpace(p.URL)
	if p.Name == "" {
		return errors.New("peer name cannot be empty")
	}
	if p.URL == "" {
		return errors.New("peer url cannot be empty")
	}

	if p.ID == "" {
		id, err := newUUID()
		if err != nil {
			return err
		}
		p.ID = id
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC().Round(0)
	} else {
		p.CreatedAt = p.CreatedAt.UTC().Round(0)
	}
	p.HasToken = p.APIToken != ""

	lastSyncRaw := ""
	if p.LastSyncAt != nil && !p.LastSyncAt.IsZero() {
		t := p.LastSyncAt.UTC().Round(0)
		p.LastSyncAt = &t
		lastSyncRaw = formatTime(t)
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	rec := peerRecord{
		UID:        p.ID,
		Name:       p.Name,
		URL:        p.URL,
		APIToken:   p.APIToken,
		AutoSync:   p.AutoSync,
		LastSyncAt: lastSyncRaw,
		LastStatus: p.LastStatus,
		CreatedAt:  p.CreatedAt,
	}

	rid := surrealdb.NewRecordID(tablePeer, p.ID)
	if _, err := execStatements(ctx, s.handle.db, "CREATE $rid CONTENT $data", map[string]any{
		"rid":  rid,
		"data": rec,
	}); err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "already contains") || strings.Contains(lower, "already exists") || strings.Contains(lower, "unique") {
			return fmt.Errorf("add peer %q: UNIQUE constraint failed: %w", p.Name, err)
		}
		return fmt.Errorf("add peer %q: %w", p.Name, err)
	}
	return nil
}

// GetPeer retrieves a peer by ID or Name, returning ErrNotFound if missing.
func (s *Store) GetPeer(ctx context.Context, idOrName string) (*models.SyncPeer, error) {
	key := strings.TrimSpace(idOrName)
	if key == "" {
		return nil, ErrNotFound
	}

	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	rows, err := queryTyped[peerRecord](ctx, s.handle.db, "SELECT * FROM peer WHERE uid = $key OR name = $key LIMIT 1", map[string]any{"key": key})
	if err != nil {
		return nil, fmt.Errorf("get peer %q: %w", key, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	p, err := recordToPeer(rows[0])
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// GetPeerByNameOrURL retrieves a peer matching the provided name or URL, returning ErrNotFound if missing.
func (s *Store) GetPeerByNameOrURL(ctx context.Context, target string) (*models.SyncPeer, error) {
	key := strings.TrimSpace(target)
	if key == "" {
		return nil, ErrNotFound
	}

	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	rows, err := queryTyped[peerRecord](ctx, s.handle.db, "SELECT * FROM peer WHERE name = $key OR url = $key LIMIT 1", map[string]any{"key": key})
	if err != nil {
		return nil, fmt.Errorf("get peer by name or url %q: %w", key, err)
	}
	if len(rows) == 0 {
		trimmed := strings.TrimRight(key, "/")
		if trimmed != "" && trimmed != key {
			rows, err = queryTyped[peerRecord](ctx, s.handle.db, "SELECT * FROM peer WHERE url = $key LIMIT 1", map[string]any{"key": trimmed})
			if err != nil {
				return nil, fmt.Errorf("get peer by name or url %q: %w", key, err)
			}
		}
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	p, err := recordToPeer(rows[0])
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ListPeers returns all configured peers ordered by name, with HasToken populated.
func (s *Store) ListPeers(ctx context.Context) ([]models.SyncPeer, error) {
	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	rows, err := queryTyped[peerRecord](ctx, s.handle.db, "SELECT * FROM peer ORDER BY name ASC, created_at ASC", nil)
	if err != nil {
		return nil, fmt.Errorf("list peers: %w", err)
	}

	out := make([]models.SyncPeer, 0, len(rows))
	for _, rec := range rows {
		p, convErr := recordToPeer(rec)
		if convErr != nil {
			return nil, convErr
		}
		out = append(out, p)
	}
	return out, nil
}

// UpdatePeerSyncStatus updates last_sync_at and last_status for the peer identified by id.
// Returns ErrNotFound if no peer matches id.
func (s *Store) UpdatePeerSyncStatus(ctx context.Context, id string, syncedAt time.Time, status string) error {
	trimmedID := strings.TrimSpace(id)
	if trimmedID == "" {
		return ErrNotFound
	}
	if syncedAt.IsZero() {
		syncedAt = time.Now().UTC().Round(0)
	} else {
		syncedAt = syncedAt.UTC().Round(0)
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	res, err := execStatements(ctx, s.handle.db, `
		UPDATE peer
		SET last_sync_at = $last_sync_at, last_status = $last_status
		WHERE uid = $uid
		RETURN AFTER`,
		map[string]any{
			"last_sync_at": formatTime(syncedAt),
			"last_status":  status,
			"uid":          trimmedID,
		},
	)
	if err != nil {
		return fmt.Errorf("update peer %q sync status: %w", trimmedID, err)
	}
	if deletedRowsCount(res) == 0 {
		return ErrNotFound
	}
	return nil
}

// DeletePeer removes a peer identified by ID or Name, returning ErrNotFound if missing.
func (s *Store) DeletePeer(ctx context.Context, idOrName string) error {
	key := strings.TrimSpace(idOrName)
	if key == "" {
		return ErrNotFound
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	res, err := execStatements(ctx, s.handle.db, "DELETE FROM peer WHERE uid = $key OR name = $key RETURN BEFORE", map[string]any{"key": key})
	if err != nil {
		return fmt.Errorf("delete peer %q: %w", key, err)
	}
	if deletedRowsCount(res) == 0 {
		return ErrNotFound
	}
	return nil
}

// AppendAudit records an append-only audit log entry with the current UTC timestamp and monotonic ID.
func (s *Store) AppendAudit(ctx context.Context, action, target, details string) error {
	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	_, err := execStatements(ctx, s.handle.db, `
		BEGIN TRANSACTION;
		LET $prev = (SELECT VALUE val FROM ONLY audit_meta:seq);
		LET $next = ($prev ?? 0) + 1;
		UPSERT audit_meta:seq CONTENT { val: $next };
		CREATE audit_log CONTENT {
			audit_seq: $next,
			action: $action,
			target: $target,
			details: $details,
			created_at: $created_at
		};
		COMMIT TRANSACTION;`,
		map[string]any{
			"action":     action,
			"target":     target,
			"details":    details,
			"created_at": time.Now().UTC().Round(0),
		},
	)
	if err != nil {
		return fmt.Errorf("append audit entry: %w", err)
	}
	return nil
}

// ListAudit returns audit log entries ordered newest-first, defaulting to limit 100 when limit <= 0.
func (s *Store) ListAudit(ctx context.Context, limit int) ([]models.AuditEntry, error) {
	if limit <= 0 {
		limit = 100
	}

	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	rows, err := queryTyped[auditRecord](ctx, s.handle.db, `
		SELECT audit_seq, action, target, details, created_at
		FROM audit_log
		ORDER BY audit_seq DESC
		LIMIT $limit`,
		map[string]any{"limit": limit},
	)
	if err != nil {
		return nil, fmt.Errorf("list audit entries: %w", err)
	}

	out := make([]models.AuditEntry, 0, len(rows))
	for _, rec := range rows {
		out = append(out, recordToAudit(rec))
	}
	return out, nil
}

func (s *Store) queryCount(ctx context.Context, sql string, vars any) (int, error) {
	rows, err := queryTyped[countRow](ctx, s.handle.db, sql, vars)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return rows[0].Total, nil
}

// Stats computes aggregate counts across MCP servers, skills, roles, memories,
// graph relations, indexed embeddings, installations, and peers.
func (s *Store) Stats(ctx context.Context) (models.CatalogueStats, error) {
	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return models.CatalogueStats{}, err
	}

	var st models.CatalogueStats
	var err error

	if st.TotalMCPs, err = s.queryCount(ctx, "SELECT count() AS total FROM mcp_server GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query total mcps: %w", err)
	}
	if st.ValidatedMCPs, err = s.queryCount(ctx, "SELECT count() AS total FROM mcp_server WHERE validated = true GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query validated mcps: %w", err)
	}
	if st.ShareableMCPs, err = s.queryCount(ctx, "SELECT count() AS total FROM mcp_server WHERE shareable = true GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query shareable mcps: %w", err)
	}
	if st.TotalSkills, err = s.queryCount(ctx, "SELECT count() AS total FROM skill GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query total skills: %w", err)
	}
	if st.PassedSkills, err = s.queryCount(ctx, "SELECT count() AS total FROM skill WHERE validation_status = $s GROUP ALL", map[string]any{"s": string(models.StatusPass)}); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query passed skills: %w", err)
	}
	if st.WarnSkills, err = s.queryCount(ctx, "SELECT count() AS total FROM skill WHERE validation_status = $s GROUP ALL", map[string]any{"s": string(models.StatusWarn)}); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query warn skills: %w", err)
	}
	if st.FailedSkills, err = s.queryCount(ctx, "SELECT count() AS total FROM skill WHERE validation_status = $s GROUP ALL", map[string]any{"s": string(models.StatusFail)}); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query failed skills: %w", err)
	}
	if st.ShareableSkills, err = s.queryCount(ctx, "SELECT count() AS total FROM skill WHERE shareable = true GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query shareable skills: %w", err)
	}
	if st.TotalPlugins, err = s.queryCount(ctx, "SELECT count() AS total FROM antigravity_plugin GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query total plugins: %w", err)
	}
	if st.PassedPlugins, err = s.queryCount(ctx, "SELECT count() AS total FROM antigravity_plugin WHERE validation_status = $s GROUP ALL", map[string]any{"s": string(models.StatusPass)}); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query passed plugins: %w", err)
	}
	if st.WarnPlugins, err = s.queryCount(ctx, "SELECT count() AS total FROM antigravity_plugin WHERE validation_status = $s GROUP ALL", map[string]any{"s": string(models.StatusWarn)}); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query warn plugins: %w", err)
	}
	if st.FailedPlugins, err = s.queryCount(ctx, "SELECT count() AS total FROM antigravity_plugin WHERE validation_status = $s GROUP ALL", map[string]any{"s": string(models.StatusFail)}); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query failed plugins: %w", err)
	}
	if st.ShareablePlugins, err = s.queryCount(ctx, "SELECT count() AS total FROM antigravity_plugin WHERE shareable = true GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query shareable plugins: %w", err)
	}
	if st.TotalInstallations, err = s.queryCount(ctx, "SELECT count() AS total FROM installation GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query total installations: %w", err)
	}
	if st.TotalPeers, err = s.queryCount(ctx, "SELECT count() AS total FROM peer GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query total peers: %w", err)
	}
	if st.TotalRoles, err = s.queryCount(ctx, "SELECT count() AS total FROM role GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query total roles: %w", err)
	}
	if st.TotalMemories, err = s.queryCount(ctx, "SELECT count() AS total FROM memory GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query total memories: %w", err)
	}
	if st.TotalRelations, err = s.queryCount(ctx, "SELECT count() AS total FROM relates_to GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query total relations: %w", err)
	}

	var mcpEmb, skillEmb, pluginEmb, roleEmb, memEmb int
	if mcpEmb, err = s.queryCount(ctx, "SELECT count() AS total FROM mcp_server WHERE embedding != NONE OR embedding_alt != NONE GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query mcp embeddings: %w", err)
	}
	if skillEmb, err = s.queryCount(ctx, "SELECT count() AS total FROM skill WHERE embedding != NONE OR embedding_alt != NONE GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query skill embeddings: %w", err)
	}
	if pluginEmb, err = s.queryCount(ctx, "SELECT count() AS total FROM antigravity_plugin WHERE embedding != NONE OR embedding_alt != NONE GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query plugin embeddings: %w", err)
	}
	if roleEmb, err = s.queryCount(ctx, "SELECT count() AS total FROM role WHERE embedding != NONE OR embedding_alt != NONE GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query role embeddings: %w", err)
	}
	if memEmb, err = s.queryCount(ctx, "SELECT count() AS total FROM memory WHERE embedding != NONE OR embedding_alt != NONE GROUP ALL", nil); err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query memory embeddings: %w", err)
	}
	st.IndexedEmbeddings = mcpEmb + skillEmb + pluginEmb + roleEmb + memEmb

	return st, nil
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func matchesQuery(needle string, fields ...string) bool {
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), needle) {
			return true
		}
	}
	return false
}

func hasTag(tags []string, target string) bool {
	for _, tag := range tags {
		if strings.EqualFold(tag, target) {
			return true
		}
	}
	return false
}
