package operationresultdisplay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type declaredUpdateAnswerRow struct {
	Name     string                     `json:"name"`
	Answer   map[string]json.RawMessage `json:"answer"`
	Category Category                   `json:"category"`
	Write    WriteState                 `json:"write"`
}

// The table is hand-written from the classification rules and is shared with
// the generated screen's test. The Go adapter receives strings, so rows that
// carry another JSON type are only meaningful to the screen. The counts are
// pinned so that rows cannot silently drop out of this test.
func TestDeclaredUpdateAnswerMatchesTheSharedTable(t *testing.T) {
	const wantRun, wantTypeInvalid = 163, 40
	raw, err := os.ReadFile(filepath.Join("testdata", "declared_update_answers.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []declaredUpdateAnswerRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	run, typeInvalid := 0, 0
	for _, row := range rows {
		fields := map[string]string{}
		valid := true
		for _, name := range []string{"status", "code", "conflict"} {
			value, present := row.Answer[name]
			if !present {
				continue
			}
			var text any
			if err := json.Unmarshal(value, &text); err != nil {
				t.Fatal(err)
			}
			s, ok := text.(string)
			valid = valid && ok
			fields[name] = s
		}
		if !valid {
			typeInvalid++
			continue
		}
		run++
		t.Run(row.Name, func(t *testing.T) {
			for _, read := range []ReadOutcome{{}, {Attempted: true}, {Attempted: true, Failed: true}} {
				view, err := Classify(DeclaredUpdateAnswerEvidence(fields["status"], fields["code"], fields["conflict"], read))
				if err != nil {
					t.Fatal(err)
				}
				// A failed reread only relabels a confirmed write; it never
				// moves another answer toward a confirmed one.
				category := row.Category
				if read.Failed && category == CategoryConfirmed {
					category = CategoryConfirmedRereadFailed
				}
				if view.Category != category || view.Write != row.Write || view.ResendAllowed {
					t.Fatalf("read=%+v: category=%s write=%s resendAllowed=%t, want %s %s false",
						read, view.Category, view.Write, view.ResendAllowed, category, row.Write)
				}
			}
		})
	}
	if run != wantRun || typeInvalid != wantTypeInvalid {
		t.Fatalf("ran %d rows and skipped %d type-invalid rows, want %d and %d", run, typeInvalid, wantRun, wantTypeInvalid)
	}
}
