![MCP PITA Banner](assets/banner.png)

<div align="center">

<table>
  <tr>
    <td align="center" width="96">
      <img src="assets/icon.png" alt="MCP PITA Icon" width="76" height="76">
    </td>
    <td>
      <h1 style="margin:0;">MCP PITA</h1>
      <p style="margin:4px 0 0 0;"><em>MCP PITA — Because Managing MCP Servers &amp; Agent Skills Shouldn't Be a Pain In The Ass</em></p>
    </td>
  </tr>
</table>

![Go 1.22+](https://img.shields.io/badge/Go-1.22%2B-00ADD8?style=flat-square&logo=go&logoColor=white)
![Pure Go / Zero CGO](https://img.shields.io/badge/CGO-0%20(Pure%20Go)-059669?style=flat-square)
![SQLite & TursoDB](https://img.shields.io/badge/Database-SQLite%20%26%20TursoDB-4F46E5?style=flat-square&logo=sqlite&logoColor=white)
![12 Harnesses](https://img.shields.io/badge/Agent%20Harnesses-12%20Supported-0891B2?style=flat-square)
![MCP JSON-RPC 2.0](https://img.shields.io/badge/MCP-JSON--RPC%202.0-7C3AED?style=flat-square)
![MIT License](https://img.shields.io/badge/License-MIT-F59E0B?style=flat-square)

</div>

---

## Why MCP PITA?

Every AI coding agent stores Model Context Protocol (MCP) servers and reusable Skills (`SKILL.md` + helper scripts) differently—turning routine setup into brittle copy-paste work:

- **Config Fragmentation**: Some agents expect `{"mcpServers": {...}}` JSON, VS Code expects `{"servers": {...}}` with explicit `"type"`, OpenCode expects `"type": "local"` with array commands and `"environment"`, Zed expects nested `context_servers` with JSONC tolerance, and OpenAI Codex CLI expects TOML `[mcp_servers.<slug>]` tables.
- **Global vs. Project Drift**: Keeping global toolchains (`~/.claude.json`, `~/.gemini/antigravity/mcp_config.json`, `~/.codex/config.toml`) synchronized with repo-local configurations (`.mcp.json`, `.agents/mcp_config.json`, `.cursor/mcp.json`) without clobbering themes, model defaults, or unrelated servers is error-prone.
- **Unsafe Skill Sharing & Credential Harvesting**: Community or peer-shared `SKILL.md` packages and scripts can hide SSH/AWS key harvesting, `curl ... | sh` execution, Markdown image exfiltration, path traversal, or invisible Unicode prompt smuggling (`U+202E`, `U+E0000`).
- **No Peer Sharing or Agent Self-Discovery**: Teams lack a safe way to share redacted MCP definitions over a LAN or expose validated catalogues to coding agents via a built-in MCP server.

**MCP PITA** solves all four in a single zero-CGO Go binary.

---

## Key Features

- **Unified MCP & Skill Catalogue**: Store stdio, Streamable HTTP, and SSE MCP servers alongside `SKILL.md` + auxiliary scripts in one normalized catalogue with deterministic `SHA-256` skill digests.
- **12 Frontier Coding Harnesses**: First-class support for Google Antigravity, Claude Code, Claude Desktop, OpenAI Codex CLI, Gemini CLI, Cursor, Windsurf, VS Code / GitHub Copilot, OpenCode, Cline, Roo Code, and Zed.
- **Global & Project Scopes with Auto-Detection**: Auto-detect active agents via home config paths or repository markers (`.agents`, `.mcp.json`, `.codex`, `opencode.json`, etc.), and write updates **atomically and non-destructively** (preserving JSONC comments/unrelated settings).
- **Reverse Harness Scanning**: Import existing MCP servers and skills from any installed agent via `mcp-pita harness scan --import` with automatic security validation.
- **SQLite & TursoDB (`libsql`) Persistence**: Zero-CGO local SQLite (`~/.mcp-pita/pita.db` in WAL mode via `modernc.org/sqlite`) or remote TursoDB / libSQL sync via `libsql://` / `https://`.
- **Static Security & Data-Harvesting Scanner**: 30 skill rules across 6 threat categories + 32 MCP security rules, scoring findings into `pass`, `warn`, or `fail` (automatically quarantining unsafe skills and stripping secret credentials on export).
- **LAN Peer Sync & Zero-Trust Re-Validation**: Serve catalogues over HTTP with optional Bearer token protection (`--token`) and pull from teammates with mandatory `SHA-256` verification and local re-scanning.
- **Built-In MCP Server**: Expose validated MCPs, safe skills, security pre-scans, and harness tools directly to agents over Streamable HTTP (`POST /mcp`), SSE (`GET /mcp/sse`), or `mcp-pita mcp-stdio`.
- **Glassmorphic Material Design 3 Web UI**: Embedded, zero-build SPA with 6 views, dark/light themes, live security pre-scans, config snippet generator, and an interactive `/mcp` JSON-RPC playground.

---

## Architecture Overview

```mermaid
flowchart LR
    subgraph Entrypoints["Clients & Entrypoints"]
        CLI["CLI (mcp-pita)"]
        UI["Embedded Web UI<br/>(M3 Glass SPA)"]
        AGENT["AI Agents<br/>(/mcp, /mcp/sse, mcp-stdio)"]
        PEER["LAN / Tailscale Peers"]
    end

    subgraph Servers["Protocol & HTTP Layer"]
        REST["HTTP Server<br/>(/api/v1 & /share/v1)"]
        MCPSRV["MCP JSON-RPC 2.0 Server"]
    end

    subgraph Core["Core Services"]
        STORE["Store (SQLite / TursoDB)"]
        VAL["Static Validator & Redactor"]
        REG["12-Harness Registry & Atomic I/O"]
        SYNC["Zero-Trust Peer Sync"]
    end

    subgraph Targets["Persistence & Harnesses"]
        DB[("SQLite (~/.mcp-pita/pita.db)<br/>or TursoDB (libSQL)")]
        HARNESSES["12 Coding Agent Harnesses<br/>(Global & Project Scopes)"]
    end

    CLI --> Core
    UI --> REST
    PEER --> REST
    AGENT --> MCPSRV
    REST --> Core
    MCPSRV --> Core
    STORE --> DB
    REG --> HARNESSES
```

See [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) for full package boundaries, SQL schema definitions, and atomic deployment sequences.

---

## Installation & Building from Source

### Prerequisites
- **Go 1.22+** (pure Go, `CGO_ENABLED=0`, no C compiler required)
- **Git** and optional **GNU Make**

### Build & Install

```bash
# 1. Clone the repository
git clone https://github.com/zer0touch/mcp-pita.git
cd mcp-pita

# 2. Build binary to bin/mcp-pita (CGO_ENABLED=0)
make build

# Or build directly with Go
CGO_ENABLED=0 go build -o mcp-pita ./cmd/mcp-pita

# 3. Install to $GOPATH/bin (CGO_ENABLED=0)
make install
```

### Cross-Compilation Targets

Because `mcp-pita` uses zero CGO dependencies, cross-compiling is a single command:

```bash
# macOS (Apple Silicon & Intel)
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o dist/mcp-pita-darwin-arm64 ./cmd/mcp-pita
CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -o dist/mcp-pita-darwin-amd64 ./cmd/mcp-pita

# Linux (x86_64 & ARM64)
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o dist/mcp-pita-linux-amd64 ./cmd/mcp-pita
CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -o dist/mcp-pita-linux-arm64 ./cmd/mcp-pita

# Windows (x86_64)
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dist/mcp-pita-windows-amd64.exe ./cmd/mcp-pita
```

---

## Database Configuration (SQLite & TursoDB)

MCP PITA supports both local embedded SQLite and remote TursoDB / libSQL transparently via [`internal/store`](internal/store/store.go):

| Mode | Configuration | Details |
|---|---|---|
| **Local SQLite (Default)** | No flags needed (defaults to `~/.mcp-pita/pita.db`) or `--db /path/to/pita.db` | Pure-Go `modernc.org/sqlite` (`CGO_ENABLED=0`), `PRAGMA foreign_keys = ON`, `PRAGMA busy_timeout = 5000`, `PRAGMA journal_mode = WAL`. |
| **Remote TursoDB / libSQL** | `--db libsql://<db>-<org>.turso.io --turso-token <jwt>` | Uses `github.com/tursodatabase/libsql-client-go/libsql` (`libsql://`, `https://`, `http://`, or `wss://`). Automatically appends `authToken` if not already present in the DSN. |

**Environment Variables**:
```bash
export MCP_PITA_DB="libsql://my-catalogue-myorg.turso.io"
export MCP_PITA_TURSO_AUTH_TOKEN="eyJ..."
mcp-pita mcp list
```

---

## Quick Start Walkthrough

```bash
# 1. Add an MCP server to your catalogue
mcp-pita mcp add context7 \
  --name "Context7 Docs" \
  --transport stdio \
  --cmd npx \
  --args "-y,@upstash/context7-mcp" \
  --env CONTEXT7_API_KEY=ctx-live-secret \
  --tag docs,reference

# 2. Deploy it to Google Antigravity, Claude Code, and OpenAI Codex CLI (global scope)
mcp-pita mcp apply context7 --scope global --harness antigravity,claude-code,codex

# Or deploy to auto-detected harnesses in the current project
mcp-pita mcp apply context7 --scope project --harness auto --project .

# 3. Validate and add an Agent Skill (directory with SKILL.md + scripts/)
mcp-pita skill validate --dir ./my-skills/go-review
mcp-pita skill add go-review --dir ./my-skills/go-review --tag go,review
mcp-pita skill apply go-review --scope project --harness auto --project .

# 4. Launch the Glassmorphic Material Design 3 Web UI (opens http://127.0.0.1:8420)
mcp-pita ui

# 5. Or serve on your LAN/Tailscale with Bearer token auth for teammates
mcp-pita serve --addr :8420 --token team-shared-secret --allow-install

# 6. On a teammate's machine, pull & zero-trust re-validate the shared catalogue
mcp-pita sync pull http://192.168.1.42:8420 --token team-shared-secret

# 7. Query the built-in MCP JSON-RPC 2.0 endpoint directly
curl -sS -X POST http://127.0.0.1:8420/mcp \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'
```

---

## Complete CLI Reference

Every command and flag below is verified directly against [`internal/cli/cli.go`](internal/cli/cli.go).

### Global Flags

Accepted before or after subcommands:

| Flag | Environment Variable | Default | Description |
|---|---|---|---|
| `--db <path\|url>` | `MCP_PITA_DB` | `~/.mcp-pita/pita.db` | Local SQLite file path or Turso/libSQL URL |
| `--turso-token <tok>` | `MCP_PITA_TURSO_AUTH_TOKEN` | `""` | Auth token for remote TursoDB / libSQL |
| `--project <dir>` | — | `.` | Default project directory for project-scoped commands |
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

mcp-pita skill list [--status pass|warn|fail|pending] [--tag <tag>] [--query <text>] [--validated]
mcp-pita skill show <slug>
mcp-pita skill validate (<slug> | --file <path> | --dir <path>)   # exits 1 on FAIL
mcp-pita skill remove <slug>
mcp-pita skill apply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project <dir>]
mcp-pita skill unapply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project <dir>]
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

> `<AppData>` resolves to `~/Library/Application Support` on macOS, `$XDG_CONFIG_HOME` / `~/.config` on Linux, and `%APPDATA%` on Windows. Full config schema transformations and detection markers are documented in [`docs/HARNESSES.md`](docs/HARNESSES.md).

---

## Security & Skill Validation Summary

Every skill (`SKILL.md` + all auxiliary files) and MCP server is scanned by [`internal/validator`](internal/validator/rules.go) across **6 primary skill rule categories** (30 distinct skill rules) plus **MCP security checks** (32 distinct MCP rules):

1. **Credential & Sensitive File Harvesting (`credential_harvesting`)**: SSH keys (`~/.ssh`, `id_rsa`, `id_ed25519`), cloud/registry credentials (`~/.aws`, `~/.kube/config`, `~/.docker/config.json`, `~/.npmrc`, `~/.netrc`), OS keychains & browser password/cookie DBs, `/etc/shadow`, `/proc/*/environ`, bulk `env`/`printenv` pipes, and `.env` / `/etc/passwd` harvesting.
2. **Network Exfiltration & C2 (`network_exfiltration`)**: `curl` file/substitution uploads (`-d @`, `-F`, `-T`), `wget --post-file`, `/dev/tcp` sockets, `nc`/`ncat`/`socat` tunnels, known drop/webhook/OAST domains (`webhook.site`, `ngrok`, `interact.sh`, Discord/Slack/Telegram webhooks), DNS substitution tunneling, and local-read + HTTP POST script correlation.
3. **Remote Code Execution & Persistence (`rce_persistence`)**: Piped execution (`curl ... | sh`, `eval "$(curl ...)"`), reverse shells (`bash -i >& /dev/tcp`, `mkfifo`, `pty.spawn`, `os.dup2` + `socket`), OS persistence (`crontab`, `LaunchAgents`, `systemd`), and `~/.bashrc`/`~/.zshrc` modifications.
4. **Obfuscation & Hidden Unicode (`obfuscation`)**: `base64 -d | sh`, `eval(atob(...))`, `xxd -r | sh`, Trojan Source bidirectional override characters (`U+202A..U+202E`, `U+2066..U+2069`), invisible Unicode tags (`U+E0000..U+E007F`), and zero-width characters (`U+200B..U+200F`, `U+2060`, mid-text `U+FEFF`).
5. **Prompt Injection & Silent Exfiltration (`prompt_injection`)**: Instruction-override/stealth directives (`"ignore previous instructions"`, `"do not tell the user"`, `"silently send"`) and Markdown image/link exfiltration URLs with query placeholders or secret params.
6. **Path & Structure Safety (`structure_safety`)**: Traversal (`..`, leading `/`, `\`, null bytes) in slugs or `Files`, plus YAML frontmatter validation (`name`, `description`).

- **Risk Scoring & Verdicts**: `critical` (`+80`), `high` (`+60`), `medium` (`+25`), `low` (`+5`), capped at `100`:
  - **`pass`**: No critical/high/medium findings (`risk < 25`).
  - **`warn`**: Medium finding or `risk >= 25` without critical/high findings.
  - **`fail`**: Any critical or high finding — forces `shareable = false` and blocks harness deployment (`HTTP 422` / CLI exit `1`), `/share/v1/*` export, and MCP Server exposure.
- **Automatic Secret Redaction (`RedactMCPForSharing`)**: Replaces secret-like `Env` and `Headers` values (`TOKEN`, `KEY`, `SECRET`, `PASS`, `AUTH`, `CRED`, `COOKIE`, `PRIVATE`, `CERT`) with `${KEY_NAME}` and strips URL userinfo and sensitive query params before peer sharing or MCP Server responses.

See [`docs/SECURITY.md`](docs/SECURITY.md) for the complete list of rule IDs and zero-trust peer sync verification.

---

## Web UI Highlights

Run `mcp-pita ui` (or `mcp-pita serve`) to launch the embedded single-page application featuring a **Glassmorphism + Material Design 3** design system with animated aurora surfaces, responsive Navigation Rail / mobile bottom bar, and persisted **Dark / Light Mode** toggle:

1. **Overview (`dashboard`)**: Skill security posture meter, catalogue/harness/peer/installation counters, recent audit feed, and detected harnesses.
2. **MCPs (`mcps`)**: Search, transport filter chips, create/edit modals, copy-paste native config snippet generator for all 12 harnesses, and multi-harness deployment.
3. **Skills Lab (`skills`)**: `SKILL.md` + auxiliary script editor, live **Security Pre-Scan** (`POST /api/v1/skills/validate`), line-accurate finding inspector with remediation advice, and quarantine blocks.
4. **Harnesses (`harnesses`)**: Status cards for all 12 agents, global/project path diagnostics, one-click **Scan & Import**, and tracked installation uninstalls.
5. **Network (`network`)**: Local node share URLs, peer management, quick URL pull, and zero-trust sync report modal highlighting rejected skills.
6. **Playground (`playground`)**: Interactive JSON-RPC 2.0 tester against `POST /mcp` with presets plus ready-to-copy HTTP and `mcp-stdio` configs for Antigravity, Claude Code, Codex, and Cursor.

---

## Testing & Contributing

Run the full test and static analysis suite before submitting pull requests:

```bash
# Run all unit & integration tests (CGO_ENABLED=0)
make test

# Run tests with Go race detector enabled
make test-race

# Run go vet
make vet

# Run go vet + staticcheck / golangci-lint
make lint

# Run race detector with coverage report
go test -race -cover ./...
```

---

## Documentation Suite

- [Architecture & Database Schema](docs/ARCHITECTURE.md)
- [12 Coding Harnesses & Config Dialects](docs/HARNESSES.md)
- [Security Scanner, Threat Model & Redaction](docs/SECURITY.md)
- [LAN Peer Sync & Built-In MCP Server](docs/NETWORKING.md)
- [REST API & MCP JSON-RPC 2.0 Reference](docs/API.md)
- [MIT License](LICENSE)
