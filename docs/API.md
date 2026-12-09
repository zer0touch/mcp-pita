# MCP PITA API & Protocol Reference

MCP PITA serves two HTTP APIs and a built-in Model Context Protocol (MCP) JSON-RPC 2.0 server from the same HTTP multiplexer ([`internal/server`](../internal/server/server.go) and [`internal/mcpserver`](../internal/mcpserver/server.go)):

1. **Management REST API** (`/api/v1/*`) — Used by the embedded Web UI and automation scripts (`8 MiB` max JSON body).
2. **Peer Sharing API** (`/share/v1/*`) — Read-only catalogue distribution endpoints optionally protected by Bearer token authentication.
3. **MCP JSON-RPC 2.0 Server** (`/mcp`, `/mcp/sse`, and `mcp-pita mcp-stdio`) — Agent-facing tool and resource protocol (`4 MiB` max JSON-RPC payload, up to `128` requests per batch).

All endpoints include CORS headers (`Access-Control-Allow-Origin: *`, `Access-Control-Allow-Methods: GET, POST, PUT, DELETE, OPTIONS`, `Access-Control-Allow-Headers: Content-Type, Authorization, Accept`).

---

## 1. Management REST API (`/api/v1/*`)

Errors return JSON with an `"error"` message field:

```json
{
  "error": "descriptive error message"
}
```

### Health & Stats

#### `GET /api/v1/health`
Returns server status, build version, active database driver (`"sqlite"` or `"turso/libsql"`), node name, default project directory, and aggregate catalogue statistics.

**Response (`200 OK`)**:
```json
{
  "status": "ok",
  "version": "0.1.0",
  "driver": "sqlite",
  "node_name": "dev-mac",
  "project_dir": ".",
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
    "total_peers": 2
  }
}
```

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
Creates or updates an MCP server by normalized `slug` (falling back to `name`), runs `validator.ValidateMCP`, and forces `shareable = false` if validation fails (`validated = false`).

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
  "tags": ["docs", "mcp"],
  "shareable": true
}
```

**Response (`201 Created`)**: Full `MCPServer` object including `id`, `validated`, `validation`, `created_at`, `updated_at`.

#### `GET /api/v1/mcps/{slug}`
Fetches a single MCP server (`200 OK` or `404 Not Found`).

#### `PUT /api/v1/mcps/{slug}`
Updates an existing MCP server (`slug` stays locked to the existing record), re-runs `ValidateMCP`, and returns `200 OK` with the updated `MCPServer` (or `404 Not Found`).

#### `DELETE /api/v1/mcps/{slug}`
Deletes an MCP server from the catalogue (`200 OK`: `{"deleted": true, "slug": "..."}`, or `404 Not Found`).

#### `GET /api/v1/mcps/{slug}/snippets`
Renders copy-pasteable configuration snippets for all 12 supported harnesses in their native format (`json` or `toml`) and dialect.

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
  "project_dir": "/path/to/repo"
}
```
- `targets` / `harnesses`: Array of harness IDs, `"auto"`, or `"all"`.
- `scope`: `"global"` or `"project"`.
- `project_dir`: Required for `project` scope unless server was started with a default `--project`.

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

### Agent Skills & Validation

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
Creates or updates a skill, computes `sha256` via `models.ComputeSkillSHA256`, runs `validator.ValidateSkill` (automatically forcing `shareable = false` if `status == "fail"`), stores the skill, and returns `201 Created` with the `Skill` object.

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
  "shareable": true
}
```

#### `POST /api/v1/skills/validate`
Runs a live static security pre-scan (`validator.ValidateSkill`) **without persisting** to the database.

**Request Body**: Same fields as `POST /api/v1/skills` (`content` and optional `slug`, `name`, `files`).

**Response (`200 OK`)**: `models.ValidationReport`:
```json
{
  "status": "pass",
  "risk_score": 0,
  "summary": "PASS (risk 0/100): 0 findings across 30 rules",
  "findings": [],
  "checked_rules": 30,
  "scanned_at": "2026-12-09T11:00:00Z"
}
```

#### `GET /api/v1/skills/{slug}`
Fetches a single skill including `content`, `files`, `sha256`, and `validation` (`200 OK` or `404 Not Found`).

#### `PUT /api/v1/skills/{slug}`
Updates an existing skill (`slug` stays locked), recomputes `sha256`, re-validates, persists, and returns `200 OK` with the updated `Skill`.

#### `DELETE /api/v1/skills/{slug}`
Deletes a skill (`200 OK`: `{"deleted": true, "slug": "..."}`, or `404 Not Found`).

#### `POST /api/v1/skills/{slug}/revalidate`
Recomputes `sha256`, re-runs `validator.ValidateSkill` on the stored skill, saves the updated status/report, and returns `200 OK` with the updated `Skill`.

#### `POST /api/v1/skills/{slug}/apply`
Deploys a validated skill (`pass` or `warn`) to target harnesses. If the skill has `pending` or missing validation, runs `ValidateSkill` first.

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

### Harnesses & Installations

#### `GET /api/v1/harnesses`
Returns metadata, config paths, skills directories, project markers, and global/project detection status for all 12 supported harnesses.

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
Scans target harnesses for existing MCP servers and skills, runs static validation on every discovered item, and optionally imports them into the catalogue (`"import": true`).

**Request Body**:
```json
{
  "targets": ["auto"],
  "harness_id": "",
  "scope": "global",
  "project_dir": ".",
  "import": true
}
```
*(Defaults to `scope: "global"` and `targets: ["auto"]` when omitted; `harness_id` is used if `targets` is empty.)*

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
Pulls and zero-trust validates the catalogue bundle from the saved peer identified by `id` or `name`, updates `last_sync_at` and `last_status`, and returns `200 OK` with `models.SyncResult` (or `502 Bad Gateway` with `{"error": "...", "result": ...}` if unreachable).

#### `POST /api/v1/network/pull`
One-off zero-trust pull from an arbitrary peer URL without saving the peer.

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
  "skills_rejected": [
    {
      "slug": "disguised-evil",
      "reason": "FAIL (risk 100/100): 1 critical across 30 rules [rules: EXFIL_CRED_SSH]",
      "risk_score": 100,
      "status": "fail"
    }
  ],
  "synced_at": "2026-12-09T11:02:00Z"
}
```

#### `GET /api/v1/network/info`
Returns local node identity, bound address, reachable share URLs (`network.LocalShareURLs`), whether `--token` is enforced, and a ready-to-run `cli_command`.

**Response (`200 OK`)**:
```json
{
  "node_name": "dev-mac",
  "bind_addr": "0.0.0.0:8420",
  "share_urls": ["http://localhost:8420", "http://192.168.1.42:8420"],
  "token_required": true,
  "cli_command": "mcp-pita sync pull http://localhost:8420"
}
```

#### `GET /api/v1/audit`
Returns append-only audit log entries newest-first (`?limit=100` by default).

**Response (`200 OK`)**: `{"entries": [...], "items": [...]}`

---

## 2. Peer Sharing API (`/share/v1/*`)

When `ShareToken` (`--token`) is configured on the server, all `/share/v1/*` routes require `Authorization: Bearer <token>` verified via constant-time comparison (`crypto/subtle.ConstantTimeCompare`), returning `401 Unauthorized` with `WWW-Authenticate: Bearer` on failure.

Every `/share/v1/*` endpoint builds from `network.BuildShareBundle`, guaranteeing:
- Only `shareable == true && validated == true` MCP servers are included, and **all** secrets are redacted via `RedactMCPForSharing`.
- Only `shareable == true && (validation_status == "pass" || validation_status == "warn")` skills are included (`fail` and `pending` skills are never exposed), with `sha256` populated.

| Method & Path | Description | Response Shape |
|---|---|---|
| `GET /share/v1/manifest` | Node summary and shareable counts | `{"version", "node_name", "generated_at", "mcp_count", "skill_count", "token_required"}` |
| `GET /share/v1/catalogue` | Full portable peer sync bundle (`CatalogueBundle`) | `{"version", "node_name", "generated_at", "mcp_servers": [...], "skills": [...]}` |
| `GET /share/v1/mcps` | Shareable, validated, secret-redacted MCPs only | `{"mcps": [...]}` |
| `GET /share/v1/skills` | Shareable, non-fail/non-pending skills only | `{"skills": [...]}` |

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
| `tools/list` | `{}` | Returns `{"tools": [...]}` (7 tools by default, 8 when `--allow-install` is enabled). |
| `tools/call` | `{"name": "...", "arguments": {...}}` | Invokes tool and returns `{"content": [{"type": "text", "text": "..."}], "isError": bool}`. |
| `resources/list` | `{}` | Returns `{"resources": [...]}` (3 `pita://` JSON resources). |
| `resources/read` | `{"uri": "pita://..."}` | Returns `{"contents": [{"uri": "...", "mimeType": "application/json", "text": "..."}]}`. |

### MCP Resources (`resources/list` & `resources/read`)

| URI | Name | MIME Type | Description |
|---|---|---|---|
| `pita://catalogue/mcps` | Validated MCP Servers | `application/json` | Validated MCP server definitions with all secrets redacted via `RedactMCPForSharing`. |
| `pita://catalogue/skills` | Validated Agent Skills | `application/json` | Validated agent skills (`pass` or `warn` status only; `fail` and `pending` excluded). |
| `pita://harnesses` | Supported Coding Harnesses | `application/json` | All 12 `models.HarnessInfo` entries with paths and detection states. |

### MCP Tools (`tools/list` & `tools/call`)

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
Run the 30-rule static security & data-harvesting scanner on candidate `SKILL.md` content and auxiliary files.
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
      }
    }
  }
  ```

#### 6. `list_supported_harnesses`
List all 12 supported AI coding harnesses and their config/skills paths and detection state.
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

#### 8. `install_catalogue_item` *(Only advertised & enabled when `--allow-install` is set)*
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
