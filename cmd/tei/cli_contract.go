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
		versionCommandDecl.record(),
		modelCatalogCommandDecl.record(),
		modelOverviewCommandDecl.record(),
		modelLocateCommandDecl.record(),
		modelSearchCommandDecl.record(),
		modelDocumentDraftCommandDecl.record(),
		modelDocumentReconcileCommandDecl.record(),
		workspaceFilesCommandDecl.record(),
		recipesCommandDecl.record(),
		settingsSheetsCommandDecl.record(),
		messagesCommandDecl.record(),
		externalCandidatesCommandDecl.record(),
		inspectCommandDecl.record(),
		inspectRuleDependenciesCommandDecl.record(),
		viewCommandDecl.record(),
		traceCommandDecl.record(),
		okfBundleCommandDecl.record(),
		sourceIndexCommandDecl.record(),
		knowledgeContextCommandDecl.record(),
		knowledgeQualifyCommandDecl.record(),
		knowledgeReviewPlanCommandDecl.record(),
		knowledgeReviewHandoffCommandDecl.record(),
		knowledgeReviewDiscloseCommandDecl.record(),
		knowledgeDataDesignCandidateReviewCommandDecl.record(),
		{Name: "operations-manual", Effect: "read-only", Required: []string{"-root", "-workspace"}, Optional: []string{"-governance-workspace"}, Output: "json; manuals read as knowledge assets, bidirectional consistency checks, specification candidates, generated scenario proposals and the grounds a generative assistant may answer from; every proposal is a proposal; -governance-workspace adds a second read-only comparison with the regulation governance model (validations and decision tables); the command takes no -world because the manuals are compared with the Workspace's derived meaning", SchemaVersion: "tei.cli.operations-manual/v0", JSONContract: "enveloped"},
		operationsTimelineCommandDecl.record(),
		deploymentStatusCommandDecl.record(),
		{Name: "artifact-status", Effect: "read-only", Required: []string{"-workspace", "-application", "-published"}, Output: "json; the differences between a published artifact set and the set the current declaration derives, and one repair candidate or the current-set fact that leaves each difference without one; not a publication and not a consumer read", SchemaVersion: "tei.cli.artifact-status/v0", JSONContract: "enveloped"},
		{Name: "plugin-lock-status", Effect: "read-only", Required: []string{"-environment", "-plugin-lock", "exactly one of -workspace or -world"}, Output: "json; the differences between a recorded Plugin Lock and the selection the current declaration resolves to, and one new-lock candidate or the current-declaration fact that leaves each difference without one; not a lock issuance and not a host state observation", SchemaVersion: "tei.cli.plugin-lock-status/v0", JSONContract: "enveloped"},
		{Name: "settings-status", Effect: "read-only", Required: []string{"-workspace", "-values"}, Optional: []string{"-secret-delivery: handle|file|environment; omit when the deployment declared no channel"}, Output: "json; the startup settings check for one deployment configuration observation, the declared rules it breaks, and one candidate action or the declaration fact that leaves each finding without one; not a deployment read and not an application start", SchemaVersion: "tei.cli.settings-status/v0", JSONContract: "enveloped"},
		{Name: "source-status", Effect: "read-only", Required: []string{"-workspace", "-recorded"}, Output: "json; the differences between a recorded Source Index and the current managed Source bytes, and one refresh candidate or the fact that leaves each difference without one; not a re-index and not a consumer read", SchemaVersion: "tei.cli.source-status/v0", JSONContract: "enveloped"},
		{Name: "lifecycle-status", Effect: "read-only", Required: []string{"-workspace"}, Optional: []string{"-environment", "-run", "-current (requires -run)", "-application with -published", "-plugin-lock (requires -environment)", "-values", "-secret-delivery", "-recorded", "-fail-on-stale: exit 3 when the rolled-up status is not current"}, Output: "json; the lifecycle domains whose inputs were supplied, each with its own status/detail/counts, and a rolled-up status; domains without inputs are listed as not-checked. Not a periodic runner and not a health claim", SchemaVersion: "tei.cli.lifecycle-status/v0", JSONContract: "enveloped"},
		threeElementCommandDecl.record(),
		businessProcedureCommandDecl.record(),
		runPlanCommandDecl.record(),
		validateCommandDecl.record(),
		decideCommandDecl.record(),
		decisionsCommandDecl.record(),
		worldCommandDecl.record(),
		requirementsCommandDecl.record(),
		pluginLockCommandDecl.record(),
		pluginResolveCommandDecl.record(),
		pluginRuntimePlanCommandDecl.record(),
		pluginInventoryCommandDecl.record(),
		pluginPlanCommandDecl.record(),
		pluginPackageVerifyCommandDecl.record(),
		pluginPackageAdoptionCommandDecl.record(),
		pluginPackageSwitchCommandDecl.record(),
		pluginCatalogSearchCommandDecl.record(),
		pluginPackageConformanceCommandDecl.record(),
		pluginDependencyClosureCommandDecl.record(),
		pluginPackageMaterializeCommandDecl.record(),
		pluginVersionCompatibilityCommandDecl.record(),
		pluginDependencyCouplingCommandDecl.record(),
		pluginCandidateSetCommandDecl.record(),
		reaEvidenceCommandDecl.record(),
		adoptionPlanCommandDecl.record(),
		graphCommandDecl.record(),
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
