package notebook

// The session is the one mutable thing in a notebook. Cells add bindings to it
// and read the bindings earlier cells added; nothing else in the package
// mutates state. Execution stops at the first expression error, while an
// assertion that is merely false is recorded and execution continues, so a
// trial can report several mismatches at once.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Session is one notebook execution. Its zero value is not usable; call
// NewSession.
type Session struct {
	baseDir  string
	root     string
	dbPath   string
	out      io.Writer
	bindings map[string]Value
	order    []string
	asserts  []Assertion
	assertID int
	sources  []LoadedFile
	db       *sqlHandle
	runner   func(command string, args []string) ([]byte, error)
}

// SessionOptions configures a session. BaseDir is the directory a relative
// load()/save() path is resolved against; Root is the directory those paths
// may not leave (it defaults to BaseDir, and to the working directory when a
// notebook has no file). DBPath names the database sql() reads.
//
// CommandRunner executes one read-only CLI command for cli(). The CLI entrance
// supplies it because that entrance owns the allowlist; a session with no
// runner refuses cli() rather than guessing which commands are safe. Out
// receives nothing during Execute; a caller renders the returned observations.
type SessionOptions struct {
	BaseDir       string
	Root          string
	DBPath        string
	CommandRunner func(command string, args []string) ([]byte, error)
	Out           io.Writer
}

// NewSession starts an empty session.
func NewSession(options SessionOptions) *Session {
	root := options.Root
	if root == "" {
		root = options.BaseDir
	}
	if root == "" {
		if working, err := os.Getwd(); err == nil {
			root = working
		}
	}
	return &Session{
		baseDir:  options.BaseDir,
		root:     root,
		dbPath:   options.DBPath,
		out:      options.Out,
		runner:   options.CommandRunner,
		bindings: map[string]Value{},
	}
}

// BaseDir is the directory file arguments resolve against.
func (s *Session) BaseDir() string { return s.baseDir }

// Root is the directory load() and save() may not leave.
func (s *Session) Root() string { return s.root }

// LoadedFile is one file a cell loaded. It is kept so a promotion can copy the
// data beside the promoted notebook and remain replayable.
type LoadedFile struct {
	Path string
	Name string
}

// LoadedFiles returns the files loaded in this session, in first-load order.
func (s *Session) LoadedFiles() []LoadedFile {
	return append([]LoadedFile(nil), s.sources...)
}

func (s *Session) recordLoaded(resolved, requested string) {
	for _, source := range s.sources {
		if source.Path == resolved {
			return
		}
	}
	name := requested
	if relative, err := filepath.Rel(s.root, resolved); err == nil && !strings.HasPrefix(relative, "..") {
		name = relative
	}
	s.sources = append(s.sources, LoadedFile{Path: resolved, Name: filepath.ToSlash(name)})
}

// Binding returns one bound value.
func (s *Session) Binding(name string) (Value, bool) { return s.binding(name) }

func (s *Session) binding(name string) (Value, bool) {
	value, ok := s.bindings[name]
	return value, ok
}

// BindingNames returns every binding in first-assignment order. A map would
// make an export's sheet order depend on the map, so the order is kept.
func (s *Session) BindingNames() []string {
	return append([]string(nil), s.order...)
}

// Assertions returns every expect()/assert() result recorded so far.
func (s *Session) Assertions() []Assertion {
	return append([]Assertion(nil), s.asserts...)
}

// AssertionsPassed reports whether every recorded assertion passed. A notebook
// with no assertions passes: absence of a check is not a failed check.
func (s *Session) AssertionsPassed() bool {
	for _, assertion := range s.asserts {
		if !assertion.Pass {
			return false
		}
	}
	return true
}

func (s *Session) recordAssertion(assertion Assertion) {
	s.assertID++
	// A sequence number keeps two unlabeled checks distinguishable in the
	// transcript without inventing a label from the statement text.
	_ = s.assertID
	if assertion.Label == "" {
		assertion.Label = fmt.Sprintf("assertion-%d", s.assertID)
	}
	s.asserts = append(s.asserts, assertion)
}

// Assertion is one checked expectation.
type Assertion struct {
	Label    string
	Actual   Value
	Expected Value
	Pass     bool
}

// Observation is what one statement produced. An assignment is silent in the
// text transcript but is still reported with its value, so -json can replay
// the cell and -export can name the table that was bound.
type Observation struct {
	Statement  string
	Line       int
	Name       string
	Value      Value
	Assignment bool
}

// Close releases the database handle.
func (s *Session) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Execute runs one cell: one or more statements separated by a newline or a
// semicolon outside parentheses and strings. It returns the observations made
// before the first error; the error carries the statement number and line.
func (s *Session) Execute(cell string) ([]Observation, error) {
	statements, err := splitStatements(cell)
	if err != nil {
		return nil, err
	}
	observations := make([]Observation, 0, len(statements))
	for _, statement := range statements {
		left, right, assignment, err := splitAssignment(statement.text)
		if err != nil {
			return observations, fmt.Errorf("cell line %d: %w", statement.line, err)
		}
		if assignment {
			node, err := parseExpression(right)
			if err != nil {
				return observations, fmt.Errorf("cell line %d: %w", statement.line, err)
			}
			context := &evalContext{session: s}
			value, err := evalExpr(node, context)
			if err != nil {
				return observations, fmt.Errorf("cell line %d: %w", statement.line, err)
			}
			if !value.IsScalar() && value.Table == nil && value.Kind != KindFigure {
				return observations, fmt.Errorf("cell line %d: cannot bind %s", statement.line, value.TypeName())
			}
			if _, exists := s.bindings[left]; !exists {
				s.order = append(s.order, left)
			}
			s.bindings[left] = value
			observations = append(observations, Observation{
				Statement:  statement.text,
				Line:       statement.line,
				Name:       left,
				Value:      value,
				Assignment: true,
			})
			continue
		}
		node, err := parseExpression(statement.text)
		if err != nil {
			return observations, fmt.Errorf("cell line %d: %w", statement.line, err)
		}
		context := &evalContext{session: s}
		value, err := evalExpr(node, context)
		if err != nil {
			return observations, fmt.Errorf("cell line %d: %w", statement.line, err)
		}
		observations = append(observations, Observation{
			Statement: statement.text,
			Line:      statement.line,
			Name:      left,
			Value:     value,
		})
	}
	return observations, nil
}

// statement is one separated statement with the cell line it starts on.
type statement struct {
	text string
	line int
}

// splitStatements separates statements without a second grammar: a newline or
// a semicolon ends a statement only outside parentheses and strings. This is
// what lets a cell put each transformation on its own line while still allowing
// a call to span lines.
func splitStatements(cell string) ([]statement, error) {
	var statements []statement
	var current strings.Builder
	depth := 0
	line := 1
	startLine := 1
	quote := byte(0)
	escaped := false
	comment := false
	hasContent := false
	flush := func() {
		text := strings.TrimSpace(current.String())
		if text != "" {
			statements = append(statements, statement{text: text, line: startLine})
		}
		current.Reset()
		hasContent = false
		startLine = line
	}
	for i := 0; i < len(cell); i++ {
		ch := cell[i]
		if comment {
			if ch == '\n' {
				comment = false
				if depth == 0 {
					flush()
					line++
					startLine = line
					continue
				}
				current.WriteByte(ch)
				line++
			}
			continue
		}
		if quote != 0 {
			current.WriteByte(ch)
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == quote {
				quote = 0
			}
			if ch == '\n' {
				line++
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
			current.WriteByte(ch)
			hasContent = true
		case '#':
			comment = true
		case '(':
			depth++
			current.WriteByte(ch)
			hasContent = true
		case ')':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("line %d: unbalanced ')'", line)
			}
			current.WriteByte(ch)
			hasContent = true
		case '\n':
			if depth == 0 {
				flush()
				line++
				startLine = line
				continue
			}
			current.WriteByte(ch)
			line++
		case ';':
			if depth == 0 {
				flush()
				continue
			}
			current.WriteByte(ch)
			hasContent = true
		default:
			current.WriteByte(ch)
			if ch != ' ' && ch != '\t' && ch != '\r' {
				hasContent = true
			}
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("line %d: unterminated string", line)
	}
	if depth != 0 {
		return nil, fmt.Errorf("line %d: unbalanced parentheses", line)
	}
	if hasContent {
		flush()
	}
	return statements, nil
}

// identifierPattern is the only shape an assignment target may have. A target
// with a space or punctuation would be a name a later operand cannot spell.
var identifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// splitAssignment recognises `name = expression` at the top level. It refuses
// two top-level '=' because `a = b = c` would otherwise silently mean one of
// them.
func splitAssignment(statement string) (left, right string, ok bool, err error) {
	depth := 0
	quote := byte(0)
	escaped := false
	equals := -1
	for i := 0; i < len(statement); i++ {
		ch := statement[i]
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '(':
			depth++
		case ')':
			depth--
		case '=':
			if depth != 0 {
				continue
			}
			if i > 0 && (statement[i-1] == '=' || statement[i-1] == '!' || statement[i-1] == '<' || statement[i-1] == '>') {
				continue
			}
			if i+1 < len(statement) && statement[i+1] == '=' {
				continue
			}
			if equals != -1 {
				return "", "", false, fmt.Errorf("more than one top-level '='; bind one name per statement")
			}
			equals = i
		}
	}
	if equals == -1 {
		return "", "", false, nil
	}
	left = strings.TrimSpace(statement[:equals])
	right = strings.TrimSpace(statement[equals+1:])
	if !identifierPattern.MatchString(left) {
		return "", "", false, fmt.Errorf("assignment target %q is not a name (letters, digits and _ only)", left)
	}
	if right == "" {
		return "", "", false, fmt.Errorf("assignment to %q has no expression", left)
	}
	return left, right, true, nil
}

// Render writes a value as the text transcript shows it. The text rendering is
// a view over the value; a caller that needs the value itself reads
// Observation.Value.
func (s *Session) Render(value Value) string {
	switch value.Kind {
	case KindTable:
		return renderTableMarkdown(value.Table)
	case KindFigure:
		return fmt.Sprintf("[figure: svg %d bytes]", len(value.Figure))
	}
	return value.String()
}

// renderTableMarkdown writes a table as a Markdown pipe table. A cell's
// newlines and pipes are escaped so one value cannot change the table's shape.
func renderTableMarkdown(table *Table) string {
	if table == nil {
		return "(null table)"
	}
	var out strings.Builder
	out.WriteString("| ")
	for i, column := range table.Columns {
		if i > 0 {
			out.WriteString(" | ")
		}
		out.WriteString(markdownCell(column.Name))
	}
	out.WriteString(" |\n")
	out.WriteString("|")
	for range table.Columns {
		out.WriteString(" --- |")
	}
	out.WriteString("\n")
	for _, row := range table.Rows {
		out.WriteString("| ")
		for i, cell := range row {
			if i > 0 {
				out.WriteString(" | ")
			}
			out.WriteString(markdownCell(cell.String()))
		}
		out.WriteString(" |\n")
	}
	return strings.TrimRight(out.String(), "\n")
}

func markdownCell(text string) string {
	text = strings.ReplaceAll(text, "\\", "\\\\")
	text = strings.ReplaceAll(text, "|", "\\|")
	text = strings.ReplaceAll(text, "\r", "")
	text = strings.ReplaceAll(text, "\n", "<br>")
	return text
}

// Load reads one table from a path inside the session's root and records it as
// a source, so a promotion can copy the data beside the promoted notebook.
func (s *Session) Load(requested string) (*Table, error) {
	resolved, err := s.confineRead(requested)
	if err != nil {
		return nil, err
	}
	table, err := LoadFile("", resolved)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", requested, err)
	}
	s.recordLoaded(resolved, requested)
	return table, nil
}

// Save writes one bound value to a file. The extension selects the format and
// an existing file is never overwritten: a notebook run that destroys a
// previous report is not a trial.
func (s *Session) Save(value Value, path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("save: path is empty")
	}
	resolved, err := s.confineWrite(path)
	if err != nil {
		return err
	}
	lower := strings.ToLower(resolved)
	switch {
	case strings.HasSuffix(lower, ".csv"):
		if value.Kind != KindTable || value.Table == nil {
			return fmt.Errorf("save %s: CSV needs a table, got %s", path, value.TypeName())
		}
		return WriteCSVFile(resolved, value.Table)
	case strings.HasSuffix(lower, ".xlsx"):
		if value.Kind != KindTable || value.Table == nil {
			return fmt.Errorf("save %s: XLSX needs a table, got %s", path, value.TypeName())
		}
		return WriteXLSX(resolved, "notebook table", []NamedTable{{Name: "table", Table: value.Table}})
	case strings.HasSuffix(lower, ".svg"):
		if value.Kind != KindFigure {
			return fmt.Errorf("save %s: SVG needs a figure, got %s", path, value.TypeName())
		}
		return writeNewFile(resolved, []byte(value.Figure))
	case strings.HasSuffix(lower, ".txt"):
		return writeNewFile(resolved, []byte(value.String()+"\n"))
	}
	return fmt.Errorf("save %s: unknown extension; use .csv, .xlsx, .svg or .txt", path)
}
