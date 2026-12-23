package applicationview

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"slices"
	"strings"
	"time"

	"tei/internal/core"
)

// Fill is what a new-entry page puts into one item: a value the user may still
// change, and a note that says where it came from or why there is none.
type Fill struct {
	Value     string
	Checked   bool
	Multiline bool
	Selected  bool // part of the key that selected the row; changing it alone would leave the proposals of another row
	Note      string
}

// A new entry may still set an immutable attribute, so only the selection key,
// every part of it, is read-only here. A select starts empty unless the value is one of its options:
// the browser would otherwise pick the first one on its own.
var _ = template.Must(htmlTemplate.New("entry-input").Parse(`{{$value := ""}}{{$checked := false}}{{$multiline := false}}{{$selected := false}}{{with .Fill}}{{$value = .Value}}{{$checked = .Checked}}{{$multiline = .Multiline}}{{$selected = .Selected}}{{end -}}
{{if or .Lookup $selected}}<input id="{{.Attribute}}" name="{{.Attribute}}" type="text" value="{{$value}}" readonly>
{{- else if .Values}}<select id="{{.Attribute}}" name="{{.Attribute}}"{{if .Required}} required{{end}}><option value=""></option>{{range .Values}}<option value="{{.}}"{{if eq . $value}} selected{{end}}>{{.}}</option>{{end}}</select>
{{- else if $multiline}}<textarea id="{{.Attribute}}" name="{{.Attribute}}"{{if .Required}} required{{end}}>
{{$value}}</textarea>
{{- else if eq .Input "checkbox"}}<input id="{{.Attribute}}" name="{{.Attribute}}" type="checkbox"{{if $checked}} checked{{end}}>
{{- else}}<input id="{{.Attribute}}" name="{{.Attribute}}" type="{{.Input}}" value="{{$value}}"{{if .Required}} required{{end}}>{{end}}
{{with .Fill}}{{if .Note}}<span class="lookup">{{.Note}}</span>{{end}}{{end}}`))

// RenderEntryHTML draws the record view as a new-entry page: the given selection
// keys and proposed values are filled in, and note says what the page is. It has
// no save; the page only holds input.
func RenderEntryHTML(view View, note string, fills map[core.CanonicalID]Fill) (string, error) {
	view.Entry = note
	view.Items = slices.Clone(view.Items)
	for i := range view.Items {
		if fill, ok := fills[view.Items[i].Attribute]; ok {
			view.Items[i].Fill = &fill
		}
	}
	var buf bytes.Buffer
	if err := htmlTemplate.Execute(&buf, view); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// FillOf turns a proposed value into what the item's input can hold unchanged.
// A value the input would drop or reinterpret is shown in the note instead.
func FillOf(item Item, value any, source string) Fill {
	fill := Fill{Note: "提案: " + source}
	refused := Fill{Note: fmt.Sprintf("提案を入れられません（%s の値 %v）", source, value)}
	switch v := value.(type) {
	case bool:
		if item.Input != "checkbox" {
			return refused
		}
		fill.Checked = v
		return fill
	case time.Time:
		if item.Input != "date" {
			return refused // a datetime input cannot hold the offset
		}
		fill.Value = v.Format(time.DateOnly)
	case []byte:
		return refused
	default:
		fill.Value = fmt.Sprint(v)
		if item.Input != "text" && item.Input != "number" && item.Input != "date" {
			return refused
		}
	}
	// The browser empties a number or date it cannot parse, and turns every CR into LF.
	var number float64
	if item.Input == "number" && json.Unmarshal([]byte(fill.Value), &number) != nil {
		return refused
	}
	if _, err := time.Parse(time.DateOnly, fill.Value); item.Input == "date" && err != nil {
		return refused
	}
	if strings.Contains(fill.Value, "\r") {
		return refused
	}
	if len(item.Values) > 0 && !slices.Contains(item.Values, fill.Value) {
		return refused
	}
	fill.Multiline = strings.Contains(fill.Value, "\n")
	return fill
}

// TypedFill keeps what the user typed as it was, without judging it: whether the
// value is acceptable is decided when it is saved.
func TypedFill(item Item, value string) Fill {
	fill := Fill{Value: value, Checked: value == "true", Multiline: strings.ContainsAny(value, "\r\n"), Note: "入力した値"}
	if len(item.Values) > 0 && value != "" && !slices.Contains(item.Values, value) {
		fill.Note = "入力した値 " + value + " は選択肢にありません"
	}
	return fill
}
