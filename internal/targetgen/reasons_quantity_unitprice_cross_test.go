package targetgen_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tei/internal/targetgen"
)

// Quantity and unit price rules live in one generated application. With
// /evaluate?reasons=1 each undecided answer must name its own Attribute and
// its own state (value-null or value-not-fetched), so the two must not be
// swapped. Every expectation below is written by hand from the input state,
// not copied from the application's output.
func TestReasonsCrossQuantityAndUnitPrice(t *testing.T) {
	const (
		quantity  = "sales.order_line.quantity"
		unitPrice = "sales.order_line.unit_price"
		qtyRule   = "sales.order_line.quantity_positive"
		positive  = "sales.order_line.unit_price_positive"
		nonneg    = "sales.order_line.unit_price_non_negative"
		qtyNull   = "value-null (attribute " + quantity + ")"
		qtyUnread = "value-not-fetched (attribute " + quantity + ")"
		priceNull = "value-null (attribute " + unitPrice + ")"
		priceMiss = "value-not-fetched (attribute " + unitPrice + ")"
	)
	type want struct{ qty, qtyReason, positivePrice, nonnegativePrice, priceReason string }
	cases := []struct {
		name string
		row  map[string]any // an absent key means "not fetched"
		want want
	}{
		{"quantity NULL, unit price 5", map[string]any{quantity: nil, unitPrice: "5"},
			want{"undecided", qtyNull, "satisfied", "satisfied", ""}},
		{"quantity 5, unit price NULL", map[string]any{quantity: "5", unitPrice: nil},
			want{"satisfied", "", "undecided", "undecided", priceNull}},
		{"quantity NULL, unit price not fetched", map[string]any{quantity: nil},
			want{"undecided", qtyNull, "undecided", "undecided", priceMiss}},
		{"quantity not fetched, unit price NULL", map[string]any{unitPrice: nil},
			want{"undecided", qtyUnread, "undecided", "undecided", priceNull}},
		{"both NULL", map[string]any{quantity: nil, unitPrice: nil},
			want{"undecided", qtyNull, "undecided", "undecided", priceNull}},
		{"both not fetched", map[string]any{},
			want{"undecided", qtyUnread, "undecided", "undecided", priceMiss}},
		{"both positive", map[string]any{quantity: "5", unitPrice: "5"},
			want{"satisfied", "", "satisfied", "satisfied", ""}},
		{"quantity positive, unit price zero", map[string]any{quantity: "5", unitPrice: "0"},
			want{"satisfied", "", "not-satisfied", "satisfied", ""}},
		{"quantity NULL, unit price zero", map[string]any{quantity: nil, unitPrice: "0"},
			want{"undecided", qtyNull, "not-satisfied", "satisfied", ""}},
		{"quantity zero, unit price NULL", map[string]any{quantity: "0", unitPrice: nil},
			want{"not-satisfied", "", "undecided", "undecided", priceNull}},
		{"quantity not fetched, unit price negative", map[string]any{unitPrice: "-1"},
			want{"undecided", qtyUnread, "not-satisfied", "not-satisfied", ""}},
		{"both negative", map[string]any{quantity: "-1", unitPrice: "-1"},
			want{"not-satisfied", "", "not-satisfied", "not-satisfied", ""}},
	}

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
	order += "\nvalidation " + qtyRule + " positive {\n    attribute " + quantity + "\n}\n" +
		"\nvalidation " + positive + " positive {\n    attribute " + unitPrice + "\n}\n"
	write(orderPath, order)
	// The second-change rule is the non-negative one; it needs its Operator
	// and implementation choice, exactly as in the second-change test.
	write(filepath.Join(root, "semantic", "rewrite-unit-price.tei.md"),
		read(filepath.Join(repositoryRoot(t), "testdata", "destination-order-change", "edit", "rewrite-unit-price.tei.md")))
	manifestPath := filepath.Join(root, "tei.workspace.yaml")
	write(manifestPath, strings.TrimRight(read(manifestPath), "\r\n")+"\n  - operator: sales.non_negative\n    use: tei.number.non-negative\n")

	for _, variant := range []struct{ name, unitRule string }{
		{"positive", positive}, {"non-negative", nonneg},
	} {
		t.Run(variant.name, func(t *testing.T) {
			app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: []string{qtyRule, variant.unitRule}})
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			built, err := targetgen.Build(targetgen.BuildOptions{
				Generation: app, Dir: filepath.Join(dir, "build"), ModulePath: "example.com/reasons-cross",
			})
			if err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(dir, "app")
			if os.PathSeparator == '\\' {
				binary += ".exe"
			}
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
			client := http.Client{Timeout: 5 * time.Second}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					input, err := json.Marshal(tc.row)
					if err != nil {
						t.Fatal(err)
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
					if resp.StatusCode != http.StatusOK {
						t.Fatalf("HTTP %d: %+v", resp.StatusCode, got)
					}
					if got.Answers[qtyRule] != tc.want.qty || got.Reasons[qtyRule] != tc.want.qtyReason {
						t.Errorf("quantity rule: got %q / %q, want %q / %q",
							got.Answers[qtyRule], got.Reasons[qtyRule], tc.want.qty, tc.want.qtyReason)
					}
					wantPrice := tc.want.positivePrice
					if variant.unitRule == nonneg {
						wantPrice = tc.want.nonnegativePrice
					}
					if got.Answers[variant.unitRule] != wantPrice || got.Reasons[variant.unitRule] != tc.want.priceReason {
						t.Errorf("unit price rule: got %q / %q, want %q / %q",
							got.Answers[variant.unitRule], got.Reasons[variant.unitRule], wantPrice, tc.want.priceReason)
					}
					if len(got.Answers) != 2 {
						t.Errorf("unexpected answer set: %+v", got.Answers)
					}
					for rule := range got.Reasons {
						if rule != qtyRule && rule != variant.unitRule {
							t.Errorf("reason for an unselected rule: %q", rule)
						}
					}
				})
			}
		})
	}
}
