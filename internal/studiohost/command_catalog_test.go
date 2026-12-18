package studiohost

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/cliops"
)

// TestStudioSurfaceAgreesWithTheCommandCatalogue runs the real CLI command
// catalogue and checks the Studio read-only surface against it. The document is
// decoded with internal/cliops, the same consumer path `-command-catalog` uses
// at startup.
func TestStudioSurfaceAgreesWithTheCommandCatalogue(t *testing.T) {
	catalog := realCommandCatalog(t)
	if err := VerifyCommandCatalog(catalog); err != nil {
		t.Fatalf("Studio surface disagrees with the catalogue: %v", err)
	}
}

// TestReadOnlyCommandSurfacesDeriveFromTheCatalogue checks that the Studio
// command surface is the catalogue's advertised read-only typed commands, with
// the four declared Studio method names attached, the namespace and its
// one-line summary projected from the catalogue, and no second command list.
func TestReadOnlyCommandSurfacesDeriveFromTheCatalogue(t *testing.T) {
	catalog := realCommandCatalog(t)
	surfaces := ReadOnlyCommandSurfaces(catalog)
	if len(surfaces) == 0 {
		t.Fatal("the catalogue produced no read-only command surface")
	}
	summaries := map[string]string{}
	for _, namespace := range catalog.Namespaces {
		summaries[namespace.ID] = namespace.Summary
	}
	byCommand := map[string]CommandSurface{}
	for _, surface := range surfaces {
		byCommand[surface.Command] = surface
		entry, ok := cliops.LookupCommand(catalog, surface.Command)
		if !ok || !entry.Advertised || entry.Effect != "read-only" || entry.SchemaVersion == "" {
			t.Errorf("surface %q is not an advertised read-only typed command", surface.Command)
		}
		if surface.Namespace == "" || surface.Namespace != entry.Namespace {
			t.Errorf("surface %q namespace = %q, want the catalogue's %q", surface.Command, surface.Namespace, entry.Namespace)
		}
		if surface.NamespaceSummary != summaries[entry.Namespace] {
			t.Errorf("surface %q namespace summary = %q, want the catalogue's %q",
				surface.Command, surface.NamespaceSummary, summaries[entry.Namespace])
		}
		if surface.SchemaVersion != entry.SchemaVersion || surface.JSONContract != entry.JSONContract {
			t.Errorf("surface %q does not carry the catalogue's placement/output: %+v", surface.Command, surface)
		}
	}
	for command, surfaceName := range studioCommandSurfaces {
		surface, ok := byCommand[command]
		if !ok {
			t.Errorf("declared Studio surface %s is absent from the palette", surfaceName)
			continue
		}
		if surface.Surface != surfaceName {
			t.Errorf("Studio surface for %q = %q, want %q", command, surface.Surface, surfaceName)
		}
	}
}

// TestReadOnlyCommandSurfacesProjectNamespaceSummaries is the negative control
// for the namespace projection: a declared namespace's summary is copied, an
// unclassified namespace keeps its ID but no summary, and an empty summary is
// not invented. Nested subcommands project their own namespace, not the
// parent's.
func TestReadOnlyCommandSurfacesProjectNamespaceSummaries(t *testing.T) {
	catalog := cliops.Catalog{
		Namespaces: []cliops.Namespace{
			{ID: "model", Summary: "model reads: catalog, inspect"},
			{ID: "rule", Summary: ""},
		},
		Commands: []cliops.Command{
			{
				Name:          "inspect",
				Namespace:     "model",
				Advertised:    true,
				Effect:        "read-only",
				JSONContract:  "enveloped",
				SchemaVersion: "tei.cli.inspect/v0",
			},
			{
				Name:          "validate",
				Namespace:     "rule",
				Advertised:    true,
				Effect:        "read-only",
				JSONContract:  "enveloped",
				SchemaVersion: "tei.cli.validate/v0",
			},
			{
				Name:          "ghost",
				Namespace:     "unlisted",
				Advertised:    true,
				Effect:        "read-only",
				JSONContract:  "enveloped",
				SchemaVersion: "tei.cli.ghost/v0",
			},
			{
				Name:       "model",
				Namespace:  "model",
				Advertised: false,
				Subcommands: []cliops.Subcommand{
					{
						Name:          "catalog",
						Namespace:     "model",
						Effect:        "read-only",
						JSONContract:  "enveloped",
						SchemaVersion: "tei.cli.model/v0",
					},
					{
						Name:          "orphan",
						Namespace:     "unlisted",
						Effect:        "read-only",
						JSONContract:  "enveloped",
						SchemaVersion: "tei.cli.model-orphan/v0",
					},
				},
			},
		},
	}
	surfaces := ReadOnlyCommandSurfaces(catalog)
	byCommand := map[string]CommandSurface{}
	for _, surface := range surfaces {
		byCommand[surface.Command] = surface
	}
	want := map[string]struct{ namespace, summary string }{
		"inspect":       {"model", "model reads: catalog, inspect"},
		"validate":      {"rule", ""},
		"ghost":         {"unlisted", ""},
		"model catalog": {"model", "model reads: catalog, inspect"},
		"model orphan":  {"unlisted", ""},
	}
	for command, expected := range want {
		surface, ok := byCommand[command]
		if !ok {
			t.Errorf("surface %q missing from the projection", command)
			continue
		}
		if surface.Namespace != expected.namespace || surface.NamespaceSummary != expected.summary {
			t.Errorf("surface %q namespace/summary = %q/%q, want %q/%q",
				command, surface.Namespace, surface.NamespaceSummary, expected.namespace, expected.summary)
		}
	}
}

// TestStudioSurfaceDriftIsDetected is the negative control: a catalogue that
// no longer advertises one of the mirrored commands must be refused.
func TestStudioSurfaceDriftIsDetected(t *testing.T) {
	catalog := realCommandCatalog(t)
	kept := catalog.Commands[:0]
	for _, command := range catalog.Commands {
		if command.Name == "inspect" {
			command.Advertised = false
			kept = append(kept, command)
			continue
		}
		kept = append(kept, command)
	}
	catalog.Commands = kept
	err := VerifyCommandCatalog(catalog)
	if err == nil {
		t.Fatal("a catalogue without an advertised inspect was accepted")
	}
	if !strings.Contains(err.Error(), "inspect") {
		t.Fatalf("drift diagnostic does not name the command: %v", err)
	}
}

func realCommandCatalog(t *testing.T) cliops.Catalog {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", path, "../../cmd/tei").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(path, "command-catalog")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("command-catalog: %v (%s)", err, stderr.String())
	}
	catalog, err := cliops.Decode(stdout.Bytes())
	if err != nil {
		t.Fatalf("decode command-catalog: %v", err)
	}
	return catalog
}
