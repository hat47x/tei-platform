package sharedacceptance

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/tools/internal/rmtevidence"
)

// One change, from an observed X-TEA item to an accepted and re-read TEI
// Source, through the existing commands only (#950). A person chooses which
// TEI attribute the item stands for; the observation never decides that.
func TestXeadObservationReachesAnAcceptedRequiredChange(t *testing.T) {
	temp := t.TempDir()
	design := []byte(`<System FormatVersion="1.2"><Table ID="T2" Name="Item"><TableField ID="F3" Name="Fingerprint" Nullable="F"/><TableKey ID="K1"/></Table></System>`)
	designPath := filepath.Join(temp, "second.xead")
	writeFile(t, designPath, string(design))

	contractPath := filepath.Join(repositoryRoot(t), "reference", "xead-source-transcription-contract.synthetic.json")
	observe := func(node string) ([]byte, string, error) {
		cmd := exec.Command("go", "run", "./tools/reference-xead-source-adapter",
			"-format", "xead", "-input", designPath, "-contract", contractPath, "-candidate-evidence-node", node)
		cmd.Dir = repositoryRoot(t)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		return out, stderr.String(), err
	}
	// Nodes in document order: 1 System, 2 Table, 3 TableField, 4 TableKey.
	// The sample contract names no extension for TableKey. A
	// construct without one still gives no evidence instead of a guess.
	// The reason is compared, so a broken environment does not pass as a refusal.
	if out, reason, err := observe("4"); err == nil || !strings.Contains(reason, "Extension") {
		t.Fatalf("a construct without an extension: err=%v stderr=%s out=%s", err, reason, out)
	}
	evidence, reason, err := observe("3")
	if err != nil {
		t.Fatalf("observe: %v stderr=%s", err, reason)
	}
	observed, err := rmtevidence.Decode(evidence)
	if err != nil {
		t.Fatal(err)
	}
	evidencePath := filepath.Join(temp, "evidence.json")
	writeFile(t, evidencePath, string(evidence))

	root, _ := requiredAuthoringWorkspace(t)
	yes := true
	candidatePath := filepath.Join(temp, "candidate.json")
	writeFile(t, candidatePath, string(mustJSON(t, requiredCandidate(revisionOfDir(t, root), &yes))))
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
	if !inspectedRequired(t, root) {
		t.Fatal("the accepted change is not in the Source that was read again")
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
	after, err := os.ReadFile(designPath)
	if err != nil || !bytes.Equal(after, design) {
		t.Fatalf("the design Source changed: %v", err)
	}
}
