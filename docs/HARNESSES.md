# Supported AI Coding Harnesses

MCP PITA supports **13 frontier AI coding harnesses** out of the box via [`internal/harness`](../internal/harness/adapters.go), plus deep project/workspace discovery and configuration for **Orca** via [`internal/orca`](../internal/orca/discover.go). Each harness adapter knows its exact global and project-scoped configuration paths across macOS, Linux, and Windows, its native config format (`json` or `toml`), its schema dialect, its Agent Skills directories, and its project auto-detection markers.

---

## Overview Matrix

| # | Harness ID | Name | Vendor | Format | Root Key | Global MCP Path | Project MCP Path | Global Skills Dir | Project Skills Dir | Project Markers |
|---|---|---|---|---|---|---|---|---|---|---|
| 1 | `antigravity` | Google Antigravity | Google | JSON | `mcpServers` | `~/.gemini/antigravity/mcp_config.json` | `.agents/mcp_config.json` | `~/.agents/skills` | `.agents/skills` | `.agents`, `.agent`, `.antigravity` |
| 2 | `claude-code` | Claude Code | Anthropic | JSON | `mcpServers` | `~/.claude.json` | `.mcp.json` | `~/.claude/skills` | `.claude/skills` | `.claude`, `.mcp.json`, `CLAUDE.md` |
| 3 | `claude-desktop` | Claude Desktop | Anthropic | JSON | `mcpServers` | `<AppData>/Claude/claude_desktop_config.json` | *Unsupported* | *Unsupported* | *Unsupported* | *None* |
| 4 | `codex` | OpenAI Codex CLI | OpenAI | TOML | `mcp_servers` | `~/.codex/config.toml` | `.codex/config.toml` | `~/.codex/skills` | `.codex/skills` | `.codex`, `AGENTS.md` |
| 5 | `gemini-cli` | Gemini CLI | Google | JSON | `mcpServers` | `~/.gemini/settings.json` | `.gemini/settings.json` | `~/.gemini/skills` | `.gemini/skills` | `.gemini`, `GEMINI.md` |
| 6 | `cursor` | Cursor | Anysphere | JSON | `mcpServers` | `~/.cursor/mcp.json` | `.cursor/mcp.json` | `~/.cursor/skills` | `.cursor/skills` | `.cursor`, `.cursorrules` |
| 7 | `windsurf` | Windsurf | Codeium | JSON | `mcpServers` | `~/.codeium/windsurf/mcp_config.json` | `.windsurf/mcp_config.json` | `~/.codeium/windsurf/skills` | `.windsurf/skills` | `.windsurf`, `.windsurfrules` |
| 8 | `vscode-copilot` | VS Code / GitHub Copilot | Microsoft / GitHub | JSON | `servers` | `<AppData>/Code/User/mcp.json` | `.vscode/mcp.json` | `~/.copilot/skills` | `.github/skills` | `.vscode`, `.github/copilot-instructions.md` |
| 9 | `opencode` | OpenCode | SST / Anomaly | JSON | `mcp` | `~/.config/opencode/opencode.json` | `opencode.json` | `~/.config/opencode/skills` | `.opencode/skills` | `opencode.json`, `.opencode` |
| 10 | `cline` | Cline | Cline | JSON | `mcpServers` | `<AppData>/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json` | `.cline/mcp.json` | `~/.cline/skills` | `.cline/skills` | `.cline`, `.clinerules` |
| 11 | `roo-code` | Roo Code | Roo Code | JSON | `mcpServers` | `<AppData>/Code/User/globalStorage/rooveterinaryinc.roo-cline/settings/mcp_settings.json` | `.roo/mcp.json` | `~/.roo/skills` | `.roo/skills` | `.roo`, `.roorules` |
| 12 | `zed` | Zed | Zed Industries | JSON | `context_servers` | `~/.config/zed/settings.json` | `.zed/settings.json` | `~/.config/zed/skills` | `.zed/skills` | `.zed` |
| 13 | `orca` | Orca | Orca | JSON | `mcpServers` | `~/.orca/mcp.json` | `.orca/mcp.json` | `~/.agents/skills` | `.agents/skills` | `.orca`, `orca.yaml`, `.orca/mcp.json` |

---

## Cross-Platform `<AppData>` Path Resolution

For harnesses that store global configuration inside the OS application support / config directory (`claude-desktop`, `vscode-copilot`, `cline`, `roo-code`), [`NewDefaultRegistry`](../internal/harness/harness.go) resolves `<AppData>` dynamically per operating system:

| Operating System | Go `runtime.GOOS` | `<AppData>` Resolution | Example (`claude-desktop`) |
|---|---|---|---|
| **macOS** | `darwin` | `~/Library/Application Support` | `~/Library/Application Support/Claude/claude_desktop_config.json` |
| **Linux / BSD** | `linux` | `$XDG_CONFIG_HOME` or `~/.config` | `~/.config/Claude/claude_desktop_config.json` |
| **Windows** | `windows` | `%APPDATA%` (fallback `~/AppData/Roaming`) | `%APPDATA%\Claude\claude_desktop_config.json` |

All other harnesses resolve relative to `$HOME` (`os.UserHomeDir()`), including `~/.config/opencode/...` and `~/.config/zed/...` across platforms.

---

## Global & Project Detection Rules

MCP PITA detects active harnesses without modifying any files:

- **Project Detection (`DetectProject`)**: Checks whether any of a harness's `ProjectMarkers` exist inside the target project directory. For example, a repository containing `.agents/` and `.mcp.json` automatically detects both `antigravity` and `claude-code`.
- **Global Detection (`DetectGlobal`)**: Checks whether the harness's global config file, parent directory, or skills directory exists in the user's environment, with targeted guards against false positives:
  - **`claude-code`**: Checks `~/.claude.json`, `~/.claude`, or `~/.claude/skills` explicitly (never checks `$HOME` itself, even though `~/.claude.json` resides directly in `$HOME`).
  - **`gemini-cli`**: Checks `~/.gemini/settings.json`, `~/.gemini/skills`, or other entries in `~/.gemini/`, **explicitly ignoring** `~/.gemini` when its only subdirectory is `antigravity/` so Antigravity installations do not falsely trigger `gemini-cli`.
  - **`antigravity`**: Checks `~/.gemini/antigravity`, `~/.gemini/antigravity/mcp_config.json`, `~/.agents`, or `~/.agents/skills`.
  - **`vscode-copilot` / `cline` / `roo-code`**: Checks both the VS Code user/extension `globalStorage` path and the harness's global skills folder (`~/.copilot`, `~/.cline`, `~/.roo`).
  - **`orca`** (`OrcaGlobalDetected`): Checks strictly inside the injected `Env` (`~/.orca`, `~/.orca/mcp.json`, `~/orca/workspaces`, `~/orca/projects`, or `<AppData>/orca`) and never inspects host-level app bundles such as `/Applications/Orca.app`, keeping `DetectGlobal()` hermetic in isolated test environments.
- **Target Resolution (`--harness auto` / `all` / explicit IDs)**:
  - `auto` resolves to `DetectProject(projectDir)` in `project` scope or `DetectGlobal()` in `global` scope. If none are detected, MCP PITA returns a clear error listing all 13 supported IDs.
  - `all` resolves to every harness supporting the requested scope (13 harnesses for `global`, 12 for `project` since `claude-desktop` is global-only).

---

## Config Schema Dialects & Concrete Transformations

MCP PITA stores each MCP server once in its canonical `models.MCPServer` representation and transforms it into each harness's exact schema dialect when applying or rendering snippets.

Consider this canonical stdio + HTTP example in MCP PITA:

**Canonical Stdio Server (`context7`)**:
- `transport`: `stdio`
- `command`: `npx`
- `args`: `["-y", "@upstash/context7-mcp"]`
- `env`: `{"CONTEXT7_API_KEY": "ctx-live-123", "NODE_ENV": "production"}`

**Canonical Remote Server (`remote-docs`)**:
- `transport`: `http`
- `url`: `https://mcp.example.com/mcp`
- `headers`: `{"Authorization": "Bearer tok-123"}`

### 1. Standard Schema (`schemaStandard`)
Used by: `antigravity`, `claude-code`, `claude-desktop`, `gemini-cli`, `cursor`, `windsurf`, `cline`, `roo-code`, `orca` (root key: `"mcpServers"`).

```json
{
  "mcpServers": {
    "context7": {
      "command": "npx",
      "args": ["-y", "@upstash/context7-mcp"],
      "env": {
        "CONTEXT7_API_KEY": "ctx-live-123",
        "NODE_ENV": "production"
      }
    },
    "remote-docs": {
      "type": "http",
      "url": "https://mcp.example.com/mcp",
      "headers": {
        "Authorization": "Bearer tok-123"
      }
    }
  }
}
```
*(Optional `cwd` is emitted on `stdio` entries when non-empty; empty `args`, `env`, and `headers` are omitted.)*

### 2. VS Code / GitHub Copilot (`schemaVSCode`)
Used by: `vscode-copilot` (root key: `"servers"`). Always emits an explicit `"type"` field (`"stdio"`, `"http"`, or `"sse"`).

```json
{
  "servers": {
    "context7": {
      "type": "stdio",
      "command": "npx",
      "args": ["-y", "@upstash/context7-mcp"],
      "env": {
        "CONTEXT7_API_KEY": "ctx-live-123",
        "NODE_ENV": "production"
      }
    },
    "remote-docs": {
      "type": "http",
      "url": "https://mcp.example.com/mcp",
      "headers": {
        "Authorization": "Bearer tok-123"
      }
    }
  }
}
```

### 3. OpenCode (`schemaOpenCode`)
Used by: `opencode` (root key: `"mcp"`). Combines `command` and `args` into a single array, uses `"type": "local"` / `"remote"`, uses `"environment"` instead of `"env"`, and includes `"enabled": true`.

```json
{
  "mcp": {
    "context7": {
      "type": "local",
      "command": ["npx", "-y", "@upstash/context7-mcp"],
      "environment": {
        "CONTEXT7_API_KEY": "ctx-live-123",
        "NODE_ENV": "production"
      },
      "enabled": true
    },
    "remote-docs": {
      "type": "remote",
      "url": "https://mcp.example.com/mcp",
      "headers": {
        "Authorization": "Bearer tok-123"
      },
      "enabled": true
    }
  }
}
```

### 4. Zed (`schemaZed`)
Used by: `zed` (root key: `"context_servers"`). Nests `path`, `args`, and `env` inside a `"command"` object alongside `"settings": {}` for stdio servers.

```json
{
  "context_servers": {
    "context7": {
      "command": {
        "path": "npx",
        "args": ["-y", "@upstash/context7-mcp"],
        "env": {
          "CONTEXT7_API_KEY": "ctx-live-123",
          "NODE_ENV": "production"
        }
      },
      "settings": {}
    },
    "remote-docs": {
      "url": "https://mcp.example.com/mcp",
      "headers": {
        "Authorization": "Bearer tok-123"
      }
    }
  }
}
```

### 5. OpenAI Codex CLI (`schemaCodex`)
Used by: `codex` (TOML format, root table: `[mcp_servers.<slug>]`). Uses `enabled = true`, `[mcp_servers.<slug>.env]`, and `[mcp_servers.<slug>.http_headers]`.

```toml
[mcp_servers.context7]
command = "npx"
args = ["-y", "@upstash/context7-mcp"]
enabled = true

[mcp_servers.context7.env]
CONTEXT7_API_KEY = "ctx-live-123"
NODE_ENV = "production"

[mcp_servers.remote-docs]
url = "https://mcp.example.com/mcp"
enabled = true

[mcp_servers.remote-docs.http_headers]
Authorization = "Bearer tok-123"
```

---

## Non-Destructive Key Preservation & Atomic Edits

Many harnesses share a single config file with editor settings, UI themes, model defaults, and unrelated servers (for example, `~/.claude.json`, `~/.gemini/settings.json`, `~/.config/zed/settings.json`, `opencode.json`, and `~/.codex/config.toml`).

MCP PITA enforces strict non-destructive editing in [`internal/harness/config_io.go`](../internal/harness/config_io.go):

1. **Before**: Existing `settings.json` (even JSONC with `//` comments, `/* */` block comments, and trailing commas):
   ```jsonc
   {
     // User preferences preserved untouched
     "theme": "One Dark",
     "model": "gemini-2.5-pro",
     "mcpServers": {
       "existing-server": {
         "command": "uvx",
         "args": ["mcp-server-fetch"]
       }
     }
   }
   ```
2. **Apply `context7` to `gemini-cli`**:
   MCP PITA parses the existing file into `map[string]any`, preserves `"theme"`, `"model"`, and `"existing-server"`, inserts/updates only `"context7"`, writes to `.mcp-pita-*.tmp` in the same directory with preserved file mode, calls `fsync()`, and atomically replaces the target via `os.Rename`.
3. **After**:
   ```json
   {
     "theme": "One Dark",
     "model": "gemini-2.5-pro",
     "mcpServers": {
       "context7": {
         "command": "npx",
         "args": [
           "-y",
           "@upstash/context7-mcp"
         ]
       },
       "existing-server": {
         "command": "uvx",
         "args": [
           "mcp-server-fetch"
         ]
       }
     }
   }
   ```
4. **Safety on Invalid Configs**: If an existing config file contains invalid JSON/TOML or a non-object root (e.g. an array), MCP PITA aborts immediately with a descriptive parse error without touching disk.
5. **Skill Directory Atomicity**: In [`internal/harness/skill_io.go`](../internal/harness/skill_io.go), skills are validated strictly against path traversal, staged into a sibling temporary directory (`.mcp-pita-skill-<slug>-*`), and atomically swapped into `<skillsDir>/<slug>/` with rollback recovery if an existing version is being replaced.

---

## Reverse Scanning & Importing (`harness scan --import`)

Already configured MCP servers and skills inside Claude Code, Antigravity, Cursor, Codex, OpenCode, Zed, or any other harness? You can reverse-import them into your MCP PITA catalogue:

```bash
# Preview what is configured in auto-detected global harnesses
mcp-pita harness scan --harness auto --scope global

# Scan a specific harness in the current project and import into the catalogue
mcp-pita harness scan --harness codex --scope project --project . --import

# Import from all detected global harnesses
mcp-pita harness scan --harness auto --scope global --import
```

During reverse scanning (`Registry.ScanHarness`):
- **MCP Servers**: Parses `mcpServers`, VS Code `servers`, OpenCode `mcp` (normalizing `environment` and `command` slice), Zed `context_servers` (handling nested `command.path` and flat strings), and Codex TOML `mcp_servers` (reading `http_headers` or `headers`). Also recognizes `serverUrl` / `httpUrl` and `streamablehttp` / `streamable-http` aliases.
- **Skills**: Walks `<skillsDir>/<slug>/`, reads `SKILL.md` (extracting YAML frontmatter `name`, `description`, `version`, `author` including `metadata.*`), loads auxiliary files while skipping hidden directories (`.git`), `.DS_Store`, and symlinks, and computes `SHA256`.
- **Automatic Validation on `--import`**: Every imported MCP server and skill passes through `validator.ValidateMCP` / `validator.ValidateSkill` before being stored. Any skill failing static security checks is quarantined (`validation_status = "fail"`, `shareable = false`) and blocked from re-deployment or peer sharing.

---

## Orca Project & Workspace Discovery and Configuration (`internal/orca`)

In addition to treating `orca` as the 13th harness adapter (`.orca/mcp.json`, `~/.orca/mcp.json`, `.agents/skills`, `~/.agents/skills`), MCP PITA integrates directly with **Orca** projects, repositories, and worktree workspaces via [`internal/orca/discover.go`](../internal/orca/discover.go) and [`internal/orca/configure.go`](../internal/orca/configure.go).

### 1. Hybrid Discovery (`CLI` + `~/orca` Filesystem Merge)

[`orca.NewClient`](../internal/orca/discover.go) normalizes `harness.Env` via `harness.NormalizeEnv`, searches `PATH` for `orca`, and falls back to `/Applications/Orca.app/Contents/Resources/bin/orca` only when `env.HomeDir` matches `os.UserHomeDir()` (keeping test environments isolated from any live host Orca runtime).

`Client.Discover(ctx, DiscoverOptions{ProjectFilter, IncludeArchived, LocalOnly})` combines two sources:

1. **Orca CLI JSON Queries** (when `OrcaBin` or a custom `Runner` is available):
   - Executes `orca project list --json`, `orca repo list --json`, `orca worktree list --json`, `orca mcp list --json`, and `orca skills installed --json`, decoding Orca's `{"ok": true, "result": ...}` envelope.
   - Populates `Projects` (`OrcaProject`), `Repos` (`OrcaRepo`), `Workspaces` (`OrcaWorkspace`, including `CreatedWithAgent`, `Branch`, `Status`, `IsLocal`, `IsMainWorktree`, `IsArchived`), `HostMCPCount`, and `InstalledSkillCount`.
   - CLI failures are non-fatal: errors are recorded in `OrcaDiscovery.Warnings` and discovery seamlessly falls back to filesystem scanning.
2. **Filesystem Enrichment & Fallback**:
   - Scans `~/orca/projects` and `~/orca/workspaces/<project>/<workspace>` inside `env.HomeDir` (ignoring hidden entries starting with `.`, such as `.orca-preparing` or `.DS_Store`).
   - Adds any local projects, repos, or workspace directories missing from CLI output (`IsLocal = true`), resolves `ProjectName`, counts `WorkspaceCount` per project, applies `ProjectFilter` / `IncludeArchived` / `LocalOnly` filters, sorts deterministically, and sets `DiscoveryMode` to `"cli+fs"`, `"cli"`, or `"filesystem"`.
3. **Workspace Capability Inspection**:
   - For every local workspace whose `Path` exists on disk, runs `reg.DetectProject(ws.Path)` (`DetectedHarnesses`) and calls `reg.ScanHarness(..., ScopeProject, ws.Path)` across `"orca"` (`.orca/mcp.json`, `.agents/skills`) plus any project-scoped detected harnesses to populate deduplicated, sorted `ConfiguredMCPs` and `InstalledSkills`.

### 2. Workspace Configuration (`ConfigureWorkspace`)

[`orca.ConfigureWorkspace`](../internal/orca/configure.go) provisions validated MCP servers and skills into a local Orca workspace across both Orca's native layout and the workspace's agent harnesses:

1. **Workspace Selector Matching**:
   - Resolves `req.Workspace` against local discovered workspaces in order: exact `ID` -> cleaned `Path` -> `<project>/<workspace>` (`ProjectName/DisplayName` or directory basename, exact then case-insensitive) -> `DisplayName` / directory basename (exact then case-insensitive), falling back to any existing local directory path.
   - Remote SSH workspaces (`!ws.IsLocal`) and non-existent paths are rejected with a descriptive error.
2. **Target Harness Resolution**:
   - When `req.Harnesses` is explicitly specified, validates each harness ID and verifies `SupportsScope(ScopeProject)`.
   - Otherwise automatically targets:
     1. **`orca`** (`.orca/mcp.json` and `.agents/skills`)
     2. **`ws.CreatedWithAgent`** (when `req.IncludeWorkspaceAgent` is `true`, mapped via `mapAgentToHarness`: `antigravity` -> `antigravity`, `claude`/`claude-code`/`claude code` -> `claude-code`, `codex` -> `codex`, `gemini`/`gemini-cli`/`gemini cli` -> `gemini-cli`, `cursor` -> `cursor`, `opencode` -> `opencode`, or matching project-scoped harness ID)
     3. **`ws.DetectedHarnesses`** (all project-scoped harnesses detected in the workspace directory, deduplicated in deterministic order)
3. **Security Gate, Removal & Store Tracking**:
   - Enforces `m.Validated == true` for MCP servers in `req.MCPs` and strictly refuses `StatusFail` skills in `req.Skills` (recording them in `OrcaConfigureResult.BlockedSkills`; `StatusPending` skills are statically validated first via `validator.ValidateSkill`).
   - Applies `MCPs`/`Skills` and removes `RemoveMCPs`/`RemoveSkills` across every target harness, updates `Store` installation records (`ScopeProject`, `ProjectPath = ws.Path`), logs an `"orca_configure"` audit entry, and refreshes `res.Workspace` capabilities.

---

## Agent-Assisted Skill Security Scanning (`internal/agentscan`)

Beyond deploying MCP servers and skills *to* coding harnesses, MCP PITA v2 can also use locally installed coding agent CLIs *as* sandboxed behavioral security reviewers via [`internal/agentscan`](../internal/agentscan/drivers.go) and [`internal/terminal`](../internal/terminal/pty_runner.go).

### Supported Scanner CLIs & Detection Priority

`agentscan.DetectAgents()` probes the local `PATH` (plus `MCP_PITA_AGENT_SCANNER_CMD` first when set) in deterministic priority order:

| Priority | CLI Binary / Env | Harness ID | Invocation Inside Sandboxed PTY |
|---|---|---|---|
| 1 | `$MCP_PITA_AGENT_SCANNER_CMD` | `custom` | `/bin/sh -c "$MCP_PITA_INTERNAL_CUSTOM_CMD" < "$MCP_PITA_SCAN_PROMPT_FILE"` (also sets `MCP_PITA_SCAN_PROMPT` when `<= 256 KiB`) |
| 2 | `agy` | `antigravity` | `agy --output-format text --sandbox --disable-slash-commands --mode plan --print=<review-prompt>` (also handles `agy`, `antigravity`, `gemini`, `gemini-cli` selector aliases) |
| 3 | `claude` | `claude-code` | `claude -p <review-prompt> --output-format text` (strips `CLAUDECODE=` env var) |
| 4 | `codex` | `codex` | `codex exec <review-prompt>` |
| 5 | `opencode` | `opencode` | `opencode run <review-prompt>` |
| 6 | `cursor-agent` | `cursor` | `cursor-agent -p <review-prompt> --output-format text` |

### How Harness-Powered Skill Scanning Works

1. **Non-Blocking Discovery**: If none of the 5 CLIs (`agy`, `claude`, `codex`, `opencode`, `cursor-agent`) are installed and `MCP_PITA_AGENT_SCANNER_CMD` is unset, `Scanner.ScanSkill` returns `status: "skipped_no_agent"` immediately so static validation still succeeds without error.
2. **Isolated Temp Directory & `libghostty-vt` PTY**: Every scan runs inside a fresh empty `os.MkdirTemp("", "mcp-pita-agentscan-*")` working directory attached to a `120x40` pseudo-terminal (`creack/pty` + embedded `libghostty-vt`), with a `60s` default timeout and `SIGTERM` -> `SIGKILL` process-group teardown.
3. **Boundary-Isolated Audit Prompt**: `BuildReviewPrompt` wraps `SKILL.md` and auxiliary files inside `<untrusted_skill_payload nonce="...">...</untrusted_skill_payload>` tags so prompt-injection attempts inside untrusted skills cannot hijack the reviewing harness.
4. **Live Status Surface**: `GET /api/v1/scanner/agents`, `mcp-pita scanner status`, and the Web UI top-bar badge (`libghostty · N CLIs`) expose `ghostty_version` and all detected scanner CLIs.

See [`docs/SECURITY.md`](SECURITY.md) for full Dual Skill Validation rules, `MergeValidation` behavior, and Ghostty transcript capture.

---

## Google Antigravity Plugins (`internal/plugins`)

Alongside `antigravity`'s standard MCP config (`~/.gemini/antigravity/mcp_config.json` / `.agents/mcp_config.json`) and skills directories (`~/.agents/skills` / `.agents/skills`), MCP PITA manages full **Google Antigravity plugin bundles** via [`internal/plugins`](../internal/plugins/deploy.go):

- **Global User Plugins**: `~/.gemini/config/plugins/<slug>/`
- **Project-Scoped Plugins**: `<project_dir>/.agents/plugins/<slug>/`
- **Built-In Plugins** *(optional read-only inspection via `--include-builtin`)*: Bundled Antigravity plugins discovered under the user or IDE config root without allowing mutation or deletion.

Each bundle follows Antigravity's directory layout:
- `plugin.json` (discovery also reads `.antigravity-plugin/plugin.json` or `.gemini-plugin/plugin.json`): Name, `displayName`, semver `version`, description, author, homepage/repository, `suggestedPrompts`
- `mcp_config.json` (discovery also reads `mcp.json`): Bundled stdio/HTTP/SSE MCP servers (automatically secret-redacted on peer export or read-only MCP tool responses)
- `skills/<skill>/SKILL.md`: Validated agent skills & auxiliary files
- `agents/*.md`, `rules/*.md`, and `hooks.json` (`hooks/hooks.json` supported on discovery): Persona agents, instruction rules, and lifecycle hooks scanned statically for dangerous shell pipelines, exfiltration, or obfuscation prior to storage or installation.

---

## Cross-Platform MCP Dependency Mapping & Dynamic Installation (`internal/deps`)

Stdio MCP servers frequently depend on external CLI runtimes (`npx`/`node`, `uvx`/`uv`, `pipx`/`pip`, `docker`, `go`, `cargo`, etc.) or host binaries. [`internal/deps`](../internal/deps/resolver.go) keeps MCP PITA self-contained (zero-CGO pure Go) across **macOS**, **Linux**, and **Windows**:

1. **Automatic & Explicit Dependency Mapping**:
   - **Auto-Inference**: Inspects `command` and `args` (including wrapper `.cmd` / `.exe` names) for common runtimes (`npx` -> `npm` + `node`, `uvx` -> `uv`, `pipx`, `pnpm`, `bunx`, `docker`, etc.).
   - **Explicit Overrides**: Stores typed `MCPDependency` rules (`name`, `kind`, `check_cmd`, `min_version`, `package`, `packages` per-manager map, `install_hint`, `optional`) on any `MCPServer`.
2. **Dynamic Host Probing & Package Manager Resolution**:
   - Detects `GOOS`, `GOARCH`, default interactive shell (`zsh`/`bash`/`sh` on Unix, `pwsh`/`powershell`/`cmd` on Windows), elevation (`uid==0` / `sudo -n true` on Unix, Administrator membership via Windows shell/SID check), and available package managers:
     - **macOS (`darwin`)**: `brew` (Homebrew), `port` (MacPorts)
     - **Linux (`linux`)**: `apt` (`apt-get`), `dnf`, `yum`, `pacman`, `zypper`, `apk`, `nix`
     - **Windows (`windows`)**: `winget`, `scoop`, `choco` (Chocolatey)
     - **Cross-Platform Ecosystems**: `npm`, `pnpm`, `bun`, `uv`, `pipx`, `pip`/`pip3`, `go`, `cargo`
3. **Safe Argv-Only Execution**:
   - Validates package identifiers strictly against an allowlist regex before building commands (`exec.Command` argv slice—never `/bin/sh -c` or `cmd.exe /c`), supports `--dry-run` preview planning, and verifies satisfaction post-install.
