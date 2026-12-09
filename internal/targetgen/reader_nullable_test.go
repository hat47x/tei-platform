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

	// Every path that reads the database builds a nullable map from the same
	// declaration, so all of them must carry the same entries. One path left
	// empty while the others carry entries is a declaration honoured in some
	// calls and not in others, which is the disagreement this test exists to
	// catch. The shipped Workspace's reader has no optional input, so all the
	// maps may be empty — but they must be empty together.
	nullables := func() []string {
		var out []string
		index := 0
		for {
			at := strings.Index(text[index:], "nullable := map[string]bool{")
			if at < 0 {
				return out
			}
			at += index
			end := strings.Index(text[at:], "}")
			if end < 0 {
				return out
			}
			body := text[at : at+end]
			out = append(out, strings.Join(strings.Fields(body), " "))
			index = at + end
		}
	}
	built := nullables()
	if len(built) < 2 {
		t.Fatalf("the generated caller builds %d nullable map(s); a reader application carries at least the command line and the routes:\n%s",
			len(built), text)
	}
	for i := 1; i < len(built); i++ {
		if built[i] != built[0] {
			t.Fatalf("path 1 and path %d disagree about optionality:\n  first: %s\n  later: %s",
				i+1, built[0], built[i])
		}
	}
}
