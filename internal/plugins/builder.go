package plugins

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
	"gopkg.in/yaml.v3"
)

// CatalogueReader abstracts store lookups needed to assemble an AntigravityPlugin without
// introducing a direct dependency on internal/store (preserving CGO-free cross-OS builds).
type CatalogueReader interface {
	GetMCPBySlug(ctx context.Context, slug string) (*models.MCPServer, error)
	GetSkillBySlug(ctx context.Context, slug string) (*models.Skill, error)
	GetRoleBySlug(ctx context.Context, slug string) (*models.Role, error)
}

// BuildFromCatalogue assembles, validates, and returns an AntigravityPlugin containing
// selected validated MCPs, safe skills, role-derived subagents, rules, and hooks.
func BuildFromCatalogue(ctx context.Context, reader CatalogueReader, req models.PluginBuildRequest) (*models.AntigravityPlugin, error) {
	if reader == nil {
		return nil, errors.New("catalogue reader is required")
	}

	slug := models.NormalizeSlug(req.Slug)
	if slug == "" {
		slug = models.NormalizeSlug(req.Name)
	}
	if slug == "" {
		return nil, errors.New("plugin slug or name is required")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = slug
	}

	wantShareable := true
	if req.Shareable != nil {
		wantShareable = *req.Shareable
	}

	plug := &models.AntigravityPlugin{
		Slug:             slug,
		Name:             name,
		DisplayName:      strings.TrimSpace(req.DisplayName),
		Version:          strings.TrimSpace(req.Version),
		Description:      strings.TrimSpace(req.Description),
		Author:           strings.TrimSpace(req.Author),
		Homepage:         strings.TrimSpace(req.Homepage),
		Repository:       strings.TrimSpace(req.Repository),
		SuggestedPrompts: cloneStrings(req.SuggestedPrompts),
		Tags:             cloneStrings(req.Tags),
		Source:           "catalogue-builder",
		Shareable:        wantShareable,
	}

	if plug.Version == "" {
		plug.Version = "0.1.0"
	}

	// 1. Collect validated MCP servers.
	for _, rawSlug := range req.MCPSlugs {
		s := models.NormalizeSlug(rawSlug)
		if s == "" {
			continue
		}
		mcp, err := reader.GetMCPBySlug(ctx, s)
		if err != nil {
			return nil, fmt.Errorf("load mcp %q: %w", s, err)
		}
		if !mcp.Validated {
			return nil, fmt.Errorf("mcp %q is not validated and cannot be bundled", mcp.Slug)
		}
		plug.MCPServers = append(plug.MCPServers, *mcp)
	}
	if len(plug.MCPServers) > 0 {
		renderedMCP, err := harness.RenderStandardMCPConfig(plug.MCPServers)
		if err != nil {
			return nil, fmt.Errorf("render plugin mcp_config.json: %w", err)
		}
		plug.MCPConfig = string(renderedMCP)
	}

	// 2. Collect safe (pass/warn) skills and guarantee non-empty SKILL.md markdown.
	for _, rawSlug := range req.SkillSlugs {
		s := models.NormalizeSlug(rawSlug)
		if s == "" {
			continue
		}
		sk, err := reader.GetSkillBySlug(ctx, s)
		if err != nil {
			return nil, fmt.Errorf("load skill %q: %w", s, err)
		}
		if sk.ValidationStatus != models.StatusPass && sk.ValidationStatus != models.StatusWarn {
			return nil, fmt.Errorf("skill %q has status %s and cannot be bundled", sk.Slug, sk.ValidationStatus)
		}
		skCopy := *sk
		skCopy.Files = cloneStringMap(sk.Files)
		skCopy.Tags = cloneStrings(sk.Tags)
		if strings.TrimSpace(skCopy.Content) == "" {
			skCopy.Content = harness.RenderSkillMarkdown(skCopy)
		}
		plug.Skills = append(plug.Skills, skCopy)
	}

	// 3. Render selected Roles as Antigravity custom subagent markdown files under agents/<slug>.md.
	if len(req.RoleSlugs) > 0 {
		plug.Agents = make(map[string]string, len(req.RoleSlugs))
		for _, rawSlug := range req.RoleSlugs {
			s := models.NormalizeSlug(rawSlug)
			if s == "" {
				continue
			}
			rl, err := reader.GetRoleBySlug(ctx, s)
			if err != nil {
				return nil, fmt.Errorf("load role %q: %w", s, err)
			}
			plug.Agents["agents/"+rl.Slug+".md"] = renderRoleAgentMarkdown(*rl)
		}
	}

	if strings.TrimSpace(req.RulesMarkdown) != "" {
		plug.Rules = map[string]string{
			"rules/AGENTS.md": strings.TrimRight(req.RulesMarkdown, "\r\n") + "\n",
		}
	}
	if strings.TrimSpace(req.HooksJSON) != "" {
		plug.HooksJSON = strings.TrimSpace(req.HooksJSON) + "\n"
	}

	plug.ManifestJSON = RenderManifest(*plug)
	plug.Readme = renderGeneratedReadme(*plug)
	ValidatePlugin(plug)
	return plug, nil
}

func renderRoleAgentMarkdown(role models.Role) string {
	fm := struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description,omitempty"`
	}{
		Name:        role.Slug,
		Description: role.Description,
	}
	if role.Name != "" && role.Slug == "" {
		fm.Name = role.Name
	}
	yamlBytes, err := yaml.Marshal(&fm)
	var b strings.Builder
	b.WriteString("---\n")
	if err == nil {
		b.Write(yamlBytes)
	} else {
		_, _ = fmt.Fprintf(&b, "name: %q\n", fm.Name)
	}
	b.WriteString("---\n\n")
	if role.Name != "" {
		_, _ = fmt.Fprintf(&b, "# %s\n\n", role.Name)
	}
	if strings.TrimSpace(role.SystemPrompt) != "" {
		b.WriteString(strings.TrimSpace(role.SystemPrompt))
		b.WriteByte('\n')
	}
	return b.String()
}

func renderGeneratedReadme(p models.AntigravityPlugin) string {
	title := strings.TrimSpace(p.DisplayName)
	if title == "" {
		title = p.Name
	}
	var b strings.Builder
	_, _ = fmt.Fprintf(&b, "# %s\n\n", title)
	if p.Description != "" {
		_, _ = fmt.Fprintf(&b, "%s\n\n", p.Description)
	}
	_, _ = fmt.Fprintf(&b, "Bundled by **MCP PITA** (%d skills, %d MCP servers, %d agents, %d rule files).\n",
		len(p.Skills), len(p.MCPServers), len(p.Agents), len(p.Rules))
	return b.String()
}
