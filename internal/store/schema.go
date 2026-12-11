package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	surrealdb "github.com/surrealdb/surrealdb.c.go"
	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/models"
)

const (
	surrealNamespace = "mcp_pita"
	surrealDatabase  = "catalogue"

	tableMCPServer    = "mcp_server"
	tableSkill        = "skill"
	tablePlugin       = "antigravity_plugin"
	tableRole         = "role"
	tableMemory       = "memory"
	tableRelatesTo    = "relates_to"
	tableInstallation = "installation"
	tablePeer         = "peer"
	tableAuditLog     = "audit_log"
	tableAuditMeta    = "audit_meta"
)

var schemaStatements = []string{
	`DEFINE TABLE IF NOT EXISTS mcp_server SCHEMALESS;`,
	`DEFINE FIELD IF NOT EXISTS uid ON mcp_server TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS slug ON mcp_server TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS embedding ON mcp_server TYPE option<array<float>>;`,
	`DEFINE INDEX IF NOT EXISTS idx_mcp_slug ON mcp_server FIELDS slug UNIQUE;`,
	`DEFINE INDEX IF NOT EXISTS idx_mcp_embedding ON mcp_server FIELDS embedding HNSW DIMENSION 384 DIST COSINE TYPE F32;`,

	`DEFINE TABLE IF NOT EXISTS skill SCHEMALESS;`,
	`DEFINE FIELD IF NOT EXISTS uid ON skill TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS slug ON skill TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS validation_status ON skill TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS embedding ON skill TYPE option<array<float>>;`,
	`DEFINE INDEX IF NOT EXISTS idx_skill_slug ON skill FIELDS slug UNIQUE;`,
	`DEFINE INDEX IF NOT EXISTS idx_skill_status ON skill FIELDS validation_status;`,
	`DEFINE INDEX IF NOT EXISTS idx_skill_embedding ON skill FIELDS embedding HNSW DIMENSION 384 DIST COSINE TYPE F32;`,

	`DEFINE TABLE IF NOT EXISTS antigravity_plugin SCHEMALESS;`,
	`DEFINE FIELD IF NOT EXISTS uid ON antigravity_plugin TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS slug ON antigravity_plugin TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS validation_status ON antigravity_plugin TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS embedding ON antigravity_plugin TYPE option<array<float>>;`,
	`DEFINE INDEX IF NOT EXISTS idx_plugin_slug ON antigravity_plugin FIELDS slug UNIQUE;`,
	`DEFINE INDEX IF NOT EXISTS idx_plugin_status ON antigravity_plugin FIELDS validation_status;`,
	`DEFINE INDEX IF NOT EXISTS idx_plugin_embedding ON antigravity_plugin FIELDS embedding HNSW DIMENSION 384 DIST COSINE TYPE F32;`,

	`DEFINE TABLE IF NOT EXISTS role SCHEMALESS;`,
	`DEFINE FIELD IF NOT EXISTS uid ON role TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS slug ON role TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS embedding ON role TYPE option<array<float>>;`,
	`DEFINE INDEX IF NOT EXISTS idx_role_slug ON role FIELDS slug UNIQUE;`,
	`DEFINE INDEX IF NOT EXISTS idx_role_embedding ON role FIELDS embedding HNSW DIMENSION 384 DIST COSINE TYPE F32;`,

	`DEFINE TABLE IF NOT EXISTS memory SCHEMALESS;`,
	`DEFINE FIELD IF NOT EXISTS uid ON memory TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS slug ON memory TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS kind ON memory TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS scope ON memory TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS project_path ON memory TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS role_slug ON memory TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS embedding ON memory TYPE option<array<float>>;`,
	`DEFINE INDEX IF NOT EXISTS idx_memory_slug ON memory FIELDS slug UNIQUE;`,
	`DEFINE INDEX IF NOT EXISTS idx_memory_scope_proj ON memory FIELDS scope, project_path;`,
	`DEFINE INDEX IF NOT EXISTS idx_memory_role ON memory FIELDS role_slug;`,
	`DEFINE INDEX IF NOT EXISTS idx_memory_embedding ON memory FIELDS embedding HNSW DIMENSION 384 DIST COSINE TYPE F32;`,

	`DEFINE TABLE IF NOT EXISTS relates_to TYPE RELATION;`,
	`DEFINE FIELD IF NOT EXISTS uid ON relates_to TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS from_type ON relates_to TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS from_slug ON relates_to TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS relation ON relates_to TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS to_type ON relates_to TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS to_slug ON relates_to TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS weight ON relates_to TYPE float;`,
	`DEFINE INDEX IF NOT EXISTS idx_relates_uid ON relates_to FIELDS uid UNIQUE;`,
	`DEFINE INDEX IF NOT EXISTS idx_relates_from ON relates_to FIELDS from_type, from_slug;`,
	`DEFINE INDEX IF NOT EXISTS idx_relates_to ON relates_to FIELDS to_type, to_slug;`,

	`DEFINE TABLE IF NOT EXISTS installation SCHEMALESS;`,
	`DEFINE FIELD IF NOT EXISTS uid ON installation TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS item_type ON installation TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS item_slug ON installation TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS harness_id ON installation TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS scope ON installation TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS project_path ON installation TYPE string;`,
	`DEFINE INDEX IF NOT EXISTS idx_install_uid ON installation FIELDS uid UNIQUE;`,
	`DEFINE INDEX IF NOT EXISTS idx_install_tuple ON installation FIELDS item_type, item_slug, harness_id, scope, project_path UNIQUE;`,
	`DEFINE INDEX IF NOT EXISTS idx_install_item ON installation FIELDS item_type, item_slug;`,

	`DEFINE TABLE IF NOT EXISTS peer SCHEMALESS;`,
	`DEFINE FIELD IF NOT EXISTS uid ON peer TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS name ON peer TYPE string;`,
	`DEFINE FIELD IF NOT EXISTS url ON peer TYPE string;`,
	`DEFINE INDEX IF NOT EXISTS idx_peer_uid ON peer FIELDS uid UNIQUE;`,
	`DEFINE INDEX IF NOT EXISTS idx_peer_name ON peer FIELDS name UNIQUE;`,
	`DEFINE INDEX IF NOT EXISTS idx_peer_url ON peer FIELDS url UNIQUE;`,

	`DEFINE TABLE IF NOT EXISTS audit_meta SCHEMALESS;`,
	`DEFINE TABLE IF NOT EXISTS audit_log SCHEMALESS;`,
	`DEFINE FIELD IF NOT EXISTS audit_seq ON audit_log TYPE int;`,
	`DEFINE INDEX IF NOT EXISTS idx_audit_seq ON audit_log FIELDS audit_seq UNIQUE;`,
	`DEFINE INDEX IF NOT EXISTS idx_audit_created_at ON audit_log FIELDS created_at;`,
}

func migrateDriver(ctx context.Context, db surrealdb.Driver) error {
	script := strings.Join(schemaStatements, "\n")
	results, err := db.Query(ctx, script, nil)
	if err != nil {
		return fmt.Errorf("run schema migration: %w", err)
	}
	for i, res := range results {
		if res.Err != nil {
			stmt := ""
			if i < len(schemaStatements) {
				stmt = schemaStatements[i]
			}
			return fmt.Errorf("run schema migration statement %d (%s): %w", i, stmt, res.Err)
		}
	}
	return nil
}

type mcpRecord struct {
	UID              string    `cbor:"uid"`
	Slug             string    `cbor:"slug"`
	Name             string    `cbor:"name"`
	Description      string    `cbor:"description"`
	Transport        string    `cbor:"transport"`
	Command          string    `cbor:"command"`
	ArgsJSON         string    `cbor:"args_json"`
	URL              string    `cbor:"url"`
	HeadersJSON      string    `cbor:"headers_json"`
	EnvJSON          string    `cbor:"env_json"`
	Cwd              string    `cbor:"cwd"`
	DependenciesJSON string    `cbor:"dependencies_json"`
	TagsJSON         string    `cbor:"tags_json"`
	Source           string    `cbor:"source"`
	Validated        bool      `cbor:"validated"`
	ValidationJSON   string    `cbor:"validation_json"`
	Shareable        bool      `cbor:"shareable"`
	Embedding        []float32 `cbor:"embedding,omitempty"`
	EmbeddingAlt     []float32 `cbor:"embedding_alt,omitempty"`
	EmbeddingModel   string    `cbor:"embedding_model"`
	CreatedAt        time.Time `cbor:"created_at"`
	UpdatedAt        time.Time `cbor:"updated_at"`
}

type skillRecord struct {
	UID              string    `cbor:"uid"`
	Slug             string    `cbor:"slug"`
	Name             string    `cbor:"name"`
	Description      string    `cbor:"description"`
	Version          string    `cbor:"version"`
	Author           string    `cbor:"author"`
	Content          string    `cbor:"content"`
	FilesJSON        string    `cbor:"files_json"`
	TagsJSON         string    `cbor:"tags_json"`
	Source           string    `cbor:"source"`
	SHA256           string    `cbor:"sha256"`
	ValidationStatus string    `cbor:"validation_status"`
	RiskScore        int       `cbor:"risk_score"`
	ValidationJSON   string    `cbor:"validation_json"`
	Shareable        bool      `cbor:"shareable"`
	Embedding        []float32 `cbor:"embedding,omitempty"`
	EmbeddingAlt     []float32 `cbor:"embedding_alt,omitempty"`
	EmbeddingModel   string    `cbor:"embedding_model"`
	CreatedAt        time.Time `cbor:"created_at"`
	UpdatedAt        time.Time `cbor:"updated_at"`
}

type roleRecord struct {
	UID                   string    `cbor:"uid"`
	Slug                  string    `cbor:"slug"`
	Name                  string    `cbor:"name"`
	Description           string    `cbor:"description"`
	SystemPrompt          string    `cbor:"system_prompt"`
	CapabilitiesJSON      string    `cbor:"capabilities_json"`
	RecommendedSkillsJSON string    `cbor:"recommended_skills_json"`
	RecommendedMCPsJSON   string    `cbor:"recommended_mcps_json"`
	DefaultHarness        string    `cbor:"default_harness"`
	TagsJSON              string    `cbor:"tags_json"`
	Source                string    `cbor:"source"`
	Shareable             bool      `cbor:"shareable"`
	Embedding             []float32 `cbor:"embedding,omitempty"`
	EmbeddingAlt          []float32 `cbor:"embedding_alt,omitempty"`
	EmbeddingModel        string    `cbor:"embedding_model"`
	CreatedAt             time.Time `cbor:"created_at"`
	UpdatedAt             time.Time `cbor:"updated_at"`
}

type memoryRecord struct {
	UID            string    `cbor:"uid"`
	Slug           string    `cbor:"slug"`
	Title          string    `cbor:"title"`
	Content        string    `cbor:"content"`
	Summary        string    `cbor:"summary"`
	Kind           string    `cbor:"kind"`
	Scope          string    `cbor:"scope"`
	ProjectPath    string    `cbor:"project_path"`
	RoleSlug       string    `cbor:"role_slug"`
	AgentID        string    `cbor:"agent_id"`
	TagsJSON       string    `cbor:"tags_json"`
	MetadataJSON   string    `cbor:"metadata_json"`
	Importance     float64   `cbor:"importance"`
	Confidence     float64   `cbor:"confidence"`
	Source         string    `cbor:"source"`
	Shareable      bool      `cbor:"shareable"`
	Embedding      []float32 `cbor:"embedding,omitempty"`
	EmbeddingAlt   []float32 `cbor:"embedding_alt,omitempty"`
	EmbeddingModel string    `cbor:"embedding_model"`
	AccessCount    int       `cbor:"access_count"`
	CreatedAt      time.Time `cbor:"created_at"`
	UpdatedAt      time.Time `cbor:"updated_at"`
	ExpiresAt      string    `cbor:"expires_at"`
}

type relationRecord struct {
	UID       string    `cbor:"uid"`
	FromType  string    `cbor:"from_type"`
	FromSlug  string    `cbor:"from_slug"`
	Relation  string    `cbor:"relation"`
	ToType    string    `cbor:"to_type"`
	ToSlug    string    `cbor:"to_slug"`
	Weight    float64   `cbor:"weight"`
	Note      string    `cbor:"note"`
	CreatedAt time.Time `cbor:"created_at"`
}

type installationRecord struct {
	UID           string    `cbor:"uid"`
	ItemType      string    `cbor:"item_type"`
	ItemSlug      string    `cbor:"item_slug"`
	HarnessID     string    `cbor:"harness_id"`
	Scope         string    `cbor:"scope"`
	ProjectPath   string    `cbor:"project_path"`
	TargetPath    string    `cbor:"target_path"`
	InstalledHash string    `cbor:"installed_hash"`
	InstalledAt   time.Time `cbor:"installed_at"`
	UpdatedAt     time.Time `cbor:"updated_at"`
}

type peerRecord struct {
	UID        string    `cbor:"uid"`
	Name       string    `cbor:"name"`
	URL        string    `cbor:"url"`
	APIToken   string    `cbor:"api_token"`
	AutoSync   bool      `cbor:"auto_sync"`
	LastSyncAt string    `cbor:"last_sync_at"`
	LastStatus string    `cbor:"last_status"`
	CreatedAt  time.Time `cbor:"created_at"`
}

type auditRecord struct {
	AuditSeq  int64     `cbor:"audit_seq"`
	Action    string    `cbor:"action"`
	Target    string    `cbor:"target"`
	Details   string    `cbor:"details"`
	CreatedAt time.Time `cbor:"created_at"`
}

type existingMeta struct {
	UID         string    `cbor:"uid"`
	CreatedAt   time.Time `cbor:"created_at"`
	InstalledAt time.Time `cbor:"installed_at"`
	AccessCount int       `cbor:"access_count"`
}

type countRow struct {
	Total int `cbor:"total"`
}

func packEmbedding(vec []float32) (primary, alt []float32) {
	if len(vec) == 0 {
		return nil, nil
	}
	cp := make([]float32, len(vec))
	copy(cp, vec)
	if len(cp) == embeddings.DefaultDimensions {
		return cp, nil
	}
	return nil, cp
}

func unpackEmbedding(primary, alt []float32) []float32 {
	if len(primary) > 0 {
		out := make([]float32, len(primary))
		copy(out, primary)
		return out
	}
	if len(alt) > 0 {
		out := make([]float32, len(alt))
		copy(out, alt)
		return out
	}
	return nil
}

func mcpToRecord(m *models.MCPServer) (mcpRecord, error) {
	argsJSON, err := marshalStringSlice(m.Args)
	if err != nil {
		return mcpRecord{}, fmt.Errorf("marshal mcp args: %w", err)
	}
	headersJSON, err := marshalStringMap(m.Headers)
	if err != nil {
		return mcpRecord{}, fmt.Errorf("marshal mcp headers: %w", err)
	}
	envJSON, err := marshalStringMap(m.Env)
	if err != nil {
		return mcpRecord{}, fmt.Errorf("marshal mcp env: %w", err)
	}
	tagsJSON, err := marshalStringSlice(m.Tags)
	if err != nil {
		return mcpRecord{}, fmt.Errorf("marshal mcp tags: %w", err)
	}
	depsJSON, err := marshalDependencies(m.Dependencies)
	if err != nil {
		return mcpRecord{}, fmt.Errorf("marshal mcp dependencies: %w", err)
	}
	validationJSON, err := marshalValidation(m.Validation)
	if err != nil {
		return mcpRecord{}, fmt.Errorf("marshal mcp validation: %w", err)
	}
	emb, embAlt := packEmbedding(m.Embedding)
	return mcpRecord{
		UID:              m.ID,
		Slug:             m.Slug,
		Name:             m.Name,
		Description:      m.Description,
		Transport:        string(m.Transport),
		Command:          m.Command,
		ArgsJSON:         argsJSON,
		URL:              m.URL,
		HeadersJSON:      headersJSON,
		EnvJSON:          envJSON,
		Cwd:              m.Cwd,
		DependenciesJSON: depsJSON,
		TagsJSON:         tagsJSON,
		Source:           m.Source,
		Validated:        m.Validated,
		ValidationJSON:   validationJSON,
		Shareable:        m.Shareable,
		Embedding:        emb,
		EmbeddingAlt:     embAlt,
		EmbeddingModel:   m.EmbeddingModel,
		CreatedAt:        m.CreatedAt.UTC().Round(0),
		UpdatedAt:        m.UpdatedAt.UTC().Round(0),
	}, nil
}

func recordToMCP(rec mcpRecord) (models.MCPServer, error) {
	args, err := unmarshalStringSlice(rec.ArgsJSON)
	if err != nil {
		return models.MCPServer{}, fmt.Errorf("unmarshal mcp args: %w", err)
	}
	headers, err := unmarshalStringMap(rec.HeadersJSON)
	if err != nil {
		return models.MCPServer{}, fmt.Errorf("unmarshal mcp headers: %w", err)
	}
	env, err := unmarshalStringMap(rec.EnvJSON)
	if err != nil {
		return models.MCPServer{}, fmt.Errorf("unmarshal mcp env: %w", err)
	}
	deps, err := unmarshalDependencies(rec.DependenciesJSON)
	if err != nil {
		return models.MCPServer{}, fmt.Errorf("unmarshal mcp dependencies: %w", err)
	}
	tags, err := unmarshalStringSlice(rec.TagsJSON)
	if err != nil {
		return models.MCPServer{}, fmt.Errorf("unmarshal mcp tags: %w", err)
	}
	validation, err := unmarshalValidation(rec.ValidationJSON)
	if err != nil {
		return models.MCPServer{}, fmt.Errorf("unmarshal mcp validation: %w", err)
	}
	return models.MCPServer{
		ID:             rec.UID,
		Slug:           rec.Slug,
		Name:           rec.Name,
		Description:    rec.Description,
		Transport:      models.TransportType(rec.Transport),
		Command:        rec.Command,
		Args:           args,
		URL:            rec.URL,
		Headers:        headers,
		Env:            env,
		Cwd:            rec.Cwd,
		Dependencies:   deps,
		Tags:           tags,
		Source:         rec.Source,
		Validated:      rec.Validated,
		Validation:     validation,
		Shareable:      rec.Shareable,
		Embedding:      unpackEmbedding(rec.Embedding, rec.EmbeddingAlt),
		EmbeddingModel: rec.EmbeddingModel,
		CreatedAt:      rec.CreatedAt.UTC().Round(0),
		UpdatedAt:      rec.UpdatedAt.UTC().Round(0),
	}, nil
}

func skillToRecord(sk *models.Skill) (skillRecord, error) {
	filesJSON, err := marshalStringMap(sk.Files)
	if err != nil {
		return skillRecord{}, fmt.Errorf("marshal skill files: %w", err)
	}
	tagsJSON, err := marshalStringSlice(sk.Tags)
	if err != nil {
		return skillRecord{}, fmt.Errorf("marshal skill tags: %w", err)
	}
	validationJSON, err := marshalValidation(sk.Validation)
	if err != nil {
		return skillRecord{}, fmt.Errorf("marshal skill validation: %w", err)
	}
	emb, embAlt := packEmbedding(sk.Embedding)
	return skillRecord{
		UID:              sk.ID,
		Slug:             sk.Slug,
		Name:             sk.Name,
		Description:      sk.Description,
		Version:          sk.Version,
		Author:           sk.Author,
		Content:          sk.Content,
		FilesJSON:        filesJSON,
		TagsJSON:         tagsJSON,
		Source:           sk.Source,
		SHA256:           sk.SHA256,
		ValidationStatus: string(sk.ValidationStatus),
		RiskScore:        sk.RiskScore,
		ValidationJSON:   validationJSON,
		Shareable:        sk.Shareable,
		Embedding:        emb,
		EmbeddingAlt:     embAlt,
		EmbeddingModel:   sk.EmbeddingModel,
		CreatedAt:        sk.CreatedAt.UTC().Round(0),
		UpdatedAt:        sk.UpdatedAt.UTC().Round(0),
	}, nil
}

func recordToSkill(rec skillRecord) (models.Skill, error) {
	files, err := unmarshalStringMap(rec.FilesJSON)
	if err != nil {
		return models.Skill{}, fmt.Errorf("unmarshal skill files: %w", err)
	}
	tags, err := unmarshalStringSlice(rec.TagsJSON)
	if err != nil {
		return models.Skill{}, fmt.Errorf("unmarshal skill tags: %w", err)
	}
	validation, err := unmarshalValidation(rec.ValidationJSON)
	if err != nil {
		return models.Skill{}, fmt.Errorf("unmarshal skill validation: %w", err)
	}
	return models.Skill{
		ID:               rec.UID,
		Slug:             rec.Slug,
		Name:             rec.Name,
		Description:      rec.Description,
		Version:          rec.Version,
		Author:           rec.Author,
		Content:          rec.Content,
		Files:            files,
		Tags:             tags,
		Source:           rec.Source,
		SHA256:           rec.SHA256,
		ValidationStatus: models.ValidationStatus(rec.ValidationStatus),
		RiskScore:        rec.RiskScore,
		Validation:       validation,
		Shareable:        rec.Shareable,
		Embedding:        unpackEmbedding(rec.Embedding, rec.EmbeddingAlt),
		EmbeddingModel:   rec.EmbeddingModel,
		CreatedAt:        rec.CreatedAt.UTC().Round(0),
		UpdatedAt:        rec.UpdatedAt.UTC().Round(0),
	}, nil
}

func roleToRecord(r *models.Role) (roleRecord, error) {
	capsJSON, err := marshalStringSlice(r.Capabilities)
	if err != nil {
		return roleRecord{}, fmt.Errorf("marshal role capabilities: %w", err)
	}
	skillsJSON, err := marshalStringSlice(r.RecommendedSkills)
	if err != nil {
		return roleRecord{}, fmt.Errorf("marshal role recommended_skills: %w", err)
	}
	mcpsJSON, err := marshalStringSlice(r.RecommendedMCPs)
	if err != nil {
		return roleRecord{}, fmt.Errorf("marshal role recommended_mcps: %w", err)
	}
	tagsJSON, err := marshalStringSlice(r.Tags)
	if err != nil {
		return roleRecord{}, fmt.Errorf("marshal role tags: %w", err)
	}
	emb, embAlt := packEmbedding(r.Embedding)
	return roleRecord{
		UID:                   r.ID,
		Slug:                  r.Slug,
		Name:                  r.Name,
		Description:           r.Description,
		SystemPrompt:          r.SystemPrompt,
		CapabilitiesJSON:      capsJSON,
		RecommendedSkillsJSON: skillsJSON,
		RecommendedMCPsJSON:   mcpsJSON,
		DefaultHarness:        r.DefaultHarness,
		TagsJSON:              tagsJSON,
		Source:                r.Source,
		Shareable:             r.Shareable,
		Embedding:             emb,
		EmbeddingAlt:          embAlt,
		EmbeddingModel:        r.EmbeddingModel,
		CreatedAt:             r.CreatedAt.UTC().Round(0),
		UpdatedAt:             r.UpdatedAt.UTC().Round(0),
	}, nil
}

func recordToRole(rec roleRecord) (models.Role, error) {
	caps, err := unmarshalStringSlice(rec.CapabilitiesJSON)
	if err != nil {
		return models.Role{}, fmt.Errorf("unmarshal role capabilities: %w", err)
	}
	skills, err := unmarshalStringSlice(rec.RecommendedSkillsJSON)
	if err != nil {
		return models.Role{}, fmt.Errorf("unmarshal role recommended_skills: %w", err)
	}
	mcps, err := unmarshalStringSlice(rec.RecommendedMCPsJSON)
	if err != nil {
		return models.Role{}, fmt.Errorf("unmarshal role recommended_mcps: %w", err)
	}
	tags, err := unmarshalStringSlice(rec.TagsJSON)
	if err != nil {
		return models.Role{}, fmt.Errorf("unmarshal role tags: %w", err)
	}
	return models.Role{
		ID:                rec.UID,
		Slug:              rec.Slug,
		Name:              rec.Name,
		Description:       rec.Description,
		SystemPrompt:      rec.SystemPrompt,
		Capabilities:      caps,
		RecommendedSkills: skills,
		RecommendedMCPs:   mcps,
		DefaultHarness:    rec.DefaultHarness,
		Tags:              tags,
		Source:            rec.Source,
		Shareable:         rec.Shareable,
		Embedding:         unpackEmbedding(rec.Embedding, rec.EmbeddingAlt),
		EmbeddingModel:    rec.EmbeddingModel,
		CreatedAt:         rec.CreatedAt.UTC().Round(0),
		UpdatedAt:         rec.UpdatedAt.UTC().Round(0),
	}, nil
}

func memoryToRecord(m *models.Memory) (memoryRecord, error) {
	tagsJSON, err := marshalStringSlice(m.Tags)
	if err != nil {
		return memoryRecord{}, fmt.Errorf("marshal memory tags: %w", err)
	}
	metaJSON, err := marshalStringMap(m.Metadata)
	if err != nil {
		return memoryRecord{}, fmt.Errorf("marshal memory metadata: %w", err)
	}
	expiresRaw := ""
	if m.ExpiresAt != nil && !m.ExpiresAt.IsZero() {
		expiresRaw = formatTime(m.ExpiresAt.UTC().Round(0))
	}
	emb, embAlt := packEmbedding(m.Embedding)
	return memoryRecord{
		UID:            m.ID,
		Slug:           m.Slug,
		Title:          m.Title,
		Content:        m.Content,
		Summary:        m.Summary,
		Kind:           string(m.Kind),
		Scope:          string(m.Scope),
		ProjectPath:    m.ProjectPath,
		RoleSlug:       m.RoleSlug,
		AgentID:        m.AgentID,
		TagsJSON:       tagsJSON,
		MetadataJSON:   metaJSON,
		Importance:     m.Importance,
		Confidence:     m.Confidence,
		Source:         m.Source,
		Shareable:      m.Shareable,
		Embedding:      emb,
		EmbeddingAlt:   embAlt,
		EmbeddingModel: m.EmbeddingModel,
		AccessCount:    m.AccessCount,
		CreatedAt:      m.CreatedAt.UTC().Round(0),
		UpdatedAt:      m.UpdatedAt.UTC().Round(0),
		ExpiresAt:      expiresRaw,
	}, nil
}

func recordToMemory(rec memoryRecord) (models.Memory, error) {
	tags, err := unmarshalStringSlice(rec.TagsJSON)
	if err != nil {
		return models.Memory{}, fmt.Errorf("unmarshal memory tags: %w", err)
	}
	meta, err := unmarshalStringMap(rec.MetadataJSON)
	if err != nil {
		return models.Memory{}, fmt.Errorf("unmarshal memory metadata: %w", err)
	}
	expiresAt, err := parseOptionalTime(rec.ExpiresAt)
	if err != nil {
		return models.Memory{}, fmt.Errorf("parse memory expires_at: %w", err)
	}
	return models.Memory{
		ID:             rec.UID,
		Slug:           rec.Slug,
		Title:          rec.Title,
		Content:        rec.Content,
		Summary:        rec.Summary,
		Kind:           models.MemoryKind(rec.Kind),
		Scope:          models.MemoryScope(rec.Scope),
		ProjectPath:    rec.ProjectPath,
		RoleSlug:       rec.RoleSlug,
		AgentID:        rec.AgentID,
		Tags:           tags,
		Metadata:       meta,
		Importance:     rec.Importance,
		Confidence:     rec.Confidence,
		Source:         rec.Source,
		Shareable:      rec.Shareable,
		Embedding:      unpackEmbedding(rec.Embedding, rec.EmbeddingAlt),
		EmbeddingModel: rec.EmbeddingModel,
		AccessCount:    rec.AccessCount,
		CreatedAt:      rec.CreatedAt.UTC().Round(0),
		UpdatedAt:      rec.UpdatedAt.UTC().Round(0),
		ExpiresAt:      expiresAt,
	}, nil
}

func recordToRelation(rec relationRecord) models.MemoryRelation {
	return models.MemoryRelation{
		ID:        rec.UID,
		FromType:  rec.FromType,
		FromSlug:  rec.FromSlug,
		Relation:  rec.Relation,
		ToType:    rec.ToType,
		ToSlug:    rec.ToSlug,
		Weight:    rec.Weight,
		Note:      rec.Note,
		CreatedAt: rec.CreatedAt.UTC().Round(0),
	}
}

func recordToInstallation(rec installationRecord) models.Installation {
	return models.Installation{
		ID:            rec.UID,
		ItemType:      rec.ItemType,
		ItemSlug:      rec.ItemSlug,
		HarnessID:     rec.HarnessID,
		Scope:         models.Scope(rec.Scope),
		ProjectPath:   rec.ProjectPath,
		TargetPath:    rec.TargetPath,
		InstalledHash: rec.InstalledHash,
		InstalledAt:   rec.InstalledAt.UTC().Round(0),
		UpdatedAt:     rec.UpdatedAt.UTC().Round(0),
	}
}

func recordToPeer(rec peerRecord) (models.SyncPeer, error) {
	lastSync, err := parseOptionalTime(rec.LastSyncAt)
	if err != nil {
		return models.SyncPeer{}, fmt.Errorf("parse peer last_sync_at: %w", err)
	}
	return models.SyncPeer{
		ID:         rec.UID,
		Name:       rec.Name,
		URL:        rec.URL,
		APIToken:   rec.APIToken,
		HasToken:   rec.APIToken != "",
		AutoSync:   rec.AutoSync,
		LastSyncAt: lastSync,
		LastStatus: rec.LastStatus,
		CreatedAt:  rec.CreatedAt.UTC().Round(0),
	}, nil
}

func recordToAudit(rec auditRecord) models.AuditEntry {
	return models.AuditEntry{
		ID:        rec.AuditSeq,
		Action:    rec.Action,
		Target:    rec.Target,
		Details:   rec.Details,
		CreatedAt: rec.CreatedAt.UTC().Round(0),
	}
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
	return t.UTC().Round(0), nil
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

func marshalDependencies(deps []models.MCPDependency) (string, error) {
	if len(deps) == 0 {
		return "[]", nil
	}
	data, err := json.Marshal(deps)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func unmarshalDependencies(raw string) ([]models.MCPDependency, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" || trimmed == "null" {
		return nil, nil
	}
	var out []models.MCPDependency
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, err
	}
	return out, nil
}

type pluginRecord struct {
	UID                  string    `cbor:"uid"`
	Slug                 string    `cbor:"slug"`
	Name                 string    `cbor:"name"`
	DisplayName          string    `cbor:"display_name"`
	Version              string    `cbor:"version"`
	Description          string    `cbor:"description"`
	Author               string    `cbor:"author"`
	AuthorURL            string    `cbor:"author_url"`
	Homepage             string    `cbor:"homepage"`
	Repository           string    `cbor:"repository"`
	Logo                 string    `cbor:"logo"`
	SuggestedPromptsJSON string    `cbor:"suggested_prompts_json"`
	DisabledByDefault    bool      `cbor:"disabled_by_default"`
	ManifestJSON         string    `cbor:"manifest_json"`
	Readme               string    `cbor:"readme"`
	MCPConfig            string    `cbor:"mcp_config"`
	HooksJSON            string    `cbor:"hooks_json"`
	RulesJSON            string    `cbor:"rules_json"`
	AgentsJSON           string    `cbor:"agents_json"`
	SkillsJSON           string    `cbor:"skills_json"`
	MCPServersJSON       string    `cbor:"mcp_servers_json"`
	ExtraFilesJSON       string    `cbor:"extra_files_json"`
	TagsJSON             string    `cbor:"tags_json"`
	Source               string    `cbor:"source"`
	SHA256               string    `cbor:"sha256"`
	ValidationStatus     string    `cbor:"validation_status"`
	RiskScore            int       `cbor:"risk_score"`
	ValidationJSON       string    `cbor:"validation_json"`
	Shareable            bool      `cbor:"shareable"`
	Embedding            []float32 `cbor:"embedding,omitempty"`
	EmbeddingAlt         []float32 `cbor:"embedding_alt,omitempty"`
	EmbeddingModel       string    `cbor:"embedding_model"`
	CreatedAt            time.Time `cbor:"created_at"`
	UpdatedAt            time.Time `cbor:"updated_at"`
}

func pluginToRecord(p *models.AntigravityPlugin) (pluginRecord, error) {
	promptsJSON, err := marshalStringSlice(p.SuggestedPrompts)
	if err != nil {
		return pluginRecord{}, fmt.Errorf("marshal plugin suggested prompts: %w", err)
	}
	rulesJSON, err := marshalStringMap(p.Rules)
	if err != nil {
		return pluginRecord{}, fmt.Errorf("marshal plugin rules: %w", err)
	}
	agentsJSON, err := marshalStringMap(p.Agents)
	if err != nil {
		return pluginRecord{}, fmt.Errorf("marshal plugin agents: %w", err)
	}
	extraJSON, err := marshalStringMap(p.ExtraFiles)
	if err != nil {
		return pluginRecord{}, fmt.Errorf("marshal plugin extra files: %w", err)
	}
	tagsJSON, err := marshalStringSlice(p.Tags)
	if err != nil {
		return pluginRecord{}, fmt.Errorf("marshal plugin tags: %w", err)
	}
	skillsBytes, err := json.Marshal(p.Skills)
	if err != nil {
		return pluginRecord{}, fmt.Errorf("marshal plugin skills: %w", err)
	}
	mcpBytes, err := json.Marshal(p.MCPServers)
	if err != nil {
		return pluginRecord{}, fmt.Errorf("marshal plugin mcp servers: %w", err)
	}
	validationJSON, err := marshalValidation(p.Validation)
	if err != nil {
		return pluginRecord{}, fmt.Errorf("marshal plugin validation: %w", err)
	}
	emb, embAlt := packEmbedding(p.Embedding)
	return pluginRecord{
		UID:                  p.ID,
		Slug:                 p.Slug,
		Name:                 p.Name,
		DisplayName:          p.DisplayName,
		Version:              p.Version,
		Description:          p.Description,
		Author:               p.Author,
		AuthorURL:            p.AuthorURL,
		Homepage:             p.Homepage,
		Repository:           p.Repository,
		Logo:                 p.Logo,
		SuggestedPromptsJSON: promptsJSON,
		DisabledByDefault:    p.DisabledByDefault,
		ManifestJSON:         p.ManifestJSON,
		Readme:               p.Readme,
		MCPConfig:            p.MCPConfig,
		HooksJSON:            p.HooksJSON,
		RulesJSON:            rulesJSON,
		AgentsJSON:           agentsJSON,
		SkillsJSON:           string(skillsBytes),
		MCPServersJSON:       string(mcpBytes),
		ExtraFilesJSON:       extraJSON,
		TagsJSON:             tagsJSON,
		Source:               p.Source,
		SHA256:               p.SHA256,
		ValidationStatus:     string(p.ValidationStatus),
		RiskScore:            p.RiskScore,
		ValidationJSON:       validationJSON,
		Shareable:            p.Shareable,
		Embedding:            emb,
		EmbeddingAlt:         embAlt,
		EmbeddingModel:       p.EmbeddingModel,
		CreatedAt:            p.CreatedAt.UTC().Round(0),
		UpdatedAt:            p.UpdatedAt.UTC().Round(0),
	}, nil
}

func recordToPlugin(rec pluginRecord) (models.AntigravityPlugin, error) {
	prompts, err := unmarshalStringSlice(rec.SuggestedPromptsJSON)
	if err != nil {
		return models.AntigravityPlugin{}, fmt.Errorf("unmarshal plugin suggested prompts: %w", err)
	}
	rules, err := unmarshalStringMap(rec.RulesJSON)
	if err != nil {
		return models.AntigravityPlugin{}, fmt.Errorf("unmarshal plugin rules: %w", err)
	}
	agents, err := unmarshalStringMap(rec.AgentsJSON)
	if err != nil {
		return models.AntigravityPlugin{}, fmt.Errorf("unmarshal plugin agents: %w", err)
	}
	extra, err := unmarshalStringMap(rec.ExtraFilesJSON)
	if err != nil {
		return models.AntigravityPlugin{}, fmt.Errorf("unmarshal plugin extra files: %w", err)
	}
	tags, err := unmarshalStringSlice(rec.TagsJSON)
	if err != nil {
		return models.AntigravityPlugin{}, fmt.Errorf("unmarshal plugin tags: %w", err)
	}
	var skills []models.Skill
	if trimmed := strings.TrimSpace(rec.SkillsJSON); trimmed != "" && trimmed != "null" && trimmed != "[]" {
		if err := json.Unmarshal([]byte(trimmed), &skills); err != nil {
			return models.AntigravityPlugin{}, fmt.Errorf("unmarshal plugin skills: %w", err)
		}
	}
	var mcpServers []models.MCPServer
	if trimmed := strings.TrimSpace(rec.MCPServersJSON); trimmed != "" && trimmed != "null" && trimmed != "[]" {
		if err := json.Unmarshal([]byte(trimmed), &mcpServers); err != nil {
			return models.AntigravityPlugin{}, fmt.Errorf("unmarshal plugin mcp servers: %w", err)
		}
	}
	validation, err := unmarshalValidation(rec.ValidationJSON)
	if err != nil {
		return models.AntigravityPlugin{}, fmt.Errorf("unmarshal plugin validation: %w", err)
	}
	return models.AntigravityPlugin{
		ID:                rec.UID,
		Slug:              rec.Slug,
		Name:              rec.Name,
		DisplayName:       rec.DisplayName,
		Version:           rec.Version,
		Description:       rec.Description,
		Author:            rec.Author,
		AuthorURL:         rec.AuthorURL,
		Homepage:          rec.Homepage,
		Repository:        rec.Repository,
		Logo:              rec.Logo,
		SuggestedPrompts:  prompts,
		DisabledByDefault: rec.DisabledByDefault,
		ManifestJSON:      rec.ManifestJSON,
		Readme:            rec.Readme,
		MCPConfig:         rec.MCPConfig,
		HooksJSON:         rec.HooksJSON,
		Rules:             rules,
		Agents:            agents,
		Skills:            skills,
		MCPServers:        mcpServers,
		ExtraFiles:        extra,
		Tags:              tags,
		Source:            rec.Source,
		SHA256:            rec.SHA256,
		ValidationStatus:  models.ValidationStatus(rec.ValidationStatus),
		RiskScore:         rec.RiskScore,
		Validation:        validation,
		Shareable:         rec.Shareable,
		Embedding:         unpackEmbedding(rec.Embedding, rec.EmbeddingAlt),
		EmbeddingModel:    rec.EmbeddingModel,
		CreatedAt:         rec.CreatedAt.UTC().Round(0),
		UpdatedAt:         rec.UpdatedAt.UTC().Round(0),
	}, nil
}
