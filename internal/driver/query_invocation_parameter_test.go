package driver_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/queryresult"
	"tei/internal/ir"
	"tei/internal/query"
)

func TestBrowseQueryRejectsBadInputsBeforeAnyExecutorCall(t *testing.T) {
	from := time.Date(2026, 11, 7, 10, 5, 0, 0, time.UTC)
	var nilTime *time.Time
	cases := []struct {
		name    string
		params  map[string]any
		wantErr string
	}{
		{"required from missing", nil, "requires input from"},
		{"text timestamp is not typed", map[string]any{"from": "2026-11-07T10:05:00Z"}, "requires std.datetime"},
		{"integer timestamp is not typed", map[string]any{"from": int64(42)}, "requires std.datetime"},
		{"explicit null is not missing", map[string]any{"from": nil}, "NULL"},
		{"typed nil pointer is not time.Time", map[string]any{"from": nilTime}, "requires std.datetime"},
		{"extra status cannot pass through", map[string]any{"from": from, "status": "accepted"}, "undeclared input status"},
		{"other query name is not from", map[string]any{"after": from}, "undeclared input after"},
		{"deterministic unknown input error", map[string]any{"zeta": 1, "alpha": 1, "from": from}, "undeclared input alpha"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			executor := browseQueryExecutorFunc(func(context.Context, query.EmbeddedSQL, application.DatabaseRequirement, map[string]any) (driver.BrowseQueryResult, error) {
				calls++
				return driver.BrowseQueryResult{}, nil
			})
			_, err := driver.NewResolver(referenceWorld(t)).ExecuteBrowseQuery(
				context.Background(), "order_entry", "order_entry.recent_orders", executor, tc.params,
			)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want refusal %q, got %v", tc.wantErr, err)
			}
			if calls != 0 {
				t.Fatalf("executor was called %d times after refused input", calls)
			}
			if strings.Contains(err.Error(), "2026-11-07T10:05:00Z") {
				t.Fatalf("a parameter value was included in the diagnostic: %s", err)
			}
		})
	}
}

func TestBrowseQueryPassesOnlyTheDeclaredDatetimeUnchanged(t *testing.T) {
	from := time.Date(2026, 11, 7, 19, 5, 0, 123000000, time.FixedZone("JST", 9*3600))
	calls := 0
	executor := browseQueryExecutorFunc(func(_ context.Context, q query.EmbeddedSQL, _ application.DatabaseRequirement, got map[string]any) (driver.BrowseQueryResult, error) {
		calls++
		if len(q.Inputs) != 1 || q.Inputs[0].Name != "from" || q.Inputs[0].Type != "std.datetime" {
			t.Fatalf("declared Query input changed: %+v", q.Inputs)
		}
		v, ok := got["from"].(time.Time)
		if len(got) != 1 || !ok || !v.Equal(from) || v.Location() != from.Location() {
			t.Fatalf("runtime timestamp was coerced: %+v", got)
		}
		return driver.BrowseQueryResult{
			Raw: queryresult.RawResult{
				Columns: []string{"order_id", "customer_id", "ordered_at", "status", "total_amount"},
				Rows:    [][]any{},
			},
		}, nil
	})
	_, err := driver.NewResolver(referenceWorld(t)).ExecuteBrowseQuery(
		context.Background(), "order_entry", "order_entry.recent_orders", executor, map[string]any{"from": from},
	)
	if err != nil || calls != 1 {
		t.Fatalf("declared input failed to reach executor exactly once: err=%v calls=%d", err, calls)
	}
}

func TestBrowseQueryRefusesDuplicateAndUnqualifiedInputDeclarations(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*query.EmbeddedSQL)
		wantErr string
	}{
		{"duplicate declaration", func(q *query.EmbeddedSQL) {
			q.Inputs = append(q.Inputs, query.Input{Name: "from", Type: "std.datetime"})
		}, "more than once"},
		{"undeclared runtime type contract", func(q *query.EmbeddedSQL) {
			q.Inputs[0].Type = "std.money"
		}, "unsupported runtime binding"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := referenceWorld(t)
			changed := false
			for i := range w.Queries {
				if w.Queries[i].ID == "order_entry.recent_orders" {
					tc.mutate(&w.Queries[i])
					changed = true
				}
			}
			if !changed {
				t.Fatal("test fixture Query not found")
			}
			calls := 0
			executor := browseQueryExecutorFunc(func(context.Context, query.EmbeddedSQL, application.DatabaseRequirement, map[string]any) (driver.BrowseQueryResult, error) {
				calls++
				return driver.BrowseQueryResult{}, nil
			})
			_, err := driver.NewResolver(w).ExecuteBrowseQuery(
				context.Background(), "order_entry", "order_entry.recent_orders", executor,
				map[string]any{"from": time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)},
			)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || calls != 0 {
				t.Fatalf("expected %q before executor; got err=%v calls=%d", tc.wantErr, err, calls)
			}
		})
	}
}

// An old synthetic Query can still be replayed in the generic reference
// executor to verify historical behavior. This must never be counted as a
// qualified typed Product Read; the Environment path refuses the same input.
func TestBrowseQueryHistoricalNoInputsIsNotTypedQualification(t *testing.T) {
	w := referenceWorld(t)
	for i := range w.Queries {
		if w.Queries[i].ID == "order_entry.recent_orders" {
			w.Queries[i].Inputs = nil
		}
	}
	calls := 0
	executor := browseQueryExecutorFunc(func(_ context.Context, q query.EmbeddedSQL, _ application.DatabaseRequirement, _ map[string]any) (driver.BrowseQueryResult, error) {
		calls++
		if len(q.Inputs) != 0 {
			t.Fatalf("historical fixture unexpectedly gained typed input: %+v", q.Inputs)
		}
		return driver.BrowseQueryResult{
			Raw: queryresult.RawResult{
				Columns: []string{"order_id", "customer_id", "ordered_at", "status", "total_amount"},
				Rows:    [][]any{},
			},
		}, nil
	})
	out, err := driver.NewResolver(w).ExecuteBrowseQuery(context.Background(), "order_entry", "order_entry.recent_orders", executor,
		map[string]any{"from": time.Date(2026, 11, 7, 10, 5, 0, 0, time.UTC)})
	if err != nil || calls != 1 || out.Resolution.Query == nil || len(out.Resolution.Query.Inputs) != 0 {
		t.Fatalf("legacy fixture should replay without claiming typed input: err=%v calls=%d", err, calls)
	}
}

// A declared std.date input enters the common Browse path as time.Time, the
// same typed representation std.datetime uses. The day is not coerced from a
// string at the provider boundary: a string is not a declared runtime value.
func TestBrowseQueryPassesOnlyTheDeclaredDateUnchanged(t *testing.T) {
	day := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	calls := 0
	executor := browseQueryExecutorFunc(func(_ context.Context, q query.EmbeddedSQL, _ application.DatabaseRequirement, got map[string]any) (driver.BrowseQueryResult, error) {
		calls++
		if len(q.Inputs) != 1 || q.Inputs[0].Name != "from" || q.Inputs[0].Type != "std.date" {
			t.Fatalf("declared Query input changed: %+v", q.Inputs)
		}
		v, ok := got["from"].(time.Time)
		if len(got) != 1 || !ok || !v.Equal(day) || v.Location() != day.Location() {
			t.Fatalf("runtime day was coerced: %+v", got)
		}
		return driver.BrowseQueryResult{
			Raw: queryresult.RawResult{
				Columns: []string{"order_id", "customer_id", "ordered_at", "status", "total_amount"},
				Rows:    [][]any{},
			},
		}, nil
	})
	_, err := driver.NewResolver(browseDateWorld(t)).ExecuteBrowseQuery(
		context.Background(), "order_entry", "order_entry.recent_orders", executor, map[string]any{"from": day},
	)
	if err != nil || calls != 1 {
		t.Fatalf("declared day failed to reach executor exactly once: err=%v calls=%d", err, calls)
	}
}

// A date input is still typed: text and a typed nil pointer are refused before
// any executor call, and the diagnostic does not carry the parameter value.
func TestBrowseQueryRefusesUntypedDateInputs(t *testing.T) {
	var nilDay *time.Time
	for _, tc := range []struct {
		name  string
		value any
	}{
		{name: "text", value: "2026-04-01"},
		{name: "typed nil", value: nilDay},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			executor := browseQueryExecutorFunc(func(context.Context, query.EmbeddedSQL, application.DatabaseRequirement, map[string]any) (driver.BrowseQueryResult, error) {
				calls++
				return driver.BrowseQueryResult{}, nil
			})
			_, err := driver.NewResolver(browseDateWorld(t)).ExecuteBrowseQuery(
				context.Background(), "order_entry", "order_entry.recent_orders", executor, map[string]any{"from": tc.value},
			)
			if err == nil || !strings.Contains(err.Error(), "requires std.date") || calls != 0 {
				t.Fatalf("untyped day reached executor or lacked its refusal: err=%v calls=%d", err, calls)
			}
			if strings.Contains(err.Error(), "2026-04-01") {
				t.Fatalf("a parameter value was included in the diagnostic: %s", err)
			}
		})
	}
}

func browseDateWorld(t *testing.T) ir.World {
	t.Helper()
	w := referenceWorld(t)
	for i := range w.Queries {
		if w.Queries[i].ID == "order_entry.recent_orders" {
			w.Queries[i].Inputs = []query.Input{{Name: "from", Type: "std.date"}}
		}
	}
	return w
}

// A std.decimal input crosses the boundary as its decimal text and reaches the
// executor unchanged. A float, an exponent or a grouped number is refused
// before the executor runs, so the database never reads a number other than
// the one given.
func TestBrowseQueryBindsADecimalAsItsText(t *testing.T) {
	declareDecimal := func(t *testing.T) ir.World {
		w := referenceWorld(t)
		for i := range w.Queries {
			if w.Queries[i].ID == "order_entry.recent_orders" {
				w.Queries[i].Inputs = []query.Input{{Name: "from", Type: "std.decimal"}}
				return w
			}
		}
		t.Fatal("test fixture Query not found")
		return w
	}
	for _, accepted := range []string{"50", "0", "-12.5", "0.1"} {
		var got any
		executor := browseQueryExecutorFunc(func(_ context.Context, _ query.EmbeddedSQL, _ application.DatabaseRequirement, params map[string]any) (driver.BrowseQueryResult, error) {
			got = params["from"]
			return driver.BrowseQueryResult{Raw: queryresult.RawResult{
				Columns: []string{"order_id", "customer_id", "ordered_at", "status", "total_amount"},
			}}, nil
		})
		if _, err := driver.NewResolver(declareDecimal(t)).ExecuteBrowseQuery(
			context.Background(), "order_entry", "order_entry.recent_orders", executor, map[string]any{"from": accepted},
		); err != nil {
			t.Fatalf("%q was refused: %v", accepted, err)
		}
		if got != accepted {
			t.Fatalf("%q reached the executor as %#v", accepted, got)
		}
	}
	for _, refused := range []any{0.1, int64(50), "1e3", "1,000", " 50", "50.", ".5", ""} {
		calls := 0
		executor := browseQueryExecutorFunc(func(context.Context, query.EmbeddedSQL, application.DatabaseRequirement, map[string]any) (driver.BrowseQueryResult, error) {
			calls++
			return driver.BrowseQueryResult{}, nil
		})
		_, err := driver.NewResolver(declareDecimal(t)).ExecuteBrowseQuery(
			context.Background(), "order_entry", "order_entry.recent_orders", executor, map[string]any{"from": refused},
		)
		if err == nil || !strings.Contains(err.Error(), "decimal text") || calls != 0 {
			t.Fatalf("%#v: err=%v calls=%d", refused, err, calls)
		}
	}
}

// A whole-number input reaches the executor as the int64 the CLI parsed from
// -input. Every other representation is refused before the executor runs:
// numeric text, a float, and other Go integer kinds are not converted.
func TestBrowseQueryBindsAnIntegerAsInt64(t *testing.T) {
	declareInteger := func(t *testing.T) ir.World {
		w := referenceWorld(t)
		for i := range w.Queries {
			if w.Queries[i].ID == "order_entry.recent_orders" {
				w.Queries[i].Inputs = []query.Input{{Name: "from", Type: "std.integer"}}
				return w
			}
		}
		t.Fatal("test fixture Query not found")
		return w
	}
	for _, accepted := range []int64{50, 0, -12} {
		var got any
		executor := browseQueryExecutorFunc(func(_ context.Context, _ query.EmbeddedSQL, _ application.DatabaseRequirement, params map[string]any) (driver.BrowseQueryResult, error) {
			got = params["from"]
			return driver.BrowseQueryResult{Raw: queryresult.RawResult{
				Columns: []string{"order_id", "customer_id", "ordered_at", "status", "total_amount"},
			}}, nil
		})
		if _, err := driver.NewResolver(declareInteger(t)).ExecuteBrowseQuery(
			context.Background(), "order_entry", "order_entry.recent_orders", executor, map[string]any{"from": accepted},
		); err != nil {
			t.Fatalf("%d was refused: %v", accepted, err)
		}
		if got != accepted {
			t.Fatalf("%d reached the executor as %#v", accepted, got)
		}
	}
	for _, refused := range []any{"50", 50.0, 50, int32(50), uint64(50)} {
		calls := 0
		executor := browseQueryExecutorFunc(func(context.Context, query.EmbeddedSQL, application.DatabaseRequirement, map[string]any) (driver.BrowseQueryResult, error) {
			calls++
			return driver.BrowseQueryResult{}, nil
		})
		_, err := driver.NewResolver(declareInteger(t)).ExecuteBrowseQuery(
			context.Background(), "order_entry", "order_entry.recent_orders", executor, map[string]any{"from": refused},
		)
		if err == nil || !strings.Contains(err.Error(), "(int64)") || calls != 0 {
			t.Fatalf("%#v: err=%v calls=%d", refused, err, calls)
		}
	}
}

func TestBrowseQueryPreservesTheSpellingOfADeclaredCode(t *testing.T) {
	for _, typ := range []core.CanonicalID{"std.code", "std.text"} {
		t.Run(string(typ), func(t *testing.T) { checkDeclaredTextIsPreserved(t, typ) })
	}
}

func checkDeclaredTextIsPreserved(t *testing.T, typ core.CanonicalID) {
	w := referenceWorld(t)
	declared := false
	for i := range w.Queries {
		if w.Queries[i].ID == "order_entry.recent_orders" {
			w.Queries[i].Inputs = []query.Input{{Name: "from", Type: typ}}
			declared = true
			break
		}
	}
	if !declared {
		t.Fatal("test fixture Query not found")
	}
	for _, value := range []any{"0012345", "12345", "X-12", int64(12345)} {
		var calls int
		executor := browseQueryExecutorFunc(func(_ context.Context, _ query.EmbeddedSQL, _ application.DatabaseRequirement, values map[string]any) (driver.BrowseQueryResult, error) {
			calls++
			if got := values["from"]; got != value {
				t.Fatalf("original code %q reached the executor as %#v", value, got)
			}
			return driver.BrowseQueryResult{Raw: queryresult.RawResult{
				Columns: []string{"order_id", "customer_id", "ordered_at", "status", "total_amount"},
			}}, nil
		})
		_, err := driver.NewResolver(w).ExecuteBrowseQuery(context.Background(), "order_entry", "order_entry.recent_orders", executor, map[string]any{"from": value})
		if _, code := value.(string); code {
			if err != nil || calls != 1 {
				t.Fatalf("text %q: err=%v calls=%d; want one call", value, err, calls)
			}
		} else if err == nil || calls != 0 {
			t.Fatalf("integer input: err=%v calls=%d; want refusal before execution", err, calls)
		}
	}
}
