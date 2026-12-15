package notebook

import (
	"math"
	"path/filepath"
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
		{"float64 NaN", math.NaN(), "FLOAT8"},
		{"float64 positive infinity", math.Inf(1), "DOUBLE PRECISION"},
		{"float64 negative infinity", math.Inf(-1), "REAL"},
		{"float32 NaN", float32(math.NaN()), "FLOAT4"},
		{"float32 positive infinity", float32(math.Inf(1)), "REAL"},
		{"float32 negative infinity", float32(math.Inf(-1)), "REAL"},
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
		{float64(0.1), "FLOAT8", Number(0.1)},
		{float32(0.5), "FLOAT4", Number(0.5)},
		{"NaN", "TEXT", TextValue("NaN")},
		{"Infinity", "TEXT", TextValue("Infinity")},
	} {
		got, err := checkedSQLCell(tc.raw, tc.typ)
		if err != nil || !got.Equal(tc.want) {
			t.Fatalf("input %v: got %v, error %v, want %v", tc.raw, got, err, tc.want)
		}
	}
}

func TestSQLPrecisionFailureDoesNotPublishPartialBinding(t *testing.T) {
	dir := t.TempDir()
	createSQLiteFixture(t, filepath.Join(dir, "sales.db"))
	session := NewSession(SessionOptions{BaseDir: dir, DBPath: "sales.db"})
	defer session.Close()
	assertSQLPrecisionPublication(t, session)
}

// Both engines can read the same integer fixture without creating tables.
// The first row is safe; only the second row makes the result invalid.
func assertSQLPrecisionPublication(t *testing.T, session *Session) {
	t.Helper()
	const bad = "SELECT 1 AS n UNION ALL SELECT 9007199254740993 ORDER BY n"
	if got, err := session.SQL(bad); got != nil || err == nil || !strings.Contains(err.Error(), "row 2 column 1") {
		t.Fatalf("late precision rejection: table=%v, error=%v", got, err)
	}
	if _, err := session.Execute("kept = 7"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"kept", "fresh"} {
		observations, err := session.Execute(name + ` = sql("` + bad + `")`)
		if err == nil || !strings.Contains(err.Error(), "supported precision") || len(observations) != 0 {
			t.Fatalf("binding %s: observations=%v, error=%v", name, observations, err)
		}
	}
	if got, ok := session.Binding("kept"); !ok || !got.Equal(Number(7)) {
		t.Fatalf("prior binding changed: %v, exists=%v", got, ok)
	}
	if _, ok := session.Binding("fresh"); ok {
		t.Fatal("failed read published a new binding")
	}
	const textQuery = "SELECT CAST(9007199254740992 AS TEXT) AS n UNION ALL SELECT CAST(9007199254740993 AS TEXT) ORDER BY n"
	got, err := session.SQL(textQuery)
	if err != nil || got == nil || got.Height() != 2 || got.Width() != 1 {
		t.Fatalf("explicit text projection: table=%v, error=%v", got, err)
	}
	if !got.Cell(0, 0).Equal(TextValue("9007199254740992")) ||
		!got.Cell(1, 0).Equal(TextValue("9007199254740993")) {
		t.Fatalf("adjacent integers lost their identity: %v", got.Rows)
	}
}
