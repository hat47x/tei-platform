//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/codegen/workspaceinput"
	"tei/internal/core"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

func testWithinViewReader(t *testing.T, root string) {
	t.Helper()
	// The current Go slice supports std.decimal. Use that type for the
	// numeric upper bound in the disposable copy, retaining its SQL mapping.
	path := filepath.Join(root, "semantic", "sales", "order.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	authored := replaceOnce(t, string(raw), "attribute unitPrice type std.money", "attribute unitPrice type std.decimal")
	if err := os.WriteFile(path, []byte(authored), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	const (
		ruleID     = "sales.order_line.quantity_within_price"
		quantityID = "sales.order_line.quantity"
		upperID    = "sales.order_line.unit_price"
	)
	input, err := workspaceinput.PrepareWithin(root, loaded, ruleID, "main")
	if err != nil {
		t.Fatal(err)
	}
	generated, manifest, err := input.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := input.MatchManifestInput(manifest); err != nil {
		t.Fatal(err)
	}
	if len(generated.Trace) != 1 || generated.Trace[0].Attribute != quantityID || generated.Trace[0].WithinHigh != upperID {
		t.Fatalf("unexpected generated reader binding: %+v", generated.Trace)
	}
	files := goemittest.Files(generated)
	files["main.go"] = []byte(fmt.Sprintf(withinViewProbe, generated.Trace[0].Check))
	binary := filepath.Join(t.TempDir(), "within-view-probe")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	goemittest.RunGo(t, goemittest.WriteModule(t, files), "build", "-o", binary, ".")

	calls := 0
	readings := 0
	decider := func(detail *validationread.Detail, rule semantic.Validation, operators validationeval.Operators) (validationread.Decisions, error) {
		if rule.ID != ruleID {
			return detail.Decide(rule, operators)
		}
		calls++
		out := validationread.Decisions{Rule: rule.ID}
		for n := range detail.Len() {
			row, err := detail.Row(n)
			if err != nil {
				return validationread.Decisions{}, err
			}
			values := map[string]withinViewReading{}
			for _, attribute := range []core.CanonicalID{quantityID, upperID} {
				reading, err := row.ReadNumber(attribute)
				if err != nil {
					return validationread.Decisions{}, err
				}
				attempt, known := row.ReadAttempt(attribute)
				if !known || attempt == "" {
					t.Fatalf("missing Read Attempt on row %d, %s", n, attribute)
				}
				v := withinViewReading{State: string(reading.State), Attempt: attempt}
				if reading.Value != nil {
					v.Number = reading.Value.RatString()
				}
				values[string(attribute)] = v
				readings++
			}
			if values[quantityID].Attempt != values[upperID].Attempt {
				t.Fatalf("row %d spans Read Attempts", n)
			}
			answer := decideWithWithinViewProbe(t, binary, values)
			wantReads := []string{quantityID, upperID}
			if values[quantityID].State == "null" {
				wantReads = wantReads[:1]
			}
			if !slices.Equal(answer.Reads, wantReads) {
				t.Fatalf("row %d read %v, want %v", n, answer.Reads, wantReads)
			}
			switch answer.Result {
			case "satisfied", "not-satisfied":
				out.Rows = append(out.Rows, validationeval.Decision{Result: validationeval.Result(answer.Result)})
			case "undecided":
				if answer.Reason != "value-null" || len(answer.Reads) != 1 {
					t.Fatalf("unexpected undecided reason: %+v", answer)
				}
				out.Rows = append(out.Rows, validationeval.Decision{Undecided: &validationeval.Undecided{
					Reason: validationeval.UndecidedValueNull, Attribute: quantityID,
				}})
			default:
				t.Fatalf("unexpected response: %+v", answer)
			}
		}
		return out, nil
	}

	selections := scenarioImplementationSelections(loaded.OperatorImplementations)
	for _, tc := range []struct {
		order string
		want  map[string]string
	}{
		{"1001", map[string]string{"1": "satisfied", "2": "satisfied", "3": "not-satisfied"}},
		{"1003", map[string]string{"6": "undecided"}},
	} {
		args := map[string]string{"order_id": tc.order}
		interpreted, err := readEnvironmentRows(loaded.World, "order_entry", "order_entry.order_lines", "development", args, selections)
		if err != nil {
			t.Fatal(err)
		}
		got, err := readEnvironmentRowsWithDecider(loaded.World, "order_entry", "order_entry.order_lines", "development", args, selections, decider)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.PerRow) != len(tc.want) {
			t.Fatalf("order %s generated rows: %+v", tc.order, got.PerRow)
		}
		for key, want := range tc.want {
			if got.PerRow[key][ruleID] != want || interpreted.PerRow[key][ruleID] != want {
				t.Fatalf("row %s: generated=%q interpreted=%q want=%q", key, got.PerRow[key][ruleID], interpreted.PerRow[key][ruleID], want)
			}
		}
		if tc.order == "1003" && (!strings.Contains(got.PerRowUndecided["6"][ruleID], quantityID) ||
			got.PerRowUndecided["6"][ruleID] != interpreted.PerRowUndecided["6"][ruleID]) {
			t.Fatalf("SQL NULL lost its existing view reason: %+v", got.PerRowUndecided)
		}
	}
	if calls != 2 || readings != 8 {
		t.Fatalf("generated rule used %d times, reading %d inputs", calls, readings)
	}

	rejected := errors.New("selected generated rule is unavailable")
	_, err = readEnvironmentRowsWithDecider(loaded.World, "order_entry", "order_entry.order_lines", "development",
		map[string]string{"order_id": "1001"}, selections, func(detail *validationread.Detail, rule semantic.Validation, operators validationeval.Operators) (validationread.Decisions, error) {
			if rule.ID == ruleID {
				return validationread.Decisions{}, rejected
			}
			return detail.Decide(rule, operators)
		})
	if !errors.Is(err, rejected) {
		t.Fatalf("the requested decision failed without an error: %v", err)
	}
}

type withinViewReading struct {
	State, Number, Attempt string
}

type withinViewAnswer struct {
	Result, Reason string
	Reads          []string
}

func decideWithWithinViewProbe(t *testing.T, binary string, rows map[string]withinViewReading) withinViewAnswer {
	t.Helper()
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	probe := exec.CommandContext(t.Context(), binary)
	probe.Stdin = bytes.NewReader(raw)
	response, err := probe.CombinedOutput()
	if err != nil {
		t.Fatalf("run within probe: %v, %s", err, response)
	}
	var answer withinViewAnswer
	if err := json.Unmarshal(response, &answer); err != nil {
		t.Fatalf("read within probe response: %v, %s", err, response)
	}
	return answer
}

const withinViewProbe = `package main

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
)

func main() {
	var data map[string]struct { State, Number, Attempt string }
	if err := json.NewDecoder(os.Stdin).Decode(&data); err != nil {
		panic(err)
	}
	var reads []string
	result, reason, err := %s(func(attribute string) (WithinReading, error) {
		reads = append(reads, attribute)
		cell, ok := data[attribute]
		if !ok {
			return WithinReading{}, fmt.Errorf("unexpected attribute %%s", attribute)
		}
		read := WithinReading{State: cell.State, Attempt: cell.Attempt, AttemptKnown: cell.Attempt != ""}
		if cell.Number != "" {
			read.Value, ok = new(big.Rat).SetString(cell.Number)
			if !ok {
				return WithinReading{}, fmt.Errorf("invalid exact number %%q", cell.Number)
			}
		}
		return read, nil
	})
	if err != nil {
		panic(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		Result Result
		Reason string
		Reads []string
	}{result, reason, reads}); err != nil {
		panic(err)
	}
}
`
