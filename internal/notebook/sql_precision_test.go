package notebook

import (
	"strings"
	"testing"
)

func TestSQLCellPrecisionBoundary(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  any
		typ  string
	}{
		{"positive unsafe integer", int64(9007199254740992), "BIGINT"},
		{"adjacent integer", int64(9007199254740993), "BIGINT"},
		{"negative unsafe integer", int64(-9007199254740993), "BIGINT"},
		{"numeric integer", "9007199254740993", "NUMERIC"},
		{"decimal rounded to one", "1.00000000000000001", "NUMERIC"},
		{"decimal bytes", []byte("0.123456789012345678901"), "DECIMAL"},
		{"underflow", "1e-324", "NUMERIC"},
		{"positive overflow", "1e309", "NUMERIC"},
		{"negative overflow bytes", []byte("-1e309"), "DECIMAL"},
		{"nonfinite", "NaN", "NUMERIC"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := checkedSQLCell(tc.raw, tc.typ); err == nil || !strings.Contains(err.Error(), "supported precision") {
				t.Fatalf("expected precision refusal, got %v", err)
			}
		})
	}
	for _, tc := range []struct {
		raw  any
		typ  string
		want Value
	}{
		{int64(9007199254740991), "BIGINT", Number(9007199254740991)},
		{int64(-9007199254740991), "BIGINT", Number(-9007199254740991)},
		{"10.5000", "NUMERIC", Number(10.5)},
		{"0.1", "NUMERIC", Number(0.1)},
		{"1e-3", "NUMERIC", Number(0.001)},
		{"9007199254740993", "TEXT", TextValue("9007199254740993")},
		{"007", "TEXT", TextValue("007")},
		{"1e309", "TEXT", TextValue("1e309")},
		{"not-a-number", "NUMERIC", TextValue("not-a-number")},
		{nil, "NUMERIC", Null()},
	} {
		got, err := checkedSQLCell(tc.raw, tc.typ)
		if err != nil || !got.Equal(tc.want) {
			t.Fatalf("input %v: got %v, error %v, want %v", tc.raw, got, err, tc.want)
		}
	}
}
