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
	design := []byte(`<System FormatVersion="1.2"><Table ID="T2" Name="Item"><TableField ID="F3" Name="Fingerprint" Nullable="F"/></Table></System>`)
	designPath := filepath.Join(temp, "second.xead")
	writeFile(t, designPath, string(design))

	contractPath := filepath.Join(repositoryRoot(t), "reference", "xead-source-transcription-contract.synthetic.json")
	observe := func(contract string) ([]byte, error) {
		// Nodes in document order: 1 System, 2 Table, 3 TableField.
		cmd := exec.Command("go", "run", "./tools/reference-xead-source-adapter",
			"-format", "xead", "-input", designPath, "-contract", contract, "-candidate-evidence-node", "3")
		cmd.Dir = repositoryRoot(t)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Logf("adapter: %s", stderr.String())
		}
		return out, err
	}

	// Recorded limit: the published sample contract maps TableField without an
	// extension, so it cannot give evidence for one field.
	if out, err := observe(contractPath); err == nil {
		t.Fatalf("the sample contract now gives field evidence; drop the local contract below: %s", out)
	}
	sample, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	extended := strings.Replace(string(sample), `"TableField": {`,
		`"TableField": {"extension": "reference.xead.relational-semantics",`, 1)
	localContract := filepath.Join(temp, "contract.json")
	writeFile(t, localContract, extended)
	evidence, err := observe(localContract)
	if err != nil {
		t.Fatal(err)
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
