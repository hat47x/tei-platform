// Package sourceedit supplies read-only, byte-exact plans for edits to existing
// authoring Source. It does not choose a Workspace, grant write authority,
// perform Review/Accept, or write any file.
package sourceedit

import (
	"fmt"

	"tei/internal/sourceindex"
	"tei/internal/syntax"
)

// RequiredCellPlan describes one cell replacement in the caller's exact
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
			if header.Text == "required" {
				column = i
			}
		}
		if column < 0 {
			return syntax.MarkdownCell{}, fmt.Errorf("Data %s has no required column", dataID)
		}
		for i, attribute := range parsed.Attributes {
			if string(attribute.Value.ID) != attributeID {
				continue
			}
			if i >= len(table.Rows) || column >= len(table.Rows[i]) {
				return syntax.MarkdownCell{}, fmt.Errorf("required cell for %s is absent", attributeID)
			}
			selected = table.Rows[i][column]
			matches++
		}
	}
	if matches != 1 {
		return syntax.MarkdownCell{}, fmt.Errorf("attribute %s has %d exact required cells", attributeID, matches)
	}
	start, end := selected.Anchor.Start.Offset, selected.Anchor.End.Offset
	if start < 0 || end < start || end > len(content) || string(content[start:end]) != selected.Text {
		return syntax.MarkdownCell{}, fmt.Errorf("required cell %s has a mismatched Source byte range", attributeID)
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
	}, nil
}
