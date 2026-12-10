# Networking, Peer Sync & Built-In MCP Server

MCP PITA acts both as a **peer-to-peer catalogue & knowledge hub** over LAN/VPN networks and as an **MCP (Model Context Protocol) JSON-RPC 2.0 server** that coding agents can query directly for semantic capability discovery, blank-agent context bootstrapping, persistent memory & graph links, role personas, validated skills, security pre-scans, and optional self-installation.

---

## 1. Peer-to-Peer Catalogue Sharing

Share curated, validated MCP servers, safe Skills, Role personas, and non-expired Memories across workstations on your LAN, Tailscale tailnet, or WireGuard mesh without manual config copying or leaking API keys.

### Starting the Share & Web Server

Run `mcp-pita serve` on the host node:

```bash
# Listen on all interfaces on port 8420 with Bearer token authentication
mcp-pita serve --addr :8420 --token my-team-secret-token --node-name studio-mac
```

When listening on a wildcard address (`""`, `0.0.0.0`, `::`, `[::]`), [`network.LocalShareURLs`](../internal/network/sync.go) automatically discovers active non-loopback IPv4 interfaces and prints reachable peer URLs (for example `http://localhost:8420` and `http://192.168.1.42:8420`).

### Bearer Token Authentication on `/share/v1/*`

- When `--token` is provided to `mcp-pita serve` (or `mcp-pita ui`), every request to `/share/v1/*` (`GET /share/v1/manifest`, `/share/v1/catalogue`, `/share/v1/mcps`, `/share/v1/skills`) requires:
  ```http
  Authorization: Bearer <token>
  ```
- Unauthorized requests receive `401 Unauthorized`.
- If `--token` is omitted, `/share/v1/*` is open on the bound address (recommended only for trusted localhost or private WireGuard/Tailscale interfaces).
- On the client side, saved peer tokens are stored in the local `peers` table (`api_token`) and marked `json:"-"` in [`models.SyncPeer`](../internal/models/models.go) so API tokens are never serialized in JSON API responses or UI views.

### Managing Peers & Pulling Catalogues

On a second workstation, pull directly by URL or register a named peer:

```bash
# One-off pull from a peer URL
mcp-pita sync pull http://192.168.1.42:8420 --token my-team-secret-token

# Register a named peer for repeated syncs
mcp-pita sync peer add studio-mac http://192.168.1.42:8420 --token my-team-secret-token --auto

# List configured peers (shows has_token, last_sync_at, last_status)
mcp-pita sync peer list

# Pull from a saved peer by name or ID
mcp-pita sync pull studio-mac

# Pull from ALL configured peers
mcp-pita sync pull

# Remove a saved peer (previously imported catalogue items remain locally)
mcp-pita sync peer remove studio-mac
```

### Zero-Trust Sync, Re-Embedding & Verification Flow

Every `sync pull` executes a strict zero-trust pipeline between [`BuildShareBundle`](../internal/network/sync.go) on the publisher and [`PullFromPeerWithEmbedder`](../internal/network/sync.go) (or [`PullFromPeer`](../internal/network/sync.go)) on the consumer, recomputing vector embeddings locally for every imported MCP server, Skill, Role, and Memory so semantic search always aligns with the consumer node's configured embedding model:

```mermaid
sequenceDiagram
    autonumber
    participant Client as Consumer Node (mcp-pita)
    participant Peer as Publisher Node (/share/v1/catalogue)
    participant Val as Local Validator
    participant Emb as Local Embedder (384-dim)
    participant DB as Local Store (SurrealDB)

    Client->>Peer: GET /share/v1/catalogue (Bearer token)
    Peer->>Peer: Filter Shareable MCPs, pass or warn Skills, Roles, and non-expired Memories
    Peer->>Peer: RedactMCPForSharing (Env and Headers to placeholders, strip URL creds)
    Peer-->>Client: 200 OK CatalogueBundle (MCPs, Skills, Roles, Memories)

    loop Each Skill in Bundle
        Client->>Client: Normalize slug and compute local SHA256(Content, Files)
        alt SHA256 mismatch
            Client->>Client: Reject into SyncResult.SkillsRejected (sha256 mismatch)
        else SHA256 verified
            Client->>Val: ValidateSkill(skill) (ignores remote validation_status)
            alt StatusFail
                Client->>Client: Reject into SyncResult.SkillsRejected (rule IDs and risk score)
            else StatusPass or StatusWarn
                Client->>Emb: Embed(TextForSkill)
                Client->>DB: UpsertSkill with local vector (Source = peer URL)
            end
        end
    end

    loop Each MCP in Bundle
        Client->>Val: RedactMCPForSharing and ValidateMCP(mcp)
        alt StatusFail
            Client->>Client: Record in SyncResult.Errors and skip
        else Validated
            Client->>Emb: Embed(TextForMCP)
            Client->>DB: UpsertMCP with local vector (Source = peer URL)
        end
    end

    loop Each Role and Non-Expired Memory in Bundle
        Client->>Emb: Embed(TextForRole or TextForMemory)
        Client->>DB: UpsertRole or UpsertMemory with local vector (Source = peer URL)
    end

    Client->>DB: AppendAudit("sync_pull", peerURL, summary)
```

---

## 2. Built-In MCP Server (`POST /mcp`, `GET /mcp/sse`, `mcp-stdio`)

MCP PITA exposes its own **Model Context Protocol (JSON-RPC 2.0)** server ([`internal/mcpserver`](../internal/mcpserver/server.go)) supporting protocol versions `2025-03-26` and `2024-11-05` so AI coding agents can query validated MCPs, retrieve safe skills, discover capabilities semantically, persist/recall memories, bootstrap blank agent sessions, run security pre-scans, inspect harnesses, and optionally install items themselves.

### Supported Transports

| Transport | Endpoint / Command | Notes |
|---|---|---|
| **Streamable HTTP** | `POST http://127.0.0.1:8420/mcp` | Accepts single JSON-RPC 2.0 requests and batches (up to 128 items, 4 MiB body limit). Notifications (`notifications/initialized`, etc.) return `202 Accepted` with empty body. `DELETE /mcp` returns `204 No Content`. |
| **SSE Endpoint** | `GET http://127.0.0.1:8420/mcp/sse` (or `GET /mcp`) | Emits `event: endpoint\ndata: /mcp\n\n` immediately and sends `: keepalive` comments every 15 seconds. |
| **Stdio** | `mcp-pita mcp-stdio` | Line-delimited JSON-RPC 2.0 over stdin/stdout; silent on notifications; cleanly exits on EOF or `SIGINT`/`SIGTERM`. |

### Exposed MCP Tools (19 Tools)

17 tools are enabled by default (`AllowInstall == false`); 2 deployment tools (`install_catalogue_item` and `configure_orca_workspace`) are advertised and enabled when `--allow-install` is passed:

| # | Tool Name | Purpose |
|---|---|---|
| 1 | `search_validated_mcps` | Search validated MCP servers with secret `Env`/`Headers`/URL credentials redacted (`${KEY_NAME}`). |
| 2 | `get_mcp_config` | Fetch a single validated, secret-redacted MCP server, optionally rendered in a target harness's native `json` or `toml` snippet. |
| 3 | `search_validated_skills` | Search validated skills (`pass` or `warn` only; `fail` and `pending` skills are excluded). |
| 4 | `get_validated_skill` | Retrieve a validated skill's full `SKILL.md` content, auxiliary `files`, `sha256`, and `validation` report. |
| 5 | `validate_skill_content` | Run the 30-rule static security scanner on candidate `SKILL.md` + `files` (and optional `agent_scan: true` Ghostty PTY review). |
| 6 | `list_supported_harnesses` | List all 13 supported AI coding harnesses (including `orca`), config/skill paths, and global/project detection states. |
| 7 | `detect_project_harnesses` | Detect active coding harnesses inside a target project directory. |
| 8 | `discover_capabilities` | Semantic cosine + lexical discovery across validated MCPs, `pass`/`warn` skills, roles, and non-expired memories. |
| 9 | `search_roles` | Search agent role personas by tag and lexical/semantic query. |
| 10 | `get_role` | Fetch a role persona by `slug` along with its linked SurrealDB graph relations. |
| 11 | `memory_store` | Create or update an agent memory with automatic semantic embedding and `memory_store` audit logging. |
| 12 | `memory_search` | Search memories semantically (or list by `kind`/`scope`/`project_path`/`role_slug`/`tag`) and increment `access_count`. |
| 13 | `memory_link` | Create or update a directed weighted knowledge graph edge (`RELATE ... -> relates_to -> ...`) between `memory`, `role`, `skill`, or `mcp` nodes. |
| 14 | `memory_delete` | Delete a stored memory by `slug` and append a `memory_delete` audit entry. |
| 15 | `bootstrap_agent_context` | Assemble a curated `BootstrapContext` (memories, graph relations, recommended roles, validated skills, redacted MCPs, detected harnesses) for a blank agent. |
| 16 | `import_skill_from_source` | Safely import or preview-scan skills from GitHub, `skills.sh`, raw URLs, `npx skills add`, or npm packages (zero hooks / zero `postinstall`) with automatic Dual Security Scanning. |
| 17 | `discover_orca_workspaces` | Discover Orca projects, repositories, and local/remote workspaces along with detected harnesses, configured MCPs, and installed skills. |
| 18 | `install_catalogue_item` | *(Requires `--allow-install`)* Deploy a validated MCP server or `pass`/`warn` skill to target harnesses. |
| 19 | `configure_orca_workspace` | *(Requires `--allow-install`)* Deploy or remove validated MCP servers and `pass`/`warn` skills inside a local Orca workspace across `.orca/mcp.json`, `.agents/skills`, the workspace agent harness, and detected project harnesses. |

### Exposed MCP Resources (7 Resources)

| URI | Name | MIME Type | Description |
|---|---|---|---|
| `pita://catalogue/mcps` | Validated MCP Servers | `application/json` | Validated MCP server definitions with all secrets redacted via `RedactMCPForSharing`. |
| `pita://catalogue/skills` | Validated Agent Skills | `application/json` | Validated agent skills (`pass` or `warn` only; `fail` and `pending` excluded). |
| `pita://catalogue/roles` | Agent Role Personas | `application/json` | Configured agent role personas and recommended skills/MCPs. |
| `pita://memory/global` | Global Agent Memories | `application/json` | Non-expired `global`-scope memories shared across projects. |
| `pita://bootstrap` | Default Project Bootstrap Context | `application/json` | Assembled `BootstrapContext` for the server's default `--project` directory. |
| `pita://harnesses` | Supported Coding Harnesses | `application/json` | All 13 `models.HarnessInfo` entries with paths and detection states. |
| `pita://orca/workspaces` | Orca Projects & Workspaces | `application/json` | Discovered Orca projects, repositories, local/remote workspaces, and configured MCPs/skills. |

*(Full JSON schemas for all 19 tools and 7 resources are documented in [`docs/API.md`](API.md).)*

### Optional Self-Installation (`--allow-install`)

By default, both `install_catalogue_item` and `configure_orca_workspace` MCP tools are **disabled and hidden** from `tools/list`. To allow connected coding agents to deploy validated MCPs and skills to local harnesses or Orca workspaces via MCP tool calls, pass `--allow-install`:

```bash
# HTTP + SSE with agent self-install enabled
mcp-pita serve --addr 127.0.0.1:8420 --allow-install --project /path/to/repo

# Stdio transport with agent self-install enabled
mcp-pita mcp-stdio --allow-install --project /path/to/repo
```

Even with `--allow-install`, both `install_catalogue_item` and `configure_orca_workspace` strictly refuse unvalidated MCPs and `fail`/`pending` skills (and `configure_orca_workspace` refuses remote non-local workspaces).

---

## 3. Connecting Frontier Coding Agents to MCP PITA

### Google Antigravity
Add to `~/.gemini/antigravity/mcp_config.json` (global) or `.agents/mcp_config.json` (project):

**HTTP (`serve` / `ui` running):**
```json
{
  "mcpServers": {
    "mcp-pita": {
      "type": "http",
      "url": "http://127.0.0.1:8420/mcp"
    }
  }
}
```

**Stdio:**
```json
{
  "mcpServers": {
    "mcp-pita": {
      "command": "mcp-pita",
      "args": ["mcp-stdio"]
    }
  }
}
```

### Claude Code
Add to `~/.claude.json` (global) or `.mcp.json` (project):

**HTTP:**
```json
{
  "mcpServers": {
    "mcp-pita": {
      "type": "http",
      "url": "http://127.0.0.1:8420/mcp"
    }
  }
}
```

**Stdio:**
```json
{
  "mcpServers": {
    "mcp-pita": {
      "command": "mcp-pita",
      "args": ["mcp-stdio"]
    }
  }
}
```

### OpenAI Codex CLI
Add to `~/.codex/config.toml` (global) or `.codex/config.toml` (project):

**HTTP:**
```toml
[mcp_servers.mcp-pita]
url = "http://127.0.0.1:8420/mcp"
enabled = true
```

**Stdio:**
```toml
[mcp_servers.mcp-pita]
command = "mcp-pita"
args = ["mcp-stdio"]
enabled = true
```

### Cursor
Add to `~/.cursor/mcp.json` (global) or `.cursor/mcp.json` (project):

**HTTP:**
```json
{
  "mcpServers": {
    "mcp-pita": {
      "type": "http",
      "url": "http://127.0.0.1:8420/mcp"
    }
  }
}
```

**Stdio:**
```json
{
  "mcpServers": {
    "mcp-pita": {
      "command": "mcp-pita",
      "args": ["mcp-stdio"]
    }
  }
}
```

### Orca Workspaces
Add to `~/.orca/mcp.json` (global) or `.orca/mcp.json` (workspace):

**HTTP:**
```json
{
  "mcpServers": {
    "mcp-pita": {
      "type": "http",
      "url": "http://127.0.0.1:8420/mcp"
    }
  }
}
```

**Stdio:**
```json
{
  "mcpServers": {
    "mcp-pita": {
      "command": "mcp-pita",
      "args": ["mcp-stdio"]
    }
  }
}
```

> **Tip:** You can also generate ready-to-paste client snippets for any harness in the Web UI's **Playground** view (`http://127.0.0.1:8420/#/playground`).
