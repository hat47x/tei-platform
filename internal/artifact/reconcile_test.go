package artifact

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// publicationArtifact builds one artifact with the identity fields a test
// decides. The digest is computed by New, so the test never writes a digest by
// hand.
func publicationArtifact(t *testing.T, kind Kind, ruleID, inputRevision, content string, unresolved []Unresolved) Artifact {
	t.Helper()
	rule := Rule{ID: ruleID, Version: "v0", Fingerprint: "fingerprint-" + ruleID}
	artifact, err := New(kind, rule, "test-generator", inputRevision, content, unresolved)
	if err != nil {
		t.Fatal(err)
	}
	return artifact
}

// publicationSet builds a WorkspaceSet from artifacts the test names. Findings
// are supplied by the test rather than derived by CheckSet, so the publishability
// rules are exercised without a production fixture.
func publicationSet(t *testing.T, inputRevision string, findings []Finding, artifacts ...Artifact) WorkspaceSet {
	t.Helper()
	manifest, err := NewManifest(inputRevision, artifacts)
	if err != nil {
		t.Fatal(err)
	}
	// Findings are the consistency result. A test that wants a publishable set
	// passes nil; a test that wants a blocked set passes a finding.
	if findings == nil {
		findings = []Finding{}
	}
	return WorkspaceSet{
		InputRevision: inputRevision,
		Artifacts:     artifacts,
		Manifest:      manifest,
		Findings:      findings,
	}
}

// publishSet writes a set the way the artifacts command does: one file per
// artifact named by ArtifactFileName, and the manifest envelope. It deliberately
// does not write evidence.json, so the test also covers its absence.
func publishSet(t *testing.T, set WorkspaceSet) (string, Manifest, []Finding) {
	t.Helper()
	dir := t.TempDir()
	for _, item := range set.Artifacts {
		name, body := ArtifactFileName(item)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := WriteManifest(dir, set); err != nil {
		t.Fatal(err)
	}
	manifest, findings, err := ReadPublishedManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, manifest, findings
}

func driftKindsOf(comparison PublicationComparison) map[PublicationDriftKind]int {
	kinds := map[PublicationDriftKind]int{}
	for _, drift := range comparison.Drifts {
		kinds[drift.Kind]++
	}
	return kinds
}

// A publication that matches the current derivation is current: no difference is
// invented, and the file comparison says what it matched.
func TestAnUnchangedPublicationReportsNoDifference(t *testing.T) {
	artifact := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\ncolumns\n", nil)
	set := publicationSet(t, "revision-1", nil, artifact)
	dir, publishedManifest, publishedFindings := publishSet(t, set)

	comparison, err := ComparePublication(dir, publishedManifest, publishedFindings, "ledger", set)
	if err != nil {
		t.Fatal(err)
	}
	if comparison.Status != PublicationStatusCurrent {
		t.Fatalf("status=%q, want current", comparison.Status)
	}
	if len(comparison.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none", comparison.Drifts)
	}
	if comparison.Files.Compared != 1 || comparison.Files.Matched != 1 || comparison.Files.Missing != 0 || comparison.Files.Moved != 0 {
		t.Fatalf("files=%+v, want one matched file", comparison.Files)
	}
	if comparison.Published.ManifestDigest == "" || comparison.Current.ManifestDigest == "" {
		t.Fatal("the comparison did not name both manifest digests")
	}
	if comparison.Note == "" {
		t.Fatal("the comparison did not state what it does not establish")
	}
	remediation := SuggestPublicationRemediation(comparison, set)
	if len(remediation.Candidates) != 0 || len(remediation.NotDerived) != 0 {
		t.Fatalf("remediation=%+v, want no repair for an agreeing publication", remediation)
	}
	if !strings.Contains(remediation.Note, "no difference") {
		t.Fatalf("note=%q, want the absence of a difference stated", remediation.Note)
	}
}

// The same derivation identity now producing different content is a moved
// artifact: the manifest names both digests and the published file differs from
// the current content by bytes.
func TestAChangedArtifactReportsDigestAndFileMovement(t *testing.T) {
	old := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\ncolumns A\n", nil)
	publishedSet := publicationSet(t, "revision-1", nil, old)
	dir, publishedManifest, publishedFindings := publishSet(t, publishedSet)

	current := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\ncolumns A, B\n", nil)
	currentSet := publicationSet(t, "revision-1", nil, current)
	comparison, err := ComparePublication(dir, publishedManifest, publishedFindings, "ledger", currentSet)
	if err != nil {
		t.Fatal(err)
	}
	kinds := driftKindsOf(comparison)
	if kinds[PublicationEntryDigestMoved] != 1 {
		t.Fatalf("drifts=%+v, want one artifact-digest-moved", comparison.Drifts)
	}
	if kinds[PublicationFileMoved] != 1 {
		t.Fatalf("drifts=%+v, want one published-file-moved", comparison.Drifts)
	}
	moved := comparison.Drifts[0]
	if moved.Published != old.Digest || moved.Current != current.Digest {
		t.Fatalf("drift=%+v, want both digests named", moved)
	}
}

// An artifact the declaration added is not in the published set, and its file is
// missing from the directory. Both are reported separately because they are two
// different facts.
func TestAnAddedArtifactIsNotPublishedAndItsFileIsMissing(t *testing.T) {
	base := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\n", nil)
	publishedSet := publicationSet(t, "revision-1", nil, base)
	dir, publishedManifest, publishedFindings := publishSet(t, publishedSet)

	added := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table customer\n", nil)
	currentArtifacts := []Artifact{base, added}
	currentSet := publicationSet(t, "revision-1", nil, currentArtifacts...)
	comparison, err := ComparePublication(dir, publishedManifest, publishedFindings, "ledger", currentSet)
	if err != nil {
		t.Fatal(err)
	}
	kinds := driftKindsOf(comparison)
	if kinds[PublicationEntryNotPublished] != 1 {
		t.Fatalf("drifts=%+v, want one artifact-not-published", comparison.Drifts)
	}
	if kinds[PublicationFileMissing] != 1 {
		t.Fatalf("drifts=%+v, want one published-file-missing", comparison.Drifts)
	}
	if comparison.Files.Missing != 1 {
		t.Fatalf("files=%+v, want one missing file", comparison.Files)
	}
}

// An artifact the declaration stopped producing is still in the published
// manifest and on disk. Republishing removes the file, which the remediation
// states.
func TestARemovedArtifactIsStillPublishedAndItsFileIsUnexpected(t *testing.T) {
	base := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\n", nil)
	removed := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table retired\n", nil)
	publishedSet := publicationSet(t, "revision-1", nil, base, removed)
	dir, publishedManifest, publishedFindings := publishSet(t, publishedSet)

	currentSet := publicationSet(t, "revision-1", nil, base)
	comparison, err := ComparePublication(dir, publishedManifest, publishedFindings, "ledger", currentSet)
	if err != nil {
		t.Fatal(err)
	}
	kinds := driftKindsOf(comparison)
	if kinds[PublicationEntryNotProduced] != 1 {
		t.Fatalf("drifts=%+v, want one published-artifact-not-produced", comparison.Drifts)
	}
	if kinds[PublicationFileUnexpected] != 1 {
		t.Fatalf("drifts=%+v, want one unexpected-published-file", comparison.Drifts)
	}
	remediation := SuggestPublicationRemediation(comparison, currentSet)
	caught := false
	for _, candidate := range remediation.Candidates {
		if candidate.DriftKind == PublicationFileUnexpected && strings.Contains(strings.Join(candidate.Caveats, " "), "removes") {
			caught = true
		}
	}
	if !caught {
		t.Fatalf("candidates=%+v, want the unexpected file's candidate to state removal", remediation.Candidates)
	}
}

// A current derivation made from another input revision is a difference even
// when the artifact identities happen to match.
func TestAMovedInputRevisionIsReported(t *testing.T) {
	artifact := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\n", nil)
	dir, publishedManifest, publishedFindings := publishSet(t, publicationSet(t, "revision-1", nil, artifact))

	current := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-2", "table sales_order\n", nil)
	currentSet := publicationSet(t, "revision-2", nil, current)
	comparison, err := ComparePublication(dir, publishedManifest, publishedFindings, "ledger", currentSet)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(findingCodesOnly(comparison.Drifts), string(PublicationInputRevisionMoved)) {
		t.Fatalf("drifts=%+v, want the input revision movement", comparison.Drifts)
	}
	if comparison.Published.InputRevision != "revision-1" || comparison.Current.InputRevision != "revision-2" {
		t.Fatalf("summary=%+v/%+v, want both revisions named", comparison.Published, comparison.Current)
	}
}

// A published set that recorded unresolved artifacts and consistency findings is
// reported as such: publication did not make it complete or consistent.
func TestAnIncompleteOrInconsistentPublishedSetIsReported(t *testing.T) {
	incomplete := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\n", []Unresolved{{Subject: "sales_order.column", Reason: "not-declared", Detail: "column x"}})
	publishedSet := publicationSet(t, "revision-1", nil, incomplete)
	if publishedSet.Manifest.Complete {
		t.Fatal("the fixture's published manifest is complete; the test needs an incomplete one")
	}
	dir, publishedManifest, _ := publishSet(t, publishedSet)
	publishedFindings := []Finding{{Code: FindingManifestEntryMissing, Subject: "table-definition", Detail: "missing"}}

	currentSet := publicationSet(t, "revision-1", nil, publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\n", nil))
	comparison, err := ComparePublication(dir, publishedManifest, publishedFindings, "ledger", currentSet)
	if err != nil {
		t.Fatal(err)
	}
	kinds := driftKindsOf(comparison)
	if kinds[PublicationManifestIncomplete] != 1 {
		t.Fatalf("drifts=%+v, want the incomplete published set named", comparison.Drifts)
	}
	if kinds[PublicationManifestInconsistent] != 1 {
		t.Fatalf("drifts=%+v, want the inconsistent published set named", comparison.Drifts)
	}
	if comparison.Published.Findings != 1 {
		t.Fatalf("published findings=%d, want 1", comparison.Published.Findings)
	}
}

// An incomplete or inconsistent set on both sides is the same fact, not a
// difference. The summaries still state it, so a reader does not mistake the
// equality for a healthy publication.
func TestEqualQualityFactsAreNotDifferences(t *testing.T) {
	unresolved := []Unresolved{{Subject: "sales_order.column", Reason: "not-declared", Detail: "column x"}}
	incomplete := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\n", unresolved)
	findings := []Finding{{Code: FindingManifestEntryMissing, Subject: "table-definition", Detail: "missing"}}
	set := publicationSet(t, "revision-1", findings, incomplete)
	if set.Manifest.Complete {
		t.Fatal("the fixture's manifest is complete; the test needs an incomplete one")
	}
	dir, publishedManifest, _ := publishSet(t, set)
	comparison, err := ComparePublication(dir, publishedManifest, findings, "ledger", set)
	if err != nil {
		t.Fatal(err)
	}
	if len(comparison.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none: both sides carry the same quality fact", comparison.Drifts)
	}
	if comparison.Status != PublicationStatusCurrent {
		t.Fatalf("status=%q, want current", comparison.Status)
	}
	if comparison.Published.Complete || comparison.Current.Complete {
		t.Fatalf("summaries=%+v/%+v, want the incompleteness still stated", comparison.Published, comparison.Current)
	}
	if comparison.Current.Findings != 1 || comparison.Published.Findings != 1 {
		t.Fatalf("summaries=%+v/%+v, want the finding count on both sides", comparison.Published, comparison.Current)
	}
	if !strings.Contains(comparison.Note, "quality fact") {
		t.Fatalf("note=%q, want the equal-quality fact explained", comparison.Note)
	}
}

// A published manifest whose digest does not match its entries is refused: the
// comparison does not report differences against a set it cannot verify.
func TestAnUnverifiablePublishedManifestIsRefused(t *testing.T) {
	artifact := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\n", nil)
	dir, publishedManifest, publishedFindings := publishSet(t, publicationSet(t, "revision-1", nil, artifact))
	publishedManifest.Digest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	currentSet := publicationSet(t, "revision-1", nil, artifact)
	if _, err := ComparePublication(dir, publishedManifest, publishedFindings, "ledger", currentSet); err == nil {
		t.Fatal("an unverifiable published manifest was compared instead of refused")
	}
}

// Two current artifacts that want one file name cannot be published. The
// difference is reported and no repair is proposed: the declaration must change.
func TestCollidingFileNamesAreUnderived(t *testing.T) {
	first := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table Sales Order\nA\n", nil)
	second := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table Sales Order\nB\n", nil)
	base := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table master\n", nil)
	dir, publishedManifest, publishedFindings := publishSet(t, publicationSet(t, "revision-1", nil, base))
	currentSet := publicationSet(t, "revision-1", nil, first, second)
	comparison, err := ComparePublication(dir, publishedManifest, publishedFindings, "ledger", currentSet)
	if err != nil {
		t.Fatal(err)
	}
	kinds := driftKindsOf(comparison)
	if kinds[PublicationFileNameCollision] != 1 {
		t.Fatalf("drifts=%+v, want the file name collision named", comparison.Drifts)
	}
	remediation := SuggestPublicationRemediation(comparison, currentSet)
	if len(remediation.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none while a collision blocks publication", remediation.Candidates)
	}
	if len(remediation.NotDerived) != len(comparison.Drifts) {
		t.Fatalf("notDerived=%d drifts=%d, want one outcome per drift", len(remediation.NotDerived), len(comparison.Drifts))
	}
}

// A current derivation with consistency findings must not be republished: the
// candidate would publish an inconsistent set. Every difference is underived and
// names the blocking finding count.
func TestCurrentFindingsBlockRepublishing(t *testing.T) {
	base := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\n", nil)
	dir, publishedManifest, publishedFindings := publishSet(t, publicationSet(t, "revision-1", nil, base))
	currentArtifact := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\nB\n", nil)
	findings := []Finding{
		{Code: FindingSurfaceGapMissing, Subject: "surface", Detail: "gap"},
		{Code: FindingManifestEntryMissing, Subject: "manifest", Detail: "entry"},
	}
	currentSet := publicationSet(t, "revision-1", findings, currentArtifact)
	comparison, err := ComparePublication(dir, publishedManifest, publishedFindings, "ledger", currentSet)
	if err != nil {
		t.Fatal(err)
	}
	remediation := SuggestPublicationRemediation(comparison, currentSet)
	if len(remediation.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none for an inconsistent current set", remediation.Candidates)
	}
	if len(remediation.NotDerived) != len(comparison.Drifts) {
		t.Fatalf("notDerived=%d drifts=%d, want one outcome per drift", len(remediation.NotDerived), len(comparison.Drifts))
	}
	for _, underived := range remediation.NotDerived {
		if !strings.Contains(underived.Reason, "2 consistency finding") {
			t.Fatalf("reason=%q, want the finding count named", underived.Reason)
		}
	}
}

// Every difference receives exactly one remediation outcome, so a short
// candidate list is not read as an agreeing publication.
func TestEveryPublicationDriftHasOneRemediationOutcome(t *testing.T) {
	base := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\n", nil)
	removed := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table retired\n", nil)
	dir, publishedManifest, publishedFindings := publishSet(t, publicationSet(t, "revision-1", nil, base, removed))

	changed := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-2", "table sales_order\nB\n", nil)
	added := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-2", "table customer\n", nil)
	repurposed := publicationArtifact(t, KindFunctionDefinition, "function-definition/v0",
		"revision-2", "application ledger\n", nil)
	currentSet := publicationSet(t, "revision-2", nil, changed, added, repurposed)
	comparison, err := ComparePublication(dir, publishedManifest, publishedFindings, "ledger", currentSet)
	if err != nil {
		t.Fatal(err)
	}
	if len(comparison.Drifts) < 4 {
		t.Fatalf("drifts=%+v, want several differences for the totality check", comparison.Drifts)
	}
	remediation := SuggestPublicationRemediation(comparison, currentSet)
	if len(remediation.Candidates) != len(comparison.Drifts) {
		t.Fatalf("candidates=%d drifts=%d, want one candidate per drift when publishable", len(remediation.Candidates), len(comparison.Drifts))
	}
	outcomes := map[string]int{}
	for _, candidate := range remediation.Candidates {
		outcomes[string(candidate.DriftKind)+"|"+candidate.Subject]++
	}
	for _, underived := range remediation.NotDerived {
		outcomes[string(underived.DriftKind)+"|"+underived.Subject]++
	}
	for _, drift := range comparison.Drifts {
		key := string(drift.Kind) + "|" + drift.Subject
		if outcomes[key] != 1 {
			t.Fatalf("drift %q has %d outcomes, want exactly one", key, outcomes[key])
		}
	}
}

// Reading the published directory is a read: the comparison neither writes into
// it nor changes any artifact file.
func TestTheComparisonDoesNotWriteToThePublishedDirectory(t *testing.T) {
	artifact := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\n", nil)
	publishedSet := publicationSet(t, "revision-1", nil, artifact)
	dir, publishedManifest, publishedFindings := publishSet(t, publishedSet)
	before := snapshotDir(t, dir)

	changed := publicationArtifact(t, KindTableDefinition, "table-definition/v0",
		"revision-1", "table sales_order\nB\n", nil)
	_, err := ComparePublication(dir, publishedManifest, publishedFindings, "ledger", publicationSet(t, "revision-1", nil, changed))
	if err != nil {
		t.Fatal(err)
	}
	if after := snapshotDir(t, dir); !reflect.DeepEqual(before, after) {
		t.Fatalf("the published directory changed: before=%v after=%v", before, after)
	}
}

// The remediation vocabulary is closed, and the candidate's kind is the one the
// contract names: a caller can branch on it without guessing.
func TestThePublicationRemediationKindSetIsClosed(t *testing.T) {
	kinds := []PublicationRemediationKind{PublicationRepublishSet}
	seen := map[PublicationRemediationKind]bool{}
	for _, kind := range kinds {
		if kind == "" || seen[kind] {
			t.Fatalf("invalid or duplicate publication remediation kind %q", kind)
		}
		seen[kind] = true
	}
}

// One difference appears exactly once in the outcome vocabulary: the drift kind
// set is closed.
func TestThePublicationDriftKindSetIsClosed(t *testing.T) {
	kinds := []PublicationDriftKind{
		PublicationInputRevisionMoved, PublicationEntryNotPublished,
		PublicationEntryNotProduced, PublicationEntryDigestMoved,
		PublicationManifestIncomplete, PublicationManifestInconsistent,
		PublicationFileNameCollision, PublicationFileMissing,
		PublicationFileMoved, PublicationFileUnexpected,
	}
	seen := map[PublicationDriftKind]bool{}
	for _, kind := range kinds {
		if kind == "" || seen[kind] {
			t.Fatalf("invalid or duplicate publication drift kind %q", kind)
		}
		seen[kind] = true
	}
}

func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		snapshot[entry.Name()] = string(content)
	}
	return snapshot
}

func findingCodesOnly(drifts []PublicationDrift) string {
	codes := make([]string, 0, len(drifts))
	for _, drift := range drifts {
		codes = append(codes, string(drift.Kind))
	}
	return strings.Join(codes, ",")
}
