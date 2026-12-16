// Package sourceedit supplies read-only, byte-exact plans for edits to existing
// authoring Source. It does not choose a Workspace, grant write authority,
// perform Review/Accept, or write any file.
package sourceedit

import (
	"fmt"
	"strconv"

	"tei/internal/sourceindex"
	"tei/internal/syntax"
)

// RequiredCellPlan describes one cell replacement (required or max-length) in the caller's exact
// Source bytes. Start and End form a half-open byte interval, not rune offsets.
// A matching plan is not evidence that this Source is still current or writable.
type RequiredCellPlan struct {
	Start             int
	End               int
	Before            string
	After             string
	BeforeFingerprint string
	AfterFingerprint  string
	afterBytes        []byte
}

// ResultBytes returns a defensive copy of the full, planned Source content.
// Nothing is written; the caller still needs the existing acceptance checks.
func (p RequiredCellPlan) ResultBytes() []byte {
	return append([]byte(nil), p.afterBytes...)
}

// RequiredMarkdownCell resolves an exact attribute in one marked Data table.
// It never selects matching text in prose, examples or an unmarked table.
func RequiredMarkdownCell(content []byte, dataID, attributeID string) (syntax.MarkdownCell, error) {
	return dataCell(content, dataID, attributeID, syntax.DataTableColumnRequired)
}

// MaxLengthMarkdownCell resolves the max-length cell the same way. An empty
// cell is returned as such; a table without the column is refused.
func MaxLengthMarkdownCell(content []byte, dataID, attributeID string) (syntax.MarkdownCell, error) {
	return dataCell(content, dataID, attributeID, syntax.DataTableColumnMaxLength)
}

func dataCell(content []byte, dataID, attributeID string, name syntax.DataTableColumn) (syntax.MarkdownCell, error) {
	document, err := syntax.ScanTEIMarkdownDocument(string(content))
	if err != nil {
		return syntax.MarkdownCell{}, err
	}
	var selected syntax.MarkdownCell
	matches := 0
	for _, table := range document.Tables {
		if len(table.Words) == 0 || table.Words[0].Text != "data" {
			continue
		}
		parsed, err := syntax.ParseDataTable(table)
		if err != nil {
			return syntax.MarkdownCell{}, err
		}
		if string(parsed.Value.ID) != dataID {
			continue
		}
		column := -1
		for i, header := range table.Header {
			if header.Text == string(name) {
				column = i
			}
		}
		if column < 0 {
			return syntax.MarkdownCell{}, fmt.Errorf("Data %s has no %s column", dataID, name)
		}
		for i, attribute := range parsed.Attributes {
			if string(attribute.Value.ID) != attributeID {
				continue
			}
			if i >= len(table.Rows) || column >= len(table.Rows[i]) {
				return syntax.MarkdownCell{}, fmt.Errorf("%s cell for %s is absent", name, attributeID)
			}
			selected = table.Rows[i][column]
			matches++
		}
	}
	if matches != 1 {
		return syntax.MarkdownCell{}, fmt.Errorf("attribute %s has %d exact %s cells", attributeID, matches, name)
	}
	start, end := selected.Anchor.Start.Offset, selected.Anchor.End.Offset
	if start < 0 || end < start || end > len(content) || string(content[start:end]) != selected.Text {
		return syntax.MarkdownCell{}, fmt.Errorf("%s cell %s has a mismatched Source byte range", name, attributeID)
	}
	return selected, nil
}

// PlanRequiredCell plans a single required flag change in the selected
// source. The caller owns the Source Index, current revision and write grant;
// this helper deliberately cannot confer those qualifications.
func PlanRequiredCell(content []byte, dataID, attributeID string, required bool) (RequiredCellPlan, error) {
	cell, err := RequiredMarkdownCell(content, dataID, attributeID)
	if err != nil {
		return RequiredCellPlan{}, err
	}
	newValue := "no"
	if required {
		newValue = "yes"
	}
	if cell.Text == newValue {
		return RequiredCellPlan{}, fmt.Errorf("attribute %s already declares %s", attributeID, newValue)
	}
	return replaceCell(content, cell, newValue), nil
}

// PlanMaxLengthCell plans a single max-length change, in Unicode code points.
// Like PlanRequiredCell it confers no write authority.
func PlanMaxLengthCell(content []byte, dataID, attributeID string, maxLength int) (RequiredCellPlan, error) {
	if maxLength < 1 {
		return RequiredCellPlan{}, fmt.Errorf("max-length must be a positive whole number, not %d", maxLength)
	}
	cell, err := MaxLengthMarkdownCell(content, dataID, attributeID)
	if err != nil {
		return RequiredCellPlan{}, err
	}
	newValue := strconv.Itoa(maxLength)
	if cell.Text == newValue {
		return RequiredCellPlan{}, fmt.Errorf("attribute %s already declares max-length %s", attributeID, newValue)
	}
	return replaceCell(content, cell, newValue), nil
}

func replaceCell(content []byte, cell syntax.MarkdownCell, newValue string) RequiredCellPlan {
	start, end := cell.Anchor.Start.Offset, cell.Anchor.End.Offset
	after := make([]byte, 0, len(content)-(end-start)+len(newValue))
	after = append(after, content[:start]...)
	after = append(after, newValue...)
	after = append(after, content[end:]...)
	return RequiredCellPlan{
		Start:             start,
		End:               end,
		Before:            cell.Text,
		After:             newValue,
		BeforeFingerprint: sourceindex.Fingerprint(content),
		AfterFingerprint:  sourceindex.Fingerprint(after),
		afterBytes:        after,
	}
}
