package main

// The parent `three-element` command dispatches to subcommands that parse their
// own FlagSets before the shared FlagSet exists, so the parent has no global
// flag grammar and `requiredFlags`/`optionalFlags` are empty on purpose. That
// left the machine-readable discovery with nothing to say about the flags a
// caller actually needs, and a caller had to read prose or guess (#6113).
//
// The table below says, for each subcommand, which flags it reads and which of
// those it cannot run without. It is advertised as a nested list rather than
// flattened into the parent's flag names, because the parent rejects a
// subcommand's flag: `tei three-element -model x` is not the grammar any
// subcommand implements.
//
// The table is checked against the implementation, not trusted:
// cli_three_element_discovery_test.go derives each subcommand's accepted set
// from the FlagSet that actually parses it (by reading its own `-h` listing)
// and requires the two to agree. A flag added to a subcommand and not to this
// table fails there, and so does a table entry the subcommand does not read.
type cliSubcommandRecord struct {
	Name string `json:"name"`
	// RequiredFlags cannot be omitted: the subcommand answers INVALID_ARGUMENT
	// and does not run.
	RequiredFlags []string `json:"requiredFlags"`
	// OptionalFlags are read when given and ignored when omitted.
	OptionalFlags []string `json:"optionalFlags"`
	// ConditionalRequirements states a flag that is required only in the
	// presence of another, as a sentence. A caller that needs the condition
	// cannot read it from the two name lists alone.
	ConditionalRequirements []string `json:"conditionalRequirements,omitempty"`
	// Output is the schemaVersion of this subcommand's success response.
	Output string `json:"output,omitempty"`
}

// threeElementSubcommands is the per-subcommand grammar of `tei three-element`.
// The order is the dispatch order in runThreeElementCommand.
var threeElementSubcommands = []cliSubcommandRecord{
	{
		Name:                    "dev-check",
		RequiredFlags:           []string{"model"},
		OptionalFlags:           []string{"rows", "rows-file", "rows-dsn", "db-limit", "persist", "gate"},
		ConditionalRequirements: []string{"at most one of -rows, -rows-file and -rows-dsn; omitting all three reads the default row count"},
		Output:                  "tei.cli.three-element.dev-check/v0",
	},
	{
		Name:                    "check-rows",
		RequiredFlags:           []string{"model"},
		OptionalFlags:           []string{"rows", "rows-file", "rows-dsn", "db-limit", "persist"},
		ConditionalRequirements: []string{"at most one of -rows, -rows-file and -rows-dsn; omitting all three reads the default row count"},
		Output:                  "tei.cli.three-element.check-rows/v0",
	},
	{
		Name:          "persistence",
		RequiredFlags: []string{"model"},
		OptionalFlags: []string{"persist"},
		Output:        "tei.cli.three-element.persistence/v0",
	},
	{
		Name:          "test-data",
		RequiredFlags: []string{"model"},
		OptionalFlags: []string{"rows"},
		Output:        "tei.cli.three-element.test-data/v0",
	},
	{
		Name:          "diagnose-progress",
		RequiredFlags: []string{"before", "after"},
		Output:        "tei.cli.three-element.diagnose-progress/v0",
	},
	{
		Name:          "diagnose",
		RequiredFlags: []string{"model"},
		Output:        "tei.cli.three-element.diagnose/v0",
	},
	{
		Name:          "validate",
		RequiredFlags: []string{"model"},
		Output:        "tei.cli.three-element.validate/v0",
	},
	{
		Name:          "crud",
		RequiredFlags: []string{"model"},
		Output:        "tei.cli.three-element.crud/v0",
	},
	{
		Name:          "crud-snapshot",
		RequiredFlags: []string{"model"},
		Output:        "tei.cli.three-element.crud-snapshot/v0",
	},
	{
		Name:          "crud-gaps",
		RequiredFlags: []string{"model"},
		Output:        "tei.cli.three-element.crud-gaps/v0",
	},
	{
		Name:          "crud-cell",
		RequiredFlags: []string{"model", "expected-fingerprint", "function", "data"},
		Output:        "tei.cli.three-element.crud-cell/v0",
	},
	{
		Name:          "cross-reference",
		RequiredFlags: []string{"model"},
		Output:        "tei.cli.three-element.cross-reference/v0",
	},
	{
		Name:          "diff",
		RequiredFlags: []string{"before", "after"},
		Output:        "tei.cli.three-element.diff/v0",
	},
	{
		Name:          "obligation-regression",
		RequiredFlags: []string{"before", "after"},
		OptionalFlags: []string{"gate"},
		Output:        "tei.cli.three-element.obligation-regression/v0",
	},
	{
		Name:          "obligations",
		RequiredFlags: []string{"model"},
		Output:        "tei.cli.three-element.obligations/v0",
	},
	{
		Name:          "impact",
		RequiredFlags: []string{"model", "subject-id", "subject-kind"},
		Output:        "tei.cli.three-element.impact/v0",
	},
	{
		Name:                    "merge",
		RequiredFlags:           []string{"base", "ours", "theirs"},
		OptionalFlags:           []string{"expected-base-fingerprint", "inputs"},
		ConditionalRequirements: []string{"-inputs replaces -base, -ours and -theirs; naming -inputs with any of them is refused"},
		Output:                  "tei.cli.three-element.merge/v0",
	},
	{
		Name:          "merge-currentness",
		RequiredFlags: []string{"proposal", "base", "ours", "theirs"},
		Output:        "tei.cli.three-element.merge-currentness/v0",
	},
	{
		Name:          "review-aggregate",
		RequiredFlags: []string{"merge"},
		OptionalFlags: []string{"review"},
		Output:        "tei.cli.three-element.review-aggregate/v0",
	},
	{
		Name:          "review-resolve",
		RequiredFlags: []string{"merge", "ours", "theirs"},
		OptionalFlags: []string{"review"},
		Output:        "tei.cli.three-element.review-resolve/v0",
	},
	{
		Name:          "history",
		RequiredFlags: []string{"model"},
		Output:        "tei.cli.three-element.history/v0",
	},
	{
		Name:          "claims",
		RequiredFlags: []string{"scope"},
		OptionalFlags: []string{"merge"},
		Output:        "tei.cli.three-element.claims/v0",
	},
	{
		Name:                    "rea-intake",
		RequiredFlags:           []string{"evidence"},
		OptionalFlags:           []string{"model", "mapping", "workspace", "before", "output"},
		ConditionalRequirements: []string{"-mapping requires -workspace"},
		Output:                  "tei.cli.three-element.rea-intake/v0",
	},
	{
		Name:          "rea-candidates",
		RequiredFlags: []string{"evidence"},
		OptionalFlags: []string{"output", "relation-id"},
		Output:        "tei.cli.three-element.rea-candidates/v0",
	},
	{
		Name:          "rea-compare",
		RequiredFlags: []string{"before", "after"},
		Output:        "tei.cli.three-element.rea-compare/v0",
	},
}

// threeElementSubcommandNames returns the subcommand names in dispatch order.
// It is read from the table, whose order the table's comment fixes to the
// dispatch order and whose agreement with the dispatch is checked by
// TestThreeElementSubcommandsMatchTheDispatch.
func threeElementSubcommandNames() []string {
	names := make([]string, 0, len(threeElementSubcommands))
	for _, sub := range threeElementSubcommands {
		names = append(names, sub.Name)
	}
	return names
}

// fillSubcommandSets attaches the per-subcommand grammar to the command that
// dispatches it. Only `three-element` has one today; a second parent command
// would need its own table rather than a guess derived from prose.
func fillSubcommandSets(commands []cliCommandRecord) {
	for i := range commands {
		if commands[i].Name != "three-element" {
			continue
		}
		commands[i].Subcommands = append([]cliSubcommandRecord(nil), threeElementSubcommands...)
	}
}
