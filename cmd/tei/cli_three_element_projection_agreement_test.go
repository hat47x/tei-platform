package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// `crud` and `cross-reference` are separate subcommands that derive from the same
// declarations. A consumer may show one table and cite the other, so the pair set and
// the four operation flags have to agree. The package documents this ("Operation
// flags resolve the same way as GenerateFunctionDataCrossReference, so the two
// sections of one cross-reference result cannot disagree about the same Function/Data
// pair"), but nothing compared the two COMMANDS before.

// crudRow is one row of the crud result.
type crudRow struct {
	FunctionID string `json:"functionId"`
	DataID     string `json:"dataId"`
	Create     bool   `json:"create"`
	Read       bool   `json:"read"`
	Update     bool   `json:"update"`
	Delete     bool   `json:"delete"`
	Source     string `json:"source"`
}

// functionDataRow is one entry of the cross-reference functionData array.
type functionDataRow struct {
	FunctionID string `json:"functionId"`
	DataID     string `json:"dataId"`
	Operations string `json:"operations"`
	Source     string `json:"source"`
}

// runThreeElementResult runs a subcommand against a fixture and returns its result.
func runThreeElementResult(t *testing.T, fixture string, args ...string) map[string]any {
	t.Helper()
	var out bytes.Buffer
	command := append(append([]string{}, args...), "-model", fixture)
	exit, err := runThreeElementCommand(command, &out)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	if exit != 0 {
		t.Fatalf("%v exited %d: %s", args, exit, out.String())
	}
	var envelope struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode %v: %v", args, err)
	}
	return envelope.Result
}

// operationFlagsFromString converts "CR" style letters into the four booleans.
func operationFlagsFromString(operations string) (create, read, update, delete_ bool) {
	upper := strings.ToUpper(operations)
	return strings.Contains(upper, "C"),
		strings.Contains(upper, "R"),
		strings.Contains(upper, "U"),
		strings.Contains(upper, "D")
}

// The two projections agree on every pair for both shipped fixtures.
func TestCRUDAndCrossReferenceAgreeOnTheShippedFixtures(t *testing.T) {
	for _, fixture := range []string{
		"../../testdata/three-element/order-system/model.json",
		"../../testdata/three-element/tei-self-model/model.json",
	} {
		t.Run(fixture, func(t *testing.T) {
			var crudRows []crudRow
			raw := runThreeElementResult(t, fixture, "crud")
			encoded, err := json.Marshal(raw["rows"])
			if err != nil {
				t.Fatalf("re-encode crud rows: %v", err)
			}
			if err := json.Unmarshal(encoded, &crudRows); err != nil {
				t.Fatalf("decode crud rows: %v", err)
			}

			var dataRows []functionDataRow
			raw = runThreeElementResult(t, fixture, "cross-reference")
			encoded, err = json.Marshal(raw["functionData"])
			if err != nil {
				t.Fatalf("re-encode functionData: %v", err)
			}
			if err := json.Unmarshal(encoded, &dataRows); err != nil {
				t.Fatalf("decode functionData: %v", err)
			}

			type pair struct{ function, data string }
			crudByPair := map[pair]crudRow{}
			for _, row := range crudRows {
				crudByPair[pair{row.FunctionID, row.DataID}] = row
			}
			refByPair := map[pair]functionDataRow{}
			for _, row := range dataRows {
				refByPair[pair{row.FunctionID, row.DataID}] = row
			}

			for key := range refByPair {
				if _, ok := crudByPair[key]; !ok {
					t.Errorf("cross-reference shows %v/%v, but crud does not", key.function, key.data)
				}
			}
			for key := range crudByPair {
				if _, ok := refByPair[key]; !ok {
					t.Errorf("crud shows %v/%v, but cross-reference does not", key.function, key.data)
				}
			}

			for key, ref := range refByPair {
				crud, ok := crudByPair[key]
				if !ok {
					continue
				}
				create, read, update, remove := operationFlagsFromString(ref.Operations)
				if crud.Create != create || crud.Read != read || crud.Update != update || crud.Delete != remove {
					t.Errorf("%v/%v: crud(C=%t R=%t U=%t D=%t) disagrees with cross-reference operations %q",
						key.function, key.data, crud.Create, crud.Read, crud.Update, crud.Delete, ref.Operations)
				}
				if crud.Source != ref.Source {
					t.Errorf("%v/%v: crud source %q disagrees with cross-reference source %q",
						key.function, key.data, crud.Source, ref.Source)
				}
			}
		})
	}
}
