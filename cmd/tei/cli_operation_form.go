package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"os"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// operationFormHTML renders one derived form. It is a projection of the
// operation contract, not a product screen generator: the markup is generic and
// the meaning comes only from the fields, rules and outcomes the contract
// carries.
var operationFormHTML = template.Must(template.New("operation-form").Parse(`<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<title>{{.Title}}</title>
<style>
body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;max-width:46rem;margin:2rem auto;padding:0 1rem;line-height:1.55}
h1{font-size:1.3rem;margin-bottom:.25rem}
small{color:#666;font-weight:normal}
.meta{color:#666;font-size:.85rem;margin:.5rem 0 1.25rem}
form{display:grid;gap:.6rem;margin-bottom:1.5rem}
label{display:grid;grid-template-columns:11rem 1fr;align-items:center;gap:.75rem}
label span{text-align:right}
input,select{padding:.3rem;max-width:22rem}
section{margin-top:1.5rem;border-top:1px solid #ddd;padding-top:.75rem}
section h2{font-size:1rem;margin:.25rem 0 .5rem}
ul{margin:.25rem 0 .25rem 1.25rem}
code{font-size:.85rem}
.note{background:rgba(127,127,127,.12);padding:.5rem .75rem;border-radius:.35rem;font-size:.85rem}
</style>
</head>
<body>
<h1>{{.Title}} <small>({{.Operation}})</small></h1>
<p class="meta">kind: {{.Kind}} / target: {{.Target}} / effect: {{.Effect}}{{if .UpdateScope}}{{if not .UpdateScope.Derived}} / update scope: 未導出（{{.UpdateScope.Reason}}）{{end}}{{end}}</p>
<form>
{{range .Fields}}{{if eq .Control "detail-set"}}<div class="entry"><label><span>{{.Label}}</span><textarea name="{{.Name}}" rows="4"{{if .Required}} required{{end}}{{if .ReadOnly}} readonly{{end}}></textarea></label><small>明細の集合（{{.Type}}）</small></div>{{else}}<label><span>{{.Label}}</span>{{if .Values}}<select name="{{.Name}}"{{if .Required}} required{{end}}{{if .ReadOnly}} disabled{{end}}{{if .Key}} title="業務キー"{{end}}><option value="" selected{{if .Required}} disabled{{end}}>未選択</option>{{range .Values}}<option value="{{.}}">{{.}}</option>{{end}}</select>{{else}}<input name="{{.Name}}" type="{{.Control}}"{{if and .Required (ne .Control "checkbox")}} required{{end}}{{if .ReadOnly}}{{if eq .Control "checkbox"}} disabled{{else}} readonly{{end}}{{end}}{{if .Key}} title="業務キー"{{end}}>{{end}}</label>{{end}}
{{end}}
</form>
<div class="note">この画面は操作契約から導出した表示です。保存・権限・確定結果は操作の契約と Provider が決め、画面は実行権限を持ちません。</div>
{{if .DetailSet}}<section><h2>明細の保存</h2><ul><li>関係: <code>{{.DetailSet.Relation}}</code> → <code>{{.DetailSet.Target}}</code></li><li>同時変更の防具: {{if eq .DetailSet.Guard "not-derived"}}<strong>未導出</strong>（{{.DetailSet.GuardReason}}）{{else}}{{.DetailSet.Guard}}{{end}}</li><li>確定記録: {{if .DetailSet.Receipt}}あり{{else}}<strong>未導出</strong>（{{.DetailSet.ReceiptReason}}）{{end}}</li>{{range .DetailSet.Rules}}<li>規則: <code>{{.ID}}</code> [{{.Kind}}]</li>{{end}}</ul></section>{{end}}
{{if .Actions}}<section><h2>確定結果</h2><ul>{{range .Actions}}<li><code>{{.Outcome}}</code> — {{.Message}}</li>{{end}}</ul></section>{{end}}
{{if .Messages}}<section><h2>規則</h2><ul>{{range .Messages}}<li><code>{{.Rule}}</code> [{{.Kind}}]</li>{{end}}</ul></section>{{end}}
{{if .BusinessKey}}<section><h2>業務キー</h2><ul>{{range .BusinessKey}}<li><code>{{.}}</code></li>{{end}}</ul></section>{{end}}
{{if .ReadPreconditions}}<section><h2>読み取り前提（表示行から供給）</h2><ul>{{range .ReadPreconditions}}<li><code>{{.Name}}</code> [{{.Role}}]{{if .Required}} 必須{{end}}{{if .Attribute}} / <code>{{.Attribute}}</code>{{end}}{{if .Fields}} / <code>{{range $i, $name := .Fields}}{{if $i}}, {{end}}{{$name}}{{end}}</code>{{end}}</li>{{end}}</ul></section>{{end}}
</body>
</html>
`))

// runOperationFormCommand prints the screen-facing form derived from one
// operation contract. The form is read-only and carries no execution authority.
func runOperationFormCommand(workspacePath, applicationID, operationID, format, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("operation-form requires -workspace")
	}
	if operationID == "" {
		return fmt.Errorf("operation-form requires -operation")
	}
	if applicationID == "" {
		return fmt.Errorf("operation-form requires -application")
	}
	switch format {
	case "", "json", "html":
	default:
		return fmt.Errorf("operation-form -format supports json or html, not %q", format)
	}
	// A CLI spelling error must not panic after reading a Workspace.
	application, err := core.ParseCanonicalID(applicationID)
	if err != nil {
		return fmt.Errorf("operation-form -application: %w", err)
	}
	operation, err := core.ParseCanonicalID(operationID)
	if err != nil {
		return fmt.Errorf("operation-form -operation: %w", err)
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return err
	}
	form, err := operations.BuildOperationForm(loaded.World, application, operation)
	if err != nil {
		return err
	}
	if outPath == "" {
		if format == "html" {
			var buf bytes.Buffer
			if err := operationFormHTML.Execute(&buf, form); err != nil {
				return err
			}
			_, err := os.Stdout.Write(buf.Bytes())
			return err
		}
		writeJSON(form)
		return nil
	}
	var payload []byte
	if format == "html" {
		var buf bytes.Buffer
		if err := operationFormHTML.Execute(&buf, form); err != nil {
			return err
		}
		payload = buf.Bytes()
	} else {
		encoded, err := json.MarshalIndent(form, "", "  ")
		if err != nil {
			return err
		}
		payload = append(encoded, byte(10))
	}
	return os.WriteFile(outPath, payload, 0o644)
}
