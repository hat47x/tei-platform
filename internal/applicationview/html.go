package applicationview

import (
	"bytes"
	"html/template"
)

var htmlTemplate = template.Must(template.New("application-view").Parse(`<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
{{if .SemanticFingerprint}}<meta name="tei-semantic-fingerprint" content="{{.SemanticFingerprint}}">{{end}}
<title>{{.Pattern}}</title>
<style>
body{font-family:system-ui,sans-serif;max-width:52rem;margin:2rem auto;padding:0 1rem;color:#222}
h1{font-size:1.35rem;margin-bottom:.25rem}
small{font-weight:normal;color:#666}
.entry{display:grid;grid-template-columns:14rem 1fr;gap:.35rem 1rem;align-items:center;margin:.4rem 0}
.entry label{text-align:right;color:#333}
.entry input{max-width:24rem;padding:.25rem}
.lookup{grid-column:2;color:#666;font-size:.85rem}
.actions{display:flex;gap:.5rem;margin-top:1rem}
.command{margin:.5rem 0;font-size:.9rem}
nav{margin-top:2rem;border-top:1px solid #ddd;padding-top:1rem}
</style>
</head>
<body>
<h1>{{.Pattern}} <small>({{.Kind}})</small></h1>
<p>data: {{.Data}}</p>
{{if .Entry}}<p class="entry-note">{{.Entry}}</p>{{end}}
{{if .Packages}}<p>packages: {{range .Packages}}{{.ID}} ^{{.Version}} {{end}}</p>{{end}}
<form>
{{range .Items}}<div class="entry">
<label for="{{.Attribute}}">{{.Label}}</label>
{{if $.Entry}}{{template "entry-input" .}}{{else if .Values}}<select id="{{.Attribute}}" name="{{.Attribute}}"{{if .Immutable}} disabled{{end}}>{{range .Values}}<option value="{{.}}">{{.}}</option>{{end}}</select>{{else}}<input id="{{.Attribute}}" name="{{.Attribute}}" type="{{.Input}}"{{if and .Required (ne .Input "checkbox")}} required{{end}}{{if or .Immutable .Lookup}} readonly{{end}}>{{end}}
{{if .Lookup}}<span class="lookup">参照: {{.Lookup.Pattern}} → {{.Lookup.TargetAttribute}} ({{.Lookup.TargetType}}){{range .Lookup.Outputs}}<br>写す: {{.SourceAttribute}} → {{.Item}}{{end}}</span>{{end}}
</div>
{{end}}{{if .Commands}}<div class="actions">{{range .Commands}}<button type="button" data-capability="{{.Capability}}">{{.Label}}</button>{{end}}</div>
{{range .Commands}}<details class="command"><summary>{{.Label}}</summary>
{{if .Inputs}}<p>入力: {{range .Inputs}}{{.Name}} ({{.Type}}){{if .Attribute}} ← {{.Label}}{{end}} {{end}}</p>{{end}}
{{if .Outcomes}}<p>結末: {{range .Outcomes}}{{.Name}} → {{.Payload}} {{end}}</p>{{end}}
{{if .Effect}}<p>効果: {{.Effect.Kind}} {{.Effect.Data}}</p>{{end}}
</details>{{end}}{{end}}</form>
{{if .Unused}}<section><h2>未使用の属性</h2><ul>{{range .Unused}}<li>{{.Label}} ({{.Type}})</li>{{end}}</ul></section>{{end}}
{{if .Hooks}}<section><h2>フック</h2><ul>{{range .Hooks}}<li>{{.Phase}}:{{if .Scope}} scope {{.Scope}}{{end}}{{if .Rows}} rows from query {{.Rows.Query}}{{end}}{{range .Reads}} reads {{.}}{{end}}{{range .Uses}} uses {{.}}{{end}}{{range .Produces}} produces {{.}}{{end}}{{if .Failure}} on-failure {{.Failure}}{{end}}</li>{{end}}</ul></section>{{end}}
{{if .Navigations}}<nav>
<h2>遷移元</h2>
<ul>{{range .Navigations}}<li>{{.From}} ({{.Kind}}){{if .Data}} — data: {{.Data}}{{end}}</li>{{end}}</ul>
</nav>{{end}}
</body>
</html>
`))

// RenderHTMLは、解決済みの対話ビューを、自己完結したHTMLのフォームへ投影する。
// 表示名・入力部品・参照先はViewが持つ解決結果を使い、ここで意味を推測しない。
func RenderHTML(view View) (string, error) {
	var buf bytes.Buffer
	if err := htmlTemplate.Execute(&buf, view); err != nil {
		return "", err
	}
	return buf.String(), nil
}
