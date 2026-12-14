package driver_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"tei/internal/application"
	"tei/internal/driver"
	"tei/internal/driver/queryresult"
	"tei/internal/query"
)

// An optional input the caller leaves out reaches the provider as SQL NULL: the
// Query's own SQL decides what an absent value means. A required input left out
// is refused before any provider is called.

func TestBrowseOptionalInputLeftOutBindsAsSQLNull(t *testing.T) {
	world := referenceWorld(t)
	world.Queries[0].Inputs = []query.Input{
		{Name: "from", Type: "std.datetime", Optional: true},
	}
	var gotParameters map[string]any
	called := 0
	executor := browseQueryExecutorFunc(func(
		_ context.Context, q query.EmbeddedSQL, _ application.DatabaseRequirement,
		parameters map[string]any,
	) (driver.BrowseQueryResult, error) {
		called++
		copied := map[string]any{}
		for name, value := range parameters {
			copied[name] = value
		}
		gotParameters = copied
		return driver.BrowseQueryResult{
			Raw: queryresult.RawResult{
				Columns: []string{"order_id", "customer_id", "ordered_at", "status", "total_amount"},
				Rows:    [][]any{},
			},
		}, nil
	})

	if _, err := driver.NewResolver(world).ExecuteBrowseQuery(
		context.Background(), "order_entry", "order_entry.recent_orders", executor, nil,
	); err != nil {
		t.Fatalf("a left-out optional input was refused: %v", err)
	}
	if called != 1 {
		t.Fatalf("the executor was called %d times", called)
	}
	value, present := gotParameters["from"]
	if !present {
		t.Fatalf("the left-out optional input is not bound at all; the provider would report a parameter with no value")
	}
	if value != nil {
		t.Fatalf("the left-out optional input is bound as %v, not as SQL NULL", value)
	}
}

func TestBrowseRequiredInputLeftOutIsRefused(t *testing.T) {
	world := referenceWorld(t)
	world.Queries[0].Inputs = []query.Input{
		{Name: "from", Type: "std.datetime"},
	}
	called := 0
	executor := browseQueryExecutorFunc(func(
		context.Context, query.EmbeddedSQL, application.DatabaseRequirement, map[string]any,
	) (driver.BrowseQueryResult, error) {
		called++
		return driver.BrowseQueryResult{}, nil
	})

	_, err := driver.NewResolver(world).ExecuteBrowseQuery(
		context.Background(), "order_entry", "order_entry.recent_orders", executor, nil,
	)
	if err == nil || !strings.Contains(err.Error(), "requires input from") {
		t.Fatalf("want refusal naming the left-out input, got %v", err)
	}
	if called != 0 {
		t.Fatalf("the executor was called %d times after the refusal", called)
	}
}

func TestBrowseOptionalInputSuppliedIsCheckedLikeARequiredOne(t *testing.T) {
	world := referenceWorld(t)
	world.Queries[0].Inputs = []query.Input{
		{Name: "from", Type: "std.datetime", Optional: true},
	}
	called := 0
	executor := browseQueryExecutorFunc(func(
		context.Context, query.EmbeddedSQL, application.DatabaseRequirement, map[string]any,
	) (driver.BrowseQueryResult, error) {
		called++
		return driver.BrowseQueryResult{}, nil
	})

	// A supplied value keeps its runtime representation: a string is refused
	// exactly as it is for a required input.
	_, err := driver.NewResolver(world).ExecuteBrowseQuery(
		context.Background(), "order_entry", "order_entry.recent_orders", executor,
		map[string]any{"from": "2026-11-07T10:05:00Z"},
	)
	if err == nil || !strings.Contains(err.Error(), "requires std.datetime") {
		t.Fatalf("a supplied optional value skipped its type check: %v", err)
	}
	if called != 0 {
		t.Fatalf("the executor was called %d times after the refusal", called)
	}

	// A supplied time value is passed through unchanged, and the caller's own
	// zone is preserved.
	from := time.Date(2026, 11, 7, 19, 5, 0, 0, time.FixedZone("JST", 9*3600))
	executor = browseQueryExecutorFunc(func(
		_ context.Context, _ query.EmbeddedSQL, _ application.DatabaseRequirement,
		got map[string]any,
	) (driver.BrowseQueryResult, error) {
		called++
		if v, ok := got["from"].(time.Time); !ok || !v.Equal(from) {
			t.Fatalf("the supplied time value was changed: %#v", got["from"])
		}
		return driver.BrowseQueryResult{
			Raw: queryresult.RawResult{
				Columns: []string{"order_id", "customer_id", "ordered_at", "status", "total_amount"},
				Rows:    [][]any{},
			},
		}, nil
	})
	if _, err := driver.NewResolver(world).ExecuteBrowseQuery(
		context.Background(), "order_entry", "order_entry.recent_orders", executor,
		map[string]any{"from": from},
	); err != nil {
		t.Fatalf("a supplied optional time value was refused: %v", err)
	}
	if called == 0 {
		t.Fatal("the executor was never called")
	}
}

// The optional flag is on the declaration, so an undeclared input stays
// refused whether or not other inputs are optional.
func TestBrowseOptionalInputDoesNotAdmitUndeclaredInputs(t *testing.T) {
	world := referenceWorld(t)
	world.Queries[0].Inputs = []query.Input{
		{Name: "from", Type: "std.datetime", Optional: true},
	}
	executor := browseQueryExecutorFunc(func(
		context.Context, query.EmbeddedSQL, application.DatabaseRequirement, map[string]any,
	) (driver.BrowseQueryResult, error) {
		return driver.BrowseQueryResult{}, nil
	})

	_, err := driver.NewResolver(world).ExecuteBrowseQuery(
		context.Background(), "order_entry", "order_entry.recent_orders", executor,
		map[string]any{"from": time.Now(), "status": "draft"},
	)
	if err == nil || !strings.Contains(err.Error(), "undeclared input status") {
		t.Fatalf("an optional input admitted an undeclared input: %v", err)
	}
}
