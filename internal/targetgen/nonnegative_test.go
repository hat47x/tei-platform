package targetgen_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/nonnegativeexpectations"
	"tei/internal/targetgen"
)

// The second-change Source is used without rewriting its operator or rule.
// Add it to a small existing Workspace with a positive rule on the same
// Attribute; the generated checks must coexist and disagree only at zero.
func TestSecondChangeNonNegativeBecomesRunnableGo(t *testing.T) {
	root := fixtureRoot(t, "within")
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	orderPath := filepath.Join(root, "semantic", "order.tei")
	order := read(orderPath)
	const anchor = "    attribute quantity type std.decimal"
	if strings.Count(order, anchor) != 1 {
		t.Fatal("unexpected order fixture")
	}
	order = strings.Replace(order, anchor, anchor+"\n    attribute unitPrice type std.decimal", 1)
	order += "\nvalidation sales.order_line.unit_price_positive positive {\n    attribute sales.order_line.unit_price\n}\n"
	write(orderPath, order)
	rewrite := read(filepath.Join(repositoryRoot(t), "testdata", "destination-order-change", "edit", "rewrite-unit-price.tei.md"))
	write(filepath.Join(root, "semantic", "rewrite-unit-price.tei.md"), rewrite)
	manifestPath := filepath.Join(root, "tei.workspace.yaml")
	manifest := read(manifestPath)
	write(manifestPath, strings.TrimRight(manifest, "\r\n")+"\n  - operator: sales.non_negative\n    use: tei.number.non-negative\n")

	const (
		attribute   = "sales.order_line.unit_price"
		nonnegative = "sales.order_line.unit_price_non_negative"
		positive    = "sales.order_line.unit_price_positive"
	)
	opts := targetgen.Options{Root: root, Rules: []string{nonnegative, positive}}
	app, err := targetgen.Generate(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(app.Rules) != 2 || app.Rules[0].ID != nonnegative || app.Rules[0].Kind != "operator" ||
		app.Rules[0].HighAttribute != "" || app.Rules[1].ID != positive || app.Rules[0].File == app.Rules[1].File {
		t.Fatalf("unexpected generated rules: %+v", app.Rules)
	}
	// Default selection must not silently omit the non-negative rule.
	all, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, rule := range all.Rules {
		if rule.ID == nonnegative {
			found = true
		}
	}
	if !found {
		t.Fatal("default generation omitted the non-negative rule")
	}

	build := func(t *testing.T, generation targetgen.Application) string {
		t.Helper()
		built, err := targetgen.Build(targetgen.BuildOptions{
			Generation: generation,
			Dir:        filepath.Join(t.TempDir(), "build"),
			ModulePath: "example.com/second-change",
		})
		if err != nil {
			t.Fatal(err)
		}
		binary := filepath.Join(t.TempDir(), "app")
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
			t.Fatal(err)
		}
		return binary
	}
	binary := build(t, app)
	run := func(t *testing.T, binary string, row map[string]any) string {
		t.Helper()
		raw, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "record.json")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(binary, path).CombinedOutput()
		if err != nil {
			t.Fatalf("run generated application: %v\n%s", err, output)
		}
		return string(output)
	}
	for _, tc := range nonnegativeexpectations.Cases() {
		t.Run(tc.Name, func(t *testing.T) {
			row := map[string]any{}
			switch tc.Value {
			case "NULL":
				row[attribute] = nil
			case "?":
			default:
				row[attribute] = tc.Value
			}
			want := tc.WantResult
			if tc.WantUndecided != "" {
				// The Go caller exposes the result, not the reason.
				want = "undecided"
			}
			got := run(t, binary, row)
			if !strings.HasPrefix(got, nonnegative+":"+want+"\n") {
				t.Fatalf("shared table: got %q, want %s", got, want)
			}
		})
	}
	for _, tc := range []struct {
		value, nonnegative, positive string
	}{
		{"100", "satisfied", "satisfied"},
		{"0", "satisfied", "not-satisfied"},
		{"-15", "not-satisfied", "not-satisfied"},
	} {
		want := nonnegative + ":" + tc.nonnegative + "\n" + positive + ":" + tc.positive + "\n"
		if got := run(t, binary, map[string]any{attribute: tc.value}); got != want {
			t.Fatalf("%s: got %q, want %q", tc.value, got, want)
		}
	}
	// The default application must also build and run with both call shapes
	// in one binary, not just produce a list of selected Rules.
	mixed := build(t, all)
	const quantity = "sales.order_line.quantity"
	const maximum = "sales.order_line.max_quantity"
	const within = "sales.order_line.quantity_within_limit"
	const strict = "sales.order_line.quantity_within_limit_strict"
	const unitAnswers = nonnegative + ":satisfied\n" + positive + ":not-satisfied\n"
	const unknownUnitAnswers = nonnegative + ":undecided\n" + positive + ":undecided\n"
	const validBounds = within + ":satisfied\n" + strict + ":satisfied\n"
	for _, tc := range []struct {
		name string
		row  map[string]any
		want string
	}{
		{"bounds present", map[string]any{attribute: "0", quantity: "5", maximum: "10"}, within + ":satisfied\n" + strict + ":satisfied\n" + unitAnswers},
		{"only unit price negative", map[string]any{attribute: "-15", quantity: "5", maximum: "10"}, within + ":satisfied\n" + strict + ":satisfied\n" + nonnegative + ":not-satisfied\n" + positive + ":not-satisfied\n"},
		{"only unit price null", map[string]any{attribute: nil, quantity: "5", maximum: "10"}, validBounds + unknownUnitAnswers},
		{"only unit price unread", map[string]any{quantity: "5", maximum: "10"}, validBounds + unknownUnitAnswers},
		{"only unit price invalid", map[string]any{attribute: "invalid", quantity: "5", maximum: "10"}, validBounds + unknownUnitAnswers},
		{"null bound", map[string]any{attribute: "0", quantity: "5", maximum: nil}, within + ":not-satisfied\n" + strict + ":undecided\n" + unitAnswers},
		{"unread bound", map[string]any{attribute: "0", quantity: "5"}, within + ":undecided\n" + strict + ":undecided\n" + unitAnswers},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := run(t, mixed, tc.row); got != tc.want {
				t.Fatalf("mixed rules: got %q, want %q", got, tc.want)
			}
		})
	}
	// The name is not the implementation selection.
	current := read(manifestPath)
	write(manifestPath, strings.Replace(current, "use: tei.number.non-negative", "use: tei.number.non-zero", 1))
	if _, err := targetgen.Generate(targetgen.Options{Root: root, Rules: []string{nonnegative}}); err == nil {
		t.Fatal("the non-negative name was accepted with another implementation")
	}
}
