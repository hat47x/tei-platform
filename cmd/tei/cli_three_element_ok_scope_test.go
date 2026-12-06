package main

import (
	"bytes"
	"encoding/json"
	"sort"
	"testing"

	"tei/internal/threeelement"
)

// okScope says what an `ok` boolean claims. The four values were prose string
// literals written separately in this package and in the report before they
// became package constants. These expectations keep the vocabulary closed:
//   - every value a subcommand emits is in the published set, and
//   - every published value is emitted by at least one subcommand (a value that
//     no command produces would be a promise nothing honours).

// emittedOKScopes runs each subcommand against the self model and returns the
// okScope of each response, keyed by subcommand.
func emittedOKScopes(t *testing.T) map[string]string {
	t.Helper()
	scopes := map[string]string{}

	run := func(name string, args ...string) {
		var out bytes.Buffer
		exit, err := runThreeElementCommand(args, &out)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if exit != 0 {
			t.Fatalf("%s exited %d", name, exit)
		}
		var envelope struct {
			OKScope string `json:"okScope"`
		}
		if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
			t.Fatalf("%s produced invalid JSON: %v", name, err)
		}
		scopes[name] = envelope.OKScope
	}

	run("validate", "validate", "-model", selfModelPath)
	run("crud", "crud", "-model", selfModelPath)
	run("crud-snapshot", "crud-snapshot", "-model", selfModelPath)
	run("cross-reference", "cross-reference", "-model", selfModelPath)
	run("diff", "diff", "-before", selfModelPath, "-after", selfModelPath)
	run("merge", "merge", "-base", selfModelPath, "-ours", selfModelPath, "-theirs", selfModelPath)
	run("review-aggregate", "review-aggregate", "-merge", mergeResponsePath(t))
	run("review-resolve", "review-resolve", "-merge", mergeResponsePath(t),
		"-ours", selfModelPath, "-theirs", selfModelPath)
	run("claims", "claims", "-scope", claimScopePath(t))

	// crud-cell needs the fingerprint and a cell from the snapshot.
	projection := runThreeElementJSON(t, "crud-snapshot")
	fingerprint, ok := projection["modelFingerprint"].(string)
	if !ok || fingerprint == "" {
		t.Fatalf("crud-snapshot produced no fingerprint")
	}
	run("crud-cell",
		"crud-cell",
		"-model", selfModelPath,
		"-expected-fingerprint", fingerprint,
		"-function", "validate",
		"-data", "validationReport")

	// The rea commands need an evidence file, so they are not exercised here.
	return scopes
}

// Every okScope a subcommand emits is in the published closed set.
func TestThreeElementOKScopesAreThePublishedSet(t *testing.T) {
	published := map[string]bool{}
	for _, scope := range threeelement.OKScopes() {
		published[scope] = true
	}
	if len(published) == 0 {
		t.Fatalf("the package publishes no okScope value")
	}

	for name, scope := range emittedOKScopes(t) {
		if scope == "" {
			t.Errorf("%s emits no okScope; ok is then unbounded", name)
			continue
		}
		if !published[scope] {
			t.Errorf("%s emits okScope %q, which is not in the published set %v", name, scope, threeelement.OKScopes())
		}
	}
}

// Every published okScope is emitted by at least one subcommand, so the
// vocabulary carries no value that nothing honours.
func TestEveryPublishedOKScopeIsEmitted(t *testing.T) {
	emitted := map[string]bool{}
	for _, scope := range emittedOKScopes(t) {
		emitted[scope] = true
	}

	var missing []string
	for _, scope := range threeelement.OKScopes() {
		if !emitted[scope] {
			missing = append(missing, scope)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("published okScope values that no exercised subcommand emits: %v (emitted: %v)", missing, emitted)
	}
}

// The published list has no duplicates and the lexical order is stable, so a
// consumer can rely on the set rather than on the count of a stale comment.
func TestPublishedOKScopeListIsDuplicateFree(t *testing.T) {
	seen := map[string]bool{}
	for _, scope := range threeelement.OKScopes() {
		if seen[scope] {
			t.Fatalf("duplicate okScope %q in the published list", scope)
		}
		seen[scope] = true
	}
	if len(threeelement.OKScopes()) != 6 {
		t.Fatalf("the published okScope list has %d values; the six documented values are structural-diagnostics-only, projection-produced-only, model-snapshot-cell-inspected-only, comparison-produced-only, merge-proposed-only and review-resolved-only", len(threeelement.OKScopes()))
	}
}
