package notebook

// Export is where a trial becomes a file another person can open. The XLSX
// rendering goes through internal/reportmedia, the same medium-neutral
// document the application report surface uses, so a notebook sheet and a
// report sheet are not two renderers of the same values. No export overwrites
// an existing path: a trial that destroys an earlier artifact is not a trial.

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/reportmedia"
)

// NamedTable is one named table in an exported workbook. The name becomes the
// section heading on the sheet; it is not a second identity of the table.
type NamedTable struct {
	Name  string
	Table *Table
}

// WriteXLSXTemplate fills the caller's XLSX template with exactly one bound
// table. The template keeps its own form; the fill writes the table under the
// header row whose cells name the same columns. More than one table is refused
// because one template row set cannot mean two tables.
func WriteXLSXTemplate(path, title string, tables []NamedTable, template []byte, place string) error {
	if strings.TrimSpace(path) == "" {
		return errExport("XLSX template output path is empty")
	}
	if len(template) == 0 {
		return errExport("XLSX template asset is empty")
	}
	if len(tables) != 1 {
		return errExport("XLSX template fill needs exactly one bound table")
	}
	named := tables[0]
	if named.Table == nil {
		return errExport("XLSX template table is nil")
	}
	if err := named.Table.Validate(); err != nil {
		return errExport("XLSX template table: " + err.Error())
	}
	table := reportmedia.Table{Columns: named.Table.ColumnNames()}
	for _, row := range named.Table.Rows {
		cells := make([]reportmedia.Cell, len(row))
		for i, value := range row {
			if value.Kind == KindNull {
				cells[i] = reportmedia.Null()
				continue
			}
			cells[i] = reportmedia.Value(value.String())
		}
		table.Rows = append(table.Rows, cells)
	}
	fill := reportmedia.XLSXTemplateFill{Table: table}
	switch place {
	case "", "right":
		fill.Place = reportmedia.PlaceRight
	case "below":
		fill.Place = reportmedia.PlaceBelow
	default:
		return errExport("XLSX template place must be right or below")
	}
	bytes, err := reportmedia.XLSXIntoTemplate(fill, template)
	if err != nil {
		return errExport(err.Error())
	}
	return writeNewFile(path, bytes)
}

// WritePDF writes the tables as one medium-neutral report using the existing
// reportmedia PDF renderer. The PDF writer refuses text the built-in faces
// cannot encode; a caller that needs Japanese supplies a licensed TrueType
// font through PDFOptions rather than this package substituting glyphs.
// Figures are not part of the PDF document contract yet, so they are not drawn.
func WritePDF(path, title string, tables []NamedTable, book, landscape bool, font []byte) error {
	if strings.TrimSpace(path) == "" {
		return errExport("PDF path is empty")
	}
	if strings.TrimSpace(title) == "" {
		title = "notebook"
	}
	if len(tables) == 0 {
		return errExport("PDF needs at least one table")
	}
	document := reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         title,
		Source: reportmedia.Source{
			Application: "tei notebook",
			Pattern:     "notebook.v1",
			Kind:        "notebook",
		},
	}
	names := map[string]bool{}
	for _, named := range tables {
		if named.Table == nil {
			return errExport("PDF table is nil")
		}
		if strings.TrimSpace(named.Name) == "" {
			return errExport("PDF table name is empty")
		}
		if names[named.Name] {
			return errExport("PDF table name " + quoted(named.Name) + " appears twice")
		}
		names[named.Name] = true
		if err := named.Table.Validate(); err != nil {
			return errExport("PDF table " + quoted(named.Name) + ": " + err.Error())
		}
		table := &reportmedia.Table{Columns: named.Table.ColumnNames(), RepeatHeader: true}
		if len(named.Table.Rows) > 40 {
			table.PageBreak = &reportmedia.PageBreak{Rows: 40}
		}
		for _, row := range named.Table.Rows {
			cells := make([]reportmedia.Cell, len(row))
			for i, value := range row {
				if value.Kind == KindNull {
					cells[i] = reportmedia.Null()
					continue
				}
				cells[i] = reportmedia.Value(value.String())
			}
			table.Rows = append(table.Rows, cells)
		}
		document.Sections = append(document.Sections, reportmedia.Section{Heading: named.Name, Table: table})
	}
	if err := document.Validate(); err != nil {
		return errExport(err.Error())
	}
	options := reportmedia.PDFOptions{Book: book, Landscape: landscape, Font: font}
	bytes, err := reportmedia.PDFWithOptions(document, options)
	if err != nil {
		return errExport(err.Error())
	}
	return writeNewFile(path, bytes)
}

// WriteXLSX writes every named table into one workbook, one worksheet per
// table. Values are written as text by reportmedia (decimals keep their
// digits), a null is the report renderer's NULL marker, and a missing value is
// never turned into an empty one. A table longer than 40 rows declares a print
// break every 40 rows; that is a page rule, not a change to the rows.
func WriteXLSX(path, title string, tables []NamedTable) error {
	if strings.TrimSpace(path) == "" {
		return errExport("XLSX path is empty")
	}
	if strings.TrimSpace(title) == "" {
		title = "notebook"
	}
	if len(tables) == 0 {
		return errExport("XLSX needs at least one table")
	}
	documents := make([]reportmedia.Document, 0, len(tables)+1)
	names := map[string]bool{}
	tableNames := make([]string, 0, len(tables))
	for _, named := range tables {
		if named.Table == nil {
			return errExport("XLSX table is nil")
		}
		if strings.TrimSpace(named.Name) == "" {
			return errExport("XLSX table name is empty")
		}
		if names[named.Name] {
			return errExport("XLSX table name " + quoted(named.Name) + " appears twice")
		}
		names[named.Name] = true
		tableNames = append(tableNames, named.Name)
		if err := named.Table.Validate(); err != nil {
			return errExport("XLSX table " + quoted(named.Name) + ": " + err.Error())
		}
		table := &reportmedia.Table{
			Columns:      named.Table.ColumnNames(),
			RepeatHeader: true,
		}
		if len(named.Table.Rows) > 40 {
			table.PageBreak = &reportmedia.PageBreak{Rows: 40}
		}
		for _, row := range named.Table.Rows {
			cells := make([]reportmedia.Cell, len(row))
			for i, value := range row {
				if value.Kind == KindNull {
					cells[i] = reportmedia.Null()
					continue
				}
				cells[i] = reportmedia.Value(value.String())
			}
			table.Rows = append(table.Rows, cells)
		}
		// One document per worksheet: the document Title becomes the sheet
		// name, and the table is the sheet's only content. The notebook title
		// stays in the manifest, not repeated on every sheet.
		documents = append(documents, reportmedia.Document{
			SchemaVersion: reportmedia.DocumentSchema,
			Title:         named.Name,
			Source: reportmedia.Source{
				Application: "tei notebook",
				Pattern:     "notebook.v1",
				Kind:        "notebook",
			},
			Sections: []reportmedia.Section{{Table: table}},
		})
	}
	// A workbook of several sheets gets an index first, so the reader can see
	// the report title and which table each sheet holds without opening them.
	if len(documents) > 1 {
		index := reportmedia.Document{
			SchemaVersion: reportmedia.DocumentSchema,
			Title:         "index",
			Source: reportmedia.Source{
				Application: "tei notebook", Pattern: "notebook.v1", Kind: "notebook",
			},
			Sections: []reportmedia.Section{{
				Heading: title,
				Fields: []reportmedia.Field{
					{Label: "workbook", Value: reportmedia.Value(title)},
					{Label: "sheets", Value: reportmedia.Value(strings.Join(tableNames, ", "))},
				},
			}},
		}
		documents = append([]reportmedia.Document{index}, documents...)
	}
	bytes, err := reportmedia.XLSXWorkbook(documents)
	if err != nil {
		return errExport(err.Error())
	}
	return writeNewFile(path, bytes)
}

// WriteCSVFile writes one table as CSV. Null is an empty field because CSV has
// no null marker; the header and the notebook manifest are what keep the
// distinction outside the file.
func WriteCSVFile(path string, t *Table) error {
	if strings.TrimSpace(path) == "" {
		return errExport("CSV path is empty")
	}
	if t == nil {
		return errExport("CSV table is nil")
	}
	if err := t.Validate(); err != nil {
		return errExport("CSV table: " + err.Error())
	}
	temporary, err := temporaryPath(path)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return errExport("create CSV: " + err.Error())
	}
	cleanup := func() {
		_ = file.Close()
		_ = os.Remove(temporary)
	}
	if err := CSVWriter(file, t); err != nil {
		cleanup()
		return errExport("write CSV: " + err.Error())
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(temporary)
		return errExport("close CSV: " + err.Error())
	}
	if err := publishNewFile(temporary, path); err != nil {
		return err
	}
	return nil
}

// writeNewFile writes bytes to a path that must not exist. It refuses to
// create a parent directory: a caller that names a directory typo should see
// the error rather than a file in a place the notebook never checked.
func writeNewFile(path string, bytes []byte) error {
	if strings.TrimSpace(path) == "" {
		return errExport("path is empty")
	}
	temporary, err := temporaryPath(path)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return errExport("create " + path + ": " + err.Error())
	}
	cleanup := func() {
		_ = file.Close()
		_ = os.Remove(temporary)
	}
	if _, err := file.Write(bytes); err != nil {
		cleanup()
		return errExport("write " + path + ": " + err.Error())
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(temporary)
		return errExport("close " + path + ": " + err.Error())
	}
	if err := publishNewFile(temporary, path); err != nil {
		return err
	}
	return nil
}

// temporaryPath returns a sibling temp name. A sibling matters because the
// rename must stay on one filesystem to be atomic.
func temporaryPath(path string) (string, error) {
	directory := filepath.Dir(path)
	if _, err := os.Stat(directory); err != nil {
		return "", errExport("directory for " + path + ": " + err.Error())
	}
	file, err := os.CreateTemp(directory, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return "", errExport("create temporary file for " + path + ": " + err.Error())
	}
	name := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(name)
		return "", errExport("close temporary file: " + err.Error())
	}
	// os.CreateTemp already created the path; the writers open it with
	// O_EXCL, so remove it here and let the caller create it exclusively.
	if err := os.Remove(name); err != nil {
		return "", errExport("remove temporary placeholder: " + err.Error())
	}
	return name, nil
}

// publishNewFile moves the finished temporary file into place without ever
// replacing an existing destination. A check-then-rename pair is not enough:
// two writers can both pass the check, and on Unix rename replaces the winner.
// A hard link fails atomically when the destination exists, so the loser sees
// the refusal and the winner's bytes stay intact. Where a filesystem cannot
// link, an exclusive create copies the bytes instead.
func publishNewFile(temporary, path string) error {
	if err := os.Link(temporary, path); err == nil {
		_ = os.Remove(temporary)
		return nil
	} else if os.IsExist(err) {
		_ = os.Remove(temporary)
		return errExport("refusing to overwrite " + path)
	}
	// Some filesystems (or Windows configurations) refuse a hard link. The
	// fallback still cannot overwrite: O_EXCL is the atomic existence check.
	source, err := os.Open(temporary)
	if err != nil {
		_ = os.Remove(temporary)
		return errExport("read temporary file for " + path + ": " + err.Error())
	}
	defer source.Close()
	destination, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		_ = os.Remove(temporary)
		if os.IsExist(err) {
			return errExport("refusing to overwrite " + path)
		}
		return errExport("create " + path + ": " + err.Error())
	}
	if _, err := io.Copy(destination, source); err != nil {
		_ = destination.Close()
		_ = os.Remove(path)
		_ = os.Remove(temporary)
		return errExport("write " + path + ": " + err.Error())
	}
	if err := destination.Close(); err != nil {
		_ = os.Remove(path)
		_ = os.Remove(temporary)
		return errExport("close " + path + ": " + err.Error())
	}
	_ = os.Remove(temporary)
	return nil
}

// exportError is one export failure. It has no code of its own; the CLI maps
// it to the notebook's invalid-input exit.
type exportError struct{ message string }

func (e *exportError) Error() string { return e.message }

func errExport(message string) error { return &exportError{message: message} }

func quoted(name string) string { return "\"" + name + "\"" }
