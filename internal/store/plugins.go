package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	surrealdb "github.com/surrealdb/surrealdb.c.go"
	"github.com/zer0touch/mcp-pita/internal/models"
)

// UpsertPlugin inserts a new AntigravityPlugin or updates an existing record matching its normalized slug.
// Existing ID and CreatedAt are preserved on update.
func (s *Store) UpsertPlugin(ctx context.Context, p *models.AntigravityPlugin) error {
	if p == nil {
		return errors.New("plugin cannot be nil")
	}

	slugSource := p.Slug
	if strings.TrimSpace(slugSource) == "" {
		slugSource = p.Name
	}
	slug := models.NormalizeSlug(slugSource)
	if slug == "" {
		return errors.New("plugin slug cannot be empty")
	}
	p.Slug = slug
	if strings.TrimSpace(p.Name) == "" {
		p.Name = slug
	}
	if p.ValidationStatus == "" {
		p.ValidationStatus = models.StatusPending
	}
	if p.ValidationStatus == models.StatusFail {
		p.Shareable = false
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	rid := surrealdb.NewRecordID(tablePlugin, slug)
	now := time.Now().UTC().Round(0)

	existing, err := queryTyped[existingMeta](ctx, s.handle.db, "SELECT uid, created_at FROM $rid", map[string]any{"rid": rid})
	if err != nil {
		return fmt.Errorf("lookup plugin %q: %w", p.Slug, err)
	}

	if len(existing) > 0 {
		p.ID = existing[0].UID
		p.CreatedAt = existing[0].CreatedAt.UTC().Round(0)
		p.UpdatedAt = now
	} else {
		if p.ID == "" {
			id, idErr := newUUID()
			if idErr != nil {
				return idErr
			}
			p.ID = id
		}
		if p.CreatedAt.IsZero() {
			p.CreatedAt = now
		} else {
			p.CreatedAt = p.CreatedAt.UTC().Round(0)
		}
		if p.UpdatedAt.IsZero() {
			p.UpdatedAt = p.CreatedAt
		} else {
			p.UpdatedAt = p.UpdatedAt.UTC().Round(0)
		}
	}

	rec, err := pluginToRecord(p)
	if err != nil {
		return err
	}

	if _, err := execStatements(ctx, s.handle.db, "UPSERT $rid CONTENT $data", map[string]any{
		"rid":  rid,
		"data": rec,
	}); err != nil {
		return fmt.Errorf("upsert plugin %q: %w", p.Slug, err)
	}
	return nil
}

// GetPluginBySlug retrieves an AntigravityPlugin by normalized slug, returning ErrNotFound if missing.
func (s *Store) GetPluginBySlug(ctx context.Context, slug string) (*models.AntigravityPlugin, error) {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return nil, ErrNotFound
	}

	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}

	rid := surrealdb.NewRecordID(tablePlugin, norm)
	rows, err := queryTyped[pluginRecord](ctx, s.handle.db, "SELECT * FROM $rid", map[string]any{"rid": rid})
	if err != nil {
		return nil, fmt.Errorf("get plugin %q: %w", norm, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	p, err := recordToPlugin(rows[0])
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ListPlugins returns all AntigravityPlugins matching f ordered by slug.
func (s *Store) ListPlugins(ctx context.Context, f models.PluginFilter) ([]models.AntigravityPlugin, error) {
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

	sql := "SELECT * FROM antigravity_plugin"
	if len(clauses) > 0 {
		sql += " WHERE " + strings.Join(clauses, " AND ")
	}
	sql += " ORDER BY slug ASC"

	rows, err := queryTyped[pluginRecord](ctx, s.handle.db, sql, vars)
	if err != nil {
		return nil, fmt.Errorf("list plugins: %w", err)
	}

	needle := strings.ToLower(strings.TrimSpace(f.Query))
	tagFilter := strings.TrimSpace(f.Tag)

	out := make([]models.AntigravityPlugin, 0, len(rows))
	for _, rec := range rows {
		p, convErr := recordToPlugin(rec)
		if convErr != nil {
			return nil, convErr
		}
		if needle != "" && !matchesQuery(needle, p.Slug, p.Name, p.DisplayName, p.Description) {
			continue
		}
		if tagFilter != "" && !hasTag(p.Tags, tagFilter) {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// DeletePlugin removes an AntigravityPlugin by normalized slug, returning ErrNotFound if missing.
func (s *Store) DeletePlugin(ctx context.Context, slug string) error {
	norm := models.NormalizeSlug(slug)
	if norm == "" {
		return ErrNotFound
	}

	s.handle.mu.Lock()
	defer s.handle.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return err
	}

	rid := surrealdb.NewRecordID(tablePlugin, norm)
	res, err := execStatements(ctx, s.handle.db, "DELETE $rid RETURN BEFORE", map[string]any{"rid": rid})
	if err != nil {
		return fmt.Errorf("delete plugin %q: %w", norm, err)
	}
	if deletedRowsCount(res) == 0 {
		return ErrNotFound
	}
	return nil
}

// SearchPluginsVector searches validated (pass/warn) AntigravityPlugins semantically via SurrealDB HNSW/cosine similarity.
func (s *Store) SearchPluginsVector(ctx context.Context, queryVec []float32, queryText string, limit int) ([]models.SemanticHit, error) {
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	s.handle.mu.RLock()
	defer s.handle.mu.RUnlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}
	return s.searchPluginHits(ctx, queryVec, queryText, limit)
}

func (s *Store) searchPluginHits(ctx context.Context, queryVec []float32, queryText string, limit int) ([]models.SemanticHit, error) {
	vars := map[string]any{
		"pass_status": string(models.StatusPass),
		"warn_status": string(models.StatusWarn),
	}
	rows, err := queryTyped[pluginRecord](ctx, s.handle.db, "SELECT * FROM antigravity_plugin WHERE validation_status IN [$pass_status, $warn_status] ORDER BY slug ASC", vars)
	if err != nil {
		return nil, fmt.Errorf("semantic search plugins: %w", err)
	}
	sims, err := s.queryVectorSims(ctx, tablePlugin, "validation_status IN [$pass_status, $warn_status]", vars, queryVec)
	if err != nil {
		return nil, fmt.Errorf("semantic vector plugins: %w", err)
	}

	hits := make([]models.SemanticHit, 0, len(rows))
	for _, rec := range rows {
		p, convErr := recordToPlugin(rec)
		if convErr != nil {
			return nil, convErr
		}
		if p.ValidationStatus != models.StatusPass && p.ValidationStatus != models.StatusWarn {
			continue
		}
		cosSim := cosineForItem(p.Slug, p.Embedding, queryVec, sims)
		extra := p.DisplayName + " " + p.Author + " " + strings.Join(p.SuggestedPrompts, " ")
		lex := computeLexicalBoost(queryText, p.Slug, p.Name, p.Description, p.Tags, extra)
		score, ok := combineSearchScore(cosSim, lex, queryVec, queryText)
		if !ok {
			continue
		}
		display := p.DisplayName
		if display == "" {
			display = p.Name
		}
		hits = append(hits, models.SemanticHit{
			ItemType:    "plugin",
			Slug:        p.Slug,
			Name:        display,
			Description: p.Description,
			Score:       score,
			Tags:        p.Tags,
			Metadata: map[string]any{
				"validation_status": string(p.ValidationStatus),
				"risk_score":        p.RiskScore,
				"version":           p.Version,
				"skills_count":      len(p.Skills),
				"mcps_count":        len(p.MCPServers),
				"shareable":         p.Shareable,
			},
		})
	}
	return sortAndLimitHits(hits, limit), nil
}
