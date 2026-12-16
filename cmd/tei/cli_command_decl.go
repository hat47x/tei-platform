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
		Optional:      []string{"-run: the durable deployment run to judge against the declaration", "-current: a fresh observation to compare with what the run last recorded; requires -run", "-plugin-lock: the current resolved Plugin Lock; requires -run, and compares the run's pinned plugin lock and runtime policy with the current declaration"},
		Output:        "json; with -plugin-lock the status carries pins (checked, both fingerprints, and drifts) and a step may become start-new-run",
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
		Name:            "run-plan",
		Effect:          "read-only",
		WriteFlags:      []string{"-execute"}, // -run-log alone only reads the journal.
		Required:        []string{"-workspace", "-run-plan"},
		Optional:        []string{"-input (repeatable, name=value)", "-business-date", "-time-zone", "-holidays", "-output-dsn", "-lifecycle", "-execute (with -run-log and -application: runs the plan)", "-operation-input (repeatable, name=value; the capability input names)", "-store-dsn (with -execute: applies the effects to a real database; writes business data)", "-store-confirm (with -store-dsn: the database name, must agree)", "-grant-env (with -execute: the environment whose grants authorize the run)", "-period-states", "-period-state-file", "-run-log", "-lookup-binding <Binding JSON: base URL, credential env name, timeout, lookup path>", "-lookup-document <published contract JSON>", "-lookup-operation <imported operation the lookup addresses>", "-lookup-key-template <identity of the earlier attempt's send; {operation} and {runKey}>", "-lookup-observed-means blocked|applied|not-applied (what an observed inquiry answer means for the earlier effect)"},
		Output:          "json; what a declared run plan would do, decided without running it; no operation runs and no run record is written, unless -execute says otherwise",
		SchemaVersion:   "tei.cli.run-plan/v0",
		JSONContract:    "enveloped",
		RepeatableFlags: []string{"-input", "-operation-input"},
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

var (
	recipesCommandDecl = cliCommandDecl{
		Name:          "recipes",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Optional:      []string{"-application"},
		Output:        "json; one composition per Data the standard derivation carries, with its declarations, its gaps and one next step",
		SchemaVersion: "tei.cli.recipes/v0",
		JSONContract:  "enveloped",
	}

	externalCandidatesCommandDecl = cliCommandDecl{
		Name:          "external-candidates",
		Effect:        "read-only",
		Required:      []string{"-evidence-path", "-tool-version", "-observation-id", "-relation-id"},
		Optional:      []string{"-expected-evidence-id", "-expected-received-digest", "-expected-source-revision"},
		Output:        "json; saved local Evidence only, no remote path/disclosure authority",
		SchemaVersion: "tei.cli.external-candidates/v0",
		JSONContract:  "enveloped",
	}

	pluginRuntimePlanCommandDecl = cliCommandDecl{
		Name:          "plugin-runtime-plan",
		Effect:        "read-only",
		Required:      []string{"exactly one of -workspace or -world", "-environment", "-plugin-lock"},
		Output:        "json",
		SchemaVersion: "tei.cli.plugin-runtime-plan/v0",
		JSONContract:  "enveloped",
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
	}

	pluginCatalogSearchCommandDecl = cliCommandDecl{
		Name:          "plugin-catalog-search",
		Effect:        "read-only",
		Required:      []string{"exactly one of -workspace or -world"},
		Optional:      []string{"-plugin", "-version", "-capability-kind", "-capability-id", "-plugin-feature", "-database-provider", "-permission-kind", "-runtime", "-requires-plugin", "-term", "-catalog-limit"},
		Output:        "json; which declared plugins declare these capabilities, providers, features or dependencies; not a selection, resolution or acceptance",
		SchemaVersion: "tei.cli.plugin-catalog-search/v0",
		JSONContract:  "enveloped",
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
	}

	pluginDependencyClosureCommandDecl = cliCommandDecl{
		Name:          "plugin-dependency-closure",
		Effect:        "read-only",
		Required:      []string{"exactly one of -package or -plugin", "exactly one of -workspace or -world"},
		Optional:      []string{"-package", "-plugin", "-version (declared mode only: select the version when the workspace declares the same id more than once)"},
		Output:        "json; the declared dependency closure with every unsatisfied requirement and the path that reached it; `-package` walks verified package bytes, `-plugin` walks a plugin the workspace already declares; both use the resolver's own version choice and add no second selection",
		SchemaVersion: "tei.cli.plugin-dependency-closure/v0",
		JSONContract:  "enveloped",
	}

	pluginVersionCompatibilityCommandDecl = cliCommandDecl{
		Name:          "plugin-version-compatibility",
		Effect:        "read-only",
		Required:      []string{"-package"},
		Output:        "json; one row per version axis (package format, payload, builder contract, build plan format, runtime kind, environment major) with what was compared and what was not; not a compatibility judgement about a running plugin",
		SchemaVersion: "tei.cli.plugin-version-compatibility/v0",
		JSONContract:  "enveloped",
	}

	pluginDependencyCouplingCommandDecl = cliCommandDecl{
		Name:          "plugin-dependency-coupling",
		Effect:        "read-only",
		Required:      []string{"exactly one of -package or -plugin", "exactly one of -workspace or -world"},
		Optional:      []string{"-package", "-plugin", "-version (declared mode only: select the version when the workspace declares the same id more than once)"},
		Output:        "json; for each resolved dependency, the capability keys it provides and the external requirements it drags in, so an author can see the vendor surface one plugin id binds them to; `-package` walks verified package bytes, `-plugin` walks a plugin the workspace already declares; proposes no declaration change",
		SchemaVersion: "tei.cli.plugin-dependency-coupling/v0",
		JSONContract:  "enveloped",
	}

	pluginCandidateSetCommandDecl = cliCommandDecl{
		Name:          "plugin-candidate-set",
		Effect:        "read-only",
		Required:      []string{"exactly one of -package or -plugin", "exactly one of -workspace or -world"},
		Optional:      []string{"-capability-kind and -capability-id (together; ask which plugins could provide a capability)", "-package", "-plugin", "-version (declared mode only: select the version when the workspace declares the same id more than once)"},
		Output:        "json; which catalog plugins could satisfy each declared requirement, and where the choice is still open; `-package` reads verified package bytes, `-plugin` reads a plugin the workspace already declares; makes no choice and changes no existing resolution",
		SchemaVersion: "tei.cli.plugin-candidate-set/v0",
		JSONContract:  "enveloped",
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
	}

	modelOverviewCommandDecl = cliCommandDecl{
		Name:          "model overview",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Optional:      []string{"-limit", "-expected-fingerprint"},
		Output:        "json",
		SchemaVersion: "tei.cli.model-overview/v0",
		JSONContract:  "enveloped",
	}

	modelLocateCommandDecl = cliCommandDecl{
		Name:          "model locate",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-subject-kind", "-subject-id"},
		Optional:      []string{"-limit", "-expected-fingerprint"},
		Output:        "json",
		SchemaVersion: "tei.cli.model-locate/v0",
		JSONContract:  "enveloped",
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
	}

	modelDocumentReconcileCommandDecl = cliCommandDecl{
		Name:          "model document-reconcile",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-draft"},
		Output:        "json",
		SchemaVersion: "tei.cli.model-document-reconcile/v0",
		JSONContract:  "enveloped",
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
	}

	knowledgeQualifyCommandDecl = cliCommandDecl{
		Name:          "knowledge-qualify",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-subject-kind", "-subject-id", "-qualification-requirements"},
		Output:        "json",
		SchemaVersion: "tei.cli.knowledge-qualify/v0",
		JSONContract:  "enveloped",
		Modes:         []string{"qualification"},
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
	}

	decideCommandDecl = cliCommandDecl{
		Name:          "decide",
		Effect:        "read-only",
		Required:      []string{"-workspace", "-operator"},
		Optional:      []string{"-values", "-records", "-format"},
		Output:        "text; json when -format json; a Markdown page of one record's answer when -format markdown",
		SchemaVersion: decideResponseSchemaVersion,
		JSONContract:  "enveloped",
	}

	decisionsCommandDecl = cliCommandDecl{
		Name:          "decisions",
		Effect:        "read-only",
		Required:      []string{"-workspace"},
		Optional:      []string{"-operator", "-format"},
		Output:        "text; json when -format json; a Markdown page when -format markdown; a Mermaid diagram when -format mermaid",
		SchemaVersion: decisionsResponseSchemaVersion,
		JSONContract:  "enveloped",
	}

	requirementsCommandDecl = cliCommandDecl{
		Name:          "requirements",
		Effect:        "read-only",
		Required:      []string{"exactly one of -workspace or -world"},
		Output:        "json",
		SchemaVersion: "tei.cli.requirements/v0",
		JSONContract:  "enveloped",
		ResultShape:   "array",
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
	}

	pluginPlanRecheckCommandDecl = cliCommandDecl{
		Name:            "plugin-plan-recheck",
		Effect:          "read-only",
		Required:        []string{"-plan", "-workspace or -world"},
		Optional:        []string{"-package (a recorded install plan needs the same incoming package)", "-plugin-lock (a recorded plan made with a lock needs it)", "-target-lock", "-source-index", "-signature", "-trusted-key (repeatable; requires -signature)", "-trusted-keys <trust-directory JSON (requires -signature)>", "-revocations <revocation list JSON (requires -signature)>"},
		Output:          "json; whether the facts a recorded plan was made from still hold, naming every field that moved; a movement is not a refusal, and applying stays a separate qualified operation",
		SchemaVersion:   "tei.cli.plugin-plan-recheck/v0",
		JSONContract:    "enveloped",
		RepeatableFlags: []string{"-trusted-key"},
	}

	pluginPlanCommandDecl = cliCommandDecl{
		Name:            "plugin-plan",
		Effect:          "read-only",
		Required:        []string{"exactly one of -workspace or -world", "-environment", "-action (install requires -package; the other actions require -plugin)"},
		Optional:        []string{"-plugin-lock", "-target-lock (update only)", "-source-index", "-package (install: the verified SB-1 package the plan would add; never built from bytes the command has not read)", "-signature (install only: a checked-and-refused signature stops the plan)", "-trusted-key (install only; repeatable; requires -signature)", "-trusted-keys <trust-directory JSON (install only; requires -signature)>", "-revocations <revocation list JSON (install only; requires -signature)>"},
		Output:          "json; a read-only change plan, not an application",
		SchemaVersion:   "tei.cli.plugin-plan/v0",
		JSONContract:    "enveloped",
		RepeatableFlags: []string{"-trusted-key"},
		ArgumentValues:  valueSets("plugin-plan"),
		ArgumentType:    valueTypes("plugin-plan"),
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
	}

	adoptionPlanCommandDecl = cliCommandDecl{
		Name:            "adoption-plan",
		Effect:          "read-only",
		Required:        []string{"-workspace", "-observed"},
		Optional:        []string{"-aspect: tables for Data coverage (default), relations for foreign-key coverage, stages for the release-plan phase each object sits in, progress for a before/after comparison, next-actions for what a caller can do now, overview for several databases at once (repeat -observed), external-evidence for the analyzer candidates attached to the observed tables, model-candidate for the projection's candidate model per observed table", "-previous: the earlier snapshot -aspect progress compares against", "-candidate-set: the typed REA CandidateSet/v0 JSON -aspect external-evidence attaches"},
		Output:          "json; one row per observed table or foreign key with its accepted-coverage state and smallest next increment; no Source, database or World change",
		SchemaVersion:   "tei.cli.adoption-plan/v0",
		JSONContract:    "enveloped",
		Modes:           []string{resultModeAdoptionTables, resultModeAdoptionRelations, resultModeAdoptionStages, resultModeAdoptionProgress, resultModeAdoptionActions, resultModeAdoptionOverview, resultModeAdoptionEvidence, resultModeAdoptionModel},
		ArgumentValues:  valueSets("adoption-plan"),
		ArgumentType:    valueTypes("adoption-plan"),
		RepeatableFlags: []string{"-observed"},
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
	}

	worldCommandDecl = cliCommandDecl{
		Name:         "world",
		Effect:       "read-only",
		Required:     []string{"exactly one of -workspace or -world"},
		Output:       "json",
		JSONContract: "raw",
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
		projectIndexCommandDecl,
		deploymentStatusCommandDecl,
		threeElementCommandDecl,
		businessProcedureCommandDecl,
		runPlanCommandDecl,
		validateCommandDecl,
	}
}
