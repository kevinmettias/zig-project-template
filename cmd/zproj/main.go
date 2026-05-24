package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"text/template"
)

type Project struct {
	Name        string
	Slug        string
	PackageName string
	Kind        string
	Modules     []Module
	Executables []Module
}

type Module struct {
	Name       string
	Path       string
	ImportName string
	TypeName   string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "zproj: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return usage()
	}

	switch args[0] {
	case "new":
		return runNew(args[1:])
	case "help", "-h", "--help":
		return usage()
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func usage() error {
	fmt.Println("usage:")
	fmt.Println("  zproj new <project-name> [--kind modular] [--modules a,b,c] [--executables a,b,c] [--out path]")
	return nil
}

func runNew(args []string) error {
	flags := flag.NewFlagSet("new", flag.ContinueOnError)
	kind := flags.String("kind", "modular", "project kind: modular")
	modulesText := flags.String("modules", "", "comma-separated library modules")
	executablesText := flags.String("executables", "", "comma-separated executable modules")
	out := flags.String("out", ".", "parent output directory")
	force := flags.Bool("force", false, "write into an existing empty directory")

	if err := flags.Parse(NormalizeFlagArgs(args)); err != nil {
		return err
	}

	if flags.NArg() != 1 {
		return errors.New("new requires exactly one project name")
	}

	project, err := NewProject(flags.Arg(0), *kind, *modulesText, *executablesText)
	if err != nil {
		return err
	}

	root := filepath.Join(*out, project.Slug)
	if err := EnsureProjectRoot(root, *force); err != nil {
		return err
	}

	return WriteProject(root, project)
}

func NormalizeFlagArgs(args []string) []string {
	var flags []string
	var positional []string

	for index := 0; index < len(args); index++ {
		arg := args[index]
		if !strings.HasPrefix(arg, "-") {
			positional = append(positional, arg)
			continue
		}

		flags = append(flags, arg)
		if arg == "-force" || arg == "--force" || strings.Contains(arg, "=") {
			continue
		}

		if index+1 < len(args) && !strings.HasPrefix(args[index+1], "-") {
			flags = append(flags, args[index+1])
			index++
		}
	}

	return append(flags, positional...)
}

func NewProject(name string, kind string, modulesText string, executablesText string) (Project, error) {
	if kind != "modular" {
		return Project{}, fmt.Errorf("unsupported project kind %q", kind)
	}

	slug := ToSlug(name)
	if slug == "" {
		return Project{}, errors.New("project name must contain letters or numbers")
	}

	modules := SplitModules(modulesText)
	if len(modules) == 0 {
		return Project{}, errors.New("modular projects require --modules")
	}

	executables := SplitModules(executablesText)
	return Project{
		Name:        name,
		Slug:        slug,
		PackageName: strings.ReplaceAll(slug, "-", "_"),
		Kind:        kind,
		Modules:     modules,
		Executables: executables,
	}, nil
}

func SplitModules(text string) []Module {
	seen := map[string]bool{}
	var modules []Module

	for _, item := range strings.Split(text, ",") {
		path := ToPath(strings.TrimSpace(item))
		if path == "" || seen[path] {
			continue
		}

		seen[path] = true
		modules = append(modules, NewModule(path))
	}

	sort.Slice(modules, func(left int, right int) bool {
		return modules[left].Path < modules[right].Path
	})
	return modules
}

func NewModule(path string) Module {
	name := filepath.Base(filepath.FromSlash(path))
	return Module{
		Name:       name,
		Path:       path,
		ImportName: ToIdentifier(path),
		TypeName:   ToPascalCase(name),
	}
}

func EnsureProjectRoot(root string, force bool) error {
	entries, err := os.ReadDir(root)
	if err == nil {
		if len(entries) > 0 || !force {
			return fmt.Errorf("target directory already exists: %s", root)
		}
		return nil
	}

	if !os.IsNotExist(err) {
		return err
	}

	return os.MkdirAll(root, 0755)
}

func WriteProject(root string, project Project) error {
	for path, body := range ProjectFiles(project) {
		fullPath := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			return err
		}

		if err := os.WriteFile(fullPath, []byte(body), 0644); err != nil {
			return err
		}
	}

	fmt.Printf("created %s\n", root)
	return nil
}

func ProjectFiles(project Project) map[string]string {
	files := map[string]string{
		".editorconfig":            Render(EditorConfigTemplate, project),
		".gitignore":               Render(GitignoreTemplate, project),
		".github/workflows/ci.yml": Render(CiTemplate, project),
		"README.md":                Render(ReadmeTemplate, project),
		"build.zig":                Render(BuildZigTemplate, project),
		"docs/roadmap.md":          Render(RoadmapTemplate, project),
		"docs/design-notes.md":     Render(DesignNotesTemplate, project),
		"docs/zig-style-guide.md":  Render(StyleGuideTemplate, project),
		"scripts/dev-env.ps1":      Render(DevEnvTemplate, project),
		"scripts/local-ci.ps1":     Render(LocalCiTemplate, project),
		"scripts/format.ps1":       Render(FormatScriptTemplate, project),
	}

	for _, module := range project.Modules {
		files[module.Path+"/"+module.Name+".zig"] = Render(ModuleTemplate, module)
		files[module.Path+"/"+module.Name+"_test.zig"] = Render(ModuleTestTemplate, module)
	}

	for _, executable := range project.Executables {
		files[executable.Path+"/main.zig"] = Render(ExecutableTemplate, executable)
	}

	files["tests/root_test.zig"] = Render(RootTestTemplate, project)
	return files
}

func Render(text string, data any) string {
	tmpl := template.Must(template.New("template").Parse(text))
	var builder strings.Builder
	if err := tmpl.Execute(&builder, data); err != nil {
		panic(err)
	}
	return builder.String()
}

func ToSlug(text string) string {
	text = strings.ToLower(strings.TrimSpace(text))
	re := regexp.MustCompile(`[^a-z0-9]+`)
	text = re.ReplaceAllString(text, "-")
	return strings.Trim(text, "-")
}

func ToPath(text string) string {
	text = strings.ToLower(strings.TrimSpace(text))
	text = strings.ReplaceAll(text, "\\", "/")
	re := regexp.MustCompile(`[^a-z0-9/]+`)
	text = re.ReplaceAllString(text, "-")
	parts := strings.Split(text, "/")
	var clean []string
	for _, part := range parts {
		part = strings.Trim(part, "-")
		if part != "" {
			clean = append(clean, part)
		}
	}
	return strings.Join(clean, "/")
}

func ToPascalCase(text string) string {
	parts := regexp.MustCompile(`[^a-zA-Z0-9]+`).Split(text, -1)
	var builder strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		builder.WriteString(strings.ToUpper(part[:1]))
		if len(part) > 1 {
			builder.WriteString(part[1:])
		}
	}
	return builder.String()
}

func ToIdentifier(text string) string {
	re := regexp.MustCompile(`[^a-zA-Z0-9]+`)
	text = re.ReplaceAllString(strings.ToLower(text), "_")
	text = strings.Trim(text, "_")
	if text == "" {
		return "module"
	}
	if text[0] >= '0' && text[0] <= '9' {
		return "module_" + text
	}
	return text
}

const EditorConfigTemplate = `root = true

[*]
charset = utf-8
end_of_line = lf
insert_final_newline = true
trim_trailing_whitespace = true
indent_style = space
indent_size = 4

[*.zig]
indent_size = 4

[*.{yml,yaml,json,md,ps1}]
indent_size = 2
`

const GitignoreTemplate = `zig-cache/
zig-out/
.zig-cache/
build/
*.exe
`

const BuildZigTemplate = `const std = @import("std");

pub fn build(b: *std.Build) void {
    const target = b.standardTargetOptions(.{});
    const optimize = b.standardOptimizeOption(.{});

{{- range .Modules }}
    const {{.ImportName}}_module = b.createModule(.{
        .root_source_file = b.path("{{.Path}}/{{.Name}}.zig"),
        .target = target,
        .optimize = optimize,
    });
{{- end }}

{{- range .Executables }}
    {{- $exe := . }}
    const {{.ImportName}}_exe_module = b.createModule(.{
        .root_source_file = b.path("{{.Path}}/main.zig"),
        .target = target,
        .optimize = optimize,
    });
{{- range $.Modules }}
    {{$exe.ImportName}}_exe_module.addImport("{{.ImportName}}", {{.ImportName}}_module);
{{- end }}
    const {{.ImportName}}_exe = b.addExecutable(.{
        .name = "{{.Name}}",
        .root_module = {{.ImportName}}_exe_module,
    });
    b.installArtifact({{.ImportName}}_exe);

{{- end }}
    const test_step = b.step("test", "Run unit tests");

{{- range .Modules }}
    const {{.ImportName}}_test_module = b.createModule(.{
        .root_source_file = b.path("{{.Path}}/{{.Name}}_test.zig"),
        .target = target,
        .optimize = optimize,
    });
    {{.ImportName}}_test_module.addImport("{{.ImportName}}", {{.ImportName}}_module);
    const {{.ImportName}}_tests = b.addTest(.{
        .root_module = {{.ImportName}}_test_module,
    });
    test_step.dependOn(&b.addRunArtifact({{.ImportName}}_tests).step);

{{- end }}
}
`

const ModuleTemplate = `pub const {{.TypeName}}Info = struct {
    name: []const u8,
};

pub fn moduleName() []const u8 {
    return "{{.Path}}";
}
`

const ModuleTestTemplate = `const std = @import("std");
const module = @import("{{.ImportName}}");

test "{{.Path}} exposes its module name" {
    try std.testing.expectEqualStrings("{{.Path}}", module.moduleName());
}
`

const ExecutableTemplate = `const std = @import("std");

pub fn main() !void {
    std.debug.print("{{.Name}}\n", .{});
}
`

const RootTestTemplate = `const std = @import("std");

test "test harness is wired" {
    try std.testing.expect(true);
}
`

const ReadmeTemplate = `# {{.Slug}}

Zig project generated by ` + "`zproj`" + `.

## Build

` + "```sh" + `
zig build
` + "```" + `

## Test

` + "```sh" + `
zig build test
` + "```" + `
`

const RoadmapTemplate = `# Roadmap

## Milestones

1. Define module boundaries.
2. Add focused tests around binary formats and decoding.
3. Build the first end-to-end executable path.
4. Add fuzz/property-style tests for parsers.
5. Add benchmark and replay fixtures.
`

const DesignNotesTemplate = `# Design Notes

## Invariants

- TBD

## Ownership

- TBD

## Error Handling

- TBD
`

const StyleGuideTemplate = `# Zig Style Guide

Use idiomatic Zig:

- Types: ` + "`PascalCase`" + `
- Functions: ` + "`lowerCamelCase`" + `
- Variables: ` + "`snake_case`" + `
- Constants: ` + "`SCREAMING_SNAKE_CASE`" + `
- Prefer explicit error unions for fallible APIs
- Prefer early returns
- Run ` + "`zig fmt`" + ` before committing
`

const DevEnvTemplate = `param(
    [Parameter(ValueFromRemainingArguments = $true)]
    [string[]] $Command
)

$ErrorActionPreference = "Stop"

$clang_bin = "C:\msys64\clang64\bin"
$usr_bin = "C:\msys64\usr\bin"
$env:Path = "$clang_bin;$usr_bin;$env:Path"

if ($Command.Count -eq 0) {
    zig version
    exit $LASTEXITCODE
}

$program = $Command[0]
$arguments = @()
if ($Command.Count -gt 1) {
    $arguments = $Command[1..($Command.Count - 1)]
}

& $program @arguments
exit $LASTEXITCODE
`

const LocalCiTemplate = `$ErrorActionPreference = "Stop"

$repo_root = Split-Path -Parent $PSScriptRoot
$dev_env = Join-Path $PSScriptRoot "dev-env.ps1"

Push-Location $repo_root
try {
    & $dev_env zig fmt --check .
    if ($LASTEXITCODE -ne 0) { throw "zig fmt failed" }

    & $dev_env zig build
    if ($LASTEXITCODE -ne 0) { throw "zig build failed" }

    & $dev_env zig build test
    if ($LASTEXITCODE -ne 0) { throw "zig build test failed" }
} finally {
    Pop-Location
}
`

const FormatScriptTemplate = `$ErrorActionPreference = "Stop"

$repo_root = Split-Path -Parent $PSScriptRoot
$dev_env = Join-Path $PSScriptRoot "dev-env.ps1"

Push-Location $repo_root
try {
    & $dev_env zig fmt .
    exit $LASTEXITCODE
} finally {
    Pop-Location
}
`

const CiTemplate = `name: CI

on:
  push:
    branches:
      - main
  pull_request:
    branches:
      - main

jobs:
  build-and-test:
    name: Build and test
    runs-on: ubuntu-latest

    steps:
      - name: Check out repository
        uses: actions/checkout@v4

      - name: Set up Zig
        uses: mlugg/setup-zig@v2

      - name: Format check
        run: zig fmt --check .

      - name: Build
        run: zig build

      - name: Test
        run: zig build test
`
