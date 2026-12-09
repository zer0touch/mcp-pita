// Package store provides SQLite and TursoDB (libsql) persistence for mcp-pita.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/tursodatabase/libsql-client-go/libsql"
	"github.com/zer0touch/mcp-pita/internal/models"
	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a requested record does not exist in the store.
var ErrNotFound = errors.New("record not found")

const (
	driverSQLite      = "sqlite"
	driverLibSQL      = "libsql"
	displayLibSQLName = "turso/libsql"

	mcpColumns = "id, slug, name, description, transport, command, args_json, url, headers_json, env_json, cwd, tags_json, source, validated, validation_json, shareable, created_at, updated_at"

	skillColumns = "id, slug, name, description, version, author, content, files_json, tags_json, source, sha256, validation_status, risk_score, validation_json, shareable, created_at, updated_at"

	installationColumns = "id, item_type, item_slug, harness_id, scope, project_path, target_path, installed_hash, installed_at, updated_at"

	peerColumns = "id, name, url, api_token, auto_sync, last_sync_at, last_status, created_at"
)

// Store wraps the underlying SQL database handle for catalogue, installation, peer, and audit data.
type Store struct {
	db         *sql.DB
	driverName string
	dsn        string
	isRemote   bool
}

type rowScanner interface {
	Scan(dest ...any) error
}

// ResolveLibSQLDSN inspects dsn and determines whether to use the remote libsql driver
// or the local modernc.org/sqlite driver. For remote URLs (libsql://, https://, http://, wss://),
// authToken is appended as the authToken query parameter when non-empty and not already present.
func ResolveLibSQLDSN(dsn, authToken string) (driverName string, finalDSN string, isRemote bool, err error) {
	lower := strings.ToLower(dsn)
	if strings.HasPrefix(lower, "libsql://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "wss://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return "", "", false, fmt.Errorf("parse libsql dsn: %w", err)
		}
		if u.Host == "" {
			return "", "", false, fmt.Errorf("invalid libsql dsn %q: missing host", dsn)
		}
		q := u.Query()
		if authToken != "" && q.Get("authToken") == "" && q.Get("auth_token") == "" && q.Get("jwt") == "" {
			q.Set("authToken", authToken)
			u.RawQuery = q.Encode()
		}
		return driverLibSQL, u.String(), true, nil
	}

	return driverSQLite, dsn, false, nil
}

// Open opens a local SQLite or remote TursoDB (libsql) store and runs idempotent schema migrations.
// When dsn is empty, it defaults to ~/.mcp-pita/pita.db and creates the parent directory with 0755.
func Open(dsn string, authToken string) (*Store, error) {
	if dsn == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("resolve user home directory: %w", err)
		}
		dsn = filepath.Join(home, ".mcp-pita", "pita.db")
	}

	sqlDriver, finalDSN, isRemote, err := ResolveLibSQLDSN(dsn, authToken)
	if err != nil {
		return nil, err
	}

	if !isRemote && !isMemoryDSN(finalDSN) && !strings.HasPrefix(finalDSN, "file:") {
		if err := os.MkdirAll(filepath.Dir(finalDSN), 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	db, err := sql.Open(sqlDriver, finalDSN)
	if err != nil {
		return nil, fmt.Errorf("open %s database: %w", sqlDriver, err)
	}

	cleanup := true
	defer func() {
		if cleanup {
			_ = db.Close()
		}
	}()

	ctx := context.Background()
	if !isRemote {
		// Keep a single persistent SQLite connection so :memory: databases do not
		// isolate across connections and concurrent writes serialize without SQLITE_BUSY.
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		db.SetConnMaxLifetime(0)

		if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = ON;"); err != nil {
			return nil, fmt.Errorf("enable foreign_keys pragma: %w", err)
		}
		if _, err := db.ExecContext(ctx, "PRAGMA busy_timeout = 5000;"); err != nil {
			return nil, fmt.Errorf("enable busy_timeout pragma: %w", err)
		}
		if !isMemoryDSN(finalDSN) {
			if _, err := db.ExecContext(ctx, "PRAGMA journal_mode = WAL;"); err != nil {
				return nil, fmt.Errorf("enable WAL pragma: %w", err)
			}
		}
	} else {
		if err := db.PingContext(ctx); err != nil {
			return nil, fmt.Errorf("ping remote libsql database: %w", err)
		}
	}

	displayDriver := driverSQLite
	if isRemote {
		displayDriver = displayLibSQLName
	}

	s := &Store{
		db:         db,
		driverName: displayDriver,
		dsn:        dsn,
		isRemote:   isRemote,
	}

	if err := s.migrate(ctx); err != nil {
		return nil, err
	}

	cleanup = false
	return s, nil
}

// Close closes the underlying database connection pool.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// DriverName returns "sqlite" for local SQLite stores or "turso/libsql" for remote Turso/libSQL stores.
func (s *Store) DriverName() string {
	return s.driverName
}

// DSN returns the configured database path or remote connection URL (without appended auth tokens).
func (s *Store) DSN() string {
	return s.dsn
}

func isMemoryDSN(dsn string) bool {
	return dsn == ":memory:" || strings.Contains(dsn, ":memory:") || strings.Contains(dsn, "mode=memory")
}

func (s *Store) migrate(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS mcp_servers (
			id TEXT PRIMARY KEY,
			slug TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			transport TEXT NOT NULL,
			command TEXT NOT NULL DEFAULT '',
			args_json TEXT NOT NULL DEFAULT '[]',
			url TEXT NOT NULL DEFAULT '',
			headers_json TEXT NOT NULL DEFAULT '{}',
			env_json TEXT NOT NULL DEFAULT '{}',
			cwd TEXT NOT NULL DEFAULT '',
			tags_json TEXT NOT NULL DEFAULT '[]',
			source TEXT NOT NULL DEFAULT '',
			validated INTEGER NOT NULL DEFAULT 0,
			validation_json TEXT NOT NULL DEFAULT '',
			shareable INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS skills (
			id TEXT PRIMARY KEY,
			slug TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			version TEXT NOT NULL DEFAULT '',
			author TEXT NOT NULL DEFAULT '',
			content TEXT NOT NULL DEFAULT '',
			files_json TEXT NOT NULL DEFAULT '{}',
			tags_json TEXT NOT NULL DEFAULT '[]',
			source TEXT NOT NULL DEFAULT '',
			sha256 TEXT NOT NULL DEFAULT '',
			validation_status TEXT NOT NULL DEFAULT 'pending',
			risk_score INTEGER NOT NULL DEFAULT 0,
			validation_json TEXT NOT NULL DEFAULT '',
			shareable INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS installations (
			id TEXT PRIMARY KEY,
			item_type TEXT NOT NULL,
			item_slug TEXT NOT NULL,
			harness_id TEXT NOT NULL,
			scope TEXT NOT NULL,
			project_path TEXT NOT NULL DEFAULT '',
			target_path TEXT NOT NULL DEFAULT '',
			installed_hash TEXT NOT NULL DEFAULT '',
			installed_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE(item_type, item_slug, harness_id, scope, project_path)
		);`,
		`CREATE TABLE IF NOT EXISTS peers (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			url TEXT NOT NULL UNIQUE,
			api_token TEXT NOT NULL DEFAULT '',
			auto_sync INTEGER NOT NULL DEFAULT 0,
			last_sync_at TEXT NOT NULL DEFAULT '',
			last_status TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS audit_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			action TEXT NOT NULL,
			target TEXT NOT NULL,
			details TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_skills_validation_status ON skills(validation_status);`,
		`CREATE INDEX IF NOT EXISTS idx_installations_item ON installations(item_type, item_slug);`,
		`CREATE INDEX IF NOT EXISTS idx_audit_log_created_at ON audit_log(created_at DESC, id DESC);`,
	}

	for _, stmt := range statements {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("run schema migration: %w", err)
		}
	}
	return nil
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

	argsJSON, err := marshalStringSlice(m.Args)
	if err != nil {
		return fmt.Errorf("marshal mcp args: %w", err)
	}
	headersJSON, err := marshalStringMap(m.Headers)
	if err != nil {
		return fmt.Errorf("marshal mcp headers: %w", err)
	}
	envJSON, err := marshalStringMap(m.Env)
	if err != nil {
		return fmt.Errorf("marshal mcp env: %w", err)
	}
	tagsJSON, err := marshalStringSlice(m.Tags)
	if err != nil {
		return fmt.Errorf("marshal mcp tags: %w", err)
	}
	validationJSON, err := marshalValidation(m.Validation)
	if err != nil {
		return fmt.Errorf("marshal mcp validation: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin upsert mcp transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()

	var existingID, existingCreatedRaw string
	err = tx.QueryRowContext(ctx, "SELECT id, created_at FROM mcp_servers WHERE slug = ?", slug).Scan(&existingID, &existingCreatedRaw)
	switch {
	case err == nil:
		createdAt, parseErr := parseTime(existingCreatedRaw)
		if parseErr != nil {
			return fmt.Errorf("parse existing mcp created_at: %w", parseErr)
		}
		m.ID = existingID
		m.CreatedAt = createdAt
		m.UpdatedAt = now

		_, err = tx.ExecContext(ctx, `
			UPDATE mcp_servers
			SET name = ?, description = ?, transport = ?, command = ?, args_json = ?, url = ?,
			    headers_json = ?, env_json = ?, cwd = ?, tags_json = ?, source = ?, validated = ?,
			    validation_json = ?, shareable = ?, updated_at = ?
			WHERE slug = ?`,
			m.Name, m.Description, string(m.Transport), m.Command, argsJSON, m.URL,
			headersJSON, envJSON, m.Cwd, tagsJSON, m.Source, boolToInt(m.Validated),
			validationJSON, boolToInt(m.Shareable), formatTime(m.UpdatedAt), m.Slug,
		)
		if err != nil {
			return fmt.Errorf("update mcp server %q: %w", m.Slug, err)
		}

	case errors.Is(err, sql.ErrNoRows):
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
			m.CreatedAt = m.CreatedAt.UTC()
		}
		if m.UpdatedAt.IsZero() {
			m.UpdatedAt = m.CreatedAt
		} else {
			m.UpdatedAt = m.UpdatedAt.UTC()
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO mcp_servers (`+mcpColumns+`)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			m.ID, m.Slug, m.Name, m.Description, string(m.Transport), m.Command, argsJSON, m.URL,
			headersJSON, envJSON, m.Cwd, tagsJSON, m.Source, boolToInt(m.Validated),
			validationJSON, boolToInt(m.Shareable), formatTime(m.CreatedAt), formatTime(m.UpdatedAt),
		)
		if err != nil {
			return fmt.Errorf("insert mcp server %q: %w", m.Slug, err)
		}

	default:
		return fmt.Errorf("lookup mcp server %q: %w", m.Slug, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit upsert mcp transaction: %w", err)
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

	row := s.db.QueryRowContext(ctx, "SELECT "+mcpColumns+" FROM mcp_servers WHERE slug = ?", norm)
	m, err := scanMCP(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get mcp server %q: %w", norm, err)
	}
	return &m, nil
}

// ListMCPs returns all MCP servers matching f, ordered deterministically by slug.
func (s *Store) ListMCPs(ctx context.Context, f models.MCPFilter) ([]models.MCPServer, error) {
	var clauses []string
	var args []any

	if f.Transport != "" {
		clauses = append(clauses, "transport = ?")
		args = append(args, string(f.Transport))
	}
	if f.ValidatedOnly {
		clauses = append(clauses, "validated = 1")
	}
	if f.ShareableOnly {
		clauses = append(clauses, "shareable = 1")
	}

	query := "SELECT " + mcpColumns + " FROM mcp_servers"
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY slug ASC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list mcp servers: %w", err)
	}
	defer rows.Close()

	needle := strings.ToLower(strings.TrimSpace(f.Query))
	tagFilter := strings.TrimSpace(f.Tag)

	out := make([]models.MCPServer, 0)
	for rows.Next() {
		m, err := scanMCP(rows)
		if err != nil {
			return nil, fmt.Errorf("scan mcp server: %w", err)
		}
		if needle != "" && !matchesQuery(needle, m.Slug, m.Name, m.Description) {
			continue
		}
		if tagFilter != "" && !hasTag(m.Tags, tagFilter) {
			continue
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mcp servers: %w", err)
	}
	return out, nil
}

// DeleteMCP removes an MCP server by slug, returning ErrNotFound if it does not exist.
func (s *Store) DeleteMCP(ctx context.Context, slug string) error {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return ErrNotFound
	}

	res, err := s.db.ExecContext(ctx, "DELETE FROM mcp_servers WHERE slug = ?", norm)
	if err != nil {
		return fmt.Errorf("delete mcp server %q: %w", norm, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted mcp rows: %w", err)
	}
	if n == 0 {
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

	filesJSON, err := marshalStringMap(sk.Files)
	if err != nil {
		return fmt.Errorf("marshal skill files: %w", err)
	}
	tagsJSON, err := marshalStringSlice(sk.Tags)
	if err != nil {
		return fmt.Errorf("marshal skill tags: %w", err)
	}
	validationJSON, err := marshalValidation(sk.Validation)
	if err != nil {
		return fmt.Errorf("marshal skill validation: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin upsert skill transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()

	var existingID, existingCreatedRaw string
	err = tx.QueryRowContext(ctx, "SELECT id, created_at FROM skills WHERE slug = ?", slug).Scan(&existingID, &existingCreatedRaw)
	switch {
	case err == nil:
		createdAt, parseErr := parseTime(existingCreatedRaw)
		if parseErr != nil {
			return fmt.Errorf("parse existing skill created_at: %w", parseErr)
		}
		sk.ID = existingID
		sk.CreatedAt = createdAt
		sk.UpdatedAt = now

		_, err = tx.ExecContext(ctx, `
			UPDATE skills
			SET name = ?, description = ?, version = ?, author = ?, content = ?, files_json = ?,
			    tags_json = ?, source = ?, sha256 = ?, validation_status = ?, risk_score = ?,
			    validation_json = ?, shareable = ?, updated_at = ?
			WHERE slug = ?`,
			sk.Name, sk.Description, sk.Version, sk.Author, sk.Content, filesJSON,
			tagsJSON, sk.Source, sk.SHA256, string(sk.ValidationStatus), sk.RiskScore,
			validationJSON, boolToInt(sk.Shareable), formatTime(sk.UpdatedAt), sk.Slug,
		)
		if err != nil {
			return fmt.Errorf("update skill %q: %w", sk.Slug, err)
		}

	case errors.Is(err, sql.ErrNoRows):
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
			sk.CreatedAt = sk.CreatedAt.UTC()
		}
		if sk.UpdatedAt.IsZero() {
			sk.UpdatedAt = sk.CreatedAt
		} else {
			sk.UpdatedAt = sk.UpdatedAt.UTC()
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO skills (`+skillColumns+`)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			sk.ID, sk.Slug, sk.Name, sk.Description, sk.Version, sk.Author, sk.Content, filesJSON,
			tagsJSON, sk.Source, sk.SHA256, string(sk.ValidationStatus), sk.RiskScore,
			validationJSON, boolToInt(sk.Shareable), formatTime(sk.CreatedAt), formatTime(sk.UpdatedAt),
		)
		if err != nil {
			return fmt.Errorf("insert skill %q: %w", sk.Slug, err)
		}

	default:
		return fmt.Errorf("lookup skill %q: %w", sk.Slug, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit upsert skill transaction: %w", err)
	}
	return nil
}

// GetSkillBySlug retrieves a skill by normalized slug, returning ErrNotFound if missing.
func (s *Store) GetSkillBySlug(ctx context.Context, slug string) (*models.Skill, error) {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return nil, ErrNotFound
	}

	row := s.db.QueryRowContext(ctx, "SELECT "+skillColumns+" FROM skills WHERE slug = ?", norm)
	sk, err := scanSkill(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get skill %q: %w", norm, err)
	}
	return &sk, nil
}

// ListSkills returns all skills matching f, ordered deterministically by slug.
// When f.ValidatedOnly is true, only skills with status "pass" or "warn" are returned.
func (s *Store) ListSkills(ctx context.Context, f models.SkillFilter) ([]models.Skill, error) {
	var clauses []string
	var args []any

	if f.Status != "" {
		clauses = append(clauses, "validation_status = ?")
		args = append(args, string(f.Status))
	}
	if f.ShareableOnly {
		clauses = append(clauses, "shareable = 1")
	}
	if f.ValidatedOnly {
		clauses = append(clauses, "validation_status IN (?, ?)")
		args = append(args, string(models.StatusPass), string(models.StatusWarn))
	}

	query := "SELECT " + skillColumns + " FROM skills"
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY slug ASC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list skills: %w", err)
	}
	defer rows.Close()

	needle := strings.ToLower(strings.TrimSpace(f.Query))
	tagFilter := strings.TrimSpace(f.Tag)

	out := make([]models.Skill, 0)
	for rows.Next() {
		sk, err := scanSkill(rows)
		if err != nil {
			return nil, fmt.Errorf("scan skill: %w", err)
		}
		if needle != "" && !matchesQuery(needle, sk.Slug, sk.Name, sk.Description) {
			continue
		}
		if tagFilter != "" && !hasTag(sk.Tags, tagFilter) {
			continue
		}
		out = append(out, sk)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate skills: %w", err)
	}
	return out, nil
}

// DeleteSkill removes a skill by slug, returning ErrNotFound if it does not exist.
func (s *Store) DeleteSkill(ctx context.Context, slug string) error {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return ErrNotFound
	}

	res, err := s.db.ExecContext(ctx, "DELETE FROM skills WHERE slug = ?", norm)
	if err != nil {
		return fmt.Errorf("delete skill %q: %w", norm, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted skill rows: %w", err)
	}
	if n == 0 {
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

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin record installation transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()

	var existingID, existingInstalledRaw string
	err = tx.QueryRowContext(ctx, `
		SELECT id, installed_at
		FROM installations
		WHERE item_type = ? AND item_slug = ? AND harness_id = ? AND scope = ? AND project_path = ?`,
		inst.ItemType, inst.ItemSlug, inst.HarnessID, string(inst.Scope), inst.ProjectPath,
	).Scan(&existingID, &existingInstalledRaw)

	switch {
	case err == nil:
		installedAt, parseErr := parseTime(existingInstalledRaw)
		if parseErr != nil {
			return fmt.Errorf("parse existing installation installed_at: %w", parseErr)
		}
		inst.ID = existingID
		inst.InstalledAt = installedAt
		inst.UpdatedAt = now

		_, err = tx.ExecContext(ctx, `
			UPDATE installations
			SET target_path = ?, installed_hash = ?, updated_at = ?
			WHERE id = ?`,
			inst.TargetPath, inst.InstalledHash, formatTime(inst.UpdatedAt), inst.ID,
		)
		if err != nil {
			return fmt.Errorf("update installation %q: %w", inst.ID, err)
		}

	case errors.Is(err, sql.ErrNoRows):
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
			inst.InstalledAt = inst.InstalledAt.UTC()
		}
		if inst.UpdatedAt.IsZero() {
			inst.UpdatedAt = inst.InstalledAt
		} else {
			inst.UpdatedAt = inst.UpdatedAt.UTC()
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO installations (`+installationColumns+`)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			inst.ID, inst.ItemType, inst.ItemSlug, inst.HarnessID, string(inst.Scope),
			inst.ProjectPath, inst.TargetPath, inst.InstalledHash,
			formatTime(inst.InstalledAt), formatTime(inst.UpdatedAt),
		)
		if err != nil {
			return fmt.Errorf("insert installation: %w", err)
		}

	default:
		return fmt.Errorf("lookup installation: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit record installation transaction: %w", err)
	}
	return nil
}

// ListInstallations returns installation records matching f in deterministic order.
func (s *Store) ListInstallations(ctx context.Context, f models.InstallFilter) ([]models.Installation, error) {
	var clauses []string
	var args []any

	if f.ItemType != "" {
		clauses = append(clauses, "item_type = ?")
		args = append(args, f.ItemType)
	}
	if f.ItemSlug != "" {
		clauses = append(clauses, "item_slug = ?")
		args = append(args, models.NormalizeSlug(f.ItemSlug))
	}
	if f.HarnessID != "" {
		clauses = append(clauses, "harness_id = ?")
		args = append(args, f.HarnessID)
	}
	if f.Scope != "" {
		clauses = append(clauses, "scope = ?")
		args = append(args, string(f.Scope))
	}
	if f.ProjectPath != "" {
		clauses = append(clauses, "project_path = ?")
		args = append(args, f.ProjectPath)
	}

	query := "SELECT " + installationColumns + " FROM installations"
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY item_type ASC, item_slug ASC, harness_id ASC, scope ASC, project_path ASC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list installations: %w", err)
	}
	defer rows.Close()

	out := make([]models.Installation, 0)
	for rows.Next() {
		inst, err := scanInstallation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan installation: %w", err)
		}
		out = append(out, inst)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate installations: %w", err)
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

	res, err := s.db.ExecContext(ctx, `
		DELETE FROM installations
		WHERE item_type = ? AND item_slug = ? AND harness_id = ? AND scope = ? AND project_path = ?`,
		itemType, normSlug, harnessID, string(scope), projectPath,
	)
	if err != nil {
		return fmt.Errorf("delete installation: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted installation rows: %w", err)
	}
	if n == 0 {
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
		p.CreatedAt = time.Now().UTC()
	} else {
		p.CreatedAt = p.CreatedAt.UTC()
	}
	p.HasToken = p.APIToken != ""

	lastSyncRaw := ""
	if p.LastSyncAt != nil && !p.LastSyncAt.IsZero() {
		t := p.LastSyncAt.UTC()
		p.LastSyncAt = &t
		lastSyncRaw = formatTime(t)
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO peers (`+peerColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.URL, p.APIToken, boolToInt(p.AutoSync),
		lastSyncRaw, p.LastStatus, formatTime(p.CreatedAt),
	)
	if err != nil {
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

	row := s.db.QueryRowContext(ctx, "SELECT "+peerColumns+" FROM peers WHERE id = ? OR name = ? LIMIT 1", key, key)
	p, err := scanPeer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get peer %q: %w", key, err)
	}
	return &p, nil
}

// GetPeerByNameOrURL retrieves a peer matching the provided name or URL, returning ErrNotFound if missing.
func (s *Store) GetPeerByNameOrURL(ctx context.Context, target string) (*models.SyncPeer, error) {
	key := strings.TrimSpace(target)
	if key == "" {
		return nil, ErrNotFound
	}

	row := s.db.QueryRowContext(ctx, "SELECT "+peerColumns+" FROM peers WHERE name = ? OR url = ? LIMIT 1", key, key)
	p, err := scanPeer(row)
	if errors.Is(err, sql.ErrNoRows) {
		trimmed := strings.TrimRight(key, "/")
		if trimmed != "" && trimmed != key {
			row = s.db.QueryRowContext(ctx, "SELECT "+peerColumns+" FROM peers WHERE url = ? LIMIT 1", trimmed)
			p, err = scanPeer(row)
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get peer by name or url %q: %w", key, err)
	}
	return &p, nil
}

// ListPeers returns all configured peers ordered by name, with HasToken populated.
func (s *Store) ListPeers(ctx context.Context) ([]models.SyncPeer, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+peerColumns+" FROM peers ORDER BY name ASC, created_at ASC")
	if err != nil {
		return nil, fmt.Errorf("list peers: %w", err)
	}
	defer rows.Close()

	out := make([]models.SyncPeer, 0)
	for rows.Next() {
		p, err := scanPeer(rows)
		if err != nil {
			return nil, fmt.Errorf("scan peer: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate peers: %w", err)
	}
	return out, nil
}

// UpdatePeerSyncStatus updates last_sync_at and last_status for the peer identified by id.
// Returns ErrNotFound if no peer matches id.
func (s *Store) UpdatePeerSyncStatus(ctx context.Context, id string, syncedAt time.Time, status string) error {
	if strings.TrimSpace(id) == "" {
		return ErrNotFound
	}
	if syncedAt.IsZero() {
		syncedAt = time.Now().UTC()
	} else {
		syncedAt = syncedAt.UTC()
	}

	res, err := s.db.ExecContext(ctx, `
		UPDATE peers
		SET last_sync_at = ?, last_status = ?
		WHERE id = ?`,
		formatTime(syncedAt), status, id,
	)
	if err != nil {
		return fmt.Errorf("update peer %q sync status: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check updated peer rows: %w", err)
	}
	if n == 0 {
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

	res, err := s.db.ExecContext(ctx, "DELETE FROM peers WHERE id = ? OR name = ?", key, key)
	if err != nil {
		return fmt.Errorf("delete peer %q: %w", key, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted peer rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// AppendAudit records an append-only audit log entry with the current UTC timestamp.
func (s *Store) AppendAudit(ctx context.Context, action, target, details string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO audit_log (action, target, details, created_at)
		VALUES (?, ?, ?, ?)`,
		action, target, details, formatTime(time.Now().UTC()),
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

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, action, target, details, created_at
		FROM audit_log
		ORDER BY id DESC
		LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list audit entries: %w", err)
	}
	defer rows.Close()

	out := make([]models.AuditEntry, 0)
	for rows.Next() {
		var entry models.AuditEntry
		var createdRaw string
		if err := rows.Scan(&entry.ID, &entry.Action, &entry.Target, &entry.Details, &createdRaw); err != nil {
			return nil, fmt.Errorf("scan audit entry: %w", err)
		}
		t, err := parseTime(createdRaw)
		if err != nil {
			return nil, fmt.Errorf("parse audit created_at: %w", err)
		}
		entry.CreatedAt = t
		out = append(out, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate audit entries: %w", err)
	}
	return out, nil
}

// Stats computes aggregate counts across MCP servers, skills, installations, and peers.
func (s *Store) Stats(ctx context.Context) (models.CatalogueStats, error) {
	var st models.CatalogueStats
	err := s.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM mcp_servers),
			(SELECT COUNT(*) FROM mcp_servers WHERE validated = 1),
			(SELECT COUNT(*) FROM mcp_servers WHERE shareable = 1),
			(SELECT COUNT(*) FROM skills),
			(SELECT COUNT(*) FROM skills WHERE validation_status = ?),
			(SELECT COUNT(*) FROM skills WHERE validation_status = ?),
			(SELECT COUNT(*) FROM skills WHERE validation_status = ?),
			(SELECT COUNT(*) FROM skills WHERE shareable = 1),
			(SELECT COUNT(*) FROM installations),
			(SELECT COUNT(*) FROM peers)`,
		string(models.StatusPass),
		string(models.StatusWarn),
		string(models.StatusFail),
	).Scan(
		&st.TotalMCPs,
		&st.ValidatedMCPs,
		&st.ShareableMCPs,
		&st.TotalSkills,
		&st.PassedSkills,
		&st.WarnSkills,
		&st.FailedSkills,
		&st.ShareableSkills,
		&st.TotalInstallations,
		&st.TotalPeers,
	)
	if err != nil {
		return models.CatalogueStats{}, fmt.Errorf("query catalogue stats: %w", err)
	}
	return st, nil
}

func scanMCP(scanner rowScanner) (models.MCPServer, error) {
	var (
		m              models.MCPServer
		transport      string
		argsJSON       string
		headersJSON    string
		envJSON        string
		tagsJSON       string
		validatedInt   int
		validationJSON string
		shareableInt   int
		createdRaw     string
		updatedRaw     string
	)
	err := scanner.Scan(
		&m.ID, &m.Slug, &m.Name, &m.Description, &transport, &m.Command,
		&argsJSON, &m.URL, &headersJSON, &envJSON, &m.Cwd, &tagsJSON,
		&m.Source, &validatedInt, &validationJSON, &shareableInt,
		&createdRaw, &updatedRaw,
	)
	if err != nil {
		return models.MCPServer{}, err
	}

	m.Transport = models.TransportType(transport)
	m.Validated = validatedInt != 0
	m.Shareable = shareableInt != 0

	if m.Args, err = unmarshalStringSlice(argsJSON); err != nil {
		return models.MCPServer{}, fmt.Errorf("unmarshal mcp args: %w", err)
	}
	if m.Headers, err = unmarshalStringMap(headersJSON); err != nil {
		return models.MCPServer{}, fmt.Errorf("unmarshal mcp headers: %w", err)
	}
	if m.Env, err = unmarshalStringMap(envJSON); err != nil {
		return models.MCPServer{}, fmt.Errorf("unmarshal mcp env: %w", err)
	}
	if m.Tags, err = unmarshalStringSlice(tagsJSON); err != nil {
		return models.MCPServer{}, fmt.Errorf("unmarshal mcp tags: %w", err)
	}
	if m.Validation, err = unmarshalValidation(validationJSON); err != nil {
		return models.MCPServer{}, fmt.Errorf("unmarshal mcp validation: %w", err)
	}
	if m.CreatedAt, err = parseTime(createdRaw); err != nil {
		return models.MCPServer{}, fmt.Errorf("parse mcp created_at: %w", err)
	}
	if m.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return models.MCPServer{}, fmt.Errorf("parse mcp updated_at: %w", err)
	}
	return m, nil
}

func scanSkill(scanner rowScanner) (models.Skill, error) {
	var (
		sk             models.Skill
		filesJSON      string
		tagsJSON       string
		status         string
		validationJSON string
		shareableInt   int
		createdRaw     string
		updatedRaw     string
	)
	err := scanner.Scan(
		&sk.ID, &sk.Slug, &sk.Name, &sk.Description, &sk.Version, &sk.Author,
		&sk.Content, &filesJSON, &tagsJSON, &sk.Source, &sk.SHA256, &status,
		&sk.RiskScore, &validationJSON, &shareableInt, &createdRaw, &updatedRaw,
	)
	if err != nil {
		return models.Skill{}, err
	}

	sk.ValidationStatus = models.ValidationStatus(status)
	sk.Shareable = shareableInt != 0

	if sk.Files, err = unmarshalStringMap(filesJSON); err != nil {
		return models.Skill{}, fmt.Errorf("unmarshal skill files: %w", err)
	}
	if sk.Tags, err = unmarshalStringSlice(tagsJSON); err != nil {
		return models.Skill{}, fmt.Errorf("unmarshal skill tags: %w", err)
	}
	if sk.Validation, err = unmarshalValidation(validationJSON); err != nil {
		return models.Skill{}, fmt.Errorf("unmarshal skill validation: %w", err)
	}
	if sk.CreatedAt, err = parseTime(createdRaw); err != nil {
		return models.Skill{}, fmt.Errorf("parse skill created_at: %w", err)
	}
	if sk.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return models.Skill{}, fmt.Errorf("parse skill updated_at: %w", err)
	}
	return sk, nil
}

func scanInstallation(scanner rowScanner) (models.Installation, error) {
	var (
		inst         models.Installation
		scope        string
		installedRaw string
		updatedRaw   string
	)
	err := scanner.Scan(
		&inst.ID, &inst.ItemType, &inst.ItemSlug, &inst.HarnessID, &scope,
		&inst.ProjectPath, &inst.TargetPath, &inst.InstalledHash,
		&installedRaw, &updatedRaw,
	)
	if err != nil {
		return models.Installation{}, err
	}
	inst.Scope = models.Scope(scope)
	if inst.InstalledAt, err = parseTime(installedRaw); err != nil {
		return models.Installation{}, fmt.Errorf("parse installation installed_at: %w", err)
	}
	if inst.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return models.Installation{}, fmt.Errorf("parse installation updated_at: %w", err)
	}
	return inst, nil
}

func scanPeer(scanner rowScanner) (models.SyncPeer, error) {
	var (
		p           models.SyncPeer
		autoSyncInt int
		lastSyncRaw sql.NullString
		createdRaw  string
	)
	err := scanner.Scan(
		&p.ID, &p.Name, &p.URL, &p.APIToken, &autoSyncInt,
		&lastSyncRaw, &p.LastStatus, &createdRaw,
	)
	if err != nil {
		return models.SyncPeer{}, err
	}
	p.AutoSync = autoSyncInt != 0
	p.HasToken = p.APIToken != ""

	if p.LastSyncAt, err = parseOptionalTime(lastSyncRaw.String); err != nil {
		return models.SyncPeer{}, fmt.Errorf("parse peer last_sync_at: %w", err)
	}
	if p.CreatedAt, err = parseTime(createdRaw); err != nil {
		return models.SyncPeer{}, fmt.Errorf("parse peer created_at: %w", err)
	}
	return p, nil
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

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, errors.New("empty timestamp")
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

func parseOptionalTime(raw string) (*time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	t, err := parseTime(raw)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func marshalStringSlice(in []string) (string, error) {
	if len(in) == 0 {
		return "[]", nil
	}
	data, err := json.Marshal(in)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func unmarshalStringSlice(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" || trimmed == "null" {
		return nil, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func marshalStringMap(in map[string]string) (string, error) {
	if len(in) == 0 {
		return "{}", nil
	}
	data, err := json.Marshal(in)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func unmarshalStringMap(raw string) (map[string]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" || trimmed == "null" {
		return nil, nil
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func marshalValidation(v *models.ValidationReport) (string, error) {
	if v == nil {
		return "", nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func unmarshalValidation(raw string) (*models.ValidationReport, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var out models.ValidationReport
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, err
	}
	return &out, nil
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
