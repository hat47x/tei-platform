package applicationview

import (
	"strings"
	"testing"
	"time"

	"tei/internal/core"
)

func TestFillOfKeepsTheValueOrSaysWhyNot(t *testing.T) {
	day := time.Date(2026, 1, 2, 9, 0, 0, 0, time.FixedZone("", 9*3600))
	for label, c := range map[string]struct {
		item    Item
		value   any
		want    Fill
		refused bool
	}{
		"text":               {item: Item{Input: "text"}, value: " a ", want: Fill{Value: " a "}},
		"line break":         {item: Item{Input: "text"}, value: "a\nb", want: Fill{Value: "a\nb", Multiline: true}},
		"carriage return":    {item: Item{Input: "text"}, value: "a\r\nb", refused: true},
		"not a number":       {item: Item{Input: "number"}, value: "NaN", refused: true},
		"far date":           {item: Item{Input: "date"}, value: day.AddDate(9000, 0, 0), refused: true},
		"integer":            {item: Item{Input: "number"}, value: int64(0), want: Fill{Value: "0"}},
		"decimal text":       {item: Item{Input: "number"}, value: "12.30", want: Fill{Value: "12.30"}},
		"date":               {item: Item{Input: "date"}, value: day, want: Fill{Value: "2026-01-02"}},
		"false":              {item: Item{Input: "checkbox"}, value: false, want: Fill{}},
		"true":               {item: Item{Input: "checkbox"}, value: true, want: Fill{Checked: true}},
		"known option":       {item: Item{Input: "text", Values: []string{"a", "b"}}, value: "b", want: Fill{Value: "b"}},
		"unknown option":     {item: Item{Input: "text", Values: []string{"a", "b"}}, value: "c", refused: true},
		"time with a zone":   {item: Item{Input: "datetime-local"}, value: day, refused: true},
		"text for a boolean": {item: Item{Input: "checkbox"}, value: "yes", refused: true},
		"bytes":              {item: Item{Input: "text"}, value: []byte("a"), refused: true},
	} {
		got := FillOf(c.item, c.value, "s.c.x")
		if refused := strings.HasPrefix(got.Note, "提案を入れられません"); refused != c.refused || !strings.Contains(got.Note, "s.c.x") {
			t.Errorf("%s: note=%q", label, got.Note)
		}
		got.Note = ""
		if got != c.want {
			t.Errorf("%s: got %+v want %+v", label, got, c.want)
		}
	}
}

func TestRenderEntryHTML(t *testing.T) {
	view := View{Pattern: "o.record", Items: []Item{
		{Attribute: "o.customer", Input: "text", Lookup: &Lookup{Pattern: "o.ref"}},
		{Attribute: "o.branch", Input: "text", Values: []string{"1", "2"}}, // a key part without its own lookup
		{Attribute: "o.postal", Input: "text", Immutable: true},
		{Attribute: "o.memo", Input: "text"},
		{Attribute: "o.kind", Input: "text", Values: []string{"a", "b"}},
	}}
	page, err := RenderEntryHTML(view, "新規", map[core.CanonicalID]Fill{
		"o.customer": {Value: "C-1", Selected: true}, "o.branch": {Value: "2", Selected: true}, "o.postal": {Value: `"><script>x</script>`}, "o.memo": {Value: "\nb", Multiline: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`name="o.customer" type="text" value="C-1" readonly>`,
		`name="o.branch" type="text" value="2" readonly>`,
		`name="o.postal" type="text" value="&#34;&gt;&lt;script&gt;x&lt;/script&gt;">`, // editable although immutable
		"<textarea id=\"o.memo\" name=\"o.memo\">\n\nb</textarea>",                     // HTML drops the first line break
		`<option value=""></option><option value="a">a</option><option value="b">b</option>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in %s", want, page)
		}
	}
	if view.Entry != "" || view.Items[0].Fill != nil {
		t.Error("the caller's view was changed")
	}
	if plain, _ := RenderHTML(view); strings.Contains(plain, "<textarea") || !strings.Contains(plain, `name="o.postal" type="text" readonly>`) {
		t.Errorf("the static view changed: %s", plain)
	}
}
