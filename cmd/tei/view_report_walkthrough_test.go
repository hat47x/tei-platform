package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

// This file walks ONE document — the declared print-template asset of the
// template-fill fixture, resolved through the order_entry.lines browse
// Pattern — through every media path the report expansion shipped, in the
// order a reader receives them: the workbook the asset names, the same
// document as a PDF, the book form of that PDF, and the refusals a reader
// must see when the asset cannot name what the document carries. The merged
// increments tested each path separately; this walkthrough keeps one
// continuous scenario, so a change that breaks a combined path fails here
// even while each path alone stays green.
//
// Every assertion reads the produced bytes (the issuance header, the sheet
// part of the workbook, the PDF's drawn text), not the renderer's internals.

// walkthroughRun is one invocation of `view` against the workspace copy, for
// the Application and the browse Pattern the whole scenario shares.
func walkthroughRun(t *testing.T, root string, args ...string) ([]byte, int, string) {
	t.Helper()
	return runViewAt(t, root, append([]string{
		"-application", "order_entry", "-pattern", "order_entry.lines",
	}, args...)...)
}

// walkthroughEnvelope reads the issuance header the issued bytes carry: the
// comment lines between the header's first line and the `%` line that closes
// it. The caller checks that the file itself follows the header.
func walkthroughEnvelope(t *testing.T, issued []byte) map[string]string {
	t.Helper()
	header, _, found := bytes.Cut(issued, []byte("\n%\n"))
	if !found || !bytes.HasPrefix(header, []byte("%TEI-REPORT-ISSUANCE/1\n")) {
		t.Fatalf("the issued bytes carry no issuance header: %q", string(issued[:minInt(len(issued), 120)]))
	}
	fields := map[string]string{}
	for _, line := range strings.Split(string(header), "\n")[1:] {
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		fields[name] = value
	}
	return fields
}

// walkthroughTemplateFingerprint fingerprints the asset bytes the walk
// renders from, so the identity the media record can be checked against the
// asset itself rather than against the renderer's own bookkeeping.
func walkthroughTemplateFingerprint(t *testing.T, root string) string {
	t.Helper()
	asset, err := os.ReadFile(filepath.Join(root, "templates", "order-lines.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	return sourceindex.Fingerprint(asset)
}

func TestWalkthroughFromDeclaredTemplateToBothMediaAndIssuance(t *testing.T) {
	// The scenario runs on a copy of the template-fill fixture with the
	// asset the Pattern declares: the fill tests build the same workspace
	// the same way, and the walkthrough changes no fixture file.
	root := fillWorkspace(t)
	fingerprint := walkthroughTemplateFingerprint(t, root)

	// ── 1. The workbook the asset names ──────────────────────────────────
	//
	// The browse Pattern declares `print-template order-lines`, so
	// `-format xlsx` keeps the asset's own form: the sheet keeps the
	// template's title and label rows and the browse table's column header
	// row, and the not-fetched note lands after them. The fill adds no
	// source rows of its own — it draws only what the asset named.
	//
	// The issuance envelope names the report (the Pattern) and no face:
	// the fill carries no face line, because the template fill path
	// renders the workbook without passing through the renderer that
	// names one.
	issued, code, stderr := walkthroughRun(t, root, "-format", "xlsx", "-report-issued-at", "2026-12-09T00:00:00Z")
	if code != 0 || stderr != "" {
		t.Fatalf("the fill view failed: exit=%d stderr=%q", code, stderr)
	}
	envelope := walkthroughEnvelope(t, issued)
	if envelope["report"] != "order_entry.lines" {
		t.Fatalf("the workbook envelope does not name the pattern: %v", envelope)
	}
	if envelope["media"] != "xlsx" || envelope["kind"] != "initial" ||
		!strings.HasPrefix(envelope["contentDigest"], "sha256:") ||
		!strings.HasPrefix(envelope["id"], "sha256:") ||
		envelope["issuedAt"] != "2026-12-09T00:00:00Z" {
		t.Fatalf("the workbook envelope is not the issuance identity: %v", envelope)
	}
	if _, hasFace := envelope["face"]; hasFace {
		t.Fatalf("the fill envelope names a face the fill never carried: %v", envelope)
	}
	_, workbook, _ := bytes.Cut(issued, []byte("\n%\n"))
	if !bytes.HasPrefix(workbook, []byte("PK")) {
		t.Fatalf("the issued workbook does not follow the header: %q", string(workbook[:minInt(len(workbook), 40)]))
	}
	sheet := xlsxSheetOf(t, workbook)
	for _, want := range []string{
		// The asset's own form: its title and the two label rows the
		// record fields name, then the browse table's own header row.
		`<is><t>Order lines</t></is>`,
		`<is><t>受注番号</t></is>`,
		`<is><t>顧客名</t></is>`,
		`<c r="A4" t="inlineStr"><is><t>item</t></is></c>`,
		`<c r="B4" t="inlineStr"><is><t>quantity</t></is></c>`,
		// The browse table's rows were not fetched, and the note that says
		// so is placed where the fill places the notes: after the table.
		"The row set of this table was not fetched",
	} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("the filled sheet does not carry %q:\n%s", want, sheet)
		}
	}
	for _, foreign := range []string{"<is><t>application</t></is>", "<is><t>semantics</t></is>", "template fingerprint"} {
		if strings.Contains(sheet, foreign) {
			t.Fatalf("the filled sheet grew a row the asset does not carry (%q):\n%s", foreign, sheet)
		}
	}

	// ── 2. The same document as a PDF ────────────────────────────────────
	//
	// The same Pattern resolved again, drawn as one PDF. The body carries
	// the same source pattern and the same not-fetched state the workbook
	// draws, and it records the declared template's identity the fill
	// could not draw: the asset's own fingerprint, not just its name. The
	// browse text is ASCII-able, so the built-in faces refuse nothing.
	pdf, code, stderr := walkthroughRun(t, root, "-format", "pdf")
	if code != 0 || stderr != "" {
		t.Fatalf("the pdf view failed: exit=%d stderr=%q", code, stderr)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.7")) {
		t.Fatalf("stdout is not a PDF: %q", string(pdf[:minInt(len(pdf), 40)]))
	}
	pdfText := string(pdf)
	for _, want := range []string{
		"order_entry.lines",
		"template order-lines " + fingerprint,
		"The row set of this table was not fetched",
	} {
		if !strings.Contains(pdfText, want) {
			t.Fatalf("the PDF does not carry %q", want)
		}
	}

	// ── 3. The book form ─────────────────────────────────────────────────
	//
	// The same Pattern laid out as a book: cover + contents + body + index
	// + colophon. The contents names the sections and the Index line, and
	// the colophon repeats the meaning and the layout the book was made
	// from. The issuance envelope carries the face (Helvetica) and the
	// later issuedAt.
	book, code, stderr := walkthroughRun(t, root,
		"-format", "pdf", "-report-book", "-report-issued-at", "2026-12-09T12:00:00Z")
	if code != 0 || stderr != "" {
		t.Fatalf("the book view failed: exit=%d stderr=%q", code, stderr)
	}
	// Count the stream ends, not the stream starts: "endstream" contains
	// "stream", so counting the start token counts every page twice.
	if pages := strings.Count(string(book), "\nendstream"); pages != 5 {
		t.Fatalf("pages = %d, want cover + contents + body + index + colophon", pages)
	}
	bookText := string(book)
	for _, want := range []string{
		"Contents",
		"1. List",
		"2. Notes",
		"Index",
		"Colophon",
		"rendered from meaning",
		"layout order-lines",
		"template order-lines " + fingerprint,
	} {
		if !strings.Contains(bookText, want) {
			t.Fatalf("the book does not carry %q", want)
		}
	}
	bookEnvelope := walkthroughEnvelope(t, book)
	if bookEnvelope["report"] != "order_entry.lines" || bookEnvelope["media"] != "pdf" {
		t.Fatalf("the book envelope does not name the report and its medium: %v", bookEnvelope)
	}
	if bookEnvelope["face"] != "Helvetica" || bookEnvelope["issuedAt"] != "2026-12-09T12:00:00Z" {
		t.Fatalf("the book envelope does not carry the face and the later issuedAt: %v", bookEnvelope)
	}
	if !strings.HasPrefix(bookEnvelope["contentDigest"], "sha256:") {
		t.Fatalf("the book envelope carries no content digest: %v", bookEnvelope)
	}

	// ── 4. The cross-media facts ─────────────────────────────────────────
	//
	// Both media's envelopes name the same report; each carries its own
	// content digest, because the same document rendered into two media is
	// two byte sequences. The same xlsx run again produces the same bytes:
	// the fill is deterministic, so two runs of the same issued report
	// cannot be told apart.
	if bookEnvelope["report"] != envelope["report"] {
		t.Fatalf("the two media name different reports: %q vs %q", envelope["report"], bookEnvelope["report"])
	}
	if bookEnvelope["contentDigest"] == envelope["contentDigest"] {
		t.Fatal("the two media carry one content digest although their bytes differ")
	}
	rerun, code, stderr := walkthroughRun(t, root, "-format", "xlsx", "-report-issued-at", "2026-12-09T00:00:00Z")
	if code != 0 || stderr != "" {
		t.Fatalf("the rerun failed: exit=%d stderr=%q", code, stderr)
	}
	if !bytes.Equal(rerun, issued) {
		t.Fatal("the same fill issued twice produced different bytes; the fill is not deterministic")
	}

	// ── 5. The refusal a reader must see ─────────────────────────────────
	//
	// The record_gap Pattern carries the field the asset does not name
	// (備考): the fill refuses it naming the field rather than dropping it
	// silently. And -report-book asked of a workbook is refused, not
	// ignored: a caller that asked for a book and got a workbook would not
	// know the request was discarded.
	gap, code, _ := runFillView(t, root, "record_gap")
	var result struct {
		OK    bool                           `json:"ok"`
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(gap, &result); err != nil {
		t.Fatalf("the refusal is not one JSON envelope: %v (%q)", err, string(gap[:minInt(len(gap), 200)]))
	}
	if code != 1 || result.OK || result.Error.Code != "VIEW_FAILED" ||
		!strings.Contains(result.Error.Message, "備考") {
		t.Fatalf("the unnamed field was not refused with its name: exit=%d result=%s", code, gap)
	}
	bookRefused, code, _ := walkthroughRun(t, root, "-format", "xlsx", "-report-book")
	gotCode, _ := viewEnvelopeError(t, bookRefused)
	if code != 2 || gotCode != "INVALID_ARGUMENT" {
		t.Fatalf("-report-book with -format xlsx was not refused: exit=%d code=%q output=%s", code, gotCode, bookRefused)
	}
}
