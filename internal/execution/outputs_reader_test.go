package execution_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/execution"
)

// mappedReader builds a reader over the given semantic→table bindings. The
// counter records the table it was asked for, so a test can check that the
// semantic data was actually resolved rather than passed through.
func mappedReader(counter *countingReader, bindings ...[2]string) execution.MappedRowReader {
	mappings := make([]persistence.Mapping, 0, len(bindings))
	for _, binding := range bindings {
		mappings = append(mappings, persistence.Mapping{
			ID:           core.CanonicalID("persist." + binding[0]),
			SemanticData: core.CanonicalID(binding[0]),
			Table:        binding[1],
		})
	}
	return execution.MappedRowReader{Mappings: mappings, Count: counter.Count}
}

// countingReader is a TableRowCounter that answers a fixed count and records the
// tables it was asked about.
type countingReader struct {
	rows   int
	err    error
	tables []string
}

func (c *countingReader) Count(_ context.Context, table string) (int, error) {
	c.tables = append(c.tables, table)
	if c.err != nil {
		return 0, c.err
	}
	return c.rows, nil
}

// TestMappedRowReaderResolvesTheDeclaredTable is the core case: a declared
// output whose semantic data is persisted is counted at that table.
func TestMappedRowReaderResolvesTheDeclaredTable(t *testing.T) {
	counter := &countingReader{rows: 12}
	reader := mappedReader(counter, [2]string{"sales.order", "public.orders"})
	rows, err := reader.ReadRows(context.Background(), "sales.order")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if rows != 12 {
		t.Fatalf("rows=%d, want 12", rows)
	}
	if len(counter.tables) != 1 || counter.tables[0] != "public.orders" {
		t.Fatalf("the counter was asked for %v; the mapped table is public.orders", counter.tables)
	}
}

// TestMappedRowReaderRefusesAnUnmappedOutput is the failure that must not read as
// zero: a data with no persistence mapping has no table, so it has no count.
func TestMappedRowReaderRefusesAnUnmappedOutput(t *testing.T) {
	counter := &countingReader{rows: 3}
	reader := mappedReader(counter, [2]string{"sales.order", "public.orders"})
	_, err := reader.ReadRows(context.Background(), "sales.order_line")
	if err == nil {
		t.Fatal("an unmapped output was counted")
	}
	if !strings.Contains(err.Error(), "no persistence mapping") {
		t.Fatalf("the refusal does not say the mapping is missing: %v", err)
	}
	if len(counter.tables) != 0 {
		t.Fatalf("the counter ran for an unmapped output: %v", counter.tables)
	}
}

// TestMappedRowReaderRefusesTwoTables is the pair case: two tables for one data
// would give two counts, and picking one would be an ordering accident.
func TestMappedRowReaderRefusesTwoTables(t *testing.T) {
	counter := &countingReader{rows: 1}
	reader := mappedReader(counter,
		[2]string{"sales.order", "public.orders"},
		[2]string{"sales.order", "archive.orders"},
	)
	_, err := reader.ReadRows(context.Background(), "sales.order")
	if err == nil {
		t.Fatal("an output mapped to two tables was counted")
	}
	for _, table := range []string{"public.orders", "archive.orders"} {
		if !strings.Contains(err.Error(), table) {
			t.Fatalf("the refusal does not name %q: %v", table, err)
		}
	}
	if len(counter.tables) != 0 {
		t.Fatalf("the counter ran for an ambiguous output: %v", counter.tables)
	}
}

// TestMappedRowReaderWithoutACounterFails keeps a missing counter a failure, not
// a zero-row report.
func TestMappedRowReaderWithoutACounterFails(t *testing.T) {
	reader := execution.MappedRowReader{Mappings: []persistence.Mapping{
		{ID: "persist.order", SemanticData: "sales.order", Table: "public.orders"},
	}}
	if _, err := reader.ReadRows(context.Background(), "sales.order"); err == nil {
		t.Fatal("a missing counter was read as zero rows")
	}
}

// TestMappedRowReaderReportsACountFailure keeps a database error a failure.
func TestMappedRowReaderReportsACountFailure(t *testing.T) {
	counter := &countingReader{err: context.DeadlineExceeded}
	reader := mappedReader(counter, [2]string{"sales.order", "public.orders"})
	_, err := reader.ReadRows(context.Background(), "sales.order")
	if err == nil {
		t.Fatal("a failed count was reported as success")
	}
	if !strings.Contains(err.Error(), "public.orders") {
		t.Fatalf("the error does not name the table: %v", err)
	}
}

// TestMappedRowReaderFeedsProjectOutputs shows the two halves meeting: the
// reader fills in the row counts the output projection renders.
func TestMappedRowReaderFeedsProjectOutputs(t *testing.T) {
	plan := boundPlan()
	plan.Outputs = []core.CanonicalID{"sales.order", "sales.order_line"}
	counter := &countingReader{rows: 4}
	reader := mappedReader(counter,
		[2]string{"sales.order", "public.orders"},
		[2]string{"sales.order_line", "public.order_lines"},
	)
	results := execution.ProjectOutputs(context.Background(), plan, reader)
	if len(results) != 2 {
		t.Fatalf("results=%+v", results)
	}
	for _, result := range results {
		if result.Err != "" || result.Rows != 4 {
			t.Fatalf("%s: rows=%d err=%q", result.Data, result.Rows, result.Err)
		}
	}
	if len(counter.tables) != 2 || counter.tables[0] != "public.orders" || counter.tables[1] != "public.order_lines" {
		t.Fatalf("counted tables=%v", counter.tables)
	}
}

// TestMappedRowReaderRecordsAPartialFailure lets one unreadable output be
// reported without hiding the other, which is what ProjectOutputs promises.
func TestMappedRowReaderRecordsAPartialFailure(t *testing.T) {
	plan := boundPlan()
	plan.Outputs = []core.CanonicalID{"sales.order", "sales.unknown"}
	counter := &countingReader{rows: 2}
	reader := mappedReader(counter, [2]string{"sales.order", "public.orders"})
	results := execution.ProjectOutputs(context.Background(), plan, reader)
	if len(results) != 2 {
		t.Fatalf("results=%+v", results)
	}
	if results[0].Err != "" || results[0].Rows != 2 {
		t.Fatalf("the mapped output is %+v", results[0])
	}
	if results[1].Err == "" {
		t.Fatal("the unmapped output was reported as read")
	}
}
