package main

import "testing"

// A command whose JSON contract is "plain" writes no envelope, so the contract
// document's table carries no row for it and nothing else names the schema
// identifier it declares. The repository's schema-version ratchet
// (tools/repository-plan-check) needs every advertised identifier to be named by
// a test, so this pins the plain ones: the identifier is what a caller reads to
// tell versions apart, and a rename has to fail here.
//
// The expectation comes from the advertisement itself being a promise: a command
// that states a schemaVersion is telling the caller the result has a shape with a
// version, so the name is part of the contract even when there is no envelope to
// carry it.
func TestPlainContractCommandsNameTheirSchemaVersion(t *testing.T) {
	plain := map[string]string{
		"decide":    "tei.cli.decide/v0",
		"decisions": "tei.cli.decisions/v0",
	}
	for _, cmd := range commandCatalog().Commands {
		want, ok := plain[cmd.Name]
		if !ok {
			continue
		}
		if cmd.JSONContract != "plain" {
			t.Errorf("%s: JSONContract=%q, want plain or remove it from this table", cmd.Name, cmd.JSONContract)
		}
		if cmd.SchemaVersion != want {
			t.Errorf("%s: SchemaVersion=%q, want %q", cmd.Name, cmd.SchemaVersion, want)
		}
	}
}
