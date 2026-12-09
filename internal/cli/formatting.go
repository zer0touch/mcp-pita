package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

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
		_, _ = fmt.Fprintf(w, "  - %s %s (%s) @ %s: %s\n",
			f.severityBadge(finding.Severity), finding.RuleID, finding.Category, loc, finding.Title)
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
	_, _ = fmt.Fprintf(f.out, "  MCPs:   +%d added, ~%d updated\n", res.MCPsAdded, res.MCPsUpdated)
	_, _ = fmt.Fprintf(f.out, "  Skills: +%d added, ~%d updated, %d rejected\n", res.SkillsAdded, res.SkillsUpdated, len(res.SkillsRejected))
	for _, rej := range res.SkillsRejected {
		_, _ = fmt.Fprintf(f.out, "  Rejected skill %q (%s, risk=%d): %s\n", rej.Slug, rej.Status, rej.RiskScore, rej.Reason)
	}
	for _, e := range res.Errors {
		_, _ = fmt.Fprintf(f.err, "  Error: %s\n", e)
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
