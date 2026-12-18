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
	ResultShape      string
	Modes            []string
	ArgumentValues   map[string][]string
	ArgumentType     map[string]string
	ArgumentDefaults map[string]string
	RepeatableFlags  []string
	WriteFlags       []string
	// ResultEnvelope marks the commands that wrap their output in the shared
	// result envelope (#2354). It replaces the hand-written switch in cli_result.go
	// (C5).
	ResultEnvelope bool
	// SelfParsedRequiredFlags/SelfParsedOptionalFlags are the grammar of a command
	// that parses its own FlagSet. They feed the published record and
	// selfParsedFlagNames (C5).
	SelfParsedRequiredFlags []string
	SelfParsedOptionalFlags []string
	// AcceptedFlags is the whole flag set the shared FlagSet accepts for this command.
	// RequiredFlags/OptionalFlags in the published record and the runtime
	// allowlist are derived from it (C5).
	AcceptedFlags []string
	// EmptyStringGuards names the flags for which an explicit empty string is a
	// different claim than an omitted flag (a closed value set, an exact selector
	// or a fingerprint). The runtime guard is derived from this field (C5).
	EmptyStringGuards []string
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
		ResultShape:      d.ResultShape,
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
	// aelCommandDecl publishes the AEL entry point in the read-only discovery
	// catalogue. Effect "read-only" follows the catalogue's definition: it does
	// not change canonical meaning. `ael verify` executes the command
	// conditions the declaration names, so those commands can write; the Output
	// text states that boundary instead of hiding it.
	aelCommandDecl = cliCommandDecl{
		Name:          "ael",
		Effect:        "read-only",
		Required:      []string{"no flags are required"},
		Optional:      []string{"-root", "-declaration", "-format", "-fail-on", "-only"},
		Output:        "json (check: tei.ael.check/v0; verify: tei.ael.verify/v0); text when -format text. verify runs the declared command conditions in the repository root, so the effect on files is theirs, and the report names what it actually ran.",
		SchemaVersion: "tei.cli.ael/v0",
		JSONContract:  "plain",
	}

	versionCommandDecl = cliCommandDecl{
		Name:          "version",
		Effect:        "read-only",
		Required:      []string{"no flags are required"},
		Optional:      []string{"-json"},
		Output:        "text; json when -json",
		SchemaVersion: versionResponseSchemaVersion,
		JSONContract:  "enveloped",
		SuccessShape:  "envelope",

		AcceptedFlags: []string{"json"},
	}

	workspaceFilesCommandDecl = cliCommandDecl{
		Name:          "workspace-files",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Output:        "json",
		SchemaVersion: "tei.cli.workspace-files/v0",
		JSONContract:  "enveloped",

		EmptyStringGuards: []string{"workspace"},
		AcceptedFlags:     []string{"workspace"},

		ResultEnvelope: true,
	}

	settingsSheetsCommandDecl = cliCommandDecl{
		Name:          "settings-sheets",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Output:        "json; declared settings structure and value owner only, no current value, deployment configuration, or secret",
		SchemaVersion: "tei.cli.settings-sheets/v0",
		JSONContract:  "enveloped",

		EmptyStringGuards: []string{"workspace"},
		AcceptedFlags:     []string{"workspace"},

		ResultEnvelope: true,
	}

	messagesCommandDecl = cliCommandDecl{
		Name:          "messages",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Output:        "json; declared message structure, source texts and delegated language columns only, no current translation or fallback result",
		SchemaVersion: "tei.cli.messages/v0",
		JSONContract:  "enveloped",

		EmptyStringGuards: []string{"workspace"},
		AcceptedFlags:     []string{"workspace"},

		ResultEnvelope: true,
	}
)

var (
	deploymentStatusCommandDecl = cliCommandDecl{
		Name:          "deployment-status",
		Effect:        "read-only",
		Required:      []string{"-environment", "exactly one of -workspace or -world"},
		Optional:      []string{"-run: the durable deployment run to judge against the declaration", "-current: a fresh observation to compare with what the run last recorded; requires -run", "-plugin-lock: the current resolved Plugin Lock; requires -run, and compares the run's pinned plugin lock and runtime policy with the current declaration"},
		Output:        "json; with -plugin-lock the status carries pins (checked, both fingerprints, and drifts) and a step may become start-new-run",
		SchemaVersion: "tei.cli.deployment-status/v0",
		JSONContract:  "enveloped",

		SelfParsedRequiredFlags: []string{"environment"},
		SelfParsedOptionalFlags: []string{"run", "current", "plugin-lock", "workspace", "world"},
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

		SelfParsedRequiredFlags: []string{"workspace", "procedure"},
	}

	runPlanCommandDecl = cliCommandDecl{
		Name:            "run-plan",
		Effect:          "read-only",
		WriteFlags:      []string{"-execute"}, // -run-log alone only reads the journal.
		Required:        []string{"-workspace", "-run-plan"},
		Optional:        []string{"-input (repeatable, name=value)", "-business-date", "-time-zone", "-holidays", "-output-dsn", "-lifecycle", "-execute (with -run-log and -application: runs the plan)", "-operation-input (repeatable, name=value; the capability input names)", "-store-dsn (with -execute: applies the effects to a real database; writes business data)", "-store-confirm (with -store-dsn: the database name, must agree)", "-grant-env (with -execute: the environment whose grants authorize the run)", "-period-states", "-period-state-file", "-run-log", "-lookup-binding <Binding JSON: base URL, credential env name, timeout, lookup path>", "-lookup-document <published contract JSON>", "-lookup-operation <imported operation the lookup addresses>", "-lookup-key-template <identity of the earlier attempt's send; {operation} and {runKey}>", "-lookup-observed-means blocked|applied|not-applied (what an observed inquiry answer means for the earlier effect)"},
		Output:          "json; what a declared run plan would do, decided without running it; no operation runs and no run record is written, unless -execute says otherwise",
		SchemaVersion:   "tei.cli.run-plan/v0",
		JSONContract:    "enveloped",
		RepeatableFlags: []string{"-input", "-operation-input"},

		EmptyStringGuards: []string{"workspace", "run-plan", "input", "period-states", "period-state-file", "run-log", "business-date", "time-zone", "holidays", "output-dsn", "lifecycle", "execute", "application", "operation-input", "store-dsn", "store-confirm", "grant-env"},
		AcceptedFlags:     []string{"workspace", "run-plan", "input", "period-states", "period-state-file", "run-log", "business-date", "time-zone", "holidays", "output-dsn", "lifecycle", "execute", "application", "operation-input", "store-dsn", "store-confirm", "grant-env", "lookup-binding", "lookup-document", "lookup-operation", "lookup-key-template", "lookup-observed-means"},

		ResultEnvelope: true,
	}

	validateCommandDecl = cliCommandDecl{
		Name:          "validate",
		Effect:        "read-only",
		Required:      []string{"exactly one of -workspace or -world"},
		Optional:      []string{"-json"},
		Output:        "text; json when -workspace -json",
		SchemaVersion: "tei.cli.validate/v0",
		JSONContract:  "enveloped",

		AcceptedFlags: []string{"workspace", "world", "json"},
	}
)

var (
	recipesCommandDecl = cliCommandDecl{
		Name:          "recipes",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Optional:      []string{"-application"},
		Output:        "json; one composition per Data the standard derivation carries, with its declarations, its gaps and one next step",
		SchemaVersion: "tei.cli.recipes/v0",
		JSONContract:  "enveloped",

		EmptyStringGuards: []string{"workspace", "application"},
		AcceptedFlags:     []string{"workspace", "application"},

		ResultEnvelope: true,
	}

	externalCandidatesCommandDecl = cliCommandDecl{
		Name:          "external-candidates",
		Effect:        "read-only",
		Required:      []string{"-evidence-path", "-tool-version", "-observation-id", "-relation-id"},
		Optional:      []string{"-expected-evidence-id", "-expected-received-digest", "-expected-source-revision"},
		Output:        "json; saved local Evidence only, no remote path/disclosure authority",
		SchemaVersion: "tei.cli.external-candidates/v0",
		JSONContract:  "enveloped",

		EmptyStringGuards: []string{"expected-evidence-id", "expected-received-digest", "expected-source-revision"},
		AcceptedFlags:     []string{"evidence-path", "tool-version", "observation-id", "relation-id", "expected-evidence-id", "expected-received-digest", "expected-source-revision"},

		SelfParsedRequiredFlags: []string{"evidence-path", "tool-version", "observation-id", "relation-id"},
		SelfParsedOptionalFlags: []string{"expected-evidence-id", "expected-received-digest", "expected-source-revision"},
	}

	pluginRuntimePlanCommandDecl = cliCommandDecl{
		Name:          "plugin-runtime-plan",
		Effect:        "read-only",
		Required:      []string{"exactly one of -workspace or -world", "-environment", "-plugin-lock"},
		Output:        "json",
		SchemaVersion: "tei.cli.plugin-runtime-plan/v0",
		JSONContract:  "enveloped",

		EmptyStringGuards: []string{"workspace", "environment", "plugin-lock"},
		AcceptedFlags:     []string{"workspace", "world", "environment", "plugin-lock"},

		ResultEnvelope: true,
	}

	pluginPackageAdoptionCommandDecl = cliCommandDecl{
		Name:            "plugin-package-adoption",
		Effect:          "read-only",
		Required:        []string{"-package", "exactly one of -workspace or -world", "-environment"},
		Optional:        []string{"-expected-build-plan-fingerprint", "-signature", "-trusted-key (repeatable; requires -signature)", "-trusted-keys <trust-directory JSON (requires -signature)>", "-revocations <revocation list JSON (requires -signature; a listed key refuses the signature)>"},
		Output:          "json; whether the existing resolver would still resolve with this package and whether the environment already grants its permissions; not an install, enable or runtime grant",
		SchemaVersion:   "tei.cli.plugin-package-adoption/v0",
		RepeatableFlags: []string{"-trusted-key"},
		JSONContract:    "enveloped",

		AcceptedFlags: []string{"package", "workspace", "world", "environment", "expected-build-plan-fingerprint", "signature", "trusted-key", "trusted-keys", "revocations"},

		ResultEnvelope: true,
	}

	pluginPackageSwitchCommandDecl = cliCommandDecl{
		Name:            "plugin-package-switch",
		Effect:          "read-only",
		Required:        []string{"-current", "-target", "exactly one of -workspace or -world", "-environment"},
		Optional:        []string{"-signature (the target's sidecar)", "-trusted-key (repeatable; requires -signature)", "-trusted-keys <trust-directory JSON (requires -signature)>", "-revocations <revocation list JSON (requires -signature)>"},
		Output:          "json; what changes if this environment moved from the current package to the target package; not a switch, restart or rollback. Trust material answers the target's signature question and is reported in targetTrust beside the switch answer; it never moves switchable",
		SchemaVersion:   "tei.cli.plugin-package-switch/v0",
		RepeatableFlags: []string{"-trusted-key"},
		JSONContract:    "enveloped",

		AcceptedFlags: []string{"current", "target", "workspace", "world", "environment", "signature", "trusted-key", "trusted-keys", "revocations"},

		ResultEnvelope: true,
	}

	pluginCatalogSearchCommandDecl = cliCommandDecl{
		Name:          "plugin-catalog-search",
		Effect:        "read-only",
		Required:      []string{"exactly one of -workspace or -world"},
		Optional:      []string{"-plugin", "-version", "-capability-kind", "-capability-id", "-plugin-feature", "-database-provider", "-permission-kind", "-runtime", "-requires-plugin", "-term", "-catalog-limit"},
		Output:        "json; which declared plugins declare these capabilities, providers, features or dependencies; not a selection, resolution or acceptance",
		SchemaVersion: "tei.cli.plugin-catalog-search/v0",
		JSONContract:  "enveloped",

		AcceptedFlags: []string{"workspace", "world", "plugin", "version", "capability-kind", "capability-id", "plugin-feature", "database-provider", "permission-kind", "runtime", "requires-plugin", "term", "catalog-limit"},

		ResultEnvelope: true,
	}

	pluginPackageConformanceCommandDecl = cliCommandDecl{
		Name:            "plugin-package-conformance",
		Effect:          "read-only",
		Required:        []string{"-package", "exactly one of -workspace or -world", "-environment"},
		Optional:        []string{"-current", "-signature", "-trusted-key (repeatable; requires -signature)", "-trusted-keys <trust-directory JSON (requires -signature)>", "-revocations <revocation list JSON (requires -signature)>"},
		Output:          "json; an ordered report (bytes, signature, declaration, environment, comparison) that names the first stage to fix; composes the existing projections and adds no new refusal vocabulary",
		SchemaVersion:   "tei.cli.plugin-package-conformance/v0",
		RepeatableFlags: []string{"-trusted-key"},
		JSONContract:    "enveloped",

		AcceptedFlags: []string{"package", "current", "workspace", "world", "environment", "signature", "trusted-key", "trusted-keys", "revocations"},

		ResultEnvelope: true,
	}

	pluginDependencyClosureCommandDecl = cliCommandDecl{
		Name:          "plugin-dependency-closure",
		Effect:        "read-only",
		Required:      []string{"-package", "exactly one of -workspace or -world"},
		Output:        "json; the declared dependency closure of the package with every unsatisfied requirement and the path that reached it; uses the resolver's own version choice and adds no second selection",
		SchemaVersion: "tei.cli.plugin-dependency-closure/v0",
		JSONContract:  "enveloped",

		AcceptedFlags: []string{"package", "workspace", "world"},

		ResultEnvelope: true,
	}

	pluginVersionCompatibilityCommandDecl = cliCommandDecl{
		Name:          "plugin-version-compatibility",
		Effect:        "read-only",
		Required:      []string{"-package"},
		Output:        "json; one row per version axis (package format, payload, builder contract, build plan format, runtime kind, environment major) with what was compared and what was not; not a compatibility judgement about a running plugin",
		SchemaVersion: "tei.cli.plugin-version-compatibility/v0",
		JSONContract:  "enveloped",

		AcceptedFlags: []string{"package"},

		ResultEnvelope: true,
	}

	pluginDependencyCouplingCommandDecl = cliCommandDecl{
		Name:          "plugin-dependency-coupling",
		Effect:        "read-only",
		Required:      []string{"-package", "exactly one of -workspace or -world"},
		Output:        "json; for each resolved dependency, the capability keys it provides and the external requirements it drags in, so an author can see the vendor surface one plugin id binds them to; proposes no declaration change",
		SchemaVersion: "tei.cli.plugin-dependency-coupling/v0",
		JSONContract:  "enveloped",

		AcceptedFlags: []string{"package", "workspace", "world"},

		ResultEnvelope: true,
	}

	pluginCandidateSetCommandDecl = cliCommandDecl{
		Name:          "plugin-candidate-set",
		Effect:        "read-only",
		Required:      []string{"-package", "exactly one of -workspace or -world"},
		Optional:      []string{"-capability-kind and -capability-id (together; ask which plugins could provide a capability)"},
		Output:        "json; which catalog plugins could satisfy each declared requirement, and where the choice is still open; makes no choice and changes no existing resolution",
		SchemaVersion: "tei.cli.plugin-candidate-set/v0",
		JSONContract:  "enveloped",

		AcceptedFlags: []string{"package", "workspace", "world", "capability-kind", "capability-id"},

		ResultEnvelope: true,
	}
)

var (
	modelCatalogCommandDecl = cliCommandDecl{
		Name:          "model catalog",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Optional:      []string{"-namespace"},
		Output:        "json",
		SchemaVersion: "tei.cli.model/v0",
		JSONContract:  "enveloped",

		EmptyStringGuards: []string{"namespace"},

		SelfParsedRequiredFlags: []string{"workspace"},
		SelfParsedOptionalFlags: []string{"namespace"},
	}

	modelOverviewCommandDecl = cliCommandDecl{
		Name:          "model overview",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Optional:      []string{"-limit", "-expected-fingerprint"},
		Output:        "json",
		SchemaVersion: "tei.cli.model-overview/v0",
		JSONContract:  "enveloped",

		EmptyStringGuards: []string{"workspace", "expected-fingerprint"},

		SelfParsedRequiredFlags: []string{"workspace"},
		SelfParsedOptionalFlags: []string{"limit", "expected-fingerprint"},
	}

	modelLocateCommandDecl = cliCommandDecl{
		Name:          "model locate",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-subject-kind", "-subject-id"},
		Optional:      []string{"-limit", "-expected-fingerprint"},
		Output:        "json",
		SchemaVersion: "tei.cli.model-locate/v0",
		JSONContract:  "enveloped",

		EmptyStringGuards: []string{"workspace", "subject-kind", "subject-id", "expected-fingerprint"},

		SelfParsedRequiredFlags: []string{"workspace", "subject-kind", "subject-id"},
		SelfParsedOptionalFlags: []string{"limit", "expected-fingerprint"},
	}

	modelSearchCommandDecl = cliCommandDecl{
		Name:           "model search",
		Effect:         "read-only",
		Required:       []string{"-workspace"},
		Optional:       []string{"-term (required unless -kind is given)", "-kind", "-limit", "-offset"},
		Output:         "json",
		SchemaVersion:  "tei.cli.model-search/v0",
		JSONContract:   "enveloped",
		ArgumentValues: valueSets("model search"),
		ArgumentType:   valueTypes("model search"),

		EmptyStringGuards: []string{"workspace", "term", "kind"},

		SelfParsedRequiredFlags: []string{"workspace"},
		SelfParsedOptionalFlags: []string{"term", "kind", "limit", "offset"},
	}

	modelDocumentDraftCommandDecl = cliCommandDecl{
		Name:            "model document-draft",
		Effect:          "read-only",
		Required:        []string{"-workspace", "-subject-kind", "-subject-id"},
		Optional:        []string{"-relation-id", "-title"},
		Output:          "json",
		SchemaVersion:   "tei.cli.model-document-draft/v0",
		JSONContract:    "enveloped",
		RepeatableFlags: []string{"-section"},

		EmptyStringGuards: []string{"workspace", "subject-kind", "subject-id", "relation-id", "document-kind", "application"},

		SelfParsedRequiredFlags: []string{"workspace", "subject-kind", "subject-id"},
		SelfParsedOptionalFlags: []string{"relation-id", "title", "document-kind", "application", "frozen", "section", "model"},
	}

	modelDocumentReconcileCommandDecl = cliCommandDecl{
		Name:          "model document-reconcile",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-draft"},
		Output:        "json",
		SchemaVersion: "tei.cli.model-document-reconcile/v0",
		JSONContract:  "enveloped",

		EmptyStringGuards: []string{"workspace", "draft"},

		SelfParsedRequiredFlags: []string{"workspace", "draft"},
	}

	inspectCommandDecl = cliCommandDecl{
		Name:           "inspect",
		Effect:         "read-only",
		Required:       []string{"-workspace", "-subject-kind", "-subject-id"},
		Optional:       []string{"-expected-fingerprint"},
		Output:         "json",
		SchemaVersion:  "tei.cli.inspect/v0",
		JSONContract:   "enveloped",
		ArgumentValues: valueSets("inspect"),
		ArgumentType:   valueTypes("inspect"),

		EmptyStringGuards: []string{"subject-kind", "subject-id", "workspace", "expected-fingerprint"},
		AcceptedFlags:     []string{"workspace", "subject-kind", "subject-id", "expected-fingerprint"},
	}

	inspectRuleDependenciesCommandDecl = cliCommandDecl{
		Name:           "inspect-rule-dependencies",
		Effect:         "read-only",
		Required:       []string{"-workspace", "-subject-kind", "-subject-id"},
		Optional:       []string{"-expected-fingerprint"},
		Output:         "json; declared direct reads only, transitive dependencies unknown; not actual reads or disclosure authority",
		SchemaVersion:  cliRuleDependencySchema,
		JSONContract:   "enveloped",
		ArgumentValues: valueSets("inspect-rule-dependencies"),
		ArgumentType:   valueTypes("inspect-rule-dependencies"),

		EmptyStringGuards: []string{"workspace", "subject-kind", "subject-id", "expected-fingerprint"},
		AcceptedFlags:     []string{"workspace", "subject-kind", "subject-id", "expected-fingerprint"},
	}

	traceCommandDecl = cliCommandDecl{
		Name:             "trace",
		Effect:           "read-only",
		Required:         []string{"-workspace", "-scope", "-subject-kind", "-subject-id"},
		Optional:         []string{"-direction", "-mode", "-offset and -limit (full only)", "-expected-fingerprint"},
		Output:           "json",
		SchemaVersion:    "tei.cli.trace/v0",
		JSONContract:     "enveloped",
		ArgumentValues:   valueSets("trace"),
		ArgumentType:     valueTypes("trace"),
		ArgumentDefaults: valueDefaults("trace"),

		EmptyStringGuards: []string{"workspace", "scope", "subject-kind", "subject-id", "direction", "mode", "expected-fingerprint"},
		AcceptedFlags:     []string{"workspace", "scope", "subject-kind", "subject-id", "direction", "mode", "offset", "limit", "expected-fingerprint"},
	}

	okfBundleCommandDecl = cliCommandDecl{
		Name:          "okf-bundle",
		Effect:        "read-only",
		Required:      []string{"-root"},
		Optional:      []string{"-concept", "-workspace", "-expected-bundle-revision", "-max-file-bytes", "-max-bundle-bytes", "-max-concepts", "-project"},
		Output:        "json",
		SchemaVersion: "tei.cli.okf-bundle/v0",
		JSONContract:  "enveloped",
		Modes:         []string{"bundle", "concept"},

		EmptyStringGuards: []string{"root", "concept", "workspace", "expected-bundle-revision"},
		AcceptedFlags:     []string{"root", "concept", "workspace", "expected-bundle-revision", "max-file-bytes", "max-bundle-bytes", "max-concepts", "project"},

		ResultEnvelope: true,
	}

	sourceIndexCommandDecl = cliCommandDecl{
		Name:          "source-index",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Optional:      []string{"-subject-kind and -subject-id together"},
		Output:        "json",
		SchemaVersion: "tei.cli.source-index/v0",
		JSONContract:  "enveloped",
		Modes:         []string{"index", "subject"},

		EmptyStringGuards: []string{"workspace", "subject-kind", "subject-id"},
		AcceptedFlags:     []string{"workspace", "subject-kind", "subject-id"},

		ResultEnvelope: true,
	}

	projectIndexCommandDecl = cliCommandDecl{
		Name:          "project-index",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Optional:      []string{"-format text: the reading order, purposes, first documents, references and findings for a first-time reader", "-format markdown: a reading-order section a README can carry", "-json: the envelope spelling of -format json", "-trace <feature-id>: project one feature's hierarchy path, entries, files, requirements, incoming and outgoing references, reading position and findings instead of the whole map", "-recorded <map.json>: compare a recorded project-index map with the current projection"},
		Output:        "json; the feature tree, first-reading order, file ownership, declared and observed references, coverage, and findings from the Workspace's index.tei.md documents; an unindexed Workspace is a valid empty map, not an error. -format text writes the same projection for a reader. -format markdown writes a README section. -trace projects one feature's path; an unknown feature is an error, not an empty map. -recorded compares a recorded map with this projection; stale is not a process failure",
		SchemaVersion: "tei.cli.project-index/v0",
		JSONContract:  "enveloped",
		Modes:         []string{resultModeTrace},

		EmptyStringGuards: []string{"trace"},
		AcceptedFlags:     []string{"workspace", "format", "json", "trace"},

		ResultEnvelope: true,
	}

	knowledgeContextCommandDecl = cliCommandDecl{
		Name:           "knowledge-context",
		Effect:         "read-only",
		Required:       []string{"-workspace"},
		Optional:       []string{"-subject-kind", "-subject-id", "-disclose", "-expected-data-design-fingerprint", "-expected-disclosure-fingerprint"},
		Output:         "json",
		SchemaVersion:  "tei.cli.knowledge-context/v0",
		JSONContract:   "enveloped",
		Modes:          []string{"context", "disclosure"},
		ArgumentValues: valueSets("knowledge-context"),
		ArgumentType:   valueTypes("knowledge-context"),

		EmptyStringGuards: []string{"workspace", "subject-kind", "subject-id", "disclose", "expected-data-design-fingerprint", "expected-disclosure-fingerprint"},
		AcceptedFlags:     []string{"workspace", "subject-kind", "subject-id", "disclose", "expected-data-design-fingerprint", "expected-disclosure-fingerprint"},

		ResultEnvelope: true,
	}

	knowledgeQualifyCommandDecl = cliCommandDecl{
		Name:          "knowledge-qualify",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-subject-kind", "-subject-id", "-qualification-requirements"},
		Output:        "json",
		SchemaVersion: "tei.cli.knowledge-qualify/v0",
		JSONContract:  "enveloped",
		Modes:         []string{"qualification"},

		EmptyStringGuards: []string{"workspace", "subject-kind", "subject-id", "qualification-requirements"},
		AcceptedFlags:     []string{"workspace", "subject-kind", "subject-id", "qualification-requirements"},

		ResultEnvelope: true,
	}

	knowledgeReviewPlanCommandDecl = cliCommandDecl{
		Name:          "knowledge-review-plan",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-subject-kind", "-subject-id"},
		Optional:      []string{"-expected-review-plan-fingerprint"},
		Output:        "json",
		SchemaVersion: "tei.cli.knowledge-review-plan/v0",
		JSONContract:  "enveloped",
		Modes:         []string{"plan"},

		EmptyStringGuards: []string{"workspace", "subject-kind", "subject-id", "expected-review-plan-fingerprint"},
		AcceptedFlags:     []string{"workspace", "subject-kind", "subject-id", "expected-review-plan-fingerprint"},

		ResultEnvelope: true,
	}

	knowledgeReviewHandoffCommandDecl = cliCommandDecl{
		Name:          "knowledge-review-handoff",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-subject-kind", "-subject-id", "-qualification-requirements"},
		Optional:      []string{"-expected-review-handoff-fingerprint"},
		Output:        "json",
		SchemaVersion: "tei.cli.knowledge-review-handoff/v0",
		JSONContract:  "enveloped",
		Modes:         []string{"handoff"},

		EmptyStringGuards: []string{"workspace", "subject-kind", "subject-id", "qualification-requirements", "expected-review-handoff-fingerprint"},
		AcceptedFlags:     []string{"workspace", "subject-kind", "subject-id", "qualification-requirements", "expected-review-handoff-fingerprint"},

		ResultEnvelope: true,
	}

	knowledgeReviewDiscloseCommandDecl = cliCommandDecl{
		Name:          "knowledge-review-disclose",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-subject-kind", "-subject-id", "-review-handoff"},
		Optional:      []string{"-expected-review-handoff-fingerprint", "-expected-disclosure-fingerprint"},
		Output:        "json",
		SchemaVersion: "tei.cli.knowledge-review-disclose/v0",
		JSONContract:  "enveloped",
		Modes:         []string{"disclosure"},

		EmptyStringGuards: []string{"workspace", "subject-kind", "subject-id", "review-handoff", "expected-review-handoff-fingerprint", "expected-disclosure-fingerprint"},
		AcceptedFlags:     []string{"workspace", "subject-kind", "subject-id", "review-handoff", "expected-review-handoff-fingerprint", "expected-disclosure-fingerprint"},

		ResultEnvelope: true,
	}

	knowledgeDataDesignCandidateReviewCommandDecl = cliCommandDecl{
		Name:           "knowledge-data-design-candidate-review",
		Effect:         "read-only",
		Required:       []string{"-workspace", "-subject-kind", "-subject-id", "-data-design-candidate-kind", "-data-design-candidate-fingerprint"},
		Optional:       []string{"-expected-data-design-fingerprint", "-expected-data-design-candidate-evidence-requirement-fingerprint", "-expected-data-design-candidate-review-fingerprint"},
		Output:         "json",
		SchemaVersion:  "tei.cli.knowledge-data-design-candidate-review/v0",
		JSONContract:   "enveloped",
		Modes:          []string{"review"},
		ArgumentValues: valueSets("knowledge-data-design-candidate-review"),
		ArgumentType:   valueTypes("knowledge-data-design-candidate-review"),

		EmptyStringGuards: []string{"workspace", "subject-kind", "subject-id", "data-design-candidate-kind", "data-design-candidate-fingerprint", "expected-data-design-fingerprint", "expected-data-design-candidate-evidence-requirement-fingerprint", "expected-data-design-candidate-review-fingerprint"},
		AcceptedFlags:     []string{"workspace", "subject-kind", "subject-id", "data-design-candidate-kind", "data-design-candidate-fingerprint", "expected-data-design-fingerprint", "expected-data-design-candidate-evidence-requirement-fingerprint", "expected-data-design-candidate-review-fingerprint"},

		ResultEnvelope: true,
	}

	operationsTimelineCommandDecl = cliCommandDecl{
		Name:           "operations-timeline",
		Effect:         "read-only",
		Required:       []string{"at least one of -run-log, -effect-journal, -access-journal, -issue-log or -operation-log"},
		Optional:       []string{"-find with -find-kind", "no record path is required twice", "no -workspace: the records are named by path"},
		Output:         "json",
		SchemaVersion:  "tei.cli.operations-timeline/v0",
		JSONContract:   "enveloped",
		ArgumentValues: valueSets("operations-timeline"),
		ArgumentType:   valueTypes("operations-timeline"),

		SelfParsedOptionalFlags: []string{"run-log", "effect-journal", "access-journal", "issue-log", "operation-log", "find-kind", "find"},
	}

	decideCommandDecl = cliCommandDecl{
		Name:          "decide",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-operator"},
		Optional:      []string{"-values", "-records", "-format"},
		Output:        "text; json when -format json; a Markdown page of one record's answer when -format markdown",
		SchemaVersion: decideResponseSchemaVersion,
		JSONContract:  "enveloped",

		AcceptedFlags: []string{"workspace", "operator", "values", "records", "format"},
	}

	decisionsCommandDecl = cliCommandDecl{
		Name:          "decisions",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Optional:      []string{"-operator", "-format"},
		Output:        "text; json when -format json; a Markdown page when -format markdown; a Mermaid diagram when -format mermaid",
		SchemaVersion: decisionsResponseSchemaVersion,
		JSONContract:  "enveloped",

		AcceptedFlags: []string{"workspace", "operator", "format"},
	}

	requirementsCommandDecl = cliCommandDecl{
		Name:          "requirements",
		Effect:        "read-only",
		Required:      []string{"exactly one of -workspace or -world"},
		Output:        "json",
		SchemaVersion: "tei.cli.requirements/v0",
		JSONContract:  "enveloped",
		ResultShape:   "array",

		EmptyStringGuards: []string{"workspace"},
		AcceptedFlags:     []string{"workspace", "world"},

		ResultEnvelope: true,
	}

	pluginLockCommandDecl = cliCommandDecl{
		Name:           "plugin-lock",
		Effect:         "read-only",
		Required:       []string{"exactly one of -workspace or -world"},
		Optional:       []string{"-environment", "-out", "-pin-generator (requires -out)"},
		Output:         "json",
		SchemaVersion:  "tei.cli.plugin-lock/v0",
		JSONContract:   "enveloped",
		Modes:          []string{"", "environment"},
		WriteFlags:     []string{"-out"},
		ArgumentValues: valueSets("plugin-lock"),

		EmptyStringGuards: []string{"workspace", "environment", "out", "pin-generator"},
		AcceptedFlags:     []string{"workspace", "world", "environment", "out", "pin-generator"},

		ResultEnvelope: true,
	}

	pluginResolveCommandDecl = cliCommandDecl{
		Name:          "plugin-resolve",
		Effect:        "read-only",
		Required:      []string{"exactly one of -workspace or -world", "-environment"},
		Optional:      []string{"-plugin-lock", "-diagnostic-candidates"},
		Output:        "json",
		SchemaVersion: "tei.cli.plugin-resolve/v0",
		JSONContract:  "enveloped",
		Modes:         []string{"", "unvalidated-candidates"},

		EmptyStringGuards: []string{"workspace", "environment", "plugin-lock"},
		AcceptedFlags:     []string{"workspace", "world", "environment", "plugin-lock", "diagnostic-candidates"},

		ResultEnvelope: true,
	}

	pluginInventoryCommandDecl = cliCommandDecl{
		Name:          "plugin-inventory",
		Effect:        "read-only",
		Required:      []string{"exactly one of -workspace or -world", "-environment"},
		Optional:      []string{"-plugin-lock", "-plugin", "-diagnose"},
		Output:        "json; current environment inventory is a read-only projection, not runtime authorization",
		SchemaVersion: "tei.cli.plugin-inventory/v0",
		JSONContract:  "enveloped",
		Modes:         []string{"", "detail", "diagnose"},

		AcceptedFlags: []string{"workspace", "world", "environment", "plugin-lock", "plugin", "diagnose"},

		ResultEnvelope: true,
	}

	pluginPlanRecheckCommandDecl = cliCommandDecl{
		Name:           "plugin-plan-recheck",
		Effect:         "read-only",
		Required:       []string{"-plan", "-workspace or -world"},
		Optional:       []string{"-plugin-lock (a plan made with this lock needs it)", "-target-lock (an update plan needs the same target lock)", "-source-index (when recorded provenance is source-index)"},
		Output:         "json; whether the facts a recorded plan was made from still hold, naming every field that moved; a movement is not an error",
		SchemaVersion:  "tei.cli.plugin-plan-recheck/v1",
		JSONContract:   "enveloped",
		AcceptedFlags:  []string{"plan", "workspace", "world", "plugin-lock", "target-lock", "source-index"},
		ResultEnvelope: true,
	}

	pluginPlanCommandDecl = cliCommandDecl{
		Name:           "plugin-plan",
		Effect:         "read-only",
		Required:       []string{"exactly one of -workspace or -world", "-environment", "-action", "-plugin"},
		Optional:       []string{"-plugin-lock", "-target-lock (update only)", "-source-index (supplied to reproduce the plan snapshot)"},
		Output:         "json; a read-only preview for an explicit edit to the environment selection; does not edit Source or the shared lock",
		SchemaVersion:  "tei.cli.plugin-plan/v1",
		JSONContract:   "enveloped",
		ArgumentValues: valueSets("plugin-plan"),
		ArgumentType:   valueTypes("plugin-plan"),
		AcceptedFlags:  []string{"workspace", "world", "environment", "action", "plugin", "plugin-lock", "target-lock", "source-index"},
		ResultEnvelope: true,
	}

	pluginPackageSignCommandDecl = cliCommandDecl{
		Name:          "plugin-package-sign",
		Effect:        "read-only",
		Required:      []string{"-package", "-publisher", "-key", "-out"},
		Optional:      []string{"-signed-at (RFC3339; omitted means now (UTC), a record and never a check)"},
		Output:        "json; the sidecar this command wrote and what a consumer needs to check it (the public key fingerprint, never the private key); the sidecar itself is written to -out and an existing file is never overwritten",
		SchemaVersion: "tei.cli.plugin-package-sign/v0",
		JSONContract:  "enveloped",
		WriteFlags:    []string{"-out"},
		// The convergence adds the P0-2 declaration fields to the command main
		// gained before they existed: one accepted set drives the parser,
		// catalogue and completion, and the envelope answer is declared here.
		AcceptedFlags:  []string{"package", "publisher", "key", "out", "signed-at"},
		ResultEnvelope: true,
	}

	pluginTrustDirectoryCommandDecl = cliCommandDecl{
		Name:            "plugin-trust-directory",
		Effect:          "read-only",
		Required:        []string{"-out"},
		Optional:        []string{"-from (an existing canonical trust directory to carry forward)", "-entry publisher=hexkey (repeatable)", "-added-at (RFC3339; omitted means now (UTC), a record and never a check)"},
		Output:          "json; the canonical trust-directory document this command wrote and the pairs it added. It records the caller's own trust claims; it does not decide who is trustworthy",
		SchemaVersion:   "tei.cli.plugin-trust-directory/v0",
		JSONContract:    "enveloped",
		WriteFlags:      []string{"-out"},
		RepeatableFlags: []string{"-entry"},
		// The convergence adds the P0-2 declaration fields: one accepted set
		// drives the shared parser, catalogue and completion, and the envelope
		// answer is declared here rather than in a second switch.
		AcceptedFlags:  []string{"out", "from", "entry", "added-at"},
		ResultEnvelope: true,
	}

	pluginRevocationListCommandDecl = cliCommandDecl{
		Name:            "plugin-revocation-list",
		Effect:          "read-only",
		Required:        []string{"-out"},
		Optional:        []string{"-from (an existing canonical revocation list to carry forward)", "-revoked-key hex or publisher=hex (repeatable)", "-revoked-at (RFC3339; omitted means now (UTC), a record and never a check)"},
		Output:          "json; the canonical revocation-list document this command wrote and the keys it added. It records withdrawals the caller declared; it does not decide that a key is unusable now",
		SchemaVersion:   "tei.cli.plugin-revocation-list/v0",
		JSONContract:    "enveloped",
		WriteFlags:      []string{"-out"},
		RepeatableFlags: []string{"-revoked-key"},
		AcceptedFlags:   []string{"out", "from", "revoked-key", "revoked-at"},
		ResultEnvelope:  true,
	}

	pluginPackageVerifyCommandDecl = cliCommandDecl{
		Name:            "plugin-package-verify",
		Effect:          "read-only",
		Required:        []string{"-package"},
		Optional:        []string{"-expected-build-plan-fingerprint", "-expected-definition-fingerprint", "-expected-artifact-digest", "-signature", "-trusted-key (repeatable; requires -signature)", "-trusted-keys <trust-directory JSON (requires -signature)>", "-revocations <revocation list JSON (requires -signature; a listed key refuses the signature)>"},
		Output:          "json; a byte-level package observation, not a build, publication, conformance or runtime grant; -signature checks a publisher sidecar and reports it in the signature field with the key binding when trusted keys were supplied, and no -signature keeps publisher-signature in notEstablished",
		SchemaVersion:   "tei.cli.plugin-package-verify/v0",
		JSONContract:    "enveloped",
		RepeatableFlags: []string{"-trusted-key"},

		AcceptedFlags: []string{"package", "expected-build-plan-fingerprint", "expected-definition-fingerprint", "expected-artifact-digest", "signature", "trusted-key", "trusted-keys", "revocations"},

		ResultEnvelope: true,
	}

	pluginPackageMaterializeCommandDecl = cliCommandDecl{
		Name:          "plugin-package-materialize",
		Effect:        "read-only",
		Required:      []string{"-build-intent", "-build-catalog", "-out"},
		Optional:      []string{"-write (default true; false is a dry run that still verifies)"},
		Output:        "json; the canonical SB-1 bytes written, the plan they were derived from, and an independent re-read of the file; not a build execution, publication or runtime grant",
		SchemaVersion: "tei.cli.plugin-package-materialize/v0",
		JSONContract:  "enveloped",
		WriteFlags:    []string{"-out"},

		AcceptedFlags: []string{"build-intent", "build-catalog", "out", "write"},

		ResultEnvelope: true,
	}

	reaEvidenceCommandDecl = cliCommandDecl{
		Name:          "rea-evidence",
		Effect:        "read-only",
		Required:      []string{"-analysis-output"},
		Optional:      []string{"-provider-version", "-view", "-request", "-expected-evidence-id", "-expected-evidence-fingerprint", "-expected-source-revision", "-request-out", "-tool-path"},
		Output:        "json",
		SchemaVersion: "tei.cli.rea-evidence/v0",
		JSONContract:  "enveloped",
		Modes:         []string{"evidence", "request", "view", "request-view"},
		WriteFlags:    []string{"-request-out"},

		AcceptedFlags: []string{"analysis-output", "view", "request", "provider-version", "expected-evidence-id", "expected-evidence-fingerprint", "expected-source-revision", "request-out", "tool-path"},

		ResultEnvelope: true,
	}

	adoptionPlanCommandDecl = cliCommandDecl{
		Name:            "adoption-plan",
		Effect:          "read-only",
		Required:        []string{"-workspace", "-observed"},
		Optional:        []string{"-aspect: tables for Data coverage (default), relations for foreign-key coverage, stages for the release-plan phase each object sits in, progress for a before/after comparison, next-actions for what a caller can do now, overview for several databases at once (repeat -observed), external-evidence for the analyzer candidates attached to the observed tables, model-candidate for the projection's candidate model per observed table", "-previous: the earlier snapshot -aspect progress compares against", "-candidate-set: the typed REA CandidateSet/v0 JSON -aspect external-evidence attaches", "-format text: one line per object for -aspect tables, relations and next-actions; the other aspects stay JSON because their meaning is in the field names"},
		Output:          "json; one row per observed table or foreign key with its accepted-coverage state and smallest next increment; no Source, database or World change. -format text writes the same tables, relations or next-actions report as one line per object, for a person",
		SchemaVersion:   "tei.cli.adoption-plan/v0",
		JSONContract:    "enveloped",
		Modes:           []string{resultModeAdoptionTables, resultModeAdoptionRelations, resultModeAdoptionStages, resultModeAdoptionProgress, resultModeAdoptionActions, resultModeAdoptionOverview, resultModeAdoptionEvidence, resultModeAdoptionModel},
		ArgumentValues:  valueSets("adoption-plan"),
		ArgumentType:    valueTypes("adoption-plan"),
		RepeatableFlags: []string{"-observed"},

		EmptyStringGuards: []string{"workspace", "observed", "aspect", "previous", "candidate-set"},
		AcceptedFlags:     []string{"workspace", "observed", "aspect", "previous", "candidate-set"},

		ResultEnvelope: true,
	}
)

var (
	viewCommandDecl = cliCommandDecl{
		Name:             "view",
		Effect:           "read-only",
		Required:         []string{"-workspace", "-application"},
		Optional:         []string{"-format: text|json for -application alone or -package; text|json|html|xlsx|pdf for -environment with -pattern (print rejected; the media carry the read values); text|json|html|print|xlsx|pdf for a record, header-detail or browse -pattern; text|json for a command -pattern; a declared print-template whose asset is an XLSX workbook is used as the workbook's own form for -format xlsx and the document's field values fill the cells the asset names beside their labels", "at most one of -pattern, -package, -command", "-input and -execute with -command", "-reference-store with -execute", "-postgres-store with -execute: apply the declared effect to a real PostgreSQL database through the generic save mechanism; the DSN comes from TEI_COMMAND_STORE_PG_DSN", "-period-state with -execute", "-row-limit with -environment and a browse -pattern: how many rows the report keeps (default 200, 0 keeps every row); rows beyond it are counted, not kept", "-allow-capability with -execute", "-operation-log with -execute", "-lifecycle-state and -lifecycle-command with -execute", "-lifecycle-owner and -lifecycle-generation with -lifecycle-state", "-lifecycle-takeover with -lifecycle-state and -lifecycle-command", "-report-book and -report-font with -format pdf; -report-font names a .ttf the caller supplies and licenses", "-report-template-place with -format xlsx; -report-template-place below fills each field's value into the cell under the label that names it; right is the default", "-report-issued-at with a media format records the issuance of the rendered bytes and the face that carried the text", "-report-inquiry prints the delivery inquiry instead of rendering a medium; with -report-delivery-id, -report-delivery-chain and -report-issuance-chain"},
		Output:           "text; json when -format json; html when -format html; print when -format print; an XLSX workbook when -format xlsx; a PDF when -format pdf (a successful medium is written to stdout as its own bytes with no envelope; a refused medium, like every other failure, is the JSON envelope on stdout with ok:false). A PDF that must carry text outside the built-in faces needs -report-font, because TEI embeds no font of its own",
		SchemaVersion:    "tei.cli.view/v0",
		JSONContract:     "enveloped",
		ArgumentValues:   valueSets("view"),
		ArgumentType:     valueTypes("view"),
		ArgumentDefaults: valueDefaults("view"),
		RepeatableFlags:  []string{"-input", "-allow-capability"},
		WriteFlags:       []string{"-operation-log", "-lifecycle-state"},

		AcceptedFlags: []string{"workspace", "application", "pattern", "package", "format", "command", "input", "execute", "reference-store", "postgres-store", "period-state", "row-limit", "allow-capability", "operation-log", "lifecycle-state", "lifecycle-command", "lifecycle-owner", "lifecycle-generation", "lifecycle-takeover", "environment", "report-book", "report-font", "report-template-place", "report-issued-at", "report-inquiry", "report-delivery-id", "report-delivery-chain", "report-issuance-chain"},
	}

	worldCommandDecl = cliCommandDecl{
		Name:         "world",
		Effect:       "read-only",
		Required:     []string{"exactly one of -workspace or -world"},
		Output:       "json",
		JSONContract: "raw",

		AcceptedFlags: []string{"workspace", "world"},
	}

	graphCommandDecl = cliCommandDecl{
		Name:     "graph",
		Effect:   "read-only",
		Required: []string{"exactly one of -figure, -graph-op or -edit", "-workspace or -diagram for projection or walks (-diagram supports walks only)"},
		Optional: []string{
			"-layout", "-width", "-height", "-padding", "-declarations (with -layout geo or timeline: a JSON file naming the CRS, axis order, clock, positions and instants)", "-direction", "-depth", "-max-depth", "-max-paths",
			"neighborhood and reachable require -subject-kind and -subject-id",
			"paths requires -subject-kind, -subject-id, -to-subject-kind, -to-subject-id and positive -max-depth and -max-paths",
			"induced requires -nodes <kind>:<id> (comma-separated, repeatable); degrees takes no selectors",
			"-scope is required with -diagram; use Workspace trace kinds with -workspace and three-element kinds with -diagram",
			"-placement", "-layout-ops", "-intent",
		},
		Output:          "json; with -figure, the typed candidate graph projected into one figure, with the losses that figure cannot show and, when -layout is given, the coordinates for the requested canvas; with -graph-op, one walk (degrees, neighborhood, reachable, paths, induced) with the edges it could not follow; with -edit, either the edited placement (presentation only, projection fingerprint unchanged) or a semantic proposal carrying sourceWrites:[] and accepted:false; the typed graph is read in the scope -scope names (default reference-observation from a Workspace; -diagram reads a document draft's three-element diagram and requires -scope) and projections and walks echo result.scope; no Source, World or Acceptance change",
		SchemaVersion:   "tei.cli.graph/v1",
		JSONContract:    "enveloped",
		ArgumentValues:  valueSets("graph"),
		ArgumentType:    valueTypes("graph"),
		RepeatableFlags: []string{"-nodes"},

		EmptyStringGuards: []string{"workspace", "figure", "layout", "width", "height", "padding", "declarations", "graph-op", "to-subject-kind", "to-subject-id", "direction", "depth", "max-depth", "max-paths", "nodes", "subject-kind", "subject-id", "scope", "diagram", "edit", "placement", "layout-ops", "intent"},
		AcceptedFlags:     []string{"workspace", "figure", "layout", "width", "height", "padding", "declarations", "graph-op", "to-subject-kind", "to-subject-id", "direction", "depth", "max-depth", "max-paths", "nodes", "subject-kind", "subject-id", "scope", "diagram", "edit", "placement", "layout-ops", "intent"},

		ResultEnvelope: true,
	}
)

var (
	operationsManualCommandDecl = cliCommandDecl{
		Name:          "operations-manual",
		Effect:        "read-only",
		Required:      []string{"-root", "-workspace"},
		Optional:      []string{"-governance-workspace"},
		Output:        "json; manuals read as knowledge assets, bidirectional consistency checks, specification candidates, generated scenario proposals and the grounds a generative assistant may answer from; every proposal is a proposal; -governance-workspace adds a second read-only comparison with the regulation governance model (validations and decision tables); the command takes no -world because the manuals are compared with the Workspace's derived meaning",
		SchemaVersion: "tei.cli.operations-manual/v0",
		JSONContract:  "enveloped",

		EmptyStringGuards: []string{"root", "workspace", "governance-workspace"},
		AcceptedFlags:     []string{"root", "workspace", "governance-workspace"},

		ResultEnvelope: true,
	}

	artifactStatusCommandDecl = cliCommandDecl{
		Name:                    "artifact-status",
		Effect:                  "read-only",
		Required:                []string{"-workspace", "-application", "-published"},
		Output:                  "json; the differences between a published artifact set and the set the current declaration derives, and one repair candidate or the current-set fact that leaves each difference without one; not a publication and not a consumer read",
		SchemaVersion:           "tei.cli.artifact-status/v0",
		JSONContract:            "enveloped",
		SelfParsedRequiredFlags: []string{"workspace", "application", "published"},
	}

	pluginLockStatusCommandDecl = cliCommandDecl{
		Name:                    "plugin-lock-status",
		Effect:                  "read-only",
		Required:                []string{"-environment", "-plugin-lock", "exactly one of -workspace or -world"},
		Output:                  "json; the differences between a recorded Plugin Lock and the selection the current declaration resolves to, and one new-lock candidate or the current-declaration fact that leaves each difference without one; not a lock issuance and not a host state observation",
		SchemaVersion:           "tei.cli.plugin-lock-status/v0",
		JSONContract:            "enveloped",
		SelfParsedRequiredFlags: []string{"environment", "plugin-lock"},
		SelfParsedOptionalFlags: []string{"workspace", "world"},
	}

	settingsStatusCommandDecl = cliCommandDecl{
		Name:                    "settings-status",
		Effect:                  "read-only",
		Required:                []string{"-workspace", "-values"},
		Optional:                []string{"-secret-delivery: handle|file|environment; omit when the deployment declared no channel"},
		Output:                  "json; the startup settings check for one deployment configuration observation, the declared rules it breaks, and one candidate action or the declaration fact that leaves each finding without one; not a deployment read and not an application start",
		SchemaVersion:           "tei.cli.settings-status/v0",
		JSONContract:            "enveloped",
		SelfParsedRequiredFlags: []string{"workspace", "values"},
		SelfParsedOptionalFlags: []string{"secret-delivery"},
	}

	sourceStatusCommandDecl = cliCommandDecl{
		Name:                    "source-status",
		Effect:                  "read-only",
		Required:                []string{"-workspace", "-recorded"},
		Output:                  "json; the differences between a recorded Source Index and the current managed Source bytes, and one refresh candidate or the fact that leaves each difference without one; not a re-index and not a consumer read",
		SchemaVersion:           "tei.cli.source-status/v0",
		JSONContract:            "enveloped",
		SelfParsedRequiredFlags: []string{"workspace", "recorded"},
	}

	lifecycleStatusCommandDecl = cliCommandDecl{
		Name:                    "lifecycle-status",
		Effect:                  "read-only",
		Required:                []string{"-workspace"},
		Optional:                []string{"-environment", "-run", "-current (requires -run)", "-application with -published", "-plugin-lock (requires -environment)", "-values", "-secret-delivery", "-recorded", "-fail-on-stale: exit 3 when the rolled-up status is not current"},
		Output:                  "json; the lifecycle domains whose inputs were supplied, each with its own status/detail/counts, and a rolled-up status; domains without inputs are listed as not-checked. Not a periodic runner and not a health claim",
		SchemaVersion:           "tei.cli.lifecycle-status/v0",
		JSONContract:            "enveloped",
		SelfParsedRequiredFlags: []string{"workspace"},
		SelfParsedOptionalFlags: []string{"environment", "run", "current", "application", "published", "plugin-lock", "values", "secret-delivery", "recorded", "fail-on-stale"},
	}
)

// declaredCommandDecls returns the declarations the catalogue currently builds
// from, in the order they appear in commandCatalog(). It exists so a test can
// prove every declaration is used exactly once.
func declaredCommandDecls() []cliCommandDecl {
	return []cliCommandDecl{
		adoptionPlanCommandDecl,
		artifactStatusCommandDecl,
		businessProcedureCommandDecl,
		decideCommandDecl,
		decisionsCommandDecl,
		deploymentStatusCommandDecl,
		externalCandidatesCommandDecl,
		graphCommandDecl,
		inspectCommandDecl,
		inspectRuleDependenciesCommandDecl,
		knowledgeContextCommandDecl,
		knowledgeDataDesignCandidateReviewCommandDecl,
		knowledgeQualifyCommandDecl,
		knowledgeReviewDiscloseCommandDecl,
		knowledgeReviewHandoffCommandDecl,
		knowledgeReviewPlanCommandDecl,
		lifecycleStatusCommandDecl,
		messagesCommandDecl,
		modelCatalogCommandDecl,
		modelDocumentDraftCommandDecl,
		modelDocumentReconcileCommandDecl,
		modelLocateCommandDecl,
		modelOverviewCommandDecl,
		modelSearchCommandDecl,
		okfBundleCommandDecl,
		operationsManualCommandDecl,
		operationsTimelineCommandDecl,
		pluginCandidateSetCommandDecl,
		pluginCatalogSearchCommandDecl,
		pluginDependencyClosureCommandDecl,
		pluginDependencyCouplingCommandDecl,
		pluginInventoryCommandDecl,
		pluginLockCommandDecl,
		pluginLockStatusCommandDecl,
		pluginPackageAdoptionCommandDecl,
		pluginPackageConformanceCommandDecl,
		pluginPackageMaterializeCommandDecl,
		pluginPackageSwitchCommandDecl,
		pluginPackageVerifyCommandDecl,
		pluginPackageSignCommandDecl,
		pluginPlanCommandDecl,
		pluginPlanRecheckCommandDecl,
		pluginResolveCommandDecl,
		pluginRuntimePlanCommandDecl,
		pluginTrustDirectoryCommandDecl,
		pluginRevocationListCommandDecl,
		pluginVersionCompatibilityCommandDecl,
		projectIndexCommandDecl,
		reaEvidenceCommandDecl,
		recipesCommandDecl,
		requirementsCommandDecl,
		runPlanCommandDecl,
		settingsSheetsCommandDecl,
		settingsStatusCommandDecl,
		sourceIndexCommandDecl,
		sourceStatusCommandDecl,
		threeElementCommandDecl,
		traceCommandDecl,
		validateCommandDecl,
		versionCommandDecl,
		viewCommandDecl,
		workspaceFilesCommandDecl,
		worldCommandDecl,
	}
}
