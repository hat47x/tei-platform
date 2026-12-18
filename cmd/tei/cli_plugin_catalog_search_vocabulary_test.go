package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCatalogSearchRefusesKindsOutsideTheClosedVocabulary pins that an unknown
// -capability-kind or -runtime is an input problem, not an empty answer (P0-3,
// #951).
//
// Before this, filtering on an unknown kind returned ok:true with zero matches.
// A reader could not tell that apart from "the kind exists and nothing declares
// it", so asking `-capability-kind operator` looked like evidence that no
// operator plugin is declared — when in fact `operator` is not a CapabilityKind
// at all. That is precisely the confusion the P0-3 five-target question runs
// into, and it made the discovery boundary unable to answer it honestly.
//
// The Expected here is independent of the implementation: the accepted words are
// spelled out below rather than read from plugin.CapabilityKinds, so a change to
// the vocabulary must be noticed here instead of silently agreeing with itself.
func TestCatalogSearchRefusesKindsOutsideTheClosedVocabulary(t *testing.T) {
	binary := sharedCLIBinary(t)
	reference := filepath.Join("..", "..", "reference", "workspace")

	// The seven kinds the plugin contract accepts, written out independently.
	acceptedKinds := []string{
		"deployment-executor", "observation-provider", "evidence-provider",
		"database-provider", "contract-query-executor", "migration-provider",
		"editor-intelligence",
	}
	acceptedRuntimes := []string{"builtin", "process"}

	run := func(wantExit int, args ...string) cliResultEnvelope {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		got := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("CLI execution: %v", err)
			}
			got = exit.ExitCode()
		}
		if got != wantExit {
			t.Fatalf("argv=%q exit=%d want=%d stdout=%q stderr=%q",
				args, got, wantExit, stdout.String(), stderr.String())
		}
		if stderr.Len() > 0 {
			t.Fatalf("argv=%q wrote stderr on the envelope path: %q", args, stderr.String())
		}
		var envelope cliResultEnvelope
		if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
			t.Fatalf("argv=%q is not envelope JSON: %v", args, err)
		}
		return envelope
	}

	// The management targets P0-3 names are NOT capability kinds. Each must be
	// refused by name, not answered with an empty match list.
	for _, kind := range []string{"operator", "language", "language-plugin", "target-generator", "test-diagnostic"} {
		envelope := run(2, "plugin-catalog-search", "-workspace", reference, "-capability-kind", kind)
		if envelope.OK {
			t.Fatalf("-capability-kind %s must be refused, not answered empty: %+v", kind, envelope)
		}
		if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("-capability-kind %s code: %+v", kind, envelope.Error)
		}
		if !strings.Contains(envelope.Error.Message, kind) {
			t.Errorf("the refusal must name the rejected kind %q: %s", kind, envelope.Error.Message)
		}
		// The refusal must name the whole accepted set, so a caller can correct
		// the call without guessing.
		for _, accepted := range acceptedKinds {
			if !strings.Contains(envelope.Error.Message, accepted) {
				t.Errorf("the refusal must list accepted kind %q: %s", accepted, envelope.Error.Message)
			}
		}
	}

	// An obviously bogus kind is refused the same way: the check is the closed
	// vocabulary, not a blocklist of the five management targets.
	bogus := run(2, "plugin-catalog-search", "-workspace", reference, "-capability-kind", "totally-bogus-kind")
	if bogus.OK || bogus.Error == nil || bogus.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("a bogus kind must be refused: %+v", bogus)
	}

	// Every accepted kind still answers. This is the non-regression half: the
	// fix must not turn a legitimate query into a refusal.
	for _, kind := range acceptedKinds {
		envelope := run(0, "plugin-catalog-search", "-workspace", reference, "-capability-kind", kind)
		if !envelope.OK || envelope.Result == nil {
			t.Fatalf("accepted kind %s must still answer: %+v", kind, envelope)
		}
	}

	// The runtime axis has the same closed vocabulary and the same failure mode.
	for _, runtime := range []string{"wasm", "bogus-runtime"} {
		envelope := run(2, "plugin-catalog-search", "-workspace", reference, "-runtime", runtime)
		if envelope.OK {
			t.Fatalf("-runtime %s must be refused: %+v", runtime, envelope)
		}
		if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("-runtime %s code: %+v", runtime, envelope.Error)
		}
		for _, accepted := range acceptedRuntimes {
			if !strings.Contains(envelope.Error.Message, accepted) {
				t.Errorf("the runtime refusal must list %q: %s", accepted, envelope.Error.Message)
			}
		}
	}
	for _, runtime := range acceptedRuntimes {
		envelope := run(0, "plugin-catalog-search", "-workspace", reference, "-runtime", runtime)
		if !envelope.OK || envelope.Result == nil {
			t.Fatalf("accepted runtime %s must still answer: %+v", runtime, envelope)
		}
	}

	// The permission axis is a third closed vocabulary (three kinds). It is
	// checked the same way, so a caller who learns one axis's rule does not have
	// to guess the others.
	acceptedPermissions := []string{"filesystem", "network", "secret"}
	for _, kind := range []string{"operator", "bogus-permission"} {
		envelope := run(2, "plugin-catalog-search", "-workspace", reference, "-permission-kind", kind)
		if envelope.OK {
			t.Fatalf("-permission-kind %s must be refused: %+v", kind, envelope)
		}
		if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("-permission-kind %s code: %+v", kind, envelope.Error)
		}
		for _, accepted := range acceptedPermissions {
			if !strings.Contains(envelope.Error.Message, accepted) {
				t.Errorf("the permission refusal must list %q: %s", accepted, envelope.Error.Message)
			}
		}
	}
	for _, kind := range acceptedPermissions {
		envelope := run(0, "plugin-catalog-search", "-workspace", reference, "-permission-kind", kind)
		if !envelope.OK || envelope.Result == nil {
			t.Fatalf("accepted permission kind %s must still answer: %+v", kind, envelope)
		}
	}

	// A valid kind that nothing declares is still an EMPTY ANSWER, not a
	// refusal. This is the distinction the fix exists to preserve: refusing
	// unknown words must not collapse "no matches" into "bad input".
	empty := run(0, "plugin-catalog-search", "-workspace", reference,
		"-capability-kind", "editor-intelligence", "-plugin", "tei.no.such.plugin")
	if !empty.OK || empty.Result == nil {
		t.Fatalf("a valid kind with no match must answer ok: %+v", empty)
	}
	var shape struct {
		TotalMatched int               `json:"totalMatched"`
		Matches      []json.RawMessage `json:"matches"`
	}
	if err := reMarshal(empty.Result, &shape); err != nil {
		t.Fatal(err)
	}
	if shape.TotalMatched != 0 || shape.Matches == nil {
		t.Errorf("no match must be totalMatched:0 with an empty array, not null: %+v", shape)
	}
}

// TestCandidateSetRefusesKindsOutsideTheClosedVocabulary covers the sibling
// command that SHARES -capability-kind with plugin-catalog-search (P0-3, #951).
//
// Here the unchecked kind was worse than an empty answer: it became a reported
// MISSING REQUIREMENT (`missingRequirements: ["totally-bogus-kind database.memo"]`).
// A reader would go looking for a provider of a capability that cannot exist,
// instead of correcting the kind. The two commands must enforce the same
// vocabulary, because a caller moves between them with the same flag.
func TestCandidateSetRefusesKindsOutsideTheClosedVocabulary(t *testing.T) {
	binary := sharedCLIBinary(t)
	example := filepath.Join("..", "..", "examples", "first-plugin")
	packagePath := filepath.Join(t.TempDir(), "package.json")

	run := func(wantExit int, args ...string) cliResultEnvelope {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		got := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("CLI execution: %v", err)
			}
			got = exit.ExitCode()
		}
		if got != wantExit {
			t.Fatalf("argv=%q exit=%d want=%d stdout=%q stderr=%q",
				args, got, wantExit, stdout.String(), stderr.String())
		}
		if stderr.Len() > 0 {
			t.Fatalf("argv=%q wrote stderr on the envelope path: %q", args, stderr.String())
		}
		var envelope cliResultEnvelope
		if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
			t.Fatalf("argv=%q is not envelope JSON: %v", args, err)
		}
		return envelope
	}

	// Real SB-1 bytes from the example's own declarations.
	run(0, "plugin-package-materialize",
		"-build-intent", filepath.Join(example, "build-intent.json"),
		"-build-catalog", filepath.Join(example, "build-catalog.json"),
		"-out", packagePath)

	base := []string{"plugin-candidate-set", "-workspace", example, "-package", packagePath}

	for _, kind := range []string{"operator", "language", "target-generator", "test-diagnostic", "totally-bogus-kind"} {
		args := append(append([]string(nil), base...), "-capability-kind", kind, "-capability-id", "database.memo")
		envelope := run(2, args...)
		if envelope.OK {
			t.Fatalf("-capability-kind %s must be refused, not reported missing: %+v", kind, envelope)
		}
		if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("-capability-kind %s code: %+v", kind, envelope.Error)
		}
		if !strings.Contains(envelope.Error.Message, kind) {
			t.Errorf("the refusal must name the rejected kind %q: %s", kind, envelope.Error.Message)
		}
	}

	// The accepted kind still resolves the example's own capability, and reports
	// nothing missing. This is the non-regression half.
	args := append(append([]string(nil), base...), "-capability-kind", "database-provider", "-capability-id", "database.memo")
	valid := run(0, args...)
	if !valid.OK || valid.Result == nil {
		t.Fatalf("an accepted kind must still answer: %+v", valid)
	}
	var shape struct {
		MissingRequirements []string `json:"missingRequirements"`
		Requirements        []struct {
			Missing    bool              `json:"missing"`
			Candidates []json.RawMessage `json:"candidates"`
		} `json:"requirements"`
	}
	if err := reMarshal(valid.Result, &shape); err != nil {
		t.Fatal(err)
	}
	if len(shape.MissingRequirements) != 0 {
		t.Errorf("the example declares this capability, so nothing is missing: %+v", shape.MissingRequirements)
	}
	if len(shape.Requirements) != 1 || shape.Requirements[0].Missing || len(shape.Requirements[0].Candidates) == 0 {
		t.Errorf("the accepted kind must find the declaring plugin: %+v", shape.Requirements)
	}
}
