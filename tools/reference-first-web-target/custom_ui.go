//go:build !tei_repair_only && !tei_api_only

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

type customSubmitPageData struct {
	Projection webTargetProjection
	Result     *commandScenarioResult
	ResultJSON string
	// ResultJSONOmitted is set instead of ResultJSON when the diagnostic copy of
	// the Scenario result is too large to repeat in the page. The page then says
	// how large it was and where the same bytes can be read, so a reader is never
	// left thinking the page showed the whole result.
	ResultJSONOmitted string
	// RenderedLineRows is the prefix of Result.Read.OrderLineRows the page
	// prints, and OmittedLineRows is set when there are more. The answers are
	// joined to the rows by position, so the two are always taken together and
	// the omitted count is stated rather than the rest being silently dropped.
	RenderedLineRows []semanticRowProjection
	RenderedAnswers  []rowAnswerProjection
	LineRowsOmitted  string
	InputError       string
	Error            string
}

// customSubmitRenderedRowLimit bounds how many order lines the page prints.
//
// Measured on a real-PostgreSQL read at 860d3a2f with 20,000 detail rows: the
// page was 14,138,733 bytes and 14,133,860 of those (99.97%) were the order-line
// table. The diagnostic copy is already bounded, so this table is what is left.
// A page is something a person reads; the same rows are available from the JSON
// endpoint for the same read, so the page prints a bounded prefix and states how
// many rows it did not print.
//
// The limit is a bound on the page, not on the query: every row is still read
// and every rule is still decided for every row. Only the printing is bounded,
// so a reader must not take the printed rows as the whole relation — the stated
// omission and the "Row count" in the read identity both say otherwise.
const customSubmitRenderedRowLimit = 200

// customSubmitRenderedRows splits the read's rows and answers into the prefix
// the page prints and a statement of what was not printed.
//
// Rows and answers stay joined by position: the caller passes both, and the
// same prefix length is applied to each. The read's own alignment check has
// already refused a read whose answers do not match its rows.
func customSubmitRenderedRows(read *readScenarioResult) (rows []semanticRowProjection, answers []rowAnswerProjection, omission string) {
	if read == nil {
		return nil, nil, ""
	}
	total := len(read.OrderLineRows)
	if total <= customSubmitRenderedRowLimit {
		return read.OrderLineRows, read.RowAnswers, ""
	}
	printed := customSubmitRenderedRowLimit
	var printedAnswers []rowAnswerProjection
	if len(read.RowAnswers) >= printed {
		printedAnswers = read.RowAnswers[:printed]
	}
	return read.OrderLineRows[:printed], printedAnswers, fmt.Sprintf(
		"%d of %d order lines are not printed on this page; it prints the first %d. The same rows, and every rule answer for them, are available from the JSON endpoint for this read.",
		total-printed, total, printed,
	)
}

// customSubmitDiagnosticJSONLimit bounds the indented copy of the Scenario result
// that the page repeats under "Diagnostic raw Scenario result".
//
// Measured on a real-PostgreSQL read at 290a2a7: a page whose order held 20,000
// detail rows was 40,276,199 bytes, of which 26,132,949 bytes (65%) were this
// block. The block is a reading aid for a person, not the transport for the
// result, so a result larger than a readable page carries a stated omission and
// its size instead of being repeated.
const customSubmitDiagnosticJSONLimit = 256 << 10

// customSubmitDiagnosticJSON renders the diagnostic copy of the result within
// customSubmitDiagnosticJSONLimit. It reports the encoded size either way:
// an omitted block must still say what was omitted, or the page silently
// becomes a partial view that looks complete.
func customSubmitDiagnosticJSON(result commandScenarioResult) (body string, omission string, err error) {
	compact, err := json.Marshal(result)
	if err != nil {
		return "", "", err
	}
	if len(compact) > customSubmitDiagnosticJSONLimit {
		return "", fmt.Sprintf(
			"%d bytes of Scenario result were not repeated in this page because the page repeats the result only up to %d bytes. The same bytes are available from the JSON endpoint for this read.",
			len(compact), customSubmitDiagnosticJSONLimit,
		), nil
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, compact, "", "  "); err != nil {
		return "", "", err
	}
	return indented.String(), "", nil
}

func (s *webTargetServer) handleCustomSubmit(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.renderCustomSubmit(w, http.StatusOK, customSubmitPageData{
			Projection: s.projection,
		})
	case http.MethodPost:
		if s.commandScenario == nil {
			http.Error(w, "command scenario is not configured", http.StatusServiceUnavailable)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := r.ParseForm(); err != nil {
			s.renderCustomSubmit(w, http.StatusBadRequest, customSubmitPageData{
				Projection: s.projection,
				InputError: "form input could not be parsed",
			})
			return
		}

		// ParseForm also collects URL query parameters into Form. Only POST
		// body fields may supply a submitted value to this operation.
		form := r.PostForm
		// A submitted operation field must have exactly one value when present.
		// PostForm excludes URL queries, but Get would silently select the first
		// body value if a client sent two rows, identities or credentials.
		for _, field := range []string{"row", "loginId", "credential", "from"} {
			if len(form[field]) > 1 {
				s.renderCustomSubmit(w, http.StatusBadRequest, customSubmitPageData{
					Projection: s.projection,
					InputError: "form field must appear once: " + field,
				})
				return
			}
		}
		rawRow := form.Get("row")
		if rawRow == "" {
			s.renderCustomSubmit(w, http.StatusBadRequest, customSubmitPageData{
				Projection: s.projection,
				InputError: "selected row is required",
			})
			return
		}
		rowIndex, err := strconv.Atoi(rawRow)
		if err != nil || rowIndex < 0 {
			s.renderCustomSubmit(w, http.StatusBadRequest, customSubmitPageData{
				Projection: s.projection,
				InputError: "row must be a non-negative integer",
			})
			return
		}
		// Required authentication inputs must come from the POST body. Missing
		// fields are input errors, not attempted business authentication.
		loginID := form.Get("loginId")
		if loginID == "" {
			s.renderCustomSubmit(w, http.StatusBadRequest, customSubmitPageData{
				Projection: s.projection,
				InputError: "login ID is required",
			})
			return
		}
		credential := form.Get("credential")
		if credential == "" {
			s.renderCustomSubmit(w, http.StatusBadRequest, customSubmitPageData{
				Projection: s.projection,
				InputError: "credential is required",
			})
			return
		}
		from := form.Get("from")
		if from == "" {
			from = "2026-09-01T00:00:00Z"
		}

		result, err := s.commandScenario.RunCommand(r.Context(), commandScenarioInput{
			LoginID:    loginID,
			Credential: credential,
			From:       from,
			RowIndex:   rowIndex,
		})

		encoded, omitted, encodeErr := customSubmitDiagnosticJSON(result)
		if encodeErr != nil {
			http.Error(w, "encode custom UI result", http.StatusInternalServerError)
			return
		}

		data := customSubmitPageData{
			Projection:        s.projection,
			Result:            &result,
			ResultJSON:        encoded,
			ResultJSONOmitted: omitted,
		}
		status := http.StatusOK
		if err != nil {
			status = http.StatusUnprocessableEntity
			if result.Stage == "command-commit-unconfirmed" {
				status = http.StatusInternalServerError
			}
			data.Error = "command scenario could not complete: " + err.Error()
		}
		s.renderCustomSubmit(w, status, data)
	default:
		w.Header().Set("Allow", http.MethodGet+", "+http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *webTargetServer) renderCustomSubmit(
	w http.ResponseWriter,
	status int,
	data customSubmitPageData,
) {
	// The template joins rows to answers by the index of the same read.
	// Reject malformed projections before sending a success response or any
	// row content; html/template's index expression cannot check this contract.
	if data.Result != nil && data.Result.Read != nil {
		read := data.Result.Read
		if err := requireReadRowAnswerAlignment(read.OrderLineRows, read.RowAnswers); err != nil {
			http.Error(w, "cannot render row answers: "+err.Error(), http.StatusInternalServerError)
			return
		}
		// Alignment alone cannot tell this read from another read of the same
		// shape. The identity is what the answers are attributed to, so refuse
		// to render when it is incomplete or does not describe these rows.
		if err := requireAnswersBelongToRead(read.ReadIdentity, read.RowAnswers, read.RelationAnswers); err != nil {
			http.Error(w, "cannot attribute row answers: "+err.Error(), http.StatusInternalServerError)
			return
		}
		// The page prints a bounded prefix of the rows. The choice is made here,
		// after the two checks above have run on the WHOLE read, so a page can
		// never print a prefix of a read whose answers did not match its rows.
		// It is set here rather than by the caller because every path that
		// renders a page goes through this function, including the tests that
		// build page data directly.
		data.RenderedLineRows, data.RenderedAnswers, data.LineRowsOmitted = customSubmitRenderedRows(read)
	}
	// Complete template rendering before committing the HTTP status or body.
	// A failed template must not leave a partial page carrying a success status.
	var page bytes.Buffer
	if err := s.customSubmit.Execute(&page, data); err != nil {
		http.Error(w, "render custom submit UI", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(page.Bytes())
}

const customSubmitHTML = `<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>TEI Custom Submit UI — {{.Projection.ApplicationID}}</title>
<style>
:root { font-family: system-ui, -apple-system, "Segoe UI", sans-serif; color-scheme: light dark; }
body { margin: 0; line-height: 1.55; }
main { max-width: 1080px; margin: 0 auto; padding: 32px 24px 56px; }
h1 { margin-bottom: 6px; }
h2 { margin-top: 0; }
h3 { margin-bottom: 8px; }
.meta, .summary-grid, .result-grid { display: grid; grid-template-columns: repeat(auto-fit,minmax(220px,1fr)); gap: 12px 18px; }
.meta { margin: 20px 0; }
.card { border: 1px solid currentColor; padding: 18px; margin-top: 20px; }
.subcard { border: 1px solid currentColor; padding: 14px; min-width: 0; }
.form-grid { display: grid; grid-template-columns: repeat(2,minmax(0,1fr)); gap: 14px; }
label { display: grid; gap: 5px; }
input { font: inherit; padding: 8px 9px; }
button { font: inherit; padding: 9px 15px; margin-top: 16px; }
.notice, .stage, .error { border-left: 4px solid currentColor; padding: 10px 14px; margin: 18px 0; }
.error { border: 1px solid currentColor; border-left-width: 4px; }
code, pre { font-family: ui-monospace, SFMono-Regular, Consolas, monospace; overflow-wrap: anywhere; }
pre { overflow: auto; padding: 14px; border: 1px solid currentColor; }
table { width: 100%; border-collapse: collapse; margin-top: 8px; }
th, td { text-align: left; vertical-align: top; border-bottom: 1px solid currentColor; padding: 7px 8px; }
th { width: 42%; }
.status-line { display: flex; flex-wrap: wrap; gap: 7px; align-items: baseline; }
.pill { display: inline-block; border: 1px solid currentColor; padding: 1px 7px; font-size: .84rem; }
.flow { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
.flow span { border: 1px solid currentColor; padding: 5px 8px; }
.muted { opacity: .72; }
details { margin-top: 20px; }
@media (max-width: 640px) {
  .form-grid { grid-template-columns: 1fr; }
  th { width: auto; }
}
</style>
</head>
<body>
<main>
<p><a href="/">← Projection</a></p>
<h1>Custom Submit UI</h1>
<p>この画面固有なのはform・layout・HTML renderingだけです。業務判断はJSON APIと同じ <code>commandScenarioRunner</code> を利用します。</p>

<div class="meta">
<div><small>Application</small><br><code>{{.Projection.ApplicationID}}</code></div>
<div><small>Handover</small><br><code>{{.Projection.HandoverBaselineID}}</code></div>
<div><small>Baseline R</small><br><code>{{.Projection.BaselineRepositoryRevision}}</code></div>
<div><small>Target T</small><br><code>{{.Projection.TargetBuildRevision}}</code></div>
</div>

<div class="notice">
Reference専用UIです。credentialはruntime inputとしてのみ使い、結果へ保持しません。
</div>

<section class="card">
<h2>Submit input</h2>
<form method="post" action="/custom-submit" autocomplete="off">
<div class="form-grid">
<label>Login ID
<input name="loginId" required placeholder="legacy-order-editor">
</label>
<label>Credential
<input name="credential" type="password" required>
</label>
<label>Browse from
<input name="from" value="2026-09-01T00:00:00Z" required>
</label>
<label>Selected row
<input name="row" type="number" min="0" required>
</label>
</div>
<button type="submit">Submit selected order</button>
</form>
</section>

{{if .Result}}
<section class="card">
<div class="status-line">
<h2>Scenario state</h2>
<span class="pill">{{.Result.Stage}}</span>
</div>
<div class="flow" aria-label="Scenario flow">
<span>Authentication</span><span>→</span>
<span>Read</span><span>→</span>
<span>Validation</span><span>→</span>
<span>Authorization</span><span>→</span>
<span>Command</span><span>→</span>
<span>Observation</span>
</div>
{{if .Result.Observation}}
{{if eq .Result.Observation.Nature "synthetic"}}
<p id="operation-evidence-note" role="note">これは参照用の合成状態を読み取った結果です。画面に「completed」と表示されても、PostgreSQLの受注更新やCommit・Receiptを確認したことにはなりません。</p>
{{else}}
<p id="operation-evidence-note" role="note">処理の実行結果と、その後に読み取った状態は別の証拠です。更新の成否は、保存先の状態とCommit・Receiptを照合して確認してください。</p>
{{end}}
{{else}}
<p id="operation-evidence-note" role="note">この応答には、処理後の状態を確認した結果がありません。画面の進行段階だけで更新の成否を判断しないでください。</p>
{{end}}
</section>

<section class="result-grid">
{{if .Result.Authentication}}
<article class="subcard" id="authentication-result">
<h3>Authentication</h3>
<p class="status-line"><code>{{.Result.Authentication.Capability}}</code>
{{if .Result.Authentication.Outcome}}<span class="pill">{{.Result.Authentication.Outcome}}</span>{{end}}</p>
{{if .Result.Authentication.Payload}}
<table>
{{range $key, $value := .Result.Authentication.Payload}}<tr><th><code>{{$key}}</code></th><td>{{$value}}</td></tr>{{end}}
</table>
{{end}}
</article>
{{end}}

{{if .Result.Authorization}}
<article class="subcard" id="authorization-result">
<h3>Authorization</h3>
<p class="status-line"><code>{{.Result.Authorization.Capability}}</code>
{{if .Result.Authorization.Outcome}}<span class="pill">{{.Result.Authorization.Outcome}}</span>{{end}}</p>
{{if .Result.Authorization.Payload}}
<table>
{{range $key, $value := .Result.Authorization.Payload}}<tr><th><code>{{$key}}</code></th><td>{{$value}}</td></tr>{{end}}
</table>
{{end}}
</article>
{{end}}
</section>

{{if .Result.Read}}
<section class="card" id="read-result">
<h2>Selected order and relations</h2>
<div class="summary-grid">
<article class="subcard">
<h3>Selected order</h3>
<table>
{{range .Result.Read.SelectedOrder.Attributes}}<tr><th><code>{{.Attribute}}</code></th><td>{{.Value}}</td></tr>{{end}}
</table>
</article>

<article class="subcard">
<h3>Customer reference</h3>
{{range .Result.Read.CustomerRows}}
<table>
{{range .Attributes}}<tr><th><code>{{.Attribute}}</code></th><td>{{.Value}}</td></tr>{{end}}
</table>
{{else}}<p class="muted">No related customer row.</p>{{end}}
</article>
</div>

<article class="subcard" id="order-lines">
<h3>Order lines</h3>
{{if .LineRowsOmitted}}<p class="notice" id="order-lines-omitted">{{.LineRowsOmitted}}</p>{{end}}
{{range $index, $row := .RenderedLineRows}}
<p><strong>Line {{$index}}</strong></p>
<table>
{{range $row.Attributes}}<tr><th><code>{{.Attribute}}</code></th><td>{{.Value}}</td></tr>{{end}}
</table>
{{with index $.RenderedAnswers $index}}
{{range .Answers}}<p class="status-line"><code>{{.Rule}}</code> <span class="pill">{{.Result}}</span>{{if .Reason}} <span class="muted">{{.Reason}}</span>{{end}}</p>{{end}}
{{end}}
{{else}}<p class="muted">No order-line rows.</p>{{end}}
</article>
{{with .Result.Read.ReadIdentity}}
<article class="subcard" id="read-identity">
<h3>Which read these answers belong to</h3>
<table>
<tr><th>Selected order</th><td>{{.SelectedOrderKey}}</td></tr>
<tr><th>Environment</th><td>{{.Environment}}</td></tr>
<tr><th>Contract Query</th><td><code>{{.Database}}/{{.Contract}}/{{.Query}}</code></td></tr>
<tr><th>Row count</th><td>{{.RowCount}}</td></tr>
</table>
</article>
{{end}}
{{if .Result.Read.RelationAnswers}}
<article class="subcard" id="relation-answers">
<h3>Answers about the whole relation</h3>
{{range .Result.Read.RelationAnswers}}<p class="status-line"><code>{{.}}</code></p>{{end}}
<p class="status-line">coverage: <code>{{.Result.Read.Coverage.Verdict}}</code></p>
{{if .Result.Read.Coverage.Reason}}<p class="muted">coverage reason: {{.Result.Read.Coverage.Reason}}</p>{{end}}
{{if .Result.Read.Coverage.Basis}}<p class="muted">coverage basis: {{.Result.Read.Coverage.Basis}}</p>{{end}}
</article>
{{end}}
</section>
{{end}}

{{if .Result.Validations}}
<section class="card" id="validation-results">
<h2>Canonical Validation</h2>
<div class="result-grid">
{{range .Result.Validations}}
<article class="subcard">
<h3><code>{{.Validation}}</code></h3>
<p><span class="pill">{{.Result}}</span></p>
</article>
{{end}}
</div>
</section>
{{end}}

<section class="result-grid">
{{if .Result.Command}}
<article class="subcard" id="command-result">
<h3>Command Business Result</h3>
<p class="status-line"><code>{{.Result.Command.Capability}}</code>
<span class="pill">{{.Result.Command.Mode}}</span>
{{if .Result.Command.Outcome}}<span class="pill">{{.Result.Command.Outcome}}</span>{{end}}</p>
{{if .Result.Command.Payload}}
<table>
{{range $key, $value := .Result.Command.Payload}}<tr><th><code>{{$key}}</code></th><td>{{$value}}</td></tr>{{end}}
</table>
{{end}}
</article>
{{end}}

{{if .Result.Observation}}
<article class="subcard" id="observation-result">
<h3>Separate Observation</h3>
<table>
<tr><th>Read identity</th><td><code>{{.Result.Observation.ReadIdentity}}</code></td></tr>
<tr><th>Evidence nature</th><td><span class="pill">{{.Result.Observation.Nature}}</span></td></tr>
<tr><th>Observed result</th><td>{{.Result.Observation.Result}}</td></tr>
</table>
</article>
{{end}}
</section>
{{end}}

{{if .InputError}}
<section class="error" id="input-error">
<h2>Input error</h2>
<p>{{.InputError}}</p>
</section>
{{end}}

{{if .Error}}
<section class="error" id="execution-error">
<h2>Execution error</h2>
<p>{{.Error}}</p>
<p class="muted">Execution ErrorはAuthorization denialやValidation not-satisfiedとは別のTarget状態として表示しています。</p>
</section>
{{end}}

{{if .ResultJSON}}
<details>
<summary>Diagnostic raw Scenario result</summary>
<pre>{{.ResultJSON}}</pre>
</details>
{{else if .ResultJSONOmitted}}
<details id="diagnostic-result-omitted">
<summary>Diagnostic raw Scenario result (not repeated here)</summary>
<p>{{.ResultJSONOmitted}}</p>
</details>
{{end}}
</main>
</body>
</html>
`
