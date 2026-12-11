# MCP PITA Architecture

MCP PITA v3 is a Go 1.26+ (`CGO_ENABLED=1`) single-binary control plane for managing **Model Context Protocol (MCP)** servers, **Agent Skills**, **Role Personas**, **Agent Memories / Knowledge Graphs**, and **Orca Workspaces** across **13 AI coding harnesses**. It embeds **SurrealDB v3** (`libsurrealdb_c.a`) for multi-model document, graph (`RELATE`), and 384-dim `HNSW` vector persistence, embeds **`libghostty-vt`** for sandboxed PTY agent-assisted skill scanning, imports skills safely from GitHub/`skills.sh`/`npx` without executing arbitrary code, discovers and provisions Orca workspaces, runs peer-to-peer LAN synchronization with local re-embedding, serves a built-in **MCP JSON-RPC 2.0 server** (`7` resources, up to `20` tools), and embeds a **9-view Glassmorphic Material Design 3 web UI**.

---

## System Overview

```mermaid
flowchart LR
    subgraph Clients["Clients and Entrypoints"]
        CLI["CLI (mcp-pita)"]
        WEB["Embedded Web UI<br/>(9-View M3 Glass SPA)"]
        AGENT["AI Coding Agents<br/>(HTTP, SSE, Stdio)"]
        PEER["Remote Peer Nodes<br/>(Peer Sync API)"]
    end

    subgraph HTTP["HTTP and Protocol Layer"]
        SRV["REST and Share Server<br/>(internal/server)"]
        MCPSRV["MCP JSON-RPC 2.0 Server<br/>(internal/mcpserver)"]
        UI["Static Asset Handler<br/>(internal/ui)"]
    end

    subgraph Core["Core Domain Services"]
        STORE["SurrealDB Store and Graph<br/>(internal/store)"]
        EMB["Vector Embeddings<br/>(internal/embeddings)"]
        VAL["Static Security Scanner<br/>(internal/validator)"]
        ASCAN["Agent Harness Scanner<br/>(internal/agentscan)"]
        TERM["Ghostty VT PTY Runner<br/>(internal/terminal)"]
        IMP["Zero-RCE Skill Importer<br/>(internal/skillimport)"]
        ORCA["Orca Discovery and Config<br/>(internal/orca)"]
        HAR["13-Harness Registry and Atomic I/O<br/>(internal/harness)"]
        NET["LAN Discovery and Mesh Sync<br/>(internal/network)"]
        MOD["Domain Models and Hashing<br/>(internal/models)"]
    end

    subgraph Storage["Persistence, Native Libs and Targets"]
        DB[("Embedded SurrealDB v3<br/>(SurrealKV, In-Memory, or Remote)")]
        GHOSTTY["libghostty-vt Static Lib<br/>(120x40 PTY and HTML Snapshot)"]
        AGENTS["13 Harness Configs and Skills Dirs"]
        CLIS["Local Agent CLIs<br/>(agy, claude, codex, opencode, cursor-agent)"]
        ORCAENV["Orca CLI and ~/orca Workspaces"]
    end

    CLI --> STORE
    CLI --> EMB
    CLI --> VAL
    CLI --> ASCAN
    CLI --> IMP
    CLI --> ORCA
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
    SRV --> EMB
    SRV --> VAL
    SRV --> ASCAN
    SRV --> IMP
    SRV --> ORCA
    SRV --> HAR
    SRV --> NET

    MCPSRV --> STORE
    MCPSRV --> EMB
    MCPSRV --> VAL
    MCPSRV --> ASCAN
    MCPSRV --> IMP
    MCPSRV --> ORCA
    MCPSRV --> HAR

    IMP --> VAL
    IMP --> ASCAN
    IMP --> EMB
    IMP --> STORE
    IMP --> MOD

    ORCA --> HAR
    ORCA --> VAL
    ORCA --> STORE
    ORCA --> MOD
    ORCA --> ORCAENV

    ASCAN --> TERM
    ASCAN --> CLIS
    TERM --> GHOSTTY

    NET --> VAL
    NET --> EMB
    STORE --> EMB
    STORE --> DB
    HAR --> AGENTS

    VAL --> MOD
    ASCAN --> MOD
    HAR --> MOD
    NET --> MOD
    EMB --> MOD
```

---

## Package Breakdown

| Package | Location | Responsibility |
|---|---|---|
| **`main`** | `cmd/mcp-pita/main.go` | Process entrypoint; traps `SIGINT`/`SIGTERM` and invokes `cli.Run` with stdio streams. |
| **`cli`** | `internal/cli/` | Subcommand parsing (`mcp`, `skill`, `role`, `memory`, `discover`, `bootstrap`, `scanner`, `harness`, `orca`, `sync`, `serve`, `ui`, `mcp-stdio`), flag/env resolution, ASCII/JSON formatting, and dual scan + import + embedding orchestration. |
| **`server`** | `internal/server/` | `http.ServeMux` router mounting `/api/v1/*` (catalogue, skill import, roles, memories, relations, discover, bootstrap, scanner, Orca discovery/configuration), Bearer-protected `/share/v1/*`, `/mcp` + `/mcp/sse`, and the embedded UI SPA at `/`, wrapped with CORS, panic recovery, and request logging. |
| **`models`** | `internal/models/models.go` | Domain structs (`MCPServer`, `Skill`, `ValidationReport`, `AgentScanResult`, `SkillImportResult`, `OrcaProject`, `OrcaRepo`, `OrcaWorkspace`, `OrcaDiscovery`, `OrcaConfigureRequest`, `OrcaConfigureResult`, `Role`, `Memory`, `MemoryRelation`, `SemanticHit`, `DiscoveryResult`, `BootstrapContext`, `Installation`, `SyncPeer`, `DiscoveredPeer`, `MeshStatus`, `MeshSyncResult`, `AuditEntry`, `HarnessInfo`, `CatalogueBundle`, `SyncResult`, `CatalogueStats`), enums, filters, `NormalizeSlug`, and length-prefixed `ComputeSkillSHA256`. |
| **`store`** | `internal/store/` | Embedded & Remote SurrealDB v3 persistence (`schema.go`, `store.go`, `knowledge.go`), idempotent SurrealQL DDL, `HNSW` 384-dim cosine vector indexes, `RELATE` knowledge graph edges, semantic discovery, context bootstrapping, and transactional monotonic audit logging. |
| **`embeddings`** | `internal/embeddings/` | Pure-Go `Embedder` interface (`384`-dim default), deterministic `LocalEmbedder` (`mcp-pita-hash-384-v1`), HTTP adapters for `OllamaEmbedder`, `OpenAIEmbedder`, and `GeminiEmbedder`, `Normalize`, `CosineSimilarity`, and `TextFor*` builders. |
| **`validator`** | `internal/validator/` | Zero-external-dependency static security scanner (`30` skill rules, `32` MCP rules), risk scoring, YAML frontmatter syntax validation, hidden Unicode smuggling detection, and `RedactMCPForSharing`. |
| **`terminal`** | `internal/terminal/` | CGO bindings over `libghostty-vt` (`go.mitchellh.com/libghostty`) and `creack/pty`, managing `120x40` PTY execution, async DSR/DA terminal replies, `SIGTERM`->`SIGKILL` teardown, and plain/HTML/VT screen snapshots. |
| **`agentscan`** | `internal/agentscan/` | Automatic local coding-agent CLI detection (`agy`, `claude`, `codex`, `opencode`, `cursor-agent`, or `MCP_PITA_AGENT_SCANNER_CMD`), sandboxed temp-dir execution, nonce-isolated anti-prompt-injection framing, JSON verdict extraction, and `MergeValidation`. |
| **`skillimport`** | `internal/skillimport/` | Safe external skill importer: pure-Go quote-aware `ParseSource` (GitHub URLs/shorthands, `skills.sh`, raw URLs, `npx skills add`, `npm` packages), hookless non-interactive `git clone`, zero-`postinstall` `archive/tar` npm tarball unpacking with tar-slip/symlink/size guards, YAML frontmatter discovery, and mandatory Dual Security Scan before persistence. |
| **`orca`** | `internal/orca/` | Orca project, repository, and workspace discovery (`orca ... --json` CLI + `~/orca` filesystem merge + workspace capability inspection) and local workspace provisioning (`ConfigureWorkspace` targeting `orca`, mapped `created_with_agent`, and project-detected harnesses). |
| **`harness`** | `internal/harness/` | Registry of 13 coding harness adapters (including `orca`), `Env` injection, global/project marker detection, JSON/JSONC/TOML non-destructive config editing, atomic skill folder swaps, and reverse scanning. |
| **`mcpserver`** | `internal/mcpserver/server.go` | Model Context Protocol JSON-RPC 2.0 server (`2025-03-26` & `2024-11-05`) over Streamable HTTP, SSE, and line-delimited stdio, exposing tools (`18`/`20` gated by `--allow-install`, including `discover_lan_peers`) and 7 `pita://` resources. |
| **`network`** | `internal/network/` | Address normalization & IPv4/TCP listener helpers (`addr.go`, `sockopt_*.go`), UDP multicast/broadcast & mDNS `_mcp-pita._tcp.local.` LAN discovery (`discovery.go`, `mdns.go`), background conflict-safe mesh auto-sync (`autosync.go`), share bundle construction (`BuildShareBundle`), zero-trust peer pulling (`PullFromPeerWithOptions`), and active IPv4 URL discovery (`LocalShareURLs`). |
| **`ui`** | `internal/ui/` | Embeds `static/*` (`index.html`, `app.js`, `styles.css`, `icon.png`, `favicon.svg`) via `go:embed` and serves the 9-view Glassmorphic Material Design 3 SPA with clean route fallback. |

---

## Native Build & CGO Architecture (`Makefile`)

MCP PITA v2 compiles with `CGO_ENABLED=1` and links two statically built native libraries produced inside `build/` via `make native-libs`:

| Native Library | Source & Toolchain | Build Artifact & Link Flags |
|---|---|---|
| **`libghostty-vt`** | `https://github.com/ghostty-org/ghostty.git` pinned at `45b9942a498931ac9cb2bc638f1e0608fce4d6a6`, built with **Zig 0.17.1** (`zig build -Demit-lib-vt -Demit-xcframework=false -Doptimize=ReleaseFast`, plus `-Dtarget=aarch64-macos` / `x86_64-macos` for Apple Silicon / Intel targets) | `build/ghostty/zig-out/lib/libghostty-vt.a` (and `build/ghostty-darwin-{arm64,amd64}/lib/libghostty-vt.a`) resolved via `PKG_CONFIG_PATH` |
| **`libsurrealdb_c.a`** | `https://github.com/surrealdb/surrealdb.c.git`, built with **Rust / Cargo** (`cargo build --release`, plus `--target aarch64-apple-darwin` / `x86_64-apple-darwin` for Apple Silicon / Intel targets) | `build/surreal-static/{host,darwin-arm64,darwin-amd64}/libsurrealdb_c.a` & `build/surrealdb.c/include/surrealdb.h` (linked statically via `CGO_LDFLAGS`, plus `-framework Security -framework SystemConfiguration -framework IOKit -lobjc` on macOS) |

For macOS distribution, `make build-darwin-arm64` produces `bin/mcp-pita-darwin-arm64` (Apple Silicon), `make build-darwin-amd64` produces `bin/mcp-pita-darwin-amd64`, and `make build-darwin-universal` combines both slices via `lipo` into `bin/mcp-pita-darwin-universal`.

---

## Embedded SurrealDB v3 & Graph Schema (`internal/store`)

### Driver Routing (`ResolveSurrealDSN`)

`store.Open(dsn, authToken)` selects the embedded or remote SurrealDB v3 endpoint automatically from the DSN and activates namespace `mcp_pita` and database `catalogue`:

- **Default Local SurrealKV**: When `dsn == ""`, resolves to `surrealkv://~/.mcp-pita/surreal.db` (creating `~/.mcp-pita` with mode `0755`), reported as `"surrealdb/surrealkv"`.
- **In-Memory Engine**: `":memory:"`, `"mem://"`, or DSNs containing `mode=memory` resolve to `"mem://"`, reported as `"surrealdb/mem"`.
- **Explicit Local Paths & Schemes**: `surrealkv://...`, `rocksdb://...`, `file://...`, or bare filesystem paths (converted to `surrealkv://<absPath>`) run embedded locally and report `"surrealdb/surrealkv"`.
- **Remote SurrealDB**: `http://`, `https://`, `ws://`, or `wss://` endpoints connect remotely (`"surrealdb/remote"`). When `authToken` is non-empty, `openAndInitSurreal` executes `AUTHENTICATE $token`.
- **Handle Pooling & Concurrency**: `dbHandle` guards reads (`RLock`) and writes/migrations (`Lock`). For `surrealkv://` paths, an in-process `kvRegistry` keyed by canonical symlink-resolved directory reuses the open handle cleanly across repeated `Open`/`Close`/`Open` cycles within a single process while `surrealdb.c` holds the underlying KV `LOCK` file descriptor.

### SurrealQL v3 Schema, `HNSW` Vector Indexes & `RELATE` Edges

Migrations execute idempotently during `store.OpenContext` (`migrateDriver` in [`internal/store/schema.go`](../internal/store/schema.go)). Catalogue entities use deterministic record IDs (`<table>:<slug>`) to preserve `uid` (`models.*.ID`) and `created_at` across upserts, while `embedding` stores `384`-dim `F32` vectors (`embedding_alt` stores vectors when an external provider supplies non-384 dimensions):

```sql
DEFINE TABLE IF NOT EXISTS mcp_server SCHEMALESS;
DEFINE FIELD IF NOT EXISTS uid ON mcp_server TYPE string;
DEFINE FIELD IF NOT EXISTS slug ON mcp_server TYPE string;
DEFINE FIELD IF NOT EXISTS embedding ON mcp_server TYPE option<array<float>>;
DEFINE INDEX IF NOT EXISTS idx_mcp_slug ON mcp_server FIELDS slug UNIQUE;
DEFINE INDEX IF NOT EXISTS idx_mcp_embedding ON mcp_server FIELDS embedding HNSW DIMENSION 384 DIST COSINE TYPE F32;

DEFINE TABLE IF NOT EXISTS skill SCHEMALESS;
DEFINE FIELD IF NOT EXISTS uid ON skill TYPE string;
DEFINE FIELD IF NOT EXISTS slug ON skill TYPE string;
DEFINE FIELD IF NOT EXISTS validation_status ON skill TYPE string;
DEFINE FIELD IF NOT EXISTS embedding ON skill TYPE option<array<float>>;
DEFINE INDEX IF NOT EXISTS idx_skill_slug ON skill FIELDS slug UNIQUE;
DEFINE INDEX IF NOT EXISTS idx_skill_status ON skill FIELDS validation_status;
DEFINE INDEX IF NOT EXISTS idx_skill_embedding ON skill FIELDS embedding HNSW DIMENSION 384 DIST COSINE TYPE F32;

DEFINE TABLE IF NOT EXISTS role SCHEMALESS;
DEFINE FIELD IF NOT EXISTS uid ON role TYPE string;
DEFINE FIELD IF NOT EXISTS slug ON role TYPE string;
DEFINE FIELD IF NOT EXISTS embedding ON role TYPE option<array<float>>;
DEFINE INDEX IF NOT EXISTS idx_role_slug ON role FIELDS slug UNIQUE;
DEFINE INDEX IF NOT EXISTS idx_role_embedding ON role FIELDS embedding HNSW DIMENSION 384 DIST COSINE TYPE F32;

DEFINE TABLE IF NOT EXISTS memory SCHEMALESS;
DEFINE FIELD IF NOT EXISTS uid ON memory TYPE string;
DEFINE FIELD IF NOT EXISTS slug ON memory TYPE string;
DEFINE FIELD IF NOT EXISTS kind ON memory TYPE string;
DEFINE FIELD IF NOT EXISTS scope ON memory TYPE string;
DEFINE FIELD IF NOT EXISTS project_path ON memory TYPE string;
DEFINE FIELD IF NOT EXISTS role_slug ON memory TYPE string;
DEFINE FIELD IF NOT EXISTS embedding ON memory TYPE option<array<float>>;
DEFINE INDEX IF NOT EXISTS idx_memory_slug ON memory FIELDS slug UNIQUE;
DEFINE INDEX IF NOT EXISTS idx_memory_scope_proj ON memory FIELDS scope, project_path;
DEFINE INDEX IF NOT EXISTS idx_memory_role ON memory FIELDS role_slug;
DEFINE INDEX IF NOT EXISTS idx_memory_embedding ON memory FIELDS embedding HNSW DIMENSION 384 DIST COSINE TYPE F32;

DEFINE TABLE IF NOT EXISTS relates_to TYPE RELATION;
DEFINE FIELD IF NOT EXISTS uid ON relates_to TYPE string;
DEFINE FIELD IF NOT EXISTS from_type ON relates_to TYPE string;
DEFINE FIELD IF NOT EXISTS from_slug ON relates_to TYPE string;
DEFINE FIELD IF NOT EXISTS relation ON relates_to TYPE string;
DEFINE FIELD IF NOT EXISTS to_type ON relates_to TYPE string;
DEFINE FIELD IF NOT EXISTS to_slug ON relates_to TYPE string;
DEFINE FIELD IF NOT EXISTS weight ON relates_to TYPE float;
DEFINE INDEX IF NOT EXISTS idx_relates_uid ON relates_to FIELDS uid UNIQUE;
DEFINE INDEX IF NOT EXISTS idx_relates_from ON relates_to FIELDS from_type, from_slug;
DEFINE INDEX IF NOT EXISTS idx_relates_to ON relates_to FIELDS to_type, to_slug;

DEFINE TABLE IF NOT EXISTS installation SCHEMALESS;
DEFINE FIELD IF NOT EXISTS uid ON installation TYPE string;
DEFINE FIELD IF NOT EXISTS item_type ON installation TYPE string;
DEFINE FIELD IF NOT EXISTS item_slug ON installation TYPE string;
DEFINE FIELD IF NOT EXISTS harness_id ON installation TYPE string;
DEFINE FIELD IF NOT EXISTS scope ON installation TYPE string;
DEFINE FIELD IF NOT EXISTS project_path ON installation TYPE string;
DEFINE INDEX IF NOT EXISTS idx_install_uid ON installation FIELDS uid UNIQUE;
DEFINE INDEX IF NOT EXISTS idx_install_tuple ON installation FIELDS item_type, item_slug, harness_id, scope, project_path UNIQUE;
DEFINE INDEX IF NOT EXISTS idx_install_item ON installation FIELDS item_type, item_slug;

DEFINE TABLE IF NOT EXISTS peer SCHEMALESS;
DEFINE FIELD IF NOT EXISTS uid ON peer TYPE string;
DEFINE FIELD IF NOT EXISTS name ON peer TYPE string;
DEFINE FIELD IF NOT EXISTS url ON peer TYPE string;
DEFINE INDEX IF NOT EXISTS idx_peer_uid ON peer FIELDS uid UNIQUE;
DEFINE INDEX IF NOT EXISTS idx_peer_name ON peer FIELDS name UNIQUE;
DEFINE INDEX IF NOT EXISTS idx_peer_url ON peer FIELDS url UNIQUE;

DEFINE TABLE IF NOT EXISTS audit_meta SCHEMALESS;
DEFINE TABLE IF NOT EXISTS audit_log SCHEMALESS;
DEFINE FIELD IF NOT EXISTS audit_seq ON audit_log TYPE int;
DEFINE INDEX IF NOT EXISTS idx_audit_seq ON audit_log FIELDS audit_seq UNIQUE;
DEFINE INDEX IF NOT EXISTS idx_audit_created_at ON audit_log FIELDS created_at;
```

### Vector Embeddings, Semantic Discovery & Context Bootstrapping (`internal/embeddings`, `internal/store/knowledge.go`)

1. **Embedding Backends (`embeddings.New`)**:
   - `local` (default, `""`, `"auto"`): Zero-dependency deterministic `LocalEmbedder` (`mcp-pita-hash-384-v1`, `384` dims) combining `camelCase`/`snake_case`/`kebab-case`/path tokenization, light English stemming with protected technical terms, developer/AI domain synonym clusters (`auth`, `db`, `sec`, `container`, `git`, `mem`, `role`, `search`, `web`, `ui`, `test`, `fs`, `mcp`, `obs`), dual FNV-1a signed feature hashing over stems, inflected unigrams, synonyms, bigrams, and character 3-4-grams, followed by L2 normalization.
   - `ollama`: Calls `/api/embed` (with `/api/embeddings` 404 fallback; default `http://127.0.0.1:11434`, `nomic-embed-text`).
   - `openai`: Calls `/embeddings` (`OPENAI_API_KEY` fallback; default `https://api.openai.com/v1`, `text-embedding-3-small`).
   - `gemini`: Calls `:batchEmbedContents` / `:embedContent` (`GEMINI_API_KEY` fallback; default `https://generativelanguage.googleapis.com/v1beta`, `text-embedding-004`).
   - External vectors returning a mismatched width are deterministically projected via signed sparse random projection (`projectVector`) and L2-normalized when a target dimension is configured.
2. **Hybrid Semantic Search (`Store.SemanticSearch`)**:
   - Evaluates SurrealQL `vector::similarity::cosine(embedding, $vec)` for `384`-dim embeddings (falling back to `embeddings.CosineSimilarity` for `embedding_alt`), blends capped lexical match boosts (`computeLexicalBoost`), strictly excludes `fail`/`pending` skills and expired memories, and returns ranked `DiscoveryResult` hits across `mcp`, `skill`, `role`, and `memory`.
3. **Blank-Agent Context Bootstrap (`Store.BootstrapContext`)**:
   - Filters non-expired eligible memories (`global`, path-related `project`/`session`, and `role`-matched), scores them by cosine similarity + lexical overlap + project/role/scope/importance boosts, ranks roles (collecting `recommended_skills` and `recommended_mcps`), traverses connected `relates_to` graph edges, and packages validated `pass`/`warn` skills and secret-redacted validated MCPs into `models.BootstrapContext`.

---

## `libghostty-vt` PTY Execution & Dual Skill Scanning (`internal/terminal`, `internal/agentscan`)

When validating or adding a skill, MCP PITA runs both the 30-rule static analyzer and—unless disabled via `--no-agent-scan` / `skip_agent_scan: true`—an isolated agent-harness security review inside a `120x40` pseudo-terminal backed by `libghostty-vt`:

```mermaid
sequenceDiagram
    autonumber
    participant Caller as CLI / REST API / MCP Server
    participant Val as Static Validator (30 rules)
    participant Scan as Agent Scanner (internal/agentscan)
    participant PTY as Sandbox TempDir + creack/pty
    participant VT as Embedded libghostty-vt Session
    participant Agent as Local Agent CLI (or Custom Cmd)

    Caller->>Val: ValidateSkill(skill)
    Val-->>Caller: Static ValidationReport
    Caller->>Scan: ScanSkill(ctx, skill)
    Scan->>Scan: DetectAgents (custom cmd or PATH priority)
    Scan->>Scan: BuildReviewPrompt with 128-bit nonce boundary
    Scan->>PTY: Create empty TempDir and allocate 120x40 PTY
    Scan->>VT: NewSession(120, 40) and attach WritePty callback
    PTY->>Agent: Exec inside TempDir with 60s timeout
    loop Streaming PTY Output
        Agent-->>PTY: Raw ANSI / VT escape stream
        PTY->>VT: VTWrite(bytes)
        VT-->>PTY: Async DSR/DA terminal responses via WritePty
    end
    Agent-->>PTY: Process exit (or SIGTERM then SIGKILL on timeout)
    PTY->>VT: Snapshot PlainText (unwrapped), HTML (palette), and VT
    VT-->>Scan: Return RunResult transcripts and duration
    Scan->>Scan: Parse last fenced or balanced JSON verdict
    Caller->>Scan: MergeValidation(staticReport, agentRes, skill)
```

---

## Atomic Config & Skill Deployment Design (`internal/harness`)

```mermaid
sequenceDiagram
    autonumber
    participant Caller as CLI / REST / MCP Server
    participant Store as Store (SurrealDB v3)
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

## Zero-RCE External Skill Importing (`internal/skillimport`)

`skillimport.Importer.Import` safely ingests skills from GitHub repositories, `/tree/<ref>/<subpath>`, `/blob/<ref>/<path>`, `raw.githubusercontent.com`, `skills.sh`, `npx skills add`, and `npm` packages without executing shell pipelines, git hooks, or npm lifecycle scripts:

```mermaid
sequenceDiagram
    autonumber
    participant Caller as CLI / REST API / MCP Server
    participant Parser as ParseSource (Pure Go)
    participant Fetch as Safe Fetcher (Temp Stage)
    participant Scan as Dual Validator (Static and Ghostty PTY)
    participant Store as Store and Embedder (SurrealDB)

    Caller->>Parser: ParseSource(source)
    Parser-->>Caller: ParsedSource (rejects shell metacharacters)
    alt GitHub or skills.sh source
        Caller->>Fetch: git clone --depth 1 -c core.hooksPath=/dev/null
    else npm package or npx pkg
        Caller->>Fetch: Fetch dist.tarball and unpack archive/tar (zero postinstall)
    else Raw markdown URL
        Caller->>Fetch: HTTP GET with 2 MiB limit
    end
    Fetch->>Fetch: Walk SKILL.md and auxiliary files (skip symlinks and .git)
    loop Each Discovered Skill
        Caller->>Scan: ValidateSkill + ScanSkill + MergeValidation
        alt ScanOnly is true
            Scan-->>Caller: Append to SkillImportResult.Scanned
        else ValidationStatus is fail and AllowUnsafe is false
            Scan-->>Caller: Append to SkillImportResult.Rejected
        else Passed, Warned, or AllowUnsafe Quarantine
            Caller->>Store: Embed and UpsertSkill (Shareable false if fail)
        end
    end
    Caller->>Store: AppendAudit("skill_import")
```

---

## Orca Project Discovery & Workspace Configuration (`internal/orca`)

[`internal/orca`](../internal/orca/discover.go) bridges MCP PITA with the **Orca** workspace manager:

```mermaid
sequenceDiagram
    autonumber
    participant Caller as CLI / REST API / MCP Server
    participant Orca as Orca Client (internal/orca)
    participant CLI as Orca CLI (orca ... --json)
    participant FS as ~/orca Filesystem and Harness Registry
    participant Store as Store (SurrealDB v3)

    Caller->>Orca: Discover(opts)
    opt OrcaBin or Runner available
        Orca->>CLI: project list, repo list, worktree list, mcp list, skills installed
        CLI-->>Orca: JSON envelopes (warnings recorded on failure)
    end
    Orca->>FS: Merge ~/orca/projects and ~/orca/workspaces (skip hidden dirs)
    Orca->>FS: DetectProject and ScanHarness on each local workspace
    Orca-->>Caller: OrcaDiscovery (cli+fs, cli, or filesystem)

    Caller->>Orca: ConfigureWorkspace(req)
    Orca->>Orca: Match local workspace and resolve target harnesses (orca, agent, detected)
    Orca->>Store: Load validated MCPs and block StatusFail skills
    Orca->>FS: ApplyMCP/RemoveMCP and ApplySkill/RemoveSkill across target harnesses
    Orca->>Store: RecordInstallation and AppendAudit("orca_configure")
    Orca-->>Caller: OrcaConfigureResult with refreshed workspace state
```

---

## Embedded Web UI Architecture (`internal/ui`)

The web interface is embedded directly into the binary via `//go:embed static/*`:
- **Zero Build Step**: Pure HTML5, CSS3, and modular Vanilla JavaScript (`app.js`, `styles.css`, `index.html`).
- **Design System**: Glassmorphic translucent surfaces (`backdrop-filter`) paired with Material Design 3 tokens (Navigation Rail on desktop, 9-item Bottom Navigation Bar on mobile, Quick-Create FAB, filter chips, assist chips, tonal/outlined/filled buttons, dialogs, and snackbar toasts), supporting dark (default) and light themes persisted in `localStorage`.
- **Top-Bar Live Badges**: Displays active database engine (`SurrealDB` via `/api/v1/health`), interactive **`libghostty` / Agent CLI Scanner** badge (`GET /api/v1/scanner/agents`), and active workspace path selector.
- **Nine Integrated Views**:
  1. **Overview (`dashboard`)**: Skill security posture meter, v1 + v2 KPI cards (MCPs, Skills, Harnesses, Peers, Installations, Roles, Agent Memories, Graph Relations, Indexed Embeddings), quick actions for **Discover Capabilities**, **Bootstrap Blank Agent**, and **Orca Workspaces**, recent audit feed, and detected harnesses.
  2. **MCPs (`mcps`)**: Search, transport filtering (`stdio`/`http`/`sse`), create/edit modal, native harness config snippet previewer across all 13 harnesses, and one-click multi-harness deployment.
  3. **Skills Lab (`skills`)**: Search, status filtering (`pass`/`warn`/`fail`), **"Import from GitHub / npx"** modal (`POST /api/v1/skills/import` with Scan Preview / Scan & Import, skill filter, skip agent scan, allow unsafe quarantine, and inline Ghostty transcript inspection), `SKILL.md` + auxiliary script editor, live **Dual Scan** (`Static Scanner` + `Agent Harness Scanner (Ghostty PTY)` with optional `skip_agent_scan` switch), XSS-safe **Ghostty PTY Terminal Transcript Viewer** (`sanitizeGhosttyHtml` + CSP + `<iframe sandbox="">` with Styled HTML / Plain Text / Copy controls), finding inspector, and quarantine enforcement.
  4. **Roles (`roles`)**: Reusable agent persona cards (`default_harness`, `capabilities`, `recommended_skills`, `recommended_mcps`, `system_prompt`, `shareable`), Add/Edit modal with skill/MCP quick-pick chips, local & semantic filtering (`POST /api/v1/discover`), and one-click role bootstrapping.
  5. **Memory Hub (`memories`)**: Dual-tab workspace combining **Semantic Discovery** (`POST /api/v1/discover` with similarity score pills) & **Memory Recall** (`POST /api/v1/memories/search` + `Kind`/`Scope` filter chips + Add/Edit modal) with **Blank-Agent Context Bootstrapper** (`POST /api/v1/bootstrap`, copyable Markdown/JSON) and **SurrealDB Graph Relations** (`GET/POST/DELETE /api/v1/relations`).
  6. **Harnesses (`harnesses`)**: Live status cards for all 13 coding agents (including **Orca**), global/project path display, **Scan & Import** modal, and tracked installation table with one-click uninstall.
  7. **Orca Workspaces (`orca`)**: Live **Orca Runtime** summary (`Orca CLI` `Available`/`Filesystem Only`, `Discovery Mode`, `Projects`, `Workspaces`, `Host MCPs`, `Installed Skills`), project filter + `Local Only` / `Include Archived` switches, clickable project cards, workspace cards (`CreatedWithAgent`, `DetectedHarnesses`, `ConfiguredMCPs`, `InstalledSkills`, local vs remote SSH badges), and **"Configure Workspace"** modal (`POST /api/v1/orca/workspaces/configure`) with harness pre-selection, MCP/skill selection & removal, and blocked-skill feedback.
  8. **Network (`network`)**: LAN auto-discovery & multi-host mesh sync panel (`Scan LAN Now`, `Sync All LAN Peers`, discovered peers table, firewall reachability alert), local node share URLs, CLI pull snippet, quick one-off pull, peer management table, and zero-trust sync report modal (including synced roles/memories and rejected skills).
  9. **Playground (`playground`)**: Interactive JSON-RPC 2.0 tester against `POST /mcp` with presets for v1, v2, and v3 methods (`discover_capabilities`, `bootstrap_agent_context`, `search_roles`, `memory_store`, `memory_search`, `memory_link`, `import_skill_from_source`, `discover_orca_workspaces`, `configure_orca_workspace`, etc.) plus copy-pasteable HTTP and `mcp-stdio` config snippets (including `orca`).
