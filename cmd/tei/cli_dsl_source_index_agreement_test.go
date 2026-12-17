package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	dsl "tei/reference/tei-dsl-surface"
)

// The comprehension surface cites the product's canonical Source Index. The
// canonical observation path for the same subjects is `tei source-index`. These
// tests run both binaries as separate processes and require that they answer
// the same thing for the same subject, because "not a second meaning source" is
// a claim about what a reviewer sees on two paths, not about one in-process
// read. A difference means the citation side is wrong, never the observation
// path: the observation path is the product's.

// TestExplainCitationAgreesWithTheSourceIndexCommand is the end-to-end proof
// that the comprehension surface is not a second meaning source: for every
// subject the packet cites, `tei source-index` — the product's canonical
// observation path, run as a separate process — answers the same artifact, the
// same byte range and the same role.
//
// The packet and the canonical answer both come from the public CLI, so this
// also checks the explanation's command dispatch and JSON encoding.
func TestExplainCitationAgreesWithTheSourceIndexCommand(t *testing.T) {
	root := referenceWorkspaceRoot(t)
	command := exec.Command(sharedCLIBinary(t), "dsl", "-workspace", root, "-namespace", "sales", "-explain", "-json")
	var stderr bytes.Buffer
	command.Stderr = &stderr
	raw, err := command.Output()
	if err != nil {
		t.Fatalf("dsl -explain: %v\n%s", err, stderr.String())
	}
	var packet dsl.Explanation
	if err := json.Unmarshal(raw, &packet); err != nil {
		t.Fatalf("decode dsl -explain: %v\n%s", err, raw)
	}
	if packet.Citations != "source-index" {
		t.Fatalf("citations=%q want source-index", packet.Citations)
	}
	cited := 0
	for _, rule := range packet.Rules {
		citation := rule.Citation
		if !citation.Found {
			t.Errorf("rule %s is not cited", rule.ID)
			continue
		}
		cited++
		compareCitationWithCanonicalPath(t, citation)
	}
	for _, declaration := range packet.Declarations {
		citation := declaration.Citation
		if !citation.Found {
			continue
		}
		cited++
		compareCitationWithCanonicalPath(t, citation)
	}
	if cited < 5 {
		t.Fatalf("only %d citations were compared; the packet is too small to prove agreement", cited)
	}
}

// TestExplainAnUnindexedSubjectIsReportedAbsent is the other half: a subject the
// canonical path does not carry must not acquire a position from the packet.
// The expected answer is taken from the canonical path, not from the surface.
func TestExplainAnUnindexedSubjectIsReportedAbsent(t *testing.T) {
	const kind = "semantic-validation"
	const id = "sales.no_such_rule"
	if references := querySourceIndex(t, kind, id); len(references) != 0 {
		t.Fatalf("the canonical path carries references for a subject that does not exist: %v", references)
	}
	root := referenceWorkspaceRoot(t)
	ws, err := dsl.LoadWorkspace(root, "sales")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	citation := dsl.SourceIndexCite(ws.SourceIndex, kind, id)
	if citation.Found {
		t.Fatalf("the citation acquired a position for a subject the index does not carry: %+v", citation)
	}
	if citation.ArtifactPath != "" || citation.Range != nil {
		t.Fatalf("an absent citation carries a position: %+v", citation)
	}
}

// TestExplainAnOperatorIsObservableOnTheCanonicalPath pins the integration this
// surface exposed: an operator contract is indexed (the comprehension surface
// cites it) while `tei source-index` used to refuse `semantic-operator`
// outright, so a designer could read the index and then be told the subject kind
// is unsupported. The kind is now resolved on the canonical path, and the
// citation agrees with what it answers.
func TestExplainAnOperatorIsObservableOnTheCanonicalPath(t *testing.T) {
	root := referenceWorkspaceRoot(t)
	ws, err := dsl.LoadWorkspace(root, "sales")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	const id = "sales.code_at_most_length"
	citation := dsl.SourceIndexCite(ws.SourceIndex, "semantic-operator", id)
	if !citation.Found {
		t.Fatal("the operator is not cited")
	}
	compareCitationWithCanonicalPath(t, citation)
}

// compareCitationWithCanonicalPath requires the canonical path to carry the
// subject the packet cites and to answer the same range and role. The packet's
// citation is derived, so the canonical answer is the expected value.
func compareCitationWithCanonicalPath(t *testing.T, citation dsl.SourceCitation) {
	t.Helper()
	references := querySourceIndex(t, citation.SubjectKind, citation.SubjectID)
	// A usage count is not a position: the canonical path carries usages in
	// addition to the definition, so the definition is the one compared.
	var definition *canonicalReference
	usages := 0
	for i := range references {
		if references[i].Role == "definition" && definition == nil {
			definition = &references[i]
			continue
		}
		if references[i].Role == "usage" {
			usages++
		}
	}
	if definition == nil {
		t.Fatalf("%s:%s: the canonical Source Index carries no definition, so the citation is wrong",
			citation.SubjectKind, citation.SubjectID)
	}
	if definition.ArtifactPath != citation.ArtifactPath {
		t.Errorf("%s:%s: artifact %q cited, canonical path says %q",
			citation.SubjectKind, citation.SubjectID, citation.ArtifactPath, definition.ArtifactPath)
	}
	want := citation.Range
	if want == nil {
		t.Fatalf("%s:%s: citation has no range", citation.SubjectKind, citation.SubjectID)
	}
	if want.Start.Offset != definition.Range.Start.Offset ||
		want.Start.Line != definition.Range.Start.Line ||
		want.Start.Column != definition.Range.Start.Column ||
		want.End.Offset != definition.Range.End.Offset ||
		want.End.Line != definition.Range.End.Line ||
		want.End.Column != definition.Range.End.Column {
		t.Errorf("%s:%s: range cited %d:%d-%d:%d, canonical path says %d:%d-%d:%d",
			citation.SubjectKind, citation.SubjectID,
			want.Start.Line, want.Start.Column, want.End.Line, want.End.Column,
			definition.Range.Start.Line, definition.Range.Start.Column,
			definition.Range.End.Line, definition.Range.End.Column)
	}
	if definition.Role != citation.Role {
		t.Errorf("%s:%s: role %q cited, canonical path says %q",
			citation.SubjectKind, citation.SubjectID, citation.Role, definition.Role)
	}
	// The usage count is compared too: a reviewer is told the blast radius by
	// the citation, and a count that disagrees with the index would understate
	// or overstate it.
	if citation.UsageCount != usages {
		t.Errorf("%s:%s: usage count %d cited, canonical path carries %d",
			citation.SubjectKind, citation.SubjectID, citation.UsageCount, usages)
	}
}

// canonicalReference is one reference as `tei source-index` answers it.
type canonicalReference struct {
	Subject struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	} `json:"subject"`
	ArtifactPath string `json:"artifactPath"`
	Range        struct {
		Start struct {
			Offset int `json:"offset"`
			Line   int `json:"line"`
			Column int `json:"column"`
		} `json:"start"`
		End struct {
			Offset int `json:"offset"`
			Line   int `json:"line"`
			Column int `json:"column"`
		} `json:"end"`
	} `json:"range"`
	Role string `json:"role"`
}

// querySourceIndex asks the canonical observation path for one subject. A
// subject the Workspace does not declare is answered as a failure exit, which is
// the canonical path saying "no such subject"; the returned references are then
// empty, which is what the comparison needs.
func querySourceIndex(t *testing.T, kind, id string) []canonicalReference {
	t.Helper()
	root := referenceWorkspaceRoot(t)
	raw := runTEIBinaryAllowingFailure(t, "source-index", "-workspace", root, "-subject-kind", kind, "-subject-id", id)
	var answer struct {
		SchemaVersion string `json:"schemaVersion"`
		OK            bool   `json:"ok"`
		Result        struct {
			References []canonicalReference `json:"references"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		t.Fatalf("decode source-index: %v\n%s", err, raw)
	}
	return answer.Result.References
}

// runTEIBinaryAllowingFailure runs one command through the real binary and
// returns whatever it wrote on stdout, so a caller can inspect an answer the
// command chose to refuse.
func runTEIBinaryAllowingFailure(t *testing.T, args ...string) []byte {
	t.Helper()
	binary := sharedCLIBinary(t)
	command := exec.Command(binary, args...)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	_ = command.Run()
	return stdout.Bytes()
}

func referenceWorkspaceRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is not present: %v", err)
	}
	return root
}
