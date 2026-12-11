/* ==========================================================================
   MCP PITA — Single Page Application (Vanilla JS, Zero Build Step)
   ========================================================================== */

(function () {
  "use strict";

  const FALLBACK_HARNESSES = [
    { id: "antigravity", name: "Google Antigravity", vendor: "Google", config_format: "json", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "~/.gemini/antigravity/mcp_config.json", project_mcp_path: ".agents/mcp_config.json", global_skills_dir: "~/.agents/skills", project_skills_dir: ".agents/skills", project_markers: [".agents", ".agent", ".antigravity"] },
    { id: "claude-code", name: "Claude Code", vendor: "Anthropic", config_format: "json", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "~/.claude.json", project_mcp_path: ".mcp.json", global_skills_dir: "~/.claude/skills", project_skills_dir: ".claude/skills", project_markers: [".claude", ".mcp.json", "CLAUDE.md"] },
    { id: "claude-desktop", name: "Claude Desktop", vendor: "Anthropic", config_format: "json", supports_global: true, supports_project: false, supports_skills: false, global_mcp_path: "~/Library/Application Support/Claude/claude_desktop_config.json" },
    { id: "codex", name: "OpenAI Codex CLI", vendor: "OpenAI", config_format: "toml", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "~/.codex/config.toml", project_mcp_path: ".codex/config.toml", global_skills_dir: "~/.codex/skills", project_skills_dir: ".codex/skills", project_markers: [".codex", "AGENTS.md"] },
    { id: "gemini-cli", name: "Gemini CLI", vendor: "Google", config_format: "json", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "~/.gemini/settings.json", project_mcp_path: ".gemini/settings.json", global_skills_dir: "~/.gemini/skills", project_skills_dir: ".gemini/skills", project_markers: [".gemini", "GEMINI.md"] },
    { id: "cursor", name: "Cursor", vendor: "Anysphere", config_format: "json", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "~/.cursor/mcp.json", project_mcp_path: ".cursor/mcp.json", global_skills_dir: "~/.cursor/skills", project_skills_dir: ".cursor/skills", project_markers: [".cursor", ".cursorrules"] },
    { id: "windsurf", name: "Windsurf", vendor: "Codeium", config_format: "json", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "~/.codeium/windsurf/mcp_config.json", project_mcp_path: ".windsurf/mcp_config.json", global_skills_dir: "~/.codeium/windsurf/skills", project_skills_dir: ".windsurf/skills", project_markers: [".windsurf", ".windsurfrules"] },
    { id: "vscode-copilot", name: "VS Code / GitHub Copilot", vendor: "Microsoft / GitHub", config_format: "json", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "~/Library/Application Support/Code/User/mcp.json", project_mcp_path: ".vscode/mcp.json", global_skills_dir: "~/.copilot/skills", project_skills_dir: ".github/skills", project_markers: [".vscode", ".github/copilot-instructions.md"] },
    { id: "opencode", name: "OpenCode", vendor: "SST / Anomaly", config_format: "json", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "~/.config/opencode/opencode.json", project_mcp_path: "opencode.json", global_skills_dir: "~/.config/opencode/skills", project_skills_dir: ".opencode/skills", project_markers: ["opencode.json", ".opencode"] },
    { id: "cline", name: "Cline", vendor: "Cline", config_format: "json", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json", project_mcp_path: ".cline/mcp.json", global_skills_dir: "~/.cline/skills", project_skills_dir: ".cline/skills", project_markers: [".cline", ".clinerules"] },
    { id: "roo-code", name: "Roo Code", vendor: "Roo Code", config_format: "json", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "Code/User/globalStorage/rooveterinaryinc.roo-cline/settings/mcp_settings.json", project_mcp_path: ".roo/mcp.json", global_skills_dir: "~/.roo/skills", project_skills_dir: ".roo/skills", project_markers: [".roo", ".roorules"] },
    { id: "zed", name: "Zed", vendor: "Zed Industries", config_format: "json", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "~/.config/zed/settings.json", project_mcp_path: ".zed/settings.json", global_skills_dir: "~/.zed/skills", project_skills_dir: ".zed/skills", project_markers: [".zed"] },
    { id: "orca", name: "Orca", vendor: "Orca", config_format: "json", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "~/.orca/mcp.json", project_mcp_path: ".orca/mcp.json", global_skills_dir: "~/.agents/skills", project_skills_dir: ".agents/skills", project_markers: [".orca", "orca.yaml", ".orca/mcp.json"] }
  ];

  const PLAYGROUND_PRESETS = {
    initialize: {
      jsonrpc: "2.0",
      id: 1,
      method: "initialize",
      params: {
        protocolVersion: "2024-11-05",
        capabilities: {},
        clientInfo: { name: "mcp-pita-playground", version: "1.0.0" }
      }
    },
    "tools/list": {
      jsonrpc: "2.0",
      id: 2,
      method: "tools/list",
      params: {}
    },
    "resources/list": {
      jsonrpc: "2.0",
      id: 3,
      method: "resources/list",
      params: {}
    },
    search_validated_mcps: {
      jsonrpc: "2.0",
      id: 4,
      method: "tools/call",
      params: {
        name: "search_validated_mcps",
        arguments: { query: "", transport: "" }
      }
    },
    search_validated_skills: {
      jsonrpc: "2.0",
      id: 5,
      method: "tools/call",
      params: {
        name: "search_validated_skills",
        arguments: { query: "" }
      }
    },
    validate_skill_content: {
      jsonrpc: "2.0",
      id: 6,
      method: "tools/call",
      params: {
        name: "validate_skill_content",
        arguments: {
          slug: "git-precheck",
          content: "---\nname: git-precheck\ndescription: Inspect git working tree cleanly\n---\n\nRun `git status` and `git diff` before staging changes.",
          files: {}
        }
      }
    },
    list_supported_harnesses: {
      jsonrpc: "2.0",
      id: 7,
      method: "tools/call",
      params: {
        name: "list_supported_harnesses",
        arguments: {}
      }
    },
    discover_capabilities: {
      jsonrpc: "2.0",
      id: 8,
      method: "tools/call",
      params: {
        name: "discover_capabilities",
        arguments: {
          query: "security audit git review",
          types: ["mcp", "skill", "plugin", "role", "memory"],
          limit: 10
        }
      }
    },
    bootstrap_agent_context: {
      jsonrpc: "2.0",
      id: 9,
      method: "tools/call",
      params: {
        name: "bootstrap_agent_context",
        arguments: {
          project_path: ".",
          task: "Review codebase conventions and run security validation",
          role_slug: "",
          limit: 10
        }
      }
    },
    search_roles: {
      jsonrpc: "2.0",
      id: 10,
      method: "tools/call",
      params: {
        name: "search_roles",
        arguments: {
          query: "",
          tag: ""
        }
      }
    },
    memory_store: {
      jsonrpc: "2.0",
      id: 11,
      method: "tools/call",
      params: {
        name: "memory_store",
        arguments: {
          slug: "go-cgo-build-convention",
          title: "Use Go 1.26+ with libghostty and SurrealDB CGO flags",
          content: "Clear inherited GOROOT and configure PKG_CONFIG_PATH plus CGO_LDFLAGS for libghostty-vt and libsurrealdb_c.",
          kind: "convention",
          scope: "project",
          project_path: ".",
          tags: ["go", "cgo", "build"],
          importance: 0.9,
          confidence: 0.95
        }
      }
    },
    memory_search: {
      jsonrpc: "2.0",
      id: 12,
      method: "tools/call",
      params: {
        name: "memory_search",
        arguments: {
          query: "cgo build ghostty surrealdb",
          kind: "",
          scope: "",
          limit: 10
        }
      }
    },
    memory_link: {
      jsonrpc: "2.0",
      id: 13,
      method: "tools/call",
      params: {
        name: "memory_link",
        arguments: {
          from_type: "memory",
          from_slug: "go-cgo-build-convention",
          relation: "applies_to",
          to_type: "role",
          to_slug: "backend-engineer",
          weight: 0.9,
          note: "Required build configuration for native dependencies"
        }
      }
    },
    import_skill_from_source: {
      jsonrpc: "2.0",
      id: 14,
      method: "tools/call",
      params: {
        name: "import_skill_from_source",
        arguments: {
          source: "https://github.com/vercel-labs/agent-skills",
          skill_filter: "",
          scan_only: true,
          skip_agent_scan: false,
          allow_unsafe: false,
          shareable: true,
          tags: ["imported", "github"]
        }
      }
    },
    discover_orca_workspaces: {
      jsonrpc: "2.0",
      id: 15,
      method: "tools/call",
      params: {
        name: "discover_orca_workspaces",
        arguments: {
          project_filter: "",
          local_only: false,
          include_archived: false
        }
      }
    },
    configure_orca_workspace: {
      jsonrpc: "2.0",
      id: 16,
      method: "tools/call",
      params: {
        name: "configure_orca_workspace",
        arguments: {
          workspace: "my-project/main",
          mcps: [],
          skills: [],
          remove_mcps: [],
          remove_skills: [],
          harnesses: ["orca"],
          include_workspace_agent: true
        }
      }
    },
    check_mcp_dependencies: {
      jsonrpc: "2.0",
      id: 17,
      method: "tools/call",
      params: {
        name: "check_mcp_dependencies",
        arguments: {
          slug: "context7"
        }
      }
    },
    search_antigravity_plugins: {
      jsonrpc: "2.0",
      id: 18,
      method: "tools/call",
      params: {
        name: "search_antigravity_plugins",
        arguments: {
          query: "",
          tag: ""
        }
      }
    },
    get_antigravity_plugin: {
      jsonrpc: "2.0",
      id: 19,
      method: "tools/call",
      params: {
        name: "get_antigravity_plugin",
        arguments: {
          slug: "my-plugin"
        }
      }
    },
    discover_installed_plugins: {
      jsonrpc: "2.0",
      id: 20,
      method: "tools/call",
      params: {
        name: "discover_installed_plugins",
        arguments: {
          include_builtin: false
        }
      }
    }
  };

  const MEMORY_KINDS = ["fact", "decision", "architecture", "convention", "gotcha", "preference", "context", "session"];
  const MEMORY_SCOPES = ["global", "project", "role", "session"];
  const RELATION_NODE_TYPES = ["memory", "role", "skill", "mcp"];
  const RELATION_VERBS = ["applies_to", "depends_on", "recommends", "related_to", "supersedes", "conflicts_with"];

  const ghosttyViewerStore = new Map();
  let ghosttyViewerSeq = 0;

  const state = {
    route: "dashboard",
    theme: localStorage.getItem("mcp-pita-theme") || "dark",
    projectDir: localStorage.getItem("mcp-pita-project-dir") || "",
    health: null,
    scanner: {
      agents: [],
      ghostty_version: "",
      loaded: false,
      error: ""
    },
    mcps: [],
    skills: [],
    plugins: [],
    installedPlugins: [],
    depsEnv: null,
    roles: [],
    memories: [],
    relations: [],
    harnesses: [],
    installations: [],
    peers: [],
    networkInfo: null,
    meshStatus: null,
    audit: [],
    filters: {
      mcpQuery: "",
      mcpTransport: "all",
      skillQuery: "",
      skillStatus: "all",
      pluginQuery: "",
      pluginStatus: "all",
      pluginIncludeBuiltin: false,
      roleQuery: "",
      roleShareableOnly: false,
      roleSemanticActive: false,
      roleSemanticHits: null,
      roleSemanticMeta: null,
      memoryQuery: "",
      memoryKind: "all",
      memoryScope: "all",
      memorySearchResults: null,
      memorySearchMeta: null,
      relationQuery: ""
    },
    memoriesHub: {
      tab: "discovery",
      discoverQuery: "",
      discoverTypes: ["mcp", "skill", "plugin", "role", "memory"],
      discoverLimit: 10,
      discoverResult: null,
      bootstrapProjectPath: "",
      bootstrapTask: "",
      bootstrapRoleSlug: "",
      bootstrapLimit: 10,
      bootstrapResult: null,
      bootstrapFormat: "markdown",
      relationDraft: {
        from_type: "memory",
        from_slug: "",
        relation: "applies_to",
        to_type: "role",
        to_slug: "",
        weight: 1.0,
        note: ""
      }
    },
    playground: {
      preset: "initialize",
      payload: JSON.stringify(PLAYGROUND_PRESETS.initialize, null, 2),
      response: null,
      clientTarget: "antigravity",
      clientMode: "http"
    },
    orca: {
      discovery: null,
      error: "",
      filters: {
        project: "",
        localOnly: false,
        includeArchived: false
      }
    }
  };

  // =========================================================================
  // Utilities & XSS-safe helpers
  // =========================================================================

  function escapeHtml(value) {
    if (value === null || value === undefined) return "";
    return String(value)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function normalizeSlug(str) {
    return String(str || "")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "");
  }

  function unwrapList(data, keys) {
    if (Array.isArray(data)) return data;
    if (data && typeof data === "object") {
      for (const k of keys) {
        if (Array.isArray(data[k])) return data[k];
      }
    }
    return [];
  }

  function formatTime(iso) {
    if (!iso) return "—";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return String(iso);
    return d.toLocaleString(undefined, {
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit"
    });
  }

  function formatDriverLabel(driver) {
    const d = String(driver || "surrealdb").toLowerCase();
    if (d.includes("surreal")) return "SurrealDB";
    if (d.includes("turso") || d.includes("libsql")) return "TursoDB";
    if (d.includes("sqlite")) return "SQLite";
    return "SurrealDB";
  }

  async function apiFetch(url, options) {
    const opts = Object.assign({ headers: {} }, options || {});
    if (opts.body && typeof opts.body !== "string") {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(opts.body);
    }
    let res;
    try {
      res = await fetch(url, opts);
    } catch (err) {
      throw new Error("Network error: " + (err && err.message ? err.message : "unable to reach server"));
    }

    const text = await res.text();
    let parsed = null;
    if (text) {
      try {
        parsed = JSON.parse(text);
      } catch (_) {
        parsed = null;
      }
    }

    if (!res.ok) {
      const msg = (parsed && (parsed.error || parsed.message || parsed.detail)) || text || ("HTTP " + res.status);
      throw new Error(msg);
    }

    return parsed !== null ? parsed : text;
  }

  async function copyText(text, label) {
    try {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = document.createElement("textarea");
        ta.value = text;
        ta.style.position = "fixed";
        ta.style.opacity = "0";
        document.body.appendChild(ta);
        ta.select();
        document.execCommand("copy");
        document.body.removeChild(ta);
      }
      showToast("Copied " + (label || "to clipboard"), "pass");
    } catch (_) {
      showToast("Clipboard copy failed — copy manually", "warn");
    }
  }

  // =========================================================================
  // Snackbar Toasts & Modal Engine
  // =========================================================================

  function showToast(message, tone) {
    const root = document.getElementById("snackbar-root");
    if (!root) return;
    const el = document.createElement("div");
    el.className = "m3-snackbar snack-" + (tone || "info");
    el.innerHTML =
      "<span>" + escapeHtml(message) + "</span>" +
      '<button type="button" class="m3-icon-btn" style="width:26px;height:26px;border:none;" aria-label="Dismiss">&times;</button>';
    el.querySelector("button").addEventListener("click", function () {
      el.remove();
    });
    root.appendChild(el);
    setTimeout(function () {
      if (el.parentNode) el.remove();
    }, 4500);
  }

  function openModal(title, bodyHtml, footerHtml, opts) {
    const root = document.getElementById("modal-root");
    const wideClass = opts && opts.wide ? " dialog-wide" : "";
    root.innerHTML =
      '<div class="m3-dialog glass-elevated' + wideClass + '">' +
        '<div class="dialog-header">' +
          '<h2 class="dialog-title">' + escapeHtml(title) + "</h2>" +
          '<button type="button" class="m3-icon-btn" data-close-modal="1" aria-label="Close dialog">&times;</button>' +
        "</div>" +
        '<div class="dialog-body">' + bodyHtml + "</div>" +
        (footerHtml ? '<div class="dialog-footer">' + footerHtml + "</div>" : "") +
      "</div>";
    root.classList.remove("hidden");
    root.querySelectorAll("[data-close-modal]").forEach(function (btn) {
      btn.addEventListener("click", closeModal);
    });
    return root;
  }

  function closeModal() {
    const root = document.getElementById("modal-root");
    if (!root) return;
    root.classList.add("hidden");
    root.innerHTML = "";
  }

  function confirmAction(title, message, confirmLabel, onConfirm) {
    const root = openModal(
      title,
      '<p style="margin:0;color:var(--text-secondary);line-height:1.5;">' + escapeHtml(message) + "</p>",
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Cancel</button>' +
      '<button type="button" class="m3-btn m3-btn-danger" id="confirm-yes-btn">' + escapeHtml(confirmLabel || "Confirm") + "</button>"
    );
    root.querySelector("#confirm-yes-btn").addEventListener("click", async function () {
      const btn = this;
      btn.disabled = true;
      try {
        await onConfirm();
        closeModal();
      } catch (err) {
        showToast(err.message, "fail");
        btn.disabled = false;
      }
    });
  }

  // =========================================================================
  // Theme & Top Bar Sync
  // =========================================================================

  function applyTheme(theme) {
    state.theme = theme === "light" ? "light" : "dark";
    document.documentElement.setAttribute("data-theme", state.theme);
    localStorage.setItem("mcp-pita-theme", state.theme);
    const svg = state.theme === "dark"
      ? '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/></svg>'
      : '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79Z"/></svg>';
    document.querySelectorAll(".theme-icon-slot").forEach(function (el) {
      el.innerHTML = svg;
    });
  }

  function updateTopBar() {
    const h = state.health;
    if (h) {
      const verEl = document.getElementById("version-badge");
      if (verEl && h.version) verEl.textContent = "v" + String(h.version).replace(/^v/, "");
      const driver = h.driver || h.db_driver || "surrealdb";
      const dbEl = document.getElementById("db-driver-text");
      if (dbEl) dbEl.textContent = formatDriverLabel(driver);
      const dbBadge = document.getElementById("db-driver-badge");
      if (dbBadge) dbBadge.title = "Active Database Driver: " + driver;
      if (!state.projectDir && h.project_dir) {
        state.projectDir = h.project_dir;
      }
    }
    const scannerTextEl = document.getElementById("scanner-status-text");
    const scannerDotEl = document.getElementById("scanner-status-dot");
    const scannerBadgeEl = document.getElementById("scanner-status-badge");
    if (scannerTextEl && scannerDotEl && scannerBadgeEl) {
      const agents = Array.isArray(state.scanner.agents) ? state.scanner.agents : [];
      const count = agents.length;
      const gVer = state.scanner.ghostty_version;
      scannerDotEl.className = "status-dot " + (state.scanner.loaded ? (count > 0 ? "dot-ok" : "dot-warn") : "dot-muted");
      scannerTextEl.textContent = "libghostty · " + count + (count === 1 ? " CLI" : " CLIs");
      scannerBadgeEl.title = gVer
        ? (gVer + " — " + count + " local agent CLI(s) detected (click for details)")
        : "Agent Scanner & libghostty status (click for details)";
    }
    const projEl = document.getElementById("project-dir-text");
    if (projEl) {
      projEl.textContent = state.projectDir || "(no project set)";
      projEl.title = state.projectDir || "Click to set active project directory";
    }
  }

  function openScannerAgentsModal() {
    const agents = Array.isArray(state.scanner.agents) ? state.scanner.agents : [];
    const gVer = state.scanner.ghostty_version || "libghostty-vt";
    const rows = agents.length
      ? agents.map(function (a) {
          return (
            '<div class="audit-row">' +
              '<div style="min-width:0;">' +
                '<div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">' +
                  '<strong>' + escapeHtml(a.name || a.id) + "</strong>" +
                  '<span class="m3-badge badge-primary mono">' + escapeHtml(a.id) + "</span>" +
                  (a.source ? '<span class="m3-badge badge-subtle">' + escapeHtml(a.source) + "</span>" : "") +
                "</div>" +
                '<div class="mono" style="font-size:11.5px;color:var(--text-muted);margin-top:3px;word-break:break-all;">' + escapeHtml(a.binary_path || "—") + "</div>" +
              "</div>" +
              '<span class="m3-badge badge-pass">Ready</span>' +
            "</div>"
          );
        }).join("")
      : '<p style="margin:0;color:var(--text-secondary);font-size:13px;">No local agent CLIs detected on PATH (e.g. <code class="mono">agy</code>, <code class="mono">claude</code>, <code class="mono">codex</code>, <code class="mono">opencode</code>, <code class="mono">cursor-agent</code>) or via <code class="mono">MCP_PITA_AGENT_SCANNER_CMD</code>. Static security scanning remains active.</p>';

    const body =
      '<div style="display:flex;flex-direction:column;gap:12px;">' +
        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Embedded Terminal Engine</div>' +
            '<div class="mono" style="font-size:12px;color:var(--text-secondary);">' + escapeHtml(gVer) + "</div>" +
          "</div>" +
          '<span class="m3-badge ' + (state.scanner.loaded ? "badge-pass" : "badge-warn") + '">' + (state.scanner.loaded ? "Active" : "Unavailable") + "</span>" +
        "</div>" +
        '<div class="field-group">' +
          '<span class="field-label">Detected Local Agent Scanner CLIs (' + escapeHtml(agents.length) + ")</span>" +
          '<div class="audit-list">' + rows + "</div>" +
        "</div>" +
      "</div>";

    openModal(
      "Agent Scanner & libghostty Status",
      body,
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="scanner-go-skills-btn">Open Skills Lab</button>'
    ).querySelector("#scanner-go-skills-btn").addEventListener("click", function () {
      closeModal();
      navigateTo("skills");
    });
  }

  // =========================================================================
  // Data Loaders
  // =========================================================================

  async function loadHealth() {
    try {
      const h = await apiFetch("/api/v1/health");
      state.health = h;
      updateTopBar();
    } catch (err) {
      showToast("Health check failed: " + err.message, "fail");
    }
  }

  async function loadScannerAgents() {
    try {
      const res = await apiFetch("/api/v1/scanner/agents");
      state.scanner = {
        agents: unwrapList(res, ["agents", "items"]),
        ghostty_version: (res && res.ghostty_version) || "libghostty-vt",
        loaded: true,
        error: ""
      };
    } catch (err) {
      state.scanner = {
        agents: [],
        ghostty_version: "",
        loaded: false,
        error: err && err.message ? err.message : "unavailable"
      };
    }
    updateTopBar();
  }

  async function loadMCPs() {
    const res = await apiFetch("/api/v1/mcps");
    state.mcps = unwrapList(res, ["mcps", "items", "servers"]);
  }

  async function loadSkills() {
    const res = await apiFetch("/api/v1/skills");
    state.skills = unwrapList(res, ["skills", "items"]);
  }

  async function loadPlugins(silent) {
    try {
      const res = await apiFetch("/api/v1/plugins");
      state.plugins = unwrapList(res, ["plugins", "items"]);
    } catch (err) {
      if (!silent) throw err;
      state.plugins = [];
    }
  }

  async function loadInstalledPlugins(silent) {
    try {
      const params = [];
      if (state.projectDir) params.push("project_dir=" + encodeURIComponent(state.projectDir));
      if (state.filters.pluginIncludeBuiltin) params.push("include_builtin=true");
      const qs = params.length ? "?" + params.join("&") : "";
      const res = await apiFetch("/api/v1/plugins/installed" + qs);
      state.installedPlugins = unwrapList(res, ["plugins", "items"]);
    } catch (err) {
      if (!silent) throw err;
      state.installedPlugins = [];
    }
  }

  async function loadDepsEnv(silent) {
    try {
      state.depsEnv = await apiFetch("/api/v1/system/deps-env");
    } catch (err) {
      if (!silent) throw err;
      state.depsEnv = null;
    }
  }

  async function loadRoles(silent) {
    try {
      const res = await apiFetch("/api/v1/roles");
      state.roles = unwrapList(res, ["roles", "items"]);
    } catch (err) {
      if (!silent) throw err;
      state.roles = [];
    }
  }

  async function loadMemories(silent) {
    try {
      const res = await apiFetch("/api/v1/memories");
      state.memories = unwrapList(res, ["memories", "items"]);
    } catch (err) {
      if (!silent) throw err;
      state.memories = [];
    }
  }

  async function loadRelations(silent) {
    try {
      const res = await apiFetch("/api/v1/relations");
      state.relations = unwrapList(res, ["relations", "items"]);
    } catch (err) {
      if (!silent) throw err;
      state.relations = [];
    }
  }

  async function loadHarnesses(projectOverride) {
    const proj = projectOverride !== undefined ? projectOverride : state.projectDir;
    const qs = proj ? "?project=" + encodeURIComponent(proj) : "";
    const res = await apiFetch("/api/v1/harnesses" + qs);
    const list = unwrapList(res, ["harnesses", "items"]);
    state.harnesses = list.length ? list : FALLBACK_HARNESSES;
    return state.harnesses;
  }

  async function loadInstallations() {
    const res = await apiFetch("/api/v1/installations");
    state.installations = unwrapList(res, ["installations", "items"]);
  }

  async function loadPeers() {
    const res = await apiFetch("/api/v1/peers");
    state.peers = unwrapList(res, ["peers", "items"]);
  }

  async function loadNetworkInfo() {
    try {
      state.networkInfo = await apiFetch("/api/v1/network/info");
    } catch (_) {
      state.networkInfo = null;
    }
  }

  async function loadMeshStatus(probe) {
    try {
      const qs = probe ? "?probe=true&timeout_ms=2000" : "";
      state.meshStatus = await apiFetch("/api/v1/network/discover" + qs);
      return state.meshStatus;
    } catch (_) {
      state.meshStatus = null;
      return null;
    }
  }

  async function loadAudit() {
    try {
      const res = await apiFetch("/api/v1/audit");
      state.audit = unwrapList(res, ["entries", "audit", "items"]);
    } catch (_) {
      state.audit = [];
    }
  }

  async function loadOrcaDiscovery() {
    state.orca.error = "";
    try {
      const f = state.orca.filters;
      const params = new URLSearchParams();
      if (f.project && f.project.trim()) params.set("project", f.project.trim());
      if (f.localOnly) params.set("local_only", "true");
      if (f.includeArchived) params.set("include_archived", "true");
      const qs = params.toString();
      const res = await apiFetch("/api/v1/orca/discover" + (qs ? "?" + qs : ""));
      state.orca.discovery = res;
      return res;
    } catch (err) {
      state.orca.error = err && err.message ? err.message : "Failed to discover Orca workspaces";
      throw err;
    }
  }

  async function refreshCurrentView() {
    await Promise.all([loadHealth(), loadScannerAgents()]);
    try {
      switch (state.route) {
        case "dashboard":
          await Promise.all([
            loadHarnesses(),
            loadAudit(),
            loadMCPs(),
            loadSkills(),
            loadPlugins(true),
            loadDepsEnv(true),
            loadInstallations(),
            loadPeers(),
            loadRoles(true),
            loadMemories(true),
            loadRelations(true)
          ]);
          break;
        case "mcps":
          await Promise.all([loadMCPs(), loadHarnesses(), loadDepsEnv(true)]);
          break;
        case "skills":
          await Promise.all([loadSkills(), loadHarnesses()]);
          break;
        case "plugins":
          await Promise.all([loadPlugins(false), loadInstalledPlugins(true), loadMCPs(), loadSkills(), loadRoles(true)]);
          break;
        case "roles":
          await Promise.all([loadRoles(false), loadHarnesses(), loadSkills(), loadMCPs()]);
          break;
        case "memories":
          await Promise.all([loadMemories(false), loadRelations(false), loadRoles(true), loadSkills(), loadPlugins(true), loadMCPs(), loadHarnesses()]);
          break;
        case "harnesses":
          await Promise.all([loadHarnesses(), loadInstallations()]);
          break;
        case "orca":
          await Promise.all([loadOrcaDiscovery(), loadMCPs(), loadSkills(), loadHarnesses()]);
          break;
        case "network":
          await Promise.all([loadNetworkInfo(), loadPeers(), loadMeshStatus(false), loadRoles(true), loadPlugins(true)]);
          break;
        case "playground":
          break;
      }
    } catch (err) {
      showToast(err.message, "fail");
    }
    renderActiveView();
  }

  // =========================================================================
  // Routing
  // =========================================================================

  const VALID_ROUTES = ["dashboard", "mcps", "skills", "plugins", "roles", "memories", "harnesses", "orca", "network", "playground"];

  function resolveInitialRoute() {
    const hash = window.location.hash.replace(/^#\/?/, "");
    if (VALID_ROUTES.includes(hash)) return hash;
    const seg = window.location.pathname.replace(/^\/+/, "").split("/")[0];
    if (VALID_ROUTES.includes(seg)) return seg;
    return "dashboard";
  }

  function navigateTo(route) {
    if (!VALID_ROUTES.includes(route)) route = "dashboard";
    state.route = route;
    window.location.hash = "#/" + route;
    document.querySelectorAll("[data-nav]").forEach(function (el) {
      el.classList.toggle("active", el.getAttribute("data-nav") === route);
    });
    refreshCurrentView();
  }

  // =========================================================================
  // View 1: Dashboard
  // =========================================================================

  function renderDashboard() {
    const stats = (state.health && state.health.stats) || {};
    const totalMCPs = stats.total_mcps !== undefined ? stats.total_mcps : state.mcps.length;
    const validatedMCPs = stats.validated_mcps !== undefined ? stats.validated_mcps : state.mcps.filter(function (m) { return m.validated; }).length;
    const shareableMCPs = stats.shareable_mcps !== undefined ? stats.shareable_mcps : state.mcps.filter(function (m) { return m.shareable; }).length;

    const totalSkills = stats.total_skills !== undefined ? stats.total_skills : state.skills.length;
    const passedSkills = stats.passed_skills !== undefined ? stats.passed_skills : state.skills.filter(function (s) { return s.validation_status === "pass"; }).length;
    const warnSkills = stats.warn_skills !== undefined ? stats.warn_skills : state.skills.filter(function (s) { return s.validation_status === "warn"; }).length;
    const failedSkills = stats.failed_skills !== undefined ? stats.failed_skills : state.skills.filter(function (s) { return s.validation_status === "fail"; }).length;

    const harnesses = state.harnesses.length ? state.harnesses : FALLBACK_HARNESSES;
    const activeHarnesses = harnesses.filter(function (h) { return h.detected_global || h.detected_project; });
    const totalPlugins = stats.total_plugins !== undefined ? stats.total_plugins : state.plugins.length;
    const passedPlugins = stats.passed_plugins !== undefined ? stats.passed_plugins : state.plugins.filter(function (p) { return p.validation_status === "pass"; }).length;
    const warnPlugins = stats.warn_plugins !== undefined ? stats.warn_plugins : state.plugins.filter(function (p) { return p.validation_status === "warn"; }).length;
    const failedPlugins = stats.failed_plugins !== undefined ? stats.failed_plugins : state.plugins.filter(function (p) { return p.validation_status === "fail"; }).length;
    const totalInstalls = stats.total_installations !== undefined ? stats.total_installations : state.installations.length;
    const totalPeers = stats.total_peers !== undefined ? stats.total_peers : state.peers.length;
    const totalRoles = stats.total_roles !== undefined ? stats.total_roles : state.roles.length;
    const totalMemories = stats.total_memories !== undefined ? stats.total_memories : state.memories.length;
    const totalRelations = stats.total_relations !== undefined ? stats.total_relations : state.relations.length;
    const indexedEmbeddings = stats.indexed_embeddings !== undefined ? stats.indexed_embeddings : 0;
    const hostEnvLabel = state.depsEnv && state.depsEnv.os
      ? state.depsEnv.os + "/" + (state.depsEnv.arch || "?") + (state.depsEnv.primary_manager ? " · pkg: " + state.depsEnv.primary_manager : "")
      : "";

    const denom = Math.max(totalSkills, 1);
    const passPct = totalSkills ? Math.round((passedSkills / denom) * 100) : 0;
    const warnPct = totalSkills ? Math.round((warnSkills / denom) * 100) : 0;
    const failPct = totalSkills ? Math.max(0, 100 - passPct - warnPct) : 0;

    const auditRows = state.audit.slice(0, 8).map(function (entry) {
      return (
        '<div class="audit-row">' +
          '<div style="min-width:0;">' +
            '<div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">' +
              '<span class="m3-badge badge-primary">' + escapeHtml(entry.action || "event") + "</span>" +
              '<strong style="font-size:13px;" class="mono">' + escapeHtml(entry.target || "—") + "</strong>" +
            "</div>" +
            (entry.details ? '<div style="font-size:12px;color:var(--text-secondary);margin-top:3px;">' + escapeHtml(entry.details) + "</div>" : "") +
          "</div>" +
          '<span style="font-size:11.5px;color:var(--text-muted);white-space:nowrap;">' + escapeHtml(formatTime(entry.created_at)) + "</span>" +
        "</div>"
      );
    }).join("");

    const detectedChips = activeHarnesses.length
      ? activeHarnesses.map(function (h) {
          const scopeLabel = h.detected_global && h.detected_project ? "Global + Project" : (h.detected_project ? "Project" : "Global");
          return (
            '<div class="audit-row">' +
              '<div><strong>' + escapeHtml(h.name) + '</strong> <span class="card-slug">(' + escapeHtml(h.id) + ")</span></div>" +
              '<div style="display:flex;gap:6px;align-items:center;">' +
                '<span class="m3-badge badge-subtle">' + escapeHtml(String(h.config_format || "json").toUpperCase()) + "</span>" +
                '<span class="m3-badge badge-pass">' + escapeHtml(scopeLabel) + "</span>" +
              "</div>" +
            "</div>"
          );
        }).join("")
      : '<p style="margin:0;color:var(--text-secondary);font-size:13px;">No agent harnesses detected yet in home or active project directory. Visit <strong>Harnesses</strong> to inspect paths.</p>';

    return (
      '<section class="hero-panel glass-surface">' +
        '<div class="hero-content">' +
          '<div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">' +
            '<span class="hero-eyebrow"><span class="status-dot dot-ok"></span> Security-First MCP &amp; Skill Control Plane</span>' +
            (hostEnvLabel ? '<span class="m3-badge badge-subtle mono">' + escapeHtml(hostEnvLabel) + "</span>" : "") +
          "</div>" +
          '<h1 class="hero-title">Manage MCPs, Plugins &amp; Skills Across ' + escapeHtml(harnesses.length) + ' Harnesses</h1>' +
          '<p class="hero-desc">Catalogue stdio &amp; HTTP/SSE servers with cross-platform dependency resolution, build or scan Antigravity plugins and agent skills for security risks, and sync validated bundles across your team.</p>' +
          '<div class="hero-actions">' +
            '<button type="button" class="m3-btn m3-btn-filled" id="dash-add-mcp">+ Add MCP Server</button>' +
            '<button type="button" class="m3-btn m3-btn-tonal" id="dash-add-skill">+ Scan &amp; Add Skill</button>' +
            '<button type="button" class="m3-btn m3-btn-tonal" id="dash-add-plugin">+ Build Plugin</button>' +
            '<button type="button" class="m3-btn m3-btn-secondary" id="dash-discover-btn">Discover Capabilities</button>' +
            '<button type="button" class="m3-btn m3-btn-tonal" id="dash-bootstrap-btn">Bootstrap Blank Agent</button>' +
            '<button type="button" class="m3-btn m3-btn-tonal" id="dash-go-orca">Orca Workspaces</button>' +
            '<button type="button" class="m3-btn m3-btn-outlined" id="dash-go-harnesses">Inspect ' + escapeHtml(harnesses.length) + ' Harnesses</button>' +
            '<button type="button" class="m3-btn m3-btn-outlined" id="dash-go-playground">MCP Playground</button>' +
          "</div>" +
        "</div>" +
        '<div class="hero-posture-box">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;">' +
            '<strong style="font-size:14px;">Skill Security Posture</strong>' +
            '<span class="m3-badge badge-subtle">' + escapeHtml(totalSkills) + " scanned</span>" +
          "</div>" +
          '<div class="posture-bar" aria-label="Skill security posture breakdown">' +
            (totalSkills
              ? '<div class="posture-seg-pass" style="width:' + passPct + '%" title="Pass: ' + passedSkills + '"></div>' +
                '<div class="posture-seg-warn" style="width:' + warnPct + '%" title="Warn: ' + warnSkills + '"></div>' +
                '<div class="posture-seg-fail" style="width:' + failPct + '%" title="Fail: ' + failedSkills + '"></div>'
              : '<div style="width:100%;background:transparent;"></div>') +
          "</div>" +
          '<div class="posture-legend">' +
            '<span style="color:var(--pass-fg);font-weight:700;">Pass: ' + escapeHtml(passedSkills) + "</span>" +
            '<span style="color:var(--warn-fg);font-weight:700;">Warn: ' + escapeHtml(warnSkills) + "</span>" +
            '<span style="color:var(--fail-fg);font-weight:700;">Blocked: ' + escapeHtml(failedSkills) + "</span>" +
          "</div>" +
          '<div style="font-size:12px;color:var(--text-muted);line-height:1.45;">Skills and plugins failing static security rules are quarantined automatically from deployment and peer sharing.</div>' +
        "</div>" +
      "</section>" +

      '<section class="stats-grid stats-grid-6">' +
        '<div class="stat-card glass-surface"><span class="stat-label">Total MCPs</span><span class="stat-value">' + escapeHtml(totalMCPs) + '</span><span class="stat-foot">' + escapeHtml(validatedMCPs) + " validated &middot; " + escapeHtml(shareableMCPs) + " shareable</span></div>" +
        '<div class="stat-card glass-surface"><span class="stat-label">Validated Skills</span><span class="stat-value" style="color:var(--pass-fg);">' + escapeHtml(passedSkills + warnSkills) + '</span><span class="stat-foot">' + escapeHtml(totalSkills) + " total &middot; " + escapeHtml(failedSkills) + " fail</span></div>" +
        '<div class="stat-card glass-surface stat-card-clickable" id="kpi-plugins-card" tabindex="0" role="button"><span class="stat-label">Antigravity Plugins</span><span class="stat-value" style="color:var(--m3-primary);">' + escapeHtml(totalPlugins) + '</span><span class="stat-foot">' + escapeHtml(passedPlugins + warnPlugins) + " safe &middot; " + escapeHtml(failedPlugins) + " fail</span></div>" +
        '<div class="stat-card glass-surface"><span class="stat-label">Active Harnesses</span><span class="stat-value" style="color:var(--m3-secondary);">' + escapeHtml(activeHarnesses.length) + '</span><span class="stat-foot">of ' + escapeHtml(harnesses.length) + " supported agents</span></div>" +
        '<div class="stat-card glass-surface"><span class="stat-label">Network Peers</span><span class="stat-value" style="color:var(--m3-primary);">' + escapeHtml(totalPeers) + '</span><span class="stat-foot">Zero-trust bundle sync</span></div>' +
        '<div class="stat-card glass-surface"><span class="stat-label">Installations</span><span class="stat-value" style="color:var(--m3-tertiary);">' + escapeHtml(totalInstalls) + '</span><span class="stat-foot">Global &amp; project deployments</span></div>' +
      "</section>" +

      '<section class="stats-grid stats-grid-4">' +
        '<div class="stat-card glass-surface stat-card-clickable" id="kpi-roles-card" tabindex="0" role="button"><span class="stat-label">Roles</span><span class="stat-value" style="color:var(--m3-primary);">' + escapeHtml(totalRoles) + '</span><span class="stat-foot">Agent personas &amp; toolkits</span></div>' +
        '<div class="stat-card glass-surface stat-card-clickable" id="kpi-memories-card" tabindex="0" role="button"><span class="stat-label">Agent Memories</span><span class="stat-value" style="color:var(--m3-secondary);">' + escapeHtml(totalMemories) + '</span><span class="stat-foot">Scoped recall knowledge</span></div>' +
        '<div class="stat-card glass-surface stat-card-clickable" id="kpi-relations-card" tabindex="0" role="button"><span class="stat-label">Graph Relations</span><span class="stat-value" style="color:var(--m3-tertiary);">' + escapeHtml(totalRelations) + '</span><span class="stat-foot">SurrealDB RELATE links</span></div>' +
        '<div class="stat-card glass-surface"><span class="stat-label">Indexed Embeddings</span><span class="stat-value" style="color:var(--pass-fg);">' + escapeHtml(indexedEmbeddings) + '</span><span class="stat-foot">Semantic cosine vectors</span></div>' +
      "</section>" +

      '<section class="split-2">' +
        '<div class="panel glass-surface">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:12px;">' +
            '<h2 style="margin:0;font-size:16px;font-weight:800;">Recent Audit Feed</h2>' +
            '<span class="m3-badge badge-subtle">Append-only</span>' +
          "</div>" +
          '<div class="audit-list">' + (auditRows || '<p style="margin:0;color:var(--text-secondary);font-size:13px;">No audit activity recorded yet.</p>') + "</div>" +
        "</div>" +
        '<div class="panel glass-surface">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:12px;">' +
            '<h2 style="margin:0;font-size:16px;font-weight:800;">Detected Harnesses</h2>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="dash-harnesses-link">Manage</button>' +
          "</div>" +
          '<div class="audit-list">' + detectedChips + "</div>" +
        "</div>" +
      "</section>"
    );
  }

  function bindDashboardEvents() {
    const b1 = document.getElementById("dash-add-mcp");
    if (b1) b1.addEventListener("click", function () { openMCPDialog(null); });
    const b2 = document.getElementById("dash-add-skill");
    if (b2) b2.addEventListener("click", function () { openSkillDialog(null); });
    const bPlug = document.getElementById("dash-add-plugin");
    if (bPlug) bPlug.addEventListener("click", function () { openBuildPluginModal(); });
    const kPlugins = document.getElementById("kpi-plugins-card");
    if (kPlugins) {
      kPlugins.addEventListener("click", function () { navigateTo("plugins"); });
      kPlugins.addEventListener("keydown", function (ev) { if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); navigateTo("plugins"); } });
    }
    const bDiscover = document.getElementById("dash-discover-btn");
    if (bDiscover) {
      bDiscover.addEventListener("click", function () {
        state.memoriesHub.tab = "discovery";
        navigateTo("memories");
      });
    }
    const bBootstrap = document.getElementById("dash-bootstrap-btn");
    if (bBootstrap) {
      bBootstrap.addEventListener("click", function () {
        state.memoriesHub.tab = "bootstrap";
        navigateTo("memories");
      });
    }
    const bOrca = document.getElementById("dash-go-orca");
    if (bOrca) bOrca.addEventListener("click", function () { navigateTo("orca"); });
    const b3 = document.getElementById("dash-go-harnesses");
    if (b3) b3.addEventListener("click", function () { navigateTo("harnesses"); });
    const b4 = document.getElementById("dash-go-playground");
    if (b4) b4.addEventListener("click", function () { navigateTo("playground"); });
    const b5 = document.getElementById("dash-harnesses-link");
    if (b5) b5.addEventListener("click", function () { navigateTo("harnesses"); });

    const kRoles = document.getElementById("kpi-roles-card");
    if (kRoles) {
      kRoles.addEventListener("click", function () { navigateTo("roles"); });
      kRoles.addEventListener("keydown", function (ev) { if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); navigateTo("roles"); } });
    }
    const kMem = document.getElementById("kpi-memories-card");
    if (kMem) {
      const goMem = function () { state.memoriesHub.tab = "discovery"; navigateTo("memories"); };
      kMem.addEventListener("click", goMem);
      kMem.addEventListener("keydown", function (ev) { if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); goMem(); } });
    }
    const kRel = document.getElementById("kpi-relations-card");
    if (kRel) {
      const goRel = function () { state.memoriesHub.tab = "bootstrap"; navigateTo("memories"); };
      kRel.addEventListener("click", goRel);
      kRel.addEventListener("keydown", function (ev) { if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); goRel(); } });
    }
  }

  // =========================================================================
  // View 2: MCP Servers Catalogue
  // =========================================================================

  function renderMCPsView() {
    const q = state.filters.mcpQuery.trim().toLowerCase();
    const tr = state.filters.mcpTransport;

    const filtered = state.mcps.filter(function (m) {
      if (tr !== "all" && String(m.transport || "").toLowerCase() !== tr) return false;
      if (!q) return true;
      const hay = [
        m.slug, m.name, m.description, m.command, m.url,
        Array.isArray(m.tags) ? m.tags.join(" ") : ""
      ].join(" ").toLowerCase();
      return hay.includes(q);
    });

    const cards = filtered.map(function (m) {
      const transport = String(m.transport || "stdio").toLowerCase();
      const trBadgeClass = transport === "stdio" ? "badge-primary" : (transport === "http" ? "badge-secondary" : "badge-tertiary");
      const preview = transport === "stdio"
        ? ([m.command].concat(Array.isArray(m.args) ? m.args : []).filter(Boolean).join(" ") || "(no command)")
        : (m.url || "(no URL)");
      const tags = (Array.isArray(m.tags) ? m.tags : []).map(function (t) {
        return '<span class="m3-badge badge-subtle">#' + escapeHtml(t) + "</span>";
      }).join("");
      const explicitDeps = Array.isArray(m.dependencies) ? m.dependencies : [];
      const depBadge = explicitDeps.length > 0
        ? '<span class="m3-badge badge-primary">deps: ' + escapeHtml(explicitDeps.length) + "</span>"
        : (transport === "stdio" && m.command
          ? '<span class="m3-badge badge-subtle">auto-dep: ' + escapeHtml(m.command) + "</span>"
          : "");

      return (
        '<article class="item-card glass-surface" data-mcp-slug="' + escapeHtml(m.slug) + '">' +
          '<div class="card-head">' +
            '<div style="min-width:0;">' +
              '<h3 class="card-title">' + escapeHtml(m.name || m.slug) + "</h3>" +
              '<div class="card-slug">' + escapeHtml(m.slug) + "</div>" +
            "</div>" +
            '<span class="m3-badge ' + trBadgeClass + '">' + escapeHtml(transport.toUpperCase()) + "</span>" +
          "</div>" +
          '<p class="card-desc">' + escapeHtml(m.description || "No description provided.") + "</p>" +
          '<div class="code-preview" title="' + escapeHtml(preview) + '">' + escapeHtml(preview) + "</div>" +
          '<div class="tags-row">' +
            '<span class="m3-badge ' + (m.validated ? "badge-pass" : "badge-warn") + '">' + (m.validated ? "Validated" : "Needs Review") + "</span>" +
            '<span class="m3-badge ' + (m.shareable ? "badge-secondary" : "badge-subtle") + '">' + (m.shareable ? "Shareable" : "Private") + "</span>" +
            depBadge +
            tags +
          "</div>" +
          '<div class="card-actions">' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-filled" data-action="deploy-mcp" data-slug="' + escapeHtml(m.slug) + '">Deploy</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-action="deps-mcp" data-slug="' + escapeHtml(m.slug) + '">Deps</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-action="snippets-mcp" data-slug="' + escapeHtml(m.slug) + '">Snippets</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" data-action="edit-mcp" data-slug="' + escapeHtml(m.slug) + '">Edit</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-danger" data-action="delete-mcp" data-slug="' + escapeHtml(m.slug) + '">Delete</button>' +
          "</div>" +
        "</article>"
      );
    }).join("");

    return (
      '<section class="view-header glass-surface">' +
        '<div>' +
          '<h1 class="view-title">MCP Servers Catalogue</h1>' +
          '<p class="view-subtitle">Configure stdio, HTTP, and SSE servers once; deploy cleanly across every agent harness.</p>' +
        "</div>" +
        '<button type="button" class="m3-btn m3-btn-filled" id="btn-new-mcp">+ Add MCP Server</button>' +
      "</section>" +

      '<section class="panel glass-surface filter-bar">' +
        '<div class="search-box">' +
          '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>' +
          '<input type="search" id="mcp-search-input" class="m3-input" placeholder="Search MCP servers by name, tag, command, or URL..." value="' + escapeHtml(state.filters.mcpQuery) + '">' +
        "</div>" +
        '<div class="chip-group">' +
          ["all", "stdio", "http", "sse"].map(function (t) {
            const label = t === "all" ? "All Transports" : t.toUpperCase();
            return '<button type="button" class="m3-filter-chip' + (tr === t ? " active" : "") + '" data-mcp-filter="' + t + '">' + escapeHtml(label) + "</button>";
          }).join("") +
        "</div>" +
      "</section>" +

      (cards
        ? '<section class="cards-grid">' + cards + "</section>"
        : '<section class="empty-state glass-surface"><strong>No MCP servers match your filter</strong><span>Add a server or scan an existing agent harness to import servers automatically.</span></section>')
    );
  }

  function bindMCPsEvents() {
    const newBtn = document.getElementById("btn-new-mcp");
    if (newBtn) newBtn.addEventListener("click", function () { openMCPDialog(null); });

    const search = document.getElementById("mcp-search-input");
    if (search) {
      search.addEventListener("input", function () {
        state.filters.mcpQuery = this.value;
        renderActiveView();
        const el = document.getElementById("mcp-search-input");
        if (el) {
          el.focus();
          el.setSelectionRange(el.value.length, el.value.length);
        }
      });
    }

    document.querySelectorAll("[data-mcp-filter]").forEach(function (chip) {
      chip.addEventListener("click", function () {
        state.filters.mcpTransport = this.getAttribute("data-mcp-filter");
        renderActiveView();
      });
    });

    document.querySelectorAll("[data-action='deploy-mcp']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const m = state.mcps.find(function (x) { return x.slug === btn.getAttribute("data-slug"); });
        if (m) openDeployDialog("mcp", m);
      });
    });

    document.querySelectorAll("[data-action='deps-mcp']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const m = state.mcps.find(function (x) { return x.slug === btn.getAttribute("data-slug"); });
        if (m) openMCPDepsModal(m);
      });
    });

    document.querySelectorAll("[data-action='snippets-mcp']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const m = state.mcps.find(function (x) { return x.slug === btn.getAttribute("data-slug"); });
        if (m) openMCPSnippetsDialog(m);
      });
    });

    document.querySelectorAll("[data-action='edit-mcp']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const m = state.mcps.find(function (x) { return x.slug === btn.getAttribute("data-slug"); });
        if (m) openMCPDialog(m);
      });
    });

    document.querySelectorAll("[data-action='delete-mcp']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const slug = btn.getAttribute("data-slug");
        confirmAction(
          "Delete MCP Server",
          'Remove "' + slug + '" from the MCP PITA catalogue? Existing harness config files remain untouched unless removed separately.',
          "Delete Server",
          async function () {
            await apiFetch("/api/v1/mcps/" + encodeURIComponent(slug), { method: "DELETE" });
            showToast('Deleted MCP server "' + slug + '"', "pass");
            await refreshCurrentView();
          }
        );
      });
    });
  }

  function mapToLines(obj) {
    if (!obj || typeof obj !== "object") return "";
    return Object.keys(obj).sort().map(function (k) {
      return k + "=" + obj[k];
    }).join("\n");
  }

  function parseKeyValueLines(text) {
    const out = {};
    String(text || "").split(/\r?\n/).forEach(function (line) {
      const trimmed = line.trim();
      if (!trimmed || trimmed.startsWith("#")) return;
      let idx = trimmed.indexOf("=");
      if (idx < 0) idx = trimmed.indexOf(":");
      if (idx > 0) {
        const k = trimmed.slice(0, idx).trim();
        const v = trimmed.slice(idx + 1).trim();
        if (k) out[k] = v;
      }
    });
    return out;
  }

  function openMCPDialog(existing) {
    const isEdit = Boolean(existing);
    const m = existing || {
      slug: "",
      name: "",
      description: "",
      transport: "stdio",
      command: "",
      args: [],
      url: "",
      headers: {},
      env: {},
      cwd: "",
      tags: [],
      shareable: true
    };
    const transport = String(m.transport || "stdio").toLowerCase();

    const body =
      '<form id="mcp-form" style="display:flex;flex-direction:column;gap:14px;">' +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="mcp-name">Display Name *</label>' +
            '<input id="mcp-name" class="m3-input" required placeholder="e.g. Context7 Docs" value="' + escapeHtml(m.name) + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="mcp-slug">Slug *</label>' +
            '<input id="mcp-slug" class="m3-input mono" required ' + (isEdit ? "readonly" : "") + ' placeholder="context7-docs" value="' + escapeHtml(m.slug) + '">' +
          "</div>" +
        "</div>" +
        '<div class="field-group">' +
          '<label class="field-label" for="mcp-desc">Description</label>' +
          '<input id="mcp-desc" class="m3-input" placeholder="Short summary of tools and capabilities" value="' + escapeHtml(m.description || "") + '">' +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="mcp-transport">Transport *</label>' +
            '<select id="mcp-transport" class="m3-select">' +
              '<option value="stdio"' + (transport === "stdio" ? " selected" : "") + ">stdio (Local Subprocess)</option>" +
              '<option value="http"' + (transport === "http" ? " selected" : "") + ">http (Streamable HTTP)</option>" +
              '<option value="sse"' + (transport === "sse" ? " selected" : "") + ">sse (Server-Sent Events)</option>" +
            "</select>" +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="mcp-tags">Tags (comma-separated)</label>' +
            '<input id="mcp-tags" class="m3-input" placeholder="docs, search, local" value="' + escapeHtml((m.tags || []).join(", ")) + '">' +
          "</div>" +
        "</div>" +

        '<div id="mcp-stdio-fields" style="display:' + (transport === "stdio" ? "flex" : "none") + ';flex-direction:column;gap:12px;">' +
          '<div class="form-grid-2">' +
            '<div class="field-group">' +
              '<label class="field-label" for="mcp-command">Command *</label>' +
              '<input id="mcp-command" class="m3-input mono" placeholder="npx" value="' + escapeHtml(m.command || "") + '">' +
            "</div>" +
            '<div class="field-group">' +
              '<label class="field-label" for="mcp-cwd">Working Directory (optional)</label>' +
              '<input id="mcp-cwd" class="m3-input mono" placeholder="/path/to/cwd" value="' + escapeHtml(m.cwd || "") + '">' +
            "</div>" +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="mcp-args">Arguments (one per line)</label>' +
            '<textarea id="mcp-args" class="m3-textarea mono" style="min-height:76px;" placeholder="-y&#10;@upstash/context7-mcp">' + escapeHtml((m.args || []).join("\n")) + "</textarea>" +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="mcp-env">Environment Variables (KEY=VALUE per line)</label>' +
            '<textarea id="mcp-env" class="m3-textarea mono" style="min-height:80px;" placeholder="API_KEY=${API_KEY}&#10;NODE_ENV=production">' + escapeHtml(mapToLines(m.env)) + "</textarea>" +
          "</div>" +
        "</div>" +

        '<div id="mcp-remote-fields" style="display:' + (transport !== "stdio" ? "flex" : "none") + ';flex-direction:column;gap:12px;">' +
          '<div class="field-group">' +
            '<label class="field-label" for="mcp-url">Server Endpoint URL *</label>' +
            '<input id="mcp-url" class="m3-input mono" placeholder="https://example.com/mcp" value="' + escapeHtml(m.url || "") + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="mcp-headers">HTTP Headers (Header=Value or Header: Value per line)</label>' +
            '<textarea id="mcp-headers" class="m3-textarea mono" style="min-height:80px;" placeholder="Authorization=Bearer ${TOKEN}">' + escapeHtml(mapToLines(m.headers)) + "</textarea>" +
          "</div>" +
        "</div>" +

        '<div class="field-group">' +
          '<label class="field-label" for="mcp-deps">Dependencies (one per line: <code class="mono">name&gt;=min_ver | kind=runtime | package=pkg | hint=... | optional</code> or JSON array)</label>' +
          '<textarea id="mcp-deps" class="m3-textarea mono" style="min-height:76px;" placeholder="node>=20.0.0 | kind=runtime&#10;uv&#10;docker | optional | hint=Install Docker Desktop">' + escapeHtml(formatDependenciesInput(m.dependencies)) + "</textarea>" +
        "</div>" +

        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Shareable with Network Peers</div>' +
            '<div style="font-size:11.5px;color:var(--text-muted);">Secret env vars &amp; auth headers are automatically redacted to ${KEY} placeholders on export.</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="mcp-shareable" type="checkbox"' + (m.shareable !== false ? " checked" : "") + '><span class="m3-switch-track"></span></label>' +
        "</div>" +
      "</form>";

    const footer =
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Cancel</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="mcp-save-btn">' + (isEdit ? "Save Changes" : "Create MCP Server") + "</button>";

    const root = openModal(isEdit ? "Edit MCP Server" : "Add MCP Server", body, footer);
    const nameEl = root.querySelector("#mcp-name");
    const slugEl = root.querySelector("#mcp-slug");
    const trEl = root.querySelector("#mcp-transport");

    if (!isEdit) {
      nameEl.addEventListener("input", function () {
        if (!slugEl.dataset.touched) slugEl.value = normalizeSlug(nameEl.value);
      });
      slugEl.addEventListener("input", function () {
        slugEl.dataset.touched = "1";
      });
    }

    trEl.addEventListener("change", function () {
      const isStdio = trEl.value === "stdio";
      root.querySelector("#mcp-stdio-fields").style.display = isStdio ? "flex" : "none";
      root.querySelector("#mcp-remote-fields").style.display = isStdio ? "none" : "flex";
    });

    root.querySelector("#mcp-save-btn").addEventListener("click", async function () {
      const btn = this;
      const transportVal = trEl.value;
      let parsedDeps = [];
      try {
        parsedDeps = parseDependenciesInput(root.querySelector("#mcp-deps").value);
      } catch (depErr) {
        showToast("Invalid dependencies format: " + depErr.message, "warn");
        return;
      }
      const payload = {
        slug: normalizeSlug(slugEl.value || nameEl.value),
        name: nameEl.value.trim(),
        description: root.querySelector("#mcp-desc").value.trim(),
        transport: transportVal,
        dependencies: parsedDeps,
        tags: root.querySelector("#mcp-tags").value.split(",").map(function (s) { return s.trim(); }).filter(Boolean),
        shareable: root.querySelector("#mcp-shareable").checked
      };

      if (!payload.name || !payload.slug) {
        showToast("Name and slug are required", "warn");
        return;
      }

      if (transportVal === "stdio") {
        payload.command = root.querySelector("#mcp-command").value.trim();
        payload.args = root.querySelector("#mcp-args").value.split(/\r?\n/).map(function (s) { return s.trim(); }).filter(Boolean);
        payload.cwd = root.querySelector("#mcp-cwd").value.trim();
        payload.env = parseKeyValueLines(root.querySelector("#mcp-env").value);
        if (!payload.command) {
          showToast("Command is required for stdio transport", "warn");
          return;
        }
      } else {
        payload.url = root.querySelector("#mcp-url").value.trim();
        payload.headers = parseKeyValueLines(root.querySelector("#mcp-headers").value);
        if (!payload.url) {
          showToast("URL is required for HTTP/SSE transport", "warn");
          return;
        }
      }

      btn.disabled = true;
      try {
        if (isEdit) {
          await apiFetch("/api/v1/mcps/" + encodeURIComponent(m.slug), { method: "PUT", body: payload });
          showToast('Updated MCP "' + payload.slug + '"', "pass");
        } else {
          await apiFetch("/api/v1/mcps", { method: "POST", body: payload });
          showToast('Created MCP "' + payload.slug + '"', "pass");
        }
        closeModal();
        await refreshCurrentView();
      } catch (err) {
        showToast(err.message, "fail");
        btn.disabled = false;
      }
    });
  }

  function formatDependenciesInput(deps) {
    if (!Array.isArray(deps) || !deps.length) return "";
    const pkgManagers = ["brew", "port", "apt", "dnf", "yum", "pacman", "zypper", "apk", "nix", "winget", "scoop", "choco", "npm", "pnpm", "bun", "uv", "pip", "go", "cargo", "darwin", "linux", "windows"];
    return deps.map(function (d) {
      if (!d || !d.name) return "";
      let head = d.name;
      if (d.min_version) head += ">=" + d.min_version;
      const parts = [head];
      if (d.kind) parts.push("kind=" + d.kind);
      if (d.check_cmd && d.check_cmd !== d.name) parts.push("cmd=" + d.check_cmd);
      if (d.version_arg) parts.push("verarg=" + d.version_arg);
      if (d.package) parts.push("package=" + d.package);
      if (d.packages && typeof d.packages === "object") {
        Object.keys(d.packages).sort().forEach(function (k) {
          if (d.packages[k] && pkgManagers.includes(k)) {
            parts.push(k + "=" + d.packages[k]);
          } else if (d.packages[k]) {
            parts.push("pkg:" + k + "=" + d.packages[k]);
          }
        });
      }
      if (d.install_hint) parts.push("hint=" + d.install_hint);
      if (d.optional) parts.push("optional");
      return parts.join(" | ");
    }).filter(Boolean).join("\n");
  }

  function parseDependenciesInput(raw) {
    const text = String(raw || "").trim();
    if (!text) return [];
    if (text.startsWith("[")) {
      const parsed = JSON.parse(text);
      if (!Array.isArray(parsed)) throw new Error("JSON dependencies must be an array");
      return parsed.filter(function (x) { return x && x.name; });
    }
    const pkgManagers = new Set(["brew", "port", "apt", "dnf", "yum", "pacman", "zypper", "apk", "nix", "winget", "scoop", "choco", "npm", "pnpm", "bun", "uv", "pip", "go", "cargo", "darwin", "linux", "windows"]);
    const out = [];
    text.split(/\r?\n/).forEach(function (line) {
      const trimmed = line.trim();
      if (!trimmed || trimmed.startsWith("#")) return;
      const segs = trimmed.split("|").map(function (s) { return s.trim(); }).filter(Boolean);
      if (!segs.length) return;
      let spec = segs[0];
      let minVer = "";
      const geIdx = spec.indexOf(">=");
      const atIdx = spec.indexOf("@");
      if (geIdx > 0) {
        minVer = spec.slice(geIdx + 2).trim();
        spec = spec.slice(0, geIdx).trim();
      } else if (atIdx > 0) {
        minVer = spec.slice(atIdx + 1).trim();
        spec = spec.slice(0, atIdx).trim();
      }
      if (!spec) return;
      const dep = { name: spec };
      if (minVer) dep.min_version = minVer;
      const pkgs = {};
      segs.slice(1).forEach(function (part) {
        const lower = part.toLowerCase();
        if (lower === "optional" || lower === "optional=true") {
          dep.optional = true;
          return;
        }
        const eq = part.indexOf("=");
        if (eq <= 0) return;
        const k = part.slice(0, eq).trim().toLowerCase();
        const v = part.slice(eq + 1).trim();
        if (!v) return;
        if (k === "kind") dep.kind = v;
        else if (k === "cmd" || k === "check_cmd") dep.check_cmd = v;
        else if (k === "verarg" || k === "version_arg") dep.version_arg = v;
        else if (k === "min_version" || k === "min") dep.min_version = v;
        else if (k === "package" || k === "pkg") dep.package = v;
        else if (k === "hint" || k === "install_hint") dep.install_hint = v;
        else if (k.startsWith("pkg:")) pkgs[k.slice(4)] = v;
        else if (pkgManagers.has(k)) pkgs[k] = v;
      });
      if (Object.keys(pkgs).length) dep.packages = pkgs;
      out.push(dep);
    });
    return out;
  }

  function renderDepInstallReportHtml(rep) {
    if (!rep) return "";
    const results = Array.isArray(rep.results) ? rep.results : [];
    const errors = Array.isArray(rep.errors) ? rep.errors : [];
    const headerBadge = rep.dry_run
      ? '<span class="m3-badge badge-secondary">DRY RUN</span>'
      : (rep.all_satisfied ? '<span class="m3-badge badge-pass">ALL SATISFIED</span>' : '<span class="m3-badge badge-warn">INCOMPLETE</span>');

    const rows = results.map(function (r) {
      const st = String(r.status || "").toLowerCase();
      const cls = st === "installed" || st === "already_installed" ? "badge-pass" : (st === "planned" ? "badge-secondary" : (st === "failed" ? "badge-fail" : "badge-warn"));
      return (
        '<div class="dep-row">' +
          '<div class="dep-row-head">' +
            '<div><strong class="mono">' + escapeHtml(r.name) + '</strong> <span class="m3-badge ' + cls + '">' + escapeHtml(st.toUpperCase()) + "</span></div>" +
            (r.duration_ms ? '<span class="mono" style="font-size:11px;color:var(--text-muted);">' + escapeHtml(r.duration_ms) + "ms</span>" : "") +
          "</div>" +
          (r.plan && r.plan.display_cmd ? '<div class="dep-cmd-box">' + escapeHtml((r.plan.manager ? "[" + r.plan.manager + "] " : "") + r.plan.display_cmd) + "</div>" : "") +
          (r.output ? '<pre class="dep-log-box">' + escapeHtml(r.output) + "</pre>" : "") +
          (r.error ? '<div style="font-size:12px;color:var(--fail-fg);">' + escapeHtml(r.error) + "</div>" : "") +
        "</div>"
      );
    }).join("");

    return (
      '<div style="display:flex;flex-direction:column;gap:10px;padding:12px;border-radius:12px;border:1px solid var(--glass-border, rgba(255,255,255,0.12));background:rgba(255,255,255,0.03);">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
          '<span class="field-label" style="margin:0;">Dependency Installation Report</span>' +
          headerBadge +
        "</div>" +
        (rows || '<div style="font-size:12.5px;color:var(--text-secondary);">No dependencies required execution.</div>') +
        (errors.length ? '<pre class="dep-log-box" style="color:var(--fail-fg);">' + escapeHtml(errors.join("\n")) + "</pre>" : "") +
      "</div>"
    );
  }

  async function openMCPDepsModal(mcp) {
    let currentMCP = mcp;
    let checkReport = null;
    let installReport = null;

    function renderEnvSection(env) {
      if (!env) return "";
      const sys = Array.isArray(env.system_managers) ? env.system_managers : [];
      const eco = Array.isArray(env.ecosystem_managers) ? env.ecosystem_managers : [];
      const renderMgrChips = function (list) {
        return list.map(function (mgr) {
          const cls = mgr.available ? "badge-pass" : "badge-subtle";
          return '<span class="m3-badge ' + cls + '" title="' + escapeHtml(mgr.path || mgr.command || "") + '">' +
            escapeHtml(mgr.id) + (mgr.primary ? " ★" : "") + (mgr.available ? " ✓" : "") +
          "</span>";
        }).join("");
      };
      return (
        '<div class="field-group" style="padding:12px;border-radius:12px;border:1px solid var(--glass-border, rgba(255,255,255,0.12));background:rgba(255,255,255,0.03);gap:8px;">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
            '<strong style="font-size:13px;">Host Environment: ' + escapeHtml((env.os || "?") + "/" + (env.arch || "?")) + "</strong>" +
            '<div class="tags-row">' +
              (env.shell ? '<span class="m3-badge badge-subtle mono">shell: ' + escapeHtml(env.shell) + "</span>" : "") +
              '<span class="m3-badge ' + (env.elevated ? "badge-warn" : "badge-subtle") + '">' + (env.elevated ? "Elevated" : "Standard User") + "</span>" +
              (env.primary_manager ? '<span class="m3-badge badge-primary">Primary: ' + escapeHtml(env.primary_manager) + "</span>" : "") +
            "</div>" +
          "</div>" +
          (sys.length ? '<div style="display:flex;gap:6px;flex-wrap:wrap;align-items:center;"><span style="font-size:11.5px;color:var(--text-muted);font-weight:700;">System:</span>' + renderMgrChips(sys) + "</div>" : "") +
          (eco.length ? '<div style="display:flex;gap:6px;flex-wrap:wrap;align-items:center;"><span style="font-size:11.5px;color:var(--text-muted);font-weight:700;">Ecosystems:</span>' + renderMgrChips(eco) + "</div>" : "") +
        "</div>"
      );
    }

    function buildDepsBody() {
      if (!checkReport) {
        return '<div class="empty-state"><strong>Probing host package managers &amp; dependency binaries...</strong></div>';
      }
      const items = Array.isArray(checkReport.dependencies) ? checkReport.dependencies : [];
      const explicitNames = new Set((Array.isArray(currentMCP.dependencies) ? currentMCP.dependencies : []).map(function (d) { return String(d.name || "").toLowerCase(); }));
      const statusBadge = checkReport.all_satisfied
        ? '<span class="m3-badge badge-pass">ALL REQUIRED SATISFIED</span>'
        : '<span class="m3-badge badge-warn">' + escapeHtml(checkReport.missing_count || 0) + " MISSING</span>";

      const depRows = items.length
        ? items.map(function (it) {
            const d = it.dependency || {};
            const depName = d.name || "";
            const isExplicit = explicitNames.has(depName.toLowerCase());
            const badgeCls = it.satisfied ? "badge-pass" : (d.optional ? "badge-warn" : "badge-fail");
            const badgeTxt = it.satisfied ? "SATISFIED" : (d.optional ? "OPTIONAL MISSING" : "MISSING");
            const plan = it.install_plan || null;
            return (
              '<div class="dep-row">' +
                '<div class="dep-row-head">' +
                  '<div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">' +
                    '<strong class="mono">' + escapeHtml(depName) + "</strong>" +
                    (d.min_version ? '<span class="m3-badge badge-subtle mono">&ge; ' + escapeHtml(d.min_version) + "</span>" : "") +
                    '<span class="m3-badge ' + badgeCls + '">' + badgeTxt + "</span>" +
                    '<span class="m3-badge badge-subtle">' + (it.inferred ? "Auto-inferred" : "Mapped") + "</span>" +
                    (d.kind ? '<span class="m3-badge badge-subtle">' + escapeHtml(d.kind) + "</span>" : "") +
                  "</div>" +
                  '<div style="display:flex;align-items:center;gap:6px;">' +
                    (it.version ? '<span class="mono" style="font-size:11.5px;color:var(--pass-fg);">' + escapeHtml(it.version) + "</span>" : "") +
                    (isExplicit ? '<button type="button" class="m3-btn m3-btn-sm m3-btn-danger" data-unmap-dep="' + escapeHtml(depName) + '">Unmap</button>' : "") +
                  "</div>" +
                "</div>" +
                (it.found_path ? '<div class="mono" style="font-size:11.5px;color:var(--text-muted);">Path: ' + escapeHtml(it.found_path) + "</div>" : "") +
                (plan ? '<div class="dep-cmd-box">' +
                  '<span style="font-weight:700;">' + escapeHtml(plan.manager || "installer") + (plan.needs_sudo ? " (sudo)" : "") + ":</span> " +
                  escapeHtml(plan.display_cmd || "") +
                "</div>" : "") +
                (d.install_hint ? '<div style="font-size:12px;color:var(--text-secondary);">Hint: ' + escapeHtml(d.install_hint) + "</div>" : "") +
                (it.error ? '<div style="font-size:12px;color:var(--warn-fg);">' + escapeHtml(it.error) + "</div>" : "") +
              "</div>"
            );
          }).join("")
        : '<div class="empty-state"><strong>No dependencies required or inferred</strong><span>HTTP/SSE servers or standalone binaries without external runtimes need no extra packages.</span></div>';

      return (
        renderEnvSection(checkReport.environment || state.depsEnv) +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
          '<div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">' +
            '<span class="field-label" style="margin:0;">Mapped &amp; Inferred Prerequisites (' + escapeHtml(items.length) + ")</span>" +
            statusBadge +
          "</div>" +
          '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="deps-refresh-btn">Re-Check</button>' +
        "</div>" +
        '<div style="display:flex;flex-direction:column;gap:8px;">' + depRows + "</div>" +
        '<div class="field-group" style="padding:12px;border-radius:12px;border:1px solid var(--glass-border, rgba(255,255,255,0.12));background:rgba(255,255,255,0.03);gap:8px;">' +
          '<span class="field-label" style="margin:0;">Map Explicit Dependency</span>' +
          '<div class="form-grid-2">' +
            '<input id="dep-map-name" class="m3-input mono" placeholder="Command / runtime e.g. node, uv, docker">' +
            '<select id="dep-map-kind" class="m3-select">' +
              '<option value="runtime">runtime</option>' +
              '<option value="binary">binary</option>' +
              '<option value="npm">npm</option>' +
              '<option value="uv">uv</option>' +
              '<option value="pip">pip</option>' +
              '<option value="go">go</option>' +
              '<option value="cargo">cargo</option>' +
              '<option value="system">system</option>' +
            "</select>" +
          "</div>" +
          '<div class="form-grid-2">' +
            '<input id="dep-map-minver" class="m3-input mono" placeholder="Min version (optional, e.g. 20.0.0)">' +
            '<input id="dep-map-pkg" class="m3-input mono" placeholder="Package override (optional, e.g. nodejs)">' +
          "</div>" +
          '<div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap;">' +
            '<input id="dep-map-hint" class="m3-input" style="flex:1;min-width:200px;" placeholder="Manual install hint (optional)">' +
            '<label style="display:flex;align-items:center;gap:6px;font-size:12.5px;"><input id="dep-map-optional" type="checkbox"> Optional</label>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" id="dep-map-add-btn">+ Map Dependency</button>' +
          "</div>" +
        "</div>" +
        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:12.5px;font-weight:700;">Include Optional Dependencies During Install</div>' +
            '<div style="font-size:11px;color:var(--text-muted);">Applies the resolved cross-platform manager (brew, apt/dnf/pacman, winget/scoop/choco, npm/uv/pip/go/cargo).</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="deps-include-optional" type="checkbox"><span class="m3-switch-track"></span></label>' +
        "</div>" +
        (installReport ? renderDepInstallReportHtml(installReport) : "")
      );
    }

    const root = openModal(
      'Dependencies — "' + (mcp.name || mcp.slug) + '"',
      '<div id="mcp-deps-modal-body" style="display:flex;flex-direction:column;gap:14px;">' + buildDepsBody() + "</div>",
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>' +
      '<button type="button" class="m3-btn m3-btn-tonal" id="deps-dryrun-btn">Dry-Run Plan</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="deps-install-btn">Install Missing Deps</button>',
      { wide: true }
    );

    const bodyEl = root.querySelector("#mcp-deps-modal-body");

    function bindBodyEvents() {
      const refBtn = root.querySelector("#deps-refresh-btn");
      if (refBtn) {
        refBtn.addEventListener("click", function () {
          loadCheck();
        });
      }
      root.querySelectorAll("[data-unmap-dep]").forEach(function (btn) {
        btn.addEventListener("click", async function () {
          const target = btn.getAttribute("data-unmap-dep").toLowerCase();
          const nextDeps = (Array.isArray(currentMCP.dependencies) ? currentMCP.dependencies : []).filter(function (d) {
            return String(d.name || "").toLowerCase() !== target;
          });
          await saveUpdatedDeps(nextDeps, 'Removed explicit dependency "' + target + '"');
        });
      });
      const addBtn = root.querySelector("#dep-map-add-btn");
      if (addBtn) {
        addBtn.addEventListener("click", async function () {
          const depName = root.querySelector("#dep-map-name").value.trim();
          if (!depName) {
            showToast("Dependency command/name is required", "warn");
            return;
          }
          const newDep = {
            name: depName,
            kind: root.querySelector("#dep-map-kind").value,
            optional: root.querySelector("#dep-map-optional").checked
          };
          const minV = root.querySelector("#dep-map-minver").value.trim();
          const pkgV = root.querySelector("#dep-map-pkg").value.trim();
          const hintV = root.querySelector("#dep-map-hint").value.trim();
          if (minV) newDep.min_version = minV;
          if (pkgV) newDep.package = pkgV;
          if (hintV) newDep.install_hint = hintV;

          const cur = (Array.isArray(currentMCP.dependencies) ? currentMCP.dependencies : []).filter(function (d) {
            return String(d.name || "").toLowerCase() !== depName.toLowerCase();
          });
          cur.push(newDep);
          await saveUpdatedDeps(cur, 'Mapped dependency "' + depName + '"');
        });
      }
    }

    async function saveUpdatedDeps(nextDeps, msg) {
      try {
        const updatedPayload = Object.assign({}, currentMCP, { dependencies: nextDeps });
        const saved = await apiFetch("/api/v1/mcps/" + encodeURIComponent(currentMCP.slug), {
          method: "PUT",
          body: updatedPayload
        });
        if (saved && saved.slug) currentMCP = saved;
        else currentMCP = updatedPayload;
        showToast(msg, "pass");
        await loadCheck();
        await refreshCurrentView();
      } catch (err) {
        showToast(err.message, "fail");
      }
    }

    async function loadCheck() {
      try {
        checkReport = await apiFetch("/api/v1/mcps/" + encodeURIComponent(currentMCP.slug) + "/deps");
        bodyEl.innerHTML = buildDepsBody();
        bindBodyEvents();
      } catch (err) {
        bodyEl.innerHTML = '<div class="finding-card" style="border-color:var(--fail-border);color:var(--fail-fg);">Failed to check dependencies: ' + escapeHtml(err.message) + "</div>";
      }
    }

    async function runInstall(dryRun) {
      const dryBtn = root.querySelector("#deps-dryrun-btn");
      const instBtn = root.querySelector("#deps-install-btn");
      const incEl = root.querySelector("#deps-include-optional");
      const includeOptional = incEl ? Boolean(incEl.checked) : false;
      dryBtn.disabled = true;
      instBtn.disabled = true;
      try {
        installReport = await apiFetch("/api/v1/mcps/" + encodeURIComponent(currentMCP.slug) + "/deps/install", {
          method: "POST",
          body: { dry_run: dryRun, include_optional: includeOptional }
        });
        if (installReport && installReport.post_check && installReport.post_check.dependencies) {
          checkReport = installReport.post_check;
        } else {
          checkReport = await apiFetch("/api/v1/mcps/" + encodeURIComponent(currentMCP.slug) + "/deps");
        }
        bodyEl.innerHTML = buildDepsBody();
        const newInc = root.querySelector("#deps-include-optional");
        if (newInc) newInc.checked = includeOptional;
        bindBodyEvents();
        showToast(
          dryRun
            ? "Dry-run install plan computed"
            : (installReport.all_satisfied ? "All required dependencies satisfied" : "Dependency install finished with warnings"),
          dryRun || installReport.all_satisfied ? "pass" : "warn"
        );
        if (!dryRun) await loadHealth();
      } catch (err) {
        showToast(err.message, "fail");
      } finally {
        dryBtn.disabled = false;
        instBtn.disabled = false;
      }
    }

    root.querySelector("#deps-dryrun-btn").addEventListener("click", function () { runInstall(true); });
    root.querySelector("#deps-install-btn").addEventListener("click", function () { runInstall(false); });
    loadCheck();
  }

  function renderHarnessSnippet(harnessID, mcp) {
    const slug = mcp.slug || "my-mcp";
    const tr = String(mcp.transport || "stdio").toLowerCase();
    const args = Array.isArray(mcp.args) ? mcp.args : [];
    const env = mcp.env && Object.keys(mcp.env).length ? mcp.env : undefined;
    const headers = mcp.headers && Object.keys(mcp.headers).length ? mcp.headers : undefined;

    if (harnessID === "codex") {
      const lines = ["[mcp_servers." + slug + "]"];
      if (tr === "stdio") {
        lines.push("command = " + JSON.stringify(mcp.command || ""));
        if (args.length) lines.push("args = " + JSON.stringify(args));
        if (mcp.cwd) lines.push("cwd = " + JSON.stringify(mcp.cwd));
      } else {
        lines.push("url = " + JSON.stringify(mcp.url || ""));
      }
      lines.push("enabled = true");
      if (env) {
        lines.push("", "[mcp_servers." + slug + ".env]");
        Object.keys(env).sort().forEach(function (k) {
          lines.push(k + " = " + JSON.stringify(env[k]));
        });
      }
      if (headers) {
        lines.push("", "[mcp_servers." + slug + ".http_headers]");
        Object.keys(headers).sort().forEach(function (k) {
          lines.push(JSON.stringify(k) + " = " + JSON.stringify(headers[k]));
        });
      }
      return { format: "TOML", code: lines.join("\n") };
    }

    if (harnessID === "vscode-copilot") {
      const entry = tr === "stdio"
        ? { type: "stdio", command: mcp.command || "", args: args }
        : { type: tr, url: mcp.url || "" };
      if (tr === "stdio" && env) entry.env = env;
      if (tr !== "stdio" && headers) entry.headers = headers;
      return { format: "JSON", code: JSON.stringify({ servers: { [slug]: entry } }, null, 2) };
    }

    if (harnessID === "opencode") {
      const entry = tr === "stdio"
        ? { type: "local", command: [mcp.command || ""].concat(args).filter(Boolean), enabled: true }
        : { type: "remote", url: mcp.url || "", enabled: true };
      if (tr === "stdio" && env) entry.environment = env;
      if (tr !== "stdio" && headers) entry.headers = headers;
      return { format: "JSON", code: JSON.stringify({ mcp: { [slug]: entry } }, null, 2) };
    }

    if (harnessID === "zed") {
      let entry;
      if (tr === "stdio") {
        const cmdObj = { path: mcp.command || "", args: args };
        if (env) cmdObj.env = env;
        entry = { command: cmdObj, settings: {} };
      } else {
        entry = { url: mcp.url || "" };
        if (headers) entry.headers = headers;
      }
      return { format: "JSON", code: JSON.stringify({ context_servers: { [slug]: entry } }, null, 2) };
    }

    const entry = tr === "stdio"
      ? { command: mcp.command || "", args: args }
      : { url: mcp.url || "" };
    if (tr === "stdio" && mcp.cwd) entry.cwd = mcp.cwd;
    if (tr === "stdio" && env) entry.env = env;
    if (tr !== "stdio" && headers) entry.headers = headers;
    return { format: "JSON", code: JSON.stringify({ mcpServers: { [slug]: entry } }, null, 2) };
  }

  function openMCPSnippetsDialog(mcp) {
    const harnesses = state.harnesses.length ? state.harnesses : FALLBACK_HARNESSES;
    let activeID = harnesses[0].id;

    function buildBody() {
      const res = renderHarnessSnippet(activeID, mcp);
      const activeH = harnesses.find(function (h) { return h.id === activeID; }) || harnesses[0];
      return (
        '<div class="chip-group">' +
          harnesses.map(function (h) {
            return '<button type="button" class="m3-filter-chip' + (h.id === activeID ? " active" : "") + '" data-snip-harness="' + escapeHtml(h.id) + '">' + escapeHtml(h.name) + "</button>";
          }).join("") +
        "</div>" +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
          '<span class="field-hint">Global: <code class="mono">' + escapeHtml(activeH.global_mcp_path || "N/A") + "</code>" +
          (activeH.project_mcp_path ? ' &middot; Project: <code class="mono">' + escapeHtml(activeH.project_mcp_path) + "</code>" : "") +
          "</span>" +
          '<span class="m3-badge badge-primary">' + escapeHtml(res.format) + "</span>" +
        "</div>" +
        '<pre class="pre-code" id="snippet-code-box">' + escapeHtml(res.code) + "</pre>"
      );
    }

    const root = openModal(
      'Config Snippets — "' + (mcp.name || mcp.slug) + '"',
      '<div id="snippet-modal-wrap">' + buildBody() + "</div>",
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="copy-snippet-btn">Copy Snippet</button>',
      { wide: true }
    );

    function wireTabs() {
      root.querySelectorAll("[data-snip-harness]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          activeID = this.getAttribute("data-snip-harness");
          root.querySelector("#snippet-modal-wrap").innerHTML = buildBody();
          wireTabs();
        });
      });
    }
    wireTabs();

    root.querySelector("#copy-snippet-btn").addEventListener("click", function () {
      const code = root.querySelector("#snippet-code-box").textContent;
      copyText(code, activeID + " config snippet");
    });
  }

  // =========================================================================
  // Shared Deploy to Harness Dialog (MCP & Skill)
  // =========================================================================

  async function openDeployDialog(itemType, item) {
    if (itemType === "skill" && item.validation_status === "fail") {
      showToast('Deployment blocked: "' + item.slug + '" failed security validation. Inspect findings first.', "fail");
      openSecurityReportModal(item);
      return;
    }

    let harnesses = state.harnesses.length ? state.harnesses : FALLBACK_HARNESSES;
    let scope = "global";
    let projectPath = state.projectDir || ".";

    const body =
      '<div style="display:flex;flex-direction:column;gap:14px;">' +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<span class="field-label">Target Scope</span>' +
            '<div class="chip-group">' +
              '<button type="button" class="m3-filter-chip active" data-deploy-scope="global">Global (User Home)</button>' +
              '<button type="button" class="m3-filter-chip" data-deploy-scope="project">Project Local</button>' +
            "</div>" +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="deploy-project-dir">Project Directory</label>' +
            '<div style="display:flex;gap:8px;">' +
              '<input id="deploy-project-dir" class="m3-input mono" value="' + escapeHtml(projectPath) + '">' +
              '<button type="button" class="m3-btn m3-btn-tonal" id="deploy-autodetect-btn">Auto-Detect</button>' +
            "</div>" +
          "</div>" +
        "</div>" +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
          '<span class="field-label">Select Target Coding Harnesses</span>' +
          '<div class="chip-group">' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="deploy-select-all">Select All Supported</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="deploy-clear-all">Clear</button>' +
          "</div>" +
        "</div>" +
        '<div id="deploy-harness-list" class="harness-checklist"></div>' +
        (itemType === "mcp"
          ? '<div class="switch-row">' +
              '<div>' +
                '<div style="font-size:12.5px;font-weight:700;">Auto-Install Missing MCP Dependencies</div>' +
                '<div style="font-size:11px;color:var(--text-muted);">Detects OS package manager (brew, apt/dnf/pacman, winget/scoop/choco, npm, uv) and installs prerequisites before applying.</div>' +
              "</div>" +
              '<label class="m3-switch"><input id="deploy-install-deps" type="checkbox"><span class="m3-switch-track"></span></label>' +
            "</div>"
          : "") +
        '<div id="deploy-results-box" style="display:none;"></div>' +
      "</div>";

    const footer =
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="deploy-submit-btn">Deploy Now</button>';

    const root = openModal(
      "Deploy " + (itemType === "mcp" ? "MCP Server" : "Skill") + ': "' + (item.name || item.slug) + '"',
      body,
      footer,
      { wide: true }
    );

    function isSupported(h) {
      if (scope === "global" && !h.supports_global) return false;
      if (scope === "project" && !h.supports_project) return false;
      if (itemType === "skill" && !h.supports_skills) return false;
      return true;
    }

    function renderList(preselectDetected) {
      const box = root.querySelector("#deploy-harness-list");
      const previouslyChecked = new Set(
        Array.from(box.querySelectorAll("input[type='checkbox']:checked")).map(function (cb) { return cb.value; })
      );

      box.innerHTML = harnesses.map(function (h) {
        const ok = isSupported(h);
        const detected = scope === "global" ? h.detected_global : h.detected_project;
        const checked = preselectDetected ? (ok && detected) : (ok && previouslyChecked.has(h.id));
        return (
          '<label class="harness-check-item" style="' + (ok ? "" : "opacity:0.45;cursor:not-allowed;") + '">' +
            '<input type="checkbox" value="' + escapeHtml(h.id) + '"' + (checked ? " checked" : "") + (ok ? "" : " disabled") + ">" +
            '<div style="min-width:0;flex:1;">' +
              '<div style="font-size:13px;font-weight:700;display:flex;align-items:center;gap:6px;flex-wrap:wrap;">' +
                "<span>" + escapeHtml(h.name) + "</span>" +
                (detected ? '<span class="m3-badge badge-pass">Detected</span>' : "") +
              "</div>" +
              '<div style="font-size:11px;color:var(--text-muted);">' +
                escapeHtml(h.vendor || "") + " &middot; " + escapeHtml(String(h.config_format || "json").toUpperCase()) +
                (!ok ? " &middot; Unsupported" : "") +
              "</div>" +
            "</div>" +
          "</label>"
        );
      }).join("");
    }

    renderList(true);

    root.querySelectorAll("[data-deploy-scope]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        scope = this.getAttribute("data-deploy-scope");
        root.querySelectorAll("[data-deploy-scope]").forEach(function (b) {
          b.classList.toggle("active", b === btn);
        });
        renderList(true);
      });
    });

    root.querySelector("#deploy-autodetect-btn").addEventListener("click", async function () {
      const btn = this;
      btn.disabled = true;
      try {
        projectPath = root.querySelector("#deploy-project-dir").value.trim();
        harnesses = await loadHarnesses(projectPath);
        renderList(true);
        const count = root.querySelectorAll("#deploy-harness-list input[type='checkbox']:checked").length;
        showToast("Auto-detected " + count + " harness(es) for " + scope + " scope", count ? "pass" : "warn");
      } catch (err) {
        showToast(err.message, "fail");
      } finally {
        btn.disabled = false;
      }
    });

    root.querySelector("#deploy-select-all").addEventListener("click", function () {
      root.querySelectorAll("#deploy-harness-list input[type='checkbox']:not(:disabled)").forEach(function (cb) {
        cb.checked = true;
      });
    });

    root.querySelector("#deploy-clear-all").addEventListener("click", function () {
      root.querySelectorAll("#deploy-harness-list input[type='checkbox']").forEach(function (cb) {
        cb.checked = false;
      });
    });

    root.querySelector("#deploy-submit-btn").addEventListener("click", async function () {
      const btn = this;
      const targets = Array.from(root.querySelectorAll("#deploy-harness-list input[type='checkbox']:checked")).map(function (cb) {
        return cb.value;
      });
      if (!targets.length) {
        showToast("Select at least one target harness", "warn");
        return;
      }
      projectPath = root.querySelector("#deploy-project-dir").value.trim();
      const endpoint = itemType === "mcp"
        ? "/api/v1/mcps/" + encodeURIComponent(item.slug) + "/apply"
        : "/api/v1/skills/" + encodeURIComponent(item.slug) + "/apply";
      const installDepsEl = itemType === "mcp" ? root.querySelector("#deploy-install-deps") : null;
      const reqBody = { targets: targets, scope: scope, project_dir: projectPath };
      if (installDepsEl && installDepsEl.checked) reqBody.install_deps = true;

      btn.disabled = true;
      try {
        const res = await apiFetch(endpoint, {
          method: "POST",
          body: reqBody
        });
        const results = unwrapList(res, ["results", "apply_results", "items"]);
        const okCount = results.filter(function (r) { return r.action === "applied"; }).length;
        const errCount = results.filter(function (r) { return r.action === "error" || r.error; }).length;

        const rBox = root.querySelector("#deploy-results-box");
        rBox.style.display = "block";
        rBox.innerHTML =
          (res && res.dep_install ? renderDepInstallReportHtml(res.dep_install) : "") +
          '<div class="field-label" style="margin-bottom:8px;margin-top:' + (res && res.dep_install ? "10px" : "0") + ';">Deployment Results</div>' +
          '<div class="audit-list">' +
            results.map(function (r) {
              const badge = r.error || r.action === "error" ? "badge-fail" : (r.action === "applied" ? "badge-pass" : "badge-warn");
              return (
                '<div class="audit-row">' +
                  '<div style="min-width:0;">' +
                    '<strong>' + escapeHtml(r.harness_name || r.harness_id) + '</strong> ' +
                    '<span class="m3-badge ' + badge + '">' + escapeHtml(r.action || "applied") + "</span>" +
                    '<div class="mono" style="font-size:11px;color:var(--text-muted);margin-top:2px;word-break:break-all;">' + escapeHtml(r.target_path || "") + "</div>" +
                    (r.error ? '<div style="font-size:11.5px;color:var(--fail-fg);margin-top:2px;">' + escapeHtml(r.error) + "</div>" : "") +
                  "</div>" +
                "</div>"
              );
            }).join("") +
          "</div>";

        showToast(
          "Deployed to " + okCount + " harness(es)" + (errCount ? " (" + errCount + " error)" : ""),
          errCount ? "warn" : "pass"
        );
        await loadHealth();
      } catch (err) {
        showToast(err.message, "fail");
      } finally {
        btn.disabled = false;
      }
    });
  }

  // =========================================================================
  // View 3: Skills & Security Lab
  // =========================================================================

  function statusBadgeClass(status) {
    switch (String(status || "").toLowerCase()) {
      case "pass": return "badge-pass";
      case "warn": return "badge-warn";
      case "fail": return "badge-fail";
      default: return "badge-subtle";
    }
  }

  function renderSkillsView() {
    const q = state.filters.skillQuery.trim().toLowerCase();
    const st = state.filters.skillStatus;

    const filtered = state.skills.filter(function (s) {
      const sStatus = String(s.validation_status || "pending").toLowerCase();
      if (st !== "all" && sStatus !== st) return false;
      if (!q) return true;
      const hay = [
        s.slug, s.name, s.description, s.author,
        Array.isArray(s.tags) ? s.tags.join(" ") : ""
      ].join(" ").toLowerCase();
      return hay.includes(q);
    });

    const cards = filtered.map(function (s) {
      const status = String(s.validation_status || "pending").toLowerCase();
      const score = Number(s.risk_score || 0);
      const riskColor = score >= 50 ? "var(--fail-fg)" : (score >= 20 ? "var(--warn-fg)" : "var(--pass-fg)");
      const riskBorder = score >= 50 ? "var(--fail-border)" : (score >= 20 ? "var(--warn-border)" : "var(--pass-border)");
      const riskBg = score >= 50 ? "var(--fail-bg)" : (score >= 20 ? "var(--warn-bg)" : "var(--pass-bg)");
      const shaShort = s.sha256 ? String(s.sha256).slice(0, 12) : "unhashed";
      const fileCount = s.files ? Object.keys(s.files).length : 0;
      const agentScan = s.validation && s.validation.agent_scan ? s.validation.agent_scan : null;
      const agentStatus = agentScan ? String(agentScan.status || "").toLowerCase() : "";
      const agentLabel = agentScan
        ? ("Ghostty: " + (agentStatus === "skipped_no_agent" ? "NO AGENT" : agentStatus.toUpperCase()) + (agentScan.harness_id ? " (" + agentScan.harness_id + ")" : ""))
        : "";
      const tags = (Array.isArray(s.tags) ? s.tags : []).map(function (t) {
        return '<span class="m3-badge badge-subtle">#' + escapeHtml(t) + "</span>";
      }).join("");

      return (
        '<article class="item-card glass-surface">' +
          '<div class="card-head">' +
            '<div style="min-width:0;">' +
              '<h3 class="card-title">' + escapeHtml(s.name || s.slug) + "</h3>" +
              '<div class="card-slug">' + escapeHtml(s.slug) + (s.version ? " &middot; v" + escapeHtml(s.version) : "") + "</div>" +
            "</div>" +
            '<span class="risk-pill" style="color:' + riskColor + ";border-color:" + riskBorder + ";background:" + riskBg + ';">Risk ' + escapeHtml(score) + "/100</span>" +
          "</div>" +
          '<p class="card-desc">' + escapeHtml(s.description || "No description provided.") + "</p>" +
          '<div class="tags-row">' +
            '<span class="m3-badge ' + statusBadgeClass(status) + '">' + escapeHtml(status.toUpperCase()) + "</span>" +
            (agentScan ? '<span class="m3-badge ' + statusBadgeClass(agentStatus) + '">' + escapeHtml(agentLabel) + "</span>" : "") +
            '<span class="m3-badge badge-subtle mono">SHA ' + escapeHtml(shaShort) + "</span>" +
            (fileCount ? '<span class="m3-badge badge-primary">' + escapeHtml(fileCount) + " aux file(s)</span>" : "") +
            '<span class="m3-badge ' + (s.shareable ? "badge-secondary" : "badge-subtle") + '">' + (s.shareable ? "Shareable" : "Quarantined/Private") + "</span>" +
            tags +
          "</div>" +
          '<div class="card-actions">' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-action="inspect-skill" data-slug="' + escapeHtml(s.slug) + '">Inspect / Scan</button>' +
            '<button type="button" class="m3-btn m3-btn-sm ' + (status === "fail" ? "m3-btn-danger" : "m3-btn-filled") + '" data-action="deploy-skill" data-slug="' + escapeHtml(s.slug) + '">' + (status === "fail" ? "Deploy Blocked" : "Deploy") + "</button>" +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" data-action="edit-skill" data-slug="' + escapeHtml(s.slug) + '">Edit</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-danger" data-action="delete-skill" data-slug="' + escapeHtml(s.slug) + '">Delete</button>' +
          "</div>" +
        "</article>"
      );
    }).join("");

    return (
      '<section class="view-header glass-surface">' +
        '<div>' +
          '<h1 class="view-title">Skills &amp; Security Lab</h1>' +
          '<p class="view-subtitle">Every SKILL.md and auxiliary script is statically scanned for credential harvesting, exfiltration, RCE, and prompt injection.</p>' +
        "</div>" +
        '<div style="display:flex;gap:8px;flex-wrap:wrap;">' +
          '<button type="button" class="m3-btn m3-btn-tonal" id="btn-import-skill">Import from GitHub / npx</button>' +
          '<button type="button" class="m3-btn m3-btn-filled" id="btn-new-skill">+ Add &amp; Scan Skill</button>' +
        "</div>" +
      "</section>" +

      '<section class="panel glass-surface filter-bar">' +
        '<div class="search-box">' +
          '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>' +
          '<input type="search" id="skill-search-input" class="m3-input" placeholder="Search skills by name, slug, author, or tag..." value="' + escapeHtml(state.filters.skillQuery) + '">' +
        "</div>" +
        '<div class="chip-group">' +
          ["all", "pass", "warn", "fail"].map(function (s) {
            const label = s === "all" ? "All Statuses" : s.toUpperCase();
            return '<button type="button" class="m3-filter-chip' + (st === s ? " active" : "") + '" data-skill-filter="' + s + '">' + escapeHtml(label) + "</button>";
          }).join("") +
        "</div>" +
      "</section>" +

      (cards
        ? '<section class="cards-grid">' + cards + "</section>"
        : '<section class="empty-state glass-surface"><strong>No skills match your filter</strong><span>Create a new skill or run a harness scan to import existing agent skills.</span></section>')
    );
  }

  function bindSkillsEvents() {
    const importBtn = document.getElementById("btn-import-skill");
    if (importBtn) importBtn.addEventListener("click", function () { openSkillImportDialog(""); });

    const newBtn = document.getElementById("btn-new-skill");
    if (newBtn) newBtn.addEventListener("click", function () { openSkillDialog(null); });

    const search = document.getElementById("skill-search-input");
    if (search) {
      search.addEventListener("input", function () {
        state.filters.skillQuery = this.value;
        renderActiveView();
        const el = document.getElementById("skill-search-input");
        if (el) {
          el.focus();
          el.setSelectionRange(el.value.length, el.value.length);
        }
      });
    }

    document.querySelectorAll("[data-skill-filter]").forEach(function (chip) {
      chip.addEventListener("click", function () {
        state.filters.skillStatus = this.getAttribute("data-skill-filter");
        renderActiveView();
      });
    });

    document.querySelectorAll("[data-action='inspect-skill']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const s = state.skills.find(function (x) { return x.slug === btn.getAttribute("data-slug"); });
        if (s) openSecurityReportModal(s);
      });
    });

    document.querySelectorAll("[data-action='deploy-skill']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const s = state.skills.find(function (x) { return x.slug === btn.getAttribute("data-slug"); });
        if (s) openDeployDialog("skill", s);
      });
    });

    document.querySelectorAll("[data-action='edit-skill']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const s = state.skills.find(function (x) { return x.slug === btn.getAttribute("data-slug"); });
        if (s) openSkillDialog(s);
      });
    });

    document.querySelectorAll("[data-action='delete-skill']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const slug = btn.getAttribute("data-slug");
        confirmAction(
          "Delete Skill",
          'Remove skill "' + slug + '" from the MCP PITA catalogue?',
          "Delete Skill",
          async function () {
            await apiFetch("/api/v1/skills/" + encodeURIComponent(slug), { method: "DELETE" });
            showToast('Deleted skill "' + slug + '"', "pass");
            await refreshCurrentView();
          }
        );
      });
    });
  }

  function sanitizeCssText(css) {
    return String(css || "")
      .replace(/<\s*\/?\s*style/gi, "")
      .replace(/url\s*\(/gi, "blocked-url(")
      .replace(/expression\s*\(/gi, "blocked-expr(")
      .replace(/@import/gi, "/*blocked*/")
      .replace(/javascript\s*:/gi, "blocked:")
      .replace(/-moz-binding/gi, "blocked");
  }

  function sanitizeGhosttyHtml(rawHtml) {
    const raw = String(rawHtml || "");
    if (!raw.trim()) return "";
    if (typeof DOMParser === "undefined") {
      return "<pre>" + escapeHtml(raw) + "</pre>";
    }
    const allowedTags = new Set(["STYLE", "SPAN", "DIV", "PRE", "CODE", "BR", "B", "I", "U", "STRONG", "EM", "P"]);
    const dropSubtreeTags = new Set(["SCRIPT", "IFRAME", "OBJECT", "EMBED", "LINK", "META", "BASE", "FORM", "SVG", "MATH", "NOSCRIPT", "TEMPLATE"]);
    const doc = new DOMParser().parseFromString(raw, "text/html");

    function cleanNode(node, outDoc) {
      if (!node) return null;
      if (node.nodeType === 3) {
        return outDoc.createTextNode(node.nodeValue || "");
      }
      if (node.nodeType !== 1) return null;
      const tag = node.tagName ? node.tagName.toUpperCase() : "";
      if (dropSubtreeTags.has(tag)) return null;
      if (!allowedTags.has(tag)) {
        const frag = outDoc.createDocumentFragment();
        Array.from(node.childNodes || []).forEach(function (child) {
          const cleaned = cleanNode(child, outDoc);
          if (cleaned) frag.appendChild(cleaned);
        });
        return frag;
      }
      const el = outDoc.createElement(tag.toLowerCase());
      if (tag === "STYLE") {
        el.textContent = sanitizeCssText(node.textContent || "");
        return el;
      }
      const cls = node.getAttribute("class");
      if (cls) {
        const safeCls = cls.replace(/[^a-zA-Z0-9 _-]/g, "").trim();
        if (safeCls) el.setAttribute("class", safeCls);
      }
      const st = node.getAttribute("style");
      if (st) {
        const safeSt = sanitizeCssText(st).trim();
        if (safeSt) el.setAttribute("style", safeSt);
      }
      Array.from(node.childNodes || []).forEach(function (child) {
        const cleaned = cleanNode(child, outDoc);
        if (cleaned) el.appendChild(cleaned);
      });
      return el;
    }

    const outDoc = document.implementation.createHTMLDocument("");
    const wrap = outDoc.createElement("div");
    Array.from((doc.head && doc.head.childNodes) || []).forEach(function (child) {
      if (child.tagName && child.tagName.toUpperCase() === "STYLE") {
        const cleaned = cleanNode(child, outDoc);
        if (cleaned) wrap.appendChild(cleaned);
      }
    });
    Array.from((doc.body && doc.body.childNodes) || []).forEach(function (child) {
      const cleaned = cleanNode(child, outDoc);
      if (cleaned) wrap.appendChild(cleaned);
    });
    return wrap.innerHTML;
  }

  function buildGhosttySrcdoc(sanitizedHtml) {
    return (
      "<!DOCTYPE html><html><head><meta charset=\"utf-8\">" +
      "<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline';\">" +
      "<style>" +
      ":root{" +
        "--vt-palette-0:#1d1f21;--vt-palette-1:#f87171;--vt-palette-2:#34d399;--vt-palette-3:#fbbf24;" +
        "--vt-palette-4:#60a5fa;--vt-palette-5:#c084fc;--vt-palette-6:#22d3ee;--vt-palette-7:#e2e8f0;" +
        "--vt-palette-8:#64748b;--vt-palette-9:#fca5a5;--vt-palette-10:#6ee7b7;--vt-palette-11:#fde68a;" +
        "--vt-palette-12:#93c5fd;--vt-palette-13:#d8b4fe;--vt-palette-14:#67e8f9;--vt-palette-15:#f8fafc;" +
      "}" +
      "*{box-sizing:border-box;}" +
      "html,body{margin:0;padding:12px 14px;background:#090c14;color:#e2e8f0;" +
      "font-family:'JetBrains Mono','SF Mono','Fira Code',ui-monospace,Menlo,monospace;" +
      "font-size:12px;line-height:1.5;white-space:pre-wrap;word-break:break-word;overflow-wrap:anywhere;}" +
      "pre,code{margin:0;font-family:inherit;white-space:pre-wrap;}" +
      "</style></head><body>" + sanitizedHtml + "</body></html>"
    );
  }

  function registerGhosttyViewer(agentScan) {
    if (ghosttyViewerStore.size > 48) {
      const firstKey = ghosttyViewerStore.keys().next().value;
      if (firstKey) ghosttyViewerStore.delete(firstKey);
    }
    ghosttyViewerSeq += 1;
    const id = "gv-" + ghosttyViewerSeq;
    const html = String((agentScan && agentScan.terminal_html) || "");
    const plain = String((agentScan && agentScan.terminal_plain) || "");
    ghosttyViewerStore.set(id, { html: html, plain: plain });
    return id;
  }

  function renderGhosttyTerminalCard(agentScan) {
    if (!agentScan) return "";
    const htmlStr = String(agentScan.terminal_html || "");
    const plainStr = String(agentScan.terminal_plain || "");
    if (!htmlStr && !plainStr) return "";

    const viewerId = registerGhosttyViewer(agentScan);
    const hasHtml = Boolean(htmlStr.trim());
    const hasPlain = Boolean(plainStr.trim());
    const initialMode = hasHtml ? "html" : "plain";
    const metaParts = ["libghostty-vt"];
    if (agentScan.harness_id) metaParts.push(agentScan.harness_id);
    if (agentScan.duration_ms) metaParts.push(agentScan.duration_ms + "ms");

    return (
      '<div class="ghostty-terminal-card" data-ghostty-viewer="' + escapeHtml(viewerId) + '">' +
        '<div class="ghostty-titlebar">' +
          '<div class="ghostty-title-left">' +
            '<span class="ghostty-dots" aria-hidden="true">' +
              '<span class="ghostty-dot ghostty-dot-red"></span>' +
              '<span class="ghostty-dot ghostty-dot-yellow"></span>' +
              '<span class="ghostty-dot ghostty-dot-green"></span>' +
            "</span>" +
            '<span class="ghostty-title-text">' + escapeHtml(metaParts.join(" · ")) + "</span>" +
          "</div>" +
          '<div class="ghostty-mode-tabs">' +
            '<button type="button" class="ghostty-tab-btn' + (initialMode === "html" ? " active" : "") + '" data-gv-mode="html"' + (hasHtml ? "" : " disabled") + ">Styled Ghostty HTML</button>" +
            '<button type="button" class="ghostty-tab-btn' + (initialMode === "plain" ? " active" : "") + '" data-gv-mode="plain"' + (hasPlain ? "" : " disabled") + ">Plain Text</button>" +
            '<button type="button" class="ghostty-tab-btn" data-gv-copy="1">Copy</button>' +
          "</div>" +
        "</div>" +
        '<div class="ghostty-body">' +
          '<iframe class="ghostty-iframe" sandbox="" title="Ghostty PTY Transcript" style="display:' + (initialMode === "html" ? "block" : "none") + ';"></iframe>' +
          '<pre class="ghostty-plain-pre" style="display:' + (initialMode === "plain" ? "block" : "none") + ';">' + escapeHtml(plainStr || "(no plain text transcript)") + "</pre>" +
        "</div>" +
      "</div>"
    );
  }

  function hydrateGhosttyViewers(rootEl) {
    if (!rootEl) return;
    rootEl.querySelectorAll("[data-ghostty-viewer]").forEach(function (card) {
      const id = card.getAttribute("data-ghostty-viewer");
      const entry = ghosttyViewerStore.get(id);
      if (!entry) return;

      const iframe = card.querySelector(".ghostty-iframe");
      const pre = card.querySelector(".ghostty-plain-pre");
      if (iframe && entry.html && !iframe.dataset.hydrated) {
        iframe.srcdoc = buildGhosttySrcdoc(sanitizeGhosttyHtml(entry.html));
        iframe.dataset.hydrated = "1";
      }

      card.querySelectorAll("[data-gv-mode]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          const mode = btn.getAttribute("data-gv-mode");
          card.querySelectorAll("[data-gv-mode]").forEach(function (b) {
            b.classList.toggle("active", b === btn);
          });
          if (iframe) iframe.style.display = mode === "html" ? "block" : "none";
          if (pre) pre.style.display = mode === "plain" ? "block" : "none";
        });
      });

      const copyBtn = card.querySelector("[data-gv-copy]");
      if (copyBtn) {
        copyBtn.addEventListener("click", function () {
          copyText(entry.plain || entry.html, "Ghostty transcript");
        });
      }
    });
  }

  function deriveStaticScannerStatus(report, findings) {
    const nonAgent = findings.filter(function (f) {
      return !String(f.rule_id || "").toUpperCase().startsWith("AGENT_");
    });
    const hasCriticalOrHigh = nonAgent.some(function (f) {
      const sev = String(f.severity || "").toLowerCase();
      return sev === "critical" || sev === "high";
    });
    if (hasCriticalOrHigh) return "fail";
    const hasMed = nonAgent.some(function (f) {
      return String(f.severity || "").toLowerCase() === "medium";
    });
    if (hasMed) return "warn";
    if (!report.agent_scan && report.status) return String(report.status).toLowerCase();
    return "pass";
  }

  function agentStatusBadgeInfo(agentScan) {
    if (!agentScan) {
      return { cls: "badge-subtle", label: "SKIPPED" };
    }
    const st = String(agentScan.status || "skipped_no_agent").toLowerCase();
    switch (st) {
      case "pass": return { cls: "badge-pass", label: "PASS" };
      case "warn": return { cls: "badge-warn", label: "WARN" };
      case "fail": return { cls: "badge-fail", label: "FAIL" };
      case "error": return { cls: "badge-warn", label: "ERROR" };
      case "skipped_no_agent": return { cls: "badge-subtle", label: "SKIPPED (NO AGENT)" };
      default: return { cls: "badge-subtle", label: st.toUpperCase() };
    }
  }

  function mergeValidationFindings(report) {
    const out = [];
    const seen = new Set();
    const lists = [
      Array.isArray(report.findings) ? report.findings : [],
      report.agent_scan && Array.isArray(report.agent_scan.findings) ? report.agent_scan.findings : []
    ];
    lists.forEach(function (list) {
      list.forEach(function (f) {
        const key = [f.rule_id || "", f.file || "", f.line || 0, f.title || "", f.message || ""].join("|");
        if (!seen.has(key)) {
          seen.add(key);
          out.push(f);
        }
      });
    });
    return out;
  }

  function renderFindingCardsHtml(findings, emptyMessage) {
    if (!Array.isArray(findings) || !findings.length) {
      return '<div class="finding-card" style="border-color:var(--pass-border);"><strong style="color:var(--pass-fg);">All security checks passed!</strong><span style="font-size:12.5px;color:var(--text-secondary);">' + escapeHtml(emptyMessage || "Zero malicious indicators or policy violations detected across SKILL.md and auxiliary files.") + "</span></div>";
    }
    return findings.map(function (f) {
      const sev = String(f.severity || "low").toLowerCase();
      const sevBadge = sev === "critical" || sev === "high" ? "badge-fail" : (sev === "medium" ? "badge-warn" : "badge-subtle");
      return (
        '<div class="finding-card">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
            '<div style="display:flex;align-items:center;gap:7px;flex-wrap:wrap;">' +
              '<span class="m3-badge ' + sevBadge + '">' + escapeHtml(sev.toUpperCase()) + "</span>" +
              '<code class="mono" style="font-size:12px;font-weight:700;">' + escapeHtml(f.rule_id || "RULE") + "</code>" +
              '<span class="m3-badge badge-subtle">' + escapeHtml(f.category || "policy") + "</span>" +
            "</div>" +
            (f.file ? '<code class="mono" style="font-size:11.5px;color:var(--text-muted);">' + escapeHtml(f.file) + (f.line ? ":" + escapeHtml(f.line) : "") + "</code>" : "") +
          "</div>" +
          '<div style="font-size:13.5px;font-weight:700;">' + escapeHtml(f.title || "") + "</div>" +
          '<div style="font-size:12.5px;color:var(--text-secondary);">' + escapeHtml(f.message || "") + "</div>" +
          (f.match ? '<div class="code-preview">' + escapeHtml(f.match) + "</div>" : "") +
          (f.remediation ? '<div style="font-size:12px;color:var(--m3-on-secondary-container);background:var(--m3-secondary-container);padding:8px 10px;border-radius:8px;"><strong>Remediation:</strong> ' + escapeHtml(f.remediation) + "</div>" : "") +
        "</div>"
      );
    }).join("");
  }

  function renderValidationFindingsHtml(report) {
    if (!report) return '<p style="margin:0;color:var(--text-secondary);">No validation report available yet. Run a security scan.</p>';
    const status = String(report.status || "pending").toLowerCase();
    const score = Number(report.risk_score || 0);
    const barColor = status === "fail" ? "var(--fail-fg)" : (status === "warn" ? "var(--warn-fg)" : "var(--pass-fg)");
    const findings = mergeValidationFindings(report);
    const staticStatus = deriveStaticScannerStatus(report, findings);
    const staticCount = findings.filter(function (f) {
      return !String(f.rule_id || "").toUpperCase().startsWith("AGENT_");
    }).length;

    const agentScan = report.agent_scan || null;
    const agentBadge = agentStatusBadgeInfo(agentScan);
    const agentDuration = agentScan && agentScan.duration_ms ? (agentScan.duration_ms + "ms") : "—";
    const agentHarness = agentScan && agentScan.harness_id ? agentScan.harness_id : "none";
    const agentSummary = agentScan && agentScan.summary
      ? agentScan.summary
      : (agentScan ? "Agent harness scan completed." : "Agent harness scan was skipped or not yet executed.");

    const dualScanHtml =
      '<div class="dual-scan-grid">' +
        '<div class="scanner-card">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
            '<strong style="font-size:13px;">Static Scanner</strong>' +
            '<span class="m3-badge ' + statusBadgeClass(staticStatus) + '">' + escapeHtml(staticStatus.toUpperCase()) + "</span>" +
          "</div>" +
          '<div class="tags-row">' +
            '<span class="m3-badge badge-subtle">' + escapeHtml(report.checked_rules || 0) + " rules checked</span>" +
            '<span class="m3-badge badge-subtle">' + escapeHtml(staticCount) + " finding(s)</span>" +
          "</div>" +
          '<div style="font-size:12px;color:var(--text-secondary);">Zero-dependency deterministic rule engine across SKILL.md &amp; auxiliary scripts.</div>' +
        "</div>" +
        '<div class="scanner-card">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
            '<strong style="font-size:13px;">Agent Harness Scanner (Ghostty PTY)</strong>' +
            '<span class="m3-badge ' + agentBadge.cls + '">' + escapeHtml(agentBadge.label) + "</span>" +
          "</div>" +
          '<div class="tags-row">' +
            '<span class="m3-badge badge-primary mono">harness: ' + escapeHtml(agentHarness) + "</span>" +
            '<span class="m3-badge badge-subtle mono">' + escapeHtml(agentDuration) + "</span>" +
            (agentScan && agentScan.risk_score !== undefined ? '<span class="m3-badge badge-subtle">risk ' + escapeHtml(agentScan.risk_score) + "/100</span>" : "") +
          "</div>" +
          '<div style="font-size:12px;color:var(--text-secondary);">' + escapeHtml(agentSummary) + "</div>" +
          (agentScan && agentScan.command ? '<div class="code-preview" title="' + escapeHtml(agentScan.command) + '">' + escapeHtml(agentScan.command) + "</div>" : "") +
        "</div>" +
      "</div>";

    const terminalViewerHtml = renderGhosttyTerminalCard(agentScan);
    const findingsHtml = renderFindingCardsHtml(findings);

    return (
      (status === "fail"
        ? '<div style="padding:12px 14px;border-radius:12px;background:var(--fail-bg);border:1px solid var(--fail-border);color:var(--fail-fg);font-size:13px;font-weight:600;">Deployment &amp; network sharing are BLOCKED because this skill triggered high/critical security findings. Resolve or remove the flagged patterns and re-scan.</div>'
        : "") +
      '<div style="display:flex;flex-direction:column;gap:8px;">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
          '<div style="display:flex;align-items:center;gap:8px;">' +
            '<span class="m3-badge ' + statusBadgeClass(status) + '">' + escapeHtml(status.toUpperCase()) + "</span>" +
            '<strong>Combined Risk Score: ' + escapeHtml(score) + "/100</strong>" +
          "</div>" +
          '<span style="font-size:12px;color:var(--text-muted);">Checked ' + escapeHtml(report.checked_rules || 0) + " rules &middot; " + escapeHtml(formatTime(report.scanned_at)) + "</span>" +
        "</div>" +
        '<div class="risk-meter-track"><div class="risk-meter-fill" style="width:' + Math.min(100, Math.max(0, score)) + "%;background:" + barColor + ';"></div></div>' +
        (report.summary ? '<p style="margin:2px 0 0;font-size:12.5px;color:var(--text-secondary);">' + escapeHtml(report.summary) + "</p>" : "") +
      "</div>" +
      dualScanHtml +
      terminalViewerHtml +
      findingsHtml
    );
  }

  function openSecurityReportModal(skill) {
    let currentSkill = skill;

    function buildContent() {
      const report = currentSkill.validation || {
        status: currentSkill.validation_status,
        risk_score: currentSkill.risk_score,
        summary: "Summary report attached from skill metadata.",
        findings: [],
        checked_rules: 0,
        scanned_at: currentSkill.updated_at
      };
      return (
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;">' +
          '<div class="mono" style="font-size:12px;color:var(--text-muted);">Slug: ' + escapeHtml(currentSkill.slug) + " &middot; SHA256: " + escapeHtml(currentSkill.sha256 || "—") + "</div>" +
        "</div>" +
        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:12.5px;font-weight:700;">Skip Agent Harness Scan on Re-Scan</div>' +
            '<div style="font-size:11px;color:var(--text-muted);">Off by default — runs Dual Scan (Static + Agent Harness via libghostty PTY).</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="rescan-skip-agent" type="checkbox"><span class="m3-switch-track"></span></label>' +
        "</div>" +
        renderValidationFindingsHtml(report)
      );
    }

    const canDeploy = String(currentSkill.validation_status || "").toLowerCase() !== "fail";
    const root = openModal(
      'Security Report — "' + (skill.name || skill.slug) + '"',
      '<div id="sec-report-body" style="display:flex;flex-direction:column;gap:14px;">' + buildContent() + "</div>",
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>' +
      '<button type="button" class="m3-btn m3-btn-tonal" id="rescan-skill-btn">Re-Run Security Scan</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="report-deploy-btn"' + (canDeploy ? "" : " disabled title='Blocked due to fail status'") + ">Deploy to Harness</button>",
      { wide: true }
    );
    const bodyEl = root.querySelector("#sec-report-body");
    hydrateGhosttyViewers(bodyEl);

    root.querySelector("#rescan-skill-btn").addEventListener("click", async function () {
      const btn = this;
      const skipEl = root.querySelector("#rescan-skip-agent");
      const skipAgent = skipEl ? Boolean(skipEl.checked) : false;
      btn.disabled = true;
      btn.textContent = skipAgent ? "Running Static Scan..." : "Running Dual Scan...";
      try {
        const res = await apiFetch("/api/v1/skills/" + encodeURIComponent(currentSkill.slug) + "/revalidate", {
          method: "POST",
          body: { skip_agent_scan: skipAgent }
        });
        if (res && res.slug) {
          currentSkill = res;
        } else if (res && res.status) {
          currentSkill = Object.assign({}, currentSkill, {
            validation_status: res.status,
            risk_score: res.risk_score,
            validation: res
          });
        }
        bodyEl.innerHTML = buildContent();
        const newSkipEl = root.querySelector("#rescan-skip-agent");
        if (newSkipEl) newSkipEl.checked = skipAgent;
        hydrateGhosttyViewers(bodyEl);
        const deployBtn = root.querySelector("#report-deploy-btn");
        if (deployBtn) deployBtn.disabled = String(currentSkill.validation_status || "").toLowerCase() === "fail";
        showToast("Re-scanned skill: " + String(currentSkill.validation_status || "").toUpperCase(), currentSkill.validation_status === "fail" ? "fail" : "pass");
        await refreshCurrentView();
      } catch (err) {
        showToast(err.message, "fail");
      } finally {
        btn.disabled = false;
        btn.textContent = "Re-Run Security Scan";
      }
    });

    const deployBtn = root.querySelector("#report-deploy-btn");
    if (deployBtn) {
      deployBtn.addEventListener("click", function () {
        if (String(currentSkill.validation_status || "").toLowerCase() === "fail") {
          showToast("Cannot deploy a skill with FAIL security status", "fail");
          return;
        }
        closeModal();
        openDeployDialog("skill", currentSkill);
      });
    }
  }

  function openSkillDialog(existing) {
    const isEdit = Boolean(existing);
    const s = existing || {
      slug: "",
      name: "",
      description: "",
      version: "1.0.0",
      author: "",
      content: "---\nname: new-skill\ndescription: Describe what this skill teaches the agent\n---\n\n# Instructions\n\n1. Inspect project files cleanly.\n",
      files: {},
      tags: [],
      shareable: true
    };
    const auxRows = Object.keys(s.files || {}).sort().map(function (k) {
      return { path: k, content: s.files[k] };
    });

    const body =
      '<div style="display:flex;flex-direction:column;gap:14px;">' +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="skill-name">Skill Name *</label>' +
            '<input id="skill-name" class="m3-input" placeholder="e.g. Go Code Reviewer" value="' + escapeHtml(s.name || "") + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="skill-slug">Slug *</label>' +
            '<input id="skill-slug" class="m3-input mono" ' + (isEdit ? "readonly" : "") + ' placeholder="go-code-reviewer" value="' + escapeHtml(s.slug || "") + '">' +
          "</div>" +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="skill-version">Version</label>' +
            '<input id="skill-version" class="m3-input" placeholder="1.0.0" value="' + escapeHtml(s.version || "") + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="skill-author">Author</label>' +
            '<input id="skill-author" class="m3-input" placeholder="team / handle" value="' + escapeHtml(s.author || "") + '">' +
          "</div>" +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="skill-desc">Description</label>' +
            '<input id="skill-desc" class="m3-input" placeholder="Concise purpose of this skill" value="' + escapeHtml(s.description || "") + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="skill-tags">Tags (comma-separated)</label>' +
            '<input id="skill-tags" class="m3-input" placeholder="git, review, safety" value="' + escapeHtml((s.tags || []).join(", ")) + '">' +
          "</div>" +
        "</div>" +
        '<div class="field-group">' +
          '<label class="field-label" for="skill-content">SKILL.md Content *</label>' +
          '<textarea id="skill-content" class="m3-textarea mono" style="min-height:170px;">' + escapeHtml(s.content || "") + "</textarea>" +
        "</div>" +

        '<div class="field-group">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;">' +
            '<span class="field-label">Auxiliary Files (e.g. scripts/check.sh)</span>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="add-aux-file-btn">+ Add Auxiliary File</button>' +
          "</div>" +
          '<div id="aux-files-list" style="display:flex;flex-direction:column;gap:10px;"></div>' +
        "</div>" +

        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Shareable with Network Peers</div>' +
            '<div style="font-size:11.5px;color:var(--text-muted);">Automatically forced off if static security validation returns FAIL.</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="skill-shareable" type="checkbox"' + (s.shareable !== false ? " checked" : "") + '><span class="m3-switch-track"></span></label>' +
        "</div>" +

        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Skip Agent Harness Scan</div>' +
            '<div style="font-size:11.5px;color:var(--text-muted);">Off by default — runs Dual Scan (Static Rules + local Agent CLI inside libghostty PTY). Enable for fast static-only scan.</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="skill-skip-agent-scan" type="checkbox"><span class="m3-switch-track"></span></label>' +
        "</div>" +

        '<div id="prescan-output" style="display:none;flex-direction:column;gap:10px;"></div>' +
      "</div>";

    const footer =
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Cancel</button>' +
      '<button type="button" class="m3-btn m3-btn-secondary" id="skill-prescan-btn">Security Pre-Scan</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="skill-save-btn">' + (isEdit ? "Save &amp; Validate" : "Create &amp; Validate") + "</button>";

    const root = openModal(isEdit ? "Edit Skill" : "Add & Scan Skill", body, footer, { wide: true });
    const nameEl = root.querySelector("#skill-name");
    const slugEl = root.querySelector("#skill-slug");
    const auxContainer = root.querySelector("#aux-files-list");

    if (!isEdit) {
      nameEl.addEventListener("input", function () {
        if (!slugEl.dataset.touched) slugEl.value = normalizeSlug(nameEl.value);
      });
      slugEl.addEventListener("input", function () {
        slugEl.dataset.touched = "1";
      });
    }

    function addAuxRow(pathVal, contentVal) {
      const row = document.createElement("div");
      row.className = "finding-card aux-file-row";
      row.innerHTML =
        '<div style="display:flex;gap:8px;align-items:center;">' +
          '<input type="text" class="m3-input mono aux-path" placeholder="scripts/helper.sh" value="' + escapeHtml(pathVal || "") + '">' +
          '<button type="button" class="m3-btn m3-btn-sm m3-btn-danger aux-remove">Remove</button>' +
        "</div>" +
        '<textarea class="m3-textarea mono aux-content" style="min-height:76px;" placeholder="File contents...">' + escapeHtml(contentVal || "") + "</textarea>";
      row.querySelector(".aux-remove").addEventListener("click", function () {
        row.remove();
      });
      auxContainer.appendChild(row);
    }

    auxRows.forEach(function (r) { addAuxRow(r.path, r.content); });
    root.querySelector("#add-aux-file-btn").addEventListener("click", function () { addAuxRow("", ""); });

    function collectPayload(allowFallbackSlug) {
      const files = {};
      root.querySelectorAll(".aux-file-row").forEach(function (row) {
        const p = row.querySelector(".aux-path").value.trim();
        const c = row.querySelector(".aux-content").value;
        if (p) files[p] = c;
      });
      let slugVal = normalizeSlug(slugEl.value || nameEl.value);
      if (!slugVal && allowFallbackSlug) slugVal = "preview-skill";
      return {
        slug: slugVal,
        name: nameEl.value.trim(),
        description: root.querySelector("#skill-desc").value.trim(),
        version: root.querySelector("#skill-version").value.trim(),
        author: root.querySelector("#skill-author").value.trim(),
        content: root.querySelector("#skill-content").value,
        files: files,
        tags: root.querySelector("#skill-tags").value.split(",").map(function (t) { return t.trim(); }).filter(Boolean),
        shareable: root.querySelector("#skill-shareable").checked,
        skip_agent_scan: Boolean(root.querySelector("#skill-skip-agent-scan").checked)
      };
    }

    root.querySelector("#skill-prescan-btn").addEventListener("click", async function () {
      const btn = this;
      const payload = collectPayload(true);
      btn.disabled = true;
      btn.textContent = payload.skip_agent_scan ? "Scanning..." : "Dual Scanning...";
      try {
        const res = await apiFetch("/api/v1/skills/validate", { method: "POST", body: payload });
        const report = res.report || res.validation || res;
        const out = root.querySelector("#prescan-output");
        out.style.display = "flex";
        out.innerHTML = renderValidationFindingsHtml(report);
        hydrateGhosttyViewers(out);
        showToast("Pre-scan result: " + String(report.status || "done").toUpperCase() + " (Risk " + (report.risk_score || 0) + "/100)", report.status === "fail" ? "fail" : (report.status === "warn" ? "warn" : "pass"));
      } catch (err) {
        showToast(err.message, "fail");
      } finally {
        btn.disabled = false;
        btn.textContent = "Security Pre-Scan";
      }
    });

    root.querySelector("#skill-save-btn").addEventListener("click", async function () {
      const btn = this;
      const payload = collectPayload(false);
      if (!payload.name || !payload.slug) {
        showToast("Skill name and slug are required", "warn");
        return;
      }
      btn.disabled = true;
      btn.textContent = payload.skip_agent_scan ? "Saving..." : "Scanning & Saving...";
      try {
        if (isEdit) {
          await apiFetch("/api/v1/skills/" + encodeURIComponent(s.slug), { method: "PUT", body: payload });
          showToast('Saved & scanned skill "' + payload.slug + '"', "pass");
        } else {
          await apiFetch("/api/v1/skills", { method: "POST", body: payload });
          showToast('Created & scanned skill "' + payload.slug + '"', "pass");
        }
        closeModal();
        await refreshCurrentView();
      } catch (err) {
        showToast(err.message, "fail");
        btn.disabled = false;
        btn.textContent = isEdit ? "Save & Validate" : "Create & Validate";
      }
    });
  }

  function renderSkillImportItemCard(sk, idx) {
    const report = sk.validation || {
      status: sk.validation_status,
      risk_score: sk.risk_score,
      findings: [],
      checked_rules: 0
    };
    const status = String(sk.validation_status || report.status || "pending").toLowerCase();
    const score = Number(sk.risk_score !== undefined ? sk.risk_score : (report.risk_score || 0));
    const barColor = status === "fail" ? "var(--fail-fg)" : (status === "warn" ? "var(--warn-fg)" : "var(--pass-fg)");
    const riskColor = status === "fail" ? "var(--fail-fg)" : (status === "warn" ? "var(--warn-fg)" : "var(--pass-fg)");
    const riskBorder = status === "fail" ? "var(--fail-border)" : (status === "warn" ? "var(--warn-border)" : "var(--pass-border)");
    const riskBg = status === "fail" ? "var(--fail-bg)" : (status === "warn" ? "var(--warn-bg)" : "var(--pass-bg)");

    const findings = mergeValidationFindings(report);
    const staticStatus = deriveStaticScannerStatus(report, findings);
    const agentScan = report.agent_scan || null;
    const agentBadge = agentStatusBadgeInfo(agentScan);
    const hasTranscript = Boolean(agentScan && (String(agentScan.terminal_html || "").trim() || String(agentScan.terminal_plain || "").trim()));
    const transcriptPanelId = "import-ghostty-" + idx;
    const findingsPanelId = "import-findings-" + idx;
    const shaShort = sk.sha256 ? String(sk.sha256).slice(0, 12) : "unhashed";
    const fileCount = sk.files ? Object.keys(sk.files).length : 0;

    return (
      '<article class="import-result-card">' +
        '<div class="card-head">' +
          '<div style="min-width:0;">' +
            '<h3 class="card-title">' + escapeHtml(sk.name || sk.slug) + "</h3>" +
            '<div class="card-slug">' + escapeHtml(sk.slug) + (sk.version ? " &middot; v" + escapeHtml(sk.version) : "") + " &middot; SHA " + escapeHtml(shaShort) + "</div>" +
          "</div>" +
          '<span class="risk-pill" style="color:' + riskColor + ";border-color:" + riskBorder + ";background:" + riskBg + ';">Risk ' + escapeHtml(score) + "/100</span>" +
        "</div>" +
        (sk.description ? '<p class="card-desc">' + escapeHtml(sk.description) + "</p>" : "") +
        '<div class="tags-row">' +
          '<span class="m3-badge ' + statusBadgeClass(status) + '">Overall: ' + escapeHtml(status.toUpperCase()) + "</span>" +
          '<span class="m3-badge ' + statusBadgeClass(staticStatus) + '">Static: ' + escapeHtml(staticStatus.toUpperCase()) + "</span>" +
          '<span class="m3-badge ' + agentBadge.cls + '">Agent: ' + escapeHtml(agentBadge.label) + (agentScan && agentScan.harness_id ? " (" + escapeHtml(agentScan.harness_id) + ")" : "") + "</span>" +
          (fileCount ? '<span class="m3-badge badge-primary">' + escapeHtml(fileCount) + " aux file(s)</span>" : "") +
          '<span class="m3-badge ' + (sk.shareable ? "badge-secondary" : "badge-subtle") + '">' + (sk.shareable ? "Shareable" : "Quarantined/Private") + "</span>" +
        "</div>" +
        '<div class="risk-meter-track"><div class="risk-meter-fill" style="width:' + Math.min(100, Math.max(0, score)) + "%;background:" + barColor + ';"></div></div>' +
        (report.summary ? '<div style="font-size:12px;color:var(--text-secondary);">' + escapeHtml(report.summary) + "</div>" : "") +
        '<div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">' +
          '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" data-toggle-import-findings="' + findingsPanelId + '">' +
            (findings.length ? "Findings (" + escapeHtml(findings.length) + ")" : "Findings (0)") +
          "</button>" +
          (hasTranscript
            ? '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-toggle-import-ghostty="' + transcriptPanelId + '">Inspect Ghostty Transcript</button>'
            : '<span class="m3-badge badge-subtle">No Ghostty transcript</span>') +
        "</div>" +
        '<div id="' + findingsPanelId + '" style="display:' + (findings.length ? "flex" : "none") + ';flex-direction:column;gap:8px;">' +
          renderFindingCardsHtml(findings) +
        "</div>" +
        (hasTranscript
          ? '<div id="' + transcriptPanelId + '" style="display:none;">' + renderGhosttyTerminalCard(agentScan) + "</div>"
          : "") +
      "</article>"
    );
  }

  function renderSkillImportResultsHtml(res) {
    const isPreview = Boolean(res && res.scan_only);
    const items = isPreview
      ? (Array.isArray(res.scanned) ? res.scanned : [])
      : (Array.isArray(res.imported) ? res.imported : []);
    const rejected = Array.isArray(res && res.rejected) ? res.rejected : [];
    const errors = Array.isArray(res && res.errors) ? res.errors : [];

    const itemCards = items.map(function (sk, idx) {
      return renderSkillImportItemCard(sk, idx);
    }).join("");

    const rejectedCards = rejected.map(function (rej) {
      return (
        '<div class="finding-card" style="border-color:var(--fail-border);">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
            '<strong class="mono">' + escapeHtml(rej.slug || "rejected-skill") + "</strong>" +
            '<span class="m3-badge badge-fail">' + escapeHtml(String(rej.status || "fail").toUpperCase()) + " &middot; Risk " + escapeHtml(rej.risk_score || 0) + "/100</span>" +
          "</div>" +
          '<div style="font-size:12.5px;color:var(--text-secondary);">' + escapeHtml(rej.reason || "Blocked by security scanner") + "</div>" +
        "</div>"
      );
    }).join("");

    return (
      '<div style="display:flex;flex-direction:column;gap:12px;padding-top:4px;border-top:1px solid var(--glass-border);">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
          '<div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">' +
            '<strong style="font-size:14px;">' + (isPreview ? "Scan Preview Results" : "Import Results") + "</strong>" +
            (res.source_kind ? '<span class="m3-badge badge-primary mono">' + escapeHtml(res.source_kind) + "</span>" : "") +
            '<span class="m3-badge ' + (isPreview ? "badge-secondary" : "badge-pass") + '">' + (isPreview ? "Preview Only (Not Saved)" : "Persisted to Catalogue") + "</span>" +
          "</div>" +
          (res.imported_at ? '<span style="font-size:11.5px;color:var(--text-muted);">' + escapeHtml(formatTime(res.imported_at)) + "</span>" : "") +
        "</div>" +
        '<div class="import-summary-grid">' +
          '<div class="stat-card glass-surface" style="padding:12px 14px;"><span class="stat-label">Discovered</span><span class="stat-value" style="font-size:22px;">' + escapeHtml(res.discovered || 0) + "</span></div>" +
          '<div class="stat-card glass-surface" style="padding:12px 14px;"><span class="stat-label">' + (isPreview ? "Scanned" : "Imported") + '</span><span class="stat-value" style="font-size:22px;color:var(--pass-fg);">' + escapeHtml(items.length) + "</span></div>" +
          '<div class="stat-card glass-surface" style="padding:12px 14px;"><span class="stat-label">Rejected</span><span class="stat-value" style="font-size:22px;color:' + (rejected.length ? "var(--fail-fg)" : "var(--text-muted)") + ';">' + escapeHtml(rejected.length) + "</span></div>" +
        "</div>" +
        (res.resolved_url
          ? '<div class="audit-row"><div style="min-width:0;"><span class="field-label" style="display:block;">Resolved Source URL</span><code class="mono" style="font-size:12px;word-break:break-all;">' + escapeHtml(res.resolved_url) + '</code></div><button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="import-copy-resolved">Copy URL</button></div>'
          : "") +
        (errors.length
          ? '<div class="finding-card" style="border-color:var(--warn-border);"><strong style="color:var(--warn-fg);">Warnings / Errors</strong><pre class="pre-code">' + escapeHtml(errors.join("\n")) + "</pre></div>"
          : "") +
        (itemCards ? '<div style="display:flex;flex-direction:column;gap:10px;">' + itemCards + "</div>" : "") +
        (rejectedCards
          ? '<div class="field-group"><span class="field-label" style="color:var(--fail-fg);">Rejected by Security Gate (' + escapeHtml(rejected.length) + ")</span>" + rejectedCards + "</div>"
          : "") +
        (!itemCards && !rejectedCards
          ? '<div class="finding-card"><strong>No skills discovered</strong><span style="font-size:12.5px;color:var(--text-secondary);">Ensure the repository or package contains a SKILL.md file or adjust the skill filter.</span></div>'
          : "") +
      "</div>"
    );
  }

  function openSkillImportDialog(initialSource) {
    const examples = [
      "https://github.com/owner/repo",
      "owner/repo",
      "https://skills.sh/owner/repo",
      "npx skills add owner/repo --skill name",
      "npx @scope/pkg"
    ];

    const body =
      '<div style="display:flex;flex-direction:column;gap:14px;">' +
        '<div class="field-group">' +
          '<label class="field-label" for="import-source">Skill Source (GitHub URL, shorthand, skills.sh, or npx command) *</label>' +
          '<input id="import-source" class="m3-input mono" placeholder="https://github.com/owner/repo, owner/repo, https://skills.sh/..., npx skills add owner/repo --skill name, or npx @scope/pkg" value="' + escapeHtml(initialSource || "") + '">' +
          '<div class="quick-pick-chips">' +
            examples.map(function (ex) {
              return '<button type="button" class="quick-pick-chip" data-import-example="' + escapeHtml(ex) + '">' + escapeHtml(ex) + "</button>";
            }).join("") +
          "</div>" +
          '<span class="field-hint">Zero-arbitrary-execution fetcher: clones repos with git hooks disabled and unpacks npm tarballs in-memory without running postinstall scripts.</span>' +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="import-skill-filter">Skill Filter (--skill override, optional)</label>' +
            '<input id="import-skill-filter" class="m3-input mono" placeholder="e.g. pdf-extract">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="import-tags">Tags (comma-separated, optional)</label>' +
            '<input id="import-tags" class="m3-input" placeholder="imported, github, security">' +
          "</div>" +
        "</div>" +
        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Shareable with Network Peers</div>' +
            '<div style="font-size:11.5px;color:var(--text-muted);">Automatically forced off if static or agent validation returns FAIL.</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="import-shareable" type="checkbox" checked><span class="m3-switch-track"></span></label>' +
        "</div>" +
        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Skip Agent Harness Scan</div>' +
            '<div style="font-size:11.5px;color:var(--text-muted);">Off by default — runs Dual Scan (Static Rules + local Agent CLI inside libghostty PTY).</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="import-skip-agent-scan" type="checkbox"><span class="m3-switch-track"></span></label>' +
        "</div>" +
        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Allow Unsafe Quarantine</div>' +
            '<div style="font-size:11.5px;color:var(--text-muted);">Import FAIL skills as quarantined (non-shareable and deployment-blocked) instead of rejecting them.</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="import-allow-unsafe" type="checkbox"><span class="m3-switch-track"></span></label>' +
        "</div>" +
        '<div id="import-results-box" style="display:none;"></div>' +
      "</div>";

    const footer =
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>' +
      '<button type="button" class="m3-btn m3-btn-secondary" id="import-preview-btn">Scan Preview</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="import-submit-btn">Scan &amp; Import</button>';

    const root = openModal("Import from GitHub / npx", body, footer, { wide: true });

    root.querySelectorAll("[data-import-example]").forEach(function (chip) {
      chip.addEventListener("click", function () {
        const inp = root.querySelector("#import-source");
        if (inp) {
          inp.value = chip.getAttribute("data-import-example");
          inp.focus();
        }
      });
    });

    async function runImport(scanOnly) {
      const source = root.querySelector("#import-source").value.trim();
      if (!source) {
        showToast("Enter a GitHub URL, owner/repo, skills.sh URL, or npx command", "warn");
        return;
      }

      const payload = {
        source: source,
        skill_filter: root.querySelector("#import-skill-filter").value.trim(),
        scan_only: Boolean(scanOnly),
        skip_agent_scan: Boolean(root.querySelector("#import-skip-agent-scan").checked),
        allow_unsafe: Boolean(root.querySelector("#import-allow-unsafe").checked),
        shareable: Boolean(root.querySelector("#import-shareable").checked),
        tags: parseListInput(root.querySelector("#import-tags").value)
      };

      const previewBtn = root.querySelector("#import-preview-btn");
      const submitBtn = root.querySelector("#import-submit-btn");
      const resultsBox = root.querySelector("#import-results-box");
      previewBtn.disabled = true;
      submitBtn.disabled = true;
      previewBtn.textContent = scanOnly ? "Scanning Preview..." : "Scan Preview";
      submitBtn.textContent = !scanOnly ? "Scanning & Importing..." : "Scan & Import";
      resultsBox.style.display = "block";
      resultsBox.innerHTML =
        '<div class="finding-card" style="align-items:center;padding:22px;">' +
          '<div class="spinner"></div>' +
          '<span style="font-size:13px;color:var(--text-secondary);">' +
            (payload.skip_agent_scan ? "Fetching &amp; running static security scan..." : "Fetching &amp; running Dual Scan (Static + Agent Harness PTY)...") +
          "</span>" +
        "</div>";

      try {
        const res = await apiFetch("/api/v1/skills/import", {
          method: "POST",
          body: payload
        });
        resultsBox.innerHTML = renderSkillImportResultsHtml(res);
        hydrateGhosttyViewers(resultsBox);

        const copyBtn = resultsBox.querySelector("#import-copy-resolved");
        if (copyBtn && res.resolved_url) {
          copyBtn.addEventListener("click", function () {
            copyText(res.resolved_url, "resolved URL");
          });
        }

        resultsBox.querySelectorAll("[data-toggle-import-findings]").forEach(function (btn) {
          btn.addEventListener("click", function () {
            const target = resultsBox.querySelector("#" + btn.getAttribute("data-toggle-import-findings"));
            if (!target) return;
            const open = target.style.display !== "none";
            target.style.display = open ? "none" : "flex";
          });
        });

        resultsBox.querySelectorAll("[data-toggle-import-ghostty]").forEach(function (btn) {
          btn.addEventListener("click", function () {
            const target = resultsBox.querySelector("#" + btn.getAttribute("data-toggle-import-ghostty"));
            if (!target) return;
            const open = target.style.display !== "none";
            target.style.display = open ? "none" : "block";
            btn.textContent = open ? "Inspect Ghostty Transcript" : "Hide Ghostty Transcript";
            if (!open) hydrateGhosttyViewers(target);
          });
        });

        const importedCount = Array.isArray(res.imported) ? res.imported.length : 0;
        const scannedCount = Array.isArray(res.scanned) ? res.scanned.length : 0;
        const rejectedCount = Array.isArray(res.rejected) ? res.rejected.length : 0;

        if (scanOnly) {
          showToast("Scan preview complete: " + scannedCount + " skill(s) scanned (" + (res.discovered || 0) + " discovered)", "pass");
        } else {
          await Promise.all([loadSkills(), loadHealth()]);
          renderActiveView();
          showToast(
            "Imported " + importedCount + " skill(s)" + (rejectedCount ? ", " + rejectedCount + " rejected" : ""),
            rejectedCount && !importedCount ? "warn" : "pass"
          );
        }
      } catch (err) {
        resultsBox.innerHTML =
          '<div class="finding-card" style="border-color:var(--fail-border);">' +
            '<strong style="color:var(--fail-fg);">Import Failed</strong>' +
            '<span style="font-size:12.5px;color:var(--text-secondary);">' + escapeHtml(err.message) + "</span>" +
          "</div>";
        showToast(err.message, "fail");
      } finally {
        previewBtn.disabled = false;
        submitBtn.disabled = false;
        previewBtn.textContent = "Scan Preview";
        submitBtn.textContent = "Scan & Import";
      }
    }

    root.querySelector("#import-preview-btn").addEventListener("click", function () { runImport(true); });
    root.querySelector("#import-submit-btn").addEventListener("click", function () { runImport(false); });
  }

  // =========================================================================
  // View 3B: Antigravity Plugins
  // =========================================================================

  function renderPluginsView() {
    const q = state.filters.pluginQuery.trim().toLowerCase();
    const st = state.filters.pluginStatus;

    const filtered = state.plugins.filter(function (p) {
      const pStatus = String(p.validation_status || "pending").toLowerCase();
      if (st !== "all" && pStatus !== st) return false;
      if (!q) return true;
      const hay = [
        p.slug, p.name, p.display_name, p.description, p.author, p.repository,
        Array.isArray(p.tags) ? p.tags.join(" ") : ""
      ].join(" ").toLowerCase();
      return hay.includes(q);
    });

    const cards = filtered.map(function (p) {
      const pStatus = String(p.validation_status || "pending").toLowerCase();
      const mcpCount = Array.isArray(p.mcp_servers) ? p.mcp_servers.length : 0;
      const skillCount = Array.isArray(p.skills) ? p.skills.length : 0;
      const agentCount = p.agents && typeof p.agents === "object" ? Object.keys(p.agents).length : 0;
      const ruleCount = p.rules && typeof p.rules === "object" ? Object.keys(p.rules).length : 0;
      const hasHooks = Boolean(String(p.hooks_json || "").trim());
      const tags = (Array.isArray(p.tags) ? p.tags : []).map(function (t) {
        return '<span class="m3-badge badge-subtle">#' + escapeHtml(t) + "</span>";
      }).join("");
      const blocked = pStatus === "fail";

      return (
        '<article class="item-card glass-surface" data-plugin-slug="' + escapeHtml(p.slug) + '">' +
          '<div class="card-head">' +
            '<div style="min-width:0;">' +
              '<h3 class="card-title">' + escapeHtml(p.display_name || p.name || p.slug) + "</h3>" +
              '<div class="card-slug">' + escapeHtml(p.slug) + (p.version ? " &middot; v" + escapeHtml(p.version) : "") + "</div>" +
            "</div>" +
            '<span class="m3-badge ' + statusBadgeClass(pStatus) + '">' + escapeHtml(pStatus.toUpperCase()) + "</span>" +
          "</div>" +
          '<p class="card-desc">' + escapeHtml(p.description || "Antigravity plugin bundle.") + "</p>" +
          '<div class="plugin-comp-row">' +
            '<span class="m3-badge badge-primary">MCPs: ' + escapeHtml(mcpCount) + "</span>" +
            '<span class="m3-badge badge-secondary">Skills: ' + escapeHtml(skillCount) + "</span>" +
            '<span class="m3-badge badge-subtle">Agents: ' + escapeHtml(agentCount) + "</span>" +
            '<span class="m3-badge badge-subtle">Rules: ' + escapeHtml(ruleCount) + "</span>" +
            (hasHooks ? '<span class="m3-badge badge-warn">Hooks</span>' : "") +
          "</div>" +
          '<div class="tags-row">' +
            '<span class="m3-badge badge-subtle">Risk ' + escapeHtml(p.risk_score || 0) + "</span>" +
            '<span class="m3-badge ' + (p.shareable ? "badge-secondary" : "badge-subtle") + '">' + (p.shareable ? "Shareable" : "Private") + "</span>" +
            tags +
          "</div>" +
          '<div class="card-actions">' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-filled" data-action="apply-plugin" data-slug="' + escapeHtml(p.slug) + '"' + (blocked ? ' disabled title="Blocked due to failed security scan"' : "") + ">Apply</button>" +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-action="inspect-plugin" data-slug="' + escapeHtml(p.slug) + '">Inspect</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" data-action="revalidate-plugin" data-slug="' + escapeHtml(p.slug) + '">Re-validate</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-danger" data-action="delete-plugin" data-slug="' + escapeHtml(p.slug) + '">Delete</button>' +
          "</div>" +
        "</article>"
      );
    }).join("");

    const installed = Array.isArray(state.installedPlugins) ? state.installedPlugins : [];
    const installedRows = installed.map(function (it) {
      const mcpN = Array.isArray(it.mcp_servers) ? it.mcp_servers.length : 0;
      const skillN = Array.isArray(it.skills) ? it.skills.length : 0;
      const agentN = Array.isArray(it.agents) ? it.agents.length : 0;
      const ruleN = Array.isArray(it.rules) ? it.rules.length : 0;
      const targetSlug = it.catalog_slug || it.dir_name || normalizeSlug(it.name);
      const isBuiltin = it.read_only || String(it.scope || "").toLowerCase() === "builtin";
      return (
        "<tr>" +
          "<td><strong>" + escapeHtml(it.display_name || it.name || it.dir_name) + '</strong>' +
            (it.version ? ' <span class="m3-badge badge-subtle">v' + escapeHtml(it.version) + "</span>" : "") +
            '<div class="mono" style="font-size:11px;color:var(--text-muted);">' + escapeHtml(it.dir_name || "") + "</div>" +
          "</td>" +
          '<td><span class="m3-badge ' + (it.scope === "project" ? "badge-secondary" : (isBuiltin ? "badge-subtle" : "badge-primary")) + '">' + escapeHtml(it.scope || "global") + "</span></td>" +
          '<td><span class="m3-badge ' + (it.enabled ? "badge-pass" : "badge-warn") + '">' + (it.enabled ? "Enabled" : "Disabled") + "</span>" +
            (it.read_only ? ' <span class="m3-badge badge-subtle">Read-Only</span>' : "") +
          "</td>" +
          '<td class="mono" style="font-size:12px;">M:' + escapeHtml(mcpN) + " S:" + escapeHtml(skillN) + " A:" + escapeHtml(agentN) + " R:" + escapeHtml(ruleN) + (it.has_hooks ? " H" : "") + "</td>" +
          '<td>' + (it.catalog_slug ? '<span class="m3-badge badge-pass mono">' + escapeHtml(it.catalog_slug) + "</span>" : '<span class="m3-badge badge-subtle">unimported</span>') + "</td>" +
          '<td class="mono" style="font-size:11.5px;max-width:280px;word-break:break-all;">' + escapeHtml(it.path || "") + "</td>" +
          '<td>' +
            (!isBuiltin && targetSlug
              ? '<button type="button" class="m3-btn m3-btn-sm m3-btn-danger" data-action="remove-installed-plugin" data-slug="' + escapeHtml(targetSlug) + '" data-scope="' + escapeHtml(it.scope || "global") + '">Remove</button>'
              : '<span style="font-size:11.5px;color:var(--text-muted);">Built-in</span>') +
          "</td>" +
        "</tr>"
      );
    }).join("");

    return (
      '<section class="view-header glass-surface">' +
        '<div>' +
          '<h1 class="view-title">Antigravity Plugins</h1>' +
          '<p class="view-subtitle">Build, import, security-scan, and deploy Google Antigravity plugin bundles (<code class="mono">~/.gemini/config/plugins</code> &amp; <code class="mono">.agents/plugins</code>).</p>' +
        "</div>" +
        '<div style="display:flex;gap:8px;flex-wrap:wrap;">' +
          '<button type="button" class="m3-btn m3-btn-outlined" id="btn-scan-plugins">Scan Disk</button>' +
          '<button type="button" class="m3-btn m3-btn-tonal" id="btn-import-plugin">Import Plugin</button>' +
          '<button type="button" class="m3-btn m3-btn-filled" id="btn-build-plugin">+ Build Plugin</button>' +
        "</div>" +
      "</section>" +

      '<section class="panel glass-surface filter-bar">' +
        '<div class="search-box">' +
          '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>' +
          '<input type="search" id="plugin-search-input" class="m3-input" placeholder="Search plugins by slug, name, description, author, tag..." value="' + escapeHtml(state.filters.pluginQuery) + '">' +
        "</div>" +
        '<div class="chip-group">' +
          ["all", "pass", "warn", "fail", "pending"].map(function (s) {
            return '<button type="button" class="m3-filter-chip' + (st === s ? " active" : "") + '" data-plugin-filter="' + s + '">' + escapeHtml(s === "all" ? "All Statuses" : s.toUpperCase()) + "</button>";
          }).join("") +
        "</div>" +
      "</section>" +

      (cards
        ? '<section class="cards-grid">' + cards + "</section>"
        : '<section class="empty-state glass-surface"><strong>No Antigravity plugins match your filter</strong><span>Build a plugin from your validated MCPs/skills/roles, import from GitHub/npx/local disk, or click Scan Disk.</span></section>') +

      '<section class="panel glass-surface" style="display:flex;flex-direction:column;gap:12px;">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;">' +
          '<div>' +
            '<h2 style="margin:0;font-size:17px;font-weight:800;">Installed on Disk (' + escapeHtml(installed.length) + ")</h2>" +
            '<p style="margin:3px 0 0;font-size:12.5px;color:var(--text-secondary);">Active global (<code class="mono">~/.gemini/config/plugins</code>), project (<code class="mono">.agents/plugins</code>), and optional built-in Antigravity plugins.</p>' +
          "</div>" +
          '<div style="display:flex;gap:10px;align-items:center;flex-wrap:wrap;">' +
            '<label style="display:flex;align-items:center;gap:6px;font-size:12.5px;cursor:pointer;">' +
              '<input type="checkbox" id="plugin-include-builtin"' + (state.filters.pluginIncludeBuiltin ? " checked" : "") + "> Include Built-in" +
            "</label>" +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="btn-refresh-installed-plugins">Refresh</button>' +
          "</div>" +
        "</div>" +
        (installed.length
          ? '<div class="table-wrap"><table class="m3-table"><thead><tr><th>Plugin</th><th>Scope</th><th>State</th><th>Components</th><th>Catalogue</th><th>Path</th><th>Action</th></tr></thead><tbody>' + installedRows + "</tbody></table></div>"
          : '<div class="empty-state"><strong>No Antigravity plugins found on disk</strong><span>Apply a plugin from the catalogue above or toggle Include Built-in.</span></div>') +
      "</section>"
    );
  }

  function bindPluginsEvents() {
    const buildBtn = document.getElementById("btn-build-plugin");
    if (buildBtn) buildBtn.addEventListener("click", function () { openBuildPluginModal(); });

    const importBtn = document.getElementById("btn-import-plugin");
    if (importBtn) importBtn.addEventListener("click", function () { openImportPluginModal(""); });

    const scanBtn = document.getElementById("btn-scan-plugins");
    if (scanBtn) {
      scanBtn.addEventListener("click", async function () {
        scanBtn.disabled = true;
        scanBtn.textContent = "Scanning...";
        try {
          const res = await apiFetch("/api/v1/plugins/scan", {
            method: "POST",
            body: { project_dir: state.projectDir || "", shareable: true }
          });
          showToast(
            "Disk scan: " + (res.imported || 0) + " imported, " + (res.skipped || 0) + " unchanged, " + (res.blocked || 0) + " blocked",
            (res.blocked || 0) > 0 ? "warn" : "pass"
          );
          await refreshCurrentView();
        } catch (err) {
          showToast(err.message, "fail");
        } finally {
          scanBtn.disabled = false;
          scanBtn.textContent = "Scan Disk";
        }
      });
    }

    const search = document.getElementById("plugin-search-input");
    if (search) {
      search.addEventListener("input", function () {
        state.filters.pluginQuery = this.value;
        renderActiveView();
        const el = document.getElementById("plugin-search-input");
        if (el) {
          el.focus();
          el.setSelectionRange(el.value.length, el.value.length);
        }
      });
    }

    document.querySelectorAll("[data-plugin-filter]").forEach(function (chip) {
      chip.addEventListener("click", function () {
        state.filters.pluginStatus = this.getAttribute("data-plugin-filter");
        renderActiveView();
      });
    });

    const builtinToggle = document.getElementById("plugin-include-builtin");
    if (builtinToggle) {
      builtinToggle.addEventListener("change", async function () {
        state.filters.pluginIncludeBuiltin = this.checked;
        await loadInstalledPlugins(false);
        renderActiveView();
      });
    }

    const refreshInstalledBtn = document.getElementById("btn-refresh-installed-plugins");
    if (refreshInstalledBtn) {
      refreshInstalledBtn.addEventListener("click", async function () {
        await loadInstalledPlugins(false);
        renderActiveView();
        showToast("Refreshed installed plugins list", "info");
      });
    }

    document.querySelectorAll("[data-action='apply-plugin']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const p = state.plugins.find(function (x) { return x.slug === btn.getAttribute("data-slug"); });
        if (p) openApplyPluginModal(p);
      });
    });

    document.querySelectorAll("[data-action='inspect-plugin']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const p = state.plugins.find(function (x) { return x.slug === btn.getAttribute("data-slug"); });
        if (p) openInspectPluginModal(p);
      });
    });

    document.querySelectorAll("[data-action='revalidate-plugin']").forEach(function (btn) {
      btn.addEventListener("click", async function () {
        const slug = btn.getAttribute("data-slug");
        btn.disabled = true;
        try {
          const res = await apiFetch("/api/v1/plugins/" + encodeURIComponent(slug) + "/revalidate", { method: "POST", body: {} });
          const st = res && res.plugin ? res.plugin.validation_status : "done";
          showToast('Re-validated "' + slug + '": ' + String(st).toUpperCase(), st === "fail" ? "fail" : "pass");
          await refreshCurrentView();
        } catch (err) {
          showToast(err.message, "fail");
        } finally {
          btn.disabled = false;
        }
      });
    });

    document.querySelectorAll("[data-action='delete-plugin']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const slug = btn.getAttribute("data-slug");
        confirmAction(
          "Delete Antigravity Plugin",
          'Remove plugin "' + slug + '" from the MCP PITA catalogue? Files already deployed on disk remain until removed separately.',
          "Delete Plugin",
          async function () {
            await apiFetch("/api/v1/plugins/" + encodeURIComponent(slug), { method: "DELETE" });
            showToast('Deleted plugin "' + slug + '"', "pass");
            await refreshCurrentView();
          }
        );
      });
    });

    document.querySelectorAll("[data-action='remove-installed-plugin']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const slug = btn.getAttribute("data-slug");
        const scope = btn.getAttribute("data-scope") || "global";
        confirmAction(
          "Remove Installed Plugin from Disk",
          'Uninstall "' + slug + '" from ' + scope + " Antigravity plugins directory?",
          "Remove Plugin",
          async function () {
            const res = await apiFetch("/api/v1/plugins/" + encodeURIComponent(slug) + "/remove", {
              method: "POST",
              body: { scope: scope, project_dir: scope === "project" ? (state.projectDir || ".") : "" }
            });
            const r = res && res.result ? res.result : {};
            showToast(r.error ? r.error : ('Removed "' + slug + '" (' + (r.action || "done") + ")"), r.error ? "fail" : "pass");
            await refreshCurrentView();
          }
        );
      });
    });
  }

  function openBuildPluginModal() {
    const validatedMCPs = state.mcps.filter(function (m) { return m.validated; });
    const safeSkills = state.skills.filter(function (s) { return String(s.validation_status || "").toLowerCase() !== "fail"; });
    const roles = Array.isArray(state.roles) ? state.roles : [];

    const renderChecks = function (list, clsName, emptyText, labelFn) {
      if (!list.length) return '<div style="font-size:12px;color:var(--text-muted);">' + escapeHtml(emptyText) + "</div>";
      return '<div class="harness-checklist">' + list.map(function (item) {
        return (
          '<label class="harness-check-item">' +
            '<input type="checkbox" class="' + clsName + '" value="' + escapeHtml(item.slug) + '">' +
            '<div style="min-width:0;">' +
              '<div style="font-size:12.5px;font-weight:700;">' + escapeHtml(labelFn(item)) + "</div>" +
              '<div class="mono" style="font-size:11px;color:var(--text-muted);">' + escapeHtml(item.slug) + "</div>" +
            "</div>" +
          "</label>"
        );
      }).join("") + "</div>";
    };

    const body =
      '<div style="display:flex;flex-direction:column;gap:12px;">' +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="plug-display">Display Name *</label>' +
            '<input id="plug-display" class="m3-input" placeholder="e.g. Go Security Bundle">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="plug-slug">Slug *</label>' +
            '<input id="plug-slug" class="m3-input mono" placeholder="go-security-bundle">' +
          "</div>" +
        "</div>" +
        '<div class="form-grid-3">' +
          '<div class="field-group">' +
            '<label class="field-label" for="plug-version">Version</label>' +
            '<input id="plug-version" class="m3-input mono" value="1.0.0">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="plug-author">Author</label>' +
            '<input id="plug-author" class="m3-input" placeholder="zer0touch">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="plug-tags">Tags (comma separated)</label>' +
            '<input id="plug-tags" class="m3-input" placeholder="golang, security, mcp">' +
          "</div>" +
        "</div>" +
        '<div class="field-group">' +
          '<label class="field-label" for="plug-desc">Description</label>' +
          '<input id="plug-desc" class="m3-input" placeholder="Curated Antigravity plugin bundling validated MCP servers, skills, and custom agents.">' +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="plug-repo">Repository HTTPS URL (optional)</label>' +
            '<input id="plug-repo" class="m3-input mono" placeholder="https://github.com/org/plugin">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="plug-prompts">Suggested Prompts (one per line)</label>' +
            '<textarea id="plug-prompts" class="m3-textarea" style="min-height:60px;" placeholder="Audit recent diff for security issues"></textarea>' +
          "</div>" +
        "</div>" +
        '<div class="field-group">' +
          '<span class="field-label">Bundle Validated MCP Servers (' + escapeHtml(validatedMCPs.length) + ")</span>" +
          renderChecks(validatedMCPs, "plug-mcp-cb", "No validated MCPs in catalogue yet.", function (m) { return m.name || m.slug; }) +
        "</div>" +
        '<div class="field-group">' +
          '<span class="field-label">Bundle Safe Skills (' + escapeHtml(safeSkills.length) + ")</span>" +
          renderChecks(safeSkills, "plug-skill-cb", "No pass/warn skills in catalogue yet.", function (s) { return s.name || s.slug; }) +
        "</div>" +
        '<div class="field-group">' +
          '<span class="field-label">Bundle Agent Roles as Plugin Agents (' + escapeHtml(roles.length) + ")</span>" +
          renderChecks(roles, "plug-role-cb", "No roles defined yet.", function (r) { return r.name || r.slug; }) +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="plug-rules">Rules Markdown (optional rules/AGENTS.md)</label>' +
            '<textarea id="plug-rules" class="m3-textarea mono" style="min-height:80px;" placeholder="# Workspace Rules&#10;Always run tests before merging."></textarea>' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="plug-hooks">Hooks JSON (optional hooks.json)</label>' +
            '<textarea id="plug-hooks" class="m3-textarea mono" style="min-height:80px;" placeholder="{}"></textarea>' +
          "</div>" +
        "</div>" +
        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Shareable with Network Peers</div>' +
            '<div style="font-size:11.5px;color:var(--text-muted);">Bundled MCP credentials are automatically redacted before peer export.</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="plug-shareable" type="checkbox" checked><span class="m3-switch-track"></span></label>' +
        "</div>" +
      "</div>";

    const root = openModal(
      "Build Antigravity Plugin from Catalogue",
      body,
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Cancel</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="plug-build-submit">Build &amp; Validate Plugin</button>',
      { wide: true }
    );

    const dispEl = root.querySelector("#plug-display");
    const slugEl = root.querySelector("#plug-slug");
    dispEl.addEventListener("input", function () {
      if (!slugEl.dataset.touched) slugEl.value = normalizeSlug(dispEl.value);
    });
    slugEl.addEventListener("input", function () {
      slugEl.dataset.touched = "1";
    });

    root.querySelector("#plug-build-submit").addEventListener("click", async function () {
      const btn = this;
      const slug = normalizeSlug(slugEl.value || dispEl.value);
      const displayName = dispEl.value.trim();
      if (!slug) {
        showToast("Plugin slug is required", "warn");
        return;
      }
      const checkedVals = function (cls) {
        return Array.from(root.querySelectorAll("." + cls + ":checked")).map(function (cb) { return cb.value; });
      };
      const payload = {
        slug: slug,
        name: slug,
        display_name: displayName || slug,
        version: root.querySelector("#plug-version").value.trim() || "1.0.0",
        description: root.querySelector("#plug-desc").value.trim(),
        author: root.querySelector("#plug-author").value.trim(),
        repository: root.querySelector("#plug-repo").value.trim(),
        tags: root.querySelector("#plug-tags").value.split(",").map(function (s) { return s.trim(); }).filter(Boolean),
        suggested_prompts: root.querySelector("#plug-prompts").value.split(/\r?\n/).map(function (s) { return s.trim(); }).filter(Boolean),
        mcp_slugs: checkedVals("plug-mcp-cb"),
        skill_slugs: checkedVals("plug-skill-cb"),
        role_slugs: checkedVals("plug-role-cb"),
        rules_markdown: root.querySelector("#plug-rules").value,
        hooks_json: root.querySelector("#plug-hooks").value.trim(),
        shareable: root.querySelector("#plug-shareable").checked
      };

      btn.disabled = true;
      try {
        const created = await apiFetch("/api/v1/plugins/build", { method: "POST", body: payload });
        showToast('Built plugin "' + created.slug + '" (' + String(created.validation_status || "pass").toUpperCase() + ")", created.validation_status === "fail" ? "warn" : "pass");
        closeModal();
        await refreshCurrentView();
      } catch (err) {
        showToast(err.message, "fail");
        btn.disabled = false;
      }
    });
  }

  function openImportPluginModal(initialSource) {
    const body =
      '<div style="display:flex;flex-direction:column;gap:14px;">' +
        '<div class="field-group">' +
          '<label class="field-label" for="plug-imp-source">Plugin Source (GitHub URL, .zip archive, marketplace.json, or local plugin directory) *</label>' +
          '<input id="plug-imp-source" class="m3-input mono" placeholder="https://github.com/org/antigravity-plugin or ~/.gemini/config/plugins/my-plugin" value="' + escapeHtml(initialSource || "") + '">' +
        "</div>" +
        '<div class="field-group">' +
          '<label class="field-label" for="plug-imp-tags">Extra Tags (comma separated)</label>' +
          '<input id="plug-imp-tags" class="m3-input" placeholder="imported, team">' +
        "</div>" +
        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Shareable with Network Peers</div>' +
            '<div style="font-size:11.5px;color:var(--text-muted);">Unsafe plugins (status fail) are automatically blocked from saving &amp; sharing.</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="plug-imp-shareable" type="checkbox" checked><span class="m3-switch-track"></span></label>' +
        "</div>" +
        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Include Agy CLI Validation (local directory sources)</div>' +
            '<div style="font-size:11.5px;color:var(--text-muted);">Augments static plugin checks with <code class="mono">agy</code> CLI verification when available.</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="plug-imp-agy" type="checkbox"><span class="m3-switch-track"></span></label>' +
        "</div>" +
        '<div id="plug-import-results" style="display:none;"></div>' +
      "</div>";

    const root = openModal(
      "Import Antigravity Plugin",
      body,
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>' +
      '<button type="button" class="m3-btn m3-btn-tonal" id="plug-imp-preview-btn">Scan Preview</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="plug-imp-submit-btn">Scan &amp; Import</button>',
      { wide: true }
    );

    async function runPluginImport(previewOnly) {
      const source = root.querySelector("#plug-imp-source").value.trim();
      if (!source) {
        showToast("Enter a plugin GitHub URL, npx package, or local directory", "warn");
        return;
      }
      const pBtn = root.querySelector("#plug-imp-preview-btn");
      const sBtn = root.querySelector("#plug-imp-submit-btn");
      const rBox = root.querySelector("#plug-import-results");
      pBtn.disabled = true;
      sBtn.disabled = true;
      try {
        const res = await apiFetch("/api/v1/plugins/import", {
          method: "POST",
          body: {
            source: source,
            save: !previewOnly,
            shareable: root.querySelector("#plug-imp-shareable").checked,
            tags: root.querySelector("#plug-imp-tags").value.split(",").map(function (s) { return s.trim(); }).filter(Boolean),
            agy_validate: root.querySelector("#plug-imp-agy").checked
          }
        });
        const items = Array.isArray(res.plugins) ? res.plugins : [];
        const blocked = Array.isArray(res.blocked) ? res.blocked : [];
        const errs = Array.isArray(res.errors) ? res.errors : [];
        rBox.style.display = "flex";
        rBox.style.flexDirection = "column";
        rBox.style.gap = "10px";
        rBox.innerHTML =
          '<div class="import-result-card">' +
            '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
              '<strong>Source: ' + escapeHtml(res.source_kind || "import") + "</strong>" +
              '<div class="tags-row">' +
                '<span class="m3-badge badge-primary">Found: ' + escapeHtml(items.length) + "</span>" +
                (!previewOnly ? '<span class="m3-badge badge-pass">Saved: ' + escapeHtml(res.saved || 0) + "</span>" : "") +
                (blocked.length ? '<span class="m3-badge badge-fail">Blocked: ' + escapeHtml(blocked.length) + "</span>" : "") +
              "</div>" +
            "</div>" +
          "</div>" +
          items.map(function (p) {
            return (
              '<div class="import-result-card">' +
                '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;">' +
                  '<strong class="mono">' + escapeHtml(p.slug || p.name) + "</strong>" +
                  '<span class="m3-badge ' + statusBadgeClass(p.validation_status) + '">' + escapeHtml(String(p.validation_status || "").toUpperCase()) + " (risk " + escapeHtml(p.risk_score || 0) + ")</span>" +
                "</div>" +
                (p.description ? '<div style="font-size:12px;color:var(--text-secondary);">' + escapeHtml(p.description) + "</div>" : "") +
              "</div>"
            );
          }).join("") +
          (errs.length ? '<pre class="dep-log-box" style="color:var(--fail-fg);">' + escapeHtml(errs.join("\n")) + "</pre>" : "");

        showToast(
          previewOnly ? "Preview scanned " + items.length + " plugin(s)" : "Imported " + (res.saved || 0) + " plugin(s)",
          blocked.length || errs.length ? "warn" : "pass"
        );
        if (!previewOnly && (res.saved || 0) > 0) await refreshCurrentView();
      } catch (err) {
        showToast(err.message, "fail");
      } finally {
        pBtn.disabled = false;
        sBtn.disabled = false;
      }
    }

    root.querySelector("#plug-imp-preview-btn").addEventListener("click", function () { runPluginImport(true); });
    root.querySelector("#plug-imp-submit-btn").addEventListener("click", function () { runPluginImport(false); });
  }

  function openInspectPluginModal(plugin) {
    let cur = plugin;

    function buildContent() {
      const mcps = Array.isArray(cur.mcp_servers) ? cur.mcp_servers : [];
      const skills = Array.isArray(cur.skills) ? cur.skills : [];
      const agentKeys = cur.agents && typeof cur.agents === "object" ? Object.keys(cur.agents).sort() : [];
      const ruleKeys = cur.rules && typeof cur.rules === "object" ? Object.keys(cur.rules).sort() : [];
      const report = cur.validation || {
        status: cur.validation_status,
        risk_score: cur.risk_score,
        summary: "Plugin validation metadata.",
        findings: [],
        checked_rules: 0,
        scanned_at: cur.updated_at
      };
      return (
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;">' +
          '<div class="mono" style="font-size:12px;color:var(--text-muted);">Slug: ' + escapeHtml(cur.slug) + " &middot; SHA256: " + escapeHtml(cur.sha256 || "—") + "</div>" +
          '<span class="m3-badge ' + (cur.shareable ? "badge-secondary" : "badge-subtle") + '">' + (cur.shareable ? "Shareable" : "Private") + "</span>" +
        "</div>" +
        renderValidationFindingsHtml(report) +
        '<div class="field-group">' +
          '<span class="field-label">Bundled Components</span>' +
          '<div class="plugin-comp-row">' +
            '<span class="m3-badge badge-primary">MCPs: ' + escapeHtml(mcps.map(function (m) { return m.slug || m.name; }).join(", ") || "0") + "</span>" +
            '<span class="m3-badge badge-secondary">Skills: ' + escapeHtml(skills.map(function (s) { return s.slug || s.name; }).join(", ") || "0") + "</span>" +
            '<span class="m3-badge badge-subtle">Agents: ' + escapeHtml(agentKeys.join(", ") || "0") + "</span>" +
            '<span class="m3-badge badge-subtle">Rules: ' + escapeHtml(ruleKeys.join(", ") || "0") + "</span>" +
          "</div>" +
        "</div>" +
        (cur.manifest_json ? '<div class="field-group"><span class="field-label">plugin.json Manifest</span><pre class="pre-code">' + escapeHtml(cur.manifest_json) + "</pre></div>" : "") +
        (cur.hooks_json ? '<div class="field-group"><span class="field-label">hooks.json</span><pre class="pre-code">' + escapeHtml(cur.hooks_json) + "</pre></div>" : "")
      );
    }

    const canApply = String(cur.validation_status || "").toLowerCase() !== "fail";
    const root = openModal(
      'Plugin Inspector — "' + (cur.display_name || cur.name || cur.slug) + '"',
      '<div id="plugin-inspect-body" style="display:flex;flex-direction:column;gap:14px;">' + buildContent() + "</div>",
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>' +
      '<button type="button" class="m3-btn m3-btn-tonal" id="plugin-reval-btn">Re-validate</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="plugin-apply-shortcut-btn"' + (canApply ? "" : " disabled") + ">Apply to Antigravity</button>",
      { wide: true }
    );
    const bodyEl = root.querySelector("#plugin-inspect-body");
    hydrateGhosttyViewers(bodyEl);

    root.querySelector("#plugin-reval-btn").addEventListener("click", async function () {
      const btn = this;
      btn.disabled = true;
      try {
        const res = await apiFetch("/api/v1/plugins/" + encodeURIComponent(cur.slug) + "/revalidate", { method: "POST", body: {} });
        if (res && res.plugin) cur = res.plugin;
        bodyEl.innerHTML = buildContent();
        hydrateGhosttyViewers(bodyEl);
        root.querySelector("#plugin-apply-shortcut-btn").disabled = String(cur.validation_status || "").toLowerCase() === "fail";
        showToast("Re-validated plugin: " + String(cur.validation_status || "").toUpperCase(), cur.validation_status === "fail" ? "fail" : "pass");
        await refreshCurrentView();
      } catch (err) {
        showToast(err.message, "fail");
      } finally {
        btn.disabled = false;
      }
    });

    root.querySelector("#plugin-apply-shortcut-btn").addEventListener("click", function () {
      closeModal();
      openApplyPluginModal(cur);
    });
  }

  function openApplyPluginModal(plugin) {
    let scope = "global";
    const body =
      '<div style="display:flex;flex-direction:column;gap:14px;">' +
        '<div class="field-group">' +
          '<span class="field-label">Installation Scope</span>' +
          '<div class="chip-group">' +
            '<button type="button" class="m3-filter-chip active" data-plug-scope="global">Global (~/.gemini/config/plugins)</button>' +
            '<button type="button" class="m3-filter-chip" data-plug-scope="project">Project (.agents/plugins)</button>' +
          "</div>" +
        "</div>" +
        '<div class="field-group" id="plug-proj-group" style="display:none;">' +
          '<label class="field-label" for="plug-apply-proj">Project Directory *</label>' +
          '<input id="plug-apply-proj" class="m3-input mono" value="' + escapeHtml(state.projectDir || ".") + '">' +
        "</div>" +
        '<div id="plug-apply-result" style="display:none;"></div>' +
      "</div>";

    const root = openModal(
      'Apply Plugin — "' + (plugin.display_name || plugin.name || plugin.slug) + '"',
      body,
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="plug-apply-submit">Install Plugin</button>'
    );

    root.querySelectorAll("[data-plug-scope]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        scope = this.getAttribute("data-plug-scope");
        root.querySelectorAll("[data-plug-scope]").forEach(function (b) { b.classList.toggle("active", b === btn); });
        root.querySelector("#plug-proj-group").style.display = scope === "project" ? "flex" : "none";
      });
    });

    root.querySelector("#plug-apply-submit").addEventListener("click", async function () {
      const btn = this;
      const projDir = scope === "project" ? root.querySelector("#plug-apply-proj").value.trim() : "";
      if (scope === "project" && !projDir) {
        showToast("Project directory is required for project scope", "warn");
        return;
      }
      btn.disabled = true;
      try {
        const res = await apiFetch("/api/v1/plugins/" + encodeURIComponent(plugin.slug) + "/apply", {
          method: "POST",
          body: { scope: scope, project_dir: projDir }
        });
        const r = res && res.result ? res.result : {};
        const rBox = root.querySelector("#plug-apply-result");
        rBox.style.display = "block";
        rBox.innerHTML =
          '<div class="audit-row">' +
            '<div>' +
              '<strong>' + escapeHtml(r.harness_name || "Antigravity") + '</strong> ' +
              '<span class="m3-badge badge-pass">' + escapeHtml(r.action || "applied") + "</span>" +
              '<div class="mono" style="font-size:11.5px;color:var(--text-muted);margin-top:4px;word-break:break-all;">' + escapeHtml(r.target_path || "") + "</div>" +
            "</div>" +
          "</div>";
        showToast('Installed plugin "' + plugin.slug + '" (' + scope + ")", "pass");
        await refreshCurrentView();
      } catch (err) {
        showToast(err.message, "fail");
      } finally {
        btn.disabled = false;
      }
    });
  }

  // =========================================================================
  // View 4: Agent Roles & Personas
  // =========================================================================

  function parseListInput(text) {
    const out = [];
    const seen = new Set();
    String(text || "").split(/[,\r\n]+/).forEach(function (part) {
      const val = part.trim();
      if (val && !seen.has(val)) {
        seen.add(val);
        out.push(val);
      }
    });
    return out;
  }

  function formatScorePill(score) {
    const n = Number(score || 0);
    const cls = n >= 0.75 ? "badge-pass" : (n >= 0.45 ? "badge-secondary" : "badge-subtle");
    return '<span class="m3-badge score-pill ' + cls + '">' + escapeHtml(n.toFixed(2)) + "</span>";
  }

  function renderRolesView() {
    const q = state.filters.roleQuery.trim().toLowerCase();
    const shareOnly = Boolean(state.filters.roleShareableOnly);
    const semActive = Boolean(state.filters.roleSemanticActive && Array.isArray(state.filters.roleSemanticHits));
    const scoreMap = new Map();

    let displayRoles = state.roles.slice();
    if (semActive) {
      const roleBySlug = new Map();
      state.roles.forEach(function (r) { roleBySlug.set(r.slug, r); });
      const ordered = [];
      state.filters.roleSemanticHits.forEach(function (hit) {
        scoreMap.set(hit.slug, hit.score);
        const full = roleBySlug.get(hit.slug);
        if (full) {
          ordered.push(full);
        } else {
          ordered.push({
            slug: hit.slug,
            name: hit.name || hit.slug,
            description: hit.description || "",
            tags: hit.tags || [],
            shareable: true
          });
        }
      });
      displayRoles = ordered;
    }

    const filtered = displayRoles.filter(function (r) {
      if (shareOnly && !r.shareable) return false;
      if (semActive) return true;
      if (!q) return true;
      const hay = [
        r.slug, r.name, r.description, r.system_prompt, r.default_harness,
        Array.isArray(r.capabilities) ? r.capabilities.join(" ") : "",
        Array.isArray(r.recommended_skills) ? r.recommended_skills.join(" ") : "",
        Array.isArray(r.recommended_mcps) ? r.recommended_mcps.join(" ") : "",
        Array.isArray(r.tags) ? r.tags.join(" ") : ""
      ].join(" ").toLowerCase();
      return hay.includes(q);
    });

    const cards = filtered.map(function (r) {
      const caps = (Array.isArray(r.capabilities) ? r.capabilities : []).map(function (c) {
        return '<span class="m3-badge badge-primary">' + escapeHtml(c) + "</span>";
      }).join("");
      const recSkills = (Array.isArray(r.recommended_skills) ? r.recommended_skills : []).map(function (s) {
        return '<span class="m3-badge badge-secondary mono">skill:' + escapeHtml(s) + "</span>";
      }).join("");
      const recMCPs = (Array.isArray(r.recommended_mcps) ? r.recommended_mcps : []).map(function (m) {
        return '<span class="m3-badge badge-tertiary mono">mcp:' + escapeHtml(m) + "</span>";
      }).join("");
      const tags = (Array.isArray(r.tags) ? r.tags : []).map(function (t) {
        return '<span class="m3-badge badge-subtle">#' + escapeHtml(t) + "</span>";
      }).join("");
      const hasScore = scoreMap.has(r.slug);

      return (
        '<article class="item-card glass-surface">' +
          '<div class="card-head">' +
            '<div style="min-width:0;">' +
              '<h3 class="card-title">' + escapeHtml(r.name || r.slug) + "</h3>" +
              '<div class="card-slug">' + escapeHtml(r.slug) + "</div>" +
            "</div>" +
            '<div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;justify-content:flex-end;">' +
              (hasScore ? formatScorePill(scoreMap.get(r.slug)) : "") +
              (r.default_harness ? '<span class="m3-badge badge-primary mono">' + escapeHtml(r.default_harness) + "</span>" : "") +
            "</div>" +
          "</div>" +
          '<p class="card-desc">' + escapeHtml(r.description || "No role description provided.") + "</p>" +
          (r.system_prompt ? '<div class="code-preview" title="' + escapeHtml(r.system_prompt) + '">' + escapeHtml(r.system_prompt) + "</div>" : "") +
          '<div class="tags-row">' +
            '<span class="m3-badge ' + (r.shareable ? "badge-pass" : "badge-subtle") + '">' + (r.shareable ? "Shareable" : "Local Only") + "</span>" +
            caps + recSkills + recMCPs + tags +
          "</div>" +
          '<div class="card-actions">' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-action="bootstrap-role" data-slug="' + escapeHtml(r.slug) + '">Bootstrap</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" data-action="edit-role" data-slug="' + escapeHtml(r.slug) + '">Edit</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-danger" data-action="delete-role" data-slug="' + escapeHtml(r.slug) + '">Delete</button>' +
          "</div>" +
        "</article>"
      );
    }).join("");

    const semMeta = state.filters.roleSemanticMeta;

    return (
      '<section class="view-header glass-surface">' +
        '<div>' +
          '<h1 class="view-title">Agent Roles &amp; Personas</h1>' +
          '<p class="view-subtitle">Curate reusable role personas with system prompts, capabilities, default harness targets, and recommended skills/MCPs.</p>' +
        "</div>" +
        '<button type="button" class="m3-btn m3-btn-filled" id="btn-new-role">+ Add Role</button>' +
      "</section>" +

      '<section class="panel glass-surface filter-bar">' +
        '<div style="display:flex;align-items:center;gap:8px;flex:1;min-width:260px;flex-wrap:wrap;">' +
          '<div class="search-box" style="max-width:460px;">' +
            '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>' +
            '<input type="search" id="role-search-input" class="m3-input" placeholder="Filter roles locally or run semantic search..." value="' + escapeHtml(state.filters.roleQuery) + '">' +
          "</div>" +
          '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" id="role-semantic-btn">Semantic Filter</button>' +
          (semActive ? '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="role-semantic-clear-btn">Clear Semantic</button>' : "") +
        "</div>" +
        '<div class="chip-group">' +
          (semActive && semMeta ? '<span class="m3-badge badge-secondary">' + escapeHtml(semMeta.provider || "local") + (semMeta.model ? " · " + escapeHtml(semMeta.model) : "") + "</span>" : "") +
          '<button type="button" class="m3-filter-chip' + (!shareOnly ? " active" : "") + '" id="role-filter-all">All Roles</button>' +
          '<button type="button" class="m3-filter-chip' + (shareOnly ? " active" : "") + '" id="role-filter-shareable">Shareable Only</button>' +
        "</div>" +
      "</section>" +

      (cards
        ? '<section class="cards-grid">' + cards + "</section>"
        : '<section class="empty-state glass-surface"><strong>No roles match your filter</strong><span>Create a role persona to bind system prompts, capabilities, skills, and MCP servers together.</span></section>')
    );
  }

  function bindRolesEvents() {
    const newBtn = document.getElementById("btn-new-role");
    if (newBtn) newBtn.addEventListener("click", function () { openRoleDialog(null); });

    const search = document.getElementById("role-search-input");
    if (search) {
      search.addEventListener("input", function () {
        state.filters.roleQuery = this.value;
        if (!this.value.trim()) {
          state.filters.roleSemanticActive = false;
          state.filters.roleSemanticHits = null;
        }
        if (!state.filters.roleSemanticActive) {
          renderActiveView();
          const el = document.getElementById("role-search-input");
          if (el) {
            el.focus();
            el.setSelectionRange(el.value.length, el.value.length);
          }
        }
      });
      search.addEventListener("keydown", function (ev) {
        if (ev.key === "Enter" && this.value.trim()) {
          ev.preventDefault();
          runRoleSemanticFilter();
        }
      });
    }

    const semBtn = document.getElementById("role-semantic-btn");
    if (semBtn) semBtn.addEventListener("click", runRoleSemanticFilter);

    const semClear = document.getElementById("role-semantic-clear-btn");
    if (semClear) {
      semClear.addEventListener("click", function () {
        state.filters.roleSemanticActive = false;
        state.filters.roleSemanticHits = null;
        state.filters.roleSemanticMeta = null;
        renderActiveView();
      });
    }

    const allChip = document.getElementById("role-filter-all");
    if (allChip) {
      allChip.addEventListener("click", function () {
        state.filters.roleShareableOnly = false;
        renderActiveView();
      });
    }
    const shareChip = document.getElementById("role-filter-shareable");
    if (shareChip) {
      shareChip.addEventListener("click", function () {
        state.filters.roleShareableOnly = true;
        renderActiveView();
      });
    }

    document.querySelectorAll("[data-action='bootstrap-role']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        state.memoriesHub.bootstrapRoleSlug = btn.getAttribute("data-slug");
        state.memoriesHub.tab = "bootstrap";
        navigateTo("memories");
      });
    });

    document.querySelectorAll("[data-action='edit-role']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const r = state.roles.find(function (x) { return x.slug === btn.getAttribute("data-slug"); });
        if (r) openRoleDialog(r);
      });
    });

    document.querySelectorAll("[data-action='delete-role']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const slug = btn.getAttribute("data-slug");
        confirmAction(
          "Delete Role",
          'Delete role persona "' + slug + '" from the catalogue?',
          "Delete Role",
          async function () {
            await apiFetch("/api/v1/roles/" + encodeURIComponent(slug), { method: "DELETE" });
            showToast('Deleted role "' + slug + '"', "pass");
            await refreshCurrentView();
          }
        );
      });
    });
  }

  async function runRoleSemanticFilter() {
    const q = state.filters.roleQuery.trim();
    if (!q) {
      state.filters.roleSemanticActive = false;
      state.filters.roleSemanticHits = null;
      renderActiveView();
      return;
    }
    const btn = document.getElementById("role-semantic-btn");
    if (btn) btn.disabled = true;
    try {
      const res = await apiFetch("/api/v1/discover", {
        method: "POST",
        body: { query: q, types: ["role"], limit: 25 }
      });
      const hits = unwrapList(res && res.roles ? res.roles : res, ["roles", "hits", "items"]);
      state.filters.roleSemanticActive = true;
      state.filters.roleSemanticHits = hits;
      state.filters.roleSemanticMeta = {
        provider: (res && res.provider) || "local",
        model: (res && res.model) || ""
      };
      renderActiveView();
    } catch (err) {
      showToast("Semantic role filter failed: " + err.message, "fail");
      if (btn) btn.disabled = false;
    }
  }

  function openRoleDialog(existing) {
    const isEdit = Boolean(existing);
    const r = existing || {
      slug: "",
      name: "",
      description: "",
      system_prompt: "",
      capabilities: [],
      recommended_skills: [],
      recommended_mcps: [],
      default_harness: "",
      tags: [],
      shareable: true
    };
    const harnesses = state.harnesses.length ? state.harnesses : FALLBACK_HARNESSES;
    const harnessOptions = ['<option value="">Any / Unspecified</option>'].concat(
      harnesses.map(function (h) {
        const sel = h.id === r.default_harness ? " selected" : "";
        return '<option value="' + escapeHtml(h.id) + '"' + sel + ">" + escapeHtml(h.name + " (" + h.id + ")") + "</option>";
      })
    ).join("");

    const skillQuickPicks = state.skills.slice(0, 12).map(function (s) {
      const selected = (r.recommended_skills || []).includes(s.slug);
      return '<button type="button" class="quick-pick-chip' + (selected ? " selected" : "") + '" data-pick-target="role-rec-skills" data-pick-slug="' + escapeHtml(s.slug) + '">' + escapeHtml(s.slug) + "</button>";
    }).join("");

    const mcpQuickPicks = state.mcps.slice(0, 12).map(function (m) {
      const selected = (r.recommended_mcps || []).includes(m.slug);
      return '<button type="button" class="quick-pick-chip' + (selected ? " selected" : "") + '" data-pick-target="role-rec-mcps" data-pick-slug="' + escapeHtml(m.slug) + '">' + escapeHtml(m.slug) + "</button>";
    }).join("");

    const body =
      '<form id="role-form" style="display:flex;flex-direction:column;gap:14px;">' +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="role-name">Role Name *</label>' +
            '<input id="role-name" class="m3-input" placeholder="e.g. Security Auditor" value="' + escapeHtml(r.name || "") + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="role-slug">Slug *</label>' +
            '<input id="role-slug" class="m3-input mono" ' + (isEdit ? "readonly" : "") + ' placeholder="security-auditor" value="' + escapeHtml(r.slug || "") + '">' +
          "</div>" +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="role-harness">Default Harness</label>' +
            '<select id="role-harness" class="m3-select">' + harnessOptions + "</select>" +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="role-tags">Tags (comma-separated)</label>' +
            '<input id="role-tags" class="m3-input" placeholder="security, review, go" value="' + escapeHtml((r.tags || []).join(", ")) + '">' +
          "</div>" +
        "</div>" +
        '<div class="field-group">' +
          '<label class="field-label" for="role-desc">Description</label>' +
          '<input id="role-desc" class="m3-input" placeholder="Persona responsibilities and focus areas" value="' + escapeHtml(r.description || "") + '">' +
        "</div>" +
        '<div class="field-group">' +
          '<label class="field-label" for="role-system-prompt">System Prompt</label>' +
          '<textarea id="role-system-prompt" class="m3-textarea mono" style="min-height:110px;" placeholder="You are a rigorous security reviewer...">' + escapeHtml(r.system_prompt || "") + "</textarea>" +
        "</div>" +
        '<div class="field-group">' +
          '<label class="field-label" for="role-capabilities">Capabilities (comma-separated)</label>' +
          '<input id="role-capabilities" class="m3-input" placeholder="static-analysis, threat-modeling, code-review" value="' + escapeHtml((r.capabilities || []).join(", ")) + '">' +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="role-rec-skills">Recommended Skills (slugs)</label>' +
            '<input id="role-rec-skills" class="m3-input mono" placeholder="git-precheck, go-reviewer" value="' + escapeHtml((r.recommended_skills || []).join(", ")) + '">' +
            (skillQuickPicks ? '<div class="quick-pick-chips">' + skillQuickPicks + "</div>" : "") +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="role-rec-mcps">Recommended MCPs (slugs)</label>' +
            '<input id="role-rec-mcps" class="m3-input mono" placeholder="context7-docs, surreal-kb" value="' + escapeHtml((r.recommended_mcps || []).join(", ")) + '">' +
            (mcpQuickPicks ? '<div class="quick-pick-chips">' + mcpQuickPicks + "</div>" : "") +
          "</div>" +
        "</div>" +
        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Shareable with Network Peers</div>' +
            '<div style="font-size:11.5px;color:var(--text-muted);">Include this role persona in peer sync bundles.</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="role-shareable" type="checkbox"' + (r.shareable !== false ? " checked" : "") + '><span class="m3-switch-track"></span></label>' +
        "</div>" +
      "</form>";

    const footer =
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Cancel</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="role-save-btn">' + (isEdit ? "Save Role" : "Create Role") + "</button>";

    const root = openModal(isEdit ? "Edit Role" : "Add Agent Role", body, footer, { wide: true });
    const nameEl = root.querySelector("#role-name");
    const slugEl = root.querySelector("#role-slug");

    if (!isEdit) {
      nameEl.addEventListener("input", function () {
        if (!slugEl.dataset.touched) slugEl.value = normalizeSlug(nameEl.value);
      });
      slugEl.addEventListener("input", function () {
        slugEl.dataset.touched = "1";
      });
    }

    root.querySelectorAll("[data-pick-target]").forEach(function (chip) {
      chip.addEventListener("click", function () {
        const targetEl = root.querySelector("#" + chip.getAttribute("data-pick-target"));
        const slug = chip.getAttribute("data-pick-slug");
        if (!targetEl || !slug) return;
        const current = parseListInput(targetEl.value);
        const idx = current.indexOf(slug);
        if (idx >= 0) {
          current.splice(idx, 1);
          chip.classList.remove("selected");
        } else {
          current.push(slug);
          chip.classList.add("selected");
        }
        targetEl.value = current.join(", ");
      });
    });

    root.querySelector("#role-save-btn").addEventListener("click", async function () {
      const btn = this;
      const payload = {
        slug: normalizeSlug(slugEl.value || nameEl.value),
        name: nameEl.value.trim(),
        description: root.querySelector("#role-desc").value.trim(),
        system_prompt: root.querySelector("#role-system-prompt").value,
        capabilities: parseListInput(root.querySelector("#role-capabilities").value),
        recommended_skills: parseListInput(root.querySelector("#role-rec-skills").value),
        recommended_mcps: parseListInput(root.querySelector("#role-rec-mcps").value),
        default_harness: root.querySelector("#role-harness").value,
        tags: parseListInput(root.querySelector("#role-tags").value),
        shareable: root.querySelector("#role-shareable").checked
      };
      if (!payload.name || !payload.slug) {
        showToast("Role name and slug are required", "warn");
        return;
      }
      btn.disabled = true;
      try {
        if (isEdit) {
          await apiFetch("/api/v1/roles/" + encodeURIComponent(r.slug), { method: "PUT", body: payload });
          showToast('Updated role "' + payload.slug + '"', "pass");
        } else {
          await apiFetch("/api/v1/roles", { method: "POST", body: payload });
          showToast('Created role "' + payload.slug + '"', "pass");
        }
        closeModal();
        await refreshCurrentView();
      } catch (err) {
        showToast(err.message, "fail");
        btn.disabled = false;
      }
    });
  }

  // =========================================================================
  // View 5: Memory & Context Hub (Semantic Discovery, Recall, Graph, Bootstrap)
  // =========================================================================

  function kindBadgeClass(kind) {
    switch (String(kind || "").toLowerCase()) {
      case "decision":
      case "architecture": return "badge-primary";
      case "convention":
      case "preference": return "badge-secondary";
      case "gotcha": return "badge-warn";
      default: return "badge-subtle";
    }
  }

  function formatBootstrapMarkdown(ctx) {
    if (!ctx) return "";
    const lines = [
      "# MCP PITA Agent Context Bootstrap",
      ""
    ];
    if (ctx.project_path) lines.push("- **Project Path:** `" + ctx.project_path + "`");
    if (ctx.task) lines.push("- **Task:** " + ctx.task);
    if (ctx.role_slug) lines.push("- **Role Slug:** `" + ctx.role_slug + "`");
    if (Array.isArray(ctx.detected_harnesses) && ctx.detected_harnesses.length) {
      lines.push("- **Detected Harnesses:** " + ctx.detected_harnesses.map(function (h) { return "`" + h + "`"; }).join(", "));
    }
    if (ctx.generated_at) lines.push("- **Generated At:** " + ctx.generated_at);

    const roles = Array.isArray(ctx.recommended_roles) ? ctx.recommended_roles : [];
    if (roles.length) {
      lines.push("", "## Recommended Role Personas", "");
      roles.forEach(function (r) {
        lines.push("### " + (r.name || r.slug) + " (`" + r.slug + "`)");
        if (r.description) lines.push(r.description);
        if (r.system_prompt) {
          lines.push("", "**System Prompt:**", "```", r.system_prompt, "```");
        }
        if (Array.isArray(r.capabilities) && r.capabilities.length) {
          lines.push("- **Capabilities:** " + r.capabilities.join(", "));
        }
        if (Array.isArray(r.recommended_skills) && r.recommended_skills.length) {
          lines.push("- **Recommended Skills:** " + r.recommended_skills.join(", "));
        }
        if (Array.isArray(r.recommended_mcps) && r.recommended_mcps.length) {
          lines.push("- **Recommended MCPs:** " + r.recommended_mcps.join(", "));
        }
        lines.push("");
      });
    }

    const mems = Array.isArray(ctx.memories) ? ctx.memories : [];
    if (mems.length) {
      lines.push("", "## Relevant Agent Memories (" + mems.length + ")", "");
      mems.forEach(function (m) {
        lines.push("- **[" + (m.kind || "fact") + " | " + (m.scope || "project") + "] " + (m.title || m.slug) + "** (`" + m.slug + "`)");
        if (m.summary) lines.push("  - Summary: " + m.summary);
        if (m.content) lines.push("  - Detail: " + m.content);
      });
    }

    const rels = Array.isArray(ctx.relations) ? ctx.relations : [];
    if (rels.length) {
      lines.push("", "## Knowledge Graph Relations (" + rels.length + ")", "");
      rels.forEach(function (rel) {
        lines.push("- `" + rel.from_type + ":" + rel.from_slug + "` --[" + rel.relation + "]--> `" + rel.to_type + ":" + rel.to_slug + "`" + (rel.note ? " (" + rel.note + ")" : ""));
      });
    }

    const skills = Array.isArray(ctx.validated_skills) ? ctx.validated_skills : [];
    if (skills.length) {
      lines.push("", "## Validated Skills (" + skills.length + ")", "");
      skills.forEach(function (s) {
        lines.push("- `" + s.slug + "` — " + (s.name || s.slug) + (s.description ? ": " + s.description : ""));
      });
    }

    const mcps = Array.isArray(ctx.validated_mcps) ? ctx.validated_mcps : [];
    if (mcps.length) {
      lines.push("", "## Validated MCP Servers (" + mcps.length + ")", "");
      mcps.forEach(function (m) {
        lines.push("- `" + m.slug + "` (" + (m.transport || "stdio") + ") — " + (m.name || m.slug) + (m.description ? ": " + m.description : ""));
      });
    }

    return lines.join("\n");
  }

  function renderDiscoverResultsHtml() {
    const res = state.memoriesHub.discoverResult;
    if (!res) return "";
    const groups = [
      { key: "mcps", title: "MCP Servers", items: Array.isArray(res.mcps) ? res.mcps : [], type: "mcp" },
      { key: "skills", title: "Validated Skills", items: Array.isArray(res.skills) ? res.skills : [], type: "skill" },
      { key: "plugins", title: "Antigravity Plugins", items: Array.isArray(res.plugins) ? res.plugins : [], type: "plugin" },
      { key: "roles", title: "Agent Roles", items: Array.isArray(res.roles) ? res.roles : [], type: "role" },
      { key: "memories", title: "Agent Memories", items: Array.isArray(res.memories) ? res.memories : [], type: "memory" }
    ];
    const totalHits = groups.reduce(function (acc, g) { return acc + g.items.length; }, 0);

    const groupsHtml = groups.filter(function (g) { return g.items.length > 0; }).map(function (g) {
      const cards = g.items.map(function (hit) {
        const iType = hit.item_type || g.type;
        const tags = (Array.isArray(hit.tags) ? hit.tags : []).map(function (t) {
          return '<span class="m3-badge badge-subtle">#' + escapeHtml(t) + "</span>";
        }).join("");
        return (
          '<article class="item-card glass-surface">' +
            '<div class="card-head">' +
              '<div style="min-width:0;">' +
                '<h3 class="card-title">' + escapeHtml(hit.name || hit.slug) + "</h3>" +
                '<div class="card-slug">' + escapeHtml(iType + ":" + hit.slug) + "</div>" +
              "</div>" +
              formatScorePill(hit.score) +
            "</div>" +
            '<p class="card-desc">' + escapeHtml(hit.description || "Semantic match.") + "</p>" +
            '<div class="tags-row">' +
              '<span class="m3-badge badge-primary">' + escapeHtml(String(iType).toUpperCase()) + "</span>" +
              (hit.kind ? '<span class="m3-badge ' + kindBadgeClass(hit.kind) + '">' + escapeHtml(hit.kind) + "</span>" : "") +
              (hit.scope ? '<span class="m3-badge badge-secondary">' + escapeHtml(hit.scope) + "</span>" : "") +
              tags +
            "</div>" +
            '<div class="card-actions">' +
              '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-discover-open="' + escapeHtml(iType) + '" data-slug="' + escapeHtml(hit.slug) + '">Open</button>' +
            "</div>" +
          "</article>"
        );
      }).join("");
      return (
        '<div class="discover-group">' +
          '<h3 class="discover-group-title">' + escapeHtml(g.title) + " (" + escapeHtml(g.items.length) + ")</h3>" +
          '<div class="cards-grid">' + cards + "</div>" +
        "</div>"
      );
    }).join("");

    return (
      '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;padding-top:4px;">' +
        '<div style="font-size:12.5px;color:var(--text-secondary);">Discovery for <code class="mono">' + escapeHtml(res.query || "") + "</code> &middot; <strong>" + escapeHtml(totalHits) + " match(es)</strong></div>" +
        '<div style="display:flex;gap:6px;align-items:center;">' +
          (res.provider ? '<span class="m3-badge badge-secondary">' + escapeHtml(res.provider) + (res.model ? " · " + escapeHtml(res.model) : "") + "</span>" : "") +
          '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="discover-clear-btn">Clear</button>' +
        "</div>" +
      "</div>" +
      (groupsHtml
        ? '<div class="discover-groups">' + groupsHtml + "</div>"
        : '<div class="finding-card"><strong>No semantic hits returned</strong><span style="font-size:12.5px;color:var(--text-secondary);">Try broader terms or add more MCPs, skills, roles, or memories first.</span></div>')
    );
  }

  function renderMemoriesDiscoveryTab() {
    const activeTypes = state.memoriesHub.discoverTypes;
    const fKind = state.filters.memoryKind;
    const fScope = state.filters.memoryScope;
    const mQuery = state.filters.memoryQuery.trim().toLowerCase();
    const useSearchResults = Array.isArray(state.filters.memorySearchResults);
    const sourceList = useSearchResults ? state.filters.memorySearchResults : state.memories;

    const filteredMemories = sourceList.filter(function (item) {
      const k = String(item.kind || "").toLowerCase();
      const sc = String(item.scope || "").toLowerCase();
      if (fKind !== "all" && k !== fKind) return false;
      if (fScope !== "all" && sc !== fScope) return false;
      if (!useSearchResults && mQuery) {
        const hay = [
          item.slug, item.title, item.name, item.summary, item.content, item.description,
          item.project_path, item.role_slug,
          Array.isArray(item.tags) ? item.tags.join(" ") : ""
        ].join(" ").toLowerCase();
        return hay.includes(mQuery);
      }
      return true;
    });

    const memoryCards = filteredMemories.map(function (m) {
      const full = state.memories.find(function (x) { return x.slug === m.slug; }) || m;
      const title = full.title || m.name || m.slug;
      const bodyPreview = full.summary || full.content || m.description || "No memory content.";
      const tags = (Array.isArray(full.tags) ? full.tags : []).map(function (t) {
        return '<span class="m3-badge badge-subtle">#' + escapeHtml(t) + "</span>";
      }).join("");
      const hasScore = m.score !== undefined && m.score !== null;

      return (
        '<article class="item-card glass-surface">' +
          '<div class="card-head">' +
            '<div style="min-width:0;">' +
              '<h3 class="card-title">' + escapeHtml(title) + "</h3>" +
              '<div class="card-slug">' + escapeHtml(m.slug) + "</div>" +
            "</div>" +
            '<div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;justify-content:flex-end;">' +
              (hasScore ? formatScorePill(m.score) : "") +
              '<span class="m3-badge ' + kindBadgeClass(full.kind || m.kind) + '">' + escapeHtml(String(full.kind || m.kind || "fact").toUpperCase()) + "</span>" +
            "</div>" +
          "</div>" +
          '<p class="card-desc">' + escapeHtml(bodyPreview) + "</p>" +
          '<div class="tags-row">' +
            '<span class="m3-badge badge-secondary">' + escapeHtml(String(full.scope || m.scope || "global")) + "</span>" +
            (full.importance !== undefined ? '<span class="m3-badge badge-subtle mono">imp ' + escapeHtml(Number(full.importance).toFixed(2)) + "</span>" : "") +
            (full.confidence !== undefined ? '<span class="m3-badge badge-subtle mono">conf ' + escapeHtml(Number(full.confidence).toFixed(2)) + "</span>" : "") +
            (full.role_slug ? '<span class="m3-badge badge-primary mono">role:' + escapeHtml(full.role_slug) + "</span>" : "") +
            (full.project_path ? '<span class="m3-badge badge-subtle mono" title="' + escapeHtml(full.project_path) + '">proj</span>' : "") +
            (full.access_count ? '<span class="m3-badge badge-subtle">' + escapeHtml(full.access_count) + " hits</span>" : "") +
            tags +
          "</div>" +
          '<div class="card-actions">' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" data-action="edit-memory" data-slug="' + escapeHtml(m.slug) + '">Edit</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-action="link-memory" data-slug="' + escapeHtml(m.slug) + '">Link Graph</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-danger" data-action="delete-memory" data-slug="' + escapeHtml(m.slug) + '">Delete</button>' +
          "</div>" +
        "</article>"
      );
    }).join("");

    return (
      '<section class="panel glass-surface" style="display:flex;flex-direction:column;gap:14px;">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;">' +
          '<div>' +
            '<h2 style="margin:0;font-size:17px;font-weight:800;">Semantic Discovery (<code class="mono">POST /api/v1/discover</code>)</h2>' +
            '<p style="margin:3px 0 0;font-size:12.5px;color:var(--text-secondary);">Search across MCPs, validated Skills, Roles, and Memories with cosine similarity scores.</p>' +
          "</div>" +
        "</div>" +
        '<div style="display:flex;gap:10px;align-items:center;flex-wrap:wrap;">' +
          '<div class="search-box" style="max-width:none;flex:1;min-width:240px;">' +
            '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>' +
            '<input type="search" id="discover-query-input" class="m3-input" placeholder="e.g. database schema conventions, ssh credential security audit..." value="' + escapeHtml(state.memoriesHub.discoverQuery) + '">' +
          "</div>" +
          '<select id="discover-limit" class="m3-select" style="width:110px;">' +
            [5, 10, 20, 30].map(function (n) {
              return '<option value="' + n + '"' + (Number(state.memoriesHub.discoverLimit) === n ? " selected" : "") + ">Top " + n + "</option>";
            }).join("") +
          "</select>" +
          '<button type="button" class="m3-btn m3-btn-filled" id="discover-run-btn">Discover</button>' +
        "</div>" +
        '<div class="chip-group">' +
          ["mcp", "skill", "plugin", "role", "memory"].map(function (t) {
            const on = activeTypes.includes(t);
            const label = t === "mcp" ? "MCPs" : (t === "skill" ? "Skills" : (t === "plugin" ? "Plugins" : (t === "role" ? "Roles" : "Memories")));
            return '<button type="button" class="m3-filter-chip' + (on ? " active" : "") + '" data-discover-type="' + t + '">' + escapeHtml(label) + "</button>";
          }).join("") +
        "</div>" +
        renderDiscoverResultsHtml() +
      "</section>" +

      '<section class="panel glass-surface" style="display:flex;flex-direction:column;gap:12px;">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;">' +
          '<div>' +
            '<h2 style="margin:0;font-size:17px;font-weight:800;">Memory Recall &amp; Filters (<code class="mono">POST /api/v1/memories/search</code>)</h2>' +
            '<p style="margin:3px 0 0;font-size:12.5px;color:var(--text-secondary);">Filter scoped memories by Kind and Scope or run semantic recall.</p>' +
          "</div>" +
          (useSearchResults ? '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="memory-search-reset-btn">Show All (' + escapeHtml(state.memories.length) + ")</button>" : "") +
        "</div>" +
        '<div style="display:flex;gap:10px;align-items:center;flex-wrap:wrap;">' +
          '<div class="search-box" style="max-width:none;flex:1;min-width:240px;">' +
            '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>' +
            '<input type="search" id="memory-search-input" class="m3-input" placeholder="Search memories by title, content, tag, or semantic concept..." value="' + escapeHtml(state.filters.memoryQuery) + '">' +
          "</div>" +
          '<button type="button" class="m3-btn m3-btn-tonal" id="memory-search-btn">Search Memories</button>' +
        "</div>" +
        '<div class="field-group">' +
          '<span class="field-label">Kind</span>' +
          '<div class="chip-group">' +
            ["all"].concat(MEMORY_KINDS).map(function (k) {
              const label = k === "all" ? "All Kinds" : k;
              return '<button type="button" class="m3-filter-chip' + (fKind === k ? " active" : "") + '" data-mem-kind="' + k + '">' + escapeHtml(label) + "</button>";
            }).join("") +
          "</div>" +
        "</div>" +
        '<div class="field-group">' +
          '<span class="field-label">Scope</span>' +
          '<div class="chip-group">' +
            ["all"].concat(MEMORY_SCOPES).map(function (sc) {
              const label = sc === "all" ? "All Scopes" : sc;
              return '<button type="button" class="m3-filter-chip' + (fScope === sc ? " active" : "") + '" data-mem-scope="' + sc + '">' + escapeHtml(label) + "</button>";
            }).join("") +
          "</div>" +
        "</div>" +
      "</section>" +

      (memoryCards
        ? '<section class="cards-grid">' + memoryCards + "</section>"
        : '<section class="empty-state glass-surface"><strong>No memories match your filter</strong><span>Store a project decision, convention, gotcha, or fact to share context across sessions.</span></section>')
    );
  }

  function renderMemoriesBootstrapTab() {
    const hub = state.memoriesHub;
    const draft = hub.relationDraft;
    const bootProj = hub.bootstrapProjectPath || state.projectDir || ".";
    const bootRes = hub.bootstrapResult;
    const bootFmt = hub.bootstrapFormat || "markdown";
    const bootOutput = bootRes
      ? (bootFmt === "json" ? JSON.stringify(bootRes, null, 2) : formatBootstrapMarkdown(bootRes))
      : "";

    const roleOptions = ['<option value="">(Auto-match recommended roles by task)</option>'].concat(
      state.roles.map(function (r) {
        const sel = r.slug === hub.bootstrapRoleSlug ? " selected" : "";
        return '<option value="' + escapeHtml(r.slug) + '"' + sel + ">" + escapeHtml((r.name || r.slug) + " (" + r.slug + ")") + "</option>";
      })
    ).join("");

    const slugSuggestions = []
      .concat(state.memories.map(function (m) { return m.slug; }))
      .concat(state.roles.map(function (r) { return r.slug; }))
      .concat(state.skills.map(function (s) { return s.slug; }))
      .concat(state.mcps.map(function (m) { return m.slug; }));
    const uniqueSlugOptions = Array.from(new Set(slugSuggestions)).sort().map(function (s) {
      return '<option value="' + escapeHtml(s) + '"></option>';
    }).join("");

    const relQ = state.filters.relationQuery.trim().toLowerCase();
    const filteredRels = state.relations.filter(function (rel) {
      if (!relQ) return true;
      const hay = [rel.from_type, rel.from_slug, rel.relation, rel.to_type, rel.to_slug, rel.note].join(" ").toLowerCase();
      return hay.includes(relQ);
    });

    const relationRows = filteredRels.map(function (rel) {
      return (
        '<div class="relation-edge-row">' +
          '<div style="display:flex;flex-direction:column;gap:4px;min-width:0;flex:1;">' +
            '<div class="relation-chain">' +
              '<span class="m3-badge badge-secondary mono">' + escapeHtml(rel.from_type + ":" + rel.from_slug) + "</span>" +
              '<span class="relation-arrow">' + escapeHtml(rel.relation) + " &middot; w=" + escapeHtml(Number(rel.weight !== undefined ? rel.weight : 1).toFixed(2)) + " &rarr;</span>" +
              '<span class="m3-badge badge-tertiary mono">' + escapeHtml(rel.to_type + ":" + rel.to_slug) + "</span>" +
            "</div>" +
            (rel.note ? '<div style="font-size:12px;color:var(--text-secondary);">' + escapeHtml(rel.note) + "</div>" : "") +
          "</div>" +
          '<div style="display:flex;align-items:center;gap:8px;">' +
            '<span style="font-size:11.5px;color:var(--text-muted);">' + escapeHtml(formatTime(rel.created_at)) + "</span>" +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-danger" data-delete-relation="' + escapeHtml(rel.id) + '">Delete</button>' +
          "</div>" +
        "</div>"
      );
    }).join("");

    return (
      '<section class="panel glass-surface" style="display:flex;flex-direction:column;gap:14px;">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;">' +
          '<div>' +
            '<h2 style="margin:0;font-size:17px;font-weight:800;">Blank-Agent Context Bootstrapper (<code class="mono">POST /api/v1/bootstrap</code>)</h2>' +
            '<p style="margin:3px 0 0;font-size:12.5px;color:var(--text-secondary);">Generate an instant copyable Markdown or JSON context bundle (memories, graph relations, role prompts, validated skills &amp; MCPs) for a fresh agent.</p>' +
          "</div>" +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="boot-project-path">Project Path</label>' +
            '<input id="boot-project-path" class="m3-input mono" placeholder="/path/to/repo" value="' + escapeHtml(bootProj) + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="boot-role-slug">Target Role Persona</label>' +
            '<select id="boot-role-slug" class="m3-select">' + roleOptions + "</select>" +
          "</div>" +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="boot-task">Task Description</label>' +
            '<input id="boot-task" class="m3-input" placeholder="e.g. Build SurrealDB graph queries and validate skills" value="' + escapeHtml(hub.bootstrapTask) + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="boot-limit">Item Limit</label>' +
            '<div style="display:flex;gap:8px;align-items:center;">' +
              '<input id="boot-limit" type="number" min="1" max="50" class="m3-input" value="' + escapeHtml(hub.bootstrapLimit || 10) + '">' +
              '<button type="button" class="m3-btn m3-btn-filled" id="boot-run-btn">Generate Bundle</button>' +
            "</div>" +
          "</div>" +
        "</div>" +
        (bootRes
          ? '<div style="display:flex;flex-direction:column;gap:10px;padding-top:4px;">' +
              '<div class="tags-row">' +
                '<span class="m3-badge badge-pass">' + escapeHtml((bootRes.memories || []).length) + " memories</span>" +
                '<span class="m3-badge badge-primary">' + escapeHtml((bootRes.relations || []).length) + " relations</span>" +
                '<span class="m3-badge badge-secondary">' + escapeHtml((bootRes.recommended_roles || []).length) + " roles</span>" +
                '<span class="m3-badge badge-subtle">' + escapeHtml((bootRes.validated_skills || []).length) + " skills</span>" +
                '<span class="m3-badge badge-subtle">' + escapeHtml((bootRes.validated_mcps || []).length) + " MCPs</span>" +
                (Array.isArray(bootRes.detected_harnesses) && bootRes.detected_harnesses.length
                  ? '<span class="m3-badge badge-tertiary">Harnesses: ' + escapeHtml(bootRes.detected_harnesses.join(", ")) + "</span>"
                  : "") +
              "</div>" +
              '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
                '<div class="chip-group">' +
                  '<button type="button" class="m3-filter-chip' + (bootFmt === "markdown" ? " active" : "") + '" data-boot-fmt="markdown">Markdown Prompt</button>' +
                  '<button type="button" class="m3-filter-chip' + (bootFmt === "json" ? " active" : "") + '" data-boot-fmt="json">Raw JSON</button>' +
                "</div>" +
                '<div class="chip-group">' +
                  '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" id="boot-copy-md-btn">Copy Markdown</button>' +
                  '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="boot-copy-json-btn">Copy JSON</button>' +
                "</div>" +
              "</div>" +
              '<pre class="pre-code" id="boot-output-pre">' + escapeHtml(bootOutput) + "</pre>" +
            "</div>"
          : "") +
      "</section>" +

      '<section class="panel glass-surface" style="display:flex;flex-direction:column;gap:14px;">' +
        '<div>' +
          '<h2 style="margin:0;font-size:17px;font-weight:800;">SurrealDB Graph Relations (<code class="mono">GET/POST/DELETE /api/v1/relations</code>)</h2>' +
          '<p style="margin:3px 0 0;font-size:12.5px;color:var(--text-secondary);">Link Memories, Roles, Skills, and MCP Servers with weighted directed graph edges.</p>' +
        "</div>" +
        '<datalist id="rel-slug-suggestions">' + uniqueSlugOptions + "</datalist>" +
        '<datalist id="rel-verb-suggestions">' +
          RELATION_VERBS.map(function (v) { return '<option value="' + escapeHtml(v) + '"></option>'; }).join("") +
        "</datalist>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="rel-from-type">From Node</label>' +
            '<div style="display:flex;gap:8px;">' +
              '<select id="rel-from-type" class="m3-select" style="width:130px;">' +
                RELATION_NODE_TYPES.map(function (t) {
                  return '<option value="' + t + '"' + (draft.from_type === t ? " selected" : "") + ">" + t + "</option>";
                }).join("") +
              "</select>" +
              '<input id="rel-from-slug" class="m3-input mono" list="rel-slug-suggestions" placeholder="source-slug" value="' + escapeHtml(draft.from_slug) + '">' +
            "</div>" +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="rel-to-type">To Node</label>' +
            '<div style="display:flex;gap:8px;">' +
              '<select id="rel-to-type" class="m3-select" style="width:130px;">' +
                RELATION_NODE_TYPES.map(function (t) {
                  return '<option value="' + t + '"' + (draft.to_type === t ? " selected" : "") + ">" + t + "</option>";
                }).join("") +
              "</select>" +
              '<input id="rel-to-slug" class="m3-input mono" list="rel-slug-suggestions" placeholder="target-slug" value="' + escapeHtml(draft.to_slug) + '">' +
            "</div>" +
          "</div>" +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="rel-verb">Relation &amp; Weight</label>' +
            '<div style="display:flex;gap:8px;">' +
              '<input id="rel-verb" class="m3-input mono" list="rel-verb-suggestions" placeholder="applies_to" value="' + escapeHtml(draft.relation) + '">' +
              '<input id="rel-weight" type="number" step="0.1" min="0" max="1" class="m3-input mono" style="width:95px;" value="' + escapeHtml(draft.weight !== undefined ? draft.weight : 1.0) + '">' +
            "</div>" +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="rel-note">Note (optional)</label>' +
            '<div style="display:flex;gap:8px;">' +
              '<input id="rel-note" class="m3-input" placeholder="Why these nodes are linked" value="' + escapeHtml(draft.note) + '">' +
              '<button type="button" class="m3-btn m3-btn-tonal" id="rel-create-btn">+ Link</button>' +
            "</div>" +
          "</div>" +
        "</div>" +
        '<div class="filter-bar">' +
          '<strong style="font-size:14px;">Graph Edges (' + escapeHtml(filteredRels.length) + ")</strong>" +
          '<div class="search-box" style="max-width:340px;">' +
            '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>' +
            '<input type="search" id="rel-filter-input" class="m3-input" placeholder="Filter graph relations..." value="' + escapeHtml(state.filters.relationQuery) + '">' +
          "</div>" +
        "</div>" +
        '<div class="audit-list">' +
          (relationRows || '<p style="margin:0;color:var(--text-secondary);font-size:13px;">No graph relations yet. Create a link between a memory, role, skill, or MCP above.</p>') +
        "</div>" +
      "</section>"
    );
  }

  function renderMemoriesView() {
    const tab = state.memoriesHub.tab === "bootstrap" ? "bootstrap" : "discovery";

    return (
      '<section class="view-header glass-surface">' +
        '<div>' +
          '<h1 class="view-title">Memory &amp; Context Hub</h1>' +
          '<p class="view-subtitle">Semantic discovery across all capabilities, scoped memories, SurrealDB graph links, and blank-agent context bootstrapping.</p>' +
        "</div>" +
        '<button type="button" class="m3-btn m3-btn-filled" id="btn-new-memory">+ Add Memory</button>' +
      "</section>" +

      '<section class="subtab-bar glass-surface">' +
        '<button type="button" class="subtab-btn' + (tab === "discovery" ? " active" : "") + '" data-mem-tab="discovery">Semantic Discovery &amp; Memory Recall (' + escapeHtml(state.memories.length) + ")</button>" +
        '<button type="button" class="subtab-btn' + (tab === "bootstrap" ? " active" : "") + '" data-mem-tab="bootstrap">Graph Relations &amp; Blank-Agent Bootstrapper (' + escapeHtml(state.relations.length) + ")</button>" +
      "</section>" +

      (tab === "discovery" ? renderMemoriesDiscoveryTab() : renderMemoriesBootstrapTab())
    );
  }

  function bindMemoriesEvents() {
    const newMemBtn = document.getElementById("btn-new-memory");
    if (newMemBtn) newMemBtn.addEventListener("click", function () { openMemoryDialog(null); });

    document.querySelectorAll("[data-mem-tab]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        state.memoriesHub.tab = this.getAttribute("data-mem-tab");
        renderActiveView();
      });
    });

    const discInput = document.getElementById("discover-query-input");
    if (discInput) {
      discInput.addEventListener("input", function () {
        state.memoriesHub.discoverQuery = this.value;
      });
      discInput.addEventListener("keydown", function (ev) {
        if (ev.key === "Enter") {
          ev.preventDefault();
          runSemanticDiscover();
        }
      });
    }

    const discLimit = document.getElementById("discover-limit");
    if (discLimit) {
      discLimit.addEventListener("change", function () {
        state.memoriesHub.discoverLimit = Number(this.value) || 10;
      });
    }

    document.querySelectorAll("[data-discover-type]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const t = this.getAttribute("data-discover-type");
        const arr = state.memoriesHub.discoverTypes.slice();
        const idx = arr.indexOf(t);
        if (idx >= 0) {
          if (arr.length > 1) arr.splice(idx, 1);
        } else {
          arr.push(t);
        }
        state.memoriesHub.discoverTypes = arr;
        renderActiveView();
      });
    });

    const discBtn = document.getElementById("discover-run-btn");
    if (discBtn) discBtn.addEventListener("click", runSemanticDiscover);

    const discClear = document.getElementById("discover-clear-btn");
    if (discClear) {
      discClear.addEventListener("click", function () {
        state.memoriesHub.discoverResult = null;
        renderActiveView();
      });
    }

    document.querySelectorAll("[data-discover-open]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const iType = btn.getAttribute("data-discover-open");
        const slug = btn.getAttribute("data-slug");
        if (iType === "mcp") {
          const m = state.mcps.find(function (x) { return x.slug === slug; });
          if (m) openMCPSnippetsDialog(m); else navigateTo("mcps");
        } else if (iType === "skill") {
          const s = state.skills.find(function (x) { return x.slug === slug; });
          if (s) openSecurityReportModal(s); else navigateTo("skills");
        } else if (iType === "plugin") {
          const p = state.plugins.find(function (x) { return x.slug === slug; });
          if (p) openInspectPluginModal(p); else navigateTo("plugins");
        } else if (iType === "role") {
          const r = state.roles.find(function (x) { return x.slug === slug; });
          if (r) openRoleDialog(r); else navigateTo("roles");
        } else if (iType === "memory") {
          const mem = state.memories.find(function (x) { return x.slug === slug; });
          if (mem) openMemoryDialog(mem);
        }
      });
    });

    const memSearchInput = document.getElementById("memory-search-input");
    if (memSearchInput) {
      memSearchInput.addEventListener("input", function () {
        state.filters.memoryQuery = this.value;
        if (!this.value.trim() && state.filters.memorySearchResults) {
          state.filters.memorySearchResults = null;
          renderActiveView();
          const el = document.getElementById("memory-search-input");
          if (el) el.focus();
          return;
        }
        if (!state.filters.memorySearchResults) {
          renderActiveView();
          const el = document.getElementById("memory-search-input");
          if (el) {
            el.focus();
            el.setSelectionRange(el.value.length, el.value.length);
          }
        }
      });
      memSearchInput.addEventListener("keydown", function (ev) {
        if (ev.key === "Enter") {
          ev.preventDefault();
          runMemorySearch();
        }
      });
    }

    const memSearchBtn = document.getElementById("memory-search-btn");
    if (memSearchBtn) memSearchBtn.addEventListener("click", runMemorySearch);

    const memResetBtn = document.getElementById("memory-search-reset-btn");
    if (memResetBtn) {
      memResetBtn.addEventListener("click", function () {
        state.filters.memorySearchResults = null;
        state.filters.memoryQuery = "";
        renderActiveView();
      });
    }

    document.querySelectorAll("[data-mem-kind]").forEach(function (chip) {
      chip.addEventListener("click", function () {
        state.filters.memoryKind = this.getAttribute("data-mem-kind");
        if (state.filters.memorySearchResults) {
          runMemorySearch();
        } else {
          renderActiveView();
        }
      });
    });

    document.querySelectorAll("[data-mem-scope]").forEach(function (chip) {
      chip.addEventListener("click", function () {
        state.filters.memoryScope = this.getAttribute("data-mem-scope");
        if (state.filters.memorySearchResults) {
          runMemorySearch();
        } else {
          renderActiveView();
        }
      });
    });

    document.querySelectorAll("[data-action='edit-memory']").forEach(function (btn) {
      btn.addEventListener("click", async function () {
        const slug = btn.getAttribute("data-slug");
        let m = state.memories.find(function (x) { return x.slug === slug; });
        if (!m) {
          try {
            m = await apiFetch("/api/v1/memories/" + encodeURIComponent(slug));
          } catch (err) {
            showToast(err.message, "fail");
            return;
          }
        }
        if (m) openMemoryDialog(m);
      });
    });

    document.querySelectorAll("[data-action='link-memory']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        state.memoriesHub.relationDraft.from_type = "memory";
        state.memoriesHub.relationDraft.from_slug = btn.getAttribute("data-slug");
        state.memoriesHub.tab = "bootstrap";
        renderActiveView();
      });
    });

    document.querySelectorAll("[data-action='delete-memory']").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const slug = btn.getAttribute("data-slug");
        confirmAction(
          "Delete Memory",
          'Delete memory "' + slug + '" from SurrealDB?',
          "Delete Memory",
          async function () {
            await apiFetch("/api/v1/memories/" + encodeURIComponent(slug), { method: "DELETE" });
            if (Array.isArray(state.filters.memorySearchResults)) {
              state.filters.memorySearchResults = state.filters.memorySearchResults.filter(function (x) { return x.slug !== slug; });
            }
            showToast('Deleted memory "' + slug + '"', "pass");
            await refreshCurrentView();
          }
        );
      });
    });

    const bootProj = document.getElementById("boot-project-path");
    if (bootProj) bootProj.addEventListener("input", function () { state.memoriesHub.bootstrapProjectPath = this.value; });
    const bootRole = document.getElementById("boot-role-slug");
    if (bootRole) bootRole.addEventListener("change", function () { state.memoriesHub.bootstrapRoleSlug = this.value; });
    const bootTask = document.getElementById("boot-task");
    if (bootTask) bootTask.addEventListener("input", function () { state.memoriesHub.bootstrapTask = this.value; });
    const bootLimit = document.getElementById("boot-limit");
    if (bootLimit) bootLimit.addEventListener("input", function () { state.memoriesHub.bootstrapLimit = Number(this.value) || 10; });

    const bootRunBtn = document.getElementById("boot-run-btn");
    if (bootRunBtn) bootRunBtn.addEventListener("click", runBootstrapBundle);

    document.querySelectorAll("[data-boot-fmt]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        state.memoriesHub.bootstrapFormat = this.getAttribute("data-boot-fmt");
        renderActiveView();
      });
    });

    const copyMdBtn = document.getElementById("boot-copy-md-btn");
    if (copyMdBtn && state.memoriesHub.bootstrapResult) {
      copyMdBtn.addEventListener("click", function () {
        copyText(formatBootstrapMarkdown(state.memoriesHub.bootstrapResult), "Bootstrap Markdown");
      });
    }
    const copyJsonBtn = document.getElementById("boot-copy-json-btn");
    if (copyJsonBtn && state.memoriesHub.bootstrapResult) {
      copyJsonBtn.addEventListener("click", function () {
        copyText(JSON.stringify(state.memoriesHub.bootstrapResult, null, 2), "Bootstrap JSON");
      });
    }

    const rFromType = document.getElementById("rel-from-type");
    if (rFromType) rFromType.addEventListener("change", function () { state.memoriesHub.relationDraft.from_type = this.value; });
    const rFromSlug = document.getElementById("rel-from-slug");
    if (rFromSlug) rFromSlug.addEventListener("input", function () { state.memoriesHub.relationDraft.from_slug = this.value; });
    const rToType = document.getElementById("rel-to-type");
    if (rToType) rToType.addEventListener("change", function () { state.memoriesHub.relationDraft.to_type = this.value; });
    const rToSlug = document.getElementById("rel-to-slug");
    if (rToSlug) rToSlug.addEventListener("input", function () { state.memoriesHub.relationDraft.to_slug = this.value; });
    const rVerb = document.getElementById("rel-verb");
    if (rVerb) rVerb.addEventListener("input", function () { state.memoriesHub.relationDraft.relation = this.value; });
    const rWeight = document.getElementById("rel-weight");
    if (rWeight) rWeight.addEventListener("input", function () { state.memoriesHub.relationDraft.weight = Number(this.value); });
    const rNote = document.getElementById("rel-note");
    if (rNote) rNote.addEventListener("input", function () { state.memoriesHub.relationDraft.note = this.value; });

    const relCreateBtn = document.getElementById("rel-create-btn");
    if (relCreateBtn) relCreateBtn.addEventListener("click", createGraphRelation);

    const relFilter = document.getElementById("rel-filter-input");
    if (relFilter) {
      relFilter.addEventListener("input", function () {
        state.filters.relationQuery = this.value;
        renderActiveView();
        const el = document.getElementById("rel-filter-input");
        if (el) {
          el.focus();
          el.setSelectionRange(el.value.length, el.value.length);
        }
      });
    }

    document.querySelectorAll("[data-delete-relation]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const id = btn.getAttribute("data-delete-relation");
        confirmAction(
          "Delete Graph Relation",
          "Remove this SurrealDB graph edge?",
          "Delete Relation",
          async function () {
            await apiFetch("/api/v1/relations/" + encodeURIComponent(id), { method: "DELETE" });
            showToast("Deleted graph relation", "pass");
            await refreshCurrentView();
          }
        );
      });
    });
  }

  async function runSemanticDiscover() {
    const query = state.memoriesHub.discoverQuery.trim();
    if (!query) {
      showToast("Enter a query for semantic discovery", "warn");
      return;
    }
    const btn = document.getElementById("discover-run-btn");
    if (btn) btn.disabled = true;
    try {
      const res = await apiFetch("/api/v1/discover", {
        method: "POST",
        body: {
          query: query,
          types: state.memoriesHub.discoverTypes,
          limit: Number(state.memoriesHub.discoverLimit) || 10
        }
      });
      state.memoriesHub.discoverResult = res;
      renderActiveView();
    } catch (err) {
      showToast("Discovery failed: " + err.message, "fail");
      if (btn) btn.disabled = false;
    }
  }

  async function runMemorySearch() {
    const query = state.filters.memoryQuery.trim();
    const kind = state.filters.memoryKind === "all" ? "" : state.filters.memoryKind;
    const scope = state.filters.memoryScope === "all" ? "" : state.filters.memoryScope;
    const btn = document.getElementById("memory-search-btn");
    if (btn) btn.disabled = true;
    try {
      const res = await apiFetch("/api/v1/memories/search", {
        method: "POST",
        body: {
          query: query,
          kind: kind,
          scope: scope,
          limit: 25
        }
      });
      const list = unwrapList(res, ["memories", "hits", "results", "items"]);
      if (res && Array.isArray(res.hits) && Array.isArray(res.memories)) {
        const scoreBySlug = new Map();
        res.hits.forEach(function (h) {
          if (h && h.slug !== undefined && h.score !== undefined) {
            scoreBySlug.set(h.slug, h.score);
          }
        });
        list.forEach(function (m) {
          if (m && m.score === undefined && scoreBySlug.has(m.slug)) {
            m.score = scoreBySlug.get(m.slug);
          }
        });
      }
      state.filters.memorySearchResults = list;
      renderActiveView();
    } catch (err) {
      showToast("Memory search failed: " + err.message, "fail");
      if (btn) btn.disabled = false;
    }
  }

  async function runBootstrapBundle() {
    const hub = state.memoriesHub;
    const projectPath = (hub.bootstrapProjectPath || state.projectDir || ".").trim();
    const task = (hub.bootstrapTask || "").trim();
    const roleSlug = (hub.bootstrapRoleSlug || "").trim();
    const limit = Number(hub.bootstrapLimit) || 10;

    const btn = document.getElementById("boot-run-btn");
    if (btn) btn.disabled = true;
    try {
      const res = await apiFetch("/api/v1/bootstrap", {
        method: "POST",
        body: {
          project_path: projectPath,
          task: task,
          role_slug: roleSlug,
          limit: limit
        }
      });
      state.memoriesHub.bootstrapResult = res;
      renderActiveView();
      showToast("Generated blank-agent bootstrap bundle", "pass");
    } catch (err) {
      showToast("Bootstrap failed: " + err.message, "fail");
      if (btn) btn.disabled = false;
    }
  }

  async function createGraphRelation() {
    const d = state.memoriesHub.relationDraft;
    const payload = {
      from_type: d.from_type || "memory",
      from_slug: String(d.from_slug || "").trim(),
      relation: String(d.relation || "applies_to").trim(),
      to_type: d.to_type || "role",
      to_slug: String(d.to_slug || "").trim(),
      weight: Number.isFinite(Number(d.weight)) ? Number(d.weight) : 1.0,
      note: String(d.note || "").trim()
    };
    if (!payload.from_slug || !payload.to_slug || !payload.relation) {
      showToast("From slug, relation, and to slug are required", "warn");
      return;
    }
    const btn = document.getElementById("rel-create-btn");
    if (btn) btn.disabled = true;
    try {
      await apiFetch("/api/v1/relations", { method: "POST", body: payload });
      state.memoriesHub.relationDraft.from_slug = "";
      state.memoriesHub.relationDraft.to_slug = "";
      state.memoriesHub.relationDraft.note = "";
      showToast("Created graph relation", "pass");
      await refreshCurrentView();
    } catch (err) {
      showToast("Failed to create relation: " + err.message, "fail");
      if (btn) btn.disabled = false;
    }
  }

  function openMemoryDialog(existing) {
    const isEdit = Boolean(existing);
    const m = existing || {
      slug: "",
      title: "",
      content: "",
      summary: "",
      kind: "fact",
      scope: "project",
      project_path: state.projectDir || "",
      role_slug: "",
      agent_id: "",
      tags: [],
      metadata: {},
      importance: 0.7,
      confidence: 0.9,
      shareable: true,
      expires_at: ""
    };

    const roleOpts = ['<option value="">None</option>'].concat(
      state.roles.map(function (r) {
        const sel = r.slug === m.role_slug ? " selected" : "";
        return '<option value="' + escapeHtml(r.slug) + '"' + sel + ">" + escapeHtml((r.name || r.slug) + " (" + r.slug + ")") + "</option>";
      })
    ).join("");

    const expiresStr = m.expires_at ? String(m.expires_at) : "";

    const body =
      '<form id="memory-form" style="display:flex;flex-direction:column;gap:14px;">' +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="mem-title">Title *</label>' +
            '<input id="mem-title" class="m3-input" placeholder="e.g. SurrealDB v3 CGO Link Flags" value="' + escapeHtml(m.title || "") + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="mem-slug">Slug *</label>' +
            '<input id="mem-slug" class="m3-input mono" ' + (isEdit ? "readonly" : "") + ' placeholder="surrealdb-cgo-link-flags" value="' + escapeHtml(m.slug || "") + '">' +
          "</div>" +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="mem-kind">Kind *</label>' +
            '<select id="mem-kind" class="m3-select">' +
              MEMORY_KINDS.map(function (k) {
                return '<option value="' + k + '"' + (m.kind === k ? " selected" : "") + ">" + k + "</option>";
              }).join("") +
            "</select>" +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="mem-scope">Scope *</label>' +
            '<select id="mem-scope" class="m3-select">' +
              MEMORY_SCOPES.map(function (sc) {
                return '<option value="' + sc + '"' + (m.scope === sc ? " selected" : "") + ">" + sc + "</option>";
              }).join("") +
            "</select>" +
          "</div>" +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="mem-project-path">Project Path</label>' +
            '<input id="mem-project-path" class="m3-input mono" placeholder="/path/to/repo" value="' + escapeHtml(m.project_path || "") + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="mem-role-slug">Role Slug (optional)</label>' +
            '<select id="mem-role-slug" class="m3-select">' + roleOpts + "</select>" +
          "</div>" +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="mem-importance">Importance (0.0 - 1.0)</label>' +
            '<input id="mem-importance" type="number" step="0.05" min="0" max="1" class="m3-input mono" value="' + escapeHtml(m.importance !== undefined ? m.importance : 0.7) + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="mem-confidence">Confidence (0.0 - 1.0)</label>' +
            '<input id="mem-confidence" type="number" step="0.05" min="0" max="1" class="m3-input mono" value="' + escapeHtml(m.confidence !== undefined ? m.confidence : 0.9) + '">' +
          "</div>" +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="mem-agent-id">Agent ID (optional)</label>' +
            '<input id="mem-agent-id" class="m3-input mono" placeholder="claude-code / v2-ui" value="' + escapeHtml(m.agent_id || "") + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="mem-expires-at">Expires At (RFC3339, optional)</label>' +
            '<input id="mem-expires-at" class="m3-input mono" placeholder="2026-12-31T23:59:59Z" value="' + escapeHtml(expiresStr) + '">' +
          "</div>" +
        "</div>" +
        '<div class="field-group">' +
          '<label class="field-label" for="mem-summary">Summary (optional)</label>' +
          '<input id="mem-summary" class="m3-input" placeholder="One-line recall summary" value="' + escapeHtml(m.summary || "") + '">' +
        "</div>" +
        '<div class="field-group">' +
          '<label class="field-label" for="mem-content">Memory Content *</label>' +
          '<textarea id="mem-content" class="m3-textarea" style="min-height:120px;" placeholder="Detailed knowledge, convention, gotcha, or architecture decision...">' + escapeHtml(m.content || "") + "</textarea>" +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="mem-tags">Tags (comma-separated)</label>' +
            '<input id="mem-tags" class="m3-input" placeholder="surrealdb, security, build" value="' + escapeHtml((m.tags || []).join(", ")) + '">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="mem-metadata">Metadata (KEY=VALUE per line)</label>' +
            '<textarea id="mem-metadata" class="m3-textarea mono" style="min-height:68px;" placeholder="source=review&#10;ticket=MCP-42">' + escapeHtml(mapToLines(m.metadata)) + "</textarea>" +
          "</div>" +
        "</div>" +
        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Shareable with Network Peers</div>' +
            '<div style="font-size:11.5px;color:var(--text-muted);">Allow this memory to be included in shared catalogue bundles.</div>' +
          "</div>" +
          '<label class="m3-switch"><input id="mem-shareable" type="checkbox"' + (m.shareable !== false ? " checked" : "") + '><span class="m3-switch-track"></span></label>' +
        "</div>" +
      "</form>";

    const footer =
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Cancel</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="mem-save-btn">' + (isEdit ? "Save Memory" : "Store Memory") + "</button>";

    const root = openModal(isEdit ? "Edit Memory" : "Store Agent Memory", body, footer, { wide: true });
    const titleEl = root.querySelector("#mem-title");
    const slugEl = root.querySelector("#mem-slug");

    if (!isEdit) {
      titleEl.addEventListener("input", function () {
        if (!slugEl.dataset.touched) slugEl.value = normalizeSlug(titleEl.value);
      });
      slugEl.addEventListener("input", function () {
        slugEl.dataset.touched = "1";
      });
    }

    root.querySelector("#mem-save-btn").addEventListener("click", async function () {
      const btn = this;
      const expVal = root.querySelector("#mem-expires-at").value.trim();
      const payload = {
        slug: normalizeSlug(slugEl.value || titleEl.value),
        title: titleEl.value.trim(),
        content: root.querySelector("#mem-content").value.trim(),
        summary: root.querySelector("#mem-summary").value.trim(),
        kind: root.querySelector("#mem-kind").value,
        scope: root.querySelector("#mem-scope").value,
        project_path: root.querySelector("#mem-project-path").value.trim(),
        role_slug: root.querySelector("#mem-role-slug").value,
        agent_id: root.querySelector("#mem-agent-id").value.trim(),
        tags: parseListInput(root.querySelector("#mem-tags").value),
        metadata: parseKeyValueLines(root.querySelector("#mem-metadata").value),
        importance: Number(root.querySelector("#mem-importance").value),
        confidence: Number(root.querySelector("#mem-confidence").value),
        shareable: root.querySelector("#mem-shareable").checked
      };
      if (expVal) payload.expires_at = expVal;

      if (!payload.title || !payload.slug || !payload.content) {
        showToast("Title, slug, and content are required", "warn");
        return;
      }

      btn.disabled = true;
      try {
        if (isEdit) {
          await apiFetch("/api/v1/memories/" + encodeURIComponent(m.slug), { method: "PUT", body: payload });
          showToast('Updated memory "' + payload.slug + '"', "pass");
        } else {
          await apiFetch("/api/v1/memories", { method: "POST", body: payload });
          showToast('Stored memory "' + payload.slug + '"', "pass");
        }
        closeModal();
        await refreshCurrentView();
      } catch (err) {
        showToast(err.message, "fail");
        btn.disabled = false;
      }
    });
  }

  // =========================================================================
  // View 6: Agent Harnesses & Installations
  // =========================================================================

  function renderHarnessesView() {
    const harnesses = state.harnesses.length ? state.harnesses : FALLBACK_HARNESSES;

    const cards = harnesses.map(function (h) {
      const fmt = String(h.config_format || "json").toUpperCase();
      const markers = (Array.isArray(h.project_markers) ? h.project_markers : []).map(function (m) {
        return '<span class="m3-badge badge-subtle mono">' + escapeHtml(m) + "</span>";
      }).join("");

      return (
        '<article class="item-card glass-surface">' +
          '<div class="card-head">' +
            '<div style="min-width:0;">' +
              '<h3 class="card-title">' + escapeHtml(h.name) + "</h3>" +
              '<div class="card-slug">' + escapeHtml(h.id) + " &middot; " + escapeHtml(h.vendor || "") + "</div>" +
            "</div>" +
            '<span class="m3-badge ' + (fmt === "TOML" ? "badge-tertiary" : "badge-primary") + '">' + escapeHtml(fmt) + "</span>" +
          "</div>" +
          '<div class="tags-row">' +
            '<span class="m3-badge ' + (h.detected_global ? "badge-pass" : "badge-subtle") + '">' + (h.detected_global ? "Global Detected" : "Global Idle") + "</span>" +
            (h.supports_project
              ? '<span class="m3-badge ' + (h.detected_project ? "badge-pass" : "badge-subtle") + '">' + (h.detected_project ? "Project Detected" : "Project Idle") + "</span>"
              : '<span class="m3-badge badge-subtle">Global Only</span>') +
            (!h.supports_skills ? '<span class="m3-badge badge-warn">MCP Only</span>' : "") +
          "</div>" +
          '<div style="font-size:11.5px;color:var(--text-secondary);display:flex;flex-direction:column;gap:4px;">' +
            '<div><strong>Global MCP:</strong> <code class="mono">' + escapeHtml(h.global_mcp_path || "N/A") + "</code></div>" +
            '<div><strong>Project MCP:</strong> <code class="mono">' + escapeHtml(h.project_mcp_path || "N/A") + "</code></div>" +
            '<div><strong>Global Skills:</strong> <code class="mono">' + escapeHtml(h.global_skills_dir || "N/A") + "</code></div>" +
            '<div><strong>Project Skills:</strong> <code class="mono">' + escapeHtml(h.project_skills_dir || "N/A") + "</code></div>" +
          "</div>" +
          (markers ? '<div class="tags-row">' + markers + "</div>" : "") +
          '<div class="card-actions">' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-scan-harness="' + escapeHtml(h.id) + '">Scan &amp; Import</button>' +
          "</div>" +
        "</article>"
      );
    }).join("");

    const installRows = state.installations.map(function (inst, idx) {
      return (
        "<tr>" +
          '<td><span class="m3-badge ' + (inst.item_type === "mcp" ? "badge-primary" : "badge-secondary") + '">' + escapeHtml(String(inst.item_type || "").toUpperCase()) + '</span> <strong class="mono">' + escapeHtml(inst.item_slug) + "</strong></td>" +
          "<td>" + escapeHtml(inst.harness_id) + "</td>" +
          '<td><span class="m3-badge badge-subtle">' + escapeHtml(inst.scope) + "</span></td>" +
          '<td class="mono" style="font-size:11.5px;">' + escapeHtml(inst.target_path || "") + "</td>" +
          '<td style="font-size:12px;color:var(--text-muted);">' + escapeHtml(formatTime(inst.updated_at)) + "</td>" +
          '<td><button type="button" class="m3-btn m3-btn-sm m3-btn-danger" data-uninstall-idx="' + idx + '">Uninstall</button></td>' +
        "</tr>"
      );
    }).join("");

    return (
      '<section class="view-header glass-surface">' +
        '<div>' +
          '<h1 class="view-title">' + escapeHtml(harnesses.length) + ' Frontier Agent Harnesses</h1>' +
          '<p class="view-subtitle">Inspect config targets, detect local installations, reverse-import existing servers/skills, and manage deployments.</p>' +
        "</div>" +
        '<div style="display:flex;gap:8px;flex-wrap:wrap;">' +
          '<button type="button" class="m3-btn m3-btn-outlined" id="harnesses-set-proj-btn">Set Project Path</button>' +
          '<button type="button" class="m3-btn m3-btn-filled" id="harnesses-scan-all-btn">Scan &amp; Import All Detected</button>' +
        "</div>" +
      "</section>" +

      '<section class="cards-grid">' + cards + "</section>" +

      '<section class="panel glass-surface">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:12px;">' +
          '<h2 style="margin:0;font-size:17px;font-weight:800;">Tracked Installations (' + escapeHtml(state.installations.length) + ")</h2>" +
        "</div>" +
        (state.installations.length
          ? '<div class="table-wrap"><table class="m3-table"><thead><tr><th>Item</th><th>Harness</th><th>Scope</th><th>Target Path</th><th>Updated</th><th>Action</th></tr></thead><tbody>' + installRows + "</tbody></table></div>"
          : '<p style="margin:0;color:var(--text-secondary);font-size:13px;">No deployments recorded yet. Deploy an MCP server or skill from the catalogue.</p>') +
      "</section>"
    );
  }

  function bindHarnessesEvents() {
    const projBtn = document.getElementById("harnesses-set-proj-btn");
    if (projBtn) projBtn.addEventListener("click", openProjectDirModal);

    const scanAllBtn = document.getElementById("harnesses-scan-all-btn");
    if (scanAllBtn) {
      scanAllBtn.addEventListener("click", function () {
        runHarnessScan(null);
      });
    }

    document.querySelectorAll("[data-scan-harness]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        runHarnessScan(btn.getAttribute("data-scan-harness"));
      });
    });

    document.querySelectorAll("[data-uninstall-idx]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const idx = Number(btn.getAttribute("data-uninstall-idx"));
        const inst = state.installations[idx];
        if (!inst) return;
        confirmAction(
          "Uninstall Deployment",
          'Remove "' + inst.item_slug + '" (' + inst.item_type + ") from " + inst.harness_id + " (" + inst.scope + ")?",
          "Uninstall",
          async function () {
            const ep = inst.item_type === "mcp"
              ? "/api/v1/mcps/" + encodeURIComponent(inst.item_slug) + "/remove"
              : "/api/v1/skills/" + encodeURIComponent(inst.item_slug) + "/remove";
            await apiFetch(ep, {
              method: "POST",
              body: {
                targets: [inst.harness_id],
                scope: inst.scope,
                project_dir: inst.project_path || state.projectDir
              }
            });
            showToast('Uninstalled "' + inst.item_slug + '" from ' + inst.harness_id, "pass");
            await refreshCurrentView();
          }
        );
      });
    });
  }

  async function runHarnessScan(harnessID) {
    const h = harnessID ? state.harnesses.find(function (x) { return x.id === harnessID; }) : null;
    const defaultScope = h && !h.detected_global && h.detected_project ? "project" : "global";

    const body =
      '<div style="display:flex;flex-direction:column;gap:12px;">' +
        '<p style="margin:0;color:var(--text-secondary);font-size:13px;">Scan ' + (harnessID ? '<strong>' + escapeHtml(harnessID) + "</strong>" : "all detected harnesses") + " and import discovered MCP servers and skills into your local MCP PITA catalogue (imported skills are automatically security-scanned).</p>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="scan-scope">Scope</label>' +
            '<select id="scan-scope" class="m3-select">' +
              '<option value="global"' + (defaultScope === "global" ? " selected" : "") + ">Global (Home Directory)</option>" +
              (h && !h.supports_project ? "" : '<option value="project"' + (defaultScope === "project" ? " selected" : "") + ">Project Local</option>") +
            "</select>" +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="scan-proj-dir">Project Directory</label>' +
            '<input id="scan-proj-dir" class="m3-input mono" value="' + escapeHtml(state.projectDir || ".") + '">' +
          "</div>" +
        "</div>" +
        '<div id="scan-output-box" style="display:none;"></div>' +
      "</div>";

    const root = openModal(
      harnessID ? "Scan & Import — " + (h ? h.name : harnessID) : "Scan All Detected Harnesses",
      body,
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="run-scan-btn">Run Scan &amp; Import</button>'
    );

    root.querySelector("#run-scan-btn").addEventListener("click", async function () {
      const btn = this;
      btn.disabled = true;
      const scope = root.querySelector("#scan-scope").value;
      const proj = root.querySelector("#scan-proj-dir").value.trim();
      try {
        const payload = { scope: scope, project_dir: proj, import: true };
        if (harnessID) {
          payload.harness_id = harnessID;
          payload.targets = [harnessID];
        } else {
          payload.targets = ["auto"];
        }
        const res = await apiFetch("/api/v1/harnesses/scan", { method: "POST", body: payload });
        const mcps = unwrapList(res, ["mcps", "imported_mcps"]);
        const skills = unwrapList(res, ["skills", "imported_skills"]);
        const mcpCount = res.mcps_imported !== undefined ? res.mcps_imported : mcps.length;
        const skillCount = res.skills_imported !== undefined ? res.skills_imported : skills.length;

        const out = root.querySelector("#scan-output-box");
        out.style.display = "block";
        out.innerHTML =
          '<div class="finding-card">' +
            '<strong>Scan Complete</strong>' +
            '<div class="tags-row">' +
              '<span class="m3-badge badge-primary">MCPs Imported: ' + escapeHtml(mcpCount) + "</span>" +
              '<span class="m3-badge badge-secondary">Skills Imported: ' + escapeHtml(skillCount) + "</span>" +
            "</div>" +
            (res.message ? '<div style="font-size:12.5px;color:var(--text-secondary);">' + escapeHtml(res.message) + "</div>" : "") +
          "</div>";

        showToast("Imported " + mcpCount + " MCP(s) and " + skillCount + " skill(s)", "pass");
        await refreshCurrentView();
      } catch (err) {
        showToast(err.message, "fail");
      } finally {
        btn.disabled = false;
      }
    });
  }

  // =========================================================================
  // View 7: Orca Workspaces
  // =========================================================================

  function mapWorkspaceAgentToHarness(agent) {
    const a = String(agent || "").trim().toLowerCase();
    if (!a) return "";
    const aliases = {
      antigravity: "antigravity",
      claude: "claude-code",
      "claude-code": "claude-code",
      claude_code: "claude-code",
      codex: "codex",
      gemini: "gemini-cli",
      "gemini-cli": "gemini-cli",
      gemini_cli: "gemini-cli",
      cursor: "cursor",
      opencode: "opencode",
      "open-code": "opencode",
      windsurf: "windsurf",
      cline: "cline",
      roo: "roo-code",
      "roo-code": "roo-code",
      zed: "zed",
      vscode: "vscode-copilot",
      "vscode-copilot": "vscode-copilot",
      copilot: "vscode-copilot",
      orca: "orca"
    };
    return aliases[a] || a;
  }

  function renderOrcaView() {
    const d = state.orca.discovery || {};
    const f = state.orca.filters;
    const projects = Array.isArray(d.projects) ? d.projects : [];
    const workspaces = Array.isArray(d.workspaces) ? d.workspaces : [];
    const warnings = Array.isArray(d.warnings) ? d.warnings : [];
    const cliAvailable = Boolean(d.orca_cli_available);
    const discoveryMode = d.discovery_mode || (cliAvailable ? "cli+fs" : "filesystem");

    const projectCards = projects.map(function (p) {
      const repoLabel = p.owner && p.repo
        ? (p.owner + "/" + p.repo)
        : (p.remote_url || p.id || "local");
      const activeProj = f.project.trim().toLowerCase();
      const isSelected = Boolean(
        activeProj &&
        (String(p.display_name || "").toLowerCase() === activeProj || String(p.id || "").toLowerCase() === activeProj)
      );
      return (
        '<button type="button" class="orca-project-card' + (isSelected ? " active" : "") + '" data-orca-proj-pick="' + escapeHtml(p.display_name || p.id) + '">' +
          '<div style="display:flex;justify-content:space-between;align-items:flex-start;gap:8px;">' +
            '<strong style="font-size:14px;">' + escapeHtml(p.display_name || p.id) + "</strong>" +
            '<span class="m3-badge badge-primary">' + escapeHtml(p.workspace_count || 0) + " ws</span>" +
          "</div>" +
          '<div class="mono" style="font-size:11.5px;color:var(--text-secondary);word-break:break-all;">' + escapeHtml(repoLabel) + "</div>" +
          '<div class="tags-row">' +
            (p.provider ? '<span class="m3-badge badge-secondary">' + escapeHtml(p.provider) + "</span>" : "") +
            (p.kind ? '<span class="m3-badge badge-subtle">' + escapeHtml(p.kind) + "</span>" : "") +
          "</div>" +
        "</button>"
      );
    }).join("");

    const workspaceCards = workspaces.map(function (ws, idx) {
      const isLocal = Boolean(ws.is_local);
      const statusStr = String(ws.status || (ws.is_archived ? "archived" : "ready"));
      const statusCls = statusStr.toLowerCase().includes("err") || statusStr.toLowerCase().includes("fail")
        ? "badge-fail"
        : (ws.is_archived ? "badge-warn" : "badge-pass");
      const detected = Array.isArray(ws.detected_harnesses) ? ws.detected_harnesses : [];
      const mcps = Array.isArray(ws.configured_mcps) ? ws.configured_mcps : [];
      const skills = Array.isArray(ws.installed_skills) ? ws.installed_skills : [];
      const remoteTooltip = "Remote SSH workspace (" + (ws.host_id || "ssh") + ") cannot be configured directly from the local host";

      return (
        '<article class="item-card glass-surface orca-workspace-card' + (isLocal ? "" : " is-remote") + '">' +
          '<div class="card-head">' +
            '<div style="min-width:0;">' +
              '<h3 class="card-title">' + escapeHtml(ws.display_name || ws.id || ws.path) + "</h3>" +
              '<div class="card-slug">' + escapeHtml(ws.project_name || ws.project_id || "Standalone") + (ws.branch ? " &middot; " + escapeHtml(ws.branch) : "") + "</div>" +
            "</div>" +
            '<div style="display:flex;gap:6px;flex-wrap:wrap;justify-content:flex-end;">' +
              '<span class="m3-badge ' + statusCls + '">' + escapeHtml(statusStr) + "</span>" +
              '<span class="m3-badge ' + (isLocal ? "badge-pass" : "badge-warn") + '">' + (isLocal ? "Local" : ("Remote" + (ws.host_id ? " · " + escapeHtml(ws.host_id) : ""))) + "</span>" +
            "</div>" +
          "</div>" +
          '<div class="code-preview" title="' + escapeHtml(ws.path || "") + '">' + escapeHtml(ws.path || "—") + "</div>" +
          '<div class="tags-row">' +
            (ws.created_with_agent
              ? '<span class="m3-badge badge-primary">Agent: ' + escapeHtml(ws.created_with_agent) + "</span>"
              : '<span class="m3-badge badge-subtle">Agent: unspecified</span>') +
            (ws.is_main_worktree ? '<span class="m3-badge badge-secondary">Main Worktree</span>' : "") +
            (ws.is_archived ? '<span class="m3-badge badge-warn">Archived</span>' : "") +
          "</div>" +
          '<div class="field-group" style="gap:4px;">' +
            '<span class="field-label" style="font-size:11px;">Detected Harnesses (' + escapeHtml(detected.length) + ")</span>" +
            '<div class="tags-row">' +
              (detected.length
                ? detected.map(function (h) { return '<span class="m3-badge badge-secondary mono">' + escapeHtml(h) + "</span>"; }).join("")
                : '<span class="m3-badge badge-subtle">None detected yet</span>') +
            "</div>" +
          "</div>" +
          '<div class="tags-row">' +
            '<span class="m3-badge ' + (mcps.length ? "badge-primary" : "badge-subtle") + '">Configured MCPs: ' + escapeHtml(mcps.length) + "</span>" +
            mcps.slice(0, 4).map(function (m) {
              return '<span class="m3-badge badge-subtle mono">mcp:' + escapeHtml(m) + "</span>";
            }).join("") +
            (mcps.length > 4 ? '<span class="m3-badge badge-subtle">+' + escapeHtml(mcps.length - 4) + " more</span>" : "") +
            '<span class="m3-badge ' + (skills.length ? "badge-pass" : "badge-subtle") + '">Installed Skills: ' + escapeHtml(skills.length) + "</span>" +
            skills.slice(0, 4).map(function (s) {
              return '<span class="m3-badge badge-subtle mono">skill:' + escapeHtml(s) + "</span>";
            }).join("") +
            (skills.length > 4 ? '<span class="m3-badge badge-subtle">+' + escapeHtml(skills.length - 4) + " more</span>" : "") +
          "</div>" +
          '<div class="card-actions">' +
            (isLocal
              ? '<button type="button" class="m3-btn m3-btn-sm m3-btn-filled" data-configure-ws="' + idx + '">Configure Workspace</button>'
              : '<span title="' + escapeHtml(remoteTooltip) + '"><button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" disabled title="' + escapeHtml(remoteTooltip) + '">Configure Workspace</button></span>') +
            (isLocal && ws.path
              ? '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-orca-set-proj="' + escapeHtml(ws.path) + '">Set Active Path</button>'
              : "") +
          "</div>" +
        "</article>"
      );
    }).join("");

    return (
      '<section class="view-header glass-surface">' +
        '<div>' +
          '<h1 class="view-title">Orca Workspaces</h1>' +
          '<p class="view-subtitle">Discover Orca projects and worktrees, inspect configured MCPs &amp; skills, and provision validated toolkits into <code class="mono">.orca/mcp.json</code> + workspace agent harnesses.</p>' +
        "</div>" +
        '<div style="display:flex;gap:8px;flex-wrap:wrap;">' +
          '<button type="button" class="m3-btn m3-btn-filled" id="orca-refresh-btn">Refresh</button>' +
        "</div>" +
      "</section>" +

      (state.orca.error
        ? '<section class="finding-card" style="border-color:var(--fail-border);"><strong style="color:var(--fail-fg);">Orca Discovery Error</strong><span style="font-size:12.5px;color:var(--text-secondary);">' + escapeHtml(state.orca.error) + "</span></section>"
        : "") +

      '<section class="stats-grid stats-grid-6">' +
        '<div class="stat-card glass-surface"><span class="stat-label">Orca CLI</span><span class="stat-value" style="font-size:20px;color:' + (cliAvailable ? "var(--pass-fg)" : "var(--warn-fg)") + ';">' + (cliAvailable ? "Available" : "Filesystem Only") + '</span><span class="stat-foot mono" title="' + escapeHtml(d.orca_cli_path || "") + '">' + escapeHtml(d.orca_cli_path || "CLI binary not detected") + "</span></div>" +
        '<div class="stat-card glass-surface"><span class="stat-label">Discovery Mode</span><span class="stat-value" style="font-size:20px;color:var(--m3-secondary);">' + escapeHtml(discoveryMode) + '</span><span class="stat-foot">' + (d.discovered_at ? escapeHtml(formatTime(d.discovered_at)) : "Live runtime") + "</span></div>" +
        '<div class="stat-card glass-surface"><span class="stat-label">Projects</span><span class="stat-value" style="color:var(--m3-primary);">' + escapeHtml(projects.length) + '</span><span class="stat-foot">Tracked Orca repos</span></div>' +
        '<div class="stat-card glass-surface"><span class="stat-label">Workspaces</span><span class="stat-value">' + escapeHtml(workspaces.length) + '</span><span class="stat-foot">Local &amp; remote worktrees</span></div>' +
        '<div class="stat-card glass-surface"><span class="stat-label">Host MCPs</span><span class="stat-value" style="color:var(--m3-tertiary);">' + escapeHtml(d.host_mcp_count || 0) + '</span><span class="stat-foot">Host Orca runtime</span></div>' +
        '<div class="stat-card glass-surface"><span class="stat-label">Installed Skills</span><span class="stat-value" style="color:var(--pass-fg);">' + escapeHtml(d.installed_skill_count || 0) + '</span><span class="stat-foot">Shared <code class="mono">.agents/skills</code></span></div>' +
      "</section>" +

      (warnings.length
        ? '<section class="panel glass-surface" style="border-color:var(--warn-border);"><strong style="font-size:13px;color:var(--warn-fg);">Discovery Warnings</strong><ul style="margin:6px 0 0;padding-left:18px;font-size:12.5px;color:var(--text-secondary);">' +
            warnings.map(function (w) { return "<li>" + escapeHtml(w) + "</li>"; }).join("") +
          "</ul></section>"
        : "") +

      '<section class="panel glass-surface filter-bar">' +
        '<div class="orca-filter-controls" style="flex:1;min-width:260px;">' +
          '<div class="search-box" style="max-width:340px;">' +
            '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>' +
            '<input type="search" id="orca-project-filter" class="m3-input" placeholder="Filter by project name or ID..." value="' + escapeHtml(f.project) + '">' +
          "</div>" +
          '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" id="orca-filter-apply-btn">Filter</button>' +
          (f.project ? '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="orca-filter-clear-btn">Clear</button>' : "") +
        "</div>" +
        '<div class="orca-filter-controls">' +
          '<label class="orca-toggle-chip">' +
            '<span>Local Only</span>' +
            '<span class="m3-switch"><input id="orca-local-only" type="checkbox"' + (f.localOnly ? " checked" : "") + '><span class="m3-switch-track"></span></span>' +
          "</label>" +
          '<label class="orca-toggle-chip">' +
            '<span>Include Archived</span>' +
            '<span class="m3-switch"><input id="orca-include-archived" type="checkbox"' + (f.includeArchived ? " checked" : "") + '><span class="m3-switch-track"></span></span>' +
          "</label>" +
        "</div>" +
      "</section>" +

      '<section class="panel glass-surface" style="display:flex;flex-direction:column;gap:12px;">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
          '<h2 style="margin:0;font-size:16px;font-weight:800;">Projects (' + escapeHtml(projects.length) + ")</h2>" +
          '<span style="font-size:12px;color:var(--text-muted);">Click a project card to filter workspaces</span>' +
        "</div>" +
        (projectCards
          ? '<div class="orca-projects-strip">' + projectCards + "</div>"
          : '<p style="margin:0;color:var(--text-secondary);font-size:13px;">No Orca projects discovered for the current filters.</p>') +
      "</section>" +

      '<section style="display:flex;flex-direction:column;gap:12px;">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;padding:0 4px;">' +
          '<h2 style="margin:0;font-size:17px;font-weight:800;">Workspaces (' + escapeHtml(workspaces.length) + ")</h2>" +
        "</div>" +
        (workspaceCards
          ? '<div class="cards-grid">' + workspaceCards + "</div>"
          : '<div class="empty-state glass-surface"><strong>No Orca workspaces found</strong><span>Ensure Orca workspaces exist under <code class="mono">~/orca/workspaces</code> or adjust Local Only / Include Archived filters.</span></div>') +
      "</section>"
    );
  }

  function bindOrcaEvents() {
    async function reloadOrca() {
      try {
        await loadOrcaDiscovery();
      } catch (err) {
        showToast(err.message, "fail");
      }
      renderActiveView();
    }

    const refreshBtn = document.getElementById("orca-refresh-btn");
    if (refreshBtn) refreshBtn.addEventListener("click", reloadOrca);

    const projInput = document.getElementById("orca-project-filter");
    if (projInput) {
      projInput.addEventListener("input", function () {
        state.orca.filters.project = this.value;
      });
      projInput.addEventListener("keydown", function (ev) {
        if (ev.key === "Enter") {
          ev.preventDefault();
          reloadOrca();
        }
      });
    }

    const applyBtn = document.getElementById("orca-filter-apply-btn");
    if (applyBtn) applyBtn.addEventListener("click", reloadOrca);

    const clearBtn = document.getElementById("orca-filter-clear-btn");
    if (clearBtn) {
      clearBtn.addEventListener("click", function () {
        state.orca.filters.project = "";
        reloadOrca();
      });
    }

    const localToggle = document.getElementById("orca-local-only");
    if (localToggle) {
      localToggle.addEventListener("change", function () {
        state.orca.filters.localOnly = Boolean(this.checked);
        reloadOrca();
      });
    }

    const archToggle = document.getElementById("orca-include-archived");
    if (archToggle) {
      archToggle.addEventListener("change", function () {
        state.orca.filters.includeArchived = Boolean(this.checked);
        reloadOrca();
      });
    }

    document.querySelectorAll("[data-orca-proj-pick]").forEach(function (card) {
      card.addEventListener("click", function () {
        const picked = card.getAttribute("data-orca-proj-pick") || "";
        state.orca.filters.project =
          state.orca.filters.project.trim().toLowerCase() === picked.toLowerCase() ? "" : picked;
        reloadOrca();
      });
    });

    const workspaces = (state.orca.discovery && Array.isArray(state.orca.discovery.workspaces))
      ? state.orca.discovery.workspaces
      : [];

    document.querySelectorAll("[data-configure-ws]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const idx = Number(btn.getAttribute("data-configure-ws"));
        const ws = workspaces[idx];
        if (ws) openConfigureWorkspaceDialog(ws);
      });
    });

    document.querySelectorAll("[data-orca-set-proj]").forEach(function (btn) {
      btn.addEventListener("click", async function () {
        const path = btn.getAttribute("data-orca-set-proj");
        if (!path) return;
        state.projectDir = path;
        localStorage.setItem("mcp-pita-project-dir", path);
        updateTopBar();
        showToast("Active project path set to " + path, "pass");
      });
    });
  }

  function renderOrcaConfigureResultsHtml(res) {
    const targetHarnesses = Array.isArray(res && res.target_harnesses) ? res.target_harnesses : [];
    const mcpResults = Array.isArray(res && res.mcp_results) ? res.mcp_results : [];
    const skillResults = Array.isArray(res && res.skill_results) ? res.skill_results : [];
    const blockedSkills = Array.isArray(res && res.blocked_skills) ? res.blocked_skills : [];
    const errors = Array.isArray(res && res.errors) ? res.errors : [];

    function renderApplyRows(list, emptyMsg) {
      if (!list.length) {
        return '<p style="margin:0;font-size:12px;color:var(--text-muted);">' + escapeHtml(emptyMsg) + "</p>";
      }
      return list.map(function (r) {
        const isErr = Boolean(r.error) || r.action === "error";
        const badgeCls = isErr ? "badge-fail" : (r.action === "removed" ? "badge-warn" : "badge-pass");
        return (
          '<div class="audit-row">' +
            '<div style="min-width:0;">' +
              '<strong>' + escapeHtml(r.harness_name || r.harness_id) + '</strong> ' +
              '<span class="m3-badge ' + badgeCls + '">' + escapeHtml(r.action || "applied") + "</span>" +
              (r.target_path ? '<div class="mono" style="font-size:11px;color:var(--text-muted);margin-top:2px;word-break:break-all;">' + escapeHtml(r.target_path) + "</div>" : "") +
              (r.error ? '<div style="font-size:11.5px;color:var(--fail-fg);margin-top:2px;">' + escapeHtml(r.error) + "</div>" : "") +
            "</div>" +
          "</div>"
        );
      }).join("");
    }

    return (
      '<div style="display:flex;flex-direction:column;gap:12px;padding-top:8px;border-top:1px solid var(--glass-border);">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
          '<strong style="font-size:14px;">Workspace Configuration Applied</strong>' +
          '<div class="tags-row">' +
            targetHarnesses.map(function (h) {
              return '<span class="m3-badge badge-primary mono">' + escapeHtml(h) + "</span>";
            }).join("") +
          "</div>" +
        "</div>" +
        '<div class="dual-scan-grid">' +
          '<div class="scanner-card">' +
            '<strong style="font-size:13px;">MCP Results (' + escapeHtml(mcpResults.length) + ")</strong>" +
            '<div class="audit-list">' + renderApplyRows(mcpResults, "No MCP changes executed.") + "</div>" +
          "</div>" +
          '<div class="scanner-card">' +
            '<strong style="font-size:13px;">Skill Results (' + escapeHtml(skillResults.length) + ")</strong>" +
            '<div class="audit-list">' + renderApplyRows(skillResults, "No skill changes executed.") + "</div>" +
          "</div>" +
        "</div>" +
        (blockedSkills.length
          ? '<div class="field-group">' +
              '<span class="field-label" style="color:var(--fail-fg);">Blocked Skills (' + escapeHtml(blockedSkills.length) + ")</span>" +
              blockedSkills.map(function (b) {
                return (
                  '<div class="finding-card" style="border-color:var(--fail-border);">' +
                    '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
                      '<strong class="mono">' + escapeHtml(b.slug) + "</strong>" +
                      '<span class="m3-badge badge-fail">' + escapeHtml(String(b.status || "fail").toUpperCase()) + " &middot; Risk " + escapeHtml(b.risk_score || 0) + "/100</span>" +
                    "</div>" +
                    '<div style="font-size:12px;color:var(--text-secondary);">' + escapeHtml(b.reason || "Blocked because security validation status is FAIL") + "</div>" +
                  "</div>"
                );
              }).join("") +
            "</div>"
          : "") +
        (errors.length
          ? '<div class="finding-card" style="border-color:var(--fail-border);"><strong style="color:var(--fail-fg);">Errors</strong><pre class="pre-code">' + escapeHtml(errors.join("\n")) + "</pre></div>"
          : "") +
      "</div>"
    );
  }

  function openConfigureWorkspaceDialog(ws) {
    const harnesses = (state.harnesses.length ? state.harnesses : FALLBACK_HARNESSES).filter(function (h) {
      return h.supports_project;
    });
    const detectedSet = new Set(Array.isArray(ws.detected_harnesses) ? ws.detected_harnesses : []);
    const installedMCPs = Array.isArray(ws.configured_mcps) ? ws.configured_mcps : [];
    const installedSkills = Array.isArray(ws.installed_skills) ? ws.installed_skills : [];
    const installedMCPSet = new Set(installedMCPs);
    const installedSkillSet = new Set(installedSkills);
    const agentHarnessID = mapWorkspaceAgentToHarness(ws.created_with_agent);

    const harnessCheckboxes = harnesses.map(function (h) {
      const preChecked = h.id === "orca" || detectedSet.has(h.id) || (agentHarnessID && h.id === agentHarnessID);
      const isAgentMatch = Boolean(agentHarnessID && h.id === agentHarnessID);
      return (
        '<label class="harness-check-item">' +
          '<input type="checkbox" name="orca-cfg-harness" value="' + escapeHtml(h.id) + '"' + (preChecked ? " checked" : "") + (isAgentMatch ? ' data-ws-agent-harness="1"' : "") + ">" +
          '<div style="min-width:0;flex:1;">' +
            '<div style="font-size:13px;font-weight:700;display:flex;align-items:center;gap:6px;flex-wrap:wrap;">' +
              "<span>" + escapeHtml(h.name) + "</span>" +
              (h.id === "orca" ? '<span class="m3-badge badge-primary">Orca</span>' : "") +
              (isAgentMatch ? '<span class="m3-badge badge-secondary">Workspace Agent</span>' : "") +
              (detectedSet.has(h.id) ? '<span class="m3-badge badge-pass">Detected</span>' : "") +
            "</div>" +
            '<div style="font-size:11px;color:var(--text-muted);" class="mono">' + escapeHtml(h.project_mcp_path || h.id) + "</div>" +
          "</div>" +
        "</label>"
      );
    }).join("");

    const mcpRows = state.mcps.length
      ? state.mcps.map(function (m) {
          const valid = Boolean(m.validated);
          const alreadyInstalled = installedMCPSet.has(m.slug);
          return (
            '<label class="checklist-row' + (valid ? "" : " is-disabled") + '">' +
              '<div style="display:flex;align-items:center;gap:9px;min-width:0;">' +
                '<input type="checkbox" name="orca-cfg-mcp" value="' + escapeHtml(m.slug) + '"' + (valid ? "" : " disabled") + ">" +
                '<div style="min-width:0;">' +
                  '<div style="font-size:13px;font-weight:700;">' + escapeHtml(m.name || m.slug) + ' <span class="card-slug">' + escapeHtml(m.slug) + "</span></div>" +
                  '<div style="font-size:11px;color:var(--text-muted);">' + escapeHtml(String(m.transport || "stdio").toUpperCase()) + "</div>" +
                "</div>" +
              "</div>" +
              '<div style="display:flex;gap:5px;flex-wrap:wrap;">' +
                (alreadyInstalled ? '<span class="m3-badge badge-primary">Installed</span>' : "") +
                '<span class="m3-badge ' + (valid ? "badge-pass" : "badge-warn") + '">' + (valid ? "Validated" : "Unvalidated") + "</span>" +
              "</div>" +
            "</label>"
          );
        }).join("")
      : '<p style="margin:0;font-size:12.5px;color:var(--text-secondary);">No MCP servers in catalogue yet.</p>';

    const skillRows = state.skills.length
      ? state.skills.map(function (s) {
          const st = String(s.validation_status || "pending").toLowerCase();
          const allowed = st === "pass" || st === "warn";
          const alreadyInstalled = installedSkillSet.has(s.slug);
          return (
            '<label class="checklist-row' + (allowed ? "" : " is-disabled") + '">' +
              '<div style="display:flex;align-items:center;gap:9px;min-width:0;">' +
                '<input type="checkbox" name="orca-cfg-skill" value="' + escapeHtml(s.slug) + '"' + (allowed ? "" : " disabled") + ">" +
                '<div style="min-width:0;">' +
                  '<div style="font-size:13px;font-weight:700;">' + escapeHtml(s.name || s.slug) + ' <span class="card-slug">' + escapeHtml(s.slug) + "</span></div>" +
                  '<div style="font-size:11px;color:var(--text-muted);">Risk ' + escapeHtml(s.risk_score || 0) + "/100</div>" +
                "</div>" +
              "</div>" +
              '<div style="display:flex;gap:5px;flex-wrap:wrap;">' +
                (alreadyInstalled ? '<span class="m3-badge badge-primary">Installed</span>' : "") +
                (allowed
                  ? '<span class="m3-badge ' + statusBadgeClass(st) + '">' + escapeHtml(st.toUpperCase()) + "</span>"
                  : '<span class="m3-badge badge-fail">BLOCKED (' + escapeHtml(st.toUpperCase()) + ")</span>") +
              "</div>" +
            "</label>"
          );
        }).join("")
      : '<p style="margin:0;font-size:12.5px;color:var(--text-secondary);">No skills in catalogue yet.</p>';

    const removeSectionHtml = (installedMCPs.length || installedSkills.length)
      ? '<div class="field-group">' +
          '<span class="field-label">Remove Already-Installed Workspace Items (Optional)</span>' +
          '<div class="form-grid-2">' +
            '<div class="checklist-scroll">' +
              (installedMCPs.length
                ? installedMCPs.map(function (slug) {
                    return (
                      '<label class="checklist-row">' +
                        '<div style="display:flex;align-items:center;gap:8px;">' +
                          '<input type="checkbox" name="orca-rm-mcp" value="' + escapeHtml(slug) + '">' +
                          '<span class="mono" style="font-size:12.5px;">' + escapeHtml(slug) + "</span>" +
                        "</div>" +
                        '<span class="m3-badge badge-fail">Remove MCP</span>' +
                      "</label>"
                    );
                  }).join("")
                : '<span class="field-hint">No configured MCPs in workspace.</span>') +
            "</div>" +
            '<div class="checklist-scroll">' +
              (installedSkills.length
                ? installedSkills.map(function (slug) {
                    return (
                      '<label class="checklist-row">' +
                        '<div style="display:flex;align-items:center;gap:8px;">' +
                          '<input type="checkbox" name="orca-rm-skill" value="' + escapeHtml(slug) + '">' +
                          '<span class="mono" style="font-size:12.5px;">' + escapeHtml(slug) + "</span>" +
                        "</div>" +
                        '<span class="m3-badge badge-fail">Remove Skill</span>' +
                      "</label>"
                    );
                  }).join("")
                : '<span class="field-hint">No installed skills in workspace.</span>') +
            "</div>" +
          "</div>" +
        "</div>"
      : "";

    const body =
      '<div style="display:flex;flex-direction:column;gap:14px;">' +
        '<div class="finding-card">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
            '<strong>' + escapeHtml(ws.project_name || ws.project_id || "Workspace") + " / " + escapeHtml(ws.display_name || ws.id) + "</strong>" +
            '<div class="tags-row">' +
              (ws.branch ? '<span class="m3-badge badge-subtle mono">' + escapeHtml(ws.branch) + "</span>" : "") +
              (ws.created_with_agent ? '<span class="m3-badge badge-primary">Created with: ' + escapeHtml(ws.created_with_agent) + "</span>" : "") +
            "</div>" +
          "</div>" +
          '<div class="mono" style="font-size:11.5px;color:var(--text-muted);word-break:break-all;">' + escapeHtml(ws.path || "") + "</div>" +
        "</div>" +

        '<div class="switch-row">' +
          '<div>' +
            '<div style="font-size:13px;font-weight:700;">Include Workspace Agent</div>' +
            '<div style="font-size:11.5px;color:var(--text-muted);">Automatically target the harness that created this workspace' + (agentHarnessID ? ' (<code class="mono">' + escapeHtml(agentHarnessID) + "</code>)" : "") + ".</div>" +
          "</div>" +
          '<label class="m3-switch"><input id="orca-cfg-include-agent" type="checkbox" checked><span class="m3-switch-track"></span></label>' +
        "</div>" +

        '<div class="field-group">' +
          '<span class="field-label">Target Harnesses</span>' +
          '<div class="harness-checklist">' + harnessCheckboxes + "</div>" +
        "</div>" +

        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<span class="field-label">Apply Validated MCP Servers</span>' +
            '<div class="checklist-scroll">' + mcpRows + "</div>" +
          "</div>" +
          '<div class="field-group">' +
            '<span class="field-label">Apply Validated Skills (FAIL skills blocked)</span>' +
            '<div class="checklist-scroll">' + skillRows + "</div>" +
          "</div>" +
        "</div>" +

        removeSectionHtml +
        '<div id="orca-configure-results" style="display:none;"></div>' +
      "</div>";

    const footer =
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="orca-cfg-submit-btn">Apply to Workspace</button>';

    const root = openModal(
      'Configure Workspace — "' + (ws.display_name || ws.id || ws.path) + '"',
      body,
      footer,
      { wide: true }
    );

    const includeAgentToggle = root.querySelector("#orca-cfg-include-agent");
    if (includeAgentToggle) {
      includeAgentToggle.addEventListener("change", function () {
        const checked = Boolean(this.checked);
        root.querySelectorAll("[data-ws-agent-harness]").forEach(function (cb) {
          if (cb.value !== "orca" && !detectedSet.has(cb.value)) {
            cb.checked = checked;
          }
        });
      });
    }

    function wireMutualExclusion(applyName, removeName) {
      const applyBoxes = Array.from(root.querySelectorAll("input[name='" + applyName + "']"));
      const removeBoxes = Array.from(root.querySelectorAll("input[name='" + removeName + "']"));
      applyBoxes.forEach(function (cb) {
        cb.addEventListener("change", function () {
          if (cb.checked) {
            removeBoxes.forEach(function (rb) { if (rb.value === cb.value) rb.checked = false; });
          }
        });
      });
      removeBoxes.forEach(function (rb) {
        rb.addEventListener("change", function () {
          if (rb.checked) {
            applyBoxes.forEach(function (cb) { if (cb.value === rb.value) cb.checked = false; });
          }
        });
      });
    }
    wireMutualExclusion("orca-cfg-mcp", "orca-rm-mcp");
    wireMutualExclusion("orca-cfg-skill", "orca-rm-skill");

    root.querySelector("#orca-cfg-submit-btn").addEventListener("click", async function () {
      const btn = this;
      const mcps = Array.from(root.querySelectorAll("input[name='orca-cfg-mcp']:checked")).map(function (cb) { return cb.value; });
      const skills = Array.from(root.querySelectorAll("input[name='orca-cfg-skill']:checked")).map(function (cb) { return cb.value; });
      const removeMcps = Array.from(root.querySelectorAll("input[name='orca-rm-mcp']:checked")).map(function (cb) { return cb.value; });
      const removeSkills = Array.from(root.querySelectorAll("input[name='orca-rm-skill']:checked")).map(function (cb) { return cb.value; });
      const harnessesSelected = Array.from(root.querySelectorAll("input[name='orca-cfg-harness']:checked")).map(function (cb) { return cb.value; });
      const includeWorkspaceAgent = Boolean(root.querySelector("#orca-cfg-include-agent").checked);

      if (!mcps.length && !skills.length && !removeMcps.length && !removeSkills.length) {
        showToast("Select at least one MCP server or skill to apply or remove", "warn");
        return;
      }

      btn.disabled = true;
      btn.textContent = "Applying...";
      const resBox = root.querySelector("#orca-configure-results");
      try {
        const res = await apiFetch("/api/v1/orca/workspaces/configure", {
          method: "POST",
          body: {
            workspace: ws.id || ws.path,
            mcps: mcps,
            skills: skills,
            remove_mcps: removeMcps,
            remove_skills: removeSkills,
            harnesses: harnessesSelected,
            include_workspace_agent: includeWorkspaceAgent
          }
        });
        resBox.style.display = "block";
        resBox.innerHTML = renderOrcaConfigureResultsHtml(res);

        const blockedCount = Array.isArray(res.blocked_skills) ? res.blocked_skills.length : 0;
        const errCount = Array.isArray(res.errors) ? res.errors.length : 0;
        showToast(
          "Configured workspace" + (blockedCount ? " (" + blockedCount + " blocked skill(s))" : "") + (errCount ? " (" + errCount + " error(s))" : ""),
          errCount || blockedCount ? "warn" : "pass"
        );
        await Promise.all([loadOrcaDiscovery(), loadHealth()]);
        renderActiveView();
      } catch (err) {
        showToast(err.message, "fail");
      } finally {
        btn.disabled = false;
        btn.textContent = "Apply to Workspace";
      }
    });
  }

  // =========================================================================
  // View 8: Network & Peers
  // =========================================================================

  function renderNetworkView() {
    const info = state.networkInfo || {};
    const mesh = state.meshStatus || {};
    const discoveredPeers = unwrapList(mesh.discovered_peers, []);
    const rawUrls = unwrapList(info.share_urls || info.urls || info.addresses || [], []);
    const stats = (state.health && state.health.stats) || {};
    const validatedMCPs = stats.validated_mcps || 0;
    const shareableMCPs = stats.shareable_mcps || 0;
    const unsharedMCPs = Math.max(0, validatedMCPs - shareableMCPs);
    const safeSkills = (stats.passed_skills || 0) + (stats.warn_skills || 0);
    const shareableSkills = stats.shareable_skills || 0;
    const unsharedSkills = Math.max(0, safeSkills - shareableSkills);
    const safePlugins = (stats.passed_plugins || 0) + (stats.warn_plugins || 0);
    const shareablePlugins = stats.shareable_plugins || 0;
    const unsharedPlugins = Math.max(0, safePlugins - shareablePlugins);
    const totalRoles = Array.isArray(state.roles) ? state.roles.length : (stats.total_roles || 0);
    const unsharedRoles = Array.isArray(state.roles)
      ? state.roles.filter(function (r) { return !r.shareable; }).length
      : 0;
    const shareableRoles = Math.max(0, totalRoles - unsharedRoles);
    const unsharedTotal = unsharedMCPs + unsharedSkills + unsharedPlugins + unsharedRoles;

    const shareabilityHtml =
      '<div class="field-group" style="padding:10px 12px;border-radius:12px;border:1px solid var(--glass-border, rgba(255,255,255,0.12));background:rgba(255,255,255,0.03);gap:8px;">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
          '<span class="field-label" style="margin:0;">Local Catalogue Shareability</span>' +
          (unsharedTotal > 0
            ? '<button type="button" class="m3-btn m3-btn-sm m3-btn-filled" id="share-all-btn">Share All Validated Items</button>'
            : '<span class="m3-badge badge-pass">All Safe Items Shared</span>') +
        "</div>" +
        '<div style="display:flex;gap:7px;flex-wrap:wrap;">' +
          '<span class="m3-badge ' + (shareableMCPs > 0 ? "badge-pass" : "badge-subtle") + '">MCPs: ' + escapeHtml(shareableMCPs) + "/" + escapeHtml(validatedMCPs) + " shareable</span>" +
          '<span class="m3-badge ' + (shareableSkills > 0 ? "badge-pass" : "badge-subtle") + '">Skills: ' + escapeHtml(shareableSkills) + "/" + escapeHtml(safeSkills) + " shareable</span>" +
          (safePlugins > 0 || shareablePlugins > 0
            ? '<span class="m3-badge ' + (shareablePlugins > 0 ? "badge-pass" : "badge-subtle") + '">Plugins: ' + escapeHtml(shareablePlugins) + "/" + escapeHtml(safePlugins) + " shareable</span>"
            : "") +
          (totalRoles > 0
            ? '<span class="m3-badge ' + (shareableRoles > 0 ? "badge-pass" : "badge-subtle") + '">Roles: ' + escapeHtml(shareableRoles) + "/" + escapeHtml(totalRoles) + " shareable</span>"
            : "") +
        "</div>" +
        (unsharedTotal > 0
          ? '<div style="font-size:12px;color:var(--warn-fg, #f59e0b);line-height:1.4;">' + escapeHtml(unsharedTotal) + " validated/safe item(s) are marked private and hidden from LAN peers until shared.</div>"
          : "") +
      "</div>";
    const shareUrls = rawUrls.map(function (u) {
      return typeof u === "string" ? u : (u && u.url ? u.url : "");
    }).filter(Boolean);
    const primaryUrl = shareUrls[0] || info.bundle_url || window.location.origin;
    const cliCommand = info.cli_command || ("mcp-pita sync pull " + primaryUrl);

    const urlChips = (shareUrls.length ? shareUrls : [window.location.origin]).map(function (u) {
      return (
        '<div class="audit-row">' +
          '<code class="mono" style="font-size:12.5px;word-break:break-all;">' + escapeHtml(u) + "</code>" +
          '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" data-copy-text="' + escapeHtml(u) + '">Copy URL</button>' +
        "</div>"
      );
    }).join("");

    const lanWarningHtml = info.lan_warning
      ? '<section class="finding-card" style="border-color:var(--warn-border, #f59e0b);background:rgba(245,158,11,0.1);padding:14px 16px;border-radius:16px;display:flex;justify-content:space-between;align-items:flex-start;gap:12px;flex-wrap:wrap;">' +
          '<div style="flex:1;min-width:260px;">' +
            '<div style="font-weight:800;font-size:13.5px;margin-bottom:4px;">LAN Endpoint Reachability Warning</div>' +
            '<div style="font-size:12.5px;color:var(--text-secondary);line-height:1.45;word-break:break-word;">' + escapeHtml(info.lan_warning) + "</div>" +
          "</div>" +
          '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-copy-text="' + escapeHtml(info.lan_warning) + '">Copy Details</button>' +
        "</section>"
      : "";

    const meshRows = discoveredPeers.map(function (dp) {
      const counts = "M:" + (dp.mcp_count || 0) + " S:" + (dp.skill_count || 0) + " P:" + (dp.plugin_count || 0) + " R:" + (dp.role_count || 0) + " K:" + (dp.memory_count || 0);
      const syncStatus = dp.last_sync_status || (dp.saved_peer ? "pinned" : "discovered");
      const syncBadgeCls = syncStatus.toLowerCase().includes("err") || syncStatus.toLowerCase().includes("fail")
        ? "badge-fail"
        : (dp.last_sync_at ? "badge-pass" : "badge-subtle");

      return (
        "<tr>" +
          "<td>" +
            "<strong>" + escapeHtml(dp.node_name || dp.ip || dp.node_id) + "</strong>" +
            (dp.version ? ' <span class="m3-badge badge-subtle">v' + escapeHtml(dp.version) + "</span>" : "") +
            '<div class="mono" style="font-size:11px;color:var(--text-muted);margin-top:2px;">id:' + escapeHtml(dp.node_id || "") + "</div>" +
          "</td>" +
          '<td class="mono" style="font-size:12px;">' + escapeHtml(dp.url) + "</td>" +
          '<td class="mono" style="font-size:12px;">' + escapeHtml(counts) + "</td>" +
          '<td><span class="m3-badge badge-secondary">' + escapeHtml(dp.discovery_method || "udp-lan") + "</span></td>" +
          '<td><span class="m3-badge ' + (dp.auth_required ? "badge-warn" : "badge-pass") + '">' + (dp.auth_required ? "Token" : "Open") + "</span></td>" +
          '<td>' +
            '<span class="m3-badge ' + syncBadgeCls + '">' + escapeHtml(syncStatus) + "</span>" +
            '<div style="font-size:11px;color:var(--text-muted);margin-top:2px;">seen ' + escapeHtml(formatTime(dp.last_seen_at)) + "</div>" +
          "</td>" +
          '<td style="display:flex;gap:7px;flex-wrap:wrap;">' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-filled" data-pull-discovered="' + escapeHtml(dp.url) + '" data-auth-required="' + (dp.auth_required ? "true" : "false") + '">Sync Now</button>' +
            (dp.saved_peer
              ? '<span class="m3-badge badge-pass" style="align-self:center;">Saved</span>'
              : '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-save-discovered="' + escapeHtml(dp.url) + '" data-discovered-name="' + escapeHtml(dp.node_name || dp.ip || "lan-peer") + '">Save Peer</button>') +
          "</td>" +
        "</tr>"
      );
    }).join("");

    const meshEnabled = !!mesh.enabled || !!info.discovery_enabled;
    const autoSyncEnabled = !!mesh.auto_sync || !!info.auto_sync;
    const meshPort = mesh.discovery_port || info.discovery_port || 8421;
    const meshInterval = mesh.sync_interval_sec || info.sync_interval_sec || 60;

    const peerRows = state.peers.map(function (p) {
      const statusStr = p.last_status || "never synced";
      const badgeCls = statusStr.toLowerCase().includes("err") || statusStr.toLowerCase().includes("fail")
        ? "badge-fail"
        : (p.last_sync_at ? "badge-pass" : "badge-subtle");

      return (
        "<tr>" +
          "<td><strong>" + escapeHtml(p.name) + "</strong></td>" +
          '<td class="mono" style="font-size:12px;">' + escapeHtml(p.url) + "</td>" +
          '<td><span class="m3-badge ' + (p.has_token ? "badge-secondary" : "badge-subtle") + '">' + (p.has_token ? "Token Set" : "Open") + "</span></td>" +
          '<td><span class="m3-badge ' + badgeCls + '">' + escapeHtml(statusStr) + "</span>" +
            (p.last_sync_at ? '<div style="font-size:11px;color:var(--text-muted);margin-top:2px;">' + escapeHtml(formatTime(p.last_sync_at)) + "</div>" : "") +
          "</td>" +
          '<td style="display:flex;gap:7px;flex-wrap:wrap;">' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-filled" data-sync-peer="' + escapeHtml(p.id) + '">Sync Now</button>' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-danger" data-delete-peer="' + escapeHtml(p.id) + '" data-peer-name="' + escapeHtml(p.name) + '">Delete</button>' +
          "</td>" +
        "</tr>"
      );
    }).join("");

    return (
      '<section class="view-header glass-surface">' +
        '<div>' +
          '<h1 class="view-title">Network &amp; Peer Sync</h1>' +
          '<p class="view-subtitle">Share redacted MCPs, validated skills, roles, and memories across LAN nodes with zero-config auto-discovery and automatic convergence.</p>' +
        "</div>" +
      "</section>" +

      lanWarningHtml +

      '<section class="panel glass-surface" style="display:flex;flex-direction:column;gap:14px;">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:12px;flex-wrap:wrap;">' +
          '<div>' +
            '<h2 style="margin:0;font-size:16px;font-weight:800;">LAN Auto-Discovery &amp; Mesh Sync (' + escapeHtml(discoveredPeers.length) + ")</h2>" +
            '<div style="display:flex;gap:8px;flex-wrap:wrap;margin-top:8px;">' +
              '<span class="m3-badge ' + (meshEnabled ? "badge-pass" : "badge-subtle") + '">' + (meshEnabled ? "Discovery Active" : "Discovery Off") + "</span>" +
              '<span class="m3-badge badge-secondary">UDP :' + escapeHtml(meshPort) + (mesh.multicast_group ? " &middot; " + escapeHtml(mesh.multicast_group) : "") + "</span>" +
              '<span class="m3-badge ' + (mesh.mdns_enabled ? "badge-pass" : "badge-subtle") + '">mDNS ' + (mesh.mdns_enabled ? "On" : "Off") + "</span>" +
              '<span class="m3-badge ' + (autoSyncEnabled ? "badge-pass" : "badge-subtle") + '">Auto-Sync ' + (autoSyncEnabled ? "On (" + escapeHtml(meshInterval) + "s)" : "Off") + "</span>" +
              (mesh.node_id ? '<span class="m3-badge badge-subtle mono">node_id:' + escapeHtml(mesh.node_id) + "</span>" : "") +
              (mesh.last_mesh_sync_at ? '<span class="m3-badge badge-subtle">Last mesh sync: ' + escapeHtml(formatTime(mesh.last_mesh_sync_at)) + "</span>" : "") +
            "</div>" +
          "</div>" +
          '<div style="display:flex;gap:8px;flex-wrap:wrap;">' +
            '<button type="button" class="m3-btn m3-btn-tonal" id="scan-lan-btn">Scan LAN Now</button>' +
            '<button type="button" class="m3-btn m3-btn-filled" id="sync-mesh-btn">Sync All LAN Peers</button>' +
          "</div>" +
        "</div>" +
        (discoveredPeers.length
          ? '<div class="table-wrap"><table class="m3-table"><thead><tr><th>Node</th><th>Share URL</th><th>Catalogue</th><th>Protocol</th><th>Auth</th><th>Status</th><th>Actions</th></tr></thead><tbody>' + meshRows + "</tbody></table></div>"
          : '<p style="margin:0;color:var(--text-secondary);font-size:13px;">No other MCP PITA hosts detected on the LAN yet. Start <code class="mono">mcp-pita serve</code> on another machine on the same network or click <strong>Scan LAN Now</strong>.</p>') +
      "</section>" +

      '<section class="split-2">' +
        '<div class="panel glass-surface" style="display:flex;flex-direction:column;gap:12px;">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;">' +
            '<h2 style="margin:0;font-size:16px;font-weight:800;">Local Node Share URLs</h2>' +
            (info.node_name ? '<span class="m3-badge badge-primary">' + escapeHtml(info.node_name) + "</span>" : "") +
          "</div>" +
          '<div class="audit-list">' + urlChips + "</div>" +
          '<div class="field-group">' +
            '<span class="field-label">CLI Pull Command</span>' +
            '<div class="audit-row">' +
              '<code class="mono" style="font-size:12px;word-break:break-all;">' + escapeHtml(cliCommand) + "</code>" +
              '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" data-copy-text="' + escapeHtml(cliCommand) + '">Copy CLI</button>' +
            "</div>" +
          "</div>" +
          shareabilityHtml +
        "</div>" +

        '<div class="panel glass-surface" style="display:flex;flex-direction:column;gap:12px;">' +
          '<h2 style="margin:0;font-size:16px;font-weight:800;">Quick Pull by URL</h2>' +
          '<div class="field-group">' +
            '<label class="field-label" for="quick-pull-url">Remote Node URL *</label>' +
            '<input id="quick-pull-url" class="m3-input mono" placeholder="http://192.168.1.42:8787">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="quick-pull-token">API Token (optional)</label>' +
            '<input id="quick-pull-token" type="password" class="m3-input mono" placeholder="Bearer token if peer requires auth">' +
          "</div>" +
          '<div style="display:flex;justify-content:flex-end;">' +
            '<button type="button" class="m3-btn m3-btn-filled" id="quick-pull-btn">Pull &amp; Validate Bundle</button>' +
          "</div>" +
        "</div>" +
      "</section>" +

      '<section class="panel glass-surface" style="display:flex;flex-direction:column;gap:14px;">' +
        '<h2 style="margin:0;font-size:16px;font-weight:800;">Add Trusted Sync Peer</h2>' +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="peer-name">Peer Name *</label>' +
            '<input id="peer-name" class="m3-input" placeholder="e.g. alice-workstation">' +
          "</div>" +
          '<div class="field-group">' +
            '<label class="field-label" for="peer-url">Peer URL *</label>' +
            '<input id="peer-url" class="m3-input mono" placeholder="http://10.0.0.15:8787">' +
          "</div>" +
        "</div>" +
        '<div class="form-grid-2">' +
          '<div class="field-group">' +
            '<label class="field-label" for="peer-token">API Token (optional)</label>' +
            '<input id="peer-token" type="password" class="m3-input mono" placeholder="Stored securely; never exported">' +
          "</div>" +
          '<div class="switch-row" style="align-self:end;">' +
            '<span style="font-size:13px;font-weight:600;">Auto-Sync Enabled</span>' +
            '<label class="m3-switch"><input id="peer-autosync" type="checkbox"><span class="m3-switch-track"></span></label>' +
          "</div>" +
        "</div>" +
        '<div style="display:flex;justify-content:flex-end;">' +
          '<button type="button" class="m3-btn m3-btn-tonal" id="add-peer-btn">+ Add Peer</button>' +
        "</div>" +
      "</section>" +

      '<section class="panel glass-surface">' +
        '<h2 style="margin:0 0 12px;font-size:16px;font-weight:800;">Configured Peers (' + escapeHtml(state.peers.length) + ")</h2>" +
        (state.peers.length
          ? '<div class="table-wrap"><table class="m3-table"><thead><tr><th>Name</th><th>URL</th><th>Auth</th><th>Last Sync</th><th>Actions</th></tr></thead><tbody>' + peerRows + "</tbody></table></div>"
          : '<p style="margin:0;color:var(--text-secondary);font-size:13px;">No peers added yet. Add a colleague&rsquo;s mcp-pita share URL above.</p>') +
      "</section>"
    );
  }

  function bindNetworkEvents() {
    document.querySelectorAll("[data-copy-text]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        copyText(btn.getAttribute("data-copy-text"), "share info");
      });
    });

    const scanLanBtn = document.getElementById("scan-lan-btn");
    if (scanLanBtn) {
      scanLanBtn.addEventListener("click", async function () {
        scanLanBtn.disabled = true;
        try {
          const res = await loadMeshStatus(true);
          const count = res && Array.isArray(res.discovered_peers) ? res.discovered_peers.length : 0;
          showToast("LAN scan complete: " + count + " host(s) found", count > 0 ? "pass" : "info");
          renderActiveView();
        } catch (err) {
          showToast(err.message, "fail");
          scanLanBtn.disabled = false;
        }
      });
    }

    const shareAllBtn = document.getElementById("share-all-btn");
    if (shareAllBtn) {
      shareAllBtn.addEventListener("click", async function () {
        shareAllBtn.disabled = true;
        try {
          const res = await apiFetch("/api/v1/network/share-all", { method: "POST", body: {} });
          showToast(
            "Marked " + (res.total_updated || 0) + " item(s) shareable (M:" + (res.mcps_updated || 0) + " S:" + (res.skills_updated || 0) + " P:" + (res.plugins_updated || 0) + " R:" + (res.roles_updated || 0) + ")",
            "pass"
          );
          await refreshCurrentView();
        } catch (err) {
          showToast(err.message, "fail");
          shareAllBtn.disabled = false;
        }
      });
    }

    const syncMeshBtn = document.getElementById("sync-mesh-btn");
    if (syncMeshBtn) {
      syncMeshBtn.addEventListener("click", async function () {
        syncMeshBtn.disabled = true;
        try {
          const res = await apiFetch("/api/v1/network/mesh/sync", { method: "POST", body: {} });
          const results = Array.isArray(res.results) ? res.results : [];
          if (results.length === 0) {
            showToast("No LAN or auto-sync peers available to sync", "info");
          } else {
            showToast(
              "Mesh sync: " + (res.synced_peers || 0) + " synced, " + (res.failed_peers || 0) + " failed",
              res.failed_peers ? "warn" : "pass"
            );
            if (results.length === 1) {
              openSyncResultModal(results[0]);
            } else {
              const agg = results.reduce(function (acc, r) {
                acc.mcps_added += r.mcps_added || 0;
                acc.mcps_updated += r.mcps_updated || 0;
                acc.mcps_skipped += r.mcps_skipped || 0;
                acc.skills_added += r.skills_added || 0;
                acc.skills_updated += r.skills_updated || 0;
                acc.skills_skipped += r.skills_skipped || 0;
                acc.plugins_added += r.plugins_added || 0;
                acc.plugins_updated += r.plugins_updated || 0;
                acc.plugins_skipped += r.plugins_skipped || 0;
                acc.roles_added += r.roles_added || 0;
                acc.roles_updated += r.roles_updated || 0;
                acc.roles_skipped += r.roles_skipped || 0;
                acc.memories_added += r.memories_added || 0;
                acc.memories_updated += r.memories_updated || 0;
                acc.memories_skipped += r.memories_skipped || 0;
                if (Array.isArray(r.skills_rejected)) {
                  acc.skills_rejected = acc.skills_rejected.concat(r.skills_rejected);
                }
                if (Array.isArray(r.plugins_rejected)) {
                  acc.plugins_rejected = acc.plugins_rejected.concat(r.plugins_rejected);
                }
                if (Array.isArray(r.errors)) {
                  acc.errors = acc.errors.concat(r.errors);
                }
                return acc;
              }, {
                peer_url: results.length + " peers",
                synced_at: res.synced_at,
                mcps_added: 0,
                mcps_updated: 0,
                mcps_skipped: 0,
                skills_added: 0,
                skills_updated: 0,
                skills_skipped: 0,
                plugins_added: 0,
                plugins_updated: 0,
                plugins_skipped: 0,
                roles_added: 0,
                roles_updated: 0,
                roles_skipped: 0,
                memories_added: 0,
                memories_updated: 0,
                memories_skipped: 0,
                skills_rejected: [],
                plugins_rejected: [],
                errors: []
              });
              openSyncResultModal(agg);
            }
          }
          await refreshCurrentView();
        } catch (err) {
          showToast(err.message, "fail");
          syncMeshBtn.disabled = false;
        }
      });
    }

    document.querySelectorAll("[data-pull-discovered]").forEach(function (btn) {
      btn.addEventListener("click", async function () {
        const peerUrl = btn.getAttribute("data-pull-discovered");
        const quickTokenEl = document.getElementById("quick-pull-token");
        const token = quickTokenEl ? quickTokenEl.value.trim() : "";
        btn.disabled = true;
        try {
          const res = await apiFetch("/api/v1/network/pull", {
            method: "POST",
            body: { url: peerUrl, api_token: token }
          });
          openSyncResultModal(res);
          await refreshCurrentView();
        } catch (err) {
          showToast(err.message, "fail");
          btn.disabled = false;
        }
      });
    });

    document.querySelectorAll("[data-save-discovered]").forEach(function (btn) {
      btn.addEventListener("click", async function () {
        const peerUrl = btn.getAttribute("data-save-discovered");
        const peerName = btn.getAttribute("data-discovered-name") || peerUrl;
        const quickTokenEl = document.getElementById("quick-pull-token");
        const token = quickTokenEl ? quickTokenEl.value.trim() : "";
        btn.disabled = true;
        try {
          await apiFetch("/api/v1/peers", {
            method: "POST",
            body: { name: peerName, url: peerUrl, api_token: token, auto_sync: true }
          });
          showToast('Saved "' + peerName + '" with auto-sync enabled', "pass");
          await refreshCurrentView();
        } catch (err) {
          showToast(err.message, "fail");
          btn.disabled = false;
        }
      });
    });

    const pullBtn = document.getElementById("quick-pull-btn");
    if (pullBtn) {
      pullBtn.addEventListener("click", async function () {
        const url = document.getElementById("quick-pull-url").value.trim();
        const token = document.getElementById("quick-pull-token").value.trim();
        if (!url) {
          showToast("Enter a peer URL to pull from", "warn");
          return;
        }
        pullBtn.disabled = true;
        try {
          const res = await apiFetch("/api/v1/network/pull", {
            method: "POST",
            body: { url: url, api_token: token }
          });
          openSyncResultModal(res);
          await refreshCurrentView();
        } catch (err) {
          showToast(err.message, "fail");
        } finally {
          pullBtn.disabled = false;
        }
      });
    }

    const addPeerBtn = document.getElementById("add-peer-btn");
    if (addPeerBtn) {
      addPeerBtn.addEventListener("click", async function () {
        const name = document.getElementById("peer-name").value.trim();
        const url = document.getElementById("peer-url").value.trim();
        const token = document.getElementById("peer-token").value.trim();
        const autoSync = document.getElementById("peer-autosync").checked;
        if (!name || !url) {
          showToast("Peer name and URL are required", "warn");
          return;
        }
        addPeerBtn.disabled = true;
        try {
          await apiFetch("/api/v1/peers", {
            method: "POST",
            body: { name: name, url: url, api_token: token, auto_sync: autoSync }
          });
          showToast('Added sync peer "' + name + '"', "pass");
          await refreshCurrentView();
        } catch (err) {
          showToast(err.message, "fail");
          addPeerBtn.disabled = false;
        }
      });
    }

    document.querySelectorAll("[data-sync-peer]").forEach(function (btn) {
      btn.addEventListener("click", async function () {
        const id = btn.getAttribute("data-sync-peer");
        btn.disabled = true;
        try {
          const res = await apiFetch("/api/v1/peers/" + encodeURIComponent(id) + "/sync", { method: "POST" });
          openSyncResultModal(res);
          await refreshCurrentView();
        } catch (err) {
          showToast(err.message, "fail");
          btn.disabled = false;
        }
      });
    });

    document.querySelectorAll("[data-delete-peer]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const id = btn.getAttribute("data-delete-peer");
        const name = btn.getAttribute("data-peer-name");
        confirmAction(
          "Remove Sync Peer",
          'Remove peer "' + name + '"? Previously imported items stay in your catalogue.',
          "Remove Peer",
          async function () {
            await apiFetch("/api/v1/peers/" + encodeURIComponent(id), { method: "DELETE" });
            showToast('Removed peer "' + name + '"', "pass");
            await refreshCurrentView();
          }
        );
      });
    });
  }

  function openSyncResultModal(res) {
    const rejected = Array.isArray(res.skills_rejected) ? res.skills_rejected : [];
    const rejectedPlugins = Array.isArray(res.plugins_rejected) ? res.plugins_rejected : [];
    const errors = Array.isArray(res.errors) ? res.errors : [];
    const totalChanged = (res.mcps_added || 0) + (res.mcps_updated || 0) +
      (res.skills_added || 0) + (res.skills_updated || 0) +
      (res.plugins_added || 0) + (res.plugins_updated || 0) +
      (res.roles_added || 0) + (res.roles_updated || 0) +
      (res.memories_added || 0) + (res.memories_updated || 0);
    const totalSkipped = (res.mcps_skipped || 0) + (res.skills_skipped || 0) +
      (res.plugins_skipped || 0) +
      (res.roles_skipped || 0) + (res.memories_skipped || 0);

    const skippedHtml = totalSkipped > 0
      ? '<div style="font-size:12.5px;color:var(--text-secondary);padding:8px 12px;border-radius:10px;background:rgba(255,255,255,0.04);">Unchanged / Skipped: M:' + escapeHtml(res.mcps_skipped || 0) + " S:" + escapeHtml(res.skills_skipped || 0) + " P:" + escapeHtml(res.plugins_skipped || 0) + " R:" + escapeHtml(res.roles_skipped || 0) + " K:" + escapeHtml(res.memories_skipped || 0) + " (already up to date or local copy is newer).</div>"
      : "";

    const zeroShareWarningHtml = (totalChanged === 0 && totalSkipped === 0 && rejected.length === 0 && rejectedPlugins.length === 0 && errors.length === 0)
      ? '<div class="finding-card" style="border-color:var(--warn-border, #f59e0b);background:rgba(245,158,11,0.1);padding:12px 14px;border-radius:12px;">' +
          '<div style="font-weight:700;font-size:13px;margin-bottom:4px;">Remote Peer Exported 0 Shareable Items</div>' +
          '<div style="font-size:12.5px;color:var(--text-secondary);line-height:1.45;">Items marked private (<code class="mono">shareable: false</code>) or failing validation are not exported over the mesh. Open the remote host&rsquo;s Network tab and click <strong>Share All Validated Items</strong>, or run <code class="mono">mcp-pita sync share-all</code> on that host.</div>' +
        "</div>"
      : "";

    const rejectedHtml = rejected.length
      ? rejected.map(function (r) {
          return (
            '<div class="finding-card" style="border-color:var(--fail-border);">' +
              '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;">' +
                '<strong class="mono">' + escapeHtml(r.slug) + "</strong>" +
                '<span class="m3-badge badge-fail">' + escapeHtml(String(r.status || "fail").toUpperCase()) + " &middot; Risk " + escapeHtml(r.risk_score || 0) + "</span>" +
              "</div>" +
              '<div style="font-size:12.5px;color:var(--text-secondary);">' + escapeHtml(r.reason || "Rejected by local security scanner") + "</div>" +
            "</div>"
          );
        }).join("")
      : '<p style="margin:0;color:var(--pass-fg);font-size:13px;font-weight:600;">Zero skills rejected — all received skills passed local security scanning.</p>';

    const rejectedPluginsHtml = rejectedPlugins.length
      ? rejectedPlugins.map(function (r) {
          return (
            '<div class="finding-card" style="border-color:var(--fail-border);">' +
              '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;">' +
                '<strong class="mono">' + escapeHtml(r.slug) + "</strong>" +
                '<span class="m3-badge badge-fail">' + escapeHtml(String(r.status || "fail").toUpperCase()) + " &middot; Risk " + escapeHtml(r.risk_score || 0) + "</span>" +
              "</div>" +
              '<div style="font-size:12.5px;color:var(--text-secondary);">' + escapeHtml(r.reason || "Rejected by local plugin security scanner") + "</div>" +
            "</div>"
          );
        }).join("")
      : '<p style="margin:0;color:var(--pass-fg);font-size:13px;font-weight:600;">Zero plugins rejected — all received plugins passed local security scanning.</p>';

    const body =
      '<div style="display:flex;flex-direction:column;gap:14px;">' +
        '<div style="font-size:12.5px;color:var(--text-secondary);">Peer: <code class="mono">' + escapeHtml(res.peer_url || "—") + "</code> &middot; " + escapeHtml(formatTime(res.synced_at)) + "</div>" +
        '<div class="stats-grid" style="grid-template-columns:repeat(4,minmax(0,1fr));">' +
          '<div class="stat-card glass-surface"><span class="stat-label">MCPs Added</span><span class="stat-value">' + escapeHtml(res.mcps_added || 0) + "</span></div>" +
          '<div class="stat-card glass-surface"><span class="stat-label">MCPs Updated</span><span class="stat-value">' + escapeHtml(res.mcps_updated || 0) + "</span></div>" +
          '<div class="stat-card glass-surface"><span class="stat-label">Skills Added</span><span class="stat-value" style="color:var(--pass-fg);">' + escapeHtml(res.skills_added || 0) + "</span></div>" +
          '<div class="stat-card glass-surface"><span class="stat-label">Skills Updated</span><span class="stat-value">' + escapeHtml(res.skills_updated || 0) + "</span></div>" +
        "</div>" +
        ((res.plugins_added || res.plugins_updated)
          ? '<div class="stats-grid" style="grid-template-columns:repeat(2,minmax(0,1fr));">' +
              '<div class="stat-card glass-surface"><span class="stat-label">Plugins Added</span><span class="stat-value" style="color:var(--pass-fg);">' + escapeHtml(res.plugins_added || 0) + "</span></div>" +
              '<div class="stat-card glass-surface"><span class="stat-label">Plugins Updated</span><span class="stat-value">' + escapeHtml(res.plugins_updated || 0) + "</span></div>" +
            "</div>"
          : "") +
        ((res.roles_added || res.roles_updated || res.memories_added || res.memories_updated)
          ? '<div class="stats-grid" style="grid-template-columns:repeat(4,minmax(0,1fr));">' +
              '<div class="stat-card glass-surface"><span class="stat-label">Roles Added</span><span class="stat-value">' + escapeHtml(res.roles_added || 0) + "</span></div>" +
              '<div class="stat-card glass-surface"><span class="stat-label">Roles Updated</span><span class="stat-value">' + escapeHtml(res.roles_updated || 0) + "</span></div>" +
              '<div class="stat-card glass-surface"><span class="stat-label">Memories Added</span><span class="stat-value">' + escapeHtml(res.memories_added || 0) + "</span></div>" +
              '<div class="stat-card glass-surface"><span class="stat-label">Memories Updated</span><span class="stat-value">' + escapeHtml(res.memories_updated || 0) + "</span></div>" +
            "</div>"
          : "") +
        skippedHtml +
        zeroShareWarningHtml +
        '<div class="field-group">' +
          '<span class="field-label">Skills Rejected by Local Security Scanner (' + escapeHtml(rejected.length) + ")</span>" +
          rejectedHtml +
        "</div>" +
        '<div class="field-group">' +
          '<span class="field-label">Plugins Rejected by Local Security Scanner (' + escapeHtml(rejectedPlugins.length) + ")</span>" +
          rejectedPluginsHtml +
        "</div>" +
        (errors.length
          ? '<div class="field-group"><span class="field-label" style="color:var(--fail-fg);">Errors</span><pre class="pre-code">' + escapeHtml(errors.join("\n")) + "</pre></div>"
          : "") +
      "</div>";

    openModal(
      "Peer Sync Report",
      body,
      '<button type="button" class="m3-btn m3-btn-filled" data-close-modal="1">Done</button>',
      { wide: true }
    );
  }

  // =========================================================================
  // View 6: MCP Endpoint Playground
  // =========================================================================

  function renderPlaygroundClientSnippet() {
    const target = state.playground.clientTarget;
    const mode = state.playground.clientMode;
    const httpUrl = window.location.origin + "/mcp";

    const mcpDef = mode === "http"
      ? { transport: "http", url: httpUrl }
      : { transport: "stdio", command: "mcp-pita", args: ["mcp-stdio"] };

    return renderHarnessSnippet(target, Object.assign({ slug: "mcp-pita" }, mcpDef));
  }

  function renderPlaygroundView() {
    const resp = state.playground.response;
    const clientSnippet = renderPlaygroundClientSnippet();

    return (
      '<section class="view-header glass-surface">' +
        '<div>' +
          '<h1 class="view-title">MCP Endpoint Playground</h1>' +
          '<p class="view-subtitle">Interactive JSON-RPC 2.0 client against <code class="mono">POST /mcp</code> plus ready-to-paste client configs.</p>' +
        "</div>" +
      "</section>" +

      '<section class="panel glass-surface" style="display:flex;flex-direction:column;gap:12px;">' +
        '<span class="field-label">Quick Method &amp; Tool Presets</span>' +
        '<div class="chip-group">' +
          Object.keys(PLAYGROUND_PRESETS).map(function (key) {
            return '<button type="button" class="m3-filter-chip' + (state.playground.preset === key ? " active" : "") + '" data-pg-preset="' + escapeHtml(key) + '">' + escapeHtml(key) + "</button>";
          }).join("") +
        "</div>" +
      "</section>" +

      '<section class="split-2">' +
        '<div class="panel glass-surface" style="display:flex;flex-direction:column;gap:12px;">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;">' +
            '<h2 style="margin:0;font-size:15px;font-weight:800;">JSON-RPC Request (<code class="mono">POST /mcp</code>)</h2>' +
            '<div style="display:flex;gap:8px;">' +
              '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="pg-format-btn">Format JSON</button>' +
              '<button type="button" class="m3-btn m3-btn-sm m3-btn-filled" id="pg-send-btn">Send Request</button>' +
            "</div>" +
          "</div>" +
          '<textarea id="pg-payload" class="m3-textarea mono" style="min-height:300px;">' + escapeHtml(state.playground.payload) + "</textarea>" +
        "</div>" +

        '<div class="panel glass-surface" style="display:flex;flex-direction:column;gap:12px;">' +
          '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;">' +
            '<h2 style="margin:0;font-size:15px;font-weight:800;">Live Response</h2>' +
            '<div style="display:flex;align-items:center;gap:8px;">' +
              (resp ? '<span class="m3-badge ' + (resp.ok ? "badge-pass" : "badge-fail") + '">HTTP ' + escapeHtml(resp.status) + " &middot; " + escapeHtml(resp.ms) + "ms</span>" : "") +
              '<button type="button" class="m3-btn m3-btn-sm m3-btn-outlined" id="pg-copy-resp-btn"' + (resp ? "" : " disabled") + ">Copy</button>" +
            "</div>" +
          "</div>" +
          '<pre class="pre-code" id="pg-response-view" style="min-height:300px;">' +
            escapeHtml(resp ? resp.body : "Select a preset or edit the JSON-RPC payload, then click Send Request.") +
          "</pre>" +
        "</div>" +
      "</section>" +

      '<section class="panel glass-surface" style="display:flex;flex-direction:column;gap:12px;">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;">' +
          '<h2 style="margin:0;font-size:16px;font-weight:800;">Connect Coding Agents to This MCP PITA Server</h2>' +
          '<div class="chip-group">' +
            '<button type="button" class="m3-filter-chip' + (state.playground.clientMode === "http" ? " active" : "") + '" data-pg-mode="http">HTTP (/mcp)</button>' +
            '<button type="button" class="m3-filter-chip' + (state.playground.clientMode === "stdio" ? " active" : "") + '" data-pg-mode="stdio">Stdio (mcp-pita mcp-stdio)</button>' +
          "</div>" +
        "</div>" +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;">' +
          '<div class="chip-group">' +
            [
              { id: "antigravity", label: "Antigravity" },
              { id: "claude-code", label: "Claude Code" },
              { id: "codex", label: "Codex" },
              { id: "cursor", label: "Cursor" },
              { id: "orca", label: "Orca" }
            ].map(function (c) {
              return '<button type="button" class="m3-filter-chip' + (state.playground.clientTarget === c.id ? " active" : "") + '" data-pg-client="' + c.id + '">' + escapeHtml(c.label) + "</button>";
            }).join("") +
          "</div>" +
          '<button type="button" class="m3-btn m3-btn-sm m3-btn-tonal" id="pg-copy-client-btn">Copy ' + escapeHtml(clientSnippet.format) + " Config</button>" +
        "</div>" +
        '<pre class="pre-code" id="pg-client-snippet">' + escapeHtml(clientSnippet.code) + "</pre>" +
      "</section>"
    );
  }

  function bindPlaygroundEvents() {
    const editor = document.getElementById("pg-payload");
    if (editor) {
      editor.addEventListener("input", function () {
        state.playground.payload = this.value;
      });
    }

    document.querySelectorAll("[data-pg-preset]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const key = this.getAttribute("data-pg-preset");
        state.playground.preset = key;
        state.playground.payload = JSON.stringify(PLAYGROUND_PRESETS[key], null, 2);
        renderActiveView();
      });
    });

    const fmtBtn = document.getElementById("pg-format-btn");
    if (fmtBtn) {
      fmtBtn.addEventListener("click", function () {
        try {
          const parsed = JSON.parse(editor.value);
          state.playground.payload = JSON.stringify(parsed, null, 2);
          editor.value = state.playground.payload;
        } catch (err) {
          showToast("Invalid JSON: " + err.message, "fail");
        }
      });
    }

    const sendBtn = document.getElementById("pg-send-btn");
    if (sendBtn) {
      sendBtn.addEventListener("click", async function () {
        let parsed;
        try {
          parsed = JSON.parse(editor.value);
        } catch (err) {
          showToast("Invalid JSON payload: " + err.message, "fail");
          return;
        }

        sendBtn.disabled = true;
        const started = performance.now();
        try {
          const res = await fetch("/mcp", {
            method: "POST",
            headers: { "Content-Type": "application/json", "Accept": "application/json" },
            body: JSON.stringify(parsed)
          });
          const elapsed = Math.round(performance.now() - started);
          const raw = await res.text();
          let formatted = raw;
          try {
            formatted = JSON.stringify(JSON.parse(raw), null, 2);
          } catch (_) {}
          state.playground.response = { ok: res.ok, status: res.status, ms: elapsed, body: formatted };
          renderActiveView();
        } catch (err) {
          const elapsed = Math.round(performance.now() - started);
          state.playground.response = { ok: false, status: "ERR", ms: elapsed, body: err.message };
          renderActiveView();
          showToast("MCP request failed: " + err.message, "fail");
        }
      });
    }

    const copyRespBtn = document.getElementById("pg-copy-resp-btn");
    if (copyRespBtn && state.playground.response) {
      copyRespBtn.addEventListener("click", function () {
        copyText(state.playground.response.body, "MCP response");
      });
    }

    document.querySelectorAll("[data-pg-mode]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        state.playground.clientMode = this.getAttribute("data-pg-mode");
        renderActiveView();
      });
    });

    document.querySelectorAll("[data-pg-client]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        state.playground.clientTarget = this.getAttribute("data-pg-client");
        renderActiveView();
      });
    });

    const copyClientBtn = document.getElementById("pg-copy-client-btn");
    if (copyClientBtn) {
      copyClientBtn.addEventListener("click", function () {
        copyText(document.getElementById("pg-client-snippet").textContent, "client config");
      });
    }
  }

  // =========================================================================
  // Global Dialogs: Project Path & Quick Add FAB
  // =========================================================================

  function openProjectDirModal() {
    const body =
      '<div class="field-group">' +
        '<label class="field-label" for="global-project-input">Active Project Workspace Directory</label>' +
        '<input id="global-project-input" class="m3-input mono" placeholder="/path/to/your/repo" value="' + escapeHtml(state.projectDir || "") + '">' +
        '<span class="field-hint">Used for project-scoped deployments and detecting .agents, .claude, .codex, .cursor, .vscode, .orca, and opencode.json markers.</span>' +
      "</div>";

    const root = openModal(
      "Set Active Project Path",
      body,
      '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Cancel</button>' +
      '<button type="button" class="m3-btn m3-btn-filled" id="save-proj-dir-btn">Apply Path</button>'
    );

    root.querySelector("#save-proj-dir-btn").addEventListener("click", async function () {
      state.projectDir = root.querySelector("#global-project-input").value.trim();
      localStorage.setItem("mcp-pita-project-dir", state.projectDir);
      updateTopBar();
      closeModal();
      showToast("Active project path updated", "pass");
      await refreshCurrentView();
    });
  }

  function openQuickAddModal() {
    if (state.route === "mcps") { openMCPDialog(null); return; }
    if (state.route === "skills") { openSkillDialog(null); return; }
    if (state.route === "plugins") { openBuildPluginModal(); return; }
    if (state.route === "roles") { openRoleDialog(null); return; }
    if (state.route === "memories") { openMemoryDialog(null); return; }

    const body =
      '<div style="display:grid;gap:10px;">' +
        '<button type="button" class="harness-check-item" id="qa-add-mcp" style="justify-content:space-between;">' +
          '<div><strong>Add MCP Server</strong><div class="field-hint">Register a stdio, HTTP, or SSE server in your catalogue</div></div>' +
          '<span class="m3-badge badge-primary">MCP</span>' +
        "</button>" +
        '<button type="button" class="harness-check-item" id="qa-add-skill" style="justify-content:space-between;">' +
          '<div><strong>Add &amp; Scan Skill</strong><div class="field-hint">Create SKILL.md + auxiliary scripts with Dual Scan (Static + Ghostty)</div></div>' +
          '<span class="m3-badge badge-secondary">Skill</span>' +
        "</button>" +
        '<button type="button" class="harness-check-item" id="qa-import-skill" style="justify-content:space-between;">' +
          '<div><strong>Import Skill from GitHub / npx</strong><div class="field-hint">Fetch &amp; Dual Scan skills from GitHub, skills.sh, or npm packages</div></div>' +
          '<span class="m3-badge badge-secondary">Import</span>' +
        "</button>" +
        '<button type="button" class="harness-check-item" id="qa-build-plugin" style="justify-content:space-between;">' +
          '<div><strong>Build Antigravity Plugin</strong><div class="field-hint">Bundle validated MCPs, skills, agents, rules, and hooks for Antigravity</div></div>' +
          '<span class="m3-badge badge-primary">Plugin</span>' +
        "</button>" +
        '<button type="button" class="harness-check-item" id="qa-import-plugin" style="justify-content:space-between;">' +
          '<div><strong>Import Antigravity Plugin</strong><div class="field-hint">Fetch &amp; security-validate a plugin from GitHub, .zip, marketplace.json, or local directory</div></div>' +
          '<span class="m3-badge badge-secondary">Plugin</span>' +
        "</button>" +
        '<button type="button" class="harness-check-item" id="qa-add-role" style="justify-content:space-between;">' +
          '<div><strong>Add Agent Role</strong><div class="field-hint">Define a persona with capabilities, skills, and MCP recommendations</div></div>' +
          '<span class="m3-badge badge-primary">Role</span>' +
        "</button>" +
        '<button type="button" class="harness-check-item" id="qa-add-memory" style="justify-content:space-between;">' +
          '<div><strong>Store Agent Memory</strong><div class="field-hint">Persist a decision, convention, gotcha, or architecture fact</div></div>' +
          '<span class="m3-badge badge-secondary">Memory</span>' +
        "</button>" +
        '<button type="button" class="harness-check-item" id="qa-go-orca" style="justify-content:space-between;">' +
          '<div><strong>Orca Workspaces</strong><div class="field-hint">Discover local Orca worktrees and deploy MCPs &amp; skills</div></div>' +
          '<span class="m3-badge badge-primary">Orca</span>' +
        "</button>" +
        '<button type="button" class="harness-check-item" id="qa-go-network" style="justify-content:space-between;">' +
          '<div><strong>Connect Network Peer</strong><div class="field-hint">Pull or sync validated bundles from a colleague node</div></div>' +
          '<span class="m3-badge badge-tertiary">Peer</span>' +
        "</button>" +
      "</div>";

    const root = openModal("Quick Create", body, '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>');
    root.querySelector("#qa-add-mcp").addEventListener("click", function () { closeModal(); openMCPDialog(null); });
    root.querySelector("#qa-add-skill").addEventListener("click", function () { closeModal(); openSkillDialog(null); });
    root.querySelector("#qa-import-skill").addEventListener("click", function () { closeModal(); openSkillImportDialog(""); });
    root.querySelector("#qa-build-plugin").addEventListener("click", function () { closeModal(); openBuildPluginModal(); });
    root.querySelector("#qa-import-plugin").addEventListener("click", function () { closeModal(); openImportPluginModal(""); });
    root.querySelector("#qa-add-role").addEventListener("click", function () { closeModal(); openRoleDialog(null); });
    root.querySelector("#qa-add-memory").addEventListener("click", function () { closeModal(); openMemoryDialog(null); });
    root.querySelector("#qa-go-orca").addEventListener("click", function () { closeModal(); navigateTo("orca"); });
    root.querySelector("#qa-go-network").addEventListener("click", function () { closeModal(); navigateTo("network"); });
  }

  // =========================================================================
  // Master View Renderer & Bootstrap
  // =========================================================================

  function renderActiveView() {
    const container = document.getElementById("view-container");
    if (!container) return;

    switch (state.route) {
      case "dashboard":
        container.innerHTML = renderDashboard();
        bindDashboardEvents();
        break;
      case "mcps":
        container.innerHTML = renderMCPsView();
        bindMCPsEvents();
        break;
      case "skills":
        container.innerHTML = renderSkillsView();
        bindSkillsEvents();
        break;
      case "plugins":
        container.innerHTML = renderPluginsView();
        bindPluginsEvents();
        break;
      case "roles":
        container.innerHTML = renderRolesView();
        bindRolesEvents();
        break;
      case "memories":
        container.innerHTML = renderMemoriesView();
        bindMemoriesEvents();
        break;
      case "harnesses":
        container.innerHTML = renderHarnessesView();
        bindHarnessesEvents();
        break;
      case "orca":
        container.innerHTML = renderOrcaView();
        bindOrcaEvents();
        break;
      case "network":
        container.innerHTML = renderNetworkView();
        bindNetworkEvents();
        break;
      case "playground":
        container.innerHTML = renderPlaygroundView();
        bindPlaygroundEvents();
        break;
      default:
        container.innerHTML = renderDashboard();
        bindDashboardEvents();
    }
  }

  function init() {
    applyTheme(state.theme);

    document.querySelectorAll("[data-nav]").forEach(function (el) {
      el.addEventListener("click", function () {
        navigateTo(this.getAttribute("data-nav"));
      });
    });

    const toggleTheme = function () {
      applyTheme(state.theme === "dark" ? "light" : "dark");
    };
    const railTheme = document.getElementById("rail-theme-btn");
    if (railTheme) railTheme.addEventListener("click", toggleTheme);
    const topTheme = document.getElementById("top-theme-btn");
    if (topTheme) topTheme.addEventListener("click", toggleTheme);

    const scannerBtn = document.getElementById("scanner-status-badge");
    if (scannerBtn) scannerBtn.addEventListener("click", openScannerAgentsModal);

    const projBtn = document.getElementById("project-dir-btn");
    if (projBtn) projBtn.addEventListener("click", openProjectDirModal);

    const refreshBtn = document.getElementById("refresh-btn");
    if (refreshBtn) refreshBtn.addEventListener("click", refreshCurrentView);

    const fab = document.getElementById("global-fab");
    if (fab) fab.addEventListener("click", openQuickAddModal);

    const modalRoot = document.getElementById("modal-root");
    if (modalRoot) {
      modalRoot.addEventListener("click", function (ev) {
        if (ev.target === modalRoot) closeModal();
      });
    }

    document.addEventListener("keydown", function (ev) {
      if (ev.key === "Escape") closeModal();
    });

    window.addEventListener("hashchange", function () {
      const r = resolveInitialRoute();
      if (r !== state.route) {
        state.route = r;
        document.querySelectorAll("[data-nav]").forEach(function (el) {
          el.classList.toggle("active", el.getAttribute("data-nav") === r);
        });
        refreshCurrentView();
      }
    });

    state.route = resolveInitialRoute();
    document.querySelectorAll("[data-nav]").forEach(function (el) {
      el.classList.toggle("active", el.getAttribute("data-nav") === state.route);
    });
    refreshCurrentView();
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
