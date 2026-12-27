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
		"far date":           {item: Item{Input: "date"}, value: day.AddDate(9000, 0, 0), want: Fill{Value: "11026-01-02"}},
		"year zero":          {item: Item{Input: "date"}, value: day.AddDate(-2026, 0, 0), refused: true},
		"integer":            {item: Item{Input: "number"}, value: int64(0), want: Fill{Value: "0"}},
		"decimal text":       {item: Item{Input: "number"}, value: "12.30", want: Fill{Value: "12.30"}},
		"date":               {item: Item{Input: "date"}, value: day, want: Fill{Value: "2026-01-02"}},
		"false":              {item: Item{Input: "checkbox"}, value: false, want: Fill{}},
		"true":               {item: Item{Input: "checkbox"}, value: true, want: Fill{Checked: true}},
		"known option":       {item: Item{Input: "text", Values: []string{"a", "b"}}, value: "b", want: Fill{Value: "b"}},
		"unknown option":     {item: Item{Input: "text", Values: []string{"a", "b"}}, value: "c", refused: true},
		"time with a zone":   {item: Item{Input: "datetime-local"}, value: day, refused: true},
		"moment as text":     {item: Item{Input: "text"}, value: day, refused: true},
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

// The browser empties a typed value its input cannot parse; the page says so.
func TestTypedFillSaysWhenTheInputCannotShowTheValue(t *testing.T) {
	for input, values := range map[string]struct{ shown, dropped []string }{
		"text":           {shown: []string{"", " a ", "abc"}},
		"number":         {shown: []string{"", "007", "-12.50", ".5", "1e3"}, dropped: []string{"abc", "+5", "5.", " 7", "NaN", "0x10", "1_000", "1e999"}},
		"date":           {shown: []string{"", "2026-01-02", "0001-01-01", "2000-02-29", "02026-01-01", "10000-02-29", "99999-12-31"}, dropped: []string{"0000-01-01", "1900-02-29", "300000-01-01", "2026-02-30", "2026/01/02", "0044-03-15 BC"}},
		"datetime-local": {shown: []string{"", "2026-01-02T03:04", "2026-01-02 03:04:05.5", "10000-01-02T03:04"}, dropped: []string{"0000-01-02T03:04", "2026-01-02T03:04:05.1234", "2026-01-02", "x", "2026-01-02T25:04", "2026-01-02T03:04:60", "2026-01-02T03:04:05Z", "2024-05-05 05:05:05+05:30"}},
		"checkbox":       {shown: []string{"", "true", "false"}, dropped: []string{"1", "TRUE", "yes"}},
	} {
		check := func(value string, shown bool) {
			got := TypedFill(Item{Input: input}, value)
			if got.Value != value || (got.Note == "入力した値") != shown || !shown && !strings.Contains(got.Note, value) {
				t.Errorf("%s %q: %+v, want shown=%t", input, value, got, shown)
			}
		}
		for _, value := range values.shown {
			check(value, true)
		}
		for _, value := range values.dropped {
			check(value, false)
		}
	}
}

func TestInitialFillPutsInOnlyWhatTheInputShows(t *testing.T) {
	for _, c := range []struct {
		item        Item
		value, want string
		checked     bool
		note        string
	}{
		{Item{Input: "text"}, "港区", "港区", false, "初期値"},
		{Item{Input: "text"}, "", "", false, "初期値"},
		{Item{Input: "checkbox"}, "true", "true", true, "初期値"},
		{Item{Input: "number"}, "abc", "", false, "初期値 abc をこの欄に入れられません"},
		{Item{Input: "text", Values: []string{"a"}}, "b", "", false, "初期値 b をこの欄に入れられません"},
	} {
		if got := InitialFill(c.item, c.value); got.Value != c.want || got.Checked != c.checked || got.Note != c.note {
			t.Errorf("%s %q: %+v", c.item.Input, c.value, got)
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
	for label, fills := range map[string]map[core.CanonicalID]Fill{
		"selected key":          {"o.branch": {Value: "1\n2", Selected: true}},
		"typed lookup":          {"o.customer": TypedFill(view.Items[0], "C\r2")},
		"initial lookup value":  {"o.customer": InitialFill(view.Items[0], "C\n2")},
		"proposed lookup value": {"o.customer": FillOf(view.Items[0], "C\n2", "s.a")},
	} {
		if page, err := RenderEntryHTML(view, "新規", fills); err == nil || page != "" {
			t.Errorf("%s: a key the page cannot hold was shown: err=%v", label, err)
		}
	}
	if view.Entry != "" || view.Items[0].Fill != nil {
		t.Error("the caller's view was changed")
	}
	if plain, _ := RenderHTML(view); strings.Contains(plain, "<textarea") || !strings.Contains(plain, `name="o.postal" type="text" readonly>`) {
		t.Errorf("the static view changed: %s", plain)
	}
}

// HTML's required asks for a tick, but an unchecked box is the value false.
func TestNoPageForcesARequiredBooleanToBeTrue(t *testing.T) {
	items := []Item{{Attribute: "o.urgent", Input: "checkbox", Required: true}, {Attribute: "o.memo", Input: "text", Required: true}}
	plain, plainErr := RenderHTML(View{Items: items})
	entry, entryErr := RenderEntryHTML(View{Items: items}, "new", nil)
	detail, detailErr := RenderHeaderDetailHTML(HeaderDetailView{HeaderItems: items})
	if plainErr != nil || entryErr != nil || detailErr != nil {
		t.Fatal(plainErr, entryErr, detailErr)
	}
	for name, page := range map[string]string{"plain": plain, "entry": entry, "header detail": detail} {
		if !strings.Contains(page, `name="o.urgent" type="checkbox">`) || strings.Count(page, " required>") != 1 {
			t.Errorf("%s: %s", name, page)
		}
	}
}
