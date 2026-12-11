package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/agentscan"
	"github.com/zer0touch/mcp-pita/internal/models"
)

type formatter struct {
	out   io.Writer
	err   io.Writer
	color bool
}

func newFormatter(out, err io.Writer) *formatter {
	return &formatter{
		out:   out,
		err:   err,
		color: supportsColor(out),
	}
}

func supportsColor(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || strings.EqualFold(os.Getenv("TERM"), "dumb") {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

func (f *formatter) badge(label, ansiCode string) string {
	if !f.color {
		return "[" + label + "]"
	}
	return "\x1b[" + ansiCode + "m[" + label + "]\x1b[0m"
}

func (f *formatter) statusBadge(status models.ValidationStatus) string {
	switch status {
	case models.StatusPass:
		return f.badge("PASS", "32;1")
	case models.StatusWarn:
		return f.badge("WARN", "33;1")
	case models.StatusFail:
		return f.badge("FAIL", "31;1")
	default:
		return f.badge("PENDING", "90")
	}
}

func (f *formatter) severityBadge(sev models.Severity) string {
	switch sev {
	case models.SeverityCritical:
		return f.badge("CRITICAL", "31;1")
	case models.SeverityHigh:
		return f.badge("HIGH", "31")
	case models.SeverityMedium:
		return f.badge("MEDIUM", "33")
	default:
		return f.badge("LOW", "36")
	}
}

func writeJSONOut(w io.Writer, v any) int {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return 1
	}
	return 0
}

func writeTable(w io.Writer, headers []string, rows [][]string) {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = len(h)
	}
	for _, row := range rows {
		for i := 0; i < len(headers) && i < len(row); i++ {
			if l := len(row[i]); l > widths[i] {
				widths[i] = l
			}
		}
	}

	writeRow := func(cols []string) {
		for i := 0; i < len(headers); i++ {
			val := ""
			if i < len(cols) {
				val = cols[i]
			}
			if i == len(headers)-1 {
				_, _ = fmt.Fprint(w, val)
			} else {
				_, _ = fmt.Fprintf(w, "%-*s  ", widths[i], val)
			}
		}
		_, _ = fmt.Fprintln(w)
	}

	writeRow(headers)
	sep := make([]string, len(headers))
	for i, width := range widths {
		sep[i] = strings.Repeat("-", width)
	}
	writeRow(sep)
	for _, row := range rows {
		writeRow(row)
	}
}

func (f *formatter) printMCPList(mcps []models.MCPServer) {
	if len(mcps) == 0 {
		_, _ = fmt.Fprintln(f.out, "No MCP servers found.")
		return
	}
	rows := make([][]string, 0, len(mcps))
	for _, m := range mcps {
		target := m.URL
		if m.Transport == models.TransportStdio {
			parts := append([]string{m.Command}, m.Args...)
			target = strings.TrimSpace(strings.Join(parts, " "))
		}
		validated := "no"
		if m.Validated {
			validated = "yes"
		}
		shareable := "no"
		if m.Shareable {
			shareable = "yes"
		}
		rows = append(rows, []string{
			m.Slug,
			string(m.Transport),
			validated,
			shareable,
			strings.Join(m.Tags, ","),
			truncateCol(target, 48),
		})
	}
	writeTable(f.out, []string{"SLUG", "TRANSPORT", "VALIDATED", "SHAREABLE", "TAGS", "ENDPOINT/COMMAND"}, rows)
}

func (f *formatter) printMCPDetail(m *models.MCPServer) {
	_, _ = fmt.Fprintf(f.out, "Slug:        %s\n", m.Slug)
	_, _ = fmt.Fprintf(f.out, "Name:        %s\n", m.Name)
	if m.Description != "" {
		_, _ = fmt.Fprintf(f.out, "Description: %s\n", m.Description)
	}
	_, _ = fmt.Fprintf(f.out, "Transport:   %s\n", m.Transport)
	if m.Transport == models.TransportStdio {
		_, _ = fmt.Fprintf(f.out, "Command:     %s\n", m.Command)
		if len(m.Args) > 0 {
			_, _ = fmt.Fprintf(f.out, "Args:        %s\n", strings.Join(m.Args, " "))
		}
		if m.Cwd != "" {
			_, _ = fmt.Fprintf(f.out, "Cwd:         %s\n", m.Cwd)
		}
		if len(m.Env) > 0 {
			_, _ = fmt.Fprintf(f.out, "Env Keys:    %s\n", strings.Join(sortedMapKeys(m.Env), ", "))
		}
	} else {
		_, _ = fmt.Fprintf(f.out, "URL:         %s\n", m.URL)
		if len(m.Headers) > 0 {
			_, _ = fmt.Fprintf(f.out, "Header Keys: %s\n", strings.Join(sortedMapKeys(m.Headers), ", "))
		}
	}
	if len(m.Dependencies) > 0 {
		depNames := make([]string, 0, len(m.Dependencies))
		for _, d := range m.Dependencies {
			lbl := d.Name
			if d.MinVersion != "" {
				lbl += ">=" + d.MinVersion
			}
			if d.Optional {
				lbl += "(opt)"
			}
			depNames = append(depNames, lbl)
		}
		_, _ = fmt.Fprintf(f.out, "Deps:        %s\n", strings.Join(depNames, ", "))
	}
	if len(m.Tags) > 0 {
		_, _ = fmt.Fprintf(f.out, "Tags:        %s\n", strings.Join(m.Tags, ", "))
	}
	_, _ = fmt.Fprintf(f.out, "Validated:   %t\n", m.Validated)
	_, _ = fmt.Fprintf(f.out, "Shareable:   %t\n", m.Shareable)
	if m.Source != "" {
		_, _ = fmt.Fprintf(f.out, "Source:      %s\n", m.Source)
	}
	if !m.UpdatedAt.IsZero() {
		_, _ = fmt.Fprintf(f.out, "Updated:     %s\n", m.UpdatedAt.Format(time.RFC3339))
	}
	if m.Validation != nil {
		_, _ = fmt.Fprintln(f.out)
		f.printValidationReportTo(f.out, *m.Validation)
	}
}

func (f *formatter) printSkillList(skills []models.Skill) {
	if len(skills) == 0 {
		_, _ = fmt.Fprintln(f.out, "No skills found.")
		return
	}
	rows := make([][]string, 0, len(skills))
	for _, sk := range skills {
		shaShort := sk.SHA256
		if len(shaShort) > 12 {
			shaShort = shaShort[:12]
		}
		shareable := "no"
		if sk.Shareable {
			shareable = "yes"
		}
		rows = append(rows, []string{
			sk.Slug,
			strings.ToUpper(string(sk.ValidationStatus)),
			fmt.Sprintf("%d/100", sk.RiskScore),
			shareable,
			shaShort,
			strings.Join(sk.Tags, ","),
			truncateCol(sk.Name, 32),
		})
	}
	writeTable(f.out, []string{"SLUG", "STATUS", "RISK", "SHAREABLE", "SHA256", "TAGS", "NAME"}, rows)
}

func (f *formatter) printSkillDetail(sk *models.Skill) {
	_, _ = fmt.Fprintf(f.out, "Slug:        %s\n", sk.Slug)
	_, _ = fmt.Fprintf(f.out, "Name:        %s\n", sk.Name)
	if sk.Description != "" {
		_, _ = fmt.Fprintf(f.out, "Description: %s\n", sk.Description)
	}
	if sk.Version != "" {
		_, _ = fmt.Fprintf(f.out, "Version:     %s\n", sk.Version)
	}
	if sk.Author != "" {
		_, _ = fmt.Fprintf(f.out, "Author:      %s\n", sk.Author)
	}
	_, _ = fmt.Fprintf(f.out, "Status:      %s (risk %d/100)\n", strings.ToUpper(string(sk.ValidationStatus)), sk.RiskScore)
	_, _ = fmt.Fprintf(f.out, "Shareable:   %t\n", sk.Shareable)
	_, _ = fmt.Fprintf(f.out, "SHA256:      %s\n", sk.SHA256)
	if len(sk.Tags) > 0 {
		_, _ = fmt.Fprintf(f.out, "Tags:        %s\n", strings.Join(sk.Tags, ", "))
	}
	if len(sk.Files) > 0 {
		_, _ = fmt.Fprintf(f.out, "Aux Files:   %s\n", strings.Join(sortedMapKeys(sk.Files), ", "))
	}
	if sk.Source != "" {
		_, _ = fmt.Fprintf(f.out, "Source:      %s\n", sk.Source)
	}
	if !sk.UpdatedAt.IsZero() {
		_, _ = fmt.Fprintf(f.out, "Updated:     %s\n", sk.UpdatedAt.Format(time.RFC3339))
	}
	if sk.Validation != nil {
		_, _ = fmt.Fprintln(f.out)
		f.printValidationReportTo(f.out, *sk.Validation)
	}
}

func (f *formatter) printValidationReportTo(w io.Writer, report models.ValidationReport) {
	_, _ = fmt.Fprintf(w, "Validation: %s  Risk: %d/100  Rules: %d\n", f.statusBadge(report.Status), report.RiskScore, report.CheckedRules)
	if report.Summary != "" {
		_, _ = fmt.Fprintf(w, "Summary:    %s\n", report.Summary)
	}

	staticStatus := deriveStaticStatus(report)
	staticCount := countStaticFindings(report.Findings)
	_, _ = fmt.Fprintf(w, "Static Scanner: %s  Rules: %d  Findings: %d\n",
		f.statusBadge(staticStatus), report.CheckedRules, staticCount)

	if report.AgentScan != nil {
		as := report.AgentScan
		harnessLabel := as.HarnessID
		if harnessLabel == "" {
			harnessLabel = "none"
		}
		_, _ = fmt.Fprintf(w, "Agent Harness Scanner (Ghostty PTY): %s  Harness: %s  Duration: %dms  Risk: %d/100\n",
			f.agentScanStatusBadge(as.Status), harnessLabel, as.DurationMs, as.RiskScore)
		if as.Summary != "" {
			_, _ = fmt.Fprintf(w, "  Agent Summary: %s\n", as.Summary)
		}
		if as.Command != "" {
			_, _ = fmt.Fprintf(w, "  Agent Command: %s\n", as.Command)
		}
	}

	if len(report.Findings) == 0 {
		_, _ = fmt.Fprintln(w, "Findings:   none")
		return
	}
	_, _ = fmt.Fprintf(w, "Findings (%d):\n", len(report.Findings))
	for _, finding := range report.Findings {
		loc := finding.File
		if loc != "" && finding.Line > 0 {
			loc = fmt.Sprintf("%s:%d", loc, finding.Line)
		}
		if loc == "" {
			loc = "general"
		}
		sourceTag := ""
		if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(finding.RuleID)), "AGENT_") {
			sourceTag = "[AGENT] "
		}
		_, _ = fmt.Fprintf(w, "  - %s %s%s (%s) @ %s: %s\n",
			f.severityBadge(finding.Severity), sourceTag, finding.RuleID, finding.Category, loc, finding.Title)
		if finding.Message != "" {
			_, _ = fmt.Fprintf(w, "    %s\n", finding.Message)
		}
		if finding.Match != "" {
			_, _ = fmt.Fprintf(w, "    Match: %s\n", finding.Match)
		}
		if finding.Remediation != "" {
			_, _ = fmt.Fprintf(w, "    Fix:   %s\n", finding.Remediation)
		}
	}
}

func (f *formatter) agentScanStatusBadge(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "pass":
		return f.badge("PASS", "32;1")
	case "warn":
		return f.badge("WARN", "33;1")
	case "fail":
		return f.badge("FAIL", "31;1")
	case "skipped_no_agent":
		return f.badge("SKIPPED (NO AGENT)", "90")
	case "error":
		return f.badge("ERROR", "33;1")
	default:
		if status == "" {
			return f.badge("SKIPPED", "90")
		}
		return f.badge(strings.ToUpper(status), "90")
	}
}

func deriveStaticStatus(report models.ValidationReport) models.ValidationStatus {
	hasMed := false
	for _, finding := range report.Findings {
		if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(finding.RuleID)), "AGENT_") {
			continue
		}
		switch finding.Severity {
		case models.SeverityCritical, models.SeverityHigh:
			return models.StatusFail
		case models.SeverityMedium:
			hasMed = true
		}
	}
	if hasMed {
		return models.StatusWarn
	}
	if report.AgentScan == nil && report.Status != "" {
		return report.Status
	}
	return models.StatusPass
}

func countStaticFindings(findings []models.ValidationFinding) int {
	n := 0
	for _, finding := range findings {
		if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(finding.RuleID)), "AGENT_") {
			n++
		}
	}
	return n
}

func (f *formatter) printApplyResults(results []models.ApplyResult) {
	if len(results) == 0 {
		_, _ = fmt.Fprintln(f.out, "No target harnesses processed.")
		return
	}
	rows := make([][]string, 0, len(results))
	for _, r := range results {
		detail := r.TargetPath
		if r.Error != "" {
			detail = r.Error
		}
		rows = append(rows, []string{
			r.HarnessID,
			string(r.Scope),
			strings.ToUpper(r.Action),
			truncateCol(detail, 64),
		})
	}
	writeTable(f.out, []string{"HARNESS", "SCOPE", "ACTION", "TARGET / ERROR"}, rows)
}

func (f *formatter) printHarnessList(harnesses []models.HarnessInfo) {
	rows := make([][]string, 0, len(harnesses))
	for _, h := range harnesses {
		detected := "-"
		switch {
		case h.DetectedGlobal && h.DetectedProject:
			detected = "global,project"
		case h.DetectedGlobal:
			detected = "global"
		case h.DetectedProject:
			detected = "project"
		}
		skills := "no"
		if h.SupportsSkills {
			skills = "yes"
		}
		rows = append(rows, []string{
			h.ID,
			h.Name,
			strings.ToUpper(h.ConfigFormat),
			skills,
			detected,
			truncateCol(h.GlobalMCPPath, 44),
		})
	}
	writeTable(f.out, []string{"ID", "NAME", "FORMAT", "SKILLS", "DETECTED", "GLOBAL MCP PATH"}, rows)
}

func (f *formatter) printPeerList(peers []models.SyncPeer) {
	if len(peers) == 0 {
		_, _ = fmt.Fprintln(f.out, "No sync peers configured.")
		return
	}
	rows := make([][]string, 0, len(peers))
	for _, p := range peers {
		token := "no"
		if p.HasToken {
			token = "yes"
		}
		auto := "no"
		if p.AutoSync {
			auto = "yes"
		}
		lastSync := "never"
		if p.LastSyncAt != nil {
			lastSync = p.LastSyncAt.Format(time.RFC3339)
		}
		status := p.LastStatus
		if status == "" {
			status = "-"
		}
		rows = append(rows, []string{
			p.Name,
			p.URL,
			token,
			auto,
			truncateCol(status, 24),
			lastSync,
		})
	}
	writeTable(f.out, []string{"NAME", "URL", "TOKEN", "AUTO", "STATUS", "LAST SYNC"}, rows)
}

func (f *formatter) printSyncResult(res models.SyncResult) {
	_, _ = fmt.Fprintf(f.out, "Peer: %s\n", res.PeerURL)
	_, _ = fmt.Fprintf(f.out, "  MCPs:     +%d added, ~%d updated\n", res.MCPsAdded, res.MCPsUpdated)
	_, _ = fmt.Fprintf(f.out, "  Skills:   +%d added, ~%d updated, %d rejected\n", res.SkillsAdded, res.SkillsUpdated, len(res.SkillsRejected))
	_, _ = fmt.Fprintf(f.out, "  Plugins:  +%d added, ~%d updated, %d skipped, %d rejected\n", res.PluginsAdded, res.PluginsUpdated, res.PluginsSkipped, len(res.PluginsRejected))
	_, _ = fmt.Fprintf(f.out, "  Roles:    +%d added, ~%d updated\n", res.RolesAdded, res.RolesUpdated)
	_, _ = fmt.Fprintf(f.out, "  Memories: +%d added, ~%d updated\n", res.MemoriesAdded, res.MemoriesUpdated)
	for _, rej := range res.SkillsRejected {
		_, _ = fmt.Fprintf(f.out, "  Rejected skill %q (%s, risk=%d): %s\n", rej.Slug, rej.Status, rej.RiskScore, rej.Reason)
	}
	for _, rej := range res.PluginsRejected {
		_, _ = fmt.Fprintf(f.out, "  Rejected plugin %q (%s, risk=%d): %s\n", rej.Slug, rej.Status, rej.RiskScore, rej.Reason)
	}
	for _, e := range res.Errors {
		_, _ = fmt.Fprintf(f.err, "  Error: %s\n", e)
	}
}

func (f *formatter) printDiscoveredPeers(peers []models.DiscoveredPeer) {
	if len(peers) == 0 {
		_, _ = fmt.Fprintln(f.out, "No MCP PITA hosts discovered on the LAN.")
		return
	}
	_, _ = fmt.Fprintf(f.out, "Discovered LAN Hosts (%d):\n", len(peers))
	rows := make([][]string, 0, len(peers))
	for _, p := range peers {
		auth := "open"
		if p.AuthRequired {
			auth = "token"
		}
		saved := "no"
		if p.SavedPeer {
			saved = "yes"
		}
		counts := fmt.Sprintf("M:%d S:%d P:%d R:%d K:%d", p.MCPCount, p.SkillCount, p.PluginCount, p.RoleCount, p.MemoryCount)
		rows = append(rows, []string{
			p.NodeName,
			p.URL,
			counts,
			p.DiscoveryMethod,
			auth,
			saved,
			p.LastSeenAt.Local().Format("15:04:05"),
		})
	}
	writeTable(f.out, []string{"NODE", "URL", "CATALOGUE", "PROTO", "AUTH", "SAVED", "SEEN"}, rows)
}

func (f *formatter) printRoleList(roles []models.Role) {
	if len(roles) == 0 {
		_, _ = fmt.Fprintln(f.out, "No roles found.")
		return
	}
	rows := make([][]string, 0, len(roles))
	for _, r := range roles {
		shareable := "no"
		if r.Shareable {
			shareable = "yes"
		}
		harnessID := r.DefaultHarness
		if harnessID == "" {
			harnessID = "-"
		}
		rows = append(rows, []string{
			r.Slug,
			truncateCol(r.Name, 28),
			harnessID,
			shareable,
			strings.Join(r.Tags, ","),
			truncateCol(r.Description, 40),
		})
	}
	writeTable(f.out, []string{"SLUG", "NAME", "HARNESS", "SHAREABLE", "TAGS", "DESCRIPTION"}, rows)
}

func (f *formatter) printRoleDetail(r *models.Role, rels []models.MemoryRelation) {
	_, _ = fmt.Fprintf(f.out, "Slug:        %s\n", r.Slug)
	_, _ = fmt.Fprintf(f.out, "Name:        %s\n", r.Name)
	if r.Description != "" {
		_, _ = fmt.Fprintf(f.out, "Description: %s\n", r.Description)
	}
	if r.DefaultHarness != "" {
		_, _ = fmt.Fprintf(f.out, "Harness:     %s\n", r.DefaultHarness)
	}
	if len(r.Capabilities) > 0 {
		_, _ = fmt.Fprintf(f.out, "Capabilities:%s\n", " "+strings.Join(r.Capabilities, ", "))
	}
	if len(r.RecommendedSkills) > 0 {
		_, _ = fmt.Fprintf(f.out, "Rec Skills:  %s\n", strings.Join(r.RecommendedSkills, ", "))
	}
	if len(r.RecommendedMCPs) > 0 {
		_, _ = fmt.Fprintf(f.out, "Rec MCPs:    %s\n", strings.Join(r.RecommendedMCPs, ", "))
	}
	if len(r.Tags) > 0 {
		_, _ = fmt.Fprintf(f.out, "Tags:        %s\n", strings.Join(r.Tags, ", "))
	}
	_, _ = fmt.Fprintf(f.out, "Shareable:   %t\n", r.Shareable)
	if r.EmbeddingModel != "" {
		_, _ = fmt.Fprintf(f.out, "Embedding:   %s\n", r.EmbeddingModel)
	}
	if r.Source != "" {
		_, _ = fmt.Fprintf(f.out, "Source:      %s\n", r.Source)
	}
	if !r.UpdatedAt.IsZero() {
		_, _ = fmt.Fprintf(f.out, "Updated:     %s\n", r.UpdatedAt.Format(time.RFC3339))
	}
	if r.SystemPrompt != "" {
		_, _ = fmt.Fprintf(f.out, "\nSystem Prompt:\n%s\n", r.SystemPrompt)
	}
	if len(rels) > 0 {
		_, _ = fmt.Fprintf(f.out, "\nRelations (%d):\n", len(rels))
		for _, rel := range rels {
			_, _ = fmt.Fprintf(f.out, "  - %s:%s --[%s, w=%.2f]--> %s:%s\n", rel.FromType, rel.FromSlug, rel.Relation, rel.Weight, rel.ToType, rel.ToSlug)
		}
	}
}

func (f *formatter) printMemoryList(memories []models.Memory) {
	if len(memories) == 0 {
		_, _ = fmt.Fprintln(f.out, "No memories found.")
		return
	}
	rows := make([][]string, 0, len(memories))
	for _, m := range memories {
		rows = append(rows, []string{
			m.Slug,
			string(m.Kind),
			string(m.Scope),
			fmt.Sprintf("%.2f", m.Importance),
			fmt.Sprintf("%d", m.AccessCount),
			strings.Join(m.Tags, ","),
			truncateCol(m.Title, 40),
		})
	}
	writeTable(f.out, []string{"SLUG", "KIND", "SCOPE", "IMP", "HITS", "TAGS", "TITLE"}, rows)
}

func (f *formatter) printMemorySearchResults(memories []models.Memory, hits []models.SemanticHit) {
	if len(memories) == 0 {
		_, _ = fmt.Fprintln(f.out, "No matching memories found.")
		return
	}
	rows := make([][]string, 0, len(memories))
	for i, m := range memories {
		scoreStr := "-"
		if i < len(hits) {
			scoreStr = fmt.Sprintf("%.4f", hits[i].Score)
		}
		preview := strings.TrimSpace(m.Summary)
		if preview == "" {
			preview = strings.TrimSpace(m.Title)
		}
		rows = append(rows, []string{
			m.Slug,
			scoreStr,
			string(m.Kind),
			string(m.Scope),
			fmt.Sprintf("%d", m.AccessCount),
			truncateCol(preview, 44),
		})
	}
	writeTable(f.out, []string{"SLUG", "SCORE", "KIND", "SCOPE", "HITS", "TITLE / SUMMARY"}, rows)
}

func (f *formatter) printMemoryDetail(m *models.Memory, rels []models.MemoryRelation) {
	_, _ = fmt.Fprintf(f.out, "Slug:        %s\n", m.Slug)
	_, _ = fmt.Fprintf(f.out, "Title:       %s\n", m.Title)
	_, _ = fmt.Fprintf(f.out, "Kind:        %s\n", m.Kind)
	_, _ = fmt.Fprintf(f.out, "Scope:       %s\n", m.Scope)
	if m.Summary != "" {
		_, _ = fmt.Fprintf(f.out, "Summary:     %s\n", m.Summary)
	}
	if m.ProjectPath != "" {
		_, _ = fmt.Fprintf(f.out, "Project:     %s\n", m.ProjectPath)
	}
	if m.RoleSlug != "" {
		_, _ = fmt.Fprintf(f.out, "Role:        %s\n", m.RoleSlug)
	}
	if m.AgentID != "" {
		_, _ = fmt.Fprintf(f.out, "Agent:       %s\n", m.AgentID)
	}
	_, _ = fmt.Fprintf(f.out, "Importance:  %.2f  Confidence: %.2f  Hits: %d\n", m.Importance, m.Confidence, m.AccessCount)
	_, _ = fmt.Fprintf(f.out, "Shareable:   %t\n", m.Shareable)
	if len(m.Tags) > 0 {
		_, _ = fmt.Fprintf(f.out, "Tags:        %s\n", strings.Join(m.Tags, ", "))
	}
	if m.EmbeddingModel != "" {
		_, _ = fmt.Fprintf(f.out, "Embedding:   %s\n", m.EmbeddingModel)
	}
	if m.ExpiresAt != nil {
		_, _ = fmt.Fprintf(f.out, "Expires:     %s\n", m.ExpiresAt.Format(time.RFC3339))
	}
	if !m.UpdatedAt.IsZero() {
		_, _ = fmt.Fprintf(f.out, "Updated:     %s\n", m.UpdatedAt.Format(time.RFC3339))
	}
	_, _ = fmt.Fprintf(f.out, "\nContent:\n%s\n", m.Content)
	if len(rels) > 0 {
		_, _ = fmt.Fprintf(f.out, "\nRelations (%d):\n", len(rels))
		for _, rel := range rels {
			note := ""
			if rel.Note != "" {
				note = " (" + rel.Note + ")"
			}
			_, _ = fmt.Fprintf(f.out, "  - %s:%s --[%s, w=%.2f]--> %s:%s%s\n",
				rel.FromType, rel.FromSlug, rel.Relation, rel.Weight, rel.ToType, rel.ToSlug, note)
		}
	}
}

func (f *formatter) printDiscoveryResult(res models.DiscoveryResult) {
	_, _ = fmt.Fprintf(f.out, "Discovery: %q (provider=%s, model=%s)\n", res.Query, res.Provider, res.Model)
	printSection := func(title string, hits []models.SemanticHit) {
		if len(hits) == 0 {
			return
		}
		_, _ = fmt.Fprintf(f.out, "\n%s (%d):\n", title, len(hits))
		rows := make([][]string, 0, len(hits))
		for _, h := range hits {
			rows = append(rows, []string{
				h.Slug,
				fmt.Sprintf("%.4f", h.Score),
				truncateCol(h.Name, 28),
				strings.Join(h.Tags, ","),
				truncateCol(h.Description, 42),
			})
		}
		writeTable(f.out, []string{"SLUG", "SCORE", "NAME", "TAGS", "DESCRIPTION"}, rows)
	}

	printSection("MCP Servers", res.MCPs)
	printSection("Validated Skills", res.Skills)
	printSection("Antigravity Plugins", res.Plugins)
	printSection("Roles", res.Roles)
	printSection("Memories", res.Memories)

	if len(res.MCPs) == 0 && len(res.Skills) == 0 && len(res.Plugins) == 0 && len(res.Roles) == 0 && len(res.Memories) == 0 {
		_, _ = fmt.Fprintln(f.out, "No matching items found.")
	}
}

func (f *formatter) printBootstrapContext(boot models.BootstrapContext) {
	_, _ = fmt.Fprintln(f.out, "Bootstrap Context")
	if boot.ProjectPath != "" {
		_, _ = fmt.Fprintf(f.out, "  Project:   %s\n", boot.ProjectPath)
	}
	if boot.Task != "" {
		_, _ = fmt.Fprintf(f.out, "  Task:      %s\n", boot.Task)
	}
	if boot.RoleSlug != "" {
		_, _ = fmt.Fprintf(f.out, "  Role:      %s\n", boot.RoleSlug)
	}
	if len(boot.DetectedHarnesses) > 0 {
		_, _ = fmt.Fprintf(f.out, "  Harnesses: %s\n", strings.Join(boot.DetectedHarnesses, ", "))
	}

	if len(boot.RecommendedRoles) > 0 {
		_, _ = fmt.Fprintf(f.out, "\nRecommended Roles (%d):\n", len(boot.RecommendedRoles))
		f.printRoleList(boot.RecommendedRoles)
	}
	if len(boot.Memories) > 0 {
		_, _ = fmt.Fprintf(f.out, "\nRelevant Memories (%d):\n", len(boot.Memories))
		f.printMemoryList(boot.Memories)
	}
	if len(boot.Relations) > 0 {
		_, _ = fmt.Fprintf(f.out, "\nGraph Relations (%d):\n", len(boot.Relations))
		for _, rel := range boot.Relations {
			_, _ = fmt.Fprintf(f.out, "  - %s:%s --[%s, w=%.2f]--> %s:%s\n",
				rel.FromType, rel.FromSlug, rel.Relation, rel.Weight, rel.ToType, rel.ToSlug)
		}
	}
	if len(boot.ValidatedSkills) > 0 {
		_, _ = fmt.Fprintf(f.out, "\nValidated Skills (%d):\n", len(boot.ValidatedSkills))
		f.printSkillList(boot.ValidatedSkills)
	}
	if len(boot.ValidatedMCPs) > 0 {
		_, _ = fmt.Fprintf(f.out, "\nValidated MCP Servers (%d):\n", len(boot.ValidatedMCPs))
		f.printMCPList(boot.ValidatedMCPs)
	}
	if len(boot.ValidatedPlugins) > 0 {
		_, _ = fmt.Fprintf(f.out, "\nValidated Antigravity Plugins (%d):\n", len(boot.ValidatedPlugins))
		f.printPluginList(boot.ValidatedPlugins)
	}
}

func (f *formatter) printScannerStatus(ghosttyVer string, agents []agentscan.DetectedAgent) {
	_, _ = fmt.Fprintf(f.out, "Ghostty PTY Engine: %s\n", ghosttyVer)
	if len(agents) == 0 {
		_, _ = fmt.Fprintln(f.out, "Detected Agent CLIs: none (static skill scanner remains active; set MCP_PITA_AGENT_SCANNER_CMD or install agy/claude/codex/opencode/cursor-agent)")
		return
	}
	_, _ = fmt.Fprintf(f.out, "Detected Agent CLIs (%d):\n", len(agents))
	rows := make([][]string, 0, len(agents))
	for _, a := range agents {
		rows = append(rows, []string{
			a.ID,
			a.Name,
			a.Source,
			truncateCol(a.BinaryPath, 56),
		})
	}
	writeTable(f.out, []string{"ID", "NAME", "SOURCE", "BINARY / COMMAND"}, rows)
}

func (f *formatter) printSkillImportResult(res models.SkillImportResult, verbose bool) {
	mode := "import"
	if res.ScanOnly {
		mode = "scan-only"
	}
	_, _ = fmt.Fprintf(f.out, "Skill Import (%s, kind=%s)\n", mode, res.SourceKind)
	_, _ = fmt.Fprintf(f.out, "  Source:     %s\n", res.Source)
	if res.ResolvedURL != "" {
		_, _ = fmt.Fprintf(f.out, "  Resolved:   %s\n", res.ResolvedURL)
	}
	if res.SkillFilter != "" {
		_, _ = fmt.Fprintf(f.out, "  Filter:     %s\n", res.SkillFilter)
	}

	items := res.Imported
	itemLabel := "Imported"
	if res.ScanOnly {
		items = res.Scanned
		itemLabel = "Scanned"
	}
	_, _ = fmt.Fprintf(f.out, "  Discovered: %d  %s: %d  Rejected: %d\n",
		res.Discovered, itemLabel, len(items), len(res.Rejected))

	if len(items) > 0 {
		_, _ = fmt.Fprintf(f.out, "\n%s Skills (%d):\n", itemLabel, len(items))
		rows := make([][]string, 0, len(items))
		for _, sk := range items {
			agentCol := "skipped"
			if sk.Validation != nil && sk.Validation.AgentScan != nil {
				as := sk.Validation.AgentScan
				agentCol = strings.ToUpper(as.Status)
				if as.HarnessID != "" {
					agentCol += " (" + as.HarnessID + ")"
				}
			}
			shareable := "no"
			if sk.Shareable {
				shareable = "yes"
			}
			rows = append(rows, []string{
				sk.Slug,
				strings.ToUpper(string(sk.ValidationStatus)),
				fmt.Sprintf("%d/100", sk.RiskScore),
				agentCol,
				shareable,
				truncateCol(sk.Name, 32),
			})
		}
		writeTable(f.out, []string{"SLUG", "STATUS", "RISK", "AGENT SCAN", "SHAREABLE", "NAME"}, rows)

		for _, sk := range items {
			if sk.Validation == nil {
				continue
			}
			hasAgentDetails := sk.Validation.AgentScan != nil &&
				(len(sk.Validation.AgentScan.Findings) > 0 ||
					sk.Validation.AgentScan.Status == "fail" ||
					sk.Validation.AgentScan.Status == "warn")
			if verbose || len(sk.Validation.Findings) > 0 || hasAgentDetails {
				_, _ = fmt.Fprintf(f.out, "\nValidation Details (%s):\n", sk.Slug)
				f.printValidationReportTo(f.out, *sk.Validation)
			}
		}
	}

	if len(res.Rejected) > 0 {
		_, _ = fmt.Fprintf(f.out, "\nRejected Skills (%d):\n", len(res.Rejected))
		rows := make([][]string, 0, len(res.Rejected))
		for _, rej := range res.Rejected {
			rows = append(rows, []string{
				rej.Slug,
				strings.ToUpper(string(rej.Status)),
				fmt.Sprintf("%d/100", rej.RiskScore),
				truncateCol(rej.Reason, 64),
			})
		}
		writeTable(f.out, []string{"SLUG", "STATUS", "RISK", "REASON"}, rows)
	}

	for _, e := range res.Errors {
		_, _ = fmt.Fprintf(f.err, "error: %s\n", e)
	}
}

func (f *formatter) printOrcaDiscovery(d models.OrcaDiscovery) {
	cliLabel := "unavailable (filesystem fallback)"
	if d.OrcaCLIAvailable {
		cliLabel = "available"
		if d.OrcaCLIPath != "" {
			cliLabel += " (" + d.OrcaCLIPath + ")"
		}
	}
	_, _ = fmt.Fprintf(f.out, "Orca CLI:        %s\n", cliLabel)
	_, _ = fmt.Fprintf(f.out, "Discovery Mode:  %s\n", d.DiscoveryMode)
	_, _ = fmt.Fprintf(f.out, "Summary:         projects=%d  workspaces=%d  host_mcps=%d  installed_skills=%d\n",
		len(d.Projects), len(d.Workspaces), d.HostMCPCount, d.InstalledSkillCount)

	_, _ = fmt.Fprintln(f.out, "\nProjects:")
	f.printOrcaProjects(d.Projects)

	_, _ = fmt.Fprintln(f.out, "\nWorkspaces:")
	f.printOrcaWorkspaces(d.Workspaces)

	for _, w := range d.Warnings {
		_, _ = fmt.Fprintf(f.err, "warning: %s\n", w)
	}
}

func (f *formatter) printOrcaProjects(projects []models.OrcaProject) {
	if len(projects) == 0 {
		_, _ = fmt.Fprintln(f.out, "No Orca projects found.")
		return
	}
	rows := make([][]string, 0, len(projects))
	for _, p := range projects {
		repoStr := p.RemoteURL
		if p.Owner != "" && p.Repo != "" {
			repoStr = p.Owner + "/" + p.Repo
		}
		if repoStr == "" {
			repoStr = "-"
		}
		prov := p.Provider
		if prov == "" {
			prov = p.Kind
		}
		if prov == "" {
			prov = "-"
		}
		rows = append(rows, []string{
			p.ID,
			p.DisplayName,
			prov,
			truncateCol(repoStr, 44),
			fmt.Sprintf("%d", p.WorkspaceCount),
		})
	}
	writeTable(f.out, []string{"ID", "NAME", "PROVIDER", "REPO / REMOTE", "WORKSPACES"}, rows)
}

func (f *formatter) printOrcaWorkspaces(workspaces []models.OrcaWorkspace) {
	if len(workspaces) == 0 {
		_, _ = fmt.Fprintln(f.out, "No Orca workspaces found.")
		return
	}
	rows := make([][]string, 0, len(workspaces))
	for _, ws := range workspaces {
		host := "local"
		if !ws.IsLocal {
			host = ws.HostID
			if host == "" {
				host = "remote"
			}
		}
		agent := ws.CreatedWithAgent
		if agent == "" {
			agent = "-"
		}
		status := ws.Status
		if ws.IsArchived {
			if status == "" {
				status = "archived"
			} else {
				status += " (archived)"
			}
		}
		if status == "" {
			status = "-"
		}
		proj := ws.ProjectName
		if proj == "" {
			proj = ws.ProjectID
		}
		if proj == "" {
			proj = "-"
		}
		harnesses := "-"
		if len(ws.DetectedHarnesses) > 0 {
			harnesses = strings.Join(ws.DetectedHarnesses, ",")
		}
		rows = append(rows, []string{
			proj,
			ws.DisplayName,
			agent,
			host,
			status,
			truncateCol(harnesses, 28),
			fmt.Sprintf("%d", len(ws.ConfiguredMCPs)),
			fmt.Sprintf("%d", len(ws.InstalledSkills)),
			truncateCol(ws.Path, 44),
		})
	}
	writeTable(f.out, []string{"PROJECT", "WORKSPACE", "AGENT", "HOST", "STATUS", "HARNESSES", "MCPS", "SKILLS", "PATH"}, rows)
}

func (f *formatter) printOrcaConfigureResult(res models.OrcaConfigureResult) {
	wsName := res.Workspace.DisplayName
	if wsName == "" {
		wsName = res.Workspace.ID
	}
	if res.Workspace.ProjectName != "" {
		wsName = res.Workspace.ProjectName + "/" + wsName
	}
	_, _ = fmt.Fprintf(f.out, "Workspace:        %s (%s)\n", wsName, res.Workspace.Path)
	_, _ = fmt.Fprintf(f.out, "Target Harnesses: %s\n", strings.Join(res.TargetHarnesses, ", "))

	if len(res.MCPResults) > 0 {
		_, _ = fmt.Fprintln(f.out, "\nMCP Results:")
		f.printApplyResults(res.MCPResults)
	}
	if len(res.SkillResults) > 0 {
		_, _ = fmt.Fprintln(f.out, "\nSkill Results:")
		f.printApplyResults(res.SkillResults)
	}
	if len(res.BlockedSkills) > 0 {
		_, _ = fmt.Fprintf(f.out, "\nBlocked Skills (%d):\n", len(res.BlockedSkills))
		rows := make([][]string, 0, len(res.BlockedSkills))
		for _, b := range res.BlockedSkills {
			rows = append(rows, []string{
				b.Slug,
				strings.ToUpper(string(b.Status)),
				fmt.Sprintf("%d/100", b.RiskScore),
				truncateCol(b.Reason, 64),
			})
		}
		writeTable(f.out, []string{"SLUG", "STATUS", "RISK", "REASON"}, rows)
	}

	_, _ = fmt.Fprintf(f.out, "\nWorkspace Capabilities: %d MCP(s), %d skill(s)\n",
		len(res.Workspace.ConfiguredMCPs), len(res.Workspace.InstalledSkills))
	for _, e := range res.Errors {
		_, _ = fmt.Fprintf(f.err, "error: %s\n", e)
	}
}

func sortedMapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func truncateCol(s string, max int) string {
	if max <= 3 || len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

func (f *formatter) printHostDepsEnv(env models.HostEnvironmentInfo) {
	_, _ = fmt.Fprintf(f.out, "Host Environment: %s/%s (shell=%s, elevated=%t, primary=%s)\n",
		env.OS, env.Arch, env.Shell, env.Elevated, env.PrimaryManager)
	printGroup := func(label string, mgrs []models.PackageManagerInfo) {
		var rows [][]string
		for _, m := range mgrs {
			avail := "no"
			if m.Available {
				avail = "yes"
			}
			primary := ""
			if m.Primary {
				primary = "*"
			}
			rows = append(rows, []string{m.ID + primary, m.Command, avail, truncateCol(m.Path, 42)})
		}
		if len(rows) > 0 {
			_, _ = fmt.Fprintf(f.out, "\n%s:\n", label)
			writeTable(f.out, []string{"MANAGER", "CMD", "AVAILABLE", "PATH"}, rows)
		}
	}
	printGroup("System Package Managers", env.SystemManagers)
	printGroup("Ecosystem Managers", env.EcosystemManagers)
}

func (f *formatter) printDepCheckReport(rep models.DependencyCheckReport) {
	_, _ = fmt.Fprintf(f.out, "MCP Dependencies: %s (%s) on %s/%s [primary=%s, all_satisfied=%t, missing=%d]\n",
		rep.MCPSlug, rep.MCPName, rep.Environment.OS, rep.Environment.Arch, rep.Environment.PrimaryManager, rep.AllSatisfied, rep.MissingCount)
	if len(rep.Dependencies) == 0 {
		_, _ = fmt.Fprintln(f.out, "No required or inferred dependencies.")
		return
	}
	rows := make([][]string, 0, len(rep.Dependencies))
	for _, it := range rep.Dependencies {
		status := f.badge("MISSING", "31;1")
		if it.Satisfied {
			status = f.badge("OK", "32;1")
		} else if it.Dependency.Optional {
			status = f.badge("OPT-MISS", "33;1")
		}
		origin := "mapped"
		if it.Inferred {
			origin = "inferred"
		}
		planCmd := it.Error
		if it.InstallPlan != nil {
			planCmd = it.InstallPlan.DisplayCmd
		}
		verOrPath := it.Version
		if verOrPath == "" {
			verOrPath = it.FoundPath
		}
		rows = append(rows, []string{
			it.Dependency.Name,
			origin,
			status,
			truncateCol(verOrPath, 24),
			truncateCol(planCmd, 48),
		})
	}
	writeTable(f.out, []string{"DEP", "SOURCE", "STATUS", "VERSION/PATH", "INSTALL PLAN / NOTE"}, rows)
}

func (f *formatter) printDepInstallReport(rep models.DependencyInstallReport) {
	_, _ = fmt.Fprintf(f.out, "Dependency Install (%s, dry_run=%t, all_satisfied=%t):\n",
		rep.MCPSlug, rep.DryRun, rep.AllSatisfied)
	rows := make([][]string, 0, len(rep.Results))
	for _, r := range rep.Results {
		cmd := ""
		if r.Plan != nil {
			cmd = r.Plan.DisplayCmd
		}
		detail := r.Error
		if detail == "" {
			detail = cmd
		}
		rows = append(rows, []string{r.Name, r.Status, truncateCol(detail, 56)})
	}
	writeTable(f.out, []string{"DEP", "RESULT", "COMMAND / ERROR"}, rows)
	for _, e := range rep.Errors {
		_, _ = fmt.Fprintf(f.err, "  error: %s\n", e)
	}
}

func (f *formatter) printPluginList(items []models.AntigravityPlugin) {
	if len(items) == 0 {
		_, _ = fmt.Fprintln(f.out, "No Antigravity plugins found.")
		return
	}
	rows := make([][]string, 0, len(items))
	for _, p := range items {
		share := "no"
		if p.Shareable {
			share = "yes"
		}
		comps := fmt.Sprintf("M:%d S:%d A:%d R:%d", len(p.MCPServers), len(p.Skills), len(p.Agents), len(p.Rules))
		rows = append(rows, []string{
			p.Slug,
			f.statusBadge(p.ValidationStatus),
			fmt.Sprintf("%d", p.RiskScore),
			comps,
			share,
			truncateCol(p.Description, 34),
		})
	}
	writeTable(f.out, []string{"SLUG", "STATUS", "RISK", "COMPONENTS", "SHARE", "DESCRIPTION"}, rows)
}

func (f *formatter) printPluginDetail(p *models.AntigravityPlugin) {
	_, _ = fmt.Fprintf(f.out, "Slug:        %s\n", p.Slug)
	_, _ = fmt.Fprintf(f.out, "Name:        %s\n", p.Name)
	if p.DisplayName != "" {
		_, _ = fmt.Fprintf(f.out, "DisplayName: %s\n", p.DisplayName)
	}
	if p.Version != "" {
		_, _ = fmt.Fprintf(f.out, "Version:     %s\n", p.Version)
	}
	if p.Description != "" {
		_, _ = fmt.Fprintf(f.out, "Description: %s\n", p.Description)
	}
	if p.Author != "" {
		_, _ = fmt.Fprintf(f.out, "Author:      %s\n", p.Author)
	}
	if p.Homepage != "" {
		_, _ = fmt.Fprintf(f.out, "Homepage:    %s\n", p.Homepage)
	}
	if p.Repository != "" {
		_, _ = fmt.Fprintf(f.out, "Repository:  %s\n", p.Repository)
	}
	_, _ = fmt.Fprintf(f.out, "Status:      %s (risk=%d)\n", p.ValidationStatus, p.RiskScore)
	_, _ = fmt.Fprintf(f.out, "Shareable:   %t\n", p.Shareable)
	if p.SHA256 != "" {
		_, _ = fmt.Fprintf(f.out, "SHA256:      %s\n", p.SHA256)
	}
	_, _ = fmt.Fprintf(f.out, "Components:  MCPs=%d Skills=%d Agents=%d Rules=%d Hooks=%t\n",
		len(p.MCPServers), len(p.Skills), len(p.Agents), len(p.Rules), strings.TrimSpace(p.HooksJSON) != "")
	if len(p.Tags) > 0 {
		_, _ = fmt.Fprintf(f.out, "Tags:        %s\n", strings.Join(p.Tags, ", "))
	}
	if p.Validation != nil {
		_, _ = fmt.Fprintln(f.out)
		f.printValidationReportTo(f.out, *p.Validation)
	}
}

func (f *formatter) printInstalledPlugins(items []models.InstalledAntigravityPlugin) {
	if len(items) == 0 {
		_, _ = fmt.Fprintln(f.out, "No Antigravity plugins installed on disk.")
		return
	}
	rows := make([][]string, 0, len(items))
	for _, it := range items {
		enabled := "enabled"
		if !it.Enabled {
			enabled = "disabled"
		}
		if it.ReadOnly {
			enabled += " (ro)"
		}
		comps := fmt.Sprintf("M:%d S:%d A:%d R:%d", len(it.MCPServers), len(it.Skills), len(it.Agents), len(it.Rules))
		if it.HasHooks {
			comps += " H"
		}
		rows = append(rows, []string{
			it.DirName,
			it.Scope,
			enabled,
			comps,
			it.CatalogSlug,
			truncateCol(it.Path, 42),
		})
	}
	writeTable(f.out, []string{"DIR", "SCOPE", "STATE", "COMPONENTS", "CATALOG", "PATH"}, rows)
}
