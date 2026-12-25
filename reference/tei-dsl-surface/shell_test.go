package dslsurface

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func readFixture(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func TestShellScriptTranscript(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	script := readFixture(t, filepath.Join("fixtures", "shell.script"))

	// Every decision line below is the JSON of fixtures/expected.json, which
	// was written by hand. The shell must not decide differently.
	decisions := []string{
		`{"rule":"sales.order_line.quantity_positive","state":"not-satisfied","reason":"counterexample-at-row-3","coverage":"complete"}`,
		`{"rule":"sales.order_line.quantity_positive","state":"satisfied","reason":"all-rows-hold","coverage":"complete"}`,
		`{"rule":"sales.order.lines.line_number_unique","state":"not-satisfied","reason":"duplicate-at-row-3-of-row-2","coverage":"complete"}`,
		`{"rule":"sales.order_line.unit_price_non_negative","state":"undecided","reason":"value-absent-at-row-3","coverage":"partial"}`,
	}

	exit, err := sh.RunScript(script)
	if err != nil {
		t.Fatalf("script: %v", err)
	}
	// The script contains a false answer (1) and an undecided answer (2). A
	// script reports its most severe outcome, so the expected exit is 2.
	if exit != ShellUndecided {
		t.Fatalf("exit = %d, want %d", exit, ShellUndecided)
	}
	transcript := out.String()
	for _, want := range decisions {
		if !strings.Contains(transcript, want) {
			t.Fatalf("transcript is missing %s:\n%s", want, transcript)
		}
	}
	if !strings.Contains(transcript, "rule sales.order_line.quantity_positive positive subject=sales.order_line attribute=sales.order_line.quantity relation= operator=") {
		t.Fatalf("show rules line missing:\n%s", transcript)
	}
	// Roles are sorted by subject then role, and the subject data carries the
	// second use as well as its declaration.
	if !strings.Contains(transcript, "sales.order_line\tdata\tattribute,attribute,attribute") {
		t.Fatalf("data role line missing:\n%s", transcript)
	}
	if !strings.Contains(transcript, "sales.order_line\trule-subject\tby:sales.order_line.quantity_positive") {
		t.Fatalf("rule-subject role line missing:\n%s", transcript)
	}
	if !strings.Contains(transcript, "sales.order.lines\trelation\t\n") {
		t.Fatalf("relation role line missing:\n%s", transcript)
	}
	if !strings.Contains(transcript, "bye") {
		t.Fatalf("no quit line:\n%s", transcript)
	}
}

func TestShellRefusesBareDeclarationLine(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	_, err := sh.Execute("data Order")
	if err == nil || !strings.Contains(err.Error(), "only :commands") {
		t.Fatalf("err = %v", err)
	}
}

func TestShellUnknownCommand(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	code, err := sh.Execute(":explode")
	if err == nil || code != ShellError {
		t.Fatalf("code=%d err=%v", code, err)
	}
}

func TestShellShowNamespaceIsCanonicalJSON(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show namespace"); err != nil {
		t.Fatalf("show namespace: %v", err)
	}
	got := strings.TrimSpace(out.String())
	if got != canonical(t, w) {
		t.Fatalf("shell namespace differs from the lowered candidate:\n got: %s\nwant: %s", got, canonical(t, w))
	}
}

func TestShellDigestIsDeterministic(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var first bytes.Buffer
	sh := &Shell{Workspace: w, Out: &first, Rows: Rows{}}
	if _, err := sh.Execute(":digest"); err != nil {
		t.Fatalf("digest: %v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(first.String()), "sha256:") {
		t.Fatalf("digest line = %q", first.String())
	}

	// A second lowering of the same source must produce the same digest, and
	// the shell must not carry state between runs.
	var second bytes.Buffer
	w2 := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	sh2 := &Shell{Workspace: w2, Out: &second, Rows: Rows{}}
	if _, err := sh2.Execute(":digest"); err != nil {
		t.Fatalf("digest: %v", err)
	}
	if first.String() != second.String() {
		t.Fatalf("digest differs between runs: %q vs %q", first.String(), second.String())
	}
}

func TestShellShowsOperators(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "stock.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show operators"); err != nil {
		t.Fatalf("show operators: %v", err)
	}
	want := "operator stock.at_most_limit inputs=value:number:of-each-row:absent-as-zero,limit:number refutes=false confirms=false"
	if !strings.Contains(out.String(), want) {
		t.Fatalf("operator line missing:\n%s", out.String())
	}
}

func TestShellShowsOperatorInputPositions(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "stock.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show operators"); err != nil {
		t.Fatalf("show operators: %v", err)
	}
	if !strings.Contains(out.String(), "input 1 name=value type=number of-each-row=true absent-as=zero") {
		t.Fatalf("input 1 line missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "input 2 name=limit type=number of-each-row=false absent-as=") {
		t.Fatalf("input 2 line missing:\n%s", out.String())
	}
}

func TestShellShowsRoleCounts(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show roles"); err != nil {
		t.Fatalf("show roles: %v", err)
	}
	if !strings.Contains(out.String(), "role-count data 2") {
		t.Fatalf("data count missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "role-count operator 1") {
		t.Fatalf("operator count missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "role-count total ") {
		t.Fatalf("total count missing:\n%s", out.String())
	}
}

func TestShellShowsRuleKindCounts(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show rules"); err != nil {
		t.Fatalf("show rules: %v", err)
	}
	if !strings.Contains(out.String(), "rule-kind positive 1") {
		t.Fatalf("positive count missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "rule-kind operator 1") {
		t.Fatalf("operator count missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "rule-kind total 3") {
		t.Fatalf("total missing:\n%s", out.String())
	}
}

func TestShellShowsOperatorRowsReason(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "scopes.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show operators"); err != nil {
		t.Fatalf("show operators: %v", err)
	}
	if !strings.Contains(out.String(), "rows-reason refutes-on-some-rows") {
		t.Fatalf("refutes reason missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "rows-reason confirms-on-some-rows") {
		t.Fatalf("confirms reason missing:\n%s", out.String())
	}
}

func TestShellRowsAbsentListsEachRow(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	if _, err := sh.Execute(":rows-absent sales.order_line"); err != nil {
		t.Fatalf("rows-absent: %v", err)
	}
	if !strings.Contains(out.String(), "row 3 absent=sales.order_line.unit_price") {
		t.Fatalf("absent row missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "row 1 absent=") {
		t.Fatalf("empty absent row missing:\n%s", out.String())
	}
	if _, err := sh.Execute(":rows-absent sales.nothing"); err == nil {
		t.Fatalf("unknown data accepted")
	}
}

func TestShellWhyShowsRowsReason(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "scopes.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":why sales.order_line.quantities_at_most"); err != nil {
		t.Fatalf("why: %v", err)
	}
	if !strings.Contains(out.String(), "rows-reason=refutes-on-some-rows") {
		t.Fatalf("why rows-reason missing:\n%s", out.String())
	}
}

// Types are listed in declaration order, not sorted by id: the order is part
// of what the source says, and a display that reordered it would hide it.
func TestShellShowsTypesInDeclarationOrder(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
type Zebra from std.text
type Alpha from std.integer
type Middle from std.boolean
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show types"); err != nil {
		t.Fatalf("show types: %v", err)
	}
	text := out.String()
	zebra := strings.Index(text, "type sales.zebra")
	alpha := strings.Index(text, "type sales.alpha")
	middle := strings.Index(text, "type sales.middle")
	if zebra < 0 || alpha < 0 || middle < 0 || !(zebra < alpha && alpha < middle) {
		t.Fatalf("type order = zebra:%d alpha:%d middle:%d\n%s", zebra, alpha, middle, text)
	}
}

// Data are listed in declaration order, like Type. The order is part of what
// the source says.
func TestShellShowsDataInDeclarationOrder(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Zebra
  attribute z std.text
data Alpha
  attribute a std.text
data Middle
  attribute m std.text
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	text := out.String()
	zebra := strings.Index(text, "data sales.zebra")
	alpha := strings.Index(text, "data sales.alpha")
	middle := strings.Index(text, "data sales.middle")
	if zebra < 0 || alpha < 0 || middle < 0 || !(zebra < alpha && alpha < middle) {
		t.Fatalf("data order = zebra:%d alpha:%d middle:%d\n%s", zebra, alpha, middle, text)
	}
}

// The reason :show operators prints and the reason :why prints for a rule must
// be the same classification; two displays must not invent different words.
func TestShellOperatorReasonMatchesWhyReason(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "scopes.demo.dsl"))
	var operators bytes.Buffer
	sh := &Shell{Workspace: w, Out: &operators, Rows: Rows{}}
	if _, err := sh.Execute(":show operators"); err != nil {
		t.Fatalf("show operators: %v", err)
	}
	var why bytes.Buffer
	sh = &Shell{Workspace: w, Out: &why, Rows: Rows{}}
	if _, err := sh.Execute(":why sales.order_line.quantities_at_most"); err != nil {
		t.Fatalf("why: %v", err)
	}
	const want = "refutes-on-some-rows"
	if !strings.Contains(operators.String(), "rows-reason "+want) {
		t.Fatalf("show operators = %s", operators.String())
	}
	if !strings.Contains(why.String(), "rows-reason="+want) {
		t.Fatalf("why = %s", why.String())
	}
}

// Mappings are listed in the order the map lines declared them, not sorted by
// alias name.
func TestShellShowsMappingsInDeclarationOrder(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
map zeta as sales.order_line.quantity
map alpha as sales.order_line.quantity
map middle as sales.order_line.quantity
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show mappings"); err != nil {
		t.Fatalf("show mappings: %v", err)
	}
	text := out.String()
	zeta := strings.Index(text, "alias zeta ->")
	alpha := strings.Index(text, "alias alpha ->")
	middle := strings.Index(text, "alias middle ->")
	if zeta < 0 || alpha < 0 || middle < 0 || !(zeta < alpha && alpha < middle) {
		t.Fatalf("mapping order = zeta:%d alpha:%d middle:%d\n%s", zeta, alpha, middle, text)
	}
}

// Rules are listed in declaration order, like Data and Type.
func TestShellShowsRulesInDeclarationOrder(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Pair
  attribute left std.decimal
  attribute right std.decimal
  attribute other std.decimal
rule sales.pair.zebra:
  sales.pair.left is positive
rule sales.pair.alpha:
  sales.pair.right is positive
rule sales.pair.middle:
  sales.pair.other is positive
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show rules"); err != nil {
		t.Fatalf("show rules: %v", err)
	}
	text := out.String()
	zebra := strings.Index(text, "rule sales.pair.zebra")
	alpha := strings.Index(text, "rule sales.pair.alpha")
	middle := strings.Index(text, "rule sales.pair.middle")
	if zebra < 0 || alpha < 0 || middle < 0 || !(zebra < alpha && alpha < middle) {
		t.Fatalf("rule order = zebra:%d alpha:%d middle:%d\n%s", zebra, alpha, middle, text)
	}
}

// Role bindings are shown sorted by subject, then role, so the same Workspace
// always prints the same order even when its declarations interleave.
func TestShellShowsRolesInSortedOrder(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Zebra
  attribute z std.text
data Alpha
  attribute a std.text
data Middle
  attribute m std.text
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show roles"); err != nil {
		t.Fatalf("show roles: %v", err)
	}
	text := out.String()
	zebra := strings.Index(text, "sales.zebra\tdata")
	alpha := strings.Index(text, "sales.alpha\tdata")
	middle := strings.Index(text, "sales.middle\tdata")
	if zebra < 0 || alpha < 0 || middle < 0 || !(alpha < middle && middle < zebra) {
		t.Fatalf("role order = zebra:%d alpha:%d middle:%d\n%s", zebra, alpha, middle, text)
	}
}

// Example tables are listed in source order, which for a product Workspace is
// the order the document declares them.
func TestShellShowsExamplesInSourceOrder(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show examples"); err != nil {
		t.Fatalf("show examples: %v", err)
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if strings.HasPrefix(line, "example data=") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 2 {
		t.Fatalf("example lines = %d\n%s", len(lines), out.String())
	}
	first := lineNumberOf(t, lines[0])
	second := lineNumberOf(t, lines[1])
	if !(first < second) {
		t.Fatalf("example lines are not in source order: %v", lines)
	}
	if !strings.Contains(lines[0], "data=cases.order_line") {
		t.Fatalf("lines = %v", lines)
	}
}

func lineNumberOf(t *testing.T, line string) int {
	t.Helper()
	i := strings.Index(line, "source=")
	if i < 0 {
		i = strings.Index(line, "line=")
		if i < 0 {
			t.Fatalf("no source position in %q", line)
		}
		n, err := strconv.Atoi(strings.TrimSpace(line[i+len("line="):]))
		if err != nil {
			t.Fatalf("line number in %q: %v", line, err)
		}
		return n
	}
	location := line[i+len("source="):]
	fields := strings.Split(location, ":")
	if len(fields) < 3 {
		t.Fatalf("source position in %q is not file:line:col", line)
	}
	n, err := strconv.Atoi(fields[len(fields)-2])
	if err != nil {
		t.Fatalf("line number in %q: %v", line, err)
	}
	return n
}

// Implementations are listed by operator id, so the same Workspace prints the
// same order regardless of declaration order.
func TestShellShowsImplementationsSortedByOperator(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
operator sales.zebra
  takes value: number
implement sales.zebra use tei.number.non-negative
operator sales.alpha
  takes value: number
implement sales.alpha use tei.number.non-negative
operator sales.middle
  takes value: number
implement sales.middle use tei.number.non-negative
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show implementations"); err != nil {
		t.Fatalf("show implementations: %v", err)
	}
	text := out.String()
	zebra := strings.Index(text, "implement sales.zebra use")
	alpha := strings.Index(text, "implement sales.alpha use")
	middle := strings.Index(text, "implement sales.middle use")
	if zebra < 0 || alpha < 0 || middle < 0 || !(alpha < middle && middle < zebra) {
		t.Fatalf("implementation order = zebra:%d alpha:%d middle:%d\n%s", zebra, alpha, middle, text)
	}
}

// :show namespace prints the same canonical JSON the equivalence tests use,
// not a re-rendered summary.
func TestShellShowsNamespaceAsCanonicalJSON(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show namespace"); err != nil {
		t.Fatalf("show namespace: %v", err)
	}
	var decoded struct {
		ID   string `json:"id"`
		Data []any  `json:"data"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &decoded); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out.String())
	}
	if decoded.ID != "sales" {
		t.Fatalf("namespace id = %q", decoded.ID)
	}
	if len(decoded.Data) != 2 {
		t.Fatalf("data = %d", len(decoded.Data))
	}
}

// Every digest target names itself and covers a different projection; the five
// Workspace targets therefore must not share a digest.
func TestShellDigestTargetsAreDistinct(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	digests := map[string]string{}
	for _, target := range []string{"namespace", "roles", "examples", "rows", "all", "session"} {
		out.Reset()
		if _, err := sh.Execute(":digest " + target); err != nil {
			t.Fatalf("digest %s: %v", target, err)
		}
		line := strings.TrimSpace(out.String())
		if !strings.Contains(line, "target="+target) {
			t.Fatalf("%s line = %q", target, line)
		}
		if !strings.HasPrefix(line, "sha256:") || len(line) < len("sha256:")+64 {
			t.Fatalf("%s line = %q", target, line)
		}
		digests[target] = line
	}
	for _, target := range []string{"namespace", "roles", "examples", "all", "session"} {
		for other, line := range digests {
			if other == target {
				continue
			}
			if strings.HasPrefix(line, "sha256:") && strings.HasPrefix(digests[target], "sha256:") {
				hash := strings.TrimPrefix(strings.TrimSuffix(digests[target], " target="+target), "sha256:")
				if strings.HasPrefix(line, "sha256:"+hash+" ") {
					t.Fatalf("%s and %s share a digest: %q / %q", target, other, digests[target], line)
				}
			}
		}
	}
}

// The chains are checked against an expected table written here, not against
// what the implementation happens to print.
func TestShellDataTypeChainsMatchIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.order.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	want := map[string]string{
		"sales.order.order_id":           "sales.order_id->std.identifier",
		"sales.order.customer_id":        "customer.customer_id",
		"sales.order.ordered_at":         "std.datetime",
		"sales.order.status":             "sales.order_status->std.code",
		"sales.order.total":              "std.money",
		"sales.order.external_id":        "std.text",
		"sales.order.ordered_on":         "std.date",
		"sales.order_line.order_line_id": "sales.order_line_id->std.identifier",
		"sales.order_line.line_number":   "std.integer",
		"sales.order_line.item_code":     "std.code",
		"sales.order_line.quantity":      "std.decimal",
		"sales.order_line.unit_price":    "std.money",
		"sales.order_line.shipped_on":    "std.date",
	}
	got := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if !strings.HasPrefix(line, "attribute ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			t.Fatalf("unexpected attribute line %q", line)
		}
		for _, field := range fields[3:] {
			if strings.HasPrefix(field, "chain=") {
				got[fields[1]] = strings.TrimPrefix(field, "chain=")
			}
		}
	}
	if len(got) != len(want) {
		t.Fatalf("attributes = %d, want %d\n%v", len(got), len(want), got)
	}
	for id, chain := range want {
		if got[id] != chain {
			t.Fatalf("%s chain = %q, want %q", id, got[id], chain)
		}
	}
}

// Attribute modifiers are visible in :show data so a reader can see the
// declaration the lowering carries.
func TestShellShowsAttributeOptions(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Code
  attribute code std.text description "label" display "Code" value "fallback" max-length 8 immutable role code
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	for _, want := range []string{`description="label"`, `display="Code"`, `value="fallback"`, "max-length=8", "immutable=true", "role=code"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %s:\n%s", want, out.String())
		}
	}
}

// :show namespace prints the exact bytes CanonicalJSON returns; it is the
// projection the equivalence tests compare, not a summarised view.
func TestShellNamespaceOutputMatchesCanonicalJSON(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	canonical, err := w.CanonicalJSON()
	if err != nil {
		t.Fatalf("canonical: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show namespace"); err != nil {
		t.Fatalf("show namespace: %v", err)
	}
	if strings.TrimSpace(out.String()) != canonical {
		t.Fatalf("output differs from CanonicalJSON:\n%s\n%s", out.String(), canonical)
	}
}

// The namespace JSON is parsed against a hand-written expectation, independent
// of how the Shell formats it: data, validations and operators are all checked.
func TestShellNamespaceJSONMatchesIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show namespace"); err != nil {
		t.Fatalf("show namespace: %v", err)
	}
	var ns struct {
		ID   string `json:"id"`
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Operators []struct {
			ID string `json:"id"`
		} `json:"operators"`
		Validations []struct {
			ID        string `json:"id"`
			Kind      string `json:"kind"`
			Attribute string `json:"attribute"`
			Operator  string `json:"operator,omitempty"`
			Relation  string `json:"relation,omitempty"`
		} `json:"validations"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &ns); err != nil {
		t.Fatalf("parse: %v\n%s", err, out.String())
	}
	if ns.ID != "sales" {
		t.Fatalf("id = %q", ns.ID)
	}
	if len(ns.Data) != 2 || ns.Data[0].ID != "sales.order_line" || ns.Data[1].ID != "sales.order" {
		t.Fatalf("data = %+v", ns.Data)
	}
	if len(ns.Operators) != 1 || ns.Operators[0].ID != "sales.non_negative" {
		t.Fatalf("operators = %+v", ns.Operators)
	}
	if len(ns.Validations) != 3 {
		t.Fatalf("validations = %+v", ns.Validations)
	}
	want := map[string]string{
		"sales.order_line.quantity_positive":       "positive:sales.order_line.quantity:",
		"sales.order.lines.line_number_unique":     "relation-unique:sales.order_line.line_number:sales.order.lines",
		"sales.order_line.unit_price_non_negative": "operator:sales.order_line.unit_price:sales.non_negative",
	}
	for _, v := range ns.Validations {
		got := v.Kind + ":" + v.Attribute + ":" + v.Operator
		if v.Kind == "relation-unique" {
			got = v.Kind + ":" + v.Attribute + ":" + v.Relation
		}
		if want[v.ID] != got {
			t.Fatalf("%s = %q, want %q", v.ID, got, want[v.ID])
		}
	}
}

// The whole kind table is checked, so an unexpected extra kind cannot hide
// behind the three counts the earlier test checks.
func TestShellRuleKindCountsMatchIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show rules"); err != nil {
		t.Fatalf("show rules: %v", err)
	}
	got := map[string]int{}
	for _, line := range strings.Split(out.String(), "\n") {
		if !strings.HasPrefix(line, "rule-kind ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			t.Fatalf("line = %q", line)
		}
		n, err := strconv.Atoi(fields[2])
		if err != nil {
			t.Fatalf("count in %q: %v", line, err)
		}
		got[fields[1]] = n
	}
	want := map[string]int{"positive": 1, "relation-unique": 1, "operator": 1, "total": 3}
	if len(got) != len(want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	for kind, n := range want {
		if got[kind] != n {
			t.Fatalf("%s = %d, want %d (all %v)", kind, got[kind], n, got)
		}
	}
}

// The whole role-count table is compared, so a missing or doubled role kind is
// visible rather than hidden behind the three sample counts.
func TestShellRoleCountsMatchIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show roles"); err != nil {
		t.Fatalf("show roles: %v", err)
	}
	got := map[string]int{}
	for _, line := range strings.Split(out.String(), "\n") {
		if !strings.HasPrefix(line, "role-count ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			t.Fatalf("line = %q", line)
		}
		n, err := strconv.Atoi(fields[2])
		if err != nil {
			t.Fatalf("count in %q: %v", line, err)
		}
		got[fields[1]] = n
	}
	want := map[string]int{
		"data": 2, "operator": 1, "implementation": 1, "relation": 1,
		"rule": 3, "rule-subject": 3, "total": 11,
	}
	if len(got) != len(want) {
		t.Fatalf("role counts = %v, want %v", got, want)
	}
	for role, n := range want {
		if got[role] != n {
			t.Fatalf("%s = %d, want %d (all %v)", role, got[role], n, got)
		}
	}
}

// The rows and expectations counts are checked against a hand-written table.
func TestShellExampleCountsMatchIndependentExpected(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show examples"); err != nil {
		t.Fatalf("show examples: %v", err)
	}
	type table struct {
		data               string
		rows, expectations int
	}
	var got []table
	for _, line := range strings.Split(out.String(), "\n") {
		if !strings.HasPrefix(line, "example data=") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			t.Fatalf("line = %q", line)
		}
		var tb table
		tb.data = strings.TrimPrefix(fields[1], "data=")
		tb.rows = countOf(t, fields[2], "rows=")
		tb.expectations = countOf(t, fields[3], "expectations=")
		got = append(got, tb)
	}
	want := []table{
		{"cases.order_line", 2, 2},
		{"cases.order_line", 2, 2},
	}
	if len(got) != len(want) {
		t.Fatalf("tables = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("table %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func countOf(t *testing.T, field, prefix string) int {
	t.Helper()
	if !strings.HasPrefix(field, prefix) {
		t.Fatalf("field %q does not start with %q", field, prefix)
	}
	n, err := strconv.Atoi(strings.TrimPrefix(field, prefix))
	if err != nil {
		t.Fatalf("count in %q: %v", field, err)
	}
	return n
}

// The row-set summary is parsed field by field against a hand-written
// expectation.
func TestShellRowsSummaryMatchesIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	if _, err := sh.Execute(":rows"); err != nil {
		t.Fatalf("rows: %v", err)
	}
	fields := strings.Fields(strings.TrimSpace(out.String()))
	want := map[string]string{
		"count=":    "3",
		"coverage=": "complete",
		"absent=":   "1",
		"unread=":   "0",
		"form=":     "array",
	}
	if len(fields) != 7 || fields[0] != "rows" || fields[1] != "sales.order_line" {
		t.Fatalf("fields = %v", fields)
	}
	seen := map[string]bool{}
	for _, field := range fields[2:] {
		for prefix, value := range want {
			if strings.HasPrefix(field, prefix) {
				seen[prefix] = true
				if strings.TrimPrefix(field, prefix) != value {
					t.Fatalf("%s = %q, want %q", field, strings.TrimPrefix(field, prefix), value)
				}
			}
		}
	}
	for prefix := range want {
		if !seen[prefix] {
			t.Fatalf("summary omits %s: %s", prefix, out.String())
		}
	}
}

// The per-row absent lists are checked against a hand-written table.
func TestShellRowsAbsentMatchesIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	if _, err := sh.Execute(":rows-absent sales.order_line"); err != nil {
		t.Fatalf("rows-absent: %v", err)
	}
	got := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 4 || fields[0] != "row" || !strings.HasPrefix(fields[2], "absent=") {
			t.Fatalf("line = %q", line)
		}
		got[fields[1]] = strings.TrimPrefix(fields[2], "absent=")
	}
	want := map[string]string{"1": "", "2": "", "3": "sales.order_line.unit_price"}
	if len(got) != len(want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	for row, absent := range want {
		if got[row] != absent {
			t.Fatalf("row %s absent = %q, want %q", row, got[row], absent)
		}
	}
}

// The whole type chain table is checked against a hand-written expectation.
func TestShellTypeChainsMatchIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.order.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show types"); err != nil {
		t.Fatalf("show types: %v", err)
	}
	got := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "type" {
			t.Fatalf("line = %q", line)
		}
		for _, field := range fields {
			if strings.HasPrefix(field, "chain=") {
				got[fields[1]] = strings.TrimPrefix(field, "chain=")
			}
		}
	}
	want := map[string]string{
		"sales.order_id":      "sales.order_id->std.identifier",
		"sales.order_line_id": "sales.order_line_id->std.identifier",
		"sales.order_status":  "sales.order_status->std.code",
	}
	if len(got) != len(want) {
		t.Fatalf("types = %v, want %v", got, want)
	}
	for id, chain := range want {
		if got[id] != chain {
			t.Fatalf("%s = %q, want %q", id, got[id], chain)
		}
	}
}

// A cell whose reader did not return the column is unread, not absent.
func TestShellRowsAbsentDistinguishesUnread(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows, err := ParseRows([]byte(`{"sales.order_line":[{"sales.order_line.quantity":3,"sales.order_line.unit_price":{"unread":true}}]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	if _, err := sh.Execute(":rows-absent sales.order_line"); err != nil {
		t.Fatalf("rows-absent: %v", err)
	}
	if !strings.Contains(out.String(), "row 1 absent= unread=sales.order_line.unit_price") {
		t.Fatalf("out = %s", out.String())
	}
	if diags := ValidateRows(w, rows); len(diags) > 0 {
		t.Fatalf("unread cell rejected by ValidateRows: %v", diags)
	}
}

// A row that holds both an absent cell and an unread cell states them in
// separate fields; the two are not merged.
func TestShellRowsAbsentSeparatesAbsentAndUnread(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows, err := ParseRows([]byte(`{"sales.order_line":[{"sales.order_line.unit_price":null,"sales.order_line.quantity":{"unread":true}}]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	if _, err := sh.Execute(":rows-absent sales.order_line"); err != nil {
		t.Fatalf("rows-absent: %v", err)
	}
	if !strings.Contains(out.String(), "row 1 absent=sales.order_line.unit_price unread=sales.order_line.quantity") {
		t.Fatalf("out = %s", out.String())
	}
}

// An operator with no selection is printed as unselected, not omitted.
func TestShellShowsUnselectedOperator(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
operator sales.zebra
  takes value: number
operator sales.alpha
  takes value: number
implement sales.alpha use tei.number.non-negative
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show implementations"); err != nil {
		t.Fatalf("show implementations: %v", err)
	}
	if !strings.Contains(out.String(), "operator sales.zebra unselected") {
		t.Fatalf("unselected line missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "implement sales.alpha use tei.number.non-negative") {
		t.Fatalf("selected line missing:\n%s", out.String())
	}
}

func TestShellRowsAddMergesWithoutReplacing(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	path := filepath.Join(t.TempDir(), "more.json")
	if err := os.WriteFile(path, []byte(`{"sales.order":[]}`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	if _, err := sh.Execute(":rows-add " + path); err != nil {
		t.Fatalf("rows-add: %v", err)
	}
	if len(sh.Rows) != 2 {
		t.Fatalf("row sets = %d", len(sh.Rows))
	}
	if _, err := sh.Execute(":rows-add " + path); err == nil {
		t.Fatalf("duplicate row set was accepted")
	}
}

func TestShellRowsSummaryUnreadCount(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows, err := ParseRows([]byte(`{"sales.order_line":[{"sales.order_line.quantity":{"unread":true},"sales.order_line.unit_price":null}]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	if _, err := sh.Execute(":rows"); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if !strings.Contains(out.String(), "absent=1 unread=1 form=array") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestShellRulesShowScope(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "scopes.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show rules"); err != nil {
		t.Fatalf("show rules: %v", err)
	}
	if !strings.Contains(out.String(), "scope=sales.order.lines") {
		t.Fatalf("scope missing:\n%s", out.String())
	}
}

func TestShellShowsRelations(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.order.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	if !strings.Contains(out.String(), "relation sales.order.customer target=customer.customer cardinality=one") {
		t.Fatalf("relation line missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "relation sales.order.lines target=sales.order_line cardinality=many") {
		t.Fatalf("relation line missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "keys=sales.order.customer_id->customer.customer.customer_id") {
		t.Fatalf("relation key missing:\n%s", out.String())
	}
}

// One loaded Workspace answers every read-only question the Shell offers; this
// is the common-foundation tour, not a second meaning source.
func TestShellTourUsesTheCommonFoundation(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "scopes.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}, "sales.order_line.limit": {Kind: ValueNumber, Number: 10}},
		{"sales.order_line.quantity": {Kind: ValueNumber, Number: 7}, "sales.order_line.limit": {Kind: ValueNumber, Number: 10}},
	}, Coverage: CoverageComplete}}
	commands := []string{
		":show namespace",
		":show data",
		":show types",
		":show rules",
		":show roles",
		":show operators",
		":show implementations",
		":show mappings",
		":show examples",
		":why sales.order_line.quantities_at_most",
		":rows",
		":rows-absent sales.order_line",
		":check-rows",
		":decide sales.order_line.quantities_at_most",
		":digest session",
	}
	for _, command := range commands {
		out := &bytes.Buffer{}
		sh := &Shell{Workspace: w, Out: out, Rows: rows}
		code, err := sh.Execute(command)
		if err != nil || code == ShellError {
			t.Fatalf("%s: code=%d err=%v out=%s", command, code, err, out.String())
		}
		if out.Len() == 0 && !strings.Contains(command, "types") && !strings.Contains(command, "mappings") && !strings.Contains(command, "examples") {
			t.Fatalf("%s produced no output", command)
		}
	}
}

// The examples digest answers the example tables only; attaching examples
// Attaching examples changes both digests: the tables digest answers the
// example tables, and the roles digest records the example role projection.
func TestShellExamplesDigestTracksAttachedExamples(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	digest := func(target string) string {
		var out bytes.Buffer
		sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
		if _, err := sh.Execute(":digest " + target); err != nil {
			t.Fatalf("digest %s: %v", target, err)
		}
		return strings.TrimSpace(out.String())
	}
	beforeExamples, beforeRoles := digest("examples"), digest("roles")
	tables, err := ReadExamples("<!-- tei: example of sales.order_line -->\n| quantity | sales.order_line.quantity_positive |\n| --- | --- |\n| 3 | satisfied |\n")
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	w.AttachExamples(tables)
	afterExamples, afterRoles := digest("examples"), digest("roles")
	if beforeExamples == afterExamples {
		t.Fatalf("examples digest did not change: %s", afterExamples)
	}
	if beforeRoles == afterRoles {
		t.Fatalf("roles digest did not record the example role")
	}
}

// Each example table is one example Role, so the role count answers how many
// tables the Workspace carries.
func TestShellExampleRoleCountMatchesTables(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show roles"); err != nil {
		t.Fatalf("show roles: %v", err)
	}
	if !strings.Contains(out.String(), "role-count example 2") {
		t.Fatalf("example role count missing:\n%s", out.String())
	}
}

// A changed cell in one example table changes the examples digest even though
// the example Role names only the data and rule, not the cells.
func TestShellExamplesDigestSeparatesCellChanges(t *testing.T) {
	source := `namespace sales
data OrderLine
  attribute quantity std.decimal
rule sales.order_line.quantity_positive:
  sales.order_line.quantity is positive
`
	build := func(table string) *Workspace {
		w, err := lowerSource(t, source)
		if err != nil {
			t.Fatalf("lower: %v", err)
		}
		tables, err := ReadExamples(table)
		if err != nil {
			t.Fatalf("examples: %v", err)
		}
		w.AttachExamples(tables)
		return w
	}
	digest := func(w *Workspace, target string) string {
		var out bytes.Buffer
		sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
		if _, err := sh.Execute(":digest " + target); err != nil {
			t.Fatalf("digest %s: %v", target, err)
		}
		return strings.TrimSpace(out.String())
	}
	header := "<!-- tei: example of sales.order_line -->\n| quantity | sales.order_line.quantity_positive |\n| --- | --- |\n"
	a := build(header + "| 3 | satisfied |\n")
	b := build(header + "| 5 | not-satisfied |\n")
	if digest(a, "examples") == digest(b, "examples") {
		t.Fatalf("examples digest ignored the changed cell")
	}
	if digest(a, "roles") != digest(b, "roles") {
		t.Fatalf("roles digest changed with cells that the role does not name:\n%s\n%s", digest(a, "roles"), digest(b, "roles"))
	}
	if digest(a, "namespace") != digest(b, "namespace") {
		t.Fatalf("namespace digest changed with examples")
	}
}

// all is the namespace/roles/examples view and does not observe the row sets;
// session adds rows, so loading rows changes session but not all.
func TestShellDigestAllExcludesRows(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	digest := func(target string, rows Rows) string {
		var out bytes.Buffer
		sh := &Shell{Workspace: w, Out: &out, Rows: rows}
		if _, err := sh.Execute(":digest " + target); err != nil {
			t.Fatalf("digest %s: %v", target, err)
		}
		return strings.TrimSpace(out.String())
	}
	noRows, loaded := Rows{}, Rows{}
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	loaded = rows
	if digest("all", noRows) != digest("all", loaded) {
		t.Fatalf("all observed the row sets")
	}
	if digest("session", noRows) == digest("session", loaded) {
		t.Fatalf("session ignored the row sets")
	}
}

// namespace answers the lowered declarations only: examples and rows are
// separate views and must not leak into it.
func TestShellDigestNamespaceIgnoresExamplesAndRows(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	digest := func(rows Rows) string {
		var out bytes.Buffer
		sh := &Shell{Workspace: w, Out: &out, Rows: rows}
		if _, err := sh.Execute(":digest namespace"); err != nil {
			t.Fatalf("digest: %v", err)
		}
		return strings.TrimSpace(out.String())
	}
	before := digest(Rows{})
	tables, err := ReadExamples("<!-- tei: example of sales.order_line -->\n| quantity | sales.order_line.quantity_positive |\n| --- | --- |\n| 3 | satisfied |\n")
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	w.AttachExamples(tables)
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	if after := digest(rows); after != before {
		t.Fatalf("namespace digest changed with examples/rows:\n%s\n%s", before, after)
	}
}

// The examples line names the rules the table carries, so a reader sees what
// each table is evidence for.
func TestShellExamplesListCoveredRules(t *testing.T) {
	w, _ := lowerMarkdownFile(t, filepath.Join("fixtures", "examples", "order-examples.tei.md"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show examples"); err != nil {
		t.Fatalf("show examples: %v", err)
	}
	if !strings.Contains(out.String(), "rules=sales.order_line.quantity_positive") {
		t.Fatalf("covered rules missing:\n%s", out.String())
	}
}

// A type alias can carry its allowed values; the Shell and the native
// projection both keep them.
func TestShellShowsTypeValuesAndNativeProjection(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
type Code from std.text values "A" "B"
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show types"); err != nil {
		t.Fatalf("show types: %v", err)
	}
	if !strings.Contains(out.String(), "values=A,B") {
		t.Fatalf("type values missing:\n%s", out.String())
	}
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	if !strings.Contains(native, "type Code from std.text") || !strings.Contains(native, `values {"A" "B"}`) {
		t.Fatalf("native projection lost type values:\n%s", native)
	}
	temp := t.TempDir()
	manifest := "workspace: p04_type_values\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte(native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	loaded, err := LoadWorkspace(temp, "sales")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, typ := range loaded.Namespace.Types {
		if string(typ.ID) == "sales.code" && strings.Join(typ.Values, ",") == "A,B" {
			return
		}
	}
	t.Fatalf("product loader lost type values: %+v", loaded.Namespace.Types)
}

// A candidate key is a declared business identity; :show data names its
// attributes so a reader can see what the identity consists of.
func TestShellShowsCandidateKey(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  attribute customer_id std.identifier
  candidate-key BusinessKey
    field order_id
    field customer_id
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	if !strings.Contains(out.String(), "key sales.order.business_key attributes=sales.order.order_id,sales.order.customer_id") {
		t.Fatalf("candidate key missing:\n%s", out.String())
	}
}

// The candidate key survives the native projection and the product loader.
func TestProjectNativeTEIWritesCandidateKey(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  attribute customer_id std.identifier
  candidate-key BusinessKey
    field order_id
    field customer_id
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if !strings.Contains(native, "candidate-key BusinessKey") || !strings.Contains(native, "field sales.order.order_id") {
		t.Fatalf("candidate key missing:\n%s", native)
	}
	temp := t.TempDir()
	manifest := "workspace: p04_candidate_key\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte(native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	loaded, err := LoadWorkspace(temp, "sales")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, data := range loaded.Namespace.Data {
		if string(data.ID) == "sales.order" && len(data.CandidateKeys) == 1 &&
			len(data.CandidateKeys[0].Attributes) == 2 {
			return
		}
	}
	t.Fatalf("product loader lost the candidate key: %+v", loaded.Namespace.Data)
}

// A functional dependency is part of the Data's declared identity rules; the
// Shell, the native projection and the product loader all keep it.
func TestShellShowsFunctionalDependency(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  attribute customer_id std.identifier
  functional-dependency CustomerOfOrder
    determinant order_id
    dependent customer_id
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	if !strings.Contains(out.String(), "functional-dependency sales.order.customer_of_order determinants=sales.order.order_id dependents=sales.order.customer_id") {
		t.Fatalf("functional dependency missing:\n%s", out.String())
	}
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if !strings.Contains(native, "functional-dependency CustomerOfOrder") || !strings.Contains(native, "determinant sales.order.order_id") {
		t.Fatalf("native projection lost the functional dependency:\n%s", native)
	}
	temp := t.TempDir()
	manifest := "workspace: p04_fd\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte(native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	loaded, err := LoadWorkspace(temp, "sales")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, data := range loaded.Namespace.Data {
		if string(data.ID) == "sales.order" && len(data.FunctionalDependencies) == 1 &&
			len(data.FunctionalDependencies[0].Determinants) == 1 && len(data.FunctionalDependencies[0].Dependents) == 1 {
			return
		}
	}
	t.Fatalf("product loader lost the functional dependency: %+v", loaded.Namespace.Data)
}

// Data-level description and display are declared metadata; the Shell shows
// them and the native projection round-trips them through the product loader.
func TestShellShowsDataDescriptionAndProjection(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Order
  description "an order"
  display "Order"
  attribute order_id std.identifier
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	if !strings.Contains(out.String(), `description="an order"`) || !strings.Contains(out.String(), `display="Order"`) {
		t.Fatalf("data metadata missing:\n%s", out.String())
	}
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if !strings.Contains(native, `description "an order"`) || !strings.Contains(native, `display "Order"`) {
		t.Fatalf("native projection lost data metadata:\n%s", native)
	}
	temp := t.TempDir()
	manifest := "workspace: p04_data_meta\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte(native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	loaded, err := LoadWorkspace(temp, "sales")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, data := range loaded.Namespace.Data {
		if string(data.ID) == "sales.order" && data.Description == "an order" && data.Display == "Order" {
			return
		}
	}
	t.Fatalf("product loader lost data metadata: %+v", loaded.Namespace.Data)
}

// Data-level script is declared metadata too; the Shell shows it and the
// native projection round-trips it through the product loader.
func TestShellShowsDataScript(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Order
  script "utf-8"
  attribute order_id std.identifier
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	if !strings.Contains(out.String(), `script="utf-8"`) {
		t.Fatalf("data script missing:\n%s", out.String())
	}
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if !strings.Contains(native, `script "utf-8"`) {
		t.Fatalf("native projection lost data script:\n%s", native)
	}
	temp := t.TempDir()
	manifest := "workspace: p04_data_script\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte(native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	loaded, err := LoadWorkspace(temp, "sales")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, data := range loaded.Namespace.Data {
		if string(data.ID) == "sales.order" && data.Script == "utf-8" {
			return
		}
	}
	t.Fatalf("product loader lost data script: %+v", loaded.Namespace.Data)
}

// The data line states the Data id, symbol, attribute list and declared
// metadata in one place.
func TestShellDataLineMatchesIndependentExpected(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Order
  description "an order with spaces"
  display "Order"
  script "utf-8"
  attribute order_id std.identifier
  attribute customer_id std.identifier
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	line := out.String()
	for _, want := range []string{
		"data sales.order symbol=Order attributes=sales.order.order_id:std.identifier,sales.order.customer_id:std.identifier",
		`description="an order with spaces"`,
		`display="Order"`,
		`script="utf-8"`,
	} {
		if !strings.Contains(line, want) {
			t.Fatalf("missing %q:\n%s", want, line)
		}
	}
}

// The attribute list keeps declaration order, not attribute-id order.
func TestShellDataAttributesKeepDeclarationOrder(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Pair
  attribute zeta std.integer
  attribute alpha std.integer
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	if !strings.Contains(out.String(), "attributes=sales.pair.zeta:std.integer,sales.pair.alpha:std.integer") {
		t.Fatalf("attributes were reordered:\n%s", out.String())
	}
}

// Candidate keys and functional dependencies are shown in declaration order.
func TestShellDataBusinessRulesKeepDeclarationOrder(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  attribute customer_id std.identifier
  candidate-key Zeta
    field order_id
  candidate-key Alpha
    field customer_id
  functional-dependency ZetaDep
    determinant order_id
    dependent customer_id
  functional-dependency AlphaDep
    determinant customer_id
    dependent order_id
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	lines := out.String()
	zeta := strings.Index(lines, "key sales.order.zeta ")
	alpha := strings.Index(lines, "key sales.order.alpha ")
	fdZeta := strings.Index(lines, "functional-dependency sales.order.zeta_dep ")
	fdAlpha := strings.Index(lines, "functional-dependency sales.order.alpha_dep ")
	if zeta < 0 || alpha < 0 || fdZeta < 0 || fdAlpha < 0 {
		t.Fatalf("business rule lines missing:\n%s", lines)
	}
	if zeta > alpha || fdZeta > fdAlpha {
		t.Fatalf("business rules were reordered:\n%s", lines)
	}
}

// Relations are shown in declaration order, not relation-id order.
func TestShellRelationsKeepDeclarationOrder(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  relation ZetaLines to sales.item many
    key order_id -> item_id
  relation AlphaLines to sales.item many
    key order_id -> item_id
data Item
  attribute item_id std.identifier
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	zeta := strings.Index(out.String(), "relation sales.order.zeta_lines")
	alpha := strings.Index(out.String(), "relation sales.order.alpha_lines")
	if zeta < 0 || alpha < 0 || zeta > alpha {
		t.Fatalf("relations were reordered:\n%s", out.String())
	}
}

// The examples summary states the table, row and expectation totals.
func TestShellExamplesTotal(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show examples"); err != nil {
		t.Fatalf("show examples: %v", err)
	}
	if !strings.Contains(out.String(), "example-total tables=2 rows=4 expectations=4") {
		t.Fatalf("summary missing:\n%s", out.String())
	}
}

// A Workspace with no examples prints nothing, including no summary line.
func TestShellExamplesWithoutTablesPrintsNoTotal(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show examples"); err != nil {
		t.Fatalf("show examples: %v", err)
	}
	if strings.Contains(out.String(), "example-total") {
		t.Fatalf("summary printed for no examples: %s", out.String())
	}
}

// One source uses a type with values, a macro-generated Data, a relation,
// an operator selection and a rule. The point is that the same carrier
// expresses all of them, and the typed rows decide through that one meaning.
func TestOneSourceDemonstratesTheBasicConcepts(t *testing.T) {
	w, err := lowerSource(t, `namespace demo
type Code from std.text values "A" "B"
macro defpair
  params target
  template
    data $target
      attribute id demo.code
      attribute qty std.decimal
defpair Pair
data Line
  attribute line_id std.integer
  relation pair to demo.pair one
    key line_id -> id
operator demo.qty_positive
  takes value: number
implement demo.qty_positive use tei.number.non-negative
rule demo.pair.qty_positive:
  demo.pair.qty is demo.qty_positive
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(w.Namespace.Types) != 1 || strings.Join(w.Namespace.Types[0].Values, ",") != "A,B" {
		t.Fatalf("types = %+v", w.Namespace.Types)
	}
	if len(w.Namespace.Data) != 2 || len(w.Rules) != 1 {
		t.Fatalf("data=%d rules=%d", len(w.Namespace.Data), len(w.Rules))
	}
	rows := Rows{"demo.pair": RowSet{Rows: []Row{
		{"demo.pair.id": {Kind: ValueText, Text: "A"}, "demo.pair.qty": {Kind: ValueNumber, Number: 3}},
	}, Coverage: CoverageComplete}}
	ok, err := w.Decide("demo.pair.qty_positive", rows)
	if err != nil || ok.State != StateSatisfied {
		t.Fatalf("positive: %+v %v", ok, err)
	}
	rows["demo.pair"] = RowSet{Rows: []Row{
		{"demo.pair.id": {Kind: ValueText, Text: "B"}, "demo.pair.qty": {Kind: ValueNumber, Number: -1}},
	}, Coverage: CoverageComplete}
	bad, err := w.Decide("demo.pair.qty_positive", rows)
	if err != nil || bad.State != StateNotSatisfied {
		t.Fatalf("negative: %+v %v", bad, err)
	}
}

// The one-concept fixture is the same source the CLI can be pointed at; this
// keeps the checked-in fixture and the in-test Source from drifting apart.
func TestOneConceptFixtureDecidesSatisfied(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
	rows, err := LoadRowsFile(filepath.Join("fixtures", "one-concept.rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	got, err := w.Decide("demo.pair.qty_positive", rows)
	if err != nil || got.State != StateSatisfied {
		t.Fatalf("decide: %+v %v", got, err)
	}
}

// The one-concept fixture answers the Shell's descriptive commands and the
// typed decision from the same lowered Workspace.
func TestOneConceptFixtureTour(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
	rows, err := LoadRowsFile(filepath.Join("fixtures", "one-concept.rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	run := func(command string) string {
		var out bytes.Buffer
		sh := &Shell{Workspace: w, Out: &out, Rows: rows}
		if code, err := sh.Execute(command); err != nil || code == ShellError {
			t.Fatalf("%s: code=%d err=%v", command, code, err)
		}
		return out.String()
	}
	if out := run(":show types"); !strings.Contains(out, "values=A,B") {
		t.Fatalf("types = %s", out)
	}
	if out := run(":show data"); !strings.Contains(out, "relation demo.line.pair target=demo.pair") {
		t.Fatalf("data = %s", out)
	}
	if out := run(":show rules"); !strings.Contains(out, "rule demo.pair.qty_positive operator") {
		t.Fatalf("rules = %s", out)
	}
	if out := run(":show roles"); !strings.Contains(out, "role-count implementation 1") {
		t.Fatalf("roles = %s", out)
	}
	if out := run(":decide demo.pair.qty_positive"); !strings.Contains(out, "satisfied") {
		t.Fatalf("decide = %s", out)
	}
	if out := run(":digest all"); !strings.HasPrefix(out, "sha256:") {
		t.Fatalf("digest = %s", out)
	}
}

// The checked-in script is the same tour a user can feed to -script.
func TestOneConceptWorkspaceScriptTour(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("fixtures", "workspace-one-concept"), "demo")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	rows, err := LoadRowsFile(filepath.Join("fixtures", "one-concept.rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	script, err := os.ReadFile(filepath.Join("fixtures", "one-concept.script"))
	if err != nil {
		t.Fatalf("script: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	code, err := sh.RunScript(string(script))
	if err != nil || code != ShellOK {
		t.Fatalf("script: code=%d err=%v\n%s", code, err, out.String())
	}
	for _, want := range []string{"values=A,B", "relation demo.line.pair", "satisfied", "sha256:"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q:\n%s", want, out.String())
		}
	}
}

// The one-concept rows are also readable as CSV with the declared types.
func TestOneConceptCSVRowsDecideSatisfied(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
	set, err := LoadRowsCSVFile(w, "demo.pair", filepath.Join("fixtures", "one-concept.rows.csv"), "")
	if err != nil {
		t.Fatalf("csv: %v", err)
	}
	got, err := w.Decide("demo.pair.qty_positive", Rows{"demo.pair": set})
	if err != nil || got.State != StateSatisfied {
		t.Fatalf("decide: %+v %v", got, err)
	}
}

// :rows-csv loads the checked-in CSV and the rule decides from it.
func TestShellOneConceptCSVRowsCommand(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("fixtures", "workspace-one-concept"), "demo")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if code, err := sh.Execute(":rows-csv demo.pair " + filepath.Join("fixtures", "one-concept.rows.csv")); err != nil || code != ShellOK {
		t.Fatalf("rows-csv: code=%d err=%v", code, err)
	}
	if code, err := sh.Execute(":decide demo.pair.qty_positive"); err != nil || code != ShellOK {
		t.Fatalf("decide: code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "satisfied") {
		t.Fatalf("out = %s", out.String())
	}
}

// A CSV \N cell is unread, so the rule cannot settle.
func TestOneConceptUnreadCSVIsUndecided(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
	set, err := LoadRowsCSVFile(w, "demo.pair", filepath.Join("fixtures", "one-concept.unread.csv"), "")
	if err != nil {
		t.Fatalf("csv: %v", err)
	}
	got, err := w.Decide("demo.pair.qty_positive", Rows{"demo.pair": set})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("got = %+v", got)
	}
}

// A counterexample that was read settles the answer even when another row is
// unread; the unread row cannot hide it.
func TestOneRecordUnreadDoesNotHideCounterexample(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
	rows := Rows{"demo.pair": RowSet{Rows: []Row{
		{"demo.pair.id": {Kind: ValueText, Text: "A"}, "demo.pair.qty": {Kind: ValueUnread}},
		{"demo.pair.id": {Kind: ValueText, Text: "B"}, "demo.pair.qty": {Kind: ValueNumber, Number: -1}},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("demo.pair.qty_positive", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateNotSatisfied || !strings.Contains(got.Reason, "counterexample-at-row-2") {
		t.Fatalf("got = %+v", got)
	}
}

// An absent value stops the universal answer at that row; unlike an unread
// cell it is not scanned past to look for a later counterexample. This is the
// boundary the period fixture states with value-absent-at-row-2.
func TestAbsentStopsAtTheFirstAbsentRow(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "period.demo.dsl"))
	rows := Rows{"hr.membership": RowSet{Rows: []Row{
		{
			"hr.membership.starts_on": {Kind: ValueText, Text: "2026-01-01"},
			"hr.membership.ends_on":   {Kind: ValueAbsent},
		},
		{
			"hr.membership.starts_on": {Kind: ValueText, Text: "2026-08-01"},
			"hr.membership.ends_on":   {Kind: ValueText, Text: "2026-07-01"},
		},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("hr.membership.period_strict", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-absent-at-row-1") {
		t.Fatalf("got = %+v", got)
	}
}

// `if present` treats an absent compared value as satisfied for that row; a
// later read counterexample still refutes the rule.
func TestIfPresentTreatsAbsentAsSatisfied(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "period.demo.dsl"))
	rows := Rows{"hr.membership": RowSet{Rows: []Row{
		{
			"hr.membership.starts_on": {Kind: ValueText, Text: "2026-01-01"},
			"hr.membership.ends_on":   {Kind: ValueAbsent},
		},
		{
			"hr.membership.starts_on": {Kind: ValueText, Text: "2026-08-01"},
			"hr.membership.ends_on":   {Kind: ValueText, Text: "2026-07-01"},
		},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("hr.membership.period_in_order", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateNotSatisfied || !strings.Contains(got.Reason, "counterexample-at-row-2") {
		t.Fatalf("got = %+v", got)
	}
}

// :show rules states the compared attribute and whether absent is read as
// satisfied for a not-after rule.
func TestShellRulesShowComparedAndIfPresent(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "period.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show rules"); err != nil {
		t.Fatalf("show rules: %v", err)
	}
	if !strings.Contains(out.String(), "compared=hr.membership.ends_on if-present=true") {
		t.Fatalf("if-present rule missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "compared=hr.membership.ends_on if-present=false") {
		t.Fatalf("strict rule missing:\n%s", out.String())
	}
}

// The named input assignments are stated on their own lines next to the rule.
func TestShellRulesShowInputBindings(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.within.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show rules"); err != nil {
		t.Fatalf("show rules: %v", err)
	}
	for _, want := range []string{
		"rule-input sales.order_line.quantity_in_range name=low value=constant:0",
		"rule-input sales.order_line.quantity_in_range name=high value=constant:100",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q:\n%s", want, out.String())
		}
	}
}

// An input assigned to an attribute is shown as its canonical reference.
func TestShellRulesShowAttributeInputRef(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Pair
  attribute a std.decimal
  attribute b std.decimal
operator sales.between
  takes value: number
  takes low: number
  takes high: number
implement sales.between use tei.number.within
rule sales.pair.b_in_range:
  sales.pair.a is sales.between low: 0 high: sales.pair.b
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show rules"); err != nil {
		t.Fatalf("show rules: %v", err)
	}
	if !strings.Contains(out.String(), "rule-input sales.pair.b_in_range name=high value=sales.pair.b") {
		t.Fatalf("attribute input missing:\n%s", out.String())
	}
}

// :why and :show rules answer the same input assignments for one rule.
func TestShellWhyAndRulesAgreeOnBindings(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.within.dsl"))
	run := func(command string) []string {
		var out bytes.Buffer
		sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
		if _, err := sh.Execute(command); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
		var lines []string
		for _, line := range strings.Split(out.String(), "\n") {
			if strings.HasPrefix(line, "binding ") || strings.HasPrefix(line, "rule-input ") {
				lines = append(lines, line)
			}
		}
		return lines
	}
	why := run(":why sales.order_line.quantity_in_range")
	var rules []string
	for _, line := range run(":show rules") {
		if strings.Contains(line, "sales.order_line.quantity_in_range") {
			rules = append(rules, line)
		}
	}
	if len(why) != len(rules) || len(why) == 0 {
		t.Fatalf("why=%v rules=%v", why, rules)
	}
	for i := range why {
		whyBinding := strings.Replace(why[i], "binding ", "", 1)
		rulesBinding := strings.Replace(rules[i], "rule-input sales.order_line.quantity_in_range ", "", 1)
		if whyBinding != rulesBinding {
			t.Fatalf("%q != %q", why[i], rules[i])
		}
	}
}

// :show operators states each input's type and the of-each-row marker.
func TestShellOperatorsShowInputTypes(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "scopes.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show operators"); err != nil {
		t.Fatalf("show operators: %v", err)
	}
	if !strings.Contains(out.String(), "value:number:of-each-row") {
		t.Fatalf("of-each-row input missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "limit:number") {
		t.Fatalf("scalar input missing:\n%s", out.String())
	}
}

// :show operators states the declared absent mapping for each input.
func TestShellOperatorsShowAbsentMapping(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "aggregates.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show operators"); err != nil {
		t.Fatalf("show operators: %v", err)
	}
	if !strings.Contains(out.String(), "amount:number:of-each-row:absent-as-zero") {
		t.Fatalf("absent mapping missing:\n%s", out.String())
	}
}

// :show operators states the refutes/confirms declarations that decide how a
// partial read may settle the rule.
func TestShellOperatorsShowRefutesAndConfirms(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "aggregates.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show operators"); err != nil {
		t.Fatalf("show operators: %v", err)
	}
	if !strings.Contains(out.String(), "operator tei.number.sum_at_most inputs=amount:number:of-each-row:absent-as-zero,limit:number refutes=true confirms=false") {
		t.Fatalf("refutes/confirms missing:\n%s", out.String())
	}
}

// The operator summary inputs= line and the per-input detail lines state the
// same inputs in the same order.
func TestShellOperatorsSummaryAgreesWithInputDetails(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "aggregates.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show operators"); err != nil {
		t.Fatalf("show operators: %v", err)
	}
	var opID string
	var summary []string
	details := map[string][]string{}
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(line, "operator ") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			opID = fields[1]
			if len(fields) >= 3 && strings.HasPrefix(fields[2], "inputs=") {
				summary = strings.Split(strings.TrimPrefix(fields[2], "inputs="), ",")
			}
			continue
		}
		if strings.HasPrefix(line, "  input ") {
			fields := strings.Fields(line)
			details[opID] = append(details[opID], strings.TrimPrefix(fields[2], "name="))
		}
	}
	if len(summary) == 0 || len(details) == 0 {
		t.Fatalf("no inputs:\n%s", out.String())
	}
	if len(details[opID]) != len(summary) {
		t.Fatalf("summary=%v details=%v", summary, details[opID])
	}
	for i, name := range details[opID] {
		if !strings.HasPrefix(summary[i], name+":") {
			t.Fatalf("summary=%v details=%v", summary, details[opID])
		}
	}
}

// Input detail lines carry their position (1..N) and that position matches
// the summary order.
func TestShellOperatorsInputPositions(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "aggregates.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show operators"); err != nil {
		t.Fatalf("show operators: %v", err)
	}
	var opID string
	var summary []string
	positions := map[string]string{}
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(line, "operator ") {
			fields := strings.Fields(line)
			opID = fields[1]
			if len(fields) >= 3 && strings.HasPrefix(fields[2], "inputs=") {
				summary = strings.Split(strings.TrimPrefix(fields[2], "inputs="), ",")
			}
			continue
		}
		if strings.HasPrefix(line, "  input ") {
			fields := strings.Fields(line)
			positions[opID] = positions[opID] + fields[1] + ":" + strings.TrimPrefix(fields[2], "name=") + ";"
		}
	}
	want := ""
	for i, input := range summary {
		want += fmt.Sprintf("%d:%s;", i+1, strings.Split(input, ":")[0])
	}
	if positions[opID] != want {
		t.Fatalf("positions=%q want=%q", positions[opID], want)
	}
}

// :show rules carries the Source line/column the rule was declared at.
func TestShellRulesShowSource(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "scopes.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show rules"); err != nil {
		t.Fatalf("show rules: %v", err)
	}
	if !strings.Contains(out.String(), "source=") || strings.Contains(out.String(), "source=0:0") {
		t.Fatalf("rule source missing:\n%s", out.String())
	}
}

// Every PASS row in the checklist names the test that supports it; an empty
// PASS claim would otherwise look like progress.
func TestAcceptanceChecklistPassRowsNameATest(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "plan", "evidence", "P0_4_DSL_SURFACE_2026-12-13", "ACCEPTANCE_CHECKLIST.md"))
	if err != nil {
		t.Fatalf("read checklist: %v", err)
	}
	pass := 0
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.Contains(line, "| PASS |") {
			continue
		}
		pass++
		if !strings.Contains(line, "Test") {
			t.Fatalf("PASS row names no test: %s", line)
		}
	}
	if pass < 15 {
		t.Fatalf("PASS rows = %d; the checklist is thinner than the verified claims", pass)
	}
}

// The namespace JSON declares the type and operator arrays; their lengths are
// checked against the fixture's hand-written counts.
func TestShellNamespaceJSONTypeAndOperatorCounts(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.order.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show namespace"); err != nil {
		t.Fatalf("show namespace: %v", err)
	}
	var ns struct {
		Types     []struct{ ID string } `json:"types"`
		Operators []struct{ ID string } `json:"operators"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &ns); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(ns.Types) != 3 || ns.Types[0].ID != "sales.order_id" || ns.Types[2].ID != "sales.order_status" {
		t.Fatalf("types = %+v", ns.Types)
	}
	if len(ns.Operators) != 0 {
		t.Fatalf("operators = %+v", ns.Operators)
	}
}

// The implementations view is a complete, operator-id-sorted table.
func TestShellImplementationsFullTable(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
operator sales.zulu
  takes value: number
operator sales.alpha
  takes value: number
implement sales.alpha use tei.number.non-negative
operator sales.beta
  takes value: number
implement sales.beta use tei.number.non-negative
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show implementations"); err != nil {
		t.Fatalf("show implementations: %v", err)
	}
	got := strings.TrimSpace(out.String())
	want := "implement sales.alpha use tei.number.non-negative\n" +
		"implement sales.beta use tei.number.non-negative\n" +
		"operator sales.zulu unselected"
	if got != want {
		t.Fatalf("implementations =\n%s\nwant\n%s", got, want)
	}
}

// Several types carry different value lists; only the types that declare
// values print values=, and the lists stay as declared.
func TestShellTypesValuesFullTable(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
type Alpha from std.text values "A" "B"
type Beta from std.integer
type Gamma from std.text values "X" "Y" "Z"
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show types"); err != nil {
		t.Fatalf("show types: %v", err)
	}
	got := strings.TrimSpace(out.String())
	want := "type sales.alpha symbol=Alpha kind=alias underlying=std.text chain=sales.alpha->std.text values=A,B\n" +
		"type sales.beta symbol=Beta kind=alias underlying=std.integer chain=sales.beta->std.integer\n" +
		"type sales.gamma symbol=Gamma kind=alias underlying=std.text chain=sales.gamma->std.text values=X,Y,Z"
	if got != want {
		t.Fatalf("types =\n%s\nwant\n%s", got, want)
	}
}

// The mapping table is a complete, declaration-ordered alias -> canonical list.
func TestShellMappingsFullTable(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
  attribute line_number std.integer
map qty as sales.order_line.quantity
map line as sales.order_line.line_number
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show mappings"); err != nil {
		t.Fatalf("show mappings: %v", err)
	}
	got := strings.TrimSpace(out.String())
	want := "alias qty -> sales.order_line.quantity\nalias line -> sales.order_line.line_number"
	if got != want {
		t.Fatalf("mappings =\n%s\nwant\n%s", got, want)
	}
}

// A Workspace without map declarations says so instead of printing nothing.
func TestShellMappingsWithoutAliases(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show mappings"); err != nil {
		t.Fatalf("show mappings: %v", err)
	}
	if strings.TrimSpace(out.String()) != "no mappings" {
		t.Fatalf("out = %q", out.String())
	}
}

// A cycle in type underlying declarations does not hang the chain; it is
// reported as a cycle rather than followed forever.
func TestShellTypeChainCycleIsBounded(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
type Alpha from sales.beta
type Beta from sales.alpha
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show types"); err != nil {
		t.Fatalf("show types: %v", err)
	}
	if !strings.Contains(out.String(), "cycle") {
		t.Fatalf("cycle not reported:\n%s", out.String())
	}
}

// Typed rows resolved by the product loader are visible as typed=N.
func TestShellExamplesShowTypedRows(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show examples"); err != nil {
		t.Fatalf("show examples: %v", err)
	}
	if !strings.Contains(out.String(), "typed=2") {
		t.Fatalf("typed rows missing:\n%s", out.String())
	}
}

// For product-loaded examples rows= and typed= count the same table, so the
// displayed row count is not inflated by carrying both forms.
func TestShellExamplesTypedRowsCount(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show examples"); err != nil {
		t.Fatalf("show examples: %v", err)
	}
	lines := 0
	for _, line := range strings.Split(out.String(), "\n") {
		if !strings.HasPrefix(line, "example data=") {
			continue
		}
		lines++
		for _, want := range []string{"rows=2", "expectations=2", "typed=2"} {
			if !strings.Contains(line, want) {
				t.Fatalf("line %q missing %q", line, want)
			}
		}
	}
	if lines != 2 {
		t.Fatalf("tables = %d", lines)
	}
	if !strings.Contains(out.String(), "example-total tables=2 rows=4 expectations=4") {
		t.Fatalf("total missing:\n%s", out.String())
	}
}

// The covered rules of a product-loaded (typed) example come from the same
// Expectations the check uses.
func TestShellExamplesRulesFromTypedExpectations(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show examples"); err != nil {
		t.Fatalf("show examples: %v", err)
	}
	if got := strings.Count(out.String(), "rules=cases.order_line.quantity_positive"); got != 2 {
		t.Fatalf("covered rule lines = %d:\n%s", got, out.String())
	}
}

// Typed example tables loaded by the product loader also project back to
// Markdown without losing their rows.
func TestProjectExamplesFromProductWorkspace(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	md, err := ProjectExamples(w, w.Examples)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if !strings.Contains(md, "<!-- tei: example of cases.order_line -->") || !strings.Contains(md, "satisfied") {
		t.Fatalf("projected examples lost the table or answers:\n%s", md)
	}
	if tables, err := ReadExamples(md); err != nil || len(tables) != 2 {
		t.Fatalf("re-read tables=%d err=%v", len(tables), err)
	}
}

// The examples digest answers the example meaning, not whether the cells came
// from file Rows or product-loader TypedRows.
func TestShellExamplesDigestTypedAndRawAgree(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement")
	wProd, err := LoadWorkspace(dir, "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	wFile, err := lowerSource(t, `namespace cases
data OrderLine
  attribute quantity std.integer
rule cases.order_line.quantity_positive:
  cases.order_line.quantity is positive
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	exampleSource, err := os.ReadFile(filepath.Join(dir, "semantic", "cases", "examples.tei.md"))
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	tables, err := ReadExamplesFile(filepath.Join(dir, "semantic", "cases", "examples.tei.md"), string(exampleSource))
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	wFile.AttachExamples(tables)
	digest := func(w *Workspace) string {
		var out bytes.Buffer
		sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
		if _, err := sh.Execute(":digest examples"); err != nil {
			t.Fatalf("digest: %v", err)
		}
		return strings.TrimSpace(out.String())
	}
	if digest(wProd) != digest(wFile) {
		v1, _ := (&Shell{Workspace: wProd}).exampleDigestView()
		v2, _ := (&Shell{Workspace: wFile}).exampleDigestView()
		b1, _ := json.Marshal(v1)
		b2, _ := json.Marshal(v2)
		t.Fatalf("examples digest depends on the representation:\n%s\n%s\nprod=%s\nfile=%s", digest(wProd), digest(wFile), b1, b2)
	}
}

// A loaded Workspace states only the roles it can name from the product
// semantics: rule kind, rule-subject and examples. It does not invent the
// surface key names (data/type/attribute) that the file lowering records.
func TestLoadWorkspaceRolesAreMinimalByDesign(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	ruleKeys := ""
	hasSubject, hasExample := false, false
	for _, binding := range w.Roles {
		if binding.Role == "data" || binding.Role == "attribute" || binding.Role == "type" {
			t.Fatalf("loaded Workspace invented role %q for %s", binding.Role, binding.Subject)
		}
		if binding.Subject == "cases.order_line.quantity_positive" && binding.Role == "rule" {
			ruleKeys = strings.Join(binding.Keys, ",")
		}
		if binding.Role == "rule-subject" {
			hasSubject = true
		}
		if binding.Role == "example" {
			hasExample = true
		}
	}
	if ruleKeys != "kind:positive" || !hasSubject || !hasExample {
		t.Fatalf("roles = %+v", w.Roles)
	}
}

// The loaded Workspace's role table has the minimal shape in a stable order.
func TestShellWorkspaceRoleTableShape(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(w.Roles) != 4 {
		t.Fatalf("roles = %+v", w.Roles)
	}
	want := []struct{ subject, role string }{
		{"cases.order_line.quantity_positive", "rule"},
		{"cases.order_line", "rule-subject"},
		{"cases.order_line", "example"},
		{"cases.order_line", "example"},
	}
	for i, wantRole := range want {
		if w.Roles[i].Subject != wantRole.subject || w.Roles[i].Role != wantRole.role {
			t.Fatalf("role %d = %+v, want %s/%s", i, w.Roles[i], wantRole.subject, wantRole.role)
		}
	}
}

// The product-loaded role table is also the table :show roles prints.
func TestShellWorkspaceRolesView(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show roles"); err != nil {
		t.Fatalf("show roles: %v", err)
	}
	for _, want := range []string{
		"cases.order_line.quantity_positive\trule\tkind:positive",
		"cases.order_line\trule-subject\tby:cases.order_line.quantity_positive",
		"cases.order_line\texample\trule:cases.order_line.quantity_positive",
		"role-count total 4",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q:\n%s", want, out.String())
		}
	}
}

// The roles digests of the product loader and the file lowering are not
// interchangeable: the product loader names only the roles it can read.
func TestShellRolesDigestProductAndFileAreNotEquivalent(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement")
	wProd, err := LoadWorkspace(dir, "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	wFile, err := lowerSource(t, `namespace cases
data OrderLine
  attribute quantity std.integer
rule cases.order_line.quantity_positive:
  cases.order_line.quantity is positive
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	exampleSource, err := os.ReadFile(filepath.Join(dir, "semantic", "cases", "examples.tei.md"))
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	tables, err := ReadExamplesFile(filepath.Join(dir, "semantic", "cases", "examples.tei.md"), string(exampleSource))
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	wFile.AttachExamples(tables)
	digest := func(w *Workspace) string {
		var out bytes.Buffer
		sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
		if _, err := sh.Execute(":digest roles"); err != nil {
			t.Fatalf("digest: %v", err)
		}
		return strings.TrimSpace(out.String())
	}
	if digest(wProd) == digest(wFile) {
		t.Fatalf("roles digests were treated as equivalent")
	}
	beforeMove := digest(wFile)
	moved := *wFile
	moved.Roles = append([]RoleBinding(nil), wFile.Roles...)
	for i := range moved.Roles {
		if moved.Roles[i].Role == RoleExample {
			moved.Roles[i].Source.File = "semantic/elsewhere/renamed.tei.md"
			moved.Roles[i].Source.Line += 20
			moved.Roles[i].Source.Col += 3
			moved.Roles[i].Source.Span = Span{Start: 1000, End: 1040}
		}
	}
	if got := digest(&moved); got != beforeMove {
		t.Fatalf("example source relocation changed the role digest: before=%q after=%q", beforeMove, got)
	}
}

// The whole examples view of a two-table Workspace is compared line by line:
// per-table data/rows/expectations/rules/typed/line and the totals.
func TestShellExamplesFullTable(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show examples"); err != nil {
		t.Fatalf("show examples: %v", err)
	}
	got := strings.TrimSpace(out.String())
	want := "example data=cases.order_line rows=2 expectations=2 rules=cases.order_line.quantity_positive typed=2 source=semantic/cases/examples.tei.md:6:1\n" +
		"example data=cases.order_line rows=2 expectations=2 rules=cases.order_line.quantity_positive typed=2 source=semantic/cases/examples.tei.md:12:1\n" +
		"example-total tables=2 rows=4 expectations=4"
	if got != want {
		t.Fatalf("examples view =\n%s\nwant\n%s", got, want)
	}
}

func TestShellCheckExamples(t *testing.T) {
	w, _ := lowerMarkdownFile(t, filepath.Join("fixtures", "examples", "order-examples.tei.md"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	code, err := sh.Execute(":check " + filepath.Join("fixtures", "examples", "order-examples.tei.md"))
	if err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "ok 3 checks") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestShellCheckReportsMismatch(t *testing.T) {
	w, _ := lowerMarkdownFile(t, filepath.Join("fixtures", "examples", "order-examples-wrong.tei.md"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	code, err := sh.Execute(":check " + filepath.Join("fixtures", "examples", "order-examples-wrong.tei.md"))
	if err != nil || code != ShellFalse {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	wantOrigin := filepath.Join("fixtures", "examples", "order-examples-wrong.tei.md") + ":17:11: mismatch rule=sales.order_line.quantity_positive row=1 expected=not-satisfied got=satisfied"
	if !strings.Contains(out.String(), wantOrigin) {
		t.Fatalf("out = %s", out.String())
	}
	if !strings.Contains(out.String(), "mismatch 1 of 1 checks") {
		t.Fatalf("out = %s", out.String())
	}
}

// An empty set of example tables must not be reported as a successful check.
// The same document is refused by :check-examples; answering "ok 0 checks" here
// would tell a first-time user that zero expectations were verified.
func TestShellCheckRefusesAFileWithNoExampleTables(t *testing.T) {
	w, _ := lowerMarkdownFile(t, filepath.Join("fixtures", "examples", "order-examples.tei.md"))
	path := filepath.Join(t.TempDir(), "no-examples.tei.md")
	const source = "```tei\nnamespace sales\n```\n\n# A document with no example mark\n\n| rule | answer |\n| --- | --- |\n| x | y |\n"
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	code, err := sh.Execute(":check " + path)
	if code != ShellError || err == nil || !strings.Contains(err.Error(), "carries no example tables") {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	if strings.Contains(out.String(), "ok 0 checks") {
		t.Fatalf("out = %s", out.String())
	}
}

// A table that exists but states no expected answer is refused by the product
// table parser, not by this shell guard. Pin that the shell reports the refusal
// instead of treating the file as successfully checked.
func TestShellCheckRefusesAnItemOnlyExampleTable(t *testing.T) {
	w, _ := lowerMarkdownFile(t, filepath.Join("fixtures", "examples", "order-examples.tei.md"))
	path := filepath.Join(t.TempDir(), "item-only.tei.md")
	const source = "```tei\nnamespace sales\n```\n\n<!-- tei: example of sales.order_line -->\n| lineNumber | quantity |\n| --- | --- |\n| 1 | 3 |\n"
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	code, err := sh.Execute(":check " + path)
	if code != ShellError || err == nil || !strings.Contains(err.Error(), "states no expected answer") {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	if strings.Contains(out.String(), "ok 0 checks") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestShellCheckExamplesReportsTypedCellDiagnosticsWithFile(t *testing.T) {
	definitions := `namespace sales
data OrderLine
  attribute quantity std.integer
rule sales.order_line.quantity_positive
  sales.order_line.quantity is positive
`
	workspace, err := lowerSource(t, definitions)
	if err != nil {
		t.Fatal(err)
	}
	const path = "semantic/sales/bad-examples.tei.md"
	table := "<!-- tei: example of sales.order_line -->\n| quantity | sales.order_line.quantity_positive |\n| --- | --- |\n| three | satisfied |\n"
	tables, err := ReadExamplesFile(path, table)
	if err != nil {
		t.Fatal(err)
	}
	workspace.AttachExamples(tables)
	var out bytes.Buffer
	shell := &Shell{Workspace: workspace, Out: &out, Rows: Rows{}}
	code, err := shell.Execute(":check-examples")
	if err != nil || code != ShellError || !strings.Contains(out.String(), path+":4:3: E_EXAMPLE_CELL:") {
		t.Fatalf("code=%d err=%v output=%q", code, err, out.String())
	}
}

func TestShellCheckExamplesReportsLoadedMismatchSource(t *testing.T) {
	path := filepath.Join("fixtures", "examples", "order-examples-wrong.tei.md")
	workspace, _ := lowerMarkdownFile(t, path)
	var out bytes.Buffer
	shell := &Shell{Workspace: workspace, Out: &out, Rows: Rows{}}
	code, err := shell.Execute(":check-examples")
	want := path + ":17:11: mismatch rule=sales.order_line.quantity_positive row=1 expected=not-satisfied got=satisfied"
	if err != nil || code != ShellFalse || !strings.Contains(out.String(), want) {
		t.Fatalf("code=%d err=%v output=%q", code, err, out.String())
	}
}

func TestShellCheckRequiresAnArgument(t *testing.T) {
	w, _ := lowerMarkdownFile(t, filepath.Join("fixtures", "examples", "order-examples.tei.md"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":check"); err == nil {
		t.Fatalf("err = nil")
	}
}

func TestShellShowsDataAndTypes(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.order.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show types"); err != nil {
		t.Fatalf("show types: %v", err)
	}
	if !strings.Contains(out.String(), "type sales.order_id symbol=OrderId kind=alias underlying=std.identifier") {
		t.Fatalf("type line missing:\n%s", out.String())
	}
	out.Reset()
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	if !strings.Contains(out.String(), "data sales.order_line symbol=OrderLine") ||
		!strings.Contains(out.String(), "attributes=") {
		t.Fatalf("data line missing:\n%s", out.String())
	}
}

func TestShellShowsMappings(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
map qty as sales.order_line.quantity
rule sales.order_line.quantity_positive
  attribute qty
  is positive
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show mappings"); err != nil {
		t.Fatalf("show mappings: %v", err)
	}
	if !strings.Contains(out.String(), "alias qty -> sales.order_line.quantity") {
		t.Fatalf("mapping line missing:\n%s", out.String())
	}
}

func TestShellRowsCommandLoadsSessionRows(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	code, err := sh.Execute(":rows " + filepath.Join("fixtures", "rows.json"))
	if err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "loaded 1 row set(s)") {
		t.Fatalf("out = %s", out.String())
	}
	out.Reset()
	if _, err := sh.Execute(":rows"); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if !strings.Contains(out.String(), "rows sales.order_line count=3 coverage=complete") {
		t.Fatalf("rows summary = %s", out.String())
	}
	// The loaded rows are used by :decide without repeating the file.
	out.Reset()
	code, err = sh.Execute(":decide sales.order_line.quantity_positive")
	if err != nil || code != ShellFalse {
		t.Fatalf("decide code=%d err=%v out=%s", code, err, out.String())
	}
}

func TestShellRunStopsAtQuit(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	input := strings.NewReader(":show data\n:quit\n:show types\n")
	code, err := sh.Run(input)
	if err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "data sales.order_line") {
		t.Fatalf("data missing:\n%s", out.String())
	}
	if strings.Contains(out.String(), "type sales.") {
		t.Fatalf("a command after :quit was executed:\n%s", out.String())
	}
}

func TestShellRunReportsErrorAndContinues(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	input := strings.NewReader(":explode\n:show data\n")
	code, err := sh.Run(input)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if code != ShellError {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(out.String(), "error:") || !strings.Contains(out.String(), "data sales.order_line") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestShellWhyShowsTheRuleFacts(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":why sales.order_line.unit_price_non_negative"); err != nil {
		t.Fatalf("why: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "operator=sales.non_negative implementation=tei.number.non-negative") {
		t.Fatalf("operator/implementation line missing:\n%s", got)
	}
	if !strings.Contains(got, "binding name=value value=sales.order_line.unit_price") {
		t.Fatalf("binding line missing:\n%s", got)
	}
	if !strings.Contains(got, "scope= group-by=") {
		t.Fatalf("scope/group line missing:\n%s", got)
	}
}

func TestShellWhyRefusesAnUnknownRule(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":why sales.nothing"); err == nil {
		t.Fatalf("err = nil")
	}
}

// A digest states which projection it covers: declarations only, roles,
// examples, or all of them. A role change moves the roles digest and leaves the
// namespace digest alone.
func TestShellDigestNamesItsTarget(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	run := func(command string) string {
		var out bytes.Buffer
		sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
		if _, err := sh.Execute(command); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
		return strings.TrimSpace(out.String())
	}
	namespaceBefore := run(":digest namespace")
	rolesBefore := run(":digest roles")
	if !strings.Contains(namespaceBefore, "target=namespace") || !strings.Contains(rolesBefore, "target=roles") {
		t.Fatalf("namespace=%q roles=%q", namespaceBefore, rolesBefore)
	}
	if namespaceBefore == rolesBefore {
		t.Fatalf("namespace and roles digest are identical: %q", namespaceBefore)
	}

	w.Roles = append(w.Roles, RoleBinding{Subject: "sales.order_line", Role: RoleData, Keys: []string{"attribute"}})
	namespaceAfter := run(":digest namespace")
	rolesAfter := run(":digest roles")
	if namespaceAfter != namespaceBefore {
		t.Fatalf("namespace digest moved after a role change: %q -> %q", namespaceBefore, namespaceAfter)
	}
	if rolesAfter == rolesBefore {
		t.Fatalf("roles digest did not move after a role change: %q", rolesAfter)
	}
	if !strings.Contains(run(":digest all"), "target=all") {
		t.Fatalf("all target missing")
	}
}

func TestShellDigestRowsTracksLoadedRows(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":digest rows"); err != nil {
		t.Fatalf("digest rows: %v", err)
	}
	empty := out.String()
	if !strings.Contains(empty, "target=rows") {
		t.Fatalf("out = %s", empty)
	}
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	sh.Rows = rows
	out.Reset()
	if _, err := sh.Execute(":digest rows"); err != nil {
		t.Fatalf("digest rows: %v", err)
	}
	if out.String() == empty {
		t.Fatalf("rows digest did not move: %q", empty)
	}
}

// all covers the Workspace projection; session adds the rows the caller loaded.
func TestShellDigestSessionAddsRows(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":digest session"); err != nil {
		t.Fatalf("digest session: %v", err)
	}
	empty := out.String()
	if !strings.Contains(empty, "target=session") {
		t.Fatalf("out = %s", empty)
	}
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	sh.Rows = rows
	out.Reset()
	if _, err := sh.Execute(":digest session"); err != nil {
		t.Fatalf("digest session: %v", err)
	}
	if out.String() == empty {
		t.Fatalf("session digest did not move with rows: %q", empty)
	}
	out.Reset()
	if _, err := sh.Execute(":digest all"); err != nil {
		t.Fatalf("digest all: %v", err)
	}
	all := out.String()
	if strings.Contains(all, "target=session") {
		t.Fatalf("all target mixed with session: %s", all)
	}
}

func TestShellDigestRefusesAnUnknownTarget(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":digest everything"); err == nil {
		t.Fatalf("err = nil")
	}
}

func TestShellShowsTypeUnderlyingChain(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
type Base from std.text
type Alias from sales.base
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show types"); err != nil {
		t.Fatalf("show types: %v", err)
	}
	if !strings.Contains(out.String(), "chain=sales.alias->sales.base->std.text") {
		t.Fatalf("chain missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "chain=sales.base->std.text") {
		t.Fatalf("base chain missing:\n%s", out.String())
	}
}

func TestShellShowsAttributeTypeChain(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.order.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show data"); err != nil {
		t.Fatalf("show data: %v", err)
	}
	if !strings.Contains(out.String(), "attribute sales.order.order_id type=sales.order_id chain=sales.order_id->std.identifier") {
		t.Fatalf("alias chain missing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "attribute sales.order_line.line_number type=std.integer chain=std.integer") {
		t.Fatalf("standard chain missing:\n%s", out.String())
	}
}

func TestShellRowsReportsAbsentCells(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":rows fixtures/rows.json"); err != nil {
		t.Fatalf("rows: %v", err)
	}
	out.Reset()
	if _, err := sh.Execute(":rows"); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if !strings.Contains(out.String(), "count=3 coverage=complete absent=1 unread=0 form=array") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestShellRowsReportsTheJSONForm(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows, err := ParseRows([]byte(`{"sales.order_line":{"rows":[{"sales.order_line.quantity":3}]}}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	if _, err := sh.Execute(":rows"); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if !strings.Contains(out.String(), "form=coverage") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestShellDecideManyReturnsTheHeaviestResult(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Pair
  attribute left std.decimal
  attribute right std.decimal
rule sales.pair.left_positive:
  sales.pair.left is positive
rule sales.pair.right_positive:
  sales.pair.right is positive
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"sales.pair": RowSet{Rows: []Row{{
		"sales.pair.left":  {Kind: ValueNumber, Number: 3},
		"sales.pair.right": {Kind: ValueNumber, Number: -1},
	}}, Coverage: CoverageComplete}}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	code, err := sh.Execute(":decide-many sales.pair.left_positive sales.pair.right_positive")
	if err != nil {
		t.Fatalf("decide-many: %v", err)
	}
	if code != ShellFalse {
		t.Fatalf("code = %d", code)
	}
	if strings.Count(out.String(), `"rule":`) != 2 {
		t.Fatalf("out = %s", out.String())
	}
	if !strings.Contains(out.String(), `"state":"not-satisfied"`) || !strings.Contains(out.String(), `"state":"satisfied"`) {
		t.Fatalf("out = %s", out.String())
	}
}

func TestShellDecideManyRefusesAnUnknownRule(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Pair
  attribute left std.decimal
rule sales.pair.left_positive:
  sales.pair.left is positive
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":decide-many sales.pair.left_positive sales.nothing"); err == nil {
		t.Fatalf("err = nil")
	}
}

func TestShellHelpListsEveryCommand(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":help"); err != nil {
		t.Fatalf("help: %v", err)
	}
	for _, want := range []string{":show", ":why", ":check-roles", ":check-references", ":check-rows", ":rows", ":rows-csv", ":load", ":decide", ":decide-many", ":check", ":check-examples", ":digest", ":quit"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("help omits %s:\n%s", want, out.String())
		}
	}
}

func TestShellDecideUsesLoadedRowsByDefault(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.satisfied.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	code, err := sh.Execute(":decide sales.order_line.quantity_positive")
	if err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	var d Decision
	if err := json.Unmarshal([]byte(strings.TrimSpace(out.String())), &d); err != nil {
		t.Fatalf("decision json: %v", err)
	}
	if d.State != StateSatisfied {
		t.Fatalf("decision = %+v", d)
	}
}

// TestShellExplainShowsTheReviewPacket drives :explain on the one-concept
// fixture and checks the packet a first-time reviewer reads: the namespace,
// the rule with its operator and implementation, and the check list. The
// expected substrings are written here, not derived from the renderer.
func TestShellExplainShowsTheReviewPacket(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("fixtures", "one-concept.dsl"))
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := LowerSource("one-concept.dsl", data)
	if err != nil {
		t.Fatal(err)
	}
	shell := &Shell{Workspace: workspace, Out: &bytes.Buffer{}}
	exit, err := shell.Execute(":explain")
	if err != nil || exit != ShellOK {
		t.Fatalf("exit=%v err=%v", exit, err)
	}
	packet := shell.Out.(*bytes.Buffer).String()
	for _, want := range []string{
		"namespace: `demo`",
		"## Rules",
		"## What to check before accepting",
	} {
		if !strings.Contains(packet, want) {
			t.Errorf("packet lacks %q", want)
		}
	}
}

func TestShellExplainReadsMarkdownTables(t *testing.T) {
	var out bytes.Buffer
	shell := &Shell{Out: &out}
	exit, err := shell.Execute(":explain " + filepath.Join("fixtures", "data-table.tei.md"))
	if exit != ShellOK || err != nil {
		t.Fatalf("exit=%v err=%v\n%s", exit, err, out.String())
	}
	for _, want := range []string{"| 3 | 16 | `data` |", "`sales.order_line`"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("packet lacks %q:\n%s", want, out.String())
		}
	}
}

func TestShellExplainKeepsMarkdownCellDiagnostic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.tei.md")
	source := "<!-- tei: data D in demo -->\n| attribute | type |\n| --- | --- |\n| a | string |\n"
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	shell := &Shell{Out: &out}
	exit, _ := shell.Execute(":explain " + path)
	if exit != ShellError || !strings.Contains(out.String(), "| 4 | 7 | `E_DATA_TABLE_PARSE` |") {
		t.Fatalf("exit=%v packet:\n%s", exit, out.String())
	}
}

// TestShellExplainARefusedFileKeepsTheDiagnostics drives :explain on a refused
// source file: the packet is printed and the command reports the refusal, so
// the reviewer sees where the source broke without a second run.
func TestShellExplainARefusedFileKeepsTheDiagnostics(t *testing.T) {
	authored, err := os.ReadFile(filepath.Join("fixtures", "one-concept.dsl"))
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := LowerSource("one-concept.dsl", authored)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "broken.dsl")
	if err := os.WriteFile(path, []byte("namespace demo\n\ndata D\n  attribute a std.text bogus\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	shell := &Shell{Workspace: workspace, Out: &bytes.Buffer{}}
	exit, err := shell.Execute(":explain " + path)
	if exit != ShellError {
		t.Fatalf("exit=%v", exit)
	}
	packet := shell.Out.(*bytes.Buffer).String()
	if !strings.Contains(packet, "## Diagnostics") {
		t.Fatalf("packet lacks diagnostics:\n%s", packet)
	}
	if err != nil && !strings.Contains(err.Error(), "refused") {
		t.Fatalf("err=%v", err)
	}
}
