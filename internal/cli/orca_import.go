package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/agentscan"
	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/orca"
	"github.com/zer0touch/mcp-pita/internal/skillimport"
	"github.com/zer0touch/mcp-pita/internal/store"
)

type skillImportArgs struct {
	source               string
	skillFilter          string
	scanOnly             bool
	noAgentScan          bool
	agentScanner         string
	agentScannerExplicit bool
	allowUnsafe          bool
	tags                 csvSliceFlag
	shareable            bool
}

func runSkillImport(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	parsedArgs, err := parseSkillImportArgs(args, opts.AgentScanner)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error: %v\n", err)
		return 2
	}

	emb, err := buildEmbedder(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", err)
		return 1
	}

	var st *store.Store
	if !parsedArgs.scanOnly {
		st, err = openStore(opts)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
			return 1
		}
		defer st.Close()
	}

	scanner := buildAgentScanner(opts.AgentScanner)
	imp := skillimport.NewImporter(st, emb, scanner)
	if strings.TrimSpace(opts.AgentScanner) == "" && !parsedArgs.agentScannerExplicit {
		imp.AgentScanner = agentscan.NewScanner("", "", 0)
	}
	if regURL := strings.TrimSpace(os.Getenv("MCP_PITA_NPM_REGISTRY_URL")); regURL != "" {
		imp.NPMRegistryURL = regURL
	}
	if ghURL := strings.TrimSpace(os.Getenv("MCP_PITA_GITHUB_BASE_URL")); ghURL != "" {
		imp.GitHubBaseURL = ghURL
	}

	importOpts := skillimport.ImportOptions{
		Source:        parsedArgs.source,
		SkillFilter:   parsedArgs.skillFilter,
		ScanOnly:      parsedArgs.scanOnly,
		SkipAgentScan: parsedArgs.noAgentScan,
		AllowUnsafe:   parsedArgs.allowUnsafe,
		Shareable:     &parsedArgs.shareable,
		Tags:          []string(parsedArgs.tags),
	}
	if parsedArgs.agentScannerExplicit {
		importOpts.AgentScanner = parsedArgs.agentScanner
	}

	res, importErr := imp.Import(ctx, importOpts)
	if importErr != nil {
		if opts.JSON {
			_ = writeJSONOut(f.out, map[string]any{
				"error":  importErr.Error(),
				"result": res,
			})
		} else {
			_, _ = fmt.Fprintf(f.err, "error importing skills: %v\n", importErr)
		}
		return 1
	}

	if opts.JSON {
		if code := writeJSONOut(f.out, res); code != 0 {
			return code
		}
	} else {
		f.printSkillImportResult(res, opts.Verbose)
	}

	if len(res.Errors) > 0 {
		return 1
	}
	if !res.ScanOnly && len(res.Imported) == 0 && len(res.Rejected) > 0 {
		return 1
	}
	return 0
}

func parseSkillImportArgs(args []string, defaultScanner string) (skillImportArgs, error) {
	out := skillImportArgs{
		agentScanner: defaultScanner,
		shareable:    true,
	}
	var noShare bool
	var sourceParts []string

	consumeValue := func(flagName string, i *int) (string, error) {
		if *i+1 >= len(args) {
			return "", fmt.Errorf("flag %s requires a value", flagName)
		}
		*i++
		return args[*i], nil
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			sourceParts = append(sourceParts, args[i+1:]...)
			break
		}

		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			trimmed := strings.TrimLeft(arg, "-")
			name := trimmed
			val := ""
			hasEq := false
			if eqIdx := strings.IndexByte(trimmed, '='); eqIdx >= 0 {
				name = trimmed[:eqIdx]
				val = trimmed[eqIdx+1:]
				hasEq = true
			}

			switch name {
			case "skill":
				if !hasEq {
					var err error
					val, err = consumeValue(arg, &i)
					if err != nil {
						return out, err
					}
				}
				out.skillFilter = val
				continue
			case "scan-only":
				v := true
				if hasEq {
					var err error
					v, err = parseBoolFlagVal(val)
					if err != nil {
						return out, fmt.Errorf("invalid --scan-only value: %w", err)
					}
				}
				out.scanOnly = v
				continue
			case "no-agent-scan":
				v := true
				if hasEq {
					var err error
					v, err = parseBoolFlagVal(val)
					if err != nil {
						return out, fmt.Errorf("invalid --no-agent-scan value: %w", err)
					}
				}
				out.noAgentScan = v
				continue
			case "agent-scanner":
				if !hasEq {
					var err error
					val, err = consumeValue(arg, &i)
					if err != nil {
						return out, err
					}
				}
				out.agentScanner = val
				out.agentScannerExplicit = true
				continue
			case "allow-unsafe":
				v := true
				if hasEq {
					var err error
					v, err = parseBoolFlagVal(val)
					if err != nil {
						return out, fmt.Errorf("invalid --allow-unsafe value: %w", err)
					}
				}
				out.allowUnsafe = v
				continue
			case "tag":
				if !hasEq {
					var err error
					val, err = consumeValue(arg, &i)
					if err != nil {
						return out, err
					}
				}
				_ = out.tags.Set(val)
				continue
			case "shareable":
				v := true
				if hasEq {
					var err error
					v, err = parseBoolFlagVal(val)
					if err != nil {
						return out, fmt.Errorf("invalid --shareable value: %w", err)
					}
				}
				out.shareable = v
				continue
			case "no-share":
				v := true
				if hasEq {
					var err error
					v, err = parseBoolFlagVal(val)
					if err != nil {
						return out, fmt.Errorf("invalid --no-share value: %w", err)
					}
				}
				noShare = v
				continue
			default:
				// Preserve inner flags like -y, -g, -s, -a, --agent, --global when inside an unquoted npx/pnpx/bunx invocation.
				if len(sourceParts) > 0 && isNPXCommandStart(sourceParts[0]) {
					sourceParts = append(sourceParts, arg)
					continue
				}
				return out, fmt.Errorf("unknown flag %q", arg)
			}
		}

		sourceParts = append(sourceParts, arg)
	}

	if noShare {
		out.shareable = false
	}
	if len(sourceParts) == 0 {
		return out, errors.New("<source> is required: skill import <source...> [flags]")
	}
	if len(sourceParts) == 1 {
		out.source = sourceParts[0]
	} else if isNPXCommandStart(sourceParts[0]) {
		quoted := make([]string, len(sourceParts))
		for i, tok := range sourceParts {
			if strings.ContainsAny(tok, " \t") && !(strings.HasPrefix(tok, `"`) && strings.HasSuffix(tok, `"`)) && !(strings.HasPrefix(tok, `'`) && strings.HasSuffix(tok, `'`)) {
				escaped := strings.ReplaceAll(tok, `\`, `\\`)
				escaped = strings.ReplaceAll(escaped, `"`, `\"`)
				quoted[i] = `"` + escaped + `"`
			} else {
				quoted[i] = tok
			}
		}
		out.source = strings.Join(quoted, " ")
	} else {
		out.source = strings.Join(sourceParts, " ")
	}
	return out, nil
}

func isNPXCommandStart(tok string) bool {
	switch strings.ToLower(strings.TrimSpace(tok)) {
	case "npx", "pnpx", "bunx":
		return true
	default:
		return false
	}
}

// =========================================================================
// `orca` Subcommands
// =========================================================================

func runOrcaCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	if len(args) == 0 {
		printCommandHelp(f.err, "orca")
		return 2
	}
	sub := strings.ToLower(args[0])
	switch sub {
	case "discover":
		return runOrcaDiscover(ctx, opts, args[1:], f)
	case "projects":
		return runOrcaProjects(ctx, opts, args[1:], f)
	case "workspaces":
		return runOrcaWorkspaces(ctx, opts, args[1:], f)
	case "configure":
		return runOrcaConfigure(ctx, opts, args[1:], f)
	default:
		_, _ = fmt.Fprintf(f.err, "unknown orca subcommand %q\n", args[0])
		printCommandHelp(f.err, "orca")
		return 2
	}
}

func runOrcaDiscover(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("orca discover", f.err)
	var (
		projectFilter   string
		localOnly       bool
		includeArchived bool
	)
	if opts.ProjectSet {
		projectFilter = opts.ProjectDir
	}
	fs.StringVar(&projectFilter, "project", projectFilter, "Filter by project name or ID")
	fs.BoolVar(&localOnly, "local-only", false, "Only include local workspaces and repos")
	fs.BoolVar(&includeArchived, "include-archived", false, "Include archived workspaces")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	client := orca.NewClient(harness.DefaultEnv())
	disc, err := client.Discover(ctx, orca.DiscoverOptions{
		ProjectFilter:   projectFilter,
		LocalOnly:       localOnly,
		IncludeArchived: includeArchived,
	})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error discovering Orca workspaces: %v\n", err)
		return 1
	}

	if opts.JSON {
		return writeJSONOut(f.out, disc)
	}
	f.printOrcaDiscovery(disc)
	return 0
}

func runOrcaProjects(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("orca projects", f.err)
	var projectFilter string
	if opts.ProjectSet {
		projectFilter = opts.ProjectDir
	}
	fs.StringVar(&projectFilter, "project", projectFilter, "Filter by project name or ID")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	client := orca.NewClient(harness.DefaultEnv())
	disc, err := client.Discover(ctx, orca.DiscoverOptions{
		ProjectFilter: projectFilter,
	})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error discovering Orca projects: %v\n", err)
		return 1
	}

	projects := disc.Projects
	if projects == nil {
		projects = []models.OrcaProject{}
	}
	if opts.JSON {
		return writeJSONOut(f.out, projects)
	}
	f.printOrcaProjects(projects)
	for _, w := range disc.Warnings {
		_, _ = fmt.Fprintf(f.err, "warning: %s\n", w)
	}
	return 0
}

func runOrcaWorkspaces(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("orca workspaces", f.err)
	var (
		projectFilter   string
		localOnly       bool
		includeArchived bool
	)
	if opts.ProjectSet {
		projectFilter = opts.ProjectDir
	}
	fs.StringVar(&projectFilter, "project", projectFilter, "Filter by project name or ID")
	fs.BoolVar(&localOnly, "local-only", false, "Only include local workspaces")
	fs.BoolVar(&includeArchived, "include-archived", false, "Include archived workspaces")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	client := orca.NewClient(harness.DefaultEnv())
	disc, err := client.Discover(ctx, orca.DiscoverOptions{
		ProjectFilter:   projectFilter,
		LocalOnly:       localOnly,
		IncludeArchived: includeArchived,
	})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error discovering Orca workspaces: %v\n", err)
		return 1
	}

	workspaces := disc.Workspaces
	if workspaces == nil {
		workspaces = []models.OrcaWorkspace{}
	}
	if opts.JSON {
		return writeJSONOut(f.out, workspaces)
	}
	f.printOrcaWorkspaces(workspaces)
	for _, w := range disc.Warnings {
		_, _ = fmt.Fprintf(f.err, "warning: %s\n", w)
	}
	return 0
}

func runOrcaConfigure(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("orca configure", f.err)
	var (
		mcps             csvSliceFlag
		skills           csvSliceFlag
		removeMCPs       csvSliceFlag
		removeSkills     csvSliceFlag
		harnesses        csvSliceFlag
		noWorkspaceAgent bool
	)
	fs.Var(&mcps, "mcp", "Validated MCP slug to apply (repeatable or comma-separated)")
	fs.Var(&skills, "skill", "Validated skill slug to apply (repeatable or comma-separated)")
	fs.Var(&removeMCPs, "rm-mcp", "MCP slug to remove (repeatable or comma-separated)")
	fs.Var(&removeSkills, "rm-skill", "Skill slug to remove (repeatable or comma-separated)")
	fs.Var(&harnesses, "harness", "Target project harness ID (repeatable or comma-separated)")
	fs.BoolVar(&noWorkspaceAgent, "no-workspace-agent", false, "Do not automatically target the workspace's created_with_agent harness")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <workspace> is required: orca configure <workspace> [flags]")
		return 2
	}
	wsSelector := fs.Arg(0)

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	reg := harness.NewDefaultRegistry()
	client := orca.NewClient(reg.Env())

	req := models.OrcaConfigureRequest{
		Workspace:             wsSelector,
		MCPs:                  []string(mcps),
		Skills:                []string(skills),
		RemoveMCPs:            []string(removeMCPs),
		RemoveSkills:          []string(removeSkills),
		Harnesses:             []string(harnesses),
		IncludeWorkspaceAgent: !noWorkspaceAgent,
	}

	res, cfgErr := orca.ConfigureWorkspace(ctx, st, reg, client, req)
	if cfgErr != nil {
		if opts.JSON {
			_ = writeJSONOut(f.out, map[string]any{"error": cfgErr.Error()})
		} else {
			_, _ = fmt.Fprintf(f.err, "error configuring Orca workspace %q: %v\n", wsSelector, cfgErr)
		}
		return 1
	}

	if opts.JSON {
		if code := writeJSONOut(f.out, res); code != 0 {
			return code
		}
	} else {
		f.printOrcaConfigureResult(res)
	}

	if len(res.BlockedSkills) > 0 || len(res.Errors) > 0 {
		return 1
	}
	return 0
}
