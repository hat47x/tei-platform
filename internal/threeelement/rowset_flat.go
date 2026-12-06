package threeelement

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// Loading a developer-supplied row set: the non-vacuous half of the row check.
//
// GenerateTestData makes keys distinct by construction, so checking its own output
// proves nothing about uniqueness. To get evidence a developer must supply data
// they wrote — or read from a real source — and the shape it arrives in matters,
// because a developer never has this package's nested value list: they have a query
// result, a CSV-derived array, or a hand-typed table.
//
// So two shapes are accepted:
//
//  1. The document this package emits: rows, each with a dataId and a nested values
//     list. This is what a developer gets by generating a starting point and editing
//     it, and round-tripping it must work.
//  2. A flat row table: an object mapping each Data element id to an array of
//     attribute→value objects, which is what a SELECT or a CSV export produces.
//
// Both decode to the same GeneratedDataset, so CheckRows sees one shape. A document
// that fits neither is refused rather than coerced: a loader that guessed would
// hide the mismatch a developer needs to see.

// flatRowSets is the shape a real source produces:
//
//	{
//	  "customer": [{"customerId": "c-1", "name": "Ada"}, {"customerId": "c-2"}],
//	  "order":    [{"orderId": "o-1", "customerId": "c-1"}]
//	}
//
// A key that is not a string is an error: a Data element id is a string, so an
// array at some other key is not a row table.
func decodeFlatRowSets(raw []byte) (GeneratedDataset, bool, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var table map[string][]map[string]any
	if err := decoder.Decode(&table); err != nil {
		// Not a flat table. The caller tries the nested shape next, so this is not
		// reported as an error here.
		return GeneratedDataset{}, false, nil
	}
	if len(table) == 0 {
		// An empty object could be either shape. The caller decides; here it is
		// treated as a flat table with no rows, which settles nothing.
		return GeneratedDataset{
			SchemaVersion: flatRowSetSchemaVersion,
			Rows:          []GeneratedRow{},
		}, true, nil
	}

	// The flat shape carries no per-set schema version in its own document, so one
	// is stamped. It says the set was supplied in the flat form, which is the
	// provenance a reader needs; it is not the generator's version, so the row step
	// is not marked vacuous.
	dataset := GeneratedDataset{
		SchemaVersion: flatRowSetSchemaVersion,
		Rows:          []GeneratedRow{},
	}
	ids := make([]string, 0, len(table))
	for id := range table {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, dataID := range ids {
		rows := table[dataID]
		for index, row := range rows {
			generated := GeneratedRow{DataID: dataID, Index: index,
				Values: []GeneratedValue{}}
			// Attribute names are sorted so the decoded set is deterministic; a
			// developer comparing two exports does not get a different document
			// because the JSON key order changed.
			names := make([]string, 0, len(row))
			for name := range row {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				generated.Values = append(generated.Values, GeneratedValue{
					Attribute: name,
					Value:     flatValue(row[name]),
				})
			}
			dataset.Rows = append(dataset.Rows, generated)
		}
	}
	return dataset, true, nil
}

// flatRowSetSchemaVersion marks a set supplied in the flat table shape. It is not
// the generator's version, so the row step's verdict is evidence about that data.
const flatRowSetSchemaVersion = "tei.three-element.row-set/flat/v0"

// flatValue renders one cell as a string. A JSON number or boolean is rendered
// without quotes so it matches what the generated values look like, and a null
// becomes the empty string: the row check treats an absent value as absent, which
// is what the presence obligation asks about.
//
// A nested object or array in a cell is rendered as compact JSON rather than
// refused: the model declares a `object` and `list` attribute type, so a real
// source can legitimately carry one. The value is compared as a string, which is
// enough for the key obligations a row can settle.
func flatValue(cell any) string {
	switch typed := cell.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		// JSON numbers decode to float64. An integral value is rendered without a
		// fractional part so a key written as 1 and read as 1.0 compare equal.
		if typed == float64(int64(typed)) {
			return fmt.Sprintf("%d", int64(typed))
		}
		return fmt.Sprintf("%v", typed)
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return ""
		}
		return string(encoded)
	}
}

// LoadRowSetFlat reads a flat row table from a path.
func LoadRowSetFlat(path string) (GeneratedDataset, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return GeneratedDataset{}, fmt.Errorf("read row set: %w", err)
	}
	dataset, ok, err := decodeFlatRowSets(raw)
	if err != nil {
		return GeneratedDataset{}, fmt.Errorf("decode flat row set %s: %w", path, err)
	}
	if !ok {
		return GeneratedDataset{}, fmt.Errorf("decode flat row set %s: the document is not a flat row table", path)
	}
	return dataset, nil
}

// readFlatTableKeys returns the top-level keys of a flat row table.
func readFlatTableKeys(raw []byte) (map[string]bool, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var table map[string][]map[string]any
	if err := decoder.Decode(&table); err != nil {
		return nil, err
	}
	keys := map[string]bool{}
	for key := range table {
		keys[key] = true
	}
	return keys, nil
}
