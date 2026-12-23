package dslsurface

import (
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic/validationeval"
)

// Musubi試作（MUS-03 / #4361の比較材料。musubi-dsl/docs/OPERATOR_REUSE_MAPPING.md）の
// 式DSL演算を、本Referenceが運ぶ演算子へ写像する。Musubi側はAUTHOR-REPORTEDであり、
// ここで確かめるのは「その演算に対応する参照実装が本Referenceに実在し、名前が製品語彙と
// 矛盾しないこと」だけである。採用・受理の主張はしない。
func TestMusubiOperationMapIsCarried(t *testing.T) {
	// map: Musubi演算 -> 本Referenceの参照実装名
	carried := map[string]string{
		"sum":            "tei.number.sum-at-most",
		"mean":           "tei.number.mean-at-most",
		"min":            "tei.number.min-at-least",
		"max":            "tei.number.max-at-most",
		"count":          "tei.number.count-at-most",
		"count-distinct": "tei.any.distinct-at-most",
	}
	for musubi, ref := range carried {
		if _, ok := rowReferenceOperators[ref]; !ok {
			t.Fatalf("Musubi %q maps to %q, which this reference does not carry", musubi, ref)
		}
	}
	// 列参照・リテラル・算術は演算子ではなく入力と規則の書き方で表す:
	// 列参照＝属性参照の束縛、リテラル＝定数束縛、算術＝複数入力operator。
	// それらが実際に評価されることは既存のテスト群が固定する。
	if _, ok := presenceReferenceOperators["tei.presence.is-present"]; !ok {
		t.Fatalf("presence input path missing")
	}
}

// Musubiの集約はNULLを暗黙に除外する。TEI（本Reference）は暗黙除外をせず、
// 欠落の読み方を`absent as zero`として明示したときだけ0として数える。
// G-1（意味差）を、同じ行と2つの宣言の対で実証する。
func TestMusubiNullExclusionRequiresExplicitPolicy(t *testing.T) {
	base := `namespace demo
data Item
  attribute amount std.decimal
  attribute limit std.decimal
data Order
  attribute order_id std.identifier
  relation items to demo.item many
operator demo.sum
  takes amount: number of each row%s
  takes limit: number
  refutes on some rows
implement demo.sum use tei.number.sum-at-most
rule demo.item.total_at_most:
  demo.item.amount is demo.sum limit: demo.item.limit per demo.order.items
`
	// Musubiのsumはnull行を除いて 3 + 5 = 8 とする。TEIで同じ読みを明示するには
	// subject入力へ `absent as zero` を書く（0として数える）。
	explicit, err := lowerSource(t, strings.ReplaceAll(base, "%s", " absent as zero"))
	if err != nil {
		t.Fatalf("lower explicit: %v", err)
	}
	rows := Rows{"demo.item": RowSet{Rows: []Row{
		{"demo.item.amount": {Kind: ValueNumber, Number: 3}, "demo.item.limit": {Kind: ValueNumber, Number: 10}},
		{"demo.item.amount": {Kind: ValueAbsent}, "demo.item.limit": {Kind: ValueNumber, Number: 10}},
		{"demo.item.amount": {Kind: ValueNumber, Number: 5}, "demo.item.limit": {Kind: ValueNumber, Number: 10}},
	}, Coverage: CoverageComplete}}
	got, err := explicit.Decide("demo.item.total_at_most", rows)
	if err != nil {
		t.Fatalf("decide explicit: %v", err)
	}
	if got.State != StateSatisfied {
		t.Fatalf("explicit zero mapping: %+v", got)
	}

	// 写像を書かない場合、TEIは0を補わずundecidedのまま（暗黙除外はしない）。
	implicit, err := lowerSource(t, strings.ReplaceAll(base, "%s", ""))
	if err != nil {
		t.Fatalf("lower implicit: %v", err)
	}
	got, err = implicit.Decide("demo.item.total_at_most", rows)
	if err != nil {
		t.Fatalf("decide implicit: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-absent-at-row-2") {
		t.Fatalf("implicit read must stay undecided: %+v", got)
	}
}

// 写像先の名前が製品語彙と衝突しないこと（製品builtinでない参照固有名は、
// 製品へ接続した主張をしない）。あわせて全製品builtinを運ぶ事実は
// TestProductBuiltinVocabularyIsClassifiedが守る。
func TestMusubiAggregatesAreReferenceOnlyNames(t *testing.T) {
	product := map[string]bool{}
	for _, impl := range validationeval.BuiltinImplementations() {
		product[impl.ID] = true
	}
	for _, name := range []string{
		"tei.number.sum-at-most",
		"tei.number.mean-at-most",
		"tei.number.min-at-least",
		"tei.number.max-at-most",
		"tei.number.count-at-most",
		"tei.any.distinct-at-most",
	} {
		if product[name] {
			t.Fatalf("%q is now a product builtin; the reference-only claim is stale", name)
		}
		if _, ok := rowReferenceOperators[name]; !ok {
			t.Fatalf("%q is neither a product builtin nor carried by the reference", name)
		}
	}
}

// A Musubi-shaped worked example: one relation, the sum/mean/count-distinct/
// non-empty families, with a null cell. sum_at_most states `absent as zero`, so it
// reproduces Musubi null exclusion (3+5+0=8 <= 8); mean has no such policy, so the
// same null leaves it undecided. The expectations are hand written from that meaning.
func TestMusubiExampleFromFixtures(t *testing.T) {
	checkExpectedFile(t,
		filepath.Join("fixtures", "musubi.example.dsl"),
		"rows.musubi.json",
		filepath.Join("fixtures", "expected.musubi.json"))
}
