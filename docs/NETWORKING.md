# Networking, Peer Sync & Built-In MCP Server

MCP PITA acts both as a **peer-to-peer catalogue & knowledge hub** over LAN/VPN networks and as an **MCP (Model Context Protocol) JSON-RPC 2.0 server** that coding agents can query directly for semantic capability discovery, blank-agent context bootstrapping, persistent memory & graph links, role personas, validated skills, security pre-scans, and optional self-installation.

---

## 1. Peer-to-Peer Catalogue Sharing

Share curated, validated MCP servers, safe Skills, Role personas, and non-expired Memories across workstations on your LAN, Tailscale tailnet, or WireGuard mesh without manual config copying or leaking API keys.

### Starting the Share & Web Server

Run `mcp-pita serve` on each host node:

```bash
# Listen on all interfaces (default :8420); enables LAN Auto-Discovery & Mesh Auto-Sync automatically
mcp-pita serve --addr :8420 --token my-team-secret-token --node-name studio-mac

# Bind directly to a specific LAN IPv4 address (bare IP defaults port to 8420)
mcp-pita serve --addr 192.168.1.42 --token my-team-secret-token

# Leading --addr or --host / --port flags also work cleanly
mcp-pita --addr 192.168.1.42:8420 serve --sync-interval 30s
mcp-pita serve --host 192.168.1.42 --port 8420 --discover --auto-sync
```

Supported `--addr` (and `MCP_PITA_ADDR`) forms normalized via [`network.NormalizeListenAddr`](../internal/network/addr.go):
- Wildcard: `""`, `:8420`, `0.0.0.0:8420`, `8420` (note: explicit IPv4 such as `0.0.0.0` or `192.168.1.42` binds `tcp4` explicitly).
- Bare IP (default port `8420`): `192.168.1.42`, `[::1]`, `::1`, `localhost`.
- URL or `host:port`: `http://192.168.1.42:8420`, `192.168.1.42:9000`.

When listening on a wildcard address (`""`, `0.0.0.0`, `::`, `[::]`), [`network.LocalShareURLs`](../internal/network/sync.go) automatically discovers active non-loopback IPv4 interfaces and prints reachable peer URLs (for example `http://localhost:8420` and `http://192.168.1.42:8420`). At startup, non-loopback binds also run an asynchronous direct self-reachability check (`CheckURLReachable`) and print an actionable firewall hint (`socketfilterfw` on macOS, `ufw`/`firewall-cmd` on Linux) if incoming LAN connections are reset.

---

## 1b. Zero-Config LAN Auto-Discovery & Multi-Host Auto-Sync

When `mcp-pita serve` binds to a non-loopback address (or whenever `--discover` / `--auto-sync` is passed), hosts on the same LAN automatically discover one another and keep their **validated MCP servers (redacted), safe skills, roles, and shareable memories** synchronized without manual IP exchange.

### Discovery Protocols ([`internal/network/discovery.go`](../internal/network/discovery.go), [`internal/network/mdns.go`](../internal/network/mdns.go))

| Protocol | Endpoint | Behavior |
|---|---|---|
| **UDP Multicast + Directed Broadcast** | `239.255.74.82:8421` (`mcp-pita-lan/1`) + interface subnet broadcasts | Sends `announce`, active `probe`, and graceful `bye` beacons with `SO_REUSEADDR`/`SO_REUSEPORT`. Peers filter out their own ephemeral `node_id` and validate sender IPs before advertising `http://<srcIP>:<http_port>`. |
| **mDNS / DNS-SD Responder** | `224.0.0.251:5353` (`_mcp-pita._tcp.local.`) | Pure-Go RFC 6762/6763 `PTR`/`SRV`/`TXT`/`A` responder & browser coexisting with macOS `mDNSResponder` / Linux `avahi-daemon` via `SO_REUSEPORT`. Disable with `--no-mdns`. |

### Multi-Host Convergence Rules ([`internal/network/autosync.go`](../internal/network/autosync.go))

1. **Immediate Join, Count-Change Wakeup & Periodic Sweep**: Joining peers (and live peers whose advertised `MCPCount`, `SkillCount`, `RoleCount`, or `MemoryCount` changes after CRUD, harness imports, or `share-all`) wake `AutoSyncManager` immediately, and background sweeps run every `--sync-interval` (default `60s`) across both discovered LAN peers and saved `auto_sync: true` peers.
2. **Conflict-Safe Freshness & Zero Ping-Pong (`PreserveNewer`)**: Equal redacted content skips re-embedding and database writes completely; newer local edits (`local.UpdatedAt > remote.UpdatedAt`) are never overwritten by older peers.
3. **Local Secret Preservation**: Pulling from peers preserves non-placeholder local `Env` / `Headers` credentials when a peer serves redacted `${KEY_NAME}` placeholders.
4. **Zero-Trust Validation Preserved**: Every incoming skill still undergoes local `SHA-256` verification and 30-rule `validator.ValidateSkill` re-scanning regardless of remote verdicts.

### Shareability Rules (`shareable`)

- `/share/v1/*` only exports items marked `shareable: true` that also pass safety gates (`validated == true` for MCPs, `pass`/`warn` for skills and Antigravity plugins, non-expired for memories).
- `mcp add`, `skill add`, `skill import`, `plugin import`, `plugin build`, and harness/plugin disk scans default safe/validated items to `shareable: true` (opt out with `--no-share` or `"shareable": false`). Failing skills/plugins and unvalidated MCPs always stay private.
- Existing private items can be promoted safely in bulk via `mcp-pita sync share-all`, `POST /api/v1/network/share-all`, or **Share All Validated Items** in the Web UI **Network** tab (`memories` remain private unless `--memories` / `{"memories": true}` is passed; pass `--no-plugins` to skip plugins).

### CLI Discovery & Mesh Flags

```bash
# Discover active LAN mcp-pita hosts without starting a server
mcp-pita sync discover --timeout 3s

# Discover LAN hosts, pin them as auto-sync peers, and pull immediately
mcp-pita sync discover --add --pull --token my-team-secret-token

# Mark existing validated MCPs, pass/warn skills, and roles shareable on a host
mcp-pita sync share-all

# Fine-tune mesh settings on serve or ui
mcp-pita serve --addr :8420 --token shared-secret --mesh-token shared-secret --sync-interval 30s
mcp-pita serve --addr 192.168.1.42 --no-discover     # disable LAN discovery
mcp-pita ui --addr 192.168.1.42 --discover --auto-sync
```

### Bearer Token Authentication on `/share/v1/*`

- When `--token` is provided to `mcp-pita serve` (or `mcp-pita ui`), every request to `/share/v1/*` (`GET /share/v1/manifest`, `/share/v1/catalogue`, `/share/v1/mcps`, `/share/v1/skills`, `/share/v1/plugins`) requires:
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

Every `sync pull` executes a strict zero-trust pipeline between [`BuildShareBundle`](../internal/network/sync.go) on the publisher and [`PullFromPeerWithEmbedder`](../internal/network/sync.go) (or [`PullFromPeer`](../internal/network/sync.go)) on the consumer, recomputing vector embeddings locally for every imported MCP server, Skill, Antigravity Plugin, Role, and Memory so semantic search always aligns with the consumer node's configured embedding model:

```mermaid
sequenceDiagram
    autonumber
    participant Client as Consumer Node (mcp-pita)
    participant Peer as Publisher Node (/share/v1/catalogue)
    participant Val as Local Validator
    participant Emb as Local Embedder (384-dim)
    participant DB as Local Store (SurrealDB)

    Client->>Peer: GET /share/v1/catalogue (Bearer token)
    Peer->>Peer: Filter Shareable MCPs, pass/warn Skills & Plugins, Roles, non-expired Memories
    Peer->>Peer: RedactMCPForSharing and RedactPluginForSharing (secrets to placeholders)
    Peer-->>Client: 200 OK CatalogueBundle (MCPs, Skills, Plugins, Roles, Memories)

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

    loop Each Antigravity Plugin in Bundle
        Client->>Client: Compute local ComputePluginSHA256 and RedactPluginForSharing
        alt SHA256 mismatch
            Client->>Client: Reject into SyncResult.PluginsRejected (sha256 mismatch)
        else SHA256 verified
            Client->>Val: ValidatePlugin(plugin) (ignores remote validation_status)
            alt StatusFail
                Client->>Client: Reject into SyncResult.PluginsRejected (rule IDs and risk score)
            else StatusPass or StatusWarn
                Client->>Emb: Embed(TextForPlugin)
                Client->>DB: UpsertPlugin with local vector (Source = peer URL)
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

### Exposed MCP Tools (26 Tools)

22 tools are enabled by default (`AllowInstall == false`); 4 deployment/install tools (`install_catalogue_item`, `configure_orca_workspace`, `install_mcp_dependencies`, `install_antigravity_plugin`) are advertised and enabled when `--allow-install` is passed:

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
| 18 | `discover_lan_peers` | Discover sibling `mcp-pita` hosts on the LAN via UDP multicast/broadcast & mDNS, and optionally trigger a zero-trust mesh sync. |
| 19 | `install_catalogue_item` | *(Requires `--allow-install`)* Deploy a validated MCP server or `pass`/`warn` skill to target harnesses. |
| 20 | `configure_orca_workspace` | *(Requires `--allow-install`)* Deploy or remove validated MCP servers and `pass`/`warn` skills inside a local Orca workspace across `.orca/mcp.json`, `.agents/skills`, the workspace agent harness, and detected project harnesses. |
| 21 | `check_mcp_dependencies` | Inspect host OS/arch, detected package managers, and explicit/inferred runtime prerequisites for an MCP server. |
| 22 | `search_antigravity_plugins` | Search validated Antigravity plugin bundles (`pass` or `warn` only; secrets redacted). |
| 23 | `get_antigravity_plugin` | Fetch a single validated Antigravity plugin bundle by `slug` with bundled MCP secrets redacted. |
| 24 | `discover_installed_plugins` | Discover Antigravity plugins installed on disk across global, project, and optional built-in directories. |
| 25 | `install_mcp_dependencies` | *(Requires `--allow-install`)* Preview (`dry_run: true`) or execute cross-platform native installation of missing MCP dependencies. |
| 26 | `install_antigravity_plugin` | *(Requires `--allow-install`)* Deploy a validated Antigravity plugin bundle to `~/.gemini/config/plugins` or `<project_dir>/.agents/plugins`. |

### Exposed MCP Resources (8 Resources)

| URI | Name | MIME Type | Description |
|---|---|---|---|
| `pita://catalogue/mcps` | Validated MCP Servers | `application/json` | Validated MCP server definitions with all secrets redacted via `RedactMCPForSharing`. |
| `pita://catalogue/skills` | Validated Agent Skills | `application/json` | Validated agent skills (`pass` or `warn` only; `fail` and `pending` excluded). |
| `pita://plugins` | Antigravity Plugins | `application/json` | Validated Antigravity plugins (`pass` or `warn` only; bundled MCP secrets redacted). |
| `pita://catalogue/roles` | Agent Role Personas | `application/json` | Configured agent role personas and recommended skills/MCPs. |
| `pita://memory/global` | Global Agent Memories | `application/json` | Non-expired `global`-scope memories shared across projects. |
| `pita://bootstrap` | Default Project Bootstrap Context | `application/json` | Assembled `BootstrapContext` for the server's default `--project` directory. |
| `pita://harnesses` | Supported Coding Harnesses | `application/json` | All 13 `models.HarnessInfo` entries with paths and detection states. |
| `pita://orca/workspaces` | Orca Projects & Workspaces | `application/json` | Discovered Orca projects, repositories, local/remote workspaces, and configured MCPs/skills. |

*(Full JSON schemas for all 26 tools and 8 resources are documented in [`docs/API.md`](API.md).)*

### Optional Self-Installation (`--allow-install`)

By default, all 4 write/install MCP tools (`install_catalogue_item`, `configure_orca_workspace`, `install_mcp_dependencies`, `install_antigravity_plugin`) are **disabled and hidden** from `tools/list`. To allow connected coding agents to install missing dependencies, deploy validated MCPs/skills/plugins, or configure Orca workspaces via MCP tool calls, pass `--allow-install`:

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
