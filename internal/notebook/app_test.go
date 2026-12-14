package notebook

import (
	"encoding/json"
	"strings"
	"testing"
)

// appPayload extracts the embedded JSON document from the page, so a test
// checks the browser's input rather than the implementation's object.
func appPayload(t *testing.T, page string) appDocument {
	t.Helper()
	const open = `<script id="tei-notebook-data" type="application/json">`
	start := strings.Index(page, open)
	if start < 0 {
		t.Fatal("page has no embedded data block")
	}
	start += len(open)
	end := strings.Index(page[start:], "</script>")
	if end < 0 {
		t.Fatal("embedded data block is not closed")
	}
	var document appDocument
	if err := json.Unmarshal([]byte(page[start:start+end]), &document); err != nil {
		t.Fatalf("embedded data is not JSON: %v", err)
	}
	return document
}

// TestRenderAppEmbedsTypedTables is the application contract: each bound table
// is selectable, a null stays null, and a figure is carried inline.
func TestRenderAppEmbedsTypedTables(t *testing.T) {
	tables := []NamedTable{
		{Name: "orders", Table: &Table{
			Columns: []Column{{Name: "region", Kind: KindText}, {Name: "amount", Kind: KindNumber}},
			Rows:    [][]Value{{TextValue("East"), Number(10)}, {TextValue("West"), Null()}},
		}},
		{Name: "summary", Table: &Table{
			Columns: []Column{{Name: "total", Kind: KindNumber}},
			Rows:    [][]Value{{Number(10)}},
		}},
	}
	page, err := RenderApp("売上", tables, []string{`<svg xmlns="http://www.w3.org/2000/svg"></svg>`})
	if err != nil {
		t.Fatal(err)
	}
	document := appPayload(t, string(page))
	if document.Title != "売上" || len(document.Tables) != 2 || len(document.Figures) != 1 {
		t.Fatalf("payload=%+v", document)
	}
	if document.Tables[0].Name != "orders" || document.Tables[0].Columns[1].Kind != "number" {
		t.Fatalf("table=%+v", document.Tables[0])
	}
	if document.Tables[0].Rows[1][1] != nil {
		t.Fatalf("null cell=%v want null", document.Tables[0].Rows[1][1])
	}
	if document.Tables[0].Rows[0][0] != "East" {
		t.Fatalf("text cell=%v", document.Tables[0].Rows[0][0])
	}
	if !strings.Contains(string(page), `<script>`) || !strings.Contains(string(page), "CSV of this view") {
		t.Fatalf("page lacks the script or the download control")
	}
}

// TestRenderAppEscapesScriptContent keeps a cell value from closing the data
// element and injecting markup.
func TestRenderAppEscapesScriptContent(t *testing.T) {
	table := &Table{
		Columns: []Column{{Name: "text", Kind: KindText}},
		Rows:    [][]Value{{TextValue(`</script><script>alert(1)</script>&`)}},
	}
	page, err := RenderApp("escape", []NamedTable{{Name: "t", Table: table}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), `</script><script>alert(1)</script>`) {
		t.Fatalf("cell value closed the script element:\n%s", page)
	}
	document := appPayload(t, string(page))
	if document.Tables[0].Rows[0][0] != `</script><script>alert(1)</script>&` {
		t.Fatalf("escaped payload did not decode back: %v", document.Tables[0].Rows[0][0])
	}
}

// TestRenderAppRefusesNoData keeps an empty application from being offered as
// a result.
func TestRenderAppRefusesNoData(t *testing.T) {
	if _, err := RenderApp("empty", nil, nil); err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Fatalf("error=%v", err)
	}
	table := &Table{Columns: []Column{{Name: "a", Kind: KindText}}}
	if _, err := RenderApp("dup", []NamedTable{{Name: "t", Table: table}, {Name: "t", Table: table}}, nil); err == nil {
		t.Fatal("duplicate table name was accepted")
	}
}
