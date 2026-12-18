package main

// P0-4 (interactive data processing): `tei notebook`.
//
// A notebook is a Markdown document whose fenced `tei` cells are executed in
// order against one session. The session binds values; later cells read them,
// filter and aggregate tables, draw figures, and export what was computed. The
// command is the CLI entrance to the same package an interactive Shell and a
// Notebook runner would use, and it deliberately adds no second interpreter:
// every cell is parsed by internal/notebook, not by this file.
//
// What this command is not: it cannot change a Workspace, it opens a database
// read-only, and promotion writes files rather than deploying an application.
// Those are the boundaries a trial surface must have before it can be trusted
// with a formal report.

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/notebook"
)

// notebookSchemaVersion is the wire contract of the -json transcript.
const notebookSchemaVersion = "tei.notebook/v1"

// notebookPromotionSchema is the wire contract of the promotion manifest.
const notebookPromotionSchema = "tei.notebook.promotion/v1"

// notebookRun is everything one invocation produced, kept so -json, -html,
// -xlsx, -record and -promote render the same run instead of re-executing it.
type notebookRun struct {
	title      string
	cells      []notebook.RenderedCell
	codeCells  []notebook.Cell
	assertions []notebook.Assertion
	session    *notebook.Session
	replFailed bool
	err        error
}

// runNotebookCommand implements `tei notebook`.
func runNotebookCommand(args []string, out io.Writer, errOut io.Writer) (int, error) {
	fs, options, evalCells := notebookFlagSet()
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(out, notebookHelpText())
			return 0, nil
		}
		fmt.Fprintf(errOut, "notebook: %v\n", err)
		return 2, nil
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(errOut, "notebook does not accept positional arguments; use -file or -eval\n")
		return 2, nil
	}
	if *options.file == "" && len(*evalCells) == 0 && !*options.repl {
		fmt.Fprintf(errOut, "notebook needs -file <notebook.md>, at least one -eval <cell>, or -repl\n")
		return 2, nil
	}
	if *options.record != "" && *options.file != "" {
		// Recording a run of a notebook that already carries its code cells
		// would append those cells to the same file, duplicating them on the
		// next resume. -promote is the artifact path for a file run.
		fmt.Fprintf(errOut, "notebook: -record is for -eval trials; use -promote for a -file run\n")
		return 2, nil
	}

	run, session := executeNotebook(options, *evalCells)
	defer session.Close()

	replFailure := 0
	if *options.transcript {
		if *options.repl {
			replFailure = runNotebookREPL(&run, session, os.Stdin, out, errOut, false)
		}
		if err := writeNotebookTranscript(out, run, options); err != nil {
			fmt.Fprintf(errOut, "notebook: %v\n", err)
			return 2, nil
		}
	} else {
		writeNotebookText(out, run)
		if *options.repl {
			replFailure = runNotebookREPL(&run, session, os.Stdin, out, errOut, true)
		}
	}

	if run.err != nil {
		fmt.Fprintf(errOut, "notebook: %v\n", run.err)
	}
	if replFailure == 2 {
		run.replFailed = true
		fmt.Fprintf(errOut, "notebook: the interactive session ended with a failed cell\n")
	}
	assertionsOK := notebookAssertionsPassed(run.assertions)
	if !assertionsOK {
		for _, assertion := range run.assertions {
			if assertion.Pass {
				continue
			}
			fmt.Fprintf(errOut, "notebook: FAIL %s: actual=%s expected=%s\n",
				assertion.Label, assertion.Actual.String(), assertion.Expected.String())
		}
	}
	if run.err != nil || run.replFailed {
		// A cell that failed can still have produced a report; writing it is
		// the caller's explicit choice, but the run itself exits invalid-input.
		writeNotebookArtifacts(options, run, out, errOut)
		return 2, nil
	}
	if code := writeNotebookArtifacts(options, run, out, errOut); code != 0 {
		return code, nil
	}
	if !assertionsOK {
		return 1, nil
	}
	return 0, nil
}

// notebookOptions is the parsed flag set. The zero values keep a trial run
// silent about files: nothing is written unless the caller names a path.
type notebookOptions struct {
	file         *string
	db           *string
	title        *string
	transcript   *bool
	html         *string
	app          *string
	ipynb        *string
	xlsx         *string
	xlsxTemplate *string
	xlsxPlace    *string
	record       *string
	promote      *string
	keepGoing    *bool
	repl         *bool
	pdf          *string
	pdfBook      *bool
	pdfLand      *bool
	pdfFont      *string
}

// notebookEvalFlag is a repeatable -eval. A flag package String would silently
// keep only the last cell, which would make a multi-cell trial lose its first
// steps.
type notebookEvalFlag []string

func (f *notebookEvalFlag) String() string { return strings.Join(*f, "\n---\n") }
func (f *notebookEvalFlag) Set(v string) error {
	*f = append(*f, v)
	return nil
}

func notebookFlagSet() (*flag.FlagSet, *notebookOptions, *notebookEvalFlag) {
	fs := flag.NewFlagSet("notebook", flag.ContinueOnError)
	options := &notebookOptions{}
	options.file = fs.String("file", "", "execute the fenced tei cells of this Markdown notebook")
	options.db = fs.String("db", "", "SQLite path or postgres:// DSN that sql() reads (read-only)")
	options.title = fs.String("title", "", "report title; defaults to the notebook's first heading")
	options.transcript = fs.Bool("json", false, "write the execution transcript as JSON")
	options.html = fs.String("html", "", "write the executed notebook as one HTML report (no-clobber)")
	options.app = fs.String("app", "", "write a standalone read-only analysis application from the bound tables (no-clobber)")
	options.ipynb = fs.String("ipynb", "", "write the executed cells as a Jupyter notebook (no-clobber)")
	options.xlsx = fs.String("xlsx", "", "write every bound table into one XLSX workbook (no-clobber)")
	options.record = fs.String("record", "", "append the executed code cells to this notebook file")
	options.promote = fs.String("promote", "", "write a reproducible artifact directory (notebook, report, workbook, manifest)")
	options.keepGoing = fs.Bool("keep-going", false, "run later cells after a cell fails")
	options.repl = fs.Bool("repl", false, "after the file/eval cells, read more cells from standard input (a blank line ends a cell)")
	options.xlsxTemplate = fs.String("xlsx-template", "", "with -xlsx: fill this XLSX template asset with exactly one bound table")
	options.xlsxPlace = fs.String("xlsx-template-place", "", "with -xlsx-template: right or below; empty means right")
	options.pdf = fs.String("pdf", "", "write every bound table as one PDF report (no-clobber)")
	options.pdfBook = fs.Bool("pdf-book", false, "with -pdf: add a title page and table of contents")
	options.pdfLand = fs.Bool("pdf-landscape", false, "with -pdf: use a landscape page for wide tables")
	options.pdfFont = fs.String("pdf-font", "", "with -pdf: a licensed TrueType font for text the built-in faces cannot encode")
	eval := &notebookEvalFlag{}
	fs.Var(eval, "eval", "execute one cell given on the command line; repeatable")
	return fs, options, eval
}

// executeNotebook parses the optional file, appends the -eval cells, and runs
// one session over every code cell. Prose is kept for the HTML report and is
// never executed.
func executeNotebook(options *notebookOptions, evalCells []string) (notebookRun, *notebook.Session) {
	run := notebookRun{title: *options.title}
	baseDir := ""
	if *options.file != "" {
		absolute := *options.file
		if resolved, err := filepath.Abs(absolute); err == nil {
			absolute = resolved
		}
		baseDir = filepath.Dir(absolute)
		data, err := os.ReadFile(*options.file)
		if err != nil {
			run.err = fmt.Errorf("read notebook %s: %w", *options.file, err)
			return run, notebook.NewSession(notebook.SessionOptions{})
		}
		var document *notebook.Notebook
		if strings.EqualFold(filepath.Ext(*options.file), ".ipynb") {
			document, err = notebook.ParseIPynb(data)
		} else {
			document, err = notebook.ParseNotebook(string(data))
		}
		if err != nil {
			run.err = fmt.Errorf("%s: %w", *options.file, err)
			return run, notebook.NewSession(notebook.SessionOptions{})
		}
		if run.title == "" {
			run.title = document.Title
		}
		run.cells = append(run.cells, proseAndCodeCells(document)...)
	}
	for index, code := range evalCells {
		line := index + 1
		run.cells = append(run.cells, notebook.RenderedCell{Cell: notebook.Cell{Kind: notebook.CellCode, Text: code, Info: "tei", StartLine: line}})
	}
	if run.title == "" {
		run.title = "notebook"
	}

	session := notebook.NewSession(notebook.SessionOptions{BaseDir: baseDir, DBPath: *options.db, CommandRunner: notebookCLIRunner()})
	// Code cells are executed in document order. A failing cell records its
	// error and stops the run unless -keep-going asked for continuation; an
	// assertion false result does not stop it, so several checks can report.
	for index := range run.cells {
		cell := run.cells[index]
		if cell.Cell.Kind != notebook.CellCode {
			continue
		}
		if strings.TrimSpace(cell.Cell.Text) == "" {
			continue
		}
		run.codeCells = append(run.codeCells, cell.Cell)
		observations, err := session.Execute(cell.Cell.Text)
		run.cells[index].Observations = observations
		if err != nil {
			run.cells[index].Error = err.Error()
			if run.err == nil {
				run.err = fmt.Errorf("cell at line %d: %w", cell.Cell.StartLine, err)
			}
			if !*options.keepGoing {
				break
			}
		}
	}
	run.assertions = session.Assertions()
	run.session = session
	return run, session
}

// proseAndCodeCells turns a parsed notebook into rendered cells without
// executing them. Execution fills the code cells' observations later.
func proseAndCodeCells(document *notebook.Notebook) []notebook.RenderedCell {
	cells := make([]notebook.RenderedCell, 0, len(document.Cells))
	for _, cell := range document.Cells {
		cells = append(cells, notebook.RenderedCell{Cell: cell})
	}
	return cells
}

// runNotebookREPL reads cells from standard input and executes them against the
// same session the file or -eval cells already used. A blank line ends a cell,
// so a multi-line expression can be typed; :quit or EOF ends the session. The
// session keeps its bindings after a failed cell, because a person typing can
// correct the next cell. It returns 2 when any cell failed and 1 when an
// assertion failed, matching the non-interactive exit codes.
func runNotebookREPL(run *notebookRun, session *notebook.Session, in io.Reader, out io.Writer, errOut io.Writer, emit bool) int {
	interactive := isTerminalInput(os.Stdin)
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var block strings.Builder
	startLine := 0
	lineNumber := 0
	failure := 0
	execute := func() {
		if strings.TrimSpace(block.String()) == "" {
			block.Reset()
			return
		}
		cell := notebook.Cell{Kind: notebook.CellCode, Text: block.String(), Info: "repl", StartLine: startLine}
		run.codeCells = append(run.codeCells, cell)
		observations, err := session.Execute(cell.Text)
		rendered := notebook.RenderedCell{Cell: cell, Observations: observations}
		if err != nil {
			rendered.Error = err.Error()
			run.replFailed = true
			if failure < 2 {
				failure = 2
			}
			fmt.Fprintf(errOut, "error: %v\n", err)
		}
		run.cells = append(run.cells, rendered)
		if emit {
			writeNotebookText(out, notebookRun{cells: []notebook.RenderedCell{rendered}})
		}
		block.Reset()
	}
	for {
		if interactive {
			fmt.Fprint(errOut, "nb> ")
		}
		if !scanner.Scan() {
			break
		}
		lineNumber++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if block.Len() == 0 {
			switch trimmed {
			case ":quit", ":exit":
				execute()
				run.assertions = session.Assertions()
				if scanner.Err() != nil {
					fmt.Fprintf(errOut, "notebook: %v\n", scanner.Err())
					return 2
				}
				if failure == 0 && !notebookAssertionsPassed(run.assertions) {
					failure = 1
				}
				return failure
			case ":help":
				fmt.Fprint(errOut, notebookREPLHelpText)
				continue
			case "":
				continue
			}
			startLine = lineNumber
		}
		if trimmed == "" {
			execute()
			continue
		}
		block.WriteString(line)
		block.WriteByte('\n')
	}
	// A scanner error means a line was too long or the input failed. The
	// pending block was not read to its end, so executing it would run a
	// partial cell (and could perform a save the reader never finished typing).
	if err := scanner.Err(); err != nil {
		block.Reset()
		run.replFailed = true
		fmt.Fprintf(errOut, "notebook: %v\n", err)
		return 2
	}
	execute()
	run.assertions = session.Assertions()
	if failure == 0 && !notebookAssertionsPassed(run.assertions) {
		failure = 1
	}
	return failure
}

const notebookREPLHelpText = "cells end at a blank line; :quit exits; bindings persist across cells\n"

// writeNotebookText prints the result of every statement. Assignments are
// shown as a compact binding line because a CLI trial has no separate variable
// inspector; tables are shown as pipe tables so their values are visible.
func writeNotebookText(out io.Writer, run notebookRun) {
	for _, cell := range run.cells {
		if cell.Cell.Kind != notebook.CellCode {
			continue
		}
		for _, observation := range cell.Observations {
			if observation.Assignment {
				switch observation.Value.Kind {
				case notebook.KindTable:
					fmt.Fprintf(out, "%s = %s\n", observation.Name, observation.Value.String())
				default:
					fmt.Fprintf(out, "%s = %s\n", observation.Name, observation.Value.String())
				}
				continue
			}
			fmt.Fprintln(out, notebookRender(observation.Value))
		}
		if cell.Error != "" {
			fmt.Fprintf(out, "error: %s\n", cell.Error)
		}
	}
}

func notebookRender(value notebook.Value) string {
	switch value.Kind {
	case notebook.KindTable:
		return renderNotebookTable(value.Table)
	case notebook.KindFigure:
		return fmt.Sprintf("[figure: svg %d bytes]", len(value.Figure))
	}
	return value.String()
}

func renderNotebookTable(table *notebook.Table) string {
	if table == nil {
		return "(null table)"
	}
	names := table.ColumnNames()
	var out strings.Builder
	out.WriteString("| ")
	out.WriteString(strings.Join(names, " | "))
	out.WriteString(" |\n|")
	for range names {
		out.WriteString(" --- |")
	}
	out.WriteString("\n")
	for _, row := range table.Rows {
		out.WriteString("| ")
		for i, cell := range row {
			if i > 0 {
				out.WriteString(" | ")
			}
			out.WriteString(strings.ReplaceAll(cell.String(), "|", "\\|"))
		}
		out.WriteString(" |\n")
	}
	return strings.TrimRight(out.String(), "\n")
}

func notebookAssertionsPassed(assertions []notebook.Assertion) bool {
	for _, assertion := range assertions {
		if !assertion.Pass {
			return false
		}
	}
	return true
}

// writeNotebookArtifacts writes the requested files. Every writer is
// no-clobber except -record, which is an explicit append to a notebook.
//
// The whole set is pre-checked before the first write: a request that cannot
// succeed (an -xlsx with no table, an existing target, a non-empty promotion
// directory) must not leave an earlier artifact behind and block the retry.
// The strictest artifact (-promote, a directory) is published first and
// -record last, so a record outside the promotion directory cannot make the
// promotion see that directory as non-empty.
func writeNotebookArtifacts(options *notebookOptions, run notebookRun, out io.Writer, errOut io.Writer) int {
	if code := notebookPrecheckArtifacts(options, run, errOut); code != 0 {
		return code
	}
	if *options.promote != "" {
		if err := notebookPromote(*options.promote, run, options); err != nil {
			fmt.Fprintf(errOut, "notebook: %v\n", err)
			return 2
		}
	}
	if *options.html != "" {
		document := notebook.HTMLDocument{Title: run.title, Cells: run.cells, Assertions: run.assertions}
		if err := notebookWriteNew(*options.html, []byte(notebook.RenderHTML(document))); err != nil {
			fmt.Fprintf(errOut, "notebook: %v\n", err)
			return 2
		}
	}
	if *options.ipynb != "" {
		bytes, err := notebook.RenderIPynb(notebook.HTMLDocument{Title: run.title, Cells: run.cells, Assertions: run.assertions})
		if err != nil {
			fmt.Fprintf(errOut, "notebook: %v\n", err)
			return 2
		}
		if err := notebookWriteNew(*options.ipynb, bytes); err != nil {
			fmt.Fprintf(errOut, "notebook: %v\n", err)
			return 2
		}
	}
	if *options.app != "" {
		bytes, err := notebook.RenderApp(run.title, notebookBoundTables(run), notebookFigures(run))
		if err != nil {
			fmt.Fprintf(errOut, "notebook: %v\n", err)
			return 2
		}
		if err := notebookWriteNew(*options.app, bytes); err != nil {
			fmt.Fprintf(errOut, "notebook: %v\n", err)
			return 2
		}
	}
	if *options.xlsx != "" {
		tables := notebookBoundTables(run)
		if *options.xlsxTemplate != "" {
			template, err := os.ReadFile(*options.xlsxTemplate)
			if err != nil {
				fmt.Fprintf(errOut, "notebook: -xlsx-template: %v\n", err)
				return 2
			}
			err = notebook.WriteXLSXTemplate(*options.xlsx, run.title, tables, template, *options.xlsxPlace)
			if err != nil {
				fmt.Fprintf(errOut, "notebook: %v\n", err)
				return 2
			}
		} else if err := notebook.WriteXLSX(*options.xlsx, run.title, tables); err != nil {
			fmt.Fprintf(errOut, "notebook: %v\n", err)
			return 2
		}
	}
	if *options.pdf != "" {
		var font []byte
		if *options.pdfFont != "" {
			bytes, err := os.ReadFile(*options.pdfFont)
			if err != nil {
				fmt.Fprintf(errOut, "notebook: -pdf-font: %v\n", err)
				return 2
			}
			font = bytes
		}
		if err := notebook.WritePDF(*options.pdf, run.title, notebookBoundTables(run), *options.pdfBook, *options.pdfLand, font); err != nil {
			fmt.Fprintf(errOut, "notebook: %v\n", err)
			return 2
		}
	}
	if *options.record != "" {
		if err := notebookRecord(*options.record, run); err != nil {
			fmt.Fprintf(errOut, "notebook: %v\n", err)
			return 2
		}
	}
	return 0
}

// notebookPrecheckArtifacts answers "can every requested write start?" before
// any of them runs. It does not replace the O_EXCL check at publication: a
// racing writer can still take the name between here and the write, and that
// refusal is correct. It only keeps a deterministic mistake (no table for
// -xlsx, a file the same run already created, a non-empty promotion directory)
// from becoming a half-written run.
func notebookPrecheckArtifacts(options *notebookOptions, run notebookRun, errOut io.Writer) int {
	checkTarget := func(label, path string) bool {
		if path == "" {
			return true
		}
		if _, err := os.Stat(filepath.Dir(path)); err != nil {
			fmt.Fprintf(errOut, "notebook: %s: directory for %s: %v\n", label, path, err)
			return false
		}
		if _, err := os.Lstat(path); err == nil {
			fmt.Fprintf(errOut, "notebook: %s: %s already exists; refusing to overwrite\n", label, path)
			return false
		}
		return true
	}
	ok := true
	ok = checkTarget("-html", *options.html) && ok
	ok = checkTarget("-app", *options.app) && ok
	ok = checkTarget("-ipynb", *options.ipynb) && ok
	ok = checkTarget("-xlsx", *options.xlsx) && ok
	ok = checkTarget("-pdf", *options.pdf) && ok
	if ok && *options.xlsx != "" && len(notebookBoundTables(run)) == 0 {
		fmt.Fprintf(errOut, "notebook: -xlsx needs at least one bound table\n")
		ok = false
	}
	if ok && *options.app != "" && len(notebookBoundTables(run)) == 0 {
		fmt.Fprintf(errOut, "notebook: -app needs at least one bound table\n")
		ok = false
	}
	if ok && *options.xlsxTemplate == "" && *options.xlsxPlace != "" {
		fmt.Fprintf(errOut, "notebook: -xlsx-template-place requires -xlsx-template\n")
		ok = false
	}
	if ok && *options.xlsxTemplate != "" {
		if *options.xlsx == "" {
			fmt.Fprintf(errOut, "notebook: -xlsx-template requires -xlsx <out.xlsx>\n")
			ok = false
		} else if len(notebookBoundTables(run)) != 1 {
			fmt.Fprintf(errOut, "notebook: -xlsx-template needs exactly one bound table, got %d\n", len(notebookBoundTables(run)))
			ok = false
		} else if info, err := os.Stat(*options.xlsxTemplate); err != nil {
			fmt.Fprintf(errOut, "notebook: -xlsx-template: %v\n", err)
			ok = false
		} else if info.IsDir() {
			fmt.Fprintf(errOut, "notebook: -xlsx-template: %s is a directory\n", *options.xlsxTemplate)
			ok = false
		}
	}
	if ok && *options.pdf != "" && len(notebookBoundTables(run)) == 0 {
		fmt.Fprintf(errOut, "notebook: -pdf needs at least one bound table\n")
		ok = false
	}
	if ok && *options.pdf == "" && (*options.pdfBook || *options.pdfLand || *options.pdfFont != "") {
		fmt.Fprintf(errOut, "notebook: -pdf-book/-pdf-landscape/-pdf-font require -pdf\n")
		ok = false
	}
	if ok && *options.pdfFont != "" {
		if info, err := os.Stat(*options.pdfFont); err != nil {
			fmt.Fprintf(errOut, "notebook: -pdf-font: %v\n", err)
			ok = false
		} else if info.IsDir() {
			fmt.Fprintf(errOut, "notebook: -pdf-font: %s is a directory\n", *options.pdfFont)
			ok = false
		}
	}
	if *options.promote != "" {
		directory := *options.promote
		if _, err := os.Stat(filepath.Dir(directory)); err != nil {
			fmt.Fprintf(errOut, "notebook: -promote: directory for %s: %v\n", directory, err)
			ok = false
		} else if info, err := os.Stat(directory); err == nil {
			if info.IsDir() {
				if entries, err := os.ReadDir(directory); err == nil && len(entries) > 0 {
					fmt.Fprintf(errOut, "notebook: -promote: %s is not empty; refusing to overwrite an existing artifact\n", directory)
					ok = false
				}
			} else {
				fmt.Fprintf(errOut, "notebook: -promote: %s exists and is not a directory\n", directory)
				ok = false
			}
		}
	}
	if !ok {
		return 2
	}
	return 0
}

func notebookFigures(run notebookRun) []string {
	var figures []string
	for _, cell := range run.cells {
		for _, observation := range cell.Observations {
			if observation.Value.Kind == notebook.KindFigure && observation.Value.Figure != "" {
				figures = append(figures, observation.Value.Figure)
			}
		}
	}
	return figures
}

// notebookBoundTables lists the table bindings a -xlsx export carries. Scalar
// bindings are not sheets: a workbook of one text value is not a spreadsheet.
func notebookBoundTables(run notebookRun) []notebook.NamedTable {
	// The run does not keep the session, so the tables are recovered from the
	// assignment observations. This is the same value the cell saw, not a
	// re-execution.
	tables := make([]notebook.NamedTable, 0, 4)
	seen := map[string]bool{}
	for _, cell := range run.cells {
		for _, observation := range cell.Observations {
			if !observation.Assignment || observation.Value.Kind != notebook.KindTable || observation.Value.Table == nil {
				continue
			}
			if seen[observation.Name] {
				// A rebinding replaces the earlier value; only the final one is
				// exported, because that is what the notebook left bound.
				for i := range tables {
					if tables[i].Name == observation.Name {
						tables[i].Table = observation.Value.Table
					}
				}
				continue
			}
			seen[observation.Name] = true
			tables = append(tables, notebook.NamedTable{Name: observation.Name, Table: observation.Value.Table})
		}
	}
	return tables
}

// notebookRecord appends the executed code cells to a Markdown notebook. The
// file is the record of a trial; it is appended rather than overwritten because
// a session may be recorded across several invocations.
func notebookRecord(path string, run notebookRun) error {
	var add strings.Builder
	if _, err := os.Stat(path); err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("record %s: %w", path, err)
		}
		add.WriteString("# " + run.title + "\n\n")
	} else {
		add.WriteString("\n")
	}
	for _, cell := range run.codeCells {
		fence := notebookFence(cell.Text)
		add.WriteString(fence + "tei\n")
		add.WriteString(cell.Text)
		if !strings.HasSuffix(cell.Text, "\n") {
			add.WriteString("\n")
		}
		add.WriteString(fence + "\n\n")
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	file, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return fmt.Errorf("record %s: %w", path, err)
	}
	defer file.Close()
	// On a new file, O_APPEND begins at zero, so the title above is the first
	// content; on an existing file it is appended after the previous run.
	if _, err := file.WriteString(add.String()); err != nil {
		return fmt.Errorf("record %s: %w", path, err)
	}
	return nil
}

// notebookPromotionManifest is the machine-readable half of a promotion. It
// names the files and the digests of the values and cells, so a later reader
// can tell which trial produced the report without storing the database path.
type notebookPromotionManifest struct {
	SchemaVersion string                    `json:"schemaVersion"`
	Command       string                    `json:"command"`
	Title         string                    `json:"title"`
	OK            bool                      `json:"ok"`
	Cells         []string                  `json:"cells"`
	Bindings      []notebookBindingManifest `json:"bindings,omitempty"`
	Assertions    []notebookAssertionWire   `json:"assertions,omitempty"`
	Files         []notebookFileManifest    `json:"files"`
	// NextSteps names the replay and the formal application handoff. They are
	// prose commands, not a second application format: the notebook does not
	// declare a Workspace.
	NextSteps []string `json:"nextSteps,omitempty"`
}

type notebookBindingManifest struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Digest string `json:"digest,omitempty"`
}

type notebookFileManifest struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
	Media  string `json:"media"`
}

// notebookPromote writes one directory a reader can open and compare. The
// workbook is omitted when the run bound no table; the manifest still lists
// what exists. A non-empty destination is refused, so a promotion cannot
// overwrite an earlier accepted run.
func notebookPromote(directory string, run notebookRun, options *notebookOptions) error {
	if strings.TrimSpace(directory) == "" {
		return fmt.Errorf("promote: directory is empty")
	}
	if run.err != nil || run.replFailed {
		// A promotion is an accepted artifact. Promoting a failed evaluation
		// would publish a report whose cells did not all run; -html still
		// writes the failed run when a reader wants to inspect it.
		return fmt.Errorf("promote: the run failed (%v); fix the cell or use -html for a failure report", run.err)
	}
	if entries, err := os.ReadDir(directory); err == nil && len(entries) > 0 {
		return fmt.Errorf("promote: %s is not empty; refusing to overwrite an existing artifact", directory)
	} else if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("promote: %w", err)
	}
	// Write into a sibling staging directory and rename it into place only
	// after every file and the manifest succeeded. A failure therefore leaves
	// no half-published directory, and the retry is not blocked by artifacts
	// from the failed attempt.
	parent := filepath.Dir(directory)
	staging, err := os.MkdirTemp(parent, filepath.Base(directory)+".tmp-*")
	if err != nil {
		return fmt.Errorf("promote: create staging directory: %w", err)
	}
	deferredCleanup := true
	defer func() {
		if deferredCleanup {
			_ = os.RemoveAll(staging)
		}
	}()

	generatedNames := map[string]bool{
		"report.html": true, "notebook.md": true, "notebook.ipynb": true,
		"data.xlsx": true, "manifest.json": true,
	}
	loadedNames := map[string]bool{}
	if run.session != nil {
		for _, source := range run.session.LoadedFiles() {
			relative := filepath.ToSlash(filepath.Clean(filepath.FromSlash(source.Name)))
			if generatedNames[relative] {
				return fmt.Errorf("promote: loaded file %q would replace the generated %s", relative, relative)
			}
			if loadedNames[relative] {
				return fmt.Errorf("promote: two loaded files would share the name %q", relative)
			}
			loadedNames[relative] = true
		}
	}

	manifest := notebookPromotionManifest{
		SchemaVersion: notebookPromotionSchema,
		Command:       "notebook",
		Title:         run.title,
		OK:            true,
		NextSteps: []string{
			"replay: tei notebook -file notebook.md",
			"application handoff: declare the tables and operations in a TEI Workspace, then run tei target",
		},
	}
	for _, cell := range run.codeCells {
		manifest.Cells = append(manifest.Cells, cell.Text)
	}
	for _, table := range notebookBoundTables(run) {
		manifest.Bindings = append(manifest.Bindings, notebookBindingManifest{
			Name: table.Name, Kind: string(notebook.KindTable), Digest: table.Table.Digest(),
		})
	}
	for _, observation := range run.cells {
		for _, current := range observation.Observations {
			if current.Assignment && current.Value.Kind != notebook.KindTable {
				manifest.Bindings = append(manifest.Bindings, notebookBindingManifest{
					Name: current.Name, Kind: string(current.Value.Kind),
				})
			}
		}
	}
	for _, assertion := range run.assertions {
		manifest.Assertions = append(manifest.Assertions, notebookAssertionWire{
			Label: assertion.Label, Pass: assertion.Pass,
			Actual: assertion.Actual.String(), Expected: assertion.Expected.String(),
		})
	}

	htmlBytes := []byte(notebook.RenderHTML(notebook.HTMLDocument{
		Title: run.title, Cells: run.cells, Assertions: run.assertions,
	}))
	if err := notebookWriteNew(filepath.Join(staging, "report.html"), htmlBytes); err != nil {
		return err
	}
	manifest.Files = append(manifest.Files, notebookFileManifest{
		Name: "report.html", Digest: notebookDigest(htmlBytes), Media: "text/html",
	})

	notebookBytes := []byte(notebookSourceFromRun(run))
	if err := notebookWriteNew(filepath.Join(staging, "notebook.md"), notebookBytes); err != nil {
		return err
	}
	manifest.Files = append(manifest.Files, notebookFileManifest{
		Name: "notebook.md", Digest: notebookDigest(notebookBytes), Media: "text/markdown",
	})
	ipynbBytes, err := notebook.RenderIPynb(notebook.HTMLDocument{Title: run.title, Cells: run.cells, Assertions: run.assertions})
	if err != nil {
		return err
	}
	if err := notebookWriteNew(filepath.Join(staging, "notebook.ipynb"), ipynbBytes); err != nil {
		return err
	}
	manifest.Files = append(manifest.Files, notebookFileManifest{
		Name: "notebook.ipynb", Digest: notebookDigest(ipynbBytes), Media: "application/x-ipynb+json",
	})

	// Copy the data the cells loaded. Without this, a promoted notebook whose
	// load("orders.csv") is relative would resolve inside the new directory,
	// find nothing, and fail to replay. Only paths the session actually loaded
	// are copied; the notebook cannot name a file to copy.
	if run.session != nil {
		for _, source := range run.session.LoadedFiles() {
			bytes, err := os.ReadFile(source.Path)
			if err != nil {
				return fmt.Errorf("promote: copy loaded file %s: %w", source.Path, err)
			}
			relative := filepath.Clean(filepath.FromSlash(source.Name))
			if filepath.IsAbs(relative) || strings.HasPrefix(relative, "..") {
				return fmt.Errorf("promote: loaded file name %q is not relative", source.Name)
			}
			destination := filepath.Join(staging, relative)
			if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
				return fmt.Errorf("promote: create data directory: %w", err)
			}
			if err := notebookWriteNew(destination, bytes); err != nil {
				return err
			}
			manifest.Files = append(manifest.Files, notebookFileManifest{
				Name: filepath.ToSlash(relative), Digest: notebookDigest(bytes), Media: notebookMediaFor(relative),
			})
		}
	}

	tables := notebookBoundTables(run)
	if len(tables) > 0 {
		xlsxPath := filepath.Join(staging, "data.xlsx")
		if err := notebook.WriteXLSX(xlsxPath, run.title, tables); err != nil {
			return err
		}
		if bytes, err := os.ReadFile(xlsxPath); err == nil {
			manifest.Files = append(manifest.Files, notebookFileManifest{
				Name: "data.xlsx", Digest: notebookDigest(bytes), Media: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
			})
		}
		appBytes, err := notebook.RenderApp(run.title, tables, notebookFigures(run))
		if err != nil {
			return fmt.Errorf("promote app: %w", err)
		}
		if err := notebookWriteNew(filepath.Join(staging, "app.html"), appBytes); err != nil {
			return err
		}
		manifest.Files = append(manifest.Files, notebookFileManifest{
			Name: "app.html", Digest: notebookDigest(appBytes), Media: "text/html",
		})
	}

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("promote manifest: %w", err)
	}
	manifestBytes = append(manifestBytes, '\n')
	if err := notebookWriteNew(filepath.Join(staging, "manifest.json"), manifestBytes); err != nil {
		return err
	}
	// Publish the complete directory. The destination was checked empty above;
	// remove it first because Windows cannot rename onto an existing directory.
	if _, err := os.Stat(directory); err == nil {
		if err := os.Remove(directory); err != nil {
			return fmt.Errorf("promote: replace empty destination: %w", err)
		}
	}
	if err := os.Rename(staging, directory); err != nil {
		return fmt.Errorf("promote: publish directory: %w", err)
	}
	deferredCleanup = false
	return nil
}

// notebookSourceFromRun writes the executed code back as a notebook. Prose is
// not invented; only the cells that ran are kept, so the promoted source is a
// replayable transcript rather than a copy of a document with replaced output.
func notebookSourceFromRun(run notebookRun) string {
	var out strings.Builder
	out.WriteString("# " + run.title + "\n\n")
	for _, cell := range run.codeCells {
		fence := notebookFence(cell.Text)
		out.WriteString(fence + "tei\n")
		out.WriteString(strings.TrimRight(cell.Text, "\n"))
		out.WriteString("\n" + fence + "\n\n")
	}
	return out.String()
}

func notebookDigest(bytes []byte) string {
	sum := sha256.Sum256(bytes)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// notebookMediaFor names the media type of a copied data file by extension.
// An unknown extension is application/octet-stream rather than a guess.
func notebookMediaFor(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".csv":
		return "text/csv"
	case ".tsv":
		return "text/tab-separated-values"
	case ".json":
		return "application/json"
	case ".md", ".markdown":
		return "text/markdown"
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	}
	return "application/octet-stream"
}

// notebookWriteNew writes bytes to a path that must not exist. The existence
// check is the kernel's: O_EXCL either creates a new file or reports that the
// name is taken, so two concurrent runs cannot both write and leave a mixture.
func notebookWriteNew(path string, bytes []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("%s already exists; refusing to overwrite", path)
		}
		return fmt.Errorf("write %s: %w", path, err)
	}
	if _, err := file.Write(bytes); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

type notebookAssertionWire struct {
	Label    string `json:"label"`
	Pass     bool   `json:"pass"`
	Actual   string `json:"actual"`
	Expected string `json:"expected"`
}

// notebookTranscript is the -json document. It carries the values, not only
// their text, so a consumer can re-use a table without re-running the cell.
type notebookTranscript struct {
	SchemaVersion string                   `json:"schemaVersion"`
	Command       string                   `json:"command"`
	Title         string                   `json:"title"`
	OK            bool                     `json:"ok"`
	Error         string                   `json:"error,omitempty"`
	Cells         []notebookCellTranscript `json:"cells"`
	Assertions    []notebookAssertionWire  `json:"assertions,omitempty"`
}

type notebookCellTranscript struct {
	Kind         string                    `json:"kind"`
	Line         int                       `json:"line"`
	Info         string                    `json:"info,omitempty"`
	Code         string                    `json:"code,omitempty"`
	Error        string                    `json:"error,omitempty"`
	Observations []notebookObservationWire `json:"observations,omitempty"`
}

type notebookObservationWire struct {
	Statement  string          `json:"statement"`
	Line       int             `json:"line"`
	Assignment bool            `json:"assignment"`
	Name       string          `json:"name,omitempty"`
	Value      json.RawMessage `json:"value"`
}

func writeNotebookTranscript(out io.Writer, run notebookRun, options *notebookOptions) error {
	document := notebookTranscript{
		SchemaVersion: notebookSchemaVersion,
		Command:       "notebook",
		Title:         run.title,
		OK:            run.err == nil && !run.replFailed && notebookAssertionsPassed(run.assertions),
		Cells:         make([]notebookCellTranscript, 0, len(run.cells)),
	}
	if run.err != nil {
		document.Error = run.err.Error()
	}
	for _, cell := range run.cells {
		entry := notebookCellTranscript{
			Kind: string(cell.Cell.Kind),
			Line: cell.Cell.StartLine,
			Info: cell.Cell.Info,
		}
		if cell.Cell.Kind == notebook.CellCode {
			entry.Code = cell.Cell.Text
		}
		entry.Error = cell.Error
		for _, observation := range cell.Observations {
			value, err := notebookValueJSON(observation.Value)
			if err != nil {
				return err
			}
			entry.Observations = append(entry.Observations, notebookObservationWire{
				Statement:  observation.Statement,
				Line:       observation.Line,
				Assignment: observation.Assignment,
				Name:       observation.Name,
				Value:      value,
			})
		}
		document.Cells = append(document.Cells, entry)
	}
	for _, assertion := range run.assertions {
		document.Assertions = append(document.Assertions, notebookAssertionWire{
			Label: assertion.Label, Pass: assertion.Pass,
			Actual: assertion.Actual.String(), Expected: assertion.Expected.String(),
		})
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(document)
}

// notebookValueJSON renders a value as its kind plus the data the kind needs.
// A table keeps its columns and rows; a figure keeps its SVG, because a
// consumer that wants the figure should not have to call chart() again.
func notebookValueJSON(value notebook.Value) (json.RawMessage, error) {
	type tableColumnWire struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	type tableWire struct {
		Columns []tableColumnWire `json:"columns"`
		Rows    [][]any           `json:"rows"`
	}
	var payload any
	switch value.Kind {
	case notebook.KindTable:
		table := value.Table
		wire := tableWire{Columns: make([]tableColumnWire, 0), Rows: make([][]any, 0)}
		if table != nil {
			for _, column := range table.Columns {
				wire.Columns = append(wire.Columns, tableColumnWire{Name: column.Name, Kind: string(column.Kind)})
			}
			for _, row := range table.Rows {
				cells := make([]any, len(row))
				for i, cell := range row {
					cells[i] = notebookScalarJSON(cell)
				}
				wire.Rows = append(wire.Rows, cells)
			}
		}
		payload = map[string]any{"kind": string(notebook.KindTable), "table": wire}
	case notebook.KindFigure:
		payload = map[string]any{"kind": string(notebook.KindFigure), "svg": value.Figure}
	default:
		payload = map[string]any{"kind": string(value.Kind), "value": notebookScalarJSON(value)}
	}
	bytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return bytes, nil
}

func notebookScalarJSON(value notebook.Value) any {
	switch value.Kind {
	case notebook.KindNull:
		return nil
	case notebook.KindNumber:
		return value.Number
	case notebook.KindText:
		return value.Text
	case notebook.KindTruth:
		return value.Truth
	}
	return value.String()
}

func notebookHelpText() string {
	return "usage: tei notebook [-file <notebook.md|.ipynb>] [-eval <cell>]... [-db <path|dsn>]\n" +
		"\t      [-json] [-html <path>] [-app <path>] [-ipynb <path>] [-xlsx <path>]\n" +
		"\t      [-pdf <path>] [-pdf-book] [-pdf-landscape] [-pdf-font <ttf>]\n" +
		"\t      [-xlsx-template <asset>] [-xlsx-template-place right|below]\n" +
		"\t      [-record <path>] [-promote <dir>] [-repl] [-title <title>] [-keep-going]\n" +
		"\n" +
		"A notebook is a Markdown document whose fenced `tei` cells run in order\n" +
		"against one session. -eval adds a cell (repeatable) and may be used without\n" +
		"-file. Cells bind values (`orders = load(\"orders.csv\")`), transform tables\n" +
		"(`big = filter(orders, amount > 100)`), aggregate with summarize(), draw with\n" +
		"chart(), check with expect()/assert(), and save with save(value, path).\n" +
		"-file also accepts a Jupyter .ipynb; -ipynb writes the executed cells back\n" +
		"as nbformat 4. -repl reads further cells from standard input (a blank line\n" +
		"ends a cell) against the same session.\n" +
		"\n" +
		"-db is opened read-only; sql(\"SELECT ...\") reads one table from it.\n" +
		"-json writes the execution transcript; -html/-app/-ipynb/-xlsx/-pdf/-record/\n" +
		"-promote write artifacts and never overwrite an existing one (-record appends).\n" +
		"-app writes a standalone read-only analysis page from the bound tables.\n" +
		"-pdf writes a PDF report; text the built-in faces cannot encode needs a\n" +
		"licensed -pdf-font rather than substituted glyphs.\n" +
		"Exit: 0 success and assertions passed, 1 an assertion failed, 2 invalid input.\n"
}

// notebookFence returns a fence longer than any backtick run in the cell. A
// recorded cell that itself contains a line of three backticks would close a
// three-backtick fence early and split the cell; one extra backtick keeps the
// whole cell inside it.
func notebookFence(text string) string {
	longest := 0
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		run := 0
		for run < len(trimmed) && trimmed[run] == '`' {
			run++
		}
		if run > longest {
			longest = run
		}
	}
	length := 3
	if longest >= length {
		length = longest + 1
	}
	return strings.Repeat("`", length)
}
