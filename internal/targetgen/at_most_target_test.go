package targetgen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

func TestAtMostWorkspaceBecomesARunnableApplication(t *testing.T) {
	root := fixtureRoot(t, "within")
	manifest := filepath.Join(root, "tei.workspace.yaml")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, append(raw, "\n  - operator: sales.at_most\n    use: tei.number.at-most\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	const rule = "sales.order_line.quantity_at_most_limit"
	const doc = "```tei\nnamespace sales\n\n" +
		"operator sales.at_most:\n  takes value: number\n  takes limit: number\n\n" +
		"rule " + rule + ":\n" +
		"  sales.order_line.quantity is sales.at_most limit: sales.order_line.max_quantity\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "at-most.tei.md"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(root, "semantic", "order.tei")
	raw, err = os.ReadFile(model)
	if err != nil {
		t.Fatal(err)
	}
	source := strings.Replace(string(raw), "attribute maxQuantity type std.decimal", "attribute maxQuantity type std.integer", 1)
	if err := os.WriteFile(model, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}

	app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: []string{rule}})
	if err != nil {
		t.Fatal(err)
	}
	if len(app.Rules) != 1 || app.Rules[0].LimitAttribute != "sales.order_line.max_quantity" ||
		app.Rules[0].LimitAttributeType != "std.integer" {
		t.Fatalf("unexpected selected rules: %+v", app.Rules)
	}
	dir := t.TempDir()
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app, Dir: filepath.Join(dir, "build"), ModulePath: "example.com/at-most",
	})
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "app.exe")
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, input, want string }{
		{"below", `{"sales.order_line.quantity":"1.5","sales.order_line.max_quantity":"2"}`, "satisfied"},
		{"equal", `{"sales.order_line.quantity":"2.0","sales.order_line.max_quantity":"2"}`, "satisfied"},
		{"above", `{"sales.order_line.quantity":"2.5","sales.order_line.max_quantity":"2"}`, "not-satisfied"},
		{"missing value", `{"sales.order_line.max_quantity":"2"}`, "undecided"},
		{"missing limit", `{"sales.order_line.quantity":"1.5"}`, "undecided"},
		{"null value", `{"sales.order_line.quantity":null,"sales.order_line.max_quantity":"2"}`, "undecided"},
		{"null limit", `{"sales.order_line.quantity":"1.5","sales.order_line.max_quantity":null}`, "undecided"},
		{"invalid integer limit", `{"sales.order_line.quantity":"1.5","sales.order_line.max_quantity":"2.5"}`, "undecided"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := filepath.Join(t.TempDir(), "record.json")
			if err := os.WriteFile(record, []byte(tc.input), 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(binary, record).CombinedOutput()
			if want := rule + ":" + tc.want + "\n"; err != nil || string(out) != want {
				t.Fatalf("got %q (%v), want %q", out, err, want)
			}
		})
	}
}
