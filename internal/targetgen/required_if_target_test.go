package targetgen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tei/internal/targetgen"
)

// The dispatch-reasons example is a real business Workspace with one
// required-if rule; the Go target now lowers it, so the generated application
// must answer the example's own cases in record mode.
func TestRequiredIfWorkspaceBecomesARunnableApplication(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "dispatch-reasons")
	const rule = "dispatch.shipment.hold_reason_required"
	app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: []string{rule}})
	if err != nil {
		t.Fatal(err)
	}
	if len(app.Rules) != 1 || !app.Rules[0].RequiredIf ||
		app.Rules[0].ComparedAttribute != "dispatch.shipment.held_on" ||
		app.Rules[0].ComparedAttributeType != "std.date" {
		t.Fatalf("unexpected selected rules: %+v", app.Rules)
	}
	dir := t.TempDir()
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app, Dir: filepath.Join(dir, "build"), ModulePath: "example.com/required-if",
	})
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "app.exe")
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, input, want string }{
		{"held with a reason", `{"dispatch.shipment.held_on":"2026-04-02","dispatch.shipment.hold_reason":"customs inspection"}`, "satisfied"},
		{"held without a reason", `{"dispatch.shipment.held_on":"2026-04-02","dispatch.shipment.hold_reason":null}`, "not-satisfied"},
		{"not held and no reason", `{"dispatch.shipment.held_on":null,"dispatch.shipment.hold_reason":null}`, "satisfied"},
		{"not held with a reason", `{"dispatch.shipment.held_on":null,"dispatch.shipment.hold_reason":"wrong address"}`, "satisfied"},
		{"held but the reason was not fetched", `{"dispatch.shipment.held_on":"2026-04-02"}`, "undecided"},
		{"neither was fetched", `{}`, "undecided"},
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
