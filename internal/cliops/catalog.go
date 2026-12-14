// Package cliops is the shared wire contract of the TEI CLI command system
// (P0-2, #6920, #1158, #6961). It holds the document `tei command-catalog`
// writes and the one exit-code table, so a Go consumer (an MCP adapter, a
// Studio host, a DSL Shell) can read the same command system without copying
// the shapes or the policy.
//
// The package does not own the command list: cmd/tei derives it from
// acceptedCommands and the discovery catalogue and builds a Catalog. What lives
// here is only what a second entrance must agree with: the JSON types, the
// lookup, and the failure-code -> exit-code table.
package cliops

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

// CatalogSchemaVersion is the wire version of `tei command-catalog`. It moves
// only when a field changes meaning or type, not when a field is added.
const CatalogSchemaVersion = "tei.cli.command-catalog/v0"

// CatalogScope says a whole document covers the dispatch surface, not the
// read-only subset `tei commands` advertises.
const CatalogScope = "all-dispatched-commands"

// Namespace is one logical command family.
type Namespace struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
}

// ArgumentConstraint is the typed bound a downstream entrance applies when it
// turns a command flag into an input-schema property (the MCP adapter, #3420).
// It is additive to the closed value set (ArgumentValues): a flag may have a
// type and a range without a closed set, a closed set without a range, or both.
type ArgumentConstraint struct {
	Type    string `json:"type,omitempty"`
	Minimum *int   `json:"minimum,omitempty"`
	Maximum *int   `json:"maximum,omitempty"`
}

// Subcommand is one nested command of a parent command word.
type Subcommand struct {
	Name                string                        `json:"name"`
	Namespace           string                        `json:"namespace"`
	Object              string                        `json:"object,omitempty"`
	Verb                string                        `json:"verb,omitempty"`
	RequiredFlags       []string                      `json:"requiredFlags,omitempty"`
	OptionalFlags       []string                      `json:"optionalFlags,omitempty"`
	SchemaVersion       string                        `json:"schemaVersion,omitempty"`
	Effect              string                        `json:"effect,omitempty"`
	JSONContract        string                        `json:"jsonContract,omitempty"`
	ResultShape         string                        `json:"resultShape,omitempty"`
	Modes               []string                      `json:"modes,omitempty"`
	ArgumentValues      map[string][]string           `json:"argumentValues,omitempty"`
	ArgumentType        map[string]string             `json:"argumentType,omitempty"`
	ArgumentDefaults    map[string]string             `json:"argumentDefaults,omitempty"`
	ArgumentConstraints map[string]ArgumentConstraint `json:"argumentConstraints,omitempty"`
	RepeatableFlags     []string                      `json:"repeatableFlags,omitempty"`
	WriteFlags          []string                      `json:"writeFlags,omitempty"`
}

// Command is one top-level command word.
type Command struct {
	Name                string                        `json:"name"`
	Namespace           string                        `json:"namespace"`
	Object              string                        `json:"object,omitempty"`
	Verb                string                        `json:"verb,omitempty"`
	Advertised          bool                          `json:"advertised"`
	Effect              string                        `json:"effect,omitempty"`
	JSONContract        string                        `json:"jsonContract,omitempty"`
	SchemaVersion       string                        `json:"schemaVersion,omitempty"`
	RequiredFlags       []string                      `json:"requiredFlags,omitempty"`
	OptionalFlags       []string                      `json:"optionalFlags,omitempty"`
	ResultShape         string                        `json:"resultShape,omitempty"`
	Modes               []string                      `json:"modes,omitempty"`
	ArgumentValues      map[string][]string           `json:"argumentValues,omitempty"`
	ArgumentType        map[string]string             `json:"argumentType,omitempty"`
	ArgumentDefaults    map[string]string             `json:"argumentDefaults,omitempty"`
	ArgumentConstraints map[string]ArgumentConstraint `json:"argumentConstraints,omitempty"`
	RepeatableFlags     []string                      `json:"repeatableFlags,omitempty"`
	WriteFlags          []string                      `json:"writeFlags,omitempty"`
	Subcommands         []Subcommand                  `json:"subcommands,omitempty"`
}

// Filter names the subset a caller asked for. It narrows Commands only:
// namespaces, exit codes and completion stay whole. Command selects exactly
// one canonical command (or the namespaced spelling that resolves to it).
type Filter struct {
	Namespace      string `json:"namespace,omitempty"`
	Verb           string `json:"verb,omitempty"`
	AdvertisedOnly bool   `json:"advertisedOnly,omitempty"`
	Command        string `json:"command,omitempty"`
}

// Active reports whether the filter narrows anything.
func (f Filter) Active() bool {
	return f.Namespace != "" || f.Verb != "" || f.AdvertisedOnly || f.Command != ""
}

// ExitRule is one row of the single failure-code -> exit-code table. Exit codes
// follow Linux conventions: 0 success, 1 the command ran and its answer is
// negative or a runtime step failed, 2 the caller's argv or input was
// unusable, 3 a periodic check is not current.
type ExitRule struct {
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

// ExitRules is the single exit-code table. A code outside the table exits 2:
// an unclassified failure is a caller-visible argument/setup problem until a
// row says otherwise. A negative business answer (validation not satisfied,
// subject not found, stale snapshot) is exit 1, not an error.
var ExitRules = []ExitRule{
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
	{Code: "UNVALIDATED_CANDIDATES", Exit: 1, Meaning: "diagnostic candidates were reported without validation or authorization; the caller asked for the unvalidated view"},
	{Code: "INVALID_ARGUMENT", Exit: 2, Meaning: "the argv or an argument value is not usable"},
	{Code: "INVALID_DIRECTION", Exit: 2, Meaning: "-direction is not one of the advertised values"},
	{Code: "INVALID_DEPTH", Exit: 2, Meaning: "-depth is outside the advertised range"},
	{Code: "INVALID_LIMIT", Exit: 2, Meaning: "-limit is outside the advertised range"},
	{Code: "SUBJECT_REQUIRED", Exit: 2, Meaning: "the selector names no subject"},
	{Code: "INVALID_WORLD", Exit: 2, Meaning: "the World path is not a usable World"},
	{Code: "INVALID_DATABASE_ACCESS", Exit: 2, Meaning: "the database input contradicts the declaration"},
	{Code: "INPUT_LOAD_FAILED", Exit: 2, Meaning: "an input file the caller named cannot be read"},
	{Code: "WORKSPACE_LOAD_FAILED", Exit: 2, Meaning: "the workspace cannot be loaded",
		Note: "deployment-status and collection-save call sites exit 1 for the same code until #6961 C4 splits the classification"},
	{Code: "POSTGRES_STORE_UNCONFIGURED", Exit: 2, Meaning: "the store DSN is not set, so the database was not reached"},
	{Code: "POSTGRES_STORE_COMPOSE_FAILED", Exit: 1, Meaning: "the store-backed operation ran and its composition failed"},
	{Code: "OPERATION_NOT_DERIVED", Exit: 1, Meaning: "the named operation is not derived for this application"},
	{Code: "OPERATION_UNBOUND", Exit: 1, Meaning: "the derived operation has no bound capability or executor"},
	{Code: "COLLECTION_DETAIL_SET_MISSING", Exit: 1, Meaning: "the operation contract names no detail set for the collection"},
	{Code: "COLLECTION_DETAIL_SET_SHAPE", Exit: 2, Meaning: "the record is not the declared collection input shape"},
	{Code: "COLLECTION_DIGEST_REQUIRED", Exit: 2, Meaning: "the record carries no detail-set digest, so the replacement cannot be checked"},
	{Code: "COLLECTION_SAVE_FAILED", Exit: 1, Meaning: "the collection save ran and the adapter refused or failed"},
	{Code: "SOURCE_INDEX_FAILED", Exit: 2, Meaning: "the Source Index cannot be built or read"},
	{Code: "PARSE_ERROR", Exit: 2, Meaning: "the named input is not parseable as its declared shape"},
	{Code: "DRAFT_READ_FAILED", Exit: 2, Meaning: "the stored draft cannot be read"},
	{Code: "DRAFT_DECODE_FAILED", Exit: 2, Meaning: "the stored draft is not the declared JSON shape"},
	{Code: "PROCEDURE_LOAD_FAILED", Exit: 2, Meaning: "the business procedure cannot be read"},
	{Code: "UNKNOWN_ENVIRONMENT", Exit: 2, Meaning: "the named environment is not declared"},
	{Code: "INVALID_PLUGIN_LOCK", Exit: 2, Meaning: "the named plugin lock is not the declared shape"},
	{Code: "PLUGIN_LOCK_FAILED", Exit: 2, Meaning: "the plugin lock cannot be issued or read"},
	{Code: "PLUGIN_RESOLVE_FAILED", Exit: 2, Meaning: "the plugin selection cannot be resolved"},
	{Code: "PLUGIN_RUNTIME_PLAN_FAILED", Exit: 1, Meaning: "the runtime plan could not be built"},
	{Code: "KNOWLEDGE_BUILD_FAILED", Exit: 1, Meaning: "a knowledge projection could not be built or read",
		Note: "two call sites still exit 2 for a caller-visible build/read problem until #6961 C4 splits the classification"},
	{Code: "MIGRATION_SCOPE_REFUSED", Exit: 1, Meaning: "the plan is outside the scope this command may apply"},
	{Code: "MIGRATION_PRECONDITION_FAILED", Exit: 2, Meaning: "the plan's precondition did not hold"},
	{Code: "MIGRATION_APPLY_FAILED", Exit: 1, Meaning: "the statements started and one failed"},
	{Code: "ADOPTION_PREVIEW_FAILED", Exit: 2, Meaning: "the adoption preview could not be derived from the observation"},
	{Code: "BEFORE_SET_READ_FAILED", Exit: 2, Meaning: "the before candidate set cannot be read"},
	{Code: "CLAIM_CHECK_FAILED", Exit: 2, Meaning: "the claim check could not be evaluated"},
	{Code: "COMMAND_FAILED", Exit: 1, Meaning: "the command ran and the business command refused or failed"},
	{Code: "CRUD_CELL_AMBIGUOUS", Exit: 2, Meaning: "the CRUD cell check matched more than one cell"},
	{Code: "CRUD_CELL_NOT_FOUND", Exit: 2, Meaning: "the CRUD cell check matched no cell"},
	{Code: "CURRENTNESS_CHECK_FAILED", Exit: 2, Meaning: "the currentness check could not be evaluated"},
	{Code: "DEPLOYMENT_STATUS_FAILED", Exit: 1, Meaning: "the deployment status read failed"},
	{Code: "EVIDENCE_INVALID", Exit: 2, Meaning: "the evidence is not the declared shape"},
	{Code: "EVIDENCE_INVALID_JSON", Exit: 2, Meaning: "the evidence is not JSON"},
	{Code: "EVIDENCE_READ_FAILED", Exit: 2, Meaning: "the evidence cannot be read"},
	{Code: "EVIDENCE_REQUEST_WRITE_FAILED", Exit: 2, Meaning: "the evidence request cannot be written"},
	{Code: "EXTERNAL_CANDIDATE_FAILED", Exit: 1, Meaning: "the external candidate could not be recorded"},
	{Code: "IMPACT_SUBJECT_KIND_UNSUPPORTED", Exit: 2, Meaning: "impact analysis does not support this subject kind"},
	{Code: "IMPACT_SUBJECT_NOT_FOUND", Exit: 2, Meaning: "the impact subject is not declared"},
	{Code: "INPUT_RESOLUTION_FAILED", Exit: 2, Meaning: "an input reference cannot be resolved"},
	{Code: "LIFECYCLE_STATE_FAILED", Exit: 1, Meaning: "the lifecycle state cannot be read"},
	{Code: "MAPPING_INVALID_JSON", Exit: 2, Meaning: "the mapping is not the declared JSON shape"},
	{Code: "MAPPING_READ_FAILED", Exit: 2, Meaning: "the mapping cannot be read"},
	{Code: "MERGE_FAILED", Exit: 2, Meaning: "the three-element merge could not be produced"},
	{Code: "MERGE_LOAD_FAILED", Exit: 2, Meaning: "the merge input cannot be loaded"},
	{Code: "OPERATION_LOG_WRITE_FAILED", Exit: 1, Meaning: "the operation log cannot be written"},
	{Code: "OPERATIONS_TIMELINE_READ_FAILED", Exit: 1, Meaning: "the operations timeline record cannot be read"},
	{Code: "OUTPUT_WRITE_FAILED", Exit: 2, Meaning: "the named output cannot be written"},
	{Code: "PACKET_ENCODE_FAILED", Exit: 2, Meaning: "the response packet cannot be encoded"},
	{Code: "PERIOD_STATE_LOAD_FAILED", Exit: 2, Meaning: "the period state cannot be loaded"},
	{Code: "PERSISTENCE_UNMAPPED", Exit: 2, Meaning: "no persistence mapping covers the declared attribute"},
	{Code: "PERSIST_DECLARATION_FAILED", Exit: 2, Meaning: "the persistence declaration cannot be read or applied"},
	{Code: "PROCEDURE_ARTIFACT_ROLE_UNSUPPORTED", Exit: 2, Meaning: "the procedure names an unsupported artifact role"},
	{Code: "PROCEDURE_SCHEMA_UNSUPPORTED", Exit: 2, Meaning: "the procedure schema is not supported"},
	{Code: "PROPOSAL_LOAD_FAILED", Exit: 2, Meaning: "the merge proposal cannot be loaded"},
	{Code: "REA_COMPARISON_UNAVAILABLE", Exit: 2, Meaning: "the REA comparison has no observation to compare"},
	{Code: "RENAME_APPLY_REFUSED", Exit: 1, Meaning: "the rename was refused before applying"},
	{Code: "RENAME_PLAN_FAILED", Exit: 2, Meaning: "the rename plan could not be derived"},
	{Code: "REVIEW_AGGREGATION_FAILED", Exit: 2, Meaning: "the review aggregate could not be produced"},
	{Code: "REVIEW_LOAD_FAILED", Exit: 2, Meaning: "the review packet cannot be loaded"},
	{Code: "REVIEW_RESOLUTION_FAILED", Exit: 2, Meaning: "the review resolution could not be produced"},
	{Code: "ROWS_LOAD_FAILED", Exit: 2, Meaning: "the row input cannot be loaded"},
	{Code: "RUN_PLAN_EXECUTE_FAILED", Exit: 1, Meaning: "the run plan started and its execution failed"},
	{Code: "RUN_PLAN_PREFLIGHT_FAILED", Exit: 1, Meaning: "the run plan preflight ran and refused"},
	{Code: "RUN_PLAN_UNKNOWN_PLAN", Exit: 2, Meaning: "the run plan is not declared"},
	{Code: "SCOPE_LOAD_FAILED", Exit: 2, Meaning: "the scope input cannot be loaded"},
	{Code: "SNAPSHOT_REQUIRED", Exit: 2, Meaning: "the command requires a saved snapshot the caller did not supply"},
	{Code: "VIEW_FAILED", Exit: 1, Meaning: "the view could not be produced"},
	{Code: "VIEW_UNSUPPORTED", Exit: 1, Meaning: "the requested view form is not supported for this subject"},
	{Code: "AFTER_CANDIDATE_SET_INVALID", Exit: 2, Meaning: "the after candidate set is not the declared projection"},
	{Code: "BEFORE_CANDIDATE_SET_INVALID", Exit: 2, Meaning: "the before candidate set is not the declared projection"},
	{Code: "CANDIDATE_GENERATION_FAILED", Exit: 2, Meaning: "the candidate set could not be generated"},
	{Code: "CANDIDATE_OUTPUT_WRITE_FAILED", Exit: 2, Meaning: "the candidate set cannot be written"},
	{Code: "DOCUMENT_DRAFT_FAILED", Exit: 1, Meaning: "the document draft could not be produced"},
	{Code: "EVIDENCE_DECODE_FAILED", Exit: 2, Meaning: "the evidence cannot be decoded as its declared shape"},
	{Code: "EVIDENCE_FAILED", Exit: 1, Meaning: "the evidence was received and reports a failure"},
	{Code: "EVIDENCE_MISMATCH", Exit: 2, Meaning: "the evidence does not match the pins"},
	{Code: "EVIDENCE_MISSING", Exit: 2, Meaning: "the evidence is missing"},
	{Code: "EVIDENCE_PARTIAL", Exit: 1, Meaning: "the evidence is partial"},
	{Code: "EVIDENCE_PIN_MISMATCH", Exit: 1, Meaning: "the evidence pins no longer match the saved bytes"},
	{Code: "EVIDENCE_REPORTED_FAILURE", Exit: 2, Meaning: "the evidence envelope reports a failure"},
	{Code: "EVIDENCE_UNUSABLE", Exit: 2, Meaning: "the evidence is present but unusable"},
	{Code: "FIXED_CANDIDATE_FIXTURE_INVALID", Exit: 2, Meaning: "the fixed candidate fixture is invalid"},
	{Code: "MODEL_CATALOG_FAILED", Exit: 2, Meaning: "the model catalogue read failed"},
	{Code: "MODEL_LOCATE_FAILED", Exit: 2, Meaning: "the model locate read failed"},
	{Code: "MODEL_OVERVIEW_FAILED", Exit: 2, Meaning: "the model overview read failed"},
	{Code: "MODEL_SEARCH_FAILED", Exit: 2, Meaning: "the model search read failed"},
	{Code: "SELF_BUILD_BUILDER_SELECTION_MISMATCH", Exit: 1, Meaning: "the resolved builder is not the builder the intent selected"},
	{Code: "SELF_BUILD_INTENT_INVALID", Exit: 2, Meaning: "the build intent is not the declared shape"},
	{Code: "SELF_BUILD_INTENT_MISSING", Exit: 2, Meaning: "the build attempt names no build intent"},
	{Code: "SELF_BUILD_INTENT_RESOLUTION_FAILED", Exit: 2, Meaning: "the intent resolver did not resolve the intent"},
	{Code: "SELF_BUILD_PLAN_MISMATCH", Exit: 2, Meaning: "the resolved plan fingerprint does not match the expected one"},
	{Code: "SELF_BUILD_PRECONDITION_FAILED", Exit: 2, Meaning: "a precondition the build needs did not hold"},
	{Code: "SELF_BUILD_SUPPLY_UNVERIFIED", Exit: 2, Meaning: "the supply did not pass its classification"},
	{Code: "TRACE_FAILED", Exit: 2, Meaning: "the trace read failed"},
	{Code: "VIEW_MEDIUM_FAILED", Exit: 1, Meaning: "the requested report medium could not be produced"},
	{Code: "VIEW_MEDIUM_UNSUPPORTED_FONT", Exit: 1, Meaning: "the medium cannot render the declared font"},
	{Code: "VIEW_MEDIUM_UNSUPPORTED_TEXT", Exit: 1, Meaning: "the medium cannot render a declared character"},
	{Code: "COMMAND_REFUSED", Exit: 1, Meaning: "the business command ran and refused the operation"},
	{Code: "DECIDE_FAILED", Exit: 2, Meaning: "the decision could not be evaluated",
		Note: "two call sites return exit 1 for the same code at an execution failure until #6961 C4 splits the classification"},
	{Code: "DECISIONS_FAILED", Exit: 2, Meaning: "the decision listing could not be produced"},
	{Code: "GENERATION_FAILED", Exit: 1, Meaning: "the generation ran and failed"},
	{Code: "RELATION_SELECTION_UNAVAILABLE", Exit: 2, Meaning: "the selected relation occurrence was not uniquely observed"},
	{Code: "RESOLUTION_FAILED", Exit: 1, Meaning: "the relation query could not be resolved"},
	{Code: "NOT_CURRENT", Exit: 3, Meaning: "a periodic check ran and its answer is not current"},
}

// FailureExitCode returns the exit code for one failure code from the single
// table. An unclassified code exits 2, the caller-problem default.
func FailureExitCode(code string) int {
	for _, rule := range ExitRules {
		if rule.Code == code {
			return rule.Exit
		}
	}
	return 2
}

// Completion describes the completion surface without repeating command names:
// the script itself is generated from the catalogue.
type Completion struct {
	Shells []string `json:"shells"`
	Usage  string   `json:"usage"`
	Note   string   `json:"note"`
}

// Catalog is the wire document `tei command-catalog` writes.
// Alias is one accepted namespaced spelling of a canonical command word
// (`plugin lock` for `plugin-lock`). It is advertised so a DSL Shell or an
// external AI can propose the spelling without deriving it from placements.
type Alias struct {
	Words   []string `json:"words"`
	Command string   `json:"command"`
}

type Catalog struct {
	SchemaVersion string      `json:"schemaVersion"`
	Scope         string      `json:"scope"`
	Filters       *Filter     `json:"filters,omitempty"`
	Namespaces    []Namespace `json:"namespaces"`
	Commands      []Command   `json:"commands"`
	Aliases       []Alias     `json:"aliases,omitempty"`
	ExitCodes     []ExitRule  `json:"exitCodes"`
	Completion    Completion  `json:"completion"`
}

// Decode reads a `tei command-catalog` document. Unknown fields are refused so
// a consumer does not silently accept a document it does not understand.
func Decode(raw []byte) (Catalog, error) {
	var catalog Catalog
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&catalog); err != nil {
		return Catalog{}, err
	}
	return catalog, nil
}

// DecodeReader is Decode over a reader.
func DecodeReader(reader io.Reader) (Catalog, error) {
	var catalog Catalog
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&catalog); err != nil {
		return Catalog{}, err
	}
	return catalog, nil
}

// LookupCommand finds one command by the display name a consumer knows:
// `validate` for a top-level word or `model catalog` for a nested one.
func LookupCommand(catalog Catalog, displayName string) (Command, bool) {
	words := strings.SplitN(displayName, " ", 2)
	for _, entry := range catalog.Commands {
		if len(words) == 1 {
			if entry.Name == displayName {
				return entry, true
			}
			continue
		}
		if entry.Name != words[0] {
			continue
		}
		for _, sub := range entry.Subcommands {
			if sub.Name != words[1] {
				continue
			}
			return Command{
				Name:                displayName,
				Namespace:           sub.Namespace,
				Object:              sub.Object,
				Verb:                sub.Verb,
				Advertised:          true,
				Effect:              sub.Effect,
				JSONContract:        sub.JSONContract,
				SchemaVersion:       sub.SchemaVersion,
				RequiredFlags:       sub.RequiredFlags,
				OptionalFlags:       sub.OptionalFlags,
				ResultShape:         sub.ResultShape,
				Modes:               sub.Modes,
				ArgumentValues:      sub.ArgumentValues,
				ArgumentType:        sub.ArgumentType,
				ArgumentDefaults:    sub.ArgumentDefaults,
				ArgumentConstraints: sub.ArgumentConstraints,
				RepeatableFlags:     sub.RepeatableFlags,
				WriteFlags:          sub.WriteFlags,
			}, true
		}
	}
	return Command{}, false
}

// ResolveCommandName accepts a canonical display name (`validate`,
// `model catalog`) or an advertised namespaced spelling (`plugin lock`) and
// returns the canonical display name the catalogue lists.
func ResolveCommandName(catalog Catalog, name string) (string, bool) {
	if _, ok := LookupCommand(catalog, name); ok {
		return name, true
	}
	for _, alias := range catalog.Aliases {
		if strings.Join(alias.Words, " ") != name {
			continue
		}
		if _, ok := LookupCommand(catalog, alias.Command); ok {
			return alias.Command, true
		}
	}
	return "", false
}
