package embeddings

import (
	"context"
	"hash/fnv"
	"math"
	"strings"
	"unicode"
)

const localModelName = "mcp-pita-hash-384-v1"

// LocalEmbedder is a zero-dependency, deterministic semantic embedder using
// camelCase/snake_case tokenization, light suffix stemming, developer/AI domain
// synonym expansion, and dual FNV-1a signed feature hashing.
type LocalEmbedder struct {
	dims int
}

// NewLocalEmbedder creates a deterministic local Embedder. If dimensions <= 0,
// DefaultDimensions (384) is used.
func NewLocalEmbedder(dimensions int) *LocalEmbedder {
	if dimensions <= 0 {
		dimensions = DefaultDimensions
	}
	return &LocalEmbedder{dims: dimensions}
}

// Provider returns "local".
func (e *LocalEmbedder) Provider() string {
	return "local"
}

// Model returns the local embedding model identifier.
func (e *LocalEmbedder) Model() string {
	return localModelName
}

// Dimensions returns the configured embedding dimensionality.
func (e *LocalEmbedder) Dimensions() int {
	return e.dims
}

// Embed computes a normalized deterministic semantic vector for text.
func (e *LocalEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	rawTokens := tokenize(text)
	if len(rawTokens) == 0 {
		return make([]float32, e.dims), nil
	}

	// Filter common English filler words, keeping original tokens if all were stopwords.
	tokens := make([]string, 0, len(rawTokens))
	for _, tok := range rawTokens {
		if _, isStop := stopWords[tok]; !isStop {
			tokens = append(tokens, tok)
		}
	}
	if len(tokens) == 0 {
		tokens = rawTokens
	}

	// Accumulate feature counts before applying sublinear TF damping and hashing.
	rawCounts := make(map[string]int, len(tokens))
	stemCounts := make(map[string]int, len(tokens))
	synCounts := make(map[string]int, len(tokens)*2)
	bigramCounts := make(map[string]int, len(tokens))
	c3Counts := make(map[string]int, len(tokens)*4)
	c4Counts := make(map[string]int, len(tokens)*4)

	stems := make([]string, len(tokens))
	for i, tok := range tokens {
		stem := lightStem(tok)
		stems[i] = stem

		rawCounts[tok]++
		stemCounts[stem]++

		// Expand domain synonyms from both raw token and stemmed form.
		seenSyn := make(map[string]struct{}, 4)
		for _, syn := range lookupSynonyms(tok) {
			if _, ok := seenSyn[syn]; !ok {
				seenSyn[syn] = struct{}{}
				synCounts[syn]++
			}
		}
		if stem != tok {
			for _, syn := range lookupSynonyms(stem) {
				if _, ok := seenSyn[syn]; !ok {
					seenSyn[syn] = struct{}{}
					synCounts[syn]++
				}
			}
		}

		// Character 3-grams and 4-grams for fuzzy/typo matching.
		if len(tok) >= 3 {
			padded := "<" + tok + ">"
			for j := 0; j+3 <= len(padded); j++ {
				c3Counts[padded[j:j+3]]++
			}
			for j := 0; j+4 <= len(padded); j++ {
				c4Counts[padded[j:j+4]]++
			}
		}
	}

	for i := 0; i+1 < len(stems); i++ {
		bg := stems[i] + "_" + stems[i+1]
		bigramCounts[bg]++
	}

	vec := make([]float64, e.dims)

	// Unigrams carry high weight (canonical stem + exact-form boost when inflected).
	for stem, count := range stemCounts {
		addHashedFeature(vec, "s:"+stem, 1.45*sublinearTF(count))
	}
	for tok, count := range rawCounts {
		if lightStem(tok) != tok {
			addHashedFeature(vec, "u:"+tok, 0.50*sublinearTF(count))
		}
	}

	// Domain synonyms carry medium-high semantic weight.
	for syn, count := range synCounts {
		addHashedFeature(vec, "syn:"+syn, 1.25*sublinearTF(count))
	}

	// Word bigrams carry medium weight.
	for bg, count := range bigramCounts {
		addHashedFeature(vec, "bg:"+bg, 0.80*sublinearTF(count))
	}

	// Character 3-4-grams carry lower weight for fuzzy/partial matching.
	for g, count := range c3Counts {
		addHashedFeature(vec, "c3:"+g, 0.10*sublinearTF(count))
	}
	for g, count := range c4Counts {
		addHashedFeature(vec, "c4:"+g, 0.13*sublinearTF(count))
	}

	out := make([]float32, e.dims)
	for i, v := range vec {
		out[i] = float32(v)
	}
	return Normalize(out), nil
}

// EmbedBatch embeds every string in texts in order.
func (e *LocalEmbedder) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	out := make([][]float32, len(texts))
	for i, text := range texts {
		vec, err := e.Embed(ctx, text)
		if err != nil {
			return nil, err
		}
		out[i] = vec
	}
	return out, nil
}

func sublinearTF(count int) float64 {
	if count <= 1 {
		return 1.0
	}
	return 1.0 + 0.5*math.Log(float64(count))
}

func addHashedFeature(vec []float64, feature string, weight float64) {
	dims := uint64(len(vec))
	if dims == 0 || weight == 0 {
		return
	}

	hBucket := fnv.New64a()
	_, _ = hBucket.Write([]byte("b\x00"))
	_, _ = hBucket.Write([]byte(feature))
	bucket := int(hBucket.Sum64() % dims)

	hSign := fnv.New64a()
	_, _ = hSign.Write([]byte("s\x00"))
	_, _ = hSign.Write([]byte(feature))
	sign := 1.0
	if hSign.Sum64()&1 == 1 {
		sign = -1.0
	}

	vec[bucket] += sign * weight
}

// tokenize splits text into lowercase alphanumeric tokens, breaking on punctuation,
// whitespace, snake_case, kebab-case, slashes, dots, and camelCase/PascalCase boundaries.
func tokenize(text string) []string {
	if text == "" {
		return nil
	}

	runes := []rune(text)
	var tokens []string
	var cur strings.Builder

	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, strings.ToLower(cur.String()))
			cur.Reset()
		}
	}

	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}

		if cur.Len() > 0 && unicode.IsUpper(r) {
			prev := runes[i-1]
			var next rune
			if i+1 < len(runes) {
				next = runes[i+1]
			}
			// Split on lower/digit -> Upper (getUser, v2Api) or ACRONYMWord (HTTPServer, userID).
			if unicode.IsLower(prev) || unicode.IsDigit(prev) ||
				(unicode.IsUpper(prev) && next != 0 && unicode.IsLower(next)) {
				flush()
			}
		}

		cur.WriteRune(r)
	}
	flush()
	return tokens
}

var stopWords = map[string]struct{}{
	"a": {}, "an": {}, "the": {}, "and": {}, "or": {}, "but": {},
	"of": {}, "to": {}, "for": {}, "with": {}, "from": {}, "as": {},
	"is": {}, "are": {}, "was": {}, "were": {}, "be": {}, "been": {},
	"being": {}, "this": {}, "that": {}, "these": {}, "those": {},
	"it": {}, "its": {}, "by": {}, "on": {}, "at": {},
}

var protectedStems = map[string]struct{}{
	"postgres": {}, "postgresql": {}, "redis": {}, "sqlite": {}, "surreal": {},
	"surrealdb": {}, "mysql": {}, "mongodb": {}, "css": {}, "scss": {}, "sass": {},
	"less": {}, "https": {}, "http": {}, "k8s": {}, "oauth": {}, "oauth2": {},
	"macos": {}, "ios": {}, "linux": {}, "unix": {}, "aws": {}, "gcs": {},
	"tls": {}, "ssl": {}, "dns": {}, "ssh": {}, "git": {}, "github": {},
	"gitlab": {}, "embed": {}, "status": {}, "prometheus": {}, "docker": {},
	"kubernetes": {}, "nextjs": {}, "nodejs": {}, "typescript": {}, "javascript": {},
	"graphql": {}, "grpc": {}, "mcp": {}, "pita": {}, "go": {}, "rust": {},
	"python": {}, "yaml": {}, "toml": {}, "json": {}, "string": {}, "spring": {},
	"thing": {}, "bring": {}, "during": {}, "using": {}, "need": {}, "seed": {},
	"feed": {}, "speed": {}, "cred": {}, "credentials": {}, "database": {},
}

// lightStem normalizes common English inflections while preserving technical terms.
func lightStem(tok string) string {
	if len(tok) <= 3 {
		return tok
	}
	if _, ok := protectedStems[tok]; ok {
		if tok == "credentials" {
			return "credential"
		}
		return tok
	}

	// Adverbial suffix.
	if strings.HasSuffix(tok, "ally") && len(tok) > 6 {
		return tok[:len(tok)-4]
	}
	if strings.HasSuffix(tok, "ly") && len(tok) > 5 {
		tok = tok[:len(tok)-2]
	}

	// Plurals.
	switch {
	case strings.HasSuffix(tok, "ies") && len(tok) > 4:
		tok = tok[:len(tok)-3] + "y"
	case strings.HasSuffix(tok, "sses") && len(tok) > 5:
		tok = tok[:len(tok)-2]
	case (strings.HasSuffix(tok, "ches") || strings.HasSuffix(tok, "shes") ||
		strings.HasSuffix(tok, "xes") || strings.HasSuffix(tok, "zes")) && len(tok) > 4:
		tok = tok[:len(tok)-2]
	case strings.HasSuffix(tok, "s") && len(tok) > 3 &&
		!strings.HasSuffix(tok, "ss") && !strings.HasSuffix(tok, "us") &&
		!strings.HasSuffix(tok, "is") && !strings.HasSuffix(tok, "os") &&
		!strings.HasSuffix(tok, "as"):
		tok = tok[:len(tok)-1]
	}

	// Nominalizations / verb forms.
	switch {
	case strings.HasSuffix(tok, "ment") && len(tok) > 6:
		tok = tok[:len(tok)-4]
	case strings.HasSuffix(tok, "ation") && len(tok) > 8:
		tok = tok[:len(tok)-5]
	case strings.HasSuffix(tok, "ing") && len(tok) > 5:
		base := tok[:len(tok)-3]
		if len(base) >= 3 {
			tok = dedupTrailingConsonant(base)
		}
	case strings.HasSuffix(tok, "ed") && len(tok) > 4:
		base := tok[:len(tok)-2]
		if len(base) >= 3 {
			tok = dedupTrailingConsonant(base)
		}
	}

	return tok
}

func dedupTrailingConsonant(s string) string {
	n := len(s)
	if n >= 4 && s[n-1] == s[n-2] {
		c := s[n-1]
		if c != 's' && c != 'l' && c != 'f' && c != 'z' {
			return s[:n-1]
		}
	}
	return s
}

// domainClusters maps developer and AI domain concepts to tightly-coupled
// and broad semantic synonym groups.
var domainClusters = []struct {
	concept string
	terms   []string
}{
	// Authentication & Identity
	{
		concept: "auth",
		terms: []string{
			"auth", "authent", "authenticate", "authentication", "authorize",
			"authorization", "oauth", "oauth2", "oidc", "sso", "jwt", "token",
			"bearer", "login", "signin", "session", "saml", "rbac", "iam",
			"keycloak", "auth0", "clerk", "passkey", "mfa", "2fa", "identity",
		},
	},
	{
		concept: "oauth_jwt",
		terms:   []string{"oauth", "oauth2", "oidc", "jwt", "token", "bearer", "sso", "login"},
	},

	// Databases & Storage
	{
		concept: "db",
		terms: []string{
			"db", "database", "sql", "nosql", "surreal", "surrealdb", "surrealql",
			"sqlite", "sqlite3", "postgres", "postgresql", "psql", "pg", "pgvector",
			"mysql", "mariadb", "duckdb", "libsql", "turso", "redis", "mongo",
			"mongodb", "dynamo", "dynamodb", "prisma", "drizzle", "orm", "schema",
			"migration", "migrat", "query", "table", "relational", "storage",
			"store", "persistence", "datastore", "supabase", "neon",
		},
	},
	{
		concept: "postgres",
		terms:   []string{"postgres", "postgresql", "psql", "pg", "pgvector", "supabase", "neon"},
	},
	{
		concept: "sqlite",
		terms:   []string{"sqlite", "sqlite3", "libsql", "turso"},
	},
	{
		concept: "surreal",
		terms:   []string{"surreal", "surrealdb", "surrealql"},
	},
	{
		concept: "sql_relational",
		terms:   []string{"sql", "relational", "query", "table", "schema", "postgres", "postgresql", "sqlite", "mysql"},
	},

	// Security, Auditing & Credentials
	{
		concept: "sec",
		terms: []string{
			"sec", "security", "secure", "vuln", "vulnerability", "cve", "audit",
			"scan", "scanner", "exfil", "exfiltrate", "exfiltration", "leak",
			"credential", "secret", "apikey", "password", "passwd", "ssh", "pgp",
			"gpg", "keychain", "exploit", "malware", "injection", "xss", "csrf",
			"ssrf", "rce", "sandbox", "quarantine", "firewall", "threat", "harden",
			"hardening", "compliance", "encrypt", "encryption", "decrypt", "tls",
			"ssl", "cert", "certificate", "detect", "malicious",
		},
	},
	{
		concept: "cred",
		terms: []string{
			"credential", "secret", "apikey", "password", "passwd", "ssh",
			"private", "key", "keychain", "dotenv", "leak", "exfil",
			"exfiltrate", "exfiltration",
		},
	},
	{
		concept: "audit",
		terms:   []string{"audit", "auditor", "scan", "scanner", "inspect", "detect", "valid", "validate", "validation", "vuln", "vulnerability", "review", "reviewer"},
	},

	// Containers & Orchestration
	{
		concept: "container",
		terms: []string{
			"k8s", "kubernetes", "kubectl", "helm", "pod", "deploy", "deployment",
			"ingress", "docker", "dockerfile", "compose", "container", "containerd",
			"oci", "podman", "cluster", "namespace", "terraform", "ansible",
			"devops", "infra", "infrastructure", "cloud",
		},
	},
	{
		concept: "container_runtime",
		terms:   []string{"k8s", "kubernetes", "pod", "deploy", "deployment", "docker", "container", "cluster"},
	},
	{
		concept: "k8s",
		terms:   []string{"k8s", "kubernetes", "kubectl", "helm", "pod", "cluster", "ingress"},
	},
	{
		concept: "docker",
		terms:   []string{"docker", "dockerfile", "compose", "container", "oci", "podman"},
	},

	// Git & Version Control
	{
		concept: "git",
		terms: []string{
			"git", "github", "gitlab", "bitbucket", "pr", "pull", "merge",
			"commit", "branch", "diff", "rebase", "checkout", "repo", "repository",
			"clone", "fork", "issue", "review", "changelog", "worktree", "vcs",
		},
	},
	{
		concept: "git_review",
		terms:   []string{"pr", "pull", "merge", "diff", "review", "commit", "github", "gitlab"},
	},

	// Memory, Knowledge & Context
	{
		concept: "mem",
		terms: []string{
			"mem", "memory", "context", "knowledge", "recall", "remember", "rag",
			"note", "fact", "decision", "preference", "convention", "gotcha",
			"history", "episodic", "longterm", "graph", "ontology", "bootstrap",
		},
	},

	// Roles, Personas & Agents
	{
		concept: "role",
		terms: []string{
			"role", "persona", "agent", "assistant", "subagent", "harness",
			"prompt", "system", "architect", "reviewer", "auditor", "developer",
			"engineer", "specialist", "workflow", "orchestrat", "orchestrate",
			"orchestration", "swarm",
		},
	},
	{
		concept: "agent_persona",
		terms:   []string{"role", "persona", "agent", "assistant", "subagent", "prompt", "system", "reviewer", "auditor"},
	},

	// Search, Vector & Semantic Discovery
	{
		concept: "search",
		terms: []string{
			"search", "find", "discover", "discovery", "semantic", "vector",
			"embed", "embedding", "cosine", "similarity", "rank", "ranking",
			"retriev", "retrieve", "retrieval", "lookup", "index", "bm25",
			"fts", "hybrid", "match", "query", "rag",
		},
	},
	{
		concept: "semantic_vec",
		terms:   []string{"semantic", "vector", "embed", "embedding", "cosine", "similarity", "rag"},
	},

	// Web, HTTP & APIs
	{
		concept: "web",
		terms: []string{
			"http", "https", "rest", "restful", "graphql", "grpc", "api",
			"endpoint", "webhook", "fetch", "curl", "browser", "playwright",
			"puppeteer", "scrape", "scraping", "dom", "html", "url", "cors",
			"websocket", "sse", "json", "client", "server",
		},
	},

	// UI & Design
	{
		concept: "ui",
		terms: []string{
			"ui", "ux", "frontend", "css", "scss", "tailwind", "html", "dom",
			"component", "design", "color", "picker", "palette", "theme", "font",
			"icon", "svg", "layout", "responsive", "animation", "canvas", "figma",
			"react", "vue", "svelte",
		},
	},

	// Testing & Quality
	{
		concept: "test",
		terms: []string{
			"test", "unit", "integration", "e2e", "spec", "assert", "assertion",
			"mock", "stub", "coverage", "benchmark", "race", "vet", "lint",
			"linter", "ci", "cd", "pipeline", "qa", "debug", "debugger", "profiler",
		},
	},

	// Filesystem & Terminal
	{
		concept: "fs",
		terms: []string{
			"fs", "file", "filesystem", "directory", "dir", "path", "read",
			"write", "glob", "grep", "shell", "bash", "zsh", "cli", "terminal",
			"pty", "tmux", "ghostty", "stdio", "command", "exec",
		},
	},

	// MCP & AI Harnesses
	{
		concept: "mcp",
		terms: []string{
			"mcp", "modelcontextprotocol", "tool", "skill", "plugin", "extension",
			"claude", "codex", "cursor", "opencode", "windsurf", "vscode",
			"antigravity", "gemini", "copilot", "harness",
		},
	},

	// Observability & Telemetry
	{
		concept: "obs",
		terms: []string{
			"log", "logging", "metric", "trace", "tracing", "otel",
			"opentelemetry", "prometheus", "grafana", "telemetry", "monitor",
			"alert", "health",
		},
	},
}

var synonymIndex = buildSynonymIndex()

func buildSynonymIndex() map[string][]string {
	idx := make(map[string][]string, 256)
	for _, cluster := range domainClusters {
		for _, term := range cluster.terms {
			idx[term] = append(idx[term], cluster.concept)
		}
	}
	return idx
}

func lookupSynonyms(tok string) []string {
	return synonymIndex[tok]
}
