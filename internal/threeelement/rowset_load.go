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
	dataset, err := DecodeRowSet(raw)
	if err != nil {
		return GeneratedDataset{}, fmt.Errorf("decode row set %s: %w", path, err)
	}
	return dataset, nil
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
	return "a row set with schema " + dataset.SchemaVersion
}
