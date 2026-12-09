// Package opsmanual reads operation manuals (runbooks) as read-only knowledge
// assets and relates them to the meaning TEI already declares.
//
// A manual is a Markdown document with a small frontmatter block and one or
// more `tei-ops-step` fenced tables. The reader records what the document says
// about itself and which TEI subjects each step names; it never creates
// canonical elements, never treats a step as an acceptance, and never executes
// anything a step describes. The meaning authority stays with the Workspace and
// the Owner; a manual is evidence about operation practice, not a second source
// of meaning.
package opsmanual

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// StepFenceLanguage is the Markdown fence info string that carries one
// procedure's steps. Only this tag is read; every other fence in the document
// is ignored, so an explanatory example cannot be mistaken for a step table.
const StepFenceLanguage = "tei-ops-step"

// ManualFileSuffix is the file suffix a manual root may contain. A root is a
// directory of manuals; other files are not read.
const ManualFileSuffix = ".ops.md"

// ReadingSchemaVersion identifies the read model the reader publishes.
const ReadingSchemaVersion = "tei.operations.ops-manual-reading/v0"

const (
	// DefaultMaxFileBytes bounds one manual file. A manual is prose plus step
	// tables; a file larger than this is reported rather than read, so a
	// mistaken path (a build log, a database dump) cannot be parsed as a manual.
	DefaultMaxFileBytes = 1 << 20
	// DefaultMaxFiles bounds how many manual files one read opens.
	DefaultMaxFiles = 256
)

// ActionKind names the kind of thing one step acts on. Only some kinds name
// TEI subjects; the rest are reported as actions TEI does not model, never
// silently dropped.
type ActionKind string

const (
	// ActionOperation names a derived operation of one application
	// (`operation:<operation-id>`).
	ActionOperation ActionKind = "operation"
	// ActionQuery names a declared SQL realization or relation query
	// (`query:<query-id>`).
	ActionQuery ActionKind = "query"
	// ActionRule names a declared validation (`rule:<validation-id>`).
	ActionRule ActionKind = "rule"
	// ActionManual names a human action the manual performs
	// (`manual:<key>`). TEI declares no subject for it.
	ActionManual ActionKind = "manual"
	// ActionScreen names a screen action (`screen:<key>`). TEI declares no
	// subject for it.
	ActionScreen ActionKind = "screen"
	// ActionUI names a user-interface action (`ui:<key>`). TEI declares no
	// subject for it.
	ActionUI ActionKind = "ui"
	// ActionFail names an operation whose failure this step documents
	// (`fail:<operation-id>`). The step names what can go wrong; it is not an
	// assertion that the operation failed.
	ActionFail ActionKind = "fail"
	// ActionRecover names a recovery step and the record kind it must read to
	// decide it (`recover:<record-kind>:<operation-id>`). The record kinds are
	// the operations-timeline sources; no second vocabulary is introduced.
	ActionRecover ActionKind = "recover"
	// ActionReportIssue names the issuance of a declared report pattern
	// (`report-issue:<pattern-id>`). The pattern must declare a print template;
	// the media itself is a rendering an operator performs, not an operation.
	ActionReportIssue ActionKind = "report-issue"
	// ActionReportReissue names a reissue of a declared report pattern
	// (`report-reissue:<pattern-id>`).
	ActionReportReissue ActionKind = "report-reissue"
	// ActionReportCorrect names a correction (re-issuance after a correction)
	// of a declared report pattern (`report-correct:<pattern-id>`).
	ActionReportCorrect ActionKind = "report-correct"
	// ActionJob names a scheduled or batch action (`job:<key>`). TEI
	// declares no subject for it.
	ActionJob ActionKind = "job"
	// ActionDecision names a declared decision table (`decision:<operator-id>`).
	// A decision table is declared by the operator its rows answer for, so the
	// reference is an operator ID and the table is read from the Workspace that
	// declares it.
	ActionDecision ActionKind = "decision"
	// ActionApproval names an approval action (`approval:<key>`). TEI's
	// regulation-governance model records approvals as data, not as an
	// executable subject, so this is practice the manual records.
	ActionApproval ActionKind = "approval"
	// ActionException names a time-boxed exception action (`exception:<key>`).
	// It is practice: the governance model declares the record's shape and the
	// coverage decision, not a subject an operation runs.
	ActionException ActionKind = "exception"
	// ActionControl names a control action (`control:<key>`). It is practice:
	// a control is a declared record with an evidence class and approval role,
	// not an operation the manual can name.
	ActionControl ActionKind = "control"
)

// isGovernancePractice reports whether an action kind is one the regulation
// governance model describes as a record rather than an executable subject.
// The manual may perform it; TEI cannot confirm it.
func (k ActionKind) isGovernancePractice() bool {
	switch k {
	case ActionApproval, ActionException, ActionControl:
		return true
	}
	return false
}

// teiSubjectKinds are the action kinds that must resolve to a declared TEI
// subject. The others are practice the manual records but TEI does not model.
func (k ActionKind) isTEISubject() bool {
	switch k {
	case ActionOperation, ActionQuery, ActionRule, ActionDecision,
		ActionReportIssue, ActionReportReissue, ActionReportCorrect,
		ActionFail, ActionRecover:
		return true
	}
	return false
}

// Action is the parsed form of one step's `action` cell.
type Action struct {
	Kind   ActionKind `json:"kind"`
	Target string     `json:"target"`
}

// String renders the action in the spelling the manual uses.
func (a Action) String() string {
	return string(a.Kind) + ":" + a.Target
}

// Step is one operation step as written. It is the unit a report cites and a
// generated test proposal refers back to.
type Step struct {
	ID        string `json:"id"`
	Action    Action `json:"action"`
	Expect    string `json:"expect,omitempty"`
	Note      string `json:"note,omitempty"`
	Line      int    `json:"line"`
	Procedure string `json:"procedure"`
}

// Procedure groups the steps under one `##` heading of the manual.
type Procedure struct {
	Title string `json:"title"`
	Line  int    `json:"line"`
	Steps []Step `json:"steps"`
}

// Manual is one read manual document. Digest is the SHA-256 of the bytes as
// read; Revision is derived from every manual by the reader and is the asset
// identity a caller sees, not a Shared Acceptance revision.
type Manual struct {
	ID          string `json:"id"`
	Title       string `json:"title,omitempty"`
	Application string `json:"application,omitempty"`
	Status      string `json:"status,omitempty"`
	VerifiedBy  string `json:"verifiedBy,omitempty"`
	VerifiedAt  string `json:"verifiedAt,omitempty"`
	Path        string `json:"path"`
	Digest      string `json:"artifactDigest"`

	Procedures []Procedure `json:"procedures"`
	Steps      []Step      `json:"steps"`

	// ProseMentions are inline-code references written in the manual prose
	// outside the step tables. The prose is not interpreted as a statement; a
	// mention records only that the document names this spelling in prose.
	ProseMentions []ProseMention `json:"proseReferences"`

	UnknownFrontmatterKeys []string     `json:"unknownFrontmatterKeys,omitempty"`
	Diagnostics            []Diagnostic `json:"diagnostics"`
}

// ProseMention is one inline-code reference written in the manual prose. Kind
// is empty when the document writes the reference without a `<kind>:` prefix.
type ProseMention struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Procedure string `json:"procedure,omitempty"`
	Written   string `json:"written"`
	Reference string `json:"reference"`
	Kind      string `json:"kind,omitempty"`
}

// Diagnostic is one thing the reader refused or could not interpret. It is
// reported with the file and line, and it is never an acceptance.
type Diagnostic struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
	Path   string `json:"path,omitempty"`
	Line   int    `json:"line,omitempty"`
}

// Reading is the whole read of one manual root.
type Reading struct {
	SchemaVersion string       `json:"schemaVersion"`
	Effect        string       `json:"effect"`
	Revision      string       `json:"manualRevision"`
	Manuals       []Manual     `json:"manuals"`
	Diagnostics   []Diagnostic `json:"diagnostics"`
	Options       Options      `json:"options"`
}

// Options bounds one read.
type Options struct {
	MaxFileBytes int `json:"maxFileBytes"`
	MaxFiles     int `json:"maxFiles"`
}

// DefaultOptions returns the reader's default bounds.
func DefaultOptions() Options {
	return Options{MaxFileBytes: DefaultMaxFileBytes, MaxFiles: DefaultMaxFiles}
}

// Read reads every manual file under root. A root that cannot be listed is an
// error; everything the reader could not interpret is a diagnostic. The read
// performs no network access, starts no process and writes no file.
func Read(root string, options Options) (Reading, error) {
	if options.MaxFileBytes <= 0 {
		options.MaxFileBytes = DefaultMaxFileBytes
	}
	if options.MaxFiles <= 0 {
		options.MaxFiles = DefaultMaxFiles
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return Reading{}, errors.New("the manual root could not be read")
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(entry.Name()), ManualFileSuffix) {
			continue
		}
		files = append(files, entry.Name())
	}
	sort.Strings(files)
	if len(files) == 0 {
		return Reading{}, fmt.Errorf("the manual root holds no %s file", ManualFileSuffix)
	}
	if len(files) > options.MaxFiles {
		return Reading{}, fmt.Errorf("the manual root holds %d manual files, more than the %d this read allows", len(files), options.MaxFiles)
	}

	reading := Reading{SchemaVersion: ReadingSchemaVersion, Effect: "read-only", Options: options}
	seenManualIDs := map[string]string{}
	for _, name := range files {
		path := filepath.Join(root, name)
		info, statErr := os.Stat(path)
		if statErr != nil || !info.Mode().IsRegular() {
			reading.Diagnostics = append(reading.Diagnostics, Diagnostic{Code: "file-unreadable", Detail: "the file is not a regular file", Path: name})
			continue
		}
		if info.Size() > int64(options.MaxFileBytes) {
			reading.Diagnostics = append(reading.Diagnostics, Diagnostic{Code: "file-too-large", Detail: fmt.Sprintf("the file is %d bytes, more than the %d this read allows", info.Size(), options.MaxFileBytes), Path: name})
			continue
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			reading.Diagnostics = append(reading.Diagnostics, Diagnostic{Code: "file-unreadable", Detail: "the file could not be read", Path: name})
			continue
		}
		manual, ok := parseManual(name, content)
		if !ok {
			// Keep reading the remaining files even when this one was refused,
			// so a single broken manual does not hide the others. The refusal
			// is already a diagnostic on the returned value.
			reading.Diagnostics = append(reading.Diagnostics, manual.Diagnostics...)
			continue
		}
		firstPath, duplicate := seenManualIDs[manual.ID]
		if duplicate {
			reading.Diagnostics = append(reading.Diagnostics, Diagnostic{
				Code:   "manual-id-duplicate",
				Detail: fmt.Sprintf("the manual id %s is already used by %s, so this file is not read as a separate knowledge asset", manual.ID, firstPath),
				Path:   name,
			})
			continue
		}
		seenManualIDs[manual.ID] = name
		reading.Manuals = append(reading.Manuals, manual)
	}
	if len(reading.Manuals) == 0 {
		return Reading{}, errors.New("no manual could be read from the root")
	}
	reading.Revision = readingRevision(reading.Manuals)
	for _, manual := range reading.Manuals {
		reading.Diagnostics = append(reading.Diagnostics, manual.Diagnostics...)
	}
	if reading.Diagnostics == nil {
		reading.Diagnostics = []Diagnostic{}
	}
	return reading, nil
}

// readingRevision hashes the sorted (path, digest) pairs the read observed. It
// identifies the knowledge assets this read saw; it is not a Source revision
// and it does not imply an atomic multi-file read.
func readingRevision(manuals []Manual) string {
	items := make([]Manual, len(manuals))
	copy(items, manuals)
	sort.Slice(items, func(i, j int) bool { return items[i].Path < items[j].Path })
	hash := sha256.New()
	fmt.Fprintf(hash, "tei.operations.ops-manual.revision/v1\n")
	for _, manual := range items {
		fmt.Fprintf(hash, "%s\x00%s\n", manual.Path, manual.Digest)
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

// digestOf returns the artifact digest of the bytes as read.
func digestOf(content []byte) string {
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// parseManual reads one document. It returns the manual even when some steps
// were refused; the diagnostics say what was refused and where. ok is false
// only when the document is not a manual at all (no manual id), in which case
// the returned value carries only the diagnostics.
func parseManual(path string, content []byte) (Manual, bool) {
	manual := Manual{Path: path, Digest: digestOf(content), Diagnostics: []Diagnostic{}}
	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")

	index := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		closed := false
		for i := 1; i < len(lines); i++ {
			line := strings.TrimSpace(lines[i])
			if line == "---" {
				closed, index = true, i+1
				break
			}
			key, value, ok := splitKeyValue(line)
			if !ok {
				continue
			}
			switch strings.ToLower(key) {
			case "manual":
				manual.ID = value
			case "title":
				manual.Title = value
			case "application":
				manual.Application = value
			case "status":
				manual.Status = value
			case "verified-by":
				manual.VerifiedBy = value
			case "verified-at":
				manual.VerifiedAt = value
			default:
				manual.UnknownFrontmatterKeys = append(manual.UnknownFrontmatterKeys, key)
			}
		}
		if !closed {
			manual.Diagnostics = append(manual.Diagnostics, Diagnostic{Code: "frontmatter-unclosed", Detail: "the frontmatter block is not closed, so no frontmatter key was read", Path: path, Line: 1})
			manual.UnknownFrontmatterKeys = nil
			index = 0
		}
	}

	if strings.TrimSpace(manual.ID) == "" {
		manual.Diagnostics = append(manual.Diagnostics, Diagnostic{Code: "manual-id-missing", Detail: "the frontmatter declares no `manual` id, so the document is not a knowledge asset this reader identifies", Path: path})
		return Manual{Path: path, Digest: manual.Digest, Diagnostics: manual.Diagnostics}, false
	}
	if !validManualID(manual.ID) {
		manual.Diagnostics = append(manual.Diagnostics, Diagnostic{Code: "manual-id-invalid", Detail: "the `manual` id must be lower-case ASCII letters, digits and hyphens", Path: path})
		return Manual{Path: path, Digest: manual.Digest, Diagnostics: manual.Diagnostics}, false
	}

	stepsByProcedure := map[int][]Step{}
	var procedures []Procedure
	procedureIndex := -1
	var fence openFence
	collecting := false
	var tableLines []string
	var tableLineNumbers []int
	tableStart := 0
	// Step ids are unique within the manual, not within one table: a step
	// cited by a report must name exactly one row of the document.
	seenStepIDs := map[string]int{}

	flushTable := func() {
		if len(tableLines) == 0 {
			tableLines, tableLineNumbers = nil, nil
			return
		}
		if procedureIndex < 0 {
			manual.Diagnostics = append(manual.Diagnostics, Diagnostic{
				Code:   "step-table-outside-procedure",
				Detail: "a " + StepFenceLanguage + " table appears before the first `##` procedure heading, so its steps belong to no procedure",
				Path:   path, Line: tableStart,
			})
			tableLines, tableLineNumbers = nil, nil
			return
		}
		steps, diagnostics := parseStepTable(tableLines, tableLineNumbers, path, tableStart, seenStepIDs)
		manual.Diagnostics = append(manual.Diagnostics, diagnostics...)
		title := procedures[procedureIndex].Title
		for i := range steps {
			steps[i].Procedure = title
		}
		stepsByProcedure[procedureIndex] = append(stepsByProcedure[procedureIndex], steps...)
		tableLines, tableLineNumbers = nil, nil
	}

	for i := index; i < len(lines); i++ {
		line := lines[i]
		wasInFence := fence.length != 0
		skip, opened, info := fence.consume(line)
		if opened {
			collecting = strings.EqualFold(info, StepFenceLanguage)
			tableLines, tableLineNumbers = nil, nil
			tableStart = i + 1
			continue
		}
		if fence.length != 0 {
			if collecting && skip {
				trimmed := strings.TrimSpace(line)
				if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
					tableLines = append(tableLines, line)
					tableLineNumbers = append(tableLineNumbers, i+1)
				}
			}
			continue
		}
		if wasInFence {
			// The line closed the fence. Parse what it held before the next
			// heading or fence can replace it; an unparsed table would be lost
			// without a diagnostic.
			flushTable()
			collecting = false
			continue
		}
		if skip {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			flushTable()
			collecting = false
			title := strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			procedures = append(procedures, Procedure{Title: title, Line: i + 1})
			procedureIndex = len(procedures) - 1
			stepsByProcedure[procedureIndex] = nil
		}
		procedureTitle := ""
		if procedureIndex >= 0 {
			procedureTitle = procedures[procedureIndex].Title
		}
		manual.ProseMentions = append(manual.ProseMentions, proseMentions(path, i+1, procedureTitle, line)...)
	}
	if fence.length != 0 {
		manual.Diagnostics = append(manual.Diagnostics, Diagnostic{
			Code:   "fence-unclosed",
			Detail: "a fence opened before the end of the file and was never closed, so the lines after it are not read as structure",
			Path:   path, Line: len(lines),
		})
		// The rows inside an unclosed fence are not structure either: the
		// document never said where the fence ended, so the table is refused.
		tableLines, tableLineNumbers = nil, nil
	}
	flushTable()

	for index := range procedures {
		procedures[index].Steps = stepsByProcedure[index]
		if procedures[index].Steps == nil {
			procedures[index].Steps = []Step{}
		}
		manual.Steps = append(manual.Steps, procedures[index].Steps...)
	}
	manual.Procedures = procedures
	if manual.Steps == nil {
		manual.Steps = []Step{}
	}
	if len(manual.Steps) == 0 {
		manual.Diagnostics = append(manual.Diagnostics, Diagnostic{Code: "manual-without-steps", Detail: "no " + StepFenceLanguage + " table declared a step", Path: path})
	}
	return manual, true
}

// openFence tracks top-level Markdown code fences. It is the same shape the OKF
// reader uses: a closing line uses the opening marker, at least its length, and
// no text after the markers. Keeping the rule local avoids two readers of the
// same document disagreeing about where a fence ends.
type openFence struct {
	marker byte
	length int
}

func (f *openFence) consume(line string) (skip, opened bool, info string) {
	content := strings.TrimLeft(line, " ")
	if len(line)-len(content) > 3 || len(content) < 3 || (content[0] != '`' && content[0] != '~') {
		return f.length != 0, false, ""
	}
	marker := content[0]
	n := 1
	for n < len(content) && content[n] == marker {
		n++
	}
	suffix := content[n:]
	if f.length != 0 {
		if marker == f.marker && n >= f.length && strings.Trim(suffix, " \t\r") == "" {
			*f = openFence{}
		}
		return true, false, ""
	}
	if n < 3 || (marker == '`' && strings.IndexByte(suffix, marker) != -1) {
		return false, false, ""
	}
	f.marker, f.length = marker, n
	return true, true, strings.TrimSpace(suffix)
}

// parseStepTable reads one step table. A header the reader does not know fails
// closed: a table with a column the reader ignored would look like every step
// was read when only part of it was.
func parseStepTable(lines []string, lineNumbers []int, path string, startLine int, seen map[string]int) ([]Step, []Diagnostic) {
	headers := map[int]string{}
	var rowLines []int
	var rows [][]string
	var diagnostics []Diagnostic
	var steps []Step
	for offset, raw := range lines {
		lineNumber := 0
		if offset < len(lineNumbers) {
			lineNumber = lineNumbers[offset]
		}
		trimmed := strings.TrimSpace(raw)
		if !strings.HasPrefix(trimmed, "|") {
			continue
		}
		cells := splitRow(trimmed)
		if len(headers) == 0 {
			normalized, ok := normalizeStepHeaders(cells)
			if !ok {
				diagnostics = append(diagnostics, Diagnostic{
					Code:   "step-table-column",
					Detail: "the step table header must name step id, action, expect and note; this header names " + strings.Join(cells, ", "),
					Path:   path, Line: lineNumber,
				})
				return nil, diagnostics
			}
			headers = normalized
			continue
		}
		if isDivider(cells) {
			continue
		}
		rows = append(rows, cells)
		rowLines = append(rowLines, lineNumber)
	}
	if len(headers) == 0 {
		return nil, []Diagnostic{{Code: "step-table-empty", Detail: "the " + StepFenceLanguage + " fence holds no table", Path: path, Line: startLine}}
	}
	for offset, cells := range rows {
		lineNumber := 0
		if offset < len(rowLines) {
			lineNumber = rowLines[offset]
		}
		row, rowDiag := rowCells(cells, headers)
		if rowDiag.Code != "" {
			diagnostics = append(diagnostics, Diagnostic{Code: rowDiag.Code, Detail: rowDiag.Detail, Path: path, Line: lineNumber})
			continue
		}
		stepID := strings.TrimSpace(row["step id"])
		if stepID == "" {
			diagnostics = append(diagnostics, Diagnostic{Code: "step-id-missing", Detail: "a row has no step id, so it cannot be cited", Path: path, Line: lineNumber})
			continue
		}
		if !validStepID(stepID) {
			diagnostics = append(diagnostics, Diagnostic{Code: "step-id-invalid", Detail: "the step id must be lower-case ASCII letters, digits, hyphen or underscore and start with a letter", Path: path, Line: lineNumber})
			continue
		}
		if firstLine, seenAlready := seen[stepID]; seenAlready {
			diagnostics = append(diagnostics, Diagnostic{Code: "step-id-duplicate", Detail: fmt.Sprintf("the step id %s is already used by the step at line %d of this manual", stepID, firstLine), Path: path, Line: lineNumber})
			continue
		}
		seen[stepID] = lineNumber
		action, actionErr := parseAction(strings.TrimSpace(row["action"]))
		if actionErr != "" {
			diagnostics = append(diagnostics, Diagnostic{Code: "step-action", Detail: actionErr, Path: path, Line: lineNumber})
			continue
		}
		steps = append(steps, Step{
			ID:     stepID,
			Action: action,
			Expect: strings.TrimSpace(row["expect"]),
			Note:   strings.TrimSpace(row["note"]),
			Line:   lineNumber,
		})
	}
	if len(steps) == 0 && len(diagnostics) == 0 {
		diagnostics = append(diagnostics, Diagnostic{Code: "step-table-empty", Detail: "the " + StepFenceLanguage + " table declared no step", Path: path, Line: startLine})
	}
	return steps, diagnostics
}

// normalizeStepHeaders maps the advertised column names to one canonical
// spelling. A header is accepted only when every column is one this reader
// knows; an unknown column is reported with the Step table code.
func normalizeStepHeaders(cells []string) (map[int]string, bool) {
	out := map[int]string{}
	for i, raw := range cells {
		key := strings.ToLower(strings.TrimSpace(raw))
		switch key {
		case "step id", "step", "step-id", "step_id", "id":
			out[i] = "step id"
		case "action", "operation":
			out[i] = "action"
		case "expect", "expectation", "expected":
			out[i] = "expect"
		case "note", "notes", "condition", "conditions", "observe", "observation":
			out[i] = "note"
		default:
			return nil, false
		}
	}
	for _, want := range []string{"step id", "action"} {
		found := false
		for _, got := range out {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			return nil, false
		}
	}
	return out, true
}

// splitRow splits one Markdown table row. A backslash escapes the next byte,
// so a cell can carry `\|` as a literal pipe; without it a note that quotes a
// condition with a pipe would silently become two cells (or be refused as a
// column mismatch).
// splitRow splits one Markdown table row. A `\|` is a literal pipe so a note can
// quote a condition containing one; any other backslash is an ordinary
// character. A table cell that still splits into the wrong number of cells is
// refused by the caller rather than silently re-assigned.
func splitRow(line string) []string {
	line = strings.TrimSpace(strings.TrimPrefix(line, "|"))
	line = strings.TrimSuffix(line, "|")
	if strings.TrimSpace(line) == "" {
		return []string{}
	}
	var cells []string
	var cell strings.Builder
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == 92 && i+1 < len(line) && line[i+1] == 124 { // backslash and pipe
			cell.WriteByte(124)
			i++
			continue
		}
		if c == 124 {
			cells = append(cells, strings.TrimSpace(cell.String()))
			cell.Reset()
			continue
		}
		cell.WriteByte(c)
	}
	cells = append(cells, strings.TrimSpace(cell.String()))
	return cells
}
func isDivider(cells []string) bool {
	for _, cell := range cells {
		if strings.Trim(cell, " -") != "" {
			return false
		}
	}
	return len(cells) > 0
}

type cellError struct {
	Code   string
	Detail string
}

func rowCells(cells []string, headers map[int]string) (map[string]string, cellError) {
	if len(cells) != len(headers) {
		return nil, cellError{Code: "step-row-values", Detail: "the row has a different column count than the header"}
	}
	out := map[string]string{}
	for index, cell := range cells {
		out[headers[index]] = cell
	}
	return out, cellError{}
}

// parseAction parses `<kind>:<target>`. An unparsable action is refused at the
// step, never guessed: an action TEI could not read cannot be checked against
// the meaning and must not appear as if it had been.
func parseAction(raw string) (Action, string) {
	parts := strings.SplitN(strings.TrimSpace(raw), ":", 2)
	if len(parts) != 2 || strings.TrimSpace(parts[1]) == "" {
		return Action{}, "the action must be written <kind>:<target> (operation, query, rule, decision, report-issue, report-reissue, report-correct, fail, recover, approval, exception, control, manual, screen, ui or job)"
	}
	kind, target := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	switch ActionKind(kind) {
	case ActionOperation, ActionQuery, ActionRule, ActionDecision, ActionReportIssue, ActionReportReissue, ActionReportCorrect, ActionFail, ActionRecover, ActionApproval, ActionException, ActionControl, ActionManual, ActionScreen, ActionUI, ActionJob:
		return Action{Kind: ActionKind(kind), Target: target}, ""
	}
	return Action{}, "the action kind " + kind + " is not one the manual reader knows"
}

func splitKeyValue(line string) (string, string, bool) {
	index := strings.IndexByte(line, ':')
	if index <= 0 {
		return "", "", false
	}
	key := strings.TrimSpace(line[:index])
	value := strings.TrimSpace(line[index+1:])
	value = strings.Trim(value, "\"'")
	return key, value, key != ""
}

func validManualID(id string) bool {
	if id == "" {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

func validStepID(id string) bool {
	if id == "" {
		return false
	}
	first := id[0]
	if first < 'a' || first > 'z' {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

// proseMentions reads inline-code references from one prose line. Only a
// canonical-shaped reference (lower-case dotted identifiers, optionally
// prefixed by `operation:`, `query:` or `rule:`) is recorded: a prose line that
// quotes a file name, a flag, or an example value is not a reference to TEI
// meaning, and treating it as one would invent subjects the document did not
// name.
func proseMentions(path string, line int, procedure, raw string) []ProseMention {
	var mentions []ProseMention
	for _, span := range inlineCodeSpans(raw) {
		written := strings.TrimSpace(span)
		if written == "" || len(written) > 120 {
			continue
		}
		kind, reference := "", written
		for _, explicit := range []string{"operation:", "query:", "rule:", "decision:"} {
			if strings.HasPrefix(written, explicit) {
				kind = strings.TrimSuffix(explicit, ":")
				reference = strings.TrimSpace(strings.TrimPrefix(written, explicit))
				break
			}
		}
		if !looksCanonicalReference(reference) {
			continue
		}
		mentions = append(mentions, ProseMention{
			Path: path, Line: line, Procedure: procedure,
			Written: written, Reference: reference, Kind: kind,
		})
	}
	return mentions
}

// inlineCodeSpans returns the inline-code spans of one Markdown line. A span
// opens and closes with the same run length of backticks, so a longer code span
// that contains a backtick is kept whole.
func inlineCodeSpans(line string) []string {
	var spans []string
	for i := 0; i < len(line); i++ {
		if line[i] != '`' {
			continue
		}
		run := 0
		for i+run < len(line) && line[i+run] == '`' {
			run++
		}
		start := i + run
		end := -1
		for j := start; j < len(line); {
			if line[j] != '`' {
				j++
				continue
			}
			closing := 0
			for j+closing < len(line) && line[j+closing] == '`' {
				closing++
			}
			if closing == run {
				end = j
				break
			}
			j += closing
		}
		if end < 0 {
			// An unmatched backtick does not open a span; continue after the
			// run so a later matched span is still found.
			i += run - 1
			continue
		}
		spans = append(spans, line[start:end])
		i = end + run - 1
	}
	return spans
}

// looksCanonicalReference reports whether a spelling has the canonical-ID
// shape TEI uses: at least two lower-case dotted segments, each made of
// lower-case letters, digits and underscores. A hyphen, a slash, a colon, or a
// known file extension is not a canonical reference.
func looksCanonicalReference(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "/:* \t-") {
		return false
	}
	segments := strings.Split(trimmed, ".")
	if len(segments) < 2 {
		return false
	}
	for _, segment := range segments {
		if segment == "" {
			return false
		}
		for i := 0; i < len(segment); i++ {
			c := segment[i]
			if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' {
				continue
			}
			return false
		}
	}
	lower := strings.ToLower(trimmed)
	for _, extension := range []string{".md", ".json", ".cjs", ".js", ".go", ".yml", ".yaml", ".toml", ".txt", ".log", ".tex", ".css", ".html", ".exe", ".tei"} {
		if strings.HasSuffix(lower, extension) {
			return false
		}
	}
	return true
}
