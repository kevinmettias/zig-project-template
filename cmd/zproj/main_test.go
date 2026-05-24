package main

import (
	"reflect"
	"testing"
)

func TestToSlug(t *testing.T) {
	got := ToSlug("Network Lab!!")
	if got != "network-lab" {
		t.Fatalf("ToSlug returned %q", got)
	}
}

func TestToPath(t *testing.T) {
	got := ToPath(" core\\FRAME decoder ")
	if got != "core/frame-decoder" {
		t.Fatalf("ToPath returned %q", got)
	}
}

func TestToIdentifier(t *testing.T) {
	got := ToIdentifier("core/command-dispatch")
	if got != "core_command_dispatch" {
		t.Fatalf("ToIdentifier returned %q", got)
	}
}

func TestSplitModules(t *testing.T) {
	got := SplitModules("core/frame, core/pcap,core/frame,tap")
	var names []string
	for _, module := range got {
		names = append(names, module.Path)
	}

	want := []string{"core/frame", "core/pcap", "tap"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("SplitModules returned %#v, want %#v", names, want)
	}
}

func TestNewProject(t *testing.T) {
	project, err := NewProject("netlab", "modular", "core/frame,tap", "sniffer,router")
	if err != nil {
		t.Fatalf("NewProject returned error: %v", err)
	}

	if project.Slug != "netlab" {
		t.Fatalf("Slug = %q", project.Slug)
	}

	if len(project.Modules) != 2 {
		t.Fatalf("Modules = %#v", project.Modules)
	}

	if len(project.Executables) != 2 {
		t.Fatalf("Executables = %#v", project.Executables)
	}
}

func TestProjectFiles(t *testing.T) {
	project, err := NewProject("netlab", "modular", "core/frame,tap", "sniffer")
	if err != nil {
		t.Fatalf("NewProject returned error: %v", err)
	}

	files := ProjectFiles(project)
	required := []string{
		"build.zig",
		"core/frame/frame.zig",
		"core/frame/frame_test.zig",
		"tap/tap.zig",
		"tap/tap_test.zig",
		"sniffer/main.zig",
		".github/workflows/ci.yml",
		"scripts/local-ci.ps1",
	}

	for _, path := range required {
		if _, ok := files[path]; !ok {
			t.Fatalf("ProjectFiles missing %q", path)
		}
	}
}
