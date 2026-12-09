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
	// the same way, and the walkthrough changes no fixture file. The asset
	// is the lines projection's own shape: the query maps the row key
	// (order_no) first, so the header row carries its display name too.
	root := fillWorkspaceWithTemplate(t, linesFillSheet)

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
		// record fields name, then the browse table's own header row —
		// which carries the row key's display name first, because the
		// query maps order_no and the projection's columns follow it.
		`<is><t>Order lines</t></is>`,
		`<is><t>受注番号</t></is>`,
		`<is><t>顧客名</t></is>`,
		`<c r="A4" t="inlineStr"><is><t>受注番号</t></is></c>`,
		`<c r="B4" t="inlineStr"><is><t>item</t></is></c>`,
		`<c r="C4" t="inlineStr"><is><t>quantity</t></is></c>`,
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

	// ── 2. The same document as a PDF, without a Japanese face ───────────
	//
	// The built-in faces carry WinAnsi: the row key's display name
	// (受注番号) is outside them, and the render refuses instead of
	// substituting — a report that prints a glyph it does not have is
	// worse than one that refuses to render. The refusal is the JSON
	// envelope naming the medium and the character, and a reader who
	// needs the Japanese PDF supplies a face (step 3 does).
	pdf, code, stderr := walkthroughRun(t, root, "-format", "pdf")
	if code != 1 || stderr != "" {
		t.Fatalf("the pdf view was not refused: exit=%d stderr=%q output=%q", code, stderr, string(pdf[:minInt(len(pdf), 120)]))
	}
	var refusal struct {
		OK    bool `json:"ok"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(pdf, &refusal); err != nil {
		t.Fatalf("the refusal is not one JSON envelope: %v (%q)", err, string(pdf[:minInt(len(pdf), 120)]))
	}
	if refusal.OK || refusal.Error.Code != "VIEW_MEDIUM_UNSUPPORTED_TEXT" {
		t.Fatalf("the pdf refusal is not the unsupported-text refusal: %v", refusal)
	}
	if !strings.Contains(refusal.Error.Message, "受") {
		t.Fatalf("the refusal does not name the character the faces cannot carry: %v", refusal)
	}

	// ── 3. The book form, with a face the caller supplies ────────────────
	//
	// The same Pattern laid out as a book, with the face the caller
	// supplies: cover + contents + body + index + colophon. The contents
	// names the sections and the Index line, and the colophon repeats the
	// meaning and the layout the book was made from. The issuance envelope
	// carries the supplied face and the later issuedAt. A machine without
	// the face skips: the walkthrough's font-supplied steps run where the
	// face the caller chose exists.
	font := filepath.Join("C:\\Windows\\Fonts", "yumin.ttf")
	if _, err := os.Stat(font); err != nil {
		t.Skip("no standalone Japanese TrueType font on this machine; the font-supplied book was not drawn")
	}
	book, code, stderr := walkthroughRun(t, root,
		"-format", "pdf", "-report-book", "-report-font", font, "-report-issued-at", "2026-12-09T12:00:00Z")
	if code != 0 || stderr != "" {
		t.Fatalf("the book view failed: exit=%d stderr=%q", code, stderr)
	}
	// The font-supplied book's drawn text is Identity-H hex, so the drawn
	// markers ("Contents", "Index", …) cannot be read from the raw bytes —
	// the ASCII book tests cover those. What this walkthrough pins for the
	// font-supplied book is the page count (the reservation the envelope's
	// reader relies on) and the envelope: the supplied face, the later
	// issuedAt, the report and its medium, and the content digest.
	if pages := strings.Count(string(book), "\nendstream"); pages != 6 {
		t.Fatalf("pages = %d, want cover + contents + body + index + colophon", pages)
	}
	bookEnvelope := walkthroughEnvelope(t, book)
	if bookEnvelope["report"] != "order_entry.lines" || bookEnvelope["media"] != "pdf" {
		t.Fatalf("the book envelope does not name the report and its medium: %v", bookEnvelope)
	}
	if bookEnvelope["face"] != "YuMincho-Regular" || bookEnvelope["issuedAt"] != "2026-12-09T12:00:00Z" {
		t.Fatalf("the book envelope does not carry the supplied face and the later issuedAt: %v", bookEnvelope)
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
	// The record_gap Pattern's fill against the lines asset refuses on the
	// AMBIGUITY the asset carries: the row key's display name is printed
	// twice (the label row and the table's header row), so the fill cannot
	// tell which cell is the value's place — and it refuses naming the
	// field and the count rather than guessing. And -report-book asked of
	// a workbook is refused, not ignored: a caller that asked for a book
	// and got a workbook would not know the request was discarded. (The
	// not-named refusal is pinned by the dedicated fill tests with their
	// own asset, which name no such label twice.)
	gap, code, _ := runFillView(t, root, "record_gap")
	var result struct {
		OK    bool                           `json:"ok"`
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(gap, &result); err != nil {
		t.Fatalf("the refusal is not one JSON envelope: %v (%q)", err, string(gap[:minInt(len(gap), 200)]))
	}
	if code != 1 || result.OK || result.Error.Code != "VIEW_FAILED" ||
		!strings.Contains(result.Error.Message, "受注番号") ||
		!strings.Contains(result.Error.Message, "2 cells") {
		t.Fatalf("the ambiguous field was not refused with its name: exit=%d result=%s", code, gap)
	}
	bookRefused, code, _ := walkthroughRun(t, root, "-format", "xlsx", "-report-book")
	gotCode, _ := viewEnvelopeError(t, bookRefused)
	if code != 2 || gotCode != "INVALID_ARGUMENT" {
		t.Fatalf("-report-book with -format xlsx was not refused: exit=%d code=%q output=%s", code, gotCode, bookRefused)
	}
}
