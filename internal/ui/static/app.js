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
    { id: "zed", name: "Zed", vendor: "Zed Industries", config_format: "json", supports_global: true, supports_project: true, supports_skills: true, global_mcp_path: "~/.config/zed/settings.json", project_mcp_path: ".zed/settings.json", global_skills_dir: "~/.zed/skills", project_skills_dir: ".zed/skills", project_markers: [".zed"] }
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
    }
  };

  const state = {
    route: "dashboard",
    theme: localStorage.getItem("mcp-pita-theme") || "dark",
    projectDir: localStorage.getItem("mcp-pita-project-dir") || "",
    health: null,
    mcps: [],
    skills: [],
    harnesses: [],
    installations: [],
    peers: [],
    networkInfo: null,
    audit: [],
    filters: {
      mcpQuery: "",
      mcpTransport: "all",
      skillQuery: "",
      skillStatus: "all"
    },
    playground: {
      preset: "initialize",
      payload: JSON.stringify(PLAYGROUND_PRESETS.initialize, null, 2),
      response: null,
      clientTarget: "antigravity",
      clientMode: "http"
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
    const d = String(driver || "sqlite").toLowerCase();
    if (d.includes("turso") || d.includes("libsql")) return "TursoDB";
    return "SQLite";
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
      const dbEl = document.getElementById("db-driver-text");
      if (dbEl) dbEl.textContent = formatDriverLabel(h.driver || h.db_driver);
      if (!state.projectDir && h.project_dir) {
        state.projectDir = h.project_dir;
      }
    }
    const projEl = document.getElementById("project-dir-text");
    if (projEl) {
      projEl.textContent = state.projectDir || "(no project set)";
      projEl.title = state.projectDir || "Click to set active project directory";
    }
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

  async function loadMCPs() {
    const res = await apiFetch("/api/v1/mcps");
    state.mcps = unwrapList(res, ["mcps", "items", "servers"]);
  }

  async function loadSkills() {
    const res = await apiFetch("/api/v1/skills");
    state.skills = unwrapList(res, ["skills", "items"]);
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

  async function loadAudit() {
    try {
      const res = await apiFetch("/api/v1/audit");
      state.audit = unwrapList(res, ["entries", "audit", "items"]);
    } catch (_) {
      state.audit = [];
    }
  }

  async function refreshCurrentView() {
    await loadHealth();
    try {
      switch (state.route) {
        case "dashboard":
          await Promise.all([loadHarnesses(), loadAudit(), loadMCPs(), loadSkills(), loadInstallations(), loadPeers()]);
          break;
        case "mcps":
          await Promise.all([loadMCPs(), loadHarnesses()]);
          break;
        case "skills":
          await Promise.all([loadSkills(), loadHarnesses()]);
          break;
        case "harnesses":
          await Promise.all([loadHarnesses(), loadInstallations()]);
          break;
        case "network":
          await Promise.all([loadNetworkInfo(), loadPeers()]);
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

  const VALID_ROUTES = ["dashboard", "mcps", "skills", "harnesses", "network", "playground"];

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
    const totalInstalls = stats.total_installations !== undefined ? stats.total_installations : state.installations.length;
    const totalPeers = stats.total_peers !== undefined ? stats.total_peers : state.peers.length;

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
          '<span class="hero-eyebrow"><span class="status-dot dot-ok"></span> Security-First MCP &amp; Skill Control Plane</span>' +
          '<h1 class="hero-title">Manage MCPs &amp; Agent Skills Across 12 Harnesses</h1>' +
          '<p class="hero-desc">Catalogue stdio &amp; HTTP/SSE servers, scan skills for credential harvesting, prompt injection, and RCE before deployment, and sync validated bundles across your team.</p>' +
          '<div class="hero-actions">' +
            '<button type="button" class="m3-btn m3-btn-filled" id="dash-add-mcp">+ Add MCP Server</button>' +
            '<button type="button" class="m3-btn m3-btn-tonal" id="dash-add-skill">+ Scan &amp; Add Skill</button>' +
            '<button type="button" class="m3-btn m3-btn-secondary" id="dash-go-harnesses">Inspect 12 Harnesses</button>' +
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
          '<div style="font-size:12px;color:var(--text-muted);line-height:1.45;">Skills failing static security rules are quarantined automatically from harness deployment and peer sharing.</div>' +
        "</div>" +
      "</section>" +

      '<section class="stats-grid">' +
        '<div class="stat-card glass-surface"><span class="stat-label">Total MCPs</span><span class="stat-value">' + escapeHtml(totalMCPs) + '</span><span class="stat-foot">' + escapeHtml(validatedMCPs) + " validated &middot; " + escapeHtml(shareableMCPs) + " shareable</span></div>" +
        '<div class="stat-card glass-surface"><span class="stat-label">Validated Skills</span><span class="stat-value" style="color:var(--pass-fg);">' + escapeHtml(passedSkills + warnSkills) + '</span><span class="stat-foot">' + escapeHtml(totalSkills) + " total &middot; " + escapeHtml(failedSkills) + " fail</span></div>" +
        '<div class="stat-card glass-surface"><span class="stat-label">Active Harnesses</span><span class="stat-value" style="color:var(--m3-secondary);">' + escapeHtml(activeHarnesses.length) + '</span><span class="stat-foot">of ' + escapeHtml(harnesses.length) + " supported agents</span></div>" +
        '<div class="stat-card glass-surface"><span class="stat-label">Network Peers</span><span class="stat-value" style="color:var(--m3-primary);">' + escapeHtml(totalPeers) + '</span><span class="stat-foot">Zero-trust bundle sync</span></div>' +
        '<div class="stat-card glass-surface"><span class="stat-label">Installations</span><span class="stat-value" style="color:var(--m3-tertiary);">' + escapeHtml(totalInstalls) + '</span><span class="stat-foot">Global &amp; project deployments</span></div>' +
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
    const b3 = document.getElementById("dash-go-harnesses");
    if (b3) b3.addEventListener("click", function () { navigateTo("harnesses"); });
    const b4 = document.getElementById("dash-go-playground");
    if (b4) b4.addEventListener("click", function () { navigateTo("playground"); });
    const b5 = document.getElementById("dash-harnesses-link");
    if (b5) b5.addEventListener("click", function () { navigateTo("harnesses"); });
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
            tags +
          "</div>" +
          '<div class="card-actions">' +
            '<button type="button" class="m3-btn m3-btn-sm m3-btn-filled" data-action="deploy-mcp" data-slug="' + escapeHtml(m.slug) + '">Deploy</button>' +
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
      const payload = {
        slug: normalizeSlug(slugEl.value || nameEl.value),
        name: nameEl.value.trim(),
        description: root.querySelector("#mcp-desc").value.trim(),
        transport: transportVal,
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

      btn.disabled = true;
      try {
        const res = await apiFetch(endpoint, {
          method: "POST",
          body: { targets: targets, scope: scope, project_dir: projectPath }
        });
        const results = unwrapList(res, ["results", "apply_results", "items"]);
        const okCount = results.filter(function (r) { return r.action === "applied"; }).length;
        const errCount = results.filter(function (r) { return r.action === "error" || r.error; }).length;

        const rBox = root.querySelector("#deploy-results-box");
        rBox.style.display = "block";
        rBox.innerHTML =
          '<div class="field-label" style="margin-bottom:8px;">Deployment Results</div>' +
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
        '<button type="button" class="m3-btn m3-btn-filled" id="btn-new-skill">+ Add &amp; Scan Skill</button>' +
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

  function renderValidationFindingsHtml(report) {
    if (!report) return '<p style="margin:0;color:var(--text-secondary);">No validation report available yet. Run a security scan.</p>';
    const status = String(report.status || "pending").toLowerCase();
    const score = Number(report.risk_score || 0);
    const barColor = status === "fail" ? "var(--fail-fg)" : (status === "warn" ? "var(--warn-fg)" : "var(--pass-fg)");
    const findings = Array.isArray(report.findings) ? report.findings : [];

    const findingsHtml = findings.length
      ? findings.map(function (f) {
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
        }).join("")
      : '<div class="finding-card" style="border-color:var(--pass-border);"><strong style="color:var(--pass-fg);">All security checks passed!</strong><span style="font-size:12.5px;color:var(--text-secondary);">Zero malicious indicators or policy violations detected across SKILL.md and auxiliary files.</span></div>';

    return (
      (status === "fail"
        ? '<div style="padding:12px 14px;border-radius:12px;background:var(--fail-bg);border:1px solid var(--fail-border);color:var(--fail-fg);font-size:13px;font-weight:600;">Deployment &amp; network sharing are BLOCKED because this skill triggered high/critical security findings. Resolve or remove the flagged patterns and re-scan.</div>'
        : "") +
      '<div style="display:flex;flex-direction:column;gap:8px;">' +
        '<div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">' +
          '<div style="display:flex;align-items:center;gap:8px;">' +
            '<span class="m3-badge ' + statusBadgeClass(status) + '">' + escapeHtml(status.toUpperCase()) + "</span>" +
            '<strong>Risk Score: ' + escapeHtml(score) + "/100</strong>" +
          "</div>" +
          '<span style="font-size:12px;color:var(--text-muted);">Checked ' + escapeHtml(report.checked_rules || 0) + " rules &middot; " + escapeHtml(formatTime(report.scanned_at)) + "</span>" +
        "</div>" +
        '<div class="risk-meter-track"><div class="risk-meter-fill" style="width:' + Math.min(100, Math.max(0, score)) + "%;background:" + barColor + ';"></div></div>' +
        (report.summary ? '<p style="margin:2px 0 0;font-size:12.5px;color:var(--text-secondary);">' + escapeHtml(report.summary) + "</p>" : "") +
      "</div>" +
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

    root.querySelector("#rescan-skill-btn").addEventListener("click", async function () {
      const btn = this;
      btn.disabled = true;
      try {
        const res = await apiFetch("/api/v1/skills/" + encodeURIComponent(currentSkill.slug) + "/revalidate", { method: "POST" });
        if (res && res.slug) {
          currentSkill = res;
        } else if (res && res.status) {
          currentSkill = Object.assign({}, currentSkill, {
            validation_status: res.status,
            risk_score: res.risk_score,
            validation: res
          });
        }
        root.querySelector("#sec-report-body").innerHTML = buildContent();
        const deployBtn = root.querySelector("#report-deploy-btn");
        if (deployBtn) deployBtn.disabled = String(currentSkill.validation_status || "").toLowerCase() === "fail";
        showToast("Re-scanned skill: " + String(currentSkill.validation_status || "").toUpperCase(), currentSkill.validation_status === "fail" ? "fail" : "pass");
        await refreshCurrentView();
      } catch (err) {
        showToast(err.message, "fail");
      } finally {
        btn.disabled = false;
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
        shareable: root.querySelector("#skill-shareable").checked
      };
    }

    root.querySelector("#skill-prescan-btn").addEventListener("click", async function () {
      const btn = this;
      const payload = collectPayload(true);
      btn.disabled = true;
      try {
        const res = await apiFetch("/api/v1/skills/validate", { method: "POST", body: payload });
        const report = res.report || res.validation || res;
        const out = root.querySelector("#prescan-output");
        out.style.display = "flex";
        out.innerHTML = renderValidationFindingsHtml(report);
        showToast("Pre-scan result: " + String(report.status || "done").toUpperCase() + " (Risk " + (report.risk_score || 0) + "/100)", report.status === "fail" ? "fail" : (report.status === "warn" ? "warn" : "pass"));
      } catch (err) {
        showToast(err.message, "fail");
      } finally {
        btn.disabled = false;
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
      }
    });
  }

  // =========================================================================
  // View 4: Agent Harnesses & Installations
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
          '<h1 class="view-title">12 Frontier Agent Harnesses</h1>' +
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
  // View 5: Network & Peers
  // =========================================================================

  function renderNetworkView() {
    const info = state.networkInfo || {};
    const rawUrls = unwrapList(info.share_urls || info.urls || info.addresses || [], []);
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
          '<p class="view-subtitle">Share redacted MCPs and validated skills across team nodes. Incoming skills are re-scanned locally before import.</p>' +
        "</div>" +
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
    const errors = Array.isArray(res.errors) ? res.errors : [];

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

    const body =
      '<div style="display:flex;flex-direction:column;gap:14px;">' +
        '<div style="font-size:12.5px;color:var(--text-secondary);">Peer: <code class="mono">' + escapeHtml(res.peer_url || "—") + "</code> &middot; " + escapeHtml(formatTime(res.synced_at)) + "</div>" +
        '<div class="stats-grid" style="grid-template-columns:repeat(4,minmax(0,1fr));">' +
          '<div class="stat-card glass-surface"><span class="stat-label">MCPs Added</span><span class="stat-value">' + escapeHtml(res.mcps_added || 0) + "</span></div>" +
          '<div class="stat-card glass-surface"><span class="stat-label">MCPs Updated</span><span class="stat-value">' + escapeHtml(res.mcps_updated || 0) + "</span></div>" +
          '<div class="stat-card glass-surface"><span class="stat-label">Skills Added</span><span class="stat-value" style="color:var(--pass-fg);">' + escapeHtml(res.skills_added || 0) + "</span></div>" +
          '<div class="stat-card glass-surface"><span class="stat-label">Skills Updated</span><span class="stat-value">' + escapeHtml(res.skills_updated || 0) + "</span></div>" +
        "</div>" +
        '<div class="field-group">' +
          '<span class="field-label">Skills Rejected by Local Security Scanner (' + escapeHtml(rejected.length) + ")</span>" +
          rejectedHtml +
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
              { id: "cursor", label: "Cursor" }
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
        '<span class="field-hint">Used for project-scoped deployments and detecting .agents, .claude, .codex, .cursor, .vscode, and opencode.json markers.</span>' +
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

    const body =
      '<div style="display:grid;gap:10px;">' +
        '<button type="button" class="harness-check-item" id="qa-add-mcp" style="justify-content:space-between;">' +
          '<div><strong>Add MCP Server</strong><div class="field-hint">Register a stdio, HTTP, or SSE server in your catalogue</div></div>' +
          '<span class="m3-badge badge-primary">MCP</span>' +
        "</button>" +
        '<button type="button" class="harness-check-item" id="qa-add-skill" style="justify-content:space-between;">' +
          '<div><strong>Add &amp; Scan Skill</strong><div class="field-hint">Create SKILL.md + auxiliary scripts with live security validation</div></div>' +
          '<span class="m3-badge badge-secondary">Skill</span>' +
        "</button>" +
        '<button type="button" class="harness-check-item" id="qa-go-network" style="justify-content:space-between;">' +
          '<div><strong>Connect Network Peer</strong><div class="field-hint">Pull or sync validated bundles from a colleague node</div></div>' +
          '<span class="m3-badge badge-tertiary">Peer</span>' +
        "</button>" +
      "</div>";

    const root = openModal("Quick Create", body, '<button type="button" class="m3-btn m3-btn-outlined" data-close-modal="1">Close</button>');
    root.querySelector("#qa-add-mcp").addEventListener("click", function () { closeModal(); openMCPDialog(null); });
    root.querySelector("#qa-add-skill").addEventListener("click", function () { closeModal(); openSkillDialog(null); });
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
      case "harnesses":
        container.innerHTML = renderHarnessesView();
        bindHarnessesEvents();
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
