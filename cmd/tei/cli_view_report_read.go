package main

import (
	"fmt"

	"tei/internal/reportmedia"
)

// readRowsFromDestination converts one header-detail runtime read into the row
// set the document adapters take.
//
// The read already decided the three states (#4359: "value", "null",
// "not-fetched"). This function only renames them; it does not re-read, re-query
// or fill a default. A state this package does not know stays not-fetched, so a
// value the read did not assert cannot become a printed value.
func readRowsFromDestination(read destinationRead) reportmedia.ReadRows {
	rows := reportmedia.ReadRows{
		KeyAttributes: make([]string, 0, len(read.KeyAttributes)),
		Rows:          make([]reportmedia.ReadRow, 0, len(read.Rows)),
	}
	for _, attribute := range read.KeyAttributes {
		rows.KeyAttributes = append(rows.KeyAttributes, string(attribute))
	}
	for _, row := range read.Rows {
		converted := reportmedia.ReadRow{
			Key:    row.Key,
			Fields: make(map[string]reportmedia.ReadField, len(row.Fields)),
		}
		for attribute, field := range row.Fields {
			converted.Fields[attribute] = reportmedia.ReadField{
				State: field.State,
				Value: readFieldText(field),
			}
		}
		rows.Rows = append(rows.Rows, converted)
	}
	return rows
}

// readRowsFromBrowse converts one browse runtime read into the row set.
func readRowsFromBrowse(read browseRead) reportmedia.ReadRows {
	rows := reportmedia.ReadRows{
		KeyAttributes: make([]string, 0, len(read.KeyAttributes)),
		Rows:          make([]reportmedia.ReadRow, 0, len(read.Rows)),
	}
	for _, attribute := range read.KeyAttributes {
		rows.KeyAttributes = append(rows.KeyAttributes, string(attribute))
	}
	for _, row := range read.Rows {
		converted := reportmedia.ReadRow{
			Key:    row.Key,
			Fields: make(map[string]reportmedia.ReadField, len(row.Fields)),
		}
		for attribute, field := range row.Fields {
			converted.Fields[attribute] = reportmedia.ReadField{
				State: field.State,
				Value: readFieldText(field),
			}
		}
		rows.Rows = append(rows.Rows, converted)
	}
	return rows
}

// readFieldText renders one observed value as the text a medium prints.
//
// A decimal is kept as the text the read produced, so its precision survives; a
// JSON number is not reformatted through a float. A value that the read reported
// as present but that has no text form is an error the caller must not print as
// an empty value, so it is reported rather than silently blanked.
func readFieldText(field destinationField) string {
	if field.State != "present" || field.Value == nil {
		return ""
	}
	switch value := field.Value.(type) {
	case string:
		return value
	case fmt.Stringer:
		return value.String()
	case bool:
		if value {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(value)
	}
}
