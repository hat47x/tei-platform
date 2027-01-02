package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"tei/internal/documentdraft"
	"tei/internal/threeelement"
)

// Design §35 states numbers about the corpus: how many Data elements it has, how
// many nodes the diagram projects, the model fingerprint, and how many tests pin
// it. Those numbers drifted three times (#6293, #6319, #6337) because a prose
// count cannot notice when the thing it counts changes. This expectation reads
// the numbers out of the design document and checks them against the fixture and
// the tests, so the document cannot go stale silently.

const (
	designDocPath        = "../../plan/design/THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md"
	corpusSectionHeading = "### 35.1 コーパスの構成"
	testsSectionHeading  = "### 35.2 コーパスが主張し、テストが拒否するもの"
)

func readDesignDoc(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(designDocPath)
	if err != nil {
		t.Fatalf("read design doc: %v", err)
	}
	return string(raw)
}

// designSection returns the text between a heading and the next heading of the
// same level, so a check cannot match a number from another section.
func designSection(t *testing.T, doc, heading string) string {
	t.Helper()
	start := strings.Index(doc, heading)
	if start < 0 {
		t.Fatalf("the design doc has no section %q", heading)
	}
	rest := doc[start+len(heading):]
	if end := strings.Index(rest, "\n### "); end >= 0 {
		return rest[:end]
	}
	return rest
}

// The corpus section's Data count equals the fixture's Data elements.
func TestDesignCorpusDataCountMatchesTheFixture(t *testing.T) {
	section := designSection(t, readDesignDoc(t), corpusSectionHeading)

	match := regexp.MustCompile(`\| Data \| (\d+) \|`).FindStringSubmatch(section)
	if match == nil {
		t.Fatalf("the corpus section does not state a Data count")
	}
	want := len(loadSelfModel(t).DataElements)
	got, err := strconv.Atoi(match[1])
	if err != nil {
		t.Fatalf("Data count %q is not a number", match[1])
	}
	if got != want {
		t.Fatalf("the doc says the corpus has %d Data elements; the fixture has %d", got, want)
	}
}

// The corpus section's node and edge counts equal what the diagram projects.
func TestDesignCorpusDiagramCountsMatchTheProjection(t *testing.T) {
	section := designSection(t, readDesignDoc(t), corpusSectionHeading)

	// The format is "N nodes / M edges（DataRelation A + CrossReference B）/ C cruds".
	numbers := regexp.MustCompile(`(\d+) nodes / (\d+) edges.*?/ (\d+) cruds`).FindStringSubmatch(section)
	if numbers == nil {
		t.Fatalf("the corpus section does not state the diagram counts")
	}

	draft, err := documentdraft.Build(documentdraft.Request{
		DocumentKind: documentdraft.DocumentKindThreeElementDiagram,
		ModelPath:    selfModelPath,
	})
	if err != nil {
		t.Fatalf("project the diagram: %v", err)
	}
	diagram := draft.Occurrences[0].Content.Diagram

	for i, tc := range []struct {
		docValue string
		actual   int
		what     string
	}{
		{numbers[1], len(diagram.Nodes), "nodes"},
		{numbers[2], len(diagram.Edges), "edges"},
		{numbers[3], len(diagram.CRUDs), "cruds"},
	} {
		got, err := strconv.Atoi(tc.docValue)
		if err != nil {
			t.Fatalf("%s count %q is not a number", tc.what, tc.docValue)
		}
		if got != tc.actual {
			t.Fatalf("the doc says %d %s; the projection has %d", got, tc.what, tc.actual)
		}
		_ = i
	}

	// The edge breakdown must add up to the stated edge count.
	breakdown := regexp.MustCompile(`DataRelation (\d+) \+ CrossReference (\d+)`).FindStringSubmatch(section)
	if breakdown == nil {
		t.Fatalf("the corpus section does not break the edges down")
	}
	relations, err1 := strconv.Atoi(breakdown[1])
	crossRefs, err2 := strconv.Atoi(breakdown[2])
	if err1 != nil || err2 != nil {
		t.Fatalf("the edge breakdown is not numeric")
	}
	relationsInProjection := 0
	for _, edge := range diagram.Edges {
		if edge.Source == documentdraft.DiagramEdgeSourceDataRelation {
			relationsInProjection++
		}
	}
	if relations != relationsInProjection {
		t.Fatalf("the doc says %d DataRelation edges; the projection has %d", relations, relationsInProjection)
	}
	if crossRefs != len(diagram.Edges)-relationsInProjection {
		t.Fatalf("the doc says %d CrossReference edges; the projection has %d", crossRefs, len(diagram.Edges)-relationsInProjection)
	}
}

// The corpus section's model fingerprint equals the fixture's report.
func TestDesignCorpusFingerprintMatchesTheFixture(t *testing.T) {
	section := designSection(t, readDesignDoc(t), corpusSectionHeading)

	match := regexp.MustCompile(`モデル指紋 ` + "`" + `(sha256:[0-9a-f]{64})` + "`").FindStringSubmatch(section)
	if match == nil {
		t.Fatalf("the corpus section does not state the model fingerprint")
	}
	// The fixture does not declare a fingerprint: the CLI derives it. Compute it
	// the same way the command does, so the number in the document is the one a
	// reader of the CLI would see.
	model := loadSelfModel(t)
	want := threeelement.ModelFingerprint(model)
	if match[1] != want {
		t.Fatalf("the doc says fingerprint %s; the derived fingerprint is %s", match[1], want)
	}
}

// The test count in the tests section equals the number of Test functions in the
// three files it names.
func TestDesignTestCountMatchesTheTestFiles(t *testing.T) {
	section := designSection(t, readDesignDoc(t), testsSectionHeading)

	match := regexp.MustCompile(`の\*\*(\d+)件\*\*が次を固定する`).FindStringSubmatch(section)
	if match == nil {
		t.Fatalf("the tests section does not state a test count")
	}
	got, err := strconv.Atoi(match[1])
	if err != nil {
		t.Fatalf("test count %q is not a number", match[1])
	}

	// The paragraph names each file WITH its own count, so check both per file and in
	// total. Checking only the total let a per-file number be wrong while another
	// file absorbed the difference (found by mutation).
	entry := regexp.MustCompile("`([^`]+_test\\.go)`（(\\d+)件）")
	entries := entry.FindAllStringSubmatch(section, -1)
	if len(entries) == 0 {
		t.Fatalf("the tests section names no test file with a count")
	}
	seenPaths := make(map[string]string, len(entries))
	var total int
	for _, match := range entries {
		name := match[1]
		declared, err := strconv.Atoi(match[2])
		if err != nil {
			t.Fatalf("%s: declared count %q is not a number", name, match[2])
		}
		// An explicitly named repository path must be resolved as written, not
		// collapsed to a basename that could select an unrelated local test.
		path := name
		if strings.ContainsAny(name, "/\\") {
			path = filepath.Join("..", "..", filepath.FromSlash(name))
		} else if _, err := os.Stat(path); err != nil {
			path = "cli_" + name
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("the section names %q, which is not a test file at the declared path", name)
		}
		// Count each resolved test file once, including the legacy basename alias.
		resolved, err := filepath.Abs(path)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if previous, exists := seenPaths[resolved]; exists {
			t.Fatalf("the section names the same test file twice: %q and %q", previous, name)
		}
		seenPaths[resolved] = name
		actual := countTestFunctions(t, path)
		if actual != declared {
			t.Errorf("%s: the doc says %d tests; the file has %d", name, declared, actual)
		}
		total += actual
	}
	if got != total {
		t.Fatalf("the doc's total is %d; the named files contain %d Test functions", got, total)
	}

	// The file count is stated separately ("次のNファイル"); it must match the
	// number of listed entries. Checking only the test total let the file count
	// be wrong (found by mutation: 38 -> 24 passed).
	fileCount := regexp.MustCompile(`次の(\d+)ファイルの`).FindStringSubmatch(section)
	if fileCount == nil {
		t.Fatalf("the tests section does not state a file count")
	}
	declaredFiles, err := strconv.Atoi(fileCount[1])
	if err != nil {
		t.Fatalf("file count %q is not a number", fileCount[1])
	}
	if declaredFiles != len(entries) {
		t.Fatalf("the doc says %d files; the paragraph names %d", declaredFiles, len(entries))
	}
}

// The old names-only scan is gone: every named file must carry a count, so a file
// added to the sentence without one is reported rather than silently uncounted.
func TestDesignTestsSectionNamesEveryFileWithACount(t *testing.T) {
	section := designSection(t, readDesignDoc(t), testsSectionHeading)

	// The section names this test's own file to say WHY it is excluded from the
	// count; that mention carries no count by design, so it is not a violation.
	ownFile := "design_corpus_counts_test.go"
	files := regexp.MustCompile("`([^`]+_test\\.go)`").FindAllStringSubmatch(section, -1)
	withCount := regexp.MustCompile("`([^`]+_test\\.go)`（(\\d+)件）").FindAllStringSubmatch(section, -1)

	var uncounted []string
	for _, file := range files {
		name := file[1]
		if strings.Contains(name, ownFile) {
			continue
		}
		hasCount := false
		for _, counted := range withCount {
			if counted[1] == name {
				hasCount = true
				break
			}
		}
		if !hasCount {
			uncounted = append(uncounted, name)
		}
	}
	if len(uncounted) > 0 {
		t.Fatalf("the section names files without a count: %v", uncounted)
	}
}

func unusedNamedScan() bool { return false }

// countTestFunctions counts "func Test..." declarations in one file.
func countTestFunctions(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return len(regexp.MustCompile(`\nfunc Test[A-Za-z0-9_]*\(`).FindAll(raw, -1))
}
