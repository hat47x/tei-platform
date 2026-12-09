package main

// cliCommandDecl is the single declaration of one advertised command (#6961
// order 4). It is the same information cliCommandRecord publishes, written once:
// the prose rules, the output and the closed value sets live here, and the
// record is derived from it by record(). The fields that the catalogue derives
// from other places (RequiredFlags/OptionalFlags from the prose and the
// accepted flag set, Subcommands from the per-command table) are deliberately
// not part of the declaration, so the declaration cannot hold a second copy of
// them.
//
// The migration is incremental: commandCatalog() builds a record from each
// declaration where one exists and keeps the old literal record where it does
// not. The test in cli_command_decl_test.go pins the migrated records to the
// bytes the catalogue published before the migration, so moving a row is
// observable-output-neutral until the whole table is declared.
type cliCommandDecl struct {
	Name             string
	Effect           string
	Required         []string
	Optional         []string
	Output           string
	SchemaVersion    string
	JSONContract     string
	SuccessShape     string
	Modes            []string
	ArgumentValues   map[string][]string
	ArgumentType     map[string]string
	ArgumentDefaults map[string]string
	RepeatableFlags  []string
	WriteFlags       []string
}

// record derives the published record from the declaration. Slices are copied so
// a caller that edits a record cannot edit the declaration it came from.
func (d cliCommandDecl) record() cliCommandRecord {
	return cliCommandRecord{
		Name:             d.Name,
		Effect:           d.Effect,
		Required:         append([]string(nil), d.Required...),
		Optional:         append([]string(nil), d.Optional...),
		Output:           d.Output,
		SchemaVersion:    d.SchemaVersion,
		JSONContract:     d.JSONContract,
		SuccessShape:     d.SuccessShape,
		Modes:            append([]string(nil), d.Modes...),
		ArgumentValues:   cloneStringSetMap(d.ArgumentValues),
		ArgumentType:     cloneStringMap(d.ArgumentType),
		ArgumentDefaults: cloneStringMap(d.ArgumentDefaults),
		RepeatableFlags:  append([]string(nil), d.RepeatableFlags...),
		WriteFlags:       append([]string(nil), d.WriteFlags...),
	}
}

func cloneStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func cloneStringSetMap(in map[string][]string) map[string][]string {
	if in == nil {
		return nil
	}
	out := make(map[string][]string, len(in))
	for key, values := range in {
		out[key] = append([]string(nil), values...)
	}
	return out
}

// The declarations migrated so far. Each row is written once here; the
// catalogue entry is versionCommandDecl.record() etc.
var (
	versionCommandDecl = cliCommandDecl{
		Name:          "version",
		Effect:        "read-only",
		Required:      []string{"no flags are required"},
		Optional:      []string{"-json"},
		Output:        "text; json when -json",
		SchemaVersion: versionResponseSchemaVersion,
		JSONContract:  "enveloped",
		SuccessShape:  "envelope",
	}

	workspaceFilesCommandDecl = cliCommandDecl{
		Name:          "workspace-files",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Output:        "json",
		SchemaVersion: "tei.cli.workspace-files/v0",
		JSONContract:  "enveloped",
	}

	settingsSheetsCommandDecl = cliCommandDecl{
		Name:          "settings-sheets",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Output:        "json; declared settings structure and value owner only, no current value, deployment configuration, or secret",
		SchemaVersion: "tei.cli.settings-sheets/v0",
		JSONContract:  "enveloped",
	}

	messagesCommandDecl = cliCommandDecl{
		Name:          "messages",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Output:        "json; declared message structure, source texts and delegated language columns only, no current translation or fallback result",
		SchemaVersion: "tei.cli.messages/v0",
		JSONContract:  "enveloped",
	}
)

// declaredCommandDecls returns the declarations the catalogue currently builds
// from, in the order they appear in commandCatalog(). It exists so a test can
// prove every declaration is used exactly once.
func declaredCommandDecls() []cliCommandDecl {
	return []cliCommandDecl{
		versionCommandDecl,
		workspaceFilesCommandDecl,
		settingsSheetsCommandDecl,
		messagesCommandDecl,
	}
}
