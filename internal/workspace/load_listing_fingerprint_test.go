package workspace

import (
	"encoding/json"
	"fmt"
	"sort"
	"testing"
)

// referenceLoadFingerprint is a stable digest of what Load produced for a
// Workspace: the World as JSON, the managed-file inventory, the Source map and
// the Source Contributions. Every list is emitted in a deterministic order, so
// the value changes only when the loaded content or its discovery order does.
func referenceLoadFingerprint(t *testing.T, r Result) string {
	t.Helper()
	world, err := json.Marshal(r.World)
	if err != nil {
		t.Fatal(err)
	}
	managed, err := json.Marshal(r.ManagedFiles)
	if err != nil {
		t.Fatal(err)
	}
	// encoding/json writes map keys in sorted order.
	sources, err := json.Marshal(r.Sources)
	if err != nil {
		t.Fatal(err)
	}
	implementationSources, err := json.Marshal(r.PluginImplementationSources)
	if err != nil {
		t.Fatal(err)
	}
	contributions := make([]string, 0, len(r.SourceContributions))
	for _, c := range r.SourceContributions {
		contributions = append(contributions, fmt.Sprintf("%s|%s|%s|%s", c.Subject.Kind, c.Subject.ID, c.File, c.Role))
	}
	sort.Strings(contributions)
	encodedContributions, err := json.Marshal(contributions)
	if err != nil {
		t.Fatal(err)
	}
	// Discovery order of the World lists is part of the observable result, so
	// the World JSON above is deliberately not re-sorted.
	return sha256Hex([]byte(fmt.Sprintf("world=%s\nmanaged=%s\nsources=%s\nimplSources=%s\ncontributions=%s\n",
		world, managed, sources, implementationSources, encodedContributions)))
}

// referenceLoadFingerprintOnOriginMain was computed ONCE by running this same
// test on the unmodified origin/main loader (before any production change in
// this slice): `go test -run ^TestLoadReferenceWorkspaceFingerprintIsStable$`
// with the constant empty prints the computed digest in the failure message.
// It is a computed value, not a golden file. If a legitimate change to the
// reference Workspace or to the World schema alters it, recompute it and say so
// in the change that does it.
// Recompute for #2823: ManagedFile gained ReadByLoader so workspace-files can
// separate managed-but-not-interpreted files from files a domain loader read.
// RA-0 #4626 changed current Query.Inputs from none to from/std.datetime.
// Old current fingerprint (pre-RA-0) 61ebb5cabef7f5037ad26eadb9d379058c1138545c379774b4d72e24d69ee259
// is historical evidence, not the new current Golden; it must not be reused.
// New digest is measured by the exact-head repository-health Go test.
// Recompute for NOW.md road 3: the reference header-detail binding of
// order_entry.order_lines now states `covers sales.order.lines`. Previous
// digest 435b687ed763cd9680901b0c76e198f70c2058a408162527ec809b3e54fb3091 is
// historical; the new one was measured by this test with only that line added.
// Recompute for NOW.md road 5: the reference Workspace declares
// `sales.order_line.shippedOn` of type std.date, so a `date` operator can be
// decided from the reference data. Previous digest
// 528b511b50b9e5e0f3687f5641045ca3eb1149c255e097070d86b64c11654268 is
// historical; the new one was measured by this test with only that attribute
// added and the reference golden regenerated.
//
// Recompute for NOW.md road 5 again: the reference persistence now stores
// `sales.order_line.shipped_on` as a `date` column rather than as a `varchar`,
// so the reader takes a calendar day from the database's own day type instead
// of parsing text (decision section 7). Previous digest
// aec773c7cc7896d1519ca9b9df404b151eb70805b02f12773c468d698586a171 is
// historical; the new one was measured by this test with only that storage
// changed and the reference golden regenerated. It was then remeasured after
// the reference Query started returning the column (road 5's earlier change),
// so the digest 544eb87d5034... from the storage-only change is historical too.
//
// Recompute for NOW.md road 5 again: the reference Workspace now declares the
// header's own calendar day (`sales.order.orderedOn`, a `date` column) and
// carries `find_by_order_from_day` with its SQL realization, the
// `order_entry.order_lines_from_day` pattern, the header-detail binding and the
// executor binding, so a calendar day reaches a Query input from the reference
// data itself. Previous digest 22dd433dc404... is historical; the new one was
// measured by this test with only those declarations added and the reference
// golden regenerated.
//
// Recompute for NOW.md road 5 again: the reference Workspace now declares the
// typed predicates (`non-empty`, `is-false`, `is-absent`, `different-from`, and
// their row forms) with the example tables that state their meaning, so
// `tei validate` checks the shipped implementations against the reference data.
// Previous digest c42500df95b9... is historical; the new one was measured by
// this test with only those declarations added and the reference golden
// regenerated.
// Recompute for the Relation Storage support-column index: the reference
// Workspace now declares `index order_lines_order_idx on sales.order.order_id`,
// so the detail table every header-detail read filters by has an index.
// Previous digest 860df295a83d2f5d5d565312f3d9562f5a633198d0dbe4e339c022308f5a70e8
// is historical; the new one was measured by this test with only that
// declaration added and the reference golden regenerated.
//
// Recompute for NOW.md road 5 again: the reference Workspace now declares the
// shipped max-length operator (`sales.code_at_most_length` → 
// `tei.text.at-most-length`) with the example table that states its meaning,
// so `tei validate` checks it against the reference data. The new digest was
// measured by this test with only that declaration and example added and the
// reference golden regenerated; the previous one is historical.
const referenceLoadFingerprintOnOriginMain = "3c74f2d553649e82c7ca3ba01a81e7cc747e85bd93f1f8040c6df5b014ff2142"

func TestLoadReferenceWorkspaceFingerprintIsStable(t *testing.T) {
	root := copyReferenceWorkspace(t)
	result, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	got := referenceLoadFingerprint(t, result)
	if got != referenceLoadFingerprintOnOriginMain {
		t.Fatalf("reference Workspace fingerprint = %s, want %s", got, referenceLoadFingerprintOnOriginMain)
	}
	if len(result.ManagedFiles) == 0 || len(result.Sources) == 0 {
		t.Fatalf("fingerprint over an empty result proves nothing: managed=%d sources=%d", len(result.ManagedFiles), len(result.Sources))
	}
}
