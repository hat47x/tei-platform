package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// These expectations are the records the catalogue published before the four
// rows were moved into cliCommandDecl declarations. They are written out here,
// independently of the declarations, so the migration cannot change the
// observable discovery response while it is in progress (#6961 order 4): the
// derived record must equal the record the literal row published.

func TestDeclaredCommandsAreUsedExactlyOnce(t *testing.T) {
	declarations := declaredCommandDecls()
	if len(declarations) == 0 {
		t.Fatal("no command declarations were migrated")
	}
	used := map[string]int{}
	for _, record := range commandCatalog().Commands {
		used[record.Name]++
	}
	for _, declaration := range declarations {
		if used[declaration.Name] != 1 {
			t.Errorf("%s is declared but the catalogue publishes it %d times", declaration.Name, used[declaration.Name])
		}
	}
}

func TestDeclaredCommandRecordsAreThePublishedRecords(t *testing.T) {
	want := map[string]cliCommandRecord{
		"version": {
			Name:          "version",
			Effect:        "read-only",
			Required:      []string{"no flags are required"},
			Optional:      []string{"-json"},
			RequiredFlags: []string{},
			OptionalFlags: []string{"json"},
			Output:        "text; json when -json",
			SchemaVersion: versionResponseSchemaVersion,
			JSONContract:  "enveloped",
			SuccessShape:  "envelope",
		},
		"workspace-files": {
			Name:          "workspace-files",
			Effect:        "read-only",
			Required:      []string{"-workspace"},
			RequiredFlags: []string{"workspace"},
			OptionalFlags: []string{},
			Output:        "json",
			SchemaVersion: "tei.cli.workspace-files/v0",
			JSONContract:  "enveloped",
		},
		"settings-sheets": {
			Name:          "settings-sheets",
			Effect:        "read-only",
			Required:      []string{"-workspace"},
			RequiredFlags: []string{"workspace"},
			OptionalFlags: []string{},
			Output:        "json; declared settings structure and value owner only, no current value, deployment configuration, or secret",
			SchemaVersion: "tei.cli.settings-sheets/v0",
			JSONContract:  "enveloped",
		},
		"messages": {
			Name:          "messages",
			Effect:        "read-only",
			Required:      []string{"-workspace"},
			RequiredFlags: []string{"workspace"},
			OptionalFlags: []string{},
			Output:        "json; declared message structure, source texts and delegated language columns only, no current translation or fallback result",
			SchemaVersion: "tei.cli.messages/v0",
			JSONContract:  "enveloped",
		},
	}
	for name, expected := range want {
		var published cliCommandRecord
		for _, record := range commandCatalog().Commands {
			if record.Name == name {
				published = record
				break
			}
		}
		if !reflect.DeepEqual(published, expected) {
			t.Errorf("%s record changed by the declaration migration:\n got %#v\nwant %#v", name, published, expected)
		}
	}
}

func TestProjectIndexGenerationMembersDeclaration(t *testing.T) {
	for _, command := range commandCatalog().Commands {
		if command.Name != "project-index" {
			continue
		}
		if command.SchemaVersion != "tei.cli.project-index/v0" ||
			!slices.Contains(command.OptionalFlags, "generation-members") ||
			!strings.Contains(strings.Join(command.Optional, " "), "-generation-members: requires -trace and -generation") ||
			!strings.Contains(command.Output, "memberEvidence") {
			t.Fatalf("project-index declaration: %+v", command)
		}
		return
	}
	t.Fatal("missing project-index command")
}
