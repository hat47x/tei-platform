package concern

import "testing"

func TestResolveRefusesAnOptionalTransactionBoundary(t *testing.T) {
	optional := contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, false, passingHandler())
	_, err := Resolve([]Contribution{optional})
	if err == nil {
		t.Fatal("Resolve() accepted an optional transaction boundary")
	}
	if got := failureCode(t, err); got != "CONCERN_TRANSACTION_OPTIONAL" {
		t.Fatalf("Resolve() code = %q, want CONCERN_TRANSACTION_OPTIONAL", got)
	}
}
