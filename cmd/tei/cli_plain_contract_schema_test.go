package main

import "testing"

// A command whose JSON contract is "plain" writes no envelope, so the contract
// document's table does not carry a row for it and nothing else names the
// schema identifier it declares. The repository's schema-version ratchet
// (tools/repository-plan-check) needs the identifier to be named by a test, so
// this pins the ones that are plain: the identifier is what a caller reads to
// tell versions apart, and a rename has to fail here.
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
