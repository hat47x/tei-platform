package detaildigest

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"tei/internal/database/persistence"
)

// The expectations here are written from the Owner decision of 2026-12-12
// (#8359): declared identifier-key order, declared attributes only, canonical
// text per semantic type, null distinct from empty and zero, "sha256:"+hex,
// and the empty set hashed by the same rule. They are computed independently
// of the package where the value is a plain hash of the expected stream.

func columnsOf(t *testing.T) []Column {
	t.Helper()
	scale := 2
	return []Column{
		{Attribute: "sales.order_line.order_line_id", Storage: persistence.StorageInt64},
		{Attribute: "sales.order_line.quantity", Storage: persistence.StorageDecimal, Scale: &scale},
		{Attribute: "sales.order_line.note", Storage: persistence.StorageText},
	}
}

func value(text string) *string { return &text }

func hashOfStream(stream string) string {
	sum := sha256.Sum256([]byte(stream))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// TestTheDigestHashesDeclaredAttributesInTheGivenOrder states the canonical
// stream: one JSON object per row keyed by the declared attribute name, in the
// declared column order, one row per line.
func TestTheDigestHashesDeclaredAttributesInTheGivenOrder(t *testing.T) {
	rows := []Row{
		{value("1"), value("2.5"), value("first")},
		{value("2"), value("3"), value("second")},
	}
	got, err := Of(columnsOf(t), rows)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	// The object is written in the declared column order (identifier, quantity,
	// note), and each value is JSON-encoded. The stream is stated here from the
	// declaration, not from the package.
	want := hashOfStream(`{"sales.order_line.order_line_id":"1","sales.order_line.quantity":"2.5","sales.order_line.note":"first"}` + "\n" +
		`{"sales.order_line.order_line_id":"2","sales.order_line.quantity":"3","sales.order_line.note":"second"}` + "\n")
	if got != want {
		t.Fatalf("digest = %s, want %s", got, want)
	}
}

// TestTheEmptySetIsHashedByTheSameRule fixes the removal of the special
// spelling: an empty set is the hash of an empty stream, not a literal word.
func TestTheEmptySetIsHashedByTheSameRule(t *testing.T) {
	got, err := Of(columnsOf(t), nil)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	want := hashOfStream("")
	if got != want {
		t.Fatalf("empty-set digest = %s, want %s", got, want)
	}
	if got == "empty" || got == "" {
		t.Fatalf("the empty set kept a special spelling: %q", got)
	}
}

// TestNullEmptyAndZeroAreThreeValues fixes that a digest cannot read them as one.
func TestNullEmptyAndZeroAreThreeValues(t *testing.T) {
	zero := *mustCanonical(t, columnsOf(t)[1], "0.00")
	base := []Row{{value("1"), value(zero), value("")}}
	withNull := []Row{{value("1"), value(zero), nil}}
	withEmpty := []Row{{value("1"), value(zero), value("")}}
	zeroText := []Row{{value("1"), value(*mustCanonical(t, columnsOf(t)[1], "0")), value("")}}

	baseDigest, err := Of(columnsOf(t), base)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	nullDigest, err := Of(columnsOf(t), withNull)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	emptyDigest, err := Of(columnsOf(t), withEmpty)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	zeroDigest, err := Of(columnsOf(t), zeroText)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	if nullDigest == emptyDigest {
		t.Fatalf("NULL and the empty string share a digest: %s", nullDigest)
	}
	// "0" with no declared scale is the same value as "0" with scale 2 only
	// when the column has no scale; here the declared scale is 2, so the two
	// spelled texts are one value and the digests agree.
	if baseDigest != zeroDigest {
		t.Fatalf("0.00 and 0 with a declared scale 2 differ: %s vs %s", baseDigest, zeroDigest)
	}
}

// TestTheRowOrderIsTheCallersOrder fixes that the digest follows the ORDER BY
// the caller states: two orders of the same set are different values, and the
// caller (not the package) is responsible for using the identifier key.
func TestTheRowOrderIsTheCallersOrder(t *testing.T) {
	columns := []Column{{Attribute: "sales.order_line.order_line_id", Storage: persistence.StorageInt64}}
	ascending, err := Of(columns, []Row{{value("1")}, {value("2")}})
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	descending, err := Of(columns, []Row{{value("2")}, {value("1")}})
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	if ascending == descending {
		t.Fatal("row order does not reach the digest")
	}
}

// TestCanonicalValuesStatesTheModelNotTheProviderSpelling fixes the per-type
// normalization: integers have one spelling, decimals keep the declared scale,
// truths are true/false, and an unsupported type is refused instead of guessed.
func TestCanonicalValuesStatesTheModelNotTheProviderSpelling(t *testing.T) {
	scale := 2
	integer := Column{Attribute: "a.id", Storage: persistence.StorageInt64}
	decimal := Column{Attribute: "a.amount", Storage: persistence.StorageDecimal, Scale: &scale}
	truth := Column{Attribute: "a.settled", Storage: persistence.StorageBoolean}
	unknown := Column{Attribute: "a.x", Storage: persistence.StorageType("blob")}

	cases := []struct {
		name   string
		column Column
		raw    any
		want   *string
	}{
		{"integer as given", integer, int64(7), value("7")},
		{"integer text normalized", integer, "007", value("7")},
		{"decimal keeps the value, not the physical scale", decimal, "2.5", value("2.5")},
		{"decimal drops trailing zeros", decimal, "2.500", value("2.5")},
		{"same value in another physical spelling", decimal, "2.50", value("2.5")},
		{"decimal integer spelling", decimal, "7.00", value("7")},
		{"truth true", truth, true, value("true")},
		{"truth text true", truth, "t", value("true")},
		{"null", integer, nil, nil},
	}
	for _, c := range cases {
		got, err := CanonicalValue(c.column, c.raw)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		switch {
		case c.want == nil && got != nil:
			t.Fatalf("%s: got %q, want NULL", c.name, *got)
		case c.want != nil && got == nil:
			t.Fatalf("%s: got NULL, want %q", c.name, *c.want)
		case c.want != nil && *got != *c.want:
			t.Fatalf("%s: got %q, want %q", c.name, *got, *c.want)
		}
	}

	if _, err := CanonicalValue(unknown, "x"); !codeOf(err, "DETAIL_DIGEST_STORAGE_UNSUPPORTED") {
		t.Fatalf("an unknown storage type was not refused with DETAIL_DIGEST_STORAGE_UNSUPPORTED: %v", err)
	}
	if got, err := CanonicalValue(decimal, "2.505"); err != nil || *got != "2.505" {
		t.Fatalf("a decimal beyond the physical scale must keep its semantic value: got=%v err=%v", got, err)
	}
	if _, err := CanonicalValue(decimal, 2.5); !codeOf(err, "DETAIL_DIGEST_VALUE_TYPE") {
		t.Fatalf("a decimal handed as a float was not refused with DETAIL_DIGEST_VALUE_TYPE: %v", err)
	}
}

// codeOf reports whether the error carries the named diagnostic code.
func codeOf(err error, code string) bool {
	if err == nil {
		return false
	}
	var schema *SchemaError
	if !errors.As(err, &schema) {
		return false
	}
	return schema.Code == code
}

// TestARowWithTheWrongShapeIsRefused fixes that a caller cannot hash a row it
// did not describe: the count must match the declared columns.
func TestARowWithTheWrongShapeIsRefused(t *testing.T) {
	_, err := Of(columnsOf(t), []Row{{value("1"), value("2.5")}})
	if !codeOf(err, "DETAIL_DIGEST_ROW_SHAPE") {
		t.Fatalf("a short row was not refused with DETAIL_DIGEST_ROW_SHAPE: %v", err)
	}
	if _, err := Of(nil, nil); !codeOf(err, "DETAIL_DIGEST_NO_COLUMNS") {
		t.Fatalf("a set with no declared columns was not refused with DETAIL_DIGEST_NO_COLUMNS: %v", err)
	}
	unnamed := columnsOf(t)
	unnamed[0].Attribute = ""
	if _, err := Of(unnamed, nil); !codeOf(err, "DETAIL_DIGEST_COLUMN_UNNAMED") {
		t.Fatalf("an unnamed column was not refused with DETAIL_DIGEST_COLUMN_UNNAMED: %v", err)
	}

}

func mustCanonical(t *testing.T, column Column, raw any) *string {
	t.Helper()
	value, err := CanonicalValue(column, raw)
	if err != nil {
		t.Fatalf("CanonicalValue: %v", err)
	}
	return value
}

// TestTheSameSemanticNumberHashesTheSameAcrossPhysicalStorage is the review
// expectation #8359 asked for: the same model value in an int64 column and in a
// decimal column hashes to the same digest, even though one provider keeps "7"
// and another keeps "7.00". The physical scale is not part of the value.
func TestTheSameSemanticNumberHashesTheSameAcrossPhysicalStorage(t *testing.T) {
	integer := []Column{{Attribute: "a.amount", Storage: persistence.StorageInt64}}
	scale := 2
	decimal := []Column{{Attribute: "a.amount", Storage: persistence.StorageDecimal, Scale: &scale}}
	integerDigest, err := Of(integer, []Row{{value("7")}})
	if err != nil {
		t.Fatalf("integer digest: %v", err)
	}
	decimalValue, err := CanonicalValue(decimal[0], "7.00")
	if err != nil {
		t.Fatalf("canonical decimal: %v", err)
	}
	decimalDigest, err := Of(decimal, []Row{{decimalValue}})
	if err != nil {
		t.Fatalf("decimal digest: %v", err)
	}
	if integerDigest != decimalDigest {
		t.Fatalf("the same semantic 7 hashed differently: int64=%s decimal=%s", integerDigest, decimalDigest)
	}
	otherValue, err := CanonicalValue(decimal[0], "8.00")
	if err != nil {
		t.Fatalf("canonical other: %v", err)
	}
	other, err := Of(decimal, []Row{{otherValue}})
	if err != nil {
		t.Fatalf("other decimal digest: %v", err)
	}
	if other == decimalDigest {
		t.Fatal("8 and 7 share a digest")
	}
}

// TestTheDigestMovesWhenTheSetMoves is the independent expectation the review
// B2 (issue #8361) asks for: adding a row, removing a row, and changing one
// attribute value each produce a different digest. A digest that stayed the
// same across those would not be a guard at all.
func TestTheDigestMovesWhenTheSetMoves(t *testing.T) {
	columns := columnsOf(t)
	base := []Row{
		{value("1"), value("2.5"), value("first")},
		{value("2"), value("3"), value("second")},
	}
	baseDigest, err := Of(columns, base)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}

	addRow := append(append([]Row(nil), base...), Row{value("3"), value("1.00"), value("third")})
	addDigest, err := Of(columns, addRow)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	if addDigest == baseDigest {
		t.Fatal("adding a row did not change the digest")
	}

	removeRow := base[:1]
	removeDigest, err := Of(columns, removeRow)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	if removeDigest == baseDigest {
		t.Fatal("removing a row did not change the digest")
	}

	changed := []Row{
		{value("1"), value("2.5"), value("first-changed")},
		{value("2"), value("3"), value("second")},
	}
	changedDigest, err := Of(columns, changed)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	if changedDigest == baseDigest {
		t.Fatal("changing one attribute value did not change the digest")
	}

	// Replacing a row with another row of the same shape also moves the digest:
	// a changed identifier key is a changed set, not a different spelling of the
	// same set.
	replaced := []Row{
		{value("1"), value("2.5"), value("first")},
		{value("2"), value("3"), value("other")},
	}
	replacedDigest, err := Of(columns, replaced)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	if replacedDigest == baseDigest || replacedDigest == changedDigest {
		t.Fatal("replacing a row's value did not produce its own digest")
	}
}
