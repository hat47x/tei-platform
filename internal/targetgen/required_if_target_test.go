package targetgen_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tei/internal/codegen/presenceexpectations"
	"tei/internal/targetgen"
)

// The dispatch-reasons example is a real business Workspace with one
// required-if rule; the Go target now lowers it, so the generated application
// must give the same answer in record mode and explain it over HTTP.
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
	addr := freeAddress(t)
	server := exec.Command(binary, "-serve")
	server.Env = append(os.Environ(), "TEI_TARGET_ADDR="+addr)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = server.Process.Kill()
		_ = server.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatal(err)
	}

	// Reuse the evaluator's authored cases. Only the field names and sample
	// values change when the same rule is applied to shipments.
	const trigger, required = "dispatch.shipment.held_on", "dispatch.shipment.hold_reason"
	fields := map[string]string{"sales.order_line.discount": trigger, "sales.order_line.discount_reason": required}
	client := http.Client{Timeout: 5 * time.Second}
	for _, tc := range presenceexpectations.Cases() {
		t.Run(tc.Name, func(t *testing.T) {
			row := map[string]any{}
			put := func(name, state, value string) {
				switch state {
				case "present":
					row[name] = value
				case "NULL":
					row[name] = nil
				case "?": // Not fetched: the key is absent.
				default:
					t.Fatalf("unknown presence state %q", state)
				}
			}
			put(trigger, tc.Trigger, "2026-04-02")
			put(required, tc.Required, "customs inspection")
			input, err := json.Marshal(row)
			if err != nil {
				t.Fatal(err)
			}
			answer, reason := tc.WantResult, ""
			if tc.WantUndecided != "" {
				answer = "undecided"
				reason = tc.WantUndecided + " (attribute " + fields[tc.WantAbout] + ")"
			}
			record := filepath.Join(t.TempDir(), "record.json")
			if err := os.WriteFile(record, input, 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(binary, record).CombinedOutput()
			if want := rule + ":" + answer + "\n"; err != nil || string(out) != want {
				t.Fatalf("got %q (%v), want %q", out, err, want)
			}
			resp, err := client.Post("http://"+addr+"/evaluate?reasons=1", "application/json", bytes.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			var got struct{ Answers, Reasons map[string]string }
			if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK || got.Answers[rule] != answer || got.Reasons[rule] != reason {
				t.Fatalf("HTTP %d: %+v, want %q with reason %q", resp.StatusCode, got, answer, reason)
			}
		})
	}
}
