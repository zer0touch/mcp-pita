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
![13 Agent Harnesses](https://img.shields.io/badge/Agent%20Harnesses-13%20Supported-0891B2?style=flat-square)
![20 MCP Tools](https://img.shields.io/badge/MCP-20%20Tools%20%26%207%20Resources-7C3AED?style=flat-square)
![MIT License](https://img.shields.io/badge/License-MIT-F59E0B?style=flat-square)

</div>

---

## Why MCP PITA?

Every AI coding agent stores Model Context Protocol (MCP) servers, reusable Skills (`SKILL.md` + helper scripts), Role personas, and project knowledge differently—turning routine setup into brittle copy-paste work:

- **Config Fragmentation**: Some agents expect `{"mcpServers": {...}}` JSON, VS Code expects `{"servers": {...}}` with explicit `"type"`, OpenCode expects `"type": "local"` with array commands and `"environment"`, Zed expects nested `context_servers` with JSONC tolerance, and OpenAI Codex CLI expects TOML `[mcp_servers.<slug>]` tables.
- **Global vs. Project Drift**: Keeping global toolchains (`~/.claude.json`, `~/.gemini/antigravity/mcp_config.json`, `~/.codex/config.toml`) synchronized with repo-local configurations (`.mcp.json`, `.agents/mcp_config.json`, `.cursor/mcp.json`) without clobbering themes, model defaults, or unrelated servers is error-prone.
- **Unsafe Skill Sharing & Prompt Smuggling**: Community or peer-shared `SKILL.md` packages and scripts can hide SSH/AWS key harvesting, `curl ... | sh` execution, Markdown image exfiltration, path traversal, invisible Unicode prompt smuggling (`U+202E`, `U+E0000`), or subtle behavioral traps that static regexes alone miss.
- **Blank-Agent Amnesia**: New coding agent sessions start cold with no recall of architectural decisions, repo conventions, project gotchas, role prompts, or semantically relevant MCPs and skills.

**MCP PITA v3** solves all four—plus external GitHub/`npx` skill onboarding and multi-worktree **Orca** provisioning—in one compiled binary powered by embedded **SurrealDB v3** (`surrealkv://` + `HNSW` vector search + `RELATE` graph edges) and embedded **`libghostty-vt`**.

---

## Key Features

- **Unified MCP, Skill, Plugin, Role & Memory Control Plane**: Store stdio/HTTP/SSE MCP servers (with cross-platform runtime dependency mapping), `SKILL.md` + auxiliary scripts (`SHA-256` verified), **Google Antigravity Plugins** (`plugin.json`, skills, MCPs, custom agents, rules, hooks), reusable **Role Personas**, and scoped **Agent Memories** (`fact`, `decision`, `preference`, `architecture`, `convention`, `gotcha`, `context`, `session`) connected via weighted **SurrealDB `RELATE` graph edges**.
- **Embedded SurrealDB v3 Persistence**: Zero-external-server storage via `libsurrealdb_c.a` (`surrealkv://~/.mcp-pita/surreal.db` by default, `mem://` for ephemeral runs, or remote `http://`/`https://`/`ws://`/`wss://` SurrealDB servers) with `384`-dim `HNSW` cosine indexes across MCPs, Skills, Plugins, Roles, and Memories.
- **Cross-Platform MCP Dependency Mapping & Dynamic Installation (`deps`)**: Automatically infer stdio runtime prerequisites (`npx`/`npm`, `pnpm`, `bunx`/`bun`, `uvx`/`uv`, `pipx`, `python3`, `docker`, `go`, `cargo`, etc.) or map explicit dependencies (`--dep`), probe installed package managers dynamically across **macOS** (`brew`, `port`), **Linux** (`apt`, `dnf`, `yum`, `pacman`, `zypper`, `apk`, `nix`), and **Windows** (`winget`, `scoop`, `choco`) plus ecosystem managers (`npm`, `uv`, `pip`, `go`, `cargo`), preview dry-run plans, and safely install missing packages (`mcp deps install` or `mcp apply --install-deps`) via pure-Go `exec.Command` without invoking a shell.
- **Google Antigravity Plugins Lifecycle (`plugins`)**: Build Antigravity plugin bundles from validated catalogue MCPs/skills/roles, import plugins from GitHub repositories, `.zip` archives, `marketplace.json`, or local directories with zero-RCE staging, validate plugin manifests/hooks/components statically (+ optional `agy` CLI scan), discover global (`~/.gemini/config/plugins`), project (`.agents/plugins`), and built-in plugins, and deploy or remove bundles cleanly.
- **Zero-RCE GitHub & `npx` Skill Importing (`skillimport`)**: Import or `--scan-only` preview skills from GitHub URLs (`repo`, `/tree/<ref>/<subpath>`, `/blob/<ref>/<path>`, `raw.githubusercontent.com`, SSH), `owner/repo` shorthands, `https://skills.sh/...`, `npx skills add ...`, and `npx <pkg>` / `npm:<pkg>` with hookless non-interactive `git clone` (`core.hooksPath=/dev/null`, `GIT_TERMINAL_PROMPT=0`), zero-`postinstall` in-memory `archive/tar` npm tarball unpacking (tar-slip, symlink, and size/count limits), and mandatory Dual Security Scan before persisting.
- **Automatic Dual Skill Scanning (Static + Ghostty PTY Agent Harness)**: Pairs **30 static skill rules** (+ **32 MCP rules**) with sandboxed behavioral reviews run by locally installed coding agent CLIs (`agy`, `claude`, `codex`, `opencode`, `cursor-agent`, or `MCP_PITA_AGENT_SCANNER_CMD`) inside an isolated temp directory and embedded **`libghostty-vt`** `120x40` PTY—featuring nonce-isolated `<untrusted_skill_payload>` anti-prompt-injection framing and styled Ghostty HTML transcript capture.
- **Semantic Vector Discovery & Blank-Agent Bootstrap**: Pure-Go `local` 384-dim embedder (`mcp-pita-hash-384-v1`) plus pluggable `ollama`, `openai`, and `gemini` providers power `mcp-pita discover`, `mcp-pita bootstrap`, `POST /api/v1/discover`, and `POST /api/v1/bootstrap`.
- **13 Frontier Coding Harnesses (Including Orca) & Workspace Provisioning**: Non-destructive JSON/JSONC/TOML config merging, atomic directory swaps for skills, global & project auto-detection, reverse scanning (`harness scan --import`), plus **Orca** project/workspace discovery (`CLI` + `~/orca` filesystem merge) and multi-harness provisioning via `mcp-pita orca discover|projects|workspaces|configure`.
- **LAN Auto-Discovery & Multi-Host Mesh Sync**: Hosts automatically discover peers on the same subnet via pure-Go UDP multicast/broadcast (`239.255.74.82:8421`) and mDNS (`_mcp-pita._tcp.local.`), run conflict-safe multi-host convergence (`--auto-sync`) over `/share/v1/*` with Bearer auth (`--token` / `--mesh-token`), enforce consumer-side `SHA-256` + zero-trust local re-scanning (for both skills and Antigravity plugins), redact MCP secrets, and re-embed imported items locally.
- **Built-In 26-Tool / 8-Resource MCP Server**: Expose semantic discovery, MCP dependency checks, Antigravity plugin search/discovery, memory storage/search/graph linking, role lookup, context bootstrapping, validated skills/MCPs, pre-scans, safe external skill importing, Orca workspace discovery (`pita://orca/workspaces`), LAN peer discovery (`discover_lan_peers`), and `--allow-install`-gated deployment (`install_catalogue_item`, `configure_orca_workspace`, `install_mcp_dependencies`, `install_antigravity_plugin`) over Streamable HTTP (`POST /mcp`), SSE (`GET /mcp/sse`), or `mcp-pita mcp-stdio`.
- **10-View Glassmorphic Material Design 3 Web UI**: Embedded zero-build SPA with Dark/Light themes, live `libghostty` / Agent Scanner status badge, MCP **Deps** environment & dynamic install modal, dedicated **Antigravity Plugins** view (`Build` / `Import` / `Scan Disk` / `Installed on Disk`), **"Import from GitHub / npx"** dialog with XSS-safe **Ghostty HTML Transcript Viewer**, **Roles** manager, **Memory & Context Hub**, and **Orca Workspaces** view.

---

## Architecture Overview

```mermaid
flowchart LR
    subgraph Entrypoints["Clients and Entrypoints"]
        CLI["CLI (mcp-pita)"]
        UI["Embedded Web UI<br/>(10-View M3 Glass SPA)"]
        AGENT["AI Agents<br/>(HTTP, SSE, mcp-stdio)"]
        PEER["LAN or Tailscale Peers"]
    end

    subgraph Servers["Protocol and HTTP Layer"]
        REST["HTTP Server<br/>(REST API and Share Endpoints)"]
        MCPSRV["MCP JSON-RPC 2.0 Server<br/>(26 Tools and 8 Resources)"]
    end

    subgraph Core["Core Services"]
        STORE["SurrealDB v3 Store and Graph<br/>(HNSW 384-dim + RELATE)"]
        EMB["Vector Embeddings<br/>(local, ollama, openai, gemini)"]
        VAL["Static Validator and Redactor<br/>(30 Skill + 32 MCP Rules)"]
        DEPS["Cross-Platform Deps Engine<br/>(macOS, Linux, Windows)"]
        PLUG["Antigravity Plugins Manager<br/>(Build, Import, Validate, Deploy)"]
        ASCAN["Agent Scanner and Ghostty PTY<br/>(Sandbox + libghostty-vt)"]
        IMP["Zero-RCE Skill Importer<br/>(GitHub, skills.sh, npx)"]
        ORCA["Orca Discovery and Config<br/>(CLI and ~/orca Merge)"]
        REG["13-Harness Registry and Atomic I/O"]
        SYNC["LAN Discovery and Mesh Auto-Sync<br/>(UDP, mDNS, Zero-Trust Pull)"]
    end

    subgraph Targets["Persistence, Native Libs and Harnesses"]
        DB[("SurrealDB v3<br/>(SurrealKV, In-Memory, or Remote)")]
        LIBVT["libghostty-vt and libsurrealdb_c.a"]
        HARNESSES["13 Coding Agent Harnesses<br/>(incl. Orca Global and Workspace)"]
        ORCAENV["Orca CLI and ~/orca Workspaces"]
    end

    CLI --> Core
    UI --> REST
    PEER --> REST
    AGENT --> MCPSRV
    REST --> Core
    MCPSRV --> Core
    IMP --> VAL
    IMP --> ASCAN
    IMP --> STORE
    ORCA --> REG
    ORCA --> STORE
    ORCA --> ORCAENV
    ASCAN --> LIBVT
    STORE --> EMB
    STORE --> DB
    REG --> HARNESSES
```

See [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) for the complete package breakdown, SurrealQL v3 schema & HNSW indexes, zero-RCE import & Orca flows, `libghostty-vt` PTY sequence, and atomic deployment guarantees.

---

## Installation & Building from Source

### Native Build Prerequisites

MCP PITA v3 links two native static libraries (`libghostty-vt` and `libsurrealdb_c.a`) via `CGO_ENABLED=1`:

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

# 3. Build host-native binary to bin/mcp-pita (automatically invokes native-libs with CGO_ENABLED=1)
make build

# 3b. Cross-compile / build macOS Apple Silicon (darwin/arm64), Intel (darwin/amd64), or Universal fat binary
make build-darwin-arm64       # -> bin/mcp-pita-darwin-arm64 (requires rustup target aarch64-apple-darwin)
make build-darwin-amd64       # -> bin/mcp-pita-darwin-amd64 (requires rustup target x86_64-apple-darwin)
make build-darwin-universal   # -> bin/mcp-pita-darwin-universal (arm64 + x86_64 via lipo)

# 4. Install to $GOPATH/bin
make install
```

> **Note (`Makefile` targets)**: `make clean` removes Go binaries (`bin/`, `dist/`, `coverage.out`) while preserving `build/`. Run `make clean-native` only when you want to wipe the compiled Zig/Rust static libraries in `build/`. On macOS, `Makefile` stages `libsurrealdb_c.a` into `build/surreal-static/` so SurrealDB is statically embedded (no runtime `.dylib` dependency), automatically configures Apple Command Line Tools (`CC`/`SDKROOT`), suppresses duplicate `-lresolv` linker warnings, and installs any missing Rust macOS cross-target via `rustup`. If invoking `go` manually instead of `make`, set `CGO_ENABLED=1`, `PKG_CONFIG_PATH=$(pwd)/build/ghostty/zig-out/lib/pkgconfig`, and `CGO_LDFLAGS="-L$(pwd)/build/surreal-static/host [-framework Security -framework SystemConfiguration -framework IOKit -lobjc]"`.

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

# 4. Dual-scan (Static + Ghostty PTY Agent Harness) and add or import Agent Skills
mcp-pita skill validate --dir ./my-skills/go-review
mcp-pita skill add go-review --dir ./my-skills/go-review --tag go,review
# Or safely import from GitHub, skills.sh, or npx (zero postinstall/hooks + automatic Dual Scan):
mcp-pita skill import "npx skills add vercel-labs/agent-skills --skill web-design-guidelines" --scan-only
mcp-pita skill import https://github.com/vercel-labs/agent-skills --skill web-design-guidelines --tag imported
# Or skip the agent harness pass for fast static-only validation:
mcp-pita skill validate --dir ./my-skills/go-review --no-agent-scan

# 5. Discover Orca projects/workspaces and provision validated MCPs + skills into a workspace
mcp-pita orca discover --local-only
mcp-pita orca configure my-project/main --mcp context7 --skill web-design-guidelines

# 6. Create a Role Persona, store a Project Memory, and link them in SurrealDB's graph
mcp-pita role add backend-go --name "Backend Go Engineer" \
  --harness claude-code --skill go-review --mcp context7 \
  --capability "go,surrealdb,security" --tag go,backend

mcp-pita memory add surreal-cgo-flags \
  --title "Always build native libs before Go tests" \
  --kind convention --scope project --project . --role backend-go \
  --content "Run make native-libs before go test so libghostty-vt and libsurrealdb_c.a link cleanly." \
  --tag cgo,surrealdb --importance 0.95 --shareable

mcp-pita memory link memory:surreal-cgo-flags applies_to role:backend-go --weight 0.9

# 7. Semantic discovery & blank-agent context bootstrap
mcp-pita discover "cgo native build conventions"
mcp-pita bootstrap --project . --task "Review Go backend PR" --role backend-go

# 8. Launch the 9-view Glassmorphic Web UI (opens http://127.0.0.1:8420)
mcp-pita ui

# 9. Or serve on LAN (auto-discovers peers + auto-syncs catalogues across hosts!)
# Supports `--addr 192.168.1.42`, `--addr 192.168.1.42:8420`, `--addr :8420`, or `--host ... --port ...`
mcp-pita serve --addr :8420 --token team-shared-secret --allow-install
mcp-pita sync discover --timeout 3s
mcp-pita sync pull http://192.168.1.42:8420 --token team-shared-secret
```

---

## Complete CLI Reference

Every command and flag below is verified directly against [`internal/cli/cli.go`](internal/cli/cli.go), [`internal/cli/orca_import.go`](internal/cli/orca_import.go), and [`internal/cli/knowledge.go`](internal/cli/knowledge.go).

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
  --dep <spec>             Explicit runtime/binary dependency (repeatable; e.g. node>=20 or pkg:name)
  --tag <tags>             Tag (repeatable or comma-separated)
  --desc, --description    Server description
  --shareable              Shareable with network peers (default: true)
  --no-share               Mark private (overrides --shareable)

mcp-pita mcp list [--tag <tag>] [--transport stdio|http|sse] [--query <text>] [--validated]
mcp-pita mcp show <slug>
mcp-pita mcp remove <slug>
mcp-pita mcp apply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project <dir>] [--install-deps]
mcp-pita mcp unapply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project <dir>]

# Cross-platform dependency mapping & dynamic installation
mcp-pita mcp deps env
mcp-pita mcp deps check <slug>
mcp-pita mcp deps install <slug> [--dry-run] [--include-optional] [--dep <name>]
mcp-pita mcp deps add <slug> <dep> [--kind <kind>] [--pkg <pkg>] [--min <ver>] [--hint <text>] [--optional]
mcp-pita mcp deps remove <slug> <dep>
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

mcp-pita skill import <source...> [flags]
  --skill <name>           Filter specific skill from multi-skill repository or package
  --scan-only              Fetch and dual-scan without persisting to the catalogue
  --no-agent-scan          Skip agent-harness Ghostty PTY scan (static rules only)
  --agent-scanner <id|cmd> Preferred agent scanner ID or custom command
  --allow-unsafe           Quarantine skill with status=fail & shareable=false instead of rejecting
  --tag <tags>             Tag (repeatable or comma-separated)
  --shareable              Shareable with network peers (default: true)
  --no-share               Mark private

  # Supported <source...> formats (zero git-hook / zero npm-postinstall execution):
  #   https://github.com/<owner>/<repo>[.git]
  #   https://github.com/<owner>/<repo>/tree/<ref>[/<subpath>]
  #   https://github.com/<owner>/<repo>/blob/<ref>/<path>
  #   https://raw.githubusercontent.com/<owner>/<repo>/<ref>/<path>
  #   git@github.com:<owner>/<repo>  |  owner/repo[/subpath]
  #   https://skills.sh/<owner>/<repo>[/<skill>]
  #   npx skills add <source> [--skill <name>]  (or pnpx / bunx)
  #   npx [@scope/]<pkg>[@version]  |  npm:<pkg>

mcp-pita skill list [--status pass|warn|fail|pending] [--tag <tag>] [--query <text>] [--validated]
mcp-pita skill show <slug>
mcp-pita skill validate (<slug> | --file <path> | --dir <path>) [--no-agent-scan] [--agent-scanner <id|cmd>]
mcp-pita skill remove <slug>
mcp-pita skill apply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project <dir>]
mcp-pita skill unapply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project <dir>]
```

### `plugin` Commands (Google Antigravity Plugins)

```text
mcp-pita plugin list [--status pass|warn|fail|pending] [--tag <tag>] [--query <text>] [--validated] [--shareable]
mcp-pita plugin show <slug>
mcp-pita plugin installed [--project <dir>] [--include-builtin]
mcp-pita plugin scan [--project <dir>] [--shareable|--no-share]
mcp-pita plugin import <source> [--tag <tags>] [--shareable|--no-share] [--no-save] [--agy-validate]
mcp-pita plugin build <slug> [--name <name>] [--display-name <title>] [--version <ver>] [--mcp <slugs>] [--skill <slugs>] [--role <slugs>] [--rules-file <path>] [--hooks-file <path>] [--tag <tags>] [--shareable|--no-share]
mcp-pita plugin validate <slug-or-dir>
mcp-pita plugin apply <slug> [--scope global|project] [--project <dir>]
mcp-pita plugin remove <slug> [--scope global|project] [--project <dir>]
mcp-pita plugin delete <slug>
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
mcp-pita harness scan [--harness auto|all|<ids>] [--scope global|project] [--project <dir>] [--import] [--shareable=true] [--no-share]
```

### `orca` Commands

```text
mcp-pita orca discover [--project <name>] [--local-only] [--include-archived]
mcp-pita orca projects [--project <name>]
mcp-pita orca workspaces [--project <name>] [--local-only] [--include-archived]
mcp-pita orca configure <workspace> [flags]
  --mcp <slug>             Validated MCP slug to apply (repeatable or comma-separated)
  --skill <slug>           Validated skill slug to apply (repeatable or comma-separated)
  --rm-mcp <slug>          MCP slug to remove (repeatable or comma-separated)
  --rm-skill <slug>        Skill slug to remove (repeatable or comma-separated)
  --harness <id>           Target project harness ID (repeatable or comma-separated)
  --no-workspace-agent     Do not automatically target workspace's created_with_agent harness
```

### `sync` Commands

```text
mcp-pita sync peer add <name> <url> [--token <bearer-token>] [--auto]
mcp-pita sync peer list
mcp-pita sync peer remove <name-or-id>
mcp-pita sync pull [<peer-name-or-url>] [--token <bearer-token>]   # pulls all saved peers when omitted
mcp-pita sync discover [--timeout 3s] [--discover-port 8421] [--no-mdns] [--add] [--pull] [--token <bearer>]
mcp-pita sync share-all [--no-mcps] [--no-skills] [--no-plugins] [--no-roles] [--memories]
```

### `serve`, `ui`, `mcp-stdio`, `version` & `help`

```text
mcp-pita serve [--addr :8420|ip[:port]] [--host <ip>] [--port <port>] [--token <bearer>] [--mesh-token <bearer>] [--allow-install] [--node-name <name>] [--discover|--no-discover] [--discover-port 8421] [--no-mdns] [--auto-sync|--no-auto-sync] [--sync-interval 60s]
mcp-pita ui [--addr 127.0.0.1:8420|ip[:port]] [--host <ip>] [--port <port>] [--no-open] [--allow-install] [--token <bearer>] [--mesh-token <bearer>] [--node-name <name>] [--discover] [--discover-port 8421] [--no-mdns] [--auto-sync] [--sync-interval 60s]
mcp-pita mcp-stdio [--allow-install] [--project <dir>]
mcp-pita version
mcp-pita help [<command>]
```

> **Binding & Firewall Notes**: `--addr` accepts bare IPs (`--addr 192.168.1.42`, defaulting to port `8420`), explicit ports (`192.168.1.42:8420`), wildcards (`:8420`, `0.0.0.0:8420`), or URLs (`http://192.168.1.42:8420`), and works before or after `serve`/`ui` (or via `MCP_PITA_ADDR`). On macOS with the Application Firewall enabled, `make build` ad-hoc codesigns binaries as `com.zer0touch.mcp-pita` and `serve` probes non-loopback LAN bindings at startup to emit actionable `socketfilterfw` remediation commands if inbound LAN traffic is blocked.

---

## Supported Frontier Coding Agents (13 Harnesses)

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
| `orca` | Orca | JSON | `~/.orca/mcp.json` | `.orca/mcp.json` | `~/.agents/skills` | `.agents/skills` |

> `<AppData>` resolves to `~/Library/Application Support` on macOS, `$XDG_CONFIG_HOME` / `~/.config` on Linux, and `%APPDATA%` on Windows. Project markers for `orca` are `[".orca", "orca.yaml", ".orca/mcp.json"]`, and [`internal/orca`](internal/orca/discover.go) pairs the `orca` CLI with `~/orca` filesystem scanning to configure `.orca/mcp.json`, the workspace's `created_with_agent`, and detected project harnesses in one step. Detected CLIs (`agy`, `claude`, `codex`, `opencode`, `cursor-agent`) also power automatic agent-assisted skill scanning in [`internal/agentscan`](internal/agentscan/drivers.go). See [`docs/HARNESSES.md`](docs/HARNESSES.md) for full schema dialects, Orca discovery/configuration details, and scanner behavior.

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
   - Runs `MCP_PITA_AGENT_SCANNER_CMD` or detected agent CLIs (`agy`, `claude`, `codex`, `opencode`, `cursor-agent`) inside an empty `os.MkdirTemp` directory and a `120x40` `libghostty-vt` PTY (`60s` timeout).
   - Wraps skill content in nonce-isolated `<untrusted_skill_payload nonce="...">` anti-prompt-injection tags.
   - Merges findings and scores via `MergeValidation` (`fail > warn > pass`), captures styled Ghostty HTML + plain text transcripts, and falls back harmlessly (`skipped_no_agent`) when no CLI is installed.

3. **Zero-Arbitrary-Execution Skill Importing (`skillimport`)**:
   - Pure-Go quote-aware `ParseSource` rejects shell metacharacters (`;`, `&&`, `||`, `|`, `` ` ``, `$(`, `>`, `<`, `\n`, `\r`, `\x00`) without ever invoking `/bin/sh`, `npx`, `npm`, `pnpx`, or `bunx`.
   - Clones GitHub repos with `-c core.hooksPath=/dev/null -c submodule.recurse=false` and `GIT_TERMINAL_PROMPT=0`; unpacks npm `.tgz` tarballs in-memory via `compress/gzip` + `archive/tar` with **zero `postinstall` script execution**, rejecting symlinks/hardlinks and tar-slip `..` paths while enforcing `20 MiB` tarball, `200` file, `2 MiB` per-file, and `10 MiB` total uncompressed caps.
   - Stages and runs mandatory Dual Security Scan before writing to SurrealDB (`--scan-only` previews without persisting; `fail` skills are rejected unless `--allow-unsafe` quarantines them with `shareable=false`).

See [`docs/SECURITY.md`](docs/SECURITY.md) for the complete rule table, scoring thresholds, `MergeValidation` matrix, zero-RCE import limits, and zero-trust peer sync verification.

---

## Web UI Highlights (10 Views)

Run `mcp-pita ui` (or `mcp-pita serve`) to launch the embedded single-page application featuring a **Glassmorphism + Material Design 3** design system with animated aurora surfaces, responsive Navigation Rail / 10-item mobile bottom bar, persisted **Dark / Light Mode** toggle, and top-bar **SurrealDB** + **`libghostty` / Agent Scanner** badges:

1. **Overview (`dashboard`)**: Skill & plugin security posture meter, Host OS package-manager badge, v1–v4 KPI cards (`Antigravity Plugins`, `Roles`, `Agent Memories`, `Graph Relations`, `Indexed Embeddings`), quick actions (**+ Build Plugin**, **Discover Capabilities**, **Bootstrap Blank Agent**, **Orca Workspaces**), recent audit feed, and detected harnesses.
2. **MCPs (`mcps`)**: Search, transport filter chips, dependency count/auto-inferred badges, **Deps** check/mapping/dynamic installer modal (macOS/Linux/Windows package managers, dry-run & live execution), create/edit modals, copy-paste native config snippet generator for all 13 harnesses, and deployment with optional `--install-deps`.
3. **Skills Lab (`skills`)**: **"Import from GitHub / npx"** M3 dialog (`POST /api/v1/skills/import` with example chips, `--skill` filter, **Scan Preview** / **Scan & Import**, `Skip Agent Harness Scan` and `Allow Unsafe Quarantine` switches, and inline **Inspect Ghostty Transcript** viewer), `SKILL.md` + auxiliary script editor, live **Dual Scan** (`Static Scanner` + `Agent Harness Scanner`), XSS-safe **Ghostty PTY Terminal Transcript Viewer** (Styled HTML / Plain Text / Copy), finding inspector, and quarantine blocks.
4. **Plugins (`plugins`)**: Build Antigravity plugins from validated catalogue MCPs/skills/roles (`POST /api/v1/plugins/build`), import from GitHub/`.zip`/`marketplace.json`/disk, run **Scan Disk**, inspect `plugin.json`/`hooks.json`/findings & re-validate, deploy to Global (`~/.gemini/config/plugins`) or Project (`.agents/plugins`), and manage **Installed on Disk** (including optional built-in plugins).
5. **Roles (`roles`)**: Agent role persona grid (`default_harness`, `capabilities`, `recommended_skills`, `recommended_mcps`, `system_prompt`), Add/Edit modal with quick-pick chips, semantic filtering, and one-click role bootstrapping.
6. **Memory Hub (`memories`)**: Two-tab workspace uniting **Semantic Discovery** (`POST /api/v1/discover` across MCPs, skills, plugins, roles, memories with similarity score pills) and **Memory Recall** (`POST /api/v1/memories/search`, Kind/Scope chips, Add/Edit modal) with **Blank-Agent Context Bootstrapper** (`POST /api/v1/bootstrap`, copyable Markdown/JSON) and **SurrealDB Graph Relations** (`GET/POST/DELETE /api/v1/relations`).
7. **Harnesses (`harnesses`)**: Status cards for all 13 agents (including **Orca**), global/project path diagnostics, one-click **Scan & Import**, and tracked installation uninstalls.
8. **Orca Workspaces (`orca`)**: Live **Orca Runtime** status (`Orca CLI` `Available`/`Filesystem Only`, `Discovery Mode`, `Projects`, `Workspaces`, `Host MCPs`, `Installed Skills`), project filter + `Local Only` / `Include Archived` switches, clickable project cards, workspace cards (`CreatedWithAgent`, `DetectedHarnesses`, `ConfiguredMCPs`, `InstalledSkills`, local vs remote SSH badges), and **"Configure Workspace"** modal (`POST /api/v1/orca/workspaces/configure`) targeting `orca`, the workspace agent, and detected harnesses.
9. **Network (`network`)**: LAN auto-discovery panel (`Scan LAN Now`, `Sync All LAN Peers`, live mDNS/UDP mesh badges, discovered hosts table with `M:/S:/P:/R:/K:` counts, one-click `Sync Now` & `Save Peer`), OS firewall reachability alert banner, local node share URLs, peer management, quick URL pull, and zero-trust sync report modal (including synced/rejected plugins & skills).
10. **Playground (`playground`)**: Interactive JSON-RPC 2.0 tester against `POST /mcp` with presets (`check_mcp_dependencies`, `search_antigravity_plugins`, `get_antigravity_plugin`, `discover_installed_plugins`, `discover_capabilities`, `bootstrap_agent_context`, etc.) plus ready-to-copy HTTP and `mcp-stdio` configs.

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
- [13 Coding Harnesses, Orca Workspaces & Agent Scanners](docs/HARNESSES.md)
- [Security Scanner, Dual Validation, Threat Model & Redaction](docs/SECURITY.md)
- [LAN Peer Sync, Re-Embedding & Built-In MCP Server](docs/NETWORKING.md)
- [REST API & MCP JSON-RPC 2.0 Reference](docs/API.md)
- [MIT License](LICENSE)
