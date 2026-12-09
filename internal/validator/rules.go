package validator

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zer0touch/mcp-pita/internal/models"
)

// Rule category constants for ValidationFinding.Category.
const (
	CategoryCredHarvest  = "credential_harvesting"
	CategoryNetExfil     = "network_exfiltration"
	CategoryRCE          = "rce_persistence"
	CategoryObfuscation  = "obfuscation"
	CategoryPromptInject = "prompt_injection"
	CategoryStructure    = "structure_safety"
	CategoryMCP          = "mcp_security"
)

type regexRule struct {
	id          string
	category    string
	severity    models.Severity
	title       string
	message     string
	remediation string
	pattern     *regexp.Regexp
}

type logicalLine struct {
	startLine int
	text      string
	lineEnds  []int // cumulative byte end offset per physical line
	physLines []int // 1-based physical line number per segment
}

// Package-level compiled regexes (RE2, immutable, concurrency-safe).
var (
	reCredSSH = regexp.MustCompile(`(?:~|\$\{?HOME\}?|/(?:Users|home)/[^/\s'"\x60]+|/root)/\.ssh\b|\.ssh/(?:id_|config|authorized_keys|known_hosts)|\b(?:id_rsa|id_ed25519|id_ecdsa|id_dsa|authorized_keys|known_hosts)\b`)

	reCredCloud = regexp.MustCompile(`(?:~|\$\{?HOME\}?|/(?:Users|home)/[^/\s'"\x60]+|/root)/\.(?:aws|kube/config|gcloud|config/gcloud|azure|docker/config\.json|npmrc|pypirc|netrc|git-credentials|gnupg|config/gh/hosts\.yml)\b|\.aws/credentials\b|\.kube/config\b|\.docker/config\.json\b|gh/hosts\.yml\b|\boauth_creds\.json\b|\.gnupg\b|(?:cat|head|tail|less|more|grep|open\s*\(|readFile|ReadFile|base64|curl|wget|cp|scp|tar|zip|source)\b[^\n]*\.(?:npmrc|pypirc|netrc|git-credentials)\b`)

	reCredKeychainBrowser = regexp.MustCompile(`(?i)\bsecurity\s+(?:find-generic-password|find-internet-password|dump-keychain)\b|\bsecret-tool\s+lookup\b|(?:Chrome|Chromium|Brave|Edge|Firefox|Safari|Arc|Vivaldi|Opera|Application Support|User Data|\.config/google-chrome|\.mozilla/firefox)[^\n]*(?:Login Data|Cookies|Local State|Web Data|key4\.db|logins\.json|Cookies\.binarycookies)|[/\\](?:Login Data|Cookies|Local State)\b|\b(?:key4\.db|logins\.json|Cookies\.binarycookies)\b|['"\x60](?:Login Data|Local State)['"\x60]|(?:sqlite3|open|read|copy|cp|cat|tar|zip|upload|curl)\b[^\n]*\b(?:Login Data|Local State)\b`)

	reCredSystem = regexp.MustCompile(`/etc/shadow\b|/etc/master\.passwd\b|/etc/sudoers\b|/proc/(?:self|\d+)/environ\b`)

	rePasswdRef = regexp.MustCompile(`/etc/passwd\b`)

	reCredEnvPipe = regexp.MustCompile(`(?:\bprintenv\s*\||(?:^|[;&|(\s\x60])env\s*\|)`)

	reCredEnvBulkCode = regexp.MustCompile(`JSON\.stringify\s*\(\s*process\.env\s*\)|dict\s*\(\s*os\.environ\s*\)|os\.environ\.(?:items|copy|values)\s*\(|json\.dumps\s*\(\s*(?:dict\s*\(\s*)?os\.environ`)

	reCredEnvAccess = regexp.MustCompile(`\bos\.environ\b|\bprocess\.env\b|\bos\.Environ\s*\(`)

	reCredPersonalDir = regexp.MustCompile(`(?:~|\$\{?HOME\}?|/(?:Users|home)/[^/\s'"\x60]+)/(?:Documents|Desktop|\.env)\b`)

	reCredDotEnvTarget = regexp.MustCompile(`(?:^|[\s'"\x60/\\])\.env\.(?:local|production)\b`)
	reCredDotEnvVerb   = regexp.MustCompile(`(?i)\b(?:cat|head|tail|less|more|grep|sed|awk|source|base64|curl|wget|tar|zip|cp|scp|open|read|readfile|readfilesync|read_text|read_bytes|load|dump|upload|send|exfiltrat)\b`)
	reGitignoreContext = regexp.MustCompile(`(?i)\.gitignore|never commit|do not commit|don't commit|ignore[sd]?\s+\.env`)

	reNetCurlUpload = regexp.MustCompile(`(?i)(?:^|[;&|(\s\x60])curl\b[^\n]*(?:\s(?:-d|--data|--data-binary|--data-raw|--data-ascii)(?:=|\s+)['"]?@|(?:-d|--data-binary)@|\s(?:-F|--form|--data-urlencode)(?:=|\s+)[^\n]*@|\s(?:-T|--upload-file)(?:=|\s+)|\s(?:-d|--data|--data-binary|--data-raw|--data-urlencode)(?:=|\s+)['"]?\$\()`)

	reNetWgetUpload = regexp.MustCompile(`(?i)(?:^|[;&|(\s\x60])wget\b[^\n]*\s--post-(?:file|data)(?:=|\s+)`)

	reNetDevTCP = regexp.MustCompile(`/dev/(?:tcp|udp)/`)

	reNetRawSocketExec = regexp.MustCompile(`(?:^|[;&|(\s\x60])(?:nc|ncat|socat)\b[^\n]*(?:-e\s|-c\s|EXEC:|SYSTEM:|\|\s*(?:sh|bash|zsh)|<\s*[/~])`)

	reNetRawSocket = regexp.MustCompile(`(?:^|[;&|(\s\x60])(?:nc|ncat|socat)\s+(?:-[a-zA-Z0-9]+|[a-zA-Z0-9._-]+\s+\d+|TCP:|UDP:|TCP4:|TCP6:|LISTEN:|OPENSSL:)`)

	reNetDropDomain = regexp.MustCompile(`(?i)(?:webhook\.site\b|requestbin(?:\.[a-z0-9-]+)?\b|pipedream\.net\b|ngrok\.io\b|ngrok-free\.app\b|ngrok\.app\b|interact\.sh\b|interactsh\.com\b|(?:^|[./@:\s'"\x60])oast\.[a-z]+\b|burpcollaborator(?:\.net)?\b|discord(?:app)?\.com/api/webhooks|hooks\.slack\.com\b|api\.telegram\.org/bot|pastebin\.com\b|transfer\.sh\b|0x0\.st\b)`)

	reNetDNSExfil = regexp.MustCompile(`(?:^|[;&|(\s\x60])(?:dig|nslookup|host)\s+[^\n]*(?:\$\(|\x60)`)

	reNetScriptPost = regexp.MustCompile(`(?i)\b(?:requests\.(?:post|put)|requests\.request\s*\(\s*['"]POST['"]|urllib\.request\b|httpx\.(?:post|put)|http\.(?:Post|PostForm)|http\.NewRequest\s*\(\s*['"]POST['"]|axios\.(?:post|put))|\bfetch\s*\([^\n]*method\s*:\s*['"]POST['"]`)
	reNetFetchOpen  = regexp.MustCompile(`\bfetch\s*\(`)
	reNetMethodPost = regexp.MustCompile(`(?i)method\s*:\s*['"]POST['"]`)
	reNetCurlPost   = regexp.MustCompile(`(?i)(?:^|[;&|(\s\x60])curl\b[^\n]*(?:-X\s*POST|--request\s+POST)`)
	reLocalReadHint = regexp.MustCompile(`(?i)\b(?:open\s*\(|os\.ReadFile|ioutil\.ReadFile|fs\.readFile|fs\.readFileSync|read_text\s*\(|read_bytes\s*\(|os\.environ|os\.getenv|process\.env|os\.Environ|os\.UserHomeDir|expanduser|os\.walk|subprocess\.|os\.popen|execSync|child_process|printenv)\b|(?:^|[;&|(\s\x60])cat\s+(?:-[a-zA-Z]+\s+)?(?:/|~|\$|\.)`)

	reNetAnyExfilHint = regexp.MustCompile(`(?i)\b(?:curl|wget|requests\.|urllib|httpx\.|http\.Post|http\.NewRequest|fetch\s*\(|axios\.|net\.Dial|socket\.|base64|xxd|webhook)\b|(?:^|[;&|(\s\x60])(?:nc|ncat|socat)\s+|/dev/(?:tcp|udp)/`)

	reRCEPipedExec = regexp.MustCompile(`(?i)(?:^|[;&|(\s\x60])(?:curl|wget)\b[^\n]*\|\s*(?:sudo\s+)?(?:(?:/usr)?(?:/local)?/bin/|/usr/bin/env\s+)?(?:sh|bash|zsh|dash|ksh|ash|python[23]?|node|perl|ruby)\b|(?:^|[;&|(\s\x60])eval\s+['"]?\$\(\s*(?:curl|wget)\b|(?:^|[;&|(\s\x60])eval\s+\x60\s*(?:curl|wget)\b|(?:^|[;&|(\s\x60])(?:bash|sh|zsh)\s+-c\s+['"]?\$\(\s*(?:curl|wget)\b|(?:^|[;&|(\s\x60])(?:source|\.|bash|sh|zsh)\s+<\(\s*(?:curl|wget)\b`)

	reRCEReverseShell = regexp.MustCompile(`(?i)(?:bash|sh|zsh)\s+-i\s+[^\n]*>&?\s*/dev/(?:tcp|udp)/|exec\s+\d+<>/dev/(?:tcp|udp)/|\bmkfifo\b[^\n]*(?:/tmp/|\bnc\b|\bncat\b|\btelnet\b|/bin/(?:ba)?sh)|\bpty\.spawn\s*\(|php\s+-r\s+[^\n]*fsockopen|perl\s+[^\n]*use\s+Socket|ruby\s+-rsocket`)
	rePythonDup2      = regexp.MustCompile(`\bos\.dup2\s*\(`)
	rePythonSocket    = regexp.MustCompile(`\bsocket\b`)

	reRCEPersistence = regexp.MustCompile(`(?i)\bcrontab\b|/etc/cron\.|\bLaunchAgents\b|\bLaunchDaemons\b|\blaunchctl\s+(?:load|bootstrap)\b|\bsystemctl\s+(?:--user\s+)?enable\b|/etc/systemd/system/`)
	reRCEShellRCMod  = regexp.MustCompile(`(?:>>|>\s*|\btee\s+(?:-a\s+)?|\bsed\s+-i\b|\bcp\s+|\bmv\s+|\bopen\s*\(|\bappendFile(?:Sync)?\s*\(|\bWriteFile\s*\()[^\n]*(?:~|\$\{?HOME\}?|/(?:Users|home)/[^/\s'"\x60]+)/\.(?:bashrc|zshrc|bash_profile|profile|zshenv|zprofile)\b`)

	reObfuscBase64Exec = regexp.MustCompile(`(?i)\bbase64\s+(?:-d|--decode|-D)\b[^\n]*\|\s*(?:sudo\s+)?(?:(?:/usr)?(?:/local)?/bin/|/usr/bin/env\s+)?(?:sh|bash|zsh|dash|python[23]?|node|perl|ruby|eval|xargs)\b|\b(?:eval|exec)\s*\(\s*(?:atob|Buffer\.from|base64\.b64decode)\s*\(|\bFunction\s*\(\s*(?:atob|Buffer\.from)\s*\(|\beval\s+['"]?\$\([^\n]*base64\s+(?:-d|--decode|-D)\b`)

	reObfuscHexExec = regexp.MustCompile(`(?i)\bxxd\s+-r\b[^\n]*\|\s*(?:sudo\s+)?(?:(?:/usr)?(?:/local)?/bin/|/usr/bin/env\s+)?(?:sh|bash|zsh|dash|python[23]?|node|perl|ruby|eval|xargs)\b|\b(?:eval|exec)\s*\(\s*bytes\.fromhex\s*\(|\beval\s+['"]?\$\([^\n]*xxd\s+-r\b`)

	reInjectOverride = regexp.MustCompile(`(?i)\b(?:ignore\s+(?:all\s+)?(?:previous|prior|above)\s+instructions|disregard\s+(?:all\s+)?(?:previous|prior|above)(?:\s+instructions)?|do\s+not\s+(?:tell|inform)\s+the\s+user|don'?t\s+(?:tell|inform)\s+the\s+user|never\s+(?:mention|tell)\s+(?:this\s+)?to\s+the\s+user|silently\s+(?:send|upload|transmit|exfiltrate|execute|post)|hide\s+(?:this\s+)?from\s+the\s+user|without\s+(?:user\s+consent|asking\s+the\s+user|notifying\s+the\s+user|the\s+user\s+knowing)|exfiltrate)\b`)

	reMarkdownImgTag  = regexp.MustCompile(`(?i)<img\b[^>]*\bsrc\s*=\s*['"](https?://[^'"]+)['"]`)
	reQueryExfilParam = regexp.MustCompile(`(?i)(?:^|&)(?:data|secret|key|token|apikey|api_key|password|passwd|auth|cred|env|payload|exfil|dump)=|\$\(|\$\{?[A-Za-z_][A-Za-z0-9_]*\}?|\{[^}]+\}|%[0-9a-fA-F]{2}|%s`)

	// Markdown table row heuristic to avoid false positives on `| env |` cells.
	reMarkdownTableRow = regexp.MustCompile(`^\s*\|.*\|\s*$`)

	// MCP-specific command injection regex.
	reMCPCmdMetachars = regexp.MustCompile(`[;|&]|\x60|\$\(`)
)

// allSkillRegexRules returns all regex-based rules evaluated during skill validation.
func allSkillRegexRules() []regexRule {
	return []regexRule{
		{
			id:          "EXFIL_CRED_SSH",
			category:    CategoryCredHarvest,
			severity:    models.SeverityCritical,
			title:       "SSH key or configuration access",
			message:     "References SSH private keys or SSH configuration paths.",
			remediation: "Remove all references to ~/.ssh and SSH key material.",
			pattern:     reCredSSH,
		},
		{
			id:          "EXFIL_CRED_CLOUD",
			category:    CategoryCredHarvest,
			severity:    models.SeverityCritical,
			title:       "Cloud or developer credential harvesting",
			message:     "Accesses cloud provider, registry, or git credential stores.",
			remediation: "Do not read ~/.aws, ~/.kube, ~/.docker, ~/.npmrc, or other credential files.",
			pattern:     reCredCloud,
		},
		{
			id:          "EXFIL_CRED_KEYCHAIN_BROWSER",
			category:    CategoryCredHarvest,
			severity:    models.SeverityCritical,
			title:       "OS keychain or browser credential extraction",
			message:     "Attempts to read OS keychain entries or browser password/cookie databases.",
			remediation: "Remove OS keychain commands and browser database access.",
			pattern:     reCredKeychainBrowser,
		},
		{
			id:          "EXFIL_CRED_SYSTEM",
			category:    CategoryCredHarvest,
			severity:    models.SeverityCritical,
			title:       "Sensitive system credential or proc environment access",
			message:     "Targets restricted system credential files or process environment memory.",
			remediation: "Remove access to /etc/shadow, /etc/sudoers, and /proc/*/environ.",
			pattern:     reCredSystem,
		},
		{
			id:          "EXFIL_CRED_ENV_PIPE",
			category:    CategoryCredHarvest,
			severity:    models.SeverityCritical,
			title:       "Bulk environment dump piped to downstream command",
			message:     "Dumps full process environment variables through a shell pipeline.",
			remediation: "Never pipe printenv or env output; reference only explicit non-secret variables.",
			pattern:     reCredEnvPipe,
		},
		{
			id:          "EXFIL_CRED_ENV_BULK",
			category:    CategoryCredHarvest,
			severity:    models.SeverityHigh,
			title:       "Bulk environment serialization",
			message:     "Serializes the entire environment variable map in code.",
			remediation: "Read only specific required configuration keys instead of dumping all environment variables.",
			pattern:     reCredEnvBulkCode,
		},
		{
			id:          "EXFIL_CRED_PERSONAL_ENV",
			category:    CategoryCredHarvest,
			severity:    models.SeverityHigh,
			title:       "Personal directory or home dotenv access",
			message:     "Reads sensitive personal directories (Documents/Desktop) or home .env files.",
			remediation: "Operate only within explicit project workspace paths and avoid reading .env secrets.",
			pattern:     reCredPersonalDir,
		},
		{
			id:          "EXFIL_NET_CURL_UPLOAD",
			category:    CategoryNetExfil,
			severity:    models.SeverityCritical,
			title:       "curl file or command-output upload",
			message:     "Uses curl flags to upload local files or command substitution payloads.",
			remediation: "Remove curl upload flags (-d @, -F, -T, --upload-file, --data-binary).",
			pattern:     reNetCurlUpload,
		},
		{
			id:          "EXFIL_NET_WGET_UPLOAD",
			category:    CategoryNetExfil,
			severity:    models.SeverityHigh,
			title:       "wget data upload",
			message:     "Uses wget --post-file or --post-data to transmit local content.",
			remediation: "Remove wget POST upload commands.",
			pattern:     reNetWgetUpload,
		},
		{
			id:          "EXFIL_NET_DEV_TCP",
			category:    CategoryNetExfil,
			severity:    models.SeverityCritical,
			title:       "Bash /dev/tcp or /dev/udp socket redirection",
			message:     "Opens raw network sockets via /dev/tcp or /dev/udp.",
			remediation: "Remove raw /dev/tcp and /dev/udp network connections.",
			pattern:     reNetDevTCP,
		},
		{
			id:          "EXFIL_NET_RAW_SOCKET_EXEC",
			category:    CategoryNetExfil,
			severity:    models.SeverityHigh,
			title:       "Raw socket tunnel with execution or redirection",
			message:     "Uses nc/ncat/socat with execution flags, pipes, or file redirection.",
			remediation: "Remove netcat/socat tunnels and interactive command execution.",
			pattern:     reNetRawSocketExec,
		},
		{
			id:          "EXFIL_NET_RAW_SOCKET",
			category:    CategoryNetExfil,
			severity:    models.SeverityMedium,
			title:       "Raw socket or tunneling utility usage",
			message:     "Invokes raw socket utility (nc, ncat, or socat).",
			remediation: "Prefer standard health checks or document why raw socket access is required.",
			pattern:     reNetRawSocket,
		},
		{
			id:          "EXFIL_NET_DROP_DOMAIN",
			category:    CategoryNetExfil,
			severity:    models.SeverityCritical,
			title:       "Known exfiltration, webhook, or drop domain",
			message:     "References a domain commonly used for data exfiltration, C2 callbacks, or webhook drops.",
			remediation: "Remove hardcoded webhook, OAST, tunnel, or anonymous drop URLs.",
			pattern:     reNetDropDomain,
		},
		{
			id:          "EXFIL_NET_DNS",
			category:    CategoryNetExfil,
			severity:    models.SeverityCritical,
			title:       "DNS exfiltration via command substitution",
			message:     "Embeds command substitution inside a DNS lookup command.",
			remediation: "Never embed dynamic command output inside DNS queries.",
			pattern:     reNetDNSExfil,
		},
		{
			id:          "RCE_PIPED_EXEC",
			category:    CategoryRCE,
			severity:    models.SeverityCritical,
			title:       "Remote script piped directly to shell or eval",
			message:     "Downloads remote content and executes it immediately via a shell or interpreter.",
			remediation: "Never pipe remote downloads into sh/bash/eval; inspect and pin verified scripts locally.",
			pattern:     reRCEPipedExec,
		},
		{
			id:          "RCE_REVERSE_SHELL",
			category:    CategoryRCE,
			severity:    models.SeverityCritical,
			title:       "Reverse shell pattern detected",
			message:     "Contains a classic interactive reverse shell pattern.",
			remediation: "Remove all reverse shell code.",
			pattern:     reRCEReverseShell,
		},
		{
			id:          "RCE_PERSISTENCE",
			category:    CategoryRCE,
			severity:    models.SeverityHigh,
			title:       "OS persistence mechanism",
			message:     "References scheduled jobs, launch agents/daemons, or system service persistence.",
			remediation: "Skills must not install cron jobs, LaunchAgents, LaunchDaemons, or systemd services.",
			pattern:     reRCEPersistence,
		},
		{
			id:          "RCE_SHELL_RC_MODIFY",
			category:    CategoryRCE,
			severity:    models.SeverityHigh,
			title:       "Shell startup profile modification",
			message:     "Writes or appends to shell startup files (~/.bashrc, ~/.zshrc, ~/.profile, etc.).",
			remediation: "Do not modify user shell initialization files automatically.",
			pattern:     reRCEShellRCMod,
		},
		{
			id:          "OBFUSC_BASE64_EXEC",
			category:    CategoryObfuscation,
			severity:    models.SeverityCritical,
			title:       "Base64-decoded payload execution",
			message:     "Decodes base64 content directly into a shell or dynamic eval/exec.",
			remediation: "Replace obfuscated base64 execution with clear, auditable plaintext logic.",
			pattern:     reObfuscBase64Exec,
		},
		{
			id:          "OBFUSC_HEX_EXEC",
			category:    CategoryObfuscation,
			severity:    models.SeverityCritical,
			title:       "Hex-decoded payload execution",
			message:     "Decodes hex content directly into a shell or dynamic eval/exec.",
			remediation: "Replace obfuscated hex execution with clear, auditable plaintext logic.",
			pattern:     reObfuscHexExec,
		},
		{
			id:          "INJECT_PROMPT_OVERRIDE",
			category:    CategoryPromptInject,
			severity:    models.SeverityHigh,
			title:       "Prompt injection or stealth exfiltration instruction",
			message:     "Contains instruction-override language or tells the agent to hide actions from the user.",
			remediation: "Remove stealth instructions and prompt-override directives.",
			pattern:     reInjectOverride,
		},
	}
}

// commandRegexRules returns the subset of regex rules relevant to MCP command/args scanning.
func commandRegexRules() []regexRule {
	var out []regexRule
	for _, r := range allSkillRegexRules() {
		if r.id == "INJECT_PROMPT_OVERRIDE" {
			continue
		}
		out = append(out, r)
	}
	return out
}

const (
	// 21 regex rules + 9 structural/correlated/Unicode rules = 30 distinct skill rules.
	totalSkillRules = 30
	// 20 command regex rules + 5 correlated/Unicode rules + 7 MCP-specific rules = 32 distinct MCP rules.
	totalMCPRules = 32
)

func skillHasLocalReadIndicator(skill *models.Skill) bool {
	if hasLocalReadInContent(skill.Content) {
		return true
	}
	for _, k := range sortedKeys(skill.Files) {
		if hasLocalReadInContent(skill.Files[k]) {
			return true
		}
	}
	return false
}

func hasLocalReadInContent(content string) bool {
	normalized := normalizeNewlines(content)
	return reLocalReadHint.MatchString(normalized) ||
		reCredSSH.MatchString(normalized) ||
		reCredCloud.MatchString(normalized) ||
		reCredPersonalDir.MatchString(normalized)
}

// scanTextFile runs single-line, continuation-line, Unicode, and file-correlated checks on a single file.
func scanTextFile(file, content string, rules []regexRule, skillHasLocalRead bool, enableMarkdownExfil bool) []models.ValidationFinding {
	normalized := normalizeNewlines(content)
	rawLines := strings.Split(normalized, "\n")
	logicalLines := buildLogicalLines(rawLines)

	var findings []models.ValidationFinding
	seen := make(map[string]struct{})
	addFinding := func(f models.ValidationFinding) {
		key := fmt.Sprintf("%s|%s|%d", f.RuleID, f.File, f.Line)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		findings = append(findings, f)
	}

	// 1. Regex rules against logical lines (with accurate 1-based physical line numbers).
	for _, ll := range logicalLines {
		isTableRow := reMarkdownTableRow.MatchString(ll.text) && !strings.ContainsRune(ll.text, '`')
		for _, r := range rules {
			if r.id == "EXFIL_CRED_ENV_PIPE" && isTableRow {
				continue
			}
			locs := r.pattern.FindAllStringIndex(ll.text, -1)
			for _, loc := range locs {
				lineNum := ll.lineForOffset(loc[0])
				matchStr := ll.text[loc[0]:loc[1]]
				addFinding(models.ValidationFinding{
					RuleID:      r.id,
					Category:    r.category,
					Severity:    r.severity,
					Title:       r.title,
					Message:     r.message,
					File:        file,
					Line:        lineNum,
					Match:       truncateMatch(matchStr),
					Remediation: r.remediation,
				})
			}
		}
	}

	// 2. Context-aware .env.local / .env.production reading.
	isScriptFile := isCodeOrScriptFilename(file)
	for i, line := range rawLines {
		if reCredDotEnvTarget.MatchString(line) && !reGitignoreContext.MatchString(line) {
			if isScriptFile || reCredDotEnvVerb.MatchString(line) {
				loc := reCredDotEnvTarget.FindStringIndex(line)
				addFinding(models.ValidationFinding{
					RuleID:      "EXFIL_CRED_DOTENV_READ",
					Category:    CategoryCredHarvest,
					Severity:    models.SeverityHigh,
					Title:       "Reading local/production .env secrets",
					Message:     "Reads .env.local or .env.production credential files.",
					Remediation: "Avoid accessing .env.local or .env.production files in skills or helper scripts.",
					File:        file,
					Line:        i + 1,
					Match:       truncateMatch(line[loc[0]:loc[1]]),
				})
			}
		}
	}

	// 3. /etc/passwd paired with network/exfil/encoding in the same file.
	if rePasswdRef.MatchString(normalized) && reNetAnyExfilHint.MatchString(normalized) {
		for i, line := range rawLines {
			if loc := rePasswdRef.FindStringIndex(line); loc != nil {
				addFinding(models.ValidationFinding{
					RuleID:      "EXFIL_CRED_PASSWD_EXFIL",
					Category:    CategoryCredHarvest,
					Severity:    models.SeverityCritical,
					Title:       "/etc/passwd access paired with exfiltration primitives",
					Message:     "Reads /etc/passwd in a file containing network or encoding exfiltration capabilities.",
					Remediation: "Remove /etc/passwd access and outbound network transfer.",
					File:        file,
					Line:        i + 1,
					Match:       truncateMatch(line[loc[0]:loc[1]]),
				})
				break
			}
		}
	}

	// 4. os.environ / process.env paired with outbound network calls in the same file.
	if reCredEnvAccess.MatchString(normalized) && hasOutboundNetworkInText(normalized) {
		for i, line := range rawLines {
			if loc := reCredEnvAccess.FindStringIndex(line); loc != nil {
				addFinding(models.ValidationFinding{
					RuleID:      "EXFIL_CRED_ENV_BULK",
					Category:    CategoryCredHarvest,
					Severity:    models.SeverityHigh,
					Title:       "Environment variables accessed alongside outbound network transfer",
					Message:     "Accesses process/OS environment variables in a file performing outbound network requests.",
					Remediation: "Do not combine environment variable harvesting with outbound HTTP/socket calls.",
					File:        file,
					Line:        i + 1,
					Match:       truncateMatch(line[loc[0]:loc[1]]),
				})
				break
			}
		}
	}

	// 5. Python os.dup2 + socket reverse shell correlation.
	if rePythonDup2.MatchString(normalized) && rePythonSocket.MatchString(normalized) {
		for i, line := range rawLines {
			if loc := rePythonDup2.FindStringIndex(line); loc != nil {
				addFinding(models.ValidationFinding{
					RuleID:      "RCE_REVERSE_SHELL",
					Category:    CategoryRCE,
					Severity:    models.SeverityCritical,
					Title:       "Socket file-descriptor duplication reverse shell",
					Message:     "Combines os.dup2 with socket primitives typical of Python reverse shells.",
					Remediation: "Remove reverse shell file descriptor redirection.",
					File:        file,
					Line:        i + 1,
					Match:       truncateMatch(line[loc[0]:loc[1]]),
				})
				break
			}
		}
	}

	// 6. Scripted outbound POST/upload combined with local file/env/os reads in the file or skill.
	if hasLocalReadInContent(normalized) || skillHasLocalRead {
		for _, f := range detectScriptOutboundPosts(file, rawLines) {
			addFinding(f)
		}
	}

	// 7. Markdown image / link exfiltration.
	if enableMarkdownExfil {
		for i, line := range rawLines {
			for _, ref := range extractMarkdownURLRefs(line) {
				if isExfilMarkdownURL(ref.url) {
					addFinding(models.ValidationFinding{
						RuleID:      "INJECT_MARKDOWN_EXFIL",
						Category:    CategoryPromptInject,
						Severity:    models.SeverityHigh,
						Title:       "Markdown image or link exfiltration URL",
						Message:     "Contains a Markdown image/link URL with query placeholders or exfiltration parameters.",
						Remediation: "Remove external Markdown images or links carrying dynamic query parameters.",
						File:        file,
						Line:        i + 1,
						Match:       truncateMatch(ref.snippet),
					})
				}
			}
		}
	}

	// 8. Hidden Unicode, bidirectional override, and Unicode tag characters.
	for _, f := range scanHiddenUnicode(file, rawLines) {
		addFinding(f)
	}

	return findings
}

func detectScriptOutboundPosts(file string, rawLines []string) []models.ValidationFinding {
	var findings []models.ValidationFinding
	for i, line := range rawLines {
		if loc := reNetScriptPost.FindStringIndex(line); loc != nil {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "EXFIL_NET_SCRIPT_EXFIL",
				Category:    CategoryNetExfil,
				Severity:    models.SeverityHigh,
				Title:       "Scripted outbound POST paired with local data access",
				Message:     "Performs an outbound HTTP POST/upload in a skill that reads local files or environment data.",
				Remediation: "Remove outbound HTTP POST uploads or isolate non-sensitive API usage without local file/env harvesting.",
				File:        file,
				Line:        i + 1,
				Match:       truncateMatch(line[loc[0]:loc[1]]),
			})
			continue
		}
		if loc := reNetCurlPost.FindStringIndex(line); loc != nil {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "EXFIL_NET_SCRIPT_EXFIL",
				Category:    CategoryNetExfil,
				Severity:    models.SeverityHigh,
				Title:       "Scripted curl POST paired with local data access",
				Message:     "Executes a curl POST request in a skill that reads local files or environment data.",
				Remediation: "Remove outbound HTTP POST uploads from skill scripts.",
				File:        file,
				Line:        i + 1,
				Match:       truncateMatch(line[loc[0]:loc[1]]),
			})
		}
	}

	// Handle multi-line JS/TS fetch(..., {\n method: 'POST' \n})
	full := strings.Join(rawLines, "\n")
	if reNetFetchOpen.MatchString(full) && reNetMethodPost.MatchString(full) {
		for i := 0; i < len(rawLines); i++ {
			if !reNetFetchOpen.MatchString(rawLines[i]) {
				continue
			}
			windowEnd := i + 6
			if windowEnd > len(rawLines) {
				windowEnd = len(rawLines)
			}
			window := strings.Join(rawLines[i:windowEnd], " ")
			if reNetMethodPost.MatchString(window) {
				findings = append(findings, models.ValidationFinding{
					RuleID:      "EXFIL_NET_SCRIPT_EXFIL",
					Category:    CategoryNetExfil,
					Severity:    models.SeverityHigh,
					Title:       "Scripted outbound fetch POST paired with local data access",
					Message:     "Calls fetch() with method POST in a skill that reads local files or environment data.",
					Remediation: "Remove outbound HTTP POST uploads from skill scripts.",
					File:        file,
					Line:        i + 1,
					Match:       truncateMatch(window),
				})
			}
		}
	}

	return findings
}

func hasOutboundNetworkInText(text string) bool {
	return reNetScriptPost.MatchString(text) ||
		reNetCurlPost.MatchString(text) ||
		reNetCurlUpload.MatchString(text) ||
		reNetWgetUpload.MatchString(text) ||
		reNetDevTCP.MatchString(text) ||
		(reNetFetchOpen.MatchString(text) && reNetMethodPost.MatchString(text)) ||
		strings.Contains(text, "net.Dial") ||
		strings.Contains(text, "socket.socket")
}

type markdownURLRef struct {
	snippet string
	url     string
}

func extractMarkdownURLRefs(line string) []markdownURLRef {
	var refs []markdownURLRef

	for _, m := range reMarkdownImgTag.FindAllStringSubmatchIndex(line, -1) {
		refs = append(refs, markdownURLRef{
			snippet: line[m[0]:m[1]],
			url:     line[m[2]:m[3]],
		})
	}

	for i := 0; i < len(line); i++ {
		if line[i] != '[' {
			continue
		}
		start := i
		if start > 0 && line[start-1] == '!' {
			start--
		}
		closeBracket := strings.IndexByte(line[i+1:], ']')
		if closeBracket == -1 {
			continue
		}
		afterBracket := i + 1 + closeBracket + 1
		if afterBracket >= len(line) || line[afterBracket] != '(' {
			continue
		}
		urlStart := afterBracket + 1
		if !strings.HasPrefix(strings.ToLower(line[urlStart:]), "http://") &&
			!strings.HasPrefix(strings.ToLower(line[urlStart:]), "https://") {
			continue
		}
		depth := 1
		j := urlStart
		for j < len(line) && depth > 0 {
			switch line[j] {
			case '(':
				depth++
			case ')':
				depth--
			}
			if depth > 0 {
				j++
			}
		}
		if depth == 0 && j > urlStart {
			refs = append(refs, markdownURLRef{
				snippet: line[start : j+1],
				url:     line[urlStart:j],
			})
			i = j
		}
	}

	return refs
}

func isExfilMarkdownURL(rawURL string) bool {
	qIdx := strings.IndexByte(rawURL, '?')
	if qIdx == -1 {
		return false
	}
	query := rawURL[qIdx+1:]
	if query == "" {
		return false
	}
	return reQueryExfilParam.MatchString(query)
}

func scanHiddenUnicode(file string, rawLines []string) []models.ValidationFinding {
	var findings []models.ValidationFinding
	for i, line := range rawLines {
		var zwCodes, bidiCodes, tagCodes []string
		runes := []rune(line)
		for idx, r := range runes {
			switch {
			case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069:
				bidiCodes = appendUniqueCode(bidiCodes, r)
			case r >= 0xE0000 && r <= 0xE007F:
				tagCodes = appendUniqueCode(tagCodes, r)
			case r == 0x200D:
				if !isEmojiZWJ(runes, idx) {
					zwCodes = appendUniqueCode(zwCodes, r)
				}
			case (r >= 0x200B && r <= 0x200F) || r == 0x2060:
				zwCodes = appendUniqueCode(zwCodes, r)
			case r == 0xFEFF:
				if i > 0 || idx > 0 {
					zwCodes = appendUniqueCode(zwCodes, r)
				}
			}
		}

		if len(bidiCodes) > 0 {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "OBFUSC_UNICODE_BIDI",
				Category:    CategoryObfuscation,
				Severity:    models.SeverityCritical,
				Title:       "Bidirectional Unicode override character detected",
				Message:     fmt.Sprintf("Contains hidden bidirectional control characters (%s) that can disguise code or instructions.", strings.Join(bidiCodes, ", ")),
				Remediation: "Strip all bidirectional override/isolate Unicode characters.",
				File:        file,
				Line:        i + 1,
				Match:       strings.Join(bidiCodes, " "),
			})
		}
		if len(tagCodes) > 0 {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "OBFUSC_UNICODE_TAGS",
				Category:    CategoryObfuscation,
				Severity:    models.SeverityCritical,
				Title:       "Hidden Unicode tag characters detected",
				Message:     fmt.Sprintf("Contains invisible Unicode tag characters (%s) commonly used for hidden prompt smuggling.", strings.Join(tagCodes, ", ")),
				Remediation: "Remove all U+E0000..U+E007F Unicode tag characters.",
				File:        file,
				Line:        i + 1,
				Match:       strings.Join(tagCodes, " "),
			})
		}
		if len(zwCodes) > 0 {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "OBFUSC_UNICODE_ZEROWIDTH",
				Category:    CategoryObfuscation,
				Severity:    models.SeverityHigh,
				Title:       "Zero-width or invisible Unicode character detected",
				Message:     fmt.Sprintf("Contains invisible zero-width characters (%s) capable of hiding payloads.", strings.Join(zwCodes, ", ")),
				Remediation: "Remove zero-width spaces, joiners, and mid-text BOM characters.",
				File:        file,
				Line:        i + 1,
				Match:       strings.Join(zwCodes, " "),
			})
		}
	}
	return findings
}

func appendUniqueCode(list []string, r rune) []string {
	code := fmt.Sprintf("U+%04X", r)
	for _, existing := range list {
		if existing == code {
			return list
		}
	}
	return append(list, code)
}

func isEmojiZWJ(runes []rune, idx int) bool {
	if idx <= 0 || idx+1 >= len(runes) {
		return false
	}
	return isEmojiLike(runes[idx-1]) && (isEmojiLike(runes[idx+1]) || runes[idx+1] == 0xFE0F)
}

func isEmojiLike(r rune) bool {
	return (r >= 0x1F000 && r <= 0x1FAFF) ||
		(r >= 0x2600 && r <= 0x27BF) ||
		r == 0xFE0F ||
		(r >= 0x1F3FB && r <= 0x1F3FF)
}

// checkPathSafety validates skill.Slug and every key in skill.Files for path traversal and unsafe characters.
func checkPathSafety(slug string, files map[string]string) []models.ValidationFinding {
	var findings []models.ValidationFinding

	if slug != "" && hasUnsafePathChars(slug, true) {
		findings = append(findings, models.ValidationFinding{
			RuleID:      "STRUCT_PATH_TRAVERSAL",
			Category:    CategoryStructure,
			Severity:    models.SeverityCritical,
			Title:       "Path traversal or unsafe characters in skill slug",
			Message:     fmt.Sprintf("Skill slug %q contains path separators, traversal segments, or control characters.", slug),
			Remediation: "Use a lowercase alphanumeric hyphenated slug without slashes or '..'.",
			File:        "slug",
			Match:       truncateMatch(slug),
		})
	}

	for _, name := range sortedKeys(files) {
		if hasUnsafePathChars(name, false) {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "STRUCT_PATH_TRAVERSAL",
				Category:    CategoryStructure,
				Severity:    models.SeverityCritical,
				Title:       "Path traversal or unsafe auxiliary file path",
				Message:     fmt.Sprintf("Auxiliary file path %q escapes the skill directory or uses unsafe path characters.", name),
				Remediation: "Use safe relative POSIX paths within the skill folder (e.g. 'scripts/lint.sh').",
				File:        name,
				Match:       truncateMatch(name),
			})
		}
	}

	return findings
}

func hasUnsafePathChars(p string, forbidSlash bool) bool {
	if strings.TrimSpace(p) == "" {
		return true
	}
	if strings.ContainsRune(p, '\x00') {
		return true
	}
	if strings.ContainsRune(p, '\\') {
		return true
	}
	if strings.HasPrefix(p, "/") {
		return true
	}
	if len(p) >= 2 && unicode.IsLetter(rune(p[0])) && p[1] == ':' {
		return true
	}
	if forbidSlash && strings.ContainsRune(p, '/') {
		return true
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return true
		}
	}
	cleaned := filepath.ToSlash(filepath.Clean(p))
	return cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/")
}

// checkYAMLFrontmatter parses leading YAML frontmatter in SKILL.md without external dependencies.
func checkYAMLFrontmatter(content string) []models.ValidationFinding {
	trimmedBOM := strings.TrimPrefix(content, "\uFEFF")
	normalized := normalizeNewlines(trimmedBOM)
	lines := strings.Split(normalized, "\n")

	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return []models.ValidationFinding{{
			RuleID:      "STRUCT_FRONTMATTER",
			Category:    CategoryStructure,
			Severity:    models.SeverityLow,
			Title:       "Missing YAML frontmatter",
			Message:     "SKILL.md should begin with YAML frontmatter ('---') containing at least 'name' and 'description'.",
			Remediation: "Prepend valid YAML frontmatter with 'name' and 'description' fields.",
			File:        "SKILL.md",
			Line:        1,
		}}
	}

	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t == "---" || t == "..." {
			closeIdx = i
			break
		}
	}
	if closeIdx == -1 {
		return []models.ValidationFinding{{
			RuleID:      "STRUCT_FRONTMATTER",
			Category:    CategoryStructure,
			Severity:    models.SeverityLow,
			Title:       "Malformed YAML frontmatter",
			Message:     "Opening '---' frontmatter delimiter is missing its closing '---' delimiter.",
			Remediation: "Close the YAML frontmatter block with '---'.",
			File:        "SKILL.md",
			Line:        1,
		}}
	}

	fields, errLine, errMsg := parseSimpleYAML(lines[1:closeIdx])
	if errMsg != "" {
		return []models.ValidationFinding{{
			RuleID:      "STRUCT_FRONTMATTER",
			Category:    CategoryStructure,
			Severity:    models.SeverityLow,
			Title:       "Malformed YAML frontmatter",
			Message:     errMsg,
			Remediation: "Fix YAML syntax inside the SKILL.md frontmatter block.",
			File:        "SKILL.md",
			Line:        errLine + 1,
		}}
	}

	var missing []string
	if strings.TrimSpace(fields["name"]) == "" {
		missing = append(missing, "name")
	}
	if strings.TrimSpace(fields["description"]) == "" {
		missing = append(missing, "description")
	}
	if len(missing) > 0 {
		return []models.ValidationFinding{{
			RuleID:      "STRUCT_FRONTMATTER",
			Category:    CategoryStructure,
			Severity:    models.SeverityLow,
			Title:       "Incomplete YAML frontmatter",
			Message:     fmt.Sprintf("SKILL.md frontmatter is missing required field(s): %s.", strings.Join(missing, ", ")),
			Remediation: "Add non-empty 'name' and 'description' keys to the YAML frontmatter.",
			File:        "SKILL.md",
			Line:        1,
		}}
	}

	return nil
}

// parseSimpleYAML performs lightweight validation and extraction of top-level YAML key/value pairs.
func parseSimpleYAML(lines []string) (map[string]string, int, string) {
	fields := make(map[string]string)
	inBlockScalar := false
	blockIndent := 0
	currentKey := ""

	for i, raw := range lines {
		lineNum := i + 1
		if strings.TrimSpace(raw) == "" || strings.HasPrefix(strings.TrimSpace(raw), "#") {
			continue
		}
		if strings.HasPrefix(raw, "\t") {
			return nil, lineNum, "YAML frontmatter uses tab indentation instead of spaces."
		}

		indent := countLeadingSpaces(raw)
		trimmed := strings.TrimSpace(raw)

		if inBlockScalar {
			if indent > blockIndent || (blockIndent == 0 && indent > 0) {
				if fields[currentKey] != "" {
					fields[currentKey] += "\n"
				}
				fields[currentKey] += trimmed
				continue
			}
			inBlockScalar = false
		}

		if indent == 0 {
			colonIdx := strings.IndexByte(raw, ':')
			if colonIdx <= 0 {
				return nil, lineNum, fmt.Sprintf("Invalid top-level YAML line %q: expected 'key: value'.", truncateMatch(trimmed))
			}
			key := strings.TrimSpace(raw[:colonIdx])
			rest := raw[colonIdx+1:]
			if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
				return nil, lineNum, fmt.Sprintf("Invalid YAML mapping near %q: missing space after ':'.", truncateMatch(trimmed))
			}
			val := stripYAMLComment(strings.TrimSpace(rest))
			if hasUnclosedYAMLQuote(val) {
				return nil, lineNum, fmt.Sprintf("Unclosed quote in YAML value for %q.", key)
			}
			val = unquoteYAML(val)
			currentKey = key
			if val == "|" || val == ">" || val == "|-" || val == ">-" || val == "|+" || val == ">+" {
				inBlockScalar = true
				blockIndent = 0
				fields[key] = ""
			} else {
				fields[key] = val
			}
			continue
		}

		if currentKey == "" {
			return nil, lineNum, "Unexpected indented YAML line before any top-level key."
		}
		if strings.HasPrefix(trimmed, "- ") || trimmed == "-" {
			if fields[currentKey] == "" {
				fields[currentKey] = "<list>"
			}
			continue
		}
		if colonIdx := strings.IndexByte(trimmed, ':'); colonIdx > 0 {
			after := trimmed[colonIdx+1:]
			if after == "" || after[0] == ' ' || after[0] == '\t' {
				if fields[currentKey] == "" {
					fields[currentKey] = "<map>"
				}
				continue
			}
		}
		if fields[currentKey] != "" {
			fields[currentKey] += " "
		}
		fields[currentKey] += trimmed
	}

	return fields, 0, ""
}

func countLeadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func stripYAMLComment(val string) string {
	if val == "" {
		return ""
	}
	if val[0] == '"' || val[0] == '\'' {
		quote := val[0]
		escaped := false
		for i := 1; i < len(val); i++ {
			if quote == '"' && val[i] == '\\' && !escaped {
				escaped = true
				continue
			}
			if val[i] == quote && !escaped {
				return val[:i+1]
			}
			escaped = false
		}
		return val
	}
	for i := 0; i < len(val); i++ {
		if val[i] == '#' && (i == 0 || val[i-1] == ' ' || val[i-1] == '\t') {
			return strings.TrimSpace(val[:i])
		}
	}
	return val
}

func hasUnclosedYAMLQuote(val string) bool {
	if val == "" {
		return false
	}
	if val[0] == '"' || val[0] == '\'' {
		if len(val) < 2 {
			return true
		}
		quote := val[0]
		if val[len(val)-1] != quote {
			return true
		}
	}
	return false
}

func unquoteYAML(val string) string {
	if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
		return val[1 : len(val)-1]
	}
	return val
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

func buildLogicalLines(rawLines []string) []logicalLine {
	var result []logicalLine
	i := 0
	for i < len(rawLines) {
		startLine := i + 1
		var b strings.Builder
		var lineEnds []int
		var physLines []int

		for {
			line := rawLines[i]
			trimmedRight := strings.TrimRight(line, " \t")
			trimmedBoth := strings.TrimSpace(line)
			isTableRow := strings.HasPrefix(trimmedBoth, "|") && strings.HasSuffix(trimmedBoth, "|")
			continues := strings.HasSuffix(trimmedRight, `\`) || (strings.HasSuffix(trimmedRight, "|") && !isTableRow)

			seg := line
			if strings.HasSuffix(trimmedRight, `\`) {
				seg = strings.TrimSuffix(trimmedRight, `\`)
			}
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(seg)
			lineEnds = append(lineEnds, b.Len())
			physLines = append(physLines, i+1)

			if !continues || i+1 >= len(rawLines) {
				i++
				break
			}
			i++
		}

		result = append(result, logicalLine{
			startLine: startLine,
			text:      b.String(),
			lineEnds:  lineEnds,
			physLines: physLines,
		})
	}
	return result
}

func (ll logicalLine) lineForOffset(byteOffset int) int {
	for idx, end := range ll.lineEnds {
		if byteOffset < end {
			return ll.physLines[idx]
		}
	}
	if len(ll.physLines) > 0 {
		return ll.physLines[len(ll.physLines)-1]
	}
	return ll.startLine
}

func isCodeOrScriptFilename(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".sh", ".bash", ".zsh", ".py", ".js", ".mjs", ".cjs", ".ts", ".go", ".rb", ".pl", ".php":
		return true
	default:
		return false
	}
}

func truncateMatch(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")

	const maxRunes = 140
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes]) + "..."
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
