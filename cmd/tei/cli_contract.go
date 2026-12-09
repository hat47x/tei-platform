package main

import "regexp"

// Command discovery is deliberately limited to the CLI's initial read-only
// integration surface. It is not a second plugin or capability registry.
type cliCommandCatalog struct {
	SchemaVersion string             `json:"schemaVersion"`
	Scope         string             `json:"scope"`
	Commands      []cliCommandRecord `json:"commands"`
}

type cliCommandRecord struct {
	Name     string   `json:"name"`
	Effect   string   `json:"effect"`
	Required []string `json:"required"`
	Optional []string `json:"optional,omitempty"`
	// RequiredFlags and OptionalFlags name the flags themselves: a bare name,
	// without a leading dash, without prose and without a parenthetical. A
	// caller that needs the flag set could not use Required/Optional, because
	// those carry the rules as sentences ("exactly one of -workspace or
	// -world") and, in one place, a note glued to a name; passing such an
	// element as a flag fails with "flag provided but not defined" (#4166).
	//
	// Required/Optional stay as they are: they say why, and this pair says
	// which. The union is the command's whole accepted flag set.
	RequiredFlags []string `json:"requiredFlags"`
	OptionalFlags []string `json:"optionalFlags"`
	Output        string   `json:"output"`
	// SchemaVersion is the schemaVersion the command returns, when it has one.
	// A command with an empty value is either text-only at this invocation or
	// outside the stable JSON contract; JSONContract says which.
	SchemaVersion string `json:"schemaVersion,omitempty"`
	// JSONContract is "enveloped" for the stable ok/error/schemaVersion envelope,
	// "raw" for a documented exception (world), and "none" for text-only output.
	JSONContract string `json:"jsonContract"`
	// Modes lists every value the response's `mode` field can take for this
	// command, so a caller that branches on `mode` learns the closed set before
	// running anything. An explicit "" entry means the field may be absent in a
	// response. A command with no Modes never writes `mode`.
	//
	// It exists because `mode` changes the result shape for source-index (whole
	// index vs one subject) and knowledge-context (context vs disclosure);
	// plugin-lock and plugin-resolve switch shape with a flag and say so with
	// `mode` as well.
	Modes []string `json:"modes,omitempty"`
	// SuccessShape names the body a successful response has. "envelope" is
	// the ok/result/error envelope; "identity" named the bare `version -json`
	// build identity before #6961 moved that command into the envelope, and no
	// command uses it now. The field stays because dropping it changes the
	// discovery response itself, which is a separate version decision.
	SuccessShape string `json:"successShape,omitempty"`
	// ResultShape describes the JSON type of result on success, not the outer
	// successShape envelope. "array" marks an otherwise surprising shape.
	// If omitted, no shape claim is made: callers must inspect the actual result.
	// In particular, omitted does not mean "object". This field is descriptive,
	// not a new validator or permission to infer semantic completeness (#3347).
	ResultShape string `json:"resultShape,omitempty"`
	// ArgumentValues lists the closed value sets of this command's flags. A
	// caller that needs -subject-kind, -format, -mode, -direction, -disclose or
	// -data-design-candidate-kind had to guess or read prose (#3242). Open-ended
	// values (paths, IDs, fingerprints) are not listed, because there is no set
	// to advertise.
	ArgumentValues map[string][]string `json:"argumentValues,omitempty"`
	// ArgumentType names the flag's accepted form for a name in ArgumentValues,
	// so a caller knows whether a comma-separated list is allowed.
	ArgumentType map[string]string `json:"argumentType,omitempty"`
	// ArgumentDefaults carries the value used when the flag is omitted. Absent
	// names have no default: the value is required or has to be given.
	ArgumentDefaults map[string]string `json:"argumentDefaults,omitempty"`
	// RepeatableFlags names the flags that collect several values by design.
	// Every other flag holds one value, and supplying it twice is refused with
	// INVALID_ARGUMENT rather than silently keeping the last one (#3675).
	// An empty list means no flag of this command repeats.
	RepeatableFlags []string `json:"repeatableFlags,omitempty"`
	// WriteFlags names the flags that make the process create or modify a file,
	// and where. `effect: "read-only"` means the command does not change the
	// canonical meaning; it does not mean the process writes nothing (#3182).
	// A caller that needs "no file writes at all" must also check that none of
	// these flags was passed. An empty value means the command writes nothing.
	WriteFlags []string `json:"writeFlags,omitempty"`
	// Subcommands names the grammar of a parent command that dispatches to
	// subcommands parsing their own FlagSets. The parent's RequiredFlags and
	// OptionalFlags stay empty: a subcommand's flag is not the parent's
	// grammar, so advertising it there would tell a caller to run
	// `tei three-element -model x`, which the parent refuses. A parent command
	// with one grammar leaves this empty.
	Subcommands []cliSubcommandRecord `json:"subcommands,omitempty"`
}

func commandCatalog() cliCommandCatalog {
	commands := []cliCommandRecord{
		{Name: "version", Effect: "read-only", Required: []string{"no flags are required"}, Optional: []string{"-json"}, Output: "text; json when -json", SchemaVersion: versionResponseSchemaVersion, JSONContract: "enveloped", SuccessShape: "envelope"},
		{Name: "model catalog", Effect: "read-only", Required: []string{"-workspace"}, Optional: []string{"-namespace"}, Output: "json", SchemaVersion: "tei.cli.model/v0", JSONContract: "enveloped"},
		{Name: "model overview", Effect: "read-only", Required: []string{"-workspace"}, Optional: []string{"-limit", "-expected-fingerprint"}, Output: "json", SchemaVersion: "tei.cli.model-overview/v0", JSONContract: "enveloped"},
		{Name: "model locate", Effect: "read-only", Required: []string{"-workspace", "-subject-kind", "-subject-id"}, Optional: []string{"-limit", "-expected-fingerprint"}, Output: "json", SchemaVersion: "tei.cli.model-locate/v0", JSONContract: "enveloped"},
		{Name: "model search", Effect: "read-only", Required: []string{"-workspace"}, Optional: []string{"-term (required unless -kind is given)", "-kind", "-limit", "-offset"}, Output: "json", SchemaVersion: "tei.cli.model-search/v0", JSONContract: "enveloped", ArgumentValues: valueSets("model search"), ArgumentType: valueTypes("model search")},
		{Name: "model document-draft", Effect: "read-only", Required: []string{"-workspace", "-subject-kind", "-subject-id"}, Optional: []string{"-relation-id", "-title"}, Output: "json", SchemaVersion: "tei.cli.model-document-draft/v0", JSONContract: "enveloped"},
		{Name: "model document-reconcile", Effect: "read-only", Required: []string{"-workspace", "-draft"}, Output: "json", SchemaVersion: "tei.cli.model-document-reconcile/v0", JSONContract: "enveloped"},
		{Name: "workspace-files", Effect: "read-only", Required: []string{"-workspace"}, Output: "json", SchemaVersion: "tei.cli.workspace-files/v0", JSONContract: "enveloped"},
		{Name: "recipes", Effect: "read-only", Required: []string{"-workspace"}, Optional: []string{"-application"}, Output: "json; one composition per Data the standard derivation carries, with its declarations, its gaps and one next step", SchemaVersion: "tei.cli.recipes/v0", JSONContract: "enveloped"},
		{Name: "settings-sheets", Effect: "read-only", Required: []string{"-workspace"}, Output: "json; declared settings structure and value owner only, no current value, deployment configuration, or secret", SchemaVersion: "tei.cli.settings-sheets/v0", JSONContract: "enveloped"},
		{Name: "messages", Effect: "read-only", Required: []string{"-workspace"}, Output: "json; declared message structure, source texts and delegated language columns only, no current translation or fallback result", SchemaVersion: "tei.cli.messages/v0", JSONContract: "enveloped"},
		{Name: "external-candidates", Effect: "read-only", Required: []string{"-evidence-path", "-tool-version", "-observation-id", "-relation-id"}, Optional: []string{"-expected-evidence-id", "-expected-received-digest", "-expected-source-revision"}, Output: "json; saved local Evidence only, no remote path/disclosure authority", SchemaVersion: "tei.cli.external-candidates/v0", JSONContract: "enveloped"},
		{Name: "inspect", Effect: "read-only", Required: []string{"-workspace", "-subject-kind", "-subject-id"}, Optional: []string{"-expected-fingerprint"}, Output: "json", SchemaVersion: "tei.cli.inspect/v0", JSONContract: "enveloped", ArgumentValues: valueSets("inspect"), ArgumentType: valueTypes("inspect")},
		{Name: "inspect-rule-dependencies", Effect: "read-only", Required: []string{"-workspace", "-subject-kind", "-subject-id"}, Optional: []string{"-expected-fingerprint"}, Output: "json; declared direct reads only, transitive dependencies unknown; not actual reads or disclosure authority", SchemaVersion: cliRuleDependencySchema, JSONContract: "enveloped", ArgumentValues: valueSets("inspect-rule-dependencies"), ArgumentType: valueTypes("inspect-rule-dependencies")},
		{Name: "view", Effect: "read-only", Required: []string{"-workspace", "-application"}, Optional: []string{"-format: text|json for -application alone or -package; text|json|html|xlsx|pdf for -environment with -pattern (print rejected; the media carry the read values); text|json|html|print|xlsx|pdf for a record, header-detail or browse -pattern; text|json for a command -pattern; a declared print-template whose asset is an XLSX workbook is used as the workbook's own form for -format xlsx and the document's field values fill the cells the asset names beside their labels", "at most one of -pattern, -package, -command", "-input and -execute with -command", "-reference-store with -execute", "-postgres-store with -execute: apply the declared effect to a real PostgreSQL database through the generic save mechanism; the DSN comes from TEI_COMMAND_STORE_PG_DSN", "-period-state with -execute", "-row-limit with -environment and a browse -pattern: how many rows the report keeps (default 200, 0 keeps every row); rows beyond it are counted, not kept", "-allow-capability with -execute", "-operation-log with -execute", "-lifecycle-state and -lifecycle-command with -execute", "-lifecycle-owner and -lifecycle-generation with -lifecycle-state", "-lifecycle-takeover with -lifecycle-state and -lifecycle-command", "-report-book and -report-font with -format pdf; -report-font names a .ttf the caller supplies and licenses", "-report-template-place with -format xlsx; -report-template-place below fills each field's value into the cell under the label that names it; right is the default", "-report-issued-at with a media format records the issuance of the rendered bytes and the face that carried the text", "-report-inquiry prints the delivery inquiry instead of rendering a medium; with -report-delivery-id, -report-delivery-chain and -report-issuance-chain"}, Output: "text; json when -format json; html when -format html; print when -format print; an XLSX workbook when -format xlsx; a PDF when -format pdf (a successful medium is written to stdout as its own bytes with no envelope; a refused medium, like every other failure, is the JSON envelope on stdout with ok:false). A PDF that must carry text outside the built-in faces needs -report-font, because TEI embeds no font of its own", SchemaVersion: "tei.cli.view/v0", JSONContract: "enveloped", ArgumentValues: valueSets("view"), ArgumentType: valueTypes("view"), ArgumentDefaults: valueDefaults("view"), RepeatableFlags: []string{"-input", "-allow-capability"}, WriteFlags: []string{"-operation-log", "-lifecycle-state"}},
		{Name: "trace", Effect: "read-only", Required: []string{"-workspace", "-scope", "-subject-kind", "-subject-id"}, Optional: []string{"-direction", "-mode", "-offset and -limit (full only)", "-expected-fingerprint"}, Output: "json", SchemaVersion: "tei.cli.trace/v0", JSONContract: "enveloped", ArgumentValues: valueSets("trace"), ArgumentType: valueTypes("trace"), ArgumentDefaults: valueDefaults("trace")},
		{Name: "okf-bundle", Effect: "read-only", Required: []string{"-root"}, Optional: []string{"-concept", "-workspace", "-expected-bundle-revision", "-max-file-bytes", "-max-bundle-bytes", "-max-concepts", "-project"}, Output: "json", SchemaVersion: "tei.cli.okf-bundle/v0", JSONContract: "enveloped", Modes: []string{"bundle", "concept"}},
		{Name: "source-index", Effect: "read-only", Required: []string{"-workspace"}, Optional: []string{"-subject-kind and -subject-id together"}, Output: "json", SchemaVersion: "tei.cli.source-index/v0", JSONContract: "enveloped", Modes: []string{"index", "subject"}},
		{Name: "knowledge-context", Effect: "read-only", Required: []string{"-workspace"}, Optional: []string{"-subject-kind", "-subject-id", "-disclose", "-expected-data-design-fingerprint", "-expected-disclosure-fingerprint"}, Output: "json", SchemaVersion: "tei.cli.knowledge-context/v0", JSONContract: "enveloped", Modes: []string{"context", "disclosure"}, ArgumentValues: valueSets("knowledge-context"), ArgumentType: valueTypes("knowledge-context")},
		{Name: "knowledge-qualify", Effect: "read-only", Required: []string{"-workspace", "-subject-kind", "-subject-id", "-qualification-requirements"}, Output: "json", SchemaVersion: "tei.cli.knowledge-qualify/v0", JSONContract: "enveloped", Modes: []string{"qualification"}},
		{Name: "knowledge-review-plan", Effect: "read-only", Required: []string{"-workspace", "-subject-kind", "-subject-id"}, Optional: []string{"-expected-review-plan-fingerprint"}, Output: "json", SchemaVersion: "tei.cli.knowledge-review-plan/v0", JSONContract: "enveloped", Modes: []string{"plan"}},
		{Name: "knowledge-review-handoff", Effect: "read-only", Required: []string{"-workspace", "-subject-kind", "-subject-id", "-qualification-requirements"}, Optional: []string{"-expected-review-handoff-fingerprint"}, Output: "json", SchemaVersion: "tei.cli.knowledge-review-handoff/v0", JSONContract: "enveloped", Modes: []string{"handoff"}},
		{Name: "knowledge-review-disclose", Effect: "read-only", Required: []string{"-workspace", "-subject-kind", "-subject-id", "-review-handoff"}, Optional: []string{"-expected-review-handoff-fingerprint", "-expected-disclosure-fingerprint"}, Output: "json", SchemaVersion: "tei.cli.knowledge-review-disclose/v0", JSONContract: "enveloped", Modes: []string{"disclosure"}},
		{Name: "knowledge-data-design-candidate-review", Effect: "read-only", Required: []string{"-workspace", "-subject-kind", "-subject-id", "-data-design-candidate-kind", "-data-design-candidate-fingerprint"}, Optional: []string{"-expected-data-design-fingerprint", "-expected-data-design-candidate-evidence-requirement-fingerprint", "-expected-data-design-candidate-review-fingerprint"}, Output: "json", SchemaVersion: "tei.cli.knowledge-data-design-candidate-review/v0", JSONContract: "enveloped", Modes: []string{"review"}, ArgumentValues: valueSets("knowledge-data-design-candidate-review"), ArgumentType: valueTypes("knowledge-data-design-candidate-review")},
		{Name: "operations-manual", Effect: "read-only", Required: []string{"-root", "-workspace"}, Optional: []string{"-governance-workspace"}, Output: "json; manuals read as knowledge assets, bidirectional consistency checks, specification candidates, generated scenario proposals and the grounds a generative assistant may answer from; every proposal is a proposal; -governance-workspace adds a second read-only comparison with the regulation governance model (validations and decision tables); the command takes no -world because the manuals are compared with the Workspace's derived meaning", SchemaVersion: "tei.cli.operations-manual/v0", JSONContract: "enveloped"},
		{Name: "operations-timeline", Effect: "read-only", Required: []string{"at least one of -run-log, -effect-journal, -access-journal, -issue-log or -operation-log"}, Optional: []string{"-find with -find-kind", "no record path is required twice", "no -workspace: the records are named by path"}, Output: "json", SchemaVersion: "tei.cli.operations-timeline/v0", JSONContract: "enveloped", ArgumentValues: valueSets("operations-timeline"), ArgumentType: valueTypes("operations-timeline")},
		{Name: "deployment-status", Effect: "read-only", Required: []string{"-environment", "exactly one of -workspace or -world"}, Optional: []string{"-run: the durable deployment run to judge against the declaration", "-current: a fresh observation to compare with what the run last recorded; requires -run", "-plugin-lock: the current resolved Plugin Lock; requires -run, and compares the run's pinned plugin lock and runtime policy with the current declaration"}, Output: "json; with -plugin-lock the status carries pins (checked, both fingerprints, and drifts) and a step may become start-new-run", SchemaVersion: "tei.cli.deployment-status/v0", JSONContract: "enveloped"},
		{Name: "artifact-status", Effect: "read-only", Required: []string{"-workspace", "-application", "-published"}, Output: "json; the differences between a published artifact set and the set the current declaration derives, and one repair candidate or the current-set fact that leaves each difference without one; not a publication and not a consumer read", SchemaVersion: "tei.cli.artifact-status/v0", JSONContract: "enveloped"},
		{Name: "plugin-lock-status", Effect: "read-only", Required: []string{"-environment", "-plugin-lock", "exactly one of -workspace or -world"}, Output: "json; the differences between a recorded Plugin Lock and the selection the current declaration resolves to, and one new-lock candidate or the current-declaration fact that leaves each difference without one; not a lock issuance and not a host state observation", SchemaVersion: "tei.cli.plugin-lock-status/v0", JSONContract: "enveloped"},
		{Name: "settings-status", Effect: "read-only", Required: []string{"-workspace", "-values"}, Optional: []string{"-secret-delivery: handle|file|environment; omit when the deployment declared no channel"}, Output: "json; the startup settings check for one deployment configuration observation, the declared rules it breaks, and one candidate action or the declaration fact that leaves each finding without one; not a deployment read and not an application start", SchemaVersion: "tei.cli.settings-status/v0", JSONContract: "enveloped"},
		{Name: "source-status", Effect: "read-only", Required: []string{"-workspace", "-recorded"}, Output: "json; the differences between a recorded Source Index and the current managed Source bytes, and one refresh candidate or the fact that leaves each difference without one; not a re-index and not a consumer read", SchemaVersion: "tei.cli.source-status/v0", JSONContract: "enveloped"},
		{Name: "lifecycle-status", Effect: "read-only", Required: []string{"-workspace"}, Optional: []string{"-environment", "-run", "-current (requires -run)", "-application with -published", "-plugin-lock (requires -environment)", "-values", "-secret-delivery", "-recorded", "-fail-on-stale: exit 3 when the rolled-up status is not current"}, Output: "json; the lifecycle domains whose inputs were supplied, each with its own status/detail/counts, and a rolled-up status; domains without inputs are listed as not-checked. Not a periodic runner and not a health claim", SchemaVersion: "tei.cli.lifecycle-status/v0", JSONContract: "enveloped"},
		{Name: "three-element", Effect: "read-only", Required: []string{"a subcommand: dev-check|diagnose-progress|check-rows|persistence|test-data|diagnose|validate|crud|crud-snapshot|crud-cell|cross-reference|diff|obligation-regression|obligations|impact|merge|rea-intake|rea-candidates|rea-compare"}, Optional: []string{"flags are specific to each subcommand; consult its help"}, Output: "json", SchemaVersion: "tei.cli.three-element/v0", JSONContract: "enveloped"},
		{Name: "business-procedure", Effect: "read-only", Required: []string{"-workspace", "-procedure"}, Output: "json; one-level business procedure projected read-only; every Function reference resolves to one declared target and its Source, or is reported unresolved", SchemaVersion: "tei.cli.business-procedure/v0", JSONContract: "enveloped"},
		{Name: "run-plan", Effect: "read-only", Required: []string{"-workspace", "-run-plan"}, Optional: []string{"-input (repeatable, name=value)", "-business-date", "-time-zone", "-holidays", "-output-dsn", "-lifecycle", "-execute (with -run-log and -application: runs the plan)", "-operation-input (repeatable, name=value; the capability input names)", "-store-dsn (with -execute: applies the effects to a real database; writes business data)", "-store-confirm (with -store-dsn: the database name, must agree)", "-grant-env (with -execute: the environment whose grants authorize the run)", "-period-states", "-period-state-file", "-run-log"}, Output: "json; what a declared run plan would do, decided without running it; no operation runs and no run record is written, unless -execute says otherwise", SchemaVersion: "tei.cli.run-plan/v0", JSONContract: "enveloped"},
		{Name: "validate", Effect: "read-only", Required: []string{"exactly one of -workspace or -world"}, Optional: []string{"-json"}, Output: "text; json when -workspace -json", SchemaVersion: "tei.cli.validate/v0", JSONContract: "enveloped"},
		{Name: "decide", Effect: "read-only", Required: []string{"-workspace", "-operator"}, Optional: []string{"-values", "-records", "-format"}, Output: "text; json when -format json", SchemaVersion: decideResponseSchemaVersion, JSONContract: "enveloped"},
		{Name: "decisions", Effect: "read-only", Required: []string{"-workspace"}, Optional: []string{"-operator", "-format"}, Output: "text; json when -format json; a Markdown page when -format markdown; a Mermaid diagram when -format mermaid", SchemaVersion: decisionsResponseSchemaVersion, JSONContract: "enveloped"},
		{Name: "world", Effect: "read-only", Required: []string{"exactly one of -workspace or -world"}, Output: "json", JSONContract: "raw"},
		{Name: "requirements", Effect: "read-only", Required: []string{"exactly one of -workspace or -world"}, Output: "json", SchemaVersion: "tei.cli.requirements/v0", JSONContract: "enveloped", ResultShape: "array"},
		{Name: "plugin-lock", Effect: "read-only", Required: []string{"exactly one of -workspace or -world"}, Optional: []string{"-environment"}, Output: "json", SchemaVersion: "tei.cli.plugin-lock/v0", JSONContract: "enveloped", Modes: []string{"", "environment"}},
		{Name: "plugin-resolve", Effect: "read-only", Required: []string{"exactly one of -workspace or -world", "-environment"}, Optional: []string{"-plugin-lock", "-diagnostic-candidates"}, Output: "json", SchemaVersion: "tei.cli.plugin-resolve/v0", JSONContract: "enveloped", Modes: []string{"", "unvalidated-candidates"}},
		{Name: "plugin-runtime-plan", Effect: "read-only", Required: []string{"exactly one of -workspace or -world", "-environment", "-plugin-lock"}, Output: "json", SchemaVersion: "tei.cli.plugin-runtime-plan/v0", JSONContract: "enveloped"},
		{Name: "plugin-inventory", Effect: "read-only", Required: []string{"exactly one of -workspace or -world", "-environment"}, Optional: []string{"-plugin-lock", "-plugin", "-diagnose"}, Output: "json; current environment inventory is a read-only projection, not runtime authorization", SchemaVersion: "tei.cli.plugin-inventory/v0", JSONContract: "enveloped", Modes: []string{"", "detail", "diagnose"}},
		{Name: "plugin-plan", Effect: "read-only", Required: []string{"exactly one of -workspace or -world", "-environment", "-action (install requires -package; the other actions require -plugin)"}, Optional: []string{"-plugin-lock", "-target-lock (update only)", "-source-index", "-package (install: the verified SB-1 package the plan would add; never built from bytes the command has not read)"}, Output: "json; a read-only change plan, not an application", SchemaVersion: "tei.cli.plugin-plan/v0", JSONContract: "enveloped", ArgumentValues: valueSets("plugin-plan"), ArgumentType: valueTypes("plugin-plan")},
		{Name: "plugin-package-verify", Effect: "read-only", Required: []string{"-package"}, Optional: []string{"-expected-build-plan-fingerprint", "-expected-definition-fingerprint", "-expected-artifact-digest", "-signature", "-trusted-key (repeatable; requires -signature)", "-trusted-keys <trust-directory JSON (requires -signature)"}, Output: "json; a byte-level package observation, not a build, publication, conformance or runtime grant; -signature checks a publisher sidecar and reports it in the signature field with the key binding when trusted keys were supplied, and no -signature keeps publisher-signature in notEstablished", SchemaVersion: "tei.cli.plugin-package-verify/v0", JSONContract: "enveloped", RepeatableFlags: []string{"-trusted-key"}},
		{Name: "plugin-package-adoption", Effect: "read-only", Required: []string{"-package", "exactly one of -workspace or -world", "-environment"}, Optional: []string{"-expected-build-plan-fingerprint"}, Output: "json; whether the existing resolver would still resolve with this package and whether the environment already grants its permissions; not an install, enable or runtime grant", SchemaVersion: "tei.cli.plugin-package-adoption/v0", JSONContract: "enveloped"},
		{Name: "plugin-package-switch", Effect: "read-only", Required: []string{"-current", "-target", "exactly one of -workspace or -world", "-environment"}, Output: "json; what changes if this environment moved from the current package to the target package; not a switch, restart or rollback", SchemaVersion: "tei.cli.plugin-package-switch/v0", JSONContract: "enveloped"},
		{Name: "plugin-catalog-search", Effect: "read-only", Required: []string{"exactly one of -workspace or -world"}, Optional: []string{"-plugin", "-version", "-capability-kind", "-capability-id", "-plugin-feature", "-database-provider", "-permission-kind", "-runtime", "-requires-plugin", "-term", "-catalog-limit"}, Output: "json; which declared plugins declare these capabilities, providers, features or dependencies; not a selection, resolution or acceptance", SchemaVersion: "tei.cli.plugin-catalog-search/v0", JSONContract: "enveloped"},
		{Name: "plugin-package-conformance", Effect: "read-only", Required: []string{"-package", "exactly one of -workspace or -world", "-environment"}, Optional: []string{"-current"}, Output: "json; an ordered four-stage report (bytes, declaration, environment, comparison) that names the first stage to fix; composes the existing projections and adds no new refusal vocabulary", SchemaVersion: "tei.cli.plugin-package-conformance/v0", JSONContract: "enveloped"},
		{Name: "plugin-dependency-closure", Effect: "read-only", Required: []string{"-package", "exactly one of -workspace or -world"}, Output: "json; the declared dependency closure of the package with every unsatisfied requirement and the path that reached it; uses the resolver's own version choice and adds no second selection", SchemaVersion: "tei.cli.plugin-dependency-closure/v0", JSONContract: "enveloped"},
		{Name: "plugin-package-materialize", Effect: "read-only", Required: []string{"-build-intent", "-build-catalog", "-out"}, Optional: []string{"-write (default true; false is a dry run that still verifies)"}, Output: "json; the canonical SB-1 bytes written, the plan they were derived from, and an independent re-read of the file; not a build execution, publication or runtime grant", SchemaVersion: "tei.cli.plugin-package-materialize/v0", JSONContract: "enveloped", WriteFlags: []string{"-out"}},
		{Name: "plugin-version-compatibility", Effect: "read-only", Required: []string{"-package"}, Output: "json; one row per version axis (package format, payload, builder contract, build plan format, runtime kind, environment major) with what was compared and what was not; not a compatibility judgement about a running plugin", SchemaVersion: "tei.cli.plugin-version-compatibility/v0", JSONContract: "enveloped"},
		{Name: "plugin-dependency-coupling", Effect: "read-only", Required: []string{"-package", "exactly one of -workspace or -world"}, Output: "json; for each resolved dependency, the capability keys it provides and the external requirements it drags in, so an author can see the vendor surface one plugin id binds them to; proposes no declaration change", SchemaVersion: "tei.cli.plugin-dependency-coupling/v0", JSONContract: "enveloped"},
		{Name: "plugin-candidate-set", Effect: "read-only", Required: []string{"-package", "exactly one of -workspace or -world"}, Optional: []string{"-capability-kind and -capability-id (together; ask which plugins could provide a capability)"}, Output: "json; which catalog plugins could satisfy each declared requirement, and where the choice is still open; makes no choice and changes no existing resolution", SchemaVersion: "tei.cli.plugin-candidate-set/v0", JSONContract: "enveloped"},
		{Name: "rea-evidence", Effect: "read-only", Required: []string{"-analysis-output"}, Optional: []string{"-provider-version", "-view", "-request", "-expected-evidence-id", "-expected-evidence-fingerprint", "-expected-source-revision", "-request-out", "-tool-path"}, Output: "json", SchemaVersion: "tei.cli.rea-evidence/v0", JSONContract: "enveloped", Modes: []string{"evidence", "request", "view", "request-view"}, WriteFlags: []string{"-request-out"}},
		{Name: "adoption-plan", Effect: "read-only", Required: []string{"-workspace", "-observed"}, Optional: []string{"-aspect: tables for Data coverage (default), relations for foreign-key coverage, stages for the release-plan phase each object sits in, progress for a before/after comparison, next-actions for what a caller can do now, overview for several databases at once (repeat -observed), external-evidence for the analyzer candidates attached to the observed tables, model-candidate for the projection's candidate model per observed table", "-previous: the earlier snapshot -aspect progress compares against", "-candidate-set: the typed REA CandidateSet/v0 JSON -aspect external-evidence attaches"}, Output: "json; one row per observed table or foreign key with its accepted-coverage state and smallest next increment; no Source, database or World change", SchemaVersion: "tei.cli.adoption-plan/v0", JSONContract: "enveloped", Modes: []string{resultModeAdoptionTables, resultModeAdoptionRelations, resultModeAdoptionStages, resultModeAdoptionProgress, resultModeAdoptionActions, resultModeAdoptionOverview, resultModeAdoptionEvidence, resultModeAdoptionModel}, ArgumentValues: valueSets("adoption-plan"), ArgumentType: valueTypes("adoption-plan")},
		{
			Name: "graph", Effect: "read-only",
			Required: []string{"exactly one of -figure, -graph-op or -edit", "-workspace or -diagram for projection or walks (-diagram supports walks only)"},
			Optional: []string{
				"-layout", "-width", "-height", "-padding", "-declarations (with -layout geo or timeline: a JSON file naming the CRS, axis order, clock, positions and instants)", "-direction", "-depth", "-max-depth", "-max-paths",
				"neighborhood and reachable require -subject-kind and -subject-id",
				"paths requires -subject-kind, -subject-id, -to-subject-kind, -to-subject-id and positive -max-depth and -max-paths",
				"induced requires -nodes <kind>:<id> (comma-separated, repeatable); degrees takes no selectors",
				"-scope is required with -diagram; use Workspace trace kinds with -workspace and three-element kinds with -diagram",
				"-placement", "-layout-ops", "-intent",
			},
			Output:        "json; with -figure, the typed candidate graph projected into one figure, with the losses that figure cannot show and, when -layout is given, the coordinates for the requested canvas; with -graph-op, one walk (degrees, neighborhood, reachable, paths, induced) with the edges it could not follow; with -edit, either the edited placement (presentation only, projection fingerprint unchanged) or a semantic proposal carrying sourceWrites:[] and accepted:false; the typed graph is read in the scope -scope names (default reference-observation from a Workspace; -diagram reads a document draft's three-element diagram and requires -scope) and projections and walks echo result.scope; no Source, World or Acceptance change",
			SchemaVersion: "tei.cli.graph/v1", JSONContract: "enveloped",
			ArgumentValues: valueSets("graph"), ArgumentType: valueTypes("graph"),
		},
	}
	fillFlagNameSets(commands)
	fillSubcommandSets(commands)
	return cliCommandCatalog{
		SchemaVersion: "tei.cli.discovery/v0",
		Scope:         "selected-read-only-commands",
		Commands:      commands,
	}
}

// selfParsedFlagNames lists the flags of the commands that parse their own
// arguments, so they are not in the shared allowlist. It is the one place those
// three grammars are named for machines.
var selfParsedFlagNames = map[string]struct {
	required []string
	optional []string
}{
	// The parent command dispatches to per-subcommand parsers before the shared
	// FlagSet exists. It has no global flag grammar; see each subcommand's help.
	"three-element":            {nil, nil},
	"business-procedure":       {[]string{"workspace", "procedure"}, nil},
	"external-candidates":      {[]string{"evidence-path", "tool-version", "observation-id", "relation-id"}, []string{"expected-evidence-id", "expected-received-digest", "expected-source-revision"}},
	"model catalog":            {[]string{"workspace"}, []string{"namespace"}},
	"model locate":             {[]string{"workspace", "subject-kind", "subject-id"}, []string{"limit", "expected-fingerprint"}},
	"model search":             {[]string{"workspace"}, []string{"term", "kind", "limit", "offset"}},
	"model overview":           {[]string{"workspace"}, []string{"limit", "expected-fingerprint"}},
	"model document-draft":     {[]string{"workspace", "subject-kind", "subject-id"}, []string{"relation-id", "title", "document-kind", "application", "frozen", "section", "model"}},
	"model document-reconcile": {[]string{"workspace", "draft"}, nil},
	// operations-timeline reads records named by path and needs no Workspace, so
	// it parses its own FlagSet before the shared one is built. Its record flags
	// are optional because at least one must be named but no single one is
	// required.
	"operations-timeline": {nil, []string{"run-log", "effect-journal", "access-journal", "issue-log", "operation-log", "find-kind", "find"}},
	// deployment-status parses its own FlagSet so it can accept -run without
	// sharing the durable-run flags, which require a solution release this
	// command does not need.
	"deployment-status": {[]string{"environment"}, []string{"run", "current", "plugin-lock", "workspace", "world"}},
	// artifact-status compares a published artifact directory with the set the
	"artifact-status": {[]string{"workspace", "application", "published"}, nil},
	// plugin-lock-status compares a recorded Plugin Lock with the current
	// declaration's selection; it parses its own FlagSet because the lock is a
	// JSON file named by path and the declaration side has two exclusive forms.
	"plugin-lock-status": {[]string{"environment", "plugin-lock"}, []string{"workspace", "world"}},
	// settings-status runs the startup settings check against an observation
	// the caller collected; it parses its own FlagSet because the observation is
	// a file and a CLI process's environment is not the deployment's.
	"settings-status": {[]string{"workspace", "values"}, []string{"secret-delivery"}},
	// source-status compares a recorded Source Index with the current Sources; it
	// parses its own FlagSet because the recorded snapshot is a file named by
	// path.
	"source-status": {[]string{"workspace", "recorded"}, nil},
	// lifecycle-status takes every domain's inputs in one grammar; it parses its
	// own FlagSet because those inputs are files and directories the shared
	// FlagSet does not carry.
	"lifecycle-status": {[]string{"workspace"}, []string{"environment", "run", "current", "application", "published", "plugin-lock", "values", "secret-delivery", "recorded", "fail-on-stale"}},
}

// flagNamePattern matches the flag names a rule sentence mentions.
var flagNamePattern = regexp.MustCompile(`-([a-z][a-z0-9-]*)`)

// flagNamesFromProse extracts the flag names a rule sentence mentions, in the
// order they appear. "exactly one of -workspace or -world" names two flags;
// "none" names none.
func flagNamesFromProse(elements []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, element := range elements {
		for _, match := range flagNamePattern.FindAllStringSubmatch(element, -1) {
			if seen[match[1]] {
				continue
			}
			seen[match[1]] = true
			out = append(out, match[1])
		}
	}
	return out
}

// fillFlagNameSets writes RequiredFlags/OptionalFlags for every record. The
// optional side is derived from the accepted set, so the advertisement cannot
// list a flag the command does not read.
func fillFlagNameSets(commands []cliCommandRecord) {
	for i := range commands {
		record := &commands[i]
		if declared, ok := selfParsedFlagNames[record.Name]; ok {
			record.RequiredFlags = append([]string(nil), declared.required...)
			record.OptionalFlags = append([]string(nil), declared.optional...)
			continue
		}
		allowed, ok := selectedReadOnlyFlagAllowlist[record.Name]
		if !ok {
			continue
		}
		accepted := make(map[string]bool, len(allowed))
		for _, name := range allowed {
			accepted[name] = true
		}
		isRequired := map[string]bool{}
		required := make([]string, 0, len(allowed))
		// A rule sentence may mention a flag this command does not read; the
		// accepted set decides, not the prose.
		for _, name := range flagNamesFromProse(record.Required) {
			if !accepted[name] || isRequired[name] {
				continue
			}
			isRequired[name] = true
			required = append(required, name)
		}
		optional := make([]string, 0, len(allowed))
		for _, name := range allowed {
			if !isRequired[name] {
				optional = append(optional, name)
			}
		}
		record.RequiredFlags = required
		record.OptionalFlags = optional
	}
}
