package main

import (
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A generated application placed into an existing Go module can serve its own
// API and screen from the Host's build, against real PostgreSQL. The Host keeps
// its own package and tests, and a staged Source change reaches the placed
// application without touching the Host's files.
//
// The trial is three steps, and each expectation is stated here rather than
// read back from the generation:
//
//  1. the relation rule's API answers and the screen's relation section agree
//     with the seeded rows (4111 satisfied, 4112 not-satisfied);
//  2. adding a per-row Rule to the Source reaches the placed application
//     (the screen shows it) while the Host's own files and tests stay intact;
//  3. withdrawing the Source change returns the API and the screen to the first
//     step's answers.
func TestAPlacedGenerationKeepsAnExistingGoHostAndServesItsApiAndScreen(t *testing.T) {
	cliBinary, dsn := standardComponentFixture(t)
	workspace := standardComponentWorkspace(t)
	host := partialAdoptionHost(t)
	hostBefore := hostFileDigests(t, host)
	validationPath := filepath.Join(workspace, "semantic", "sales", "validation.tei")
	originalSource, err := os.ReadFile(validationPath)
	if err != nil {
		t.Fatal(err)
	}
	const apiPath = "/relations?order_id="

	place := func(rules ...string) {
		t.Helper()
		runPartialAdoptionTarget(t, cliBinary, workspace, host, rules...)
		requireHostFilesUnchanged(t, host, hostBefore)
	}

	// useServer builds the placed application with the Host's own module, starts
	// it, and stops it before the next build: on Windows the running file cannot
	// be replaced.
	useServer := func(body func(server *generatedServer)) {
		t.Helper()
		application := buildHostBinary(t, host)
		server := startGeneratedServer(t, application, dsn)
		body(server)
		server.stop()
	}
	assertRelationAnswers := func(step string, server *generatedServer) {
		t.Helper()
		for _, tc := range []struct{ order, want string }{
			{"4111", "satisfied"},
			{"4112", "not-satisfied"},
		} {
			body := fetchRelationAnswers(t, server, tc.order)
			if body.Coverage != "complete" {
				t.Fatalf("%s: order %s API coverage=%q, want complete", step, tc.order, body.Coverage)
			}
			if got := body.Answers[standardComponentRule]; got != tc.want {
				t.Fatalf("%s: order %s API %s=%q, independently expected %q",
					step, tc.order, standardComponentRule, got, tc.want)
			}
		}
	}

	// Step 1: place the relation rule and read it back from the Host-built
	// server's API and screen.
	place(standardComponentRule)
	useServer(func(server *generatedServer) {
		assertRelationAnswers("step 1", server)
		page := server.get(t, "/?order_id=4111")
		if !strings.Contains(page, "<!doctype html>") {
			t.Fatal("step 1: the screen is not an HTML document")
		}
		const marker = "<h2>Rules about the relation as a whole</h2>"
		offset := strings.Index(page, marker)
		if offset < 0 {
			t.Fatalf("step 1: the screen has no relation section")
		}
		relationHTML := page[offset+len(marker):]
		cells := "<td>" + html.EscapeString(standardComponentRule) + `</td><td class="answer-satisfied">satisfied</td>`
		if !strings.Contains(relationHTML, cells) {
			t.Fatalf("step 1: the screen does not show %s=satisfied", standardComponentRule)
		}
	})

	// Step 2: add a per-row Rule to the Source, place again, and see it on the
	// screen of the Host-built application.
	addedSource := string(originalSource) + `
validation sales.order_line.unit_price_positive positive {
    attribute sales.order_line.unit_price
}
`
	if err := os.WriteFile(validationPath, []byte(addedSource), 0o644); err != nil {
		t.Fatal(err)
	}
	place("sales.order_line.unit_price_positive", standardComponentRule)
	useServer(func(server *generatedServer) {
		assertRelationAnswers("step 2", server)
		page := server.get(t, "/?order_id=4111")
		if !strings.Contains(page, "sales.order_line.unit_price_positive") {
			t.Fatalf("step 2: the staged Rule is absent from the placed application's screen")
		}
	})
	hostGo(t, host, "test", "-mod=readonly", "-count=1", "./internal/legacy")

	// Step 3: withdraw the Source change; the API and the screen return to the
	// first step, and the Host still holds its own files and tests.
	if err := os.WriteFile(validationPath, originalSource, 0o644); err != nil {
		t.Fatal(err)
	}
	place(standardComponentRule)
	useServer(func(server *generatedServer) {
		assertRelationAnswers("step 3", server)
		page := server.get(t, "/?order_id=4111")
		if strings.Contains(page, "sales.order_line.unit_price_positive") {
			t.Fatalf("step 3: the withdrawn Rule is still shown on the screen")
		}
	})
	hostGo(t, host, "test", "-mod=readonly", "-count=1", "./internal/legacy")

	// The placed application carries no TEI module: the Host built it.
	for _, line := range strings.Split(string(hostGo(t, host, "list", "-mod=readonly", "-deps", ".")), "\n") {
		line = strings.TrimSpace(line)
		if line == "tei" || strings.HasPrefix(line, "tei/") {
			t.Fatalf("the Host-built application depends on the generator module: %s", line)
		}
	}
}
