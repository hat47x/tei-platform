package main

import (
	"bytes"
	"fmt"
	"html/template"
	"io"
	"slices"
	"sort"
	"strings"
)

// destinationReadHTML is the self-contained page `tei view -environment
// -format html` returns: one row block per detail row, each answered rule
// printed beside it. It exists because plan/NOW.md's road item 2 asks for the
// per-row answers to be visible in a browser rather than only in JSON or a
// terminal (#1119, #2586).
//
// The page is a rendering of the same destinationRead the text and JSON forms
// print. It adds no rule, no coverage claim and no value: every answer and
// every undecided reason comes from the read.
var destinationReadTemplate = template.Must(template.New("destination-read").Parse(`<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>TEI view -environment — {{.Read.Pattern}}</title>
<style>
:root{color-scheme:light dark;font-family:system-ui,-apple-system,"Segoe UI",sans-serif}
body{margin:0;line-height:1.55}
main{max-width:72rem;margin:0 auto;padding:2rem 1.5rem 4rem}
h1{font-size:1.35rem;margin-bottom:.25rem}
h2{font-size:1.05rem;margin-top:2rem}
.meta{display:grid;grid-template-columns:repeat(auto-fit,minmax(14rem,1fr));gap:.35rem 1.25rem;margin:1rem 0}
.meta span{color:#666;font-variant-numeric:tabular-nums}
/* The answers table can be wider than a telephone. The wrapper scrolls it
   sideways instead of widening the page, so the row key and the coverage
   statement stay in place while the reader moves along the answers. */
.scroll{overflow-x:auto;-webkit-overflow-scrolling:touch}
table{width:100%;border-collapse:collapse;margin-top:.75rem}
th,td{border:1px solid #bbb;padding:.35rem .6rem;text-align:left;vertical-align:top;font-size:.9rem}
th{background:rgba(127,127,127,.12)}
tr.answer-satisfied td:first-child{font-weight:600}
.empty{color:#666;font-style:italic}
td.null{color:#888;font-style:italic}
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
<p class="empty">{{.Read.Application}}</p>
<div class="meta">
<span>relation: {{.Read.Relation}}</span>
<span>environment: {{.Read.Environment}}</span>
<span>coverage: {{.Read.Coverage}}</span>
{{if .Read.CoverageReason}}<span>coverage reason: {{.Read.CoverageReason}}</span>{{end}}
{{if .Read.CoverageBasis}}<span>coverage basis: {{.Read.CoverageBasis}}</span>{{end}}
<span>rows: {{len .Read.Rows}}</span>
</div>
{{if .Declaration}}<p><strong>declaration:</strong> {{.Declaration}}</p>{{end}}
{{if .Rows}}
<h2>行ごとの値と答え</h2>
{{range .Rows}}
<h3>{{.Key}}</h3>
{{if .Values}}
<div class="scroll">
<table>
<thead><tr>{{range .ValueColumns}}<th>{{.}}</th>{{end}}</tr></thead>
<tbody>
<tr>{{range .Values}}{{if .Null}}<td class="null">NULL</td>{{else}}<td>{{.Text}}</td>{{end}}{{end}}</tr>
</tbody>
</table>
</div>
{{end}}
{{if .Answers}}
<div class="scroll">
<table>
<thead><tr><th>rule</th><th>answer</th><th>reason</th></tr></thead>
<tbody>
{{range .Answers}}<tr class="answer-{{.Class}}"><td>{{.Rule}}</td><td>{{.Answer}}</td><td>{{.Reason}}</td></tr>
{{end}}</tbody>
</table>
</div>
{{else if not .Decisions}}<p class="empty">この行に答えはない。</p>{{end}}
{{if .Decisions}}
<div class="scroll">
<table>
<thead><tr><th>decision</th><th>outcome</th><th>answer</th><th>reason</th></tr></thead>
<tbody>
{{range .Decisions}}<tr><td>{{.Operator}}</td><td>{{.Outcome}}</td><td>{{.Answer}}</td><td>{{.Reason}}</td></tr>
{{end}}</tbody>
</table>
</div>
{{end}}
{{end}}
{{else}}<p class="empty">明細の行はない。</p>{{end}}
{{if .RelationAnswers}}
<h2>関係全体の答え</h2>
<div class="scroll">
<table>
<thead><tr><th>rule</th><th>answer</th><th>reason</th></tr></thead>
<tbody>
{{range .RelationAnswers}}<tr class="answer-{{.Class}}"><td>{{.Rule}}</td><td>{{.Answer}}</td><td>{{.Reason}}</td></tr>
{{end}}</tbody>
</table>
</div>
{{end}}
{{if .NotAsked}}
<h2>尋ねなかった規則</h2>
<ul>{{range .NotAsked}}<li><code>{{.Rule}}</code>: {{.Reason}}</li>{{end}}</ul>
{{end}}
{{if .NotDerived}}
<h2>宣言した規則から導かなかった入力</h2>
<ul>{{range .NotDerived}}<li><code>{{.Operator}}</code> の <code>{{.Input}}</code>: {{.Reason}}</li>{{end}}</ul>
{{end}}
{{if .NotApplied}}
<h2>当てなかった決定</h2>
<p>この読みは決定表ごとに独立に当てるため、次の決定には当てていない。当てなかったことは、その決定が一致したことではない。</p>
<ul>{{range .NotApplied}}<li><code>{{.Operator}}</code>: {{.Reason}}</li>{{end}}</ul>
{{end}}
</main>
</body>
</html>
`))

// destinationReadPage is the template's data: the read plus the rule answers
// already ordered, so the template holds no logic and a test can compare the
// rendered page against the read.
type destinationReadPage struct {
	Read            destinationRead
	Rows            []destinationReadRowPage
	RelationAnswers []destinationReadAnswerPage
	Declaration     string
	NotAsked        []browseReadPageNotAsked
	// NotApplied are the decision tables this read did not apply, ordered by
	// operator, so the page states the same set the text form does (§84).
	NotApplied []destinationDecisionNotApplied
	// NotDerived are the inputs of the applied decisions that were not derived
	// from the rules their table declares.
	NotDerived []destinationDecisionNotApplied
}

type destinationReadRowPage struct {
	Key string
	// Values are the columns the read carried for this row, in the order the
	// relation's attributes are declared. They are what a reader came for; the
	// answers below are about the values, not instead of them.
	Values       []browseReadPageCell
	ValueColumns []string
	Answers      []destinationReadAnswerPage
	// Decisions are what each applied decision table made of this row, ordered
	// by operator.
	Decisions []destinationReadDecisionPage
}

type destinationReadDecisionPage struct {
	Operator string
	Outcome  string
	Answer   string
	Reason   string
}

type destinationReadAnswerPage struct {
	Rule   string
	Answer string
	Reason string
	// Class is "satisfied", "not-satisfied", "undecided" or "other", taken
	// from the answer the evaluation recorded. It exists for styling only and
	// is never inferred from the reason.
	Class string
}

func destinationReadPageOf(read destinationRead) destinationReadPage {
	page := destinationReadPage{Read: read}
	if read.Declaration != nil {
		// A binding that states both "every row" and "only some rows" is
		// self-contradictory. The static validator rejects it, but this path
		// runs no validator, so the page must not pick one side and hide the
		// other: printing only the relation would read as a clean declaration
		// when the binding contradicts itself. The text form says the same
		// thing, and both renderings of one read must agree.
		var declared string
		switch {
		case read.Declaration.CoversRelation != "" && read.Declaration.CoversSome:
			declared = "covers " + string(read.Declaration.CoversRelation) + " and covers some (contradictory)"
		case read.Declaration.CoversRelation != "":
			declared = "covers " + string(read.Declaration.CoversRelation)
		default:
			declared = "covers some"
		}
		checked := "unchecked"
		if read.Declaration.Checked {
			checked = "checked"
		}
		page.Declaration = declared + " (" + checked + ")"
	}
	// The columns a row carries, in the order the relation declares its
	// attributes. They are read once, from the first row that holds them, so
	// every row shows the same columns in the same order.
	var valueColumns []string
	for _, row := range read.Rows {
		if len(row.Fields) > 0 {
			for attribute := range row.Fields {
				valueColumns = append(valueColumns, string(attribute))
			}
			sort.Strings(valueColumns)
			break
		}
	}
	keys := make([]string, 0, len(read.Rows))
	for _, row := range read.Rows {
		keys = append(keys, row.Key)
	}
	sort.Strings(keys)
	rowsByID := map[string]destinationRow{}
	for _, row := range read.Rows {
		rowsByID[row.Key] = row
	}
	for _, key := range keys {
		page.Rows = append(page.Rows, destinationReadRowPage{
			Key:          key,
			Values:       destinationReadValues(rowsByID[key], valueColumns),
			ValueColumns: valueColumns,
			Answers:      destinationReadAnswers(read.PerRow[key], read.PerRowUndecided[key]),
			Decisions:    destinationReadDecisions(read.DecisionPerRow[key]),
		})
	}
	page.RelationAnswers = destinationReadAnswers(read.PerRelation, read.PerRelationUndecided)
	notAsked := make([]string, 0, len(read.NotAsked))
	for id := range read.NotAsked {
		notAsked = append(notAsked, id)
	}
	sort.Strings(notAsked)
	for _, id := range notAsked {
		page.NotAsked = append(page.NotAsked, browseReadPageNotAsked{Rule: id, Reason: read.NotAsked[id]})
	}
	for _, table := range read.DecisionTables {
		for _, input := range table.Inputs {
			if input.DerivationNotUsed != "" {
				page.NotDerived = append(page.NotDerived, destinationDecisionNotApplied{Operator: table.Operator, Input: input.Name, Reason: input.DerivationNotUsed})
			}
		}
	}
	// The decision tables this read did not apply are ordered by operator, the
	// same order the text form prints, so both renderings of one read agree.
	if len(read.DecisionNotApplied) > 0 {
		page.NotApplied = append(page.NotApplied, read.DecisionNotApplied...)
		sort.Slice(page.NotApplied, func(i, j int) bool {
			return page.NotApplied[i].Operator < page.NotApplied[j].Operator
		})
	}
	return page
}

// destinationReadValues renders one row's values, in the column order the page
// declared. A field the read did not fetch is written as such, and a field that
// holds no value is written as NULL: neither is the empty string, and a page
// that shows an empty cell for both would let a reader believe a value it never
// saw.
func destinationReadValues(row destinationRow, columns []string) []browseReadPageCell {
	values := make([]browseReadPageCell, 0, len(columns))
	for _, column := range columns {
		field, held := row.Fields[column]
		if !held {
			values = append(values, browseReadPageCell{Text: "not fetched"})
			continue
		}
		if field.State == "null" || field.Value == nil {
			values = append(values, browseReadPageCell{Text: "NULL", Null: true})
			continue
		}
		text := ""
		switch value := field.Value.(type) {
		case string:
			text = value
		case []byte:
			text = string(value)
		default:
			text = fmt.Sprint(value)
		}
		values = append(values, browseReadPageCell{Text: text})
	}
	return values
}

// destinationReadAnswers orders the union of the answered and the undecided
// rules. A rule that has only a reason is reported as undecided, not as a blank
// answer, for the same reason the text form does so: silence would read as
// satisfied.
func destinationReadAnswers(answered, undecided map[string]string) []destinationReadAnswerPage {
	seen := map[string]bool{}
	rules := make([]string, 0, len(answered)+len(undecided))
	for rule := range answered {
		if !seen[rule] {
			seen[rule] = true
			rules = append(rules, rule)
		}
	}
	for rule := range undecided {
		if !seen[rule] {
			seen[rule] = true
			rules = append(rules, rule)
		}
	}
	sort.Strings(rules)
	answers := make([]destinationReadAnswerPage, 0, len(rules))
	for _, rule := range rules {
		answer := answered[rule]
		reason := undecided[rule]
		if answer == "" && reason != "" {
			answer = "undecided"
		}
		answers = append(answers, destinationReadAnswerPage{
			Rule:   rule,
			Answer: answer,
			Reason: reason,
			Class:  destinationReadAnswerClass(answer),
		})
	}
	return answers
}

// destinationReadDecisions orders one row's decisions by operator. The outcome
// has its own cell, so an answer that happens to read "undecided" is not taken
// for a row the decision could not answer.
func destinationReadDecisions(decided map[string]destinationDecisionAnswer) []destinationReadDecisionPage {
	decisions := make([]destinationReadDecisionPage, 0, len(decided))
	for operator, decision := range decided {
		var reasons []string
		if len(decision.Rows) != 0 {
			reasons = append(reasons, "rows "+joinDecisionRows(decision.Rows))
		}
		// A derived input is no item the Query could return, so its reason is the
		// rule below and not a missing read.
		unread := slices.DeleteFunc(slices.Clone(decision.Unread), func(name string) bool {
			return slices.ContainsFunc(decision.Derived, func(input decisionDerivedReport) bool { return input.Input == name })
		})
		if len(unread) != 0 {
			reasons = append(reasons, "not read: "+strings.Join(unread, ", "))
		}
		if len(decision.Missing) != 0 {
			reasons = append(reasons, "no value: "+strings.Join(decision.Missing, ", "))
		}
		for _, input := range decision.Derived {
			if input.Undecided != "" {
				reasons = append(reasons, input.Input+" not derived: "+input.Undecided)
				continue
			}
			reasons = append(reasons, input.Input+" = "+input.Value+" by "+strings.Join(input.Rules, ", "))
		}
		decisions = append(decisions, destinationReadDecisionPage{
			Operator: operator,
			Outcome:  decision.Outcome,
			Answer:   decision.Answer,
			Reason:   strings.Join(reasons, "; "),
		})
	}
	sort.Slice(decisions, func(i, j int) bool { return decisions[i].Operator < decisions[j].Operator })
	return decisions
}

func destinationReadAnswerClass(answer string) string {
	switch answer {
	case "satisfied":
		return "satisfied"
	case "not-satisfied":
		return "not-satisfied"
	case "undecided":
		return "undecided"
	}
	return "other"
}

// writeDestinationReadHTML renders the page. Every value goes through
// html/template, so a rule name or a field value from the Workspace cannot
// become markup.
func writeDestinationReadHTML(out io.Writer, read destinationRead) (int, error) {
	var buf bytes.Buffer
	if err := destinationReadTemplate.Execute(&buf, destinationReadPageOf(read)); err != nil {
		return 2, fmt.Errorf("render view -environment as HTML: %w", err)
	}
	if _, err := out.Write(buf.Bytes()); err != nil {
		return 2, err
	}
	return 0, nil
}
