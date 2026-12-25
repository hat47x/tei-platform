package targetgen_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/targetgen"
)

const (
	partialRelationsReaderID = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	partialRelationsRule     = "sales.order.lines.line_number_unique"
)

// A relation rule can answer "satisfied" only when the read covered every row
// of the relation. The same empty read is therefore two different facts: on a
// complete reader the empty relation satisfies relation-unique, while on a
// partial reader nothing was proven about the rows that were not read. A
// counterexample that was seen still settles the rule on either reader.
//
// The generated `/relations` route is the public entry that answers a relation
// rule as a whole, so this fixes its three answers on the shipped Workspace.
// The complete reader is the shipped binding ("covers sales.order.lines"); the
// partial control rewrites only that line to "covers some", which keeps the
// same SQL and rows while the shared qualifier reports partial coverage.
func TestGeneratedRelationsOnAPartialReaderDoNotClaimAWholeRelation(t *testing.T) {
	db := realReaderDatabase(t)
	for _, statement := range []string{
		`drop table if exists public.order_lines`,
		`create table public.order_lines (
			order_line_id bigint primary key,
			order_id bigint not null,
			line_number bigint not null,
			item_code varchar not null,
			quantity numeric not null,
			unit_price numeric not null,
			shipped_on date
		)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("prepare order_lines: %v", err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines`) })
	for _, row := range []struct {
		id, order, line int
	}{
		// order 1001 has a duplicate line number: a decisive counterexample.
		{1, 1001, 1},
		{2, 1001, 2},
		{3, 1001, 1},
		// order 1002 has unique line numbers.
		{4, 1002, 1},
		{5, 1002, 2},
		// order 1003 has no lines: the relation is empty in both readers.
	} {
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
			values ($1, $2, $3, 'ITEM', '1', '100')`, row.id, row.order, row.line); err != nil {
			t.Fatalf("insert order_line %d: %v", row.id, err)
		}
	}

	complete, err := targetgen.Generate(targetgen.Options{
		Root:     filepath.Join("..", "..", "reference", "workspace"),
		Rules:    []string{partialRelationsRule},
		ReaderID: partialRelationsReaderID,
	})
	if err != nil {
		t.Fatalf("generate the complete relation app: %v", err)
	}
	if complete.Reader == nil || complete.Reader.Coverage == nil || complete.Reader.Coverage.Status != "complete" {
		t.Fatalf("the shipped reader no longer resolves complete coverage: %+v", complete.Reader)
	}

	partialRoot := copyReferenceWorkspace(t)
	bindingPath := filepath.Join(partialRoot, "applications", "order-entry",
		"realizations", "header-detail", "order-lines.tei")
	binding, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatalf("read the header-detail binding: %v", err)
	}
	const completeCovers = "    covers sales.order.lines\n"
	if strings.Count(string(binding), completeCovers) != 1 {
		t.Fatalf("the header-detail binding no longer states the complete relation exactly once:\n%s", binding)
	}
	edited := strings.Replace(string(binding), completeCovers, "    covers some\n", 1)
	if err := os.WriteFile(bindingPath, []byte(edited), 0o644); err != nil {
		t.Fatalf("write the partial header-detail binding: %v", err)
	}
	partial, err := targetgen.Generate(targetgen.Options{
		Root:     partialRoot,
		Rules:    []string{partialRelationsRule},
		ReaderID: partialRelationsReaderID,
	})
	if err != nil {
		t.Fatalf("generate the partial relation app: %v", err)
	}
	if partial.Reader == nil || partial.Reader.Coverage == nil ||
		partial.Reader.Coverage.Status != "partial" || partial.Reader.Coverage.Complete {
		t.Fatalf("the covers-some reader did not resolve partial coverage: %+v", partial.Reader)
	}
	// Generation must already tell the caller that this reader cannot support
	// a relation-wide answer; the runtime check below fixes what it says.
	warned := false
	for _, warning := range partial.Warnings {
		if strings.Contains(warning, "cannot report a relation-wide answer") &&
			strings.Contains(warning, partialRelationsRule) {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("the partial relation generation carries no coverage warning: %v", partial.Warnings)
	}

	addrOf := func(app targetgen.Application) string {
		t.Helper()
		built, err := targetgen.Build(targetgen.BuildOptions{
			Generation: app,
			Dir:        filepath.Join(t.TempDir(), "build"),
			ModulePath: "example.com/partial-relations-app",
		})
		if err != nil {
			t.Fatalf("build the generated app: %v", err)
		}
		binary := filepath.Join(t.TempDir(), "app")
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
			t.Fatal(err)
		}
		addr := freeAddress(t)
		cmd := exec.Command(binary, "-serve")
		cmd.Env = append(os.Environ(),
			"TEI_TARGET_ADDR="+addr,
			"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatalf("start the generated development server: %v", err)
		}
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		})
		if err := waitForServer(addr, 20*time.Second); err != nil {
			t.Fatalf("the generated server did not answer: %v\n%s", err, stderr.String())
		}
		return addr
	}
	completeAddr := addrOf(complete)
	partialAddr := addrOf(partial)

	type relationBody struct {
		Coverage string            `json:"coverage"`
		Why      string            `json:"why"`
		Answers  map[string]string `json:"answers"`
		Reasons  map[string]string `json:"reasons"`
	}
	ask := func(addr, order string) relationBody {
		t.Helper()
		response, err := http.Get("http://" + addr + "/relations?order_id=" + order)
		if err != nil {
			t.Fatalf("GET /relations for order %s: %v", order, err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("GET /relations for order %s answered %d", order, response.StatusCode)
		}
		var body relationBody
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			t.Fatalf("decode /relations for order %s: %v", order, err)
		}
		return body
	}

	// Control: the shipped complete read. The duplicate refutes the rule, the
	// unique rows satisfy it, and the empty relation is satisfied because the
	// read covered every row (there were none).
	for _, c := range []struct{ order, answer string }{
		{"1001", "not-satisfied"},
		{"1002", "satisfied"},
		{"1003", "satisfied"},
	} {
		body := ask(completeAddr, c.order)
		if body.Coverage != "complete" {
			t.Fatalf("order %s on the complete reader coverage=%q, want complete", c.order, body.Coverage)
		}
		if got := body.Answers[partialRelationsRule]; got != c.answer {
			t.Fatalf("order %s on the complete reader %s=%q, want %q", c.order, partialRelationsRule, got, c.answer)
		}
		if len(body.Reasons) != 0 {
			t.Fatalf("order %s complete reader carries reasons: %v", c.order, body.Reasons)
		}
	}

	// The same rows through the partial reader. A seen counterexample still
	// refutes; no counterexample in a partial read is undecided, including the
	// empty result. None of these is promoted to a complete or satisfied claim.
	for _, c := range []struct {
		order, answer, reason string
	}{
		{"1001", "not-satisfied", ""},
		{"1002", "undecided", "relation-partially-read"},
		{"1003", "undecided", "relation-partially-read"},
	} {
		body := ask(partialAddr, c.order)
		if body.Coverage != "partial" {
			t.Fatalf("order %s on the partial reader coverage=%q, want partial", c.order, body.Coverage)
		}
		if got := body.Answers[partialRelationsRule]; got != c.answer {
			t.Fatalf("order %s on the partial reader %s=%q, want %q", c.order, partialRelationsRule, got, c.answer)
		}
		if c.reason == "" {
			if len(body.Reasons) != 0 {
				t.Fatalf("order %s partial reader has a decided answer with reasons: %v", c.order, body.Reasons)
			}
			continue
		}
		if !strings.Contains(body.Reasons[partialRelationsRule], c.reason) {
			t.Fatalf("order %s partial reader reason=%q, want it to name %q", c.order, body.Reasons[partialRelationsRule], c.reason)
		}
	}

	// The generated screen reports the same undecided relation answer for the
	// empty partial read, beside the partial coverage statement.
	response, err := http.Get("http://" + partialAddr + "/?order_id=1003")
	if err != nil {
		t.Fatalf("GET the partial relation screen: %v", err)
	}
	page, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("the partial relation screen answered %d: %v", response.StatusCode, err)
	}
	wantCell := `<td>sales.order.lines.line_number_unique</td><td class="answer-undecided">undecided</td>`
	if !strings.Contains(string(page), wantCell) {
		t.Fatalf("the partial relation screen does not show the relation rule undecided:\n%s", page)
	}
	if !strings.Contains(string(page), "coverage: partial") {
		t.Fatalf("the partial relation screen does not state partial coverage:\n%s", page)
	}
}
