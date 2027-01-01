package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// runViewMedium invokes `view` at the real argv/stdout boundary with the
// reference Workspace and returns stdout, the exit code and stderr.
func runViewMedium(t *testing.T, args ...string) ([]byte, int, string) {
	t.Helper()
	binary := buildCLIForLifecycle(t)
	reference := filepath.Join("..", "..", "reference", "workspace")
	command := exec.Command(binary, append([]string{"view", "-workspace", reference}, args...)...)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("%q: CLI execution: %v", args, err)
		}
		code = exit.ExitCode()
	}
	return stdout.Bytes(), code, stderr.String()
}

// `view -format xlsx` must write one workbook to stdout and nothing else: a
// caller redirecting stdout to a file gets a file a spreadsheet program opens,
// not a JSON envelope or a stray diagnostic.
func TestViewXLSXWritesOneWorkbookToStdout(t *testing.T) {
	stdout, code, stderr := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.order_lines", "-format", "xlsx")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	reader, err := zip.NewReader(bytes.NewReader(stdout), int64(len(stdout)))
	if err != nil {
		t.Fatalf("stdout is not a workbook: %v (%q)", err, string(stdout[:minInt(len(stdout), 200)]))
	}
	names := map[string]bool{}
	for _, file := range reader.File {
		names[file.Name] = true
	}
	for _, want := range []string{
		"[Content_Types].xml",
		"xl/workbook.xml",
		"xl/worksheets/sheet1.xml",
	} {
		if !names[want] {
			t.Fatalf("the workbook has no %s: %v", want, names)
		}
	}
	if strings.Contains(string(stdout), `"schemaVersion"`) {
		t.Fatal("the workbook output carries a JSON envelope field")
	}
}

// `view -format pdf` must write one PDF to stdout.
func TestViewPDFWritesOnePDFToStdout(t *testing.T) {
	stdout, code, stderr := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.recent_orders", "-format", "pdf")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	if !bytes.HasPrefix(stdout, []byte("%PDF-1.7")) || !bytes.HasSuffix(stdout, []byte("%%EOF\n")) {
		t.Fatalf("stdout is not a PDF: %q ... %q",
			string(stdout[:minInt(len(stdout), 40)]),
			string(stdout[maxInt(0, len(stdout)-40):]))
	}
	if strings.Contains(string(stdout), `"schemaVersion"`) {
		t.Fatal("the PDF output carries a JSON envelope field")
	}
}

// The two media carry the same source identification, so a workbook and a PDF
// printed from one pattern can be compared with the revision they came from.
func TestViewMediaNameTheSourcePattern(t *testing.T) {
	workbook := xlsxSheetOf(t, mustRunXLSX(t))
	if !strings.Contains(workbook, "order_entry.order_lines") {
		t.Fatalf("the workbook does not name the pattern:\n%s", workbook)
	}
	pdf, code, stderr := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.recent_orders", "-format", "pdf")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(string(pdf), "order_entry.recent_orders") {
		t.Fatal("the PDF does not name the pattern")
	}
}

// A medium is refused for the forms that have no document: the application
// summary, a package, a command pattern and the environment read. The refusal
// is an argument error with the existing code, not a silent text fallback.
func TestViewMediaAreRefusedForFormsWithoutADocument(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		code string
	}{
		{"application", []string{"-application", "order_entry", "-format", "xlsx"}, "INVALID_ARGUMENT"},
		{"package", []string{"-application", "order_entry", "-package", "order_entry", "-format", "pdf"}, "INVALID_ARGUMENT"},
		{"command", []string{"-application", "order_entry", "-pattern", "order_entry.submit_order", "-command", "sales.order.submit", "-format", "xlsx"}, "INVALID_ARGUMENT"},
		{"environment", []string{"-application", "order_entry", "-pattern", "order_entry.order_lines", "-environment", "development", "-format", "pdf"}, "INVALID_ARGUMENT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, code, _ := runViewMedium(t, tc.args...)
			gotCode, _ := viewEnvelopeError(t, stdout)
			if code != 2 || gotCode != tc.code {
				t.Fatalf("exit=%d code=%q, want 2 / %q: %s", code, gotCode, tc.code, stdout)
			}
		})
	}
}

// The envelope that `tei commands` advertises and the value set the command
// gates on must name the same media. A medium advertised but refused would be
// a promise the command does not keep.
// A failed medium must not report success. The envelope is the failure form of
// a medium invocation, and a caller branches on `ok`; an envelope that said
// ok:true and also carried an error would be a shape no caller can act on.
//
// The case is made with a Workspace whose label the PDF face cannot encode, so
// the refusal happens after the view resolves and before any byte is written.
func TestViewMediumFailureIsNotWrittenAsASuccess(t *testing.T) {
	stdout, code, _ := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.order_lines", "-format", "pdf")
	if code == 0 {
		t.Skip("the reference Workspace's labels are encodable; the refusal path is covered by the package test")
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout, &envelope); err != nil {
		t.Fatalf("a refused medium did not answer with the JSON envelope: %v (%q)", err, string(stdout))
	}
	if envelope.OK {
		t.Fatalf("a refused medium reported ok:true: %q", string(stdout))
	}
	if envelope.Error == nil || envelope.Error.Code != "VIEW_MEDIUM_UNSUPPORTED_TEXT" {
		t.Fatalf("the envelope does not name the refusal: %q", string(stdout))
	}
}

// `view -format xlsx|pdf` writes its bytes to stdout and no diagnostic text:
// a caller redirecting stdout to a file gets the file, and anything that is not
// the file goes to stderr.
func TestViewMediumKeepsDiagnosticsOffStdout(t *testing.T) {
	stdout, code, stderr := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.recent_orders", "-format", "pdf")
	if code != 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	if stderr != "" {
		t.Fatalf("a successful medium wrote to stderr: %q", stderr)
	}
	if !bytes.HasPrefix(stdout, []byte("%PDF-")) {
		t.Fatalf("stdout does not start with the PDF header: %q", string(stdout[:minInt(len(stdout), 40)]))
	}
}

// `-report-book` is the book layout of the same document: a title page, a
// contents page naming the page each section starts on, and the body. The page
// numbers are counted from the produced file, not from the renderer's internals.
func TestViewPDFBookAddsACoverAndContents(t *testing.T) {
	stdout, code, stderr := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.recent_orders", "-format", "pdf", "-report-book")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	if !bytes.HasPrefix(stdout, []byte("%PDF-")) {
		t.Fatalf("stdout is not a PDF: %q", string(stdout[:minInt(len(stdout), 40)]))
	}
	// Count the stream ends, not the stream starts: "endstream" contains
	// "stream", so counting the start token counts every page twice. The book
	// is cover + contents + body + index + colophon.
	pages := strings.Count(string(stdout), "\nendstream")
	if pages != 5 {
		t.Fatalf("pages = %d, want cover + contents + body + index + colophon", pages)
	}
	if !strings.Contains(string(stdout), "Contents") || !strings.Contains(string(stdout), "List") {
		t.Fatal("the book build has no contents page naming the sections")
	}
	if !strings.Contains(string(stdout), "Colophon") || !strings.Contains(string(stdout), "rendered from meaning") {
		t.Fatal("the book build has no colophon naming the meaning it was rendered from")
	}
}

// -report-book is a layout of a medium, so a medium that has no page sequence
// must not silently accept it: a caller that asked for a book and got a
// workbook would not know the request was ignored.
func TestReportBookIsRefusedForXLSX(t *testing.T) {
	stdout, code, _ := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.order_lines", "-format", "xlsx", "-report-book")
	gotCode, _ := viewEnvelopeError(t, stdout)
	if code != 2 || gotCode != "INVALID_ARGUMENT" {
		t.Fatalf("exit=%d code=%q, want 2 / INVALID_ARGUMENT: %s", code, gotCode, stdout)
	}
}
func TestViewAdvertisedFormatsMatchTheGatedSet(t *testing.T) {
	var advertised []string
	for _, record := range commandCatalog().Commands {
		if record.Name != "view" {
			continue
		}
		advertised = record.ArgumentValues["format"]
		break
	}
	if len(advertised) != len(viewFormats) {
		t.Fatalf("advertised %v, gated %v", advertised, viewFormats)
	}
	for i := range advertised {
		if advertised[i] != viewFormats[i] {
			t.Fatalf("advertised %v, gated %v", advertised, viewFormats)
		}
	}
	for _, format := range viewFormats {
		if !isDocumentFormat(format) && format != "text" && format != "json" && format != "html" && format != "print" {
			t.Fatalf("format %q is gated but has no renderer", format)
		}
	}
}

func mustRunXLSX(t *testing.T) []byte {
	t.Helper()
	stdout, code, stderr := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.order_lines", "-format", "xlsx")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	return stdout
}

func xlsxSheetOf(t *testing.T, archive []byte) string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range reader.File {
		if file.Name != "xl/worksheets/sheet1.xml" {
			continue
		}
		opened, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer opened.Close()
		var buffer bytes.Buffer
		if _, err := buffer.ReadFrom(opened); err != nil {
			t.Fatal(err)
		}
		return buffer.String()
	}
	t.Fatal("the workbook has no sheet")
	return ""
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// `-report-font` embeds the caller's font, so a document with Japanese labels
// the built-in faces cannot carry becomes a PDF. The font file is named by the
// caller: TEI ships none and does not search the system, so the bytes embedded
// are the bytes at that path.
func TestViewPDFEmbedsACallerSuppliedFont(t *testing.T) {
	fontPath := `C:\Windows\Fonts\yumin.ttf`
	if info, err := os.Stat(fontPath); err != nil || info.Size() == 0 {
		t.Skip("no standalone Japanese TrueType font on this machine; the -report-font path was not exercised")
	}
	stdout, code, stderr := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-format", "pdf", "-report-font", fontPath)
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	if !bytes.HasPrefix(stdout, []byte("%PDF-")) {
		t.Fatalf("stdout is not a PDF: %q", string(stdout[:minInt(len(stdout), 40)]))
	}
	text := string(stdout)
	for _, want := range []string{"/FontFile2", "/Identity-H", "/CIDFontType2"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the PDF has no %s entry", want)
		}
	}
}

// The flag names a font file; a path that is not a font is an argument error, and
// it is refused before a half-built PDF reaches stdout.
func TestViewReportFontRefusesANonFontFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-a-font.txt")
	if err := os.WriteFile(path, []byte("this is not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, code, _ := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-format", "pdf", "-report-font", path)
	gotCode, _ := viewEnvelopeError(t, stdout)
	if code == 0 || gotCode != "VIEW_MEDIUM_UNSUPPORTED_FONT" {
		t.Fatalf("exit=%d code=%q, want a refusal: %s", code, gotCode, stdout)
	}
	// The refusal is the JSON envelope, not partial PDF bytes.
	if bytes.HasPrefix(stdout, []byte("%PDF-")) {
		t.Fatal("a refused font produced partial PDF bytes")
	}
}

// -report-font is a PDF option, so a medium with no font program refuses it
// instead of ignoring it.
func TestViewReportFontIsRefusedForXLSX(t *testing.T) {
	stdout, code, _ := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-format", "xlsx", "-report-font", "C:\\Windows\\Fonts\\yumin.ttf")
	gotCode, _ := viewEnvelopeError(t, stdout)
	if code != 2 || gotCode != "INVALID_ARGUMENT" {
		t.Fatalf("exit=%d code=%q, want 2 / INVALID_ARGUMENT: %s", code, gotCode, stdout)
	}
}

// The same options must be checked before any environment read (and without
// requiring a running database). A missing font is not silently ignored.
func TestViewPreviewLayoutOptionsBeforeRead(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.ttf")
	empty := filepath.Join(t.TempDir(), "empty.ttf")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, environment := range []bool{false, true} {
		name := "static"
		if environment {
			name = "read-backed"
		}
		t.Run(name, func(t *testing.T) {
			for _, tc := range []struct {
				name string
				args []string
				flag string
			}{
				{"book on xlsx", []string{"-format", "xlsx", "-report-book"}, "-report-book"},
				{"book on json", []string{"-format", "json", "-report-book"}, "-report-book"},
				{"font on xlsx", []string{"-format", "xlsx", "-report-font", missing}, "-report-font"},
				{"font on html", []string{"-format", "html", "-report-font", missing}, "-report-font"},
				{"missing font on pdf", []string{"-format", "pdf", "-report-font", missing}, "-report-font"},
				{"empty font on pdf", []string{"-format", "pdf", "-report-font", empty}, "-report-font"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					args := []string{"-application", "order_entry", "-pattern", "order_entry.order_lines"}
					if environment {
						args = append(args, "-environment", "development", "-input", "order_id=1001")
					}
					stdout, code, _ := runViewMedium(t, append(args, tc.args...)...)
					gotCode, message := viewEnvelopeError(t, stdout)
					if code != 2 || gotCode != "INVALID_ARGUMENT" || !strings.Contains(message, tc.flag) {
						t.Fatalf("exit=%d code=%q message=%q, want argument error naming %s: %s", code, gotCode, message, tc.flag, stdout)
					}
				})
			}
		})
	}
}

// Exercise the read-backed renderer without a database or installed font.
// If the layout is dropped before rendering, the invalid font case would
// produce the same successful PDF as the default case.
func TestReadMediumUsesSuppliedFontOptions(t *testing.T) {
	document := reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "Order",
		Source:        reportmedia.Source{Application: "sales", Pattern: "sales.orders", Kind: "browse"},
		Sections: []reportmedia.Section{{
			Heading: "Orders",
			Table: &reportmedia.Table{
				Columns: []string{"Quantity"},
				Rows:    [][]reportmedia.Cell{{reportmedia.Value("3")}},
			},
		}},
	}
	var out bytes.Buffer
	code, err := writeReadMedium(&out, document, t.TempDir(), reportmedia.FormatPDF,
		reportmedia.LayoutOptions{}, "", reportmedia.PlaceRight)
	if err != nil || code != 0 || !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("default preview: exit=%d err=%v output=%q", code, err, out.String())
	}
	out.Reset()
	code, err = writeReadMedium(&out, document, t.TempDir(), reportmedia.FormatPDF,
		reportmedia.LayoutOptions{Font: []byte("not a font")}, "", reportmedia.PlaceRight)
	if err != nil || code == 0 {
		t.Fatalf("invalid supplied font: exit=%d err=%v", code, err)
	}
	gotCode, _ := viewEnvelopeError(t, out.Bytes())
	if gotCode != "VIEW_MEDIUM_UNSUPPORTED_FONT" || bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("invalid supplied font: code=%q output=%q", gotCode, out.String())
	}
}
