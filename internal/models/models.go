// Package models defines the core domain types, filters, and helpers for mcp-pita.
package models

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"sort"
	"strings"
	"time"
)

// TransportType identifies how an MCP server communicates with a client harness.
type TransportType string

const (
	TransportStdio TransportType = "stdio"
	TransportHTTP  TransportType = "http"
	TransportSSE   TransportType = "sse"
)

// Scope identifies whether an installation targets a user-global or project-local config.
type Scope string

const (
	ScopeGlobal  Scope = "global"
	ScopeProject Scope = "project"
)

// ValidationStatus represents the security validation verdict for a skill or item.
type ValidationStatus string

const (
	StatusPass    ValidationStatus = "pass"
	StatusWarn    ValidationStatus = "warn"
	StatusFail    ValidationStatus = "fail"
	StatusPending ValidationStatus = "pending"
)

// Severity indicates the impact level of a validation finding.
type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityHigh     Severity = "high"
	SeverityMedium   Severity = "medium"
	SeverityLow      Severity = "low"
)

// MemoryKind classifies the nature of a stored agent memory entry.
type MemoryKind string

const (
	MemoryFact         MemoryKind = "fact"
	MemoryDecision     MemoryKind = "decision"
	MemoryPreference   MemoryKind = "preference"
	MemoryArchitecture MemoryKind = "architecture"
	MemoryConvention   MemoryKind = "convention"
	MemoryGotcha       MemoryKind = "gotcha"
	MemoryContext      MemoryKind = "context"
	MemorySession      MemoryKind = "session"
)

// MemoryScope identifies the visibility boundary of a stored memory entry.
type MemoryScope string

const (
	MemoryScopeGlobal  MemoryScope = "global"
	MemoryScopeProject MemoryScope = "project"
	MemoryScopeRole    MemoryScope = "role"
	MemoryScopeSession MemoryScope = "session"
)

// MCPDependency describes a runtime, CLI tool, or package prerequisite required by an MCP server.
type MCPDependency struct {
	Name        string            `json:"name"`
	Kind        string            `json:"kind,omitempty"`        // "runtime"|"binary"|"npm"|"uv"|"pip"|"go"|"cargo"|"system"
	CheckCmd    string            `json:"check_cmd,omitempty"`   // executable name to probe on PATH (defaults to Name)
	VersionArg  string            `json:"version_arg,omitempty"` // optional flag e.g. "--version"
	MinVersion  string            `json:"min_version,omitempty"` // optional minimum version hint
	Package     string            `json:"package,omitempty"`     // default package identifier
	Optional    bool              `json:"optional,omitempty"`
	Packages    map[string]string `json:"packages,omitempty"`     // manager/os override e.g. brew, apt, dnf, pacman, apk, winget, scoop, choco, npm, uv, pip, go, cargo
	InstallHint string            `json:"install_hint,omitempty"` // manual fallback guidance
}

// PackageManagerInfo describes a detected package manager or runtime installer on the host OS.
type PackageManagerInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"` // "system"|"ecosystem"
	Command   string `json:"command"`
	Path      string `json:"path,omitempty"`
	Available bool   `json:"available"`
	Primary   bool   `json:"primary,omitempty"`
}

// HostEnvironmentInfo summarizes detected host OS, architecture, shell, privileges, and package managers.
type HostEnvironmentInfo struct {
	OS                string               `json:"os"`
	Arch              string               `json:"arch"`
	Shell             string               `json:"shell,omitempty"`
	Elevated          bool                 `json:"elevated"`
	SystemManagers    []PackageManagerInfo `json:"system_managers,omitempty"`
	EcosystemManagers []PackageManagerInfo `json:"ecosystem_managers,omitempty"`
	PrimaryManager    string               `json:"primary_manager,omitempty"`
}

// DependencyInstallStep describes the resolved native command required to install one dependency.
type DependencyInstallStep struct {
	Manager    string   `json:"manager"`
	Package    string   `json:"package"`
	Command    string   `json:"command"`
	Args       []string `json:"args,omitempty"`
	DisplayCmd string   `json:"display_cmd"`
	NeedsSudo  bool     `json:"needs_sudo,omitempty"`
}

// DependencyCheckItem reports verification status and dynamic install plan for a single MCP dependency.
type DependencyCheckItem struct {
	Dependency  MCPDependency          `json:"dependency"`
	Inferred    bool                   `json:"inferred,omitempty"`
	Satisfied   bool                   `json:"satisfied"`
	FoundPath   string                 `json:"found_path,omitempty"`
	Version     string                 `json:"version,omitempty"`
	InstallPlan *DependencyInstallStep `json:"install_plan,omitempty"`
	Error       string                 `json:"error,omitempty"`
}

// DependencyCheckReport summarizes dependency readiness across an MCP server on the current host.
type DependencyCheckReport struct {
	MCPSlug      string                `json:"mcp_slug"`
	MCPName      string                `json:"mcp_name"`
	Environment  HostEnvironmentInfo   `json:"environment"`
	Dependencies []DependencyCheckItem `json:"dependencies"`
	AllSatisfied bool                  `json:"all_satisfied"`
	MissingCount int                   `json:"missing_count"`
	CheckedAt    time.Time             `json:"checked_at"`
}

// DependencyInstallItemResult captures the dry-run or execution result of installing one dependency.
type DependencyInstallItemResult struct {
	Name       string                 `json:"name"`
	Status     string                 `json:"status"` // "already_installed"|"planned"|"installed"|"failed"|"skipped"
	Plan       *DependencyInstallStep `json:"plan,omitempty"`
	Output     string                 `json:"output,omitempty"`
	Error      string                 `json:"error,omitempty"`
	DurationMs int64                  `json:"duration_ms,omitempty"`
}

// DependencyInstallReport summarizes a dynamic dependency installation run for an MCP server.
type DependencyInstallReport struct {
	MCPSlug      string                        `json:"mcp_slug"`
	DryRun       bool                          `json:"dry_run"`
	Environment  HostEnvironmentInfo           `json:"environment"`
	Results      []DependencyInstallItemResult `json:"results"`
	PostCheck    DependencyCheckReport         `json:"post_check"`
	AllSatisfied bool                          `json:"all_satisfied"`
	Errors       []string                      `json:"errors,omitempty"`
	ExecutedAt   time.Time                     `json:"executed_at"`
}

// MCPServer represents a managed Model Context Protocol server definition.
type MCPServer struct {
	ID             string            `json:"id"`
	Slug           string            `json:"slug"`
	Name           string            `json:"name"`
	Description    string            `json:"description,omitempty"`
	Transport      TransportType     `json:"transport"`
	Command        string            `json:"command,omitempty"`
	Args           []string          `json:"args,omitempty"`
	URL            string            `json:"url,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
	Cwd            string            `json:"cwd,omitempty"`
	Dependencies   []MCPDependency   `json:"dependencies,omitempty"`
	Tags           []string          `json:"tags,omitempty"`
	Source         string            `json:"source,omitempty"`
	Validated      bool              `json:"validated"`
	Validation     *ValidationReport `json:"validation,omitempty"`
	Shareable      bool              `json:"shareable"`
	Embedding      []float32         `json:"-"`
	EmbeddingModel string            `json:"embedding_model,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// AntigravityPlugin represents a Google Antigravity plugin bundle containing plugin.json metadata,
// skills, MCP servers, rules, custom agents, hooks, and auxiliary files.
type AntigravityPlugin struct {
	ID                string            `json:"id"`
	Slug              string            `json:"slug"`
	Name              string            `json:"name"`
	DisplayName       string            `json:"display_name,omitempty"`
	Version           string            `json:"version,omitempty"`
	Description       string            `json:"description,omitempty"`
	Author            string            `json:"author,omitempty"`
	AuthorURL         string            `json:"author_url,omitempty"`
	Homepage          string            `json:"homepage,omitempty"`
	Repository        string            `json:"repository,omitempty"`
	Logo              string            `json:"logo,omitempty"`
	SuggestedPrompts  []string          `json:"suggested_prompts,omitempty"`
	DisabledByDefault bool              `json:"disabled_by_default,omitempty"`
	ManifestJSON      string            `json:"manifest_json"`
	Readme            string            `json:"readme,omitempty"`
	MCPConfig         string            `json:"mcp_config,omitempty"`
	HooksJSON         string            `json:"hooks_json,omitempty"`
	Rules             map[string]string `json:"rules,omitempty"`
	Agents            map[string]string `json:"agents,omitempty"`
	Skills            []Skill           `json:"skills,omitempty"`
	MCPServers        []MCPServer       `json:"mcp_servers,omitempty"`
	ExtraFiles        map[string]string `json:"extra_files,omitempty"`
	Tags              []string          `json:"tags,omitempty"`
	Source            string            `json:"source,omitempty"`
	SHA256            string            `json:"sha256"`
	ValidationStatus  ValidationStatus  `json:"validation_status"`
	RiskScore         int               `json:"risk_score"`
	Validation        *ValidationReport `json:"validation,omitempty"`
	Shareable         bool              `json:"shareable"`
	Embedding         []float32         `json:"-"`
	EmbeddingModel    string            `json:"embedding_model,omitempty"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

// InstalledAntigravityPlugin describes an Antigravity plugin discovered on disk.
type InstalledAntigravityPlugin struct {
	DirName     string   `json:"dir_name"`
	Name        string   `json:"name"`
	DisplayName string   `json:"display_name,omitempty"`
	Version     string   `json:"version,omitempty"`
	Description string   `json:"description,omitempty"`
	Scope       string   `json:"scope"` // "global"|"project"|"builtin"
	Path        string   `json:"path"`
	Enabled     bool     `json:"enabled"`
	ReadOnly    bool     `json:"read_only,omitempty"`
	Skills      []string `json:"skills,omitempty"`
	MCPServers  []string `json:"mcp_servers,omitempty"`
	Agents      []string `json:"agents,omitempty"`
	Rules       []string `json:"rules,omitempty"`
	HasHooks    bool     `json:"has_hooks"`
	CatalogSlug string   `json:"catalog_slug,omitempty"`
}

// PluginFilter filters AntigravityPlugin queries in the store.
type PluginFilter struct {
	Query         string           `json:"query,omitempty"`
	Tag           string           `json:"tag,omitempty"`
	Status        ValidationStatus `json:"status,omitempty"`
	ShareableOnly bool             `json:"shareable_only,omitempty"`
	ValidatedOnly bool             `json:"validated_only,omitempty"`
}

// PluginBuildRequest specifies how to assemble an Antigravity plugin from existing catalogue items.
type PluginBuildRequest struct {
	Slug             string   `json:"slug"`
	Name             string   `json:"name"`
	DisplayName      string   `json:"display_name,omitempty"`
	Version          string   `json:"version,omitempty"`
	Description      string   `json:"description,omitempty"`
	Author           string   `json:"author,omitempty"`
	Homepage         string   `json:"homepage,omitempty"`
	Repository       string   `json:"repository,omitempty"`
	SuggestedPrompts []string `json:"suggested_prompts,omitempty"`
	SkillSlugs       []string `json:"skill_slugs,omitempty"`
	MCPSlugs         []string `json:"mcp_slugs,omitempty"`
	RoleSlugs        []string `json:"role_slugs,omitempty"`
	RulesMarkdown    string   `json:"rules_markdown,omitempty"`
	HooksJSON        string   `json:"hooks_json,omitempty"`
	Tags             []string `json:"tags,omitempty"`
	Shareable        *bool    `json:"shareable,omitempty"`
}

// Skill represents a reusable agent skill package with optional auxiliary files.
type Skill struct {
	ID               string            `json:"id"`
	Slug             string            `json:"slug"`
	Name             string            `json:"name"`
	Description      string            `json:"description,omitempty"`
	Version          string            `json:"version,omitempty"`
	Author           string            `json:"author,omitempty"`
	Content          string            `json:"content"`
	Files            map[string]string `json:"files,omitempty"`
	Tags             []string          `json:"tags,omitempty"`
	Source           string            `json:"source,omitempty"`
	SHA256           string            `json:"sha256"`
	ValidationStatus ValidationStatus  `json:"validation_status"`
	RiskScore        int               `json:"risk_score"`
	Validation       *ValidationReport `json:"validation,omitempty"`
	Shareable        bool              `json:"shareable"`
	Embedding        []float32         `json:"-"`
	EmbeddingModel   string            `json:"embedding_model,omitempty"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

// ValidationFinding describes a single rule match raised during skill or config scanning.
type ValidationFinding struct {
	RuleID      string   `json:"rule_id"`
	Category    string   `json:"category"`
	Severity    Severity `json:"severity"`
	Title       string   `json:"title"`
	Message     string   `json:"message"`
	File        string   `json:"file,omitempty"`
	Line        int      `json:"line,omitempty"`
	Match       string   `json:"match,omitempty"`
	Remediation string   `json:"remediation,omitempty"`
}

// AgentScanResult captures the outcome and terminal capture from an interactive agent-harness scan.
type AgentScanResult struct {
	Status        string              `json:"status"`
	HarnessID     string              `json:"harness_id,omitempty"`
	Command       string              `json:"command,omitempty"`
	Summary       string              `json:"summary,omitempty"`
	RiskScore     int                 `json:"risk_score"`
	Findings      []ValidationFinding `json:"findings,omitempty"`
	TerminalPlain string              `json:"terminal_plain,omitempty"`
	TerminalHTML  string              `json:"terminal_html,omitempty"`
	DurationMs    int64               `json:"duration_ms,omitempty"`
	ScannedAt     time.Time           `json:"scanned_at,omitempty"`
}

// ValidationReport summarizes all security and policy findings for a scanned item.
type ValidationReport struct {
	Status       ValidationStatus    `json:"status"`
	RiskScore    int                 `json:"risk_score"`
	Summary      string              `json:"summary"`
	Findings     []ValidationFinding `json:"findings"`
	CheckedRules int                 `json:"checked_rules"`
	AgentScan    *AgentScanResult    `json:"agent_scan,omitempty"`
	ScannedAt    time.Time           `json:"scanned_at"`
}

// Role represents a reusable agent role persona with recommended skills and MCP servers.
type Role struct {
	ID                string    `json:"id"`
	Slug              string    `json:"slug"`
	Name              string    `json:"name"`
	Description       string    `json:"description,omitempty"`
	SystemPrompt      string    `json:"system_prompt,omitempty"`
	Capabilities      []string  `json:"capabilities,omitempty"`
	RecommendedSkills []string  `json:"recommended_skills,omitempty"`
	RecommendedMCPs   []string  `json:"recommended_mcps,omitempty"`
	DefaultHarness    string    `json:"default_harness,omitempty"`
	Tags              []string  `json:"tags,omitempty"`
	Source            string    `json:"source,omitempty"`
	Shareable         bool      `json:"shareable"`
	Embedding         []float32 `json:"-"`
	EmbeddingModel    string    `json:"embedding_model,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// Memory represents a persisted knowledge, decision, preference, or session memory record.
type Memory struct {
	ID             string            `json:"id"`
	Slug           string            `json:"slug"`
	Title          string            `json:"title"`
	Content        string            `json:"content"`
	Summary        string            `json:"summary,omitempty"`
	Kind           MemoryKind        `json:"kind"`
	Scope          MemoryScope       `json:"scope"`
	ProjectPath    string            `json:"project_path,omitempty"`
	RoleSlug       string            `json:"role_slug,omitempty"`
	AgentID        string            `json:"agent_id,omitempty"`
	Tags           []string          `json:"tags,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
	Importance     float64           `json:"importance"`
	Confidence     float64           `json:"confidence"`
	Source         string            `json:"source,omitempty"`
	Shareable      bool              `json:"shareable"`
	Embedding      []float32         `json:"-"`
	EmbeddingModel string            `json:"embedding_model,omitempty"`
	AccessCount    int               `json:"access_count"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
	ExpiresAt      *time.Time        `json:"expires_at,omitempty"`
}

// MemoryRelation represents a directed weighted relationship between two catalogue or knowledge items.
type MemoryRelation struct {
	ID        string    `json:"id"`
	FromType  string    `json:"from_type"`
	FromSlug  string    `json:"from_slug"`
	Relation  string    `json:"relation"`
	ToType    string    `json:"to_type"`
	ToSlug    string    `json:"to_slug"`
	Weight    float64   `json:"weight"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// SemanticHit represents a ranked semantic search match across catalogue and memory items.
type SemanticHit struct {
	ItemType    string         `json:"item_type"`
	Slug        string         `json:"slug"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Score       float64        `json:"score"`
	Tags        []string       `json:"tags,omitempty"`
	Scope       string         `json:"scope,omitempty"`
	Kind        string         `json:"kind,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// DiscoveryResult groups semantically matched MCP servers, skills, roles, and memories for a query.
type DiscoveryResult struct {
	Query    string        `json:"query"`
	Provider string        `json:"provider"`
	Model    string        `json:"model"`
	MCPs     []SemanticHit `json:"mcps,omitempty"`
	Skills   []SemanticHit `json:"skills,omitempty"`
	Plugins  []SemanticHit `json:"plugins,omitempty"`
	Roles    []SemanticHit `json:"roles,omitempty"`
	Memories []SemanticHit `json:"memories,omitempty"`
}

// BootstrapContext contains curated project context, roles, memories, and validated tools for an agent session.
type BootstrapContext struct {
	ProjectPath       string              `json:"project_path,omitempty"`
	Task              string              `json:"task,omitempty"`
	RoleSlug          string              `json:"role_slug,omitempty"`
	DetectedHarnesses []string            `json:"detected_harnesses,omitempty"`
	Memories          []Memory            `json:"memories,omitempty"`
	Relations         []MemoryRelation    `json:"relations,omitempty"`
	RecommendedRoles  []Role              `json:"recommended_roles,omitempty"`
	ValidatedSkills   []Skill             `json:"validated_skills,omitempty"`
	ValidatedMCPs     []MCPServer         `json:"validated_mcps,omitempty"`
	ValidatedPlugins  []AntigravityPlugin `json:"validated_plugins,omitempty"`
	GeneratedAt       time.Time           `json:"generated_at"`
}

// Installation tracks an MCP server or skill deployed to a specific coding harness.
type Installation struct {
	ID            string    `json:"id"`
	ItemType      string    `json:"item_type"`
	ItemSlug      string    `json:"item_slug"`
	HarnessID     string    `json:"harness_id"`
	Scope         Scope     `json:"scope"`
	ProjectPath   string    `json:"project_path,omitempty"`
	TargetPath    string    `json:"target_path"`
	InstalledHash string    `json:"installed_hash,omitempty"`
	InstalledAt   time.Time `json:"installed_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ApplyResult records the outcome of applying or removing an item for one harness target.
type ApplyResult struct {
	HarnessID   string `json:"harness_id"`
	HarnessName string `json:"harness_name"`
	Scope       Scope  `json:"scope"`
	TargetPath  string `json:"target_path"`
	Action      string `json:"action"`
	Error       string `json:"error,omitempty"`
}

// SyncPeer represents a remote mcp-pita node configured for catalogue synchronization.
type SyncPeer struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	URL        string     `json:"url"`
	APIToken   string     `json:"-"`
	HasToken   bool       `json:"has_token"`
	AutoSync   bool       `json:"auto_sync"`
	LastSyncAt *time.Time `json:"last_sync_at,omitempty"`
	LastStatus string     `json:"last_status,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// AuditEntry captures an append-only audit log event for catalogue and sync operations.
type AuditEntry struct {
	ID        int64     `json:"id"`
	Action    string    `json:"action"`
	Target    string    `json:"target"`
	Details   string    `json:"details,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// HarnessInfo describes a supported AI coding harness and its detected config locations.
type HarnessInfo struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Vendor            string   `json:"vendor"`
	ConfigFormat      string   `json:"config_format"`
	SupportsGlobal    bool     `json:"supports_global"`
	SupportsProject   bool     `json:"supports_project"`
	SupportsSkills    bool     `json:"supports_skills"`
	SupportsPlugins   bool     `json:"supports_plugins,omitempty"`
	GlobalMCPPath     string   `json:"global_mcp_path,omitempty"`
	ProjectMCPPath    string   `json:"project_mcp_path,omitempty"`
	GlobalSkillsDir   string   `json:"global_skills_dir,omitempty"`
	ProjectSkillsDir  string   `json:"project_skills_dir,omitempty"`
	GlobalPluginsDir  string   `json:"global_plugins_dir,omitempty"`
	ProjectPluginsDir string   `json:"project_plugins_dir,omitempty"`
	DetectedGlobal    bool     `json:"detected_global"`
	DetectedProject   bool     `json:"detected_project"`
	ProjectMarkers    []string `json:"project_markers,omitempty"`
}

// CatalogueBundle is the portable payload exchanged between mcp-pita peers.
type CatalogueBundle struct {
	Version     string              `json:"version"`
	NodeName    string              `json:"node_name"`
	GeneratedAt time.Time           `json:"generated_at"`
	MCPServers  []MCPServer         `json:"mcp_servers"`
	Skills      []Skill             `json:"skills"`
	Plugins     []AntigravityPlugin `json:"plugins,omitempty"`
	Roles       []Role              `json:"roles,omitempty"`
	Memories    []Memory            `json:"memories,omitempty"`
}

// RejectedSkill describes a skill refused during peer synchronization.
type RejectedSkill struct {
	Slug      string           `json:"slug"`
	Reason    string           `json:"reason"`
	RiskScore int              `json:"risk_score"`
	Status    ValidationStatus `json:"status"`
}

// SyncResult summarizes changes and rejections from syncing with a single peer.
type SyncResult struct {
	PeerURL         string          `json:"peer_url"`
	MCPsAdded       int             `json:"mcps_added"`
	MCPsUpdated     int             `json:"mcps_updated"`
	MCPsSkipped     int             `json:"mcps_skipped,omitempty"`
	SkillsAdded     int             `json:"skills_added"`
	SkillsUpdated   int             `json:"skills_updated"`
	SkillsSkipped   int             `json:"skills_skipped,omitempty"`
	PluginsAdded    int             `json:"plugins_added,omitempty"`
	PluginsUpdated  int             `json:"plugins_updated,omitempty"`
	PluginsSkipped  int             `json:"plugins_skipped,omitempty"`
	RolesAdded      int             `json:"roles_added"`
	RolesUpdated    int             `json:"roles_updated"`
	RolesSkipped    int             `json:"roles_skipped,omitempty"`
	MemoriesAdded   int             `json:"memories_added"`
	MemoriesUpdated int             `json:"memories_updated"`
	MemoriesSkipped int             `json:"memories_skipped,omitempty"`
	SkillsRejected  []RejectedSkill `json:"skills_rejected,omitempty"`
	PluginsRejected []RejectedSkill `json:"plugins_rejected,omitempty"`
	Errors          []string        `json:"errors,omitempty"`
	SyncedAt        time.Time       `json:"synced_at"`
}

// DiscoveredPeer represents an mcp-pita host found automatically on the local network.
type DiscoveredPeer struct {
	NodeID          string     `json:"node_id"`
	NodeName        string     `json:"node_name"`
	Version         string     `json:"version,omitempty"`
	URL             string     `json:"url"`
	URLs            []string   `json:"urls,omitempty"`
	IP              string     `json:"ip"`
	Port            int        `json:"port"`
	AuthRequired    bool       `json:"auth_required"`
	MCPCount        int        `json:"mcp_count"`
	SkillCount      int        `json:"skill_count"`
	PluginCount     int        `json:"plugin_count,omitempty"`
	RoleCount       int        `json:"role_count"`
	MemoryCount     int        `json:"memory_count"`
	DiscoveryMethod string     `json:"discovery_method"` // "udp-lan" | "mdns" | "udp-lan+mdns"
	FirstSeenAt     time.Time  `json:"first_seen_at"`
	LastSeenAt      time.Time  `json:"last_seen_at"`
	SavedPeer       bool       `json:"saved_peer"`
	LastSyncAt      *time.Time `json:"last_sync_at,omitempty"`
	LastSyncStatus  string     `json:"last_sync_status,omitempty"`
}

// MeshStatus describes the LAN auto-discovery and multi-host auto-sync state.
type MeshStatus struct {
	Enabled         bool             `json:"enabled"`
	NodeID          string           `json:"node_id,omitempty"`
	NodeName        string           `json:"node_name,omitempty"`
	DiscoveryPort   int              `json:"discovery_port,omitempty"`
	MulticastGroup  string           `json:"multicast_group,omitempty"`
	MDNSEnabled     bool             `json:"mdns_enabled"`
	AutoSync        bool             `json:"auto_sync"`
	SyncIntervalSec int              `json:"sync_interval_sec,omitempty"`
	LastMeshSyncAt  *time.Time       `json:"last_mesh_sync_at,omitempty"`
	DiscoveredPeers []DiscoveredPeer `json:"discovered_peers"`
}

// MeshSyncResult summarizes a multi-host synchronization pass across LAN/auto-sync peers.
type MeshSyncResult struct {
	SyncedPeers int          `json:"synced_peers"`
	FailedPeers int          `json:"failed_peers"`
	Results     []SyncResult `json:"results"`
	SyncedAt    time.Time    `json:"synced_at"`
}

// CatalogueStats holds aggregate counts displayed in dashboards and CLI summaries.
type CatalogueStats struct {
	TotalMCPs          int `json:"total_mcps"`
	ValidatedMCPs      int `json:"validated_mcps"`
	ShareableMCPs      int `json:"shareable_mcps"`
	TotalSkills        int `json:"total_skills"`
	PassedSkills       int `json:"passed_skills"`
	WarnSkills         int `json:"warn_skills"`
	FailedSkills       int `json:"failed_skills"`
	ShareableSkills    int `json:"shareable_skills"`
	TotalPlugins       int `json:"total_plugins,omitempty"`
	PassedPlugins      int `json:"passed_plugins,omitempty"`
	WarnPlugins        int `json:"warn_plugins,omitempty"`
	FailedPlugins      int `json:"failed_plugins,omitempty"`
	ShareablePlugins   int `json:"shareable_plugins,omitempty"`
	TotalInstallations int `json:"total_installations"`
	TotalPeers         int `json:"total_peers"`
	TotalRoles         int `json:"total_roles"`
	TotalMemories      int `json:"total_memories"`
	TotalRelations     int `json:"total_relations"`
	IndexedEmbeddings  int `json:"indexed_embeddings"`
}

// SkillImportResult summarizes discovering, scanning, and importing skills from an external source.
type SkillImportResult struct {
	Source      string          `json:"source"`
	SourceKind  string          `json:"source_kind"` // "github"|"npx_skills"|"npm_package"|"raw_url"
	ResolvedURL string          `json:"resolved_url,omitempty"`
	SkillFilter string          `json:"skill_filter,omitempty"`
	ScanOnly    bool            `json:"scan_only"`
	Discovered  int             `json:"discovered"`
	Imported    []Skill         `json:"imported,omitempty"`
	Scanned     []Skill         `json:"scanned,omitempty"`
	Rejected    []RejectedSkill `json:"rejected,omitempty"`
	Errors      []string        `json:"errors,omitempty"`
	ImportedAt  time.Time       `json:"imported_at"`
}

// OrcaProject describes a project tracked by Orca.
type OrcaProject struct {
	ID             string   `json:"id"`
	DisplayName    string   `json:"display_name"`
	Kind           string   `json:"kind,omitempty"`
	Provider       string   `json:"provider,omitempty"`
	Owner          string   `json:"owner,omitempty"`
	Repo           string   `json:"repo,omitempty"`
	RemoteURL      string   `json:"remote_url,omitempty"`
	SourceRepoIDs  []string `json:"source_repo_ids,omitempty"`
	WorkspaceCount int      `json:"workspace_count"`
}

// OrcaRepo describes a repository registered with Orca.
type OrcaRepo struct {
	ID          string `json:"id"`
	Path        string `json:"path"`
	DisplayName string `json:"display_name"`
	Kind        string `json:"kind,omitempty"`
	HostID      string `json:"host_id,omitempty"`
	IsLocal     bool   `json:"is_local"`
	RemoteURL   string `json:"remote_url,omitempty"`
}

// OrcaWorkspace describes an Orca workspace and its detected capabilities.
type OrcaWorkspace struct {
	ID                string   `json:"id"`
	ProjectID         string   `json:"project_id,omitempty"`
	ProjectName       string   `json:"project_name,omitempty"`
	RepoID            string   `json:"repo_id,omitempty"`
	HostID            string   `json:"host_id,omitempty"`
	IsLocal           bool     `json:"is_local"`
	Path              string   `json:"path"`
	Branch            string   `json:"branch,omitempty"`
	DisplayName       string   `json:"display_name"`
	Status            string   `json:"status,omitempty"`
	CreatedWithAgent  string   `json:"created_with_agent,omitempty"`
	IsMainWorktree    bool     `json:"is_main_worktree"`
	IsArchived        bool     `json:"is_archived"`
	DetectedHarnesses []string `json:"detected_harnesses,omitempty"`
	ConfiguredMCPs    []string `json:"configured_mcps,omitempty"`
	InstalledSkills   []string `json:"installed_skills,omitempty"`
}

// OrcaDiscovery captures the result of discovering Orca projects, repos, and workspaces.
type OrcaDiscovery struct {
	OrcaCLIAvailable    bool            `json:"orca_cli_available"`
	OrcaCLIPath         string          `json:"orca_cli_path,omitempty"`
	DiscoveryMode       string          `json:"discovery_mode"` // "cli+fs"|"cli"|"filesystem"
	Projects            []OrcaProject   `json:"projects,omitempty"`
	Repos               []OrcaRepo      `json:"repos,omitempty"`
	Workspaces          []OrcaWorkspace `json:"workspaces,omitempty"`
	HostMCPCount        int             `json:"host_mcp_count"`
	InstalledSkillCount int             `json:"installed_skill_count"`
	Warnings            []string        `json:"warnings,omitempty"`
	DiscoveredAt        time.Time       `json:"discovered_at"`
}

// OrcaConfigureRequest specifies MCP servers and skills to apply or remove in an Orca workspace.
type OrcaConfigureRequest struct {
	Workspace             string   `json:"workspace"`
	MCPs                  []string `json:"mcps,omitempty"`
	Skills                []string `json:"skills,omitempty"`
	RemoveMCPs            []string `json:"remove_mcps,omitempty"`
	RemoveSkills          []string `json:"remove_skills,omitempty"`
	Harnesses             []string `json:"harnesses,omitempty"`
	IncludeWorkspaceAgent bool     `json:"include_workspace_agent"`
}

// OrcaConfigureResult summarizes the outcome of configuring an Orca workspace.
type OrcaConfigureResult struct {
	Workspace       OrcaWorkspace   `json:"workspace"`
	TargetHarnesses []string        `json:"target_harnesses"`
	MCPResults      []ApplyResult   `json:"mcp_results,omitempty"`
	SkillResults    []ApplyResult   `json:"skill_results,omitempty"`
	BlockedSkills   []RejectedSkill `json:"blocked_skills,omitempty"`
	Errors          []string        `json:"errors,omitempty"`
}

// MCPFilter filters MCPServer queries in the store.
type MCPFilter struct {
	Query         string        `json:"query,omitempty"`
	Tag           string        `json:"tag,omitempty"`
	Transport     TransportType `json:"transport,omitempty"`
	ValidatedOnly bool          `json:"validated_only,omitempty"`
	ShareableOnly bool          `json:"shareable_only,omitempty"`
}

// SkillFilter filters Skill queries in the store.
type SkillFilter struct {
	Query         string           `json:"query,omitempty"`
	Tag           string           `json:"tag,omitempty"`
	Status        ValidationStatus `json:"status,omitempty"`
	ShareableOnly bool             `json:"shareable_only,omitempty"`
	ValidatedOnly bool             `json:"validated_only,omitempty"`
}

// InstallFilter filters Installation queries in the store.
type InstallFilter struct {
	ItemType    string `json:"item_type,omitempty"`
	ItemSlug    string `json:"item_slug,omitempty"`
	HarnessID   string `json:"harness_id,omitempty"`
	Scope       Scope  `json:"scope,omitempty"`
	ProjectPath string `json:"project_path,omitempty"`
}

// RoleFilter filters Role queries in the store.
type RoleFilter struct {
	Query         string `json:"query,omitempty"`
	Tag           string `json:"tag,omitempty"`
	ShareableOnly bool   `json:"shareable_only,omitempty"`
}

// MemoryFilter filters Memory queries in the store.
type MemoryFilter struct {
	Query         string      `json:"query,omitempty"`
	Kind          MemoryKind  `json:"kind,omitempty"`
	Scope         MemoryScope `json:"scope,omitempty"`
	ProjectPath   string      `json:"project_path,omitempty"`
	RoleSlug      string      `json:"role_slug,omitempty"`
	Tag           string      `json:"tag,omitempty"`
	ShareableOnly bool        `json:"shareable_only,omitempty"`
	Limit         int         `json:"limit,omitempty"`
}

// NormalizeSlug converts an arbitrary identifier into a lowercase hyphenated slug.
func NormalizeSlug(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	prevDash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r + ('a' - 'A'))
			prevDash = false
		default:
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}

	return strings.TrimRight(b.String(), "-")
}

// ComputeSkillSHA256 computes a deterministic SHA256 hex digest over skill content
// and sorted auxiliary file entries using length-prefixed framing to prevent collisions.
func ComputeSkillSHA256(content string, files map[string]string) string {
	h := sha256.New()
	writeFramedField(h, "content", content)
	writeFramedMap(h, "file", files)
	return hex.EncodeToString(h.Sum(nil))
}

// ComputePluginSHA256 computes a deterministic SHA256 hex digest over an AntigravityPlugin's
// manifest, docs, configs, sorted rules/agents/extra files, and sorted skills.
func ComputePluginSHA256(p AntigravityPlugin) string {
	h := sha256.New()
	writeFramedField(h, "manifest", p.ManifestJSON)
	writeFramedField(h, "readme", p.Readme)
	writeFramedField(h, "mcp_config", p.MCPConfig)
	writeFramedField(h, "hooks_json", p.HooksJSON)
	writeFramedMap(h, "rule", p.Rules)
	writeFramedMap(h, "agent", p.Agents)
	writeFramedMap(h, "extra", p.ExtraFiles)

	if len(p.Skills) > 0 {
		type skillEntry struct {
			slug   string
			digest string
		}
		entries := make([]skillEntry, 0, len(p.Skills))
		for _, sk := range p.Skills {
			slug := NormalizeSlug(sk.Slug)
			if slug == "" {
				slug = NormalizeSlug(sk.Name)
			}
			digest := ComputeSkillSHA256(sk.Content, sk.Files)
			entries = append(entries, skillEntry{slug: slug, digest: digest})
		}
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].slug == entries[j].slug {
				return entries[i].digest < entries[j].digest
			}
			return entries[i].slug < entries[j].slug
		})
		for _, e := range entries {
			writeFramedField(h, "skill-slug", e.slug)
			writeFramedField(h, "skill-sha256", e.digest)
		}
	}

	return hex.EncodeToString(h.Sum(nil))
}

func writeFramedMap(h hash.Hash, prefix string, m map[string]string) {
	if len(m) == 0 {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		writeFramedField(h, prefix+"-key", k)
		writeFramedField(h, prefix+"-val", m[k])
	}
}

func writeFramedField(h hash.Hash, label, value string) {
	_, _ = fmt.Fprintf(h, "%s:%d:", label, len(value))
	_, _ = h.Write([]byte(value))
	_, _ = h.Write([]byte{'\n'})
}
