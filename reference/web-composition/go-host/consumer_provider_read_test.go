package webcomposition

import (
	"context"
	"errors"
	"testing"
)

var readPrincipal = ConsumerPrincipal{
	ProviderID:  "consumer-idp",
	Issuer:      "https://idp.example.invalid/consumers",
	Subject:     "consumer-31",
	PrincipalID: "principal-consumer-31",
}

// PR-01: Providerの答えをそのまま写す（順序・形を変えない）。
// PR-02: 行機構が行を名指さなかった決定では、読まない。
// PR-03: 保存先の障害は実行エラー、 Providerに行が無いことは答えなし。
// PR-04: 未配線の機構は ErrNoProviderRead で拒否。
// PR-05: nil context は読む前に拒否。
// PR-06: 複数行の決定は単一行読みに渡せない。
func TestConsumerProviderReadRunsAfterTheRowDecision(t *testing.T) {
	cases := []struct {
		id      string
		name    string
		payload string
		found   bool
		err     error
		scope   ConsumerScope
		want    string
		wantErr bool
	}{
		{
			id: "PR-01", name: "Providerの答えをそのまま写す",
			payload: `{"orderId":"order-77","total":500}`, found: true,
			scope: ConsumerScope{Rows: "order-77"},
			want:  `{"orderId":"order-77","total":500}`,
		},
		{
			id: "PR-02", name: "行が名指されていない決定は読まない",
			payload: `{"orderId":"order-77"}`, found: true,
			scope:   ConsumerScope{Rows: nil},
			wantErr: true,
		},
		{
			id: "PR-03a", name: "保存先の障害は実行エラー",
			err:     errors.New("store down"),
			scope:   ConsumerScope{Rows: "order-77"},
			wantErr: true,
		},
		{
			id: "PR-03b", name: "Providerに行が無いことは答えなし",
			found: false,
			scope: ConsumerScope{Rows: "order-77"},
			want:  "",
		},
		{
			id: "PR-06", name: "複数行の決定は単一行読みに渡せない",
			payload: "x", found: true,
			scope:   ConsumerScope{Rows: []string{"order-77", "order-78"}},
			wantErr: true,
		},
	}
	for _, tt := range cases {
		t.Run(tt.id+" "+tt.name, func(t *testing.T) {
			calls := 0
			mechanic := ConsumerProviderRead{ReadRow: func(_ context.Context, resource string) ([]byte, bool, error) {
				calls++
				return []byte(tt.payload), tt.found, tt.err
			}}
			got, err := mechanic.ReadNamedRow(context.Background(), tt.scope)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an execution error")
				}
				return
			}
			if err != nil {
				t.Fatalf("a read must not surface as an execution error: %v", err)
			}
			if string(got) != tt.want {
				t.Fatalf("payload=%q want=%q", got, tt.want)
			}
			if calls != 1 {
				t.Fatalf("reads=%d want 1", calls)
			}
		})
	}
}

// PR-04: an unwired mechanic refuses with the sentinel.
func TestConsumerProviderReadRefusesAnUnwiredMechanic(t *testing.T) {
	mechanic := ConsumerProviderRead{}
	if _, err := mechanic.ReadNamedRow(context.Background(), ConsumerScope{Rows: "order-77"}); !errors.Is(err, ErrNoProviderRead) {
		t.Fatalf("err=%v want ErrNoProviderRead", err)
	}
}

// PR-05: a nil context is refused before the lookup.
func TestConsumerProviderReadRefusesANilContext(t *testing.T) {
	calls := 0
	mechanic := ConsumerProviderRead{ReadRow: func(context.Context, string) ([]byte, bool, error) {
		calls++
		return nil, true, nil
	}}
	if _, err := mechanic.ReadNamedRow(nil, ConsumerScope{Rows: "order-77"}); err == nil {
		t.Fatal("a nil context must be refused")
	}
	if calls != 0 {
		t.Fatalf("the read must not run for a nil context: calls=%d", calls)
	}
}

// PR-07: composing all three mechanics — the read runs for the row the
// mechanic named, and never for a denied row.
func TestConsumerProviderReadComposesAfterTheRowMechanic(t *testing.T) {
	rows := ConsumerOwnsRow{OwnerOf: func(_ context.Context, resource string) (string, bool, error) {
		if resource == "order-77" {
			return readPrincipal.PrincipalID, true, nil
		}
		return "", false, nil
	}}
	reads := 0
	provider := ConsumerProviderRead{ReadRow: func(_ context.Context, resource string) ([]byte, bool, error) {
		reads++
		return []byte(`{"orderId":"` + resource + `"}`), true, nil
	}}

	// The own row: decide, then read exactly the named row.
	rowScope, err := rows.Decide(context.Background(), readPrincipal, "order-77")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := provider.ReadNamedRow(context.Background(), rowScope)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != `{"orderId":"order-77"}` {
		t.Fatalf("payload=%q", payload)
	}
	if reads != 1 {
		t.Fatalf("reads=%d want 1", reads)
	}

	// A not-owned row: the row mechanic denies it and the read must not run
	// at all. Reading first and scoping later would hand the consumer's input
	// to the Provider as the read key.
	denied, err := rows.Decide(context.Background(), readPrincipal, "order-78")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.ReadNamedRow(context.Background(), denied); err == nil {
		t.Fatal("a denied row must not be readable through this composition")
	}
	if reads != 1 {
		t.Fatalf("the read must not run for a denied row: reads=%d", reads)
	}
}
