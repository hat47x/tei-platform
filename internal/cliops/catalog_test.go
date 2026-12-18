package cliops

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestExitRulesAreTheSingleConventionalTable pins the shared policy: one row
// per code, 0/1/2/3 only, and a default of 2 for a code the table does not
// classify.
func TestExitRulesAreTheSingleConventionalTable(t *testing.T) {
	seen := map[string]bool{}
	for _, rule := range ExitRules {
		if rule.Code == "" || rule.Meaning == "" {
			t.Fatalf("empty exit rule: %+v", rule)
		}
		if seen[rule.Code] {
			t.Fatalf("duplicate exit rule for %q", rule.Code)
		}
		seen[rule.Code] = true
		switch rule.Exit {
		case 0, 1, 2, 3:
		default:
			t.Errorf("%s exits %d; only 0, 1, 2 and 3 are conventional here", rule.Code, rule.Exit)
		}
	}
	for _, tc := range []struct {
		code string
		want int
	}{
		{"SUBJECT_NOT_FOUND", 1},
		{"WORKSPACE_VALIDATION_FAILED", 1},
		{"INVALID_ARGUMENT", 2},
		{"NOT_CURRENT", 3},
		{"UNCLASSIFIED", 2},
		// The negative/runtime answers stay exit 1 even when the code names a
		// build or a decision, so a shell can branch on the answer rather than
		// on the command family.
		{"BATCH_FAILED", 1},
		{"DECISION_AMBIGUOUS", 1},
		{"DECISION_NOT_FOUND", 1},
		{"KNOWLEDGE_BUILD_FAILED", 1},
		{"MIGRATION_APPLY_FAILED", 1},
		{"MIGRATION_SCOPE_REFUSED", 1},
		{"PLUGIN_RUNTIME_PLAN_FAILED", 1},
		{"SELF_BUILD_CHILD_FAILED", 1},
		{"TARGET_BUILD_FAILED", 1},
		{"TARGET_PUBLISH_FAILED", 1},
		{"TARGET_VERIFICATION_FAILED", 1},
		// The diagnostic view answers with a negative candidates-are-not-
		// authorized result, so it stays exit 1 like the other business answers.
		{"UNVALIDATED_CANDIDATES", 1},
		// The collection-save entrance states its own codes: a missing store
		// configuration is the caller-problem default, and a refused save is a
		// negative business answer.
		{"POSTGRES_STORE_UNCONFIGURED", 2},
		{"POSTGRES_STORE_COMPOSE_FAILED", 1},
		{"OPERATION_NOT_DERIVED", 1},
		{"OPERATION_UNBOUND", 1},
		{"COLLECTION_DETAIL_SET_MISSING", 1},
		{"COLLECTION_DETAIL_SET_SHAPE", 2},
		{"COLLECTION_DIGEST_REQUIRED", 2},
		{"COLLECTION_SAVE_FAILED", 1},
		// Caller/input problems stay exit 2.
		{"INVALID_WORLD", 2},
		{"MIGRATION_PRECONDITION_FAILED", 2},
		{"PLUGIN_LOCK_FAILED", 2},
		// Command-specific codes the CLI actually emits, verified from the
		// call sites (three-element, view, adoption, evidence, run plan).
		{"ADOPTION_PREVIEW_FAILED", 2},
		{"BEFORE_SET_READ_FAILED", 2},
		{"CLAIM_CHECK_FAILED", 2},
		{"COMMAND_FAILED", 1},
		{"CRUD_CELL_AMBIGUOUS", 2},
		{"CRUD_CELL_NOT_FOUND", 2},
		{"CURRENTNESS_CHECK_FAILED", 2},
		{"DEPLOYMENT_STATUS_FAILED", 1},
		{"EVIDENCE_INVALID", 2},
		{"EVIDENCE_INVALID_JSON", 2},
		{"EVIDENCE_READ_FAILED", 2},
		{"EVIDENCE_REQUEST_WRITE_FAILED", 2},
		{"EXTERNAL_CANDIDATE_FAILED", 1},
		{"IMPACT_SUBJECT_KIND_UNSUPPORTED", 2},
		{"IMPACT_SUBJECT_NOT_FOUND", 2},
		{"INPUT_RESOLUTION_FAILED", 2},
		{"LIFECYCLE_STATE_FAILED", 1},
		{"MAPPING_INVALID_JSON", 2},
		{"MAPPING_READ_FAILED", 2},
		{"MERGE_FAILED", 2},
		{"MERGE_LOAD_FAILED", 2},
		{"OPERATION_LOG_WRITE_FAILED", 1},
		{"OPERATIONS_TIMELINE_READ_FAILED", 1},
		{"OUTPUT_WRITE_FAILED", 2},
		{"PACKET_ENCODE_FAILED", 2},
		{"PERIOD_STATE_LOAD_FAILED", 2},
		{"PERSISTENCE_UNMAPPED", 2},
		{"PERSIST_DECLARATION_FAILED", 2},
		{"PROCEDURE_ARTIFACT_ROLE_UNSUPPORTED", 2},
		{"PROCEDURE_SCHEMA_UNSUPPORTED", 2},
		{"PROPOSAL_LOAD_FAILED", 2},
		{"REA_COMPARISON_UNAVAILABLE", 2},
		{"RENAME_APPLY_REFUSED", 1},
		{"RENAME_PLAN_FAILED", 2},
		{"REVIEW_AGGREGATION_FAILED", 2},
		{"REVIEW_LOAD_FAILED", 2},
		{"REVIEW_RESOLUTION_FAILED", 2},
		{"ROWS_LOAD_FAILED", 2},
		{"RUN_PLAN_EXECUTE_FAILED", 1},
		{"RUN_PLAN_PREFLIGHT_FAILED", 1},
		{"RUN_PLAN_UNKNOWN_PLAN", 2},
		{"SCOPE_LOAD_FAILED", 2},
		{"SNAPSHOT_REQUIRED", 2},
		{"VIEW_FAILED", 1},
		{"VIEW_UNSUPPORTED", 1},
		{"AFTER_CANDIDATE_SET_INVALID", 2},
		{"BEFORE_CANDIDATE_SET_INVALID", 2},
		{"CANDIDATE_GENERATION_FAILED", 2},
		{"CANDIDATE_OUTPUT_WRITE_FAILED", 2},
		{"DOCUMENT_DRAFT_FAILED", 1},
		{"EVIDENCE_DECODE_FAILED", 2},
		{"EVIDENCE_FAILED", 1},
		{"EVIDENCE_MISMATCH", 2},
		{"EVIDENCE_MISSING", 2},
		{"EVIDENCE_PARTIAL", 1},
		{"EVIDENCE_PIN_MISMATCH", 1},
		{"EVIDENCE_REPORTED_FAILURE", 2},
		{"EVIDENCE_UNUSABLE", 2},
		{"FIXED_CANDIDATE_FIXTURE_INVALID", 2},
		{"MODEL_CATALOG_FAILED", 2},
		{"MODEL_LOCATE_FAILED", 2},
		{"MODEL_OVERVIEW_FAILED", 2},
		{"MODEL_SEARCH_FAILED", 2},
		{"SELF_BUILD_BUILDER_SELECTION_MISMATCH", 1},
		{"SELF_BUILD_INTENT_INVALID", 2},
		{"SELF_BUILD_INTENT_MISSING", 2},
		{"SELF_BUILD_INTENT_RESOLUTION_FAILED", 2},
		{"SELF_BUILD_PLAN_MISMATCH", 2},
		{"SELF_BUILD_PRECONDITION_FAILED", 2},
		{"SELF_BUILD_SUPPLY_UNVERIFIED", 2},
		{"TRACE_FAILED", 2},
		{"VIEW_MEDIUM_FAILED", 1},
		{"VIEW_MEDIUM_UNSUPPORTED_FONT", 1},
		{"VIEW_MEDIUM_UNSUPPORTED_TEXT", 1},
		{"COMMAND_REFUSED", 1},
		{"DECIDE_FAILED", 2},
		{"DECISIONS_FAILED", 2},
		{"GENERATION_FAILED", 1},
		{"RELATION_SELECTION_UNAVAILABLE", 2},
		{"RESOLUTION_FAILED", 1},
	} {
		if got := FailureExitCode(tc.code); got != tc.want {
			t.Errorf("FailureExitCode(%q)=%d want %d", tc.code, got, tc.want)
		}
	}
}

// TestDecodeRoundTripsTheDocument checks that a marshalled catalog is the
// document Decode reads, and that an unknown field is refused instead of
// silently dropped: a consumer that does not understand a newer document must
// fail, not guess.
func TestDecodeRoundTripsTheDocument(t *testing.T) {
	catalog := Catalog{
		SchemaVersion: CatalogSchemaVersion,
		Scope:         CatalogScope,
		Namespaces:    []Namespace{{ID: "rule", Summary: "validation and decisions"}},
		Commands: []Command{{
			Name:          "validate",
			Namespace:     "rule",
			Verb:          "validate",
			Advertised:    true,
			Effect:        "read-only",
			SchemaVersion: "tei.cli.validate/v0",
			RequiredFlags: []string{"workspace", "world"},
			Subcommands: []Subcommand{{
				Name:           "check-rows",
				Namespace:      "three-element",
				Verb:           "check-rows",
				SchemaVersion:  "tei.cli.three-element.check-rows/v0",
				ArgumentValues: map[string][]string{"rows": {"1", "2"}},
			}},
		}},
		ExitCodes:  ExitRules,
		Aliases:    []Alias{{Words: []string{"rule", "validate"}, Command: "validate"}},
		Completion: Completion{Shells: []string{"bash"}},
	}
	raw, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(raw)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if decoded.SchemaVersion != CatalogSchemaVersion || len(decoded.Commands) != 1 ||
		len(decoded.Commands[0].Subcommands) != 1 {
		t.Fatalf("decoded catalog = %+v", decoded)
	}
	if len(decoded.ExitCodes) != len(ExitRules) {
		t.Fatalf("decoded exit rules = %d", len(decoded.ExitCodes))
	}
	if len(decoded.Aliases) != 1 || decoded.Aliases[0].Command != "validate" ||
		!sameStringList(decoded.Aliases[0].Words, []string{"rule", "validate"}) {
		t.Fatalf("decoded aliases = %+v", decoded.Aliases)
	}

	unknown := strings.Replace(string(raw), "\"schemaVersion\"", "\"unexpectedField\":true,\"schemaVersion\"", 1)
	if _, err := Decode([]byte(unknown)); err == nil {
		t.Fatal("Decode accepted an unknown field")
	}
}

func sameStringList(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// TestResolveCommandNameAcceptsCanonicalAndAliasSpellings covers the names a
// consumer passes: the catalogue's own names and the advertised aliases.
func TestResolveCommandNameAcceptsCanonicalAndAliasSpellings(t *testing.T) {
	catalog := Catalog{
		Commands: []Command{
			{Name: "validate", Namespace: "rule", Verb: "validate"},
			{Name: "model", Namespace: "model", Subcommands: []Subcommand{{Name: "catalog", Namespace: "model", Verb: "catalog"}}},
			{Name: "plugin-lock", Namespace: "plugin", Object: "lock", Verb: "lock"},
		},
		Aliases: []Alias{
			{Words: []string{"rule", "validate"}, Command: "validate"},
			{Words: []string{"plugin", "lock"}, Command: "plugin-lock"},
		},
	}
	for _, tc := range []struct{ name, canonical string }{
		{"validate", "validate"},
		{"model catalog", "model catalog"},
		{"plugin-lock", "plugin-lock"},
		{"rule validate", "validate"},
		{"plugin lock", "plugin-lock"},
	} {
		got, ok := ResolveCommandName(catalog, tc.name)
		if !ok || got != tc.canonical {
			t.Errorf("ResolveCommandName(%q)=%q ok=%v want %q", tc.name, got, ok, tc.canonical)
		}
	}
	for _, name := range []string{"", "nope", "model nope", "plugin nope"} {
		if _, ok := ResolveCommandName(catalog, name); ok {
			t.Errorf("ResolveCommandName(%q) resolved", name)
		}
	}
}

// TestLookupCommandChecksTopLevelAndNestedNames covers the two display forms a
// consumer uses: `validate` and `model catalog`.
func TestLookupCommandChecksTopLevelAndNestedNames(t *testing.T) {
	catalog := Catalog{Commands: []Command{
		{Name: "validate", Namespace: "rule", Verb: "validate", Advertised: true, Effect: "read-only"},
		{Name: "model", Namespace: "model", Subcommands: []Subcommand{{
			Name:          "catalog",
			Namespace:     "model",
			Verb:          "catalog",
			Effect:        "read-only",
			SchemaVersion: "tei.cli.model/v0",
			RequiredFlags: []string{"workspace"},
		}}},
	}}
	entry, ok := LookupCommand(catalog, "validate")
	if !ok || entry.Name != "validate" || entry.Effect != "read-only" {
		t.Fatalf("validate lookup = %+v ok=%v", entry, ok)
	}
	entry, ok = LookupCommand(catalog, "model catalog")
	if !ok || entry.Name != "model catalog" || !entry.Advertised ||
		entry.SchemaVersion != "tei.cli.model/v0" || len(entry.RequiredFlags) != 1 {
		t.Fatalf("model catalog lookup = %+v ok=%v", entry, ok)
	}
	parent, ok := LookupCommand(catalog, "model")
	if !ok || parent.Name != "model" || len(parent.Subcommands) != 1 {
		t.Fatalf("model parent lookup = %+v ok=%v", parent, ok)
	}
	for _, name := range []string{"model nope", "nope catalog", ""} {
		if _, ok := LookupCommand(catalog, name); ok {
			t.Errorf("LookupCommand(%q) found a command", name)
		}
	}
}
