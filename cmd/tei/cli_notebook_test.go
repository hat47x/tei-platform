package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// notebookRun executes the real CLI in dir and returns the streams and exit
// code. The tests assert process behaviour, not an in-process call, because
// the exit code and the file effects are the contract.
func runNotebookCLI(t *testing.T, dir string, args ...string) (string, string, int) {
	t.Helper()
	binary := sharedCLIBinary(t)
	command := exec.Command(binary, args...)
	command.Dir = dir
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	code := 0
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("notebook %v: %v", args, err)
		}
		code = exit.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

// notebookFixture writes a CSV and a Markdown notebook in a temporary
// directory. Relative load() paths are resolved from the notebook's directory,
// so the notebook and its data travel together.
func notebookFixture(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	csv := "region,product,amount,qty\nEast,Alpha,120,2\nWest,Beta,80,3\nEast,Beta,45,1\nWest,Alpha,200,4\nNorth,Alpha,60,2\n"
	if err := os.WriteFile(filepath.Join(dir, "orders.csv"), []byte(csv), 0o600); err != nil {
		t.Fatal(err)
	}
	notebook := "# Orders\n\n```tei\n" +
		"orders = load(\"orders.csv\")\n" +
		"big = filter(orders, amount > 50)\n" +
		"count(big)\n" +
		"total = sum(orders, amount)\n" +
		"total\n" +
		"by_region = summarize(orders, region, sum(amount) as revenue, count() as n)\n" +
		"by_region\n" +
		"chart(by_region, kind=\"bar\", x=\"region\", y=\"revenue\", title=\"Revenue by region\")\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(dir, "orders.md"), []byte(notebook), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, notebook
}

// TestNotebookCLIRunsDocument is the end-to-end expectation: a document is
// parsed, its cells share one session, and the table, number and figure all
// reach stdout.
func TestNotebookCLIRunsDocument(t *testing.T) {
	dir, _ := notebookFixture(t)
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-file", "orders.md")
	if code != 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	for _, want := range []string{
		"orders = table(5 rows, 4 columns)",
		"4",
		"total = 505",
		"| East | 165 | 2 |",
		"[figure: svg",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout does not contain %q:\n%s", want, stdout)
		}
	}
	if stderr != "" {
		t.Errorf("stderr=%q", stderr)
	}
}

// TestNotebookCLIJSONTranscript keeps the machine-readable contract: values
// travel as kinds and data, not only as printed text.
func TestNotebookCLIJSONTranscript(t *testing.T) {
	dir, _ := notebookFixture(t)
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-file", "orders.md", "-json")
	if code != 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	var document struct {
		SchemaVersion string `json:"schemaVersion"`
		Command       string `json:"command"`
		Title         string `json:"title"`
		OK            bool   `json:"ok"`
		Cells         []struct {
			Kind         string `json:"kind"`
			Code         string `json:"code"`
			Observations []struct {
				Name  string `json:"name"`
				Value struct {
					Kind  string `json:"kind"`
					Table struct {
						Columns []struct {
							Name string `json:"name"`
							Kind string `json:"kind"`
						} `json:"columns"`
						Rows [][]any `json:"rows"`
					} `json:"table"`
				} `json:"value"`
			} `json:"observations"`
		} `json:"cells"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode transcript: %v\n%s", err, stdout)
	}
	if document.SchemaVersion != notebookSchemaVersion || document.Command != "notebook" || !document.OK {
		t.Fatalf("transcript header=%+v", document)
	}
	if document.Title != "Orders" {
		t.Fatalf("title=%q", document.Title)
	}
	var tableRows int
	for _, cell := range document.Cells {
		for _, observation := range cell.Observations {
			if observation.Name == "by_region" && observation.Value.Kind == "table" {
				tableRows = len(observation.Value.Table.Rows)
				if got := observation.Value.Table.Columns[0].Name; got != "region" {
					t.Fatalf("first column=%q", got)
				}
			}
		}
	}
	if tableRows != 3 {
		t.Fatalf("by_region rows=%d", tableRows)
	}
}

// TestNotebookCLIAssertionFailureExits1 is the trial check: a false expect()
// is a negative answer, not an invalid input.
func TestNotebookCLIAssertionFailureExits1(t *testing.T) {
	dir, _ := notebookFixture(t)
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-eval", `expect(1 + 1, 3, "two")`)
	if code != 1 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "FAIL two") || !strings.Contains(stderr, "expected=3") {
		t.Fatalf("stderr=%q", stderr)
	}
}

// TestNotebookCLIBadCellExits2 keeps an expression error distinct from a
// negative answer: the caller has to fix the cell.
func TestNotebookCLIBadCellExits2(t *testing.T) {
	dir, _ := notebookFixture(t)
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-eval", "bogus(1)")
	if code != 2 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "unknown function") {
		t.Fatalf("stderr=%q", stderr)
	}
}

// TestNotebookCLIWritesHTMLAndXLSX covers the Excel replacement: both artifacts
// come from the same run, and a second run refuses to overwrite the first.
func TestNotebookCLIWritesHTMLAndXLSX(t *testing.T) {
	dir, _ := notebookFixture(t)
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-file", "orders.md", "-html", "report.html", "-xlsx", "data.xlsx")
	if code != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	html, err := os.ReadFile(filepath.Join(dir, "report.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "<svg") || !strings.Contains(string(html), "<table") {
		t.Fatalf("report.html lacks a figure or a table: %d bytes", len(html))
	}
	xlsx, err := os.ReadFile(filepath.Join(dir, "data.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	if len(xlsx) == 0 {
		t.Fatal("data.xlsx is empty")
	}
	// The workbook is a zip with one worksheet per table. Read the workbook
	// index and every worksheet so the check covers the Excel shape, not only
	// that a file exists.
	archive, err := zip.OpenReader(filepath.Join(dir, "data.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	var sheets, book string
	for _, entry := range archive.File {
		if entry.Name == "xl/workbook.xml" || (strings.HasPrefix(entry.Name, "xl/worksheets/sheet") && strings.HasSuffix(entry.Name, ".xml")) {
			reader, err := entry.Open()
			if err != nil {
				t.Fatal(err)
			}
			bytes, err := io.ReadAll(reader)
			_ = reader.Close()
			if err != nil {
				t.Fatal(err)
			}
			if entry.Name == "xl/workbook.xml" {
				book = string(bytes)
				continue
			}
			sheets += string(bytes)
		}
	}
	for _, name := range []string{"orders", "big", "by_region"} {
		if !strings.Contains(book, `name="`+name+`"`) {
			t.Fatalf("workbook does not name the table %q: %s", name, book)
		}
	}
	if !strings.Contains(sheets, "East") || !strings.Contains(sheets, "165") {
		t.Fatalf("worksheets lack the notebook's values: %d bytes", len(sheets))
	}
	previous := string(xlsx)
	stdout, stderr, code = runNotebookCLI(t, dir, "notebook", "-file", "orders.md", "-xlsx", "data.xlsx")
	if code != 2 {
		t.Fatalf("second exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "refusing to overwrite") {
		t.Fatalf("stderr=%q", stderr)
	}
	again, err := os.ReadFile(filepath.Join(dir, "data.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != previous {
		t.Fatal("the existing workbook changed")
	}
}

// TestNotebookCLIPromotes determines what "trial to formal artifact" means
// here: one directory with the report, the replayable notebook, the workbook
// and a manifest whose digests cover the files.
func TestNotebookCLIPromotes(t *testing.T) {
	dir, _ := notebookFixture(t)
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-file", "orders.md", "-promote", "promoted")
	if code != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	for _, name := range []string{"report.html", "notebook.md", "notebook.ipynb", "data.xlsx", "app.html", "manifest.json"} {
		if _, err := os.Stat(filepath.Join(dir, "promoted", name)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	bytes, err := os.ReadFile(filepath.Join(dir, "promoted", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		SchemaVersion string   `json:"schemaVersion"`
		Command       string   `json:"command"`
		Title         string   `json:"title"`
		OK            bool     `json:"ok"`
		NextSteps     []string `json:"nextSteps"`
		Cells         []string `json:"cells"`
		Bindings      []struct {
			Name   string `json:"name"`
			Kind   string `json:"kind"`
			Digest string `json:"digest"`
		} `json:"bindings"`
		Files []struct {
			Name   string `json:"name"`
			Digest string `json:"digest"`
		} `json:"files"`
	}
	if err := json.Unmarshal(bytes, &manifest); err != nil {
		t.Fatalf("manifest: %v\n%s", err, bytes)
	}
	if manifest.SchemaVersion != notebookPromotionSchema || manifest.Command != "notebook" || manifest.Title != "Orders" || !manifest.OK {
		t.Fatalf("manifest header=%+v", manifest)
	}
	if len(manifest.NextSteps) != 2 || !strings.Contains(manifest.NextSteps[0], "replay:") {
		t.Fatalf("promotion next steps=%v", manifest.NextSteps)
		t.Fatalf("manifest header=%+v", manifest)
	}
	if len(manifest.Cells) != 1 || len(manifest.Bindings) < 3 {
		t.Fatalf("manifest cells=%d bindings=%d", len(manifest.Cells), len(manifest.Bindings))
	}
	if len(manifest.Files) != 6 {
		t.Fatalf("manifest files=%v", manifest.Files)
	}
	var sawCSV bool
	for _, file := range manifest.Files {
		if !strings.HasPrefix(file.Digest, "sha256:") {
			t.Fatalf("file digest=%q", file.Digest)
		}
		if file.Name == "orders.csv" {
			sawCSV = true
		}
	}
	if !sawCSV {
		t.Fatalf("the loaded data file was not promoted: %v", manifest.Files)
	}
	// The promoted notebook must replay: its load(\"orders.csv\") now resolves
	// inside the promotion directory, where the data was copied.
	replayOut, replayErr, replayCode := runNotebookCLI(t, filepath.Join(dir, "promoted"), "notebook", "-file", "notebook.md")
	if replayCode != 0 || !strings.Contains(replayOut, "505") {
		t.Fatalf("replay exit=%d stdout=%q stderr=%q", replayCode, replayOut, replayErr)
	}
	stdout, stderr, code = runNotebookCLI(t, dir, "notebook", "-file", "orders.md", "-promote", "promoted")
	if code != 2 || !strings.Contains(stderr, "not empty") {
		t.Fatalf("second promote exit=%d stderr=%q", code, stderr)
	}
}

// TestNotebookCLIRecordAppends covers the interactive-to-document step: an
// -eval trial can be written down as a notebook and resumed later.
func TestNotebookCLIRecordAppends(t *testing.T) {
	dir := t.TempDir()
	if stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-eval", "x = 1", "-record", "trial.md"); code != 0 {
		t.Fatalf("first exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-eval", "y = 2", "-record", "trial.md"); code != 0 {
		t.Fatalf("second exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	bytes, err := os.ReadFile(filepath.Join(dir, "trial.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(bytes)
	if strings.Count(text, "```tei") != 2 || !strings.Contains(text, "# notebook") {
		t.Fatalf("recorded notebook=\n%s", text)
	}
}

// TestNotebookCLIRejectsSQLWrites keeps the read-only database boundary at the
// command line, where a user would otherwise assume -db is writable.
func TestNotebookCLIRejectsSQLWrites(t *testing.T) {
	dir := t.TempDir()
	database, err := sql.Open("sqlite", filepath.Join(dir, "sales.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err := database.Exec(`CREATE TABLE sales(region TEXT, amount REAL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO sales VALUES ('East', 10.5)`); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-db", "sales.db",
		"-eval", `rows = sql("SELECT region, amount FROM sales"); rows`)
	if code != 0 {
		t.Fatalf("select exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "East") {
		t.Fatalf("stdout=%q", stdout)
	}
	_, stderr, code = runNotebookCLI(t, dir, "notebook", "-db", "sales.db", "-eval", `sql("DELETE FROM sales")`)
	if code != 2 || !strings.Contains(stderr, "only SELECT") {
		t.Fatalf("write exit=%d stderr=%q", code, stderr)
	}
}

// TestNotebookCLIRepeatableEval is the interactive trial: two -eval flags form
// one session in order, so the second cell reads the first cell's name.
func TestNotebookCLIRepeatableEval(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-eval", "x = 2", "-eval", "x * 3")
	if code != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "6") {
		t.Fatalf("stdout=%q", stdout)
	}
}

// TestNotebookCLIHelpAndMissingInput fixes the two entry errors a person
// meets first: -h explains, and no input is a caller error.
func TestNotebookCLIHelpAndMissingInput(t *testing.T) {
	stdout, stderr, code := runNotebookCLI(t, t.TempDir(), "notebook", "-h")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "tei notebook") {
		t.Fatalf("help exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	stdout, stderr, code = runNotebookCLI(t, t.TempDir(), "notebook")
	if code != 2 || !strings.Contains(stderr, "needs -file") {
		t.Fatalf("missing input exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

// TestNotebookCLIKeepGoing proves the explicit continuation: with -keep-going
// a later cell runs after a failure, and the run still exits invalid-input.
func TestNotebookCLIKeepGoing(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-keep-going",
		"-eval", "bogus(1)", "-eval", "1 + 1")
	if code != 2 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "2") || !strings.Contains(stderr, "unknown function") {
		t.Fatalf("stdout=%q stderr=%q", stdout, stderr)
	}
}

// TestNotebookCLIPromoteRefusesAFailedRun keeps a failed evaluation from
// being published as an accepted artifact.
func TestNotebookCLIPromoteRefusesAFailedRun(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-eval", "bogus(1)", "-promote", "failed-promo")
	if code != 2 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "run failed") {
		t.Fatalf("stderr=%q", stderr)
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "failed-promo")); err == nil && len(entries) > 0 {
		t.Fatalf("a failed run was promoted: %v", entries)
	}
}

// TestNotebookCLIConfinesSaveAndLoad keeps the command-line path boundary:
// a cell cannot write beside its notebook.
func TestNotebookCLIConfinesSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	notebook := "# Confined\n\n```tei\nrows = load(\"orders.csv\")\nsave(rows, \"../escaped.csv\")\n```\n"
	if err := os.WriteFile(filepath.Join(dir, "ordinates.md"), []byte(notebook), 0o600); err != nil {
		t.Fatal(err)
	}
	// A notebook directory of its own under dir.
	sub := filepath.Join(dir, "book")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "orders.csv"), []byte("a\n1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "trial.md"), []byte(notebook), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runNotebookCLI(t, sub, "notebook", "-file", "trial.md")
	if code != 2 || !strings.Contains(stderr, "outside the notebook root") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "escaped.csv")); err == nil {
		t.Fatal("save escaped the notebook root")
	}
}

// runNotebookCLIWithStdin is the REPL test driver: the cells come from a
// pipe, not from an -eval argument, so the session has to read them.
func runNotebookCLIWithStdin(t *testing.T, dir, stdin string, args ...string) (string, string, int) {
	t.Helper()
	binary := sharedCLIBinary(t)
	command := exec.Command(binary, args...)
	command.Dir = dir
	command.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	code := 0
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("notebook %v: %v", args, err)
		}
		code = exit.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

// TestNotebookCLIReadsAndWritesIPynb is the Jupyter interoperability test:
// a code cell is executed, the result is written as nbformat 4, and the file
// it wrote can be read back and run again.
func TestNotebookCLIReadsAndWritesIPynb(t *testing.T) {
	dir, _ := notebookFixture(t)
	ipynb := `{
 "nbformat": 4,
 "nbformat_minor": 5,
 "metadata": {},
 "cells": [
  {"cell_type": "markdown", "metadata": {}, "source": ["# From Jupyter\n", "\n", "A prose cell.\n"]},
  {"cell_type": "code", "metadata": {}, "execution_count": null, "outputs": [],
   "source": ["orders = load(\"orders.csv\")\n", "total = sum(orders, amount)\n", "total\n"]}
 ]
}`
	if err := os.WriteFile(filepath.Join(dir, "from.ipynb"), []byte(ipynb), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-file", "from.ipynb", "-ipynb", "out.ipynb")
	if code != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "505") {
		t.Fatalf("stdout=%q", stdout)
	}
	bytes, err := os.ReadFile(filepath.Join(dir, "out.ipynb"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		NBFormat int `json:"nbformat"`
		Cells    []struct {
			CellType string          `json:"cell_type"`
			Source   json.RawMessage `json:"source"`
			Outputs  []struct {
				OutputType string `json:"output_type"`
			} `json:"outputs"`
		} `json:"cells"`
	}
	if err := json.Unmarshal(bytes, &document); err != nil {
		t.Fatalf("decode written ipynb: %v", err)
	}
	if document.NBFormat != 4 || len(document.Cells) != 2 {
		t.Fatalf("ipynb header=%+v", document)
	}
	if document.Cells[1].CellType != "code" || len(document.Cells[1].Outputs) == 0 {
		t.Fatalf("code cell lost its outputs: %+v", document.Cells[1])
	}
	// The written notebook is readable through the same -file path.
	stdout, stderr, code = runNotebookCLI(t, dir, "notebook", "-file", "out.ipynb")
	if code != 0 || !strings.Contains(stdout, "505") {
		t.Fatalf("replay exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

// TestNotebookCLIREPLKeepsBindingsAcrossCells is the interactive expectation:
// two cells separated by a blank line share one session, and :quit ends it.
func TestNotebookCLIREPLKeepsBindingsAcrossCells(t *testing.T) {
	dir := t.TempDir()
	stdin := "x = 2\n\ny = x + 1\n\ny\n\n:quit\n"
	stdout, stderr, code := runNotebookCLIWithStdin(t, dir, stdin, "notebook", "-repl", "-eval", "base = 10")
	if code != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "base = 10") || !strings.Contains(stdout, "y = 3") || !strings.Contains(stdout, "3") {
		t.Fatalf("stdout=%q", stdout)
	}
}

// TestNotebookCLIREPLContinuesAfterAnError keeps a typed mistake from ending
// the session, while the run still exits invalid-input.
func TestNotebookCLIREPLContinuesAfterAnError(t *testing.T) {
	dir := t.TempDir()
	stdin := "bogus(1)\n\n1 + 1\n\n"
	stdout, stderr, code := runNotebookCLIWithStdin(t, dir, stdin, "notebook", "-repl")
	if code != 2 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "unknown function") || !strings.Contains(stdout, "2") {
		t.Fatalf("stdout=%q stderr=%q", stdout, stderr)
	}
}

// TestNotebookCLIREPLRecordWritesTheTypedCells connects the interactive trial
// to a notebook document.
func TestNotebookCLIREPLRecordWritesTheTypedCells(t *testing.T) {
	dir := t.TempDir()
	stdin := "x = 1\n\nx = x + 1\n\n:quit\n"
	if stdout, stderr, code := runNotebookCLIWithStdin(t, dir, stdin, "notebook", "-repl", "-record", "trial.md"); code != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	bytes, err := os.ReadFile(filepath.Join(dir, "trial.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(bytes), "```tei") != 2 {
		t.Fatalf("recorded=\n%s", bytes)
	}
}

// TestNotebookCLITranscriptReportsReplFailure keeps the machine-readable "ok"
// agreeing with the exit code: a failed REPL cell must not produce ok: true.
func TestNotebookCLITranscriptReportsReplFailure(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := runNotebookCLIWithStdin(t, dir, "bogus(1)\n\n", "notebook", "-repl", "-json")
	if code != 2 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	var transcript struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal([]byte(stdout), &transcript); err != nil {
		t.Fatalf("decode transcript: %v\n%s", err, stdout)
	}
	if transcript.OK {
		t.Fatalf("failed REPL transcript says ok: true\n%s", stdout)
	}
}

// TestNotebookCLIPrechecksArtifacts keeps a deterministic artifact mistake
// from leaving an earlier file behind and blocking the retry.
func TestNotebookCLIPrechecksArtifacts(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-eval", "x = 1", "-html", "r.html", "-xlsx", "d.xlsx")
	if code != 2 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "at least one bound table") {
		t.Fatalf("stderr=%q", stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "r.html")); err == nil {
		t.Fatal("r.html was written before the -xlsx refusal")
	}
	// The same run without the impossible flag must succeed.
	stdout, stderr, code = runNotebookCLI(t, dir, "notebook", "-eval", "x = 1", "-html", "r.html")
	if code != 0 {
		t.Fatalf("retry exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

// TestNotebookCLIPromoteIsAtomic covers a loaded file colliding with a
// generated name: the promotion must fail and leave no partial directory.
func TestNotebookCLIPromoteIsAtomic(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"),
		[]byte(`{"rows":[{"a":1}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	notebook := "# Collision\n\n```tei\nrows = load(\"manifest.json\")\nrows\n```\n"
	if err := os.WriteFile(filepath.Join(dir, "collision.md"), []byte(notebook), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-file", "collision.md", "-promote", "promoted")
	if code != 2 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "would replace the generated") {
		t.Fatalf("stderr=%q", stderr)
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "promoted")); err == nil {
		t.Fatalf("a failed promotion published %v", entries)
	}
	// No staging directory is left beside the destination either.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "promoted.tmp-") {
			t.Fatalf("staging directory left behind: %s", entry.Name())
		}
	}
}

// TestNotebookCLIREPLDiscardsACellOnScannerError keeps an unterminated huge
// request from executing the lines read before it.
func TestNotebookCLIREPLDiscardsACellOnScannerError(t *testing.T) {
	dir := t.TempDir()
	huge := strings.Repeat("a", 1_100_000)
	stdin := "x = 1\n" + huge + "\n\n"
	stdout, stderr, code := runNotebookCLIWithStdin(t, dir, stdin, "notebook", "-repl")
	if code != 2 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if strings.Contains(stdout, "x = 1") {
		t.Fatalf("a partial cell was executed: %q", stdout)
	}
	if !strings.Contains(stderr, "token too long") {
		t.Fatalf("stderr=%q", stderr)
	}
}

// TestNotebookCLIRecordEscapesAFence keeps a cell containing three backticks
// from closing its recorded fence and splitting the document.
func TestNotebookCLIRecordEscapesAFence(t *testing.T) {
	dir := t.TempDir()
	cell := "x = concat(\"a\n```\nb\", \"c\")\nx\n"
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-eval", cell, "-record", "trial.md")
	if code != 0 {
		t.Fatalf("record exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	bytes, err := os.ReadFile(filepath.Join(dir, "trial.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bytes), "````tei") {
		t.Fatalf("recorded fence was not lengthened:\n%s", bytes)
	}
	stdout, stderr, code = runNotebookCLI(t, dir, "notebook", "-file", "trial.md", "-json")
	if code != 0 {
		t.Fatalf("replay exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	var document struct {
		Cells []struct {
			Kind string `json:"kind"`
		} `json:"cells"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatal(err)
	}
	codeCells := 0
	for _, entry := range document.Cells {
		if entry.Kind == "code" {
			codeCells++
		}
	}
	if codeCells != 1 {
		t.Fatalf("replayed recorded cell count=%d\n%s", codeCells, stdout)
	}
}

// workspaceForCLITest names the reference workspace independently of the
// temporary directory a CLI test runs in.
func workspaceForCLITest(t *testing.T) string {
	t.Helper()
	absolute, err := filepath.Abs(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(absolute)
}

// TestNotebookCLIBridgesAReadOnlyCommand is the CLI-to-notebook connection:
// a declared read-only command's enveloped entries become a real table the
// cell can count and aggregate.
func TestNotebookCLIBridgesAReadOnlyCommand(t *testing.T) {
	dir := t.TempDir()
	workspace := workspaceForCLITest(t)
	cell := `rows = cli("model catalog", "-workspace", "` + workspace + `")
n = count(rows)
n`
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-eval", cell)
	if code != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "rows = table(") || !strings.Contains(stdout, "n = ") {
		t.Fatalf("stdout=%q", stdout)
	}
	var n int
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, "n = ") {
			if _, err := fmt.Sscanf(strings.TrimPrefix(line, "n = "), "%d", &n); err != nil {
				t.Fatalf("parse count %q: %v", line, err)
			}
		}
	}
	if n < 10 {
		t.Fatalf("model catalog table has %d rows, want a real catalog", n)
	}
}

// TestNotebookCLIRunnerRefusesUnlistedCommands keeps the allowlist closed:
// notebook itself is not a read-only catalogue entry, and a command that
// declares a write flag is excluded even though its effect is read-only.
func TestNotebookCLIRunnerRefusesUnlistedCommands(t *testing.T) {
	for _, cell := range []string{
		`cli("notebook", "-eval", "1 + 1")`,
		`cli("view", "-workspace", "x", "-application", "y")`,
		`cli("model", "-workspace", "x")`,
	} {
		stdout, stderr, code := runNotebookCLI(t, t.TempDir(), "notebook", "-eval", cell)
		if code != 2 || !strings.Contains(stderr, "not a read-only enveloped command") {
			t.Fatalf("%s: exit=%d stdout=%q stderr=%q", cell, code, stdout, stderr)
		}
	}
}

// TestNotebookCLIRunnerRefusesAnUndeclaredFlag keeps cli() inside the
// command's published grammar rather than becoming a generic flag passer.
func TestNotebookCLIRunnerRefusesAnUndeclaredFlag(t *testing.T) {
	dir := t.TempDir()
	workspace := workspaceForCLITest(t)
	cell := `cli("model catalog", "-workspace", "` + workspace + `", "-json")`
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-eval", cell)
	if code != 2 || !strings.Contains(stderr, "not in the command's declared flag set") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

// TestNotebookCLIWritesAnAnalysisApp is the Excel-to-app step: the bound
// tables become a standalone page a colleague can open without a toolchain.
func TestNotebookCLIWritesAnAnalysisApp(t *testing.T) {
	dir, _ := notebookFixture(t)
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-file", "orders.md", "-app", "app.html")
	if code != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	bytes, err := os.ReadFile(filepath.Join(dir, "app.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"by_region", "Revenue by region", "CSV of this view", `id="tei-notebook-data"`} {
		if !strings.Contains(string(bytes), want) {
			t.Errorf("app.html lacks %q", want)
		}
	}
	// The page loads no external stylesheet or script. An inline SVG namespace
	// URI is an identifier, not a fetch.
	for _, external := range []string{`<link`, `src="http`, `href="http`, `<script src=`} {
		if strings.Contains(string(bytes), external) {
			t.Errorf("app.html references a network resource: %q", external)
		}
	}
	stdout, stderr, code = runNotebookCLI(t, dir, "notebook", "-file", "orders.md", "-app", "app.html")
	if code != 2 || !strings.Contains(stderr, "refusing to overwrite") {
		t.Fatalf("second exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

// TestNotebookCLIAppNeedsATable keeps the precheck from writing an empty app.
func TestNotebookCLIAppNeedsATable(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-eval", "x = 1", "-app", "app.html", "-html", "report.html")
	if code != 2 || !strings.Contains(stderr, "-app needs at least one bound table") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "app.html")); err == nil {
		t.Fatal("an app was written without data")
	}
	if _, err := os.Stat(filepath.Join(dir, "report.html")); err == nil {
		t.Fatal("report.html was written before the -app refusal")
	}
}

// TestNotebookCLIWritesPDF covers the report-media entrance: the bound tables
// become one PDF, and a second run refuses to overwrite it.
func TestNotebookCLIWritesPDF(t *testing.T) {
	dir, _ := notebookFixture(t)
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-file", "orders.md", "-pdf", "report.pdf", "-pdf-book", "-pdf-landscape")
	if code != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	data, err := os.ReadFile(filepath.Join(dir, "report.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("report.pdf header=%q", data[:min(len(data), 12)])
	}
	stdout, stderr, code = runNotebookCLI(t, dir, "notebook", "-file", "orders.md", "-pdf", "report.pdf")
	if code != 2 || !strings.Contains(stderr, "refusing to overwrite") {
		t.Fatalf("second exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

// TestNotebookCLIPDFPrechecks keeps an impossible PDF request from writing an
// earlier artifact, and refuses PDF-only flags without -pdf.
func TestNotebookCLIPDFPrechecks(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := runNotebookCLI(t, dir, "notebook", "-eval", "x = 1", "-pdf", "empty.pdf", "-html", "r.html")
	if code != 2 || !strings.Contains(stderr, "-pdf needs at least one bound table") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "r.html")); err == nil {
		t.Fatal("r.html was written before the PDF refusal")
	}
	stdout, stderr, code = runNotebookCLI(t, dir, "notebook", "-eval", "x = 1", "-pdf-font", "font.ttf")
	if code != 2 || !strings.Contains(stderr, "require -pdf") {
		t.Fatalf("font-without-pdf exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

// TestNotebookWireSchemaLiterals pins the two wire identifiers so the
// repository plan check can find them named by a test. Changing a literal is
// a wire decision, not a refactor.
func TestNotebookWireSchemaLiterals(t *testing.T) {
	if notebookSchemaVersion != "tei.notebook/v1" {
		t.Fatalf("transcript schema=%q", notebookSchemaVersion)
	}
	if notebookPromotionSchema != "tei.notebook.promotion/v1" {
		t.Fatalf("promotion schema=%q", notebookPromotionSchema)
	}
}

// TestNotebookCLITemplatePrechecks keeps the template flags inside one
// workbook and one table, before any artifact is written.
func TestNotebookCLITemplatePrechecks(t *testing.T) {
	dir := t.TempDir()
	template := filepath.Join(dir, "template.xlsx")
	if err := os.WriteFile(template, []byte("not a workbook"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A notebook with one bound table, so the exactly-one rule is the only
	// possible refusal for the third case.
	dataDir, _ := notebookFixture(t)
	for _, test := range []struct {
		dir  string
		args []string
		want string
	}{
		{dir, []string{"notebook", "-eval", "x = 1", "-xlsx-template", template}, "requires -xlsx"},
		{dataDir, []string{"notebook", "-file", "orders.md", "-xlsx", "out.xlsx", "-xlsx-template-place", "right"}, "requires -xlsx-template"},
		{dataDir, []string{"notebook", "-file", "orders.md", "-xlsx", "out2.xlsx", "-xlsx-template", template}, "exactly one bound table"},
	} {
		stdout, stderr, code := runNotebookCLI(t, test.dir, test.args...)
		if code != 2 {
			t.Fatalf("%v exit=%d stdout=%q stderr=%q", test.args, code, stdout, stderr)
		}
		if !strings.Contains(stderr, test.want) {
			t.Fatalf("%v stderr=%q want %q", test.args, stderr, test.want)
		}
	}
}
