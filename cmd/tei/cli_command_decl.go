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

var (
	deploymentStatusCommandDecl = cliCommandDecl{
		Name:          "deployment-status",
		Effect:        "read-only",
		Required:      []string{"-environment", "exactly one of -workspace or -world"},
		Optional:      []string{"-run: the durable deployment run to judge against the declaration", "-current: a fresh observation to compare with what the run last recorded; requires -run"},
		Output:        "json",
		SchemaVersion: "tei.cli.deployment-status/v0",
		JSONContract:  "enveloped",
	}

	threeElementCommandDecl = cliCommandDecl{
		Name:          "three-element",
		Effect:        "read-only",
		Required:      []string{"a subcommand: dev-check|diagnose-progress|check-rows|persistence|test-data|diagnose|validate|crud|crud-snapshot|crud-cell|cross-reference|diff|obligation-regression|obligations|impact|merge|rea-intake|rea-candidates|rea-compare"},
		Optional:      []string{"flags are specific to each subcommand; consult its help"},
		Output:        "json",
		SchemaVersion: "tei.cli.three-element/v0",
		JSONContract:  "enveloped",
	}

	businessProcedureCommandDecl = cliCommandDecl{
		Name:          "business-procedure",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-procedure"},
		Output:        "json; one-level business procedure projected read-only; every Function reference resolves to one declared target and its Source, or is reported unresolved",
		SchemaVersion: "tei.cli.business-procedure/v0",
		JSONContract:  "enveloped",
	}

	runPlanCommandDecl = cliCommandDecl{
		Name:          "run-plan",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-run-plan"},
		Optional:      []string{"-input (repeatable, name=value)", "-business-date", "-time-zone", "-holidays", "-output-dsn", "-lifecycle", "-execute (with -run-log and -application: runs the plan)", "-operation-input (repeatable, name=value; the capability input names)", "-store-dsn (with -execute: applies the effects to a real database; writes business data)", "-store-confirm (with -store-dsn: the database name, must agree)", "-grant-env (with -execute: the environment whose grants authorize the run)", "-period-states", "-period-state-file", "-run-log"},
		Output:        "json; what a declared run plan would do, decided without running it; no operation runs and no run record is written, unless -execute says otherwise",
		SchemaVersion: "tei.cli.run-plan/v0",
		JSONContract:  "enveloped",
	}

	validateCommandDecl = cliCommandDecl{
		Name:          "validate",
		Effect:        "read-only",
		Required:      []string{"exactly one of -workspace or -world"},
		Optional:      []string{"-json"},
		Output:        "text; json when -workspace -json",
		SchemaVersion: "tei.cli.validate/v0",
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
		deploymentStatusCommandDecl,
		threeElementCommandDecl,
		businessProcedureCommandDecl,
		runPlanCommandDecl,
		validateCommandDecl,
	}
}
