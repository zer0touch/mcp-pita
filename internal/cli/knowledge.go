package cli

import (
	"context"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/agentscan"
	"github.com/zer0touch/mcp-pita/internal/embeddings"
	"github.com/zer0touch/mcp-pita/internal/harness"
	"github.com/zer0touch/mcp-pita/internal/models"
	"github.com/zer0touch/mcp-pita/internal/terminal"
	"github.com/zer0touch/mcp-pita/internal/validator"
)

// =========================================================================
// `role` Subcommands
// =========================================================================

func runRoleCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	if len(args) == 0 {
		printCommandHelp(f.err, "role")
		return 2
	}
	sub := strings.ToLower(args[0])
	switch sub {
	case "add":
		return runRoleAdd(ctx, opts, args[1:], f)
	case "list":
		return runRoleList(ctx, opts, args[1:], f)
	case "show":
		return runRoleShow(ctx, opts, args[1:], f)
	case "remove":
		return runRoleRemove(ctx, opts, args[1:], f)
	default:
		_, _ = fmt.Fprintf(f.err, "unknown role subcommand %q\n", args[0])
		printCommandHelp(f.err, "role")
		return 2
	}
}

func runRoleAdd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("role add", f.err)
	var (
		name           string
		desc           string
		descLong       string
		prompt         string
		promptLong     string
		capabilities   csvSliceFlag
		skills         csvSliceFlag
		mcps           csvSliceFlag
		defaultHarness string
		tags           csvSliceFlag
		shareable      = true
		noShare        bool
	)
	fs.StringVar(&name, "name", "", "Role display name")
	fs.StringVar(&desc, "desc", "", "Role description")
	fs.StringVar(&descLong, "description", "", "Role description")
	fs.StringVar(&prompt, "prompt", "", "Role system prompt")
	fs.StringVar(&promptLong, "system-prompt", "", "Role system prompt")
	fs.Var(&capabilities, "capability", "Capability (repeatable or comma-separated)")
	fs.Var(&skills, "skill", "Recommended skill slug (repeatable or comma-separated)")
	fs.Var(&mcps, "mcp", "Recommended MCP slug (repeatable or comma-separated)")
	fs.StringVar(&defaultHarness, "harness", "", "Default harness ID")
	fs.Var(&tags, "tag", "Tag (repeatable or comma-separated)")
	fs.BoolVar(&shareable, "shareable", true, "Shareable with network peers")
	fs.BoolVar(&noShare, "no-share", false, "Mark private")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: role add <slug> [flags]")
		return 2
	}

	slug := models.NormalizeSlug(fs.Arg(0))
	if slug == "" {
		_, _ = fmt.Fprintf(f.err, "error: invalid role slug %q\n", fs.Arg(0))
		return 2
	}
	if strings.TrimSpace(name) == "" {
		name = fs.Arg(0)
	}
	if desc == "" {
		desc = descLong
	}
	if prompt == "" {
		prompt = promptLong
	}
	if noShare {
		shareable = false
	}

	emb, err := buildEmbedder(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", err)
		return 1
	}

	role := models.Role{
		Slug:              slug,
		Name:              strings.TrimSpace(name),
		Description:       strings.TrimSpace(desc),
		SystemPrompt:      prompt,
		Capabilities:      []string(capabilities),
		RecommendedSkills: []string(skills),
		RecommendedMCPs:   []string(mcps),
		DefaultHarness:    strings.TrimSpace(defaultHarness),
		Tags:              []string(tags),
		Source:            "cli",
		Shareable:         shareable,
	}

	vec, err := emb.Embed(ctx, embeddings.TextForRole(role))
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error embedding role %q: %v\n", role.Slug, err)
		return 1
	}
	role.Embedding = vec
	role.EmbeddingModel = emb.Model()

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.UpsertRole(ctx, &role); err != nil {
		_, _ = fmt.Fprintf(f.err, "error saving role %q: %v\n", role.Slug, err)
		return 1
	}
	_ = st.AppendAudit(ctx, "role_add", role.Slug, fmt.Sprintf("harness=%s shareable=%t", role.DefaultHarness, role.Shareable))

	if opts.JSON {
		return writeJSONOut(f.out, role)
	}
	_, _ = fmt.Fprintf(f.out, "Added role %q (harness=%q, shareable=%t)\n", role.Slug, role.DefaultHarness, role.Shareable)
	return 0
}

func runRoleList(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("role list", f.err)
	var (
		query     string
		tag       string
		shareable bool
	)
	fs.StringVar(&query, "query", "", "Substring search")
	fs.StringVar(&tag, "tag", "", "Filter by tag")
	fs.BoolVar(&shareable, "shareable", false, "Only shareable roles")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	roles, err := st.ListRoles(ctx, models.RoleFilter{
		Query:         query,
		Tag:           tag,
		ShareableOnly: shareable,
	})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error listing roles: %v\n", err)
		return 1
	}
	if roles == nil {
		roles = []models.Role{}
	}
	if opts.JSON {
		return writeJSONOut(f.out, roles)
	}
	f.printRoleList(roles)
	return 0
}

func runRoleShow(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("role show", f.err)
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: role show <slug>")
		return 2
	}
	slug := fs.Arg(0)

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	role, err := st.GetRoleBySlug(ctx, slug)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error: role %q: %v\n", slug, err)
		return 1
	}
	if opts.JSON {
		return writeJSONOut(f.out, role)
	}
	rels, _ := st.ListRelations(ctx, "role", role.Slug)
	f.printRoleDetail(role, rels)
	return 0
}

func runRoleRemove(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("role remove", f.err)
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: role remove <slug>")
		return 2
	}
	slug := fs.Arg(0)

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.DeleteRole(ctx, slug); err != nil {
		_, _ = fmt.Fprintf(f.err, "error removing role %q: %v\n", slug, err)
		return 1
	}
	normSlug := models.NormalizeSlug(slug)
	_ = st.AppendAudit(ctx, "role_delete", normSlug, "")
	if opts.JSON {
		return writeJSONOut(f.out, map[string]any{"deleted": true, "slug": normSlug})
	}
	_, _ = fmt.Fprintf(f.out, "Removed role %q from catalogue.\n", normSlug)
	return 0
}

// =========================================================================
// `memory` Subcommands
// =========================================================================

func runMemoryCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	if len(args) == 0 {
		printCommandHelp(f.err, "memory")
		return 2
	}
	sub := strings.ToLower(args[0])
	switch sub {
	case "add":
		return runMemoryAdd(ctx, opts, args[1:], f)
	case "search":
		return runMemorySearch(ctx, opts, args[1:], f)
	case "list":
		return runMemoryList(ctx, opts, args[1:], f)
	case "show":
		return runMemoryShow(ctx, opts, args[1:], f)
	case "link":
		return runMemoryLink(ctx, opts, args[1:], f)
	case "remove":
		return runMemoryRemove(ctx, opts, args[1:], f)
	default:
		_, _ = fmt.Fprintf(f.err, "unknown memory subcommand %q\n", args[0])
		printCommandHelp(f.err, "memory")
		return 2
	}
}

func runMemoryAdd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("memory add", f.err)
	var (
		slugFlag    string
		titleFlag   string
		contentFlag string
		filePath    string
		summaryFlag string
		kindFlag    string
		scopeFlag   string
		projectFlag string
		roleFlag    string
		agentFlag   string
		tags        csvSliceFlag
		importance  = 0.8
		confidence  = 1.0
		shareable   bool
		noShare     bool
		expiresFlag string
	)
	if opts.ProjectSet {
		projectFlag = opts.ProjectDir
	}
	fs.StringVar(&slugFlag, "slug", "", "Memory slug")
	fs.StringVar(&titleFlag, "title", "", "Memory title")
	fs.StringVar(&contentFlag, "content", "", "Memory content")
	fs.StringVar(&filePath, "file", "", "Read memory content from file")
	fs.StringVar(&summaryFlag, "summary", "", "Concise memory summary")
	fs.StringVar(&kindFlag, "kind", string(models.MemoryContext), "Memory kind (fact|decision|preference|architecture|convention|gotcha|context|session)")
	fs.StringVar(&scopeFlag, "scope", "", "Memory scope (global|project|role|session)")
	fs.StringVar(&projectFlag, "project", projectFlag, "Project path")
	fs.StringVar(&roleFlag, "role", "", "Associated role slug")
	fs.StringVar(&agentFlag, "agent", "", "Originating agent identifier")
	fs.Var(&tags, "tag", "Tag (repeatable or comma-separated)")
	fs.Float64Var(&importance, "importance", 0.8, "Importance weight in [0, 1]")
	fs.Float64Var(&confidence, "confidence", 1.0, "Confidence score in [0, 1]")
	fs.BoolVar(&shareable, "shareable", false, "Shareable with network peers")
	fs.BoolVar(&noShare, "no-share", false, "Mark private")
	fs.StringVar(&expiresFlag, "expires", "", "Expiration time (RFC3339)")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	posArg := strings.TrimSpace(strings.Join(fs.Args(), " "))
	title := strings.TrimSpace(titleFlag)
	if title == "" {
		title = posArg
	}
	slugSrc := strings.TrimSpace(slugFlag)
	if slugSrc == "" {
		slugSrc = posArg
	}
	if slugSrc == "" {
		slugSrc = title
	}
	slug := models.NormalizeSlug(slugSrc)
	if slug == "" {
		_, _ = fmt.Fprintln(f.err, "error: <slug-or-title> (or --slug / --title) is required")
		return 2
	}
	if title == "" {
		title = slug
	}
	if noShare {
		shareable = false
	}

	if contentFlag != "" && filePath != "" {
		_, _ = fmt.Fprintln(f.err, "error: specify either --content or --file, not both")
		return 2
	}
	content := contentFlag
	source := "cli"
	if filePath != "" {
		raw, err := os.ReadFile(filePath)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error reading memory file %q: %v\n", filePath, err)
			return 1
		}
		content = string(raw)
		source = filePath
	}
	if strings.TrimSpace(content) == "" {
		_, _ = fmt.Fprintln(f.err, "error: either --content or --file is required")
		return 2
	}

	kind := models.MemoryKind(strings.ToLower(strings.TrimSpace(kindFlag)))
	if kind != "" && !isValidMemoryKind(kind) {
		_, _ = fmt.Fprintf(f.err, "error: invalid memory kind %q\n", kindFlag)
		return 2
	}
	if kind == "" {
		kind = models.MemoryContext
	}

	scope := models.MemoryScope(strings.ToLower(strings.TrimSpace(scopeFlag)))
	if scope != "" && !isValidMemoryScope(scope) {
		_, _ = fmt.Fprintf(f.err, "error: invalid memory scope %q\n", scopeFlag)
		return 2
	}

	var expiresAt *time.Time
	if strings.TrimSpace(expiresFlag) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(expiresFlag))
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error: invalid --expires timestamp %q (expected RFC3339): %v\n", expiresFlag, err)
			return 2
		}
		utc := t.UTC()
		expiresAt = &utc
	}

	emb, err := buildEmbedder(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", err)
		return 1
	}

	mem := models.Memory{
		Slug:        slug,
		Title:       title,
		Content:     strings.TrimSpace(content),
		Summary:     strings.TrimSpace(summaryFlag),
		Kind:        kind,
		Scope:       scope,
		ProjectPath: strings.TrimSpace(projectFlag),
		RoleSlug:    models.NormalizeSlug(roleFlag),
		AgentID:     strings.TrimSpace(agentFlag),
		Tags:        []string(tags),
		Importance:  clampUnit(importance),
		Confidence:  clampUnit(confidence),
		Source:      source,
		Shareable:   shareable,
		ExpiresAt:   expiresAt,
	}

	vec, err := emb.Embed(ctx, embeddings.TextForMemory(mem))
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error embedding memory %q: %v\n", mem.Slug, err)
		return 1
	}
	mem.Embedding = vec
	mem.EmbeddingModel = emb.Model()

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.UpsertMemory(ctx, &mem); err != nil {
		_, _ = fmt.Fprintf(f.err, "error saving memory %q: %v\n", mem.Slug, err)
		return 1
	}
	_ = st.AppendAudit(ctx, "memory_add", mem.Slug, fmt.Sprintf("kind=%s scope=%s", mem.Kind, mem.Scope))

	if opts.JSON {
		return writeJSONOut(f.out, mem)
	}
	_, _ = fmt.Fprintf(f.out, "Stored memory %q (kind=%s, scope=%s, importance=%.2f, shareable=%t)\n",
		mem.Slug, mem.Kind, mem.Scope, mem.Importance, mem.Shareable)
	return 0
}

func runMemorySearch(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("memory search", f.err)
	var (
		kindFlag    string
		scopeFlag   string
		projectFlag string
		roleFlag    string
		tagFlag     string
		limit       = 10
	)
	if opts.ProjectSet {
		projectFlag = opts.ProjectDir
	}
	fs.StringVar(&kindFlag, "kind", "", "Filter by kind")
	fs.StringVar(&scopeFlag, "scope", "", "Filter by scope")
	fs.StringVar(&projectFlag, "project", projectFlag, "Filter by project path")
	fs.StringVar(&roleFlag, "role", "", "Filter by role slug")
	fs.StringVar(&tagFlag, "tag", "", "Filter by tag")
	fs.IntVar(&limit, "limit", 10, "Maximum results")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	kind := models.MemoryKind(strings.ToLower(strings.TrimSpace(kindFlag)))
	if kind != "" && !isValidMemoryKind(kind) {
		_, _ = fmt.Fprintf(f.err, "error: invalid memory kind %q\n", kindFlag)
		return 2
	}
	scope := models.MemoryScope(strings.ToLower(strings.TrimSpace(scopeFlag)))
	if scope != "" && !isValidMemoryScope(scope) {
		_, _ = fmt.Fprintf(f.err, "error: invalid memory scope %q\n", scopeFlag)
		return 2
	}
	if limit <= 0 {
		limit = 10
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

	filter := models.MemoryFilter{
		Kind:        kind,
		Scope:       scope,
		ProjectPath: strings.TrimSpace(projectFlag),
		RoleSlug:    models.NormalizeSlug(roleFlag),
		Tag:         strings.TrimSpace(tagFlag),
	}

	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	var matched []models.Memory
	var hits []models.SemanticHit

	if query == "" {
		filter.Limit = limit
		matched, err = st.ListMemories(ctx, filter)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error searching memories: %v\n", err)
			return 1
		}
		hits = make([]models.SemanticHit, 0, len(matched))
		for _, mem := range matched {
			hits = append(hits, memoryToSemanticHit(mem, 1.0))
		}
	} else {
		filtered, listErr := st.ListMemories(ctx, filter)
		if listErr != nil {
			_, _ = fmt.Fprintf(f.err, "error listing memories: %v\n", listErr)
			return 1
		}
		if len(filtered) > 0 {
			bySlug := make(map[string]models.Memory, len(filtered))
			for _, mem := range filtered {
				bySlug[mem.Slug] = mem
			}
			searchLimit := limit
			if filter.Kind != "" || filter.Scope != "" || filter.ProjectPath != "" || filter.RoleSlug != "" || filter.Tag != "" {
				searchLimit = limit * 10
				if searchLimit < 200 {
					searchLimit = 200
				}
				if len(filtered)*4 > searchLimit {
					searchLimit = len(filtered) * 4
				}
			}

			vec, embErr := emb.Embed(ctx, query)
			if embErr != nil {
				_, _ = fmt.Fprintf(f.err, "error embedding query: %v\n", embErr)
				return 1
			}
			disc, searchErr := st.SemanticSearch(ctx, vec, query, []string{"memory"}, searchLimit)
			if searchErr != nil {
				_, _ = fmt.Fprintf(f.err, "error searching memories: %v\n", searchErr)
				return 1
			}
			matched = make([]models.Memory, 0, min(limit, len(filtered)))
			hits = make([]models.SemanticHit, 0, min(limit, len(filtered)))
			for _, hit := range disc.Memories {
				mem, ok := bySlug[hit.Slug]
				if !ok {
					continue
				}
				matched = append(matched, mem)
				hits = append(hits, hit)
				if len(matched) >= limit {
					break
				}
			}
		}
	}

	for i := range matched {
		if touchErr := st.TouchMemoryAccess(ctx, matched[i].Slug); touchErr != nil {
			_, _ = fmt.Fprintf(f.err, "error updating memory access count: %v\n", touchErr)
			return 1
		}
		matched[i].AccessCount++
		if i < len(hits) && hits[i].Metadata != nil {
			hits[i].Metadata["access_count"] = matched[i].AccessCount
		}
	}

	if matched == nil {
		matched = []models.Memory{}
	}
	if hits == nil {
		hits = []models.SemanticHit{}
	}

	if opts.JSON {
		return writeJSONOut(f.out, map[string]any{
			"query":    query,
			"memories": matched,
			"hits":     hits,
		})
	}
	f.printMemorySearchResults(matched, hits)
	return 0
}

func runMemoryList(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("memory list", f.err)
	var (
		kindFlag    string
		scopeFlag   string
		projectFlag string
		roleFlag    string
		tagFlag     string
		limit       = 50
	)
	if opts.ProjectSet {
		projectFlag = opts.ProjectDir
	}
	fs.StringVar(&kindFlag, "kind", "", "Filter by kind")
	fs.StringVar(&scopeFlag, "scope", "", "Filter by scope")
	fs.StringVar(&projectFlag, "project", projectFlag, "Filter by project path")
	fs.StringVar(&roleFlag, "role", "", "Filter by role slug")
	fs.StringVar(&tagFlag, "tag", "", "Filter by tag")
	fs.IntVar(&limit, "limit", 50, "Maximum results")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	kind := models.MemoryKind(strings.ToLower(strings.TrimSpace(kindFlag)))
	if kind != "" && !isValidMemoryKind(kind) {
		_, _ = fmt.Fprintf(f.err, "error: invalid memory kind %q\n", kindFlag)
		return 2
	}
	scope := models.MemoryScope(strings.ToLower(strings.TrimSpace(scopeFlag)))
	if scope != "" && !isValidMemoryScope(scope) {
		_, _ = fmt.Fprintf(f.err, "error: invalid memory scope %q\n", scopeFlag)
		return 2
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	memories, err := st.ListMemories(ctx, models.MemoryFilter{
		Kind:        kind,
		Scope:       scope,
		ProjectPath: strings.TrimSpace(projectFlag),
		RoleSlug:    models.NormalizeSlug(roleFlag),
		Tag:         strings.TrimSpace(tagFlag),
		Limit:       limit,
	})
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error listing memories: %v\n", err)
		return 1
	}
	if memories == nil {
		memories = []models.Memory{}
	}
	if opts.JSON {
		return writeJSONOut(f.out, memories)
	}
	f.printMemoryList(memories)
	return 0
}

func runMemoryShow(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("memory show", f.err)
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: memory show <slug>")
		return 2
	}
	slug := fs.Arg(0)

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	mem, err := st.GetMemoryBySlug(ctx, slug)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error: memory %q: %v\n", slug, err)
		return 1
	}
	if opts.JSON {
		return writeJSONOut(f.out, mem)
	}
	rels, _ := st.ListRelations(ctx, "memory", mem.Slug)
	f.printMemoryDetail(mem, rels)
	return 0
}

func runMemoryLink(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("memory link", f.err)
	var (
		weight = 1.0
		note   string
	)
	fs.Float64Var(&weight, "weight", 1.0, "Relation weight")
	fs.StringVar(&note, "note", "", "Optional note")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}

	pos := fs.Args()
	var fromType, fromSlug, relation, toType, toSlug string
	switch len(pos) {
	case 3:
		ft, fsSlug, ok1 := parseTypedSlug(pos[0])
		tt, tsSlug, ok2 := parseTypedSlug(pos[2])
		if !ok1 || !ok2 {
			_, _ = fmt.Fprintln(f.err, "error: expected <from-type>:<from-slug> <relation> <to-type>:<to-slug>")
			return 2
		}
		fromType, fromSlug = ft, fsSlug
		relation = pos[1]
		toType, toSlug = tt, tsSlug
	case 5:
		fromType, fromSlug, relation, toType, toSlug = pos[0], pos[1], pos[2], pos[3], pos[4]
	default:
		_, _ = fmt.Fprintln(f.err, "error: usage: memory link (<from-type>:<from-slug> <relation> <to-type>:<to-slug> | <from-type> <from-slug> <relation> <to-type> <to-slug>)")
		return 2
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	rel := models.MemoryRelation{
		FromType: fromType,
		FromSlug: fromSlug,
		Relation: relation,
		ToType:   toType,
		ToSlug:   toSlug,
		Weight:   weight,
		Note:     strings.TrimSpace(note),
	}
	if err := st.AddRelation(ctx, &rel); err != nil {
		_, _ = fmt.Fprintf(f.err, "error creating relation: %v\n", err)
		return 1
	}

	target := fmt.Sprintf("%s:%s->%s:%s", rel.FromType, rel.FromSlug, rel.ToType, rel.ToSlug)
	_ = st.AppendAudit(ctx, "memory_link", target, fmt.Sprintf("relation=%s weight=%.2f", rel.Relation, rel.Weight))

	if opts.JSON {
		return writeJSONOut(f.out, rel)
	}
	_, _ = fmt.Fprintf(f.out, "Linked %s:%s --[%s, weight=%.2f]--> %s:%s (id=%s)\n",
		rel.FromType, rel.FromSlug, rel.Relation, rel.Weight, rel.ToType, rel.ToSlug, rel.ID)
	return 0
}

func runMemoryRemove(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("memory remove", f.err)
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		_, _ = fmt.Fprintln(f.err, "error: <slug> is required: memory remove <slug>")
		return 2
	}
	slug := fs.Arg(0)

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.DeleteMemory(ctx, slug); err != nil {
		_, _ = fmt.Fprintf(f.err, "error removing memory %q: %v\n", slug, err)
		return 1
	}
	normSlug := models.NormalizeSlug(slug)
	_ = st.AppendAudit(ctx, "memory_delete", normSlug, "")
	if opts.JSON {
		return writeJSONOut(f.out, map[string]any{"deleted": true, "slug": normSlug})
	}
	_, _ = fmt.Fprintf(f.out, "Removed memory %q.\n", normSlug)
	return 0
}

// =========================================================================
// `discover`, `bootstrap`, and `scanner` Commands
// =========================================================================

func runDiscoverCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("discover", f.err)
	var (
		types     csvSliceFlag
		typesLong csvSliceFlag
		limit     = 8
	)
	fs.Var(&types, "type", "Item types to search (mcp,skill,plugin,role,memory)")
	fs.Var(&typesLong, "types", "Item types to search (mcp,skill,plugin,role,memory)")
	fs.IntVar(&limit, "limit", 8, "Maximum results per type")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		_, _ = fmt.Fprintln(f.err, "error: <query> is required: discover <query> [--type mcp,skill,plugin,role,memory] [--limit 8]")
		return 2
	}
	if limit <= 0 {
		limit = 8
	}
	combinedTypes := append([]string(nil), types...)
	combinedTypes = append(combinedTypes, typesLong...)

	emb, err := buildEmbedder(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", err)
		return 1
	}
	vec, err := emb.Embed(ctx, query)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error embedding query: %v\n", err)
		return 1
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	res, err := st.SemanticSearch(ctx, vec, query, combinedTypes, limit)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error running discovery: %v\n", err)
		return 1
	}
	res.Provider = emb.Provider()
	res.Model = emb.Model()

	if len(res.Skills) > 0 {
		safeSkills := make([]models.SemanticHit, 0, len(res.Skills))
		for _, hit := range res.Skills {
			if status, ok := hit.Metadata["validation_status"].(string); ok {
				if stVal := models.ValidationStatus(status); stVal != models.StatusPass && stVal != models.StatusWarn {
					continue
				}
			}
			safeSkills = append(safeSkills, hit)
		}
		res.Skills = safeSkills
	}
	if len(res.Plugins) > 0 {
		safePlugins := make([]models.SemanticHit, 0, len(res.Plugins))
		for _, hit := range res.Plugins {
			if status, ok := hit.Metadata["validation_status"].(string); ok {
				if stVal := models.ValidationStatus(status); stVal != models.StatusPass && stVal != models.StatusWarn {
					continue
				}
			}
			safePlugins = append(safePlugins, hit)
		}
		res.Plugins = safePlugins
	}

	if opts.JSON {
		return writeJSONOut(f.out, res)
	}
	f.printDiscoveryResult(res)
	return 0
}

func runBootstrapCmd(ctx context.Context, opts globalOptions, args []string, f *formatter) int {
	fs := newSubFlagSet("bootstrap", f.err)
	var (
		projectDir = opts.ProjectDir
		task       string
		roleSlug   string
		limit      = 10
	)
	fs.StringVar(&projectDir, "project", opts.ProjectDir, "Project directory")
	fs.StringVar(&task, "task", "", "Task description")
	fs.StringVar(&roleSlug, "role", "", "Target role slug")
	fs.IntVar(&limit, "limit", 10, "Maximum items per section")

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	projectDir = strings.TrimSpace(projectDir)
	if projectDir == "" {
		projectDir = "."
	}
	if limit <= 0 {
		limit = 10
	}

	emb, err := buildEmbedder(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error configuring embedder: %v\n", err)
		return 1
	}

	reg := harness.NewDefaultRegistry()
	detected := reg.DetectProject(projectDir)

	cleanTask := strings.TrimSpace(task)
	embedText := cleanTask
	if embedText == "" {
		embedText = strings.TrimSpace(projectDir + " " + roleSlug)
	}
	var queryVec []float32
	if embedText != "" {
		queryVec, err = emb.Embed(ctx, embedText)
		if err != nil {
			_, _ = fmt.Fprintf(f.err, "error embedding bootstrap query: %v\n", err)
			return 1
		}
	}

	st, err := openStore(opts)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error opening store: %v\n", err)
		return 1
	}
	defer st.Close()

	boot, err := st.BootstrapContext(ctx, projectDir, cleanTask, queryVec, roleSlug, detected, limit)
	if err != nil {
		_, _ = fmt.Fprintf(f.err, "error building bootstrap context: %v\n", err)
		return 1
	}
	for i := range boot.ValidatedMCPs {
		boot.ValidatedMCPs[i] = validator.RedactMCPForSharing(boot.ValidatedMCPs[i])
	}

	if opts.JSON {
		return writeJSONOut(f.out, boot)
	}
	f.printBootstrapContext(boot)
	return 0
}

func runScannerCmd(_ context.Context, opts globalOptions, args []string, f *formatter) int {
	if len(args) == 0 {
		printCommandHelp(f.err, "scanner")
		return 2
	}
	sub := strings.ToLower(args[0])
	if sub != "status" {
		_, _ = fmt.Fprintf(f.err, "unknown scanner subcommand %q\n", args[0])
		printCommandHelp(f.err, "scanner")
		return 2
	}

	fs := newSubFlagSet("scanner status", f.err)
	if err := fs.Parse(reorderFlags(args[1:])); err != nil {
		return 2
	}

	ghosttyVer := terminal.GhosttyVersion()
	agents := agentscan.DetectAgents()
	if agents == nil {
		agents = []agentscan.DetectedAgent{}
	}

	if opts.JSON {
		return writeJSONOut(f.out, map[string]any{
			"ghostty_version": ghosttyVer,
			"agents":          agents,
		})
	}
	f.printScannerStatus(ghosttyVer, agents)
	return 0
}

func parseTypedSlug(raw string) (string, string, bool) {
	t, s, ok := strings.Cut(strings.TrimSpace(raw), ":")
	if !ok {
		return "", "", false
	}
	t = strings.TrimSpace(t)
	s = strings.TrimSpace(s)
	if t == "" || s == "" {
		return "", "", false
	}
	return t, s, true
}

func isValidMemoryKind(kind models.MemoryKind) bool {
	switch kind {
	case models.MemoryFact,
		models.MemoryDecision,
		models.MemoryPreference,
		models.MemoryArchitecture,
		models.MemoryConvention,
		models.MemoryGotcha,
		models.MemoryContext,
		models.MemorySession:
		return true
	default:
		return false
	}
}

func isValidMemoryScope(scope models.MemoryScope) bool {
	switch scope {
	case models.MemoryScopeGlobal,
		models.MemoryScopeProject,
		models.MemoryScopeRole,
		models.MemoryScopeSession:
		return true
	default:
		return false
	}
}

func clampUnit(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func memoryToSemanticHit(m models.Memory, score float64) models.SemanticHit {
	desc := strings.TrimSpace(m.Summary)
	if desc == "" {
		desc = strings.TrimSpace(m.Content)
		if len(desc) > 200 {
			desc = strings.TrimSpace(desc[:200]) + "..."
		}
	}
	return models.SemanticHit{
		ItemType:    "memory",
		Slug:        m.Slug,
		Name:        m.Title,
		Description: desc,
		Score:       score,
		Tags:        m.Tags,
		Scope:       string(m.Scope),
		Kind:        string(m.Kind),
		Metadata: map[string]any{
			"project_path": m.ProjectPath,
			"role_slug":    m.RoleSlug,
			"importance":   m.Importance,
			"confidence":   m.Confidence,
			"access_count": m.AccessCount,
		},
	}
}
