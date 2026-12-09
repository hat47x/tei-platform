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

// shopCatalogRulesForArduino returns the shipped shop-catalog Workspace's
// three rules as the C target lowers them: the order line's quantity_positive
// (std.integer) and the product's price_non_negative (std.decimal) and
// stock_non_negative (std.integer). The bundle mixes the integer root with the
// decimal root, which is the shape an Arduino sketch for the catalog domain
// would include.
func shopCatalogRulesForArduino() []cemit.Rule {
	return []cemit.Rule{
		{
			Validation: semantic.Validation{
				ID: "shop.order_line.quantity_positive", Symbol: "quantity_positive",
				Kind: semantic.ValidationPositive, Attribute: "shop.order_line.quantity",
			},
			AttributeType: "std.integer",
		},
		{
			Validation: semantic.Validation{
				ID: "shop.product.price_non_negative", Symbol: "price_non_negative",
				Kind: semantic.ValidationOperator, Attribute: "shop.product.price",
				Operator: "shop.non_negative",
			},
			AttributeType: "std.decimal", NonNegative: true,
		},
		{
			Validation: semantic.Validation{
				ID: "shop.product.stock_non_negative", Symbol: "stock_non_negative",
				Kind: semantic.ValidationOperator, Attribute: "shop.product.stock",
				Operator: "shop.non_negative",
			},
			AttributeType: "std.integer", NonNegative: true,
		},
	}
}

// TestShopCatalogSketchBuildsWithTheRealArduinoCore compiles a sketch that
// carries the shipped shop-catalog's three rules with the real Arduino AVR
// core. The bundle mixes the integer and decimal roots — the catalog's prices
// are decimal, its quantities and stock counts are integers — so this
// exercises the parts an Arduino build of the whole catalog needs.
//
// What it proves: the mixed integer/decimal bundle compiles and links
// together with a sketch under the Arduino toolchain, for a real board's
// architecture.
// What it does not prove: that the sketch runs on a board. There is no board
// attached, and the sketch is never flashed.
func TestShopCatalogSketchBuildsWithTheRealArduinoCore(t *testing.T) {
	cli := arduinoCLI(t)
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: shopCatalogRulesForArduino()})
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
	sketchDir := filepath.Join(work, "arduino_shop_sketch")
	if err := os.MkdirAll(sketchDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, file := range out.Files {
		write(filepath.Join(sketchDir, file.Path), file.Content)
	}
	write(filepath.Join(sketchDir, "adapter.h"), constrainedadapter.Header)
	write(filepath.Join(sketchDir, "adapter.c"), constrainedadapter.Source)
	// The sketch includes the generated header and calls one check of each
	// root with readers of its own: the positive rule reads the integer
	// quantity, the non-negative rule reads the decimal price. That is what a
	// catalog sketch does between readings.
	write(filepath.Join(sketchDir, "arduino_shop_sketch.ino"), []byte(`#include "tei_rules.h"

static tei_status sketch_read_integer(void *ctx, uint32_t attribute, tei_reading *out)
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
    last_status = tei_rules_shop_order_line_quantity_positive_check(
        sketch_read_integer, 0, &result, &reason);
    last_status = tei_rules_shop_product_price_non_negative_check(
        sketch_read_integer, 0, &result, &reason);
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
		t.Fatalf("the shop-catalog sketch did not build with the Arduino core: %v\n%s", err, raw)
	}
	t.Logf("arduino-cli compile output:\n%s", raw)
	program := filepath.Join(work, "bin", "arduino_shop_sketch.ino.hex")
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
