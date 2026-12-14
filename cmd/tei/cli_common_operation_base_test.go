package main

import (
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/cliops"
	"tei/internal/studiohost"
)

// TestEveryEntranceReadsTheSameCatalog is the cross-entrance acceptance check
// for the common operation base (P0-2, ADR-0048): the CLI's command catalogue
// document must be decodable by the shared consumer, and the Studio surface,
// the completion function and the namespace index must all agree with that one
// document. It does not run the generated shell scripts or the MCP adapter (they
// have their own parity tests); it fixes the document they all read.
func TestEveryEntranceReadsTheSameCatalog(t *testing.T) {
	document, err := json.Marshal(commandSystemCatalog())
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := cliops.Decode(document)
	if err != nil {
		t.Fatalf("the CLI catalogue is not decodable by the shared consumer: %v", err)
	}

	summaries := map[string]string{}
	for _, namespace := range catalog.Namespaces {
		summaries[namespace.ID] = namespace.Summary
	}

	// The Studio surface is derived from the same document, not from a second
	// command list. Every surface must resolve in the catalogue and carry the
	// namespace summary the document states.
	surfaces := studiohost.ReadOnlyCommandSurfaces(catalog)
	if len(surfaces) == 0 {
		t.Fatal("the decoded catalogue produced no Studio surface")
	}
	seen := map[string]bool{}
	for _, surface := range surfaces {
		if seen[surface.Command] {
			t.Errorf("Studio surface %q appears twice", surface.Command)
		}
		seen[surface.Command] = true
		entry, ok := cliops.LookupCommand(catalog, surface.Command)
		if !ok {
			t.Errorf("Studio surface %q is not a catalogue command", surface.Command)
			continue
		}
		if surface.Namespace != entry.Namespace {
			t.Errorf("surface %q namespace %q != catalogue %q", surface.Command, surface.Namespace, entry.Namespace)
		}
		if surface.NamespaceSummary != summaries[entry.Namespace] {
			t.Errorf("surface %q namespace summary %q != catalogue %q", surface.Command, surface.NamespaceSummary, summaries[entry.Namespace])
		}
		if surface.SchemaVersion != entry.SchemaVersion || surface.JSONContract != entry.JSONContract {
			t.Errorf("surface %q does not carry the catalogue output contract", surface.Command)
		}
		// Completion resolves the command path and offers its flags. This is
		// the same answer the DSL Shell and the Studio palette consume.
		typed := strings.Fields(surface.Command)
		flags := cliops.Complete(catalog, typed, "-")
		for _, required := range entry.RequiredFlags {
			if !catalogContains(flags, "-"+required) {
				t.Errorf("completion for %q does not offer required flag -%s: %v", surface.Command, required, flags)
			}
		}
	}

	// The namespace index is not a second list either: every alias and every
	// command resolves, and every command has a declared namespace with a
	// catalogue summary entry.
	for _, alias := range catalog.Aliases {
		canonical, ok := cliops.ResolveCommandName(catalog, strings.Join(alias.Words, " "))
		if !ok {
			t.Errorf("alias %q does not resolve", strings.Join(alias.Words, " "))
			continue
		}
		if _, ok := cliops.LookupCommand(catalog, canonical); !ok {
			t.Errorf("alias %q resolves to missing command %q", strings.Join(alias.Words, " "), canonical)
		}
	}
	for _, command := range catalog.Commands {
		if command.Namespace == "" {
			t.Errorf("command %q has no namespace", command.Name)
			continue
		}
		if _, ok := summaries[command.Namespace]; !ok {
			t.Errorf("command %q names namespace %q with no catalogue summary", command.Name, command.Namespace)
		}
		for _, sub := range command.Subcommands {
			if sub.Namespace == "" {
				t.Errorf("subcommand %q of %q has no namespace", sub.Name, command.Name)
			}
			if _, ok := summaries[sub.Namespace]; !ok {
				t.Errorf("subcommand %q names namespace %q with no catalogue summary", sub.Name, sub.Namespace)
			}
		}
	}
}

func catalogContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
