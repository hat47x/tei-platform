package main

// P0-2 (#6920, #1158): the CLI command system.
//
// The CLI has grown to more than a hundred dispatched command words. Until now
// each caller had to learn the words from the usage line, and the only
// machine-readable list (the `tei commands` discovery catalogue) covers the
// read-only subset and says nothing about namespaces, verbs or exit codes.
// Studio, the DSL Shell and the MCP adapter cannot share an operation base
// while the words and their failure exits live in dispatch prose.
//
// This file adds one derived catalogue over the commands the binary actually
// dispatches:
//
//   - `tei command-catalog` prints it as JSON (namespaces, verbs, typed output
//     contract, exit-code table, subcommands);
//   - `tei completion <shell>` prints a completion script generated from the
//     same data, so a shell cannot suggest a command the binary refuses.
//
// The catalogue is derived, not maintained: top-level command words come from
// acceptedCommands, subcommands come from commandCatalog() and
// threeElementSubcommands, so the registry cannot drift from dispatch
// unnoticed. Only the logical placement (namespace/object/verb) is declared
// here, and its completeness is tested.

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
)

// cliCommandSystemSchemaVersion is the wire version of `tei command-catalog`.
// It is a new command, so v0 starts here; the version moves only when a field
// changes meaning or type.
const cliCommandSystemSchemaVersion = "tei.cli.command-catalog/v0"

// cliCommandSystemScope says what the catalogue covers. It is the whole
// dispatch surface, not the read-only subset `tei commands` advertises.
const cliCommandSystemScope = "all-dispatched-commands"

// cliNamespace is one logical namespace: a family of commands that share a
// subject area. The id is what `command-catalog` commands[].namespace and
// `completion` scripts group by.
type cliNamespace struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
}

// cliCommandNamespaces are the closed set a command placement may name.
var cliCommandNamespaces = []cliNamespace{
	{ID: "application", Summary: "application surface and release checks"},
	{ID: "adoption", Summary: "adopting an existing system: plans and evidence"},
	{ID: "build", Summary: "artifacts, targets and the self build"},
	{ID: "cli", Summary: "the CLI explaining itself: catalog, completion, version"},
	{ID: "database", Summary: "database introspection, migration and desired schema"},
	{ID: "deployment", Summary: "deployment runs, status and lifecycle"},
	{ID: "external", Summary: "external contracts and candidates"},
	{ID: "governance", Summary: "grants, change classification and consumer impact"},
	{ID: "knowledge", Summary: "knowledge context, qualification and review"},
	{ID: "model", Summary: "model reads: catalog, inspect, trace, view, graph"},
	{ID: "operation", Summary: "operation surfaces, dialogue and linkage"},
	{ID: "operations", Summary: "operations manuals and timeline records"},
	{ID: "plugin", Summary: "plugin lock, resolution, packages and plans"},
	{ID: "rule", Summary: "validation, decisions, scenarios and run plans"},
	{ID: "three-element", Summary: "three-element analysis and its checks"},
	{ID: "workspace", Summary: "workspace creation, files and source indexes"},
}

// cliCommandPlacement is the logical position of one command word. Verb is a
// short action; Object is the thing acted on when the name carries one (for
// example plugin-package-verify is namespace=plugin, object=package,
// verb=verify). A parent command that only dispatches subcommands has no verb
// of its own; its placement is the namespace and verb "".
type cliCommandPlacement struct {
	Namespace string
	Object    string
	Verb      string
}

// cliCommandPlacements is the declared placement of every top-level command
// word. A test requires it to cover acceptedCommands exactly.
var cliCommandPlacements = map[string]cliCommandPlacement{
	"adoption-plan":                          {"adoption", "", "plan"},
	"application-api":                        {"application", "", "show"},
	"application-release-compatibility":      {"application", "release", "check"},
	"application-screen":                     {"application", "", "show"},
	"artifacts":                              {"build", "", "list"},
	"artifact-status":                        {"build", "", "status"},
	"business-procedure":                     {"rule", "procedure", "show"},
	"change-classification":                  {"governance", "change", "classify"},
	"command-catalog":                        {"cli", "", "catalog"},
	"commands":                               {"cli", "", "list"},
	"completion":                             {"cli", "", "complete"},
	"consumer-impact":                        {"governance", "consumer", "show"},
	"database-compatibility":                 {"database", "", "check"},
	"database-reconcile":                     {"database", "", "reconcile"},
	"data-linkage":                           {"operation", "linkage", "show"},
	"db-call":                                {"database", "", "call"},
	"db-callables":                           {"database", "callables", "list"},
	"db-introspect":                          {"database", "", "introspect"},
	"db-measure":                             {"database", "", "measure"},
	"db-realization-plan":                    {"database", "realization", "plan"},
	"dbcheck":                                {"database", "", "check"},
	"decide":                                 {"rule", "", "decide"},
	"decisions":                              {"rule", "", "list"},
	"deployment-abort":                       {"deployment", "", "abort"},
	"deployment-pause":                       {"deployment", "", "pause"},
	"deployment-provider-plan":               {"deployment", "provider", "plan"},
	"deployment-ready-commands":              {"deployment", "", "list"},
	"deployment-reconcile":                   {"deployment", "", "reconcile"},
	"deployment-record-attempt":              {"deployment", "attempt", "record"},
	"deployment-recovery":                    {"deployment", "", "recover"},
	"deployment-resume":                      {"deployment", "", "resume"},
	"deployment-retry":                       {"deployment", "", "retry"},
	"deployment-simulate":                    {"deployment", "", "simulate"},
	"deployment-start":                       {"deployment", "", "start"},
	"deployment-start-recovery":              {"deployment", "start", "recover"},
	"deployment-status":                      {"deployment", "", "status"},
	"desired-schema":                         {"database", "schema", "show"},
	"event-envelope":                         {"operation", "event", "show"},
	"external-candidates":                    {"external", "candidates", "list"},
	"external-contract":                      {"external", "contract", "show"},
	"external-utilization":                   {"external", "utilization", "show"},
	"grants":                                 {"governance", "", "list"},
	"graph":                                  {"model", "graph", "show"},
	"index":                                  {"workspace", "", "build"},
	"init":                                   {"workspace", "", "create"},
	"inspect":                                {"model", "", "inspect"},
	"inspect-rule-dependencies":              {"model", "rule-dependencies", "inspect"},
	"integration-surface":                    {"operation", "surface", "show"},
	"issue-grant":                            {"governance", "grant", "issue"},
	"knowledge-context":                      {"knowledge", "context", "show"},
	"knowledge-data-design-candidate-review": {"knowledge", "data-design-candidate", "review"},
	"knowledge-qualify":                      {"knowledge", "", "qualify"},
	"knowledge-review-disclose":              {"knowledge", "review", "disclose"},
	"knowledge-review-handoff":               {"knowledge", "review", "handoff"},
	"knowledge-review-plan":                  {"knowledge", "review", "plan"},
	"lifecycle-status":                       {"deployment", "lifecycle", "status"},
	"messages":                               {"model", "", "list"},
	"migration-apply":                        {"database", "migration", "apply"},
	"migration-fingerprint":                  {"database", "migration", "show"},
	"model":                                  {"model", "", ""},
	"normalize-postgres-plan":                {"database", "postgres", "plan"},
	"observed-index":                         {"workspace", "observed-index", "show"},
	"okf-bundle":                             {"knowledge", "bundle", "export"},
	"operation-api":                          {"operation", "api", "show"},
	"operation-contract":                     {"operation", "contract", "show"},
	"operation-dialogue":                     {"operation", "dialogue", "show"},
	"operation-dialogue-index":               {"operation", "dialogue-index", "show"},
	"operation-dialogue-session":             {"operation", "dialogue-session", "show"},
	"operation-form":                         {"operation", "form", "show"},
	"operations":                             {"operations", "", "list"},
	"operations-manual":                      {"operations", "manual", "show"},
	"operations-timeline":                    {"operations", "timeline", "show"},
	"periods":                                {"rule", "", "list"},
	"plan-migration":                         {"database", "migration", "plan"},
	"plugin-candidate-set":                   {"plugin", "candidate-set", "show"},
	"plugin-catalog-search":                  {"plugin", "catalog", "search"},
	"plugin-dependency-closure":              {"plugin", "dependency-closure", "show"},
	"plugin-dependency-coupling":             {"plugin", "dependency-coupling", "show"},
	"plugin-inventory":                       {"plugin", "", "list"},
	"plugin-lock":                            {"plugin", "lock", "lock"},
	"plugin-lock-status":                     {"plugin", "lock", "status"},
	"plugin-package-adoption":                {"plugin", "package", "adopt"},
	"plugin-package-conformance":             {"plugin", "package", "check"},
	"plugin-package-materialize":             {"plugin", "package", "materialize"},
	"plugin-package-switch":                  {"plugin", "package", "switch"},
	"plugin-package-verify":                  {"plugin", "package", "verify"},
	"plugin-plan":                            {"plugin", "", "plan"},
	"plugin-resolve":                         {"plugin", "", "resolve"},
	"plugin-runtime-plan":                    {"plugin", "runtime", "plan"},
	"plugin-version-compatibility":           {"plugin", "version", "check"},
	"provider-capabilities":                  {"operation", "capabilities", "show"},
	"rea-evidence":                           {"adoption", "evidence", "show"},
	"recipes":                                {"model", "", "suggest"},
	"relation-query":                         {"operation", "relation", "query"},
	"release-graph":                          {"build", "release", "show"},
	"rename-plan":                            {"workspace", "", "plan"},
	"requirements":                           {"rule", "", "show"},
	"rule-constraint-plan":                   {"rule", "constraint", "plan"},
	"run-plan":                               {"rule", "run", "plan"},
	"scenario":                               {"rule", "", "run"},
	"schema-diff":                            {"database", "schema", "diff"},
	"self-build":                             {"build", "", "build"},
	"settings-sheets":                        {"model", "settings", "show"},
	"settings-status":                        {"deployment", "settings", "status"},
	"solution-release-graph":                 {"build", "solution", "show"},
	"source-index":                           {"workspace", "source-index", "show"},
	"source-status":                          {"workspace", "source", "status"},
	"target":                                 {"build", "", "build"},
	"target-readers":                         {"build", "readers", "list"},
	"test-cases":                             {"rule", "test-cases", "list"},
	"three-element":                          {"three-element", "", ""},
	"trace":                                  {"model", "", "trace"},
	"type-storage":                           {"database", "type-storage", "show"},
	"validate":                               {"rule", "", "validate"},
	"version":                                {"cli", "", "version"},
	"view":                                   {"model", "", "view"},
	"workbench-model":                        {"model", "", "show"},
	"workspace-files":                        {"workspace", "files", "list"},
	"world":                                  {"model", "", "show"},
}

// cliCommonVerbs is the shared action vocabulary. A placement declares its own
// verb because each command's action was decided when it was named; the set
// below is what subcommand names are split on (the last token wins) so that a
// nested command inherits the same verbs as its parent family. New top-level
// commands should choose from this set where one of the words fits.
var cliCommonVerbs = map[string]bool{
	"abort": true, "adopt": true, "apply": true, "build": true, "call": true,
	"catalog": true, "check": true, "classify": true, "complete": true,
	"create": true, "decide": true, "diff": true, "disclose": true,
	"evidence": true, "export": true, "grant": true, "handoff": true,
	"index": true, "init": true, "inspect": true, "introspect": true,
	"issue": true, "list": true, "lock": true, "materialize": true,
	"measure": true, "pause": true, "plan": true, "qualify": true,
	"query": true, "record": true, "reconcile": true, "recover": true,
	"resolve": true, "resume": true, "retry": true, "review": true,
	"run": true, "search": true, "show": true, "simulate": true,
	"start": true, "status": true, "suggest": true, "switch": true,
	"trace": true, "validate": true, "verify": true, "version": true,
	"view": true,
}

// splitSubcommandName splits the rest of a subcommand name into object and
// verb: the last token is the verb when it is one of cliCommonVerbs.
func splitSubcommandName(rest string) (object, verb string) {
	tokens := strings.Split(rest, "-")
	if len(tokens) > 1 && cliCommonVerbs[tokens[len(tokens)-1]] {
		return strings.Join(tokens[:len(tokens)-1], "-"), tokens[len(tokens)-1]
	}
	return "", rest
}

// cliCommandSystemSubcommand is one nested command of a parent command word.
type cliCommandSystemSubcommand struct {
	Name             string              `json:"name"`
	Namespace        string              `json:"namespace"`
	Object           string              `json:"object,omitempty"`
	Verb             string              `json:"verb,omitempty"`
	RequiredFlags    []string            `json:"requiredFlags,omitempty"`
	OptionalFlags    []string            `json:"optionalFlags,omitempty"`
	SchemaVersion    string              `json:"schemaVersion,omitempty"`
	Effect           string              `json:"effect,omitempty"`
	JSONContract     string              `json:"jsonContract,omitempty"`
	ResultShape      string              `json:"resultShape,omitempty"`
	Modes            []string            `json:"modes,omitempty"`
	ArgumentValues   map[string][]string `json:"argumentValues,omitempty"`
	ArgumentType     map[string]string   `json:"argumentType,omitempty"`
	ArgumentDefaults map[string]string   `json:"argumentDefaults,omitempty"`
	RepeatableFlags  []string            `json:"repeatableFlags,omitempty"`
	WriteFlags       []string            `json:"writeFlags,omitempty"`
}

// cliCommandSystemEntry is one top-level command word.
type cliCommandSystemEntry struct {
	Name             string                       `json:"name"`
	Namespace        string                       `json:"namespace"`
	Object           string                       `json:"object,omitempty"`
	Verb             string                       `json:"verb,omitempty"`
	Advertised       bool                         `json:"advertised"`
	Effect           string                       `json:"effect,omitempty"`
	JSONContract     string                       `json:"jsonContract,omitempty"`
	SchemaVersion    string                       `json:"schemaVersion,omitempty"`
	RequiredFlags    []string                     `json:"requiredFlags,omitempty"`
	OptionalFlags    []string                     `json:"optionalFlags,omitempty"`
	ResultShape      string                       `json:"resultShape,omitempty"`
	Modes            []string                     `json:"modes,omitempty"`
	ArgumentValues   map[string][]string          `json:"argumentValues,omitempty"`
	ArgumentType     map[string]string            `json:"argumentType,omitempty"`
	ArgumentDefaults map[string]string            `json:"argumentDefaults,omitempty"`
	RepeatableFlags  []string                     `json:"repeatableFlags,omitempty"`
	WriteFlags       []string                     `json:"writeFlags,omitempty"`
	Subcommands      []cliCommandSystemSubcommand `json:"subcommands,omitempty"`
}

// cliExitCodeRule is one row of the single table that maps a failure code to a
// process exit code. Exit codes follow Linux conventions: 0 success, 1 the
// command ran and its answer is negative or a runtime step failed, 2 the
// caller's argv or input was unusable, 3 the periodic check is not current.
type cliExitCodeRule struct {
	Code    string `json:"code"`
	Exit    int    `json:"exit"`
	Meaning string `json:"meaning"`
	// Note records a known call-site exception: a code whose exit is decided
	// somewhere other than the table today. The entry states the table's answer,
	// which is what envelopeExitCode applies; the note keeps the table honest
	// about paths that do not go through it. A note is a migration item (#6961
	// C4), not a second exit policy.
	Note string `json:"note,omitempty"`
}

// cliExitCodeRules is the single exit-code table. envelopeExitCode (and so
// every result-envelope failure) reads it; a code outside the table exits 2
// because an unclassified failure is a caller-visible argument/setup problem
// until a row says otherwise.
//
// A negative business answer (validation not satisfied, subject not found,
// stale snapshot) is exit 1, not an error: it is a successful run that
// answered "no".
var cliExitCodeRules = []cliExitCodeRule{
	{Code: "OK", Exit: 0, Meaning: "the command completed and wrote its result"},
	{Code: "SUBJECT_NOT_FOUND", Exit: 1, Meaning: "the named subject is not declared in this model"},
	{Code: "SUBJECT_AMBIGUOUS", Exit: 1, Meaning: "the name selects more than one subject"},
	{Code: "NAMESPACE_NOT_FOUND", Exit: 1, Meaning: "the named namespace is not declared in this model"},
	{Code: "VIEW_EXECUTION_FAILED", Exit: 1, Meaning: "the view query was prepared but its execution failed"},
	{Code: "STALE_SNAPSHOT", Exit: 2, Meaning: "the expected fingerprint no longer matches the current model",
		Note: "inspect, model * and trace decide this at their call site and exit 2 today; #6961 C4 proposes exit 1 with a versioned change, so the table states the current answer"},
	{Code: "STALE_BASE", Exit: 2, Meaning: "the stated merge base no longer matches the model"},
	{Code: "WORKSPACE_VALIDATION_FAILED", Exit: 1, Meaning: "validation ran and the workspace has errors"},
	{Code: "UNSUPPORTED_SUBJECT_KIND", Exit: 2, Meaning: "the subject kind is outside the set the command advertises"},
	{Code: "MODEL_LOAD_FAILED", Exit: 2, Meaning: "the model document the caller named cannot be admitted"},
	{Code: "INSPECTION_FAILED", Exit: 2, Meaning: "the selected Inspector provider could not answer"},
	{Code: "INSPECTION_PROVIDER_MISSING", Exit: 2, Meaning: "the declared Inspector provider is not registered"},
	{Code: "INSPECTION_PROVIDER_INVALID", Exit: 2, Meaning: "the Inspector provider's answer does not match its contract"},
	{Code: "INSPECTION_PROVIDER_UNAVAILABLE", Exit: 2, Meaning: "the selected Inspector provider is not available in this host"},
	{Code: "DECISION_NOT_FOUND", Exit: 1, Meaning: "the named decision table is not declared"},
	{Code: "DECISION_AMBIGUOUS", Exit: 1, Meaning: "the name selects more than one decision table"},
	{Code: "TARGET_BUILD_FAILED", Exit: 1, Meaning: "the target build started and did not finish"},
	{Code: "TARGET_PUBLISH_FAILED", Exit: 1, Meaning: "the artifact set was lowered but publishing failed"},
	{Code: "TARGET_VERIFICATION_FAILED", Exit: 1, Meaning: "the built application did not answer the caller's cases as expected"},
	{Code: "SELF_BUILD_CHILD_FAILED", Exit: 1, Meaning: "the self-build child process failed"},
	{Code: "COMMAND_EXECUTION_FAILED", Exit: 1, Meaning: "the command ran and its execution failed"},
	{Code: "BATCH_FAILED", Exit: 1, Meaning: "the batch ran and did not finish"},
	{Code: "INVALID_ARGUMENT", Exit: 2, Meaning: "the argv or an argument value is not usable"},
	{Code: "INVALID_DIRECTION", Exit: 2, Meaning: "-direction is not one of the advertised values"},
	{Code: "INVALID_DEPTH", Exit: 2, Meaning: "-depth is outside the advertised range"},
	{Code: "INVALID_LIMIT", Exit: 2, Meaning: "-limit is outside the advertised range"},
	{Code: "SUBJECT_REQUIRED", Exit: 2, Meaning: "the selector names no subject"},
	{Code: "INVALID_WORLD", Exit: 2, Meaning: "the World path is not a usable World"},
	{Code: "INVALID_DATABASE_ACCESS", Exit: 2, Meaning: "the database input contradicts the declaration"},
	{Code: "INPUT_LOAD_FAILED", Exit: 2, Meaning: "an input file the caller named cannot be read"},
	{Code: "WORKSPACE_LOAD_FAILED", Exit: 2, Meaning: "the workspace cannot be loaded"},
	{Code: "SOURCE_INDEX_FAILED", Exit: 2, Meaning: "the Source Index cannot be built or read"},
	{Code: "PARSE_ERROR", Exit: 2, Meaning: "the named input is not parseable as its declared shape"},
	{Code: "DRAFT_READ_FAILED", Exit: 2, Meaning: "the stored draft cannot be read"},
	{Code: "DRAFT_DECODE_FAILED", Exit: 2, Meaning: "the stored draft is not the declared JSON shape"},
	{Code: "PROCEDURE_LOAD_FAILED", Exit: 2, Meaning: "the business procedure cannot be read"},
	{Code: "UNKNOWN_ENVIRONMENT", Exit: 2, Meaning: "the named environment is not declared"},
	{Code: "INVALID_PLUGIN_LOCK", Exit: 2, Meaning: "the named plugin lock is not the declared shape"},
	{Code: "PLUGIN_LOCK_FAILED", Exit: 2, Meaning: "the plugin lock cannot be issued or read"},
	{Code: "PLUGIN_RESOLVE_FAILED", Exit: 2, Meaning: "the plugin selection cannot be resolved"},
	{Code: "PLUGIN_RUNTIME_PLAN_FAILED", Exit: 2, Meaning: "the runtime plan cannot be built"},
	{Code: "KNOWLEDGE_BUILD_FAILED", Exit: 2, Meaning: "a knowledge projection could not be built or read",
		Note: "one code still covers argument/build problems (exit 2) and fingerprint mismatches (exit 1 in knowledge-review paths) until #6961 C4 splits the classification"},
	{Code: "MIGRATION_SCOPE_REFUSED", Exit: 2, Meaning: "the plan is outside the scope this command may apply"},
	{Code: "MIGRATION_PRECONDITION_FAILED", Exit: 2, Meaning: "the plan's precondition did not hold"},
	{Code: "MIGRATION_APPLY_FAILED", Exit: 1, Meaning: "the statements started and one failed"},
	{Code: "NOT_CURRENT", Exit: 3, Meaning: "a periodic check ran and its answer is not current"},
}

// failureExitCode returns the exit code for one failure code from the single
// table. An unclassified code exits 2, the caller-problem default.
func failureExitCode(code string) int {
	for _, rule := range cliExitCodeRules {
		if rule.Code == code {
			return rule.Exit
		}
	}
	return 2
}

// cliCommandSystemCompletion describes the completion surface without
// repeating the command names: a caller generates the script with
// `tei completion <shell>`.
type cliCommandSystemCompletion struct {
	Shells []string `json:"shells"`
	Usage  string   `json:"usage"`
	Note   string   `json:"note"`
}

// cliCommandSystemFilter names the subset a caller asked for. It narrows
// commands[] only: namespaces, exitCodes and completion stay whole so a caller
// that filters still reads the same policy and the same shell surfaces.
type cliCommandSystemFilter struct {
	Namespace      string `json:"namespace,omitempty"`
	Verb           string `json:"verb,omitempty"`
	AdvertisedOnly bool   `json:"advertisedOnly,omitempty"`
}

func (f cliCommandSystemFilter) active() bool {
	return f.Namespace != "" || f.Verb != "" || f.AdvertisedOnly
}

// cliCommandSystem is the wire shape of `tei command-catalog`.
type cliCommandSystem struct {
	SchemaVersion string                     `json:"schemaVersion"`
	Scope         string                     `json:"scope"`
	Filters       *cliCommandSystemFilter    `json:"filters,omitempty"`
	Namespaces    []cliNamespace             `json:"namespaces"`
	Commands      []cliCommandSystemEntry    `json:"commands"`
	ExitCodes     []cliExitCodeRule          `json:"exitCodes"`
	Completion    cliCommandSystemCompletion `json:"completion"`
}

// cliCompletionShells are the shells `tei completion` emits. The set is
// deliberately the common Linux/macOS/Windows shells: bash, zsh, fish and
// PowerShell.
var cliCompletionShells = []string{"bash", "fish", "powershell", "zsh"}

// commandSystemCatalog derives the catalogue from the lists dispatch already
// uses. Nothing here restates a command word: acceptedCommands supplies the
// top-level words, commandCatalog supplies the advertised records and the
// model subcommands, and threeElementSubcommands supplies that family's
// grammar.
func commandSystemCatalog() cliCommandSystem {
	records := map[string]cliCommandRecord{}
	for _, record := range commandCatalog().Commands {
		records[record.Name] = record
	}
	entries := make([]cliCommandSystemEntry, 0, len(acceptedCommands))
	for _, name := range acceptedCommands {
		placement := cliCommandPlacements[name]
		entry := cliCommandSystemEntry{
			Name:      name,
			Namespace: placement.Namespace,
			Object:    placement.Object,
			Verb:      placement.Verb,
		}
		if record, ok := records[name]; ok {
			entry.Advertised = true
			entry.Effect = record.Effect
			entry.JSONContract = record.JSONContract
			entry.SchemaVersion = record.SchemaVersion
			entry.RequiredFlags = append([]string(nil), record.RequiredFlags...)
			entry.OptionalFlags = append([]string(nil), record.OptionalFlags...)
			entry.ResultShape = record.ResultShape
			entry.Modes = append([]string(nil), record.Modes...)
			entry.ArgumentValues = cloneStringSetMap(record.ArgumentValues)
			entry.ArgumentType = cloneStringMap(record.ArgumentType)
			entry.ArgumentDefaults = cloneStringMap(record.ArgumentDefaults)
			entry.RepeatableFlags = append([]string(nil), record.RepeatableFlags...)
			entry.WriteFlags = append([]string(nil), record.WriteFlags...)
		}
		entry.Subcommands = commandSystemSubcommands(name, records)
		entries = append(entries, entry)
	}
	return cliCommandSystem{
		SchemaVersion: cliCommandSystemSchemaVersion,
		Scope:         cliCommandSystemScope,
		Namespaces:    append([]cliNamespace(nil), cliCommandNamespaces...),
		Commands:      entries,
		ExitCodes:     append([]cliExitCodeRule(nil), cliExitCodeRules...),
		Completion: cliCommandSystemCompletion{
			Shells: append([]string(nil), cliCompletionShells...),
			Usage:  "tei completion <bash|zsh|fish|powershell>",
			Note:   "the script is generated from this catalogue; a command absent here is not suggested",
		},
	}
}

// modelSubcommandPlacements maps the model subcommand word (without the parent)
// to its placement. The verbs are chosen by the same rule as the top-level
// commands, but the names are not hyphenated consistently, so they are stated
// rather than guessed.
var modelSubcommandPlacements = map[string]cliCommandPlacement{
	"catalog":            {"model", "", "catalog"},
	"overview":           {"model", "", "show"},
	"locate":             {"model", "", "locate"},
	"search":             {"model", "", "search"},
	"document-draft":     {"model", "document", "draft"},
	"document-reconcile": {"model", "document", "reconcile"},
}

// commandSystemSubcommands returns the nested grammar of a parent command.
func commandSystemSubcommands(parent string, records map[string]cliCommandRecord) []cliCommandSystemSubcommand {
	switch parent {
	case "model":
		names := make([]string, 0, len(modelSubcommandPlacements))
		for name := range modelSubcommandPlacements {
			names = append(names, name)
		}
		sort.Strings(names)
		out := make([]cliCommandSystemSubcommand, 0, len(names))
		for _, name := range names {
			placement := modelSubcommandPlacements[name]
			sub := cliCommandSystemSubcommand{
				Name:      name,
				Namespace: placement.Namespace,
				Object:    placement.Object,
				Verb:      placement.Verb,
			}
			record, ok := records[parent+" "+name]
			if !ok {
				continue
			}
			sub.RequiredFlags = append([]string(nil), record.RequiredFlags...)
			sub.OptionalFlags = append([]string(nil), record.OptionalFlags...)
			sub.SchemaVersion = record.SchemaVersion
			sub.Effect = record.Effect
			sub.JSONContract = record.JSONContract
			sub.ResultShape = record.ResultShape
			sub.Modes = append([]string(nil), record.Modes...)
			sub.ArgumentValues = cloneStringSetMap(record.ArgumentValues)
			sub.ArgumentType = cloneStringMap(record.ArgumentType)
			sub.ArgumentDefaults = cloneStringMap(record.ArgumentDefaults)
			sub.RepeatableFlags = append([]string(nil), record.RepeatableFlags...)
			sub.WriteFlags = append([]string(nil), record.WriteFlags...)
			out = append(out, sub)
		}
		return out
	case "three-element":
		out := make([]cliCommandSystemSubcommand, 0, len(threeElementSubcommands))
		for _, sub := range threeElementSubcommands {
			object, verb := splitSubcommandName(sub.Name)
			out = append(out, cliCommandSystemSubcommand{
				Name:          sub.Name,
				Namespace:     "three-element",
				Object:        object,
				Verb:          verb,
				RequiredFlags: append([]string(nil), sub.RequiredFlags...),
				OptionalFlags: append([]string(nil), sub.OptionalFlags...),
				SchemaVersion: sub.Output,
			})
		}
		return out
	}
	return nil
}

// completionCandidates derives the words a shell may suggest from the same
// catalogue. Top-level words are sorted so the script is deterministic; the
// per-parent subcommand words use the order dispatch declares; the flag tokens
// come from the advertised command records, so a shell cannot suggest a flag
// the command does not read.
type completionCandidates struct {
	Commands    []string
	Subcommands map[string][]string
	Flags       map[string][]string
	// Values maps a command word to its closed flag value sets: flag name
	// (without the leading dash) -> advertised values.
	Values map[string]map[string][]string
	// SubFlags maps a parent command word to its subcommand words and the
	// flags each subcommand reads: parent -> subcommand -> flags.
	SubFlags map[string]map[string][]string
	// SubValues maps parent -> subcommand -> flag -> advertised values.
	SubValues map[string]map[string]map[string][]string
}

func completionWords() completionCandidates {
	commands := append([]string(nil), acceptedCommands...)
	sort.Strings(commands)
	catalog := commandSystemCatalog()
	subcommands := map[string][]string{}
	flags := map[string][]string{}
	values := map[string]map[string][]string{}
	subFlags := map[string]map[string][]string{}
	subValues := map[string]map[string]map[string][]string{}
	for _, entry := range catalog.Commands {
		if len(entry.Subcommands) > 0 {
			names := make([]string, 0, len(entry.Subcommands))
			entryFlags := map[string][]string{}
			entryValues := map[string]map[string][]string{}
			for _, sub := range entry.Subcommands {
				names = append(names, sub.Name)
				var tokens []string
				for _, name := range sub.RequiredFlags {
					tokens = append(tokens, "-"+name)
				}
				for _, name := range sub.OptionalFlags {
					tokens = append(tokens, "-"+name)
				}
				if len(tokens) > 0 {
					entryFlags[sub.Name] = tokens
				}
				if len(sub.ArgumentValues) > 0 {
					entryValues[sub.Name] = cloneStringSetMap(sub.ArgumentValues)
				}
			}
			subcommands[entry.Name] = names
			if len(entryFlags) > 0 {
				subFlags[entry.Name] = entryFlags
			}
			if len(entryValues) > 0 {
				subValues[entry.Name] = entryValues
			}
			continue
		}
		if !entry.Advertised {
			continue
		}
		var tokens []string
		for _, name := range entry.RequiredFlags {
			tokens = append(tokens, "-"+name)
		}
		for _, name := range entry.OptionalFlags {
			tokens = append(tokens, "-"+name)
		}
		if len(tokens) > 0 {
			flags[entry.Name] = tokens
		}
		if len(entry.ArgumentValues) > 0 {
			values[entry.Name] = cloneStringSetMap(entry.ArgumentValues)
		}
	}
	return completionCandidates{
		Commands:    commands,
		Subcommands: subcommands,
		Flags:       flags,
		Values:      values,
		SubFlags:    subFlags,
		SubValues:   subValues,
	}
}

// completionScript returns the completion script for one shell.
func completionScript(shell string) (string, error) {
	words := completionWords()
	switch shell {
	case "bash":
		return bashCompletion(words), nil
	case "zsh":
		return zshCompletion(words), nil
	case "fish":
		return fishCompletion(words), nil
	case "powershell":
		return powershellCompletion(words), nil
	}
	return "", fmt.Errorf("unknown shell %q: expected bash, zsh, fish or powershell", shell)
}

func completionWordsList(words []string) string {
	return strings.Join(words, " ")
}

func bashCompletion(words completionCandidates) string {
	var out strings.Builder
	out.WriteString("# bash completion for tei, generated by `tei completion bash`.\n")
	out.WriteString("# The words and flags come from the same catalogue as `tei command-catalog`.\n")
	out.WriteString("_tei_complete() {\n")
	out.WriteString("    local cur prev flags\n")
	out.WriteString("    cur=\"${COMP_WORDS[COMP_CWORD]}\"\n")
	out.WriteString("    prev=\"${COMP_WORDS[COMP_CWORD-1]}\"\n")
	out.WriteString("    if [ \"$COMP_CWORD\" -eq 1 ]; then\n")
	fmt.Fprintf(&out, "        COMPREPLY=( $(compgen -W \"%s\" -- \"$cur\") )\n", completionWordsList(words.Commands))
	out.WriteString("        return 0\n")
	out.WriteString("    fi\n")
	out.WriteString("    case \"${COMP_WORDS[1]}\" in\n")
	for _, parent := range sortedSubcommandParents(words.Subcommands) {
		fmt.Fprintf(&out, "        %s)\n", parent)
		out.WriteString("            if [ \"$COMP_CWORD\" -eq 2 ] && [[ \"$cur\" != -* ]]; then\n")
		fmt.Fprintf(&out, "                COMPREPLY=( $(compgen -W \"%s\" -- \"$cur\") )\n", completionWordsList(words.Subcommands[parent]))
		out.WriteString("                return 0\n")
		out.WriteString("            fi\n")
		out.WriteString("            if [ \"$COMP_CWORD\" -eq 3 ]; then\n")
		out.WriteString("                if [[ \"$prev\" == -* ]]; then\n")
		out.WriteString("                    case \"${COMP_WORDS[2]}:$prev\" in\n")
		for _, sub := range sortedSubValueSubs(words.SubValues, parent) {
			for _, flag := range sortedValueFlags(words.SubValues[parent][sub]) {
				fmt.Fprintf(&out, "                        %s:-%s) COMPREPLY=( $(compgen -W \"%s\" -- \"$cur\") ); return 0;;\n",
					sub, flag, completionWordsList(words.SubValues[parent][sub][flag]))
			}
		}
		out.WriteString("                    esac\n")
		out.WriteString("                fi\n")
		out.WriteString("                if [[ \"$cur\" == -* ]]; then\n")
		out.WriteString("                    flags=\"\"\n")
		out.WriteString("                    case \"${COMP_WORDS[2]}\" in\n")
		for _, sub := range sortedSubFlags(words.SubFlags, parent) {
			fmt.Fprintf(&out, "                        %s) flags=\"%s\";;\n", sub, completionWordsList(words.SubFlags[parent][sub]))
		}
		out.WriteString("                    esac\n")
		out.WriteString("                    COMPREPLY=( $(compgen -W \"-h -help $flags\" -- \"$cur\") )\n")
		out.WriteString("                    return 0\n")
		out.WriteString("                fi\n")
		out.WriteString("            fi\n")
		out.WriteString("            ;;\n")
	}
	out.WriteString("    esac\n")
	out.WriteString("    if [[ \"$cur\" == -* ]]; then\n")
	out.WriteString("        case \"${COMP_WORDS[1]}\" in\n")
	for _, command := range sortedFlagCommands(words.Flags) {
		fmt.Fprintf(&out, "            %s) flags=\"%s\";;\n", command, completionWordsList(words.Flags[command]))
	}
	out.WriteString("        esac\n")
	out.WriteString("        COMPREPLY=( $(compgen -W \"-h -help $flags\" -- \"$cur\") )\n")
	out.WriteString("        return 0\n")
	out.WriteString("    fi\n")
	out.WriteString("    if [[ \"$prev\" == -* ]]; then\n")
	out.WriteString("        case \"${COMP_WORDS[1]}:$prev\" in\n")
	for _, command := range sortedValueCommands(words.Values) {
		for _, flag := range sortedValueFlags(words.Values[command]) {
			fmt.Fprintf(&out, "            %s:-%s) COMPREPLY=( $(compgen -W \"%s\" -- \"$cur\") ); return 0;;\n",
				command, flag, completionWordsList(words.Values[command][flag]))
		}
	}
	out.WriteString("        esac\n")
	out.WriteString("    fi\n")
	out.WriteString("    COMPREPLY=()\n")
	out.WriteString("}\n")
	out.WriteString("complete -F _tei_complete tei\n")
	return out.String()
}

func zshCompletion(words completionCandidates) string {
	var out strings.Builder
	out.WriteString("#compdef tei\n")
	out.WriteString("# zsh completion for tei, generated by `tei completion zsh`.\n")
	out.WriteString("# The words and flags come from the same catalogue as `tei command-catalog`.\n")
	out.WriteString("_tei() {\n")
	out.WriteString("    local -a commands\n")
	fmt.Fprintf(&out, "    commands=(%s)\n", completionWordsList(words.Commands))
	out.WriteString("    if (( CURRENT == 2 )); then\n")
	out.WriteString("        _describe 'command' commands\n")
	out.WriteString("        return\n")
	out.WriteString("    fi\n")
	out.WriteString("    case \"${words[2]}\" in\n")
	for _, parent := range sortedSubcommandParents(words.Subcommands) {
		fmt.Fprintf(&out, "        %s)\n", parent)
		out.WriteString("            if (( CURRENT == 3 )) && [[ \"${words[CURRENT]}\" != -* ]]; then\n")
		fmt.Fprintf(&out, "                local -a subcommands\n                subcommands=(%s)\n", completionWordsList(words.Subcommands[parent]))
		out.WriteString("                _describe 'subcommand' subcommands\n")
		out.WriteString("                return\n")
		out.WriteString("            fi\n")
		out.WriteString("            if (( CURRENT == 4 )); then\n")
		out.WriteString("                if [[ \"${words[CURRENT-1]}\" == -* ]]; then\n")
		out.WriteString("                    local -a subvalues\n")
		out.WriteString("                    case \"${words[3]}:${words[CURRENT-1]}\" in\n")
		for _, sub := range sortedSubValueSubs(words.SubValues, parent) {
			for _, flag := range sortedValueFlags(words.SubValues[parent][sub]) {
				fmt.Fprintf(&out, "                        %s:-%s) subvalues=(%s);;\n", sub, flag,
					completionWordsList(words.SubValues[parent][sub][flag]))
			}
		}
		out.WriteString("                    esac\n")
		out.WriteString("                    if (( ${#subvalues} > 0 )); then\n")
		out.WriteString("                        _describe 'value' subvalues\n")
		out.WriteString("                        return\n")
		out.WriteString("                    fi\n")
		out.WriteString("                fi\n")
		out.WriteString("                if [[ \"${words[CURRENT]}\" == -* ]]; then\n")
		out.WriteString("                    local -a subflags\n                    subflags=(-h -help)\n")
		out.WriteString("                    case \"${words[3]}\" in\n")
		for _, sub := range sortedSubFlags(words.SubFlags, parent) {
			fmt.Fprintf(&out, "                        %s) subflags+=(%s);;\n", sub, completionWordsList(words.SubFlags[parent][sub]))
		}
		out.WriteString("                    esac\n")
		out.WriteString("                    _describe 'flag' subflags\n")
		out.WriteString("                    return\n")
		out.WriteString("                fi\n")
		out.WriteString("            fi\n")
		out.WriteString("            ;;\n")
	}
	out.WriteString("    esac\n")
	out.WriteString("    if [[ \"${words[CURRENT]}\" == -* ]]; then\n")
	out.WriteString("        local -a flags\n        flags=(-h -help)\n")
	out.WriteString("        case \"${words[2]}\" in\n")
	for _, command := range sortedFlagCommands(words.Flags) {
		fmt.Fprintf(&out, "            %s) flags+=(%s);;\n", command, completionWordsList(words.Flags[command]))
	}
	out.WriteString("        esac\n")
	out.WriteString("        _describe 'flag' flags\n")
	out.WriteString("        return\n")
	out.WriteString("    fi\n")
	out.WriteString("    if [[ \"${words[CURRENT-1]}\" == -* ]]; then\n")
	out.WriteString("        local -a values\n")
	out.WriteString("        case \"${words[2]}:${words[CURRENT-1]}\" in\n")
	for _, command := range sortedValueCommands(words.Values) {
		for _, flag := range sortedValueFlags(words.Values[command]) {
			fmt.Fprintf(&out, "            %s:-%s) values=(%s);;\n", command, flag,
				completionWordsList(words.Values[command][flag]))
		}
	}
	out.WriteString("        esac\n")
	out.WriteString("        if (( ${#values} > 0 )); then\n")
	out.WriteString("            _describe 'value' values\n")
	out.WriteString("            return\n")
	out.WriteString("        fi\n")
	out.WriteString("    fi\n")
	out.WriteString("    _arguments '*: :_files'\n")
	out.WriteString("}\n")
	out.WriteString("_tei \"$@\"\n")
	return out.String()
}

func fishCompletion(words completionCandidates) string {
	var out strings.Builder
	out.WriteString("# fish completion for tei, generated by `tei completion fish`.\n")
	out.WriteString("# The words and flags come from the same catalogue as `tei command-catalog`.\n")
	out.WriteString("complete -c tei -f -n \"__fish_use_subcommand\" -a \"-h\" -d \"print help\"\n")
	for _, command := range words.Commands {
		fmt.Fprintf(&out, "complete -c tei -f -n \"__fish_use_subcommand\" -a \"%s\"\n", command)
	}
	for _, parent := range sortedSubcommandParents(words.Subcommands) {
		for _, sub := range words.Subcommands[parent] {
			fmt.Fprintf(&out, "complete -c tei -f -n \"__fish_seen_subcommand_from %s\" -a \"%s\"\n", parent, sub)
		}
	}
	for _, parent := range sortedSubFlagsParents(words.SubFlags) {
		for _, sub := range sortedSubFlags(words.SubFlags, parent) {
			for _, flag := range words.SubFlags[parent][sub] {
				fmt.Fprintf(&out, "complete -c tei -f -n \"__fish_seen_subcommand_from %s; and __fish_seen_subcommand_from %s\" -a \"%s\"\n",
					parent, sub, flag)
			}
		}
	}
	for _, parent := range sortedSubValueParents(words.SubValues) {
		for _, sub := range sortedSubValueSubs(words.SubValues, parent) {
			for _, flag := range sortedValueFlags(words.SubValues[parent][sub]) {
				fmt.Fprintf(&out, "complete -c tei -f -n \"__fish_seen_subcommand_from %s; and __fish_seen_subcommand_from %s; and __fish_prev_arg_in -%s\" -a \"%s\"\n",
					parent, sub, flag, completionWordsList(words.SubValues[parent][sub][flag]))
			}
		}
	}
	for _, command := range sortedFlagCommands(words.Flags) {
		for _, flag := range words.Flags[command] {
			fmt.Fprintf(&out, "complete -c tei -f -n \"__fish_seen_subcommand_from %s\" -a \"%s\"\n", command, flag)
		}
	}
	for _, command := range sortedValueCommands(words.Values) {
		for _, flag := range sortedValueFlags(words.Values[command]) {
			fmt.Fprintf(&out, "complete -c tei -f -n \"__fish_seen_subcommand_from %s; and __fish_prev_arg_in -%s\" -a \"%s\"\n",
				command, flag, completionWordsList(words.Values[command][flag]))
		}
	}
	return out.String()
}

func powershellCompletion(words completionCandidates) string {
	var out strings.Builder
	out.WriteString("# PowerShell completion for tei, generated by `tei completion powershell`.\n")
	out.WriteString("# The words and flags come from the same catalogue as `tei command-catalog`.\n")
	out.WriteString("Register-ArgumentCompleter -Native -CommandName tei -ScriptBlock {\n")
	out.WriteString("    param($wordToComplete, $commandAst, $cursorPosition)\n")
	out.WriteString("    $tokens = @($commandAst.CommandElements | ForEach-Object { $_.ToString() })\n")
	out.WriteString("    if ($wordToComplete -like '-*') {\n")
	out.WriteString("        $flags = @('-h', '-help')\n")
	out.WriteString("        if ($tokens.Count -gt 1) {\n")
	out.WriteString("            switch ($tokens[1]) {\n")
	for _, command := range sortedFlagCommands(words.Flags) {
		fmt.Fprintf(&out, "                '%s' { $flags += @(%s) }\n", command, powershellStringList(words.Flags[command]))
	}
	out.WriteString("            }\n")
	out.WriteString("            if ($tokens.Count -gt 2) {\n")
	out.WriteString("                switch ($tokens[1] + ':' + $tokens[2]) {\n")
	for _, parent := range sortedSubFlagsParents(words.SubFlags) {
		for _, sub := range sortedSubFlags(words.SubFlags, parent) {
			fmt.Fprintf(&out, "                    '%s:%s' { $flags += @(%s) }\n", parent, sub,
				powershellStringList(words.SubFlags[parent][sub]))
		}
	}
	out.WriteString("                }\n")
	out.WriteString("            }\n")
	out.WriteString("        }\n")
	out.WriteString("        $flags | Where-Object { $_ -like \"$wordToComplete*\" } | ForEach-Object {\n")
	out.WriteString("            [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)\n")
	out.WriteString("        }\n")
	out.WriteString("        return\n")
	out.WriteString("    }\n")
	out.WriteString("    if ($tokens.Count -gt 2) {\n")
	out.WriteString("        $prev = $tokens[-2]\n")
	out.WriteString("        $values = @()\n")
	out.WriteString("        switch ($tokens[1] + ':' + $prev) {\n")
	for _, command := range sortedValueCommands(words.Values) {
		for _, flag := range sortedValueFlags(words.Values[command]) {
			fmt.Fprintf(&out, "            '%s:-%s' { $values = @(%s) }\n", command, flag,
				powershellStringList(words.Values[command][flag]))
		}
	}
	out.WriteString("        }\n")
	out.WriteString("        switch ($tokens[1] + ':' + $tokens[2] + ':' + $prev) {\n")
	for _, parent := range sortedSubValueParents(words.SubValues) {
		for _, sub := range sortedSubValueSubs(words.SubValues, parent) {
			for _, flag := range sortedValueFlags(words.SubValues[parent][sub]) {
				fmt.Fprintf(&out, "            '%s:%s:-%s' { $values = @(%s) }\n", parent, sub, flag,
					powershellStringList(words.SubValues[parent][sub][flag]))
			}
		}
	}
	out.WriteString("        }\n")
	out.WriteString("        if ($values.Count -gt 0) {\n")
	out.WriteString("            $values | Where-Object { $_ -like \"$wordToComplete*\" } | ForEach-Object {\n")
	out.WriteString("                [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)\n")
	out.WriteString("            }\n")
	out.WriteString("            return\n")
	out.WriteString("        }\n")
	out.WriteString("    }\n")
	out.WriteString("    $candidates = @(\n")
	for _, command := range words.Commands {
		fmt.Fprintf(&out, "        '%s'\n", command)
	}
	out.WriteString("    )\n")
	out.WriteString("    if ($tokens.Count -gt 1) {\n")
	out.WriteString("        switch ($tokens[1]) {\n")
	for _, parent := range sortedSubcommandParents(words.Subcommands) {
		fmt.Fprintf(&out, "            '%s' {\n", parent)
		out.WriteString("                $candidates = @(\n")
		for _, sub := range words.Subcommands[parent] {
			fmt.Fprintf(&out, "                    '%s'\n", sub)
		}
		out.WriteString("                )\n")
		out.WriteString("            }\n")
	}
	out.WriteString("        }\n")
	out.WriteString("    }\n")
	out.WriteString("    $candidates | Where-Object { $_ -like \"$wordToComplete*\" } | ForEach-Object {\n")
	out.WriteString("        [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)\n")
	out.WriteString("    }\n")
	out.WriteString("}\n")
	return out.String()
}

func sortedFlagCommands(flags map[string][]string) []string {
	keys := make([]string, 0, len(flags))
	for key := range flags {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedValueCommands(values map[string]map[string][]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedValueFlags(values map[string][]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// sortedSubFlags returns the sorted subcommand words of one parent in a
// parent -> subcommand -> flags/value map.
func sortedSubFlags(values map[string]map[string][]string, parent string) []string {
	keys := make([]string, 0, len(values[parent]))
	for key := range values[parent] {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedSubFlagsParents(values map[string]map[string][]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedSubValueParents(values map[string]map[string]map[string][]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedSubValueSubs(values map[string]map[string]map[string][]string, parent string) []string {
	keys := make([]string, 0, len(values[parent]))
	for key := range values[parent] {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// powershellStringList renders flag tokens as a single-quoted PowerShell
// array body: '-workspace', '-world'.
func powershellStringList(tokens []string) string {
	quoted := make([]string, 0, len(tokens))
	for _, token := range tokens {
		quoted = append(quoted, "'"+token+"'")
	}
	return strings.Join(quoted, ", ")
}

func sortedSubcommandParents(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// filterCommandSystem narrows commands[] to the requested namespace, verb or
// advertised subset. A parent command survives a verb filter when one of its
// subcommands has that verb: `-verb plan` must not hide `model` entirely when
// a nested command plans. The filter is echoed in the document so a consumer
// knows it read a subset, not the whole dispatch surface.
func filterCommandSystem(catalog cliCommandSystem, filter cliCommandSystemFilter) cliCommandSystem {
	if !filter.active() {
		return catalog
	}
	filtered := make([]cliCommandSystemEntry, 0, len(catalog.Commands))
	for _, entry := range catalog.Commands {
		if filter.Namespace != "" && entry.Namespace != filter.Namespace {
			continue
		}
		if filter.AdvertisedOnly && !entry.Advertised && len(entry.Subcommands) == 0 {
			continue
		}
		if filter.Verb != "" && entry.Verb != filter.Verb && !subcommandHasVerb(entry, filter.Verb) {
			continue
		}
		filtered = append(filtered, entry)
	}
	catalog.Commands = filtered
	echo := filter
	catalog.Filters = &echo
	return catalog
}

func subcommandHasVerb(entry cliCommandSystemEntry, verb string) bool {
	for _, sub := range entry.Subcommands {
		if sub.Verb == verb {
			return true
		}
	}
	return false
}

// runCommandCatalogCommand implements `tei command-catalog`: JSON on stdout,
// -h on stdout, and an argument refusal on stderr with exit 2. The optional
// filters narrow commands[] without changing the policy sections.
func runCommandCatalogCommand(args []string, out io.Writer, errOut io.Writer) (int, error) {
	fs := flag.NewFlagSet("command-catalog", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	namespace := fs.String("namespace", "", "only commands of this namespace; `tei help <namespace>` lists them")
	verb := fs.String("verb", "", "only commands with this verb (subcommand verbs count)")
	advertisedOnly := fs.Bool("advertised", false, "only commands the read-only discovery catalogue advertises (parents kept)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(out, commandCatalogHelpText())
			return 0, nil
		}
		fmt.Fprintf(errOut, "command-catalog: %v\n", err)
		return 2, nil
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, "command-catalog does not accept positional arguments")
		return 2, nil
	}
	if *namespace != "" {
		if _, ok := namespaceID(*namespace); !ok {
			fmt.Fprintf(errOut, "unknown namespace %q; namespaces: %s\n", *namespace, strings.Join(namespaceIDs(), "|"))
			return 2, nil
		}
	}
	filter := cliCommandSystemFilter{Namespace: *namespace, Verb: *verb, AdvertisedOnly: *advertisedOnly}
	catalog := filterCommandSystem(commandSystemCatalog(), filter)
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(catalog); err != nil {
		return 2, err
	}
	return 0, nil
}

// runCompletionCommand implements `tei completion <shell>`.
func runCompletionCommand(args []string, out io.Writer, errOut io.Writer) (int, error) {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "-help") {
		fmt.Fprint(out, completionHelpText())
		return 0, nil
	}
	if len(args) != 1 {
		fmt.Fprintf(errOut, "completion requires exactly one shell: %s\n", strings.Join(cliCompletionShells, "|"))
		return 2, nil
	}
	script, err := completionScript(args[0])
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2, nil
	}
	if _, err := io.WriteString(out, script); err != nil {
		return 2, err
	}
	return 0, nil
}

func commandCatalogHelpText() string {
	return "usage: tei command-catalog [-namespace <id>] [-verb <verb>] [-advertised]\n" +
		"\tprint the whole dispatched command system as JSON: namespaces, verbs,\n" +
		"\tthe typed output contract of advertised commands, the exit-code table and\n" +
		"\tthe nested subcommand grammar.\n" +
		"\t-namespace, -verb and -advertised narrow commands[] only; namespaces,\n" +
		"\texitCodes and completion stay whole. An unknown namespace exits 2.\n"
}

func completionHelpText() string {
	return "usage: tei completion <bash|zsh|fish|powershell>\n\tprint a completion script generated from `tei command-catalog`; the words\n\tmatch the commands this binary dispatches. No other arguments\n"
}

// namespaceID returns the declared namespace with the given id.
func namespaceID(id string) (cliNamespace, bool) {
	for _, namespace := range cliCommandNamespaces {
		if namespace.ID == id {
			return namespace, true
		}
	}
	return cliNamespace{}, false
}

// namespaceIDs returns the declared namespace ids, sorted. The order is the
// suggestion order for an unknown name and the index `tei help` points at.
func namespaceIDs() []string {
	ids := make([]string, 0, len(cliCommandNamespaces))
	for _, namespace := range cliCommandNamespaces {
		ids = append(ids, namespace.ID)
	}
	sort.Strings(ids)
	return ids
}

// namespaceHelpText lists the commands of one namespace from the catalogue.
// The namespace is a logical grouping, not an argv path: every listed command
// is still invoked with its flat name, which the listing shows in full.
func namespaceHelpText(namespace cliNamespace) string {
	var out strings.Builder
	fmt.Fprintf(&out, "usage: tei help %s\n", namespace.ID)
	fmt.Fprintf(&out, "namespace: %s  E%s\n\n", namespace.ID, namespace.Summary)
	out.WriteString("  command (verb; advertised; output contract)\n")
	commands := commandSystemCatalog().Commands
	for _, entry := range commands {
		if entry.Namespace != namespace.ID {
			continue
		}
		line := "  " + entry.Name
		if entry.Verb != "" {
			line += " (" + entry.Verb
		} else {
			line += " (-"
		}
		if entry.Object != "" && entry.Object != entry.Verb {
			line += " on " + entry.Object
		}
		if entry.Advertised {
			line += "; read-only discovery"
		} else {
			line += "; not in read-only discovery"
		}
		if entry.SchemaVersion != "" {
			line += "; " + entry.SchemaVersion
		}
		line += ")"
		if len(entry.Subcommands) > 0 {
			var names []string
			for _, sub := range entry.Subcommands {
				names = append(names, sub.Name)
			}
			line += " subcommands: " + strings.Join(names, "|")
		}
		out.WriteString(line + "\n")
	}
	out.WriteString("\nrun `tei <command> -h` for one command's flags; `tei command-catalog` has the JSON.\n")
	return out.String()
}

// runNamespaceHelpCommand implements `tei help <namespace>`. An unknown
// namespace is a caller error (exit 2) that names the closed set, not an empty
// listing.
func runNamespaceHelpCommand(id string, out io.Writer, errOut io.Writer) (int, error) {
	namespace, ok := namespaceID(id)
	if !ok {
		fmt.Fprintf(errOut, "unknown namespace %q; namespaces: %s\n", id, strings.Join(namespaceIDs(), "|"))
		return 2, nil
	}
	if _, err := io.WriteString(out, namespaceHelpText(namespace)); err != nil {
		return 2, err
	}
	return 0, nil
}
