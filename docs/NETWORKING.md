# Networking, Peer Sync & Built-In MCP Server

MCP PITA acts both as a **peer-to-peer catalogue hub** over LAN/VPN networks and as an **MCP (Model Context Protocol) JSON-RPC 2.0 server** that coding agents can query directly to discover tools, inspect validated skills, run static security pre-scans, or deploy items.

---

## 1. Peer-to-Peer Catalogue Sharing

Share curated, validated MCP servers and skills across workstations on your LAN, Tailscale tailnet, or WireGuard mesh without manual config copying or leaking API keys.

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

### Zero-Trust Sync & Verification Flow

Every `sync pull` executes a strict zero-trust pipeline between [`BuildShareBundle`](../internal/network/sync.go) on the publisher and [`PullFromPeer`](../internal/network/sync.go) on the consumer:

```mermaid
sequenceDiagram
    autonumber
    participant Client as Consumer Node (mcp-pita)
    participant Peer as Publisher Node (/share/v1/catalogue)
    participant Val as Local Validator
    participant DB as Local Store (SQLite/Turso)

    Client->>Peer: GET /share/v1/catalogue (Authorization: Bearer ...)
    Peer->>Peer: Filter Shareable=true & Validated/Pass|Warn only
    Peer->>Peer: RedactMCPForSharing (Env/Headers -> ${KEY}, strip URL creds)
    Peer-->>Client: 200 OK CatalogueBundle (MCPs + Skills + SHA256)

    loop Each Skill in Bundle
        Client->>Client: Normalize slug & compute local SHA256(Content, Files)
        alt SHA256 mismatch
            Client->>Client: Reject into SyncResult.SkillsRejected ("sha256 mismatch")
        else SHA256 verified
            Client->>Val: ValidateSkill(&skill) (ignores remote validation_status)
            alt StatusFail
                Client->>Client: Reject into SyncResult.SkillsRejected (rule IDs + risk score)
            else StatusPass or StatusWarn
                Client->>DB: UpsertSkill (Source = peer URL)
            end
        end
    end

    loop Each MCP in Bundle
        Client->>Val: RedactMCPForSharing + ValidateMCP(&mcp)
        alt StatusFail
            Client->>Client: Record in SyncResult.Errors & skip
        else Validated
            Client->>DB: UpsertMCP (Source = peer URL)
        end
    end

    Client->>DB: AppendAudit("sync_pull", peerURL, summary)
```

---

## 2. Built-In MCP Server (`POST /mcp`, `GET /mcp/sse`, `mcp-stdio`)

MCP PITA exposes its own **Model Context Protocol (JSON-RPC 2.0)** server ([`internal/mcpserver`](../internal/mcpserver/server.go)) so AI coding agents can query validated MCPs, retrieve safe skills, run security pre-scans, inspect harnesses, and optionally install items themselves.

### Supported Transports

| Transport | Endpoint / Command | Notes |
|---|---|---|
| **Streamable HTTP** | `POST http://127.0.0.1:8420/mcp` | Accepts single JSON-RPC 2.0 requests and batches (up to 128 items, 4 MiB body limit). Notifications (`notifications/initialized`, etc.) return `202 Accepted` with empty body. `DELETE /mcp` returns `204 No Content`. |
| **SSE Endpoint** | `GET http://127.0.0.1:8420/mcp/sse` (or `GET /mcp`) | Emits `event: endpoint\ndata: /mcp\n\n` immediately and sends `: keepalive` comments every 15 seconds. |
| **Stdio** | `mcp-pita mcp-stdio` | Line-delimited JSON-RPC 2.0 over stdin/stdout; silent on notifications; cleanly exits on EOF or `SIGINT`/`SIGTERM`. |

### Optional Self-Installation (`--allow-install`)

By default, the `install_catalogue_item` MCP tool is **disabled and hidden** from `tools/list`. To allow connected coding agents to deploy validated MCPs and skills to local harnesses via MCP tool calls, pass `--allow-install`:

```bash
# HTTP + SSE with agent self-install enabled
mcp-pita serve --addr 127.0.0.1:8420 --allow-install --project /path/to/repo

# Stdio transport with agent self-install enabled
mcp-pita mcp-stdio --allow-install --project /path/to/repo
```

Even with `--allow-install`, `install_catalogue_item` strictly refuses unvalidated MCPs and `fail`/`pending` skills.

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

> **Tip:** You can also generate ready-to-paste client snippets for any harness in the Web UI's **Playground** view (`http://127.0.0.1:8420/#/playground`).
