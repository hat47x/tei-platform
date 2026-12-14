package webcomposition

import (
	"context"
	"errors"
	"testing"
)

// CRS-01: the consumer's own row is readable.
// CRS-02: another owner's row is not.
// CRS-03: a row that records no owner is not readable either, and reads the
//
//	same as a not-owned row (no oracle for existence).
//
// CRS-04: a store failure is an execution error, never a denial.
// CRS-05: an incomplete principal or resource is refused before the lookup.
// CRS-06: an unwired mechanic refuses at construction time.
// CRS-07: the scope answer stays opaque; columns are not decided here.
func TestConsumerOwnsRowDecidesOnlyTheOwnRows(t *testing.T) {
	principal := ConsumerPrincipal{
		ProviderID:  "consumer-idp",
		Issuer:      "https://idp.example.invalid/consumers",
		Subject:     "consumer-31",
		PrincipalID: "principal-consumer-31",
	}
	cases := []struct {
		id       string
		name     string
		owner    string
		found    bool
		err      error
		resource string
		princ    ConsumerPrincipal
		wantOwn  bool
		wantErr  bool
	}{
		{id: "CRS-01", name: "自分の行", owner: principal.PrincipalID, found: true, resource: "order-77", princ: principal, wantOwn: true},
		{id: "CRS-02", name: "他人の行", owner: "principal-consumer-32", found: true, resource: "order-78", princ: principal, wantOwn: false},
		{id: "CRS-03", name: "所有者の記録が無い行", found: false, resource: "order-79", princ: principal, wantOwn: false},
		{id: "CRS-04", name: "保存先の障害は実行エラー", err: errors.New("store down"), resource: "order-80", princ: principal, wantErr: true},
		{id: "CRS-05", name: "principal が不完全", owner: principal.PrincipalID, found: true, resource: "order-77", princ: ConsumerPrincipal{ProviderID: "x"}, wantErr: true},
		{id: "CRS-05b", name: "resource が空", owner: principal.PrincipalID, found: true, resource: "", princ: principal, wantErr: true},
	}
	for _, tt := range cases {
		t.Run(tt.id+" "+tt.name, func(t *testing.T) {
			mechanic := ConsumerOwnsRow{OwnerOf: func(_ context.Context, _ string) (string, bool, error) {
				return tt.owner, tt.found, tt.err
			}}
			owns, err := mechanic.OwnsRow(context.Background(), tt.princ, tt.resource)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an execution error")
				}
				return
			}
			if err != nil {
				t.Fatalf("a decision must not surface as an execution error: %v", err)
			}
			if owns != tt.wantOwn {
				t.Fatalf("owns=%v want=%v", owns, tt.wantOwn)
			}
		})
	}
}

// CRS-06: an unwired mechanic refuses before any lookup.
func TestConsumerOwnsRowRefusesAnUnwiredMechanic(t *testing.T) {
	mechanic := ConsumerOwnsRow{}
	if _, err := mechanic.Decide(context.Background(), ConsumerPrincipal{PrincipalID: "p"}, "r"); !errors.Is(err, ErrNoOwnerLookup) {
		t.Fatalf("err=%v want ErrNoOwnerLookup", err)
	}
}

// CRS-07: the mechanic's scope answer is opaque to the route; the handler's
// Body decides what the consumer actually sees. This keeps #1656's Owner in
// charge of disclosure while this slice only fixes the row predicate.
func TestConsumerOwnsRowScopeStaysOpaque(t *testing.T) {
	principal := ConsumerPrincipal{PrincipalID: "principal-consumer-31"}
	mechanic := ConsumerOwnsRow{OwnerOf: func(_ context.Context, _ string) (string, bool, error) {
		return principal.PrincipalID, true, nil
	}}
	scope, err := mechanic.Decide(context.Background(), principal, "order-77")
	if err != nil {
		t.Fatal(err)
	}
	// The scope names the row and nothing else: no columns were decided, and
	// no grant was produced.
	if scope.Rows != "order-77" {
		t.Fatalf("rows=%v", scope.Rows)
	}
	if scope.Columns != nil {
		t.Fatalf("columns=%v: this mechanic does not decide columns", scope.Columns)
	}
}
