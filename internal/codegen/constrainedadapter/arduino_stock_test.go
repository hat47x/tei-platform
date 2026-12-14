package constrainedadapter_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/constrainedadapter"
	"tei/internal/semantic"
)

// stockLedgerRulesForArduino returns the shipped stock-ledger Workspace's
// three rules — two non-negative operator rules and one not-after date rule —
// as the C target lowers them. The bundle mixes two readers (decimal and
// date), which is the shape an Arduino sketch for this domain would include.
func stockLedgerRulesForArduino() []cemit.Rule {
	return []cemit.Rule{
		{
			Validation: semantic.Validation{
				ID: "stock.stock_item.on_hand_non_negative", Symbol: "on_hand_non_negative",
				Kind: semantic.ValidationOperator, Attribute: "stock.stock_item.on_hand",
				Operator: "stock.non_negative",
			},
			AttributeType: "std.decimal", NonNegative: true,
		},
		{
			Validation: semantic.Validation{
				ID: "stock.movement.moved_on_not_after_counted_on", Symbol: "moved_on_not_after_counted_on",
				Kind: semantic.ValidationNotAfter, Attribute: "stock.movement.moved_on",
				Compared: "stock.movement.counted_on",
			},
			AttributeType: "std.date", ComparedType: "std.date",
		},
		{
			Validation: semantic.Validation{
				ID: "stock.stock_count.counted_quantity_non_negative", Symbol: "counted_quantity_non_negative",
				Kind: semantic.ValidationOperator, Attribute: "stock.stock_count.counted_quantity",
				Operator: "stock.non_negative",
			},
			AttributeType: "std.decimal", NonNegative: true,
		},
	}
}

// TestStockLedgerSketchBuildsWithTheRealArduinoCore compiles a sketch that
// carries the shipped stock-ledger's three rules with the real Arduino AVR
// core, the same way a user's project would be built. The bundle mixes the
// decimal and date readers, so this exercises the parts an Arduino build of
// the whole ledger needs.
//
// What it proves: the mixed bundle compiles and links together with a sketch
// under the Arduino toolchain, for a real board's architecture.
// What it does not prove: that the sketch runs on a board. There is no board
// attached, and the sketch is never flashed.
func TestStockLedgerSketchBuildsWithTheRealArduinoCore(t *testing.T) {
	cli := arduinoCLI(t)
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: stockLedgerRulesForArduino()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	write := func(name string, content []byte) {
		t.Helper()
		// The name may already be an absolute path, so it is not joined
		// with the work directory again.
		target := name
		if !filepath.IsAbs(target) {
			target = filepath.Join(work, target)
		}
		if err := os.WriteFile(target, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The generated rules go into the sketch's own source directory, which is
	// where the Arduino build looks for a sketch's files.
	sketchDir := filepath.Join(work, "arduino_stock_sketch")
	if err := os.MkdirAll(sketchDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, file := range out.Files {
		write(filepath.Join(sketchDir, file.Path), file.Content)
	}
	write(filepath.Join(sketchDir, "adapter.h"), constrainedadapter.Header)
	write(filepath.Join(sketchDir, "adapter.c"), constrainedadapter.Source)
	// The sketch includes the generated header and calls one check with a
	// reader of its own, which is what a ledger sketch does between readings.
	write(filepath.Join(sketchDir, "arduino_stock_sketch.ino"), []byte(`#include "tei_rules.h"

static tei_status sketch_read_number(void *ctx, uint32_t attribute, tei_reading *out)
{
    (void)ctx;
    (void)attribute;
    out->attempt = 0u;
    out->attempt_known = true;
    out->state = TEI_PRESENT;
    out->value = tei_decimal_zero();
    return TEI_OK;
}

static tei_status last_status;

void setup(void)
{
}

void loop(void)
{
    tei_result result = TEI_UNDECIDED;
    tei_reason reason = TEI_REASON_NONE;
    last_status = tei_rules_stock_stock_item_on_hand_non_negative_check(
        sketch_read_number, 0, &result, &reason);
}
`))
	build := exec.CommandContext(t.Context(), cli, "compile",
		"--fqbn", "arduino:avr:uno",
		"--warnings", "all",
		"--build-path", filepath.Join(work, "build"),
		"--output-dir", filepath.Join(work, "bin"),
		sketchDir)
	build.Env = append(os.Environ(), "ARDUINO_DIRECTORIES_USER="+os.Getenv("TEMP")+string(os.PathSeparator)+"arduino-data")
	raw, err := build.CombinedOutput()
	if err != nil {
		t.Fatalf("the stock-ledger sketch did not build with the Arduino core: %v\n%s", err, raw)
	}
	t.Logf("arduino-cli compile output:\n%s", raw)
	program := filepath.Join(work, "bin", "arduino_stock_sketch.ino.hex")
	info, err := os.Stat(program)
	if err != nil {
		files, _ := os.ReadDir(filepath.Join(work, "bin"))
		var names []string
		for _, file := range files {
			names = append(names, file.Name())
		}
		t.Fatalf("the build produced no program image: %v (bin holds %v)", err, names)
	}
	t.Logf("program image: %s (%d bytes)", program, info.Size())
}
