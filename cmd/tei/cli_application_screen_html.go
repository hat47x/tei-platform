package main

import (
	"bytes"
	"fmt"
	"html/template"
	"os"

	"tei/internal/operations"
)

// applicationScreenHTML lays out one generated application screen. It is a
// template over the markup model, so the document carries nothing the model does
// not carry: every control, outcome and rule came from an operation form.
var applicationScreenHTML = template.Must(template.New("application-screen").Parse(`<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<title>{{.Title}}</title>
<style>
body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;max-width:56rem;margin:2rem auto;padding:0 1rem;line-height:1.55}
h1{font-size:1.3rem;margin-bottom:.25rem}
h2{font-size:1.05rem;margin:1.5rem 0 .5rem}
h3{font-size:.95rem;margin:1rem 0 .35rem;font-weight:600}
nav a{margin-right:.75rem}
form{margin:.5rem 0 1rem}
label{display:grid;grid-template-columns:12rem 1fr;align-items:center;gap:.75rem;margin:.25rem 0}
label span{text-align:right}
input,select,textarea{max-width:26rem;padding:.3rem}
textarea{font-family:ui-monospace,Menlo,Consolas,monospace}
.outcomes{color:#444;font-size:.9rem}
.rules{color:#444;font-size:.9rem}
.unplaced{border-left:3px solid #b58900;padding:.4rem .75rem;background:rgba(181,137,0,.08);font-size:.9rem}
.note{background:rgba(127,127,127,.12);padding:.5rem .75rem;border-radius:.35rem;font-size:.85rem;margin-top:2rem}
</style>
</head>
<body>
<h1>{{.Title}}</h1>
{{if .Links}}<nav>{{range .Links}}<a href="{{.Href}}">{{.Label}}</a>{{end}}</nav>{{end}}
{{range .Sections}}
<section>
<h2>{{.Heading}}</h2>
{{range .Forms}}
<h3>{{.Heading}}</h3>
<form method="{{.Method}}" action="{{.Action}}" id="{{.OperationID}}">
{{range .Controls}}<label><span>{{.Label}}</span>{{if eq .Kind "detail-set"}}<textarea name="{{.Name}}" rows="4"{{if .Required}} required{{end}}{{if .ReadOnly}} readonly{{end}}></textarea>{{else if .Values}}<select name="{{.Name}}"{{if .Required}} required{{end}}{{if .ReadOnly}} disabled{{end}}>{{range .Values}}<option value="{{.}}">{{.}}</option>{{end}}</select>{{else}}<input name="{{.Name}}" type="{{.Kind}}"{{if .Required}} required{{end}}{{if .ReadOnly}} readonly{{end}}>{{end}}</label>
{{end}}</form>
{{if .Outcomes}}<p class="outcomes">確定結果: {{range .Outcomes}}<code>{{.}}</code> {{end}}</p>{{end}}
{{if .Rules}}<p class="rules">規則: {{range .Rules}}<code>{{.}}</code> {{end}}</p>{{end}}
{{end}}
</section>
{{end}}
{{range .Unplaced}}<p class="unplaced">配置できなかった操作 <code>{{.Operation}}</code> ({{.Kind}}): {{.Reason}}</p>
{{end}}
<div class="note">この画面は操作契約から生成した表示です。保存・権限・確定結果は操作の契約と Provider が決め、画面は実行権限を持ちません。フォームの送信先は操作の識別子で、动作可能なエンドポイントの存在を意味しません。</div>
</body>
</html>
`))

// writeApplicationScreenHTML prints the generated document.
func writeApplicationScreenHTML(markup operations.ScreenMarkup) error {
	var buf bytes.Buffer
	if err := applicationScreenHTML.Execute(&buf, markup); err != nil {
		return err
	}
	_, err := os.Stdout.Write(buf.Bytes())
	return err
}

// writeApplicationScreenHTMLFile writes the generated document to a file.
func writeApplicationScreenHTMLFile(markup operations.ScreenMarkup, outPath string) error {
	var buf bytes.Buffer
	if err := applicationScreenHTML.Execute(&buf, markup); err != nil {
		return err
	}
	if outPath == "" {
		return fmt.Errorf("the output path is empty")
	}
	return os.WriteFile(outPath, buf.Bytes(), 0o644)
}
