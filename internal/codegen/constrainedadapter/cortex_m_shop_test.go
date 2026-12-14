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

// TestCortexMRunsTheShopCatalogRules emulates a Cortex-M0+ running the
// shipped shop-catalog Workspace's two non-negative rules over one record.
// This is the IoT horizontal expansion's first real-domain case: the rules a
// published example carries, lowered to C, run on the target instruction
// stream, and answer as the rules' meaning states. The expectations are
// written here by hand, in the terms the shared non-negative table fixes:
// every non-negative decimal satisfies, every negative one does not, a value
// that is not there is undecided with value-null, an unread one with
// value-not-fetched.

const (
	shopPriceRule    = "shop.product.price_non_negative"
	shopStockRule    = "shop.product.stock_non_negative"
	shopQuantityRule = "shop.order_line.quantity_positive"
)

func shopRules() []cemit.Rule {
	return []cemit.Rule{
		{
			Validation: semantic.Validation{
				ID: shopPriceRule, Symbol: "price_non_negative",
				Kind: semantic.ValidationOperator, Attribute: "shop.product.price",
				Operator: "shop.non_negative",
			},
			AttributeType: "std.integer", NonNegative: true,
		},
		{
			Validation: semantic.Validation{
				ID: shopStockRule, Symbol: "stock_non_negative",
				Kind: semantic.ValidationOperator, Attribute: "shop.product.stock",
				Operator: "shop.non_negative",
			},
			AttributeType: "std.integer", NonNegative: true,
		},
		{
			Validation: semantic.Validation{
				ID: shopQuantityRule, Symbol: "quantity_positive",
				Kind: semantic.ValidationPositive, Attribute: "shop.order_line.quantity",
			},
			AttributeType: "std.integer",
		},
	}
}

// TestCortexMRunsTheShopCatalogRules is the body of the test; the assertions
// are shared between the two rules, which read different attributes of the
// same record.
func TestCortexMRunsTheShopCatalogRules(t *testing.T) {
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
	out := cemit.Emit(cemit.Input{Prefix: "shop", Rules: shopRules()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}

	// The answer each value text carries, from the rule's meaning. A text
	// that names no state is a present decimal.
	answerOf := func(value string) (result uint32, reason uint32, undecided bool) {
		switch value {
		case "N":
			return 2, 1, true // undecided, value-null
		case "?":
			return 2, 2, true // undecided, value-not-fetched
		}
		if strings.HasPrefix(value, "-") {
			return 1, 0, false // not-satisfied
		}
		return 0, 0, false // satisfied
	}

	type recordCase struct {
		name     string
		price    string
		stock    string
		quantity string
	}
	records := []recordCase{
		{"the example record", "1200", "3", "1"},
		{"zero price and zero stock beside a zero quantity", "0", "0", "0"},
		{"a negative price beside a positive stock", "-1", "5", "-2"},
		{"a price that is not there beside a zero stock", "N", "0", "N"},
		{"a price that is not there beside an unread stock", "N", "?", "?"},
		{"an unread record", "?", "?", "?"},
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
	for _, name := range []string{"cortex_m_shop_driver.c", "cortex_m.ld", "run_on_cortex_m.py"} {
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
		"-c", "shop_rules.c", "-o", "shop_rules.o")
	compile.Dir = work
	if raw, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("Cortex-M0+ compile failed: %v\n%s", err, raw)
	}
	run := exec.CommandContext(t.Context(), python, filepath.Join(work, "run_on_cortex_m.py"),
		"--toolchain", armBin, "--object", filepath.Join(work, "shop_rules.o"),
		"--driver", filepath.Join(work, "cortex_m_shop_driver.c"),
		"--linker", filepath.Join(work, "cortex_m.ld"), "--magic", "0x54454937",
		"--work", filepath.Join(work, "emu"), "--slots", fmt.Sprint(len(records)))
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
	if len(got) != len(records) {
		t.Fatalf("the emulator returned %d answers for %d records", len(got), len(records))
	}
	for index, record := range records {
		slot := got[index]
		wantPriceResult, _, _ := answerOf(record.price)
		wantStockResult, _, _ := answerOf(record.stock)
		// The positive rule refuses zero where the non-negative rules
		// accept it: a quantity of zero does not satisfy, a stock of zero
		// does.
		wantQuantityResult, _, _ := answerOf(record.quantity)
		if record.quantity == "0" {
			wantQuantityResult = 1 // positive refuses zero
		}
		quantityRead := uint32(0)
		if len(slot.Reads) != 0 {
			quantityRead = slot.Reads[0]
		}
		t.Logf("%s => price=%d stock=%d quantity=%d status=%d",
			record.name, slot.Result, slot.Reason, quantityRead, slot.Status)
		if slot.Status != 0 {
			t.Errorf("%s: status %d, want TEI_OK", record.name, slot.Status)
			continue
		}
		if slot.Result != wantPriceResult {
			t.Errorf("%s: price result %d, want %d", record.name, slot.Result, wantPriceResult)
		}
		// The driver writes the price rule's answer in result, the stock
		// rule's answer in reason, and the positive quantity rule's answer
		// in reads[0], so all three answers of one record ride in the slot
		// the script already reads.
		if slot.Reason != wantStockResult {
			t.Errorf("%s: stock result %d, want %d", record.name, slot.Reason, wantStockResult)
		}
		if quantityRead != wantQuantityResult {
			t.Errorf("%s: quantity result %d, want %d", record.name, quantityRead, wantQuantityResult)
		}
	}
}
