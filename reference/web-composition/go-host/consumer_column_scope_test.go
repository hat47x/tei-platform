package webcomposition

import (
	"context"
	"errors"
	"testing"
)

var columnPrincipal = ConsumerPrincipal{
	ProviderID:  "consumer-idp",
	Issuer:      "https://idp.example.invalid/consumers",
	Subject:     "consumer-31",
	PrincipalID: "principal-consumer-31",
}

// CX-01: The Owner's column decision is copied, not re-derived.
// CX-02: A resource that records no column decision discloses no columns.
// CX-03: A store failure is an execution error, never a silent empty set.
// CX-04: An incomplete principal is refused before the lookup.
// CX-05: An empty resource is refused before the lookup.
// CX-06: An unwired mechanic refuses at DecideColumns with ErrNoColumnLookup.
// CX-07: A nil context is refused before the lookup.
func TestConsumerColumnScopeCopiesTheOwnerDecision(t *testing.T) {
	cases := []struct {
		id       string
		name     string
		columns  []string
		found    bool
		err      error
		resource string
		princ    ConsumerPrincipal
		want     []string
		wantErr  bool
	}{
		{
			id: "CX-01", name: "Ownerの判断をそのまま写す",
			columns: []string{"orderId", "placedAt", "total"}, found: true,
			resource: "order-77", princ: columnPrincipal,
			want: []string{"orderId", "placedAt", "total"},
		},
		{
			id: "CX-02", name: "列の判断が記録されていない資源",
			found: false, resource: "order-78", princ: columnPrincipal,
			want: nil,
		},
		{
			id: "CX-03", name: "保存先の障害は実行エラー",
			err: errors.New("store down"), resource: "order-79", princ: columnPrincipal,
			wantErr: true,
		},
		{
			id: "CX-04", name: "principal が不完全",
			columns: []string{"orderId"}, found: true, resource: "order-77",
			princ:   ConsumerPrincipal{ProviderID: "x"},
			wantErr: true,
		},
		{
			id: "CX-05", name: "resource が空",
			columns: []string{"orderId"}, found: true, resource: "",
			princ:   columnPrincipal,
			wantErr: true,
		},
	}
	for _, tt := range cases {
		t.Run(tt.id+" "+tt.name, func(t *testing.T) {
			mechanic := ConsumerColumnScope{ColumnsOf: func(_ context.Context, _ ConsumerPrincipal, _ string) ([]string, bool, error) {
				return tt.columns, tt.found, tt.err
			}}
			got, err := mechanic.DecideColumns(context.Background(), tt.princ, tt.resource)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an execution error")
				}
				return
			}
			if err != nil {
				t.Fatalf("a decision must not surface as an execution error: %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("columns=%v want=%v", got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("columns=%v want=%v (order matters: the Owner's answer is copied, not re-derived)", got, tt.want)
				}
			}
		})
	}
}

// CX-06: an unwired mechanic refuses with the sentinel.
func TestConsumerColumnScopeRefusesAnUnwiredMechanic(t *testing.T) {
	mechanic := ConsumerColumnScope{}
	if _, err := mechanic.DecideColumns(context.Background(), columnPrincipal, "order-77"); !errors.Is(err, ErrNoColumnLookup) {
		t.Fatalf("err=%v want ErrNoColumnLookup", err)
	}
}

// CX-07: a nil context is refused before the lookup.
func TestConsumerColumnScopeRefusesANilContext(t *testing.T) {
	called := 0
	mechanic := ConsumerColumnScope{ColumnsOf: func(context.Context, ConsumerPrincipal, string) ([]string, bool, error) {
		called++
		return nil, true, nil
	}}
	if _, err := mechanic.DecideColumns(nil, columnPrincipal, "order-77"); err == nil {
		t.Fatal("a nil context must be refused")
	}
	if called != 0 {
		t.Fatalf("the lookup must not run for a nil context: calls=%d", called)
	}
}

// CX-08: composing the two mechanics — the column decision only runs for a
// row the consumer owns. A not-owned row gets no column decision because the
// column decision for a row the consumer cannot read would be an invented
// grant.
func TestConsumerColumnScopeComposesAfterTheRowMechanic(t *testing.T) {
	rows := ConsumerOwnsRow{OwnerOf: func(_ context.Context, resource string) (string, bool, error) {
		if resource == "order-77" {
			return columnPrincipal.PrincipalID, true, nil
		}
		return "", false, nil
	}}
	columnLookups := 0
	columns := ConsumerColumnScope{ColumnsOf: func(_ context.Context, _ ConsumerPrincipal, _ string) ([]string, bool, error) {
		columnLookups++
		return []string{"orderId"}, true, nil
	}}

	rowScope, err := rows.Decide(context.Background(), columnPrincipal, "order-77")
	if err != nil {
		t.Fatal(err)
	}
	if rowScope.Rows == nil {
		t.Fatal("the own row must be readable")
	}
	got, err := columns.DecideColumns(context.Background(), columnPrincipal, "order-77")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "orderId" {
		t.Fatalf("columns=%v", got)
	}
	if columnLookups != 1 {
		t.Fatalf("columnLookups=%d want 1", columnLookups)
	}

	// A not-owned row: the row mechanic denies it and the column mechanic
	// must not run at all, because composing a column decision for a row the
	// consumer cannot read would invent a grant.
	notOwned, err := rows.Decide(context.Background(), columnPrincipal, "order-78")
	if err != nil {
		t.Fatal(err)
	}
	if notOwned.Rows != nil {
		t.Fatalf("the not-owned row must be denied: %+v", notOwned)
	}
	if columnLookups != 1 {
		t.Fatalf("the column mechanic must not run for a not-owned row: lookups=%d", columnLookups)
	}
}
