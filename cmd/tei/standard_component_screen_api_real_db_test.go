package main

import (
	"html"
	"strings"
	"testing"
)

// A standard business part binds an item to the Attribute a Rule reads. The
// generated application answers that Rule through its API and its screen from
// the same real PostgreSQL read, so a composition of a standard part, the DB
// access, the API and the screen is observed in one trial.
//
// The seed and the expected answers are the ones the standard-component
// agreement test states: order 4111 has line numbers 1 and 2 (the relation's
// unique key), order 4112 repeats line number 1. The Rule is
// relation-scoped, so both the API's relation answers and the screen's
// "Rules about the relation as a whole" section must state them:
//
//	4111 -> satisfied
//	4112 -> not-satisfied
func TestAStandardComponentBoundRuleIsAnsweredByTheAPIAndTheScreen(t *testing.T) {
	_, dsn := standardComponentFixture(t)
	root := standardComponentWorkspace(t)
	application := buildNoOverlapApplication(t, root, declarationReaderID, standardComponentRule)
	server := startGeneratedServer(t, application, dsn)
	defer server.stop()

	for _, tc := range []struct{ order, want string }{
		{"4111", "satisfied"},
		{"4112", "not-satisfied"},
	} {
		// The API path: the JSON relation answers, decided from the real rows.
		body := fetchRelationAnswers(t, server, tc.order)
		if body.Coverage != "complete" {
			t.Fatalf("order %s API coverage=%q, want complete", tc.order, body.Coverage)
		}
		if got := body.Answers[standardComponentRule]; got != tc.want {
			t.Fatalf("order %s API %s=%q, independently expected %q (answers=%v reasons=%v)",
				tc.order, standardComponentRule, got, tc.want, body.Answers, body.Reasons)
		}
		if len(body.Reasons) != 0 {
			t.Fatalf("order %s decided answer carries reasons: %v", tc.order, body.Reasons)
		}

		// The screen path: the same read behind the page a person opens. The
		// expected cells are stated here, not read back from the page.
		page := server.get(t, "/?order_id="+tc.order)
		if !strings.Contains(page, "<!doctype html>") {
			t.Fatalf("order %s screen is not an HTML document", tc.order)
		}
		if strings.Contains(page, dsn) {
			t.Fatalf("order %s screen leaked the PostgreSQL connection string", tc.order)
		}
		const marker = "<h2>Rules about the relation as a whole</h2>"
		offset := strings.Index(page, marker)
		if offset < 0 {
			t.Fatalf("order %s screen has no separate relation answers", tc.order)
		}
		relationHTML := page[offset+len(marker):]
		cells := "<td>" + html.EscapeString(standardComponentRule) + `</td><td class="answer-` + tc.want + `">` + tc.want + "</td>"
		if !strings.Contains(relationHTML, cells) {
			t.Fatalf("order %s screen does not show %s=%s in its relation section", tc.order, standardComponentRule, tc.want)
		}
	}
}
