package validation

import (
	"strings"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
)

// ValidatePersistenceVersionColumns checks the one column a persistence mapping
// declares as the Data's business version. The store compares that column
// inside the same UPDATE that changes the row and writes the next value there;
// a declaration it cannot perform is an error, not a runtime surprise.
//
// This implementation supports the UPDCOUNTER shape: a required int64 column.
// An optional column could hold NULL, and the command boundary would need to
// distinguish "no version stated" from "version IS NULL"; that distinction is
// not part of the request contract yet, so the declaration is refused rather
// than silently treating NULL as zero.
func ValidatePersistenceVersionColumns(w ir.World) []Diagnostic {
	var out []Diagnostic
	attributes := map[core.CanonicalID]bool{}
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				attributes[attribute.ID] = true
			}
		}
	}
	for _, mapping := range w.Persistence {
		version := mapping.VersionAttribute
		if version == "" {
			continue
		}
		if !attributes[version] {
			out = append(out, errd(
				"UNKNOWN_PERSISTENCE_VERSION_ATTRIBUTE",
				"persistence mapping %s declares version attribute %s, which is not a semantic attribute",
				mapping.ID, version))
			continue
		}
		if !strings.HasPrefix(string(version), string(mapping.SemanticData)+".") {
			out = append(out, errd(
				"PERSISTENCE_VERSION_ATTRIBUTE_PARENT_MISMATCH",
				"persistence mapping %s declares version attribute %s, which does not belong to semantic data %s",
				mapping.ID, version, mapping.SemanticData))
			continue
		}
		column, mapped := columnForPersistenceAttribute(mapping, version)
		if !mapped {
			out = append(out, errd(
				"PERSISTENCE_VERSION_NOT_MAPPED",
				"persistence mapping %s declares version attribute %s, but that attribute has no column mapping",
				mapping.ID, version))
			continue
		}
		if column.Storage != persistence.StorageInt64 || column.Nullability != persistence.Required {
			out = append(out, errd(
				"PERSISTENCE_VERSION_UNSUPPORTED",
				"persistence mapping %s declares version column %s with storage %s and nullability %s; this store supports a required int64 counter and would not be able to compare and advance any other shape",
				mapping.ID, column.Column, column.Storage, column.Nullability))
		}
		for _, key := range mapping.PrimaryKey {
			if key == version {
				out = append(out, errd(
					"PERSISTENCE_VERSION_KEY_ATTRIBUTE",
					"persistence mapping %s uses version attribute %s as part of its primary key; advancing a version must not change the key that identifies the row",
					mapping.ID, version))
				break
			}
		}
		for _, namespace := range w.Semantics {
			for _, data := range namespace.Data {
				if data.ID != mapping.SemanticData {
					continue
				}
				for _, candidate := range data.CandidateKeys {
					for _, attribute := range candidate.Attributes {
						if attribute != version {
							continue
						}
						out = append(out, errd(
							"PERSISTENCE_VERSION_KEY_ATTRIBUTE",
							"persistence mapping %s uses version attribute %s as part of candidate key %s; advancing a version must not change the business key",
							mapping.ID, version, candidate.ID))
					}
				}
			}
		}
	}
	return out
}

func columnForPersistenceAttribute(mapping persistence.Mapping, attribute core.CanonicalID) (persistence.ColumnMapping, bool) {
	for _, column := range mapping.Columns {
		if column.Attribute == attribute {
			return column, true
		}
	}
	return persistence.ColumnMapping{}, false
}
