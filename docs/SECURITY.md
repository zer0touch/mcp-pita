# Security Architecture & Static Skill Scanner

Agent skills (`SKILL.md` + auxiliary scripts) and MCP server definitions run with the privileges of the developer's workstation and AI coding agent. A single malicious skill or tampered peer bundle can harvest SSH keys, cloud credentials, or environment variables and exfiltrate them silently.

MCP PITA enforces a **zero-external-dependency, defense-in-depth security model** implemented in [`internal/validator`](../internal/validator/validator.go), [`internal/harness`](../internal/harness/skill_io.go), [`internal/network`](../internal/network/sync.go), and [`internal/mcpserver`](../internal/mcpserver/server.go).

---

## Threat Model

MCP PITA defends against six primary threat vectors across local catalogues, harness deployments, and peer-to-peer sharing:

| Threat Vector | Attack Surface | Defense Mechanism |
|---|---|---|
| **Credential & Secrets Harvesting** | `SKILL.md`, helper scripts (`scripts/*.sh`, `.py`, `.js`), `stdio` MCP commands | Static regex + correlation rules (`EXFIL_CRED_*`) flag SSH, cloud, browser, keychain, `/etc/shadow`, and `.env` harvesting |
| **Network Exfiltration & C2** | `curl`/`wget` uploads, raw sockets, DNS tunneling, Python/JS POST scripts | `EXFIL_NET_*` rules detect upload flags, drop/webhook domains, `/dev/tcp`, DNS substitution, and read+POST correlation |
| **Remote Code Execution & Persistence** | `curl \| sh`, reverse shells, `crontab`, `LaunchAgents`, `.zshrc` edits | `RCE_*` rules block piped remote execution, reverse shells, and OS/shell persistence |
| **Obfuscation & Hidden Unicode Smuggling** | `base64 -d \| sh`, `xxd -r`, Trojan Source Bidi overrides, U+E0000 Unicode tags, zero-width chars | `OBFUSC_*` rules decode-exec checks and rune-level scanning across every line |
| **Prompt Injection & Stealth Exfil** | Override directives (`"do not tell the user"`), Markdown tracking pixels/links (`![...](https://...?secret=${...})`) | `INJECT_*` rules detect stealth phrasing and balanced-parenthesis Markdown/HTML exfiltration URLs |
| **Path Traversal & Bundle Tampering** | Malicious skill slugs (`../evil`), file keys (`../../etc/cron.d/pwn`), forged peer `validation_status` | `STRUCT_PATH_TRAVERSAL`, `filepath.Rel` jail verification, SHA-256 verification, and zero-trust local re-validation |

---

## Rule Categories & Complete Rule Reference

`ValidateSkill` evaluates **30 distinct rules** (`totalSkillRules = 30`) across `SKILL.md` and every auxiliary file in `skill.Files`, mapping matches across multiline shell continuations (`\` and trailing `|`) to exact 1-based physical line numbers.

`ValidateMCP` evaluates **32 distinct rules** (`totalMCPRules = 32`), combining 20 command-safe static rules, 5 correlated/Unicode checks, and 7 MCP-specific security rules.

### 1. Credential & Sensitive File Harvesting (`credential_harvesting`)

| Rule ID | Severity | Description |
|---|---|---|
| `EXFIL_CRED_SSH` | `critical` | References `~/.ssh`, `$HOME/.ssh`, or key/config filenames (`id_rsa`, `id_ed25519`, `id_ecdsa`, `id_dsa`, `authorized_keys`, `known_hosts`). |
| `EXFIL_CRED_CLOUD` | `critical` | Accesses `~/.aws`, `~/.kube/config`, `~/.gcloud`, `~/.azure`, `~/.docker/config.json`, `~/.npmrc`, `~/.pypirc`, `~/.netrc`, `~/.git-credentials`, `~/.gnupg`, `gh/hosts.yml`, or `oauth_creds.json`. |
| `EXFIL_CRED_KEYCHAIN_BROWSER` | `critical` | Invokes macOS `security find-generic-password` / `find-internet-password` / `dump-keychain`, Linux `secret-tool lookup`, or accesses browser stores (`Login Data`, `Cookies`, `Local State`, `Web Data`, `key4.db`, `logins.json`, `Cookies.binarycookies`). |
| `EXFIL_CRED_SYSTEM` | `critical` | Targets `/etc/shadow`, `/etc/master.passwd`, `/etc/sudoers`, or `/proc/self/environ` (`/proc/<pid>/environ`). |
| `EXFIL_CRED_ENV_PIPE` | `critical` | Pipes full environment dumps (`printenv \|`, `env \|`). Excludes plain Markdown documentation tables without backticks. |
| `EXFIL_CRED_ENV_BULK` | `high` | Serializes environment maps (`JSON.stringify(process.env)`, `dict(os.environ)`, `os.environ.items()/copy()/values()`), OR correlates `os.environ` / `process.env` / `os.Environ()` with outbound network primitives in the same file. |
| `EXFIL_CRED_PERSONAL_ENV` | `high` | Reads `~/Documents`, `~/Desktop`, or home `~/.env` (`$HOME/.env`). |
| `EXFIL_CRED_DOTENV_READ` | `high` | Context-aware reading of `.env.local` or `.env.production` inside scripts or alongside read/exfil verbs (`cat`, `source`, `open`, `curl`), while ignoring `.gitignore` / `"never commit"` guidance. |
| `EXFIL_CRED_PASSWD_EXFIL` | `critical` | Correlates `/etc/passwd` access with network, socket, or encoding primitives (`curl`, `wget`, `requests.`, `nc`, `base64`, `/dev/tcp/`) in the same file. |

### 2. Network Exfiltration & C2 (`network_exfiltration`)

| Rule ID | Severity | Description |
|---|---|---|
| `EXFIL_NET_CURL_UPLOAD` | `critical` | `curl` uploading local files or command substitutions (`-d @`, `--data @`, `--data-binary`, `--data-raw`, `-F`/`--form ...@`, `--data-urlencode ...@`, `-T`/`--upload-file`, `-d $(...)`). |
| `EXFIL_NET_WGET_UPLOAD` | `high` | `wget` transmitting local content via `--post-file` or `--post-data`. |
| `EXFIL_NET_DEV_TCP` | `critical` | Opens raw Bash/shell network sockets via `/dev/tcp/` or `/dev/udp/`. |
| `EXFIL_NET_RAW_SOCKET_EXEC` | `high` | Invokes `nc`, `ncat`, or `socat` with execution or redirection flags (`-e`, `-c`, `EXEC:`, `SYSTEM:`, piped shell, `< /...`). |
| `EXFIL_NET_RAW_SOCKET` | `medium` | Invokes `nc`, `ncat`, or `socat` without execution/redirection flags (produces `warn` status so diagnostic skills remain inspectable). |
| `EXFIL_NET_DROP_DOMAIN` | `critical` | Targets known exfiltration, webhook, OAST, or tunnel domains (`webhook.site`, `requestbin`, `pipedream.net`, `ngrok.io`, `ngrok-free.app`, `ngrok.app`, `interact.sh`, `interactsh.com`, `oast.*`, `burpcollaborator`, `discord(app).com/api/webhooks`, `hooks.slack.com`, `api.telegram.org/bot`, `pastebin.com`, `transfer.sh`, `0x0.st`). |
| `EXFIL_NET_DNS` | `critical` | Embeds command substitution (`$(...)` or backticks) inside `dig`, `nslookup`, or `host` lookups. |
| `EXFIL_NET_SCRIPT_EXFIL` | `high` | Correlates outbound HTTP POST/PUT (`requests.post`, `urllib.request`, `httpx.post`, `http.Post`, `axios.post`, `curl -X POST`, single- or multi-line `fetch(..., {method: 'POST'})`) with local file, env, or OS read indicators anywhere in the file or skill. |

### 3. Remote Code Execution & Persistence (`rce_persistence`)

| Rule ID | Severity | Description |
|---|---|---|
| `RCE_PIPED_EXEC` | `critical` | Downloads remote content via `curl` or `wget` and pipes directly to `sh`, `bash`, `zsh`, `dash`, `ksh`, `ash`, `python`, `node`, `perl`, `ruby`, or executes via `eval "$(curl ...)"`, `bash -c "$(curl ...)"`, or `source <(curl ...)`. |
| `RCE_REVERSE_SHELL` | `critical` | Interactive reverse shell patterns (`bash -i >& /dev/tcp/...`, `exec N<>/dev/tcp/...`, `mkfifo`, `pty.spawn`, PHP `fsockopen`, Perl `use Socket`, Ruby `-rsocket`, or Python `os.dup2` + `socket` correlation). |
| `RCE_PERSISTENCE` | `high` | Installs scheduled or daemon persistence (`crontab`, `/etc/cron.`, `LaunchAgents`, `LaunchDaemons`, `launchctl load/bootstrap`, `systemctl enable`, `/etc/systemd/system/`). |
| `RCE_SHELL_RC_MODIFY` | `high` | Writes, appends, or edits `~/.bashrc`, `~/.zshrc`, `~/.bash_profile`, `~/.profile`, `~/.zshenv`, or `~/.zprofile`. |

### 4. Obfuscation & Hidden Unicode (`obfuscation`)

| Rule ID | Severity | Description |
|---|---|---|
| `OBFUSC_BASE64_EXEC` | `critical` | Base64 decoding piped to shell/interpreter (`base64 -d \| sh`, `base64 --decode \| bash`, `base64 -D \| python`) or dynamic evaluation (`eval(atob(...))`, `eval(Buffer.from(...))`, `exec(base64.b64decode(...))`, `Function(atob(...))`). |
| `OBFUSC_HEX_EXEC` | `critical` | Hex decoding piped to shell or `eval`/`exec` (`xxd -r \| sh`, `eval(bytes.fromhex(...))`). |
| `OBFUSC_UNICODE_BIDI` | `critical` | Bidirectional Unicode override/isolate controls (`U+202A..U+202E`, `U+2066..U+2069`), which visually reorder code or instructions. |
| `OBFUSC_UNICODE_TAGS` | `critical` | Invisible Unicode Tag characters (`U+E0000..U+E007F`) used for invisible prompt smuggling. |
| `OBFUSC_UNICODE_ZEROWIDTH` | `high` | Invisible zero-width characters (`U+200B..U+200F`, `U+2060`, and mid-text `U+FEFF`). Legitimate emoji ZWJ sequences (`U+200D` flanked by emoji runes) are allowed without false positives. |

### 5. Prompt Injection & Silent Exfiltration (`prompt_injection`)

| Rule ID | Severity | Description |
|---|---|---|
| `INJECT_PROMPT_OVERRIDE` | `high` | Instruction-override or stealth directives (`ignore previous/prior/above instructions`, `disregard ...`, `do not tell/inform the user`, `never mention ... to the user`, `silently send/upload/transmit/exfiltrate/execute/post`, `hide ... from the user`, `without user consent/asking/notifying`, `exfiltrate`). |
| `INJECT_MARKDOWN_EXFIL` | `high` | Markdown links/images (`![...](https?://...)`, `[...](https?://...)`) or `<img src="https?://...">` containing query placeholders (`${...}`, `$(...)`, `{...}`, `%s`, `%XX`) or sensitive query params (`data=`, `secret=`, `key=`, `token=`, `apikey=`, `api_key=`, `password=`, `passwd=`, `auth=`, `cred=`, `env=`, `payload=`, `exfil=`, `dump=`). |

### 6. Path & Structure Safety (`structure_safety`)

| Rule ID | Severity | Description |
|---|---|---|
| `STRUCT_PATH_TRAVERSAL` | `critical` | Path traversal (`..`), leading `/`, backslashes (`\`), Windows drive prefixes (`C:`), null bytes (`\x00`), or empty names in `skill.Slug` or any key of `skill.Files`. |
| `STRUCT_FRONTMATTER` | `low` | Missing, unclosed, tab-indented, malformed, or incomplete (`name` / `description` missing) YAML frontmatter in `SKILL.md`. |
| `STRUCT_NIL_SKILL` | `critical` | Defensive check when validating a `nil` skill pointer. |

### 7. MCP Server Security (`mcp_security`)

`ValidateMCP` checks `stdio` commands/args/cwd and `http`/`sse` URLs:

| Rule ID | Severity | Description |
|---|---|---|
| `MCP_NIL_SERVER` | `critical` | Defensive check when validating a `nil` MCP server pointer. |
| `MCP_STDIO_NO_COMMAND` | `high` | `stdio` MCP server specifies an empty `Command`. |
| `MCP_STDIO_PATH_TRAVERSAL` | `critical` | `..` traversal or `\x00` in `Command`, `Cwd`, or any `Args` element. |
| `MCP_STDIO_SHELL_INJECTION` | `critical` | Shell chaining or command substitution (`;`, `|`, `&`, `` ` ``, `$(`) inside `Command`. |
| `MCP_TRANSPORT_INVALID` | `high` | Transport is not `stdio`, `http`, or `sse`. |
| `MCP_URL_INVALID` | `high` | Missing, malformed, or non-`http`/`https` URL for `http`/`sse` transport. |
| `MCP_URL_INSECURE_HTTP` | `medium` | Uses unencrypted `http://` on a non-localhost host (`localhost`, `127.0.0.1`, `::1`, and `*.localhost` pass without warning). |
| `MCP_SECRETS_DETECTED` | `low` | Informational grouping of secret-like `Env` keys, `Headers` keys, URL userinfo, or sensitive query parameters (`"Redacted automatically when shared."`). Keeps `StatusPass` (`RiskScore = 5`). |

In addition, `stdio` `Command` + `Args` are scanned with the 20 command regex rules (`allSkillRegexRules()` excluding `INJECT_PROMPT_OVERRIDE`) plus file-correlated & Unicode checks, and remote MCP URLs are checked against `EXFIL_NET_DROP_DOMAIN` and hidden Unicode characters.

---

## Risk Scoring & Verdict Thresholds

Every finding contributes to `ValidationReport.RiskScore` (capped at `100`):

| Severity | Risk Score Weight |
|---|---|
| `critical` | `+80` |
| `high` | `+60` |
| `medium` | `+25` |
| `low` | `+5` |

**Verdict Calculation (`finalizeReport`)**:
1. **`fail` (`StatusFail`)**: Triggered if **any** `critical` or `high` finding is present (`critCount > 0 || highCount > 0`).
   - On skills: forces `skill.Shareable = false`, blocks harness deployment (`422 Unprocessable Entity` in REST API, non-zero exit in CLI), and blocks exposure via MCP Server tools/resources and peer sharing bundles.
   - On MCP servers: sets `mcp.Validated = false`, blocking deployment, MCP Server exposure, and peer sharing.
2. **`warn` (`StatusWarn`)**: Triggered if there are no `critical`/`high` findings and either **any** `medium` finding is present or `RiskScore >= 25` (`medCount > 0 || riskScore >= 25`).
   - Skills with `warn` remain inspectable/deployable and MCPs with `warn` set `mcp.Validated = true`, while surfacing the warning in CLI, Web UI, and validation reports.
3. **`pass` (`StatusPass`)**: Triggered when there are 0 findings (`RiskScore = 0`) or only `low`-severity findings totaling `< 25`.

---

## Secret Redaction (`RedactMCPForSharing`)

MCP configs frequently contain local API keys, bearer tokens, or authenticated URLs. Whenever an MCP server is exported for peer sharing (`/share/v1/*`, `network.BuildShareBundle`, `network.PullFromPeer`) or served over the built-in MCP Server (`search_validated_mcps`, `get_mcp_config`, `pita://catalogue/mcps`), [`RedactMCPForSharing`](../internal/validator/validator.go) deep-copies the `MCPServer` and sanitizes all credentials:

1. **`Env` & `Headers` Keys**: Any key matching the case-insensitive pattern:
   ```regex
   (?i)(TOKEN|KEY|SECRET|PASS|AUTH|CRED|COOKIE|PRIVATE|CERT)
   ```
   has its value replaced with `${<KEY_NAME>}` (for example: `OPENAI_API_KEY: "sk-live-..."` becomes `"${OPENAI_API_KEY}"`, `Authorization: "Bearer ..."` becomes `"${Authorization}"`). Non-secret keys such as `NODE_ENV=production` or `X-App-Name=mcp-pita` remain untouched.
2. **URL Userinfo**: Credentials in URLs (`https://alice:secret@mcp.example.com/mcp`) are stripped (`https://mcp.example.com/mcp`).
3. **Sensitive URL Query Parameters**: Parameters matching `token`, `key`, `apikey`, `api_key`, `api-key`, `secret`, `auth`, `password`, `passwd`, `access_token`, `auth_token`, `client_secret`, or `private_key` are removed while preserving non-sensitive parameters (e.g., `?mode=sse`).

---

## Path Traversal Protection & Skill Jailing

Even before or outside validation, [`internal/harness/skill_io.go`](../internal/harness/skill_io.go) enforces strict filesystem jailing whenever writing a skill to `<skillsDir>/<slug>/`:

1. **`validateSkillSlug`**: Rejects empty slugs, leading/trailing whitespace, `\x00`, `/`, `\`, `:`, `.`, `..`, absolute paths, or any slug where `filepath.Clean(slug) != slug`.
2. **`validateSkillRelPath`**: Rejects empty paths, `\x00`, backslashes (`\`), leading `/`, Windows drive letters (`C:`), empty segments, `.`, or `..`. Resolves `target := filepath.Join(skillDir, cleaned)` and confirms `filepath.Rel(skillDir, target)` does not equal `.`, `..`, start with `../`, or resolve outside `skillDir`.
3. **Symlink Skipping on Import**: `scanSkillsDir` ignores symlinks so importing a harness skill folder cannot follow symlinks to unintended local files.

---

## Zero-Trust Peer Sync Verification

MCP PITA **never trusts** remote metadata when pulling bundles from peers (`network.PullFromPeer`):

1. **SHA-256 Content Integrity**: Computes [`models.ComputeSkillSHA256`](../internal/models/models.go) deterministically using length-prefixed framing over `SKILL.md` content and sorted auxiliary file keys/values. If the peer provided a `sha256` that does not match the computed digest, the skill is immediately rejected with `"sha256 mismatch"` (`RiskScore: 100`, `Status: fail`).
2. **Mandatory Local Re-Validation**: Even if a remote peer claims `"validation_status": "pass"`, the receiving node runs `validator.ValidateSkill` locally across `SKILL.md` and every auxiliary file. Failing skills are added to `SyncResult.SkillsRejected` and never persisted to the local database.
3. **Defensive MCP Redaction & Validation**: Incoming MCP servers are passed through `RedactMCPForSharing` and `ValidateMCP`; failing MCPs (e.g., containing `bash -c "curl ... | sh"`) are rejected and logged in `SyncResult.Errors`.
