// Code generated part of the Go target standard library.
package stdpart

// PeriodRow is one row of a relation as a no-overlap rule reads it: the first
// and last day of its period, and the value the rule groups rows by.
type PeriodRow struct {
	Start RelationDateReading
	End   RelationDateReading
	Group RelationKeyReading
}

// OverlapTri is a three-valued answer: yes, no, or a date that was not read
// could still change it.
type OverlapTri int

const (
	OverlapTriNo OverlapTri = iota
	OverlapTriYes
	OverlapTriMaybe
)

// OverlapTriAnd is the three-valued AND the period comparison uses.
func OverlapTriAnd(a, b OverlapTri) OverlapTri {
	switch {
	case a == OverlapTriNo || b == OverlapTriNo:
		return OverlapTriNo
	case a == OverlapTriYes && b == OverlapTriYes:
		return OverlapTriYes
	default:
		return OverlapTriMaybe
	}
}
