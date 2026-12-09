package threeelement

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

// Loading a developer-supplied row set: the non-vacuous half of the row check.
//
// GenerateTestData makes keys distinct by construction, so checking its own output
// proves nothing about uniqueness. To get evidence a developer must supply data
// they wrote — or read from a real source — and this is the shape it must arrive
// in: the same GeneratedDataset document the generator emits. One loader serves
// both, so no second format is invented and a developer can generate a starting
// point, edit it, and check it back.
//
// The loader does not decide whether the rows are the generator's: the dataset's
// own schemaVersion field carries that, and CheckRows reads it. A caller that
// pastes the generator's output back in therefore still gets the vacuity note.

// LoadRowSet reads a row set from a JSON document at path.
//
// The document must decode into a GeneratedDataset. Unknown fields are refused
// rather than ignored, because a loader that silently dropped a field would hide
// the mismatch between the document a developer has and the one this package
// reads — the very mismatch the check exists to surface.
func LoadRowSet(path string) (GeneratedDataset, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return GeneratedDataset{}, fmt.Errorf("read row set: %w", err)
	}
	return DecodeAnyRowSet(raw, path)
}

// DecodeAnyRowSet accepts either shape this package reads: the nested document it
// emits, or the flat row table a real source produces. name is used only to make
// the error message say which file failed.
//
// The nested shape is tried first because it is the one this package writes, so a
// round trip of its own output never depends on the flat reader. A document that
// fits neither shape is refused with both failures named, so a developer learns
// what the loader expected rather than only that it failed.
func DecodeAnyRowSet(raw []byte, name string) (GeneratedDataset, error) {
	if dataset, err := DecodeRowSet(raw); err == nil {
		return dataset, nil
	} else {
		// Keep the nested error to report if the flat reader also refuses.
		nestedErr := err
		flat, ok, flatErr := decodeFlatRowSets(raw)
		if flatErr != nil {
			return GeneratedDataset{}, fmt.Errorf(
				"decode row set %s: not the nested shape (%v) and not the flat shape (%v)",
				name, nestedErr, flatErr)
		}
		if ok {
			return flat, nil
		}
		return GeneratedDataset{}, fmt.Errorf(
			"decode row set %s: neither the nested shape (%v) nor a flat row table",
			name, nestedErr)
	}
}

// DecodeRowSetForModel is the loader a command uses when it has the model: it
// accepts either shape and additionally refuses a flat table whose keys are not
// Data elements the model declares.
//
// That last check is not pedantry. Any JSON object whose values happen to be arrays
// of objects fits the flat shape — {"dataElements": []} does — so a document from
// some other producer would otherwise be accepted as a row table with zero rows.
// Requiring the keys to be declared Data elements, and at least one row across the
// table, is what tells a row set for this model apart from an unrelated document.
func DecodeRowSetForModel(raw []byte, name string, model ThreeElementModel) (GeneratedDataset, error) {
	if dataset, err := DecodeRowSet(raw); err == nil {
		return dataset, nil
	} else {
		nestedErr := err
		flat, ok, flatErr := decodeFlatRowSets(raw)
		if flatErr != nil {
			return GeneratedDataset{}, fmt.Errorf(
				"decode row set %s: not the nested shape (%v) and not the flat shape (%v)",
				name, nestedErr, flatErr)
		}
		if !ok {
			return GeneratedDataset{}, fmt.Errorf(
				"decode row set %s: neither the nested shape (%v) nor a flat row table",
				name, nestedErr)
		}
		// Every key of the flat table must name a Data element the model declares.
		// The keys are read from the document directly, because the flat dataset's
		// rows do not preserve a key that had zero rows.
		data, _, _ := model.Index()
		declared := map[string]bool{}
		for id := range data {
			declared[id] = true
		}
		tableKeys, err := readFlatTableKeys(raw)
		if err != nil {
			return GeneratedDataset{}, fmt.Errorf("decode row set %s: %w", name, err)
		}
		if len(tableKeys) == 0 {
			return GeneratedDataset{}, fmt.Errorf(
				"decode row set %s: a flat row table must name at least one Data element", name)
		}
		for key := range tableKeys {
			if !declared[key] {
				return GeneratedDataset{}, fmt.Errorf(
					"decode row set %s: the flat table names %q, which is not a Data element this model declares",
					name, key)
			}
		}
		if len(flat.Rows) == 0 {
			return GeneratedDataset{}, fmt.Errorf(
				"decode row set %s: the flat table names declared Data elements but carries no row", name)
		}
		return flat, nil
	}
}

// DecodeRowSet decodes a row set from bytes.
//
// A document with no rows is valid: it settles nothing, and CheckRows says so
// rather than treating an empty file as an error. A document that is not a row
// set at all is refused.
func DecodeRowSet(raw []byte) (GeneratedDataset, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var dataset GeneratedDataset
	if err := decoder.Decode(&dataset); err != nil {
		return GeneratedDataset{}, err
	}
	// A row without a dataId cannot be matched to a declaration, so it is refused
	// here rather than silently skipped by the check.
	for i, row := range dataset.Rows {
		if row.DataID == "" {
			return GeneratedDataset{}, fmt.Errorf("row %d names no dataId", i)
		}
	}
	return dataset, nil
}

// DescribeRowSetSource says who produced a set, in one line, so a caller printing
// a report can state the provenance without reading the schema version itself.
func DescribeRowSetSource(dataset GeneratedDataset) string {
	if dataset.SchemaVersion == testDataSchemaVersion {
		return "the generator's own output (its uniqueness verdict is vacuous by construction)"
	}
	if dataset.SchemaVersion == "" {
		return "a row set that names no schema version, so its provenance is unknown to this package"
	}
	if dataset.SchemaVersion == flatRowSetSchemaVersion {
		return "a flat row table, so its key verdict is evidence about that data"
	}
	return "a row set with schema " + dataset.SchemaVersion
}

// DecodeRowSetFile reads either row set shape from path and checks its keys against
// the model. It is the entry a command uses, because a command always has the model.
func DecodeRowSetFile(path string, model ThreeElementModel) (GeneratedDataset, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return GeneratedDataset{}, fmt.Errorf("read row set: %w", err)
	}
	return DecodeRowSetForModel(raw, path, model)
}
