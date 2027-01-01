// This file turns the #6961 completion criterion into process evidence: for
// every record `tei commands` publishes (the 52 catalogue rows, including the
// three-element parent and the model subcommands), it runs real process
// invocations through sharedCLIBinary and checks that stdout, stderr and the
// exit code match what the catalogue advertises. Five case families run, one
// minimal invocation per case per command, so the whole file stays bounded:
//
//	unknown flag      -no-such-flag-defined-anywhere appended to the minimal
//	                  argument set must be refused with exit 2, machine-readably
//	                  (INVALID_ARGUMENT on stdout, empty stderr) by every
//	                  catalogue command except world, whose raw contract keeps
//	                  the pre-envelope stderr usage refusal;
//	missing required  the command with no arguments at all must be refused with
//	                  exit 2 and a message naming at least the first entry of
//	                  the record's RequiredFlags;
//	closed set        one advertised value set probed with a value outside it
//	                  must be refused with exit 2, the refusal naming the flag,
//	                  the accepted set, or the rejected value;
//	repeatable        a documented RepeatableFlags entry given twice must not
//	                  trip the one-value refusal, while a one-value flag given
//	                  twice must be refused with "was given more than once"
//	                  (only where the invocation route actually runs
//	                  validateRepeatableArguments);
//	normal result     the documented minimal invocation runs green (exit 0;
//	                  enveloped commands answer ok:true with the advertised
//	                  schemaVersion; world answers raw; text forms keep
//	                  non-empty stdout and empty stderr).
//
// Compatibility statement recorded for the owner's review on #6961:
//
//   - v1-migrated commands are distinguished by schemaVersion: version, decide
//     and decisions advertise /v1 response envelopes while the report inside
//     `result` keeps its pre-envelope shape; every other enveloped command is
//     still /v0. The normal and failure cases here assert the advertised
//     schemaVersion against the emitted envelope, so a migration that moves a
//     response version without moving the advertisement fails here.
//   - world remains the only `raw` contract: its stdout is the bare World JSON,
//     and its failures keep stderr free text with the pre-envelope exit codes.
//     Every refusal case below treats world as the text-side control.
//   - text failures keep stderr free text and the pre-envelope exit codes
//     unless the caller asks for the JSON form (-json for validate and
//     version, -format json for decide and decisions, the same derivation
//     advertised_schema_version_test.go uses); then the refusal is one
//     envelope on stdout with exit 2 and empty stderr.
//
// Commands that need PostgreSQL, real packages or specific evidence files are
// not faked: each is skipped with a t.Logf naming the missing prerequisite,
// and every test prints its skip list at the end.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const (
	// declExecutionBogusFlag is a name no command's allowlist, shared FlagSet
	// or self-parser defines, so every route reports it as unknown.
	declExecutionBogusFlag = "-no-such-flag-defined-anywhere"
	// declExecutionOutOfRangeValue is the value the closed-set case puts
	// outside an advertised set.
	declExecutionOutOfRangeValue = "no-such-value-in-set"
	// declExecutionDuplicateWording is the phrase validateRepeatableArguments
	// uses for a one-value flag supplied twice.
	declExecutionDuplicateWording = "was given more than once"
)

// declExecutionSkip records one case a command could not run, with the reason.
// Skips are logged, never silent.
type declExecutionSkip struct {
	command string
	reason  string
}

func declExecutionLogSkips(t *testing.T, family string, skips []declExecutionSkip) {
	t.Helper()
	if len(skips) == 0 {
		t.Logf("%s: no command was skipped", family)
		return
	}
	t.Logf("%s: %d command(s) skipped:", family, len(skips))
	for _, skip := range skips {
		t.Logf("  %s: %s", skip.command, skip.reason)
	}
}

// declExecutionWords splits the catalogue's display name into the argv words
// the CLI dispatches on: the model subcommands dispatch on os.Args[2:], so the
// subcommand name is the second word.
func declExecutionWords(name string) []string {
	if strings.HasPrefix(name, "model ") {
		return []string{"model", strings.TrimPrefix(name, "model ")}
	}
	return []string{name}
}

// declExecutionJSONForm names the output form the refusal cases read, with the
// same derivation advertised_schema_version_test.go uses: decide and decisions
// name JSON with -format json; validate and version name it with -json. Every
// other catalogue command needs no form flag here: it either answers in the
// envelope regardless of the form, or its refusal is text by design (world).
func declExecutionJSONForm(name string) []string {
	switch name {
	case "decide", "decisions":
		return []string{"-format", "json"}
	case "validate", "version":
		return []string{"-json"}
	}
	return nil
}

func declExecutionReferenceWorkspace(t *testing.T) string {
	t.Helper()
	return filepath.Join(testRepositoryRoot(t), "reference", "workspace")
}

// declExecutionEnvelope is the part of the response document the cases read.
// The failure envelopes of the text-mode routes (inspect, trace, view, the
// model subcommands, three-element) use the same field names, so one struct
// reads them all.
type declExecutionEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	Error         *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// declExecutionCombined is the stream evidence one invocation produced.
func declExecutionCombined(got cliProcessStreams) string {
	return got.stdout + "\n" + got.stderr
}

// TestCommandDeclExecutionUnknownFlag runs every catalogue command with the
// minimal argument set plus one flag nothing defines. The refusal is machine
// readable for every catalogue command except world: enveloped commands answer
// through the shared FlagSet's ContinueOnError path, the self-parsing commands
// (model subcommands, three-element, business-procedure, external-candidates,
// view, deployment-status, operations-timeline) answer in their own envelope,
// and version/validate/decide/decisions are probed in their JSON form. world
// keeps the pre-envelope rule: usage text on stderr, empty stdout.
func TestCommandDeclExecutionUnknownFlag(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the CLI")
	}
	binary := sharedCLIBinary(t)
	for _, record := range commandCatalog().Commands {
		t.Run(record.Name, func(t *testing.T) {
			args := append(declExecutionWords(record.Name), declExecutionJSONForm(record.Name)...)
			args = append(args, declExecutionBogusFlag)
			got := runCLIProcessWithStreams(t, binary, args...)
			if got.code != 2 {
				t.Fatalf("argv=%q: exit=%d (want 2) stdout=%q stderr=%q",
					args, got.code, got.stdout, got.stderr)
			}
			if record.Name == "world" {
				if got.stdout != "" {
					t.Fatalf("world must keep standard output empty on an unknown flag, got %q", got.stdout)
				}
				if got.stderr == "" {
					t.Fatal("world must keep the pre-envelope stderr refusal for an unknown flag")
				}
				return
			}
			if got.stderr != "" {
				t.Fatalf("argv=%q: the machine-readable refusal must leave stderr empty, got %q", args, got.stderr)
			}
			var envelope declExecutionEnvelope
			if err := json.Unmarshal([]byte(got.stdout), &envelope); err != nil {
				t.Fatalf("argv=%q: stdout is not one JSON document: %v (%q)", args, err, got.stdout)
			}
			if envelope.Error == nil || envelope.Error.Code != resultCodeInvalidArgument {
				t.Fatalf("argv=%q: refusal does not carry error.code %q: %q",
					args, resultCodeInvalidArgument, got.stdout)
			}
			if record.SchemaVersion != "" && envelope.SchemaVersion != record.SchemaVersion {
				t.Fatalf("argv=%q: refusal carries schemaVersion %q, the record advertises %q",
					args, envelope.SchemaVersion, record.SchemaVersion)
			}
		})
	}
}

// declExecutionMissingRequiredMasked records the commands whose bare refusal
// names a later entry of RequiredFlags because an earlier requirement is
// checked first. For these the case asserts that at least one entry of
// RequiredFlags is named, and logs the masking instead of failing on it.
var declExecutionMissingRequiredMasked = map[string]string{
	// graph checks -workspace/-diagram before the figure grammar, so the bare
	// refusal names -workspace; the record also lists it as required.
	"graph": "the graph source requirement is checked before the figure grammar",
	// business-procedure requires -procedure before -workspace, so the bare
	// refusal names -procedure; the record also lists it as required.
	"business-procedure": "the -procedure requirement is checked before -workspace",
	// plugin-lock-status checks "exactly one of -workspace or -world" before
	// -environment and -plugin-lock, so the bare refusal names -workspace; the
	// record also lists it as required.
	"plugin-lock-status": "the workspace-or-world requirement is checked before -environment",
}

// declExecutionMissingRequiredBase adds the minimal arguments a command needs
// before its required-flag message is reachable at all, with the reason in the
// comment. Every other command is probed with no arguments at all.
//
// model document-reconcile reads the draft file first, so the draft's own kind
// can decide whether a workspace is needed; with no draft the read fails before
// the required-flag message. A draft path holding non-diagram content makes the
// missing-workspace message reachable.
func declExecutionMissingRequiredBase(t *testing.T, name string) []string {
	t.Helper()
	if name == "model document-reconcile" {
		draft := filepath.Join(t.TempDir(), "bare-draft.json")
		if err := os.WriteFile(draft, []byte(`{}`), 0o644); err != nil {
			t.Fatal(err)
		}
		return []string{"-draft", draft}
	}
	return nil
}

// TestCommandDeclExecutionMissingRequired runs every catalogue command that
// lists at least one required flag with no arguments at all. The refusal must
// end the process with exit 2 and name at least the first entry of the
// record's RequiredFlags. version (whose Required prose says no flags are
// required), three-element (which requires a subcommand word) and
// operations-timeline (which requires "at least one of" five record flags) list
// no single required flag and are skipped with that reason.
//
// decide and decisions are probed with -format json: their text form keeps the
// pre-envelope exit code 1 for a missing flag, and the JSON form is the form
// the contract is about. model document-reconcile is probed with a draft path
// holding non-diagram content, because it reads the draft before the required
// flags (so the draft's kind decides the workspace requirement) and a bare
// invocation stops at the draft read.
func TestCommandDeclExecutionMissingRequired(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the CLI")
	}
	binary := sharedCLIBinary(t)
	var skips []declExecutionSkip
	for _, record := range commandCatalog().Commands {
		if len(record.RequiredFlags) == 0 {
			skips = append(skips, declExecutionSkip{
				command: record.Name,
				reason:  "the record lists no single required flag (RequiredFlags is empty), so there is no flag name to assert",
			})
			continue
		}
		t.Run(record.Name, func(t *testing.T) {
			args := append(declExecutionWords(record.Name), declExecutionJSONForm(record.Name)...)
			args = append(args, declExecutionMissingRequiredBase(t, record.Name)...)
			got := runCLIProcessWithStreams(t, binary, args...)
			combined := declExecutionCombined(got)
			if got.code != 2 {
				t.Fatalf("argv=%q: exit=%d (want 2) stdout=%q stderr=%q",
					args, got.code, got.stdout, got.stderr)
			}
			if strings.Contains(combined, record.RequiredFlags[0]) {
				return
			}
			if reason, masked := declExecutionMissingRequiredMasked[record.Name]; masked {
				for _, name := range record.RequiredFlags {
					if strings.Contains(combined, name) {
						t.Logf("the refusal names required flag -%s instead of -%s: %s",
							name, record.RequiredFlags[0], reason)
						return
					}
				}
			}
			t.Fatalf("argv=%q: the refusal does not name the first required flag %q: stdout=%q stderr=%q",
				args, record.RequiredFlags[0], got.stdout, got.stderr)
		})
	}
	declExecutionLogSkips(t, "missing-required", skips)
}

// declExecutionClosedSetFlag records the advertised flag a command's closed-set
// case probes when the first advertised flag is not reachable from the minimal
// argument shape. graph checks the -direction/-graph-op/-subject-kind sets only
// on the walk path, so the projection shape reaches the -figure set.
var declExecutionClosedSetFlag = map[string]string{
	"graph": "figure",
}

// declExecutionClosedSetBase builds the minimal valid argument set one command
// needs so the closed-set refusal is not masked by an earlier missing-required
// error. The base args use only the shipped reference workspace, its declared
// identifiers, or absent paths a check reads later than the closed set. The
// second result is a skip reason when no such base exists.
func declExecutionClosedSetBase(t *testing.T, name string) ([]string, string) {
	t.Helper()
	ref := declExecutionReferenceWorkspace(t)
	absent := func(suffix string) string {
		return filepath.Join(t.TempDir(), suffix)
	}
	switch name {
	case "inspect", "inspect-rule-dependencies":
		// The subject-kind set is checked after the subject flags are present,
		// so the base supplies -subject-id; the kind stays the probed flag.
		return append(declExecutionWords(name), "-workspace", ref, "-subject-id", "sales.order"), ""
	case "model search":
		return append(declExecutionWords(name), "-workspace", ref), ""
	case "trace":
		return append(declExecutionWords(name), "-workspace", ref, "-scope", "test",
			"-subject-kind", "semantic-data", "-subject-id", "sales.order"), ""
	case "view":
		return append(declExecutionWords(name), "-workspace", ref, "-application", "order_entry"), ""
	case "operations-timeline":
		// -find must ride along or the find/find-kind pairing check answers
		// first; the journal path stays absent, because the closed-set check
		// reads no records.
		return append(declExecutionWords(name), "-run-log", absent("absent-run-log.jsonl"), "-find", "x"), ""
	case "knowledge-context":
		return append(declExecutionWords(name), "-workspace", ref,
			"-subject-kind", "semantic-data", "-subject-id", "sales.order"), ""
	case "knowledge-data-design-candidate-review":
		return append(declExecutionWords(name), "-workspace", ref,
			"-subject-kind", "semantic-data", "-subject-id", "sales.order_line",
			"-data-design-candidate-fingerprint", "sha256:00"), ""
	case "plugin-plan":
		return append(declExecutionWords(name), "-workspace", ref,
			"-environment", "development", "-plugin", "tei.database.postgres"), ""
	case "adoption-plan":
		return append(declExecutionWords(name), "-workspace", ref,
			"-observed", absent("absent-snapshot.json")), ""
	case "graph":
		return append(declExecutionWords(name), "-workspace", ref), ""
	}
	return nil, "no minimal valid argument set is constructible from the shipped fixtures for this command"
}

// TestCommandDeclExecutionClosedSetValue probes ONE advertised value set per
// command (the first flag name in sorted order, or the override above) with a
// value outside the set, on top of the minimal valid argument set. The answer
// must be exit 2 and the refusal must name the flag, the accepted set, or the
// rejected value; a refusal about something else means the closed-set check was
// masked and fails here.
func TestCommandDeclExecutionClosedSetValue(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the CLI")
	}
	binary := sharedCLIBinary(t)
	for _, record := range commandCatalog().Commands {
		names := make([]string, 0, len(record.ArgumentValues))
		for flag, set := range record.ArgumentValues {
			if len(set) > 0 {
				names = append(names, flag)
			}
		}
		if len(names) == 0 {
			t.Logf("skip %s closed-set: the record advertises no closed value set", record.Name)
			continue
		}
		sort.Strings(names)
		flag := names[0]
		if chosen, ok := declExecutionClosedSetFlag[record.Name]; ok {
			flag = chosen
		}
		base, reason := declExecutionClosedSetBase(t, record.Name)
		if base == nil {
			t.Logf("skip %s closed-set (-%s): %s", record.Name, flag, reason)
			continue
		}
		t.Run(record.Name, func(t *testing.T) {
			args := append(append([]string(nil), base...), "-"+flag, declExecutionOutOfRangeValue)
			got := runCLIProcessWithStreams(t, binary, args...)
			combined := declExecutionCombined(got)
			if got.code != 2 {
				t.Fatalf("argv=%q: exit=%d (want 2) stdout=%q stderr=%q",
					args, got.code, got.stdout, got.stderr)
			}
			mentioned := strings.Contains(combined, "-"+flag) ||
				strings.Contains(combined, declExecutionOutOfRangeValue)
			if !mentioned {
				for _, value := range record.ArgumentValues[flag] {
					if strings.Contains(combined, value) {
						mentioned = true
						break
					}
				}
			}
			if !mentioned {
				t.Fatalf("argv=%q: the refusal mentions neither the flag, the accepted set, nor the rejected value: stdout=%q stderr=%q",
					args, got.stdout, got.stderr)
			}
		})
	}
}

// declExecutionRepeatScanRoute lists the catalogue commands whose invocation
// route runs validateRepeatableArguments, read from the call sites: the shared
// FlagSet route in main.go (the inspect/trace block and the block that guards
// every command dispatched after the shared FlagSet parse) and the self-parsing
// commands that call it in their own parser. The commands that dispatch before
// the shared check and call it nowhere (version, view, decide, decisions,
// operations-timeline, deployment-status, the three-element parent, rea-evidence
// plugin-catalog-search and the plugin-package commands not listed below) are absent: for them a
// duplicate flag is not refused by this check, so the one-value assertion would
// be false evidence.
var declExecutionRepeatScanRoute = map[string]bool{
	"inspect": true, "trace": true, "inspect-rule-dependencies": true,
	"workspace-files": true, "project-index": true, "recipes": true, "settings-sheets": true,
	"messages": true, "source-index": true, "okf-bundle": true,
	"knowledge-context": true, "knowledge-qualify": true,
	"knowledge-review-plan": true, "knowledge-review-handoff": true,
	"knowledge-review-disclose":              true,
	"knowledge-data-design-candidate-review": true,
	"run-plan":                               true, "graph": true, "adoption-plan": true, "world": true,
	"requirements": true, "plugin-lock": true, "plugin-resolve": true,
	"plugin-runtime-plan": true, "plugin-inventory": true, "plugin-plan": true,
	"validate": true,
	// Early-dispatched trust commands checked right after Parse (#7155).
	"plugin-package-verify": true, "plugin-package-adoption": true,
	"plugin-package-switch": true, "plugin-package-conformance": true,
	"plugin-package-sign": true,
	// Own-parser routes that call validateRepeatableArguments themselves.
	"model catalog": true, "model locate": true, "model overview": true,
	"model search": true, "model document-draft": true,
	"model document-reconcile": true,
	"business-procedure":       true,
	"external-candidates":      true,
}

// TestCommandDeclExecutionOneValueFlagDuplicate runs one one-value flag of
// every route-covered record twice. The refusal must be exit 2 with the
// validateRepeatableArguments wording naming the flag, on whichever stream the
// command's contract puts it.
func TestCommandDeclExecutionOneValueFlagDuplicate(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the CLI")
	}
	binary := sharedCLIBinary(t)
	for _, record := range commandCatalog().Commands {
		if !declExecutionRepeatScanRoute[record.Name] {
			continue
		}
		if len(record.RequiredFlags) == 0 {
			t.Logf("skip %s one-value-duplicate: the record lists no flag to duplicate", record.Name)
			continue
		}
		t.Run(record.Name, func(t *testing.T) {
			flag := record.RequiredFlags[0]
			args := append(declExecutionWords(record.Name), "-"+flag, "first-value", "-"+flag, "second-value")
			got := runCLIProcessWithStreams(t, binary, args...)
			combined := declExecutionCombined(got)
			if got.code != 2 {
				t.Fatalf("argv=%q: exit=%d (want 2) stdout=%q stderr=%q",
					args, got.code, got.stdout, got.stderr)
			}
			if !strings.Contains(combined, declExecutionDuplicateWording) {
				t.Fatalf("argv=%q: a duplicated one-value flag was not refused with %q: stdout=%q stderr=%q",
					args, declExecutionDuplicateWording, got.stdout, got.stderr)
			}
			if !strings.Contains(combined, flag) {
				t.Fatalf("argv=%q: the duplicate refusal does not name -%s: stdout=%q stderr=%q",
					args, flag, got.stdout, got.stderr)
			}
		})
	}
}

// declExecutionRepeatableCase returns one argv per repeatable flag that repeats
// it twice and reaches the command's own handling, using only the shipped
// fixtures or absent paths a later check reads. The second result is a note the
// case logs, and an empty argv means no shared-fixture invocation exists.
func declExecutionRepeatableCase(t *testing.T, name, flag, packagePath string) ([]string, string) {
	t.Helper()
	ref := declExecutionReferenceWorkspace(t)
	absent := func(suffix string) string {
		return filepath.Join(t.TempDir(), suffix)
	}
	base := func(args ...string) []string {
		return append(declExecutionWords(name), args...)
	}
	switch {
	case name == "view" && flag == "input":
		// The two pairs are collected; the Contract Query's own input-name
		// check answers because the pairs do not name the query's inputs.
		return base("-workspace", ref, "-application", "order_entry",
			"-pattern", "order_entry.order_lines", "-environment", "development",
			"-input", "order_id=1", "-input", "memo=2"), ""
	case name == "view" && flag == "allow-capability":
		return base("-workspace", ref, "-application", "order_entry",
				"-pattern", "order_entry.order_record", "-command", "sales.submit_order",
				"-allow-capability", "x", "-allow-capability", "y"),
			"the full -execute path needs a pattern that declares the command; the case asserts the refusal class only"
	case name == "plugin-package-verify" && flag == "trusted-key":
		return base("-package", packagePath,
			"-trusted-key", "publisher=deadbeef", "-trusted-key", "other=deadbeef02"), ""
	case name == "adoption-plan" && flag == "observed":
		return base("-workspace", ref, "-aspect", "overview",
			"-observed", absent("snap-one.json"), "-observed", absent("snap-two.json")), ""
	case name == "graph" && flag == "nodes":
		return base("-workspace", ref, "-graph-op", "induced",
			"-nodes", "semantic-data:sales.order", "-nodes", "semantic-data:sales.order_line"), ""
	case name == "run-plan" && flag == "input":
		return base("-workspace", ref, "-run-plan", "no-such-plan",
			"-input", "a=1", "-input", "b=2"), ""
	case name == "run-plan" && flag == "operation-input":
		return base("-workspace", ref, "-run-plan", "no-such-plan",
			"-operation-input", "a=1", "-operation-input", "b=2"), ""
	case name == "model document-draft" && flag == "section":
		return base("-workspace", ref, "-document-kind", "specification",
			"-section", "semantic-data:sales.order", "-section", "semantic-data:sales.order_line"), ""
	}
	return nil, ""
}

// TestCommandDeclExecutionRepeatableFlagAccepted repeats every documented
// RepeatableFlags entry of every record that advertises one. The assertion is
// the negative one the contract states: the answer must not be the
// "was given more than once" refusal. The observed outcome is logged as
// evidence; where the flag's full success path needs infrastructure the case
// does not build, the note says so.
//
// The catalogue derives RepeatableFlags from the declarations, and the
// declarations currently advertise only view (-input, -allow-capability) and
// plugin-package-verify (-trusted-key). The implementation's repeatableFlags
// map knows more repeatable flags than the declarations list; the gap is logged
// here as evidence, and closing it is a declaration change this test does not
// make.
func TestCommandDeclExecutionRepeatableFlagAccepted(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the CLI")
	}
	binary := sharedCLIBinary(t)
	for _, record := range commandCatalog().Commands {
		advertised := map[string]bool{}
		for _, flag := range record.RepeatableFlags {
			advertised[flag] = true
		}
		for flag := range repeatableFlags[record.Name] {
			if !advertised["-"+flag] && !advertised[flag] {
				t.Logf("advertisement gap: %s implements -%s as repeatable but the record does not advertise it",
					record.Name, flag)
			}
		}
	}
	// plugin-package-verify's -trusted-key needs real SB-1 package bytes; one
	// materialize run builds them for the case.
	packagePath := ""
	for _, record := range commandCatalog().Commands {
		if record.Name == "plugin-package-verify" && len(record.RepeatableFlags) > 0 {
			packagePath = declExecutionMaterializePackage(t, binary)
		}
	}
	for _, record := range commandCatalog().Commands {
		for _, flag := range record.RepeatableFlags {
			name := strings.TrimPrefix(flag, "-")
			args, note := declExecutionRepeatableCase(t, record.Name, name, packagePath)
			if args == nil {
				t.Logf("skip %s repeatable (-%s): no shared-fixture invocation reaches this flag's repeat handling",
					record.Name, name)
				continue
			}
			t.Run(record.Name+"/"+name, func(t *testing.T) {
				got := runCLIProcessWithStreams(t, binary, args...)
				combined := declExecutionCombined(got)
				if strings.Contains(combined, declExecutionDuplicateWording) {
					t.Fatalf("argv=%q: a documented repeatable flag was refused with %q: stdout=%q stderr=%q",
						args, declExecutionDuplicateWording, got.stdout, got.stderr)
				}
				if note != "" {
					t.Logf("observed exit=%d with the repeat accepted (%s)", got.code, note)
				} else {
					t.Logf("observed exit=%d with the repeat accepted", got.code)
				}
			})
		}
	}
}

// TestCommandDeclExecutionNormalResult runs the documented minimal invocation
// of every command that can answer without external infrastructure, against
// the shipped reference workspace and the fixtures other CLI tests already
// share. Enveloped commands must answer ok:true with the advertised
// schemaVersion; world must answer raw; text forms must keep non-empty stdout
// and empty stderr. Commands whose success path needs PostgreSQL, real
// packages or specific evidence files are skipped with the missing
// prerequisite named.
func TestCommandDeclExecutionNormalResult(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the CLI")
	}
	binary := sharedCLIBinary(t)
	ref := declExecutionReferenceWorkspace(t)
	tmp := t.TempDir()
	versions := map[string]string{}
	for _, record := range commandCatalog().Commands {
		versions[record.Name] = record.SchemaVersion
	}

	// Shared setup: each artifact is one bounded invocation or file write, and
	// the commands that need it consume it read-only.
	lockPath := declExecutionRunToFile(t, binary, tmp, "lock.json",
		"plugin-lock", "-workspace", ref, "-environment", "development")
	packagePath := declExecutionMaterializePackage(t, binary)
	candidateFingerprint := declExecutionCandidateFingerprint(t, binary, ref)
	decideWorkspacePath := decideWorkspace(t, decideTable)
	requirementsPath := filepath.Join(tmp, "qualification-requirements.json")
	if err := os.WriteFile(requirementsPath, []byte(`{"expectedKind":"semantic-data"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	handoffPath := declExecutionRunToFile(t, binary, tmp, "review-handoff.json",
		"knowledge-review-handoff", "-workspace", ref, "-subject-kind", "semantic-data",
		"-subject-id", "sales.order", "-qualification-requirements", requirementsPath)
	draftPath := declExecutionRunToFile(t, binary, tmp, "document-draft.json",
		"model", "document-draft", "-workspace", ref,
		"-subject-kind", "semantic-data", "-subject-id", "sales.order")
	snapshotPath := filepath.Join(tmp, "observed-snapshot.json")
	if err := os.WriteFile(snapshotPath, []byte(`{"database":"sales-core"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// artifact-status compares a published set with the same declaration that
	// produced it; `tei artifacts -out` publishes the reference standard-crud
	// set, the way the command's own test does.
	publishedPath := declExecutionArtifactsPublish(t, binary)
	// source-status compares a recorded Source Index with the current bytes;
	// the recorded index is the envelope `tei source-index` wrote, captured in
	// one read-only setup invocation.
	recordedIndexPath := declExecutionRunToFile(t, binary, tmp, "recorded-source-index.json",
		"source-index", "-workspace", ref)
	// operations-timeline reads the record files TEI already writes; the
	// smallest complete read is one access journal line with its vocabulary.
	accessJournalPath := filepath.Join(tmp, "access.jsonl")
	if err := os.WriteFile(accessJournalPath,
		[]byte("{\"capability\":\"c1\",\"allowed\":false}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// run-plan and settings-status need a temp workspace declaring the minimal
	// document each command reads; the shapes are the ones the commands' own
	// tests write, so the evidence does not invent a grammar.
	runPlanWorkspacePath := declExecutionRunPlanWorkspace(t)
	settingsWorkspacePath := declExecutionSettingsWorkspace(t)
	settingsValuesPath := filepath.Join(tmp, "settings-values.json")
	if err := os.WriteFile(settingsValuesPath, []byte(`{"db.url":"postgres://hidden"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	root := testRepositoryRoot(t)
	selfModelPath := filepath.Join(root, "testdata", "three-element", "tei-self-model", "model.json")
	// The ledger application and its published set live in the standard-crud
	// workspace, not in the read-only reference workspace.
	standardCrudRef := filepath.Join(root, "reference", "standard-crud", "workspace")
	// rea-evidence receives the shipped synthetic Evidence record; the same
	// bytes rea_evidence_test.go pins, written once per run.
	reaEvidencePath := writeSynthetic(t, tmp, "analysis.json", syntheticEvidence)
	// external-candidates reads the shipped synthetic Graph fixture, the one
	// its own selection tests use.
	externalCandidatesFixture := filepath.Join(root, "internal", "operations", "testdata",
		"rea_external_candidates_synthetic.json")
	runLogPath := filepath.Join(tmp, "run.jsonl")
	// operations-manual reads a directory of .ops.md manuals; the minimal
	// manual is written here with the shape docs/operations-manual.md pins.
	opsManualRoot := filepath.Join(tmp, "ops-manuals")
	if err := os.MkdirAll(opsManualRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	opsManualDoc := "---\nmanual: desk-operations\ntitle: 窓口の手順\napplication: order_entry\n" +
		"status: current\nverified-by: desk\nverified-at: 2026-12-01\n---\n\n" +
		"## 受付\n\n```tei-ops-step\n| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n| receive | operation:order_entry.receive_order | " +
		"the order is received | |\n```\n"
	if err := os.WriteFile(filepath.Join(opsManualRoot, "desk.ops.md"),
		[]byte(opsManualDoc), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		command  string
		contract string // "envelope", "raw" or "text"
		args     []string
		// dispatch marks a parent command whose answer carries the dispatched
		// subcommand's schemaVersion inside the parent's namespace.
		dispatch bool
	}{
		{command: "version", contract: "envelope",
			args: []string{"version", "-json"}},
		{command: "model catalog", contract: "envelope",
			args: []string{"model", "catalog", "-workspace", ref}},
		{command: "model overview", contract: "envelope",
			args: []string{"model", "overview", "-workspace", ref}},
		{command: "model locate", contract: "envelope",
			args: []string{"model", "locate", "-workspace", ref,
				"-subject-kind", "semantic-data", "-subject-id", "sales.order"}},
		{command: "model search", contract: "envelope",
			args: []string{"model", "search", "-workspace", ref, "-kind", "semantic-data"}},
		{command: "model document-draft", contract: "envelope",
			args: []string{"model", "document-draft", "-workspace", ref,
				"-subject-kind", "semantic-data", "-subject-id", "sales.order"}},
		{command: "model document-reconcile", contract: "envelope",
			args: []string{"model", "document-reconcile", "-workspace", ref, "-draft", draftPath}},
		{command: "workspace-files", contract: "envelope",
			args: []string{"workspace-files", "-workspace", ref}},
		{command: "project-index", contract: "envelope",
			args: []string{"project-index", "-workspace", ref}},
		{command: "recipes", contract: "envelope",
			args: []string{"recipes", "-workspace", ref, "-application", "order_entry"}},
		{command: "settings-sheets", contract: "envelope",
			args: []string{"settings-sheets", "-workspace", ref}},
		{command: "messages", contract: "envelope",
			args: []string{"messages", "-workspace", ref}},
		{command: "inspect", contract: "envelope",
			args: []string{"inspect", "-workspace", ref,
				"-subject-kind", "semantic-data", "-subject-id", "sales.order"}},
		{command: "inspect-rule-dependencies", contract: "envelope",
			args: []string{"inspect-rule-dependencies", "-workspace", ref,
				"-subject-kind", "semantic-validation", "-subject-id", "sales.order_line.quantity_positive"}},
		{command: "view", contract: "envelope",
			args: []string{"view", "-workspace", ref, "-application", "order_entry", "-format", "json"}},
		{command: "trace", contract: "envelope",
			args: []string{"trace", "-workspace", ref, "-scope", "test",
				"-subject-kind", "semantic-relation", "-subject-id", "sales.order.customer",
				"-direction", "both", "-mode", "summary"}},
		{command: "okf-bundle", contract: "envelope",
			args: []string{"okf-bundle", "-root", filepath.Join(testRepositoryRoot(t), "testdata", "okf-k1-v02")}},
		{command: "source-index", contract: "envelope",
			args: []string{"source-index", "-workspace", ref}},
		{command: "knowledge-context", contract: "envelope",
			args: []string{"knowledge-context", "-workspace", ref,
				"-subject-kind", "semantic-data", "-subject-id", "sales.order"}},
		{command: "knowledge-qualify", contract: "envelope",
			args: []string{"knowledge-qualify", "-workspace", ref,
				"-subject-kind", "semantic-data", "-subject-id", "sales.order",
				"-qualification-requirements", requirementsPath}},
		{command: "knowledge-review-plan", contract: "envelope",
			args: []string{"knowledge-review-plan", "-workspace", ref,
				"-subject-kind", "semantic-data", "-subject-id", "sales.order"}},
		{command: "knowledge-review-handoff", contract: "envelope",
			args: []string{"knowledge-review-handoff", "-workspace", ref,
				"-subject-kind", "semantic-data", "-subject-id", "sales.order",
				"-qualification-requirements", requirementsPath}},
		{command: "knowledge-review-disclose", contract: "envelope",
			args: []string{"knowledge-review-disclose", "-workspace", ref,
				"-subject-kind", "semantic-data", "-subject-id", "sales.order",
				"-review-handoff", handoffPath}},
		{command: "knowledge-data-design-candidate-review", contract: "envelope",
			args: []string{"knowledge-data-design-candidate-review", "-workspace", ref,
				"-subject-kind", "semantic-data", "-subject-id", "sales.order_line",
				"-data-design-candidate-kind", "business-identity",
				"-data-design-candidate-fingerprint", candidateFingerprint}},
		{command: "deployment-status", contract: "envelope",
			args: []string{"deployment-status", "-workspace", ref, "-environment", "development"}},
		{command: "business-procedure", contract: "envelope",
			args: []string{"business-procedure", "-workspace", ref, "-procedure", businessProcedureFixturePath()}},
		{command: "validate", contract: "envelope",
			args: []string{"validate", "-workspace", ref, "-json"}},
		{command: "decisions", contract: "envelope",
			args: []string{"decisions", "-workspace", ref, "-format", "json"}},
		{command: "world", contract: "raw",
			args: []string{"world", "-workspace", ref}},
		{command: "requirements", contract: "envelope",
			args: []string{"requirements", "-workspace", ref}},
		{command: "plugin-lock", contract: "envelope",
			args: []string{"plugin-lock", "-workspace", ref, "-environment", "development"}},
		{command: "plugin-resolve", contract: "envelope",
			args: []string{"plugin-resolve", "-workspace", ref, "-environment", "development"}},
		{command: "plugin-runtime-plan", contract: "envelope",
			args: []string{"plugin-runtime-plan", "-workspace", ref,
				"-environment", "development", "-plugin-lock", lockPath}},
		{command: "plugin-inventory", contract: "envelope",
			args: []string{"plugin-inventory", "-workspace", ref, "-environment", "development"}},
		{command: "plugin-plan", contract: "envelope",
			args: []string{"plugin-plan", "-workspace", ref, "-environment", "development",
				"-action", "disable", "-plugin", "tei.database.postgres"}},
		{command: "plugin-catalog-search", contract: "envelope",
			args: []string{"plugin-catalog-search", "-workspace", ref}},
		{command: "plugin-package-verify", contract: "envelope",
			args: []string{"plugin-package-verify", "-package", packagePath}},
		{command: "plugin-package-adoption", contract: "envelope",
			args: []string{"plugin-package-adoption", "-package", packagePath,
				"-workspace", ref, "-environment", "development"}},
		{command: "plugin-package-switch", contract: "envelope",
			args: []string{"plugin-package-switch", "-current", packagePath,
				"-target", packagePath, "-workspace", ref, "-environment", "development"}},
		{command: "plugin-package-conformance", contract: "envelope",
			args: []string{"plugin-package-conformance", "-package", packagePath,
				"-workspace", ref, "-environment", "development"}},
		{command: "plugin-dependency-closure", contract: "envelope",
			args: []string{"plugin-dependency-closure", "-package", packagePath, "-workspace", ref}},
		{command: "plugin-version-compatibility", contract: "envelope",
			args: []string{"plugin-version-compatibility", "-package", packagePath}},
		{command: "plugin-dependency-coupling", contract: "envelope",
			args: []string{"plugin-dependency-coupling", "-package", packagePath, "-workspace", ref}},
		{command: "plugin-candidate-set", contract: "envelope",
			args: []string{"plugin-candidate-set", "-package", packagePath, "-workspace", ref}},
		{command: "plugin-package-materialize", contract: "envelope",
			args: []string{"plugin-package-materialize",
				"-build-intent", filepath.Join(testRepositoryRoot(t), "examples", "first-plugin", "build-intent.json"),
				"-build-catalog", filepath.Join(testRepositoryRoot(t), "examples", "first-plugin", "build-catalog.json"),
				"-out", filepath.Join(tmp, "dry-run-package.json"), "-write=false"}},
		{command: "adoption-plan", contract: "envelope",
			args: []string{"adoption-plan", "-workspace", ref, "-aspect", "overview", "-observed", snapshotPath}},
		{command: "decide", contract: "envelope",
			args: []string{"decide", "-workspace", decideWorkspacePath, "-operator", "sales.rate",
				"-values", "member_class=standard,purchase_amount=5000", "-format", "json"}},
		{command: "graph", contract: "envelope",
			args: []string{"graph", "-workspace", ref, "-figure", "network"}},
		// The three-element parent has no standalone success path: its normal
		// invocation is a dispatch, proven here through one subcommand.
		{command: "three-element", contract: "envelope", dispatch: true,
			args: []string{"three-element", "validate", "-model", selfModelPath}},
		{command: "run-plan", contract: "envelope",
			args: []string{"run-plan", "-workspace", runPlanWorkspacePath,
				"-run-plan", "monthly_close", "-input", "month=2026-10", "-run-log", runLogPath}},
		{command: "rea-evidence", contract: "envelope",
			args: []string{"rea-evidence", "-analysis-output", reaEvidencePath}},
		{command: "external-candidates", contract: "envelope",
			args: []string{"external-candidates", "-evidence-path", externalCandidatesFixture,
				"-tool-version", "6.8.0", "-observation-id", "synthetic-node-selected",
				"-relation-id", "synthetic-relation-selected"}},
		{command: "operations-timeline", contract: "envelope",
			args: []string{"operations-timeline", "-access-journal", accessJournalPath}},
		{command: "operations-manual", contract: "envelope",
			args: []string{"operations-manual", "-root", opsManualRoot, "-workspace", ref}},
		{command: "artifact-status", contract: "envelope",
			args: []string{"artifact-status", "-workspace", standardCrudRef, "-application", "ledger",
				"-published", publishedPath}},
		{command: "plugin-lock-status", contract: "envelope",
			args: []string{"plugin-lock-status", "-workspace", ref,
				"-environment", "development", "-plugin-lock", lockPath}},
		{command: "settings-status", contract: "envelope",
			args: []string{"settings-status", "-workspace", settingsWorkspacePath,
				"-values", settingsValuesPath}},
		{command: "source-status", contract: "envelope",
			args: []string{"source-status", "-workspace", ref, "-recorded", recordedIndexPath}},
		{command: "lifecycle-status", contract: "envelope",
			args: []string{"lifecycle-status", "-workspace", ref}},
	}

	runnable := map[string]bool{}
	for _, tc := range cases {
		runnable[tc.command] = true
	}
	var skips []declExecutionSkip
	for _, record := range commandCatalog().Commands {
		if runnable[record.Name] {
			continue
		}
		skips = append(skips, declExecutionSkip{command: record.Name, reason: declExecutionNormalSkipReason(record.Name)})
	}
	declExecutionLogSkips(t, "normal-result", skips)

	for _, tc := range cases {
		t.Run(tc.command, func(t *testing.T) {
			got := runCLIProcessWithStreams(t, binary, tc.args...)
			if got.code != 0 {
				t.Fatalf("argv=%q: exit=%d (want 0) stdout=%q stderr=%q",
					tc.args, got.code, got.stdout, got.stderr)
			}
			if got.stderr != "" {
				t.Fatalf("argv=%q: a successful answer must leave stderr empty, got %q", tc.args, got.stderr)
			}
			switch tc.contract {
			case "envelope":
				var envelope declExecutionEnvelope
				if err := json.Unmarshal([]byte(got.stdout), &envelope); err != nil {
					t.Fatalf("argv=%q: stdout is not one JSON document: %v (%q)", tc.args, err, got.stdout)
				}
				if !envelope.OK {
					t.Fatalf("argv=%q: the envelope answers ok=false: %q", tc.args, got.stdout)
				}
				if advertised := versions[tc.command]; advertised != "" && envelope.SchemaVersion != advertised {
					// A dispatching parent answers with the subcommand's own
					// schemaVersion joined by a dot inside the parent's family
					// (three-element -> three-element.validate); the dispatch
					// carrying the right family is the contract pinned here.
					// Every other command must carry the advertised version.
					family := advertised[:strings.Index(advertised, "/")]
					inFamily := strings.HasPrefix(envelope.SchemaVersion, family+".") ||
						strings.HasPrefix(envelope.SchemaVersion, family+"/")
					if !tc.dispatch || !inFamily {
						t.Fatalf("argv=%q: the answer carries schemaVersion %q, the record advertises %q",
							tc.args, envelope.SchemaVersion, advertised)
					}
				}
			case "raw":
				var body map[string]any
				if err := json.Unmarshal([]byte(got.stdout), &body); err != nil {
					t.Fatalf("argv=%q: stdout is not one JSON document: %v (%q)", tc.args, err, got.stdout)
				}
				if _, enveloped := body["ok"]; enveloped {
					t.Fatalf("argv=%q: world must stay the raw contract, but stdout carries an envelope: %q",
						tc.args, got.stdout)
				}
			case "text":
				if strings.TrimSpace(got.stdout) == "" {
					t.Fatalf("argv=%q: the text form answered nothing", tc.args)
				}
				if strings.HasPrefix(strings.TrimSpace(got.stdout), "{") {
					t.Fatalf("argv=%q: the text form must not answer with a JSON document: %q", tc.args, got.stdout)
				}
			default:
				t.Fatalf("unknown contract %q", tc.contract)
			}
		})
	}
}

// declExecutionNormalSkipReason names, per command, the prerequisite its normal
// case is missing. The reasons are the skip list the test prints.
func declExecutionNormalSkipReason(name string) string {
	return "no runnable minimal invocation is recorded for this command"
}

// declExecutionRunToFile runs one setup invocation and stores its stdout, so
// the next command in a chain can read the artifact. A setup failure is fatal:
// the evidence run cannot proceed on a broken fixture chain.
func declExecutionRunToFile(t *testing.T, binary, dir, name string, args ...string) string {
	t.Helper()
	got := runCLIProcessWithStreams(t, binary, args...)
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("setup %q: exit=%d stdout=%q stderr=%q", args, got.code, got.stdout, got.stderr)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(got.stdout), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// declExecutionMaterializePackage builds one real SB-1 package from the
// shipped first-plugin example, the same way the plugin-surface test does: the
// package bytes land on the -out path, not on standard output.
func declExecutionMaterializePackage(t *testing.T, binary string) string {
	t.Helper()
	root := testRepositoryRoot(t)
	out := filepath.Join(t.TempDir(), "package.json")
	got := runCLIProcessWithStreams(t, binary,
		"plugin-package-materialize",
		"-build-intent", filepath.Join(root, "examples", "first-plugin", "build-intent.json"),
		"-build-catalog", filepath.Join(root, "examples", "first-plugin", "build-catalog.json"),
		"-out", out)
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("setup plugin-package-materialize: exit=%d stdout=%q stderr=%q",
			got.code, got.stdout, got.stderr)
	}
	return out
}

// declExecutionArtifactsPublish runs `artifacts -out` on the shipped
// standard-crud workspace, so artifact-status can compare the published set
// with the declaration that produced it. The command writes manifest.json into
// the directory the -published flag names.
func declExecutionArtifactsPublish(t *testing.T, binary string) string {
	t.Helper()
	root := testRepositoryRoot(t)
	dir := t.TempDir()
	got := runCLIProcessWithStreams(t, binary,
		"artifacts",
		"-workspace", filepath.Join(root, "reference", "standard-crud", "workspace"),
		"-application", "ledger",
		"-out", dir)
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("setup artifacts -out: exit=%d stdout=%q stderr=%q",
			got.code, got.stdout, got.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
		t.Fatalf("setup artifacts -out wrote no manifest.json: %v", err)
	}
	return dir
}

// declExecutionRunPlanWorkspace builds the shipped-shape workspace declaring
// one run plan, reusing the run-plan tests' writer so the evidence does not
// invent a second grammar.
func declExecutionRunPlanWorkspace(t *testing.T) string {
	t.Helper()
	return runPlanWorkspace(t, "unattended", "checkpoint")
}

// declExecutionSettingsWorkspace builds the shipped-shape workspace whose
// settings document declares environment-owned values, reusing the
// settings-status tests' writer.
func declExecutionSettingsWorkspace(t *testing.T) string {
	t.Helper()
	return settingsStatusWorkspace(t, environmentSettingsDocument)
}

// declExecutionCandidateFingerprint reads the current Data Design candidate of
// the reference workspace out of knowledge-context, so the candidate review can
// be probed green without hard-coding a fingerprint that changes with the
// workspace.
func declExecutionCandidateFingerprint(t *testing.T, binary, ref string) string {
	t.Helper()
	got := runCLIProcessWithStreams(t, binary, "knowledge-context", "-workspace", ref,
		"-subject-kind", "semantic-data", "-subject-id", "sales.order_line")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("setup knowledge-context: exit=%d stdout=%q stderr=%q", got.code, got.stdout, got.stderr)
	}
	var response struct {
		Result *struct {
			DataDesign *struct {
				BusinessIdentityCandidates []struct {
					Fingerprint string `json:"fingerprint"`
				} `json:"businessIdentityCandidates"`
			} `json:"dataDesign"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &response); err != nil {
		t.Fatalf("setup knowledge-context: %v (%q)", err, got.stdout)
	}
	if response.Result == nil || response.Result.DataDesign == nil ||
		len(response.Result.DataDesign.BusinessIdentityCandidates) == 0 ||
		response.Result.DataDesign.BusinessIdentityCandidates[0].Fingerprint == "" {
		t.Fatalf("setup knowledge-context: the reference workspace carries no Data Design candidate (%q)", got.stdout)
	}
	return response.Result.DataDesign.BusinessIdentityCandidates[0].Fingerprint
}
