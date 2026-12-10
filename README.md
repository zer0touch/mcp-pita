![MCP PITA Banner](assets/banner.png)

<div align="center">

<table>
  <tr>
    <td align="center" width="96">
      <img src="assets/icon.png" alt="MCP PITA Icon" width="76" height="76">
    </td>
    <td>
      <h1 style="margin:0;">MCP PITA</h1>
      <p style="margin:4px 0 0 0;"><em>MCP PITA — Because Managing MCP Servers, Agent Skills &amp; Memory Shouldn't Be a Pain In The Ass</em></p>
    </td>
  </tr>
</table>

![Go 1.26+](https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=flat-square&logo=go&logoColor=white)
![CGO + Native Ghostty & SurrealDB v3](https://img.shields.io/badge/CGO-Native%20Ghostty%20%26%20SurrealDB%20v3-059669?style=flat-square)
![384-dim Vector Embeddings](https://img.shields.io/badge/Embeddings-384--dim%20Vector%20Search-4F46E5?style=flat-square)
![12 Agent Harnesses](https://img.shields.io/badge/Agent%20Harnesses-12%20Supported-0891B2?style=flat-square)
![16 MCP Tools](https://img.shields.io/badge/MCP-16%20Tools%20%26%206%20Resources-7C3AED?style=flat-square)
![MIT License](https://img.shields.io/badge/License-MIT-F59E0B?style=flat-square)

</div>

---

## Why MCP PITA?

Every AI coding agent stores Model Context Protocol (MCP) servers, reusable Skills (`SKILL.md` + helper scripts), Role personas, and project knowledge differently—turning routine setup into brittle copy-paste work:

- **Config Fragmentation**: Some agents expect `{"mcpServers": {...}}` JSON, VS Code expects `{"servers": {...}}` with explicit `"type"`, OpenCode expects `"type": "local"` with array commands and `"environment"`, Zed expects nested `context_servers` with JSONC tolerance, and OpenAI Codex CLI expects TOML `[mcp_servers.<slug>]` tables.
- **Global vs. Project Drift**: Keeping global toolchains (`~/.claude.json`, `~/.gemini/antigravity/mcp_config.json`, `~/.codex/config.toml`) synchronized with repo-local configurations (`.mcp.json`, `.agents/mcp_config.json`, `.cursor/mcp.json`) without clobbering themes, model defaults, or unrelated servers is error-prone.
- **Unsafe Skill Sharing & Prompt Smuggling**: Community or peer-shared `SKILL.md` packages and scripts can hide SSH/AWS key harvesting, `curl ... | sh` execution, Markdown image exfiltration, path traversal, invisible Unicode prompt smuggling (`U+202E`, `U+E0000`), or subtle behavioral traps that static regexes alone miss.
- **Blank-Agent Amnesia**: New coding agent sessions start cold with no recall of architectural decisions, repo conventions, project gotchas, role prompts, or semantically relevant MCPs and skills.

**MCP PITA v2** solves all four in one compiled binary powered by embedded **SurrealDB v3** (`surrealkv://` + `HNSW` vector search + `RELATE` graph edges) and embedded **`libghostty-vt`**.

---

## Key Features

- **Unified MCP, Skill, Role & Memory Control Plane**: Store stdio/HTTP/SSE MCP servers, `SKILL.md` + auxiliary scripts (`SHA-256` verified), reusable **Role Personas**, and scoped **Agent Memories** (`fact`, `decision`, `preference`, `architecture`, `convention`, `gotcha`, `context`, `session`) connected via weighted **SurrealDB `RELATE` graph edges**.
- **Embedded SurrealDB v3 Persistence**: Zero-external-server storage via `libsurrealdb_c.a` (`surrealkv://~/.mcp-pita/surreal.db` by default, `mem://` for ephemeral runs, or remote `http://`/`https://`/`ws://`/`wss://` SurrealDB servers) with `384`-dim `HNSW` cosine indexes across all four entity tables.
- **Automatic Dual Skill Scanning (Static + Ghostty PTY Agent Harness)**: Pairs **30 static skill rules** (+ **32 MCP rules**) with sandboxed behavioral reviews run by locally installed coding agent CLIs (`claude`, `gemini`, `codex`, `opencode`, `antigravity`, `cursor-agent`, or `MCP_PITA_AGENT_SCANNER_CMD`) inside an isolated temp directory and embedded **`libghostty-vt`** `120x40` PTY—featuring nonce-isolated `<untrusted_skill_payload>` anti-prompt-injection framing and styled Ghostty HTML transcript capture.
- **Semantic Vector Discovery & Blank-Agent Bootstrap**: Pure-Go `local` 384-dim embedder (`mcp-pita-hash-384-v1`) plus pluggable `ollama`, `openai`, and `gemini` providers power `mcp-pita discover`, `mcp-pita bootstrap`, `POST /api/v1/discover`, and `POST /api/v1/bootstrap`.
- **12 Frontier Coding Harnesses & Atomic I/O**: Non-destructive JSON/JSONC/TOML config merging, atomic directory swaps for skills, global & project auto-detection, and reverse scanning (`harness scan --import`).
- **LAN Peer Sync with Local Re-Embedding**: Share redacted MCPs, validated Skills, Roles, and non-expired Memories over `/share/v1/*` with Bearer auth (`--token`), mandatory consumer-side `SHA-256` verification, zero-trust local re-scanning, and automatic local re-embedding.
- **Built-In 16-Tool / 6-Resource MCP Server**: Expose semantic discovery, memory storage/search/graph linking, role lookup, context bootstrapping, validated skills/MCPs, pre-scans, and gated deployment (`--allow-install`) over Streamable HTTP (`POST /mcp`), SSE (`GET /mcp/sse`), or `mcp-pita mcp-stdio`.
- **8-View Glassmorphic Material Design 3 Web UI**: Embedded zero-build SPA with Dark/Light themes, live `libghostty` / Agent Scanner status badge, XSS-safe **Ghostty HTML Transcript Viewer**, **Roles** manager, and **Memory & Context Hub**.

---

## Architecture Overview

```mermaid
flowchart LR
    subgraph Entrypoints["Clients & Entrypoints"]
        CLI["CLI (mcp-pita)"]
        UI["Embedded Web UI<br/>(8-View M3 Glass SPA)"]
        AGENT["AI Agents<br/>(HTTP, SSE, mcp-stdio)"]
        PEER["LAN or Tailscale Peers"]
    end

    subgraph Servers["Protocol & HTTP Layer"]
        REST["HTTP Server<br/>(REST API & Share Endpoints)"]
        MCPSRV["MCP JSON-RPC 2.0 Server<br/>(16 Tools & 6 Resources)"]
    end

    subgraph Core["Core Services"]
        STORE["SurrealDB v3 Store & Graph<br/>(HNSW 384-dim + RELATE)"]
        EMB["Vector Embeddings<br/>(local, ollama, openai, gemini)"]
        VAL["Static Validator & Redactor<br/>(30 Skill + 32 MCP Rules)"]
        ASCAN["Agent Scanner & Ghostty PTY<br/>(Sandbox + libghostty-vt)"]
        REG["12-Harness Registry & Atomic I/O"]
        SYNC["Zero-Trust Peer Sync"]
    end

    subgraph Targets["Persistence, Native Libs & Harnesses"]
        DB[("SurrealDB v3<br/>(SurrealKV, In-Memory, or Remote)")]
        LIBVT["libghostty-vt & libsurrealdb_c.a"]
        HARNESSES["12 Coding Agent Harnesses<br/>(Global & Project Scopes)"]
    end

    CLI --> Core
    UI --> REST
    PEER --> REST
    AGENT --> MCPSRV
    REST --> Core
    MCPSRV --> Core
    ASCAN --> LIBVT
    STORE --> EMB
    STORE --> DB
    REG --> HARNESSES
```

See [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) for the complete package breakdown, SurrealQL v3 schema & HNSW indexes, `libghostty-vt` PTY sequence, and atomic deployment guarantees.

---

## Installation & Building from Source

### Native Build Prerequisites

MCP PITA v2 links two native static libraries (`libghostty-vt` and `libsurrealdb_c.a`) via `CGO_ENABLED=1`:

- **Go 1.26+**
- **Zig 0.17.1** (builds `libghostty-vt` static library from Ghostty commit `45b9942a498931ac9cb2bc638f1e0608fce4d6a6`)
- **Rust & Cargo** (builds `libsurrealdb_c.a` static library from `surrealdb/surrealdb.c`)
- **C Compiler & `pkg-config`** (`clang` + MacOSX SDK on macOS, or `gcc` on Linux)
- **Git** and **GNU Make**

### Build Native Libraries & Binary

```bash
# 1. Clone the repository
git clone https://github.com/zer0touch/mcp-pita.git
cd mcp-pita

# 2. Fetch and compile native static libraries into build/ (libghostty-vt + libsurrealdb_c.a)
make native-libs

# 3. Build binary to bin/mcp-pita (automatically invokes native-libs with CGO_ENABLED=1)
make build

# 4. Install to $GOPATH/bin
make install
```

> **Note (`Makefile` targets)**: `make clean` removes Go binaries (`bin/`, `dist/`, `coverage.out`) while preserving `build/`. Run `make clean-native` only when you want to wipe the compiled Zig/Rust static libraries in `build/`. If invoking `go` manually instead of `make`, set `CGO_ENABLED=1`, `PKG_CONFIG_PATH=$(pwd)/build/ghostty/zig-out/lib/pkgconfig`, and `CGO_LDFLAGS="-L$(pwd)/build/surrealdb.c/target/release [-framework Security]"`.

---

## Storage & Vector Embeddings

### SurrealDB v3 Storage (`internal/store`)

MCP PITA uses Embedded **SurrealDB v3** (`github.com/surrealdb/surrealdb.c.go`, namespace `mcp_pita`, database `catalogue`):

| Mode | Configuration | Details |
|---|---|---|
| **Embedded SurrealKV (Default)** | No flags needed (defaults to `surrealkv://~/.mcp-pita/surreal.db`) or `--db /path/to/dir` | Persistent embedded ACID KV engine (`driver: "surrealdb/surrealkv"`) with `HNSW` vector indexes and `RELATE` graph edges. |
| **In-Memory Engine** | `--db mem://` or `--db :memory:` | Fast ephemeral in-memory SurrealDB (`driver: "surrealdb/mem"`), ideal for CI and tests. |
| **Remote SurrealDB** | `--db http://...` / `https://...` / `ws://...` / `wss://...` `--turso-token <jwt>` | Connects to a remote SurrealDB instance (`driver: "surrealdb/remote"`), authenticating with `AUTHENTICATE $token` when `--turso-token` / `MCP_PITA_TURSO_AUTH_TOKEN` is set. |

### Vector Embeddings (`internal/embeddings`)

Embeddings default to `384` dimensions (`DefaultDimensions = 384`) and are generated automatically when adding or updating MCPs, Skills, Roles, and Memories, importing from harnesses, or pulling from peers:

| Provider | Flag / Env | Default Model & Endpoint | Notes |
|---|---|---|---|
| **`local`** *(Default)* | `--embed-provider local` | `mcp-pita-hash-384-v1` (zero network calls) | Deterministic 384-dim embedder with `camelCase`/`snake_case` splitting, stemming, dev/AI synonym clusters, dual FNV-1a signed hashing over unigrams/synonyms/bigrams/char 3-4-grams, and L2 normalization. |
| **`ollama`** | `--embed-provider ollama` | `nomic-embed-text` @ `http://127.0.0.1:11434` | Calls `/api/embed` (falls back to `/api/embeddings` on 404). |
| **`openai`** | `--embed-provider openai` | `text-embedding-3-small` @ `https://api.openai.com/v1` | Uses `--embed-api-key` / `MCP_PITA_EMBED_API_KEY` or `OPENAI_API_KEY`. |
| **`gemini`** | `--embed-provider gemini` | `text-embedding-004` @ `https://generativelanguage.googleapis.com/v1beta` | Uses `--embed-api-key` / `MCP_PITA_EMBED_API_KEY` or `GEMINI_API_KEY`. |

---

## Quick Start Walkthrough

```bash
# 1. Inspect embedded libghostty-vt & detected local agent CLIs for Dual Skill Scanning
mcp-pita scanner status

# 2. Add an MCP server (auto-validated + embedded)
mcp-pita mcp add context7 \
  --name "Context7 Docs" \
  --transport stdio \
  --cmd npx \
  --args "-y,@upstash/context7-mcp" \
  --env CONTEXT7_API_KEY=ctx-live-secret \
  --tag docs,reference

# 3. Deploy to Google Antigravity, Claude Code, and OpenAI Codex CLI (global scope)
mcp-pita mcp apply context7 --scope global --harness antigravity,claude-code,codex

# 4. Dual-scan (Static + Ghostty PTY Agent Harness) and add an Agent Skill
mcp-pita skill validate --dir ./my-skills/go-review
mcp-pita skill add go-review --dir ./my-skills/go-review --tag go,review
# Or skip the agent harness pass for fast static-only validation:
mcp-pita skill validate --dir ./my-skills/go-review --no-agent-scan

# 5. Create a Role Persona, store a Project Memory, and link them in SurrealDB's graph
mcp-pita role add backend-go --name "Backend Go Engineer" \
  --harness claude-code --skill go-review --mcp context7 \
  --capability "go,surrealdb,security" --tag go,backend

mcp-pita memory add surreal-cgo-flags \
  --title "Always build native libs before Go tests" \
  --kind convention --scope project --project . --role backend-go \
  --content "Run make native-libs before go test so libghostty-vt and libsurrealdb_c.a link cleanly." \
  --tag cgo,surrealdb --importance 0.95 --shareable

mcp-pita memory link memory:surreal-cgo-flags applies_to role:backend-go --weight 0.9

# 6. Semantic discovery & blank-agent context bootstrap
mcp-pita discover "cgo native build conventions"
mcp-pita bootstrap --project . --task "Review Go backend PR" --role backend-go

# 7. Launch the 8-view Glassmorphic Web UI (opens http://127.0.0.1:8420)
mcp-pita ui

# 8. Or serve on LAN/Tailscale with Bearer auth & pull from a teammate (with local re-embedding)
mcp-pita serve --addr :8420 --token team-shared-secret --allow-install
mcp-pita sync pull http://192.168.1.42:8420 --token team-shared-secret
```

---

## Complete CLI Reference

Every command and flag below is verified directly against [`internal/cli/cli.go`](internal/cli/cli.go) and [`internal/cli/knowledge.go`](internal/cli/knowledge.go).

### Global Flags

Accepted before or after subcommands:

| Flag | Environment Variable | Default | Description |
|---|---|---|---|
| `--db <path\|url>` | `MCP_PITA_DB` | `~/.mcp-pita/surreal.db` | SurrealDB DSN (`surrealkv://path`, `mem://`, or remote HTTP/WS URL) |
| `--turso-token <tok>` | `MCP_PITA_TURSO_AUTH_TOKEN` | `""` | Auth token for remote database |
| `--project <dir>` | — | `.` | Default project directory for project-scoped commands |
| `--embed-provider <name>` | `MCP_PITA_EMBED_PROVIDER` | `local` | Embedding provider (`local`, `ollama`, `openai`, `gemini`) |
| `--embed-model <model>` | `MCP_PITA_EMBED_MODEL` | `""` | Embedding model override |
| `--embed-api-key <key>` | `MCP_PITA_EMBED_API_KEY` | `""` | Embedding API key override (OpenAI/Gemini) |
| `--embed-base-url <url>` | `MCP_PITA_EMBED_BASE_URL` | `""` | Embedding provider base URL override |
| `--agent-scanner <id\|cmd>` | `MCP_PITA_AGENT_SCANNER` | `""` | Preferred agent scanner harness ID or custom shell command |
| `--json` | — | `false` | Emit machine-readable JSON output |
| `-v`, `--verbose` | — | `false` | Print detailed validation reports |
| `-h`, `--help` | — | `false` | Show global or command-specific help |

### `mcp` Commands

```text
mcp-pita mcp add <slug> [flags]
  --name <string>          Display name (defaults to <slug>)
  --transport <type>       stdio | http | sse (inferred from --cmd or --url if omitted)
  --cmd <executable>       Executable command for stdio transport
  --args <list>            Command arguments (comma- or space-separated)
  --arg <value>            Single command argument (repeatable)
  --url <endpoint>         Endpoint URL for http or sse transport
  --header <K=V|K:V>       HTTP header (repeatable)
  --env <K=V>              Environment variable (repeatable)
  --cwd <path>             Working directory for stdio command
  --tag <tags>             Tag (repeatable or comma-separated)
  --desc, --description    Server description
  --shareable              Shareable with network peers (default: true)
  --no-share               Mark private (overrides --shareable)

mcp-pita mcp list [--tag <tag>] [--transport stdio|http|sse] [--query <text>] [--validated]
mcp-pita mcp show <slug>
mcp-pita mcp remove <slug>
mcp-pita mcp apply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project <dir>]
mcp-pita mcp unapply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project <dir>]
```

### `skill` Commands

```text
mcp-pita skill add <slug> (--file <SKILL.md> | --dir <skill-dir>) [flags]
  --file <path>            Path to SKILL.md (mutually exclusive with --dir)
  --dir <path>             Path to skill folder (loads SKILL.md + auxiliary files)
  --name <string>          Display name (falls back to YAML frontmatter, then <slug>)
  --desc, --description    Description (falls back to frontmatter)
  --version <semver>       Skill version (falls back to frontmatter)
  --author <name>          Skill author (falls back to frontmatter)
  --tag <tags>             Tag (repeatable or comma-separated)
  --shareable              Shareable with network peers (default: true)
  --no-share               Mark private
  --allow-unsafe           Quarantine skill with status=fail & shareable=false instead of rejecting
  --no-agent-scan          Skip agent-harness Ghostty PTY scan (static rules only)
  --agent-scanner <id|cmd> Preferred agent scanner ID or custom command

mcp-pita skill list [--status pass|warn|fail|pending] [--tag <tag>] [--query <text>] [--validated]
mcp-pita skill show <slug>
mcp-pita skill validate (<slug> | --file <path> | --dir <path>) [--no-agent-scan] [--agent-scanner <id|cmd>]
mcp-pita skill remove <slug>
mcp-pita skill apply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project <dir>]
mcp-pita skill unapply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project <dir>]
```

### `role` Commands

```text
mcp-pita role add <slug> [flags]
  --name <string>          Role display name (defaults to <slug>)
  --desc, --description    Role description
  --prompt, --system-prompt
                           Role system prompt
  --capability <list>      Capability (repeatable or comma-separated)
  --skill <slugs>          Recommended skill slug (repeatable or comma-separated)
  --mcp <slugs>            Recommended MCP slug (repeatable or comma-separated)
  --harness <id>           Default harness ID
  --tag <tags>             Tag (repeatable or comma-separated)
  --shareable              Shareable with network peers (default: true)
  --no-share               Mark private

mcp-pita role list [--query <text>] [--tag <tag>] [--shareable]
mcp-pita role show <slug>
mcp-pita role remove <slug>
```

### `memory` Commands

```text
mcp-pita memory add <slug-or-title> (--content <text> | --file <path>) [flags]
  --slug <slug>            Explicit memory slug (normalized from positional arg/title if omitted)
  --title <title>          Memory title
  --content <text>         Memory body text (mutually exclusive with --file)
  --file <path>            Read memory content from file
  --summary <text>         Concise summary
  --kind <kind>            fact | decision | preference | architecture | convention | gotcha | context | session
  --scope <scope>          global | project | role | session
  --project <dir>          Project path for project/session memories
  --role <slug>            Associated role slug
  --agent <id>             Originating agent identifier
  --tag <tags>             Tag (repeatable or comma-separated)
  --importance <0..1>      Importance weight (default: 0.8)
  --confidence <0..1>      Confidence score (default: 1.0)
  --shareable              Shareable with network peers (default: false)
  --no-share               Mark private
  --expires <RFC3339>      Optional expiration timestamp

mcp-pita memory search [<query>] [--kind <kind>] [--scope <scope>] [--project <dir>] [--role <slug>] [--tag <tag>] [--limit 10]
mcp-pita memory list [--kind <kind>] [--scope <scope>] [--project <dir>] [--role <slug>] [--tag <tag>] [--limit 50]
mcp-pita memory show <slug>
mcp-pita memory link (<from-type>:<from-slug> <relation> <to-type>:<to-slug> | <from-type> <from-slug> <relation> <to-type> <to-slug>) [--weight 1.0] [--note <text>]
mcp-pita memory remove <slug>
```

### `discover`, `bootstrap` & `scanner` Commands

```text
mcp-pita discover <query> [--type|--types mcp,skill,role,memory] [--limit 8]
mcp-pita bootstrap [--project <dir>] [--task <text>] [--role <slug>] [--limit 10]
mcp-pita scanner status
```

### `harness` Commands

```text
mcp-pita harness list [--project <dir>]
mcp-pita harness detect [--project <dir>]
mcp-pita harness scan [--harness auto|all|<ids>] [--scope global|project] [--project <dir>] [--import]
```

### `sync` Commands

```text
mcp-pita sync peer add <name> <url> [--token <bearer-token>] [--auto]
mcp-pita sync peer list
mcp-pita sync peer remove <name-or-id>
mcp-pita sync pull [<peer-name-or-url>] [--token <bearer-token>]   # pulls all saved peers when omitted
```

### `serve`, `ui`, `mcp-stdio`, `version` & `help`

```text
mcp-pita serve [--addr :8420] [--token <bearer>] [--allow-install] [--node-name <name>]
mcp-pita ui [--addr 127.0.0.1:8420] [--no-open] [--allow-install] [--token <bearer>] [--node-name <name>]
mcp-pita mcp-stdio [--allow-install] [--project <dir>]
mcp-pita version
mcp-pita help [<command>]
```

---

## Supported Frontier Coding Agents (12 Harnesses)

| Harness ID | Name | Format | Global MCP Path | Project MCP Path | Global Skills Dir | Project Skills Dir |
|---|---|---|---|---|---|---|
| `antigravity` | Google Antigravity | JSON | `~/.gemini/antigravity/mcp_config.json` | `.agents/mcp_config.json` | `~/.agents/skills` | `.agents/skills` |
| `claude-code` | Claude Code | JSON | `~/.claude.json` | `.mcp.json` | `~/.claude/skills` | `.claude/skills` |
| `claude-desktop` | Claude Desktop | JSON | `<AppData>/Claude/claude_desktop_config.json` | *N/A* | *N/A* | *N/A* |
| `codex` | OpenAI Codex CLI | TOML | `~/.codex/config.toml` | `.codex/config.toml` | `~/.codex/skills` | `.codex/skills` |
| `gemini-cli` | Gemini CLI | JSON | `~/.gemini/settings.json` | `.gemini/settings.json` | `~/.gemini/skills` | `.gemini/skills` |
| `cursor` | Cursor | JSON | `~/.cursor/mcp.json` | `.cursor/mcp.json` | `~/.cursor/skills` | `.cursor/skills` |
| `windsurf` | Windsurf | JSON | `~/.codeium/windsurf/mcp_config.json` | `.windsurf/mcp_config.json` | `~/.codeium/windsurf/skills` | `.windsurf/skills` |
| `vscode-copilot` | VS Code / GitHub Copilot | JSON | `<AppData>/Code/User/mcp.json` | `.vscode/mcp.json` | `~/.copilot/skills` | `.github/skills` |
| `opencode` | OpenCode | JSON | `~/.config/opencode/opencode.json` | `opencode.json` | `~/.config/opencode/skills` | `.opencode/skills` |
| `cline` | Cline | JSON | `<AppData>/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json` | `.cline/mcp.json` | `~/.cline/skills` | `.cline/skills` |
| `roo-code` | Roo Code | JSON | `<AppData>/Code/User/globalStorage/rooveterinaryinc.roo-cline/settings/mcp_settings.json` | `.roo/mcp.json` | `~/.roo/skills` | `.roo/skills` |
| `zed` | Zed | JSON | `~/.config/zed/settings.json` | `.zed/settings.json` | `~/.config/zed/skills` | `.zed/skills` |

> `<AppData>` resolves to `~/Library/Application Support` on macOS, `$XDG_CONFIG_HOME` / `~/.config` on Linux, and `%APPDATA%` on Windows. Detected CLIs (`claude`, `gemini`, `codex`, `opencode`, `antigravity`, `cursor-agent`) also power automatic agent-assisted skill scanning in [`internal/agentscan`](internal/agentscan/drivers.go). See [`docs/HARNESSES.md`](docs/HARNESSES.md) for full schema dialects and scanner details.

---

## Security & Dual Skill Validation Summary

Every skill (`SKILL.md` + all auxiliary files) and MCP server passes through [`internal/validator`](internal/validator/rules.go) (**30 skill rules** across 6 categories + **32 MCP rules**), and skills also automatically undergo sandboxed **Agent Harness PTY Review** via [`internal/agentscan`](internal/agentscan/scanner.go) + [`internal/terminal`](internal/terminal/pty_runner.go) unless `--no-agent-scan` / `skip_agent_scan: true` is set:

1. **Static Threat Coverage (`30` Skill + `32` MCP Rules)**:
   - `credential_harvesting`: SSH keys (`~/.ssh`), cloud/registry creds (`~/.aws`, `~/.kube/config`, `~/.docker/config.json`, `~/.npmrc`), OS keychains/browser DBs, `/etc/shadow`, `/proc/*/environ`, bulk `env` dumps.
   - `network_exfiltration`: `curl`/`wget` uploads, `/dev/tcp`, `nc`/`ncat`/`socat`, OAST/webhook drop domains, DNS tunneling, read+POST script correlation.
   - `rce_persistence`: Piped remote execution (`curl ... | sh`), reverse shells, `crontab`/`LaunchAgents`/`systemd`, shell RC edits.
   - `obfuscation`: `base64`/`xxd` decode-to-exec, Trojan Source Bidi controls (`U+202A..U+202E`), Unicode tags (`U+E0000..U+E007F`), zero-width chars.
   - `prompt_injection`: Stealth/override directives and Markdown/HTML tracking exfiltration URLs.
   - `structure_safety` & `mcp_security`: Path traversal jailing, YAML frontmatter checks, stdio shell injection, insecure HTTP, and automatic secret redaction (`${KEY_NAME}`).
2. **Sandboxed `libghostty-vt` Agent Harness Scan (`agentscan`)**:
   - Runs `MCP_PITA_AGENT_SCANNER_CMD` or detected agent CLIs (`claude`, `gemini`, `codex`, `opencode`, `antigravity`, `cursor-agent`) inside an empty `os.MkdirTemp` directory and a `120x40` `libghostty-vt` PTY (`60s` timeout).
   - Wraps skill content in nonce-isolated `<untrusted_skill_payload nonce="...">` anti-prompt-injection tags.
   - Merges findings and scores via `MergeValidation` (`fail > warn > pass`), captures styled Ghostty HTML + plain text transcripts, and falls back harmlessly (`skipped_no_agent`) when no CLI is installed.

See [`docs/SECURITY.md`](docs/SECURITY.md) for the complete rule table, scoring thresholds, `MergeValidation` matrix, and zero-trust peer sync verification.

---

## Web UI Highlights (8 Views)

Run `mcp-pita ui` (or `mcp-pita serve`) to launch the embedded single-page application featuring a **Glassmorphism + Material Design 3** design system with animated aurora surfaces, responsive Navigation Rail / mobile bottom bar, persisted **Dark / Light Mode** toggle, and top-bar **SurrealDB** + **`libghostty` / Agent Scanner** badges:

1. **Overview (`dashboard`)**: Skill security posture meter, v1 + v2 KPI cards (`Roles`, `Agent Memories`, `Graph Relations`, `Indexed Embeddings`), quick actions for **Discover Capabilities** and **Bootstrap Blank Agent**, recent audit feed, and detected harnesses.
2. **MCPs (`mcps`)**: Search, transport filter chips, create/edit modals, copy-paste native config snippet generator for all 12 harnesses, and multi-harness deployment.
3. **Skills Lab (`skills`)**: `SKILL.md` + auxiliary script editor, live **Dual Scan** (`Static Scanner` + `Agent Harness Scanner` with optional `Skip Agent Harness Scan` switch), XSS-safe **Ghostty PTY Terminal Transcript Viewer** (Styled HTML / Plain Text / Copy), finding inspector, and quarantine blocks.
4. **Roles (`roles`)**: Agent role persona grid (`default_harness`, `capabilities`, `recommended_skills`, `recommended_mcps`, `system_prompt`), Add/Edit modal with quick-pick chips, semantic filtering, and one-click role bootstrapping.
5. **Memory Hub (`memories`)**: Two-tab workspace uniting **Semantic Discovery** (`POST /api/v1/discover` with similarity score pills) and **Memory Recall** (`POST /api/v1/memories/search`, Kind/Scope chips, Add/Edit modal) with **Blank-Agent Context Bootstrapper** (`POST /api/v1/bootstrap`, copyable Markdown/JSON) and **SurrealDB Graph Relations** (`GET/POST/DELETE /api/v1/relations`).
6. **Harnesses (`harnesses`)**: Status cards for all 12 agents, global/project path diagnostics, one-click **Scan & Import**, and tracked installation uninstalls.
7. **Network (`network`)**: Local node share URLs, peer management, quick URL pull, and zero-trust sync report modal (including synced roles/memories and rejected skills).
8. **Playground (`playground`)**: Interactive JSON-RPC 2.0 tester against `POST /mcp` with presets (`discover_capabilities`, `bootstrap_agent_context`, `search_roles`, `memory_store`, `memory_search`, `memory_link`, etc.) plus ready-to-copy HTTP and `mcp-stdio` configs.

---

## Testing & Contributing

Run the full test and static analysis suite (which builds `native-libs` automatically with `CGO_ENABLED=1`):

```bash
# Run all unit & integration tests
make test

# Run tests with Go race detector enabled
make test-race

# Run go vet
make vet

# Run go vet + staticcheck / golangci-lint
make lint
```

---

## Documentation Suite

- [Architecture, SurrealDB v3 Schema & Ghostty PTY Design](docs/ARCHITECTURE.md)
- [12 Coding Harnesses, Config Dialects & Agent Scanners](docs/HARNESSES.md)
- [Security Scanner, Dual Validation, Threat Model & Redaction](docs/SECURITY.md)
- [LAN Peer Sync, Re-Embedding & Built-In MCP Server](docs/NETWORKING.md)
- [REST API & MCP JSON-RPC 2.0 Reference](docs/API.md)
- [MIT License](LICENSE)
