package notebook

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newTestSession runs one cell and returns the session. It fails the test on
// an execution error so a test that only wants the value stays short.
func newTestSession(t *testing.T, cell string) (*Session, []Observation) {
	t.Helper()
	session := NewSession(SessionOptions{})
	observations, err := session.Execute(cell)
	if err != nil {
		t.Fatalf("Execute(%q): %v", cell, err)
	}
	return session, observations
}

// TestSessionBindsAndReusesATable is the continuous part of a notebook: a name
// bound in one cell is the same table the next cell reads.
func TestSessionBindsAndReusesATable(t *testing.T) {
	session, observations := newTestSession(t, "rows = load(\"testdata/orders.csv\")\nrows")
	if len(observations) != 2 || observations[0].Name != "rows" || !observations[0].Assignment {
		t.Fatalf("observations=%v", observations)
	}
	if observations[1].Value.Kind != KindTable {
		t.Fatalf("display value=%v", observations[1].Value)
	}
	if _, ok := session.Binding("rows"); !ok {
		t.Fatal("rows is not bound")
	}
}

// TestSessionTransformsMatchIndependentExpected fixes the meanings of filter,
// select, derive, sort and limit with expected values written out here.
func TestSessionTransformsMatchIndependentExpected(t *testing.T) {
	session := NewSession(SessionOptions{})
	if _, err := session.Execute(`rows = load("testdata/orders.csv")
big = filter(rows, amount > 50)
named = select(big, region, amount)
taxed = derive(named, "tax", round(amount * 0.1, 1))
ordered = sort(taxed, amount, "desc")
first = limit(ordered, 2)`); err != nil {
		t.Fatal(err)
	}
	ordered, _ := session.Binding("ordered")
	if ordered.Table.Columns[2].Name != "tax" || ordered.Table.Rows[0][1].Number != 200 {
		t.Fatalf("ordered=%v", ordered.Table)
	}
	if got := FormatNumber(ordered.Table.Rows[0][2].Number); got != "20" {
		t.Fatalf("tax=%s", got)
	}
	first, _ := session.Binding("first")
	if first.Table.Height() != 2 || first.Table.Rows[0][1].Number != 200 || first.Table.Rows[1][1].Number != 120 {
		t.Fatalf("first=%v", first.Table)
	}
}

// TestSessionSummarizeGroupsAndAggregates is the Excel-pivot equivalent: the
// group order is first-seen and the aggregate columns are declared once.
func TestSessionSummarizeGroupsAndAggregates(t *testing.T) {
	session := NewSession(SessionOptions{})
	if _, err := session.Execute(`rows = load("testdata/orders.csv")
by_region = summarize(rows, region, sum(amount) as revenue, count() as n, avg(amount) as mean)
by_region`); err != nil {
		t.Fatal(err)
	}
	value, _ := session.Binding("by_region")
	table := value.Table
	if table.Width() != 4 {
		t.Fatalf("width=%d columns=%v", table.Width(), table.Columns)
	}
	if table.ColumnNames()[0] != "region" || table.ColumnNames()[1] != "revenue" {
		t.Fatalf("columns=%v", table.ColumnNames())
	}
	expected := map[string][2]float64{
		"East":  {165, 2},
		"West":  {280, 2},
		"North": {60, 1},
	}
	for _, row := range table.Rows {
		region := row[0].Text
		want, ok := expected[region]
		if !ok {
			t.Fatalf("unexpected group %q", region)
		}
		if row[1].Number != want[0] || row[2].Number != want[1] {
			t.Fatalf("group %s revenue=%v n=%v want %v", region, row[1].Number, row[2].Number, want)
		}
	}
	if table.Rows[0][0].Text != "East" {
		t.Fatalf("group order starts with %q", table.Rows[0][0].Text)
	}
}

// TestSessionSummarizeRefusesAggregateWithoutName keeps `sum(amount)` from
// silently becoming the column "sum".
func TestSessionSummarizeRefusesAggregateWithoutName(t *testing.T) {
	session := NewSession(SessionOptions{})
	session.Execute(`rows = load("testdata/orders.csv")`)
	if _, err := session.Execute(`bad = summarize(rows, region, sum(amount))`); err == nil || !strings.Contains(err.Error(), "needs a result name") {
		t.Fatalf("error=%v", err)
	}
}

// TestSessionMathOperatorsFollowArithmetic checks precedence and the refusal
// of implicit type conversion.
func TestSessionMathOperatorsFollowArithmetic(t *testing.T) {
	session := NewSession(SessionOptions{})
	if _, err := session.Execute(`a = 2 + 3 * 4
b = (2 + 3) * 4
c = 7 % 4
d = pow(2, 10)`); err != nil {
		t.Fatal(err)
	}
	for name, expected := range map[string]float64{"a": 14, "b": 20, "c": 3, "d": 1024} {
		value, _ := session.Binding(name)
		if value.Number != expected {
			t.Errorf("%s=%v want %v", name, value.Number, expected)
		}
	}
	if _, err := session.Execute(`e = 1 + "1"`); err == nil {
		t.Fatal("number + text was accepted")
	}
}

// TestSessionComparisonNeedsMatchingKinds fixes the strict comparison rule:
// number 1 is not text "1", and null is not orderable.
func TestSessionComparisonNeedsMatchingKinds(t *testing.T) {
	session := NewSession(SessionOptions{})
	for _, cell := range []string{`1 == "1"`, `null < 1`} {
		if _, err := session.Execute(cell); err == nil {
			t.Errorf("%q was accepted", cell)
		}
	}
	if _, err := session.Execute(`null == null`); err != nil {
		t.Fatal(err)
	}
}

// TestSessionOccurrenceOfFalseIsNotAnError records the deliberate split: a
// filter row whose predicate is not a truth is an error, because the notebook
// has no SQL three-valued logic.
func TestSessionFilterRequiresTruth(t *testing.T) {
	session := NewSession(SessionOptions{})
	session.Execute(`rows = load("testdata/orders.csv")`)
	if _, err := session.Execute(`bad = filter(rows, null)`); err == nil || !strings.Contains(err.Error(), "not a truth") {
		t.Fatalf("error=%v", err)
	}
}

// TestSessionExpectRecordsBothOutcomes makes a trial checkable: a mismatch is
// recorded, does not stop the cell, and AssertionsPassed reports it.
func TestSessionExpectRecordsBothOutcomes(t *testing.T) {
	session := NewSession(SessionOptions{})
	if _, err := session.Execute(`expect(1 + 1, 2, "addition")
expect(1 + 1, 3, "wrong")`); err != nil {
		t.Fatal(err)
	}
	assertions := session.Assertions()
	if len(assertions) != 2 || !assertions[0].Pass || assertions[1].Pass {
		t.Fatalf("assertions=%v", assertions)
	}
	if session.AssertionsPassed() {
		t.Fatal("AssertionsPassed accepted a mismatch")
	}
	if assertions[1].Label != "wrong" {
		t.Fatalf("label=%q", assertions[1].Label)
	}
}

// TestSessionErrorNamesTheCellLine keeps a failure explainable without a stack
// trace: the reader needs the statement line that failed.
func TestSessionErrorNamesTheCellLine(t *testing.T) {
	session := NewSession(SessionOptions{})
	if _, err := session.Execute("a = 1\nb = nope(1)"); err == nil || !strings.Contains(err.Error(), "line 2") || !strings.Contains(err.Error(), "unknown function") {
		t.Fatalf("error=%v", err)
	}
}

// TestSessionCycleDetectionOnGroupKeyKinds keeps number 1 and text "1" in
// separate groups, rather than collapsing them into one.
func TestSessionGroupKeyKindStaysDistinct(t *testing.T) {
	table := &Table{
		Columns: []Column{{Name: "key", Kind: KindText}, {Name: "amount", Kind: KindNumber}},
		Rows: [][]Value{
			{TextValue("1"), Number(1)},
			{Number(1), Number(2)},
		},
	}
	session := NewSession(SessionOptions{})
	session.bindings["rows"] = TableValue(table)
	if _, err := session.Execute(`grouped = summarize(rows, key, sum(amount) as total)`); err != nil {
		t.Fatal(err)
	}
	value, _ := session.Binding("grouped")
	if value.Table.Height() != 2 {
		t.Fatalf("number and text key collapsed: %v", value.Table.Rows)
	}
}

// TestSessionSaveWritesCSVAndRefusesOverwrite covers the trial artifact
// boundary: writing is explicit, and a second run cannot destroy the first
// result.
func TestSessionSaveWritesCSVAndRefusesOverwrite(t *testing.T) {
	directory := t.TempDir()
	csv := copyFixture(t, directory, "orders.csv")
	session := NewSession(SessionOptions{BaseDir: directory})
	if _, err := session.Execute(`rows = load("` + csv + `")
save(rows, "out.csv")`); err != nil {
		t.Fatal(err)
	}
	bytes, err := os.ReadFile(filepath.Join(directory, "out.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bytes), "region,product,amount,qty") {
		t.Fatalf("csv=%q", bytes)
	}
	if _, err := session.Execute(`save(rows, "out.csv")`); err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("overwrite error=%v", err)
	}
}

// TestSessionSaveXLSXWritesOneWorkbook covers the Excel replacement at the
// session level without going through the CLI.
func TestSessionSaveXLSXWritesOneWorkbook(t *testing.T) {
	directory := t.TempDir()
	csv := copyFixture(t, directory, "orders.csv")
	session := NewSession(SessionOptions{BaseDir: directory})
	if _, err := session.Execute(`rows = load("` + csv + `")
save(rows, "out.xlsx")`); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(directory, "out.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("xlsx is empty")
	}
}

// TestSessionSQLReadsSQLiteReadOnly fixes both halves of the database
// boundary: a SELECT works, and a statement that could write is refused before
// it reaches the database.
func TestSessionSQLReadsSQLiteReadOnly(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "sales.db")
	createSQLiteFixture(t, path)
	session := NewSession(SessionOptions{BaseDir: directory, DBPath: "sales.db"})
	t.Cleanup(func() { _ = session.Close() })
	if _, err := session.Execute(`rows = sql("SELECT region, amount FROM sales ORDER BY region")`); err != nil {
		t.Fatal(err)
	}
	value, _ := session.Binding("rows")
	if value.Table.Height() != 2 || value.Table.Rows[0][0].Text != "East" {
		t.Fatalf("rows=%v", value.Table.Rows)
	}
	if _, err := session.Execute(`bad = sql("DELETE FROM sales")`); err == nil || !strings.Contains(err.Error(), "only SELECT") {
		t.Fatalf("write error=%v", err)
	}
	if _, err := session.Execute(`bad = sql("SELECT 1; SELECT 2")`); err == nil || !strings.Contains(err.Error(), "exactly one statement") {
		t.Fatalf("two-statement error=%v", err)
	}
}

// TestParseNotebookSeparatesProseAndCode fixes the document boundary: only a
// tei fence executes, and a language the notebook does not know stays prose.
func TestParseNotebookSeparatesProseAndCode(t *testing.T) {
	source := "# Sales\n\nHello\n\n```tei\nrows = 1\n```\n\n```python\nprint(1)\n```\n"
	document, err := ParseNotebook(source)
	if err != nil {
		t.Fatal(err)
	}
	if document.Title != "Sales" {
		t.Fatalf("title=%q", document.Title)
	}
	if len(document.CodeCells()) != 1 || document.CodeCells()[0].Text != "rows = 1" {
		t.Fatalf("code cells=%v", document.CodeCells())
	}
	if len(document.Cells) < 3 {
		t.Fatalf("cells=%d", len(document.Cells))
	}
}

// TestParseNotebookRefusesAnUnterminatedFence keeps the rest of the document
// from becoming code after a missing closing fence.
func TestParseNotebookRefusesAnUnterminatedFence(t *testing.T) {
	if _, err := ParseNotebook("```tei\nrows = 1\n"); err == nil || !strings.Contains(err.Error(), "unterminated") {
		t.Fatalf("error=%v", err)
	}
}

// TestRenderHTMLEscapesProseAndCode is the promoted view's safety: a notebook
// may contain a tag, and the report must show it as text.
func TestRenderHTMLEscapesProseAndCode(t *testing.T) {
	document := HTMLDocument{
		Title: "<title>",
		Cells: []RenderedCell{{
			Cell:         Cell{Kind: CellCode, Text: `<script>alert(1)</script>`, StartLine: 1},
			Observations: []Observation{{Value: TextValue("<b>x</b>")}},
		}},
	}
	html := RenderHTML(document)
	if strings.Contains(html, "<script>alert(1)</script>") || strings.Contains(html, "<b>x</b>") {
		t.Fatalf("HTML was not escaped:\n%s", html)
	}
	if !strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("code is not escaped:\n%s", html)
	}
}

// createSQLiteFixture writes a two-row SQLite table without going through the
// notebook, so the test's expected rows are independent of the reader.
func createSQLiteFixture(t *testing.T, path string) {
	t.Helper()
	driver, err := openSQLiteForTest(path)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if _, err := driver.Exec(`CREATE TABLE sales(region TEXT, amount REAL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := driver.Exec(`INSERT INTO sales(region, amount) VALUES ('East', 10.5), ('West', 20)`); err != nil {
		t.Fatal(err)
	}
}

// TestSessionConfinesPaths is the boundary the reviewer asked for: a cell
// cannot read or write beside its notebook, whether by .. or by an absolute
// path.
func TestSessionConfinesPaths(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "notebook")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "outside.csv"), []byte("a\n1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session := NewSession(SessionOptions{BaseDir: root, Root: root})
	if _, err := session.Execute(`rows = 1`); err != nil {
		t.Fatal(err)
	}
	session.bindings["rows"] = Number(1)
	if _, err := session.Execute(`load("../outside.csv")`); err == nil || !strings.Contains(err.Error(), "outside the notebook root") {
		t.Fatalf("load error=%v", err)
	}
	if _, err := session.Execute(`save(rows, "../outside.txt")`); err == nil || !strings.Contains(err.Error(), "outside the notebook root") {
		t.Fatalf("save error=%v", err)
	}
	if _, err := os.Stat(filepath.Join(parent, "outside.txt")); err == nil {
		t.Fatal("save wrote outside the root")
	}
	if _, err := session.Execute(`save(rows, "` + filepath.ToSlash(filepath.Join(parent, "outside.txt")) + `")`); err == nil {
		t.Fatal("absolute save outside the root was accepted")
	}
}

// TestSessionConfinesThroughSymlink covers a link inside the root whose target
// leaves it; a lexical check alone would miss this.
func TestSessionConfinesThroughSymlink(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "notebook")
	outside := filepath.Join(parent, "outside")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	session := NewSession(SessionOptions{BaseDir: root, Root: root})
	session.bindings["rows"] = Number(1)
	if _, err := session.Execute(`save(rows, "escape/out.txt")`); err == nil || !strings.Contains(err.Error(), "outside the notebook root") {
		t.Fatalf("symlink save error=%v", err)
	}
}

// TestSessionMinMaxOnPopulatedInput is the regression for an accumulator whose
// first value was compared against a zero Kind.
func TestSessionMinMaxOnPopulatedInput(t *testing.T) {
	session := NewSession(SessionOptions{})
	table := &Table{Columns: []Column{{Name: "amount", Kind: KindNumber}}, Rows: [][]Value{{Number(120)}, {Number(80)}, {Number(200)}}}
	session.bindings["rows"] = TableValue(table)
	if _, err := session.Execute(`minOf(rows, amount)`); err != nil {
		t.Fatalf("minOf: %v", err)
	}
	value, _ := session.Binding("rows")
	if value.Table.Height() != 3 {
		t.Fatalf("table changed: %v", value.Table)
	}
	// Read the two scalars through a fresh execution so the observation value
	// is asserted, not only the absence of an error.
	observations, err := session.Execute("minOf(rows, amount)\nmaxOf(rows, amount)")
	if err != nil {
		t.Fatal(err)
	}
	if observations[0].Value.Number != 80 || observations[1].Value.Number != 200 {
		t.Fatalf("minmax=%v/%v", observations[0].Value.Number, observations[1].Value.Number)
	}
}

// TestSessionAggregatesOfAllNullIsNull keeps "no value" distinct from zero.
func TestSessionAggregatesOfAllNullIsNull(t *testing.T) {
	session := NewSession(SessionOptions{})
	table := &Table{Columns: []Column{{Name: "amount", Kind: KindNumber}}, Rows: [][]Value{{Null()}, {Null()}}}
	session.bindings["rows"] = TableValue(table)
	observations, err := session.Execute("sum(rows, amount)\navg(rows, amount)\nminOf(rows, amount)")
	if err != nil {
		t.Fatal(err)
	}
	for i, observation := range observations {
		if observation.Value.Kind != KindNull {
			t.Errorf("observation %d=%v want null", i, observation.Value)
		}
	}
}

// TestSessionUngroupedSummarizeOverEmptyTableIsOneRow matches SQL's aggregate
// without GROUP BY: count() answers 0 rather than the notebook producing no
// answer at all.
func TestSessionUngroupedSummarizeOverEmptyTableIsOneRow(t *testing.T) {
	session := NewSession(SessionOptions{})
	table := &Table{Columns: []Column{{Name: "amount", Kind: KindNumber}}, Rows: nil}
	session.bindings["rows"] = TableValue(table)
	observations, err := session.Execute(`summarize(rows, count() as n)`)
	if err != nil {
		t.Fatal(err)
	}
	value := observations[0].Value
	if value.Table.Height() != 1 || value.Table.Rows[0][0].Number != 0 {
		t.Fatalf("empty summarize=%v", value.Table)
	}
}

// TestSessionLimitHugeCountDoesNotOverflow is the regression for converting a
// 1e20 float to int: the count is clamped as a float before the conversion.
func TestSessionLimitHugeCountDoesNotOverflow(t *testing.T) {
	session := NewSession(SessionOptions{})
	table := &Table{Columns: []Column{{Name: "a", Kind: KindNumber}}, Rows: [][]Value{{Number(1)}, {Number(2)}}}
	session.bindings["rows"] = TableValue(table)
	observations, err := session.Execute(`limit(rows, 1e20)`)
	if err != nil {
		t.Fatal(err)
	}
	if observations[0].Value.Table.Height() != 2 {
		t.Fatalf("limit rows=%d", observations[0].Value.Table.Height())
	}
	if _, err := session.Execute(`limit(rows, 1.5)`); err == nil {
		t.Fatal("a fractional limit was accepted")
	}
}

// TestSessionGroupKeysDoNotJoinOnASeparator is the regression for grouping by
// a string join: the two key pairs below collided into one group before the
// length-prefixed identity.
func TestSessionGroupKeysDoNotJoinOnASeparator(t *testing.T) {
	table := &Table{
		Columns: []Column{
			{Name: "left", Kind: KindText},
			{Name: "right", Kind: KindText},
			{Name: "amount", Kind: KindNumber},
		},
		Rows: [][]Value{
			{TextValue("a\x1ftext:b"), TextValue("c"), Number(1)},
			{TextValue("a"), TextValue("b\x1ftext:c"), Number(2)},
		},
	}
	session := NewSession(SessionOptions{})
	session.bindings["rows"] = TableValue(table)
	observations, err := session.Execute(`summarize(rows, left, right, sum(amount) as total)`)
	if err != nil {
		t.Fatal(err)
	}
	if observations[0].Value.Table.Height() != 2 {
		t.Fatalf("groups=%v", observations[0].Value.Table.Rows)
	}
}

// TestTableDigestSeparatesControlCharacters is the regression for a digest
// that concatenated fields: two tables whose cell texts concatenate alike must
// still digest differently.
func TestTableDigestSeparatesControlCharacters(t *testing.T) {
	first := &Table{Columns: []Column{{Name: "a", Kind: KindText}}, Rows: [][]Value{{TextValue("a"), TextValue("b")}}}
	// A single cell containing the separators the old canonical form used.
	second := &Table{Columns: []Column{{Name: "a", Kind: KindText}}, Rows: [][]Value{{TextValue("a\t\ntext\tb")}}}
	if first.Digest() == second.Digest() {
		t.Fatal("tables with different cells digest the same")
	}
}

// TestParseNotebookDoesNotExecuteANestedExample keeps a tei example inside a
// plain markdown fence inert.
func TestParseNotebookDoesNotExecuteANestedExample(t *testing.T) {
	source := "# Title\n\n````markdown\n```tei\nsave(1, \"outside.txt\")\n```\n````\n"
	document, err := ParseNotebook(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(document.CodeCells()) != 0 {
		t.Fatalf("nested example executed: %v", document.CodeCells())
	}
}

// TestParseNotebookKeepsIndentedExampleAsProse: four spaces are an indented
// code block, not an executable cell.
func TestParseNotebookKeepsIndentedExampleAsProse(t *testing.T) {
	source := "# Title\n\n    ```tei\n    x = 1\n    ```\n"
	document, err := ParseNotebook(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(document.CodeCells()) != 0 {
		t.Fatalf("indented fence executed: %v", document.CodeCells())
	}
}

// TestParseNotebookAcceptsALongerClosingFence follows Markdown: a closing
// fence may be longer than its opener.
func TestParseNotebookAcceptsALongerClosingFence(t *testing.T) {
	document, err := ParseNotebook("```tei\nx = 1\n````\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(document.CodeCells()) != 1 || document.CodeCells()[0].Text != "x = 1" {
		t.Fatalf("code cells=%v", document.CodeCells())
	}
}

// TestExpressionOperatorTokensAreNotStringTokens keeps a quoted "+" a string.
func TestExpressionOperatorTokensAreNotStringTokens(t *testing.T) {
	session := NewSession(SessionOptions{})
	observations, err := session.Execute(`len("+")`)
	if err != nil {
		t.Fatal(err)
	}
	if observations[0].Value.Number != 1 {
		t.Fatalf("len(\"+\")=%v", observations[0].Value)
	}
	if _, err := session.Execute(`1 ""`); err == nil {
		t.Fatal("a trailing empty string was accepted as EOF")
	}
}

// TestSessionSQLRedactsPassword keeps a failed connection's DSN out of every
// error the CLI can copy into a report.
func TestSessionSQLRedactsPassword(t *testing.T) {
	session := NewSession(SessionOptions{DBPath: "postgres://user:supersecret@127.0.0.1:1/db?connect_timeout=1"})
	defer session.Close()
	_, err := session.Execute(`sql("SELECT 1")`)
	if err == nil {
		t.Skip("the unreachable address connected; the redaction path was not exercised")
	}
	if strings.Contains(err.Error(), "supersecret") {
		t.Fatalf("error leaks the password: %v", err)
	}
	if !strings.Contains(err.Error(), "redacted") && !strings.Contains(err.Error(), "user@") {
		t.Fatalf("error does not identify the redacted DSN: %v", err)
	}
}

// TestSessionSQLiteFilenameWithMetacharacter builds the file URI from an
// escaped URL, so '#' is part of the filename rather than a fragment.
func TestSessionSQLiteFilenameWithMetacharacter(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "sal#es.db")
	database, err := openSQLiteForTest(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("CREATE TABLE t(x INTEGER)"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("INSERT INTO t VALUES (7)"); err != nil {
		t.Fatal(err)
	}
	_ = database.Close()
	session := NewSession(SessionOptions{BaseDir: directory, Root: directory, DBPath: "sal#es.db"})
	defer session.Close()
	observations, err := session.Execute(`sql("SELECT x FROM t")`)
	if err != nil {
		t.Fatal(err)
	}
	if observations[0].Value.Table.Rows[0][0].Number != 7 {
		t.Fatalf("row=%v", observations[0].Value.Table.Rows)
	}
}

// TestSessionStatisticsMatchIndependentExpected fixes the scientific
// functions' meanings with values computed by hand: x={1,2,3,4},
// y={2,4,6,8} gives median 2.5, sample variance 5/3, stddev sqrt(5/3),
// percentile 50 = 2.5 and correlation 1.
func TestSessionStatisticsMatchIndependentExpected(t *testing.T) {
	table := &Table{
		Columns: []Column{{Name: "x", Kind: KindNumber}, {Name: "y", Kind: KindNumber}},
		Rows: [][]Value{
			{Number(1), Number(2)},
			{Number(2), Number(4)},
			{Number(3), Number(6)},
			{Number(4), Number(8)},
		},
	}
	session := NewSession(SessionOptions{})
	session.bindings["rows"] = TableValue(table)
	observations, err := session.Execute(`median(rows, x)
variance(rows, x)
stddev(rows, x)
percentile(rows, x, 50)
percentile(rows, x, 0)
percentile(rows, x, 100)
correlation(rows, x, y)`)
	if err != nil {
		t.Fatal(err)
	}
	assertNumber := func(index int, expected float64) {
		t.Helper()
		value := observations[index].Value
		if value.Kind != KindNumber {
			t.Fatalf("observation %d kind=%s", index, value.Kind)
		}
		if math.Abs(value.Number-expected) > 1e-9 {
			t.Fatalf("observation %d=%v want %v", index, value.Number, expected)
		}
	}
	assertNumber(0, 2.5)
	assertNumber(1, 5.0/3.0)
	assertNumber(2, math.Sqrt(5.0/3.0))
	assertNumber(3, 2.5)
	assertNumber(4, 1)
	assertNumber(5, 4)
	assertNumber(6, 1)
}

// TestSessionStatisticsRefuseNonNumbers keeps a text value from being dropped
// out of a statistic's input.
func TestSessionStatisticsRefuseNonNumbers(t *testing.T) {
	table := &Table{
		Columns: []Column{{Name: "x", Kind: KindText}},
		Rows:    [][]Value{{TextValue("a")}, {TextValue("b")}},
	}
	session := NewSession(SessionOptions{})
	session.bindings["rows"] = TableValue(table)
	for _, cell := range []string{
		`median(rows, x)`,
		`variance(rows, x)`,
		`stddev(rows, x)`,
		`percentile(rows, x, 50)`,
		`correlation(rows, x, x)`,
	} {
		if _, err := session.Execute(cell); err == nil || !strings.Contains(err.Error(), "needs numbers") {
			t.Errorf("%s error=%v", cell, err)
		}
	}
}

// TestSessionStatisticsOfEmptyOrSingleValueIsNull records the undefined
// answer: no values has no median, one value has no spread.
func TestSessionStatisticsOfEmptyOrSingleValueIsNull(t *testing.T) {
	empty := &Table{Columns: []Column{{Name: "x", Kind: KindNumber}}}
	single := &Table{Columns: []Column{{Name: "x", Kind: KindNumber}}, Rows: [][]Value{{Number(7)}}}
	session := NewSession(SessionOptions{})
	for name, table := range map[string]*Table{"empty": empty, "single": single} {
		session.bindings["rows"] = TableValue(table)
		for _, cell := range []string{`median(rows, x)`, `variance(rows, x)`} {
			value, err := session.Execute(cell)
			if err != nil {
				t.Fatalf("%s %s: %v", name, cell, err)
			}
			if value[0].Value.Kind == KindNumber && name == "empty" {
				t.Fatalf("%s %s=%v want null", name, cell, value[0].Value)
			}
			if name == "single" && cell == `variance(rows, x)` && value[0].Value.Kind != KindNull {
				t.Fatalf("single variance=%v want null", value[0].Value)
			}
		}
	}
}

// TestSessionPercentileRejectsOutOfRange keeps a percentage outside 0-100
// from being silently clamped.
func TestSessionPercentileRejectsOutOfRange(t *testing.T) {
	session := NewSession(SessionOptions{})
	table := &Table{Columns: []Column{{Name: "x", Kind: KindNumber}}, Rows: [][]Value{{Number(1)}}}
	session.bindings["rows"] = TableValue(table)
	for _, cell := range []string{`percentile(rows, x, -1)`, `percentile(rows, x, 101)`} {
		if _, err := session.Execute(cell); err == nil {
			t.Errorf("%s was accepted", cell)
		}
	}
}

// TestDriverCellTypedReadsNumericTextAsNumber records the PostgreSQL numeric
// case: the driver hands back text for NUMERIC, and the declared column type
// is what makes it a number. A text column "007" must stay text.
func TestDriverCellTypedReadsNumericTextAsNumber(t *testing.T) {
	if value := driverCellTyped("10.5", "NUMERIC"); value.Kind != KindNumber || value.Number != 10.5 {
		t.Fatalf("numeric value=%v", value)
	}
	if value := driverCellTyped("007", "TEXT"); value.Kind != KindText || value.Text != "007" {
		t.Fatalf("text value=%v", value)
	}
	if value := driverCellTyped([]byte("20"), "DECIMAL"); value.Kind != KindNumber || value.Number != 20 {
		t.Fatalf("decimal bytes=%v", value)
	}
	if value := driverCellTyped("not-a-number", "NUMERIC"); value.Kind != KindText {
		t.Fatalf("unparseable numeric=%v", value)
	}
}
