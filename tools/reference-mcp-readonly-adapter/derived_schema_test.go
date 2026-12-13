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
// derivation: each tool names its CLI command and carries the response
// schemaVersion the catalogue advertises, so the description is not a second
// hand-written declaration (#3420).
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
	for _, tool := range derived {
		command, ok := mcpToolCLICommand[tool.Name]
		if !ok {
			t.Fatalf("tool %q has no command mapping", tool.Name)
		}
		entry, found := cliops.LookupCommand(catalog, command)
		if !found {
			t.Fatalf("tool %q maps to unknown command %q", tool.Name, command)
		}
		if !reflect.DeepEqual(tool.Description, deriveToolDescription(tool.Name, entry)) {
			t.Errorf("%s description differs from the catalogue derivation", tool.Name)
		}
		if entry.SchemaVersion == "" || !strings.Contains(tool.Description, entry.SchemaVersion) {
			t.Errorf("%s description does not carry the catalogue schemaVersion %q", tool.Name, entry.SchemaVersion)
		}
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
