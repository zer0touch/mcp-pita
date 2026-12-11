package deps

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zer0touch/mcp-pita/internal/models"
)

// KnownPackages maps normalized dependency identifiers to native package names across
// macOS (brew, port), Linux (apt, dnf, yum, pacman, zypper, apk, brew), Windows (winget, scoop, choco),
// and cross-platform ecosystem installers (npm, pnpm, bun, uv, pipx, pip, go, cargo).
var KnownPackages = map[string]map[string]string{
	"node": {
		"brew":   "node",
		"port":   "nodejs20",
		"apt":    "nodejs",
		"dnf":    "nodejs",
		"yum":    "nodejs",
		"pacman": "nodejs",
		"zypper": "nodejs",
		"apk":    "nodejs",
		"winget": "OpenJS.NodeJS.LTS",
		"scoop":  "nodejs-lts",
		"choco":  "nodejs-lts",
	},
	"npm": {
		"brew":   "node",
		"apt":    "npm",
		"dnf":    "npm",
		"pacman": "npm",
		"zypper": "npm",
		"apk":    "npm",
		"winget": "OpenJS.NodeJS.LTS",
		"scoop":  "nodejs-lts",
		"choco":  "nodejs-lts",
	},
	"pnpm": {
		"brew":   "pnpm",
		"npm":    "pnpm",
		"winget": "pnpm.pnpm",
		"scoop":  "pnpm",
		"choco":  "pnpm",
	},
	"bun": {
		"brew":   "oven-sh/bun/bun",
		"npm":    "bun",
		"winget": "Oven-sh.Bun",
		"scoop":  "bun",
	},
	"uv": {
		"brew":   "uv",
		"pacman": "uv",
		"apk":    "uv",
		"winget": "astral-sh.uv",
		"scoop":  "uv",
		"choco":  "uv",
		"pipx":   "uv",
		"pip":    "uv",
		"cargo":  "uv",
	},
	"python3": {
		"brew":   "python",
		"port":   "python312",
		"apt":    "python3",
		"dnf":    "python3",
		"yum":    "python3",
		"pacman": "python",
		"zypper": "python3",
		"apk":    "python3",
		"winget": "Python.Python.3.12",
		"scoop":  "python",
		"choco":  "python",
	},
	"pipx": {
		"brew":   "pipx",
		"apt":    "pipx",
		"dnf":    "pipx",
		"pacman": "python-pipx",
		"zypper": "python3-pipx",
		"scoop":  "pipx",
		"pip":    "pipx",
	},
	"deno": {
		"brew":   "deno",
		"pacman": "deno",
		"winget": "DenoLand.Deno",
		"scoop":  "deno",
		"choco":  "deno",
		"cargo":  "deno",
	},
	"go": {
		"brew":   "go",
		"port":   "go",
		"apt":    "golang-go",
		"dnf":    "golang",
		"yum":    "golang",
		"pacman": "go",
		"zypper": "go",
		"apk":    "go",
		"winget": "GoLang.Go",
		"scoop":  "go",
		"choco":  "golang",
	},
	"cargo": {
		"brew":   "rust",
		"apt":    "cargo",
		"dnf":    "cargo",
		"pacman": "rust",
		"zypper": "cargo",
		"apk":    "cargo",
		"winget": "Rustlang.Rustup",
		"scoop":  "rustup",
		"choco":  "rustup.install",
	},
	"docker": {
		"brew":   "docker",
		"apt":    "docker.io",
		"dnf":    "docker-cli",
		"pacman": "docker",
		"zypper": "docker",
		"apk":    "docker-cli",
		"winget": "Docker.DockerDesktop",
		"scoop":  "docker",
		"choco":  "docker-desktop",
	},
	"git": {
		"brew":   "git",
		"port":   "git",
		"apt":    "git",
		"dnf":    "git",
		"yum":    "git",
		"pacman": "git",
		"zypper": "git",
		"apk":    "git",
		"winget": "Git.Git",
		"scoop":  "git",
		"choco":  "git",
	},
	"gh": {
		"brew":   "gh",
		"apt":    "gh",
		"dnf":    "gh",
		"pacman": "github-cli",
		"zypper": "gh",
		"apk":    "github-cli",
		"winget": "GitHub.cli",
		"scoop":  "gh",
		"choco":  "gh",
	},
	"jq": {
		"brew":   "jq",
		"port":   "jq",
		"apt":    "jq",
		"dnf":    "jq",
		"yum":    "jq",
		"pacman": "jq",
		"zypper": "jq",
		"apk":    "jq",
		"winget": "jqlang.jq",
		"scoop":  "jq",
		"choco":  "jq",
	},
	"ripgrep": {
		"brew":   "ripgrep",
		"port":   "ripgrep",
		"apt":    "ripgrep",
		"dnf":    "ripgrep",
		"pacman": "ripgrep",
		"zypper": "ripgrep",
		"apk":    "ripgrep",
		"winget": "BurntSushi.ripgrep.MSVC",
		"scoop":  "ripgrep",
		"choco":  "ripgrep",
		"cargo":  "ripgrep",
	},
	"fd": {
		"brew":   "fd",
		"apt":    "fd-find",
		"dnf":    "fd-find",
		"pacman": "fd",
		"zypper": "fd",
		"apk":    "fd",
		"winget": "sharkdp.fd",
		"scoop":  "fd",
		"choco":  "fd",
		"cargo":  "fd-find",
	},
	"curl": {
		"brew":   "curl",
		"apt":    "curl",
		"dnf":    "curl",
		"yum":    "curl",
		"pacman": "curl",
		"zypper": "curl",
		"apk":    "curl",
		"winget": "cURL.cURL",
		"scoop":  "curl",
		"choco":  "curl",
	},
	"sqlite3": {
		"brew":   "sqlite",
		"apt":    "sqlite3",
		"dnf":    "sqlite",
		"yum":    "sqlite",
		"pacman": "sqlite",
		"zypper": "sqlite3",
		"apk":    "sqlite",
		"winget": "SQLite.SQLite",
		"scoop":  "sqlite",
		"choco":  "SQLite",
	},
	"ffmpeg": {
		"brew":   "ffmpeg",
		"apt":    "ffmpeg",
		"dnf":    "ffmpeg",
		"pacman": "ffmpeg",
		"zypper": "ffmpeg",
		"apk":    "ffmpeg",
		"winget": "Gyan.FFmpeg",
		"scoop":  "ffmpeg",
		"choco":  "ffmpeg",
	},
	"kubectl": {
		"brew":   "kubernetes-cli",
		"pacman": "kubectl",
		"apk":    "kubectl",
		"winget": "Kubernetes.kubectl",
		"scoop":  "kubectl",
		"choco":  "kubernetes-cli",
	},
	"helm": {
		"brew":   "helm",
		"pacman": "helm",
		"apk":    "helm",
		"winget": "Helm.Helm",
		"scoop":  "helm",
		"choco":  "kubernetes-helm",
	},
	"terraform": {
		"brew":   "terraform",
		"winget": "Hashicorp.Terraform",
		"scoop":  "terraform",
		"choco":  "terraform",
	},
	"aws": {
		"brew":   "awscli",
		"apt":    "awscli",
		"dnf":    "awscli2",
		"pacman": "aws-cli-v2",
		"winget": "Amazon.AWSCLI",
		"scoop":  "aws",
		"choco":  "awscli",
	},
	"gcloud": {
		"brew":   "cask:google-cloud-sdk",
		"winget": "Google.CloudSDK",
		"scoop":  "gcloud",
		"choco":  "gcloudsdk",
	},
	"az": {
		"brew":   "azure-cli",
		"apt":    "azure-cli",
		"dnf":    "azure-cli",
		"winget": "Microsoft.AzureCLI",
		"scoop":  "azure-cli",
		"choco":  "azure-cli",
	},
	"psql": {
		"brew":   "libpq",
		"apt":    "postgresql-client",
		"dnf":    "postgresql",
		"pacman": "postgresql",
		"zypper": "postgresql",
		"apk":    "postgresql-client",
		"winget": "PostgreSQL.PostgreSQL",
		"scoop":  "postgresql",
	},
	"redis-cli": {
		"brew":   "redis",
		"apt":    "redis-tools",
		"dnf":    "redis",
		"pacman": "redis",
		"apk":    "redis",
		"scoop":  "redis",
		"choco":  "redis-64",
	},
	"pandoc": {
		"brew":   "pandoc",
		"apt":    "pandoc",
		"dnf":    "pandoc",
		"pacman": "pandoc",
		"zypper": "pandoc",
		"winget": "JohnMacFarlane.Pandoc",
		"scoop":  "pandoc",
		"choco":  "pandoc",
	},
	"graphviz": {
		"brew":   "graphviz",
		"apt":    "graphviz",
		"dnf":    "graphviz",
		"pacman": "graphviz",
		"zypper": "graphviz",
		"apk":    "graphviz",
		"winget": "Graphviz.Graphviz",
		"scoop":  "graphviz",
		"choco":  "graphviz",
	},
	"cmake": {
		"brew":   "cmake",
		"apt":    "cmake",
		"dnf":    "cmake",
		"pacman": "cmake",
		"zypper": "cmake",
		"apk":    "cmake",
		"winget": "Kitware.CMake",
		"scoop":  "cmake",
		"choco":  "cmake",
	},
	"make": {
		"brew":   "make",
		"apt":    "make",
		"dnf":    "make",
		"pacman": "make",
		"zypper": "make",
		"apk":    "make",
		"winget": "GnuWin32.Make",
		"scoop":  "make",
		"choco":  "make",
	},
	"zig": {
		"brew":   "zig",
		"pacman": "zig",
		"apk":    "zig",
		"winget": "zig.zig",
		"scoop":  "zig",
		"choco":  "zig",
	},
	"ruby": {
		"brew":   "ruby",
		"apt":    "ruby",
		"dnf":    "ruby",
		"pacman": "ruby",
		"zypper": "ruby",
		"apk":    "ruby",
		"winget": "RubyInstallerTeam.RubyWithDevKit.3.3",
		"scoop":  "ruby",
		"choco":  "ruby",
	},
	"dotnet": {
		"brew":   "cask:dotnet-sdk",
		"apt":    "dotnet-sdk-8.0",
		"dnf":    "dotnet-sdk-8.0",
		"pacman": "dotnet-sdk",
		"winget": "Microsoft.DotNet.SDK.8",
		"scoop":  "dotnet-sdk",
		"choco":  "dotnet-sdk",
	},
	"java": {
		"brew":   "openjdk",
		"apt":    "default-jdk",
		"dnf":    "java-21-openjdk",
		"pacman": "jdk-openjdk",
		"zypper": "java-21-openjdk",
		"apk":    "openjdk21",
		"winget": "EclipseAdoptium.Temurin.21.JDK",
		"scoop":  "temurin21-jdk",
		"choco":  "Temurin21",
	},
}

var dependencyAliases = map[string]string{
	"nodejs":     "node",
	"python":     "python3",
	"rg":         "ripgrep",
	"sqlite":     "sqlite3",
	"postgres":   "psql",
	"postgresql": "psql",
	"golang":     "go",
	"rust":       "cargo",
	"rustup":     "cargo",
	"openjdk":    "java",
	"dot":        "graphviz",
}

type defaultDepSpec struct {
	name       string
	kind       string
	checkCmd   string
	versionArg string
}

var knownDefaultSpecs = map[string]defaultDepSpec{
	"node":      {name: "node", kind: "runtime", checkCmd: "node", versionArg: "-v"},
	"npm":       {name: "npm", kind: "runtime", checkCmd: "npm", versionArg: "-v"},
	"pnpm":      {name: "pnpm", kind: "runtime", checkCmd: "pnpm", versionArg: "--version"},
	"bun":       {name: "bun", kind: "runtime", checkCmd: "bun", versionArg: "--version"},
	"uv":        {name: "uv", kind: "runtime", checkCmd: "uv", versionArg: "--version"},
	"python3":   {name: "python3", kind: "runtime", checkCmd: "python3", versionArg: "--version"},
	"pipx":      {name: "pipx", kind: "runtime", checkCmd: "pipx", versionArg: "--version"},
	"deno":      {name: "deno", kind: "runtime", checkCmd: "deno", versionArg: "--version"},
	"go":        {name: "go", kind: "runtime", checkCmd: "go", versionArg: "version"},
	"cargo":     {name: "cargo", kind: "runtime", checkCmd: "cargo", versionArg: "--version"},
	"docker":    {name: "docker", kind: "binary", checkCmd: "docker", versionArg: "--version"},
	"git":       {name: "git", kind: "binary", checkCmd: "git", versionArg: "--version"},
	"gh":        {name: "gh", kind: "binary", checkCmd: "gh", versionArg: "--version"},
	"jq":        {name: "jq", kind: "binary", checkCmd: "jq", versionArg: "--version"},
	"ripgrep":   {name: "ripgrep", kind: "binary", checkCmd: "rg", versionArg: "--version"},
	"fd":        {name: "fd", kind: "binary", checkCmd: "fd", versionArg: "--version"},
	"curl":      {name: "curl", kind: "binary", checkCmd: "curl", versionArg: "--version"},
	"sqlite3":   {name: "sqlite3", kind: "binary", checkCmd: "sqlite3", versionArg: "--version"},
	"ffmpeg":    {name: "ffmpeg", kind: "binary", checkCmd: "ffmpeg", versionArg: "-version"},
	"kubectl":   {name: "kubectl", kind: "binary", checkCmd: "kubectl", versionArg: "version"},
	"helm":      {name: "helm", kind: "binary", checkCmd: "helm", versionArg: "version"},
	"terraform": {name: "terraform", kind: "binary", checkCmd: "terraform", versionArg: "version"},
	"aws":       {name: "aws", kind: "binary", checkCmd: "aws", versionArg: "--version"},
	"gcloud":    {name: "gcloud", kind: "binary", checkCmd: "gcloud", versionArg: "version"},
	"az":        {name: "az", kind: "binary", checkCmd: "az", versionArg: "version"},
	"psql":      {name: "psql", kind: "binary", checkCmd: "psql", versionArg: "--version"},
	"redis-cli": {name: "redis-cli", kind: "binary", checkCmd: "redis-cli", versionArg: "--version"},
	"pandoc":    {name: "pandoc", kind: "binary", checkCmd: "pandoc", versionArg: "--version"},
	"graphviz":  {name: "graphviz", kind: "binary", checkCmd: "dot", versionArg: "-V"},
	"cmake":     {name: "cmake", kind: "binary", checkCmd: "cmake", versionArg: "--version"},
	"make":      {name: "make", kind: "binary", checkCmd: "make", versionArg: "--version"},
	"zig":       {name: "zig", kind: "binary", checkCmd: "zig", versionArg: "version"},
	"ruby":      {name: "ruby", kind: "runtime", checkCmd: "ruby", versionArg: "-v"},
	"dotnet":    {name: "dotnet", kind: "runtime", checkCmd: "dotnet", versionArg: "--version"},
	"java":      {name: "java", kind: "runtime", checkCmd: "java", versionArg: "-version"},
}

// ResolvedDepSpec pairs an MCPDependency with whether it was auto-inferred from Command/Args.
type ResolvedDepSpec struct {
	Dependency models.MCPDependency
	Inferred   bool
}

var reUnsafeToken = regexp.MustCompile(`[;|&$\x60()<>\n\r\t\s'"]`)

// IsSafePackageToken reports whether token is a safe package/executable identifier without
// whitespace, leading flags, path traversal, or shell metacharacters.
func IsSafePackageToken(token string) bool {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" || len(trimmed) > 256 {
		return false
	}
	if strings.HasPrefix(trimmed, "-") {
		return false
	}
	if strings.ContainsRune(trimmed, '\x00') || strings.Contains(trimmed, "..") {
		return false
	}
	return !reUnsafeToken.MatchString(trimmed)
}

// NormalizeDependencyKey maps common aliases (e.g. nodejs -> node, rg -> ripgrep) to canonical names.
func NormalizeDependencyKey(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	if alias, ok := dependencyAliases[lower]; ok {
		return alias
	}
	return lower
}

// InferDependencies returns all explicit and inferred dependencies for an MCP server without duplicates.
func InferDependencies(m models.MCPServer) []models.MCPDependency {
	specs := ResolveDependencies(m)
	out := make([]models.MCPDependency, 0, len(specs))
	for _, s := range specs {
		out = append(out, s.Dependency)
	}
	return out
}

// ResolveDependencies returns ordered dependencies combining explicit mappings and inferred stdio runtimes.
func ResolveDependencies(m models.MCPServer) []ResolvedDepSpec {
	out := make([]ResolvedDepSpec, 0, len(m.Dependencies)+2)
	seen := make(map[string]bool)

	for _, dep := range m.Dependencies {
		dep = applyKnownDefaults(dep)
		key := NormalizeDependencyKey(dep.Name)
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(dep.CheckCmd))
		}
		if key != "" {
			seen[key] = true
		}
		out = append(out, ResolvedDepSpec{Dependency: dep, Inferred: false})
	}

	if m.Transport != models.TransportStdio {
		return out
	}

	inferred := inferFromStdio(m.Command, m.Args)
	for _, dep := range inferred {
		dep = applyKnownDefaults(dep)
		key := NormalizeDependencyKey(dep.Name)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, ResolvedDepSpec{Dependency: dep, Inferred: true})
	}
	return out
}

func applyKnownDefaults(dep models.MCPDependency) models.MCPDependency {
	dep.Name = strings.TrimSpace(dep.Name)
	key := NormalizeDependencyKey(dep.Name)
	spec, hasSpec := knownDefaultSpecs[key]
	if dep.CheckCmd == "" {
		if hasSpec {
			dep.CheckCmd = spec.checkCmd
		} else {
			dep.CheckCmd = dep.Name
		}
	}
	if dep.Kind == "" {
		if hasSpec {
			dep.Kind = spec.kind
		} else {
			dep.Kind = "binary"
		}
	}
	if dep.VersionArg == "" && hasSpec {
		dep.VersionArg = spec.versionArg
	}
	if dep.Package == "" && hasSpec {
		dep.Package = spec.name
	}
	return dep
}

func inferFromStdio(command string, args []string) []models.MCPDependency {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return nil
	}
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(trimmed, "\\", "/")))
	base = strings.TrimSuffix(base, ".exe")
	base = strings.TrimSuffix(base, ".cmd")
	base = strings.TrimSuffix(base, ".bat")

	if base == "env" && len(args) > 0 {
		for i, a := range args {
			if !strings.HasPrefix(a, "-") && !strings.Contains(a, "=") {
				return inferFromStdio(a, args[i+1:])
			}
		}
	}

	switch base {
	case "npx", "node", "npm":
		return []models.MCPDependency{{Name: "node"}}
	case "pnpm", "pnpx":
		return []models.MCPDependency{{Name: "pnpm"}, {Name: "node"}}
	case "bun", "bunx":
		return []models.MCPDependency{{Name: "bun"}}
	case "uv", "uvx":
		return []models.MCPDependency{{Name: "uv"}}
	case "pipx":
		return []models.MCPDependency{{Name: "pipx"}, {Name: "python3"}}
	case "python", "python3", "pip", "pip3":
		return []models.MCPDependency{{Name: "python3"}}
	case "docker":
		return []models.MCPDependency{{Name: "docker"}}
	case "go":
		return []models.MCPDependency{{Name: "go"}}
	case "cargo":
		return []models.MCPDependency{{Name: "cargo"}}
	case "deno":
		return []models.MCPDependency{{Name: "deno"}}
	case "java", "jbang":
		return []models.MCPDependency{{Name: "java"}}
	case "ruby", "bundle", "gem":
		return []models.MCPDependency{{Name: "ruby"}}
	case "dotnet":
		return []models.MCPDependency{{Name: "dotnet"}}
	case "sh", "bash", "zsh", "cmd", "powershell", "pwsh":
		return nil
	default:
		if !IsSafePackageToken(base) {
			return nil
		}
		return []models.MCPDependency{{Name: base, Kind: "binary", CheckCmd: trimmed, Package: base}}
	}
}
