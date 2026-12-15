package targetgen_test

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// viewAnswer is what `tei view` reports for one row: the Rules it decided and
// the answer it gave for each.
type viewAnswer struct {
	Application string                       `json:"application"`
	Pattern     string                       `json:"pattern"`
	Environment string                       `json:"environment"`
	PerRow      map[string]map[string]string `json:"perRow"`
	Rows        []struct {
		Key    string `json:"key"`
		Fields map[string]struct {
			State string      `json:"state"`
			Value interface{} `json:"value"`
		} `json:"fields"`
	} `json:"rows"`
}

// The generated application and the product's own read path must agree about
// the same rows. The expected answers are decided from the rule text and from
// the rows the test inserted; neither output is read to build them.
//
// This is the check that a single-path test cannot make: the generated reader
// could run the SQL with a different meaning, or decide a Rule differently
// from the product's evaluator, and a test that only compared the generated
// application with a hand-written expectation would still pass.
func TestTheGeneratedApplicationAgreesWithTheProductReadPath(t *testing.T) {
	db := realReaderDatabase(t)
	const orderID = "1001"
	if _, err := db.Exec(`drop table if exists public.order_lines`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines`) })
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint not null primary key,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric not null,
		unit_price numeric not null,
		shipped_on date,
		order_id bigint not null
	)`); err != nil {
		t.Fatalf("create the table: %v", err)
	}
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, line_number, item_code, quantity, unit_price, order_id)
		values (7, 20, 'B-200', 0, 250, 1001), (41, 10, 'A-100', 2, 100, 1001),
		       (99, 0, 'C-300', 3, 500, 1002), (23, 0, 'D-400', 0, 150, 1001)`); err != nil {
		t.Fatalf("seed the rows: %v", err)
	}

	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	const quantityRule = "sales.order_line.quantity_positive"
	const numberRule = "sales.order_line.line_number_positive"
	rules := []string{quantityRule, numberRule}
	const readerID = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	app, err := targetgen.Generate(targetgen.Options{
		Root: root, Rules: rules, ReaderID: readerID,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/generated-reader",
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	run := exec.Command(binary, "-read", "order_id="+orderID)
	run.Env = append(os.Environ(), "TEI_TARGET_PG_DSN="+dsn)
	generatedOut, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("the generated application failed: %v\n%s", err, generatedOut)
	}
	// -read prints a position, not a key. For this fixture the declared
	// ORDER BY line_number, order_line_id puts line 0 (key 23), line 10
	// (key 41), then line 20 (key 7), unlike insertion or key order.
	keyAtPosition := map[string]string{"1": "23", "2": "41", "3": "7"}
	generated := map[string]map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(generatedOut)), "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) != 3 {
			t.Fatalf("the generated application printed a line the test does not read: %q", line)
		}
		key, ok := keyAtPosition[parts[0]]
		if !ok {
			t.Fatalf("unexpected generated row position %q", parts[0])
		}
		rule, answer := parts[1], parts[2]
		if generated[key] == nil {
			generated[key] = map[string]string{}
		}
		if _, repeated := generated[key][rule]; repeated {
			t.Fatalf("duplicate generated answer for key %s, rule %s", key, rule)
		}
		generated[key][rule] = answer
	}

	// The product's own read path, over the same connection and environment.
	cli := buildCLI(t)
	view := exec.Command(cli, "view",
		"-workspace", root,
		"-application", "order_entry",
		"-pattern", "order_entry.order_lines",
		"-environment", "development",
		"-input", "order_id="+orderID,
		"-format", "json")
	// view reads through the environment-aware Contract Query path, which
	// takes its connection from this variable.
	view.Env = append(os.Environ(), "TEI_VIEW_PG_DSN="+dsn, "TEI_VIEW_PG_CONFIRM_ISOLATED="+readerRealDBName)
	viewOut, err := view.CombinedOutput()
	if err != nil {
		t.Fatalf("tei view failed: %v\n%s", err, viewOut)
	}
	var envelope struct {
		OK     bool       `json:"ok"`
		Result viewAnswer `json:"result"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(viewOut, &envelope); err != nil {
		t.Fatalf("tei view did not write one envelope: %v\n%s", err, viewOut)
	}
	if !envelope.OK {
		t.Fatalf("tei view reported %+v", envelope.Error)
	}

	// Check both paths against the seed, not just against each other.
	// Key 99 belongs to a different order and must not appear in either path.
	// Key 23 fails both rules, 7 fails only quantity, and 41 passes both.
	// Key 99 fails only line number, so even a same-size substitution
	// cannot mimic any selected row's answers.
	want := map[string]map[string]string{
		"23": {quantityRule: "not-satisfied", numberRule: "not-satisfied"},
		"41": {quantityRule: "satisfied", numberRule: "satisfied"},
		"7":  {quantityRule: "not-satisfied", numberRule: "satisfied"},
	}
	perRow := envelope.Result.PerRow
	if len(generated) != len(want) || len(perRow) != len(want) {
		t.Fatalf("row counts: generated %d, tei view %d, want %d", len(generated), len(perRow), len(want))
	}
	for key, expected := range want {
		if got := generated[key]; !maps.Equal(got, expected) {
			t.Errorf("generated answers for key %s: got %v, want %v", key, got, expected)
		}
		if got := perRow[key]; !maps.Equal(got, expected) {
			t.Errorf("tei view answers for key %s: got %v, want %v", key, got, expected)
		}
	}
}

// buildCLI builds the product's own command binary, because the comparison is
// between the generated application and the shipped CLI.
func buildCLI(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "tei-reader-check")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, "../../cmd/tei")
	build.Dir = "."
	build.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the CLI: %v\n%s", err, output)
	}
	return binary
}
