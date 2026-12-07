package targetgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// The generated HTTP route must honour the same optionality the command line
// path does: an input the declaration says may be absent is bound as SQL NULL
// rather than refused.
//
// The shipped Workspace declares no optional input, so this test reads the two
// emissions out of one generation and checks they agree with each other. Two
// spellings of the same rule would be a reader that answered differently
// depending on how it was called.
func TestTheGeneratedPathsAgreeAboutOptionalInputs(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order_line.quantity_positive",
			"sales.order_line.line_number_positive",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if app.Reader == nil {
		t.Fatal("the generation names no reader")
	}
	var caller []byte
	for _, file := range app.Files {
		if file.Path == "app.go" {
			caller = file.Content
		}
	}
	if caller == nil {
		t.Fatal("the generation wrote no app.go")
	}
	text := string(caller)

	// Both paths build a nullable map. Neither may be an empty literal while
	// the other carries entries: that is the disagreement this test exists to
	// catch, and the shipped Workspace's reader has no optional input, so both
	// must be empty or both must carry the same entries.
	// The two paths are emitted in one file: readMode first, then the routes.
	// Each section runs to the next path so a map is attributed to exactly
	// one of them.
	routeIndex := strings.Index(text, "// /read answers one GET")
	modeIndex := strings.Index(text, "func readMode(")
	if routeIndex < 0 || modeIndex < 0 {
		t.Fatalf("the generated caller does not carry both read paths:\n%s", text)
	}
	var routeSection, modeSection string
	if modeIndex < routeIndex {
		modeSection = text[modeIndex:routeIndex]
		routeSection = text[routeIndex:]
	} else {
		routeSection = text[routeIndex:modeIndex]
		modeSection = text[modeIndex:]
	}

	nullables := func(section string) []string {
		var out []string
		index := 0
		for {
			at := strings.Index(section[index:], "nullable := map[string]bool{")
			if at < 0 {
				return out
			}
			at += index
			end := strings.Index(section[at:], "}")
			if end < 0 {
				return out
			}
			body := section[at : at+end]
			out = append(out, strings.Join(strings.Fields(body), " "))
			index = at + end
		}
	}
	routeNullables := nullables(routeSection)
	modeNullables := nullables(modeSection)
	if len(routeNullables) != len(modeNullables) {
		t.Fatalf("the read paths build %d and %d nullable maps:\n%s",
			len(routeNullables), len(modeNullables), text)
	}
	for i := range routeNullables {
		if routeNullables[i] != modeNullables[i] {
			t.Fatalf("the read paths disagree about optionality:\n  HTTP route: %s\n  command line: %s",
				routeNullables[i], modeNullables[i])
		}
	}
}
