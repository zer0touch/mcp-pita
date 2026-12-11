package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/plugins"
	"github.com/zer0touch/mcp-pita/internal/store"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

func runPluginCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	if len(args) == 0 {
		printCommandHelp(f.err, "plugin")
		return 2
	}
	sub := strings.ToLower(args[0])
	switch sub {
	case "list":
		return runPluginList(ctx, opts, args[1:], f)
	case "show":
		return runPluginShow(ctx, opts, args[1:], f)
	case "installed":
		return runPluginInstalled(ctx, opts, args[1:], f)
	case "scan":
		return runPluginScan(ctx, opts, args[1:], f)
	case "import":
		return runPluginImport(ctx, opts, args[1:], f)
	case "build":
		return runPluginBuild(ctx, opts, args[1:], f)
	case "validate":
		return runPluginValidate(ctx, opts, args[1:], f)
	case "apply":
		return runPluginApplyOrRemove(ctx, opts, args[1:], f, true)
	case "remove":
		return runPluginApplyOrRemove(ctx, opts, args[1:], f, false)
	case "delete":
		return runPluginDelete(ctx, opts, args[1:], f)
	default:
		_, _ = fmt.Fprintf(f.err, "unknown plugin subcommand %q\n", args[0])
		printCommandHelp(f.err, "plugin")
		return 2
	}
}

func runPluginList(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("plugin list", f.err)
	var (
		query     string
		tag       string
		status    string
		validated bool
		shareable bool
	)
	fs.StringVar(&query, "query", "", "Substring search")
	fs.StringVar(&tag, "tag", "", "Filter by tag")
	fs.StringVar(&status, "status", "", "Filter by validation status (pass|warn|fail|pending)")
	fs.BoolVar(&validated, "validated", false, "Only pass/warn validated plugins")
	fs.BoolVar(&shareable, "shareable", false, "Only shareable plugins")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	items, err := st.ListPlugins(ctx, models.PluginFilter{
		Query:         query,
		Tag:           tag,
		Status:        models.ValidationStatus(strings.ToLower(strings.TrimSpace(status))),
		ValidatedOnly: validated,
		ShareableOnly: shareable,
	})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error listing plugins: %v\n", err)
		return 1
	}
	if items == nil {
		items = []models.AntigravityPlugin{}
	}
	if opts.JSON {
		return writeJSONOut(f.out, items)
	}
	f.printPluginList(items)
	return 0
}

func runPluginShow(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("plugin show", f.err)
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: plugin show <slug>")
		return 2
	}
	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	p, err := st.GetPluginBySlug(ctx, fs.Arg(0))
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error: plugin %q: %v\n", fs.Arg(0), err)
		return 1
	}
	if opts.JSON {
		return writeJSONOut(f.out, p)
	}
	f.printPluginDetail(p)
	return 0
}

func runPluginInstalled(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("plugin installed", f.err)
	var (
		projectDir     = opts.ProjectDir
		includeBuiltin bool
	)
	fs.StringVar(&projectDir, "project-dir", opts.ProjectDir, "Project directory for .agents/plugins discovery")
	fs.BoolVar(&includeBuiltin, "include-builtin", false, "Include built-in Antigravity plugins")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	env := harness.DefaultEnv()
	installed, err := plugins.DiscoverInstalled(env, projectDir, includeBuiltin)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error discovering installed plugins: %v\n", err)
		return 1
	}
	if installed == nil {
		installed = []models.InstalledAntigravityPlugin{}
	}

	if st, serr := openStore(opts); serr == nil {
		defer st.Close()
		for i := range installed {
			for _, cand := range []string{installed[i].Name, installed[i].DirName} {
				norm := models.NormalizeSlug(cand)
				if norm == "" {
					continue
				}
				if matched, gerr := st.GetPluginBySlug(ctx, norm); gerr == nil && matched != nil {
					installed[i].CatalogSlug = matched.Slug
					break
				}
			}
		}
	}

	if opts.JSON {
		return writeJSONOut(f.out, installed)
	}
	f.printInstalledPlugins(installed)
	return 0
}

func runPluginScan(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("plugin scan", f.err)
	var (
		projectDir = opts.ProjectDir
		shareable  = true
		noShare    bool
	)
	fs.StringVar(&projectDir, "project-dir", opts.ProjectDir, "Project directory for .agents/plugins scanning")
	fs.BoolVar(&shareable, "shareable", true, "Mark scanned safe plugins shareable with peers")
	fs.BoolVar(&noShare, "no-share", false, "Mark scanned plugins private")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if noShare {
		shareable = false
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	discovered, err := plugins.DiscoverInstalled(harness.DefaultEnv(), projectDir, false)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error scanning installed plugins: %v\n", err)
		return 1
	}

	emb, err := buildEmbedder(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", err)
		return 1
	}

	imported := 0
	skipped := 0
	blocked := 0
	scanned := make([]models.AntigravityPlugin, 0, len(discovered))
	errs := make([]string, 0)

	for _, it := range discovered {
		loaded, lerr := plugins.LoadFromDir(it.Path)
		if lerr != nil {
			errs = append(errs, fmt.Sprintf("load %s: %v", it.Path, lerr))
			continue
		}
		loaded.Shareable = shareable
		rep := plugins.ValidatePlugin(loaded)
		if rep.Status == models.StatusFail {
			blocked++
			continue
		}
		if existing, gerr := st.GetPluginBySlug(ctx, loaded.Slug); gerr == nil && existing != nil {
			if existing.SHA256 == loaded.SHA256 && existing.Shareable == loaded.Shareable && existing.ValidationStatus == loaded.ValidationStatus {
				skipped++
				continue
			}
		}
		vec, verr := emb.Embed(ctx, embeddings.TextForPlugin(*loaded))
		if verr != nil {
			errs = append(errs, fmt.Sprintf("embed %s: %v", loaded.Slug, verr))
		} else {
			loaded.Embedding = vec
			loaded.EmbeddingModel = emb.Model()
		}
		if serr := st.UpsertPlugin(ctx, loaded); serr != nil {
			errs = append(errs, fmt.Sprintf("save %s: %v", loaded.Slug, serr))
			continue
		}
		imported++
		scanned = append(scanned, *loaded)
	}

	if imported > 0 {
		_ = st.AppendAudit(ctx, "plugin_scan", "antigravity", fmt.Sprintf("imported=%d skipped=%d blocked=%d", imported, skipped, blocked))
	}

	payload := map[string]any{
		"imported": imported,
		"skipped":  skipped,
		"blocked":  blocked,
		"plugins":  scanned,
		"errors":   errs,
	}
	if opts.JSON {
		return writeJSONOut(f.out, payload)
	}
	_, _ = fmt.Fprintf(f.out, "Scanned Antigravity plugins: %d imported/updated, %d unchanged, %d blocked.\n", imported, skipped, blocked)
	if len(scanned) > 0 {
		f.printPluginList(scanned)
	}
	for _, e := range errs {
		_, _ = fmt.Fprintf(f.err, "warning: %s\n", e)
	}
	return 0
}

func runPluginImport(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("plugin import", f.err)
	var (
		shareable   = true
		noShare     bool
		tags        csvSliceFlag
		noSave      bool
		agyValidate bool
	)
	fs.BoolVar(&shareable, "shareable", true, "Mark imported safe plugins shareable")
	fs.BoolVar(&noShare, "no-share", false, "Mark imported plugins private")
	fs.Var(&tags, "tag", "Additional tag (repeatable or comma-separated)")
	fs.BoolVar(&noSave, "no-save", false, "Fetch and validate without saving to catalogue")
	fs.BoolVar(&agyValidate, "agy-validate", false, "Also run `agy plugin validate` when importing from local dir")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <source> is required: plugin import <path|zip|github-url> [flags]")
		return 2
	}
	if noShare {
		shareable = false
	}
	source := strings.Join(fs.Args(), " ")

	imported, sourceKind, err := plugins.ImportFromSource(ctx, source)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error importing plugin(s) from %q: %v\n", source, err)
		return 1
	}

	var (
		st  *store.Store
		emb embeddings.Embedder
	)
	saveEnabled := !noSave
	if saveEnabled {
		storeH, serr := openStore(opts)
		if serr != nil {
			_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", serr)
			return 1
		}
		defer storeH.Close()
		embH, eerr := buildEmbedder(opts)
		if eerr != nil {
			_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", eerr)
			return 1
		}
		st = storeH
		emb = embH
	}

	out := make([]models.AntigravityPlugin, 0, len(imported))
	blocked := make([]string, 0)
	errs := make([]string, 0)
	saved := 0

	for _, p := range imported {
		for _, t := range tags {
			p.Tags = appendUniqueTag(p.Tags, t)
		}
		p.Shareable = shareable
		rep := plugins.ValidatePlugin(&p)
		if agyValidate && sourceKind == "local_dir" {
			if extra, ok := plugins.ValidateWithAgyCLI(ctx, source); ok && len(extra) > 0 {
				combined := append([]models.ValidationFinding{}, rep.Findings...)
				combined = append(combined, extra...)
				merged := validator.FinalizeReport(combined, rep.CheckedRules)
				p.ValidationStatus = merged.Status
				p.RiskScore = merged.RiskScore
				p.Validation = &merged
				if merged.Status == models.StatusFail {
					p.Shareable = false
				}
				rep = merged
			}
		}
		if rep.Status == models.StatusFail {
			blocked = append(blocked, p.Slug)
			out = append(out, p)
			continue
		}
		if saveEnabled {
			if vec, verr := emb.Embed(ctx, embeddings.TextForPlugin(p)); verr == nil {
				p.Embedding = vec
				p.EmbeddingModel = emb.Model()
			}
			if serr := st.UpsertPlugin(ctx, &p); serr != nil {
				errs = append(errs, fmt.Sprintf("save %s: %v", p.Slug, serr))
			} else {
				saved++
			}
		}
		out = append(out, p)
	}

	if saveEnabled && saved > 0 {
		_ = st.AppendAudit(ctx, "plugin_import", sourceKind, fmt.Sprintf("source=%s saved=%d blocked=%d", source, saved, len(blocked)))
	}

	payload := map[string]any{
		"source_kind": sourceKind,
		"plugins":     out,
		"saved":       saved,
		"blocked":     blocked,
		"errors":      errs,
	}
	if opts.JSON {
		return writeJSONOut(f.out, payload)
	}
	_, _ = fmt.Fprintf(f.out, "Plugin import (%s): %d discovered, %d saved, %d blocked.\n", sourceKind, len(out), saved, len(blocked))
	f.printPluginList(out)
	if len(blocked) > 0 {
		return 1
	}
	return 0
}

func appendUniqueTag(tags []string, val string) []string {
	t := strings.TrimSpace(val)
	if t == "" {
		return tags
	}
	for _, existing := range tags {
		if existing == t {
			return tags
		}
	}
	return append(tags, t)
}

func runPluginBuild(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("plugin build", f.err)
	var (
		name        string
		displayName string
		version     = "0.1.0"
		desc        string
		descLong    string
		author      string
		homepage    string
		repository  string
		mcpSlugs    csvSliceFlag
		skillSlugs  csvSliceFlag
		roleSlugs   csvSliceFlag
		prompts     stringSliceFlag
		tags        csvSliceFlag
		rulesFile   string
		hooksFile   string
		shareable   = true
		noShare     bool
	)
	fs.StringVar(&name, "name", "", "Plugin kebab-case name")
	fs.StringVar(&displayName, "display-name", "", "Human-readable displayName")
	fs.StringVar(&version, "version", "0.1.0", "SemVer version")
	fs.StringVar(&desc, "desc", "", "Plugin description")
	fs.StringVar(&descLong, "description", "", "Plugin description")
	fs.StringVar(&author, "author", "", "Author name")
	fs.StringVar(&homepage, "homepage", "", "HTTPS homepage URL")
	fs.StringVar(&repository, "repository", "", "HTTPS repository URL")
	fs.Var(&mcpSlugs, "mcp", "Validated MCP server slug to bundle (repeatable or comma-separated)")
	fs.Var(&skillSlugs, "skill", "Safe skill slug to bundle (repeatable or comma-separated)")
	fs.Var(&roleSlugs, "role", "Role persona slug to bundle as agent markdown (repeatable or comma-separated)")
	fs.Var(&prompts, "prompt", "Suggested prompt (repeatable)")
	fs.Var(&tags, "tag", "Tag (repeatable or comma-separated)")
	fs.StringVar(&rulesFile, "rules-file", "", "Optional markdown file for rules/AGENTS.md")
	fs.StringVar(&hooksFile, "hooks-file", "", "Optional JSON file for root hooks.json")
	fs.BoolVar(&shareable, "shareable", true, "Shareable with network peers")
	fs.BoolVar(&noShare, "no-share", false, "Mark private")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: plugin build <slug> [flags]")
		return 2
	}
	slug := models.NormalizeSlug(fs.Arg(0))
	if slug == "" {
		_, _ = fmt.Fprintf(f.err, "error: invalid plugin slug %q\n", fs.Arg(0))
		return 2
	}
	if name == "" {
		name = slug
	}
	if desc == "" {
		desc = descLong
	}
	if noShare {
		shareable = false
	}

	var rulesMD, hooksJSON string
	if strings.TrimSpace(rulesFile) != "" {
		b, err := os.ReadFile(rulesFile)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error reading --rules-file: %v\n", err)
			return 1
		}
		rulesMD = string(b)
	}
	if strings.TrimSpace(hooksFile) != "" {
		b, err := os.ReadFile(hooksFile)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error reading --hooks-file: %v\n", err)
			return 1
		}
		hooksJSON = string(b)
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	req := models.PluginBuildRequest{
		Slug:             slug,
		Name:             name,
		DisplayName:      displayName,
		Version:          version,
		Description:      desc,
		Author:           author,
		Homepage:         homepage,
		Repository:       repository,
		SuggestedPrompts: []string(prompts),
		SkillSlugs:       []string(skillSlugs),
		MCPSlugs:         []string(mcpSlugs),
		RoleSlugs:        []string(roleSlugs),
		RulesMarkdown:    rulesMD,
		HooksJSON:        hooksJSON,
		Tags:             []string(tags),
		Shareable:        &shareable,
	}

	plug, err := plugins.BuildFromCatalogue(ctx, st, req)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error building plugin: %v\n", err)
		return 1
	}

	emb, err := buildEmbedder(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", err)
		return 1
	}
	if vec, verr := emb.Embed(ctx, embeddings.TextForPlugin(*plug)); verr == nil {
		plug.Embedding = vec
		plug.EmbeddingModel = emb.Model()
	}
	if err := st.UpsertPlugin(ctx, plug); err != nil {
		_, _ = fmt.Fprintf(f.err, "error saving plugin: %v\n", err)
		return 1
	}
	_ = st.AppendAudit(ctx, "plugin_build", plug.Slug, fmt.Sprintf("mcps=%d skills=%d agents=%d status=%s", len(plug.MCPServers), len(plug.Skills), len(plug.Agents), plug.ValidationStatus))

	if opts.JSON {
		return writeJSONOut(f.out, plug)
	}
	f.printPluginDetail(plug)
	return 0
}

func runPluginValidate(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("plugin validate", f.err)
	var (
		dirPath string
		useAgy  bool
	)
	fs.StringVar(&dirPath, "dir", "", "Local plugin directory to validate")
	fs.BoolVar(&useAgy, "agy", false, "Also run `agy plugin validate` when validating a directory")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	target := strings.TrimSpace(dirPath)
	if target == "" && fs.NArg() >= 1 {
		target = strings.TrimSpace(fs.Arg(0))
	}
	if target == "" {
		_, _ = fmt.Fprintln(f.err, "error: <slug> or --dir <path> is required")
		return 2
	}

	if info, err := os.Stat(target); err == nil && info.IsDir() {
		p, lerr := plugins.LoadFromDir(target)
		if lerr != nil {
			_, _ = fmt.Fprintf(f.err, "error loading plugin dir %q: %v\n", target, lerr)
			return 1
		}
		rep := plugins.ValidatePlugin(p)
		if useAgy {
			if extra, ok := plugins.ValidateWithAgyCLI(ctx, target); ok && len(extra) > 0 {
				combined := append([]models.ValidationFinding{}, rep.Findings...)
				combined = append(combined, extra...)
				rep = validator.FinalizeReport(combined, rep.CheckedRules)
				p.ValidationStatus = rep.Status
				p.RiskScore = rep.RiskScore
				p.Validation = &rep
			}
		}
		if opts.JSON {
			return writeJSONOut(f.out, map[string]any{"plugin": p, "report": rep})
		}
		f.printPluginDetail(p)
		if rep.Status == models.StatusFail {
			return 1
		}
		return 0
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	p, err := st.GetPluginBySlug(ctx, target)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error: plugin %q: %v\n", target, err)
		return 1
	}
	rep := plugins.ValidatePlugin(p)
	if emb, eerr := buildEmbedder(opts); eerr == nil {
		if vec, verr := emb.Embed(ctx, embeddings.TextForPlugin(*p)); verr == nil {
			p.Embedding = vec
			p.EmbeddingModel = emb.Model()
		}
	}
	if serr := st.UpsertPlugin(ctx, p); serr != nil {
		_, _ = fmt.Fprintf(f.err, "error updating validated plugin: %v\n", serr)
		return 1
	}
	_ = st.AppendAudit(ctx, "plugin_revalidate", p.Slug, fmt.Sprintf("status=%s risk=%d", p.ValidationStatus, p.RiskScore))
	if opts.JSON {
		return writeJSONOut(f.out, map[string]any{"plugin": p, "report": rep})
	}
	f.printPluginDetail(p)
	if rep.Status == models.StatusFail {
		return 1
	}
	return 0
}

func runPluginApplyOrRemove(ctx context.Context, opts globalOptions, args []string, f *formatter, apply bool) int {
	cmdName := "plugin apply"
	if !apply {
		cmdName = "plugin remove"
	}
	fs := newSubFlagSet(cmdName, f.err)
	var (
		scopeStr   string
		globalFlag bool
		projectDir string
	)
	fs.StringVar(&scopeStr, "scope", "", "Target scope (global|project)")
	fs.BoolVar(&globalFlag, "global", false, "Shorthand for --scope global")
	fs.StringVar(&projectDir, "project-dir", opts.ProjectDir, "Project directory for project scope")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintf(f.err, "error: <slug> is required: %s <slug> [flags]\n", cmdName)
		return 2
	}
	slug := fs.Arg(0)

	scope := models.Scope(strings.ToLower(strings.TrimSpace(scopeStr)))
	if scope == "" {
		if globalFlag {
			scope = models.ScopeGlobal
		} else if opts.ProjectSet || (strings.TrimSpace(projectDir) != "" && strings.TrimSpace(projectDir) != ".") {
			scope = models.ScopeProject
		} else {
			scope = models.ScopeGlobal
		}
	}
	if scope != models.ScopeGlobal && scope != models.ScopeProject {
		_, _ = fmt.Fprintf(f.err, "error: invalid scope %q (must be global or project)\n", scope)
		return 2
	}
	if scope == models.ScopeProject && strings.TrimSpace(projectDir) == "" {
		_, _ = fmt.Fprintln(f.err, "error: --project-dir (or global --project) is required for project scope")
		return 2
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	env := harness.DefaultEnv()
	instProjectPath := ""
	if scope == models.ScopeProject {
		instProjectPath = projectDir
	}

	if apply {
		p, gerr := st.GetPluginBySlug(ctx, slug)
		if gerr != nil {
			_, _ = fmt.Fprintf(f.err, "error: plugin %q: %v\n", slug, gerr)
			return 1
		}
		if p.ValidationStatus != models.StatusPass && p.ValidationStatus != models.StatusWarn {
			_, _ = fmt.Fprintf(f.err, "error: plugin %q blocked from deployment (status=%s, risk=%d)\n", p.Slug, p.ValidationStatus, p.RiskScore)
			return 1
		}
		res, ierr := plugins.InstallPlugin(env, *p, scope, projectDir)
		if ierr != nil {
			_, _ = fmt.Fprintf(f.err, "error deploying plugin %q: %v\n", p.Slug, ierr)
			return 1
		}
		itemHash := p.SHA256
		if itemHash == "" {
			itemHash = models.ComputePluginSHA256(*p)
		}
		_ = st.RecordInstallation(ctx, &models.Installation{
			ItemType:      "plugin",
			ItemSlug:      p.Slug,
			HarnessID:     "antigravity",
			Scope:         scope,
			ProjectPath:   instProjectPath,
			TargetPath:    res.TargetPath,
			InstalledHash: itemHash,
		})
		_ = st.AppendAudit(ctx, "plugin_apply", p.Slug, fmt.Sprintf("scope=%s target=%s", scope, res.TargetPath))
		if opts.JSON {
			return writeJSONOut(f.out, res)
		}
		f.printApplyResults([]models.ApplyResult{res})
		return 0
	}

	normSlug := models.NormalizeSlug(slug)
	res, rerr := plugins.RemovePlugin(env, normSlug, scope, projectDir)
	if rerr != nil {
		_, _ = fmt.Fprintf(f.err, "error removing plugin %q: %v\n", normSlug, rerr)
		return 1
	}
	_ = st.DeleteInstallation(ctx, "plugin", normSlug, "antigravity", scope, instProjectPath)
	_ = st.AppendAudit(ctx, "plugin_remove", normSlug, fmt.Sprintf("scope=%s action=%s", scope, res.Action))
	if opts.JSON {
		return writeJSONOut(f.out, res)
	}
	f.printApplyResults([]models.ApplyResult{res})
	return 0
}

func runPluginDelete(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("plugin delete", f.err)
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: plugin delete <slug>")
		return 2
	}
	slug := fs.Arg(0)

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.DeletePlugin(ctx, slug); err != nil {
		_, _ = fmt.Fprintf(f.err, "error deleting plugin %q: %v\n", slug, err)
		return 1
	}
	norm := models.NormalizeSlug(slug)
	_ = st.AppendAudit(ctx, "plugin_delete", norm, "")
	if opts.JSON {
		return writeJSONOut(f.out, map[string]any{"deleted": true, "slug": norm})
	}
	_, _ = fmt.Fprintf(f.out, "Deleted plugin %q from catalogue.\n", norm)
	return 0
}
