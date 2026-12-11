// Package embeddings provides pure-Go semantic vector embeddings, cosine similarity
// helpers, and model text builders for local hashing and external providers.
package embeddings

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/models"
)

// DefaultDimensions is the default vector dimensionality used by LocalEmbedder.
const DefaultDimensions = 384

// Embedder generates normalized float32 semantic embeddings for text inputs.
type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
	EmbedBatch(ctx context.Context, texts []string) ([][]float32, error)
	Dimensions() int
	Provider() string
	Model() string
}

// Config configures which embedding backend and parameters to instantiate via New.
type Config struct {
	Provider   string `json:"provider"`
	Model      string `json:"model"`
	APIKey     string `json:"api_key"`
	BaseURL    string `json:"base_url"`
	Dimensions int    `json:"dimensions"`
}

// New constructs an Embedder matching cfg.Provider:
// "", "auto", or "local" -> LocalEmbedder;
// "ollama" -> OllamaEmbedder;
// "openai" -> OpenAIEmbedder;
// "gemini" -> GeminiEmbedder.
func New(cfg Config) (Embedder, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case "", "auto", "local":
		return NewLocalEmbedder(cfg.Dimensions), nil
	case "ollama":
		return NewOllamaEmbedder(cfg.BaseURL, cfg.Model, cfg.Dimensions), nil
	case "openai":
		return NewOpenAIEmbedder(cfg.BaseURL, cfg.APIKey, cfg.Model, cfg.Dimensions), nil
	case "gemini":
		return NewGeminiEmbedder(cfg.BaseURL, cfg.APIKey, cfg.Model, cfg.Dimensions), nil
	default:
		return nil, fmt.Errorf("embeddings: unsupported provider %q", cfg.Provider)
	}
}

// Normalize returns a new L2 unit-norm copy of v.
// Empty or zero-magnitude vectors are returned cleanly without division by zero.
func Normalize(v []float32) []float32 {
	if v == nil {
		return nil
	}
	if len(v) == 0 {
		return []float32{}
	}

	var sumSq float64
	for _, x := range v {
		fx := float64(x)
		sumSq += fx * fx
	}

	out := make([]float32, len(v))
	if sumSq == 0 || math.IsNaN(sumSq) || math.IsInf(sumSq, 0) {
		return out
	}

	invNorm := 1.0 / math.Sqrt(sumSq)
	for i, x := range v {
		out[i] = float32(float64(x) * invNorm)
	}
	return out
}

// CosineSimilarity computes the cosine similarity in [-1, 1] between two vectors.
// Returns 0 for empty, zero-magnitude, or length-mismatched vectors.
func CosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}

	var dot, normA, normB float64
	for i := range a {
		fa := float64(a[i])
		fb := float64(b[i])
		dot += fa * fb
		normA += fa * fa
		normB += fb * fb
	}

	if normA == 0 || normB == 0 {
		return 0
	}

	denom := math.Sqrt(normA) * math.Sqrt(normB)
	if denom == 0 || math.IsNaN(denom) || math.IsInf(denom, 0) {
		return 0
	}

	sim := dot / denom
	if math.IsNaN(sim) {
		return 0
	}
	if sim > 1 {
		return 1
	}
	if sim < -1 {
		return -1
	}
	return sim
}

// TextForMCP builds a searchable semantic text representation of an MCPServer
// without exposing secret Env or Headers values.
func TextForMCP(m models.MCPServer) string {
	var depParts []string
	for _, dep := range m.Dependencies {
		depParts = append(depParts, dep.Name, dep.Package)
	}
	return joinNonEmpty(
		m.Name,
		m.Slug,
		m.Description,
		string(m.Transport),
		m.Command,
		strings.Join(m.Args, " "),
		strings.Join(depParts, " "),
		strings.Join(m.Tags, " "),
	)
}

// TextForPlugin builds a searchable semantic text representation of an AntigravityPlugin.
func TextForPlugin(p models.AntigravityPlugin) string {
	parts := []string{
		p.Slug,
		p.Name,
		p.DisplayName,
		p.Description,
		p.Author,
		strings.Join(p.Tags, " "),
		strings.Join(p.SuggestedPrompts, " "),
	}
	for _, sk := range p.Skills {
		parts = append(parts, sk.Slug, sk.Name, sk.Description)
	}
	for _, m := range p.MCPServers {
		parts = append(parts, m.Slug, m.Name, m.Description)
	}
	for k := range p.Agents {
		parts = append(parts, k)
	}
	for k, v := range p.Rules {
		parts = append(parts, k, truncateText(v, 1500))
	}
	if p.Readme != "" {
		parts = append(parts, truncateText(p.Readme, 2000))
	}
	return joinNonEmpty(parts...)
}

// TextForSkill builds a searchable semantic text representation of a Skill.
func TextForSkill(s models.Skill) string {
	return joinNonEmpty(
		s.Name,
		s.Slug,
		s.Description,
		strings.Join(s.Tags, " "),
		truncateText(s.Content, 6000),
	)
}

// TextForRole builds a searchable semantic text representation of a Role.
func TextForRole(r models.Role) string {
	return joinNonEmpty(
		r.Name,
		r.Slug,
		r.Description,
		strings.Join(r.Capabilities, " "),
		strings.Join(r.RecommendedSkills, " "),
		strings.Join(r.RecommendedMCPs, " "),
		r.DefaultHarness,
		strings.Join(r.Tags, " "),
		truncateText(r.SystemPrompt, 4000),
	)
}

// TextForMemory builds a searchable semantic text representation of a Memory.
func TextForMemory(m models.Memory) string {
	return joinNonEmpty(
		m.Title,
		m.Slug,
		string(m.Kind),
		string(m.Scope),
		m.RoleSlug,
		m.Summary,
		strings.Join(m.Tags, " "),
		truncateText(m.Content, 6000),
	)
}

func joinNonEmpty(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			kept = append(kept, trimmed)
		}
	}
	return strings.Join(kept, "\n")
}

func truncateText(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if maxRunes <= 0 || len(s) <= maxRunes {
		return s
	}
	count := 0
	for i := range s {
		if count == maxRunes {
			return strings.TrimSpace(s[:i])
		}
		count++
	}
	return s
}
