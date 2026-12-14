package constrainedadapter_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/uniqueexpectations"
	"tei/internal/semantic"
)

// TestCortexMRunsARelationUniqueRule emulates a Cortex-M0+ running the
// generated relation-unique rule. The decimal, date and presence rules were
// already run this way; a relation rule reaches a different standard part
// (the key reader, the bounded key memory), so the same question is asked of
// it: does the target instruction stream give the answers the authored table
// states?
//
// The driver receives only the inputs from the shared table. The Go test
// retains the authored expectations and uses them to check the answers.

const (
	uniqueRelation = "sales.order.lines"
	uniqueKey      = "sales.order_line.line_number"
	uniqueRuleID   = "sales.order.lines.line_number_unique"
)

func uniqueRuleFor() []cemit.Rule {
	return []cemit.Rule{{
		Validation: semantic.Validation{
			ID: uniqueRuleID, Kind: semantic.ValidationRelationUnique,
			Attribute: uniqueKey, Relation: uniqueRelation,
		},
	}}
}

func TestCortexMRunsARelationUniqueRule(t *testing.T) {
	armBin, ok := armToolchain(t)
	if !ok {
		return
	}
	python, err := exec.LookPath("python")
	if err != nil {
		if python, err = exec.LookPath("python3"); err != nil {
			t.Skip("no python interpreter for the emulated run")
		}
	}
	out := cemit.Emit(cemit.Input{Prefix: "order", Rules: uniqueRuleFor()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	authored := uniqueexpectations.Cases()
	if len(authored) == 0 {
		t.Fatal("the shared table has no cases")
	}

	work := t.TempDir()
	write := func(name string, content []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(work, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range out.Files {
		write(file.Path, file.Content)
	}
	write("cortex_m_unique_cases.h", []byte(cortexUniqueInputs(authored)))
	for _, name := range []string{"cortex_m_unique_driver.c", "cortex_m.ld", "run_on_cortex_m.py"} {
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		write(name, raw)
	}
	gcc := filepath.Join(armBin, "arm-none-eabi-gcc")
	if runtime.GOOS == "windows" {
		gcc += ".exe"
	}
	compile := exec.CommandContext(t.Context(), gcc,
		"-std=c99", "-Os", "-mcpu=cortex-m0plus", "-mthumb", "-ffreestanding",
		"-Wall", "-Wextra", "-Werror", "-ffunction-sections", "-fdata-sections",
		"-c", "order_rules.c", "-o", "order_rules.o")
	compile.Dir = work
	if raw, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("Cortex-M0+ compile failed: %v\n%s", err, raw)
	}
	run := exec.CommandContext(t.Context(), python, filepath.Join(work, "run_on_cortex_m.py"),
		"--toolchain", armBin, "--object", filepath.Join(work, "order_rules.o"),
		"--driver", filepath.Join(work, "cortex_m_unique_driver.c"),
		"--linker", filepath.Join(work, "cortex_m.ld"), "--magic", "0x54454934",
		"--work", filepath.Join(work, "emu"), "--slots", fmt.Sprint(len(authored)))
	raw, err := run.CombinedOutput()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 77 {
			t.Skipf("the emulated run needs unicorn: %s", raw)
		}
		t.Fatalf("emulated run failed: %v\n%s", err, raw)
	}
	type answer struct {
		Result    uint32   `json:"result"`
		Reason    uint32   `json:"reason"`
		Status    uint32   `json:"status"`
		ReadCount uint32   `json:"readCount"`
		Reads     []uint32 `json:"reads"`
	}
	var got []answer
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode emulator output: %v\n%s", err, raw)
	}
	if len(got) != len(authored) {
		t.Fatalf("the emulator returned %d answers for %d cases", len(got), len(authored))
	}
	wantResult := map[string]uint32{"satisfied": 0, "not-satisfied": 1}
	// The reasons are the api.h enum's positions: 1 value-null, 2
	// value-not-fetched, 3 read-attempt-unknown, 4 relation-key-not-fetched,
	// 5 relation-partially-read, 6 relation-key-null.
	wantReason := map[string]uint32{
		"relation-key-not-fetched": 4, "relation-partially-read": 5, "relation-key-null": 6,
	}
	for index, tc := range authored {
		slot := got[index]
		t.Logf("%s => result=%d reason=%d status=%d reads=%v", tc.Name, slot.Result, slot.Reason, slot.Status, slot.Reads)
		if slot.Status != 0 {
			t.Errorf("%s: status %d, want TEI_OK", tc.Name, slot.Status)
			continue
		}
		if tc.WantUndecided != "" {
			if slot.Result != 2 {
				t.Errorf("%s: result %d, want undecided", tc.Name, slot.Result)
				continue
			}
			if slot.Reason != wantReason[tc.WantUndecided] {
				t.Errorf("%s: reason %d, want %d (%s)", tc.Name, slot.Reason, wantReason[tc.WantUndecided], tc.WantUndecided)
			}
			continue
		}
		if slot.Result != wantResult[tc.WantResult] {
			t.Errorf("%s: result %d, want %d (%s)", tc.Name, slot.Result, wantResult[tc.WantResult], tc.WantResult)
		}
	}
}

// cortexUniqueInputs writes rows and coverage without including their expected
// answers. Byte escapes preserve arbitrary key text in the C reader.
func cortexUniqueInputs(cases []uniqueexpectations.Case) string {
	var header strings.Builder
	fmt.Fprintf(&header, "#define SLOT_COUNT %d\n", len(cases))
	for index, item := range cases {
		if len(item.Rows) == 0 {
			continue
		}
		fmt.Fprintf(&header, "static const tei_unique_key keys_%d[] = {\n", index)
		for _, key := range item.Rows {
			switch key {
			case "NULL":
				header.WriteString("    {TEI_NULL, NULL, 0u},\n")
			case "?":
				header.WriteString("    {TEI_NOT_FETCHED, NULL, 0u},\n")
			default:
				header.WriteString("    {TEI_PRESENT, \"")
				for _, b := range []byte(key) {
					fmt.Fprintf(&header, "\\x%02x", b)
				}
				fmt.Fprintf(&header, "\", %du},\n", len(key))
			}
		}
		header.WriteString("};\n")
	}
	header.WriteString("static const emulator_case cases[SLOT_COUNT] = {\n")
	for index, item := range cases {
		keys := "NULL"
		if len(item.Rows) != 0 {
			keys = fmt.Sprintf("keys_%d", index)
		}
		fmt.Fprintf(&header, "    {%s, %du, %t},\n", keys, len(item.Rows), !item.Partial)
	}
	header.WriteString("};\n")
	return header.String()
}
