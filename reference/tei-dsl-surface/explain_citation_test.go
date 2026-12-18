package dslsurface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

// TestLowerSourceRetainsDistinctFilePositions checks the file-aware API's source
// references without combining forms from separate Reader invocations. A single
// ExplainForms call does not retain per-file identity for combined forms.
func TestLowerSourceRetainsDistinctFilePositions(t *testing.T) {
	const source = "namespace sales\n\ndata record\n  attribute qty std.decimal\n\nrule sales.record.qty_positive\n  sales.record.qty is positive\n"
	first, err := LowerSource("sales-a.dsl", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	second, err := LowerSource("sales-b.dsl", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		wantFile string
		ws       *Workspace
	}{{"sales-a.dsl", first}, {"sales-b.dsl", second}} {
		foundData := false
		for _, role := range tc.ws.Roles {
			if role.Subject == "sales.record" && role.Role == RoleData {
				foundData = true
				if role.Source.File != tc.wantFile || role.Source.Line != 3 || role.Source.Col != 1 {
					t.Errorf("data source=%+v want file=%q at 3:1", role.Source, tc.wantFile)
				}
			}
		}
		var ruleFound bool
		for _, rule := range tc.ws.Rules {
			if rule.Rule.ID == "sales.record.qty_positive" {
				ruleFound = true
				if rule.Source.File != tc.wantFile || rule.Source.Line != 6 || rule.Source.Col != 1 {
					t.Errorf("rule source=%+v want file=%q at 6:1", rule.Source, tc.wantFile)
				}
			}
		}
		if !foundData || !ruleFound {
			t.Errorf("%s missing expected source records: data=%v rule=%v", tc.wantFile, foundData, ruleFound)
		}
		packet := ExplainWorkspace(tc.ws)
		var explained *ExplainedDeclaration
		for i := range packet.Declarations {
			if packet.Declarations[i].Subject == "sales.record" && packet.Declarations[i].Role == RoleData {
				explained = &packet.Declarations[i]
				break
			}
		}
		if explained == nil || explained.Citation.Found || explained.Line != 3 || explained.Col != 1 {
			t.Errorf("non-indexed explanation should keep reader position without implying an index citation: %+v", explained)
		}
		if explained == nil || explained.File != tc.wantFile || explained.Citation.Found {
			t.Errorf("non-indexed explanation should expose file path separately from an index citation: %+v", explained)
		}
		var matchingRule *ExplainedRule
		for i := range packet.Rules {
			if packet.Rules[i].ID == "sales.record.qty_positive" {
				matchingRule = &packet.Rules[i]
				break
			}
		}
		if matchingRule == nil || matchingRule.File != tc.wantFile || matchingRule.Line != 6 || matchingRule.Col != 1 {
			t.Errorf("rule explanation=%+v want file=%q at 6:1", matchingRule, tc.wantFile)
		}
	}
}

// writeCitationWorkspace builds a real product Workspace whose source files
// the product loader reads. The DSL surface loads it through workspace.Load, so
// the citation test exercises the same path the CLI takes.
func writeCitationWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: citation_test\nformatVersion: 1\nsources:\n  - semantic\n",
		"semantic/sales/order.tei": `namespace sales

data OrderLine {
    attribute quantity type std.decimal
}
`,
		"semantic/sales/validation.tei": `namespace sales

validation sales.order_line.quantity_positive positive {
    attribute sales.order_line.quantity
}
`,
		"semantic/std/types.tei": "namespace std\n",
	}
	for relative, content := range files {
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestExplainWorkspaceCitesTheCanonicalIndex is the anti-second-source test:
// a loaded Workspace's rule must be cited from the product's canonical Source
// Index, byte range and role and artifact fingerprint included. The expected
// values are written out here, not read from the implementation.
func TestExplainWorkspaceCitesTheCanonicalIndex(t *testing.T) {
	root := writeCitationWorkspace(t)
	ws, err := LoadWorkspace(root, "sales")
	if err != nil {
		t.Fatal(err)
	}
	if ws.SourceIndex == nil {
		t.Fatal("LoadWorkspace attached no Source Index; the explanation would fall back to its own positions")
	}
	packet := ExplainWorkspace(ws)
	if packet.Citations != "source-index" {
		t.Fatalf("citations=%q want source-index", packet.Citations)
	}
	if len(packet.Rules) != 1 {
		t.Fatalf("rules=%d want 1", len(packet.Rules))
	}
	citation := packet.Rules[0].Citation
	if !citation.Found {
		t.Fatal("the rule citation is absent; the index carried no semantic-validation for it")
	}
	if citation.SubjectKind != "semantic-validation" || citation.SubjectID != "sales.order_line.quantity_positive" {
		t.Fatalf("subject=%s:%s", citation.SubjectKind, citation.SubjectID)
	}
	if citation.ArtifactPath != "semantic/sales/validation.tei" {
		t.Fatalf("artifact=%q", citation.ArtifactPath)
	}
	if citation.Role != "definition" {
		t.Fatalf("role=%q", citation.Role)
	}
	if !strings.HasPrefix(citation.ArtifactFingerprint, "sha256:") {
		t.Fatalf("fingerprint=%q", citation.ArtifactFingerprint)
	}
	// The cited range must be the identifier token's byte range, which is what
	// the canonical index records. A point range means the citation degraded.
	if citation.Range == nil || citation.Range.Start.Offset == citation.Range.End.Offset {
		t.Fatalf("range=%v", citation.Range)
	}
	// The surface's own line/col must stay zero on this path: a position the
	// surface does not own must not be printed as if it had one.
	if packet.Rules[0].Line != 0 || packet.Rules[0].Col != 0 {
		t.Fatalf("surface position=%d:%d, want 0:0 on a source-index citation", packet.Rules[0].Line, packet.Rules[0].Col)
	}
	for _, declaration := range packet.Declarations {
		if declaration.Role == RoleRule && declaration.Subject == "sales.order_line.quantity_positive" && declaration.PositionSource != "source-index" {
			t.Fatalf("rule position source=%q, want source-index", declaration.PositionSource)
		}
	}
	if !strings.Contains(packet.Markdown(), "semantic/sales/validation.tei") {
		t.Fatal("the packet does not show the canonical artifact")
	}
}

// TestExplainWorkspaceSeparatesExampleMarkFromCanonicalDataCitation checks that
// a loader-owned example mark remains navigable while Citation stays anchored
// to the canonical Data declaration rather than the table mark.
func TestExplainWorkspaceSeparatesExampleMarkFromCanonicalDataCitation(t *testing.T) {
	root := writeCitationWorkspace(t)
	manifest := filepath.Join(root, "tei.workspace.yaml")
	manifestData, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	manifestText := strings.Replace(string(manifestData), "sources:\n  - semantic\n", "sources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n", 1)
	if err := os.WriteFile(manifest, []byte(manifestText), 0o600); err != nil {
		t.Fatal(err)
	}
	examplePath := filepath.Join(root, "semantic", "sales", "order.tei.md")
	exampleSource := "<!-- tei: example of sales.order_line -->\n| quantity | sales.order_line.quantity_positive |\n| --- | --- |\n| 3 | satisfied |\n"
	if err := os.WriteFile(examplePath, []byte(exampleSource), 0o600); err != nil {
		t.Fatal(err)
	}
	ws, err := LoadWorkspace(root, "sales")
	if err != nil {
		t.Fatal(err)
	}
	packet := ExplainWorkspace(ws)
	var declaration *ExplainedDeclaration
	for i := range packet.Declarations {
		if packet.Declarations[i].Subject == "sales.order_line" && packet.Declarations[i].Role == RoleExample {
			declaration = &packet.Declarations[i]
			break
		}
	}
	if declaration == nil {
		t.Fatalf("example declaration missing from packet: %+v", packet.Declarations)
	}
	if declaration.File != "semantic/sales/order.tei.md" || declaration.Line != 1 || declaration.Col != 1 || declaration.PositionSource != "product-loader" {
		t.Fatalf("example mark position=%+v", declaration)
	}
	if !declaration.Citation.Found || declaration.Citation.SubjectKind != "semantic-data" || declaration.Citation.SubjectID != "sales.order_line" {
		t.Fatalf("example role should retain its canonical Data citation: %+v", declaration.Citation)
	}
	if declaration.Citation.ArtifactPath != "semantic/sales/order.tei" || declaration.Citation.Range == nil || declaration.PositionSource != "product-loader" {
		t.Fatalf("table mark was confused with the Data declaration citation: %+v positionSource=%s", declaration.Citation, declaration.PositionSource)
	}
}

func TestExplainWorkspaceCitesDataSubjectsAndUsages(t *testing.T) {
	root := writeCitationWorkspace(t)
	ws, err := LoadWorkspace(root, "sales")
	if err != nil {
		t.Fatal(err)
	}
	packet := ExplainWorkspace(ws)
	var data *ExplainedDeclaration
	for i := range packet.Declarations {
		if packet.Declarations[i].Subject == "sales.order_line" && packet.Declarations[i].Role == RoleData {
			data = &packet.Declarations[i]
			break
		}
	}
	if data == nil {
		t.Fatalf("no data declaration among %d", len(packet.Declarations))
	}
	if data.Citation.SubjectKind != "semantic-data" || !data.Citation.Found || data.PositionSource != "source-index" {
		t.Fatalf("data citation or position source=%+v positionSource=%q", data.Citation, data.PositionSource)
	}
	if data.Citation.ArtifactPath != "semantic/sales/order.tei" {
		t.Fatalf("data artifact=%q", data.Citation.ArtifactPath)
	}
	// The attribute the validation reads is the subject that actually carries a
	// cross-file usage. Reading it directly from the index is the honest check:
	// it proves the usage mechanism the citation summary depends on, without
	// asserting a usage count the data does not have.
	attribute := sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.quantity"}
	usages := 0
	for _, reference := range ws.SourceIndex.ReferencesFor(attribute) {
		if reference.Role == sourceindex.RoleUsage {
			usages++
		}
	}
	if usages == 0 {
		t.Fatal("the attribute read by a validation in another file carries no usage; the index recorded none")
	}
	citation := SourceIndexCite(ws.SourceIndex, "semantic-attribute", "sales.order_line.quantity")
	if citation.UsageCount != usages {
		t.Fatalf("citation usage count=%d want %d", citation.UsageCount, usages)
	}
	if !strings.Contains(citationSummary(citation), "use(s)") {
		t.Fatalf("citation summary does not name the usage count: %q", citationSummary(citation))
	}
}

// TestExplainSourceKeepsReaderPositionsOnTheReaderPath is the other half of
// the contract: when the surface reads the source itself, its line/col IS the
// authored position and no citation is invented. The source declares its
// operator so the lowering accepts it and the packet carries the rule.
func TestExplainSourceKeepsReaderPositionsOnTheReaderPath(t *testing.T) {
	source := "namespace demo\n" +
		"\n" +
		"data D\n" +
		"  attribute a std.decimal\n" +
		"\n" +
		"operator demo.at_most\n" +
		"  takes value: number\n" +
		"  takes limit: number\n" +
		"\n" +
		"implement demo.at_most use tei.number.at-most\n" +
		"\n" +
		"rule demo.d.r\n" +
		"  demo.d.a is demo.at_most limit: 8\n"
	packet := ExplainSource([]byte(source))
	if packet.Citations != "reader" {
		t.Fatalf("citations=%q want reader (diagnostics=%v)", packet.Citations, packet.Diagnostics)
	}
	if len(packet.Rules) != 1 || packet.Rules[0].Line <= 0 {
		t.Fatalf("rules=%v diagnostics=%v", packet.Rules, packet.Diagnostics)
	}
	if packet.Rules[0].Citation.Found {
		t.Fatal("a reader path claims a Source Index citation it does not have")
	}
}

// TestVerifyProvenanceReportsStaleContent is the guard that keeps the packet
// from outliving its source: a changed artifact is reported, not silently
// shown as if the citation still held.
func TestVerifyProvenanceReportsStaleContent(t *testing.T) {
	root := writeCitationWorkspace(t)
	ws, err := LoadWorkspace(root, "sales")
	if err != nil {
		t.Fatal(err)
	}
	packet := ExplainWorkspace(ws)
	// Against the bytes the index recorded, the citation is current.
	if findings := packet.VerifyProvenance(func(path string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	}); len(findings) != 0 {
		t.Fatalf("fresh provenance reported findings: %+v", findings)
	}
	// After the file changes, the citation is stale and says which side moved.
	validationPath := filepath.Join(root, "semantic", "sales", "validation.tei")
	current, err := os.ReadFile(validationPath)
	if err != nil {
		t.Fatal(err)
	}
	changed := string(current) + "\n// an edit the packet did not see\n"
	if err := os.WriteFile(validationPath, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	findings := packet.VerifyProvenance(func(path string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	})
	if len(findings) != 1 {
		t.Fatalf("stale provenance findings=%+v, want one", findings)
	}
	if findings[0].Code != "STALE_FINGERPRINT" {
		t.Fatalf("code=%q want STALE_FINGERPRINT", findings[0].Code)
	}
	if findings[0].SubjectID != "sales.order_line.quantity_positive" {
		t.Fatalf("stale subject=%q", findings[0].SubjectID)
	}
}

func TestVerifyProvenanceDoesNotSkipDistinctCitationsForSameSubject(t *testing.T) {
	bytes := []byte("abc\n")
	good := SourceCitation{Found: true, SubjectKind: "semantic-validation", SubjectID: "demo.item.rule", ArtifactPath: "rule.tei", ArtifactFingerprint: sourceindex.Fingerprint(bytes)}
	stale := good
	stale.ArtifactFingerprint = sourceindex.Fingerprint([]byte("old\n"))
	e := Explanation{
		Rules:        []ExplainedRule{{Citation: good}},
		Declarations: []ExplainedDeclaration{{Citation: stale}, {Citation: stale}},
	}
	findings := e.VerifyProvenance(func(string) ([]byte, error) { return bytes, nil })
	if len(findings) != 1 || findings[0].Code != "STALE_FINGERPRINT" || findings[0].SubjectID != good.SubjectID {
		t.Fatalf("expected one finding for the distinct stale citation, got %+v", findings)
	}
}

// TestVerifyProvenanceReportsAnUnreadableArtifact keeps a deleted file from
// silently validating: the finding names the artifact, not a guessed range.
func TestVerifyProvenanceReportsAnUnreadableArtifact(t *testing.T) {
	root := writeCitationWorkspace(t)
	ws, err := LoadWorkspace(root, "sales")
	if err != nil {
		t.Fatal(err)
	}
	findings := ExplainWorkspace(ws).VerifyProvenance(func(string) ([]byte, error) {
		return nil, os.ErrNotExist
	})
	if len(findings) == 0 {
		t.Fatal("an unreadable artifact produced no finding")
	}
	for _, finding := range findings {
		if finding.Code != "UNREADABLE_ARTIFACT" {
			t.Fatalf("code=%q want UNREADABLE_ARTIFACT", finding.Code)
		}
	}
}

// TestSourceIndexCiteIsAbsentForAnUnknownSubject records the boundary that
// keeps the explanation a citation and not a second index: a subject the
// canonical index does not carry is cited absent, never approximated.
func TestSourceIndexCiteIsAbsentForAnUnknownSubject(t *testing.T) {
	root := writeCitationWorkspace(t)
	ws, err := LoadWorkspace(root, "sales")
	if err != nil {
		t.Fatal(err)
	}
	citation := SourceIndexCite(ws.SourceIndex, "semantic-validation", "sales.no_such_rule")
	if citation.Found {
		t.Fatal("an unknown subject was cited as found")
	}
	if citation.ArtifactPath != "" || citation.Range != nil {
		t.Fatalf("an absent citation carries a position: %+v", citation)
	}
	if !strings.Contains(citation.String(), "not indexed") {
		t.Fatalf("citation.String()=%q", citation.String())
	}
	if !strings.Contains(citationSummary(citation), "not indexed") {
		t.Fatalf("citationSummary=%q", citationSummary(citation))
	}
}

// TestSourceIndexCiteWithoutAnIndexIsAbsent covers the reader path's nil
// index: no index, no citation, and no invented position.
func TestSourceIndexCiteWithoutAnIndexIsAbsent(t *testing.T) {
	citation := SourceIndexCite(nil, "semantic-validation", "demo.d.r")
	if citation.Found || citation.Range != nil {
		t.Fatalf("citation without an index=%+v", citation)
	}
}

// TestExplainShowsOperatorImplementationsFromTheWorkspace pins the operator
// half of the packet: a declared operator is listed with the implementation the
// Workspace selected for it, so a reviewer reads contract and implementation
// together. The expected values are written out, not read from the surface.
func TestExplainShowsOperatorImplementationsFromTheWorkspace(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	ws, err := LoadWorkspace(root, "sales")
	if err != nil {
		t.Skipf("the reference Workspace is not loadable in this environment: %v", err)
	}
	packet := ExplainWorkspace(ws)
	operators := map[string]ExplainedDeclaration{}
	for _, declaration := range packet.Declarations {
		if declaration.Role == RoleOperator {
			operators[declaration.Subject] = declaration
		}
	}
	if len(operators) == 0 {
		t.Fatal("the packet lists no operator declaration for a Workspace that declares operators")
	}
	code, ok := operators["sales.code_at_most_length"]
	if !ok {
		t.Fatalf("sales.code_at_most_length is not among the declared operators")
	}
	if code.Implementation != "tei.text.at-most-length" {
		t.Fatalf("implementation=%q want tei.text.at-most-length", code.Implementation)
	}
	if !code.Citation.Found || code.Citation.ArtifactPath != "semantic/sales/predicates.tei.md" {
		t.Fatalf("operator citation=%+v", code.Citation)
	}
	// An operator with no selection says so rather than showing a blank that
	// could be read as "nothing is declared".
	for _, declaration := range operators {
		if declaration.Implementation == "" && !strings.Contains(declarationImplementationText(declaration), "(not selected)") {
			t.Fatalf("an operator with no selection renders as %q", declarationImplementationText(declaration))
		}
	}
	markdown := packet.Markdown()
	if !strings.Contains(markdown, "`tei.text.at-most-length`") {
		t.Fatal("the packet does not show the operator implementation")
	}
}

// TestCitationAgreesWithTheCanonicalIndexCommand is the cross-check against
// the product's own observation path: what the packet cites for a subject must
// be what `tei source-index` answers for the same subject. The comparison is
// done against the index the package itself builds, so the test does not
// spawn a process; the CLI agreement is asserted in the evidence record.
func TestCitationAgreesWithTheCanonicalIndex(t *testing.T) {
	root := writeCitationWorkspace(t)
	ws, err := LoadWorkspace(root, "sales")
	if err != nil {
		t.Fatal(err)
	}
	// The canonical answer for the same subject, read from the index directly.
	subject := sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order_line.quantity_positive"}
	refs := ws.SourceIndex.ReferencesFor(subject)
	if len(refs) != 1 {
		t.Fatalf("canonical references=%d", len(refs))
	}
	citation := SourceIndexCite(ws.SourceIndex, "semantic-validation", "sales.order_line.quantity_positive")
	if !citation.Found {
		t.Fatal("the citation disagrees with the index that carries the subject")
	}
	if citation.ArtifactPath != refs[0].ArtifactPath || citation.Role != string(refs[0].Role) {
		t.Fatalf("citation=%+v canonical=%+v", citation, refs[0])
	}
	if citation.Range == nil || citation.Range.Start != refs[0].Range.Start || citation.Range.End != refs[0].Range.End {
		t.Fatalf("cited range=%v canonical=%v", citation.Range, refs[0].Range)
	}
}
