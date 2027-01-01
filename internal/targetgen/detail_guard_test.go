package targetgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/detaildigest"
)

// The generated program and the save must compute one digest: a difference would
// refuse every save. The generated copy is compiled on its own, without TEI.
func TestTheGeneratedDetailDigestEqualsTheProductDigest(t *testing.T) {
	cases := []struct {
		storage persistence.StorageType
		literal string
		value   any
	}{
		{persistence.StorageInt64, `int64(-7)`, int64(-7)},
		{persistence.StorageDecimal, `"0012.500"`, "0012.500"},
		{persistence.StorageDecimal, `"-0.00"`, "-0.00"},
		{persistence.StorageBoolean, `true`, true},
		{persistence.StorageVarchar, `"a\"\\ \u2028<&> "`, "a\"\\ \u2028<&> "},
		{persistence.StorageText, `""`, ""},
		{persistence.StorageText, `nil`, nil},
		{persistence.StorageJSON, `"{\"a\": 1}"`, `{"a": 1}`},
	}
	var columns []detaildigest.Column
	var row detaildigest.Row
	var body strings.Builder
	for i, c := range cases {
		column := detaildigest.Column{Attribute: fmt.Sprintf("desk.line.a%d", i), Storage: c.storage}
		value, err := detaildigest.CanonicalValue(column, c.value)
		if err != nil {
			t.Fatal(err)
		}
		columns, row = append(columns, column), append(row, value)
		fmt.Fprintf(&body, "\tadd(%q, %q, %s)\n", column.Attribute, c.storage, c.literal)
	}
	full, err := detaildigest.Of(columns, []detaildigest.Row{row, row})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := detaildigest.Of(columns, nil)
	if err != nil {
		t.Fatal(err)
	}

	source, err := detailDigestSource()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(source), `"tei/`) {
		t.Fatal("the generated digest imports TEI")
	}
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":           "module example.com/digest\n\ngo 1.26\n",
		"detail_digest.go": string(source),
		"main.go": `package main

import "fmt"

func main() {
	var columns []detailDigestColumn
	var row detailDigestRow
	add := func(attribute, storage string, raw any) {
		column := detailDigestColumn{Attribute: attribute, Storage: detailDigestStorageType(storage)}
		value, err := detailDigestCanonicalValue(column, raw)
		if err != nil {
			panic(err)
		}
		columns, row = append(columns, column), append(row, value)
	}
` + body.String() + `	full, err := detailDigestOf(columns, []detailDigestRow{row, row})
	if err != nil {
		panic(err)
	}
	empty, err := detailDigestOf(columns, nil)
	if err != nil {
		panic(err)
	}
	fmt.Print(full, " ", empty)
}
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := exec.Command("go", "run", ".")
	run.Dir = dir
	run.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local")
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("run the generated digest: %v\n%s", err, out)
	}
	if want := full + " " + empty; string(out) != want {
		t.Fatalf("generated digests %s, product digests %s", out, want)
	}
}

// A guarded operation is offered only from the header of the rows shown; a page
// that cannot show the whole set names the operation instead of dropping it.
func TestAGuardedOperationIsNotOfferedFromARow(t *testing.T) {
	operation := Operation{ID: "desk.approve", Route: "/approve", Key: []string{"no"},
		KeyAttributes: map[string]core.CanonicalID{"no": "desk.request.no"}, DetailRelation: "desk.request.lines"}
	reader := &Reader{Columns: []ReaderColumn{{Attribute: "desk.request.no"}}}
	if got := operationScreenSpecs([]Operation{operation}, reader); len(got) != 0 {
		t.Fatalf("a row screen offers the guarded operation: %+v", got)
	}
	guard := DetailGuardRead{Relation: "desk.request.lines", HeaderAttributes: []core.CanonicalID{"desk.request.no"}}
	if got := guard.specs([]Operation{operation}); len(got) != 1 || got[0].id != operation.ID || len(got[0].key) != 1 {
		t.Fatalf("the header section offers %+v, want the operation with its key", got)
	}
	guard.Why = "partial"
	if got := guard.specs([]Operation{operation}); len(got) != 1 {
		t.Fatalf("an unavailable operation is not named: %+v", got)
	}
}
