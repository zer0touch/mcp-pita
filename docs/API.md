# MCP PITA API & Protocol Reference

MCP PITA serves two HTTP APIs and a built-in Model Context Protocol (MCP) JSON-RPC 2.0 server from the same HTTP multiplexer ([`internal/server`](../internal/server/server.go) and [`internal/mcpserver`](../internal/mcpserver/server.go)):

1. **Management REST API** (`/api/v1/*`) — Used by the embedded 9-view Web UI and automation scripts (`8 MiB` max JSON body).
2. **Peer Sharing API** (`/share/v1/*`) — Read-only catalogue & knowledge distribution endpoints optionally protected by Bearer token authentication.
3. **MCP JSON-RPC 2.0 Server** (`/mcp`, `/mcp/sse`, and `mcp-pita mcp-stdio`) — Agent-facing tool and resource protocol (`4 MiB` max JSON-RPC payload, up to `128` requests per batch), exposing up to **19 tools** and **7 resources**.

All endpoints include CORS headers (`Access-Control-Allow-Origin: *`, `Access-Control-Allow-Methods: GET, POST, PUT, DELETE, OPTIONS`, `Access-Control-Allow-Headers: Content-Type, Authorization, Accept`).

---

## 1. Management REST API (`/api/v1/*`)

Errors return JSON with an `"error"` message field:

```json
{
  "error": "descriptive error message"
}
```

### Health, Stats & Scanner Status

#### `GET /api/v1/health`
Returns server status, build version, active SurrealDB driver (`"surrealdb/surrealkv"`, `"surrealdb/mem"`, or `"surrealdb/remote"`), node name, default project directory, embedded `libghostty-vt` version, active embedding provider/model, and aggregate catalogue + knowledge statistics.

**Response (`200 OK`)**:
```json
{
  "status": "ok",
  "version": "2.0.0",
  "driver": "surrealdb/surrealkv",
  "node_name": "dev-mac",
  "project_dir": ".",
  "ghostty_version": "libghostty-vt 1.0.3-dev+45b9942",
  "embed_provider": "local",
  "embed_model": "mcp-pita-hash-384-v1",
  "stats": {
    "total_mcps": 4,
    "validated_mcps": 4,
    "shareable_mcps": 3,
    "total_skills": 6,
    "passed_skills": 5,
    "warn_skills": 1,
    "failed_skills": 0,
    "shareable_skills": 5,
    "total_installations": 9,
    "total_peers": 2,
    "total_roles": 3,
    "total_memories": 14,
    "total_relations": 8,
    "indexed_embeddings": 27
  }
}
```

#### `GET /api/v1/scanner/agents`
Lists locally detected coding agent CLIs (and `MCP_PITA_AGENT_SCANNER_CMD` when set) available for Ghostty PTY skill security scanning alongside the embedded `libghostty-vt` version.

**Response (`200 OK`)**:
```json
{
  "agents": [
    {
      "id": "claude-code",
      "name": "Claude Code",
      "binary_path": "/usr/local/bin/claude",
      "source": "path"
    }
  ],
  "ghostty_version": "libghostty-vt 1.0.3-dev+45b9942"
}
```

#### `GET /api/v1/system/deps-env`
Probes the local host operating system, architecture, active shell, elevation status, and available system (`brew`, `port`, `apt`, `dnf`, `yum`, `pacman`, `zypper`, `apk`, `nix`, `winget`, `scoop`, `choco`) and ecosystem (`npm`, `pnpm`, `bun`, `uv`, `pipx`, `pip`, `go`, `cargo`) package managers across macOS, Linux, and Windows.

**Response (`200 OK`)**: `models.HostEnvironmentInfo` (`os`, `arch`, `shell`, `elevated`, `system_managers`, `ecosystem_managers`, `primary_manager`).

---

### MCP Servers

#### `GET /api/v1/mcps`
Lists MCP servers ordered by `slug`.

**Query Parameters**:
- `query` — Case-insensitive substring match against `slug`, `name`, or `description`.
- `tag` — Case-insensitive tag filter.
- `transport` — `stdio`, `http`, or `sse`.
- `validated` — Truthy (`1`, `true`, `yes`, `on`) returns only validated servers.
- `shareable` — Truthy returns only shareable servers.

**Response (`200 OK`)**:
```json
{
  "mcps": [ ... ],
  "items": [ ... ]
}
```

#### `POST /api/v1/mcps`
Creates or updates an MCP server by normalized `slug` (falling back to `name`), runs `validator.ValidateMCP`, forces `shareable = false` if validation fails (`validated = false`), and computes semantic vector embeddings (`embedding_model`).

**Request Body**:
```json
{
  "slug": "context7",
  "name": "Context7 Docs",
  "description": "Up-to-date library docs",
  "transport": "stdio",
  "command": "npx",
  "args": ["-y", "@upstash/context7-mcp"],
  "env": {
    "CONTEXT7_API_KEY": "ctx-secret"
  },
  "cwd": "",
  "dependencies": [
    {
      "name": "node",
      "kind": "runtime",
      "min_version": "20.0.0"
    }
  ],
  "tags": ["docs", "mcp"],
  "shareable": true
}
```

**Response (`201 Created`)**: Full `MCPServer` object including `id`, `validated`, `validation`, `embedding_model`, `created_at`, `updated_at` (`embedding` is omitted from JSON via `json:"-"`).

#### `GET /api/v1/mcps/{slug}`
Fetches a single MCP server (`200 OK` or `404 Not Found`).

#### `PUT /api/v1/mcps/{slug}`
Updates an existing MCP server (`slug` stays locked to the existing record), re-runs `ValidateMCP`, recomputes embeddings, and returns `200 OK` with the updated `MCPServer` (or `404 Not Found`).

#### `DELETE /api/v1/mcps/{slug}`
Deletes an MCP server from the catalogue (`200 OK`: `{"deleted": true, "slug": "..."}`, or `404 Not Found`).

#### `GET /api/v1/mcps/{slug}/snippets`
Renders copy-pasteable configuration snippets for all 13 supported harnesses in their native format (`json` or `toml`) and dialect.

**Response (`200 OK`)**:
```json
{
  "slug": "context7",
  "snippets": {
    "antigravity": { "format": "json", "snippet": "{\n  \"mcpServers\": ...\n}" },
    "codex": { "format": "toml", "snippet": "[mcp_servers.context7]\n..." }
  }
}
```

#### `POST /api/v1/mcps/{slug}/apply`
Deploys a validated MCP server to target harnesses and records installations in the store. Refuses unvalidated servers (`validated == false`) with `422 Unprocessable Entity`.

**Request Body** (`harnesses` is accepted as an alias for `targets`):
```json
{
  "targets": ["antigravity", "claude-code"],
  "scope": "project",
  "project_dir": "/path/to/repo",
  "install_deps": true
}
```
- `targets` / `harnesses`: Array of harness IDs, `"auto"`, or `"all"`.
- `scope`: `"global"` or `"project"`.
- `project_dir`: Required for `project` scope unless server was started with a default `--project`.
- `install_deps` *(optional)*: When `true`, dynamically installs missing required MCP dependencies on the host before writing harness config files, attaching `"dep_install": DependencyInstallReport` to the response.

#### `GET /api/v1/mcps/{slug}/deps`
Checks all explicit and auto-inferred dependencies for an MCP server against the current host OS and returns resolved cross-platform install plans (`DependencyCheckReport`).

#### `POST /api/v1/mcps/{slug}/deps/install`
Previews (`{"dry_run": true}`) or executes (`{"dry_run": false}`) native package-manager installation commands safely without invoking a shell (`DependencyInstallReport`). Supports optional `"names": [...]` and `"include_optional": true`.

**Response (`200 OK`)**:
```json
{
  "results": [
    {
      "harness_id": "antigravity",
      "harness_name": "Google Antigravity",
      "scope": "project",
      "target_path": "/path/to/repo/.agents/mcp_config.json",
      "action": "applied"
    }
  ]
}
```

#### `POST /api/v1/mcps/{slug}/remove`
Removes an MCP server entry from target harness configs and deletes matching installation records. Uses the same request body and `{"results": [...]}` response shape as `/apply`.

---

### Agent Skills & Dual Validation

#### `GET /api/v1/skills`
Lists skills ordered by `slug`.

**Query Parameters**:
- `query` — Case-insensitive substring match against `slug`, `name`, or `description`.
- `tag` — Case-insensitive tag filter.
- `status` — `pass`, `warn`, `fail`, or `pending`.
- `shareable` — Truthy returns only shareable skills.
- `validated` — Truthy returns only `pass` and `warn` skills (excludes `fail` and `pending`).

**Response (`200 OK`)**:
```json
{
  "skills": [ ... ],
  "items": [ ... ]
}
```

#### `POST /api/v1/skills`
Creates or updates a skill, computes `sha256` via `models.ComputeSkillSHA256`, runs **Dual Skill Validation** (`validator.ValidateSkill` + `agentscan.Scanner.ScanSkill` via Ghostty PTY merged with `agentscan.MergeValidation`, unless `skip_agent_scan: true`), forces `shareable = false` if `status == "fail"`, embeds via `TextForSkill`, persists the skill, and returns `201 Created` with the `Skill` object.

**Request Body**:
```json
{
  "slug": "go-review",
  "name": "Go Code Review",
  "description": "Review Go diffs and race safety",
  "version": "1.0.0",
  "author": "team",
  "content": "---\nname: go-review\ndescription: Review Go diffs\n---\nRun `go test -race ./...`.",
  "files": {
    "scripts/lint.sh": "#!/usr/bin/env bash\ngo vet ./...\n"
  },
  "tags": ["go", "review"],
  "shareable": true,
  "skip_agent_scan": false,
  "agent_scanner": ""
}
```
- `skip_agent_scan` *(optional `bool`, default `false`)*: When `true`, skips the sandboxed agent-harness Ghostty PTY scan and runs static validation only.
- `agent_scanner` *(optional `string`)*: Preferred scanner harness ID (`antigravity` / `agy`, `claude-code`, `codex`, `opencode`, `cursor`, `custom`; legacy `gemini` / `gemini-cli` aliases route to `agy`) for this request.

#### `POST /api/v1/skills/validate`
Runs a live **Dual Security Pre-Scan** (`ValidateSkill` + optional Ghostty PTY `ScanSkill`) **without persisting** to the database.

**Request Body**: Same fields as `POST /api/v1/skills` (`content`, optional `slug`, `name`, `files`, `skip_agent_scan`, `agent_scanner`).

**Response (`200 OK`)**: `models.ValidationReport`:
```json
{
  "status": "pass",
  "risk_score": 0,
  "summary": "PASS (risk 0/100): 0 findings across 30 rules | Agent (pass): Clean skill",
  "findings": [],
  "checked_rules": 30,
  "agent_scan": {
    "status": "pass",
    "harness_id": "claude-code",
    "command": "claude -p <review-prompt> --output-format text",
    "summary": "Clean skill",
    "risk_score": 0,
    "terminal_plain": "...",
    "terminal_html": "<style>...</style>...",
    "duration_ms": 1420,
    "scanned_at": "2026-12-10T11:00:00Z"
  },
  "scanned_at": "2026-12-10T11:00:00Z"
}
```
*(When no local agent CLI is installed, `agent_scan.status` is `"skipped_no_agent"` and static validation remains authoritative. When `skip_agent_scan` is `true`, `agent_scan` is omitted.)*

#### `POST /api/v1/skills/import`
Safely parses, fetches, discovers (`SKILL.md` + auxiliary files), Dual-Scans (`ValidateSkill` + Ghostty PTY `ScanSkill`), embeds, and optionally persists external skills from GitHub, `skills.sh`, raw markdown URLs, `npx skills add`, or `npm` packages without executing shell pipelines, git hooks (`core.hooksPath=/dev/null`), or npm `postinstall` scripts (`handleImportSkills` in [`internal/server/handlers_skills.go`](../internal/server/handlers_skills.go)).

**Request Body (`skillimport.ImportOptions`)**:
```json
{
  "source": "https://github.com/owner/repo",
  "skill_filter": "",
  "scan_only": false,
  "skip_agent_scan": false,
  "agent_scanner": "",
  "allow_unsafe": false,
  "shareable": true,
  "tags": ["imported", "github"]
}
```
- `source` *(required `string`)*: GitHub repo/URL (`.git`, `/tree/<ref>[/<subpath>]`, `/blob/<ref>/<path>`, `raw.githubusercontent.com`, `git@github.com:...`, `ssh://git@github.com/...`), `owner/repo[/subpath]` shorthand, `https://skills.sh/<owner>/<repo>[/<skill>]`, `npx`/`pnpx`/`bunx` `skills add <source> [--skill <name>]`, `npx <npm-pkg>`, `npm:<pkg>`, or direct `.md` URL.
- `skill_filter` *(optional `string`)*: Overrides `--skill` filter when the source contains multiple skills.
- `scan_only` *(optional `bool`, default `false`)*: Runs fetch + Dual Security Scan and returns results in `scanned` without writing to SurrealDB.
- `skip_agent_scan` *(optional `bool`, default `false`)*: When `true`, skips the Ghostty PTY agent-harness scan and runs the 30 static rules only.
- `agent_scanner` *(optional `string`)*: Preferred scanner harness ID (`antigravity` / `agy`, `claude-code`, `codex`, `opencode`, `cursor`, `custom`) or custom command.
- `allow_unsafe` *(optional `bool`, default `false`)*: Quarantines `fail` skills with `shareable: false` (deployment-blocked) instead of moving them to `rejected`.
- `shareable` *(optional `bool`, default `true`)*: Shareable flag for safe imported skills (forced `false` on `fail`).
- `tags` *(optional `string[]`)*: Additional tags merged with YAML frontmatter tags.

**Response (`200 OK`, `models.SkillImportResult`)**:
```json
{
  "source": "https://github.com/owner/repo",
  "source_kind": "github",
  "resolved_url": "https://github.com/owner/repo",
  "skill_filter": "",
  "scan_only": false,
  "discovered": 1,
  "imported": [
    {
      "id": "skill:go-review",
      "slug": "go-review",
      "name": "Go Review",
      "sha256": "...",
      "validation_status": "pass",
      "risk_score": 0,
      "shareable": true,
      "source": "https://github.com/owner/repo"
    }
  ],
  "rejected": [],
  "imported_at": "2026-12-10T18:50:00Z"
}
```
- `source_kind`: `"github"`, `"npx_skills"`, `"npm_package"`, or `"raw_url"`.
- Returns `400 Bad Request` on missing/invalid `source` or shell-injection rejection (`ParseSource`), `502 Bad Gateway` on upstream git/HTTP/npm fetch errors, and `422 Unprocessable Entity` on discovery/subpath/filter failures.

#### `GET /api/v1/skills/{slug}`
Fetches a single skill including `content`, `files`, `sha256`, `embedding_model`, and `validation` (with `agent_scan` if executed) (`200 OK` or `404 Not Found`).

#### `PUT /api/v1/skills/{slug}`
Updates an existing skill (`slug` stays locked), recomputes `sha256`, re-runs Dual Skill Validation (honoring `skip_agent_scan` / `agent_scanner`), re-embeds, persists, and returns `200 OK` with the updated `Skill`.

#### `DELETE /api/v1/skills/{slug}`
Deletes a skill (`200 OK`: `{"deleted": true, "slug": "..."}`, or `404 Not Found`).

#### `POST /api/v1/skills/{slug}/revalidate`
Recomputes `sha256`, re-runs Dual Skill Validation on the stored skill, re-embeds, saves the updated status/report, and returns `200 OK` with the updated `Skill`.

**Optional Request Body**:
```json
{
  "skip_agent_scan": false,
  "agent_scanner": ""
}
```

#### `POST /api/v1/skills/{slug}/apply`
Deploys a validated skill (`pass` or `warn`) to target harnesses. If the skill has `pending` or missing validation, runs Dual Skill Validation first.

**Security Gate (`422 Unprocessable Entity`)**: Refuses skills with `validation_status == "fail"` (or non-`pass`/`warn` status):
```json
{
  "error": "skill \"evil-skill\" blocked from deployment: FAIL (risk 100/100): ...",
  "slug": "evil-skill",
  "status": "fail",
  "risk_score": 100,
  "validation": { ... },
  "findings": [ ... ]
}
```

#### `POST /api/v1/skills/{slug}/remove`
Removes `<skillsDir>/<slug>/` from target harnesses and cleans up installation records (`200 OK`: `{"results": [...]}`).

---

### Google Antigravity Plugins

#### `GET /api/v1/plugins`
Lists catalogued Antigravity plugin bundles (supports `?query=`, `?tag=`, `?status=pass|warn|fail|pending`, `?shareable=true`, `?validated=true`). Returns `{"plugins": [...], "items": [...]}`.

#### `POST /api/v1/plugins` / `PUT /api/v1/plugins/{slug}` / `DELETE /api/v1/plugins/{slug}`
Creates (`201`), updates (`200`), or deletes (`200`) an Antigravity plugin entry, validating its manifest, components, and hooks and computing vector embeddings.

#### `GET /api/v1/plugins/{slug}`
Fetches a single Antigravity plugin by slug (`200 OK` or `404 Not Found`).

#### `POST /api/v1/plugins/build`
Assembles a new Antigravity plugin bundle directly from existing validated MCP servers (`mcp_slugs`), pass/warn skills (`skill_slugs`), roles (`role_slugs` -> `agents/` markdown), optional `rules_markdown`, and `hooks_json` (`201 Created`). Refuses unvalidated or blocked components (`422`).

#### `POST /api/v1/plugins/import`
Imports or preview-scans (`{"save": false}`) Antigravity plugins from a GitHub URL, `.zip` archive, `marketplace.json`, or local plugin folder (`{"source": "...", "shareable": true, "agy_validate": false}`). Returns `{"source_kind", "plugins", "saved", "blocked", "errors"}`.

#### `POST /api/v1/plugins/validate` & `POST /api/v1/plugins/{slug}/revalidate`
Validates a candidate plugin payload or re-validates an existing stored plugin, updating embeddings and `sha256`.

#### `GET /api/v1/plugins/installed` & `POST /api/v1/plugins/scan`
- `GET /api/v1/plugins/installed?project_dir=...&include_builtin=true`: Discovers plugins installed on disk under `~/.gemini/config/plugins`, `<project_dir>/.agents/plugins`, and optional built-in Antigravity plugins.
- `POST /api/v1/plugins/scan`: Scans disk-installed Antigravity plugins, validates each bundle, quarantines/blocks failing ones, and imports new/changed safe plugins into the catalogue.

#### `POST /api/v1/plugins/{slug}/apply` & `POST /api/v1/plugins/{slug}/remove`
Deploys a validated (`pass`/`warn`) plugin atomically to `~/.gemini/config/plugins/<slug>` (`scope: "global"`) or `<project_dir>/.agents/plugins/<slug>` (`scope: "project"`), or uninstalls it cleanly while updating tracked installations.

---

### Agent Roles & Personas

#### `GET /api/v1/roles`
Lists agent role personas ordered by `slug`.

**Query Parameters**:
- `query` — Case-insensitive substring match against `slug`, `name`, `description`, `system_prompt`, `capabilities`, and `tags`.
- `tag` — Case-insensitive tag filter.
- `shareable` — Truthy returns only shareable roles.

**Response (`200 OK`)**: `{"roles": [...], "items": [...]}`.

#### `POST /api/v1/roles`
Creates or updates an agent role persona by normalized `slug` (falling back to `name`), computes vector embeddings via `TextForRole`, stores the role, appends a `"role_upsert"` audit entry, and returns `201 Created` with the `Role` object.

**Request Body**:
```json
{
  "slug": "security-auditor",
  "name": "Security Auditor",
  "description": "Defensive code and skill reviewer",
  "system_prompt": "Inspect every diff for credential leaks and injection vectors.",
  "capabilities": ["static-analysis", "threat-modeling"],
  "recommended_skills": ["go-review"],
  "recommended_mcps": ["context7"],
  "default_harness": "claude-code",
  "tags": ["security", "review"],
  "shareable": true
}
```

#### `GET /api/v1/roles/{slug}`
Fetches a single role persona (`200 OK` or `404 Not Found`).

#### `PUT /api/v1/roles/{slug}`
Updates an existing role persona (`slug` stays locked), recomputes embeddings, and returns `200 OK` with the updated `Role` (or `404 Not Found`).

#### `DELETE /api/v1/roles/{slug}`
Deletes a role persona (`200 OK`: `{"deleted": true, "slug": "..."}`, or `404 Not Found`).

---

### Agent Memories & Semantic Recall

#### `GET /api/v1/memories`
Lists non-expired memories ordered by `importance DESC`, `updated_at DESC`, `slug ASC`.

**Query Parameters**:
- `query` — Substring match across `slug`, `title`, `summary`, `content`, and `tags`.
- `kind` — `fact`, `decision`, `preference`, `architecture`, `convention`, `gotcha`, `context`, or `session`.
- `scope` — `global`, `project`, `role`, or `session`.
- `project_path` *(alias `project`)* — Filter by project path.
- `role_slug` *(alias `role`)* — Filter by normalized role slug.
- `tag` — Case-insensitive tag filter.
- `shareable` — Truthy returns only shareable memories.
- `limit` — Positive integer cap.

**Response (`200 OK`)**: `{"memories": [...], "items": [...]}`.

#### `POST /api/v1/memories`
Creates or updates a memory record by normalized `slug` (falling back to `title`), embeds via `TextForMemory`, appends `"memory_upsert"` audit entry, and returns `201 Created`.

**Request Body**:
```json
{
  "slug": "surreal-cgo-flags",
  "title": "SurrealDB v3 CGO Build Flags",
  "content": "Always set PKG_CONFIG_PATH and CGO_LDFLAGS for libghostty-vt and libsurrealdb_c.",
  "summary": "Required CGO flags for native libs",
  "kind": "convention",
  "scope": "project",
  "project_path": "/path/to/repo",
  "role_slug": "backend-engineer",
  "agent_id": "claude-code",
  "tags": ["cgo", "build"],
  "metadata": { "source": "review" },
  "importance": 0.9,
  "confidence": 0.95,
  "shareable": true,
  "expires_at": "2026-12-31T23:59:59Z"
}
```
- `kind` defaults to `"context"`.
- `scope` defaults to `"project"` when `project_path` is non-empty, otherwise `"global"`.
- `importance` defaults to `0.5` (clamped to `[0, 1]`); `confidence` defaults to `1.0` (clamped to `[0, 1]`).

#### `POST /api/v1/memories/search`
Runs semantic cosine + lexical search (or filtered listing when `query` is empty) across non-expired memories and increments `access_count` (`TouchMemoryAccess`) for every returned memory.

**Optional Request Body**:
```json
{
  "query": "cgo build flags",
  "kind": "convention",
  "scope": "project",
  "project_path": "/path/to/repo",
  "role_slug": "",
  "tag": "",
  "limit": 10
}
```

**Response (`200 OK`)**:
```json
{
  "memories": [ ... ],
  "hits": [
    {
      "item_type": "memory",
      "slug": "surreal-cgo-flags",
      "name": "SurrealDB v3 CGO Build Flags",
      "description": "Required CGO flags for native libs",
      "score": 0.8921,
      "tags": ["cgo", "build"],
      "scope": "project",
      "kind": "convention",
      "metadata": { "access_count": 1, "confidence": 0.95, "importance": 0.9, "project_path": "/path/to/repo", "role_slug": "backend-engineer" }
    }
  ]
}
```

#### `GET /api/v1/memories/{slug}`
Fetches a single memory (`200 OK` or `404 Not Found`).

#### `PUT /api/v1/memories/{slug}`
Updates an existing memory (`slug` locked, `access_count` preserved), re-embeds via `TextForMemory`, appends `"memory_update"` audit entry, and returns `200 OK` (or `404 Not Found`).

#### `DELETE /api/v1/memories/{slug}`
Deletes a memory (`200 OK`: `{"deleted": true, "slug": "..."}`, or `404 Not Found`).

---

### Knowledge Graph Relations

#### `GET /api/v1/relations`
Lists directed weighted knowledge graph edges stored in SurrealDB's `relates_to` relation table.

**Query Parameters**:
- `from_type` *(alias `type`)* — Optional entity type (`memory`, `role`, `skill`, or `mcp`).
- `from_slug` *(alias `slug`)* — Optional entity slug (matches edges where entity is source or target).

**Response (`200 OK`)**: `{"relations": [...], "items": [...]}`.

#### `POST /api/v1/relations`
Creates or updates a directed graph edge using `RELATE $from -> relates_to -> $to CONTENT $data` (`weight` defaults to `1.0`).

**Request Body**:
```json
{
  "from_type": "memory",
  "from_slug": "surreal-cgo-flags",
  "relation": "applies_to",
  "to_type": "role",
  "to_slug": "backend-engineer",
  "weight": 0.9,
  "note": "Needed for building native dependencies"
}
```

**Response (`201 Created`)**: Created/updated `MemoryRelation` object (`id`, `from_type`, `from_slug`, `relation`, `to_type`, `to_slug`, `weight`, `note`, `created_at`).

#### `DELETE /api/v1/relations/{id}`
Deletes a graph edge by `uid` or `relates_to:<id>` (`200 OK`: `{"deleted": true, "id": "..."}`, or `404 Not Found`).

---

### Semantic Discovery & Blank-Agent Bootstrap

#### `POST /api/v1/discover`
Performs cross-entity semantic vector + lexical discovery across validated MCPs, validated skills (`pass`/`warn` only — `fail`/`pending` never leak), roles, and non-expired memories.

**Request Body**:
```json
{
  "query": "security audit git review",
  "types": ["mcp", "skill", "role", "memory"],
  "limit": 8
}
```
- `query` *(required)*: Natural-language search query.
- `types` *(optional)*: Subset of `"mcp"`, `"skill"`, `"role"`, `"memory"` (defaults to all four).
- `limit` *(optional, default `8`)*: Max hits per entity type.

**Response (`200 OK`)**: `models.DiscoveryResult` (`query`, `provider`, `model`, `mcps`, `skills`, `roles`, `memories`).

#### `POST /api/v1/bootstrap`
Assembles a curated `models.BootstrapContext` for onboarding a brand-new blank agent onto a project or task: detects project harnesses, ranks eligible memories (`global`, matching `project_path`, matching `role_slug`), ranks roles, collects connected `relates_to` graph edges, and includes validated skills (`pass`/`warn` only) and secret-redacted validated MCPs.

**Optional Request Body**:
```json
{
  "project_path": "/path/to/repo",
  "task": "Review codebase conventions and run security validation",
  "role_slug": "security-auditor",
  "limit": 10
}
```
*(Falls back to server `ProjectDir` or `"."` when `project_path` is omitted; `limit` defaults to `10`.)*

**Response (`200 OK`)**: `models.BootstrapContext` (`project_path`, `task`, `role_slug`, `detected_harnesses`, `memories`, `relations`, `recommended_roles`, `validated_skills`, `validated_mcps`, `generated_at`).

---

### Harnesses & Installations

#### `GET /api/v1/harnesses`
Returns metadata, config paths, skills directories, project markers, and global/project detection status for all 13 supported harnesses (including `orca`).

**Query Parameters**:
- `project` — Optional project directory path (defaults to server `ProjectDir`).

**Response (`200 OK`)**:
```json
{
  "harnesses": [ ... ],
  "items": [ ... ]
}
```

#### `POST /api/v1/harnesses/scan`
Scans target harnesses for existing MCP servers and skills, runs static validation on every discovered item, and when `"import": true` computes embeddings and stores items in SurrealDB. Validated MCPs and `pass`/`warn` skills default to `"shareable": true` unless `"shareable": false` is explicitly passed (unvalidated MCPs and `fail` skills always stay `shareable: false`).

**Request Body**:
```json
{
  "targets": ["auto"],
  "harness_id": "",
  "scope": "global",
  "project_dir": ".",
  "import": true,
  "shareable": true
}
```
*(Defaults to `scope: "global"`, `targets: ["auto"]`, and `shareable: true` when omitted; `harness_id` is used if `targets` is empty.)*

**Response (`200 OK`)**:
```json
{
  "scope": "global",
  "project_dir": ".",
  "scanned_harnesses": ["antigravity", "claude-code"],
  "imported": true,
  "mcps": [ ... ],
  "skills": [ ... ],
  "mcps_discovered": 2,
  "skills_discovered": 1,
  "mcps_imported": 2,
  "skills_imported": 1,
  "message": "Scanned 2 harness(es): imported 2 MCP(s) and 1 skill(s)"
}
```

#### `GET /api/v1/installations`
Lists tracked harness deployments.

**Query Parameters**: `item_type` (`mcp`|`skill`), `item_slug`, `harness_id`, `scope` (`global`|`project`), `project_path`.

**Response (`200 OK`)**:
```json
{
  "installations": [ ... ],
  "items": [ ... ]
}
```

---

### Orca Projects & Workspaces

#### `GET /api/v1/orca/discover`
Discovers Orca projects, repositories, and local/remote workspaces via the Orca CLI (`orca ... --json`) merged with `~/orca/projects` and `~/orca/workspaces`, and inspects each local workspace for `detected_harnesses`, `configured_mcps`, and `installed_skills` (`handleOrcaDiscover` in [`internal/server/handlers_orca.go`](../internal/server/handlers_orca.go)).

**Query Parameters**:
- `project` *(alias `project_filter`)* — Case-insensitive substring filter on project ID or display name.
- `local_only` — Truthy (`1`, `true`, `yes`, `on`) returns only local workspaces and repositories.
- `include_archived` — Truthy includes archived Orca workspaces.

**Response (`200 OK`, `models.OrcaDiscovery`)**:
```json
{
  "orca_cli_available": true,
  "orca_cli_path": "/Applications/Orca.app/Contents/Resources/bin/orca",
  "discovery_mode": "cli+fs",
  "projects": [
    {
      "id": "proj-1",
      "display_name": "mcp-pita",
      "kind": "git",
      "provider": "github",
      "owner": "zer0touch",
      "repo": "mcp-pita",
      "remote_url": "https://github.com/zer0touch/mcp-pita",
      "source_repo_ids": ["repo-1"],
      "workspace_count": 1
    }
  ],
  "repos": [
    {
      "id": "repo-1",
      "path": "/Users/dev/orca/projects/mcp-pita",
      "display_name": "mcp-pita",
      "kind": "git",
      "host_id": "local",
      "is_local": true,
      "remote_url": "https://github.com/zer0touch/mcp-pita"
    }
  ],
  "workspaces": [
    {
      "id": "ws-1",
      "project_id": "proj-1",
      "project_name": "mcp-pita",
      "repo_id": "repo-1",
      "host_id": "local",
      "is_local": true,
      "path": "/Users/dev/orca/workspaces/mcp-pita/main",
      "branch": "main",
      "display_name": "main",
      "status": "ready",
      "created_with_agent": "claude",
      "is_main_worktree": true,
      "is_archived": false,
      "detected_harnesses": ["orca", "claude-code"],
      "configured_mcps": ["context7"],
      "installed_skills": ["go-review"]
    }
  ],
  "host_mcp_count": 2,
  "installed_skill_count": 3,
  "discovered_at": "2026-12-10T18:50:00Z"
}
```
- `discovery_mode`: `"cli+fs"`, `"cli"`, or `"filesystem"`.

#### `POST /api/v1/orca/workspaces/configure`
Deploys or removes validated MCP servers and `pass`/`warn` skills in a local Orca workspace across `.orca/mcp.json`, `.agents/skills`, the workspace's `created_with_agent` harness, and project-detected harnesses (`handleOrcaConfigure` in [`internal/server/handlers_orca.go`](../internal/server/handlers_orca.go)).

**Request Body (`models.OrcaConfigureRequest`)**:
```json
{
  "workspace": "mcp-pita/main",
  "mcps": ["context7"],
  "skills": ["go-review"],
  "remove_mcps": [],
  "remove_skills": [],
  "harnesses": [],
  "include_workspace_agent": true
}
```
- `workspace` *(required `string`)*: Workspace ID, filesystem path, `project/workspace`, or display name (must resolve to a local workspace).
- `mcps` *(optional `string[]`)*: Validated MCP server slugs (`validated == true`) to apply.
- `skills` *(optional `string[]`)*: Validated skill slugs (`pass`/`warn`) to apply; `fail` skills are strictly blocked into `blocked_skills`.
- `remove_mcps` / `remove_skills` *(optional `string[]`)*: Slugs to remove from target harnesses.
- `harnesses` *(optional `string[]`)*: Explicit project-scoped target harness IDs. When omitted, targets `["orca"]` + mapped `created_with_agent` (when `include_workspace_agent` is `true`) + `detected_harnesses`.
- `include_workspace_agent` *(optional `bool`)*: When `harnesses` is omitted and `true`, maps `created_with_agent` (`antigravity`, `claude` -> `claude-code`, `codex`, `gemini` -> `gemini-cli`, `cursor`, `opencode`, etc.) into `target_harnesses`.

**Response (`200 OK`, `models.OrcaConfigureResult`)**:
```json
{
  "workspace": {
    "id": "ws-1",
    "project_name": "mcp-pita",
    "is_local": true,
    "path": "/Users/dev/orca/workspaces/mcp-pita/main",
    "display_name": "main",
    "created_with_agent": "claude",
    "detected_harnesses": ["orca", "claude-code"],
    "configured_mcps": ["context7"],
    "installed_skills": ["go-review"]
  },
  "target_harnesses": ["orca", "claude-code"],
  "mcp_results": [
    {
      "harness_id": "orca",
      "harness_name": "Orca",
      "scope": "project",
      "target_path": "/Users/dev/orca/workspaces/mcp-pita/main/.orca/mcp.json",
      "action": "applied"
    }
  ],
  "skill_results": [
    {
      "harness_id": "orca",
      "harness_name": "Orca",
      "scope": "project",
      "target_path": "/Users/dev/orca/workspaces/mcp-pita/main/.agents/skills/go-review",
      "action": "applied"
    }
  ],
  "blocked_skills": []
}
```
- Returns `400 Bad Request` on invalid JSON or empty `workspace`, and `422 Unprocessable Entity` if the workspace is remote (`!is_local`), missing/ambiguous, or any requested harness does not support `project` scope.

---

### Peers, Network Sync & Audit Log

#### `GET /api/v1/peers`
Lists configured remote sync peers (`api_token` is never returned; `has_token` boolean indicates whether a token is saved).

**Response (`200 OK`)**: `{"peers": [...], "items": [...]}`

#### `POST /api/v1/peers`
Registers a new sync peer (`http://` or `https://`). Returns `201 Created` with `SyncPeer`, or `409 Conflict` if name or URL already exists.

**Request Body**:
```json
{
  "name": "alice-mac",
  "url": "http://192.168.1.42:8420",
  "api_token": "optional-bearer-token",
  "auto_sync": true
}
```

#### `DELETE /api/v1/peers/{id}`
Removes a peer by `id` or `name` (`200 OK`: `{"deleted": true, "id": "..."}`, or `404 Not Found`).

#### `POST /api/v1/peers/{id}/sync`
Pulls and zero-trust validates the catalogue bundle (MCPs, Skills, Roles, Memories) from the saved peer identified by `id` or `name`, recomputes local embeddings (`PullFromSavedPeerWithEmbedder`), updates `last_sync_at` and `last_status`, and returns `200 OK` with `models.SyncResult` (or `502 Bad Gateway` with `{"error": "...", "result": ...}` if unreachable).

#### `POST /api/v1/network/pull`
One-off zero-trust pull from an arbitrary peer URL without saving the peer (`PullFromPeerWithEmbedder`).

**Request Body**:
```json
{
  "url": "http://192.168.1.42:8420",
  "api_token": "optional-bearer-token"
}
```

**Response (`200 OK`)**: `models.SyncResult`:
```json
{
  "peer_url": "http://192.168.1.42:8420",
  "mcps_added": 2,
  "mcps_updated": 0,
  "skills_added": 1,
  "skills_updated": 0,
  "roles_added": 1,
  "roles_updated": 0,
  "memories_added": 3,
  "memories_updated": 0,
  "skills_rejected": [
    {
      "slug": "disguised-evil",
      "reason": "FAIL (risk 100/100): 1 critical across 30 rules [rules: EXFIL_CRED_SSH]",
      "risk_score": 100,
      "status": "fail"
    }
  ],
  "synced_at": "2026-12-10T11:02:00Z"
}
```

#### `GET /api/v1/network/info`
Returns local node identity (`node_name`, `node_id`), bound address, reachable share URLs (`network.LocalShareURLs`), LAN discovery & mesh auto-sync configuration, live discovered peer count, optional `lan_reachable`/`lan_warning` diagnostic from the startup self-probe, whether `--token` is enforced, and a ready-to-run `cli_command`.

**Response (`200 OK`)**:
```json
{
  "node_name": "dev-mac",
  "node_id": "a1b2c3d4e5f60708",
  "bind_addr": "0.0.0.0:8420",
  "share_urls": ["http://localhost:8420", "http://192.168.1.42:8420"],
  "token_required": true,
  "discovery_enabled": true,
  "discovery_port": 8421,
  "mdns_enabled": true,
  "auto_sync": true,
  "sync_interval_sec": 60,
  "discovered_peer_count": 1,
  "lan_reachable": true,
  "cli_command": "mcp-pita sync pull http://localhost:8420"
}
```

#### `GET /api/v1/network/discover`
Returns the current `models.MeshStatus` and live LAN peers discovered via UDP multicast/broadcast and mDNS, annotated with `saved_peer` flags.
- **Query Parameters**:
  - `probe` *(optional `bool`)* — When truthy, actively broadcasts a LAN discovery probe before returning peers.
  - `timeout_ms` *(optional `int`)* — Probe wait window in milliseconds (`100..5000`, default `1500`).

#### `POST /api/v1/network/mesh/sync`
Runs an immediate conflict-safe, zero-trust synchronization pass (`AutoSyncManager.SyncNow` with `PreserveNewer: true`) across all discovered LAN peers and saved `auto_sync` peers.
- **Optional Request Body**: `{"api_token": "optional-bearer-override"}`
- **Response (`200 OK`)**: `models.MeshSyncResult` (`synced_peers`, `failed_peers`, `results`, `synced_at`).

#### `POST /api/v1/network/share-all`
Marks existing safe/validated items in the local catalogue as `shareable: true` and immediately broadcasts updated catalogue counts to LAN peers (if any items changed). Never marks unvalidated MCPs, `fail`/`pending` skills or plugins, or expired memories as shareable.
- **Optional Request Body**: `{"mcps": true, "skills": true, "plugins": true, "roles": true, "memories": false}` *(all optional; `mcps`, `skills`, `plugins`, and `roles` default to `true`, while `memories` defaults to `false`)*.
- **Response (`200 OK`)**: `{"mcps_updated", "skills_updated", "plugins_updated", "roles_updated", "memories_updated", "total_updated", "mcps_skipped", "skills_skipped", "plugins_skipped", "memories_skipped", "shareable_mcps", "shareable_skills", "shareable_plugins", "shareable_roles", "shareable_memories"}`.

#### `GET /api/v1/audit`
Returns append-only audit log entries newest-first (`?limit=100` by default).

**Response (`200 OK`)**: `{"entries": [...], "items": [...]}`

---

## 2. Peer Sharing API (`/share/v1/*`)

When `ShareToken` (`--token`) is configured on the server, all `/share/v1/*` routes require `Authorization: Bearer <token>` verified via constant-time comparison (`crypto/subtle.ConstantTimeCompare`), returning `401 Unauthorized` with `WWW-Authenticate: Bearer` on failure.

Every `/share/v1/*` endpoint builds from `network.BuildShareBundle`, guaranteeing:
- Only `shareable == true && validated == true` MCP servers are included, and **all** secrets are redacted via `RedactMCPForSharing`.
- Only `shareable == true && (validation_status == "pass" || validation_status == "warn")` skills and Antigravity plugins are included (`fail` and `pending` entries are never exposed), with `sha256` populated and bundled plugin MCP credentials redacted.
- Only `shareable == true` roles and `shareable == true` non-expired memories are included.

| Method & Path | Description | Response Shape |
|---|---|---|
| `GET /share/v1/manifest` | Node summary and shareable counts | `{"version", "node_name", "node_id", "generated_at", "mcp_count", "skill_count", "plugin_count", "role_count", "memory_count", "token_required"}` |
| `GET /share/v1/catalogue` | Full portable peer sync bundle (`CatalogueBundle`) | `{"version", "node_name", "generated_at", "mcp_servers": [...], "skills": [...], "plugins": [...], "roles": [...], "memories": [...]}` |
| `GET /share/v1/mcps` | Shareable, validated, secret-redacted MCPs only | `{"mcps": [...]}` |
| `GET /share/v1/skills` | Shareable, non-fail/non-pending skills only | `{"skills": [...]}` |
| `GET /share/v1/plugins` | Shareable, non-fail/non-pending, secret-redacted Antigravity plugins | `{"plugins": [...]}` |

---

## 3. Built-In MCP JSON-RPC 2.0 Protocol

Served over:
- **Streamable HTTP**: `POST /mcp` (single JSON-RPC object or array batch up to `128` items; `4 MiB` max body)
- **SSE**: `GET /mcp/sse` or `GET /mcp` (emits `event: endpoint\ndata: /mcp\n\n` + `: keepalive` every 15s)
- **HTTP Session Termination**: `DELETE /mcp` (`204 No Content`)
- **Stdio**: `mcp-pita mcp-stdio` (line-delimited JSON-RPC 2.0)

### Core JSON-RPC Methods

| Method | Request Params | Behavior / Result |
|---|---|---|
| `initialize` | `{"protocolVersion": "2025-03-26"}` | Negotiates `"2025-03-26"` or `"2024-11-05"` (default `"2024-11-05"`). Returns `protocolVersion`, `capabilities: {"tools": {}, "resources": {}}`, `serverInfo: {"name": "mcp-pita", "version": "..."}`. |
| `notifications/initialized` (or any `notifications/*` without `id`) | Optional | Returns `202 Accepted` with empty body over HTTP; emits no output over stdio. |
| `ping` | `{}` | Returns `{}`. |
| `tools/list` | `{}` | Returns `{"tools": [...]}` (**22** tools by default, **26** when `--allow-install` is enabled). |
| `tools/call` | `{"name": "...", "arguments": {...}}` | Invokes tool and returns `{"content": [{"type": "text", "text": "..."}], "isError": bool}`. |
| `resources/list` | `{}` | Returns `{"resources": [...]}` (**8** `pita://` JSON resources). |
| `resources/read` | `{"uri": "pita://..."}` | Returns `{"contents": [{"uri": "...", "mimeType": "application/json", "text": "..."}]}`. |

### MCP Resources (`resources/list` & `resources/read` — 8 Resources)

| URI | Name | MIME Type | Description |
|---|---|---|---|
| `pita://catalogue/mcps` | Validated MCP Servers | `application/json` | Validated and secret-redacted MCP server definitions (`RedactMCPForSharing`). |
| `pita://catalogue/skills` | Validated Agent Skills | `application/json` | Validated agent skills (`pass` or `warn` status only; `fail` and `pending` excluded). |
| `pita://plugins` | Antigravity Plugins | `application/json` | Validated, secret-redacted Antigravity plugins (`pass` or `warn` only). |
| `pita://catalogue/roles` | Agent Role Personas | `application/json` | Configured agent role personas and recommended skills/MCPs. |
| `pita://memory/global` | Global Agent Memories | `application/json` | Non-expired global-scope memories shared across projects. |
| `pita://bootstrap` | Default Project Bootstrap Context | `application/json` | Curated `BootstrapContext` (memories, relations, roles, validated skills, validated plugins, and redacted MCPs) for the server's default project directory. |
| `pita://harnesses` | Supported Coding Harnesses | `application/json` | All 13 `models.HarnessInfo` entries with paths and detection states. |
| `pita://orca/workspaces` | Orca Projects & Workspaces | `application/json` | Discovered Orca projects, repositories, local/remote workspaces, and configured MCPs/skills. |

### MCP Tools (`tools/list` & `tools/call` — 26 Tools)

#### 1. `search_validated_mcps`
Search validated MCP servers with secret values automatically redacted (`${KEY_NAME}`).
- **Input Schema**:
  ```json
  {
    "type": "object",
    "properties": {
      "query": { "type": "string", "description": "Substring filter on slug, name, or description." },
      "tag": { "type": "string", "description": "Filter by tag." },
      "transport": { "type": "string", "enum": ["stdio", "http", "sse"], "description": "Filter by transport." }
    }
  }
  ```

#### 2. `get_mcp_config`
Fetch a single validated MCP server (secret-redacted; refuses unvalidated servers), optionally rendered into a target harness's native config snippet (`json` or `toml`).
- **Input Schema**:
  ```json
  {
    "type": "object",
    "required": ["slug"],
    "properties": {
      "slug": { "type": "string", "description": "MCP server slug." },
      "harness": { "type": "string", "description": "Optional target harness ID for config snippet rendering." }
    }
  }
  ```

#### 3. `search_validated_skills`
Search validated skills (`pass` or `warn` only; `fail` and `pending` skills are never returned).
- **Input Schema**:
  ```json
  {
    "type": "object",
    "properties": {
      "query": { "type": "string", "description": "Substring filter on slug, name, or description." },
      "tag": { "type": "string", "description": "Filter by tag." }
    }
  }
  ```

#### 4. `get_validated_skill`
Retrieve a validated skill's full `SKILL.md` content, auxiliary `files`, `sha256` digest, and `validation` report. Refuses `fail` or `pending` skills with `isError: true`.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "required": ["slug"],
    "properties": {
      "slug": { "type": "string", "description": "Skill slug." }
    }
  }
  ```

#### 5. `validate_skill_content`
Run the 30-rule static security & data-harvesting scanner on candidate `SKILL.md` content and auxiliary files (with optional Ghostty PTY agent review).
- **Input Schema**:
  ```json
  {
    "type": "object",
    "properties": {
      "slug": { "type": "string", "description": "Skill slug." },
      "name": { "type": "string", "description": "Skill display name." },
      "content": { "type": "string", "description": "SKILL.md content." },
      "files": {
        "type": "object",
        "additionalProperties": { "type": "string" },
        "description": "Optional map of relative auxiliary file paths to contents."
      },
      "agent_scan": {
        "type": "boolean",
        "description": "Optional: when true and an agent scanner is configured, also run isolated PTY agent scanning."
      }
    }
  }
  ```

#### 6. `list_supported_harnesses`
List all 13 supported AI coding harnesses (including `orca`) and their config/skills paths and detection state.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "properties": {
      "project_dir": { "type": "string", "description": "Optional project directory for project-level path/marker checks." }
    }
  }
  ```

#### 7. `detect_project_harnesses`
Detect which AI coding harnesses are configured in a project directory (falling back to the server's default `--project` directory or `"."`).
- **Input Schema**:
  ```json
  {
    "type": "object",
    "properties": {
      "project_dir": { "type": "string", "description": "Project directory to scan (defaults to server default project dir or '.')." }
    }
  }
  ```

#### 8. `discover_capabilities`
Semantic discovery across validated MCP servers, validated skills (`pass`/`warn` only), roles, and non-expired memories.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "required": ["query"],
    "properties": {
      "query": { "type": "string", "description": "Natural-language search query." },
      "types": {
        "type": "array",
        "items": { "type": "string", "enum": ["mcp", "skill", "role", "memory"] },
        "description": "Optional item types to search (defaults to all types)."
      },
      "limit": { "type": "integer", "description": "Maximum results per type (default 8)." }
    }
  }
  ```

#### 9. `search_roles`
Search agent role personas by query (lexical and semantic when embedded) and/or tag.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "properties": {
      "query": { "type": "string", "description": "Search text for role name, capabilities, prompt, or semantic similarity." },
      "tag": { "type": "string", "description": "Filter by tag." }
    }
  }
  ```

#### 10. `get_role`
Retrieve an agent role persona by slug along with its linked knowledge graph relations (`{"role": ..., "relations": [...]}`).
- **Input Schema**:
  ```json
  {
    "type": "object",
    "required": ["slug"],
    "properties": {
      "slug": { "type": "string", "description": "Role slug." }
    }
  }
  ```

#### 11. `memory_store`
Persist or update an agent memory record with automatic semantic embedding and `memory_store` audit logging.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "required": ["title", "content"],
    "properties": {
      "slug": { "type": "string", "description": "Optional slug (normalized from title if omitted)." },
      "title": { "type": "string", "description": "Short memory title." },
      "content": { "type": "string", "description": "Detailed memory content." },
      "summary": { "type": "string", "description": "Optional concise summary." },
      "kind": { "type": "string", "enum": ["fact", "decision", "preference", "architecture", "convention", "gotcha", "context", "session"], "description": "Memory classification." },
      "scope": { "type": "string", "enum": ["global", "project", "role", "session"], "description": "Visibility scope." },
      "project_path": { "type": "string", "description": "Project path for project/session-scoped memories." },
      "role_slug": { "type": "string", "description": "Associated role slug." },
      "agent_id": { "type": "string", "description": "Originating agent identifier." },
      "tags": { "type": "array", "items": { "type": "string" }, "description": "Categorization tags." },
      "importance": { "type": "number", "description": "Importance weight in [0, 1]." },
      "confidence": { "type": "number", "description": "Confidence score in [0, 1]." },
      "shareable": { "type": "boolean", "description": "Whether this memory can be shared with peers." }
    }
  }
  ```

#### 12. `memory_search`
Search or list agent memories (semantic vector search when `query` is provided) and increment `access_count` on matched records.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "properties": {
      "query": { "type": "string", "description": "Semantic search query (if empty, lists filtered memories)." },
      "kind": { "type": "string", "enum": ["fact", "decision", "preference", "architecture", "convention", "gotcha", "context", "session"], "description": "Filter by memory kind." },
      "scope": { "type": "string", "enum": ["global", "project", "role", "session"], "description": "Filter by memory scope." },
      "project_path": { "type": "string", "description": "Filter by project path." },
      "role_slug": { "type": "string", "description": "Filter by role slug." },
      "tag": { "type": "string", "description": "Filter by tag." },
      "limit": { "type": "integer", "description": "Maximum memories to return (default 10)." }
    }
  }
  ```

#### 13. `memory_link`
Create or update a directed weighted knowledge graph relation (`RELATE $from -> relates_to -> $to`) between two catalogue or memory items.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "required": ["from_type", "from_slug", "relation", "to_type", "to_slug"],
    "properties": {
      "from_type": { "type": "string", "enum": ["memory", "role", "skill", "mcp"], "description": "Source entity type." },
      "from_slug": { "type": "string", "description": "Source entity slug." },
      "relation": { "type": "string", "description": "Relationship verb (e.g. applies_to, depends_on, recommends)." },
      "to_type": { "type": "string", "enum": ["memory", "role", "skill", "mcp"], "description": "Target entity type." },
      "to_slug": { "type": "string", "description": "Target entity slug." },
      "weight": { "type": "number", "description": "Edge weight (default 1.0)." },
      "note": { "type": "string", "description": "Optional relationship note." }
    }
  }
  ```

#### 14. `memory_delete`
Delete a stored memory record by slug and record a `memory_delete` audit entry.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "required": ["slug"],
    "properties": {
      "slug": { "type": "string", "description": "Memory slug." }
    }
  }
  ```

#### 15. `bootstrap_agent_context`
Assemble relevant memories, graph relations, recommended roles, validated skills (`pass`/`warn` only), secret-redacted MCPs, and detected harnesses for an agent session.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "properties": {
      "project_path": { "type": "string", "description": "Target project path (defaults to server default project dir or '.')." },
      "task": { "type": "string", "description": "Task description used for semantic relevance ranking." },
      "role_slug": { "type": "string", "description": "Optional role persona slug." },
      "limit": { "type": "integer", "description": "Maximum items per section (default 10)." }
    }
  }
  ```

#### 16. `import_skill_from_source`
Safely import or preview-scan skills from a GitHub repo/URL, `owner/repo` shorthand, `skills.sh` URL, `npx skills add` command, raw `SKILL.md` URL, or `npm` package without executing `postinstall` scripts or git hooks, with automatic Static + Ghostty PTY Dual Security Scanning.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "required": ["source"],
    "properties": {
      "source": { "type": "string", "description": "GitHub URL/shorthand, skills.sh URL, raw SKILL.md URL, npx skills add command, or npm:<pkg>." },
      "skill_filter": { "type": "string", "description": "Optional skill name/slug filter when source contains multiple skills." },
      "scan_only": { "type": "boolean", "description": "When true, fetch and dual-scan skills without persisting to the catalogue." },
      "skip_agent_scan": { "type": "boolean", "description": "Skip Ghostty PTY agent-harness scan and run static rules only." },
      "agent_scanner": { "type": "string", "description": "Optional preferred agent scanner ID or custom command." },
      "allow_unsafe": { "type": "boolean", "description": "When true, persist FAIL skills as quarantined (shareable=false, deployment-blocked) instead of rejecting." },
      "shareable": { "type": "boolean", "default": true, "description": "Whether imported safe skills can be shared with peers (default true; forced false on FAIL)." },
      "tags": {
        "type": "array",
        "items": { "type": "string" },
        "description": "Additional tags to attach to imported skills."
      }
    }
  }
  ```

#### 17. `discover_orca_workspaces`
Discover Orca projects, repositories, and local/remote workspaces along with detected harnesses, configured MCPs, and installed skills.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "properties": {
      "project_filter": { "type": "string", "description": "Case-insensitive substring filter on project ID or display name." },
      "local_only": { "type": "boolean", "description": "When true, include only local workspaces and repositories." },
      "include_archived": { "type": "boolean", "description": "When true, include archived Orca workspaces." }
    }
  }
  ```

#### 18. `discover_lan_peers`
Discover other `mcp-pita` hosts on the local network via UDP multicast/broadcast (`239.255.74.82:8421`) and mDNS (`_mcp-pita._tcp.local.`), and optionally run a zero-trust mesh sync across discovered LAN peers.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "properties": {
      "probe": { "type": "boolean", "description": "Actively broadcast a discovery probe before reading live peers." },
      "timeout_ms": { "type": "integer", "description": "Probe wait window in milliseconds (100..5000, default 1500)." },
      "sync": { "type": "boolean", "description": "When true, synchronize validated MCPs, pass/warn skills, roles, and memories from discovered peers." }
    }
  }
  ```

#### 19. `install_catalogue_item` *(Only advertised & enabled when `--allow-install` is set)*
Deploy a validated MCP server or validated skill (`pass` or `warn`) to one or more target coding harnesses, recording installations and an `mcp_install` audit entry.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "required": ["item_type", "slug", "scope", "harnesses"],
    "properties": {
      "item_type": { "type": "string", "enum": ["mcp", "skill"], "description": "Catalogue item type ('mcp' or 'skill')." },
      "slug": { "type": "string", "description": "Item slug." },
      "scope": { "type": "string", "enum": ["global", "project"], "description": "Target scope." },
      "harnesses": { "type": "array", "items": { "type": "string" }, "description": "Target harness IDs, 'auto', or 'all'." },
      "project_dir": { "type": "string", "description": "Project directory (required for project scope if server has no default)." }
    }
  }
  ```

#### 20. `configure_orca_workspace` *(Only advertised & enabled when `--allow-install` is set)*
Deploy or remove validated MCP servers and `pass`/`warn` skills inside a local Orca workspace across `.orca/mcp.json`, `.agents/skills`, the workspace agent harness, and detected project harnesses.
- **Input Schema**:
  ```json
  {
    "type": "object",
    "required": ["workspace"],
    "properties": {
      "workspace": { "type": "string", "description": "Orca workspace ID, path, project/workspace, or display name." },
      "mcps": {
        "type": "array",
        "items": { "type": "string" },
        "description": "Validated MCP server slugs to apply."
      },
      "skills": {
        "type": "array",
        "items": { "type": "string" },
        "description": "Validated skill slugs to apply (FAIL skills are strictly blocked)."
      },
      "remove_mcps": {
        "type": "array",
        "items": { "type": "string" },
        "description": "MCP server slugs to remove from target workspace harnesses."
      },
      "remove_skills": {
        "type": "array",
        "items": { "type": "string" },
        "description": "Skill slugs to remove from target workspace harnesses."
      },
      "harnesses": {
        "type": "array",
        "items": { "type": "string" },
        "description": "Explicit target project-scoped harness IDs (defaults to orca, workspace agent, and detected harnesses)."
      },
      "include_workspace_agent": {
        "type": "boolean",
        "description": "When harnesses is empty, also target the harness matching the workspace's created_with_agent."
      }
    }
  }
  ```

#### 21. `check_mcp_dependencies`
Inspect host OS, architecture, installed package managers (`brew`, `apt`, `dnf`, `pacman`, `winget`, `scoop`, `choco`, `npm`, `uv`, etc.), and required or auto-inferred prerequisites for an MCP server (`{"slug": "<mcp-slug>"}`).

#### 22. `search_antigravity_plugins`
Search validated Antigravity plugins (`pass` or `warn` only; bundled MCP secrets redacted). Supports optional `query` and `tag`.

#### 23. `get_antigravity_plugin`
Fetch a single validated Antigravity plugin bundle by `slug` with bundled MCP secrets redacted.

#### 24. `discover_installed_plugins`
Discover Antigravity plugins installed on disk in global, project, and optional built-in directories (`project_dir`, `include_builtin`).

#### 25. `install_mcp_dependencies` *(Only advertised & enabled when `--allow-install` is set)*
Preview (`dry_run: true`) or execute cross-platform native dependency installation (`slug`, `dry_run`, `names`, `include_optional`).

#### 26. `install_antigravity_plugin` *(Only advertised & enabled when `--allow-install` is set)*
Deploy a validated (`pass`/`warn`) Antigravity plugin bundle (`slug`, `scope`: `"global"|"project"`, `project_dir`) to `~/.gemini/config/plugins` or `<project_dir>/.agents/plugins`.
