package main

import (
	"bytes"
	"fmt"
	"html/template"
	"io"
	"sort"
)

// browseReadTemplate is the page `tei view -environment -format html` returns
// for a browse Pattern.
//
// It renders the same browseRead the text and JSON forms print. It adds no
// rule and no coverage: the partial coverage and the reason for it are on the
// page, because a table of rows with no statement about its completeness is
// the reading this page exists to prevent.
var browseReadTemplate = template.Must(template.New("browse-read").Parse(`<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>TEI view -environment - {{.Read.Pattern}}</title>
<style>
:root{color-scheme:light dark;font-family:system-ui,-apple-system,"Segoe UI",sans-serif}
body{margin:0;line-height:1.55}
main{max-width:72rem;margin:0 auto;padding:2rem 1.5rem 4rem}
h1{font-size:1.35rem;margin-bottom:.25rem}
h2{font-size:1.05rem;margin-top:2rem}
.meta{display:grid;grid-template-columns:repeat(auto-fit,minmax(14rem,1fr));gap:.35rem 1.25rem;margin:1rem 0}
.meta span{color:#666;font-variant-numeric:tabular-nums}
.coverage{border-left:4px solid #b8860b;padding:.5rem .9rem;margin:1rem 0;background:rgba(184,134,11,.08)}
.omitted{border-left:4px solid #a93226;padding:.5rem .9rem;margin:1rem 0;background:rgba(169,50,38,.08)}
/* A list can be wider than a telephone. The wrapper scrolls the table
   sideways instead of letting the whole page grow, so the header, the
   coverage statement and the page title stay where the reader put them. */
.scroll{overflow-x:auto;-webkit-overflow-scrolling:touch}
table{width:100%;border-collapse:collapse;margin-top:.75rem}
th,td{border:1px solid #bbb;padding:.35rem .6rem;text-align:left;vertical-align:top;font-size:.9rem}
th{background:rgba(127,127,127,.12)}
.answer-satisfied{color:#186a3b;font-weight:600}
.answer-not-satisfied{color:#a93226;font-weight:600}
.answer-undecided{color:#7d6608;font-weight:600}
.empty{color:#666;font-style:italic}
.select code{white-space:pre-wrap}
.reason{display:block;color:#666;font-size:.8rem}
@media (max-width:640px){
main{padding:1rem .75rem 3rem}
h1{font-size:1.2rem}
.meta{grid-template-columns:1fr;gap:.2rem}
th,td{padding:.3rem .45rem;font-size:.85rem}
}
</style>
</head>
<body>
<main>
<h1>{{.Read.Pattern}}</h1>
<div class="meta">
<span>application: {{.Read.Application}}</span>
<span>environment: {{.Read.Environment}}</span>
<span>query: {{.Read.Query}}</span>
<span>data: {{.Read.Data}}</span>
<span>relation: {{.Read.Relation}}</span>
<span>rows: {{len .Read.Rows}}</span>
</div>
<div class="coverage"><strong>coverage: {{.Read.Coverage}}</strong> — {{.Read.CoverageWhy}}</div>
{{if .Read.RowsOmitted}}
<div class="omitted" id="rows-omitted"><strong>{{.Read.RowsOmitted}} of {{.Read.RowsRead}} rows are not printed</strong> — this page keeps {{.Read.RowsPrinted}} rows (limit {{.Read.RowLimit}}). The rows the Query returned were read; only their printing is capped.</div>
{{end}}

{{if .Read.Rows}}
<div class="scroll">
<table>
<thead><tr><th>key</th>{{range .Columns}}<th>{{.}}</th>{{end}}{{range .Rules}}<th>{{.}}</th>{{end}}{{if .Read.Selections}}<th>new entry</th>{{end}}</tr></thead>
<tbody>
{{range .Rows}}<tr><td>{{.Key}}</td>{{range .Cells}}<td{{if .Null}} class="null"{{end}}>{{.Text}}</td>{{end}}{{range .Answers}}<td class="answer-{{.Class}}">{{.Answer}}{{if .Reason}}<span class="reason">{{.Reason}}</span>{{end}}</td>{{end}}{{if $.Read.Selections}}<td>{{range .Selections}}<div class="select"><code>-pattern {{.Pattern}}</code>{{range $name, $value := .Inputs}} <code>-input {{$name}}={{$value}}</code>{{end}}{{if .Reason}}<span class="reason">{{.Reason}}</span>{{end}}</div>{{end}}</td>{{end}}</tr>
{{end}}</tbody>
</table>
</div>
{{else}}<p class="empty">No rows.</p>{{end}}
{{if .NotAsked}}
<h2>Not asked</h2>
<ul>{{range .NotAsked}}<li><code>{{.Rule}}</code>: {{.Reason}}</li>{{end}}</ul>
{{end}}
</main>
</body>
</html>
`))

type browseReadPage struct {
	Read     browseRead
	Columns  []string
	Rules    []string
	Rows     []browseReadPageRow
	NotAsked []browseReadPageNotAsked
}

type browseReadPageRow struct {
	Key        string
	Cells      []browseReadPageCell
	Answers    []destinationReadAnswerPage
	Selections []browseSelection
}

// browseReadPageCell is one value of one row, in the column order the Query
// declared. A value the row does not hold is not an empty cell: it is marked
// so that "no value" and "the empty string" do not read the same.
type browseReadPageCell struct {
	Text string
	Null bool
}

type browseReadPageNotAsked struct {
	Rule   string
	Reason string
}

func browseReadPageOf(read browseRead) browseReadPage {
	rules := browseReadRuleIDs(read)
	page := browseReadPage{Read: read}
	for _, rule := range rules {
		page.Rules = append(page.Rules, string(rule))
	}
	for _, column := range read.Columns {
		page.Columns = append(page.Columns, string(column))
	}
	for _, row := range read.Rows {
		cells := make([]browseReadPageCell, 0, len(read.Columns))
		for _, column := range read.Columns {
			cells = append(cells, browseReadCellOf(row.Fields[string(column)]))
		}
		answers := make([]destinationReadAnswerPage, 0, len(rules))
		for _, rule := range rules {
			answer := read.PerRow[row.Key][string(rule)]
			reason := read.PerRowUndecided[row.Key][string(rule)]
			if answer == "" {
				answer = "not answered"
			}
			answers = append(answers, destinationReadAnswerPage{
				Rule:   string(rule),
				Answer: answer,
				Reason: reason,
				Class:  destinationReadAnswerClass(answer),
			})
		}
		page.Rows = append(page.Rows, browseReadPageRow{Key: row.Key, Cells: cells, Answers: answers, Selections: read.Selections[row.Key]})
	}
	ids := make([]string, 0, len(read.NotAsked))
	for id := range read.NotAsked {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		page.NotAsked = append(page.NotAsked, browseReadPageNotAsked{Rule: id, Reason: read.NotAsked[id]})
	}
	return page
}

// browseReadCellOf renders one value of a row. A field that was not fetched is
// written as such, and a field that holds no value is written as NULL: neither
// is the empty string, and a list that shows an empty cell for both would let
// a reader believe a value it never saw.
func browseReadCellOf(field destinationField) browseReadPageCell {
	switch field.State {
	case "not-fetched":
		return browseReadPageCell{Text: "not fetched"}
	case "null":
		return browseReadPageCell{Text: "NULL", Null: true}
	}
	switch value := field.Value.(type) {
	case nil:
		return browseReadPageCell{Text: "NULL", Null: true}
	case string:
		return browseReadPageCell{Text: value}
	case []byte:
		return browseReadPageCell{Text: string(value)}
	default:
		return browseReadPageCell{Text: fmt.Sprint(value)}
	}
}

// writeBrowseReadHTML renders the page. Every value goes through
// html/template, so a rule name or a field value from the Workspace cannot
// become markup.
func writeBrowseReadHTML(out io.Writer, read browseRead) (int, error) {
	var buf bytes.Buffer
	if err := browseReadTemplate.Execute(&buf, browseReadPageOf(read)); err != nil {
		return 2, fmt.Errorf("render view -environment -format html: %w", err)
	}
	if _, err := out.Write(buf.Bytes()); err != nil {
		return 2, err
	}
	return 0, nil
}
