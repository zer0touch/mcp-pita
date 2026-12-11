// Package cli implements the command-line interface for mcp-pita.
package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zer0touch/mcp-pita/internal/agentscan"
	"github.com/zer0touch/mcp-pita/internal/deps"
	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/mcpserver"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/network"
	"github.com/zer0touch/mcp-pita/internal/orca"
	"github.com/zer0touch/mcp-pita/internal/server"
	"github.com/zer0touch/mcp-pita/internal/skillimport"
	"github.com/zer0touch/mcp-pita/internal/store"
	"github.com/zer0touch/mcp-pita/internal/terminal"
	"github.com/zer0touch/mcp-pita/internal/ui"
	"github.com/zer0touch/mcp-pita/internal/validator"
	"gopkg.in/yaml.v3"
)

// Build metadata variables (overridden via -ldflags at build time).
var (
	Version = "2.0.0"
	Commit  = "none"
	Date    = "unknown"
)

type globalOptions struct {
	DBPath        string
	TursoToken    string
	ProjectDir    string
	ProjectSet    bool
	EmbedProvider string
	EmbedModel    string
	EmbedAPIKey   string
	EmbedBaseURL  string
	AgentScanner  string
	JSON          bool
	Verbose       bool
}

type stringSliceFlag []string

func (s *stringSliceFlag) String() string { return strings.Join(*s, ",") }
func (s *stringSliceFlag) Set(val string) error {
	*s = append(*s, val)
	return nil
}

type csvSliceFlag []string

func (c *csvSliceFlag) String() string { return strings.Join(*c, ",") }
func (c *csvSliceFlag) Set(val string) error {
	for _, part := range strings.Split(val, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			*c = append(*c, trimmed)
		}
	}
	return nil
}

// knownValueFlags lists flags across all commands that consume the next argv token.
var knownValueFlags = map[string]bool{
	"db":             true,
	"turso-token":    true,
	"project":        true,
	"embed-provider": true,
	"embed-model":    true,
	"embed-api-key":  true,
	"embed-base-url": true,
	"agent-scanner":  true,
	"name":           true,
	"transport":      true,
	"cmd":            true,
	"args":           true,
	"arg":            true,
	"url":            true,
	"header":         true,
	"env":            true,
	"cwd":            true,
	"tag":            true,
	"desc":           true,
	"description":    true,
	"scope":          true,
	"harness":        true,
	"file":           true,
	"dir":            true,
	"version":        true,
	"author":         true,
	"status":         true,
	"query":          true,
	"token":          true,
	"addr":           true,
	"host":           true,
	"port":           true,
	"discover-port":  true,
	"sync-interval":  true,
	"mesh-token":     true,
	"timeout":        true,
	"node-name":      true,
	"prompt":         true,
	"system-prompt":  true,
	"capability":     true,
	"skill":          true,
	"mcp":            true,
	"rm-mcp":         true,
	"rm-skill":       true,
	"slug":           true,
	"title":          true,
	"content":        true,
	"summary":        true,
	"kind":           true,
	"role":           true,
	"agent":          true,
	"importance":     true,
	"confidence":     true,
	"limit":          true,
	"expires":        true,
	"weight":         true,
	"note":           true,
	"type":           true,
	"types":          true,
	"task":           true,
	"dep":            true,
	"check-cmd":      true,
	"version-arg":    true,
	"min-version":    true,
	"package":        true,
	"pkg":            true,
	"hint":           true,
	"display-name":   true,
	"homepage":       true,
	"repository":     true,
	"rules-file":     true,
	"hooks-file":     true,
	"project-dir":    true,
}

// Run executes the mcp-pita CLI with the provided arguments and streams,
// returning a process exit code without calling os.Exit.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}

	gopts, rest, helpRequested, err := parseGlobalOptions(args)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	rest = hoistSubcommand(rest)

	fmtr := newFormatter(stdout, stderr)

	if len(rest) == 0 {
		printHelp(stdout)
		return 0
	}

	cmd := strings.ToLower(rest[0])
	if cmd == "help" || cmd == "--help" || cmd == "-h" {
		if len(rest) > 1 {
			printCommandHelp(stdout, strings.ToLower(rest[1]))
			return 0
		}
		printHelp(stdout)
		return 0
	}
	if helpRequested && len(rest) == 1 {
		printCommandHelp(stdout, cmd)
		return 0
	}
	if helpRequested {
		printCommandHelp(stdout, cmd)
		return 0
	}

	switch cmd {
	case "version":
		return runVersion(gopts, stdout)
	case "mcp":
		return runMCPCmd(ctx, gopts, rest[1:], fmtr)
	case "skill":
		return runSkillCmd(ctx, gopts, rest[1:], fmtr)
	case "plugin":
		return runPluginCmd(ctx, gopts, rest[1:], fmtr)
	case "role":
		return runRoleCmd(ctx, gopts, rest[1:], fmtr)
	case "memory":
		return runMemoryCmd(ctx, gopts, rest[1:], fmtr)
	case "discover":
		return runDiscoverCmd(ctx, gopts, rest[1:], fmtr)
	case "bootstrap":
		return runBootstrapCmd(ctx, gopts, rest[1:], fmtr)
	case "scanner":
		return runScannerCmd(ctx, gopts, rest[1:], fmtr)
	case "harness":
		return runHarnessCmd(ctx, gopts, rest[1:], fmtr)
	case "orca":
		return runOrcaCmd(ctx, gopts, rest[1:], fmtr)
	case "sync":
		return runSyncCmd(ctx, gopts, rest[1:], fmtr)
	case "serve":
		return runServeCmd(ctx, gopts, rest[1:], stdout, stderr, false)
	case "ui":
		return runServeCmd(ctx, gopts, rest[1:], stdout, stderr, true)
	case "mcp-stdio":
		return runMCPStdioCmd(ctx, gopts, rest[1:], stdin, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "unknown command %q\n\n", rest[0])
		printHelp(stderr)
		return 2
	}
}

func parseGlobalOptions(args []string) (globalOptions, []string, bool, error) {
	embedProvider := strings.TrimSpace(os.Getenv("MCP_PITA_EMBED_PROVIDER"))
	if embedProvider == "" {
		embedProvider = "local"
	}
	opts := globalOptions{
		DBPath:        os.Getenv("MCP_PITA_DB"),
		TursoToken:    os.Getenv("MCP_PITA_TURSO_AUTH_TOKEN"),
		ProjectDir:    ".",
		EmbedProvider: embedProvider,
		EmbedModel:    os.Getenv("MCP_PITA_EMBED_MODEL"),
		EmbedAPIKey:   os.Getenv("MCP_PITA_EMBED_API_KEY"),
		EmbedBaseURL:  os.Getenv("MCP_PITA_EMBED_BASE_URL"),
		AgentScanner:  os.Getenv("MCP_PITA_AGENT_SCANNER"),
	}

	var rest []string
	helpRequested := false
	stopFlags := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if stopFlags {
			rest = append(rest, arg)
			continue
		}
		if arg == "--" {
			stopFlags = true
			rest = append(rest, arg)
			continue
		}
		if arg == "-h" || arg == "--help" {
			helpRequested = true
			continue
		}
		if arg == "-v" || arg == "--verbose" {
			opts.Verbose = true
			continue
		}
		if arg == "--json" {
			opts.JSON = true
			continue
		}
		if strings.HasPrefix(arg, "--json=") {
			v, err := parseBoolFlagVal(strings.TrimPrefix(arg, "--json="))
			if err != nil {
				return opts, nil, false, fmt.Errorf("invalid --json value: %w", err)
			}
			opts.JSON = v
			continue
		}
		if strings.HasPrefix(arg, "--verbose=") || strings.HasPrefix(arg, "-v=") {
			val := strings.SplitN(arg, "=", 2)[1]
			v, err := parseBoolFlagVal(val)
			if err != nil {
				return opts, nil, false, fmt.Errorf("invalid --verbose value: %w", err)
			}
			opts.Verbose = v
			continue
		}
		if arg == "--db" || arg == "-db" {
			if i+1 >= len(args) {
				return opts, nil, false, errors.New("--db requires a value")
			}
			i++
			opts.DBPath = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--db=") {
			opts.DBPath = strings.TrimPrefix(arg, "--db=")
			continue
		}
		if arg == "--turso-token" || arg == "-turso-token" {
			if i+1 >= len(args) {
				return opts, nil, false, errors.New("--turso-token requires a value")
			}
			i++
			opts.TursoToken = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--turso-token=") {
			opts.TursoToken = strings.TrimPrefix(arg, "--turso-token=")
			continue
		}
		if arg == "--project" || arg == "-project" {
			if i+1 >= len(args) {
				return opts, nil, false, errors.New("--project requires a value")
			}
			i++
			opts.ProjectDir = args[i]
			opts.ProjectSet = true
			continue
		}
		if strings.HasPrefix(arg, "--project=") {
			opts.ProjectDir = strings.TrimPrefix(arg, "--project=")
			opts.ProjectSet = true
			continue
		}
		if arg == "--embed-provider" || arg == "-embed-provider" {
			if i+1 >= len(args) {
				return opts, nil, false, errors.New("--embed-provider requires a value")
			}
			i++
			opts.EmbedProvider = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--embed-provider=") {
			opts.EmbedProvider = strings.TrimPrefix(arg, "--embed-provider=")
			continue
		}
		if arg == "--embed-model" || arg == "-embed-model" {
			if i+1 >= len(args) {
				return opts, nil, false, errors.New("--embed-model requires a value")
			}
			i++
			opts.EmbedModel = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--embed-model=") {
			opts.EmbedModel = strings.TrimPrefix(arg, "--embed-model=")
			continue
		}
		if arg == "--embed-api-key" || arg == "-embed-api-key" {
			if i+1 >= len(args) {
				return opts, nil, false, errors.New("--embed-api-key requires a value")
			}
			i++
			opts.EmbedAPIKey = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--embed-api-key=") {
			opts.EmbedAPIKey = strings.TrimPrefix(arg, "--embed-api-key=")
			continue
		}
		if arg == "--embed-base-url" || arg == "-embed-base-url" {
			if i+1 >= len(args) {
				return opts, nil, false, errors.New("--embed-base-url requires a value")
			}
			i++
			opts.EmbedBaseURL = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--embed-base-url=") {
			opts.EmbedBaseURL = strings.TrimPrefix(arg, "--embed-base-url=")
			continue
		}
		if arg == "--agent-scanner" || arg == "-agent-scanner" {
			if i+1 >= len(args) {
				return opts, nil, false, errors.New("--agent-scanner requires a value")
			}
			i++
			opts.AgentScanner = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--agent-scanner=") {
			opts.AgentScanner = strings.TrimPrefix(arg, "--agent-scanner=")
			continue
		}

		// Preserve non-global flags and their values intact so `--arg -v` does not trigger global flags.
		if strings.HasPrefix(arg, "-") && !strings.Contains(arg, "=") {
			name := strings.TrimLeft(arg, "-")
			if knownValueFlags[name] {
				rest = append(rest, arg)
				if i+1 < len(args) {
					i++
					rest = append(rest, args[i])
				}
				continue
			}
		}

		rest = append(rest, arg)
	}

	return opts, rest, helpRequested, nil
}

func hoistSubcommand(args []string) []string {
	if len(args) == 0 || !strings.HasPrefix(args[0], "-") {
		return args
	}
	knownCmds := map[string]bool{
		"mcp": true, "skill": true, "plugin": true, "role": true, "memory": true,
		"discover": true, "bootstrap": true, "scanner": true, "harness": true,
		"orca": true, "sync": true, "serve": true, "ui": true,
		"mcp-stdio": true, "version": true, "help": true,
	}
	for i := 0; i < len(args); i++ {
		tok := args[i]
		if tok == "--" {
			break
		}
		if strings.HasPrefix(tok, "-") && len(tok) > 1 {
			if !strings.Contains(tok, "=") {
				name := strings.TrimLeft(tok, "-")
				if knownValueFlags[name] && i+1 < len(args) {
					i++
				}
			}
			continue
		}
		if knownCmds[strings.ToLower(tok)] {
			reordered := make([]string, 0, len(args))
			reordered = append(reordered, tok)
			reordered = append(reordered, args[:i]...)
			reordered = append(reordered, args[i+1:]...)
			return reordered
		}
		break
	}
	return args
}

func parseBoolFlagVal(v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "t", "yes":
		return true, nil
	case "0", "false", "f", "no":
		return false, nil
	default:
		return false, fmt.Errorf("expected true/false, got %q", v)
	}
}

func reorderFlags(args []string) []string {
	var flags []string
	var positionals []string
	stopFlags := false

	for i := 0; i < len(args); i++ {
		a := args[i]
		if stopFlags {
			positionals = append(positionals, a)
			continue
		}
		if a == "--" {
			stopFlags = true
			continue
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			if !strings.Contains(a, "=") {
				name := strings.TrimLeft(a, "-")
				if knownValueFlags[name] && i+1 < len(args) {
					i++
					flags = append(flags, args[i])
				}
			}
			continue
		}
		positionals = append(positionals, a)
	}
	return append(flags, positionals...)
}

func newSubFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func openStore(opts globalOptions) (*store.Store, error) {
	return store.Open(opts.DBPath, opts.TursoToken)
}

func buildEmbedder(opts globalOptions) (embeddings.Embedder, error) {
	return embeddings.New(embeddings.Config{
		Provider:   opts.EmbedProvider,
		Model:      opts.EmbedModel,
		APIKey:     opts.EmbedAPIKey,
		BaseURL:    opts.EmbedBaseURL,
		Dimensions: embeddings.DefaultDimensions,
	})
}

func isKnownAgentID(id string) bool {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "agy", "antigravity", "claude", "claude-code", "gemini", "gemini-cli", "codex", "opencode", "cursor", "cursor-agent", "custom":
		return true
	default:
		return false
	}
}

func buildAgentScanner(spec string) *agentscan.Scanner {
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" {
		return agentscan.NewScanner("", "", 0)
	}
	if isKnownAgentID(trimmed) {
		return agentscan.NewScanner(trimmed, "", 0)
	}
	return agentscan.NewScanner("", trimmed, 0)
}

func runVersion(opts globalOptions, stdout io.Writer) int {
	if opts.JSON {
		return writeJSONOut(stdout, map[string]string{
			"version": Version,
			"commit":  Commit,
			"date":    Date,
		})
	}
	_, _ = fmt.Fprintf(stdout, "mcp-pita %s (commit: %s, built: %s)\n", Version, Commit, Date)
	return 0
}

// =========================================================================
// `mcp` Subcommands
// =========================================================================

func runMCPCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	if len(args) == 0 {
		printCommandHelp(f.err, "mcp")
		return 2
	}
	sub := strings.ToLower(args[0])
	switch sub {
	case "add":
		return runMCPAdd(ctx, opts, args[1:], f)
	case "list":
		return runMCPList(ctx, opts, args[1:], f)
	case "show":
		return runMCPShow(ctx, opts, args[1:], f)
	case "remove":
		return runMCPRemove(ctx, opts, args[1:], f)
	case "apply":
		return runMCPApply(ctx, opts, args[1:], f, true)
	case "unapply":
		return runMCPApply(ctx, opts, args[1:], f, false)
	case "deps":
		return runMCPDepsCmd(ctx, opts, args[1:], f)
	default:
		_, _ = fmt.Fprintf(f.err, "unknown mcp subcommand %q\n", args[0])
		printCommandHelp(f.err, "mcp")
		return 2
	}
}

func runMCPAdd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("mcp add", f.err)
	var (
		name      string
		transport string
		command   string
		argsCSV   stringSliceFlag
		argList   stringSliceFlag
		urlStr    string
		headers   stringSliceFlag
		envs      stringSliceFlag
		cwd       string
		tags      csvSliceFlag
		depSpecs  stringSliceFlag
		desc      string
		descLong  string
		shareable = true
		noShare   bool
	)
	fs.StringVar(&name, "name", "", "Display name")
	fs.StringVar(&transport, "transport", "", "Transport (stdio|http|sse)")
	fs.StringVar(&command, "cmd", "", "Command for stdio transport")
	fs.Var(&argsCSV, "args", "Command arguments (comma or space separated)")
	fs.Var(&argList, "arg", "Single command argument (repeatable)")
	fs.StringVar(&urlStr, "url", "", "Endpoint URL for http/sse transport")
	fs.Var(&headers, "header", "HTTP header K=V (repeatable)")
	fs.Var(&envs, "env", "Environment variable K=V (repeatable)")
	fs.StringVar(&cwd, "cwd", "", "Working directory for stdio command")
	fs.Var(&tags, "tag", "Tag (repeatable or comma-separated)")
	fs.Var(&depSpecs, "dep", "Required dependency spec (e.g. node, node:20.0.0, node@brew=node,apt=nodejs)")
	fs.StringVar(&desc, "desc", "", "Description")
	fs.StringVar(&descLong, "description", "", "Description")
	fs.BoolVar(&shareable, "shareable", true, "Shareable with network peers")
	fs.BoolVar(&noShare, "no-share", false, "Mark private (do not share with peers)")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	pos := fs.Args()
	if len(pos) < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: mcp add <slug> [flags]")
		return 2
	}
	slug := models.NormalizeSlug(pos[0])
	if slug == "" {
		_, _ = fmt.Fprintf(f.err, "error: invalid slug %q\n", pos[0])
		return 2
	}
	if name == "" {
		name = pos[0]
	}
	if desc == "" {
		desc = descLong
	}
	if noShare {
		shareable = false
	}

	tr := models.TransportType(strings.ToLower(strings.TrimSpace(transport)))
	if tr == "" {
		switch {
		case strings.TrimSpace(command) != "":
			tr = models.TransportStdio
		case strings.TrimSpace(urlStr) != "":
			tr = models.TransportHTTP
		default:
			_, _ = fmt.Fprintln(f.err, "error: --transport (stdio|http|sse) is required")
			return 2
		}
	}

	switch tr {
	case models.TransportStdio:
		if strings.TrimSpace(command) == "" {
			_, _ = fmt.Fprintln(f.err, "error: --cmd is required for stdio transport")
			return 2
		}
	case models.TransportHTTP, models.TransportSSE:
		if strings.TrimSpace(urlStr) == "" {
			_, _ = fmt.Fprintln(f.err, "error: --url is required for http/sse transport")
			return 2
		}
	default:
		_, _ = fmt.Fprintf(f.err, "error: unsupported transport %q (must be stdio, http, or sse)\n", tr)
		return 2
	}

	var combinedArgs []string
	for _, item := range argsCSV {
		if strings.Contains(item, ",") {
			for _, p := range strings.Split(item, ",") {
				if t := strings.TrimSpace(p); t != "" {
					combinedArgs = append(combinedArgs, t)
				}
			}
		} else {
			combinedArgs = append(combinedArgs, strings.Fields(item)...)
		}
	}
	combinedArgs = append(combinedArgs, argList...)

	envMap, err := parseKVPairs(envs, false)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error in --env: %v\n", err)
		return 2
	}
	headerMap, err := parseKVPairs(headers, true)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error in --header: %v\n", err)
		return 2
	}

	var parsedDeps []models.MCPDependency
	for _, spec := range depSpecs {
		dep, derr := parseCLIDepSpec(spec)
		if derr != nil {
			_, _ = fmt.Fprintf(f.err, "error in --dep: %v\n", derr)
			return 2
		}
		parsedDeps = append(parsedDeps, dep)
	}

	mcp := models.MCPServer{
		Slug:         slug,
		Name:         name,
		Description:  desc,
		Transport:    tr,
		Command:      strings.TrimSpace(command),
		Args:         combinedArgs,
		URL:          strings.TrimSpace(urlStr),
		Headers:      headerMap,
		Env:          envMap,
		Cwd:          strings.TrimSpace(cwd),
		Dependencies: parsedDeps,
		Tags:         []string(tags),
		Source:       "cli",
		Shareable:    shareable,
	}

	report := validator.ValidateMCP(&mcp)
	if !mcp.Validated {
		mcp.Shareable = false
	}

	emb, err := buildEmbedder(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", err)
		return 1
	}
	vec, err := emb.Embed(ctx, embeddings.TextForMCP(mcp))
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error embedding mcp %q: %v\n", mcp.Slug, err)
		return 1
	}
	mcp.Embedding = vec
	mcp.EmbeddingModel = emb.Model()

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.UpsertMCP(ctx, &mcp); err != nil {
		_, _ = fmt.Fprintf(f.err, "error saving mcp %q: %v\n", mcp.Slug, err)
		return 1
	}
	_ = st.AppendAudit(ctx, "mcp_add", mcp.Slug, fmt.Sprintf("transport=%s validated=%t", mcp.Transport, mcp.Validated))

	if opts.JSON {
		return writeJSONOut(f.out, mcp)
	}
	if !mcp.Validated {
		_, _ = fmt.Fprintf(f.err, "warning: saved MCP %q as unvalidated (%s)\n", mcp.Slug, report.Summary)
	} else {
		_, _ = fmt.Fprintf(f.out, "Added MCP server %q (%s, validated=%t, shareable=%t)\n", mcp.Slug, mcp.Transport, mcp.Validated, mcp.Shareable)
	}
	if opts.Verbose && mcp.Validation != nil {
		f.printValidationReportTo(f.out, *mcp.Validation)
	}
	return 0
}

func runMCPList(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("mcp list", f.err)
	var (
		tag       string
		transport string
		query     string
		validated bool
	)
	fs.StringVar(&tag, "tag", "", "Filter by tag")
	fs.StringVar(&transport, "transport", "", "Filter by transport")
	fs.StringVar(&query, "query", "", "Substring search")
	fs.BoolVar(&validated, "validated", false, "Only validated MCPs")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	mcps, err := st.ListMCPs(ctx, models.MCPFilter{
		Query:         query,
		Tag:           tag,
		Transport:     models.TransportType(strings.ToLower(strings.TrimSpace(transport))),
		ValidatedOnly: validated,
	})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error listing mcps: %v\n", err)
		return 1
	}
	if mcps == nil {
		mcps = []models.MCPServer{}
	}
	if opts.JSON {
		return writeJSONOut(f.out, mcps)
	}
	f.printMCPList(mcps)
	return 0
}

func runMCPShow(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("mcp show", f.err)
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: mcp show <slug>")
		return 2
	}
	slug := fs.Arg(0)

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	m, err := st.GetMCPBySlug(ctx, slug)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error: mcp %q: %v\n", slug, err)
		return 1
	}
	if opts.JSON {
		return writeJSONOut(f.out, m)
	}
	f.printMCPDetail(m)
	return 0
}

func runMCPRemove(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("mcp remove", f.err)
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: mcp remove <slug>")
		return 2
	}
	slug := fs.Arg(0)

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.DeleteMCP(ctx, slug); err != nil {
		_, _ = fmt.Fprintf(f.err, "error removing mcp %q: %v\n", slug, err)
		return 1
	}
	normSlug := models.NormalizeSlug(slug)
	_ = st.AppendAudit(ctx, "mcp_delete", normSlug, "")
	if opts.JSON {
		return writeJSONOut(f.out, map[string]any{"deleted": true, "slug": normSlug})
	}
	_, _ = fmt.Fprintf(f.out, "Removed MCP server %q from catalogue.\n", normSlug)
	return 0
}

func runMCPApply(ctx context.Context, opts globalOptions, args []string, f *formatter, apply bool) int {
	cmdName := "mcp apply"
	if !apply {
		cmdName = "mcp unapply"
	}
	fs := newSubFlagSet(cmdName, f.err)
	var (
		scopeStr    = string(models.ScopeGlobal)
		harnesses   csvSliceFlag
		projectDir  = opts.ProjectDir
		installDeps bool
	)
	fs.StringVar(&scopeStr, "scope", string(models.ScopeGlobal), "Target scope (global|project)")
	fs.Var(&harnesses, "harness", "Target harness IDs, 'auto', or 'all'")
	fs.StringVar(&projectDir, "project", opts.ProjectDir, "Project directory for project scope")
	if apply {
		fs.BoolVar(&installDeps, "install-deps", false, "Install missing MCP dependencies before deploying config")
	}

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintf(f.err, "error: <slug> is required: %s <slug> [flags]\n", cmdName)
		return 2
	}
	slug := fs.Arg(0)
	scope := models.Scope(strings.ToLower(strings.TrimSpace(scopeStr)))
	targets := []string(harnesses)
	if len(targets) == 0 {
		targets = []string{"auto"}
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	reg := harness.NewDefaultRegistry()
	adapters, err := reg.ResolveTargets(targets, scope, projectDir)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error resolving targets: %v\n", err)
		return 1
	}

	instProjectPath := ""
	if scope == models.ScopeProject {
		instProjectPath = projectDir
	}

	if apply {
		m, err := st.GetMCPBySlug(ctx, slug)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error: mcp %q: %v\n", slug, err)
			return 1
		}
		if !m.Validated {
			_, _ = fmt.Fprintf(f.err, "error: mcp %q is not validated and cannot be deployed\n", m.Slug)
			return 1
		}

		var depRep *models.DependencyInstallReport
		if installDeps {
			r := deps.NewDefaultRunner().InstallMCP(ctx, *m, deps.InstallOptions{DryRun: false})
			depRep = &r
			_ = st.AppendAudit(ctx, "mcp_deps_install", m.Slug, fmt.Sprintf("all_satisfied=%t results=%d", r.AllSatisfied, len(r.Results)))
			if !opts.JSON {
				f.printDepInstallReport(r)
			}
		}

		itemHash := computeMCPHash(*m)
		results := make([]models.ApplyResult, 0, len(adapters))
		appliedIDs := make([]string, 0, len(adapters))
		hasError := false

		for _, adapter := range adapters {
			res, applyErr := reg.ApplyMCP(adapter.ID(), *m, scope, projectDir)
			if applyErr != nil {
				hasError = true
			} else if res.Action == "applied" {
				inst := &models.Installation{
					ItemType:      "mcp",
					ItemSlug:      m.Slug,
					HarnessID:     adapter.ID(),
					Scope:         scope,
					ProjectPath:   instProjectPath,
					TargetPath:    res.TargetPath,
					InstalledHash: itemHash,
				}
				if recErr := st.RecordInstallation(ctx, inst); recErr != nil {
					hasError = true
					res.Action = "error"
					res.Error = fmt.Sprintf("record installation: %v", recErr)
				} else {
					appliedIDs = append(appliedIDs, adapter.ID())
				}
			}
			results = append(results, res)
		}
		_ = st.AppendAudit(ctx, "mcp_apply", m.Slug, fmt.Sprintf("scope=%s targets=%s", scope, strings.Join(appliedIDs, ",")))

		if opts.JSON {
			var payload any = results
			if depRep != nil {
				payload = map[string]any{
					"results":     results,
					"dep_install": depRep,
				}
			}
			if code := writeJSONOut(f.out, payload); code != 0 {
				return code
			}
		} else {
			f.printApplyResults(results)
		}
		if hasError {
			return 1
		}
		return 0
	}

	return executeCLIUnapply(ctx, st, reg, adapters, opts, f, "mcp", slug, scope, projectDir, instProjectPath)
}

func runMCPDepsCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	if len(args) == 0 {
		printCommandHelp(f.err, "mcp")
		return 2
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	runner := deps.NewDefaultRunner()

	switch sub {
	case "env":
		envInfo := runner.DetectEnvironment()
		if opts.JSON {
			return writeJSONOut(f.out, envInfo)
		}
		f.printHostDepsEnv(envInfo)
		return 0

	case "check":
		fs := newSubFlagSet("mcp deps check", f.err)
		if err := fs.Parse(reorderFlags(rest)); err != nil {
			return 2
		}
		if fs.NArg() < 1 {
			_, _ = fmt.Fprintln(f.err, "error: <slug> is required: mcp deps check <slug>")
			return 2
		}
		st, err := openStore(opts)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
			return 1
		}
		defer st.Close()
		m, err := st.GetMCPBySlug(ctx, fs.Arg(0))
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error: mcp %q: %v\n", fs.Arg(0), err)
			return 1
		}
		rep := runner.CheckMCP(ctx, *m)
		if opts.JSON {
			return writeJSONOut(f.out, rep)
		}
		f.printDepCheckReport(rep)
		return 0

	case "install":
		fs := newSubFlagSet("mcp deps install", f.err)
		var (
			dryRun          bool
			depNames        csvSliceFlag
			includeOptional bool
		)
		fs.BoolVar(&dryRun, "dry-run", false, "Preview resolved native install commands without executing")
		fs.Var(&depNames, "dep", "Only install specific dependency name(s)")
		fs.BoolVar(&includeOptional, "include-optional", false, "Also install optional dependencies")
		if err := fs.Parse(reorderFlags(rest)); err != nil {
			return 2
		}
		if fs.NArg() < 1 {
			_, _ = fmt.Fprintln(f.err, "error: <slug> is required: mcp deps install <slug> [--dry-run]")
			return 2
		}
		st, err := openStore(opts)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
			return 1
		}
		defer st.Close()
		m, err := st.GetMCPBySlug(ctx, fs.Arg(0))
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error: mcp %q: %v\n", fs.Arg(0), err)
			return 1
		}
		rep := runner.InstallMCP(ctx, *m, deps.InstallOptions{
			DryRun:          dryRun,
			Names:           []string(depNames),
			IncludeOptional: includeOptional,
		})
		if !dryRun {
			_ = st.AppendAudit(ctx, "mcp_deps_install", m.Slug, fmt.Sprintf("all_satisfied=%t results=%d", rep.AllSatisfied, len(rep.Results)))
		}
		if opts.JSON {
			return writeJSONOut(f.out, rep)
		}
		f.printDepInstallReport(rep)
		if len(rep.Errors) > 0 {
			return 1
		}
		return 0

	case "add":
		fs := newSubFlagSet("mcp deps add", f.err)
		var (
			depName    string
			kind       string
			checkCmd   string
			versionArg string
			minVer     string
			pkg        string
			pkgPairs   stringSliceFlag
			optional   bool
			hint       string
		)
		fs.StringVar(&depName, "name", "", "Dependency identifier (e.g. node, uv, ripgrep)")
		fs.StringVar(&kind, "kind", "", "Dependency kind (runtime|binary|npm|uv|pip|go|cargo|system)")
		fs.StringVar(&checkCmd, "check-cmd", "", "Executable to probe on PATH")
		fs.StringVar(&versionArg, "version-arg", "", "Version flag e.g. --version")
		fs.StringVar(&minVer, "min-version", "", "Minimum version hint")
		fs.StringVar(&pkg, "package", "", "Default package identifier")
		fs.Var(&pkgPairs, "pkg", "Per-manager override mgr=pkg (e.g. brew=node, apt=nodejs, winget=OpenJS.NodeJS.LTS)")
		fs.BoolVar(&optional, "optional", false, "Mark dependency optional")
		fs.StringVar(&hint, "hint", "", "Manual install guidance")
		if err := fs.Parse(reorderFlags(rest)); err != nil {
			return 2
		}
		if fs.NArg() < 1 {
			_, _ = fmt.Fprintln(f.err, "error: <slug> is required: mcp deps add <slug> --name <dep>")
			return 2
		}
		if strings.TrimSpace(depName) == "" {
			if fs.NArg() >= 2 {
				depName = fs.Arg(1)
			} else {
				_, _ = fmt.Fprintln(f.err, "error: --name <dep> is required")
				return 2
			}
		}
		pkgMap, err := parseKVPairs(pkgPairs, false)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error in --pkg: %v\n", err)
			return 2
		}
		st, err := openStore(opts)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
			return 1
		}
		defer st.Close()
		m, err := st.GetMCPBySlug(ctx, fs.Arg(0))
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error: mcp %q: %v\n", fs.Arg(0), err)
			return 1
		}
		newDep := models.MCPDependency{
			Name:        strings.TrimSpace(depName),
			Kind:        strings.TrimSpace(kind),
			CheckCmd:    strings.TrimSpace(checkCmd),
			VersionArg:  strings.TrimSpace(versionArg),
			MinVersion:  strings.TrimSpace(minVer),
			Package:     strings.TrimSpace(pkg),
			Optional:    optional,
			Packages:    pkgMap,
			InstallHint: strings.TrimSpace(hint),
		}
		normKey := deps.NormalizeDependencyKey(newDep.Name)
		replaced := false
		for i, cur := range m.Dependencies {
			if deps.NormalizeDependencyKey(cur.Name) == normKey {
				m.Dependencies[i] = newDep
				replaced = true
				break
			}
		}
		if !replaced {
			m.Dependencies = append(m.Dependencies, newDep)
		}
		validator.ValidateMCP(m)
		if !m.Validated {
			m.Shareable = false
		}
		if emb, embErr := buildEmbedder(opts); embErr == nil {
			if vec, vErr := emb.Embed(ctx, embeddings.TextForMCP(*m)); vErr == nil {
				m.Embedding = vec
				m.EmbeddingModel = emb.Model()
			}
		}
		if err := st.UpsertMCP(ctx, m); err != nil {
			_, _ = fmt.Fprintf(f.err, "error saving mcp %q: %v\n", m.Slug, err)
			return 1
		}
		_ = st.AppendAudit(ctx, "mcp_deps_add", m.Slug, fmt.Sprintf("dep=%s validated=%t", newDep.Name, m.Validated))
		if opts.JSON {
			return writeJSONOut(f.out, m)
		}
		_, _ = fmt.Fprintf(f.out, "Updated dependencies on %q (%d mapped, validated=%t).\n", m.Slug, len(m.Dependencies), m.Validated)
		return 0

	case "remove":
		fs := newSubFlagSet("mcp deps remove", f.err)
		if err := fs.Parse(reorderFlags(rest)); err != nil {
			return 2
		}
		if fs.NArg() < 2 {
			_, _ = fmt.Fprintln(f.err, "error: usage: mcp deps remove <slug> <dep-name>")
			return 2
		}
		st, err := openStore(opts)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
			return 1
		}
		defer st.Close()
		m, err := st.GetMCPBySlug(ctx, fs.Arg(0))
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error: mcp %q: %v\n", fs.Arg(0), err)
			return 1
		}
		targetKey := deps.NormalizeDependencyKey(fs.Arg(1))
		kept := make([]models.MCPDependency, 0, len(m.Dependencies))
		removed := false
		for _, cur := range m.Dependencies {
			if deps.NormalizeDependencyKey(cur.Name) == targetKey || strings.EqualFold(cur.Name, fs.Arg(1)) {
				removed = true
				continue
			}
			kept = append(kept, cur)
		}
		if !removed {
			_, _ = fmt.Fprintf(f.err, "error: dependency %q not found on %q\n", fs.Arg(1), m.Slug)
			return 1
		}
		m.Dependencies = kept
		validator.ValidateMCP(m)
		if !m.Validated {
			m.Shareable = false
		}
		if emb, embErr := buildEmbedder(opts); embErr == nil {
			if vec, vErr := emb.Embed(ctx, embeddings.TextForMCP(*m)); vErr == nil {
				m.Embedding = vec
				m.EmbeddingModel = emb.Model()
			}
		}
		if err := st.UpsertMCP(ctx, m); err != nil {
			_, _ = fmt.Fprintf(f.err, "error saving mcp %q: %v\n", m.Slug, err)
			return 1
		}
		_ = st.AppendAudit(ctx, "mcp_deps_remove", m.Slug, "dep="+fs.Arg(1))
		if opts.JSON {
			return writeJSONOut(f.out, m)
		}
		_, _ = fmt.Fprintf(f.out, "Removed dependency %q from %q.\n", fs.Arg(1), m.Slug)
		return 0

	default:
		_, _ = fmt.Fprintf(f.err, "unknown mcp deps subcommand %q (expected env|check|install|add|remove)\n", sub)
		return 2
	}
}

func parseCLIDepSpec(raw string) (models.MCPDependency, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return models.MCPDependency{}, errors.New("dependency spec cannot be empty")
	}
	var head, pkgPart string
	if idx := strings.Index(trimmed, "@"); idx >= 0 {
		head = strings.TrimSpace(trimmed[:idx])
		pkgPart = strings.TrimSpace(trimmed[idx+1:])
	} else {
		head = trimmed
	}
	var name, minVer string
	if idx := strings.Index(head, ":"); idx >= 0 {
		name = strings.TrimSpace(head[:idx])
		minVer = strings.TrimSpace(head[idx+1:])
	} else {
		name = head
	}
	if name == "" {
		return models.MCPDependency{}, fmt.Errorf("invalid dependency spec %q: missing name", raw)
	}
	dep := models.MCPDependency{
		Name:       name,
		MinVersion: minVer,
	}
	if pkgPart != "" {
		pkgs := make(map[string]string)
		for _, pair := range strings.Split(pkgPart, ",") {
			kv := strings.SplitN(strings.TrimSpace(pair), "=", 2)
			if len(kv) != 2 || strings.TrimSpace(kv[0]) == "" || strings.TrimSpace(kv[1]) == "" {
				return models.MCPDependency{}, fmt.Errorf("invalid package override %q in --dep (expected mgr=pkg)", pair)
			}
			pkgs[strings.ToLower(strings.TrimSpace(kv[0]))] = strings.TrimSpace(kv[1])
		}
		dep.Packages = pkgs
	}
	return dep, nil
}

func executeCLIUnapply(
	ctx context.Context,
	st *store.Store,
	reg *harness.Registry,
	adapters []*harness.Adapter,
	opts globalOptions,
	f *formatter,
	itemType, slug string,
	scope models.Scope,
	projectDir, instProjectPath string,
) int {
	normSlug := models.NormalizeSlug(slug)
	results := make([]models.ApplyResult, 0, len(adapters))
	removedIDs := make([]string, 0, len(adapters))
	hasError := false

	for _, adapter := range adapters {
		var (
			res    models.ApplyResult
			remErr error
		)
		if itemType == "mcp" {
			res, remErr = reg.RemoveMCP(adapter.ID(), normSlug, scope, projectDir)
		} else {
			res, remErr = reg.RemoveSkill(adapter.ID(), normSlug, scope, projectDir)
		}
		if remErr != nil {
			hasError = true
		} else {
			if delErr := st.DeleteInstallation(ctx, itemType, normSlug, adapter.ID(), scope, instProjectPath); delErr != nil && !errors.Is(delErr, store.ErrNotFound) {
				hasError = true
				res.Action = "error"
				res.Error = fmt.Sprintf("delete installation: %v", delErr)
			} else if res.Action == "removed" {
				removedIDs = append(removedIDs, adapter.ID())
			}
		}
		results = append(results, res)
	}
	_ = st.AppendAudit(ctx, itemType+"_unapply", normSlug, fmt.Sprintf("scope=%s targets=%s", scope, strings.Join(removedIDs, ",")))

	if opts.JSON {
		if code := writeJSONOut(f.out, results); code != 0 {
			return code
		}
	} else {
		f.printApplyResults(results)
	}
	if hasError {
		return 1
	}
	return 0
}

// =========================================================================
// `skill` Subcommands
// =========================================================================

func runSkillCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	if len(args) == 0 {
		printCommandHelp(f.err, "skill")
		return 2
	}
	sub := strings.ToLower(args[0])
	switch sub {
	case "add":
		return runSkillAdd(ctx, opts, args[1:], f)
	case "import":
		return runSkillImport(ctx, opts, args[1:], f)
	case "list":
		return runSkillList(ctx, opts, args[1:], f)
	case "show":
		return runSkillShow(ctx, opts, args[1:], f)
	case "validate":
		return runSkillValidate(ctx, opts, args[1:], f)
	case "remove":
		return runSkillRemove(ctx, opts, args[1:], f)
	case "apply":
		return runSkillApply(ctx, opts, args[1:], f, true)
	case "unapply":
		return runSkillApply(ctx, opts, args[1:], f, false)
	default:
		_, _ = fmt.Fprintf(f.err, "unknown skill subcommand %q\n", args[0])
		printCommandHelp(f.err, "skill")
		return 2
	}
}

func runSkillAdd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("skill add", f.err)
	var (
		filePath     string
		dirPath      string
		name         string
		desc         string
		descLong     string
		version      string
		author       string
		tags         csvSliceFlag
		shareable    = true
		noShare      bool
		allowUnsafe  bool
		noAgentScan  bool
		agentScanner = opts.AgentScanner
	)
	fs.StringVar(&filePath, "file", "", "Path to SKILL.md")
	fs.StringVar(&dirPath, "dir", "", "Path to skill directory")
	fs.StringVar(&name, "name", "", "Display name")
	fs.StringVar(&desc, "desc", "", "Description")
	fs.StringVar(&descLong, "description", "", "Description")
	fs.StringVar(&version, "version", "", "Skill version")
	fs.StringVar(&author, "author", "", "Skill author")
	fs.Var(&tags, "tag", "Tag (repeatable or comma-separated)")
	fs.BoolVar(&shareable, "shareable", true, "Shareable with network peers")
	fs.BoolVar(&noShare, "no-share", false, "Mark private")
	fs.BoolVar(&allowUnsafe, "allow-unsafe", false, "Quarantine skill on FAIL instead of rejecting")
	fs.BoolVar(&noAgentScan, "no-agent-scan", false, "Skip agent-harness Ghostty PTY scan")
	fs.StringVar(&agentScanner, "agent-scanner", opts.AgentScanner, "Preferred agent scanner ID or custom command")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: skill add <slug> [--file path | --dir path] [flags]")
		return 2
	}
	slug := models.NormalizeSlug(fs.Arg(0))
	if slug == "" {
		_, _ = fmt.Fprintf(f.err, "error: invalid slug %q\n", fs.Arg(0))
		return 2
	}
	if desc == "" {
		desc = descLong
	}
	if noShare {
		shareable = false
	}

	var (
		content string
		files   map[string]string
		err     error
		source  = "cli"
	)
	switch {
	case dirPath != "" && filePath != "":
		_, _ = fmt.Fprintln(f.err, "error: specify either --file or --dir, not both")
		return 2
	case dirPath != "":
		content, files, err = loadSkillFromDir(dirPath)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error reading skill dir %q: %v\n", dirPath, err)
			return 1
		}
		source = dirPath
	case filePath != "":
		raw, readErr := os.ReadFile(filePath)
		if readErr != nil {
			_, _ = fmt.Fprintf(f.err, "error reading skill file %q: %v\n", filePath, readErr)
			return 1
		}
		content = string(raw)
		source = filePath
	default:
		_, _ = fmt.Fprintln(f.err, "error: either --file or --dir is required")
		return 2
	}

	emb, err := buildEmbedder(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", err)
		return 1
	}

	fmName, fmDesc, fmVer, fmAuthor := parseSkillFrontmatter(content)
	if name == "" {
		name = fmName
	}
	if name == "" {
		name = fs.Arg(0)
	}
	if desc == "" {
		desc = fmDesc
	}
	if version == "" {
		version = fmVer
	}
	if author == "" {
		author = fmAuthor
	}

	sk := models.Skill{
		Slug:        slug,
		Name:        name,
		Description: desc,
		Version:     version,
		Author:      author,
		Content:     content,
		Files:       files,
		Tags:        []string(tags),
		Source:      source,
		SHA256:      models.ComputeSkillSHA256(content, files),
		Shareable:   shareable,
	}

	report := validateSkillDual(ctx, &sk, noAgentScan, agentScanner)
	if report.Status == models.StatusFail && !allowUnsafe {
		if opts.JSON {
			_ = writeJSONOut(f.out, map[string]any{
				"error":      fmt.Sprintf("skill %q failed security validation (%s)", sk.Slug, report.Summary),
				"slug":       sk.Slug,
				"validation": report,
			})
		} else {
			_, _ = fmt.Fprintf(f.err, "Refused to add skill %q: security validation failed (pass --allow-unsafe to quarantine).\n", sk.Slug)
			f.printValidationReportTo(f.err, report)
		}
		return 1
	}

	if report.Status == models.StatusFail {
		sk.Shareable = false
		sk.ValidationStatus = models.StatusFail
	}

	vec, err := emb.Embed(ctx, embeddings.TextForSkill(sk))
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error embedding skill %q: %v\n", sk.Slug, err)
		return 1
	}
	sk.Embedding = vec
	sk.EmbeddingModel = emb.Model()

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.UpsertSkill(ctx, &sk); err != nil {
		_, _ = fmt.Fprintf(f.err, "error saving skill %q: %v\n", sk.Slug, err)
		return 1
	}
	auditAction := "skill_add"
	if sk.ValidationStatus == models.StatusFail {
		auditAction = "skill_add_quarantined"
	}
	_ = st.AppendAudit(ctx, auditAction, sk.Slug, fmt.Sprintf("status=%s risk=%d shareable=%t", sk.ValidationStatus, sk.RiskScore, sk.Shareable))

	if opts.JSON {
		return writeJSONOut(f.out, sk)
	}
	if sk.ValidationStatus == models.StatusFail {
		_, _ = fmt.Fprintf(f.err, "Quarantined unsafe skill %q (status=fail, risk=%d/100, shareable=false)\n", sk.Slug, sk.RiskScore)
	} else {
		_, _ = fmt.Fprintf(f.out, "Added skill %q (status=%s, risk=%d/100, shareable=%t)\n", sk.Slug, sk.ValidationStatus, sk.RiskScore, sk.Shareable)
	}
	if opts.Verbose {
		f.printValidationReportTo(f.out, report)
	}
	return 0
}

func validateSkillDual(ctx context.Context, sk *models.Skill, noAgentScan bool, agentScanner string) models.ValidationReport {
	report := validator.ValidateSkill(sk)
	if !noAgentScan {
		scanner := buildAgentScanner(agentScanner)
		agentRes := scanner.ScanSkill(ctx, sk)
		report = agentscan.MergeValidation(report, agentRes, sk)
	}
	return report
}

func runSkillList(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("skill list", f.err)
	var (
		status    string
		tag       string
		query     string
		validated bool
	)
	fs.StringVar(&status, "status", "", "Filter by status (pass|warn|fail|pending)")
	fs.StringVar(&tag, "tag", "", "Filter by tag")
	fs.StringVar(&query, "query", "", "Substring search")
	fs.BoolVar(&validated, "validated", false, "Only validated skills (pass or warn)")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	skills, err := st.ListSkills(ctx, models.SkillFilter{
		Query:         query,
		Tag:           tag,
		Status:        models.ValidationStatus(strings.ToLower(strings.TrimSpace(status))),
		ValidatedOnly: validated,
	})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error listing skills: %v\n", err)
		return 1
	}
	if skills == nil {
		skills = []models.Skill{}
	}
	if opts.JSON {
		return writeJSONOut(f.out, skills)
	}
	f.printSkillList(skills)
	return 0
}

func runSkillShow(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("skill show", f.err)
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: skill show <slug>")
		return 2
	}
	slug := fs.Arg(0)

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	sk, err := st.GetSkillBySlug(ctx, slug)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error: skill %q: %v\n", slug, err)
		return 1
	}
	if opts.JSON {
		return writeJSONOut(f.out, sk)
	}
	f.printSkillDetail(sk)
	return 0
}

func runSkillValidate(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("skill validate", f.err)
	var (
		filePath     string
		dirPath      string
		noAgentScan  bool
		agentScanner = opts.AgentScanner
	)
	fs.StringVar(&filePath, "file", "", "Path to SKILL.md")
	fs.StringVar(&dirPath, "dir", "", "Path to skill directory")
	fs.BoolVar(&noAgentScan, "no-agent-scan", false, "Skip agent-harness Ghostty PTY scan")
	fs.StringVar(&agentScanner, "agent-scanner", opts.AgentScanner, "Preferred agent scanner ID or custom command")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	var report models.ValidationReport

	switch {
	case dirPath != "" && filePath != "":
		_, _ = fmt.Fprintln(f.err, "error: specify either --file or --dir, not both")
		return 2
	case dirPath != "":
		content, files, err := loadSkillFromDir(dirPath)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error reading skill dir %q: %v\n", dirPath, err)
			return 1
		}
		sk := models.Skill{
			Slug:    models.NormalizeSlug(filepath.Base(dirPath)),
			Content: content,
			Files:   files,
		}
		report = validateSkillDual(ctx, &sk, noAgentScan, agentScanner)
	case filePath != "":
		raw, err := os.ReadFile(filePath)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error reading skill file %q: %v\n", filePath, err)
			return 1
		}
		sk := models.Skill{
			Slug:    "skill-file",
			Content: string(raw),
		}
		report = validateSkillDual(ctx, &sk, noAgentScan, agentScanner)
	default:
		if fs.NArg() < 1 {
			_, _ = fmt.Fprintln(f.err, "error: provide <slug>, --file path, or --dir path")
			return 2
		}
		emb, err := buildEmbedder(opts)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", err)
			return 1
		}
		slug := fs.Arg(0)
		st, err := openStore(opts)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
			return 1
		}
		defer st.Close()

		sk, err := st.GetSkillBySlug(ctx, slug)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error: skill %q: %v\n", slug, err)
			return 1
		}
		sk.SHA256 = models.ComputeSkillSHA256(sk.Content, sk.Files)
		report = validateSkillDual(ctx, sk, noAgentScan, agentScanner)
		vec, embErr := emb.Embed(ctx, embeddings.TextForSkill(*sk))
		if embErr != nil {
			_, _ = fmt.Fprintf(f.err, "error embedding skill %q: %v\n", sk.Slug, embErr)
			return 1
		}
		sk.Embedding = vec
		sk.EmbeddingModel = emb.Model()
		if err := st.UpsertSkill(ctx, sk); err != nil {
			_, _ = fmt.Fprintf(f.err, "error updating skill %q: %v\n", sk.Slug, err)
			return 1
		}
		_ = st.AppendAudit(ctx, "skill_validate", sk.Slug, fmt.Sprintf("status=%s risk=%d", sk.ValidationStatus, sk.RiskScore))
	}

	if opts.JSON {
		if code := writeJSONOut(f.out, report); code != 0 {
			return code
		}
	} else {
		f.printValidationReportTo(f.out, report)
	}
	if report.Status == models.StatusFail {
		return 1
	}
	return 0
}

func runSkillRemove(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("skill remove", f.err)
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: skill remove <slug>")
		return 2
	}
	slug := fs.Arg(0)

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.DeleteSkill(ctx, slug); err != nil {
		_, _ = fmt.Fprintf(f.err, "error removing skill %q: %v\n", slug, err)
		return 1
	}
	normSlug := models.NormalizeSlug(slug)
	_ = st.AppendAudit(ctx, "skill_delete", normSlug, "")
	if opts.JSON {
		return writeJSONOut(f.out, map[string]any{"deleted": true, "slug": normSlug})
	}
	_, _ = fmt.Fprintf(f.out, "Removed skill %q from catalogue.\n", normSlug)
	return 0
}

func runSkillApply(ctx context.Context, opts globalOptions, args []string, f *formatter, apply bool) int {
	cmdName := "skill apply"
	if !apply {
		cmdName = "skill unapply"
	}
	fs := newSubFlagSet(cmdName, f.err)
	var (
		scopeStr   = string(models.ScopeGlobal)
		harnesses  csvSliceFlag
		projectDir = opts.ProjectDir
	)
	fs.StringVar(&scopeStr, "scope", string(models.ScopeGlobal), "Target scope (global|project)")
	fs.Var(&harnesses, "harness", "Target harness IDs, 'auto', or 'all'")
	fs.StringVar(&projectDir, "project", opts.ProjectDir, "Project directory for project scope")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintf(f.err, "error: <slug> is required: %s <slug> [flags]\n", cmdName)
		return 2
	}
	slug := fs.Arg(0)
	scope := models.Scope(strings.ToLower(strings.TrimSpace(scopeStr)))
	targets := []string(harnesses)
	if len(targets) == 0 {
		targets = []string{"auto"}
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	reg := harness.NewDefaultRegistry()
	instProjectPath := ""
	if scope == models.ScopeProject {
		instProjectPath = projectDir
	}

	if apply {
		sk, err := st.GetSkillBySlug(ctx, slug)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error: skill %q: %v\n", slug, err)
			return 1
		}
		if sk.Validation == nil || sk.ValidationStatus == models.StatusPending {
			sk.SHA256 = models.ComputeSkillSHA256(sk.Content, sk.Files)
			validateSkillDual(ctx, sk, false, opts.AgentScanner)
			_ = st.UpsertSkill(ctx, sk)
		}
		if sk.ValidationStatus == models.StatusFail || (sk.ValidationStatus != models.StatusPass && sk.ValidationStatus != models.StatusWarn) {
			if opts.JSON {
				_ = writeJSONOut(f.out, map[string]any{
					"error":      fmt.Sprintf("skill %q blocked from deployment: status is %s", sk.Slug, sk.ValidationStatus),
					"slug":       sk.Slug,
					"status":     sk.ValidationStatus,
					"risk_score": sk.RiskScore,
					"validation": sk.Validation,
				})
			} else {
				_, _ = fmt.Fprintf(f.err, "error: skill %q refused for deployment (status=%s)\n", sk.Slug, sk.ValidationStatus)
				if sk.Validation != nil {
					f.printValidationReportTo(f.err, *sk.Validation)
				}
			}
			return 1
		}

		adapters, err := reg.ResolveTargets(targets, scope, projectDir)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error resolving targets: %v\n", err)
			return 1
		}

		itemHash := sk.SHA256
		if itemHash == "" {
			itemHash = models.ComputeSkillSHA256(sk.Content, sk.Files)
		}
		results := make([]models.ApplyResult, 0, len(adapters))
		appliedIDs := make([]string, 0, len(adapters))
		hasError := false

		for _, adapter := range adapters {
			res, applyErr := reg.ApplySkill(adapter.ID(), *sk, scope, projectDir)
			if applyErr != nil {
				hasError = true
			} else if res.Action == "applied" {
				inst := &models.Installation{
					ItemType:      "skill",
					ItemSlug:      sk.Slug,
					HarnessID:     adapter.ID(),
					Scope:         scope,
					ProjectPath:   instProjectPath,
					TargetPath:    res.TargetPath,
					InstalledHash: itemHash,
				}
				if recErr := st.RecordInstallation(ctx, inst); recErr != nil {
					hasError = true
					res.Action = "error"
					res.Error = fmt.Sprintf("record installation: %v", recErr)
				} else {
					appliedIDs = append(appliedIDs, adapter.ID())
				}
			}
			results = append(results, res)
		}
		_ = st.AppendAudit(ctx, "skill_apply", sk.Slug, fmt.Sprintf("scope=%s targets=%s", scope, strings.Join(appliedIDs, ",")))

		if opts.JSON {
			if code := writeJSONOut(f.out, results); code != 0 {
				return code
			}
		} else {
			f.printApplyResults(results)
		}
		if hasError {
			return 1
		}
		return 0
	}

	adapters, err := reg.ResolveTargets(targets, scope, projectDir)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error resolving targets: %v\n", err)
		return 1
	}

	return executeCLIUnapply(ctx, st, reg, adapters, opts, f, "skill", slug, scope, projectDir, instProjectPath)
}

// =========================================================================
// `harness` Subcommands
// =========================================================================

func runHarnessCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	if len(args) == 0 {
		printCommandHelp(f.err, "harness")
		return 2
	}
	sub := strings.ToLower(args[0])
	switch sub {
	case "list":
		fs := newSubFlagSet("harness list", f.err)
		projectDir := opts.ProjectDir
		fs.StringVar(&projectDir, "project", opts.ProjectDir, "Project directory")
		if err := fs.Parse(reorderFlags(args[1:])); err != nil {
			return 2
		}
		reg := harness.NewDefaultRegistry()
		list := reg.List(projectDir)
		if opts.JSON {
			return writeJSONOut(f.out, list)
		}
		f.printHarnessList(list)
		return 0

	case "detect":
		fs := newSubFlagSet("harness detect", f.err)
		projectDir := opts.ProjectDir
		fs.StringVar(&projectDir, "project", opts.ProjectDir, "Project directory")
		if err := fs.Parse(reorderFlags(args[1:])); err != nil {
			return 2
		}
		reg := harness.NewDefaultRegistry()
		globalIDs := reg.DetectGlobal()
		if globalIDs == nil {
			globalIDs = []string{}
		}
		projectIDs := reg.DetectProject(projectDir)
		if projectIDs == nil {
			projectIDs = []string{}
		}
		all := reg.List(projectDir)
		detected := make([]models.HarnessInfo, 0)
		for _, info := range all {
			if info.DetectedGlobal || info.DetectedProject {
				detected = append(detected, info)
			}
		}
		if opts.JSON {
			return writeJSONOut(f.out, map[string]any{
				"project_dir":      projectDir,
				"global_detected":  globalIDs,
				"project_detected": projectIDs,
				"harnesses":        detected,
			})
		}
		if len(detected) == 0 {
			_, _ = fmt.Fprintf(f.out, "No harnesses detected (project: %s).\n", projectDir)
			return 0
		}
		f.printHarnessList(detected)
		return 0

	case "scan":
		return runHarnessScan(ctx, opts, args[1:], f)

	default:
		_, _ = fmt.Fprintf(f.err, "unknown harness subcommand %q\n", args[0])
		printCommandHelp(f.err, "harness")
		return 2
	}
}

func runHarnessScan(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("harness scan", f.err)
	var (
		harnesses  csvSliceFlag
		scopeStr   = string(models.ScopeGlobal)
		projectDir = opts.ProjectDir
		doImport   bool
		shareable  = true
		noShare    bool
	)
	fs.Var(&harnesses, "harness", "Target harness ID, 'auto', or 'all'")
	fs.StringVar(&scopeStr, "scope", string(models.ScopeGlobal), "Scope (global|project)")
	fs.StringVar(&projectDir, "project", opts.ProjectDir, "Project directory")
	fs.BoolVar(&doImport, "import", false, "Import discovered MCPs & skills into catalogue")
	fs.BoolVar(&shareable, "shareable", true, "Mark validated imported items as shareable for LAN/peer sync")
	fs.BoolVar(&noShare, "no-share", false, "Keep imported items private (overrides --shareable)")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	scope := models.Scope(strings.ToLower(strings.TrimSpace(scopeStr)))
	if scope != models.ScopeGlobal && scope != models.ScopeProject {
		_, _ = fmt.Fprintf(f.err, "error: unsupported scope %q (must be global or project)\n", scope)
		return 2
	}
	targets := []string(harnesses)
	if len(targets) == 0 {
		targets = []string{"auto"}
	}

	reg := harness.NewDefaultRegistry()
	var adapters []*harness.Adapter
	if len(targets) == 1 && strings.EqualFold(targets[0], "auto") {
		var ids []string
		if scope == models.ScopeProject {
			ids = reg.DetectProject(projectDir)
		} else {
			ids = reg.DetectGlobal()
		}
		for _, id := range ids {
			if a, ok := reg.Get(id); ok && a.SupportsScope(scope) {
				adapters = append(adapters, a)
			}
		}
	} else {
		var err error
		adapters, err = reg.ResolveTargets(targets, scope, projectDir)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error resolving targets: %v\n", err)
			return 1
		}
	}

	var st *store.Store
	var emb embeddings.Embedder
	if doImport {
		var err error
		emb, err = buildEmbedder(opts)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", err)
			return 1
		}
		st, err = openStore(opts)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
			return 1
		}
		defer st.Close()
	}

	scannedIDs := make([]string, 0, len(adapters))
	allMCPs := make([]models.MCPServer, 0)
	allSkills := make([]models.Skill, 0)
	scanErrors := make([]string, 0)
	mcpsImported := 0
	skillsImported := 0
	wantShareable := shareable && !noShare

	for _, a := range adapters {
		scannedIDs = append(scannedIDs, a.ID())
		mcps, skills, scanErr := reg.ScanHarness(a.ID(), scope, projectDir)
		if scanErr != nil {
			scanErrors = append(scanErrors, fmt.Sprintf("%s: %v", a.ID(), scanErr))
			continue
		}
		for _, m := range mcps {
			if norm := models.NormalizeSlug(m.Slug); norm != "" {
				m.Slug = norm
			}
			if m.Name == "" {
				m.Name = m.Slug
			}
			validator.ValidateMCP(&m)
			m.Shareable = wantShareable && m.Validated
			if doImport {
				vec, embErr := emb.Embed(ctx, embeddings.TextForMCP(m))
				if embErr != nil {
					scanErrors = append(scanErrors, fmt.Sprintf("embed mcp %q: %v", m.Slug, embErr))
					continue
				}
				m.Embedding = vec
				m.EmbeddingModel = emb.Model()
				if err := st.UpsertMCP(ctx, &m); err != nil {
					scanErrors = append(scanErrors, fmt.Sprintf("import mcp %q: %v", m.Slug, err))
					continue
				}
				mcpsImported++
			}
			allMCPs = append(allMCPs, m)
		}
		for _, sk := range skills {
			if norm := models.NormalizeSlug(sk.Slug); norm != "" {
				sk.Slug = norm
			}
			if sk.Name == "" {
				sk.Name = sk.Slug
			}
			sk.SHA256 = models.ComputeSkillSHA256(sk.Content, sk.Files)
			validator.ValidateSkill(&sk)
			sk.Shareable = wantShareable && (sk.ValidationStatus == models.StatusPass || sk.ValidationStatus == models.StatusWarn)
			if doImport {
				vec, embErr := emb.Embed(ctx, embeddings.TextForSkill(sk))
				if embErr != nil {
					scanErrors = append(scanErrors, fmt.Sprintf("embed skill %q: %v", sk.Slug, embErr))
					continue
				}
				sk.Embedding = vec
				sk.EmbeddingModel = emb.Model()
				if err := st.UpsertSkill(ctx, &sk); err != nil {
					scanErrors = append(scanErrors, fmt.Sprintf("import skill %q: %v", sk.Slug, err))
					continue
				}
				skillsImported++
			}
			allSkills = append(allSkills, sk)
		}
	}

	if doImport && len(scannedIDs) > 0 {
		_ = st.AppendAudit(ctx, "harness_scan", strings.Join(scannedIDs, ","), fmt.Sprintf("scope=%s mcps_imported=%d skills_imported=%d shareable=%t", scope, mcpsImported, skillsImported, wantShareable))
	}

	if opts.JSON {
		return writeJSONOut(f.out, map[string]any{
			"scope":             scope,
			"project_dir":       projectDir,
			"imported":          doImport,
			"scanned_harnesses": scannedIDs,
			"mcps":              allMCPs,
			"skills":            allSkills,
			"mcps_imported":     mcpsImported,
			"skills_imported":   skillsImported,
			"errors":            scanErrors,
		})
	}

	if len(scannedIDs) == 0 {
		_, _ = fmt.Fprintf(f.out, "No harnesses detected for %s scope.\n", scope)
		return 0
	}
	_, _ = fmt.Fprintf(f.out, "Scanned %d harness(es) (%s): discovered %d MCP(s), %d skill(s)\n",
		len(scannedIDs), strings.Join(scannedIDs, ", "), len(allMCPs), len(allSkills))
	if doImport {
		_, _ = fmt.Fprintf(f.out, "Imported %d MCP(s) and %d skill(s) into catalogue.\n", mcpsImported, skillsImported)
	}
	if len(allMCPs) > 0 {
		_, _ = fmt.Fprintln(f.out, "\nMCP Servers:")
		f.printMCPList(allMCPs)
	}
	if len(allSkills) > 0 {
		_, _ = fmt.Fprintln(f.out, "\nSkills:")
		f.printSkillList(allSkills)
	}
	for _, e := range scanErrors {
		_, _ = fmt.Fprintf(f.err, "warning: %s\n", e)
	}
	return 0
}

// =========================================================================
// `sync` Subcommands
// =========================================================================

func runSyncCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	if len(args) == 0 {
		printCommandHelp(f.err, "sync")
		return 2
	}
	sub := strings.ToLower(args[0])
	switch sub {
	case "peer":
		return runSyncPeerCmd(ctx, opts, args[1:], f)
	case "pull":
		return runSyncPullCmd(ctx, opts, args[1:], f)
	case "discover":
		return runSyncDiscoverCmd(ctx, opts, args[1:], f)
	case "share-all":
		return runSyncShareAllCmd(ctx, opts, args[1:], f)
	default:
		_, _ = fmt.Fprintf(f.err, "unknown sync subcommand %q\n", args[0])
		printCommandHelp(f.err, "sync")
		return 2
	}
}

func runSyncPeerCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	if len(args) == 0 {
		printCommandHelp(f.err, "sync")
		return 2
	}
	sub := strings.ToLower(args[0])
	switch sub {
	case "add":
		fs := newSubFlagSet("sync peer add", f.err)
		var (
			token    string
			autoSync bool
		)
		fs.StringVar(&token, "token", "", "Bearer API token for peer")
		fs.BoolVar(&autoSync, "auto", false, "Enable auto-sync")
		if err := fs.Parse(reorderFlags(args[1:])); err != nil {
			return 2
		}
		if fs.NArg() < 2 {
			_, _ = fmt.Fprintln(f.err, "error: <name> and <url> are required: sync peer add <name> <url> [flags]")
			return 2
		}
		name := strings.TrimSpace(fs.Arg(0))
		rawURL := strings.TrimRight(strings.TrimSpace(fs.Arg(1)), "/")
		u, err := url.Parse(rawURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			_, _ = fmt.Fprintf(f.err, "error: invalid peer url %q (must be http:// or https://)\n", rawURL)
			return 2
		}

		st, err := openStore(opts)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
			return 1
		}
		defer st.Close()

		peer := models.SyncPeer{
			Name:     name,
			URL:      rawURL,
			APIToken: strings.TrimSpace(token),
			AutoSync: autoSync,
		}
		if err := st.AddPeer(ctx, &peer); err != nil {
			_, _ = fmt.Fprintf(f.err, "error adding peer %q: %v\n", name, err)
			return 1
		}
		_ = st.AppendAudit(ctx, "peer_add", peer.Name, peer.URL)
		if opts.JSON {
			return writeJSONOut(f.out, peer)
		}
		_, _ = fmt.Fprintf(f.out, "Added peer %q (%s)\n", peer.Name, peer.URL)
		return 0

	case "list":
		fs := newSubFlagSet("sync peer list", f.err)
		if err := fs.Parse(reorderFlags(args[1:])); err != nil {
			return 2
		}
		st, err := openStore(opts)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
			return 1
		}
		defer st.Close()

		peers, err := st.ListPeers(ctx)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error listing peers: %v\n", err)
			return 1
		}
		if peers == nil {
			peers = []models.SyncPeer{}
		}
		if opts.JSON {
			return writeJSONOut(f.out, peers)
		}
		f.printPeerList(peers)
		return 0

	case "remove":
		fs := newSubFlagSet("sync peer remove", f.err)
		if err := fs.Parse(reorderFlags(args[1:])); err != nil {
			return 2
		}
		if fs.NArg() < 1 {
			_, _ = fmt.Fprintln(f.err, "error: <name-or-id> is required: sync peer remove <name-or-id>")
			return 2
		}
		target := fs.Arg(0)

		st, err := openStore(opts)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
			return 1
		}
		defer st.Close()

		if err := st.DeletePeer(ctx, target); err != nil {
			_, _ = fmt.Fprintf(f.err, "error removing peer %q: %v\n", target, err)
			return 1
		}
		_ = st.AppendAudit(ctx, "peer_delete", target, "")
		if opts.JSON {
			return writeJSONOut(f.out, map[string]any{"deleted": true, "target": target})
		}
		_, _ = fmt.Fprintf(f.out, "Removed peer %q.\n", target)
		return 0

	default:
		_, _ = fmt.Fprintf(f.err, "unknown sync peer subcommand %q\n", args[0])
		return 2
	}
}

func runSyncPullCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("sync pull", f.err)
	var token string
	fs.StringVar(&token, "token", "", "Bearer API token override")
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	emb, err := buildEmbedder(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", err)
		return 1
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	if fs.NArg() >= 1 {
		target := strings.TrimSpace(fs.Arg(0))
		var res models.SyncResult

		peer, lookupErr := st.GetPeerByNameOrURL(ctx, target)
		switch {
		case lookupErr == nil:
			if strings.TrimSpace(token) != "" {
				res, err = network.PullFromPeerWithEmbedder(ctx, st, peer.URL, strings.TrimSpace(token), emb)
				status := "ok"
				if err != nil {
					status = "error: " + err.Error()
				}
				_ = st.UpdatePeerSyncStatus(ctx, peer.ID, res.SyncedAt, status)
			} else {
				res, err = network.PullFromSavedPeerWithEmbedder(ctx, st, peer.ID, emb)
			}
		case errors.Is(lookupErr, store.ErrNotFound):
			res, err = network.PullFromPeerWithEmbedder(ctx, st, target, strings.TrimSpace(token), emb)
		default:
			_, _ = fmt.Fprintf(f.err, "error looking up peer %q: %v\n", target, lookupErr)
			return 1
		}

		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error syncing from %q: %v\n", target, err)
			return 1
		}
		if opts.JSON {
			return writeJSONOut(f.out, res)
		}
		f.printSyncResult(res)
		return 0
	}

	peers, err := st.ListPeers(ctx)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error listing peers: %v\n", err)
		return 1
	}
	if len(peers) == 0 {
		if opts.JSON {
			return writeJSONOut(f.out, []models.SyncResult{})
		}
		_, _ = fmt.Fprintln(f.out, "No sync peers configured. Use 'mcp-pita sync peer add <name> <url>' or pass a URL.")
		return 0
	}

	results := make([]models.SyncResult, 0, len(peers))
	hasErr := false
	for _, p := range peers {
		res, pullErr := network.PullFromSavedPeerWithEmbedder(ctx, st, p.ID, emb)
		if pullErr != nil {
			hasErr = true
			if res.PeerURL == "" {
				res.PeerURL = p.URL
			}
			res.Errors = append(res.Errors, pullErr.Error())
		}
		results = append(results, res)
	}

	if opts.JSON {
		if code := writeJSONOut(f.out, results); code != 0 {
			return code
		}
	} else {
		for _, res := range results {
			f.printSyncResult(res)
		}
	}
	if hasErr {
		return 1
	}
	return 0
}

func runSyncDiscoverCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("sync discover", f.err)
	var (
		timeout      time.Duration
		discoverPort int
		noMDNS       bool
		addPeers     bool
		pullPeers    bool
		token        string
	)
	fs.DurationVar(&timeout, "timeout", 3*time.Second, "LAN discovery listen duration")
	fs.IntVar(&discoverPort, "discover-port", defaultDiscoverPortFromEnv(), "UDP discovery port")
	fs.BoolVar(&noMDNS, "no-mdns", false, "Disable mDNS (_mcp-pita._tcp.local.) probing")
	fs.BoolVar(&addPeers, "add", false, "Save discovered LAN peers with auto-sync enabled")
	fs.BoolVar(&pullPeers, "pull", false, "Immediately pull catalogues from discovered LAN peers")
	fs.StringVar(&token, "token", "", "Optional Bearer API token for --add / --pull")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	peers, err := network.DiscoverOnce(ctx, network.DiscoveryConfig{
		DiscoveryPort: discoverPort,
		DisableMDNS:   noMDNS,
	}, timeout)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error discovering LAN peers: %v\n", err)
		return 1
	}

	var (
		st          *store.Store
		emb         embeddings.Embedder
		syncResults []models.SyncResult
	)
	if len(peers) > 0 || addPeers || pullPeers {
		openedSt, openErr := openStore(opts)
		if openErr == nil {
			st = openedSt
			defer st.Close()
		} else if addPeers || pullPeers {
			_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", openErr)
			return 1
		}
	}

	if st != nil {
		meshSt := models.MeshStatus{DiscoveredPeers: peers}
		network.AnnotateSavedPeers(ctx, st, &meshSt)
		peers = meshSt.DiscoveredPeers

		if addPeers {
			for i := range peers {
				dp := &peers[i]
				if dp.SavedPeer || dp.URL == "" {
					continue
				}
				name := dp.NodeName
				if strings.TrimSpace(name) == "" {
					name = dp.IP
				}
				peerRec := models.SyncPeer{
					Name:     name,
					URL:      dp.URL,
					APIToken: strings.TrimSpace(token),
					AutoSync: true,
				}
				if addErr := st.AddPeer(ctx, &peerRec); addErr != nil {
					if !strings.Contains(strings.ToLower(addErr.Error()), "unique") {
						_, _ = fmt.Fprintf(f.err, "warning: save peer %q (%s): %v\n", name, dp.URL, addErr)
					}
				} else {
					dp.SavedPeer = true
					_ = st.AppendAudit(ctx, "peer_add", peerRec.Name, peerRec.URL)
				}
			}
		}

		if pullPeers && len(peers) > 0 {
			var embErr error
			emb, embErr = buildEmbedder(opts)
			if embErr != nil {
				_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", embErr)
				return 1
			}
			for i := range peers {
				dp := &peers[i]
				if dp.URL == "" {
					continue
				}
				useTok := strings.TrimSpace(token)
				var savedPeer *models.SyncPeer
				if useTok == "" {
					if p, err := st.GetPeerByNameOrURL(ctx, dp.URL); err == nil {
						savedPeer = p
						useTok = p.APIToken
					}
				}
				res, pullErr := network.PullFromPeerWithOptions(ctx, st, dp.URL, useTok, network.PullOptions{
					Embedder:      emb,
					PreserveNewer: true,
				})
				if pullErr != nil {
					res.PeerURL = dp.URL
					res.Errors = append(res.Errors, pullErr.Error())
				}
				if savedPeer != nil {
					stStr := "ok"
					if pullErr != nil {
						stStr = "error: " + pullErr.Error()
					}
					_ = st.UpdatePeerSyncStatus(ctx, savedPeer.ID, res.SyncedAt, stStr)
				}
				syncResults = append(syncResults, res)
			}
		}
	}

	if opts.JSON {
		if pullPeers {
			return writeJSONOut(f.out, map[string]any{
				"discovered_peers": peers,
				"sync_results":     syncResults,
			})
		}
		return writeJSONOut(f.out, peers)
	}

	f.printDiscoveredPeers(peers)
	if len(syncResults) > 0 {
		_, _ = fmt.Fprintln(f.out, "")
		for _, res := range syncResults {
			f.printSyncResult(res)
		}
	}
	return 0
}

func runSyncShareAllCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("sync share-all", f.err)
	var (
		noMCPs          bool
		noSkills        bool
		noPlugins       bool
		noRoles         bool
		includeMemories bool
	)
	fs.BoolVar(&noMCPs, "no-mcps", false, "Do not mark validated MCP servers as shareable")
	fs.BoolVar(&noSkills, "no-skills", false, "Do not mark passed/warn skills as shareable")
	fs.BoolVar(&noPlugins, "no-plugins", false, "Do not mark passed/warn Antigravity plugins as shareable")
	fs.BoolVar(&noRoles, "no-roles", false, "Do not mark roles as shareable")
	fs.BoolVar(&includeMemories, "memories", false, "Also mark non-expired memories as shareable")
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	includeMCPs := !noMCPs
	includeSkills := !noSkills
	includePlugins := !noPlugins
	includeRoles := !noRoles

	var (
		mcpsUpdated, skillsUpdated, pluginsUpdated, rolesUpdated, memoriesUpdated int
		mcpsSkipped, skillsSkipped, pluginsSkipped, memoriesSkipped               int
		shareableMCPs, shareableSkills, shareablePlugins                          int
		shareableRoles, shareableMemories                                         int
	)

	allMCPs, err := st.ListMCPs(ctx, models.MCPFilter{})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error listing mcps: %v\n", err)
		return 1
	}
	for _, m := range allMCPs {
		if !m.Validated {
			mcpsSkipped++
			continue
		}
		if includeMCPs && !m.Shareable {
			m.Shareable = true
			if err := st.UpsertMCP(ctx, &m); err != nil {
				_, _ = fmt.Fprintf(f.err, "error sharing mcp %q: %v\n", m.Slug, err)
				return 1
			}
			mcpsUpdated++
		}
		if m.Shareable {
			shareableMCPs++
		}
	}

	allSkills, err := st.ListSkills(ctx, models.SkillFilter{})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error listing skills: %v\n", err)
		return 1
	}
	for _, sk := range allSkills {
		safe := sk.ValidationStatus == models.StatusPass || sk.ValidationStatus == models.StatusWarn
		if !safe {
			skillsSkipped++
			continue
		}
		if includeSkills && !sk.Shareable {
			sk.Shareable = true
			if err := st.UpsertSkill(ctx, &sk); err != nil {
				_, _ = fmt.Fprintf(f.err, "error sharing skill %q: %v\n", sk.Slug, err)
				return 1
			}
			skillsUpdated++
		}
		if sk.Shareable {
			shareableSkills++
		}
	}

	allPlugins, err := st.ListPlugins(ctx, models.PluginFilter{})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error listing plugins: %v\n", err)
		return 1
	}
	for _, plug := range allPlugins {
		safe := plug.ValidationStatus == models.StatusPass || plug.ValidationStatus == models.StatusWarn
		if !safe {
			pluginsSkipped++
			continue
		}
		if includePlugins && !plug.Shareable {
			plug.Shareable = true
			if err := st.UpsertPlugin(ctx, &plug); err != nil {
				_, _ = fmt.Fprintf(f.err, "error sharing plugin %q: %v\n", plug.Slug, err)
				return 1
			}
			pluginsUpdated++
		}
		if plug.Shareable {
			shareablePlugins++
		}
	}

	allRoles, err := st.ListRoles(ctx, models.RoleFilter{})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error listing roles: %v\n", err)
		return 1
	}
	for _, rl := range allRoles {
		if includeRoles && !rl.Shareable {
			rl.Shareable = true
			if err := st.UpsertRole(ctx, &rl); err != nil {
				_, _ = fmt.Fprintf(f.err, "error sharing role %q: %v\n", rl.Slug, err)
				return 1
			}
			rolesUpdated++
		}
		if rl.Shareable {
			shareableRoles++
		}
	}

	allMemories, err := st.ListMemories(ctx, models.MemoryFilter{})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error listing memories: %v\n", err)
		return 1
	}
	now := time.Now().UTC()
	for _, mem := range allMemories {
		expired := mem.ExpiresAt != nil && !mem.ExpiresAt.IsZero() && mem.ExpiresAt.Before(now)
		if expired {
			memoriesSkipped++
			continue
		}
		if includeMemories && !mem.Shareable {
			mem.Shareable = true
			if err := st.UpsertMemory(ctx, &mem); err != nil {
				_, _ = fmt.Fprintf(f.err, "error sharing memory %q: %v\n", mem.Slug, err)
				return 1
			}
			memoriesUpdated++
		}
		if mem.Shareable {
			shareableMemories++
		}
	}

	totalUpdated := mcpsUpdated + skillsUpdated + pluginsUpdated + rolesUpdated + memoriesUpdated
	if totalUpdated > 0 {
		_ = st.AppendAudit(
			ctx,
			"network_share_all",
			"catalogue",
			fmt.Sprintf("mcps=%d skills=%d plugins=%d roles=%d memories=%d", mcpsUpdated, skillsUpdated, pluginsUpdated, rolesUpdated, memoriesUpdated),
		)
	}

	if opts.JSON {
		return writeJSONOut(f.out, map[string]any{
			"mcps_updated":       mcpsUpdated,
			"skills_updated":     skillsUpdated,
			"plugins_updated":    pluginsUpdated,
			"roles_updated":      rolesUpdated,
			"memories_updated":   memoriesUpdated,
			"total_updated":      totalUpdated,
			"mcps_skipped":       mcpsSkipped,
			"skills_skipped":     skillsSkipped,
			"plugins_skipped":    pluginsSkipped,
			"memories_skipped":   memoriesSkipped,
			"shareable_mcps":     shareableMCPs,
			"shareable_skills":   shareableSkills,
			"shareable_plugins":  shareablePlugins,
			"shareable_roles":    shareableRoles,
			"shareable_memories": shareableMemories,
		})
	}

	_, _ = fmt.Fprintf(f.out, "Marked shareable: %d MCP(s), %d skill(s), %d plugin(s), %d role(s), %d memory/ies (total updated: %d).\n",
		mcpsUpdated, skillsUpdated, pluginsUpdated, rolesUpdated, memoriesUpdated, totalUpdated)
	_, _ = fmt.Fprintf(f.out, "Total shareable now: MCPs=%d Skills=%d Plugins=%d Roles=%d Memories=%d\n",
		shareableMCPs, shareableSkills, shareablePlugins, shareableRoles, shareableMemories)
	if mcpsSkipped > 0 || skillsSkipped > 0 || pluginsSkipped > 0 {
		_, _ = fmt.Fprintf(f.out, "Kept private (unvalidated/blocked): %d MCP(s), %d skill(s), %d plugin(s).\n", mcpsSkipped, skillsSkipped, pluginsSkipped)
	}
	return 0
}

// =========================================================================
// `serve`, `ui`, and `mcp-stdio` Commands
// =========================================================================

func runServeCmd(ctx context.Context, opts globalOptions, args []string, stdout, stderr io.Writer, isUI bool) int {
	cmdName := "serve"
	defaultAddr := ":" + network.DefaultHTTPPort
	if isUI {
		cmdName = "ui"
		defaultAddr = "127.0.0.1:" + network.DefaultHTTPPort
	}
	if envAddr := strings.TrimSpace(os.Getenv("MCP_PITA_ADDR")); envAddr != "" {
		defaultAddr = envAddr
	}

	fs := newSubFlagSet(cmdName, stderr)
	var (
		addr         = defaultAddr
		host         string
		port         string
		token        string
		meshToken    string
		allowInstall bool
		nodeName     string
		noOpen       bool
		discover     bool
		noDiscover   bool
		discoverPort = defaultDiscoverPortFromEnv()
		noMDNS       bool
		autoSync     bool
		noAutoSync   bool
		syncInterval = network.DefaultAutoSyncInterval
	)
	fs.StringVar(&addr, "addr", defaultAddr, "HTTP listen address (ip, ip:port, :port, or port)")
	fs.StringVar(&host, "host", "", "HTTP listen host/IP (alternative to --addr)")
	fs.StringVar(&port, "port", "", "HTTP listen port (default 8420)")
	fs.StringVar(&token, "token", "", "Optional Bearer token protecting /share/v1/*")
	fs.StringVar(&meshToken, "mesh-token", "", "Bearer token used to pull from discovered LAN peers (defaults to --token)")
	fs.BoolVar(&allowInstall, "allow-install", false, "Enable install_catalogue_item and configure_orca_workspace MCP tools")
	fs.StringVar(&nodeName, "node-name", "", "Node display name")
	fs.BoolVar(&discover, "discover", false, "Enable LAN auto-discovery (UDP + mDNS; default on for non-loopback serve)")
	fs.BoolVar(&noDiscover, "no-discover", false, "Disable LAN auto-discovery")
	fs.IntVar(&discoverPort, "discover-port", discoverPort, "UDP port for LAN discovery beacons")
	fs.BoolVar(&noMDNS, "no-mdns", false, "Disable mDNS (_mcp-pita._tcp.local.) responder")
	fs.BoolVar(&autoSync, "auto-sync", false, "Automatically sync catalogues from discovered LAN peers & auto-sync peers")
	fs.BoolVar(&noAutoSync, "no-auto-sync", false, "Disable background mesh auto-sync")
	fs.DurationVar(&syncInterval, "sync-interval", network.DefaultAutoSyncInterval, "Interval between mesh auto-sync sweeps")
	if isUI {
		fs.BoolVar(&noOpen, "no-open", false, "Do not auto-open the web browser")
	}

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	var addrSet, discoverSet, autoSyncSet bool
	fs.Visit(func(fl *flag.Flag) {
		switch fl.Name {
		case "addr":
			addrSet = true
		case "discover":
			discoverSet = true
		case "auto-sync":
			autoSyncSet = true
		}
	})
	effectiveBindSpec := resolveServeBindAddr(defaultAddr, addr, host, port, addrSet)

	if strings.TrimSpace(nodeName) == "" {
		if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
			nodeName = h
		} else {
			nodeName = "mcp-pita"
		}
	}

	emb, err := buildEmbedder(opts)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error configuring embedder: %v\n", err)
		return 1
	}
	scanner := buildAgentScanner(opts.AgentScanner)

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	ln, actualAddr, err := network.ListenTCP(ctx, effectiveBindSpec, network.DefaultHTTPPort)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error listening on %s: %v\n", effectiveBindSpec, err)
		return 1
	}

	isLoopback := network.IsLoopbackListenAddr(actualAddr)
	enableDiscover := !noDiscover && (discover || (!discoverSet && !isUI && !isLoopback))
	enableAutoSync := !noAutoSync && (autoSync || (!autoSyncSet && enableDiscover))

	shareURLs := network.LocalShareURLs(actualAddr)
	primaryURL := "http://" + actualAddr
	if len(shareURLs) > 0 {
		primaryURL = shareURLs[0]
	}

	_, boundPortStr, _ := net.SplitHostPort(actualAddr)
	boundPort, _ := strconv.Atoi(boundPortStr)

	effectiveMeshToken := strings.TrimSpace(meshToken)
	if effectiveMeshToken == "" {
		effectiveMeshToken = strings.TrimSpace(token)
	}

	var (
		discSvc     *network.DiscoveryService
		autoSyncMgr *network.AutoSyncManager
	)
	if enableDiscover {
		discSvc = network.NewDiscoveryService(network.DiscoveryConfig{
			NodeName:      nodeName,
			Version:       Version,
			BindAddr:      actualAddr,
			HTTPPort:      boundPort,
			ShareURLs:     shareURLs,
			AuthRequired:  strings.TrimSpace(token) != "",
			DiscoveryPort: discoverPort,
			DisableMDNS:   noMDNS,
			Logger: func(format string, a ...any) {
				_, _ = fmt.Fprintf(stderr, format+"\n", a...)
			},
			StatsFunc: func(sCtx context.Context) (int, int, int, int) {
				qCtx, cancel := context.WithTimeout(sCtx, 2*time.Second)
				defer cancel()
				mcps, mcpErr := st.ListMCPs(qCtx, models.MCPFilter{ValidatedOnly: true, ShareableOnly: true})
				skills, skErr := st.ListSkills(qCtx, models.SkillFilter{ValidatedOnly: true, ShareableOnly: true})
				roles, rlErr := st.ListRoles(qCtx, models.RoleFilter{ShareableOnly: true})
				memories, memErr := st.ListMemories(qCtx, models.MemoryFilter{ShareableOnly: true})
				if mcpErr != nil && skErr != nil && rlErr != nil && memErr != nil {
					return 0, 0, 0, 0
				}
				validMCPs := 0
				for _, m := range mcps {
					if m.Validated && m.Shareable {
						validMCPs++
					}
				}
				safeSkills := 0
				for _, sk := range skills {
					if sk.Shareable && (sk.ValidationStatus == models.StatusPass || sk.ValidationStatus == models.StatusWarn) {
						safeSkills++
					}
				}
				shareRoles := 0
				for _, r := range roles {
					if r.Shareable {
						shareRoles++
					}
				}
				now := time.Now().UTC()
				shareMems := 0
				for _, mem := range memories {
					if mem.Shareable && (mem.ExpiresAt == nil || mem.ExpiresAt.IsZero() || !mem.ExpiresAt.Before(now)) {
						shareMems++
					}
				}
				return validMCPs, safeSkills, shareRoles, shareMems
			},
			PluginCountFunc: func(sCtx context.Context) int {
				qCtx, cancel := context.WithTimeout(sCtx, 2*time.Second)
				defer cancel()
				plugs, pErr := st.ListPlugins(qCtx, models.PluginFilter{ValidatedOnly: true, ShareableOnly: true})
				if pErr != nil {
					return 0
				}
				cnt := 0
				for _, p := range plugs {
					if p.Shareable && (p.ValidationStatus == models.StatusPass || p.ValidationStatus == models.StatusWarn) {
						cnt++
					}
				}
				return cnt
			},
		})
		if discErr := discSvc.Start(ctx); discErr != nil {
			_, _ = fmt.Fprintf(stderr, "warning: LAN discovery disabled (%v)\n", discErr)
			discSvc = nil
			enableDiscover = false
			if !autoSyncSet {
				enableAutoSync = false
			}
		} else {
			defer func() { _ = discSvc.Stop() }()
		}
	}

	if enableAutoSync {
		autoSyncMgr = network.NewAutoSyncManager(network.AutoSyncConfig{
			Store:          st,
			Embedder:       emb,
			Discovery:      discSvc,
			Interval:       syncInterval,
			MeshToken:      effectiveMeshToken,
			SyncDiscovered: discSvc != nil,
			SyncSavedAuto:  true,
			SelfURLs:       shareURLs,
			Logger: func(format string, a ...any) {
				_, _ = fmt.Fprintf(stdout, "  [mesh] "+format+"\n", a...)
			},
		})
		if err := autoSyncMgr.Start(ctx); err != nil {
			_, _ = fmt.Fprintf(stderr, "warning: auto-sync disabled (%v)\n", err)
		} else {
			defer autoSyncMgr.Stop()
		}
	}

	var lanCheck struct {
		mu        sync.RWMutex
		checked   bool
		reachable bool
		warning   string
	}
	lanProbeURL := firstNonLoopbackURL(shareURLs)

	reg := harness.NewDefaultRegistry()
	orcaClient := orca.NewClient(reg.Env())
	imp := skillimport.NewImporter(st, emb, scanner)
	mcpSrv := mcpserver.New(mcpserver.Config{
		Store:             st,
		Registry:          reg,
		Embedder:          emb,
		AgentScanner:      scanner,
		Orca:              orcaClient,
		Importer:          imp,
		Discovery:         discSvc,
		AutoSync:          autoSyncMgr,
		Version:           Version,
		AllowInstall:      allowInstall,
		DefaultProjectDir: opts.ProjectDir,
	})

	srv := server.New(server.Config{
		Store:        st,
		Registry:     reg,
		MCPServer:    mcpSrv,
		UIHandler:    ui.Handler(),
		Embedder:     emb,
		AgentScanner: scanner,
		Orca:         orcaClient,
		Importer:     imp,
		Discovery:    discSvc,
		AutoSync:     autoSyncMgr,
		LANReachability: func() (bool, bool, string) {
			lanCheck.mu.RLock()
			defer lanCheck.mu.RUnlock()
			return lanCheck.checked, lanCheck.reachable, lanCheck.warning
		},
		Version:    Version,
		NodeName:   nodeName,
		BindAddr:   actualAddr,
		ShareToken: strings.TrimSpace(token),
		ProjectDir: opts.ProjectDir,
	})

	_, _ = fmt.Fprintf(stdout, "mcp-pita %s listening on %s\n", Version, actualAddr)
	_, _ = fmt.Fprintf(stdout, "  Node:        %s\n", nodeName)
	_, _ = fmt.Fprintf(stdout, "  Store:       %s (%s)\n", st.DriverName(), st.DSN())
	_, _ = fmt.Fprintf(stdout, "  Embedder:    %s (%s)\n", emb.Provider(), emb.Model())
	_, _ = fmt.Fprintf(stdout, "  Ghostty PTY: %s\n", terminal.GhosttyVersion())
	_, _ = fmt.Fprintf(stdout, "  Web UI:      %s\n", primaryURL)
	_, _ = fmt.Fprintf(stdout, "  MCP HTTP:    %s/mcp\n", primaryURL)
	for _, u := range shareURLs {
		_, _ = fmt.Fprintf(stdout, "  Share URL:   %s\n", u)
	}
	if discSvc != nil {
		stMesh := discSvc.Status()
		mdnsLabel := "off"
		if stMesh.MDNSEnabled {
			mdnsLabel = "_mcp-pita._tcp.local."
		}
		_, _ = fmt.Fprintf(stdout, "  LAN Mesh:    udp:%d multicast=%s mDNS=%s node_id=%s\n",
			stMesh.DiscoveryPort, stMesh.MulticastGroup, mdnsLabel, discSvc.NodeID())
	} else {
		_, _ = fmt.Fprintln(stdout, "  LAN Mesh:    disabled (use --discover to enable)")
	}
	if enableAutoSync {
		_, _ = fmt.Fprintf(stdout, "  Auto-Sync:   enabled (every %s)\n", syncInterval)
	} else {
		_, _ = fmt.Fprintln(stdout, "  Auto-Sync:   off (use --auto-sync to enable)")
	}
	if strings.TrimSpace(token) != "" {
		_, _ = fmt.Fprintln(stdout, "  Share Auth:  Bearer token required")
	} else {
		_, _ = fmt.Fprintln(stdout, "  Share Auth:  open (no --token set)")
	}

	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          log.New(stderr, "", log.LstdFlags),
	}

	errCh := make(chan error, 1)
	go func() {
		if serveErr := httpSrv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
			return
		}
		errCh <- nil
	}()

	if lanProbeURL != "" {
		go func(targetURL string) {
			t := time.NewTimer(150 * time.Millisecond)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			ok, warn := network.CheckURLReachable(ctx, targetURL, 1500*time.Millisecond)
			lanCheck.mu.Lock()
			lanCheck.checked = true
			lanCheck.reachable = ok
			lanCheck.warning = warn
			lanCheck.mu.Unlock()
			if !ok && warn != "" {
				_, _ = fmt.Fprintf(stderr, "WARNING: %s\n", warn)
			}
		}(lanProbeURL)
	}

	if isUI && !noOpen {
		go openBrowser(primaryURL)
	}

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutCtx)
		<-errCh
		return 0
	case serveErr := <-errCh:
		if serveErr != nil {
			_, _ = fmt.Fprintf(stderr, "server error: %v\n", serveErr)
			return 1
		}
		return 0
	}
}

func defaultDiscoverPortFromEnv() int {
	if raw := strings.TrimSpace(os.Getenv("MCP_PITA_DISCOVER_PORT")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 65535 {
			return n
		}
	}
	return network.DefaultDiscoveryPort
}

func resolveServeBindAddr(defaultAddr, addrFlag, hostFlag, portFlag string, addrSet bool) string {
	h := strings.TrimSpace(hostFlag)
	p := strings.TrimSpace(portFlag)
	if h == "" && p == "" {
		return addrFlag
	}
	base := defaultAddr
	if addrSet {
		base = addrFlag
	}
	if _, baseNormalized, err := network.NormalizeListenAddr(base, network.DefaultHTTPPort); err == nil {
		base = baseNormalized
	}
	baseHost, basePort, err := net.SplitHostPort(base)
	if err != nil {
		baseHost = ""
		basePort = network.DefaultHTTPPort
	}
	if h != "" {
		baseHost = h
	}
	if p != "" {
		basePort = strings.TrimPrefix(p, ":")
	}
	if baseHost == "" {
		return ":" + basePort
	}
	return net.JoinHostPort(strings.Trim(baseHost, "[]"), basePort)
}

func firstNonLoopbackURL(shareURLs []string) string {
	for _, raw := range shareURLs {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			continue
		}
		if !network.IsLoopbackListenAddr(u.Host) {
			return raw
		}
	}
	return ""
}

func runMCPStdioCmd(ctx context.Context, opts globalOptions, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := newSubFlagSet("mcp-stdio", stderr)
	var (
		allowInstall bool
		projectDir   = opts.ProjectDir
	)
	fs.BoolVar(&allowInstall, "allow-install", false, "Enable install_catalogue_item and configure_orca_workspace MCP tools")
	fs.StringVar(&projectDir, "project", opts.ProjectDir, "Default project directory")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	emb, err := buildEmbedder(opts)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error configuring embedder: %v\n", err)
		return 1
	}
	scanner := buildAgentScanner(opts.AgentScanner)

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	reg := harness.NewDefaultRegistry()
	mcpSrv := mcpserver.New(mcpserver.Config{
		Store:             st,
		Registry:          reg,
		Embedder:          emb,
		AgentScanner:      scanner,
		Orca:              orca.NewClient(reg.Env()),
		Importer:          skillimport.NewImporter(st, emb, scanner),
		Version:           Version,
		AllowInstall:      allowInstall,
		DefaultProjectDir: projectDir,
	})

	if err := mcpSrv.ServeStdio(ctx, stdin, stdout); err != nil && !errors.Is(err, context.Canceled) {
		_, _ = fmt.Fprintf(stderr, "mcp-stdio error: %v\n", err)
		return 1
	}
	return 0
}

func openBrowser(targetURL string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", targetURL)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL)
	default:
		cmd = exec.Command("xdg-open", targetURL)
	}
	_ = cmd.Start()
}

// =========================================================================
// Skill File / Frontmatter / KV Helpers
// =========================================================================

func loadSkillFromDir(dir string) (string, map[string]string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return "", nil, err
	}
	if !info.IsDir() {
		return "", nil, fmt.Errorf("%q is not a directory", dir)
	}

	skillMDPath := filepath.Join(dir, "SKILL.md")
	mdBytes, err := os.ReadFile(skillMDPath)
	if err != nil {
		return "", nil, fmt.Errorf("read SKILL.md: %w", err)
	}

	files := make(map[string]string)
	walkErr := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if path == dir {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		slashRel := filepath.ToSlash(rel)
		name := d.Name()

		if d.IsDir() {
			if name == ".git" {
				return filepath.SkipDir
			}
			if strings.HasPrefix(name, ".") && !isAllowedHiddenSubpath(slashRel) {
				return filepath.SkipDir
			}
			return nil
		}
		if slashRel == "SKILL.md" || name == ".DS_Store" || name == "Thumbs.db" {
			return nil
		}
		if strings.HasPrefix(name, ".") && !isAllowedHiddenSubpath(slashRel) {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[slashRel] = string(raw)
		return nil
	})
	if walkErr != nil {
		return "", nil, walkErr
	}
	if len(files) == 0 {
		files = nil
	}
	return string(mdBytes), files, nil
}

func isAllowedHiddenSubpath(slashRel string) bool {
	return strings.HasPrefix(slashRel, "scripts/") || strings.HasPrefix(slashRel, "references/")
}

func parseSkillFrontmatter(content string) (name, description, version, author string) {
	norm := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return "", "", "", ""
	}
	rest := norm[len("---\n"):]

	var fmBlock string
	if idx := strings.Index(rest, "\n---\n"); idx >= 0 {
		fmBlock = rest[:idx]
	} else if strings.HasSuffix(rest, "\n---") {
		fmBlock = rest[:len(rest)-len("\n---")]
	} else {
		return "", "", "", ""
	}

	var fm struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		Version     string `yaml:"version"`
		Author      string `yaml:"author"`
		Metadata    struct {
			Version string `yaml:"version"`
			Author  string `yaml:"author"`
		} `yaml:"metadata"`
	}
	if err := yaml.Unmarshal([]byte(fmBlock), &fm); err != nil {
		return "", "", "", ""
	}
	ver := fm.Version
	if ver == "" {
		ver = fm.Metadata.Version
	}
	auth := fm.Author
	if auth == "" {
		auth = fm.Metadata.Author
	}
	return strings.TrimSpace(fm.Name), strings.TrimSpace(fm.Description), strings.TrimSpace(ver), strings.TrimSpace(auth)
}

func parseKVPairs(items []string, allowColon bool) (map[string]string, error) {
	if len(items) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(items))
	for _, raw := range items {
		idx := strings.IndexByte(raw, '=')
		if idx < 0 && allowColon {
			idx = strings.IndexByte(raw, ':')
		}
		if idx <= 0 {
			return nil, fmt.Errorf("expected KEY=VALUE, got %q", raw)
		}
		k := strings.TrimSpace(raw[:idx])
		v := strings.TrimSpace(raw[idx+1:])
		if k == "" {
			return nil, fmt.Errorf("empty key in %q", raw)
		}
		out[k] = v
	}
	return out, nil
}

func computeMCPHash(m models.MCPServer) string {
	redacted := validator.RedactMCPForSharing(m)
	redacted.ID = ""
	redacted.Validation = nil
	redacted.CreatedAt = time.Time{}
	redacted.UpdatedAt = time.Time{}
	b, err := json.Marshal(redacted)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// =========================================================================
// Help Text
// =========================================================================

func printHelp(w io.Writer) {
	_, _ = fmt.Fprint(w, `mcp-pita — Manage MCP servers, validated skills, agent roles, memories & harnesses

Usage:
  mcp-pita [global flags] <command> [subcommand] [flags]

Global Flags:
  --db <path|url>           SurrealDB DSN: surrealkv://path, mem://, or remote URL (env: MCP_PITA_DB, default: ~/.mcp-pita/surreal.db)
  --turso-token <tok>       Remote database auth token (env: MCP_PITA_TURSO_AUTH_TOKEN)
  --project <dir>           Project directory (default: ".")
  --embed-provider <name>   Embedding provider: local|ollama|openai|gemini (env: MCP_PITA_EMBED_PROVIDER, default: "local")
  --embed-model <model>     Embedding model override (env: MCP_PITA_EMBED_MODEL)
  --embed-api-key <key>     Embedding API key for OpenAI/Gemini (env: MCP_PITA_EMBED_API_KEY)
  --embed-base-url <url>    Embedding provider base URL override (env: MCP_PITA_EMBED_BASE_URL)
  --agent-scanner <id|cmd>  Preferred agent scanner harness ID or custom command (env: MCP_PITA_AGENT_SCANNER)
  --json                    Output machine-readable JSON
  -v, --verbose             Verbose output
  -h, --help                Show help

Commands:
  mcp add|list|show|remove|apply|unapply|deps Manage MCP servers & dependencies
  skill add|import|list|show|validate|remove|apply|unapply
                                              Manage, import (GitHub/npx) & dual-scan agent skills
  plugin build|import|list|show|installed|scan|validate|apply|remove|delete
                                              Manage, build, scan & deploy Antigravity plugins
  role add|list|show|remove                   Manage agent role personas
  memory add|search|list|show|link|remove     Manage memories & SurrealDB graph relations
  discover <query>                            Semantic discovery across MCPs, skills, plugins, roles, memories
  bootstrap                                   Assemble blank-agent context bundle for a project/task
  scanner status                              Inspect embedded libghostty-vt & detected agent CLIs
  harness list|detect|scan                    Inspect & reverse-import across 13 coding harnesses (incl. orca)
  orca discover|projects|workspaces|configure Discover & configure Orca projects & workspaces
  sync peer|pull|discover|share-all          Share, discover & auto-sync catalogues over LAN peers
  serve                                       Start REST API, peer share server, /mcp, and Web UI
  ui                                          Launch Web UI server and open browser
  mcp-stdio                                   Run MCP JSON-RPC 2.0 server over stdio
  version                                     Print version information
  help                                        Show this help
`)
}

func printCommandHelp(w io.Writer, cmd string) {
	switch cmd {
	case "mcp":
		_, _ = fmt.Fprint(w, `Usage: mcp-pita mcp <subcommand> [flags]

Subcommands:
  add <slug> --name ... --transport stdio|http|sse [--cmd ... --arg ... --args ... --cwd ... --env K=V] [--url ... --header K=V] [--dep <name[:ver][@mgr=pkg]>...] [--desc ...] [--tag ...] [--shareable=true] [--no-share]
  list [--tag ...] [--transport ...] [--query ...] [--validated]
  show <slug>
  remove <slug>
  apply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project dir] [--install-deps]
  unapply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project dir]
  deps env
  deps check <slug>
  deps install <slug> [--dry-run] [--dep name,...] [--include-optional]
  deps add <slug> --name <dep> [--kind ...] [--check-cmd ...] [--version-arg ...] [--min-version ...] [--package ...] [--pkg mgr=pkg...] [--optional] [--hint ...]
  deps remove <slug> <dep-name>
`)
	case "plugin":
		_, _ = fmt.Fprint(w, `Usage: mcp-pita plugin <subcommand> [flags]

Subcommands:
  build <slug> [--name ...] [--display-name ...] [--version ...] [--desc ...] [--author ...] [--homepage ...] [--repository ...] [--mcp <slug>...] [--skill <slug>...] [--role <slug>...] [--rules-file path] [--hooks-file path] [--tag ...] [--prompt ...] [--shareable=true] [--no-share]
  import <source> [--tag ...] [--shareable=true] [--no-share] [--no-save] [--agy-validate]
  list [--status ...] [--tag ...] [--query ...] [--validated] [--shareable]
  show <slug>
  installed [--project-dir dir] [--include-builtin]
  scan [--project-dir dir] [--shareable=true] [--no-share]
  validate [<slug> | <dir>] [--dir path] [--agy]
  apply <slug> [--scope global|project] [--global] [--project-dir dir]
  remove <slug> [--scope global|project] [--global] [--project-dir dir]
  delete <slug>
`)
	case "skill":
		_, _ = fmt.Fprint(w, `Usage: mcp-pita skill <subcommand> [flags]

Subcommands:
  add <slug> (--file path/to/SKILL.md | --dir path/to/skill-dir) [--name ...] [--desc ...] [--version ...] [--author ...] [--tag ...] [--shareable=true] [--no-share] [--allow-unsafe] [--no-agent-scan] [--agent-scanner <id-or-cmd>]
  import <source...> [--skill <name>] [--scan-only] [--no-agent-scan] [--agent-scanner <id|cmd>] [--allow-unsafe] [--tag <tags>] [--shareable=true] [--no-share]
  list [--status ...] [--tag ...] [--query ...] [--validated]
  show <slug>
  validate [<slug> | --file path | --dir path] [--no-agent-scan] [--agent-scanner <id-or-cmd>]
  remove <slug>
  apply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project dir]
  unapply <slug> [--scope global|project] [--harness auto|all|<ids>] [--project dir]
`)
	case "role":
		_, _ = fmt.Fprint(w, `Usage: mcp-pita role <subcommand> [flags]

Subcommands:
  add <slug> [--name ...] [--desc ...] [--prompt ...] [--capability ...] [--skill ...] [--mcp ...] [--harness ...] [--tag ...] [--shareable=true] [--no-share]
  list [--query ...] [--tag ...]
  show <slug>
  remove <slug>
`)
	case "memory":
		_, _ = fmt.Fprint(w, `Usage: mcp-pita memory <subcommand> [flags]

Subcommands:
  add <slug-or-title> [--slug ...] [--title ...] [--content ... | --file ...] [--summary ...] [--kind fact|decision|preference|architecture|convention|gotcha|context|session] [--scope global|project|role|session] [--project ...] [--role ...] [--agent ...] [--tag ...] [--importance 0.8] [--confidence 1.0] [--shareable]
  search <query> [--kind ...] [--scope ...] [--project ...] [--role ...] [--tag ...] [--limit 10]
  list [--kind ...] [--scope ...] [--project ...] [--role ...] [--tag ...] [--limit 50]
  show <slug>
  link (<from-type>:<from-slug> <relation> <to-type>:<to-slug> | <from-type> <from-slug> <relation> <to-type> <to-slug>) [--weight 1.0] [--note ...]
  remove <slug>
`)
	case "discover":
		_, _ = fmt.Fprint(w, "Usage: mcp-pita discover <query> [--type mcp,skill,plugin,role,memory] [--limit 8]\n")
	case "bootstrap":
		_, _ = fmt.Fprint(w, "Usage: mcp-pita bootstrap [--project dir] [--task ...] [--role <slug>] [--limit 10]\n")
	case "scanner":
		_, _ = fmt.Fprint(w, `Usage: mcp-pita scanner <subcommand>

Subcommands:
  status    Show embedded libghostty-vt version and locally detected agent scanner CLIs
`)
	case "harness":
		_, _ = fmt.Fprint(w, `Usage: mcp-pita harness <subcommand> [flags]

Subcommands:
  list [--project dir]
  detect [--project dir]
  scan [--harness auto|all|<id>] [--scope global|project] [--project dir] [--import] [--shareable=true] [--no-share]
`)
	case "orca":
		_, _ = fmt.Fprint(w, `Usage: mcp-pita orca <subcommand> [flags]

Subcommands:
  discover [--project <name>] [--local-only] [--include-archived]
  projects [--project <name>]
  workspaces [--project <name>] [--local-only] [--include-archived]
  configure <workspace> [--mcp <slug>...] [--skill <slug>...] [--rm-mcp <slug>...] [--rm-skill <slug>...] [--harness <id>...] [--no-workspace-agent]
`)
	case "sync":
		_, _ = fmt.Fprint(w, `Usage: mcp-pita sync <subcommand> [flags]

Subcommands:
  peer add <name> <url> [--token ...] [--auto]
  peer list
  peer remove <name-or-id>
  pull [<peer-name-or-url>] [--token ...]
  discover [--timeout 3s] [--discover-port 8421] [--no-mdns] [--add] [--pull] [--token ...]
  share-all [--no-mcps] [--no-skills] [--no-plugins] [--no-roles] [--memories]
`)
	case "serve":
		_, _ = fmt.Fprint(w, "Usage: mcp-pita serve [--addr :8420|ip[:port]] [--host ...] [--port ...] [--token ...] [--allow-install] [--node-name ...] [--discover|--no-discover] [--discover-port 8421] [--no-mdns] [--auto-sync|--no-auto-sync] [--sync-interval 60s] [--mesh-token ...]\n")
	case "ui":
		_, _ = fmt.Fprint(w, "Usage: mcp-pita ui [--addr 127.0.0.1:8420|ip[:port]] [--host ...] [--port ...] [--no-open] [--allow-install] [--token ...] [--node-name ...] [--discover] [--discover-port 8421] [--no-mdns] [--auto-sync] [--sync-interval 60s] [--mesh-token ...]\n")
	case "mcp-stdio":
		_, _ = fmt.Fprint(w, "Usage: mcp-pita mcp-stdio [--allow-install] [--project dir]\n")
	default:
		printHelp(w)
	}
}
