package settingsenv_test

import (
	"testing"

	"tei/internal/settingsenv"
)

// Failures names each rule failure without matching error text. The missing
// required case carries the per-setting failures, and a non-refusal error
// carries none.
func TestFailuresReturnsThePerSettingFailures(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.tuning", required("url", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a missing required setting was accepted")
	}
	failures := settingsenv.Failures(err)
	if len(failures) != 1 {
		t.Fatalf("failures=%+v, want the one missing setting", failures)
	}
	if failures[0].Code != settingsenv.FailureMissingRequired || failures[0].Setting != "url" {
		t.Fatalf("failure=%+v, want missing-required for url", failures[0])
	}
	if failures := settingsenv.Failures(errorString("not a resolution refusal")); failures != nil {
		t.Fatalf("failures=%+v, want none for an unrelated error", failures)
	}
}

type errorString string

func (e errorString) Error() string { return string(e) }
