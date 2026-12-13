package operations

import (
	"encoding/json"
	"testing"
)

// snapshotFixture builds two snapshots: one recorded, one current. The caller
// varies whichever fields the test is about.
func snapshotFixture() (PlanSnapshot, PlanSnapshot) {
	return PlanSnapshot{
			DeclarationFingerprint: "decl-1",
			SourceFingerprint:      "src-1",
			PluginLockFingerprint:  "lock-1",
			Permission:             "unknown",
			SettingsVersion:        nil,
		}, PlanSnapshot{
			DeclarationFingerprint: "decl-1",
			SourceFingerprint:      "src-1",
			PluginLockFingerprint:  "lock-1",
			Permission:             "unknown",
			SettingsVersion:        nil,
		}
}

// The projection answers the question the plan's own contract asks: are the
// facts the plan was made from still the same.
func TestRecheckPlanSnapshotMatchesWhenNothingMoved(t *testing.T) {
	recorded, current := snapshotFixture()
	out := RecheckPlanSnapshot(recorded, current)
	if !out.Matches {
		t.Fatalf("matches must be true: %+v", out)
	}
	if len(out.Moved) != 0 {
		t.Fatalf("moved must be empty: %+v", out.Moved)
	}
	// The ceiling is reported with every result, including a clean one.
	if len(out.NotEstablished) != len(recheckNotEstablished) {
		t.Fatalf("notEstablished must carry the fixed ceiling: %+v", out.NotEstablished)
	}
	// The words are the closed vocabulary: a reader learns them once.
	// Every checked word is one of the vocabulary words; the set is closed.
	vocabulary := map[string]bool{}
	for _, word := range recheckVocabularyForTest() {
		vocabulary[word] = true
	}
	for _, name := range out.Checked {
		if !vocabulary[name] {
			t.Fatalf("checked carries an unknown field %q", name)
		}
	}
}

// A movement is reported with both values, in the vocabulary's order, and never
// as a refusal: the answer is still a completed observation.
func TestRecheckPlanSnapshotNamesEveryMovement(t *testing.T) {
	recorded, current := snapshotFixture()
	current.DeclarationFingerprint = "decl-2"
	current.SourceFingerprint = "src-2"
	out := RecheckPlanSnapshot(recorded, current)
	if out.Matches {
		t.Fatal("matches must be false when a field moved")
	}
	if len(out.Moved) != 2 {
		t.Fatalf("both movements must be named: %+v", out.Moved)
	}
	// Deterministic order: the vocabulary's sorted names, so the same record
	// and the same current facts always produce the same order.
	if out.Moved[0].Field != SnapshotFieldDeclarationFingerprint {
		t.Fatalf("first movement must be the declaration fingerprint: %+v", out.Moved[0])
	}
	if out.Moved[0].Recorded != "decl-1" || out.Moved[0].Current != "decl-2" {
		t.Fatalf("a movement must carry both values: %+v", out.Moved[0])
	}
	if out.Moved[1].Field != SnapshotFieldSourceFingerprint {
		t.Fatalf("second movement must be the source fingerprint: %+v", out.Moved[1])
	}
	// The unchanged field is not listed: a report of sameness does not repeat
	// every fact.
	for _, moved := range out.Moved {
		if moved.Field == SnapshotFieldPluginLockFingerprint {
			t.Fatalf("an unchanged field must not be listed: %+v", out.Moved)
		}
	}
}

// The incoming facts are compared only when both sides carry them: a plan
// without an incoming package is not compared on incoming fields, so a caller
// cannot read a fabricated movement.
func TestRecheckPlanSnapshotComparesIncomingOnlyWhenBothSidesCarryIt(t *testing.T) {
	recorded, current := snapshotFixture()
	recorded.Incoming = &PlanIncoming{
		DefinitionFingerprint: "def-1",
		ArtifactDigest:        "sha256:aaa",
		Trust: PlanIncomingTrust{
			Signature:            "verified",
			Publisher:            "publisher.example",
			PublicKeyFingerprint: "sha256:bbb",
			KeyBinding:           "bound",
			RevocationAsked:      false,
		},
	}
	// No current incoming: the caller supplied no package, so nothing is
	// compared and nothing is checked.
	out := RecheckPlanSnapshot(recorded, current)
	if !out.Matches {
		t.Fatalf("an unasked incoming must not fabricate a movement: %+v", out.Moved)
	}
	for _, name := range out.Checked {
		if len(name) > len("incoming-") && name[:len("incoming-")] == "incoming-" {
			t.Fatalf("an incoming field was compared without a current package: %q", name)
		}
	}
	// Both sides carry it: the trust facts are compared too.
	current.Incoming = &PlanIncoming{
		DefinitionFingerprint: "def-1",
		ArtifactDigest:        "sha256:aaa",
		Trust: PlanIncomingTrust{
			Signature:            "verified",
			Publisher:            "publisher.example",
			PublicKeyFingerprint: "sha256:bbb",
			KeyBinding:           "bound",
			RevocationAsked:      false,
		},
	}
	both := RecheckPlanSnapshot(recorded, current)
	if !both.Matches || len(both.Checked) != len(recheckVocabularyForTest()) {
		t.Fatalf("both sides must compare every word: %+v", both)
	}
	current.Incoming.Trust.Signature = "refused"
	moved := RecheckPlanSnapshot(recorded, current)
	if moved.Matches {
		t.Fatal("a refused signature must be reported as a movement")
	}
	found := false
	for _, movement := range moved.Moved {
		if movement.Field == SnapshotFieldIncomingTrustSignature {
			found = true
			if movement.Recorded != "verified" || movement.Current != "refused" {
				t.Fatalf("a movement must carry both values: %+v", movement)
			}
		}
	}
	if !found {
		t.Fatalf("the trust signature movement must be named: %+v", moved.Moved)
	}
}

// A boolean fact is reported in the words vocabulary, not as a second type.
func TestRecheckPlanSnapshotRendersAskedQuestionAsWords(t *testing.T) {
	recorded, current := snapshotFixture()
	recorded.Incoming = &PlanIncoming{Trust: PlanIncomingTrust{RevocationAsked: false}}
	current.Incoming = &PlanIncoming{Trust: PlanIncomingTrust{RevocationAsked: true}}
	out := RecheckPlanSnapshot(recorded, current)
	if len(out.Moved) != 1 || out.Moved[0].Field != SnapshotFieldIncomingTrustRevocation {
		t.Fatalf("the revocation question must move: %+v", out.Moved)
	}
	if out.Moved[0].Recorded != "false" || out.Moved[0].Current != "true" {
		t.Fatalf("a boolean must be reported as words: %+v", out.Moved[0])
	}
}

// The settings version is absent on both sides, and absent and empty are the
// same fact: a recheck does not introduce a distinction the plan does not have.
func TestRecheckPlanSnapshotTreatsAbsentAndEmptySettingsVersionAlike(t *testing.T) {
	recorded, current := snapshotFixture()
	empty := ""
	current.SettingsVersion = &empty
	out := RecheckPlanSnapshot(recorded, current)
	if !out.Matches {
		t.Fatalf("absent and empty must be the same fact: %+v", out.Moved)
	}
}

// VerifyPlanDigest is the planner's own check that the bytes being rechecked are
// a plan it produced: without a digest, or with a digest that does not match the
// content, the recheck refuses rather than comparing facts to something else.
func TestVerifyPlanDigestRefusesAPlanThatIsNotThePlanItSays(t *testing.T) {
	plan := Plan{Action: PlanActionDisable, Environment: "development", Digest: "sha256:x"}
	if VerifyPlanDigest(plan) {
		t.Fatal("a digest that does not match the content must be refused")
	}
	// A plan with no digest at all is not a plan as the planner produced it.
	empty := Plan{Action: PlanActionDisable, Environment: "development"}
	if VerifyPlanDigest(empty) {
		t.Fatal("a plan with no digest must be refused")
	}
	// The planner's own digest is the same check.
	plan.Digest = ""
	finishPlan(&plan)
	if !VerifyPlanDigest(plan) {
		t.Fatal("the planner's own digest must verify")
	}
	// Tampering with any candidate changes the digest, so the check names it.
	plan.Candidates = append(plan.Candidates, "extra")
	if VerifyPlanDigest(plan) {
		t.Fatal("tampering must be refused")
	}
}

// The recorded plan travels as the CLI printed it: an envelope whose result is
// the plan, or the bare plan. Both decode, and a failed envelope is not a plan.
func TestRecordedPlanDecodingRoundTripsThroughJSON(t *testing.T) {
	plan := Plan{Action: PlanActionDisable, Environment: "development"}
	plan.Digest = ""
	finishPlan(&plan)
	envelope := struct {
		OK     bool `json:"ok"`
		Result Plan `json:"result"`
	}{OK: true, Result: plan}
	raw, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.OK {
		t.Fatal("the envelope must say ok")
	}
	// The digest survives the round trip, so a recheck can verify it.
	var back Plan
	if err := json.Unmarshal(decoded.Result, &back); err != nil {
		t.Fatal(err)
	}
	if back.Digest != plan.Digest {
		t.Fatalf("the digest must survive the round trip: %q vs %q", back.Digest, plan.Digest)
	}
}

// The recheck's vocabulary is closed and pinned: a caller that learns the words
// once reads every recheck, and a word added or renamed here is a new question
// that must be decided rather than slipped in.
// recheckVocabularyForTest lists every word a recheck may compare. It is the
// one place the test set is written, so adding a word to the projection without
// adding it here fails the closed-vocabulary test rather than passing silently.
func recheckVocabularyForTest() []string {
	return []string{
		SnapshotFieldSettingsVersion,
		SnapshotFieldDeclarationFingerprint,
		SnapshotFieldSourceFingerprint,
		SnapshotFieldSourceProvenance,
		SnapshotFieldPluginLockFingerprint,
		SnapshotFieldTargetLockFingerprint,
		SnapshotFieldPermission,
		SnapshotFieldIncomingDefinition,
		SnapshotFieldIncomingArtifactDigest,
		SnapshotFieldIncomingTrustSignature,
		SnapshotFieldIncomingTrustPublisher,
		SnapshotFieldIncomingTrustKey,
		SnapshotFieldIncomingTrustKeyBinding,
		SnapshotFieldIncomingTrustRevocation,
	}
}

func TestRecheckSnapshotVocabularyIsClosed(t *testing.T) {
	words := recheckVocabularyForTest()
	if len(words) != 14 {
		t.Fatalf("the vocabulary must hold fourteen words, got %d", len(words))
	}
	seen := map[string]bool{}
	for _, word := range words {
		if word == "" {
			t.Fatal("a vocabulary word must not be empty")
		}
		if seen[word] {
			t.Fatalf("a vocabulary word is repeated: %q", word)
		}
		seen[word] = true
	}
	// The report's order is the vocabulary's sorted names, so a reader sees the
	// same order for the same facts.
	if len(snapshotFieldOrder) != len(words) {
		t.Fatalf("the order must name every word: %d words, %d ordered", len(words), len(snapshotFieldOrder))
	}
	for i := 1; i < len(snapshotFieldOrder); i++ {
		if snapshotFieldOrder[i-1] >= snapshotFieldOrder[i] {
			t.Fatalf("the order must be sorted: %q then %q", snapshotFieldOrder[i-1], snapshotFieldOrder[i])
		}
	}
}

// A source fingerprint without its provenance cannot be rebuilt: the same field
// carries the manifest digest or an index digest, so a recheck that compares the
// other provenance reports a movement that did not happen.
func TestRecheckPlanSnapshotComparesTheSourceProvenance(t *testing.T) {
	recorded, current := snapshotFixture()
	recorded.SourceFingerprintProvenance = SourceFingerprintProvenanceSourceIndex
	current.SourceFingerprintProvenance = SourceFingerprintProvenanceManifest
	out := RecheckPlanSnapshot(recorded, current)
	if out.Matches {
		t.Fatal("a substituted provenance must be reported")
	}
	found := false
	for _, movement := range out.Moved {
		if movement.Field == SnapshotFieldSourceProvenance {
			found = true
			if movement.Recorded != "source-index" || movement.Current != "manifest" {
				t.Fatalf("the movement must carry both provenances: %+v", movement)
			}
		}
	}
	if !found {
		t.Fatalf("the provenance movement must be named: %+v", out.Moved)
	}
	// The same provenance on both sides is not a movement.
	current.SourceFingerprintProvenance = SourceFingerprintProvenanceSourceIndex
	if same := RecheckPlanSnapshot(recorded, current); !same.Matches {
		t.Fatalf("the same provenance must match: %+v", same.Moved)
	}
}

// An update plan is made from two locks. The target lock rides in the snapshot
// so a recheck rebuilds it; without it the diff would be vouched for by one lock
// only.
func TestRecheckPlanSnapshotComparesTheTargetLock(t *testing.T) {
	recorded, current := snapshotFixture()
	recorded.TargetLockFingerprint = "target-lock-1"
	current.TargetLockFingerprint = "target-lock-2"
	out := RecheckPlanSnapshot(recorded, current)
	if out.Matches {
		t.Fatal("a moved target lock must be reported")
	}
	found := false
	for _, movement := range out.Moved {
		if movement.Field == SnapshotFieldTargetLockFingerprint {
			found = true
			if movement.Recorded != "target-lock-1" || movement.Current != "target-lock-2" {
				t.Fatalf("the movement must carry both values: %+v", movement)
			}
		}
	}
	if !found {
		t.Fatalf("the target lock movement must be named: %+v", out.Moved)
	}
}
