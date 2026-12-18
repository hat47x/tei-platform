package semantic

import "testing"

func TestFloat64TotalKeepsOrderAndCount(t *testing.T) {
	for _, tc := range []struct {
		name      string
		values    []float64
		sum, mean float64
		hasMean   bool
	}{
		{"empty", nil, 0, 0, false},
		{"measured zero", []float64{0}, 0, 0, true},
		{"ordinary", []float64{2, 4}, 6, 3, true},
		{"rounding in input order", []float64{1e16, 1, -1e16}, 0, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var total Float64Total
			for _, value := range tc.values {
				total.Add(value)
			}
			mean, ok := total.Mean()
			if total.Count() != len(tc.values) || total.Sum() != tc.sum || mean != tc.mean || ok != tc.hasMean {
				t.Fatalf("count=%d sum=%g mean=(%g, %t), want count=%d sum=%g mean=(%g, %t)", total.Count(), total.Sum(), mean, ok, len(tc.values), tc.sum, tc.mean, tc.hasMean)
			}
		})
	}
}
