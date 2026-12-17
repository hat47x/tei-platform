package remotesupply

import (
	"errors"
	"testing"
)

func intPtr(value int) *int { return &value }

// Independent expected values, decided by hand from the buyer's own numbers:
// demand 9, stock 3, receipt 2 leaves 4; receipt 1 leaves 5; an explicit zero
// receipt leaves 6. A receipt that was not fetched leaves the shortage
// undecidable — never zero.
func TestShortageMatchesTheIndependentExpectedTable(t *testing.T) {
	cases := []struct {
		name          string
		demand, stock *int
		receipt       *int
		want          int
		wantErr       error
	}{
		{"demand 9 stock 3 receipt 2 leaves 4", intPtr(9), intPtr(3), intPtr(2), 4, nil},
		{"receipt 1 leaves 5", intPtr(9), intPtr(3), intPtr(1), 5, nil},
		{"explicit zero receipt leaves 6", intPtr(9), intPtr(3), intPtr(0), 6, nil},
		{"coverage above demand clamps at zero", intPtr(9), intPtr(9), intPtr(2), 0, nil},
		{"unfetched receipt is undecidable", intPtr(9), intPtr(3), nil, 0, ErrShortageUndecidable},
		{"unfetched stock is undecidable", intPtr(9), nil, intPtr(2), 0, ErrShortageUndecidable},
		{"unfetched demand is undecidable", nil, intPtr(3), intPtr(2), 0, ErrShortageUndecidable},
		{"negative receipt is a caller bug", intPtr(9), intPtr(3), intPtr(-1), 0, ErrShortageNegativeInput},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := Shortage(ShortageInput{
				Demand: testCase.demand, Stock: testCase.stock, Receipt: testCase.receipt,
			})
			if testCase.wantErr != nil {
				if !errors.Is(err, testCase.wantErr) {
					t.Fatalf("error = %v, want %v", err, testCase.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Shortage: %v", err)
			}
			if got != testCase.want {
				t.Fatalf("shortage = %d, want %d", got, testCase.want)
			}
		})
	}
}

func TestOrderRemainderMatchesTheIndependentExpectedTable(t *testing.T) {
	cases := []struct {
		name     string
		shortage *int
		quoted   *int
		want     int
		wantErr  error
	}{
		{"shortage 4 quoted 2 leaves 2", intPtr(4), intPtr(2), 2, nil},
		{"full quotation leaves nothing to order", intPtr(4), intPtr(4), 0, nil},
		{"quotation beyond the shortage is refused", intPtr(4), intPtr(5), 0, ErrQuotationExceedsShortage},
		{"unfetched quotation is undecidable", intPtr(4), nil, 0, ErrShortageUndecidable},
		{"unfetched shortage is undecidable", nil, intPtr(2), 0, ErrShortageUndecidable},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := OrderRemainder(testCase.shortage, testCase.quoted)
			if testCase.wantErr != nil {
				if !errors.Is(err, testCase.wantErr) {
					t.Fatalf("error = %v, want %v", err, testCase.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("OrderRemainder: %v", err)
			}
			if got != testCase.want {
				t.Fatalf("remainder = %d, want %d", got, testCase.want)
			}
		})
	}
}
