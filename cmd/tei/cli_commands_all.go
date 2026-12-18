package main

// P0-2 / #6961 C3: the full dispatch list.
//
// `tei commands` has always been the read-only discovery subset (#5494, #6614):
// a caller that needs the whole command system reads `tei command-catalog`.
// #6961 C3 asks for all dispatch words in `tei commands`, with the commands that
// are not part of the stable JSON contract saying so instead of disappearing.
//
// This file adds the v1 document behind `tei commands -all`. The default v0
// document stays byte-identical, so existing consumers are not broken; the
// migration is a version change (#6961's compatibility rule), not a silent
// redefinition of the old scope.
// cliAllCommandsHelpSuffix is appended to `tei commands -h`.
const cliAllCommandsHelpSuffix = "  -all  list every dispatched command word (tei.cli.discovery/v1); the default document is the read-only subset (tei.cli.discovery/v0)\n" // cliAllCommandsSchemaVersion is the version of the full dispatch document.
const cliAllCommandsSchemaVersion = "tei.cli.discovery/v1"

// cliAllCommandsScope marks the document as covering the whole dispatch surface.
const cliAllCommandsScope = "all-dispatched-commands"

// cliAllCommandsSourceScope names the subset the v0 document carries, so a
// reader can tell "this list is everything" from "this list is the read-only
// subset".
const cliAllCommandsSourceScope = "selected-read-only-commands"

type cliAllCommandsCatalog struct {
	SchemaVersion string                `json:"schemaVersion"`
	Scope         string                `json:"scope"`
	SourceScope   string                `json:"sourceScope"`
	Commands      []cliAllCommandRecord `json:"commands"`
}

// cliAllCommandRecord is one dispatched command word in the v1 document.
type cliAllCommandRecord struct {
	Name          string   `json:"name"`
	Namespace     string   `json:"namespace"`
	Object        string   `json:"object,omitempty"`
	Verb          string   `json:"verb,omitempty"`
	Advertised    bool     `json:"advertised"`
	Effect        string   `json:"effect,omitempty"`
	JSONContract  string   `json:"jsonContract,omitempty"`
	SchemaVersion string   `json:"schemaVersion,omitempty"`
	Output        string   `json:"output"`
	Required      []string `json:"required,omitempty"`
	RequiredFlags []string `json:"requiredFlags,omitempty"`
	OptionalFlags []string `json:"optionalFlags,omitempty"`
	Subcommands   []string `json:"subcommands,omitempty"`
}

// commandCatalogAll projects the full command system into the discovery
// document shape. The names come from the same acceptedCommands dispatch reads,
// the placement and typed output come from the command catalog, and an
// unadvertised command keeps a record that states what it is not.
func commandCatalogAll() cliAllCommandsCatalog {
	system := commandSystemCatalog()
	advertised := map[string]cliCommandRecord{}
	for _, record := range commandCatalog().Commands {
		advertised[record.Name] = record
	}
	records := make([]cliAllCommandRecord, 0, len(system.Commands))
	for _, entry := range system.Commands {
		record := cliAllCommandRecord{
			Name:          entry.Name,
			Namespace:     entry.Namespace,
			Object:        entry.Object,
			Verb:          entry.Verb,
			Advertised:    entry.Advertised,
			Effect:        entry.Effect,
			JSONContract:  entry.JSONContract,
			SchemaVersion: entry.SchemaVersion,
			RequiredFlags: append([]string(nil), entry.RequiredFlags...),
			OptionalFlags: append([]string(nil), entry.OptionalFlags...),
		}
		for _, sub := range entry.Subcommands {
			record.Subcommands = append(record.Subcommands, sub.Name)
		}
		if discovery, ok := advertised[entry.Name]; ok {
			record.Output = discovery.Output
			record.Required = append([]string(nil), discovery.Required...)
		} else {
			// An unadvertised command is not a second list of flags: the record
			// states that the stable JSON contract is not published and points at
			// the command's own help for the grammar.
			record.Output = "not part of the stable JSON contract; `tei " + entry.Name + " -h` lists its flags and prose"
		}
		records = append(records, record)
	}
	return cliAllCommandsCatalog{
		SchemaVersion: cliAllCommandsSchemaVersion,
		Scope:         cliAllCommandsScope,
		SourceScope:   cliAllCommandsSourceScope,
		Commands:      records,
	}
}
