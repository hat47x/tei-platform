package targetgen_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/targetgen"
)

// installPresenceWorkspace copies the reference Workspace and adds the four
// presence row operators and their implementation selection.
func installPresenceWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join("..", "..", "reference", "workspace"), root)
	document := "# 値を持つ行の有無\n\n```tei\n" +
		"namespace sales\n\n" +
		"operator sales.every_present:\n" +
		"  takes value: presence of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.every_absent:\n" +
		"  takes value: presence of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.some_present:\n" +
		"  takes value: presence of each row\n" +
		"  confirms on some rows\n\n" +
		"operator sales.some_absent:\n" +
		"  takes value: presence of each row\n" +
		"  confirms on some rows\n\n" +
		"rule sales.order.lines.every_line_present:\n" +
		"  sales.order_line.shipped_on is sales.every_present per sales.order.lines\n\n" +
		"rule sales.order.lines.every_line_absent:\n" +
		"  sales.order_line.shipped_on is sales.every_absent per sales.order.lines\n\n" +
		"rule sales.order.lines.some_line_present:\n" +
		"  sales.order_line.shipped_on is sales.some_present per sales.order.lines\n\n" +
		"rule sales.order.lines.some_line_absent:\n" +
		"  sales.order_line.shipped_on is sales.some_absent per sales.order.lines\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-presence-row.tei.md"), []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "tei.workspace.yaml")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	addition := "  - operator: sales.every_present\n    use: tei.presence.every-present\n" +
		"  - operator: sales.every_absent\n    use: tei.presence.every-absent\n" +
		"  - operator: sales.some_present\n    use: tei.presence.some-present\n" +
		"  - operator: sales.some_absent\n    use: tei.presence.some-absent\n"
	if err := os.WriteFile(manifest, []byte(string(data)+addition), 0o644); err != nil {
		t.Fatal(err)
	}
	applicationPath := filepath.Join(root, "applications", "order-entry", "application.tei")
	application, err := os.ReadFile(applicationPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	edited := strings.Replace(string(application), anchor,
		anchor+
			"    uses validation sales.order.lines.every_line_present\n"+
			"    uses validation sales.order.lines.every_line_absent\n"+
			"    uses validation sales.order.lines.some_line_present\n"+
			"    uses validation sales.order.lines.some_line_absent\n", 1)
	if edited == string(application) {
		t.Fatalf("%s has no anchored uses validation", applicationPath)
	}
	if err := os.WriteFile(applicationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestTheGeneratedApplicationAnswersPresenceRowOperators reads real rows and
// answers the four presence operators from the same declared read. Order 4201
// holds a line whose shipped_on is NULL, 4202 holds one with a day, and 4203
// has no lines.
func TestTheGeneratedApplicationAnswersPresenceRowOperators(t *testing.T) {
	root := installPresenceWorkspace(t)
	db := realReaderDatabase(t)
	for _, statement := range []string{
		`drop table if exists public.order_lines`,
		`create table public.order_lines (
			order_line_id bigint primary key,
			order_id bigint not null,
			line_number bigint not null,
			item_code varchar not null,
			quantity numeric not null,
			unit_price numeric not null,
			shipped_on date
		)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("prepare order_lines: %v", err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines`) })
	for _, row := range []struct {
		id, order, line int
		shippedOn       any
	}{
		{1, 4201, 1, nil},
		{2, 4202, 1, "2026-04-01"},
	} {
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
			values ($1, $2, $3, 'M-100', 1, 10, $4)`,
			row.id, row.order, row.line, row.shippedOn); err != nil {
			t.Fatalf("insert order_line %d: %v", row.id, err)
		}
	}

	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order.lines.every_line_present",
			"sales.order.lines.every_line_absent",
			"sales.order.lines.some_line_present",
			"sales.order.lines.some_line_absent",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(app.Rules) != 4 {
		t.Fatalf("lowered %d rules, expected four presence row operators", len(app.Rules))
	}
	for _, rule := range app.Rules {
		if !rule.RowComparison {
			t.Fatalf("rule %s is not a row comparison: %+v", rule.ID, rule)
		}
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/presence-row-app",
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

	addr := freeAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+addr,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the development server: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the server did not answer: %v\n%s", err, stderr.String())
	}

	for _, c := range []struct {
		order, everyPresent, everyAbsent, somePresent, someAbsent string
	}{
		{"4201", "not-satisfied", "satisfied", "not-satisfied", "satisfied"},
		{"4202", "satisfied", "not-satisfied", "satisfied", "not-satisfied"},
		{"4203", "satisfied", "satisfied", "not-satisfied", "not-satisfied"},
	} {
		response, err := http.Get("http://" + addr + "/relations?order_id=" + c.order)
		if err != nil {
			t.Fatalf("order %s: %v", c.order, err)
		}
		var body struct {
			Coverage string            `json:"coverage"`
			Answers  map[string]string `json:"answers"`
			Reasons  map[string]string `json:"reasons"`
		}
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			response.Body.Close()
			t.Fatalf("order %s: %v", c.order, err)
		}
		response.Body.Close()
		if body.Coverage != "complete" {
			t.Fatalf("order %s coverage=%q, want complete", c.order, body.Coverage)
		}
		for rule, want := range map[string]string{
			"sales.order.lines.every_line_present": c.everyPresent,
			"sales.order.lines.every_line_absent":  c.everyAbsent,
			"sales.order.lines.some_line_present":  c.somePresent,
			"sales.order.lines.some_line_absent":   c.someAbsent,
		} {
			if got := body.Answers[rule]; got != want {
				t.Fatalf("order %s %s=%q, independently expected %q (answers=%v reasons=%v)",
					c.order, rule, got, want, body.Answers, body.Reasons)
			}
		}
		if len(body.Reasons) != 0 {
			t.Fatalf("order %s decided answers carry reasons: %v", c.order, body.Reasons)
		}
	}
}
