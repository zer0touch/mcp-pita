package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	surrealdb "github.com/surrealdb/surrealdb.c.go"
	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/models"
)

const defaultSearchLimit = 10

type vectorSimRow struct {
	Slug string  `cbor:"slug"`
	Sim  float64 `cbor:"sim"`
}

func relationTableForType(raw string) (normType string, table string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "memory":
		return "memory", tableMemory, true
	case "role":
		return "role", tableRole, true
	case "skill":
		return "skill", tableSkill, true
	case "plugin", "antigravity_plugin":
		return "plugin", tablePlugin, true
	case "mcp":
		return "mcp", tableMCPServer, true
	default:
		return "", "", false
	}
}

// UpsertRole inserts a new agent role persona or updates an existing role matching the normalized slug.
// Existing ID and CreatedAt are preserved on update.
func (s *Store) UpsertRole(ctx context.Context, r *models.Role) error {
	if r == nil {
		return errors.New("role cannot be nil")
	}

	slugSource := r.Slug
	if strings.TrimSpace(slugSource) == "" {
		slugSource = r.Name
	}
	slug := models.NormalizeSlug(slugSource)
	if slug == "" {
		return errors.New("role slug cannot be empty")
	}
	r.Slug = slug

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	rid := surrealdb.NewRecordID(tableRole, slug)
	now := time.Now().UTC().Round(0)

	existing, err := queryTyped[existingMeta](ctx, s.handle.db, "SELECT uid, created_at FROM $rid", map[string]any{"rid": rid})
	if err != nil {
		return fmt.Errorf("lookup role %q: %w", r.Slug, err)
	}

	if len(existing) > 0 {
		r.ID = existing[0].UID
		r.CreatedAt = existing[0].CreatedAt.UTC().Round(0)
		r.UpdatedAt = now
	} else {
		if r.ID == "" {
			id, idErr := newUUID()
			if idErr != nil {
				return idErr
			}
			r.ID = id
		}
		if r.CreatedAt.IsZero() {
			r.CreatedAt = now
		} else {
			r.CreatedAt = r.CreatedAt.UTC().Round(0)
		}
		if r.UpdatedAt.IsZero() {
			r.UpdatedAt = r.CreatedAt
		} else {
			r.UpdatedAt = r.UpdatedAt.UTC().Round(0)
		}
	}

	rec, err := roleToRecord(r)
	if err != nil {
		return err
	}

	if _, err := execStatements(ctx, s.handle.db, "UPSERT $rid CONTENT $data", map[string]any{
		"rid":  rid,
		"data": rec,
	}); err != nil {
		return fmt.Errorf("upsert role %q: %w", r.Slug, err)
	}
	return nil
}

// GetRoleBySlug retrieves an agent role by normalized slug, returning ErrNotFound if missing.
func (s *Store) GetRoleBySlug(ctx context.Context, slug string) (*models.Role, error) {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return nil, ErrNotFound
	}

	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	rid := surrealdb.NewRecordID(tableRole, norm)
	rows, err := queryTyped[roleRecord](ctx, s.handle.db, "SELECT * FROM $rid", map[string]any{"rid": rid})
	if err != nil {
		return nil, fmt.Errorf("get role %q: %w", norm, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	role, err := recordToRole(rows[0])
	if err != nil {
		return nil, err
	}
	return &role, nil
}

// ListRoles returns all roles matching f, ordered deterministically by slug.
func (s *Store) ListRoles(ctx context.Context, f models.RoleFilter) ([]models.Role, error) {
	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	sql := "SELECT * FROM role"
	if f.ShareableOnly {
		sql += " WHERE shareable = true"
	}
	sql += " ORDER BY slug ASC"

	rows, err := queryTyped[roleRecord](ctx, s.handle.db, sql, nil)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}

	needle := strings.ToLower(strings.TrimSpace(f.Query))
	tagFilter := strings.TrimSpace(f.Tag)

	out := make([]models.Role, 0, len(rows))
	for _, rec := range rows {
		r, convErr := recordToRole(rec)
		if convErr != nil {
			return nil, convErr
		}
		if needle != "" && !matchesQuery(needle, r.Slug, r.Name, r.Description, r.SystemPrompt, strings.Join(r.Capabilities, " "), strings.Join(r.Tags, " ")) {
			continue
		}
		if tagFilter != "" && !hasTag(r.Tags, tagFilter) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// DeleteRole removes a role by normalized slug, returning ErrNotFound if missing.
func (s *Store) DeleteRole(ctx context.Context, slug string) error {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return ErrNotFound
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	rid := surrealdb.NewRecordID(tableRole, norm)
	res, err := execStatements(ctx, s.handle.db, "DELETE $rid RETURN BEFORE", map[string]any{"rid": rid})
	if err != nil {
		return fmt.Errorf("delete role %q: %w", norm, err)
	}
	if deletedRowsCount(res) == 0 {
		return ErrNotFound
	}
	return nil
}

// UpsertMemory inserts or updates an agent memory record keyed by normalized slug.
// Existing ID, CreatedAt, and (when m.AccessCount == 0) AccessCount are preserved on update.
func (s *Store) UpsertMemory(ctx context.Context, m *models.Memory) error {
	if m == nil {
		return errors.New("memory cannot be nil")
	}

	slugSource := m.Slug
	if strings.TrimSpace(slugSource) == "" {
		slugSource = m.Title
	}
	slug := models.NormalizeSlug(slugSource)
	if slug == "" {
		return errors.New("memory slug cannot be empty")
	}
	m.Slug = slug

	if m.Kind == "" {
		m.Kind = models.MemoryContext
	}
	if m.Scope == "" {
		if strings.TrimSpace(m.ProjectPath) != "" {
			m.Scope = models.MemoryScopeProject
		} else {
			m.Scope = models.MemoryScopeGlobal
		}
	}
	if strings.TrimSpace(m.RoleSlug) != "" {
		m.RoleSlug = models.NormalizeSlug(m.RoleSlug)
	}
	if m.ExpiresAt != nil {
		if m.ExpiresAt.IsZero() {
			m.ExpiresAt = nil
		} else {
			t := m.ExpiresAt.UTC().Round(0)
			m.ExpiresAt = &t
		}
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	rid := surrealdb.NewRecordID(tableMemory, slug)
	now := time.Now().UTC().Round(0)

	existing, err := queryTyped[existingMeta](ctx, s.handle.db, "SELECT uid, created_at, access_count FROM $rid", map[string]any{"rid": rid})
	if err != nil {
		return fmt.Errorf("lookup memory %q: %w", m.Slug, err)
	}

	if len(existing) > 0 {
		m.ID = existing[0].UID
		m.CreatedAt = existing[0].CreatedAt.UTC().Round(0)
		m.UpdatedAt = now
		if m.AccessCount == 0 && existing[0].AccessCount > 0 {
			m.AccessCount = existing[0].AccessCount
		}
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

	rec, err := memoryToRecord(m)
	if err != nil {
		return err
	}

	if _, err := execStatements(ctx, s.handle.db, "UPSERT $rid CONTENT $data", map[string]any{
		"rid":  rid,
		"data": rec,
	}); err != nil {
		return fmt.Errorf("upsert memory %q: %w", m.Slug, err)
	}
	return nil
}

// GetMemoryBySlug retrieves a memory entry by normalized slug, returning ErrNotFound if missing.
func (s *Store) GetMemoryBySlug(ctx context.Context, slug string) (*models.Memory, error) {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return nil, ErrNotFound
	}

	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	rid := surrealdb.NewRecordID(tableMemory, norm)
	rows, err := queryTyped[memoryRecord](ctx, s.handle.db, "SELECT * FROM $rid", map[string]any{"rid": rid})
	if err != nil {
		return nil, fmt.Errorf("get memory %q: %w", norm, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	mem, err := recordToMemory(rows[0])
	if err != nil {
		return nil, err
	}
	return &mem, nil
}

// ListMemories returns non-expired memories matching f, sorted by importance descending
// and updated_at descending, capped by f.Limit when > 0.
func (s *Store) ListMemories(ctx context.Context, f models.MemoryFilter) ([]models.Memory, error) {
	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	out, err := s.listMemoriesLocked(ctx, f, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) listMemoriesLocked(ctx context.Context, f models.MemoryFilter, now time.Time) ([]models.Memory, error) {
	var clauses []string
	vars := make(map[string]any)

	if f.Kind != "" {
		clauses = append(clauses, "kind = $kind")
		vars["kind"] = string(f.Kind)
	}
	if f.Scope != "" {
		clauses = append(clauses, "scope = $scope")
		vars["scope"] = string(f.Scope)
	}
	if strings.TrimSpace(f.ProjectPath) != "" {
		clauses = append(clauses, "project_path = $project_path")
		vars["project_path"] = strings.TrimSpace(f.ProjectPath)
	}
	if strings.TrimSpace(f.RoleSlug) != "" {
		clauses = append(clauses, "role_slug = $role_slug")
		vars["role_slug"] = models.NormalizeSlug(f.RoleSlug)
	}
	if f.ShareableOnly {
		clauses = append(clauses, "shareable = true")
	}

	sql := "SELECT * FROM memory"
	if len(clauses) > 0 {
		sql += " WHERE " + strings.Join(clauses, " AND ")
	}

	rows, err := queryTyped[memoryRecord](ctx, s.handle.db, sql, vars)
	if err != nil {
		return nil, fmt.Errorf("list memories: %w", err)
	}

	needle := strings.ToLower(strings.TrimSpace(f.Query))
	tagFilter := strings.TrimSpace(f.Tag)

	out := make([]models.Memory, 0, len(rows))
	for _, rec := range rows {
		mem, convErr := recordToMemory(rec)
		if convErr != nil {
			return nil, convErr
		}
		if mem.ExpiresAt != nil && mem.ExpiresAt.Before(now) {
			continue
		}
		if needle != "" && !matchesQuery(needle, mem.Slug, mem.Title, mem.Summary, mem.Content, strings.Join(mem.Tags, " ")) {
			continue
		}
		if tagFilter != "" && !hasTag(mem.Tags, tagFilter) {
			continue
		}
		out = append(out, mem)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Importance != out[j].Importance {
			return out[i].Importance > out[j].Importance
		}
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
		return out[i].Slug < out[j].Slug
	})

	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

// DeleteMemory removes a memory by normalized slug, returning ErrNotFound if missing.
func (s *Store) DeleteMemory(ctx context.Context, slug string) error {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return ErrNotFound
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	rid := surrealdb.NewRecordID(tableMemory, norm)
	res, err := execStatements(ctx, s.handle.db, "DELETE $rid RETURN BEFORE", map[string]any{"rid": rid})
	if err != nil {
		return fmt.Errorf("delete memory %q: %w", norm, err)
	}
	if deletedRowsCount(res) == 0 {
		return ErrNotFound
	}
	return nil
}

// TouchMemoryAccess increments access_count on the memory identified by slug.
// Returns ErrNotFound if no matching memory exists.
func (s *Store) TouchMemoryAccess(ctx context.Context, slug string) error {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return ErrNotFound
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	rid := surrealdb.NewRecordID(tableMemory, norm)
	res, err := execStatements(ctx, s.handle.db, "UPDATE $rid SET access_count = (access_count ?? 0) + 1 RETURN AFTER", map[string]any{"rid": rid})
	if err != nil {
		return fmt.Errorf("touch memory access %q: %w", norm, err)
	}
	if deletedRowsCount(res) == 0 {
		return ErrNotFound
	}
	return nil
}

// AddRelation creates or updates a directed graph edge between two entities using SurrealDB RELATE.
// Valid entity types are "memory", "role", "skill", and "mcp".
func (s *Store) AddRelation(ctx context.Context, rel *models.MemoryRelation) error {
	if rel == nil {
		return errors.New("relation cannot be nil")
	}

	fromType, fromTable, ok := relationTableForType(rel.FromType)
	if !ok {
		return fmt.Errorf("invalid relation from_type %q: must be memory, role, skill, or mcp", rel.FromType)
	}
	toType, toTable, ok := relationTableForType(rel.ToType)
	if !ok {
		return fmt.Errorf("invalid relation to_type %q: must be memory, role, skill, or mcp", rel.ToType)
	}

	fromSlug := models.NormalizeSlug(rel.FromSlug)
	if fromSlug == "" {
		return errors.New("relation from_slug cannot be empty")
	}
	toSlug := models.NormalizeSlug(rel.ToSlug)
	if toSlug == "" {
		return errors.New("relation to_slug cannot be empty")
	}
	relName := strings.TrimSpace(rel.Relation)
	if relName == "" {
		return errors.New("relation type cannot be empty")
	}

	rel.FromType = fromType
	rel.FromSlug = fromSlug
	rel.ToType = toType
	rel.ToSlug = toSlug
	rel.Relation = relName

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	now := time.Now().UTC().Round(0)
	existing, err := queryTyped[relationRecord](ctx, s.handle.db, `
		SELECT * FROM relates_to
		WHERE from_type = $from_type AND from_slug = $from_slug AND relation = $relation AND to_type = $to_type AND to_slug = $to_slug
		LIMIT 1`,
		map[string]any{
			"from_type": rel.FromType,
			"from_slug": rel.FromSlug,
			"relation":  rel.Relation,
			"to_type":   rel.ToType,
			"to_slug":   rel.ToSlug,
		},
	)
	if err != nil {
		return fmt.Errorf("lookup relation: %w", err)
	}

	if len(existing) > 0 {
		rel.ID = existing[0].UID
		rel.CreatedAt = existing[0].CreatedAt.UTC().Round(0)
		if _, err := execStatements(ctx, s.handle.db, `
			UPDATE relates_to
			SET weight = $weight, note = $note
			WHERE uid = $uid`,
			map[string]any{
				"weight": rel.Weight,
				"note":   rel.Note,
				"uid":    rel.ID,
			},
		); err != nil {
			return fmt.Errorf("update relation %q: %w", rel.ID, err)
		}
		return nil
	}

	if rel.ID == "" {
		id, idErr := newUUID()
		if idErr != nil {
			return idErr
		}
		rel.ID = id
	}
	if rel.CreatedAt.IsZero() {
		rel.CreatedAt = now
	} else {
		rel.CreatedAt = rel.CreatedAt.UTC().Round(0)
	}

	rec := relationRecord{
		UID:       rel.ID,
		FromType:  rel.FromType,
		FromSlug:  rel.FromSlug,
		Relation:  rel.Relation,
		ToType:    rel.ToType,
		ToSlug:    rel.ToSlug,
		Weight:    rel.Weight,
		Note:      rel.Note,
		CreatedAt: rel.CreatedAt,
	}

	fromRID := surrealdb.NewRecordID(fromTable, rel.FromSlug)
	toRID := surrealdb.NewRecordID(toTable, rel.ToSlug)

	if _, err := execStatements(ctx, s.handle.db, "RELATE $from -> relates_to -> $to CONTENT $data", map[string]any{
		"from": fromRID,
		"to":   toRID,
		"data": rec,
	}); err != nil {
		return fmt.Errorf("relate %s:%s -> %s:%s: %w", rel.FromType, rel.FromSlug, rel.ToType, rel.ToSlug, err)
	}
	return nil
}

// ListRelations returns graph edges matching (fromType, fromSlug) as either source or target,
// or all edges when fromSlug is empty.
func (s *Store) ListRelations(ctx context.Context, fromType, fromSlug string) ([]models.MemoryRelation, error) {
	normSlug := models.NormalizeSlug(fromSlug)
	trimmedType := strings.TrimSpace(fromType)
	var normType string
	if trimmedType != "" {
		var ok bool
		normType, _, ok = relationTableForType(trimmedType)
		if !ok {
			return nil, fmt.Errorf("invalid relation entity type %q: must be memory, role, skill, or mcp", fromType)
		}
	}

	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	var sql string
	vars := make(map[string]any)
	switch {
	case normSlug != "" && normType != "":
		sql = "SELECT * FROM relates_to WHERE (from_type = $type AND from_slug = $slug) OR (to_type = $type AND to_slug = $slug) ORDER BY created_at DESC, uid ASC"
		vars["type"] = normType
		vars["slug"] = normSlug
	case normSlug != "":
		sql = "SELECT * FROM relates_to WHERE from_slug = $slug OR to_slug = $slug ORDER BY created_at DESC, uid ASC"
		vars["slug"] = normSlug
	case normType != "":
		sql = "SELECT * FROM relates_to WHERE from_type = $type OR to_type = $type ORDER BY created_at DESC, uid ASC"
		vars["type"] = normType
	default:
		sql = "SELECT * FROM relates_to ORDER BY created_at DESC, uid ASC"
	}

	rows, err := queryTyped[relationRecord](ctx, s.handle.db, sql, vars)
	if err != nil {
		return nil, fmt.Errorf("list relations: %w", err)
	}

	out := make([]models.MemoryRelation, 0, len(rows))
	for _, rec := range rows {
		out = append(out, recordToRelation(rec))
	}
	return out, nil
}

// DeleteRelation removes a graph relation by its ID, returning ErrNotFound if missing.
func (s *Store) DeleteRelation(ctx context.Context, id string) error {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return ErrNotFound
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	var res []surrealdb.QueryResult
	var err error
	if strings.HasPrefix(trimmed, tableRelatesTo+":") {
		short := strings.TrimPrefix(trimmed, tableRelatesTo+":")
		rid := surrealdb.NewRecordID(tableRelatesTo, short)
		res, err = execStatements(ctx, s.handle.db, "DELETE FROM relates_to WHERE uid = $uid OR id = $rid RETURN BEFORE", map[string]any{
			"uid": trimmed,
			"rid": rid,
		})
	} else {
		res, err = execStatements(ctx, s.handle.db, "DELETE FROM relates_to WHERE uid = $uid RETURN BEFORE", map[string]any{
			"uid": trimmed,
		})
	}
	if err != nil {
		return fmt.Errorf("delete relation %q: %w", trimmed, err)
	}
	if deletedRowsCount(res) == 0 {
		return ErrNotFound
	}
	return nil
}

// SemanticSearch performs vector cosine similarity (leveraging SurrealQL vector::similarity::cosine
// for 384-dim vectors and embeddings.CosineSimilarity) plus lexical boosting across requested types.
// StatusFail and StatusPending skills and expired memories are never returned.
func (s *Store) SemanticSearch(ctx context.Context, queryVec []float32, queryText string, types []string, limit int) (models.DiscoveryResult, error) {
	if limit <= 0 {
		limit = defaultSearchLimit
	}

	typeSet := normalizeDiscoveryTypes(types)

	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return models.DiscoveryResult{}, err
	}

	out := models.DiscoveryResult{
		Query: queryText,
	}

	if typeSet["mcp"] {
		hits, err := s.searchMCPHits(ctx, queryVec, queryText, limit)
		if err != nil {
			return models.DiscoveryResult{}, err
		}
		out.MCPs = hits
	}
	if typeSet["skill"] {
		hits, err := s.searchSkillHits(ctx, queryVec, queryText, limit)
		if err != nil {
			return models.DiscoveryResult{}, err
		}
		out.Skills = hits
	}
	if typeSet["plugin"] {
		hits, err := s.searchPluginHits(ctx, queryVec, queryText, limit)
		if err != nil {
			return models.DiscoveryResult{}, err
		}
		out.Plugins = hits
	}
	if typeSet["role"] {
		hits, err := s.searchRoleHits(ctx, queryVec, queryText, limit)
		if err != nil {
			return models.DiscoveryResult{}, err
		}
		out.Roles = hits
	}
	if typeSet["memory"] {
		hits, err := s.searchMemoryHits(ctx, queryVec, queryText, limit)
		if err != nil {
			return models.DiscoveryResult{}, err
		}
		out.Memories = hits
	}

	return out, nil
}

func (s *Store) queryVectorSims(ctx context.Context, table, extraWhere string, vars map[string]any, queryVec []float32) (map[string]float64, error) {
	if len(queryVec) != embeddings.DefaultDimensions {
		return nil, nil
	}
	qVars := make(map[string]any, len(vars)+1)
	for k, v := range vars {
		qVars[k] = v
	}
	qVars["vec"] = queryVec

	where := "embedding != NONE"
	if extraWhere != "" {
		where += " AND " + extraWhere
	}
	sql := fmt.Sprintf("SELECT slug, vector::similarity::cosine(embedding, $vec) AS sim FROM %s WHERE %s", table, where)
	rows, err := queryTyped[vectorSimRow](ctx, s.handle.db, sql, qVars)
	if err != nil {
		return nil, err
	}
	sims := make(map[string]float64, len(rows))
	for _, row := range rows {
		sims[row.Slug] = row.Sim
	}
	return sims, nil
}

func (s *Store) searchMCPHits(ctx context.Context, queryVec []float32, queryText string, limit int) ([]models.SemanticHit, error) {
	rows, err := queryTyped[mcpRecord](ctx, s.handle.db, "SELECT * FROM mcp_server ORDER BY slug ASC", nil)
	if err != nil {
		return nil, fmt.Errorf("semantic search mcps: %w", err)
	}
	sims, err := s.queryVectorSims(ctx, tableMCPServer, "", nil, queryVec)
	if err != nil {
		return nil, fmt.Errorf("semantic vector mcps: %w", err)
	}

	hits := make([]models.SemanticHit, 0, len(rows))
	for _, rec := range rows {
		m, convErr := recordToMCP(rec)
		if convErr != nil {
			return nil, convErr
		}
		cosSim := cosineForItem(m.Slug, m.Embedding, queryVec, sims)
		lex := computeLexicalBoost(queryText, m.Slug, m.Name, m.Description, m.Tags, string(m.Transport)+" "+m.Command+" "+strings.Join(m.Args, " "))
		score, ok := combineSearchScore(cosSim, lex, queryVec, queryText)
		if !ok {
			continue
		}
		hits = append(hits, models.SemanticHit{
			ItemType:    "mcp",
			Slug:        m.Slug,
			Name:        m.Name,
			Description: m.Description,
			Score:       score,
			Tags:        m.Tags,
			Metadata: map[string]any{
				"transport": string(m.Transport),
				"validated": m.Validated,
				"shareable": m.Shareable,
			},
		})
	}
	return sortAndLimitHits(hits, limit), nil
}

func (s *Store) searchSkillHits(ctx context.Context, queryVec []float32, queryText string, limit int) ([]models.SemanticHit, error) {
	vars := map[string]any{
		"pass_status": string(models.StatusPass),
		"warn_status": string(models.StatusWarn),
	}
	rows, err := queryTyped[skillRecord](ctx, s.handle.db, "SELECT * FROM skill WHERE validation_status IN [$pass_status, $warn_status] ORDER BY slug ASC", vars)
	if err != nil {
		return nil, fmt.Errorf("semantic search skills: %w", err)
	}
	sims, err := s.queryVectorSims(ctx, tableSkill, "validation_status IN [$pass_status, $warn_status]", vars, queryVec)
	if err != nil {
		return nil, fmt.Errorf("semantic vector skills: %w", err)
	}

	hits := make([]models.SemanticHit, 0, len(rows))
	for _, rec := range rows {
		sk, convErr := recordToSkill(rec)
		if convErr != nil {
			return nil, convErr
		}
		// Defense in depth: never return fail or pending skills.
		if sk.ValidationStatus != models.StatusPass && sk.ValidationStatus != models.StatusWarn {
			continue
		}
		cosSim := cosineForItem(sk.Slug, sk.Embedding, queryVec, sims)
		lex := computeLexicalBoost(queryText, sk.Slug, sk.Name, sk.Description, sk.Tags, sk.Content)
		score, ok := combineSearchScore(cosSim, lex, queryVec, queryText)
		if !ok {
			continue
		}
		hits = append(hits, models.SemanticHit{
			ItemType:    "skill",
			Slug:        sk.Slug,
			Name:        sk.Name,
			Description: sk.Description,
			Score:       score,
			Tags:        sk.Tags,
			Metadata: map[string]any{
				"validation_status": string(sk.ValidationStatus),
				"risk_score":        sk.RiskScore,
				"version":           sk.Version,
				"shareable":         sk.Shareable,
			},
		})
	}
	return sortAndLimitHits(hits, limit), nil
}

func (s *Store) searchRoleHits(ctx context.Context, queryVec []float32, queryText string, limit int) ([]models.SemanticHit, error) {
	rows, err := queryTyped[roleRecord](ctx, s.handle.db, "SELECT * FROM role ORDER BY slug ASC", nil)
	if err != nil {
		return nil, fmt.Errorf("semantic search roles: %w", err)
	}
	sims, err := s.queryVectorSims(ctx, tableRole, "", nil, queryVec)
	if err != nil {
		return nil, fmt.Errorf("semantic vector roles: %w", err)
	}

	hits := make([]models.SemanticHit, 0, len(rows))
	for _, rec := range rows {
		r, convErr := recordToRole(rec)
		if convErr != nil {
			return nil, convErr
		}
		cosSim := cosineForItem(r.Slug, r.Embedding, queryVec, sims)
		extra := r.SystemPrompt + " " + strings.Join(r.Capabilities, " ") + " " + strings.Join(r.RecommendedSkills, " ") + " " + strings.Join(r.RecommendedMCPs, " ")
		lex := computeLexicalBoost(queryText, r.Slug, r.Name, r.Description, r.Tags, extra)
		score, ok := combineSearchScore(cosSim, lex, queryVec, queryText)
		if !ok {
			continue
		}
		hits = append(hits, models.SemanticHit{
			ItemType:    "role",
			Slug:        r.Slug,
			Name:        r.Name,
			Description: r.Description,
			Score:       score,
			Tags:        r.Tags,
			Metadata: map[string]any{
				"default_harness":    r.DefaultHarness,
				"capabilities":       r.Capabilities,
				"recommended_skills": r.RecommendedSkills,
				"recommended_mcps":   r.RecommendedMCPs,
				"shareable":          r.Shareable,
			},
		})
	}
	return sortAndLimitHits(hits, limit), nil
}

func (s *Store) searchMemoryHits(ctx context.Context, queryVec []float32, queryText string, limit int) ([]models.SemanticHit, error) {
	rows, err := queryTyped[memoryRecord](ctx, s.handle.db, "SELECT * FROM memory ORDER BY slug ASC", nil)
	if err != nil {
		return nil, fmt.Errorf("semantic search memories: %w", err)
	}
	sims, err := s.queryVectorSims(ctx, tableMemory, "", nil, queryVec)
	if err != nil {
		return nil, fmt.Errorf("semantic vector memories: %w", err)
	}

	now := time.Now().UTC()
	hits := make([]models.SemanticHit, 0, len(rows))
	for _, rec := range rows {
		mem, convErr := recordToMemory(rec)
		if convErr != nil {
			return nil, convErr
		}
		if mem.ExpiresAt != nil && mem.ExpiresAt.Before(now) {
			continue
		}
		cosSim := cosineForItem(mem.Slug, mem.Embedding, queryVec, sims)
		lex := computeLexicalBoost(queryText, mem.Slug, mem.Title, mem.Summary, mem.Tags, mem.Content+" "+mem.RoleSlug)
		score, ok := combineSearchScore(cosSim, lex, queryVec, queryText)
		if !ok {
			continue
		}
		desc := mem.Summary
		if strings.TrimSpace(desc) == "" {
			desc = truncateSnippet(mem.Content, 200)
		}
		hits = append(hits, models.SemanticHit{
			ItemType:    "memory",
			Slug:        mem.Slug,
			Name:        mem.Title,
			Description: desc,
			Score:       score,
			Tags:        mem.Tags,
			Scope:       string(mem.Scope),
			Kind:        string(mem.Kind),
			Metadata: map[string]any{
				"project_path": mem.ProjectPath,
				"role_slug":    mem.RoleSlug,
				"importance":   mem.Importance,
				"confidence":   mem.Confidence,
				"access_count": mem.AccessCount,
			},
		})
	}
	return sortAndLimitHits(hits, limit), nil
}

// BootstrapContext assembles relevant memories, graph relations, recommended roles,
// validated skills (pass/warn only), and validated MCPs for a blank agent starting on a project.
func (s *Store) BootstrapContext(ctx context.Context, projectPath, task string, queryVec []float32, roleSlug string, detectedHarnesses []string, limit int) (models.BootstrapContext, error) {
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	cleanProj := strings.TrimSpace(projectPath)
	cleanTask := strings.TrimSpace(task)
	normRole := models.NormalizeSlug(roleSlug)

	var harnessesCopy []string
	harnessSet := make(map[string]bool, len(detectedHarnesses))
	for _, h := range detectedHarnesses {
		trimmed := strings.TrimSpace(h)
		if trimmed != "" {
			harnessesCopy = append(harnessesCopy, trimmed)
			harnessSet[strings.ToLower(trimmed)] = true
		}
	}

	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return models.BootstrapContext{}, err
	}

	now := time.Now().UTC().Round(0)

	// 1. Gather and rank relevant non-expired memories.
	allMemories, err := s.listMemoriesLocked(ctx, models.MemoryFilter{}, now)
	if err != nil {
		return models.BootstrapContext{}, err
	}
	type rankedMemory struct {
		mem   models.Memory
		score float64
	}
	eligibleMemories := make([]rankedMemory, 0, len(allMemories))
	for _, mem := range allMemories {
		if !memoryEligibleForBootstrap(mem, cleanProj, normRole) {
			continue
		}
		score := embeddings.CosineSimilarity(queryVec, mem.Embedding)
		score += computeLexicalBoost(cleanTask, mem.Slug, mem.Title, mem.Summary, mem.Tags, mem.Content)
		if cleanProj != "" && mem.ProjectPath != "" && pathsRelated(mem.ProjectPath, cleanProj) {
			score += 0.25
		}
		if normRole != "" && mem.RoleSlug != "" && mem.RoleSlug == normRole {
			score += 0.25
		}
		if mem.Scope == models.MemoryScopeGlobal {
			score += 0.05
		}
		score += 0.15 * clamp01(mem.Importance)
		eligibleMemories = append(eligibleMemories, rankedMemory{mem: mem, score: score})
	}
	sort.Slice(eligibleMemories, func(i, j int) bool {
		if eligibleMemories[i].score != eligibleMemories[j].score {
			return eligibleMemories[i].score > eligibleMemories[j].score
		}
		if !eligibleMemories[i].mem.UpdatedAt.Equal(eligibleMemories[j].mem.UpdatedAt) {
			return eligibleMemories[i].mem.UpdatedAt.After(eligibleMemories[j].mem.UpdatedAt)
		}
		return eligibleMemories[i].mem.Slug < eligibleMemories[j].mem.Slug
	})
	if len(eligibleMemories) > limit {
		eligibleMemories = eligibleMemories[:limit]
	}
	memories := make([]models.Memory, len(eligibleMemories))
	memorySlugs := make(map[string]bool, len(eligibleMemories))
	for i, rm := range eligibleMemories {
		memories[i] = rm.mem
		memorySlugs[rm.mem.Slug] = true
	}

	// 2. Gather and rank roles.
	roleRows, err := queryTyped[roleRecord](ctx, s.handle.db, "SELECT * FROM role ORDER BY slug ASC", nil)
	if err != nil {
		return models.BootstrapContext{}, fmt.Errorf("bootstrap query roles: %w", err)
	}
	type rankedRole struct {
		role  models.Role
		score float64
	}
	rankedRoles := make([]rankedRole, 0, len(roleRows))
	for _, rec := range roleRows {
		r, convErr := recordToRole(rec)
		if convErr != nil {
			return models.BootstrapContext{}, convErr
		}
		score := embeddings.CosineSimilarity(queryVec, r.Embedding)
		extra := r.SystemPrompt + " " + strings.Join(r.Capabilities, " ") + " " + strings.Join(r.RecommendedSkills, " ") + " " + strings.Join(r.RecommendedMCPs, " ")
		score += computeLexicalBoost(cleanTask, r.Slug, r.Name, r.Description, r.Tags, extra)
		if normRole != "" && r.Slug == normRole {
			score += 1.0
		}
		if r.DefaultHarness != "" && harnessSet[strings.ToLower(r.DefaultHarness)] {
			score += 0.15
		}
		rankedRoles = append(rankedRoles, rankedRole{role: r, score: score})
	}
	sort.Slice(rankedRoles, func(i, j int) bool {
		if rankedRoles[i].score != rankedRoles[j].score {
			return rankedRoles[i].score > rankedRoles[j].score
		}
		return rankedRoles[i].role.Slug < rankedRoles[j].role.Slug
	})
	if len(rankedRoles) > limit {
		rankedRoles = rankedRoles[:limit]
	}
	roles := make([]models.Role, len(rankedRoles))
	roleSlugs := make(map[string]bool, len(rankedRoles))
	recSkillSlugs := make(map[string]bool)
	recMCPSlugs := make(map[string]bool)
	for i, rr := range rankedRoles {
		roles[i] = rr.role
		roleSlugs[rr.role.Slug] = true
		for _, sk := range rr.role.RecommendedSkills {
			if norm := models.NormalizeSlug(sk); norm != "" {
				recSkillSlugs[norm] = true
			}
		}
		for _, m := range rr.role.RecommendedMCPs {
			if norm := models.NormalizeSlug(m); norm != "" {
				recMCPSlugs[norm] = true
			}
		}
	}

	// 3. Collect graph relations connected to selected memories or roles.
	allRelRows, err := queryTyped[relationRecord](ctx, s.handle.db, "SELECT * FROM relates_to ORDER BY weight DESC, created_at DESC, uid ASC", nil)
	if err != nil {
		return models.BootstrapContext{}, fmt.Errorf("bootstrap query relations: %w", err)
	}
	relations := make([]models.MemoryRelation, 0)
	seenRel := make(map[string]bool)
	for _, rec := range allRelRows {
		rel := recordToRelation(rec)
		matchesMemory := (rel.FromType == "memory" && memorySlugs[rel.FromSlug]) || (rel.ToType == "memory" && memorySlugs[rel.ToSlug])
		matchesRole := (rel.FromType == "role" && roleSlugs[rel.FromSlug]) || (rel.ToType == "role" && roleSlugs[rel.ToSlug])
		if !matchesMemory && !matchesRole {
			continue
		}
		if seenRel[rel.ID] {
			continue
		}
		seenRel[rel.ID] = true
		relations = append(relations, rel)
		if rel.FromType == "skill" {
			recSkillSlugs[rel.FromSlug] = true
		}
		if rel.ToType == "skill" {
			recSkillSlugs[rel.ToSlug] = true
		}
		if rel.FromType == "mcp" {
			recMCPSlugs[rel.FromSlug] = true
		}
		if rel.ToType == "mcp" {
			recMCPSlugs[rel.ToSlug] = true
		}
	}

	// 4. Gather validated skills (pass/warn ONLY).
	skillRows, err := queryTyped[skillRecord](ctx, s.handle.db, `
		SELECT * FROM skill
		WHERE validation_status IN [$pass_status, $warn_status]
		ORDER BY slug ASC`,
		map[string]any{
			"pass_status": string(models.StatusPass),
			"warn_status": string(models.StatusWarn),
		},
	)
	if err != nil {
		return models.BootstrapContext{}, fmt.Errorf("bootstrap query skills: %w", err)
	}
	type rankedSkill struct {
		skill models.Skill
		score float64
	}
	rankedSkills := make([]rankedSkill, 0, len(skillRows))
	for _, rec := range skillRows {
		sk, convErr := recordToSkill(rec)
		if convErr != nil {
			return models.BootstrapContext{}, convErr
		}
		if sk.ValidationStatus != models.StatusPass && sk.ValidationStatus != models.StatusWarn {
			continue
		}
		score := embeddings.CosineSimilarity(queryVec, sk.Embedding)
		score += computeLexicalBoost(cleanTask, sk.Slug, sk.Name, sk.Description, sk.Tags, sk.Content)
		if recSkillSlugs[sk.Slug] {
			score += 0.30
		}
		rankedSkills = append(rankedSkills, rankedSkill{skill: sk, score: score})
	}
	sort.Slice(rankedSkills, func(i, j int) bool {
		if rankedSkills[i].score != rankedSkills[j].score {
			return rankedSkills[i].score > rankedSkills[j].score
		}
		return rankedSkills[i].skill.Slug < rankedSkills[j].skill.Slug
	})
	if len(rankedSkills) > limit {
		rankedSkills = rankedSkills[:limit]
	}
	skills := make([]models.Skill, len(rankedSkills))
	for i, rs := range rankedSkills {
		skills[i] = rs.skill
	}

	// 5. Gather validated MCPs (redacting sensitive env/headers).
	mcpRows, err := queryTyped[mcpRecord](ctx, s.handle.db, "SELECT * FROM mcp_server WHERE validated = true ORDER BY slug ASC", nil)
	if err != nil {
		return models.BootstrapContext{}, fmt.Errorf("bootstrap query mcps: %w", err)
	}
	type rankedMCP struct {
		mcp   models.MCPServer
		score float64
	}
	rankedMCPs := make([]rankedMCP, 0, len(mcpRows))
	for _, rec := range mcpRows {
		m, convErr := recordToMCP(rec)
		if convErr != nil {
			return models.BootstrapContext{}, convErr
		}
		score := embeddings.CosineSimilarity(queryVec, m.Embedding)
		score += computeLexicalBoost(cleanTask, m.Slug, m.Name, m.Description, m.Tags, string(m.Transport)+" "+m.Command)
		if recMCPSlugs[m.Slug] {
			score += 0.30
		}
		rankedMCPs = append(rankedMCPs, rankedMCP{mcp: sanitizeMCPForBootstrap(m), score: score})
	}
	sort.Slice(rankedMCPs, func(i, j int) bool {
		if rankedMCPs[i].score != rankedMCPs[j].score {
			return rankedMCPs[i].score > rankedMCPs[j].score
		}
		return rankedMCPs[i].mcp.Slug < rankedMCPs[j].mcp.Slug
	})
	if len(rankedMCPs) > limit {
		rankedMCPs = rankedMCPs[:limit]
	}
	mcps := make([]models.MCPServer, len(rankedMCPs))
	for i, rm := range rankedMCPs {
		mcps[i] = rm.mcp
	}

	// 6. Gather validated Antigravity plugins.
	pluginVars := map[string]any{
		"pass_status": string(models.StatusPass),
		"warn_status": string(models.StatusWarn),
	}
	pluginRows, err := queryTyped[pluginRecord](ctx, s.handle.db, "SELECT * FROM antigravity_plugin WHERE validation_status IN [$pass_status, $warn_status] ORDER BY slug ASC", pluginVars)
	if err != nil {
		return models.BootstrapContext{}, fmt.Errorf("bootstrap query plugins: %w", err)
	}
	type rankedPlugin struct {
		plugin models.AntigravityPlugin
		score  float64
	}
	rankedPlugins := make([]rankedPlugin, 0, len(pluginRows))
	for _, rec := range pluginRows {
		p, convErr := recordToPlugin(rec)
		if convErr != nil {
			return models.BootstrapContext{}, convErr
		}
		if p.ValidationStatus != models.StatusPass && p.ValidationStatus != models.StatusWarn {
			continue
		}
		score := embeddings.CosineSimilarity(queryVec, p.Embedding)
		score += computeLexicalBoost(cleanTask, p.Slug, p.Name, p.Description, p.Tags, p.DisplayName+" "+strings.Join(p.SuggestedPrompts, " "))
		rankedPlugins = append(rankedPlugins, rankedPlugin{plugin: p, score: score})
	}
	sort.Slice(rankedPlugins, func(i, j int) bool {
		if rankedPlugins[i].score != rankedPlugins[j].score {
			return rankedPlugins[i].score > rankedPlugins[j].score
		}
		return rankedPlugins[i].plugin.Slug < rankedPlugins[j].plugin.Slug
	})
	if len(rankedPlugins) > limit {
		rankedPlugins = rankedPlugins[:limit]
	}
	pluginsOut := make([]models.AntigravityPlugin, len(rankedPlugins))
	for i, rp := range rankedPlugins {
		pluginsOut[i] = rp.plugin
	}

	return models.BootstrapContext{
		ProjectPath:       cleanProj,
		Task:              cleanTask,
		RoleSlug:          normRole,
		DetectedHarnesses: harnessesCopy,
		Memories:          memories,
		Relations:         relations,
		RecommendedRoles:  roles,
		ValidatedSkills:   skills,
		ValidatedMCPs:     mcps,
		ValidatedPlugins:  pluginsOut,
		GeneratedAt:       now,
	}, nil
}

func memoryEligibleForBootstrap(m models.Memory, projectPath, roleSlug string) bool {
	switch m.Scope {
	case models.MemoryScopeGlobal, "":
		return true
	case models.MemoryScopeProject, models.MemoryScopeSession:
		if projectPath == "" || m.ProjectPath == "" {
			return true
		}
		return pathsRelated(m.ProjectPath, projectPath)
	case models.MemoryScopeRole:
		if roleSlug == "" || m.RoleSlug == "" {
			return true
		}
		return m.RoleSlug == roleSlug
	default:
		return true
	}
}

func pathsRelated(a, b string) bool {
	ca := filepath.Clean(strings.TrimSpace(a))
	cb := filepath.Clean(strings.TrimSpace(b))
	if ca == cb {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(cb, ca+sep) || strings.HasPrefix(ca, cb+sep)
}

func sanitizeMCPForBootstrap(m models.MCPServer) models.MCPServer {
	if len(m.Env) > 0 {
		cleanEnv := make(map[string]string, len(m.Env))
		for k, v := range m.Env {
			if isSecretKeyName(k) && !isRedactedPlaceholder(v) {
				cleanEnv[k] = "${" + k + "}"
			} else {
				cleanEnv[k] = v
			}
		}
		m.Env = cleanEnv
	}
	if len(m.Headers) > 0 {
		cleanHeaders := make(map[string]string, len(m.Headers))
		for k, v := range m.Headers {
			if (isSecretKeyName(k) || strings.EqualFold(k, "authorization") || strings.EqualFold(k, "x-api-key")) && !isRedactedPlaceholder(v) {
				cleanHeaders[k] = "${" + strings.ToUpper(strings.ReplaceAll(k, "-", "_")) + "}"
			} else {
				cleanHeaders[k] = v
			}
		}
		m.Headers = cleanHeaders
	}
	return m
}

func isSecretKeyName(k string) bool {
	upper := strings.ToUpper(k)
	for _, marker := range []string{"KEY", "TOKEN", "SECRET", "PASS", "AUTH", "COOKIE", "CREDENTIAL", "PRIVATE"} {
		if strings.Contains(upper, marker) {
			return true
		}
	}
	return false
}

func isRedactedPlaceholder(v string) bool {
	trimmed := strings.TrimSpace(v)
	return strings.HasPrefix(trimmed, "${") && strings.HasSuffix(trimmed, "}")
}

func normalizeDiscoveryTypes(types []string) map[string]bool {
	if len(types) == 0 {
		return map[string]bool{
			"mcp":    true,
			"skill":  true,
			"plugin": true,
			"role":   true,
			"memory": true,
		}
	}
	set := make(map[string]bool, len(types))
	for _, raw := range types {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "mcp", "mcps", "mcp_server":
			set["mcp"] = true
		case "skill", "skills":
			set["skill"] = true
		case "plugin", "plugins", "antigravity_plugin":
			set["plugin"] = true
		case "role", "roles":
			set["role"] = true
		case "memory", "memories":
			set["memory"] = true
		}
	}
	return set
}

func cosineForItem(slug string, itemVec, queryVec []float32, surrealSims map[string]float64) float64 {
	if len(queryVec) == 0 || len(itemVec) == 0 {
		return 0
	}
	if surrealSims != nil && len(itemVec) == embeddings.DefaultDimensions {
		if sim, ok := surrealSims[slug]; ok && !math.IsNaN(sim) && !math.IsInf(sim, 0) {
			return clampSim(sim)
		}
	}
	return embeddings.CosineSimilarity(queryVec, itemVec)
}

func clampSim(v float64) float64 {
	if v > 1 {
		return 1
	}
	if v < -1 {
		return -1
	}
	return v
}

func clamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func combineSearchScore(cosSim, lexBoost float64, queryVec []float32, queryText string) (float64, bool) {
	hasVec := len(queryVec) > 0
	hasText := strings.TrimSpace(queryText) != ""

	var raw float64
	switch {
	case hasVec:
		cappedLex := lexBoost
		if cappedLex > 0.20 {
			cappedLex = 0.20
		}
		if cosSim <= 0 && cappedLex <= 0 {
			return 0, false
		}
		base := cosSim
		if base < 0 {
			base = 0
		}
		raw = base + cappedLex
	case hasText:
		if lexBoost <= 0 {
			return 0, false
		}
		raw = lexBoost
	default:
		raw = 1.0
	}

	if raw > 1.0 {
		raw = 1.0
	}
	return math.Round(raw*10000) / 10000, true
}

func computeLexicalBoost(queryText, slug, name, desc string, tags []string, extra string) float64 {
	q := strings.ToLower(strings.TrimSpace(queryText))
	if q == "" {
		return 0
	}

	slugLower := strings.ToLower(slug)
	nameLower := strings.ToLower(name)
	descLower := strings.ToLower(desc)
	extraLower := strings.ToLower(extra)

	var boost float64
	switch {
	case slugLower == q || nameLower == q:
		boost += 0.35
	case strings.Contains(slugLower, q) || strings.Contains(nameLower, q):
		boost += 0.20
	case strings.Contains(descLower, q):
		boost += 0.12
	}

	tokens := tokenizeSearch(q)
	if len(tokens) > 0 {
		var tagHits int
		for _, tok := range tokens {
			for _, t := range tags {
				tl := strings.ToLower(t)
				if tl == tok || strings.Contains(tl, tok) {
					tagHits++
					break
				}
			}
		}
		if tagHits > 0 {
			tb := 0.08 * float64(tagHits)
			if tb > 0.16 {
				tb = 0.16
			}
			boost += tb
		}

		corpus := slugLower + " " + nameLower + " " + descLower + " " + strings.ToLower(strings.Join(tags, " ")) + " " + extraLower
		var matched int
		for _, tok := range tokens {
			if strings.Contains(corpus, tok) {
				matched++
			}
		}
		if matched > 0 {
			boost += 0.15 * (float64(matched) / float64(len(tokens)))
		}
	}

	if boost > 1.0 {
		return 1.0
	}
	return boost
}

func tokenizeSearch(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) < 2 || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func sortAndLimitHits(hits []models.SemanticHit, limit int) []models.SemanticHit {
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Slug < hits[j].Slug
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

func truncateSnippet(s string, maxLen int) string {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) <= maxLen {
		return trimmed
	}
	return strings.TrimSpace(trimmed[:maxLen]) + "..."
}
