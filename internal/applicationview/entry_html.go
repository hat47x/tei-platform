package applicationview

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"html/template"
	"regexp"
	"slices"
	"strconv"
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
			// Whatever filled it: the read-only input of one line drops a line break.
			if (fill.Selected || view.Items[i].Lookup != nil) && strings.ContainsAny(fill.Value, "\r\n") {
				return "", fmt.Errorf("the value of the key item %s holds a line break; the page would show and submit another key", view.Items[i].Attribute)
			}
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
			return refused // a time.Time does not say whether its column kept a zone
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
	if item.Input == "date" && !inputShows("date", fill.Value) {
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

// TypedFill keeps what the user typed as it was. Whether the value is acceptable
// is decided when it is saved; a value the input cannot show is named in the note,
// because the browser would drop it without a word.
func TypedFill(item Item, value string) Fill {
	fill := Fill{Value: value, Checked: value == "true", Multiline: strings.ContainsAny(value, "\r\n"), Note: "入力した値"}
	if len(item.Values) > 0 && value != "" && !slices.Contains(item.Values, value) {
		fill.Note = "入力した値 " + value + " は選択肢にありません"
	} else if !fill.Multiline && !inputShows(item.Input, value) {
		fill.Note = "入力した値 " + value + " はこの欄に入れられません"
	}
	return fill
}

// InitialFill is the value the attribute declares for a new entry. A value the
// input cannot show is named in the note and not put in.
func InitialFill(item Item, value string) Fill {
	fill := TypedFill(item, value)
	if fill.Note != "入力した値" {
		return Fill{Note: "初期値 " + value + " をこの欄に入れられません"}
	}
	fill.Note = "初期値"
	return fill
}

var (
	htmlNumber = regexp.MustCompile(`^-?([0-9]+|[0-9]*\.[0-9]+)([eE][-+]?[0-9]+)?$`)
	htmlMoment = regexp.MustCompile(`^([0-9]{4,})-([0-9]{2}-[0-9]{2})([T ]([0-9]{2}:[0-9]{2})(:[0-5][0-9](\.[0-9]{1,3})?)?)?$`)
)

// inputShows reports whether the browser keeps the text in an input of this type.
func inputShows(input, value string) bool {
	if value == "" {
		return true
	}
	switch input {
	case "number":
		_, err := strconv.ParseFloat(value, 64)
		return err == nil && htmlNumber.MatchString(value)
	case "date", "datetime-local":
		parts := htmlMoment.FindStringSubmatch(value)
		if parts == nil || (parts[3] == "") != (input == "date") {
			return false
		}
		// shortcut: the browser's calendar ends within the year 275760, which is refused as a whole.
		year, err := strconv.Atoi(parts[1])
		if err != nil || year < 1 || year >= 275760 {
			return false
		}
		// time.Parse reads a year of four digits; the calendar repeats every 400 years.
		_, err = time.Parse("2006-01-02 15:04", fmt.Sprintf("%d-%s %s", 2000+year%400, parts[2], cmp.Or(parts[4], "00:00")))
		return err == nil
	case "checkbox":
		return value == "true" || value == "false"
	}
	return true
}
