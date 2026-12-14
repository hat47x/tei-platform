package main

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/cliops"
)

// TestDerivedToolSchemasMatchTheStaticDeclarations pins the one-source
// derivation (#3420): with the CLI catalogue, every tool's input schema
// (properties, required, enums and bounds) is exactly the schema the adapter
// already declared by hand. The test would fail if the catalogue lost a
// constraint the tool advertises, or if the tool started accepting a flag the
// catalogue does not list.
func TestDerivedToolSchemasMatchTheStaticDeclarations(t *testing.T) {
	cliPath := buildCommandCatalogCLI(t)
	stdout, stderr, err := runCLI(t, cliPath, "command-catalog")
	if err != nil {
		t.Fatalf("command-catalog: %v (%s)", err, stderr)
	}
	catalog, err := cliops.Decode([]byte(stdout))
	if err != nil {
		t.Fatalf("command-catalog is not the shared document: %v", err)
	}
	derived, err := toolListFromCatalog(catalog)
	if err != nil {
		t.Fatalf("derive tool schemas: %v", err)
	}
	static := toolList()
	if len(derived) != len(static) {
		t.Fatalf("derived tools=%d static=%d", len(derived), len(static))
	}
	for index := range static {
		if derived[index].Name != static[index].Name {
			t.Fatalf("tool order changed at %d: %q vs %q", index, derived[index].Name, static[index].Name)
		}
		if !reflect.DeepEqual(derived[index].InputSchema, static[index].InputSchema) {
			t.Errorf("%s derived schema differs from the declared schema:\nderived=%#v\ndeclared=%#v",
				static[index].Name, derived[index].InputSchema, static[index].InputSchema)
		}
	}
}

// TestDerivedToolDescriptionsComeFromTheCatalogue pins the description
// derivation: each tool names its CLI command, carries the response
// schemaVersion and the namespace with its one-line summary the catalogue
// advertises, so the description is not a second hand-written declaration
// (#3420, P0-2 §5.4/§6.3).
func TestDerivedToolDescriptionsComeFromTheCatalogue(t *testing.T) {
	cliPath := buildCommandCatalogCLI(t)
	stdout, stderr, err := runCLI(t, cliPath, "command-catalog")
	if err != nil {
		t.Fatalf("command-catalog: %v (%s)", err, stderr)
	}
	catalog, err := cliops.Decode([]byte(stdout))
	if err != nil {
		t.Fatalf("command-catalog is not the shared document: %v", err)
	}
	derived, err := toolListFromCatalog(catalog)
	if err != nil {
		t.Fatalf("derive tool schemas: %v", err)
	}
	summaries := map[string]string{}
	for _, namespace := range catalog.Namespaces {
		summaries[namespace.ID] = namespace.Summary
	}
	for _, tool := range derived {
		command, ok := mcpToolCLICommand[tool.Name]
		if !ok {
			t.Fatalf("tool %q has no command mapping", tool.Name)
		}
		entry, found := cliops.LookupCommand(catalog, command)
		if !found {
			t.Fatalf("tool %q maps to unknown command %q", tool.Name, command)
		}
		if !reflect.DeepEqual(tool.Description, deriveToolDescription(tool.Name, entry, catalog.Namespaces)) {
			t.Errorf("%s description differs from the catalogue derivation", tool.Name)
		}
		if entry.SchemaVersion == "" || !strings.Contains(tool.Description, entry.SchemaVersion) {
			t.Errorf("%s description does not carry the catalogue schemaVersion %q", tool.Name, entry.SchemaVersion)
		}
		if entry.Namespace == "" {
			t.Errorf("%s maps to a command the catalogue classifies under no namespace", tool.Name)
			continue
		}
		wantNamespace := "Namespace: " + entry.Namespace
		if summary := summaries[entry.Namespace]; summary != "" {
			wantNamespace += " — " + summary
		}
		if !strings.Contains(tool.Description, wantNamespace) {
			t.Errorf("%s description does not carry %q: %q", tool.Name, wantNamespace, tool.Description)
		}
	}
}

// TestDerivedToolDescriptionLeavesUnknownNamespaceSummaryEmpty is the negative
// control for the namespace projection: a namespace the catalogue does not
// classify keeps its ID alone instead of borrowing another namespace's
// summary, an empty summary is not invented, and a command with no namespace
// adds no namespace clause. The existing schemaVersion/flags contract stays.
func TestDerivedToolDescriptionLeavesUnknownNamespaceSummaryEmpty(t *testing.T) {
	namespaces := []cliops.Namespace{
		{ID: "model", Summary: "model reads: catalog, inspect"},
		{ID: "rule", Summary: ""},
	}
	for _, project := range []struct {
		name      string
		entry     cliops.Command
		want      string
		notWanted string
	}{
		{
			name:      "unlisted namespace",
			entry:     cliops.Command{Name: "inspect", Namespace: "unlisted"},
			want:      "Namespace: unlisted.",
			notWanted: "Namespace: unlisted —",
		},
		{
			name:      "declared namespace without a summary",
			entry:     cliops.Command{Name: "validate", Namespace: "rule"},
			want:      "Namespace: rule.",
			notWanted: "Namespace: rule —",
		},
		{
			name:  "no namespace",
			entry: cliops.Command{Name: "inspect"},
			want:  "Run `tei inspect`",
		},
	} {
		project := project
		t.Run(project.name, func(t *testing.T) {
			entry := project.entry
			entry.SchemaVersion = "tei.cli.describe/v0"
			entry.RequiredFlags = []string{"subject-kind"}
			entry.OptionalFlags = []string{"limit"}
			description := deriveToolDescription("tei_inspect", entry, namespaces)
			if !strings.Contains(description, project.want) {
				t.Errorf("description does not carry %q: %q", project.want, description)
			}
			if project.notWanted != "" && strings.Contains(description, project.notWanted) {
				t.Errorf("description carries an invented summary %q: %q", project.notWanted, description)
			}
			if project.entry.Namespace == "" && strings.Contains(description, "Namespace:") {
				t.Errorf("description names a namespace for an unclassified command: %q", description)
			}
			for _, want := range []string{"tei.cli.describe/v0", "Required flags: subject-kind.", "Optional flags: limit."} {
				if !strings.Contains(description, want) {
					t.Errorf("description lost the existing contract %q: %q", want, description)
				}
			}
		})
	}
}

func TestMCPArgumentNameRoundTripsToTheCLIFlag(t *testing.T) {
	for _, flag := range []string{"namespace", "subject-kind", "subject-id", "expected-fingerprint", "direction", "mode", "offset", "limit"} {
		argument := mcpArgumentForFlag(flag)
		if catalogCLIFlagForArgument(argument) != flag {
			t.Errorf("flag %q -> argument %q -> flag %q", flag, argument, catalogCLIFlagForArgument(argument))
		}
	}
}
