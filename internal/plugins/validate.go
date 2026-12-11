package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

const pluginExtraRules = 8

var reKebabName = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// ValidatePlugin runs structural, Antigravity manifest, embedded MCP/skill/rule/agent/hook security checks,
// computes SHA256, updates ValidationStatus/RiskScore/Validation, and clears Shareable on StatusFail.
func ValidatePlugin(p *models.AntigravityPlugin) models.ValidationReport {
	if p == nil {
		return validator.FinalizeReport([]models.ValidationFinding{{
			RuleID:   "PLUGIN_NIL",
			Category: validator.CategoryStructure,
			Severity: models.SeverityCritical,
			Title:    "Nil Antigravity plugin",
			Message:  "Cannot validate a nil plugin bundle.",
		}}, validator.TotalSkillRules()+pluginExtraRules)
	}

	var findings []models.ValidationFinding

	if norm := models.NormalizeSlug(p.Slug); norm != "" {
		p.Slug = norm
	} else if norm := models.NormalizeSlug(p.Name); norm != "" {
		p.Slug = norm
	}

	// 1. Validate plugin.json manifest (JSONC supported).
	var parsed ParsedManifest
	if strings.TrimSpace(p.ManifestJSON) == "" {
		p.ManifestJSON = RenderManifest(*p)
	}
	if strings.TrimSpace(p.ManifestJSON) == "" {
		findings = append(findings, models.ValidationFinding{
			RuleID:      "PLUGIN_MANIFEST_MISSING",
			Category:    validator.CategoryStructure,
			Severity:    models.SeverityHigh,
			Title:       "Missing plugin.json manifest",
			Message:     "Antigravity plugins require a plugin.json manifest.",
			Remediation: "Provide valid plugin.json metadata with a lowercase kebab-case name.",
			File:        "plugin.json",
		})
	} else {
		var err error
		parsed, err = ParseManifest([]byte(p.ManifestJSON))
		if err != nil {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "PLUGIN_MANIFEST_INVALID",
				Category:    validator.CategoryStructure,
				Severity:    models.SeverityHigh,
				Title:       "Invalid plugin.json manifest",
				Message:     err.Error(),
				Remediation: "Fix JSONC syntax or ensure plugin.json root is an object.",
				File:        "plugin.json",
			})
		} else {
			if p.Name == "" {
				p.Name = parsed.Name
			}
			if p.DisplayName == "" {
				p.DisplayName = parsed.DisplayName
			}
			if p.Version == "" {
				p.Version = parsed.Version
			}
			if p.Description == "" {
				p.Description = parsed.Description
			}
			if p.Author == "" {
				p.Author = parsed.Author
			}
			if p.AuthorURL == "" {
				p.AuthorURL = parsed.AuthorURL
			}
			if p.Homepage == "" {
				p.Homepage = parsed.Homepage
			}
			if p.Repository == "" {
				p.Repository = parsed.Repository
			}
			if p.Logo == "" {
				p.Logo = parsed.Logo
			}
			if len(p.SuggestedPrompts) == 0 && len(parsed.SuggestedPrompts) > 0 {
				p.SuggestedPrompts = parsed.SuggestedPrompts
			}
			if len(parsed.UnknownKeys) > 0 {
				findings = append(findings, models.ValidationFinding{
					RuleID:      "PLUGIN_MANIFEST_UNKNOWN_FIELDS",
					Category:    validator.CategoryStructure,
					Severity:    models.SeverityLow,
					Title:       "Unknown top-level plugin.json fields",
					Message:     fmt.Sprintf("Antigravity ignores unknown plugin.json keys: %s.", strings.Join(parsed.UnknownKeys, ", ")),
					Remediation: "Keep only official keys in plugin.json and put MCP configs in mcp_config.json.",
					File:        "plugin.json",
					Match:       strings.Join(parsed.UnknownKeys, ", "),
				})
			}
			if len(parsed.InlineMCPServers) > 0 && strings.TrimSpace(p.MCPConfig) == "" {
				findings = append(findings, models.ValidationFinding{
					RuleID:      "PLUGIN_INLINE_MCP_DEPRECATED",
					Category:    validator.CategoryStructure,
					Severity:    models.SeverityLow,
					Title:       "Inline mcpServers inside plugin.json",
					Message:     "Runtime plugins load MCP servers from mcp_config.json rather than plugin.json.",
					Remediation: "Move mcpServers declarations into mcp_config.json.",
					File:        "plugin.json",
				})
			}
		}
	}

	effectiveName := strings.TrimSpace(p.Name)
	if effectiveName == "" {
		effectiveName = strings.TrimSpace(p.Slug)
	}
	if effectiveName == "" {
		findings = append(findings, models.ValidationFinding{
			RuleID:      "PLUGIN_NAME_MISSING",
			Category:    validator.CategoryStructure,
			Severity:    models.SeverityHigh,
			Title:       "Missing plugin name",
			Message:     "Plugin name/slug cannot be empty.",
			Remediation: "Specify a lowercase kebab-case 'name' in plugin.json.",
			File:        "plugin.json",
		})
	} else if !reKebabName.MatchString(effectiveName) {
		findings = append(findings, models.ValidationFinding{
			RuleID:      "PLUGIN_NAME_NONSTANDARD",
			Category:    validator.CategoryStructure,
			Severity:    models.SeverityLow,
			Title:       "Plugin name is not lowercase kebab-case",
			Message:     fmt.Sprintf("Plugin name %q should use lowercase kebab-case for predictable namespacing.", effectiveName),
			Remediation: "Use lowercase letters, digits, and hyphens (e.g. 'my-team-plugin').",
			File:        "plugin.json",
			Match:       effectiveName,
		})
	}

	if logo := strings.TrimSpace(p.Logo); logo != "" {
		if f, bad := validatePluginLogo(logo); bad {
			findings = append(findings, f)
		}
	}
	for field, rawURL := range map[string]string{
		"homepage":   p.Homepage,
		"repository": p.Repository,
		"author.url": p.AuthorURL,
	} {
		if strings.TrimSpace(rawURL) != "" {
			if u, err := url.Parse(strings.TrimSpace(rawURL)); err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
				findings = append(findings, models.ValidationFinding{
					RuleID:      "PLUGIN_URL_NOT_HTTPS",
					Category:    validator.CategoryStructure,
					Severity:    models.SeverityLow,
					Title:       "Non-HTTPS metadata URL in plugin.json",
					Message:     fmt.Sprintf("plugin.json %s URL %q must use https://.", field, rawURL),
					Remediation: "Use an https:// URL for homepage, repository, and author.url.",
					File:        "plugin.json",
					Match:       rawURL,
				})
			}
		}
	}

	// 2. Path safety across slug, rules, agents, and extra_files.
	allPaths := make(map[string]string)
	for k, v := range p.Rules {
		allPaths[k] = v
	}
	for k, v := range p.Agents {
		allPaths[k] = v
	}
	for k, v := range p.ExtraFiles {
		allPaths[k] = v
	}
	findings = append(findings, validator.CheckPathSafety(p.Slug, allPaths)...)

	// 3. Validate bundled skills strictly.
	for idx := range p.Skills {
		sk := &p.Skills[idx]
		rep := validator.ValidateSkill(sk)
		for _, f := range rep.Findings {
			f.File = "skills/" + sk.Slug + "/" + f.File
			findings = append(findings, f)
		}
	}

	// 4. Parse & validate MCP servers declared in mcp_config.json (or populated on struct).
	if strings.TrimSpace(p.MCPConfig) != "" {
		srvs, err := harness.ParseStandardMCPConfig([]byte(p.MCPConfig), "mcp_config.json")
		if err != nil {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "PLUGIN_MCP_CONFIG_INVALID",
				Category:    validator.CategoryMCP,
				Severity:    models.SeverityHigh,
				Title:       "Invalid mcp_config.json",
				Message:     err.Error(),
				Remediation: "Ensure mcp_config.json is valid JSON/JSONC with an mcpServers object.",
				File:        "mcp_config.json",
			})
		} else {
			p.MCPServers = srvs
		}
	} else if len(p.MCPServers) > 0 {
		if rendered, err := harness.RenderStandardMCPConfig(p.MCPServers); err == nil {
			p.MCPConfig = string(rendered)
		}
	}

	for idx := range p.MCPServers {
		srv := &p.MCPServers[idx]
		rep := validator.ValidateMCP(srv)
		for _, f := range rep.Findings {
			f.File = "mcp_config.json:" + srv.Slug + ":" + f.File
			findings = append(findings, f)
		}
	}

	// 5. Scan hooks.json, rules, agents, README.md, and extra text files through 30-rule security scanner.
	if strings.TrimSpace(p.HooksJSON) != "" {
		if !isValidJSONObject([]byte(p.HooksJSON)) {
			findings = append(findings, models.ValidationFinding{
				RuleID:      "PLUGIN_HOOKS_INVALID",
				Category:    validator.CategoryStructure,
				Severity:    models.SeverityHigh,
				Title:       "Invalid hooks.json syntax",
				Message:     "hooks.json must contain a valid JSON/JSONC object.",
				Remediation: "Fix JSON syntax in hooks.json.",
				File:        "hooks.json",
			})
		}
		findings = append(findings, validator.ScanTextContent("hooks.json", p.HooksJSON)...)
	}
	for _, k := range sortedStringMapKeys(p.Rules) {
		findings = append(findings, validator.ScanTextContent(k, p.Rules[k])...)
	}
	for _, k := range sortedStringMapKeys(p.Agents) {
		findings = append(findings, validator.ScanTextContent(k, p.Agents[k])...)
	}
	for _, k := range sortedStringMapKeys(p.ExtraFiles) {
		findings = append(findings, validator.ScanTextContent(k, p.ExtraFiles[k])...)
	}
	if strings.TrimSpace(p.Readme) != "" {
		findings = append(findings, validator.ScanTextContent("README.md", p.Readme)...)
	}

	report := validator.FinalizeReport(findings, validator.TotalSkillRules()+pluginExtraRules)
	p.ValidationStatus = report.Status
	p.RiskScore = report.RiskScore
	p.Validation = &report
	if report.Status == models.StatusFail {
		p.Shareable = false
	}
	p.SHA256 = models.ComputePluginSHA256(*p)

	return report
}

func validatePluginLogo(logo string) (models.ValidationFinding, bool) {
	lower := strings.ToLower(logo)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(logo, "/") || filepath.IsAbs(logo) || strings.Contains(logo, "..") {
		return models.ValidationFinding{
			RuleID:      "PLUGIN_LOGO_IGNORED",
			Category:    validator.CategoryStructure,
			Severity:    models.SeverityLow,
			Title:       "Non-relative plugin logo path",
			Message:     fmt.Sprintf("Logo path %q is URL or non-relative and will be ignored by Antigravity.", logo),
			Remediation: "Use a relative asset path inside the plugin directory (e.g. 'assets/logo.svg').",
			File:        "plugin.json",
			Match:       logo,
		}, true
	}
	ext := strings.ToLower(filepath.Ext(logo))
	switch ext {
	case ".png", ".svg", ".jpg", ".jpeg", ".webp":
		return models.ValidationFinding{}, false
	default:
		return models.ValidationFinding{
			RuleID:      "PLUGIN_LOGO_EXTENSION",
			Category:    validator.CategoryStructure,
			Severity:    models.SeverityLow,
			Title:       "Unsupported plugin logo format",
			Message:     fmt.Sprintf("Logo %q must end in .png, .svg, .jpg, .jpeg, or .webp.", logo),
			Remediation: "Use an SVG or PNG relative asset path inside the plugin directory.",
			File:        "plugin.json",
			Match:       logo,
		}, true
	}
}

func isValidJSONObject(raw []byte) bool {
	stripped := bytes.TrimSpace(harness.StripJSONC(raw))
	if len(stripped) == 0 || stripped[0] != '{' {
		return false
	}
	var obj map[string]any
	return json.Unmarshal(stripped, &obj) == nil
}

// ValidateWithAgyCLI optionally runs `agy plugin validate <dir> --json` if the Antigravity CLI is installed.
// Returns (findings, true) when agy executed and produced diagnostics, or (nil, false) when unavailable.
func ValidateWithAgyCLI(ctx context.Context, dir string) ([]models.ValidationFinding, bool) {
	if strings.TrimSpace(dir) == "" {
		return nil, false
	}
	agyBin, err := exec.LookPath("agy")
	if err != nil {
		if home, herr := os.UserHomeDir(); herr == nil {
			cand := filepath.Join(home, ".local", "bin", "agy")
			if st, serr := os.Stat(cand); serr == nil && !st.IsDir() {
				agyBin = cand
			}
		}
	}
	if agyBin == "" {
		return nil, false
	}

	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, agyBin, "plugin", "validate", dir, "--json")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	raw := bytes.TrimSpace(stdout.Bytes())
	if len(raw) == 0 {
		if runErr == nil {
			return nil, true
		}
		return []models.ValidationFinding{{
			RuleID:   "AGY_PLUGIN_VALIDATE",
			Category: validator.CategoryStructure,
			Severity: models.SeverityMedium,
			Title:    "Antigravity CLI plugin validation warning",
			Message:  strings.TrimSpace(stderr.String()),
			File:     "plugin.json",
		}}, true
	}

	var parsed struct {
		Findings []struct {
			Severity string `json:"severity"`
			Level    string `json:"level"`
			File     string `json:"file"`
			Message  string `json:"message"`
		} `json:"findings"`
		Errors   []string `json:"errors"`
		Warnings []string `json:"warnings"`
	}
	if json.Unmarshal(raw, &parsed) != nil {
		return nil, true
	}

	var out []models.ValidationFinding
	for _, f := range parsed.Findings {
		lvl := strings.ToLower(strings.TrimSpace(f.Severity + f.Level))
		sev := models.SeverityLow
		if strings.Contains(lvl, "err") {
			sev = models.SeverityHigh
		} else if strings.Contains(lvl, "warn") {
			sev = models.SeverityMedium
		}
		out = append(out, models.ValidationFinding{
			RuleID:   "AGY_PLUGIN_VALIDATE",
			Category: validator.CategoryStructure,
			Severity: sev,
			Title:    "agy plugin validate diagnostic",
			Message:  f.Message,
			File:     f.File,
		})
	}
	for _, msg := range parsed.Errors {
		out = append(out, models.ValidationFinding{
			RuleID:   "AGY_PLUGIN_VALIDATE",
			Category: validator.CategoryStructure,
			Severity: models.SeverityHigh,
			Title:    "agy plugin validate error",
			Message:  msg,
			File:     "plugin.json",
		})
	}
	for _, msg := range parsed.Warnings {
		out = append(out, models.ValidationFinding{
			RuleID:   "AGY_PLUGIN_VALIDATE",
			Category: validator.CategoryStructure,
			Severity: models.SeverityLow,
			Title:    "agy plugin validate warning",
			Message:  msg,
			File:     "plugin.json",
		})
	}
	return out, true
}

// RedactPluginForSharing returns a deep copy of p with all bundled MCP secrets redacted
// to ${KEY_NAME} placeholders and mcp_config.json + sha256 re-rendered consistently.
func RedactPluginForSharing(p models.AntigravityPlugin) models.AntigravityPlugin {
	out := p
	out.Rules = cloneStringMap(p.Rules)
	out.Agents = cloneStringMap(p.Agents)
	out.ExtraFiles = cloneStringMap(p.ExtraFiles)
	out.Tags = cloneStrings(p.Tags)
	out.SuggestedPrompts = cloneStrings(p.SuggestedPrompts)

	if p.Skills != nil {
		out.Skills = make([]models.Skill, len(p.Skills))
		for i, sk := range p.Skills {
			sCopy := sk
			sCopy.Files = cloneStringMap(sk.Files)
			sCopy.Tags = cloneStrings(sk.Tags)
			out.Skills[i] = sCopy
		}
	}

	if p.MCPServers != nil {
		out.MCPServers = make([]models.MCPServer, len(p.MCPServers))
		for i, m := range p.MCPServers {
			out.MCPServers[i] = validator.RedactMCPForSharing(m)
		}
		if rendered, err := harness.RenderStandardMCPConfig(out.MCPServers); err == nil {
			out.MCPConfig = string(rendered)
		}
	} else if strings.TrimSpace(out.MCPConfig) != "" {
		if parsed, err := harness.ParseStandardMCPConfig([]byte(out.MCPConfig), "mcp_config.json"); err == nil && len(parsed) > 0 {
			for i := range parsed {
				parsed[i] = validator.RedactMCPForSharing(parsed[i])
			}
			out.MCPServers = parsed
			if rendered, err := harness.RenderStandardMCPConfig(parsed); err == nil {
				out.MCPConfig = string(rendered)
			}
		}
	}

	out.SHA256 = models.ComputePluginSHA256(out)
	return out
}

func sortedStringMapKeys(m map[string]string) []string {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func cloneStringMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func cloneStrings(src []string) []string {
	if len(src) == 0 {
		return nil
	}
	dst := make([]string, len(src))
	copy(dst, src)
	return dst
}
