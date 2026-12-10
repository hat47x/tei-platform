package cemit_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/semantic"
)

// The freestanding link carries no C library. Every so often a comparison or
// a length count is written with memcmp, strlen or memset, the host gcc
// compile passes because the library is there, and the freestanding link of
// the same code fails with `undefined reference`. The failure has recurred
// four times (#6775 memset, #7488 the key comparison, #7591 the group
// comparison, #7961 the date wrapper's strlen), always fixed the same way:
// write the loop. This test makes the recurrence impossible to reintroduce
// quietly — it scans the freestanding-by-design C sources and an emitted
// bundle for library calls, and fails naming the file and line.
//
// What is scanned: the standard parts the generator and the adapters embed
// (which end up in a freestanding link), the ROS 2 wrapper sources the same
// way, and the output of a full mixed-bundle emit. What is not scanned: the
// rclc stub and the test fixtures, which run on the host with the library
// present, by design.

// bannedFreeStandingSymbols are the C library functions a freestanding link
// does not carry. The list is the observed family, not an attempt to name the
// whole library.
var bannedFreeStandingSymbols = []string{
	"memcmp", "strlen", "memset", "memcpy", "strcpy", "strncpy",
	"strcat", "strcmp", "sprintf", "malloc", "calloc", "realloc", "free",
}

var bannedCallPattern = regexp.MustCompile(
	`\b(` + strings.Join(bannedFreeStandingSymbols, "|") + `)\s*\(`)

// stripCComments removes /* */ and // comments so that prose which names a
// library function (a lesson's explanation, for example) is not a finding.
func stripCComments(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); {
		switch {
		case strings.HasPrefix(text[i:], "/*"):
			end := strings.Index(text[i+2:], "*/")
			if end < 0 {
				return out.String()
			}
			i += 2 + end + 2
		case strings.HasPrefix(text[i:], "//"):
			end := strings.Index(text[i:], "\n")
			if end < 0 {
				return out.String()
			}
			i += end
		case strings.HasPrefix(text[i:], `"`) || strings.HasPrefix(text[i:], "'"):
			quote := text[i]
			out.WriteByte(text[i])
			i++
			for i < len(text) {
				out.WriteByte(text[i])
				skip := 1
				if text[i] == '\\' {
					skip = 2
				} else if text[i] == quote {
					i += skip
					break
				}
				i += skip
			}
		default:
			out.WriteByte(text[i])
			i++
		}
	}
	return out.String()
}

// freeStandingSourceDirs lists the C source directories that end up in a
// freestanding link, as paths relative to this package's directory.
var freeStandingSourceDirs = []string{
	filepath.Join("internal", "stdpart"),
	filepath.Join("..", "constrainedadapter", "internal", "stdpart"),
	filepath.Join("..", "constrainedadapter", "internal", "ros2"),
}

// TestFreeStandingSourcesCarryNoLibraryCalls scans the freestanding-by-design
// C sources for library calls the freestanding link does not carry.
func TestFreeStandingSourcesCarryNoLibraryCalls(t *testing.T) {
	for _, dir := range freeStandingSourceDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() || (!strings.HasSuffix(entry.Name(), ".c") && !strings.HasSuffix(entry.Name(), ".h")) {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			code := stripCComments(string(raw))
			for lineIndex, line := range strings.Split(code, "\n") {
				if loc := bannedCallPattern.FindStringIndex(line); loc != nil {
					t.Errorf("%s:%d: freestandingコードがライブラリ呼出し %q を使っています。リンクが未定義になります。鍵・グループ・テキストの比較と長さ計測はループで書いてください（#6775・#7488・#7591・#7961の教訓）",
						path, lineIndex+1, line[loc[0]:loc[1]-1])
				}
			}
		}
	}
}

// TestEmittedBundleCarriesNoLibraryCalls emits a bundle that pulls in every
// standard part and scans its output: the generator must never lower a rule
// to a library call.
func TestEmittedBundleCarriesNoLibraryCalls(t *testing.T) {
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: []cemit.Rule{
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
				ID: "sales.order_line.discount_reason_required", Symbol: "discount_reason_required",
				Kind: semantic.ValidationRequiredIf, Attribute: "sales.order_line.discount_reason",
				Compared: "sales.order_line.discount",
			},
		},
		{
			Validation: semantic.Validation{
				ID: "sales.order_line.quantity_unique", Symbol: "quantity_unique",
				Kind: semantic.ValidationRelationUnique, Attribute: "sales.order_line.quantity",
				Relation: "sales.order.lines",
			},
			AttributeType: "std.decimal",
		},
		{
			Validation: semantic.Validation{
				ID: "stock.movement.stays_overlapping", Symbol: "stays_overlapping",
				Kind: semantic.ValidationNoOverlap, Attribute: "stock.movement.moved_on",
				Compared: "stock.movement.counted_on",
				Relation: "stock.movements",
			},
			AttributeType: "std.date", ComparedType: "std.date",
		},
	}})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	for _, file := range out.Files {
		code := stripCComments(string(file.Content))
		for lineIndex, line := range strings.Split(code, "\n") {
			if loc := bannedCallPattern.FindStringIndex(line); loc != nil {
				t.Errorf("%s:%d: 生成Cがライブラリ呼出し %q を下げました。freestandingリンクが未定義になります（#6775・#7488・#7591・#7961の教訓）",
					file.Path, lineIndex+1, line[loc[0]:loc[1]-1])
			}
		}
	}
}
