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
	"time"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/overlapexpectations"
	"tei/internal/core"
	"tei/internal/semantic"
)

const (
	overlapRelation = "organization.members"
	overlapStart    = "organization.membership.starts_on"
	overlapEnd      = "organization.membership.ends_on"
	overlapGroup    = "organization.membership.person"
)

func cortexOverlapRules() []cemit.Rule {
	rules := make([]cemit.Rule, 0, 4)
	for _, open := range []bool{false, true} {
		for _, grouped := range []bool{false, true} {
			validation := semantic.Validation{
				ID: cortexOverlapID(open, grouped), Kind: semantic.ValidationNoOverlap,
				Attribute: overlapStart, Compared: overlapEnd, Relation: overlapRelation, OpenEnded: open,
			}
			if grouped {
				validation.GroupBy = overlapGroup
			}
			rules = append(rules, cemit.Rule{Validation: validation, AttributeType: "std.date", ComparedType: "std.date"})
		}
	}
	return rules
}

func cortexOverlapID(open, grouped bool) core.CanonicalID {
	return core.CanonicalID(fmt.Sprintf("organization.membership.overlap_%t_%t", open, grouped))
}

// TestCortexMRunsNoOverlap executes the generated checks, including their
// grouping and open-ended configuration, on the emulated Cortex-M0+.
func TestCortexMRunsNoOverlap(t *testing.T) {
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
	out := cemit.Emit(cemit.Input{Prefix: "members", Rules: cortexOverlapRules()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	numbers := map[core.CanonicalID]uint32{}
	for _, attribute := range out.Attributes {
		numbers[attribute.ID] = attribute.Number
	}
	authored := overlapexpectations.Cases()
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
	write("cortex_m_overlap_cases.h", []byte(cortexOverlapInputs(t, authored, out.Bindings)))
	for _, name := range []string{"cortex_m_overlap_driver.c", "cortex_m.ld", "run_on_cortex_m.py"} {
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
		"-c", "members_rules.c", "-o", "members_rules.o")
	compile.Dir = work
	if raw, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("Cortex-M0+ compile failed: %v\n%s", err, raw)
	}
	run := exec.CommandContext(t.Context(), python, filepath.Join(work, "run_on_cortex_m.py"),
		"--toolchain", armBin, "--object", filepath.Join(work, "members_rules.o"),
		"--driver", filepath.Join(work, "cortex_m_overlap_driver.c"),
		"--linker", filepath.Join(work, "cortex_m.ld"), "--magic", "0x54454935",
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

	wantResults := map[string]uint32{"satisfied": 0, "not-satisfied": 1, "undecided": 2}
	wantReasons := map[string]uint32{
		"": 0, "value-null": 1, "value-not-fetched": 2, "relation-key-not-fetched": 4,
		"relation-partially-read": 5, "relation-key-null": 6,
	}
	for index, item := range authored {
		slot := got[index]
		wantResult := item.WantResult
		if item.WantUndecided != "" {
			wantResult = "undecided"
		}
		result, knownResult := wantResults[wantResult]
		reason, knownReason := wantReasons[item.WantUndecided]
		if !knownResult || !knownReason {
			t.Fatalf("%s: unrecognized expectation", item.Name)
		}
		t.Logf("%s: status=%d result=%d reason=%d about=%v", item.Name, slot.Status, slot.Result, slot.Reason, slot.Reads)
		if slot.Status != 0 || slot.Result != result || slot.Reason != reason {
			t.Errorf("%s: status=%d result=%d reason=%d, want 0/%d/%d", item.Name, slot.Status, slot.Result, slot.Reason, result, reason)
		}
		if item.WantAbout != "" {
			about, known := numbers[core.CanonicalID(item.WantAbout)]
			if !known || slot.ReadCount != 1 || len(slot.Reads) != 1 || slot.Reads[0] != about {
				t.Errorf("%s: about=%v, want attribute %q (%d)", item.Name, slot.Reads, item.WantAbout, about)
			}
		}
	}
}

// cortexOverlapInputs renders only the inputs into the driver's C fixture.
func cortexOverlapInputs(t *testing.T, cases []overlapexpectations.Case, bindings []cemit.Binding) string {
	t.Helper()
	checkNames := make(map[core.CanonicalID]string, len(bindings))
	for _, binding := range bindings {
		checkNames[binding.Element] = binding.Check
	}
	var header strings.Builder
	fmt.Fprintf(&header, "#define SLOT_COUNT %d\n", len(cases))
	for index, item := range cases {
		if len(item.Rows) == 0 {
			continue
		}
		fmt.Fprintf(&header, "static const tei_overlap_row rows_%d[] = {\n", index)
		for _, row := range item.Rows {
			fields := strings.Split(row, ",")
			if len(fields) != 3 {
				t.Fatalf("%s: invalid row %q", item.Name, row)
			}
			fmt.Fprintf(&header, "    {%s, %s, ", cortexOverlapDate(t, fields[0]), cortexOverlapDate(t, fields[1]))
			switch fields[2] {
			case "NULL":
				header.WriteString("TEI_NULL, NULL, 0u")
			case "?":
				header.WriteString("TEI_NOT_FETCHED, NULL, 0u")
			default:
				header.WriteString("TEI_PRESENT, \"")
				for _, b := range []byte(fields[2]) {
					fmt.Fprintf(&header, "\\x%02x", b)
				}
				fmt.Fprintf(&header, "\", %du", len(fields[2]))
			}
			header.WriteString("},\n")
		}
		header.WriteString("};\n")
	}
	header.WriteString("static const overlap_case cases[SLOT_COUNT] = {\n")
	for index, item := range cases {
		rows := "NULL"
		if len(item.Rows) != 0 {
			rows = fmt.Sprintf("rows_%d", index)
		}
		check := checkNames[cortexOverlapID(item.OpenEnded, item.Grouped)]
		if check == "" {
			t.Fatalf("%s: generated check is missing", item.Name)
		}
		fmt.Fprintf(&header, "    {%s, %du, %t, %t, %s},\n", rows, len(item.Rows), !item.Partial, item.Grouped, check)
	}
	header.WriteString("};\n")
	return header.String()
}

func cortexOverlapDate(t *testing.T, value string) string {
	t.Helper()
	switch value {
	case "NULL":
		return "{TEI_NULL, 0}"
	case "?":
		return "{TEI_NOT_FETCHED, 0}"
	default:
		date, err := time.Parse(time.DateOnly, value)
		if err != nil {
			t.Fatalf("invalid authored date %q: %v", value, err)
		}
		return fmt.Sprintf("{TEI_PRESENT, %d}", date.Unix()/86400)
	}
}
