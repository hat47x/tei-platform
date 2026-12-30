package dslsurface

import (
	"fmt"

	"tei/internal/semantic"
)

// ValidateRows checks a row set against the Data this Workspace declares: the
// data and attribute ids must exist, and a value must be of the type the
// attribute declares. An absent cell is allowed (the rule decides how to read
// it), and std.any accepts any value because the writing, not the declaration,
// decides its type.
//
// This is a check of the input the caller supplies. It does not accept the
// rows, decide a rule, or record a result.
func ValidateRows(w *Workspace, rows Rows) []Diagnostic {
	var diags []Diagnostic
	for dataID, set := range rows {
		data := w.dataByID(dataID)
		if data == nil {
			diags = append(diags, Diagnostic{Code: "E_ROW_DATA", Message: fmt.Sprintf("rows name data %s, which this source does not declare", dataID)})
			continue
		}
		switch set.Coverage {
		case "", CoverageComplete, CoveragePartial:
		default:
			diags = append(diags, Diagnostic{Code: "E_ROWS_COVERAGE", Message: fmt.Sprintf("rows of %s state unknown coverage %q", dataID, set.Coverage)})
		}
		for i, row := range set.Rows {
			for attrID, value := range row {
				attr := attributeByID(data, attrID)
				if attr == nil {
					diags = append(diags, Diagnostic{Code: "E_ROW_ATTRIBUTE", Message: fmt.Sprintf("row %d of %s names attribute %s, which that Data does not declare", i+1, dataID, attrID)})
					continue
				}
				if value.IsAbsent() {
					continue
				}
				if value.IsUnread() {
					// The reader did not return this column; there is no value
					// whose type could be checked.
					continue
				}
				switch value.Kind {
				case ValueNumber, ValueText, ValueTruth, ValueDate:
				default:
					diags = append(diags, Diagnostic{Code: "E_ROW_TYPE", Message: fmt.Sprintf("row %d of %s: attribute %s has unknown value kind %q", i+1, dataID, attrID, value.Kind)})
					continue
				}
				if lastSegment(string(attr.TypeRef)) == "any" {
					continue
				}
				want := w.attributeKind(attr.TypeRef)
				got := string(value.Kind)
				// A date cell may arrive as text (the JSON row format has no
				// separate date literal); both reads ask for a calendar date.
				if want == "date" && got == string(ValueText) {
					continue
				}
				if want != got {
					diags = append(diags, Diagnostic{Code: "E_ROW_TYPE", Message: fmt.Sprintf("row %d of %s: attribute %s declares %s, got %s", i+1, dataID, attrID, want, got)})
				}
			}
		}
	}
	return diags
}

func attributeByID(data *semantic.Data, id string) *semantic.Attribute {
	for i := range data.Attributes {
		if string(data.Attributes[i].ID) == id {
			return &data.Attributes[i]
		}
	}
	return nil
}
