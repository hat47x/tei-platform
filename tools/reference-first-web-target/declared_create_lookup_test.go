//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/applicationview"
	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/referenceread"
	webcomposition "tei/reference/web-composition/go-host"
)

// The candidate read answers only an authorized person, only a lookup the page
// declares, by its complete key, and only the declared outputs; a read that
// failed is not reported as an empty answer (#1127).
func TestTheEntryPageLookupReadsOnlyWhatThePageDeclares(t *testing.T) {
	world := ir.World{Applications: []application.Application{{ID: "app", Patterns: []application.Pattern{{ID: "app.entry", Interaction: &application.Interaction{
		Items: []application.InteractionItem{{Attribute: "d.code", Lookup: &application.InteractionLookup{Pattern: "app.ref",
			Outputs: []application.InteractionLookupOutput{{SourceAttribute: "r.name", Item: "d.name"}}}}},
	}}}}}}
	view := applicationview.View{Pattern: "app.entry", Items: []applicationview.Item{{Attribute: "d.code", Input: "text"}, {Attribute: "d.name", Input: "text"}}}
	lookups := []pageLookup{{Pattern: "app.ref", Keys: []string{"d.code"}}}
	allowed, reads := true, 0
	var result referenceread.Result
	var readErr error
	handler := referenceReads{application: "app", environment: "env",
		allowed: func(context.Context, webcomposition.Principal) (bool, error) { return allowed, nil },
		read: func(core.CanonicalID, map[string]string) (referenceread.Result, error) {
			reads++
			return result, readErr
		},
	}
	ask := func(query string) (int, string) {
		w := httptest.NewRecorder()
		handler.serve(w, httptest.NewRequest(http.MethodGet, "/entry?"+query, nil), webcomposition.Principal{}, world, view, lookups)
		return w.Code, w.Body.String()
	}
	const good = "lookup=app.ref&d.code=C-1"

	allowed = false
	if code, _ := ask(good); code != http.StatusForbidden || reads != 0 {
		t.Fatalf("unauthorized: %d, %d reads", code, reads)
	}
	allowed = true
	for _, query := range []string{"lookup=app.other&d.code=C-1", "lookup=app.ref", "lookup=app.ref&d.code=", "lookup=app.ref&d.name=x", good + "&d.name=x"} {
		if code, _ := ask(query); code != http.StatusBadRequest || reads != 0 {
			t.Fatalf("%s: %d, %d reads", query, code, reads)
		}
	}

	result = referenceread.Result{RowCount: 1, Keys: []referenceread.Key{{MatchedInRow: true}},
		Rows: []map[string]any{{"r.name": "Ada", "r.secret": "hidden"}}}
	if code, body := ask(good); code != http.StatusOK || !strings.Contains(body, `"state":"row"`) || !strings.Contains(body, `"value":"Ada"`) || strings.Contains(body, "hidden") {
		t.Fatalf("row: %d %s", code, body)
	}
	result, readErr = referenceread.Result{}, driver.ContractQueryCardinalityError{}
	if _, body := ask(good); !strings.Contains(body, `"state":"no-row"`) {
		t.Fatalf("no row: %s", body)
	}
	readErr = errors.New("connect to secret-host failed")
	if _, body := ask(good); !strings.Contains(body, `"state":"not-loaded"`) || !strings.Contains(body, "未取得") || strings.Contains(body, "secret-host") {
		t.Fatalf("failed read: %s", body)
	}
}

func TestAReferenceItemNeedsAReferenceEnvironment(t *testing.T) {
	_, err := referenceReads{}.pageLookup(ir.World{}, applicationview.View{}, "app.ref")
	if err == nil || !strings.Contains(err.Error(), "referenceEnvironment") {
		t.Fatal(err)
	}
}
