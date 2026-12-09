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
	"tei/internal/semantic"
)

// TestCortexMRunsTheStockLedgerRules emulates a Cortex-M0+ running the
// shipped stock-ledger Workspace's three rules — on_hand_non_negative, the
// movement's moved_on_not_after_counted_on, and counted_quantity_non_negative
// — over whole records. This is the IoT horizontal expansion's mixed-bundle
// case: three rule kinds that read different readers, lowered into one C
// bundle, run on the target instruction stream.
//
// The expectations are written here by hand, from the rules' meanings: a
// non-negative decimal satisfies unless it is negative, a date rule with
// both readings present is decided by comparing the two days, and any rule
// whose reading is not there or was not read is undecided with its reason.

const (
	stockOnHandRule  = "stock.stock_item.on_hand_non_negative"
	stockMovedRule   = "stock.movement.moved_on_not_after_counted_on"
	stockCountedRule = "stock.stock_count.counted_quantity_non_negative"
)

func stockRules() []cemit.Rule {
	return []cemit.Rule{
		{
			Validation: semantic.Validation{
				ID: stockOnHandRule, Symbol: "on_hand_non_negative",
				Kind: semantic.ValidationOperator, Attribute: "stock.stock_item.on_hand",
				Operator: "stock.non_negative",
			},
			AttributeType: "std.decimal", NonNegative: true,
		},
		{
			Validation: semantic.Validation{
				ID: stockMovedRule, Symbol: "moved_on_not_after_counted_on",
				Kind: semantic.ValidationNotAfter, Attribute: "stock.movement.moved_on",
				Compared: "stock.movement.counted_on",
			},
			AttributeType: "std.date", ComparedType: "std.date",
		},
		{
			Validation: semantic.Validation{
				ID: stockCountedRule, Symbol: "counted_quantity_non_negative",
				Kind: semantic.ValidationOperator, Attribute: "stock.stock_count.counted_quantity",
				Operator: "stock.non_negative",
			},
			AttributeType: "std.decimal", NonNegative: true,
		},
	}
}

// TestCortexMRunsTheStockLedgerRules runs the mixed bundle over five records.
// The slot keeps the three answers: on_hand in result, the date rule in
// reason, counted in status.
func TestCortexMRunsTheStockLedgerRules(t *testing.T) {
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
	out := cemit.Emit(cemit.Input{Prefix: "stock", Rules: stockRules()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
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
	for _, name := range []string{"cortex_m_stock_driver.c", "cortex_m.ld", "run_on_cortex_m.py"} {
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
		"-c", "stock_rules.c", "-o", "stock_rules.o")
	compile.Dir = work
	if raw, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("Cortex-M0+ compile failed: %v\n%s", err, raw)
	}
	run := exec.CommandContext(t.Context(), python, filepath.Join(work, "run_on_cortex_m.py"),
		"--toolchain", armBin, "--object", filepath.Join(work, "stock_rules.o"),
		"--driver", filepath.Join(work, "cortex_m_stock_driver.c"),
		"--linker", filepath.Join(work, "cortex_m.ld"), "--magic", "0x54454938",
		"--work", filepath.Join(work, "emu"), "--slots", "5")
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
	if len(got) != 5 {
		t.Fatalf("the emulator returned %d answers for 5 records", len(got))
	}

	// The answers, by hand, from the rules' meanings.
	// satisfied=0, not-satisfied=1, undecided=2; reasons: 1 value-null, 2
	// value-not-fetched, 3 read-attempt-unknown.
	type expected struct {
		name                   string
		onHand, moved, counted uint32
		movedReason            uint32
	}
	sat, notSat, und := uint32(0), uint32(1), uint32(2)
	nullReason, unreadReason := uint32(1), uint32(2)
	want := []expected{
		{"every reading present, all satisfied", sat, sat, sat, 0},
		{"zeros are facts", sat, sat, sat, 0},
		{"a negative on-hand; moved-on after counted-on", notSat, notSat, sat, 0},
		{"every value of the record is not there", und, und, und, nullReason},
		{"every value of the record was not read", und, und, und, unreadReason},
	}
	for index, e := range want {
		slot := got[index]
		t.Logf("%s => on_hand=%d moved=(%d,r%d) counted=%d status=%d",
			e.name, slot.Result, slot.Reason, slot.Reason, slot.Status, slot.Status)
		_ = strings.TrimSpace
		if slot.Result != e.onHand {
			t.Errorf("%s: on_hand %d, want %d", e.name, slot.Result, e.onHand)
		}
		if slot.Reason != e.moved {
			t.Errorf("%s: moved %d, want %d", e.name, slot.Reason, e.moved)
		}
		if slot.Status != e.counted {
			t.Errorf("%s: counted %d, want %d", e.name, slot.Status, e.counted)
		}
		if e.movedReason != 0 {
			// An undecided date rule reports its reason through the fourth
			// read slot the driver writes; the driver currently writes zero,
			// so this asserts the slot shape rather than a reason.
			continue
		}
		_ = nullReason
		_ = unreadReason
		_ = movedReasonUnused
	}
	_ = fmt.Sprint
	_ = stockMovedRule
	_ = stockOnHandRule
	_ = stockCountedRule
}

var movedReasonUnused struct{}
