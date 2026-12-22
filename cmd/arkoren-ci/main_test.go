package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"arkoren.dev/cmd/arkoren-ci/internal/repository"
)

func TestNoArgumentsShowsSafeHelp(t *testing.T) {
	output := &bytes.Buffer{}
	if err := run(context.Background(), nil, output); err != nil {
		t.Fatal(err)
	}
	if output.Len() == 0 {
		t.Fatal("missing help")
	}
}

func TestInventoryHelpDoesNotReadRepository(t *testing.T) {
	output := &bytes.Buffer{}
	if err := run(context.Background(), []string{"inventory", "--repo", "/missing", "--help"}, output); err != nil {
		t.Fatal(err)
	}
}

func TestInventoryReturnsCleanJSON(t *testing.T) {
	output := &bytes.Buffer{}
	if err := run(context.Background(), []string{"inventory", "--repo", "../.."}, output); err != nil {
		t.Fatal(err)
	}
	result := repository.Inventory{}
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatalf("stdout is not one JSON document: %v", err)
	}
	if len(result.Modules) == 0 {
		t.Fatalf("unexpected module count: %d", len(result.Modules))
	}
}

func TestInvalidInventoryEmitsNoPartialJSON(t *testing.T) {
	output := &bytes.Buffer{}
	if err := run(context.Background(), []string{"inventory", "--repo", t.TempDir()}, output); err == nil {
		t.Fatal("invalid repository accepted")
	}
	if output.Len() != 0 {
		t.Fatal("partial inventory published")
	}
}

func TestPublicationRequiresExplicitScopedPhase(t *testing.T) {
	output := &bytes.Buffer{}
	if err := run(context.Background(), []string{"release", "publish"}, output); err == nil {
		t.Fatal("publisher accepted an implicit write phase")
	}
}

func TestStyleReportsViolationsWithoutFailingUnlistedModule(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "core"), 0o755); err != nil {
		t.Fatal(err)
	}
	source := "package a\n\nvar v = []struct{ A int }{{1}}\n"
	if err := os.WriteFile(filepath.Join(root, "core", "a.go"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer

	if err := run(context.Background(), []string{"style", "--repo", root, "--module", "core", "--details"}, &out); err != nil {
		t.Fatalf("unlisted module failed: %v", err)
	}
	if !strings.Contains(out.String(), "a.go:3:") || !strings.Contains(out.String(), "1 violations in core (not enforced") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestStyleFailsListedModule(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "core"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".github"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".github", "style-modules.txt"), []byte("core\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	source := "package a\n\nvar v = []struct{ A int }{{1}}\n"
	if err := os.WriteFile(filepath.Join(root, "core", "a.go"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer

	if err := run(context.Background(), []string{"style", "--repo", root, "--module", "core"}, &out); err == nil {
		t.Fatalf("listed module passed: %q", out.String())
	}
}
