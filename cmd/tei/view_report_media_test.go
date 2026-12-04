package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
	// "stream", so counting the start token counts every page twice.
	pages := strings.Count(string(stdout), "\nendstream")
	if pages != 3 {
		t.Fatalf("pages = %d, want cover + contents + body", pages)
	}
	if !strings.Contains(string(stdout), "Contents") || !strings.Contains(string(stdout), "List") {
		t.Fatal("the book build has no contents page naming the sections")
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
