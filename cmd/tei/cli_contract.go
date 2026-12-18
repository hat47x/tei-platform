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
		projectIndexCommandDecl.record(),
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
		operationsManualCommandDecl.record(),
		operationsTimelineCommandDecl.record(),
		deploymentStatusCommandDecl.record(),
		artifactStatusCommandDecl.record(),
		pluginLockStatusCommandDecl.record(),
		settingsStatusCommandDecl.record(),
		sourceStatusCommandDecl.record(),
		lifecycleStatusCommandDecl.record(),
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
		pluginPlanRecheckCommandDecl.record(),
		pluginPackageSignCommandDecl.record(),
		pluginTrustDirectoryCommandDecl.record(),
		pluginRevocationListCommandDecl.record(),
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
		aelCommandDecl.record(),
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
// selfParsedFlagNames is derived from the single command declarations (C5):
// SelfParsedRequiredFlags/SelfParsedOptionalFlags are the grammar of the
// commands that parse their own FlagSet. They are the same fields the published
// record uses, so the record and the help text cannot disagree.
type cliSelfParsedFlags struct {
	required []string
	optional []string
}

var selfParsedFlagNames = declaredSelfParsedFlags()

func declaredSelfParsedFlags() map[string]cliSelfParsedFlags {
	out := map[string]cliSelfParsedFlags{}
	for _, declaration := range declaredCommandDecls() {
		if len(declaration.SelfParsedRequiredFlags) == 0 && len(declaration.SelfParsedOptionalFlags) == 0 {
			continue
		}
		out[declaration.Name] = cliSelfParsedFlags{
			required: append([]string(nil), declaration.SelfParsedRequiredFlags...),
			optional: append([]string(nil), declaration.SelfParsedOptionalFlags...),
		}
	}
	return out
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
