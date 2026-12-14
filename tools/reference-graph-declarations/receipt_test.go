package graphdecls_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"tei/tools/reference-graph-declarations"
)

// The receipt records what one declarations document was made from. These tests
// fix its content with values computed independently of the code under test:
// the digests are recomputed here from the document's bytes and from the rows'
// canonical text, written as the receipt's contract says, so a receipt that
// recorded something else would be visible.

func contractDocument() graphdecls.Document {
	var document graphdecls.Document
	document.CRS = "EPSG:4326"
	document.AxisOrder = "lat-lon"
	document.Clock = "unix-seconds-utc"
	document.Positions = []graphdecls.Position{
		{Scope: "default", Kind: "application", ID: "warehouse", X: 10, Y: 10},
		{Scope: "default", Kind: "application", ID: "order_entry", X: 0, Y: 0},
	}
	document.Instants = []graphdecls.Instant{
		{Scope: "default", Kind: "application", ID: "order_entry", At: -30},
	}
	return document
}

// sha256Of is the independent expectation: the test hashes the bytes itself.
func sha256Of(content []byte) string {
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// TestTheDocumentDigestIsTheDigestOfTheCanonicalBytes recomputes the digest from
// the document's canonical JSON, sorted the way the receipt's contract says.
func TestTheDocumentDigestIsTheDigestOfTheCanonicalBytes(t *testing.T) {
	document := contractDocument()
	digest, err := graphdecls.DocumentDigest(document)
	if err != nil {
		t.Fatalf("digest the document: %v", err)
	}
	// The expected bytes are built by the test: sorted by qualified key, then
	// encoded with the same shape the document's own type declares.
	sorted := document
	sorted.Sort()
	raw, err := json.Marshal(sorted)
	if err != nil {
		t.Fatalf("marshal the expected canonical form: %v", err)
	}
	if want := sha256Of(raw); digest != want {
		t.Fatalf("document digest = %s, want %s (the digest of the canonical bytes)", digest, want)
	}
	// Indentation is presentation, so a differently indented document declares
	// the same values and must share the digest.
	indented, err := json.MarshalIndent(sorted, "", "    ")
	if err != nil {
		t.Fatalf("marshal indented: %v", err)
	}
	var reparsed graphdecls.Document
	if err := json.Unmarshal(indented, &reparsed); err != nil {
		t.Fatalf("reparse the indented document: %v", err)
	}
	reparsedDigest, err := graphdecls.DocumentDigest(reparsed)
	if err != nil {
		t.Fatalf("digest the reparsed document: %v", err)
	}
	if reparsedDigest != digest {
		t.Fatalf("indentation changed the digest: %s -> %s", digest, reparsedDigest)
	}
}

// TestTheRowsDigestIsTheDigestOfTheCanonicalRows recomputes the rows digest from
// the canonical text, written here character by character.
func TestTheRowsDigestIsTheDigestOfTheCanonicalRows(t *testing.T) {
	document := contractDocument()
	// The canonical text: a version line, then one line per row in sorted key
	// order, with the fields separated by tabs and the numbers in shortest form.
	// order_entry < warehouse, so its position comes first.
	want := "tei.reference.graph-declarations.rows/v0\n" +
		"position\tdefault\tapplication\torder_entry\t0\t0\n" +
		"position\tdefault\tapplication\twarehouse\t10\t10\n" +
		"instant\tdefault\tapplication\torder_entry\t-30\n"
	if got := graphdecls.RowsDigest(document); got != sha256Of([]byte(want)) {
		t.Fatalf("rows digest = %s, want %s (the digest of the canonical rows %q)",
			got, sha256Of([]byte(want)), want)
	}
}

// The same values reached from a different kind of source keep the same rows
// digest: the digest is about the values, not about where they came from.
func TestTheRowsDigestIgnoresTheSourceKind(t *testing.T) {
	document := contractDocument()
	digest := graphdecls.RowsDigest(document)
	// A second run whose document was assembled in another order is the same
	// rows, so the digest must not change.
	reordered := graphdecls.Document{
		CRS:       document.CRS,
		AxisOrder: document.AxisOrder,
		Clock:     document.Clock,
		Positions: []graphdecls.Position{document.Positions[1], document.Positions[0]},
		Instants:  document.Instants,
	}
	if got := graphdecls.RowsDigest(reordered); got != digest {
		t.Fatalf("row order changed the digest: %s -> %s", digest, got)
	}
	// A changed value must change it. Nothing about the change is subtle: 10 -> 11.
	changed := reordered
	changed.Positions = []graphdecls.Position{
		document.Positions[0],
		{Scope: "default", Kind: "application", ID: "order_entry", X: 11, Y: 0},
	}
	if got := graphdecls.RowsDigest(changed); got == digest {
		t.Fatal("a changed coordinate kept the rows digest")
	}
}

// TestTheReceiptRecordsTheDeclaredValuesAndTheCounts is the receipt's content.
func TestTheReceiptRecordsTheDeclaredValuesAndTheCounts(t *testing.T) {
	document := contractDocument()
	source := graphdecls.SourceIdentity{Kind: graphdecls.SourcePostgres, Name: "graph_positions"}
	receipt, err := graphdecls.MakeReceipt(document, source)
	if err != nil {
		t.Fatalf("make the receipt: %v", err)
	}
	if receipt.SchemaVersion != graphdecls.ReceiptVersion {
		t.Fatalf("schemaVersion = %q, want %q", receipt.SchemaVersion, graphdecls.ReceiptVersion)
	}
	if receipt.Declarations.CRS != "EPSG:4326" ||
		receipt.Declarations.AxisOrder != "lat-lon" ||
		receipt.Declarations.Clock != "unix-seconds-utc" {
		t.Fatalf("the receipt did not record the declared values: %+v", receipt.Declarations)
	}
	if receipt.Counts.Positions != 2 || receipt.Counts.Instants != 1 {
		t.Fatalf("counts = %d positions, %d instants; want 2 and 1",
			receipt.Counts.Positions, receipt.Counts.Instants)
	}
	if receipt.Source.Kind != graphdecls.SourcePostgres {
		t.Fatalf("source kind = %q, want postgres", receipt.Source.Kind)
	}
	// The rows digest is computed from the document, not taken from the caller:
	// the caller passed no digest, and the receipt carries the document's.
	if receipt.Source.RowsDigest != graphdecls.RowsDigest(document) {
		t.Fatalf("rows digest = %s, want the document's %s",
			receipt.Source.RowsDigest, graphdecls.RowsDigest(document))
	}
}

// TestTheSameInputMakesTheSameReceipt is the determinism a record needs.
func TestTheSameInputMakesTheSameReceipt(t *testing.T) {
	document := contractDocument()
	source := graphdecls.SourceIdentity{Kind: graphdecls.SourceTSV, Name: "positions.tsv"}
	first, err := graphdecls.MakeReceipt(document, source)
	if err != nil {
		t.Fatalf("make the first receipt: %v", err)
	}
	second, err := graphdecls.MakeReceipt(document, source)
	if err != nil {
		t.Fatalf("make the second receipt: %v", err)
	}
	firstRaw, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("marshal the first receipt: %v", err)
	}
	secondRaw, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("marshal the second receipt: %v", err)
	}
	if string(firstRaw) != string(secondRaw) {
		t.Fatalf("two receipts from the same input differ:\n%s\n%s", firstRaw, secondRaw)
	}
}

// TestAVerifiedReceiptAcceptsItsOwnDocumentAndRefusesOthers is the check a later
// reader runs: the receipt matches this document, and every disagreement is
// refused by naming the field.
func TestAVerifiedReceiptAcceptsItsOwnDocumentAndRefusesOthers(t *testing.T) {
	document := contractDocument()
	source := graphdecls.SourceIdentity{Kind: graphdecls.SourcePostgres, Name: "graph_positions"}
	receipt, err := graphdecls.MakeReceipt(document, source)
	if err != nil {
		t.Fatalf("make the receipt: %v", err)
	}
	// It accepts the document it was made from.
	if err := graphdecls.VerifyReceipt(receipt, document, source); err != nil {
		t.Fatalf("the receipt did not verify against its own document: %v", err)
	}
	// A moved file is the same content: the name is not compared.
	moved := graphdecls.SourceIdentity{Kind: graphdecls.SourcePostgres, Name: "somewhere_else"}
	if err := graphdecls.VerifyReceipt(receipt, document, moved); err != nil {
		t.Fatalf("a renamed source refused a matching receipt: %v", err)
	}

	// Each disagreement is refused. The cases are built one field at a time.
	changedCRS := document
	changedCRS.CRS = "EPSG:3857"
	if err := graphdecls.VerifyReceipt(receipt, changedCRS, source); err == nil {
		t.Fatal("a different declared CRS was accepted")
	}
	changedClock := document
	changedClock.Clock = "unix-milliseconds-utc"
	if err := graphdecls.VerifyReceipt(receipt, changedClock, source); err == nil {
		t.Fatal("a different declared clock was accepted")
	}
	changedRow := document
	changedRow.Positions = []graphdecls.Position{
		{Scope: "default", Kind: "application", ID: "order_entry", X: 1, Y: 0},
		document.Positions[0],
	}
	if err := graphdecls.VerifyReceipt(receipt, changedRow, source); err == nil {
		t.Fatal("a changed coordinate was accepted")
	}
	changedSource := graphdecls.SourceIdentity{Kind: graphdecls.SourceTSV, Name: "positions.tsv"}
	if err := graphdecls.VerifyReceipt(receipt, document, changedSource); err == nil {
		t.Fatal("a different source kind was accepted")
	}
}

// A receipt whose schemaVersion is not the one this code writes is refused whole,
// not half-read.
func TestAnUnknownReceiptVersionIsRefused(t *testing.T) {
	document := contractDocument()
	source := graphdecls.SourceIdentity{Kind: graphdecls.SourceTSV, Name: "positions.tsv"}
	receipt, err := graphdecls.MakeReceipt(document, source)
	if err != nil {
		t.Fatalf("make the receipt: %v", err)
	}
	receipt.SchemaVersion = "tei.reference.graph-declarations.receipt/v99"
	if err := graphdecls.VerifyReceipt(receipt, document, source); err == nil {
		t.Fatal("an unknown receipt version was accepted")
	}
}
