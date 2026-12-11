// Package plugins provides Google Antigravity plugin discovery, JSONC manifest handling,
// security validation, catalogue-to-plugin packaging, external import, and atomic installation.
package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
)

// officialManifestKeys lists the top-level plugin.json fields recognized by the Antigravity loader.
var officialManifestKeys = map[string]bool{
	"$schema":          true,
	"name":             true,
	"displayName":      true,
	"version":          true,
	"description":      true,
	"author":           true,
	"homepage":         true,
	"repository":       true,
	"logo":             true,
	"suggestedPrompts": true,
	"disabled":         true,
}

// ParsedManifest captures normalized Antigravity plugin.json fields and loader warnings.
type ParsedManifest struct {
	Name             string             `json:"name"`
	DisplayName      string             `json:"displayName,omitempty"`
	Version          string             `json:"version,omitempty"`
	Description      string             `json:"description,omitempty"`
	Author           string             `json:"author,omitempty"`
	AuthorURL        string             `json:"author_url,omitempty"`
	Homepage         string             `json:"homepage,omitempty"`
	Repository       string             `json:"repository,omitempty"`
	Logo             string             `json:"logo,omitempty"`
	SuggestedPrompts []string           `json:"suggestedPrompts,omitempty"`
	Disabled         bool               `json:"disabled,omitempty"`
	UnknownKeys      []string           `json:"unknown_keys,omitempty"`
	InlineMCPServers []models.MCPServer `json:"inline_mcp_servers,omitempty"`
}

// ParseManifest decodes a JSON or JSONC plugin.json payload into structured fields while
// preserving compatibility with string/object author and repository declarations.
func ParseManifest(raw []byte) (ParsedManifest, error) {
	stripped := bytes.TrimSpace(harness.StripJSONC(raw))
	if len(stripped) == 0 {
		return ParsedManifest{}, errors.New("plugin.json is empty")
	}
	if stripped[0] != '{' {
		return ParsedManifest{}, errors.New("plugin.json root value must be a JSON object")
	}

	dec := json.NewDecoder(bytes.NewReader(stripped))
	dec.UseNumber()
	var root map[string]any
	if err := dec.Decode(&root); err != nil {
		return ParsedManifest{}, fmt.Errorf("invalid plugin.json syntax: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return ParsedManifest{}, errors.New("invalid plugin.json: unexpected trailing content")
	}

	var out ParsedManifest
	out.Name = strings.TrimSpace(stringField(root["name"]))
	out.DisplayName = strings.TrimSpace(stringField(root["displayName"]))
	out.Version = strings.TrimSpace(stringField(root["version"]))
	out.Description = strings.TrimSpace(stringField(root["description"]))
	out.Homepage = strings.TrimSpace(stringField(root["homepage"]))
	out.Logo = strings.TrimSpace(stringField(root["logo"]))
	if dis, ok := root["disabled"].(bool); ok {
		out.Disabled = dis
	}

	switch auth := root["author"].(type) {
	case string:
		out.Author = strings.TrimSpace(auth)
	case map[string]any:
		out.Author = strings.TrimSpace(stringField(auth["name"]))
		out.AuthorURL = strings.TrimSpace(stringField(auth["url"]))
	}

	switch repo := root["repository"].(type) {
	case string:
		out.Repository = strings.TrimSpace(repo)
	case map[string]any:
		out.Repository = strings.TrimSpace(stringField(repo["url"]))
	}

	if prompts, ok := root["suggestedPrompts"].([]any); ok {
		for _, item := range prompts {
			if s := strings.TrimSpace(stringField(item)); s != "" {
				out.SuggestedPrompts = append(out.SuggestedPrompts, s)
			}
		}
	}

	if _, hasMCP := root["mcpServers"]; hasMCP {
		if srvs, err := harness.ParseStandardMCPConfig(raw, "plugin.json"); err == nil && len(srvs) > 0 {
			out.InlineMCPServers = srvs
		}
	}

	for k := range root {
		if !officialManifestKeys[k] {
			out.UnknownKeys = append(out.UnknownKeys, k)
		}
	}
	sort.Strings(out.UnknownKeys)

	return out, nil
}

// RenderManifest serializes an AntigravityPlugin into canonical plugin.json containing only
// official Antigravity top-level keys.
func RenderManifest(p models.AntigravityPlugin) string {
	doc := make(map[string]any)
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = strings.TrimSpace(p.Slug)
	}
	if name != "" {
		doc["name"] = name
	}
	if strings.TrimSpace(p.DisplayName) != "" {
		doc["displayName"] = strings.TrimSpace(p.DisplayName)
	}
	if strings.TrimSpace(p.Version) != "" {
		doc["version"] = strings.TrimSpace(p.Version)
	}
	if strings.TrimSpace(p.Description) != "" {
		doc["description"] = strings.TrimSpace(p.Description)
	}
	if strings.TrimSpace(p.Author) != "" {
		if strings.TrimSpace(p.AuthorURL) != "" {
			doc["author"] = map[string]string{
				"name": strings.TrimSpace(p.Author),
				"url":  strings.TrimSpace(p.AuthorURL),
			}
		} else {
			doc["author"] = strings.TrimSpace(p.Author)
		}
	}
	if strings.TrimSpace(p.Homepage) != "" {
		doc["homepage"] = strings.TrimSpace(p.Homepage)
	}
	if strings.TrimSpace(p.Repository) != "" {
		doc["repository"] = strings.TrimSpace(p.Repository)
	}
	if strings.TrimSpace(p.Logo) != "" {
		doc["logo"] = strings.TrimSpace(p.Logo)
	}
	if len(p.SuggestedPrompts) > 0 {
		prompts := make([]string, 0, len(p.SuggestedPrompts))
		for _, pr := range p.SuggestedPrompts {
			if trimmed := strings.TrimSpace(pr); trimmed != "" {
				prompts = append(prompts, trimmed)
			}
		}
		if len(prompts) > 0 {
			doc["suggestedPrompts"] = prompts
		}
	}
	if p.DisabledByDefault {
		doc["disabled"] = true
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return "{}\n"
	}
	return buf.String()
}

func stringField(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
