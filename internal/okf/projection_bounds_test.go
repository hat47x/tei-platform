package okf

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Like projection_test.go, expectations here are derived by hand from the test's own
// inline documents and OKF v0.2; they are not an independent oracle for the Reader.

// One concept with MaxProjectedCandidates+500 sources plus two subjects gives
// 10500 sources + 2 subjects = 10502 candidates. (Links no longer serve: links to
// one target are one relation.) Within concept "a" the kinds sort
// "tei-semantic-subject-candidate" < "tei-source-reference-candidate", so a's
// subject and the first 9999 sources are kept and 501 sources + b's subject = 502
// are not.
func TestProjectCapsCandidatesAndCountsTheRest(t *testing.T) {
	sources := MaxProjectedCandidates + 500
	var yaml strings.Builder
	for i := 0; i < sources; i++ {
		fmt.Fprintf(&yaml, "  - id: s%05d\n    resource: r%05d.md\n", i, i)
	}
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"a.md": "---\ntype: Note\nsources:\n" + yaml.String() + "---\n\nbody\n",
		"b.md": "---\ntype: Note\n---\n\nbody\n",
	})
	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !bundle.Completeness.Complete || len(bundle.Concepts[0].Sources) != sources {
		t.Fatalf("setup: complete=%v sources=%d", bundle.Completeness.Complete, len(bundle.Concepts[0].Sources))
	}
	p := Project(bundle)
	if len(p.Candidates) != MaxProjectedCandidates {
		t.Fatalf("candidates = %d, want the cap %d", len(p.Candidates), MaxProjectedCandidates)
	}
	if p.CandidateSetComplete || !p.Completeness.Complete {
		t.Fatalf("truncated list must not read complete: set=%v read=%v", p.CandidateSetComplete, p.Completeness.Complete)
	}
	if !hasLoss(p, "", "candidates not projected (502)") {
		t.Fatalf("missing exact cap loss: %v", lossesOf(p, ""))
	}
	seen := map[string]bool{}
	for _, c := range p.Candidates {
		if seen[c.ProposedID] {
			t.Fatalf("duplicate ProposedID %q", c.ProposedID)
		}
		seen[c.ProposedID] = true
	}
	if !seen["candidate:a"] || !seen["candidate:a#s00000"] || !seen["candidate:a#s09998"] || seen["candidate:a#s09999"] || seen["candidate:b"] {
		t.Fatal("the cap must keep candidates in concept, kind, proposed ID order")
	}
	raw, _ := json.Marshal(p)
	// Bounded: roughly 0.3 KB per candidate, never the ~1 KB-per-candidate repetition of
	// the qualification lists. 10000 candidates must stay under 8 MB.
	if len(raw) > 8<<20 {
		t.Fatalf("projection is %d bytes for the capped set", len(raw))
	}
	if n := strings.Count(string(raw), "TEI semantic namespace and subject ID assignment"); n != 1 {
		t.Fatalf("RequiresReview text appears %d times, want once (hoisted)", n)
	}
	again, _ := json.Marshal(Project(bundle))
	if string(raw) != string(again) {
		t.Fatal("truncation must be deterministic")
	}
}

func TestProjectMissingTypeGetsNoSubjectAndFormatIsCopied(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"typed.md":   "---\ntype: Note\n---\n\nbody\n",
		"untyped.md": "---\ntitle: No type here\n---\n\nbody\n",
	})
	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Format.Conformant {
		t.Fatal("setup: a concept with no type is a format error")
	}
	p := Project(bundle)
	for _, c := range p.Candidates {
		if c.Source.ConceptID == "untyped" {
			t.Fatalf("typeless concept produced candidate %+v", c)
		}
	}
	if len(p.Candidates) != 1 || p.Candidates[0].ProposedID != "candidate:typed" {
		t.Fatalf("candidates = %+v", p.Candidates)
	}
	if !hasLoss(p, "untyped", "no subject candidate") {
		t.Fatalf("losses = %v", lossesOf(p, "untyped"))
	}
	if p.Format.Conformant || p.Format.FormatErrorCount != 1 || p.Format.FormatErrorCodes[CodeTypeMissing] != 1 {
		t.Fatalf("format = %+v", p.Format)
	}
	if !strings.Contains(p.Note, "not F0-conformant") {
		t.Fatalf("note = %q", p.Note)
	}
}

// Sources: ids "s","s","t"(no resource). By hand: two source candidates (the repeated
// id gets "~2"), none for the entry without a resource, whose loss names the entry
// ordinal and no longer says `of ""`.
func TestProjectSourceWithoutResourceAndDuplicateIDs(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"c.md": "---\ntype: Note\nsources:\n  - id: s\n    resource: one.md\n  - id: s\n    resource: two.md\n" +
			"  - id: t\n    title: only a title\n---\n\nbody\n",
	})
	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !hasCode(bundle.Diagnostics, CodeSourceMissingResource) {
		t.Fatal("setup: expected SOURCE_MISSING_RESOURCE")
	}
	p := Project(bundle)
	var ids []string
	for _, c := range p.Candidates {
		if c.Kind == CandidateSourceKind {
			ids = append(ids, c.ProposedID)
			if strings.Contains(c.Basis, `resource ""`) {
				t.Fatalf("basis quotes an empty resource: %q", c.Basis)
			}
		}
	}
	if strings.Join(ids, ",") != "candidate:c#s,candidate:c#s~2" {
		t.Fatalf("source IDs = %v", ids)
	}
	if !hasLoss(p, "c", `source entry 3 (id "t") has no resource`) || !hasLoss(p, "c", `source metadata (title, author, lastModified, usageCount) of source entry 3`) {
		t.Fatalf("losses = %v", lossesOf(p, "c"))
	}
	for _, info := range lossesOf(p, "c") {
		if strings.Contains(info, `of ""`) {
			t.Fatalf("misleading loss text %q", info)
		}
	}
}

func TestProjectComputationBasisStatesOnlyWhatWasDeclared(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"skill.md": "---\ntype: Skill\nruntime: python\n---\n\nbody\n",
		"exec.md":  "---\ntype: Skill\nexecutor:\n  resource: run.md\n---\n\nbody\n",
		"att.md":   "---\ntype: Attested Computation\nattester:\n  resource: a.md\n---\n\nbody\n",
	})
	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	basis := map[string]string{}
	field := map[string]string{}
	for _, c := range Project(bundle).Candidates {
		if c.Kind == CandidateComputation {
			basis[c.Source.ConceptID], field[c.Source.ConceptID] = c.Basis, c.Source.Field
		}
	}
	if b := basis["skill"]; b != `the concept has a runtime field with value "python"` || strings.Contains(b, "Attested") {
		t.Fatalf("skill basis = %q", b)
	}
	if b := basis["exec"]; b != "the concept has an executor field" || strings.Contains(b, "runtime") || field["exec"] != "executor" {
		t.Fatalf("executor-only basis = %q field %q", b, field["exec"])
	}
	if b := basis["att"]; b != `the concept declares type "Attested Computation" and has an attester field` {
		t.Fatalf("attester basis = %q", b)
	}
}

func TestProjectReportsIndexDiagnosticsAndNotEvaluated(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"a.md": "---\ntype: Note\n---\n\nbody\n"})
	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	p := Project(bundle)
	for _, fragment := range []string{"reader observation " + CodeIndexMissing, "questions this read did not evaluate", "read options"} {
		if !hasLoss(p, "", fragment) {
			t.Errorf("missing bundle loss %q: %v", fragment, lossesOf(p, ""))
		}
	}
	if !hasLoss(p, "a", "reader observation "+CodeHistoryNotAssessed) {
		t.Errorf("concept-level observation on a conformant concept must be listed: %v", lossesOf(p, "a"))
	}
}

// Completeness table. The bundle is built here, not read: every field of Bundle,
// Concept and Source is populated, and reflection forces a new field to be given a
// disposition. "projected" fields are checked through candidates/head fields; every
// other field must be named by a Loss fragment.
func completenessBundle() *Bundle {
	diag := func(code, concept string) Diagnostic {
		return Diagnostic{Code: code, Severity: SeverityInfo, Path: concept + ".md", ConceptID: concept, Message: "m"}
	}
	x := Concept{
		ConceptID: "x", Path: "x.md", Digest: "sha256:x",
		Type: "Note", TypeClass: "string", Title: "T", Description: "D",
		Resource: "r.md", ResourceResolution: ResolutionDocumentRelative, ResourceResolved: []string{"r.md"},
		Tags:   []string{"t1"},
		Status: "draft", StatusAbsent: true,
		StaleAfter: "2020-01-01T00:00:00Z", Stale: "stale",
		Generated:      &Generation{By: "g", At: "2020-01-01T00:00:00Z"},
		Verified:       []Verification{{By: "human:v", At: "2020-01-01T00:00:00Z"}},
		TrustTierLabel: "human-reviewed",
		Runtime:        "python",
		Parameters:     []Parameter{{Name: "p"}},
		Computation:    &PathRef{Resource: "c.md"},
		Executor:       &ExecutorDecl{Resource: "e.md"},
		Attester:       &PathRef{Resource: "a.md"},

		HasComputationSection: true, FencedLanguageCount: 2,
		Sources: []Source{{
			ID: "s", Resource: "res.md", ResourceKind: "path", Title: "st", Author: "sa", LastModified: "sl", UsageCount: "1",
			Resolution: ResolutionDocumentRelative, Resolved: []string{"res.md"},
		}},
		UnknownKeys: []string{"x-k"},
		Links: []bodyLink{
			{Text: "y", Target: "y.md", Line: 3, ref: ResolvedRef{Resolution: ResolutionDocumentRelative, Resolved: []string{"y.md"}}},
			{Text: "gone", Target: "gone.md", Line: 4},
		},
		Footnotes: []bodyFootnote{{Label: "1", Uses: 1, Defined: true, Line: 5}},

		FormatConformant: false,
		Diagnostics:      []Diagnostic{diag(CodeStatusAbsent, "x")},
	}
	y := Concept{ConceptID: "y", Path: "y.md", Digest: "sha256:y", Type: "Note", TypeClass: "string", Status: "stable", Stale: "absent", TrustTierLabel: "unverified", FormatConformant: true}
	return &Bundle{
		OkfVersion: "0.2", Revision: Revision{Algorithm: "sha256", Value: "v", Scope: "complete"},
		Concepts:             []Concept{x, y},
		Indexes:              []Index{{Path: "index.md", IsRoot: true}},
		Logs:                 []Log{{Path: "log.md"}},
		UnresolvedReferences: []ResolvedRef{{}},
		Format:               Format{Conformant: false, FormatErrors: []Diagnostic{{Code: CodeTypeMissing, Severity: SeverityError}}},
		Completeness:         Completeness{Complete: true},
		Diagnostics:          []Diagnostic{{Code: CodeIndexMissing, Severity: SeverityInfo, Message: "m"}},
		NotEvaluated:         NotEvaluated{Items: []string{"q1"}},
		Options:              Options{MaxFileBytes: 1, MaxBundleBytes: 2, MaxConcepts: 3},
	}
}

func TestProjectionAccountsForEveryBundleConceptAndSourceField(t *testing.T) {
	bundle := completenessBundle()
	p := Project(bundle)
	const projected = "projected"
	bundleFields := map[string]string{
		"OkfVersion": projected, "Revision": projected, "Concepts": projected, "Format": projected, "Completeness": projected,
		"Indexes": "index structure", "Logs": "log.md chronology", "UnresolvedReferences": "unresolved references",
		"Diagnostics": "reader observation " + CodeIndexMissing, "NotEvaluated": "did not evaluate", "Options": "read options",
	}
	conceptFields := map[string]string{
		"ConceptID": projected, "Path": projected, "Digest": projected, "Type": projected, "Title": projected,
		"TypeClass": "type classification", "Description": "description, body prose", "Resource": "own resource",
		"ResourceResolution": "(resolution document-relative)", "ResourceResolved": "own resource", "Tags": "tags t1",
		"Status": "lifecycle status draft", "StatusAbsent": "has no status key",
		"StaleAfter": "staleness stale from stale_after 2020", "Stale": "staleness stale",
		"Generated": "generation record by g", "Verified": "verification events (1)", "TrustTierLabel": "trust tier human-reviewed",
		"Runtime": projected, "Parameters": "computation parameters", "Computation": "computation/executor/attester",
		"Executor": "computation/executor/attester", "Attester": "computation/executor/attester",
		"HasComputationSection": "computation-section marker", "FencedLanguageCount": "fenced code (count)",
		"Sources": projected, "UnknownKeys": "unknown frontmatter keys x-k",
		"Links": "body links not projected (1)", "Footnotes": "footnotes (1)",
		"FormatConformant": "format errors", "Diagnostics": "reader observation " + CodeStatusAbsent,
	}
	sourceFields := map[string]string{
		"ID": projected, "Resource": projected, "ResourceKind": "source resource kind and resolution", "Title": "source metadata",
		"Author": "source metadata", "LastModified": "source metadata", "UsageCount": "source metadata",
		"Resolution": "source resource kind and resolution", "Resolved": "source resource kind and resolution",
	}
	check := func(typ reflect.Type, table map[string]string, conceptID string) {
		for i := 0; i < typ.NumField(); i++ {
			name := typ.Field(i).Name
			fragment, ok := table[name]
			if !ok {
				t.Errorf("%s.%s has no disposition: project it or list it in Loss", typ.Name(), name)
				continue
			}
			if fragment != projected && !hasLoss(p, conceptID, fragment) {
				t.Errorf("%s.%s is neither projected nor in Loss (want %q): %v", typ.Name(), name, fragment, lossesOf(p, conceptID))
			}
		}
		for name := range table {
			if _, ok := typ.FieldByName(name); !ok {
				t.Errorf("table names unknown field %s.%s", typ.Name(), name)
			}
		}
	}
	check(reflect.TypeOf(Bundle{}), bundleFields, "")
	check(reflect.TypeOf(Concept{}), conceptFields, "x")
	check(reflect.TypeOf(Source{}), sourceFields, "x")

	// What "projected" means, checked once.
	kinds := map[CandidateKind]int{}
	for _, c := range p.Candidates {
		kinds[c.Kind]++
	}
	if kinds[CandidateSubject] != 2 || kinds[CandidateSourceKind] != 1 || kinds[CandidateComputation] != 1 || kinds[CandidateRelation] != 1 {
		t.Fatalf("candidate kinds = %v", kinds)
	}
	if p.OkfVersion != "0.2" || p.Revision.Value != "v" || !p.Completeness.Complete || p.Format.Conformant || p.Format.FormatErrorCodes[CodeTypeMissing] != 1 {
		t.Fatalf("head = %+v", p)
	}
}

// Every declared diagnostic code, at concept, index and bundle level, must surface in
// the Loss manifest. The codes are read from diagnostics.go's declarations, so a new
// code is covered without editing this test.
func TestEveryDiagnosticCodeSurfacesInLosses(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "diagnostics.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var codeList []string
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok || len(spec.Names) != 1 || !strings.HasPrefix(spec.Names[0].Name, "Code") || len(spec.Values) != 1 {
			return true
		}
		if lit, ok := spec.Values[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			value, _ := strconv.Unquote(lit.Value)
			codeList = append(codeList, value)
		}
		return true
	})
	if len(codeList) < 40 {
		t.Fatalf("found only %d codes in diagnostics.go", len(codeList))
	}
	for _, code := range codeList {
		bundle := completenessBundle()
		bundle.Concepts[0].Diagnostics = []Diagnostic{{Code: code, Severity: SeverityInfo, Path: "x.md", ConceptID: "x", Message: "m"}}
		bundle.Indexes[0].Diagnostics = []Diagnostic{{Code: code, Severity: SeverityInfo, Path: "index.md", Message: "m"}}
		bundle.Diagnostics = []Diagnostic{{Code: code, Severity: SeverityInfo, Message: "m"}}
		p := Project(bundle)
		want := "reader observation " + code
		if !hasLoss(p, "x", want) || !hasLoss(p, "", want) {
			t.Errorf("code %s is silently dropped: concept=%v bundle=%v", code, lossesOf(p, "x"), lossesOf(p, ""))
		}
	}
}
