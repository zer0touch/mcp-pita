// Package skillimport provides safe, zero-arbitrary-execution parsing, fetching,
// discovery, and dual security validation for external GitHub, skills.sh,
// raw markdown, and npm skill sources.
package skillimport

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
)

// Source kind constants matching models.SkillImportResult.SourceKind.
const (
	KindGitHub     = "github"
	KindNPXSkills  = "npx_skills"
	KindNPMPackage = "npm_package"
	KindRawURL     = "raw_url"
)

// ParsedSource represents a safely parsed external skill source specification.
type ParsedSource struct {
	Kind        string `json:"kind"`
	Raw         string `json:"raw"`
	ResolvedURL string `json:"resolved_url"`
	Owner       string `json:"owner,omitempty"`
	Repo        string `json:"repo,omitempty"`
	Ref         string `json:"ref,omitempty"`
	Subpath     string `json:"subpath,omitempty"`
	Package     string `json:"package,omitempty"`
	Version     string `json:"version,omitempty"`
	SkillFilter string `json:"skill_filter,omitempty"`
}

var (
	reGitHubOwner = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9_-]*[A-Za-z0-9])?$`)
	reGitHubRepo  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	reNPMIdent    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	reNPMVersion  = regexp.MustCompile(`^[A-Za-z0-9^~*][A-Za-z0-9._+-]*$`)
)

// ParseSource parses and validates an external skill source (GitHub URL/shorthand,
// raw SKILL.md URL, skills.sh URL, npx/pnpx/bunx skills add command, or npm package)
// without executing any shell or package-manager commands.
func ParseSource(raw string) (ParsedSource, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ParsedSource{}, errors.New("skill source cannot be empty")
	}

	if err := rejectShellMetacharacters(raw); err != nil {
		return ParsedSource{}, err
	}

	tokens, err := splitCommandTokens(trimmed)
	if err != nil {
		return ParsedSource{}, fmt.Errorf("invalid skill source syntax: %w", err)
	}
	if len(tokens) == 0 {
		return ParsedSource{}, errors.New("skill source cannot be empty")
	}

	for _, tok := range tokens {
		if tok == "&" || (strings.ContainsRune(tok, '&') && !isHTTPURL(tok)) {
			return ParsedSource{}, fmt.Errorf("skill source contains disallowed shell character '&' in %q", tok)
		}
	}

	cmd := strings.ToLower(tokens[0])
	if cmd == "npx" || cmd == "pnpx" || cmd == "bunx" {
		return parseNPXCommand(raw, tokens[1:])
	}

	if len(tokens) > 1 {
		return ParsedSource{}, fmt.Errorf("unexpected extra tokens in skill source %q", raw)
	}

	return parseDirectSource(raw, tokens[0])
}

func rejectShellMetacharacters(raw string) error {
	if strings.ContainsRune(raw, '\x00') {
		return errors.New("skill source contains disallowed null byte")
	}
	for _, seq := range []string{"\n", "\r", ";", "&&", "||", "|", "`", "$(", ">", "<"} {
		if strings.Contains(raw, seq) {
			return fmt.Errorf("skill source contains disallowed shell metacharacter %q", seq)
		}
	}
	return nil
}

// splitCommandTokens tokenizes a command string with quote and backslash awareness.
func splitCommandTokens(s string) ([]string, error) {
	var tokens []string
	var cur strings.Builder

	inToken := false
	inSingle := false
	inDouble := false

	for i := 0; i < len(s); {
		c := s[i]

		if inSingle {
			if c == '\'' {
				inSingle = false
				i++
				continue
			}
			cur.WriteByte(c)
			inToken = true
			i++
			continue
		}

		if inDouble {
			if c == '"' {
				inDouble = false
				i++
				continue
			}
			if c == '\\' {
				if i+1 >= len(s) {
					return nil, errors.New("unterminated escape sequence in double-quoted string")
				}
				next := s[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' {
					cur.WriteByte(next)
					inToken = true
					i += 2
					continue
				}
			}
			cur.WriteByte(c)
			inToken = true
			i++
			continue
		}

		switch {
		case c == '\'':
			inSingle = true
			inToken = true
			i++
		case c == '"':
			inDouble = true
			inToken = true
			i++
		case c == '\\':
			if i+1 >= len(s) {
				return nil, errors.New("trailing backslash in skill source")
			}
			next := s[i+1]
			// Preserve backslashes in non-escape positions (e.g. Windows paths) so later validation rejects them cleanly.
			if next == ' ' || next == '\t' || next == '"' || next == '\'' || next == '\\' {
				cur.WriteByte(next)
				inToken = true
				i += 2
			} else {
				cur.WriteByte(c)
				inToken = true
				i++
			}
		case unicode.IsSpace(rune(c)):
			if inToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inToken = false
			}
			i++
		default:
			cur.WriteByte(c)
			inToken = true
			i++
		}
	}

	if inSingle {
		return nil, errors.New("unclosed single quote")
	}
	if inDouble {
		return nil, errors.New("unclosed double quote")
	}
	if inToken {
		tokens = append(tokens, cur.String())
	}

	return tokens, nil
}

func parseNPXCommand(raw string, args []string) (ParsedSource, error) {
	idx := 0
	for idx < len(args) && (args[idx] == "-y" || args[idx] == "--yes") {
		idx++
	}
	if idx >= len(args) {
		return ParsedSource{}, errors.New("missing package or 'skills add <source>' in npx command")
	}

	if args[idx] == "skills" {
		idx++
		if idx >= len(args) || args[idx] != "add" {
			return ParsedSource{}, errors.New("unsupported npx skills invocation: expected 'skills add <source>'")
		}
		idx++
		return parseNPXSkillsAdd(raw, args[idx:])
	}

	pkgTok := args[idx]
	if strings.HasPrefix(pkgTok, "-") {
		return ParsedSource{}, fmt.Errorf("unexpected flag %q before npm package name", pkgTok)
	}
	return parseNPMPackageSpec(raw, pkgTok)
}

func parseNPXSkillsAdd(raw string, args []string) (ParsedSource, error) {
	var (
		innerRaw    string
		skillFilter string
	)

	for i := 0; i < len(args); i++ {
		tok := args[i]
		switch {
		case tok == "-y" || tok == "--yes" || tok == "-g" || tok == "--global" || tok == "--all" || tok == "--copy":
			continue
		case tok == "--skill" || tok == "-s":
			if i+1 >= len(args) {
				return ParsedSource{}, fmt.Errorf("missing skill name after %s", tok)
			}
			i++
			val := strings.TrimSpace(args[i])
			if val == "" {
				return ParsedSource{}, errors.New("skill filter cannot be empty")
			}
			skillFilter = val
		case strings.HasPrefix(tok, "--skill="):
			val := strings.TrimSpace(strings.TrimPrefix(tok, "--skill="))
			if val == "" {
				return ParsedSource{}, errors.New("skill filter cannot be empty")
			}
			skillFilter = val
		case strings.HasPrefix(tok, "-s="):
			val := strings.TrimSpace(strings.TrimPrefix(tok, "-s="))
			if val == "" {
				return ParsedSource{}, errors.New("skill filter cannot be empty")
			}
			skillFilter = val
		case tok == "--agent" || tok == "-a":
			if i+1 >= len(args) {
				return ParsedSource{}, fmt.Errorf("missing agent name after %s", tok)
			}
			i++
			if strings.TrimSpace(args[i]) == "" {
				return ParsedSource{}, errors.New("agent name cannot be empty")
			}
		case strings.HasPrefix(tok, "--agent="):
			if strings.TrimSpace(strings.TrimPrefix(tok, "--agent=")) == "" {
				return ParsedSource{}, errors.New("agent name cannot be empty")
			}
		case strings.HasPrefix(tok, "-a="):
			if strings.TrimSpace(strings.TrimPrefix(tok, "-a=")) == "" {
				return ParsedSource{}, errors.New("agent name cannot be empty")
			}
		case strings.HasPrefix(tok, "-"):
			return ParsedSource{}, fmt.Errorf("unsupported flag %q in npx skills add command", tok)
		default:
			if innerRaw != "" {
				return ParsedSource{}, fmt.Errorf("unexpected extra argument %q in npx skills add command", tok)
			}
			innerRaw = tok
		}
	}

	if innerRaw == "" {
		return ParsedSource{}, errors.New("missing skill source in npx skills add command")
	}

	inner, err := parseDirectSource(innerRaw, innerRaw)
	if err != nil {
		return ParsedSource{}, err
	}

	inner.Kind = KindNPXSkills
	inner.Raw = raw
	if skillFilter != "" {
		inner.SkillFilter = skillFilter
	}
	return inner, nil
}

func parseDirectSource(raw, target string) (ParsedSource, error) {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return ParsedSource{}, errors.New("skill source cannot be empty")
	}

	if len(trimmed) >= 4 && strings.EqualFold(trimmed[:4], "npm:") {
		return parseNPMPackageSpec(raw, trimmed[4:])
	}

	if strings.HasPrefix(trimmed, "git@github.com:") {
		return parseGitHubSSH(raw, strings.TrimPrefix(trimmed, "git@github.com:"))
	}

	if strings.HasPrefix(strings.ToLower(trimmed), "ssh://git@github.com/") {
		return parseGitHubSSH(raw, trimmed[len("ssh://git@github.com/"):])
	}

	if strings.Contains(trimmed, "://") {
		return parseSourceURL(raw, trimmed)
	}

	return parseGitHubShorthand(raw, trimmed)
}

func parseGitHubSSH(raw, pathPart string) (ParsedSource, error) {
	cleaned := strings.Trim(strings.TrimSpace(pathPart), "/")
	if cleaned == "" || strings.ContainsAny(cleaned, "\\?# \t") || strings.Contains(cleaned, "..") {
		return ParsedSource{}, fmt.Errorf("invalid GitHub SSH repository %q", raw)
	}
	segs := strings.Split(cleaned, "/")
	if len(segs) != 2 {
		return ParsedSource{}, fmt.Errorf("invalid GitHub SSH repository %q: expected git@github.com:<owner>/<repo>", raw)
	}
	owner := segs[0]
	repo := strings.TrimSuffix(segs[1], ".git")
	if err := validateGitHubOwnerRepo(owner, repo); err != nil {
		return ParsedSource{}, err
	}
	return ParsedSource{
		Kind:        KindGitHub,
		Raw:         raw,
		ResolvedURL: fmt.Sprintf("https://github.com/%s/%s", owner, repo),
		Owner:       owner,
		Repo:        repo,
	}, nil
}

func parseSourceURL(raw, rawURL string) (ParsedSource, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ParsedSource{}, fmt.Errorf("invalid skill source URL %q: %w", rawURL, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ParsedSource{}, fmt.Errorf("unsupported URL scheme %q: only http and https are allowed", u.Scheme)
	}
	if u.User != nil {
		return ParsedSource{}, errors.New("URLs containing embedded user credentials are not allowed")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return ParsedSource{}, fmt.Errorf("invalid URL %q: missing host", rawURL)
	}

	segs, err := splitCleanURLSegments(u.Path)
	if err != nil {
		return ParsedSource{}, err
	}

	switch host {
	case "skills.sh", "www.skills.sh":
		if len(segs) < 2 || len(segs) > 3 {
			return ParsedSource{}, fmt.Errorf("invalid skills.sh URL %q: expected https://skills.sh/<owner>/<repo>[/<skill>]", rawURL)
		}
		owner := segs[0]
		repo := strings.TrimSuffix(segs[1], ".git")
		if err := validateGitHubOwnerRepo(owner, repo); err != nil {
			return ParsedSource{}, err
		}
		var skillFilter string
		if len(segs) == 3 {
			skillFilter = segs[2]
		}
		return ParsedSource{
			Kind:        KindNPXSkills,
			Raw:         raw,
			ResolvedURL: fmt.Sprintf("https://github.com/%s/%s", owner, repo),
			Owner:       owner,
			Repo:        repo,
			SkillFilter: skillFilter,
		}, nil

	case "github.com", "www.github.com":
		if len(segs) < 2 {
			return ParsedSource{}, fmt.Errorf("invalid GitHub URL %q: expected https://github.com/<owner>/<repo>", rawURL)
		}
		owner := segs[0]
		if len(segs) == 2 {
			repo := strings.TrimSuffix(segs[1], ".git")
			if err := validateGitHubOwnerRepo(owner, repo); err != nil {
				return ParsedSource{}, err
			}
			return ParsedSource{
				Kind:        KindGitHub,
				Raw:         raw,
				ResolvedURL: fmt.Sprintf("https://github.com/%s/%s", owner, repo),
				Owner:       owner,
				Repo:        repo,
			}, nil
		}

		repo := segs[1]
		if err := validateGitHubOwnerRepo(owner, repo); err != nil {
			return ParsedSource{}, err
		}

		action := segs[2]
		switch action {
		case "tree":
			if len(segs) < 4 {
				return ParsedSource{}, fmt.Errorf("invalid GitHub tree URL %q: missing ref", rawURL)
			}
			ref := segs[3]
			if err := validateGitRef(ref); err != nil {
				return ParsedSource{}, err
			}
			subpath := strings.Join(segs[4:], "/")
			resolved := fmt.Sprintf("https://github.com/%s/%s/tree/%s", owner, repo, ref)
			if subpath != "" {
				resolved += "/" + subpath
			}
			return ParsedSource{
				Kind:        KindGitHub,
				Raw:         raw,
				ResolvedURL: resolved,
				Owner:       owner,
				Repo:        repo,
				Ref:         ref,
				Subpath:     subpath,
			}, nil

		case "blob":
			if len(segs) < 5 {
				return ParsedSource{}, fmt.Errorf("invalid GitHub blob URL %q: missing ref or file path", rawURL)
			}
			ref := segs[3]
			if err := validateGitRef(ref); err != nil {
				return ParsedSource{}, err
			}
			filePath := strings.Join(segs[4:], "/")
			if strings.HasSuffix(strings.ToLower(filePath), ".md") {
				resolved := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", owner, repo, ref, filePath)
				return ParsedSource{
					Kind:        KindRawURL,
					Raw:         raw,
					ResolvedURL: resolved,
					Owner:       owner,
					Repo:        repo,
					Ref:         ref,
					Subpath:     filePath,
				}, nil
			}
			subDir := path.Dir(filePath)
			if subDir == "." {
				subDir = ""
			}
			resolved := fmt.Sprintf("https://github.com/%s/%s/tree/%s", owner, repo, ref)
			if subDir != "" {
				resolved += "/" + subDir
			}
			return ParsedSource{
				Kind:        KindGitHub,
				Raw:         raw,
				ResolvedURL: resolved,
				Owner:       owner,
				Repo:        repo,
				Ref:         ref,
				Subpath:     subDir,
			}, nil

		default:
			return ParsedSource{}, fmt.Errorf("unsupported GitHub URL path %q", u.Path)
		}

	case "raw.githubusercontent.com":
		if len(segs) < 4 {
			return ParsedSource{}, fmt.Errorf("invalid raw GitHub URL %q: expected /<owner>/<repo>/<ref>/<path>", rawURL)
		}
		owner, repo, ref := segs[0], segs[1], segs[2]
		if err := validateGitHubOwnerRepo(owner, repo); err != nil {
			return ParsedSource{}, err
		}
		if err := validateGitRef(ref); err != nil {
			return ParsedSource{}, err
		}
		filePath := strings.Join(segs[3:], "/")
		return ParsedSource{
			Kind:        KindRawURL,
			Raw:         raw,
			ResolvedURL: fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", owner, repo, ref, filePath),
			Owner:       owner,
			Repo:        repo,
			Ref:         ref,
			Subpath:     filePath,
		}, nil

	default:
		if strings.HasSuffix(strings.ToLower(u.Path), ".md") {
			return ParsedSource{
				Kind:        KindRawURL,
				Raw:         raw,
				ResolvedURL: u.String(),
			}, nil
		}
		return ParsedSource{}, fmt.Errorf("unsupported skill source host %q", u.Host)
	}
}

func parseGitHubShorthand(raw, target string) (ParsedSource, error) {
	if strings.HasPrefix(target, ".") || strings.HasPrefix(target, "/") || strings.HasPrefix(target, "\\") || strings.HasPrefix(target, "~") || strings.HasPrefix(target, "@") {
		return ParsedSource{}, fmt.Errorf("invalid GitHub shorthand %q: local paths and scoped packages are not valid owner/repo shorthands", target)
	}
	if len(target) >= 2 && isASCIIAlpha(target[0]) && target[1] == ':' {
		return ParsedSource{}, fmt.Errorf("invalid GitHub shorthand %q: Windows drive paths are not allowed", target)
	}
	if strings.ContainsAny(target, "\\:?#@") {
		return ParsedSource{}, fmt.Errorf("invalid GitHub shorthand %q", target)
	}
	for _, r := range target {
		if unicode.IsSpace(r) {
			return ParsedSource{}, fmt.Errorf("invalid GitHub shorthand %q: whitespace is not allowed", target)
		}
	}

	segs := strings.Split(target, "/")
	if len(segs) < 2 {
		return ParsedSource{}, fmt.Errorf("invalid skill source %q: expected owner/repo, GitHub URL, skills.sh URL, npx command, or npm:<package>", target)
	}
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			return ParsedSource{}, fmt.Errorf("invalid GitHub shorthand %q: invalid path segment %q", target, seg)
		}
	}

	owner := segs[0]
	repo := strings.TrimSuffix(segs[1], ".git")
	if err := validateGitHubOwnerRepo(owner, repo); err != nil {
		return ParsedSource{}, err
	}

	subpath := ""
	if len(segs) > 2 {
		subpath = strings.Join(segs[2:], "/")
	}

	return ParsedSource{
		Kind:        KindGitHub,
		Raw:         raw,
		ResolvedURL: fmt.Sprintf("https://github.com/%s/%s", owner, repo),
		Owner:       owner,
		Repo:        repo,
		Subpath:     subpath,
	}, nil
}

func parseNPMPackageSpec(raw, spec string) (ParsedSource, error) {
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" {
		return ParsedSource{}, errors.New("npm package name cannot be empty")
	}
	if strings.Contains(trimmed, "..") {
		return ParsedSource{}, fmt.Errorf("invalid npm package %q: '..' is not allowed", spec)
	}
	if strings.ContainsAny(trimmed, "\\?#;:") {
		return ParsedSource{}, fmt.Errorf("invalid npm package %q: disallowed characters", spec)
	}
	for _, r := range trimmed {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return ParsedSource{}, fmt.Errorf("invalid npm package %q: whitespace or control characters are not allowed", spec)
		}
	}

	var (
		pkg     string
		version string
	)

	if strings.HasPrefix(trimmed, "@") {
		rest := trimmed[1:]
		slashIdx := strings.IndexByte(rest, '/')
		if slashIdx <= 0 {
			return ParsedSource{}, fmt.Errorf("invalid scoped npm package %q: expected @scope/name", spec)
		}
		scope := rest[:slashIdx]
		afterSlash := rest[slashIdx+1:]
		if afterSlash == "" || strings.ContainsRune(afterSlash, '/') {
			return ParsedSource{}, fmt.Errorf("invalid scoped npm package %q", spec)
		}
		name, ver, err := splitNPMNameVersion(afterSlash, spec)
		if err != nil {
			return ParsedSource{}, err
		}
		if !reNPMIdent.MatchString(scope) || !reNPMIdent.MatchString(name) {
			return ParsedSource{}, fmt.Errorf("invalid scoped npm package %q", spec)
		}
		pkg = "@" + scope + "/" + name
		version = ver
	} else {
		if strings.ContainsRune(trimmed, '/') {
			return ParsedSource{}, fmt.Errorf("invalid unscoped npm package %q: unexpected '/'", spec)
		}
		name, ver, err := splitNPMNameVersion(trimmed, spec)
		if err != nil {
			return ParsedSource{}, err
		}
		if !reNPMIdent.MatchString(name) {
			return ParsedSource{}, fmt.Errorf("invalid npm package %q", spec)
		}
		pkg = name
		version = ver
	}

	if version != "" && !reNPMVersion.MatchString(version) {
		return ParsedSource{}, fmt.Errorf("invalid npm package version %q in %q", version, spec)
	}

	return ParsedSource{
		Kind:        KindNPMPackage,
		Raw:         raw,
		ResolvedURL: "https://registry.npmjs.org/" + url.PathEscape(pkg),
		Package:     pkg,
		Version:     version,
	}, nil
}

func splitNPMNameVersion(s, fullSpec string) (name, version string, err error) {
	atIdx := strings.IndexByte(s, '@')
	if atIdx < 0 {
		return s, "", nil
	}
	if atIdx == 0 {
		return "", "", fmt.Errorf("invalid npm package %q", fullSpec)
	}
	rest := s[atIdx+1:]
	if rest == "" || strings.ContainsRune(rest, '@') {
		return "", "", fmt.Errorf("invalid npm package version in %q", fullSpec)
	}
	return s[:atIdx], rest, nil
}

func splitCleanURLSegments(rawPath string) ([]string, error) {
	if strings.ContainsRune(rawPath, '\\') || strings.ContainsRune(rawPath, '\x00') {
		return nil, fmt.Errorf("invalid URL path %q", rawPath)
	}
	trimmed := strings.Trim(rawPath, "/")
	if trimmed == "" {
		return nil, nil
	}
	parts := strings.Split(trimmed, "/")
	for _, seg := range parts {
		if seg == "" || seg == "." || seg == ".." {
			return nil, fmt.Errorf("invalid URL path segment %q in %q", seg, rawPath)
		}
	}
	return parts, nil
}

func validateGitHubOwnerRepo(owner, repo string) error {
	if !reGitHubOwner.MatchString(owner) || strings.Contains(owner, "..") {
		return fmt.Errorf("invalid GitHub owner %q", owner)
	}
	if !reGitHubRepo.MatchString(repo) || repo == "." || repo == ".." || strings.Contains(repo, "..") {
		return fmt.Errorf("invalid GitHub repository %q", repo)
	}
	return nil
}

func validateGitRef(ref string) error {
	if ref == "" || ref == "." || ref == ".." || strings.Contains(ref, "..") || strings.HasPrefix(ref, "-") {
		return fmt.Errorf("invalid git ref %q", ref)
	}
	return nil
}

func isHTTPURL(s string) bool {
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
