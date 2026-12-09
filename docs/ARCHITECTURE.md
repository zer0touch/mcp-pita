# MCP PITA Architecture

MCP PITA is a pure-Go (`CGO_ENABLED=0`), single-binary control plane for managing **Model Context Protocol (MCP)** servers and **Agent Skills** across **12 AI coding harnesses**, backed by SQLite or TursoDB (`libsql`), a static security & data-harvesting scanner, peer-to-peer LAN synchronization, a built-in MCP JSON-RPC 2.0 server, and an embedded Glassmorphic Material Design 3 web UI.

---

## System Overview

```mermaid
flowchart LR
    subgraph Clients["Clients & Entrypoints"]
        CLI["CLI (mcp-pita)"]
        WEB["Embedded Web UI (SPA)"]
        AGENT["AI Coding Agents (HTTP / SSE / Stdio)"]
        PEER["Remote Peer Nodes (/share/v1)"]
    end

    subgraph HTTP["HTTP & Protocol Layer"]
        SRV["REST & Share Server (internal/server)"]
        MCPSRV["MCP JSON-RPC 2.0 Server (internal/mcpserver)"]
        UI["Static Asset Handler (internal/ui)"]
    end

    subgraph Core["Core Domain Services"]
        STORE["Store Layer (internal/store)"]
        VAL["Static Security Scanner (internal/validator)"]
        HAR["Harness Registry & Atomic I/O (internal/harness)"]
        NET["Peer Bundle & Zero-Trust Sync (internal/network)"]
        MOD["Domain Models & Hashing (internal/models)"]
    end

    subgraph Storage["Persistence & Targets"]
        SQL["Local SQLite (~/.mcp-pita/pita.db, WAL)"]
        TURSO["Remote TursoDB (libSQL / HTTPS)"]
        AGENTS["12 Harness Configs & Skills Dirs"]
    end

    CLI --> STORE
    CLI --> VAL
    CLI --> HAR
    CLI --> NET
    CLI --> MCPSRV
    CLI --> SRV

    WEB --> SRV
    AGENT --> MCPSRV
    PEER --> SRV

    SRV --> UI
    SRV --> MCPSRV
    SRV --> STORE
    SRV --> VAL
    SRV --> HAR
    SRV --> NET

    MCPSRV --> STORE
    MCPSRV --> VAL
    MCPSRV --> HAR
    NET --> VAL

    VAL --> MOD
    HAR --> MOD
    NET --> MOD
    STORE --> SQL
    STORE --> TURSO
    HAR --> AGENTS
```

---

## Package Breakdown

| Package | Location | Responsibility |
|---|---|---|
| **`main`** | `cmd/mcp-pita/main.go` | Process entrypoint; traps `SIGINT`/`SIGTERM` and invokes `cli.Run` with stdio streams. |
| **`cli`** | `internal/cli/` | Subcommand parsing, flag/env resolution (`--db`, `--turso-token`, `--project`, `--json`), ASCII/JSON formatting, `serve`, `ui`, and `mcp-stdio` lifecycle. |
| **`server`** | `internal/server/` | Go 1.22 `http.ServeMux` router mounting `/api/v1/*`, Bearer-protected `/share/v1/*`, `/mcp` + `/mcp/sse`, and the embedded UI SPA at `/`, wrapped with CORS, panic recovery, and request logging. |
| **`models`** | `internal/models/models.go` | Core domain structs (`MCPServer`, `Skill`, `ValidationReport`, `Installation`, `SyncPeer`, `AuditEntry`, `HarnessInfo`, `CatalogueBundle`, `SyncResult`, `CatalogueStats`), filter structs, `NormalizeSlug`, and length-prefixed `ComputeSkillSHA256`. |
| **`store`** | `internal/store/store.go` | Dual-driver persistence (`modernc.org/sqlite` & `libsql-client-go`), idempotent schema migration, CRUD, filtering, installation tracking, peer management, and append-only audit log. |
| **`validator`** | `internal/validator/` | Zero-external-dependency static security scanner (`30` skill rules, `32` MCP rules), risk scoring, YAML frontmatter syntax validation, hidden Unicode smuggling detection, and `RedactMCPForSharing`. |
| **`harness`** | `internal/harness/` | Registry of 12 coding harness adapters, `Env` injection, global/project marker detection, JSON/JSONC/TOML non-destructive config editing, atomic skill folder swaps, and reverse scanning. |
| **`mcpserver`** | `internal/mcpserver/server.go` | Model Context Protocol JSON-RPC 2.0 server (`2025-03-26` & `2024-11-05`) over Streamable HTTP, SSE, and line-delimited stdio, exposing 7 (+1 gated) tools and 3 URI resources. |
| **`network`** | `internal/network/sync.go` | Share bundle construction (`BuildShareBundle`), zero-trust peer pulling (`PullFromPeer`, `PullFromSavedPeer`), and active non-loopback IPv4 share URL discovery (`LocalShareURLs`). |
| **`ui`** | `internal/ui/` | Embeds `static/*` (`index.html`, `app.js`, `styles.css`, `icon.png`, `favicon.svg`) via `go:embed` and serves the Glassmorphic Material Design 3 SPA with clean route fallback. |

---

## Database Schema & Driver Routing (`internal/store`)

### Driver Routing (`ResolveLibSQLDSN`)

`store.Open(dsn, authToken)` selects the SQL driver automatically from the DSN:

- **Default Local Path**: When `dsn == ""`, defaults to `~/.mcp-pita/pita.db` and creates `~/.mcp-pita` with mode `0755`.
- **Remote TursoDB / libSQL**: When `dsn` starts with `libsql://`, `https://`, `http://`, or `wss://`, `ResolveLibSQLDSN` routes to the pure-Go `"libsql"` driver (`github.com/tursodatabase/libsql-client-go/libsql`, reported as `"turso/libsql"`). If `authToken` is non-empty and the URL does not already include `authToken`, `auth_token`, or `jwt`, it appends `?authToken=...` via `net/url`, then verifies connectivity with `db.PingContext`.
- **Local SQLite (`modernc.org/sqlite`)**: All other DSNs (file paths, `:memory:`, or `file:...?mode=memory`) use the pure-Go `"sqlite"` driver (`CGO_ENABLED=0`) configured with:
  - `db.SetMaxOpenConns(1)` and `db.SetMaxIdleConns(1)` (serializes writes cleanly without `SQLITE_BUSY` and prevents `:memory:` connection isolation).
  - `PRAGMA foreign_keys = ON;`
  - `PRAGMA busy_timeout = 5000;`
  - `PRAGMA journal_mode = WAL;` (enabled for file-backed databases).

### SQL Schema & Indexes

Migrations execute idempotently during `store.Open`. All timestamps are stored as UTC `RFC3339Nano` strings for seamless SQLite and TursoDB compatibility.

```sql
CREATE TABLE IF NOT EXISTS mcp_servers (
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
);

CREATE TABLE IF NOT EXISTS skills (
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
);

CREATE TABLE IF NOT EXISTS installations (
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
);

CREATE TABLE IF NOT EXISTS peers (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    url TEXT NOT NULL UNIQUE,
    api_token TEXT NOT NULL DEFAULT '',
    auto_sync INTEGER NOT NULL DEFAULT 0,
    last_sync_at TEXT NOT NULL DEFAULT '',
    last_status TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    action TEXT NOT NULL,
    target TEXT NOT NULL,
    details TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_skills_validation_status ON skills(validation_status);
CREATE INDEX IF NOT EXISTS idx_installations_item ON installations(item_type, item_slug);
CREATE INDEX IF NOT EXISTS idx_audit_log_created_at ON audit_log(created_at DESC, id DESC);
```

---

## Atomic Config & Skill Deployment Design (`internal/harness`)

```mermaid
sequenceDiagram
    autonumber
    participant Caller as CLI / REST / MCP Server
    participant Store as Store (SQLite/Turso)
    participant Val as Validator
    participant Reg as Harness Registry
    participant FS as Target Filesystem

    Caller->>Store: GetMCPBySlug / GetSkillBySlug
    Caller->>Val: Verify Validated == true / Status != fail
    Caller->>Reg: ResolveTargets(targets, scope, projectDir)
    loop Each Resolved Adapter
        alt Item is MCP Server
            Reg->>FS: Read existing JSON/JSONC/TOML into map[string]any
            Note over Reg,FS: Strip JSONC comments and trailing commas,<br/>abort cleanly if syntax is invalid
            Reg->>Reg: Transform MCPServer to target schema<br/>(Standard / VSCode / OpenCode / Zed / Codex)
            Reg->>Reg: Merge under rootKey[slug], preserving all other keys
            Reg->>FS: CreateTemp, Write, Chmod, Sync, Close, os.Rename
        else Item is Skill
            Reg->>Reg: Validate slug and every file path against traversal
            Reg->>FS: Stage SKILL.md and auxiliary files in .mcp-pita-skill-*
            Reg->>FS: Backup existing dir (if any) and os.Rename stage to target
        end
        Caller->>Store: RecordInstallation(item_type, slug, harness_id, scope, hash)
    end
    Caller->>Store: AppendAudit(action, target, details)
```

### Key Design Guarantees
1. **Non-Destructive Key Preservation**: Unrelated settings (themes, permissions, model defaults, other MCP servers) are retained verbatim in the decoded `map[string]any` when applying or removing an entry.
2. **JSONC Tolerance**: Config readers strip UTF-8 BOMs, `//` line comments, `/* */` block comments, and trailing commas before `}` or `]` outside string literals so editor settings files (e.g., Zed `settings.json`, VS Code `mcp.json`) parse cleanly.
3. **Crash-Safe Atomic Writes**: Both config files (`writeFileAtomic`) and skill directories (`installSkillDirAtomic`) stage changes inside the destination directory and swap via `os.Rename` (with backup rollback for existing skill directories), ensuring partial writes never corrupt user configs.
4. **Deterministic Skill Digests**: `models.ComputeSkillSHA256` frames `SKILL.md` content and sorted auxiliary file `(key, value)` pairs with explicit byte-length prefixes (`label:len:value\n`) to prevent boundary collisions.

---

## Embedded Web UI Architecture (`internal/ui`)

The web interface is embedded directly into the binary via `//go:embed static/*`:
- **Zero Build Step**: Pure HTML5, CSS3, and modular Vanilla JavaScript (`app.js`, `styles.css`, `index.html`).
- **Design System**: Glassmorphic translucent surfaces (`backdrop-filter`) paired with Material Design 3 tokens (Navigation Rail on desktop, Bottom Navigation Bar on mobile, FAB, filter chips, assist chips, tonal/outlined/filled buttons, dialogs, and snackbar toasts), supporting dark (default) and light themes persisted in `localStorage`.
- **Six Integrated Views**:
  1. **Overview (`dashboard`)**: Skill security posture meter, catalogue/harness/peer/installation KPI cards, recent audit feed, and detected harnesses.
  2. **MCPs (`mcps`)**: Search, transport filtering (`stdio`/`http`/`sse`), create/edit modal, native harness config snippet previewer, and one-click multi-harness deployment.
  3. **Skills Lab (`skills`)**: Search, status filtering (`pass`/`warn`/`fail`), `SKILL.md` + auxiliary script editor, live **Security Pre-Scan** (`POST /api/v1/skills/validate`), detailed finding inspector with remediation guidance, and quarantine enforcement.
  4. **Harnesses (`harnesses`)**: Live status cards for all 12 coding agents, global/project path display, **Scan & Import** modal, and tracked installation table with one-click uninstall.
  5. **Network (`network`)**: Local node share URLs, CLI pull snippet, quick one-off pull, peer management table, and zero-trust sync report modal showing rejected skills.
  6. **Playground (`playground`)**: Interactive JSON-RPC 2.0 tester against `POST /mcp` with presets plus copy-pasteable HTTP and `mcp-stdio` config snippets for Antigravity, Claude Code, Codex, and Cursor.
