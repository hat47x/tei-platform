package semantic

// Float64Total accumulates already-admitted binary floating-point values in
// input order. Callers own type, absence, coverage and finite-value policy.
// It does not implement the product's exact-decimal arithmetic.
// The zero value is an empty accumulator.
type Float64Total struct {
	sum   float64
	count int
}

func (t *Float64Total) Add(value float64) {
	t.sum += value
	t.count++
}

func (t Float64Total) Count() int   { return t.count }
func (t Float64Total) Sum() float64 { return t.sum }

// Mean returns false when there are no admitted values.
func (t Float64Total) Mean() (float64, bool) {
	if t.count == 0 {
		return 0, false
	}
	return t.sum / float64(t.count), true
}
