package notebook

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// LoadFile reads one table from a file. The format is chosen by extension:
//
//	.csv          comma-separated values with a header row
//	.tsv          tab-separated values with a header row
//	.json         an array of objects, or an object with a "rows" array
//	.md/.markdown the first pipe table in the document
//
// A relative path is resolved against baseDir, which is the notebook's own
// directory when a file was given, so a notebook and its data travel together.
func LoadFile(baseDir, path string) (*Table, error) {
	resolved := path
	if !filepath.IsAbs(resolved) && baseDir != "" {
		resolved = filepath.Join(baseDir, resolved)
	}
	file, err := os.Open(resolved)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", path, err)
	}
	defer file.Close()

	switch strings.ToLower(filepath.Ext(resolved)) {
	case ".csv":
		return ParseDelimited(stripBOM(file), ',')
	case ".tsv":
		return ParseDelimited(stripBOM(file), '\t')
	case ".json":
		return ParseJSON(stripBOM(file))
	case ".md", ".markdown":
		data, err := io.ReadAll(file)
		if err != nil {
			return nil, fmt.Errorf("load %s: %w", path, err)
		}
		return parseMarkdownTable(string(data))
	}
	return nil, fmt.Errorf("load %s: unknown table format %q; use .csv, .tsv, .json or .md", path, filepath.Ext(resolved))
}

// ParseDelimited reads a header row and then one row per record. It uses
// encoding/csv so quoted fields, embedded commas and CRLF are read the same
// way a spreadsheet writes them.
func ParseDelimited(r io.Reader, comma rune) (*Table, error) {
	r = stripBOM(r)
	reader := csv.NewReader(r)
	reader.Comma = comma
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = false
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read delimited table: %w", err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("read delimited table: no header row")
	}
	header := records[0]
	for i := range header {
		header[i] = strings.TrimSpace(header[i])
		if header[i] == "" {
			return nil, fmt.Errorf("read delimited table: column %d has no name", i)
		}
	}
	table := NewTable(header)
	for rowNumber, record := range records[1:] {
		if len(record) != len(header) {
			return nil, fmt.Errorf("read delimited table: row %d has %d cells for %d columns; a short or long row is refused, not padded", rowNumber+1, len(record), len(header))
		}
		row := make([]Value, len(record))
		for i, raw := range record {
			row[i] = cellFromText(raw)
		}
		table.Rows = append(table.Rows, row)
	}
	table.inferColumnKinds()
	if err := table.Validate(); err != nil {
		return nil, err
	}
	return table, nil
}

// ParseJSON reads an array of objects. A notebook may also point at an object
// that carries a "rows" array, which is the shape most database exports use.
func ParseJSON(r io.Reader) (*Table, error) {
	r = stripBOM(r)
	decoder := json.NewDecoder(r)
	decoder.UseNumber()
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("read json table: %w", err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("read json table: empty document")
	}
	var rowMessages []json.RawMessage
	switch trimmed[0] {
	case '[':
		if err := json.Unmarshal(trimmed, &rowMessages); err != nil {
			return nil, fmt.Errorf("read json table: %w", err)
		}
	case '{':
		var wrapper map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &wrapper); err != nil {
			return nil, fmt.Errorf("read json table: %w", err)
		}
		rows, ok := wrapper["rows"]
		if !ok {
			return nil, fmt.Errorf("read json table: an object must carry a \"rows\" array")
		}
		if err := json.Unmarshal(rows, &rowMessages); err != nil {
			return nil, fmt.Errorf("read json table: \"rows\" is not an array: %w", err)
		}
	default:
		return nil, fmt.Errorf("read json table: expected an array of objects or an object with \"rows\"")
	}
	if len(rowMessages) == 0 {
		return nil, fmt.Errorf("read json table: no rows")
	}

	objects := make([]orderedObject, len(rowMessages))
	for i, message := range rowMessages {
		trimmed := bytes.TrimSpace(message)
		if len(trimmed) == 0 || trimmed[0] != '{' {
			return nil, fmt.Errorf("read json table: element %d is not an object", i)
		}
		if err := json.Unmarshal(message, &objects[i]); err != nil {
			return nil, fmt.Errorf("read json table: row %d: %w", i, err)
		}
	}
	columns := make([]string, 0, 8)
	seen := map[string]bool{}
	for _, object := range objects {
		for _, key := range object.keys {
			if !seen[key] {
				seen[key] = true
				columns = append(columns, key)
			}
		}
	}
	if len(columns) == 0 {
		return nil, fmt.Errorf("read json table: no columns")
	}
	table := NewTable(columns)
	for _, object := range objects {
		row := make([]Value, len(columns))
		for i, name := range columns {
			value, ok := object.values[name]
			if !ok {
				row[i] = Null()
				continue
			}
			row[i] = jsonCell(value)
		}
		table.Rows = append(table.Rows, row)
	}
	table.inferColumnKinds()
	if err := table.Validate(); err != nil {
		return nil, err
	}
	return table, nil
}

// orderedObject keeps an object's key order while decoding its values. A plain
// map is enough for the values, but not for the column order: map iteration
// would make two runs of the same notebook disagree about which column is
// first.
type orderedObject struct {
	keys   []string
	values map[string]any
}

func (o *orderedObject) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	open, err := decoder.Token()
	if err != nil {
		return err
	}
	if delimiter, ok := open.(json.Delim); !ok || delimiter != '{' {
		return fmt.Errorf("expected an object")
	}
	o.values = map[string]any{}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return err
		}
		key, ok := keyToken.(string)
		if !ok {
			return fmt.Errorf("object key is not a string")
		}
		var value any
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		if _, exists := o.values[key]; !exists {
			o.keys = append(o.keys, key)
		}
		o.values[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return err
	}
	return nil
}

// jsonCell converts a decoded JSON scalar. A nested object or array is kept as
// its JSON text rather than flattened, because flattening would invent a
// column name the source did not declare.
func jsonCell(value any) Value {
	switch typed := value.(type) {
	case nil:
		return Null()
	case string:
		return TextValue(typed)
	case bool:
		return TruthValue(typed)
	case json.Number:
		number, err := strconv.ParseFloat(string(typed), 64)
		if err != nil {
			return TextValue(string(typed))
		}
		return Number(number)
	case float64:
		return Number(typed)
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return TextValue(fmt.Sprint(typed))
		}
		return TextValue(string(encoded))
	}
}

// cellFromText reads one delimited cell. An empty cell is null; a cell that
// parses as a number is a number; true/false are truths; everything else is
// text. The column kind is the narrowest kind that carries every cell.
func cellFromText(raw string) Value {
	if raw == "" {
		return Null()
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		// A cell that was only spaces is not an observed value either; it is
		// kept as text so a leading-space business code is not silently null.
		return TextValue(raw)
	}
	if trimmed == "true" {
		return TruthValue(true)
	}
	if trimmed == "false" {
		return TruthValue(false)
	}
	if number, err := strconv.ParseFloat(trimmed, 64); err == nil {
		return Number(number)
	}
	return TextValue(raw)
}

// inferColumnKinds sets each column's kind from its cells. A column holding
// only nulls stays text, so a later append can carry text without changing the
// column's declared shape.
func (t *Table) inferColumnKinds() {
	for i := range t.Columns {
		values := make([]Value, len(t.Rows))
		for r := range t.Rows {
			values[r] = t.Rows[r][i]
		}
		t.Columns[i].Kind = InferKind(values)
	}
}

// parseMarkdownTable reads the first pipe table in a Markdown document. The
// header row is followed by a separator row; alignment markers are accepted
// and ignored, because alignment is a presentation choice the notebook
// renderer makes again from the data.
func parseMarkdownTable(document string) (*Table, error) {
	lines := strings.Split(strings.ReplaceAll(document, "\r\n", "\n"), "\n")
	start := -1
	for i, line := range lines {
		if !isPipeRow(line) {
			continue
		}
		if i+1 < len(lines) && isMarkdownSeparator(lines[i+1]) {
			start = i
			break
		}
	}
	if start == -1 {
		return nil, fmt.Errorf("read markdown table: no pipe table with a separator row")
	}
	header := splitPipeRow(lines[start])
	if len(header) == 0 {
		return nil, fmt.Errorf("read markdown table: header is empty")
	}
	table := NewTable(header)
	for i := start + 2; i < len(lines); i++ {
		line := lines[i]
		if !isPipeRow(line) {
			break
		}
		if isMarkdownSeparator(line) {
			continue
		}
		cells := splitPipeRow(line)
		if len(cells) != len(header) {
			return nil, fmt.Errorf("read markdown table: row %d has %d cells for %d columns", i-start-1, len(cells), len(header))
		}
		row := make([]Value, len(cells))
		for j, raw := range cells {
			row[j] = cellFromText(raw)
		}
		table.Rows = append(table.Rows, row)
	}
	table.inferColumnKinds()
	if err := table.Validate(); err != nil {
		return nil, err
	}
	return table, nil
}

func isPipeRow(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|") && len(trimmed) >= 2
}

func isMarkdownSeparator(line string) bool {
	cells := splitPipeRow(line)
	if len(cells) == 0 {
		return false
	}
	for _, cell := range cells {
		trimmed := strings.TrimSpace(cell)
		trimmed = strings.TrimLeft(trimmed, ":")
		trimmed = strings.TrimRight(trimmed, ":")
		if len(trimmed) < 1 || strings.Trim(trimmed, "-") != "" {
			return false
		}
	}
	return true
}

// splitPipeRow splits a pipe row and unescapes `\|`. A leading and trailing
// pipe are both optional; the cells between them are the values.
func splitPipeRow(line string) []string {
	trimmed := strings.TrimSpace(line)
	trimmed = strings.TrimPrefix(trimmed, "|")
	trimmed = strings.TrimSuffix(trimmed, "|")
	var cells []string
	var current strings.Builder
	escaped := false
	for _, r := range trimmed {
		switch {
		case escaped:
			current.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped = true
		case r == '|':
			cells = append(cells, strings.TrimSpace(current.String()))
			current.Reset()
		default:
			current.WriteRune(r)
		}
	}
	cells = append(cells, strings.TrimSpace(current.String()))
	return cells
}

// CSVWriter writes a table as CSV with a header row. Values are written in the
// same text form the notebook displays, so a spreadsheet opens the file
// without a second interpretation.
func CSVWriter(w io.Writer, t *Table) error {
	buffered := bufio.NewWriter(w)
	writer := csv.NewWriter(buffered)
	if err := writer.Write(t.ColumnNames()); err != nil {
		return err
	}
	for _, row := range t.Rows {
		record := make([]string, len(row))
		for i, cell := range row {
			record[i] = cell.CSVText()
		}
		if err := writer.Write(record); err != nil {
			return err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return err
	}
	return buffered.Flush()
}

// CSVText is the cell text a CSV export writes. A null is an empty field in
// CSV: the format has no null marker, so the header and the notebook's own
// manifest are what keep "read as null" distinguishable from "not fetched".
func (v Value) CSVText() string {
	if v.Kind == KindNull {
		return ""
	}
	return v.String()
}

// stripBOM removes a leading UTF-8 byte order mark. A spreadsheet and a
// Windows editor both write one, and a reader that treated it as part of the
// first header name would refuse the column the writer can see.
func stripBOM(r io.Reader) io.Reader {
	buffered := bufio.NewReader(r)
	first, err := buffered.Peek(3)
	if err == nil && len(first) == 3 && first[0] == 0xEF && first[1] == 0xBB && first[2] == 0xBF {
		_, _ = buffered.Discard(3)
	}
	return buffered
}
