package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

func TestAnApplicationDeclaresOneTimeZone(t *testing.T) {
	parse := func(body string) (string, error) {
		app, err := syntax.NewParser("application crm {\n" + body + "\n}\n").ParseApplication()
		return app.TimeZone, err
	}
	for _, zone := range []string{"Asia/Tokyo", "America/Argentina/Buenos_Aires", "UTC"} {
		if got, err := parse("    uses semantic crm\n    time-zone " + zone); err != nil || got != zone {
			t.Errorf("%s: %q, %v", zone, got, err)
		}
	}
	for body, want := range map[string]string{
		"    time-zone Asia/Tokio": "Asia/Tokio",
		"    time-zone Local":      "depends on the machine",
		"    time-zone":            "expected",
		"    time-zone Asia/Tokyo\n    time-zone Asia/Tokyo": "declared more than once",
	} {
		if _, err := parse(body); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", body, err, want)
		}
	}
}
