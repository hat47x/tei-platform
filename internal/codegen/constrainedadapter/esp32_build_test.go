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

// esp32SketchBuild compiles one sketch directory with the real ESP32 core the
// way a user's project would be built, and asserts that the build produced a
// program image. The image is the .bin the esp32 core writes (an AVR build
// writes a .hex; the ESP32 toolchain writes a bootloader-merged .bin).
func esp32SketchBuild(t *testing.T, sketchDir, work, imageBase string) {
	t.Helper()
	cli := arduinoCLI(t)
	build := exec.CommandContext(t.Context(), cli, "compile",
		"--fqbn", "esp32:esp32:esp32",
		"--warnings", "all",
		"--build-path", filepath.Join(work, "build"),
		"--output-dir", filepath.Join(work, "bin"),
		sketchDir)
	build.Env = append(os.Environ(), "ARDUINO_DIRECTORIES_USER="+os.Getenv("TEMP")+string(os.PathSeparator)+"arduino-data")
	raw, err := build.CombinedOutput()
	if err != nil {
		t.Fatalf("the sketch did not build with the ESP32 core: %v\n%s", err, raw)
	}
	t.Logf("arduino-cli compile output:\n%s", raw)
	// The esp32 core names the app image with the sketch's .ino suffix
	// (an AVR build writes <sketch>.hex; the ESP32 toolchain writes
	// <sketch>.ino.bin beside its bootloader and partition images).
	program := filepath.Join(work, "bin", imageBase+".ino.bin")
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

// esp32SketchFor writes one shipped example's generated bundle plus the
// adapter into a sketch directory, and returns the sketch directory. The
// sketch calls one check with a reader of its own, which is what a sketch
// does between readings.
func esp32SketchFor(t *testing.T, work, name string, rules []cemit.Rule, ino string) string {
	t.Helper()
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: rules})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	write := func(target string, content []byte) {
		t.Helper()
		if err := os.WriteFile(target, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sketchDir := filepath.Join(work, name)
	if err := os.MkdirAll(sketchDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, file := range out.Files {
		write(filepath.Join(sketchDir, file.Path), file.Content)
	}
	write(filepath.Join(sketchDir, "adapter.h"), constrainedadapter.Header)
	write(filepath.Join(sketchDir, "adapter.c"), constrainedadapter.Source)
	write(filepath.Join(sketchDir, name+".ino"), []byte(ino))
	return sketchDir
}

// TestPresenceRuleSketchBuildsWithTheEsp32Core compiles a bundle that carries
// a required-if rule with the real ESP32 core. The presence rule's check takes
// a presence reader (tei_presence_read_fn), the third reader form, and the
// bundle carries it beside a numeric rule so the standard parts the sketch
// links are the ones a real bundle has.
//
// What it proves: the presence rule compiles and links under the ESP32
// toolchain — the fourth architecture this generator's output has been built
// on, after ARM Cortex-M0+, AVR and the Xtensa builds of the two shipped
// examples.
// What it does not prove: that the sketch runs on a board. There is no board
// attached, and the sketch is never flashed. The bundle is synthetic: no
// shipped example carries a required-if rule yet.
func TestPresenceRuleSketchBuildsWithTheEsp32Core(t *testing.T) {
	work := t.TempDir()
	sketchDir := esp32SketchFor(t, work, "esp32_presence_sketch",
		presenceRuleForBuild(), `#include "tei_rules.h"

static tei_status sketch_read_presence(void *ctx, uint32_t attribute,
                                       tei_presence_reading *out)
{
    (void)ctx;
    (void)attribute;
    out->attempt = 0u;
    out->attempt_known = true;
    out->state = TEI_PRESENT;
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
    uint32_t about = 0;
    last_status = tei_rules_sales_order_line_discount_reason_required_check(
        sketch_read_presence, 0, &result, &reason, &about);
}
`)
	esp32SketchBuild(t, sketchDir, work, "esp32_presence_sketch")
}

// presenceRuleForBuild returns a bundle that carries the required-if rule the
// shared presence table fixes, beside a numeric rule. The presence rule
// resolves no type: it asks whether a value is there.
func presenceRuleForBuild() []cemit.Rule {
	return []cemit.Rule{
		{
			Validation: semantic.Validation{
				ID: "sales.order_line.discount_reason_required", Symbol: "discount_reason_required",
				Kind: semantic.ValidationRequiredIf, Attribute: "sales.order_line.discount_reason",
				Compared: "sales.order_line.discount",
			},
		},
		{
			Validation: semantic.Validation{
				ID: "stock.stock_item.on_hand_non_negative", Symbol: "on_hand_non_negative",
				Kind: semantic.ValidationOperator, Attribute: "stock.stock_item.on_hand",
				Operator: "stock.non_negative",
			},
			AttributeType: "std.decimal", NonNegative: true,
		},
	}
}

// TestStockLedgerSketchBuildsWithTheEsp32Core compiles the shipped
// stock-ledger's three rules with the real ESP32 core (esp32:esp32), the same
// way the AVR build (#7874) did for the Arduino core. The bundle mixes the
// decimal and date readers, so this exercises the parts an ESP32 build of the
// whole ledger needs, on the ESP32's Xtensa toolchain rather than AVR's.
//
// What it proves: the mixed bundle compiles and links together with a sketch
// under the ESP32 toolchain, for a real board's architecture — the other-core
// build the AVR result could not claim.
// What it does not prove: that the sketch runs on a board. There is no board
// attached, and the sketch is never flashed.
func TestStockLedgerSketchBuildsWithTheEsp32Core(t *testing.T) {
	work := t.TempDir()
	sketchDir := esp32SketchFor(t, work, "esp32_stock_sketch", stockLedgerRulesForArduino(), `#include "tei_rules.h"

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
`)
	esp32SketchBuild(t, sketchDir, work, "esp32_stock_sketch")
}

// TestShopCatalogSketchBuildsWithTheEsp32Core compiles the shipped
// shop-catalog's three rules with the real ESP32 core. The bundle mixes the
// integer and decimal roots, so this exercises the parts an ESP32 build of
// the whole catalog needs.
//
// What it proves: the mixed integer/decimal bundle compiles and links
// together with a sketch under the ESP32 toolchain.
// What it does not prove: that the sketch runs on a board.
func TestShopCatalogSketchBuildsWithTheEsp32Core(t *testing.T) {
	work := t.TempDir()
	sketchDir := esp32SketchFor(t, work, "esp32_shop_sketch", shopCatalogRulesForArduino(), `#include "tei_rules.h"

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
`)
	esp32SketchBuild(t, sketchDir, work, "esp32_shop_sketch")
}
