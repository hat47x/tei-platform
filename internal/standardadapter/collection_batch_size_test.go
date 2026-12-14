package standardadapter

import (
	"testing"
)

// fakeBatchDialect is a dialect that advertises a bind limit, so the batch
// arithmetic can be stated without a database.
type fakeBatchDialect struct {
	Dialect
	limit int
}

func (d fakeBatchDialect) CollectionBatchBindLimit() int { return d.limit }

// TestCollectionBatchSizeChunksAgainstTheStatementLimit fixes the arithmetic
// the batched DELETE/INSERT relies on (#1129): the limit applies to ONE
// statement, so the chunk size is (limit - fixed) / perRow. A provider that
// advertises no limit keeps the single-row path; a provider whose limit cannot
// hold even one row refuses instead of silently sending a statement the server
// would reject.
func TestCollectionBatchSizeChunksAgainstTheStatementLimit(t *testing.T) {
	cases := []struct {
		name    string
		dialect Dialect
		perRow  int
		fixed   int
		want    int
	}{
		{name: "postgres-shaped limit", dialect: fakeBatchDialect{limit: 65535}, perRow: 4, fixed: 2, want: 16383},
		{name: "delete binds the parent too", dialect: fakeBatchDialect{limit: 10}, perRow: 1, fixed: 1, want: 9},
		{name: "no advertised limit keeps one row", dialect: nil, perRow: 3, fixed: 1, want: 1},
	}
	for _, tc := range cases {
		got, err := collectionBatchSize(tc.dialect, tc.perRow, tc.fixed)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", tc.name, err)
		}
		if got != tc.want {
			t.Fatalf("%s: size=%d, want %d", tc.name, got, tc.want)
		}
	}

	// A row wider than the statement limit must be refused, not chunked to 0.
	if size, err := collectionBatchSize(fakeBatchDialect{limit: 3}, 4, 2); err == nil || size != 0 {
		t.Fatalf("a row wider than the limit was not refused: size=%d err=%v", size, err)
	}
}
