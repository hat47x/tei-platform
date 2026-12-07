package constrainedadapter_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/overlapexpectations"
	"tei/internal/semantic"
)

// TestCortexMRunsANoOverlapRule emulates a Cortex-M0+ running the generated
// no-overlap rule. The decimal, date, presence and relation-unique rules were
// already run this way; a no-overlap rule reaches a different standard part
// (the period reader, the bounded row memory, the Kleene three-valued pair
// comparison), so the same question is asked of it: does the target
// instruction stream give the answers the authored table states?
//
// The expectations come from the shared table. The driver holds only inputs,
// so it cannot agree with itself by computing what it should answer.

const (
	ovlRel   = "organization.members"
	ovlStart = "organization.membership.starts_on"
	ovlEnd   = "organization.membership.ends_on"
	ovlGroup = "organization.membership.person"
	ovlRule  = "organization.membership.periods_do_not_overlap"
)

func overlapRuleFor(openEnded, grouped bool) []cemit.Rule {
	rule := cemit.Rule{
		Validation: semantic.Validation{
			ID: ovlRule, Kind: semantic.ValidationNoOverlap,
			Attribute: ovlStart, Compared: ovlEnd,
			Relation: ovlRel, GroupBy: ovlGroup,
		},
		AttributeType: "std.date", ComparedType: "std.date",
	}
	if grouped {
		rule.Validation.GroupBy = ovlGroup
	} else {
		rule.Validation.GroupBy = ""
	}
	_ = openEnded
	return []cemit.Rule{rule}
}

func TestCortexMRunsANoOverlapRule(t *testing.T) {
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
	// The shared table holds grouped and ungrouped, open and closed cases;
	// one bundle per combination would need four runs, so the bundle carries
	// the grouped, closed rule and the driver calls the standard body with
	// each case's flags. The generated check that bakes a rule's own facts is
	// verified by the cemit test.
	rules := overlapRuleFor(false, true)
	out := cemit.Emit(cemit.Input{Prefix: "members", Rules: rules})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	authored := overlapexpectations.Cases()
	if len(authored) != 22 {
		t.Fatalf("the shared table has %d cases; the driver's twenty-two slots are written for it", len(authored))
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
	wantResult := map[string]uint32{"satisfied": 0, "not-satisfied": 1}
	// The reasons are the api.h enum's positions: 1 value-null, 2
	// value-not-fetched, 3 read-attempt-unknown, 4 relation-key-not-fetched,
	// 5 relation-partially-read, 6 relation-key-null.
	wantReason := map[string]uint32{
		"value-null": 1, "value-not-fetched": 2,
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
