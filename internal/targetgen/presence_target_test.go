package targetgen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tei/internal/targetgen"
)

func TestPresenceWorkspaceBecomesARunnableApplication(t *testing.T) {
	root := fixtureRoot(t, "within")
	manifest := filepath.Join(root, "tei.workspace.yaml")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, append(raw, "\n  - operator: sales.is_present\n    use: tei.presence.is-present\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	const rule = "sales.order_line.max_present"
	const doc = "```tei\nnamespace sales\n\n" +
		"operator sales.is_present:\n  takes value: presence\n\n" +
		"rule " + rule + ":\n" +
		"  sales.order_line.max_quantity is sales.is_present\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "presence.tei.md"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}

	app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: []string{rule}})
	if err != nil {
		t.Fatal(err)
	}
	if len(app.Rules) != 1 || !app.Rules[0].Presence || app.Rules[0].Attribute != "sales.order_line.max_quantity" {
		t.Fatalf("unexpected selected rules: %+v", app.Rules)
	}
	dir := t.TempDir()
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app, Dir: filepath.Join(dir, "build"), ModulePath: "example.com/presence",
	})
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "app.exe")
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, input, want string }{
		{"present", `{"sales.order_line.max_quantity":"2"}`, "satisfied"},
		{"null", `{"sales.order_line.max_quantity":null}`, "not-satisfied"},
		{"not fetched", `{}`, "undecided"},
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
