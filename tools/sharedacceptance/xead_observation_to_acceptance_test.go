package sharedacceptance

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/workspace"
	"tei/tools/internal/rmtevidence"
)

// One change, from an observed X-TEA item to an accepted and re-read TEI
// Source, through the existing commands only (#950). A person chooses which
// TEI attribute the item stands for; the observation never decides that.
func TestXeadObservationReachesAnAcceptedRequiredChange(t *testing.T) {
	observe := xeadNodeObserver(t, `<System FormatVersion="1.2"><Table ID="T2" Name="Item"><TableField ID="F3" Name="Fingerprint" Nullable="F"/></Table></System>`)
	// Nodes in document order: 1 System, 2 Table, 3 TableField.
	evidence, reason, err := observe("3")
	if err != nil {
		t.Fatalf("observe: %v stderr=%s", err, reason)
	}

	root, _ := requiredAuthoringWorkspace(t)
	yes := true
	acceptWithXeadEvidence(t, root, requiredCandidate(revisionOfDir(t, root), &yes), evidence)
	if !inspectedRequired(t, root) {
		t.Fatal("the accepted change is not in the Source that was read again")
	}
}

// The same path for a key (#9439). The evidence says only that a TableKey was
// observed. A person chooses the attributes of the TEI candidate key: neither
// the legacy key nor its members become one by themselves.
func TestXeadTableKeyReachesAnAcceptedCandidateKey(t *testing.T) {
	observe := xeadNodeObserver(t, `<System FormatVersion="1.2"><Table ID="T1" Name="OrderLine"><TableField ID="F1" Name="Line"/><TableField ID="F2" Name="No"/><TableKey ID="KEY-SENTINEL" Type="PK"><TableKeyField FieldID="F1" SortKey="0010"/><TableKeyField FieldID="F2" SortKey="0020"/></TableKey></Table></System>`)
	// Nodes in document order: 1 System, 2 Table, 3-4 TableField, 5 TableKey,
	// 6-7 TableKeyField. The sample contract names no extension for
	// TableKeyField. A construct without one gives no evidence instead of a
	// guess. The reason is compared, so a broken environment does not pass as a
	// refusal.
	if out, reason, err := observe("6"); err == nil || !strings.Contains(reason, "Extension") {
		t.Fatalf("a construct without an extension: err=%v stderr=%s out=%s", err, reason, out)
	}
	evidence, reason, err := observe("5")
	if err != nil {
		t.Fatalf("observe: %v stderr=%s", err, reason)
	}
	observed, err := rmtevidence.Decode(evidence)
	if err != nil {
		t.Fatal(err)
	}
	if observed.SourceConstruct != "TableKey" || !reflect.DeepEqual(observed.Classification, []string{"unresolved"}) {
		t.Fatalf("the evidence claims more than an observed TableKey: %+v", observed)
	}
	if bytes.Contains(evidence, []byte("KEY-SENTINEL")) {
		t.Fatalf("the evidence holds a Source value: %s", evidence)
	}

	root := scratchWorkspace(t)
	if keys := orderLineCandidateKeys(t, root); len(keys) != 0 {
		t.Fatalf("the Workspace already has candidate keys: %v", keys)
	}
	attributes := []string{"sales.order_line.order_line_id", "sales.order_line.line_number"}
	acceptWithXeadEvidence(t, root, Candidate{
		Schema: candidateSchema, ID: "order-line-key-from-xead",
		BaseModelRevision: revisionOfDir(t, root),
		Origin:            Origin{Kind: "studio", Actor: "test"},
		Intent:            "Add the candidate key a person chose after reading the design Source",
		Delta: []Operation{{Op: opAddCandidateKey, AddCandidateKey: &AddCandidateKeySpec{
			Data: "sales.order_line", ID: "sales.order_line.business_line", Symbol: "businessLine", Attributes: attributes,
		}}},
	}, evidence)
	if got, want := orderLineCandidateKeys(t, root), map[string][]string{"sales.order_line.business_line": attributes}; !reflect.DeepEqual(got, want) {
		t.Fatalf("candidate keys read again = %v, want %v", got, want)
	}
}

// The same path for a relation between two tables (#950). The evidence says only
// that a Relationship was observed. A person chooses the target and the
// cardinality. The text of a condition is not in the evidence, so a person must
// read it in the design Source.
func TestXeadRelationshipReachesAnAcceptedRelation(t *testing.T) {
	observe := xeadNodeObserver(t, `<System FormatVersion="1.2"><Table ID="T1" Name="Order"/><Table ID="T2" Name="OrderLine"/><Relationship ID="RELATION-SENTINEL" Type="REFFER" Table1ID="T1" TableKey1ID="K1" Table2ID="T2" TableKey2ID="K2" ExistWhen1="CONDITION-SENTINEL"/></System>`)
	// Nodes in document order: 1 System, 2-3 Table, 4 Relationship.
	evidence, reason, err := observe("4")
	if err != nil {
		t.Fatalf("observe: %v stderr=%s", err, reason)
	}
	observed, err := rmtevidence.Decode(evidence)
	if err != nil {
		t.Fatal(err)
	}
	if observed.SourceConstruct != "Relationship" || !reflect.DeepEqual(observed.Classification, []string{"unresolved"}) {
		t.Fatalf("the evidence claims more than an observed Relationship: %+v", observed)
	}
	if bytes.Contains(evidence, []byte("SENTINEL")) {
		t.Fatalf("the evidence holds a Source value: %s", evidence)
	}

	root := scratchWorkspace(t)
	if relations := orderLineRelations(t, root); len(relations) != 0 {
		t.Fatalf("the Workspace already has relations: %v", relations)
	}
	acceptWithXeadEvidence(t, root, addRelationCandidate(revisionOfDir(t, root)), evidence)
	want := []semantic.Relation{{ID: "sales.order_line.order", Symbol: "order", Target: "sales.order", Cardinality: "one"}}
	if got := orderLineRelations(t, root); !reflect.DeepEqual(got, want) {
		t.Fatalf("relations read again = %+v, want %+v", got, want)
	}
}

// The review a person reads before accepting says that the observed relationship
// states a condition (#9461), and does not repeat the text of the condition.
func TestReviewShowsThatAnObservedXeadRelationshipIsConditional(t *testing.T) {
	const limits = " authorityLimits="
	for attributes, want := range map[string]string{
		`ExistWhen1="" ExistWhen2=""`:                   limits + "synthetic-example-only",
		`ExistWhen1="" ExistWhen2="CONDITION-SENTINEL"`: limits + "conditional-prose-is-not-executable-constraint,synthetic-example-only",
	} {
		observe := xeadNodeObserver(t, `<System FormatVersion="1.2"><Relationship ID="R" `+attributes+`/></System>`)
		evidence, reason, err := observe("2")
		if err != nil {
			t.Fatalf("observe: %v stderr=%s", err, reason)
		}
		root := scratchWorkspace(t)
		grounded, err := attachRMTTranscriptionEvidence(mustJSON(t, addRelationCandidate(revisionOfDir(t, root))), evidence)
		if err != nil {
			t.Fatal(err)
		}
		candidatePath := filepath.Join(t.TempDir(), "candidate.json")
		writeFile(t, candidatePath, string(mustJSON(t, grounded)))
		code, review, stderr := cliRun(t, "review", "-workspace", root, "-candidate", candidatePath)
		if code != 0 {
			t.Fatalf("review: code=%d stderr=%s", code, stderr)
		}
		if !strings.Contains(review, want+"\n") || strings.Contains(review, "SENTINEL") {
			t.Fatalf("%s: the review must show %q and no Source value:\n%s", attributes, want, review)
		}
	}
}

// xeadNodeObserver returns the evidence of one node of the design Source, made
// by the command. The design Source must be unchanged when the test ends.
func xeadNodeObserver(t *testing.T, design string) func(node string) ([]byte, string, error) {
	t.Helper()
	designPath := filepath.Join(t.TempDir(), "design.xead")
	writeFile(t, designPath, design)
	t.Cleanup(func() {
		after, err := os.ReadFile(designPath)
		if err != nil || string(after) != design {
			t.Errorf("the design Source changed: %v", err)
		}
	})
	contractPath := filepath.Join(repositoryRoot(t), "reference", "xead-source-transcription-contract.synthetic.json")
	return func(node string) ([]byte, string, error) {
		cmd := exec.Command("go", "run", "./tools/reference-xead-source-adapter",
			"-format", "xead", "-input", designPath, "-contract", contractPath, "-candidate-evidence-node", node)
		cmd.Dir = repositoryRoot(t)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		return out, stderr.String(), err
	}
}

// acceptWithXeadEvidence attaches the evidence and accepts the change through
// the commands. A review nobody saw and a second acceptance are refused, and
// the decision leads back to the observed node.
func acceptWithXeadEvidence(t *testing.T, root string, change Candidate, evidence []byte) {
	t.Helper()
	observed, err := rmtevidence.Decode(evidence)
	if err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	evidencePath := filepath.Join(temp, "evidence.json")
	writeFile(t, evidencePath, string(evidence))
	candidatePath := filepath.Join(temp, "candidate.json")
	writeFile(t, candidatePath, string(mustJSON(t, change)))
	code, grounded, stderr := cliRun(t, "attach-rmt-transcription", "-candidate", candidatePath, "-rmt-transcription", evidencePath)
	if code != 0 {
		t.Fatalf("attach: code=%d stderr=%s", code, stderr)
	}
	writeFile(t, candidatePath, grounded)

	before := treeDigest(t, root)
	review := reviewFingerprintViaCLI(t, root, candidatePath)
	accept := func(fingerprint string) (int, string, string) {
		return cliRun(t, "accept", "-workspace", root, "-candidate", candidatePath, "-expected-review-fingerprint", fingerprint)
	}
	if code, _, _ := accept("sha256:" + strings.Repeat("0", 64)); code == 0 {
		t.Fatal("a review nobody saw was accepted")
	}
	assertTreeUnchanged(t, before, treeDigest(t, root))

	code, decision, stderr := accept(review)
	if code != 0 {
		t.Fatalf("accept: code=%d stderr=%s", code, stderr)
	}
	var record map[string]any
	if err := json.Unmarshal([]byte(decision), &record); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(decision, observed.SourceArtifactDigest) || !strings.Contains(decision, observed.SourceToken) {
		t.Fatal("the decision does not lead back to the observed design Source")
	}
	if code, _, _ := accept(review); code == 0 {
		t.Fatal("the same review was accepted twice")
	}
}

func orderLineCandidateKeys(t *testing.T, root string) map[string][]string {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string][]string{}
	for _, namespace := range loaded.World.Semantics {
		for _, data := range namespace.Data {
			if data.ID == "sales.order_line" {
				for _, key := range data.CandidateKeys {
					for _, attribute := range key.Attributes {
						keys[string(key.ID)] = append(keys[string(key.ID)], string(attribute))
					}
				}
			}
		}
	}
	return keys
}

func orderLineRelations(t *testing.T, root string) []semantic.Relation {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, namespace := range loaded.World.Semantics {
		for _, data := range namespace.Data {
			if data.ID == "sales.order_line" {
				return data.Relations
			}
		}
	}
	t.Fatal("sales.order_line is not in the Workspace")
	return nil
}
