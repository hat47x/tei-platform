package main

import (
	"testing"

	"tei/internal/cliops"
	"tei/internal/studiohost"
)

// TestCommandPaletteDerivesFromTheLoadedCatalogue checks the Studio-side
// connection (#1158, #3420): the palette host API returns surfaces derived from
// the catalogue the Studio verified at startup, not a second command list.
func TestCommandPaletteDerivesFromTheLoadedCatalogue(t *testing.T) {
	catalog := cliops.Catalog{
		SchemaVersion: cliops.CatalogSchemaVersion,
		Scope:         cliops.CatalogScope,
		Namespaces: []cliops.Namespace{
			{ID: "rule", Summary: "validation, decisions, scenarios and run plans"},
			{ID: "model", Summary: "model reads: catalog, inspect, trace, view, graph"},
		},
		Commands: []cliops.Command{
			{
				Name:          "validate",
				Namespace:     "rule",
				Verb:          "validate",
				Advertised:    true,
				Effect:        "read-only",
				JSONContract:  "enveloped",
				SchemaVersion: "tei.cli.validate/v0",
			},
			{
				Name:       "model",
				Namespace:  "model",
				Advertised: false,
				Subcommands: []cliops.Subcommand{
					{
						Name:          "catalog",
						Namespace:     "model",
						Verb:          "catalog",
						Effect:        "read-only",
						JSONContract:  "enveloped",
						SchemaVersion: "tei.cli.model/v0",
					},
				},
			},
		},
	}
	bridge := &StudioBridge{commandCatalog: &catalog}
	palette := bridge.CommandPalette()
	if len(palette) != 2 {
		t.Fatalf("palette = %+v", palette)
	}
	byCommand := map[string]studiohost.CommandSurface{}
	for _, surface := range palette {
		byCommand[surface.Command] = surface
	}
	if surface := byCommand["validate"]; surface.Surface != "ValidateWorkspace" || surface.SchemaVersion != "tei.cli.validate/v0" ||
		surface.Namespace != "rule" || surface.NamespaceSummary != "validation, decisions, scenarios and run plans" {
		t.Fatalf("validate surface = %+v", surface)
	}
	if surface := byCommand["model catalog"]; surface.Surface != "CatalogWorkspace" || surface.SchemaVersion != "tei.cli.model/v0" ||
		surface.Namespace != "model" || surface.NamespaceSummary != "model reads: catalog, inspect, trace, view, graph" {
		t.Fatalf("model catalog surface = %+v", surface)
	}
}

// TestCommandPaletteWithoutACatalogueIsEmpty pins the documented behaviour of a
// Studio started without -command-catalog: no derived palette rather than a
// guessed command list.
func TestCommandPaletteWithoutACatalogueIsEmpty(t *testing.T) {
	bridge := &StudioBridge{}
	if palette := bridge.CommandPalette(); len(palette) != 0 {
		t.Fatalf("palette without catalogue = %+v", palette)
	}
}
