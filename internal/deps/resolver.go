// Package deps provides cross-platform MCP dependency mapping, host environment detection,
// dynamic package-manager command resolution, and safe execution across macOS, Linux, and Windows.
package deps

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/zer0touch/mcp-pita/internal/models"
)

const (
	defaultVersionTimeout = 2 * time.Second
	defaultInstallTimeout = 3 * time.Minute
	maxOutputBytes        = 8192
)

// InstallOptions controls how missing dependencies for an MCP server are checked or installed.
type InstallOptions struct {
	DryRun          bool
	Names           []string
	IncludeOptional bool
	Timeout         time.Duration
}

// Runner detects host package managers, checks dependency availability, and executes install plans.
type Runner struct {
	GOOS       string
	GOARCH     string
	Shell      string
	ElevatedFn func() bool
	LookPathFn func(file string) (string, error)
	ExecFn     func(ctx context.Context, name string, args ...string) ([]byte, error)
}

// NewDefaultRunner returns a Runner configured for the current runtime host.
func NewDefaultRunner() *Runner {
	return &Runner{
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
		ElevatedFn: isElevated,
		LookPathFn: exec.LookPath,
		ExecFn: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			cmd := exec.CommandContext(ctx, name, args...)
			var buf bytes.Buffer
			cmd.Stdout = &buf
			cmd.Stderr = &buf
			err := cmd.Run()
			return buf.Bytes(), err
		},
	}
}

func (r *Runner) goos() string {
	if strings.TrimSpace(r.GOOS) != "" {
		return strings.ToLower(strings.TrimSpace(r.GOOS))
	}
	return runtime.GOOS
}

func (r *Runner) goarch() string {
	if strings.TrimSpace(r.GOARCH) != "" {
		return strings.ToLower(strings.TrimSpace(r.GOARCH))
	}
	return runtime.GOARCH
}

func (r *Runner) lookPath(cmd string) (string, error) {
	if r.LookPathFn != nil {
		return r.LookPathFn(cmd)
	}
	return exec.LookPath(cmd)
}

func (r *Runner) execCmd(ctx context.Context, name string, args ...string) ([]byte, error) {
	if r.ExecFn != nil {
		return r.ExecFn(ctx, name, args...)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.Bytes(), err
}

func (r *Runner) elevated() bool {
	if r.ElevatedFn != nil {
		return r.ElevatedFn()
	}
	return isElevated()
}

func (r *Runner) detectShell(osName string) string {
	if strings.TrimSpace(r.Shell) != "" {
		return strings.TrimSpace(r.Shell)
	}
	if osName == "windows" {
		if _, err := r.lookPath("pwsh"); err == nil {
			return "pwsh"
		}
		if _, err := r.lookPath("powershell"); err == nil {
			return "powershell"
		}
		if com := strings.TrimSpace(os.Getenv("ComSpec")); com != "" {
			return filepath.Base(com)
		}
		return "cmd.exe"
	}
	if sh := strings.TrimSpace(os.Getenv("SHELL")); sh != "" {
		return filepath.Base(sh)
	}
	return "sh"
}

type managerDef struct {
	id      string
	name    string
	kind    string
	command string
	altCmd  string
}

func systemManagerDefsForOS(osName string) []managerDef {
	switch osName {
	case "darwin":
		return []managerDef{
			{id: "brew", name: "Homebrew", kind: "system", command: "brew"},
			{id: "port", name: "MacPorts", kind: "system", command: "port"},
		}
	case "windows":
		return []managerDef{
			{id: "winget", name: "Windows Package Manager (winget)", kind: "system", command: "winget"},
			{id: "scoop", name: "Scoop", kind: "system", command: "scoop"},
			{id: "choco", name: "Chocolatey", kind: "system", command: "choco"},
		}
	default:
		return []managerDef{
			{id: "apt", name: "APT", kind: "system", command: "apt-get", altCmd: "apt"},
			{id: "dnf", name: "DNF", kind: "system", command: "dnf"},
			{id: "yum", name: "YUM", kind: "system", command: "yum"},
			{id: "pacman", name: "Pacman", kind: "system", command: "pacman"},
			{id: "zypper", name: "Zypper", kind: "system", command: "zypper"},
			{id: "apk", name: "APK (Alpine)", kind: "system", command: "apk"},
			{id: "brew", name: "Linuxbrew", kind: "system", command: "brew"},
			{id: "nix", name: "Nix", kind: "system", command: "nix-env"},
		}
	}
}

func ecosystemManagerDefs() []managerDef {
	return []managerDef{
		{id: "npm", name: "npm", kind: "ecosystem", command: "npm"},
		{id: "pnpm", name: "pnpm", kind: "ecosystem", command: "pnpm"},
		{id: "bun", name: "Bun", kind: "ecosystem", command: "bun"},
		{id: "uv", name: "uv", kind: "ecosystem", command: "uv"},
		{id: "pipx", name: "pipx", kind: "ecosystem", command: "pipx"},
		{id: "pip", name: "pip", kind: "ecosystem", command: "pip3", altCmd: "pip"},
		{id: "go", name: "Go Toolchain", kind: "ecosystem", command: "go"},
		{id: "cargo", name: "Cargo", kind: "ecosystem", command: "cargo"},
	}
}

// DetectEnvironment inspects the current host OS, architecture, privilege level, and installed package managers.
func (r *Runner) DetectEnvironment() models.HostEnvironmentInfo {
	osName := r.goos()
	info := models.HostEnvironmentInfo{
		OS:       osName,
		Arch:     r.goarch(),
		Shell:    r.detectShell(osName),
		Elevated: r.elevated(),
	}

	probe := func(def managerDef) models.PackageManagerInfo {
		pm := models.PackageManagerInfo{
			ID:      def.id,
			Name:    def.name,
			Kind:    def.kind,
			Command: def.command,
		}
		if p, err := r.lookPath(def.command); err == nil {
			pm.Path = p
			pm.Available = true
		} else if def.altCmd != "" {
			if p2, err2 := r.lookPath(def.altCmd); err2 == nil {
				pm.Command = def.altCmd
				pm.Path = p2
				pm.Available = true
			}
		}
		return pm
	}

	for _, def := range systemManagerDefsForOS(osName) {
		pm := probe(def)
		if pm.Available && info.PrimaryManager == "" {
			pm.Primary = true
			info.PrimaryManager = pm.ID
		}
		info.SystemManagers = append(info.SystemManagers, pm)
	}

	for _, def := range ecosystemManagerDefs() {
		pm := probe(def)
		if pm.Available && info.PrimaryManager == "" {
			info.PrimaryManager = pm.ID
		}
		info.EcosystemManagers = append(info.EcosystemManagers, pm)
	}

	return info
}

// ResolveInstallPlan computes a concrete, non-shell-interpolated package install step for dep
// given the detected host environment, or returns a clear diagnostic reason when none is available.
func (r *Runner) ResolveInstallPlan(env models.HostEnvironmentInfo, dep models.MCPDependency) (*models.DependencyInstallStep, string) {
	dep = applyKnownDefaults(dep)

	if strings.TrimSpace(dep.Name) != "" && !IsSafePackageToken(dep.Name) {
		return nil, fmt.Sprintf("unsafe dependency name %q rejected", dep.Name)
	}
	if strings.TrimSpace(dep.Package) != "" && !IsSafePackageToken(dep.Package) {
		return nil, fmt.Sprintf("unsafe package identifier %q rejected", dep.Package)
	}
	for mgrID, pkg := range dep.Packages {
		trimmedPkg := strings.TrimSpace(pkg)
		if trimmedPkg == "" {
			continue
		}
		rawPkg := trimmedPkg
		if mgrID == "brew" && strings.HasPrefix(trimmedPkg, "cask:") {
			rawPkg = strings.TrimPrefix(trimmedPkg, "cask:")
		}
		if !isSafeManagerPackage(mgrID, rawPkg) {
			return nil, fmt.Sprintf("unsafe package mapping %s=%q rejected", mgrID, pkg)
		}
	}

	availSys := make([]models.PackageManagerInfo, 0, len(env.SystemManagers))
	availEco := make([]models.PackageManagerInfo, 0, len(env.EcosystemManagers))
	byID := make(map[string]models.PackageManagerInfo)
	for _, m := range env.SystemManagers {
		if m.Available {
			availSys = append(availSys, m)
			byID[m.ID] = m
		}
	}
	for _, m := range env.EcosystemManagers {
		if m.Available {
			availEco = append(availEco, m)
			byID[m.ID] = m
		}
	}

	normKey := NormalizeDependencyKey(dep.Name)
	known := KnownPackages[normKey]
	kind := strings.ToLower(strings.TrimSpace(dep.Kind))

	tryManager := func(mgr models.PackageManagerInfo, pkg string) (*models.DependencyInstallStep, bool) {
		pkg = strings.TrimSpace(pkg)
		if pkg == "" {
			return nil, false
		}
		// Allow "cask:<pkg>" notation on brew without rejecting the colon.
		rawPkg := pkg
		if mgr.ID == "brew" && strings.HasPrefix(pkg, "cask:") {
			rawPkg = strings.TrimPrefix(pkg, "cask:")
		}
		if !isSafeManagerPackage(mgr.ID, rawPkg) {
			return nil, false
		}
		step := buildInstallStep(env, mgr, pkg)
		return step, step != nil
	}

	// 1. Ecosystem-specific dependency kinds prefer matching language managers first.
	if isEcosystemKind(kind) {
		for _, candidateMgrID := range ecosystemFallbackChain(kind) {
			if mgr, ok := byID[candidateMgrID]; ok {
				for _, pkgCandidate := range []string{
					dep.Packages[candidateMgrID],
					dep.Package,
					known[candidateMgrID],
					dep.Name,
				} {
					if step, ok := tryManager(mgr, pkgCandidate); ok {
						return step, ""
					}
				}
			}
		}
	}

	// 2. Explicit Packages map matched in OS system priority, then ecosystem priority.
	if len(dep.Packages) > 0 {
		for _, mgr := range availSys {
			if pkg, ok := dep.Packages[mgr.ID]; ok {
				if step, valid := tryManager(mgr, pkg); valid {
					return step, ""
				}
			}
		}
		// Optional OS-level fallback key ("darwin", "linux", "windows")
		if osPkg, ok := dep.Packages[env.OS]; ok && len(availSys) > 0 {
			if step, valid := tryManager(availSys[0], osPkg); valid {
				return step, ""
			}
		}
		for _, mgr := range availEco {
			if pkg, ok := dep.Packages[mgr.ID]; ok {
				if step, valid := tryManager(mgr, pkg); valid {
					return step, ""
				}
			}
		}
	}

	// 3. Built-in cross-platform KnownPackages catalog matched against installed managers.
	if len(known) > 0 {
		for _, mgr := range availSys {
			if pkg, ok := known[mgr.ID]; ok {
				if step, valid := tryManager(mgr, pkg); valid {
					return step, ""
				}
			}
		}
		for _, mgr := range availEco {
			if pkg, ok := known[mgr.ID]; ok {
				if step, valid := tryManager(mgr, pkg); valid {
					return step, ""
				}
			}
		}
	}

	// 4. Generic fallback to host's primary system manager for binary/system dependencies.
	if !isEcosystemKind(kind) && len(availSys) > 0 {
		pkg := strings.TrimSpace(dep.Package)
		if pkg == "" {
			pkg = dep.Name
		}
		if step, valid := tryManager(availSys[0], pkg); valid {
			return step, ""
		}
	}

	if dep.InstallHint != "" {
		return nil, dep.InstallHint
	}
	if len(availSys) == 0 && len(availEco) == 0 {
		return nil, fmt.Sprintf("no supported package manager detected on %s/%s; install %q manually", env.OS, env.Arch, dep.Name)
	}
	return nil, fmt.Sprintf("no compatible package manager found on %s for %q (kind=%s)", env.OS, dep.Name, kind)
}

func isEcosystemKind(kind string) bool {
	switch kind {
	case "npm", "pnpm", "bun", "uv", "pip", "pipx", "go", "cargo":
		return true
	default:
		return false
	}
}

func ecosystemFallbackChain(kind string) []string {
	switch kind {
	case "npm":
		return []string{"npm", "pnpm", "bun"}
	case "pnpm":
		return []string{"pnpm", "npm", "bun"}
	case "bun":
		return []string{"bun", "npm"}
	case "uv":
		return []string{"uv", "pipx", "pip"}
	case "pip":
		return []string{"pipx", "pip", "uv"}
	case "pipx":
		return []string{"pipx", "uv", "pip"}
	case "go":
		return []string{"go"}
	case "cargo":
		return []string{"cargo"}
	default:
		return nil
	}
}

func isSafeManagerPackage(mgrID, pkg string) bool {
	if !IsSafePackageToken(pkg) {
		return false
	}
	// Extra guard: package tokens outside brew cask/tap, npm scope, or Go import paths should be clean tokens.
	switch mgrID {
	case "go":
		return !strings.HasPrefix(pkg, "/")
	default:
		return true
	}
}

func buildInstallStep(env models.HostEnvironmentInfo, mgr models.PackageManagerInfo, pkg string) *models.DependencyInstallStep {
	cmdName := mgr.Command
	if cmdName == "" {
		cmdName = mgr.ID
	}

	var args []string
	needsSudo := false
	pkgOut := pkg

	switch mgr.ID {
	case "brew":
		if strings.HasPrefix(pkg, "cask:") {
			pkgOut = strings.TrimPrefix(pkg, "cask:")
			args = []string{"install", "--cask", pkgOut}
		} else {
			args = []string{"install", pkgOut}
		}
	case "port":
		args = []string{"install", pkgOut}
		needsSudo = !env.Elevated
	case "apt":
		cmdName = "apt-get"
		args = []string{"install", "-y", pkgOut}
		needsSudo = !env.Elevated
	case "dnf":
		args = []string{"install", "-y", pkgOut}
		needsSudo = !env.Elevated
	case "yum":
		args = []string{"install", "-y", pkgOut}
		needsSudo = !env.Elevated
	case "pacman":
		args = []string{"-S", "--noconfirm", pkgOut}
		needsSudo = !env.Elevated
	case "zypper":
		args = []string{"--non-interactive", "install", pkgOut}
		needsSudo = !env.Elevated
	case "apk":
		args = []string{"add", "--no-cache", pkgOut}
		needsSudo = !env.Elevated
	case "nix":
		cmdName = "nix-env"
		args = []string{"-iA", "nixpkgs." + pkgOut}
	case "winget":
		args = []string{"install", "--id", pkgOut, "--exact", "--accept-package-agreements", "--accept-source-agreements"}
	case "choco":
		args = []string{"install", pkgOut, "-y"}
	case "scoop":
		args = []string{"install", pkgOut}
	case "npm":
		args = []string{"install", "-g", pkgOut}
	case "pnpm":
		args = []string{"add", "-g", pkgOut}
	case "bun":
		args = []string{"add", "-g", pkgOut}
	case "uv":
		args = []string{"tool", "install", pkgOut}
	case "pipx":
		args = []string{"install", pkgOut}
	case "pip":
		args = []string{"install", "--user", pkgOut}
	case "go":
		target := pkgOut
		if !strings.Contains(target, "@") {
			target += "@latest"
		}
		pkgOut = target
		args = []string{"install", target}
	case "cargo":
		args = []string{"install", pkgOut}
	default:
		return nil
	}

	displayParts := append([]string{cmdName}, args...)
	if needsSudo {
		displayParts = append([]string{"sudo"}, displayParts...)
	}

	return &models.DependencyInstallStep{
		Manager:    mgr.ID,
		Package:    pkgOut,
		Command:    cmdName,
		Args:       args,
		DisplayCmd: strings.Join(displayParts, " "),
		NeedsSudo:  needsSudo,
	}
}

// CheckMCP inspects explicit and inferred dependencies for mcp on the current host and builds install plans.
func (r *Runner) CheckMCP(ctx context.Context, mcp models.MCPServer) models.DependencyCheckReport {
	if ctx == nil {
		ctx = context.Background()
	}
	env := r.DetectEnvironment()
	resolved := ResolveDependencies(mcp)

	report := models.DependencyCheckReport{
		MCPSlug:      mcp.Slug,
		MCPName:      mcp.Name,
		Environment:  env,
		Dependencies: make([]DependencyCheckItemAlias, 0, len(resolved)),
		AllSatisfied: true,
		CheckedAt:    time.Now().UTC(),
	}

	for _, spec := range resolved {
		item := r.checkSingleDependency(ctx, env, spec)
		if !item.Satisfied && !item.Dependency.Optional {
			report.AllSatisfied = false
			report.MissingCount++
		}
		report.Dependencies = append(report.Dependencies, item)
	}

	return report
}

type DependencyCheckItemAlias = models.DependencyCheckItem

func (r *Runner) checkSingleDependency(ctx context.Context, env models.HostEnvironmentInfo, spec ResolvedDepSpec) models.DependencyCheckItem {
	dep := spec.Dependency
	item := models.DependencyCheckItem{
		Dependency: dep,
		Inferred:   spec.Inferred,
	}

	cmdToProbe := strings.TrimSpace(dep.CheckCmd)
	if cmdToProbe == "" {
		cmdToProbe = strings.TrimSpace(dep.Name)
	}

	if cmdToProbe != "" && !strings.ContainsAny(cmdToProbe, " \t\n\r") {
		if path, err := r.probeExecutable(env.OS, cmdToProbe); err == nil {
			item.Satisfied = true
			item.FoundPath = path
			if isSafeVersionArg(dep.VersionArg) {
				verCtx, cancel := context.WithTimeout(ctx, defaultVersionTimeout)
				out, verErr := r.execCmd(verCtx, path, dep.VersionArg)
				cancel()
				if verErr == nil {
					item.Version = firstNonEmptyLine(string(out))
				}
			}
			return item
		}
	}

	// Ecosystem packages (e.g. npm/pip/uv tools) without a standalone binary on PATH may be checked via manager.
	if r.checkEcosystemPackageInstalled(ctx, env, dep) {
		item.Satisfied = true
		return item
	}

	plan, errMsg := r.ResolveInstallPlan(env, dep)
	item.InstallPlan = plan
	if plan == nil {
		item.Error = errMsg
	} else {
		item.Error = fmt.Sprintf("%q not found on PATH", cmdToProbe)
	}
	return item
}

func (r *Runner) probeExecutable(osName, name string) (string, error) {
	if path, err := r.lookPath(name); err == nil {
		return path, nil
	}
	if osName == "windows" {
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".exe") && !strings.HasSuffix(lower, ".cmd") && !strings.HasSuffix(lower, ".bat") {
			for _, ext := range []string{".exe", ".cmd", ".bat"} {
				if p, err := r.lookPath(name + ext); err == nil {
					return p, nil
				}
			}
		}
	}
	return "", errors.New("executable not found")
}

func (r *Runner) checkEcosystemPackageInstalled(ctx context.Context, env models.HostEnvironmentInfo, dep models.MCPDependency) bool {
	kind := strings.ToLower(strings.TrimSpace(dep.Kind))
	if !isEcosystemKind(kind) {
		return false
	}
	pkg := strings.TrimSpace(dep.Package)
	if p, ok := dep.Packages[kind]; ok && strings.TrimSpace(p) != "" {
		pkg = strings.TrimSpace(p)
	}
	if pkg == "" || !IsSafePackageToken(pkg) {
		return false
	}

	avail := make(map[string]models.PackageManagerInfo)
	for _, m := range env.EcosystemManagers {
		if m.Available {
			avail[m.ID] = m
		}
	}
	mgr, ok := avail[kind]
	if !ok {
		return false
	}

	checkCtx, cancel := context.WithTimeout(ctx, defaultVersionTimeout)
	defer cancel()

	var err error
	switch kind {
	case "pip":
		_, err = r.execCmd(checkCtx, mgr.Command, "show", pkg)
	case "npm":
		_, err = r.execCmd(checkCtx, mgr.Command, "list", "-g", "--depth=0", pkg)
	default:
		return false
	}
	return err == nil
}

// InstallMCP resolves and optionally executes missing dependency installation steps for an MCP server,
// then re-checks the host to verify readiness.
func (r *Runner) InstallMCP(ctx context.Context, mcp models.MCPServer, opts InstallOptions) models.DependencyInstallReport {
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultInstallTimeout
	}

	preCheck := r.CheckMCP(ctx, mcp)
	report := models.DependencyInstallReport{
		MCPSlug:     mcp.Slug,
		DryRun:      opts.DryRun,
		Environment: preCheck.Environment,
		Results:     make([]models.DependencyInstallItemResult, 0, len(preCheck.Dependencies)),
		ExecutedAt:  time.Now().UTC(),
	}

	nameFilter := make(map[string]bool, len(opts.Names))
	for _, n := range opts.Names {
		if norm := NormalizeDependencyKey(n); norm != "" {
			nameFilter[norm] = true
		}
	}

	for _, item := range preCheck.Dependencies {
		normName := NormalizeDependencyKey(item.Dependency.Name)
		if len(nameFilter) > 0 && !nameFilter[normName] && !nameFilter[strings.ToLower(strings.TrimSpace(item.Dependency.Name))] {
			report.Results = append(report.Results, models.DependencyInstallItemResult{
				Name:   item.Dependency.Name,
				Status: "skipped",
			})
			continue
		}
		if item.Satisfied {
			report.Results = append(report.Results, models.DependencyInstallItemResult{
				Name:   item.Dependency.Name,
				Status: "already_installed",
			})
			continue
		}
		if item.Dependency.Optional && !opts.IncludeOptional && len(nameFilter) == 0 {
			report.Results = append(report.Results, models.DependencyInstallItemResult{
				Name:   item.Dependency.Name,
				Status: "skipped",
			})
			continue
		}
		if item.InstallPlan == nil {
			errMsg := item.Error
			if errMsg == "" {
				errMsg = "no install plan resolved for this host"
			}
			report.Results = append(report.Results, models.DependencyInstallItemResult{
				Name:   item.Dependency.Name,
				Status: "failed",
				Error:  errMsg,
			})
			report.Errors = append(report.Errors, fmt.Sprintf("%s: %s", item.Dependency.Name, errMsg))
			continue
		}

		if opts.DryRun {
			report.Results = append(report.Results, models.DependencyInstallItemResult{
				Name:   item.Dependency.Name,
				Status: "planned",
				Plan:   item.InstallPlan,
			})
			continue
		}

		stepCtx, cancel := context.WithTimeout(ctx, timeout)
		started := time.Now()
		execCmdName := item.InstallPlan.Command
		execArgs := append([]string(nil), item.InstallPlan.Args...)
		if item.InstallPlan.NeedsSudo {
			execCmdName = "sudo"
			execArgs = append([]string{"-n", item.InstallPlan.Command}, execArgs...)
		}
		rawOut, runErr := r.execCmd(stepCtx, execCmdName, execArgs...)
		cancel()
		elapsed := time.Since(started).Milliseconds()

		outStr := truncateOutput(string(rawOut), maxOutputBytes)
		if runErr != nil {
			errMsg := fmt.Sprintf("command %q failed: %v", item.InstallPlan.DisplayCmd, runErr)
			if item.InstallPlan.NeedsSudo && outStr == "" {
				errMsg += " (sudo requires elevated privileges or passwordless sudo; run the displayed command manually in an administrator/sudo terminal)"
			}
			report.Results = append(report.Results, models.DependencyInstallItemResult{
				Name:       item.Dependency.Name,
				Status:     "failed",
				Plan:       item.InstallPlan,
				Output:     outStr,
				Error:      errMsg,
				DurationMs: elapsed,
			})
			report.Errors = append(report.Errors, errMsg)
			continue
		}

		report.Results = append(report.Results, models.DependencyInstallItemResult{
			Name:       item.Dependency.Name,
			Status:     "installed",
			Plan:       item.InstallPlan,
			Output:     outStr,
			DurationMs: elapsed,
		})
	}

	if opts.DryRun {
		report.PostCheck = preCheck
	} else {
		report.PostCheck = r.CheckMCP(ctx, mcp)
	}
	report.AllSatisfied = report.PostCheck.AllSatisfied
	return report
}

func isSafeVersionArg(v string) bool {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" || len(trimmed) > 32 {
		return false
	}
	bare := strings.TrimPrefix(trimmed, "--")
	bare = strings.TrimPrefix(bare, "-")
	return IsSafePackageToken(bare)
}

func firstNonEmptyLine(s string) string {
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			if len(trimmed) > 120 {
				return trimmed[:120]
			}
			return trimmed
		}
	}
	return ""
}

func truncateOutput(s string, maxBytes int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxBytes {
		return s
	}
	return s[:maxBytes] + "\n... [truncated]"
}
