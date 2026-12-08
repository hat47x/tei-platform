package threeelement

// CRUDGapProjection is the read-only answer to "which declared function-to-data
// references have no CRUD cell covering them".
//
// It exists because the cells that exist are already listable (`crud`), while
// the cell that is missing is, by definition, not a row. Without this
// projection the only way to find a gap was to enumerate the references and the
// cells in Go code and compare them by hand.
//
// The projection deliberately separates what it establishes from what it does
// not: an empty Gaps list says every declared reference has a cell, and nothing
// about implementation, invocation or Owner acceptance.
type CRUDGapProjection struct {
	SchemaVersion    string `json:"schemaVersion"`
	ModelFingerprint string `json:"modelFingerprint"`
	// Gaps is never null: an absent array would encode "unknown" while an empty
	// one says the comparison ran and found nothing.
	Gaps []CRUDGap `json:"gaps"`
	// EmptyMeans is present only when Gaps is empty. A consumer that branches on
	// len(Gaps)==0 without reading it treats "no declared gap" as "the model is
	// complete".
	EmptyMeans string `json:"emptyMeans,omitempty"`
	// NotCovered names what this comparison does not judge. They are values, not
	// prose, so a consumer can list them.
	NotCovered []string `json:"notCovered"`
	// AuthorityLimits states what the projection does not establish.
	AuthorityLimits []string `json:"authorityLimits"`
}

// CRUDGapProjectionNotCovered returns the closed set of reasons a gap comparison
// does not judge, so a caller can compare the list rather than read a comment.
func CRUDGapProjectionNotCovered() []string {
	return []string{
		"create-update-delete-not-declared-by-the-reference",
		"whether-the-crud-is-implemented",
		"whether-the-function-is-actually-invoked",
	}
}

// CRUDGapProjectionAuthorityLimits returns the closed set of non-claims the
// projection publishes.
func CRUDGapProjectionAuthorityLimits() []string {
	return []string{
		"gaps-are-derived-from-declared-cross-references-only",
		"a-covered-cell-is-not-proof-of-implementation",
		"this-projection-does-not-assert-owner-acceptance",
	}
}
