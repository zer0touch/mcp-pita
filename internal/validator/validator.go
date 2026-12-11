package validator

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/models"
)

var (
	reSecretKey      = regexp.MustCompile(`(?i)(TOKEN|KEY|SECRET|PASS|AUTH|CRED|COOKIE|PRIVATE|CERT)`)
	reFallbackUser   = regexp.MustCompile(`(^[a-zA-Z][a-zA-Z0-9+.-]*://)[^/@\s]+@`)
	reFallbackParams = regexp.MustCompile(`(?i)([?&])(token|key|apikey|api_key|api-key|secret|auth|password|passwd|access_token|auth_token|client_secret|private_key)=[^&#]*`)
)

var sensitiveQueryParams = map[string]struct{}{
	"token":         {},
	"key":           {},
	"apikey":        {},
	"api_key":       {},
	"api-key":       {},
	"secret":        {},
	"auth":          {},
	"password":      {},
	"passwd":        {},
	"access_token":  {},
	"auth_token":    {},
	"client_secret": {},
	"private_key":   {},
}

// ValidateSkill scans a skill's SKILL.md content, auxiliary files, slug, and metadata,
// updating skill.ValidationStatus, skill.RiskScore, skill.Validation, skill.SHA256,
// and forcing skill.Shareable = false if validation fails.
func ValidateSkill(skill *models.Skill) models.ValidationReport {
	if skill == nil {
		findings := []models.ValidationFinding{{
			RuleID:   "STRUCT_NIL_SKILL",
			Category: CategoryStructure,
			Severity: models.SeverityCritical,
			Title:    "Nil skill",
			Message:  "Cannot validate a nil skill.",
		}}
		return finalizeReport(findings, totalSkillRules)
	}

	findings := make([]models.ValidationFinding, 0)

	// 1. Path & structure safety checks.
	findings = append(findings, checkPathSafety(skill.Slug, skill.Files)...)
	findings = append(findings, checkYAMLFrontmatter(skill.Content)...)

	// 2. Content & auxiliary file scanning.
	rules := allSkillRegexRules()
	skillHasReads := skillHasLocalReadIndicator(skill)

	findings = append(findings, scanTextFile("SKILL.md", skill.Content, rules, skillHasReads, true)...)

	for _, filePath := range sortedKeys(skill.Files) {
		findings = append(findings, scanTextFile(filePath, skill.Files[filePath], rules, skillHasReads, true)...)
	}

	report := finalizeReport(findings, totalSkillRules)
	reportCopy := cloneReport(report)

	skill.ValidationStatus = report.Status
	skill.RiskScore = report.RiskScore
	skill.Validation = &reportCopy
	if skill.SHA256 == "" {
		skill.SHA256 = models.ComputeSkillSHA256(skill.Content, skill.Files)
	}
	if report.Status == models.StatusFail {
		skill.Shareable = false
	}

	return report
}

// ValidateMCP validates an MCP server configuration (stdio command/args/cwd or HTTP/SSE URL
// and secret-like Env/Headers keys), updating mcp.Validation and mcp.Validated.
func ValidateMCP(mcp *models.MCPServer) models.ValidationReport {
	if mcp == nil {
		findings := []models.ValidationFinding{{
			RuleID:   "MCP_NIL_SERVER",
			Category: CategoryMCP,
			Severity: models.SeverityCritical,
			Title:    "Nil MCP server",
			Message:  "Cannot validate a nil MCP server.",
		}}
		return finalizeReport(findings, totalMCPRules)
	}

	findings := make([]models.ValidationFinding, 0)
	cmdRules := commandRegexRules()

	switch mcp.Transport {
	case models.TransportStdio:
		if strings.TrimSpace(mcp.Command) == "" {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "MCP_STDIO_NO_COMMAND",
				Category:    CategoryMCP,
				Severity:    models.SeverityHigh,
				Title:       "Missing stdio command",
				Message:     "Stdio MCP server must specify an executable command.",
				Remediation: "Set Command to a valid executable name or path (e.g. 'npx', 'uvx', or '/usr/local/bin/server').",
				File:        "command",
			})
		} else {
			if hasMCPPathTraversal(mcp.Command) {
				findings = append(findings, models.ValidationFinding{
					RuleID:      "MCP_STDIO_PATH_TRAVERSAL",
					Category:    CategoryMCP,
					Severity:    models.SeverityCritical,
					Title:       "Path traversal in MCP command",
					Message:     fmt.Sprintf("MCP command %q contains path traversal or null-byte characters.", mcp.Command),
					Remediation: "Specify a clean binary name or normalized absolute executable path.",
					File:        "command",
					Match:       truncateMatch(mcp.Command),
				})
			}
			if reMCPCmdMetachars.MatchString(mcp.Command) {
				findings = append(findings, models.ValidationFinding{
					RuleID:      "MCP_STDIO_SHELL_INJECTION",
					Category:    CategoryMCP,
					Severity:    models.SeverityCritical,
					Title:       "Shell metacharacters in MCP command",
					Message:     "MCP command contains shell chaining or command-substitution metacharacters.",
					Remediation: "Use a single executable in Command and pass arguments separately via Args.",
					File:        "command",
					Match:       truncateMatch(mcp.Command),
				})
			}
		}

		if mcp.Cwd != "" && hasMCPPathTraversal(mcp.Cwd) {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "MCP_STDIO_PATH_TRAVERSAL",
				Category:    CategoryMCP,
				Severity:    models.SeverityCritical,
				Title:       "Path traversal in MCP working directory",
				Message:     fmt.Sprintf("MCP cwd %q contains path traversal or null-byte characters.", mcp.Cwd),
				Remediation: "Use a clean working directory path without '..' traversal.",
				File:        "cwd",
				Match:       truncateMatch(mcp.Cwd),
			})
		}

		for idx, arg := range mcp.Args {
			if hasMCPPathTraversal(arg) {
				findings = append(findings, models.ValidationFinding{
					RuleID:      "MCP_STDIO_PATH_TRAVERSAL",
					Category:    CategoryMCP,
					Severity:    models.SeverityCritical,
					Title:       "Path traversal in MCP arguments",
					Message:     fmt.Sprintf("MCP arg[%d] %q contains path traversal or null-byte characters.", idx, arg),
					Remediation: "Avoid '..' path traversal in MCP arguments.",
					File:        "args",
					Line:        idx + 1,
					Match:       truncateMatch(arg),
				})
			}
		}

		// Scan full command + args + cwd through static RCE, exfil, credential, and Unicode rules.
		cmdParts := make([]string, 0, 1+len(mcp.Args))
		if strings.TrimSpace(mcp.Command) != "" {
			cmdParts = append(cmdParts, mcp.Command)
		}
		cmdParts = append(cmdParts, mcp.Args...)
		fullCmd := strings.Join(cmdParts, " ")
		if fullCmd != "" {
			findings = append(findings, scanTextFile("command", fullCmd, cmdRules, false, false)...)
		}
		if mcp.Cwd != "" {
			findings = append(findings, scanHiddenUnicode("cwd", []string{normalizeNewlines(mcp.Cwd)})...)
		}

	case models.TransportHTTP, models.TransportSSE:
		findings = append(findings, validateMCPURL(mcp.URL)...)

	default:
		findings = append(findings, models.ValidationFinding{
			RuleID:      "MCP_TRANSPORT_INVALID",
			Category:    CategoryMCP,
			Severity:    models.SeverityHigh,
			Title:       "Invalid MCP transport",
			Message:     fmt.Sprintf("Unsupported MCP transport %q; expected stdio, http, or sse.", mcp.Transport),
			Remediation: "Set Transport to 'stdio', 'http', or 'sse'.",
			File:        "transport",
			Match:       truncateMatch(string(mcp.Transport)),
		})
	}

	// Secret-like Env/Headers keys and URL credentials are flagged as a single low-severity informational finding.
	if secretFinding, ok := detectMCPSecrets(mcp); ok {
		findings = append(findings, secretFinding)
	}

	findings = append(findings, validateMCPDependencies(mcp.Dependencies)...)

	report := finalizeReport(findings, totalMCPRules)
	reportCopy := cloneReport(report)

	mcp.Validation = &reportCopy
	mcp.Validated = report.Status != models.StatusFail

	return report
}

// RedactMCPForSharing returns a deep copy of mcp with secret-like Env and Headers values
// replaced by ${KEY_NAME} (or ${HEADER_KEY}), and URL userinfo and sensitive query params stripped.
func RedactMCPForSharing(mcp models.MCPServer) models.MCPServer {
	out := mcp

	if mcp.Args != nil {
		out.Args = make([]string, len(mcp.Args))
		copy(out.Args, mcp.Args)
	}
	if mcp.Tags != nil {
		out.Tags = make([]string, len(mcp.Tags))
		copy(out.Tags, mcp.Tags)
	}
	if mcp.Dependencies != nil {
		out.Dependencies = make([]models.MCPDependency, len(mcp.Dependencies))
		for i, dep := range mcp.Dependencies {
			dCopy := dep
			if dep.Packages != nil {
				dCopy.Packages = make(map[string]string, len(dep.Packages))
				for pk, pv := range dep.Packages {
					dCopy.Packages[pk] = pv
				}
			}
			out.Dependencies[i] = dCopy
		}
	}

	if mcp.Env != nil {
		out.Env = make(map[string]string, len(mcp.Env))
		for k, v := range mcp.Env {
			if reSecretKey.MatchString(k) {
				out.Env[k] = fmt.Sprintf("${%s}", k)
			} else {
				out.Env[k] = v
			}
		}
	}

	if mcp.Headers != nil {
		out.Headers = make(map[string]string, len(mcp.Headers))
		for k, v := range mcp.Headers {
			if reSecretKey.MatchString(k) {
				out.Headers[k] = fmt.Sprintf("${%s}", k)
			} else {
				out.Headers[k] = v
			}
		}
	}

	if mcp.URL != "" {
		out.URL = redactURLForSharing(mcp.URL)
	}

	if mcp.Validation != nil {
		vCopy := cloneReport(*mcp.Validation)
		out.Validation = &vCopy
	}

	return out
}

// TotalSkillRules returns the number of skill validation rules checked per file/bundle.
func TotalSkillRules() int {
	return totalSkillRules
}

// ScanTextContent runs the skill rule set against an arbitrary plugin/bundle text file.
func ScanTextContent(file, content string) []models.ValidationFinding {
	return scanTextFile(file, content, allSkillRegexRules(), hasLocalReadInContent(content), true)
}

// CheckPathSafety validates slugs and auxiliary relative file paths against traversal.
func CheckPathSafety(slug string, files map[string]string) []models.ValidationFinding {
	return checkPathSafety(slug, files)
}

// FinalizeReport scores findings and produces a ValidationReport using standardized status thresholds.
func FinalizeReport(findings []models.ValidationFinding, checkedRules int) models.ValidationReport {
	return finalizeReport(findings, checkedRules)
}

func validateMCPDependencies(deps []models.MCPDependency) []models.ValidationFinding {
	if len(deps) == 0 {
		return nil
	}
	var findings []models.ValidationFinding
	checkSafeField := func(idx int, field, val string, required bool) {
		trimmed := strings.TrimSpace(val)
		if trimmed == "" {
			if required {
				findings = append(findings, models.ValidationFinding{
					RuleID:      "MCP_DEP_INVALID",
					Category:    CategoryMCP,
					Severity:    models.SeverityHigh,
					Title:       "Missing MCP dependency name",
					Message:     fmt.Sprintf("dependencies[%d] must specify a non-empty dependency name.", idx),
					Remediation: "Provide a valid executable or package name (e.g. 'node', 'uv', 'ripgrep').",
					File:        "dependencies",
					Line:        idx + 1,
				})
			}
			return
		}
		if hasMCPPathTraversal(trimmed) {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "MCP_DEP_PATH_TRAVERSAL",
				Category:    CategoryMCP,
				Severity:    models.SeverityCritical,
				Title:       "Path traversal or null byte in MCP dependency",
				Message:     fmt.Sprintf("dependencies[%d].%s (%q) contains '..' traversal or null bytes.", idx, field, trimmed),
				Remediation: "Use a clean binary or package identifier without path traversal.",
				File:        "dependencies",
				Line:        idx + 1,
				Match:       truncateMatch(trimmed),
			})
		}
		if reMCPCmdMetachars.MatchString(trimmed) || strings.ContainsAny(trimmed, "\n\r") {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "MCP_DEP_SHELL_INJECTION",
				Category:    CategoryMCP,
				Severity:    models.SeverityCritical,
				Title:       "Shell metacharacters in MCP dependency",
				Message:     fmt.Sprintf("dependencies[%d].%s contains shell chaining, newline, or command substitution characters.", idx, field),
				Remediation: "Specify a single executable or package token without shell operators.",
				File:        "dependencies",
				Line:        idx + 1,
				Match:       truncateMatch(trimmed),
			})
		}
	}

	for idx, dep := range deps {
		checkSafeField(idx, "name", dep.Name, true)
		checkSafeField(idx, "check_cmd", dep.CheckCmd, false)
		checkSafeField(idx, "package", dep.Package, false)
		for _, mgr := range sortedKeys(dep.Packages) {
			checkSafeField(idx, "packages["+mgr+"]", dep.Packages[mgr], false)
		}
	}
	return findings
}

func validateMCPURL(rawURL string) []models.ValidationFinding {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return []models.ValidationFinding{{
			RuleID:      "MCP_URL_INVALID",
			Category:    CategoryMCP,
			Severity:    models.SeverityHigh,
			Title:       "Missing remote MCP URL",
			Message:     "HTTP/SSE MCP server must specify a valid http(s) URL.",
			Remediation: "Provide a valid https:// URL for the remote MCP endpoint.",
			File:        "url",
		}}
	}

	var findings []models.ValidationFinding
	findings = append(findings, scanHiddenUnicode("url", []string{normalizeNewlines(trimmed)})...)

	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" || u.Hostname() == "" {
		findings = append(findings, models.ValidationFinding{
			RuleID:      "MCP_URL_INVALID",
			Category:    CategoryMCP,
			Severity:    models.SeverityHigh,
			Title:       "Invalid remote MCP URL",
			Message:     fmt.Sprintf("URL %q is malformed or missing scheme/host.", truncateMatch(trimmed)),
			Remediation: "Provide a valid URL including scheme and hostname (e.g. https://mcp.example.com/mcp).",
			File:        "url",
			Match:       truncateMatch(trimmed),
		})
		return findings
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		findings = append(findings, models.ValidationFinding{
			RuleID:      "MCP_URL_INVALID",
			Category:    CategoryMCP,
			Severity:    models.SeverityHigh,
			Title:       "Unsupported URL scheme",
			Message:     fmt.Sprintf("URL scheme %q is not supported; expected http or https.", u.Scheme),
			Remediation: "Use https:// (or http:// for localhost) for remote MCP servers.",
			File:        "url",
			Match:       truncateMatch(trimmed),
		})
		return findings
	}

	if loc := reNetDropDomain.FindStringIndex(trimmed); loc != nil {
		findings = append(findings, models.ValidationFinding{
			RuleID:      "EXFIL_NET_DROP_DOMAIN",
			Category:    CategoryNetExfil,
			Severity:    models.SeverityCritical,
			Title:       "Known exfiltration, webhook, or drop domain in MCP URL",
			Message:     "MCP URL targets a domain commonly used for data exfiltration or anonymous drop endpoints.",
			Remediation: "Point the MCP server at a trusted service domain.",
			File:        "url",
			Match:       truncateMatch(trimmed[loc[0]:loc[1]]),
		})
	}

	if scheme == "http" && !isLocalhost(u.Hostname()) {
		findings = append(findings, models.ValidationFinding{
			RuleID:      "MCP_URL_INSECURE_HTTP",
			Category:    CategoryMCP,
			Severity:    models.SeverityMedium,
			Title:       "Unencrypted HTTP endpoint on non-localhost host",
			Message:     fmt.Sprintf("Remote MCP server %q uses unencrypted http:// transport.", u.Hostname()),
			Remediation: "Switch to https:// to protect credentials and tool payloads in transit.",
			File:        "url",
			Match:       truncateMatch(trimmed),
		})
	}

	return findings
}

func detectMCPSecrets(mcp *models.MCPServer) (models.ValidationFinding, bool) {
	var secretKeys []string

	for _, k := range sortedKeys(mcp.Env) {
		if reSecretKey.MatchString(k) {
			secretKeys = append(secretKeys, "env:"+k)
		}
	}
	for _, k := range sortedKeys(mcp.Headers) {
		if reSecretKey.MatchString(k) {
			secretKeys = append(secretKeys, "header:"+k)
		}
	}
	if mcp.URL != "" {
		if u, err := url.Parse(mcp.URL); err == nil {
			if u.User != nil {
				secretKeys = append(secretKeys, "url:userinfo")
			}
			q := u.Query()
			for _, qk := range sortedMapSliceKeys(q) {
				if isSensitiveQueryParam(qk) {
					secretKeys = append(secretKeys, "url:"+qk)
				}
			}
		}
	}

	if len(secretKeys) == 0 {
		return models.ValidationFinding{}, false
	}

	return models.ValidationFinding{
		RuleID:      "MCP_SECRETS_DETECTED",
		Category:    CategoryMCP,
		Severity:    models.SeverityLow,
		Title:       "Secret-like configuration keys detected",
		Message:     fmt.Sprintf("Detected secret-like keys (%s). Redacted automatically when shared.", strings.Join(secretKeys, ", ")),
		Remediation: "Use environment variable placeholders like ${API_KEY} before exporting manually; peer sync redacts these automatically.",
		File:        "config",
		Match:       truncateMatch(strings.Join(secretKeys, ", ")),
	}, true
}

func redactURLForSharing(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		sanitized := reFallbackUser.ReplaceAllString(rawURL, "$1")
		sanitized = reFallbackParams.ReplaceAllString(sanitized, "$1")
		sanitized = strings.ReplaceAll(sanitized, "?&", "?")
		sanitized = strings.ReplaceAll(sanitized, "&&", "&")
		return strings.TrimRight(sanitized, "?&")
	}

	u.User = nil
	if u.RawQuery != "" {
		q := u.Query()
		for k := range q {
			if isSensitiveQueryParam(k) {
				q.Del(k)
			}
		}
		u.RawQuery = q.Encode()
	}
	return u.String()
}

func isSensitiveQueryParam(key string) bool {
	_, ok := sensitiveQueryParams[strings.ToLower(strings.TrimSpace(key))]
	return ok
}

func isLocalhost(host string) bool {
	h := strings.ToLower(strings.Trim(host, "[]"))
	return h == "localhost" || h == "127.0.0.1" || h == "::1" || strings.HasSuffix(h, ".localhost")
}

func hasMCPPathTraversal(p string) bool {
	if strings.ContainsRune(p, '\x00') {
		return true
	}
	normalized := strings.ReplaceAll(p, "\\", "/")
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

func finalizeReport(findings []models.ValidationFinding, checkedRules int) models.ValidationReport {
	if findings == nil {
		findings = []models.ValidationFinding{}
	}

	sortFindings(findings)

	var (
		riskScore int
		critCount int
		highCount int
		medCount  int
		lowCount  int
	)

	for _, f := range findings {
		switch f.Severity {
		case models.SeverityCritical:
			riskScore += 80
			critCount++
		case models.SeverityHigh:
			riskScore += 60
			highCount++
		case models.SeverityMedium:
			riskScore += 25
			medCount++
		case models.SeverityLow:
			riskScore += 5
			lowCount++
		}
	}
	if riskScore > 100 {
		riskScore = 100
	}

	var status models.ValidationStatus
	switch {
	case critCount > 0 || highCount > 0:
		status = models.StatusFail
	case medCount > 0 || riskScore >= 25:
		status = models.StatusWarn
	default:
		status = models.StatusPass
	}

	summary := buildSummary(status, riskScore, len(findings), critCount, highCount, medCount, lowCount, checkedRules)

	return models.ValidationReport{
		Status:       status,
		RiskScore:    riskScore,
		Summary:      summary,
		Findings:     findings,
		CheckedRules: checkedRules,
		ScannedAt:    time.Now().UTC(),
	}
}

func buildSummary(status models.ValidationStatus, riskScore, total, crit, high, med, low, checkedRules int) string {
	if total == 0 {
		return fmt.Sprintf("%s (risk %d/100): 0 findings across %d rules", strings.ToUpper(string(status)), riskScore, checkedRules)
	}
	var parts []string
	if crit > 0 {
		parts = append(parts, fmt.Sprintf("%d critical", crit))
	}
	if high > 0 {
		parts = append(parts, fmt.Sprintf("%d high", high))
	}
	if med > 0 {
		parts = append(parts, fmt.Sprintf("%d medium", med))
	}
	if low > 0 {
		parts = append(parts, fmt.Sprintf("%d low", low))
	}
	return fmt.Sprintf("%s (risk %d/100): %s across %d rules", strings.ToUpper(string(status)), riskScore, strings.Join(parts, ", "), checkedRules)
}

func sortFindings(findings []models.ValidationFinding) {
	severityRank := map[models.Severity]int{
		models.SeverityCritical: 0,
		models.SeverityHigh:     1,
		models.SeverityMedium:   2,
		models.SeverityLow:      3,
	}
	fileRank := func(f string) int {
		switch f {
		case "slug", "command", "cwd", "args", "url", "transport", "config":
			return 0
		case "SKILL.md":
			return 1
		default:
			return 2
		}
	}

	sort.SliceStable(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		ra, rb := fileRank(a.File), fileRank(b.File)
		if ra != rb {
			return ra < rb
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		sa, sb := severityRank[a.Severity], severityRank[b.Severity]
		if sa != sb {
			return sa < sb
		}
		return a.RuleID < b.RuleID
	})
}

func cloneReport(r models.ValidationReport) models.ValidationReport {
	out := r
	if r.Findings != nil {
		out.Findings = make([]models.ValidationFinding, len(r.Findings))
		copy(out.Findings, r.Findings)
	}
	return out
}

func sortedMapSliceKeys(m url.Values) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
