package settingsop_test

import (
	"strings"
	"testing"
	"time"

	"tei/core/identity"
	"tei/internal/settingsop"
	"tei/internal/syntax"
)

func setting(name, typ string) settingsop.Setting {
	return settingsop.Setting{Name: name, Type: identity.CanonicalID(typ)}
}

func required(name, typ string) settingsop.Setting {
	return settingsop.Setting{Name: name, Type: identity.CanonicalID(typ), Required: true}
}

func sheetOf(name string, mode settingsop.ReadMode, interval time.Duration, settings ...settingsop.Setting) settingsop.Sheet {
	return settingsop.Sheet{Sheet: identity.CanonicalID(name), Mode: mode, Interval: interval, Settings: settings}
}

func fixedNow(at time.Time) settingsop.Options {
	return settingsop.Options{Now: func() time.Time { return at }}
}

// One read returns every declared value the store holds, with its type.
func TestReadValuesReturnsTheStoreValues(t *testing.T) {
	at := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	sheets := []settingsop.Sheet{
		sheetOf("sales.tax_rate", settingsop.ReadModeInterval, time.Minute,
			required("standard", "std.decimal"),
			setting("reduced", "std.decimal"),
		),
	}
	store := settingsop.MapStore{
		"sales.tax_rate": {"standard": "0.10", "reduced": "0.08"},
	}
	result, err := settingsop.ReadValues(sheets, store, fixedNow(at))
	if err != nil {
		t.Fatalf("a complete store was refused: %v", err)
	}
	standard, ok := result.Lookup("sales.tax_rate", "standard")
	if !ok || standard.Text != "0.10" {
		t.Fatalf("standard=%+v ok=%v", standard, ok)
	}
	if string(standard.Type) != "std.decimal" {
		t.Errorf("type=%q", standard.Type)
	}
	if len(result.Reads) != 1 || !result.Reads[0].ReadAt.Equal(at) {
		t.Fatalf("readAt=%v, want %v", result.Reads[0].ReadAt, at)
	}
}

// A required setting the store holds no row for refuses the read. The refusal
// names the setting and never a value.
func TestReadValuesRefusesMissingRequired(t *testing.T) {
	sheets := []settingsop.Sheet{
		sheetOf("sales.tax_rate", settingsop.ReadModeInterval, time.Minute,
			required("standard", "std.decimal")),
	}
	_, err := settingsop.ReadValues(sheets, settingsop.MapStore{}, settingsop.Options{})
	if err == nil {
		t.Fatal("a missing required setting was accepted")
	}
	refusal, ok := err.(*settingsop.Refusal)
	if !ok {
		t.Fatalf("error=%T, want Refusal", err)
	}
	if len(refusal.Failures) != 1 || refusal.Failures[0].Code != settingsop.FailureMissingRequired {
		t.Fatalf("failures=%+v", refusal.Failures)
	}
	if refusal.Failures[0].Setting != "standard" {
		t.Fatalf("setting=%q", refusal.Failures[0].Setting)
	}
}

// An optional setting the store holds no row for is not a refusal: the caller
// may fall back to the design's initial value.
func TestReadValuesAllowsMissingOptional(t *testing.T) {
	sheets := []settingsop.Sheet{
		sheetOf("sales.tax_rate", settingsop.ReadModeInterval, time.Minute,
			required("standard", "std.decimal"), setting("reduced", "std.decimal")),
	}
	store := settingsop.MapStore{"sales.tax_rate": {"standard": "0.10"}}
	result, err := settingsop.ReadValues(sheets, store, settingsop.Options{})
	if err != nil {
		t.Fatalf("a missing optional setting was refused: %v", err)
	}
	if _, ok := result.Lookup("sales.tax_rate", "reduced"); ok {
		t.Fatal("an absent optional setting resolved to a value")
	}
}

// A row holding the empty string is present, not absent. The two are different
// statements.
func TestReadValuesKeepsStatedEmptyApartFromAbsent(t *testing.T) {
	sheets := []settingsop.Sheet{
		sheetOf("sales.message", settingsop.ReadModeImmediate, 0,
			required("short", "std.text")),
	}
	result, err := settingsop.ReadValues(sheets,
		settingsop.MapStore{"sales.message": {"short": ""}}, settingsop.Options{})
	if err != nil {
		t.Fatalf("a stated empty value was treated as absent: %v", err)
	}
	short, ok := result.Lookup("sales.message", "short")
	if !ok || short.Text != "" {
		t.Fatalf("short=%+v ok=%v", short, ok)
	}
}

// A store error refuses the value and does not forward the store's text, which
// may contain a value or a connection string.
func TestReadValuesRefusesAStoreErrorWithoutLeaking(t *testing.T) {
	sheets := []settingsop.Sheet{
		sheetOf("sales.tax_rate", settingsop.ReadModeInterval, time.Minute,
			required("standard", "std.decimal")),
	}
	store := settingsop.StoreFunc(func(identity.CanonicalID, string) (string, bool, error) {
		return "", false, &storeError{message: "dial tcp password=hunter2 failed"}
	})
	_, err := settingsop.ReadValues(sheets, store, settingsop.Options{})
	if err == nil {
		t.Fatal("a store error was accepted")
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Fatal("the refusal contains the store's error text")
	}
	refusal := err.(*settingsop.Refusal)
	if refusal.Failures[0].Code != settingsop.FailureReadFailed {
		t.Fatalf("code=%q", refusal.Failures[0].Code)
	}
}

type storeError struct{ message string }

func (e *storeError) Error() string { return e.message }

// A sheet or a setting declared twice is refused.
func TestReadValuesRefusesDuplicates(t *testing.T) {
	_, err := settingsop.ReadValues(
		[]settingsop.Sheet{
			sheetOf("app.tuning", settingsop.ReadModeInterval, time.Minute, required("a", "std.text")),
			sheetOf("app.tuning", settingsop.ReadModeInterval, time.Minute, required("b", "std.text")),
		},
		settingsop.MapStore{"app.tuning": {"a": "x", "b": "y"}}, settingsop.Options{})
	if err == nil {
		t.Fatal("a duplicated sheet was accepted")
	}
	if !strings.Contains(err.Error(), string(settingsop.FailureDuplicate)) {
		t.Fatalf("error=%q", err)
	}
}

// A nil store is refused rather than read as a store that holds nothing.
func TestReadValuesRefusesNilStore(t *testing.T) {
	_, err := settingsop.ReadValues(nil, nil, settingsop.Options{})
	if err == nil {
		t.Fatal("a nil store was accepted")
	}
	if !strings.Contains(err.Error(), "no store") {
		t.Fatalf("error=%q", err)
	}
}

// A restart-read value never goes stale: a restart is the only thing that
// changes it.
func TestJudgeKeepsARestartValueFresh(t *testing.T) {
	read := settingsop.Read{
		Sheet: "app.connection", Mode: settingsop.ReadModeRestart,
		ReadAt: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC),
	}
	report := settingsop.Judge(read, read.ReadAt.Add(30*24*time.Hour))
	if !report.Fresh || report.Exhausted {
		t.Fatalf("report=%+v", report)
	}
}

// An interval-read value is fresh inside one interval, and exhausted after two.
func TestJudgeBoundsAnIntervalValue(t *testing.T) {
	read := settingsop.Read{
		Sheet: "sales.tax_rate", Mode: settingsop.ReadModeInterval,
		Interval: time.Minute,
		ReadAt:   time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC),
	}
	cases := []struct {
		name        string
		after       time.Duration
		wantFresh   bool
		wantExhaust bool
	}{
		{"immediately", 0, true, false},
		{"exactly one interval", time.Minute, true, false},
		{"between one and two", 90 * time.Second, false, false},
		{"exactly two intervals", 2 * time.Minute, false, false},
		{"beyond two intervals", 150 * time.Second, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := settingsop.Judge(read, read.ReadAt.Add(tc.after))
			if report.Fresh != tc.wantFresh {
				t.Errorf("fresh=%v, want %v", report.Fresh, tc.wantFresh)
			}
			if report.Exhausted != tc.wantExhaust {
				t.Errorf("exhausted=%v, want %v", report.Exhausted, tc.wantExhaust)
			}
		})
	}
}

// JudgeAll refuses the whole result when any read is exhausted, so a caller
// cannot serve some sheets from an exhausted read.
func TestJudgeAllRefusesAnExhaustedRead(t *testing.T) {
	at := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	sheets := []settingsop.Sheet{
		sheetOf("app.tuning", settingsop.ReadModeInterval, time.Minute, required("a", "std.text")),
	}
	result, err := settingsop.ReadValues(sheets,
		settingsop.MapStore{"app.tuning": {"a": "x"}}, fixedNow(at))
	if err != nil {
		t.Fatal(err)
	}
	// Inside the interval: no refusal.
	if _, err := settingsop.JudgeAll(result, at.Add(30*time.Second)); err != nil {
		t.Fatalf("a fresh read was refused: %v", err)
	}
	// Beyond twice the interval: one refusal for the whole result.
	reports, err := settingsop.JudgeAll(result, at.Add(5*time.Minute))
	if err == nil {
		t.Fatal("an exhausted read was accepted")
	}
	refusal := err.(*settingsop.Refusal)
	if refusal.Failures[0].Code != settingsop.FailureStale {
		t.Fatalf("code=%q", refusal.Failures[0].Code)
	}
	if !reports["app.tuning"].Exhausted {
		t.Fatalf("reports=%+v", reports)
	}
}

// The design's refresh word resolves to the mode the runtime acts on.
func TestParseReadModeResolvesTheDesignWord(t *testing.T) {
	cases := []struct {
		word     syntax.SettingRefresh
		wantMode settingsop.ReadMode
		wantIv   time.Duration
	}{
		{syntax.SettingRefreshRestart, settingsop.ReadModeRestart, 0},
		{syntax.SettingRefreshImmediate, settingsop.ReadModeImmediate, 0},
		{syntax.SettingRefresh("30s"), settingsop.ReadModeInterval, 30 * time.Second},
		{syntax.SettingRefresh("5m"), settingsop.ReadModeInterval, 5 * time.Minute},
		{syntax.SettingRefresh("2h"), settingsop.ReadModeInterval, 2 * time.Hour},
	}
	for _, tc := range cases {
		mode, interval, err := settingsop.ParseReadMode(string(tc.word))
		if err != nil {
			t.Fatalf("%q was rejected: %v", tc.word, err)
		}
		if mode != tc.wantMode || interval != tc.wantIv {
			t.Errorf("%q -> mode=%q interval=%v, want %q and %v", tc.word, mode, interval, tc.wantMode, tc.wantIv)
		}
	}
}

// An unreadable refresh is refused rather than treated as "no cadence".
func TestParseReadModeRefusesBadWords(t *testing.T) {
	for _, word := range []string{"", "0m", "5", "5x", "m", "-5m"} {
		if _, _, err := settingsop.ParseReadMode(word); err == nil {
			t.Errorf("refresh %q was accepted", word)
		}
	}
}

// A sheet declared with the interval mode but no positive interval is refused
// at judge time: an unreadable promise is not "no limit".
func TestJudgeRefusesAnIntervalWithoutAPositiveInterval(t *testing.T) {
	read := settingsop.Read{
		Sheet: "app.tuning", Mode: settingsop.ReadModeInterval, Interval: 0,
		ReadAt: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC),
	}
	report := settingsop.Judge(read, read.ReadAt)
	if report.Fresh || !report.Exhausted {
		t.Fatalf("report=%+v", report)
	}
}

// IsInitial reports whether the value equals the design's initial value, and
// never conflates "no initial value" with "the empty text".
func TestValueReportsWhetherItIsTheInitialValue(t *testing.T) {
	sheets := []settingsop.Sheet{
		sheetOf("sales.tax_rate", settingsop.ReadModeInterval, time.Minute,
			settingsop.Setting{Name: "standard", Required: true, Type: "std.decimal", Initial: "0.10", HasInitial: true},
			settingsop.Setting{Name: "optional", Type: "std.text"},
		),
	}
	result, err := settingsop.ReadValues(sheets, settingsop.MapStore{
		"sales.tax_rate": {"standard": "0.10", "optional": ""},
	}, settingsop.Options{})
	if err != nil {
		t.Fatal(err)
	}
	standard, _ := result.Lookup("sales.tax_rate", "standard")
	if !standard.IsInitial {
		t.Error("a value equal to the initial value is not reported as initial")
	}
	optional, _ := result.Lookup("sales.tax_rate", "optional")
	if optional.IsInitial {
		t.Error("a setting with no initial value is reported as initial")
	}
}

// SheetNames is stable, so a diagnostic does not vary between runs.
func TestSheetNamesAreStable(t *testing.T) {
	sheets := []settingsop.Sheet{
		{Sheet: "b.two"}, {Sheet: "a.one"}, {Sheet: "c.three"},
	}
	got := settingsop.SheetNames(sheets)
	want := []identity.CanonicalID{"a.one", "b.two", "c.three"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("names=%v, want %v", got, want)
		}
	}
}
