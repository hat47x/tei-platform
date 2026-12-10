//go:build !tei_api_only

package main

import (
	"bytes"
	"html/template"
	"log"
	"net/http"

	"tei/internal/settingmaint"
)

// The settings maintenance screen is where an operator changes a value the
// design delegated, under the design's rules.
//
// Every save goes through settingmaint.SaveOne: the judgment and the write are
// one call, so a save that breaks a rule never reaches the store. The screen
// renders what the declarations say — a required marker, no input for a secret
// — rather than what the store happens to hold.
//
// The store is the deployment's. The reference Target supplies none by itself;
// a deployment attaches one with withSettingMaintenanceStore, and the screen
// says so instead of pretending it can save without one.

// settingScreenData is what the template renders.
type settingScreenData struct {
	Sheet string
	Rows  []settingmaint.ScreenRow
	// Message is the outcome of the last save, stated in the design's words.
	// Empty on first load.
	Message string
	// Saved is true when the last save was accepted, false when it was
	// refused or unconfirmed, and meaningless when Message is empty.
	Saved bool
	// Writable is false when no store is attached. The screen still renders —
	// an operator can see the declarations, not unobserved current values — but every
	// form is disabled, because saving would be a lie.
	Writable bool
}

// settingScreenTemplate is parsed once per server; the rows carry the values.
const settingScreenHTML = `<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>TEI Settings Maintenance — {{.Sheet}}</title>
<style>
:root { font-family: system-ui, -apple-system, "Segoe UI", sans-serif; color-scheme: light dark; }
body { margin: 0; line-height: 1.55; }
main { max-width: 860px; margin: 0 auto; padding: 32px 24px 56px; }
h1 { margin-bottom: 4px; }
table { width: 100%; border-collapse: collapse; margin-top: 16px; }
th, td { text-align: left; vertical-align: top; border-bottom: 1px solid currentColor; padding: 8px; }
input[type=text] { font: inherit; padding: 6px 8px; width: 100%; box-sizing: border-box; }
button { font: inherit; padding: 8px 14px; margin-top: 16px; }
.notice { border-left: 4px solid currentColor; padding: 10px 14px; margin: 16px 0; }
.refused { border-left-color: #c0392b; }
.pill { display: inline-block; border: 1px solid currentColor; padding: 0 7px; font-size: .84rem; }
.muted { opacity: .72; }
</style>
</head>
<body>
<main>
<p><a href="/">← Projection</a></p>
<h1>Settings Maintenance</h1>
<p class="muted">運用持ち主の設定。保存は設計の規則（宣言された項目だけ・必須は空にできない・秘密は画面から書けない）を通ります。</p>
{{if .Message}}<div class="notice{{if not .Saved}} refused{{end}}">{{.Message}} <a href="/settings/maintenance">現在値を再取得</a></div>{{end}}
{{if not .Writable}}<div class="notice">この配置は保存用のストアを持たないため、閲覧のみです。</div>{{end}}
<table>
<tr><th>設定</th><th>現在の値</th><th>設計の初期値</th><th>操作</th></tr>
{{range .Rows}}
<tr>
<td><code>{{.Name}}</code>
{{if .Required}}<span class="pill">必須</span>{{end}}
{{if .Secret}}<span class="pill">秘密</span>{{end}}
</td>
<td>{{if not $.Writable}}<span class="muted">（未取得）</span>{{else if .ReadFailed}}<span class="muted">（読取り失敗）</span>{{else if .Secret}}{{if .Found}}<span class="muted">（設定済み・非開示）</span>{{else}}<span class="muted">（未設定）</span>{{end}}{{else if .Found}}{{.Current}}{{else}}<span class="muted">（未設定）</span>{{end}}</td>
<td class="muted">{{if .HasInitial}}{{.Initial}}{{else}}—{{end}}</td>
<td>{{if and $.Writable (not .Secret) (not .ReadFailed)}}<form method="post" action="/settings/maintenance">
<input type="hidden" name="sheet" value="{{$.Sheet}}">
<input type="hidden" name="name" value="{{.Name}}">
<input type="text" name="value" value="{{.Current}}"{{if not .Found}} placeholder="{{.Initial}}"{{end}}>
<button type="submit">保存</button>
</form>{{else if .Secret}}<span class="muted">この値は画面から書けません</span>{{else}}<span class="muted">—</span>{{end}}</td>
</tr>
{{end}}
</table>
</main>
</body>
</html>`

// settingScreenTemplate is the parsed screen. Parse errors are programmer
// errors and stop the server at construction, not at request time.
var settingScreenTemplate = template.Must(template.New("setting-maintenance").Parse(settingScreenHTML))

// handleSettingMaintenance renders the screen for one sheet, or applies one
// save and re-renders with the outcome.
//
// A GET shows the rows. A POST judges and saves through settingmaint, then
// re-renders with the outcome stated in the design's words — never with the
// value echoed back.
func (s *webTargetServer) handleSettingMaintenance(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.settingSheet == nil {
		// No operation-owned sheet is declared, so there is nothing to
		// maintain. The route is registered only when a sheet exists; reaching
		// here means a caller asked for one that is not declared.
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPost {
		s.applySettingSave(w, r)
		return
	}
	s.renderSettingScreen(w, r.Method, http.StatusOK, settingScreenData{
		Sheet:    string(s.settingSheet.Sheet),
		Writable: s.settingStore != nil,
	})
}

// applySettingSave judges one posted save and re-renders with the outcome.
func (s *webTargetServer) applySettingSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "read the form", http.StatusBadRequest)
		return
	}
	// A missing value is not a request to store the empty string. Use only
	// the POST body, not FormValue's combination of body and query values.
	names, values := r.PostForm["name"], r.PostForm["value"]
	if len(names) != 1 || names[0] == "" || len(values) != 1 {
		http.Error(w, "invalid settings form", http.StatusBadRequest)
		return
	}
	data := settingScreenData{
		Sheet:    string(s.settingSheet.Sheet),
		Writable: s.settingStore != nil,
	}
	switch {
	case s.settingStore == nil:
		data.Message = "この配置は保存用のストアを持たないため、保存しませんでした"
	default:
		// The judgment and the write are one call: a save that breaks a rule
		// never reaches the store.
		result, err := settingmaint.SaveOne(*s.settingSheet, s.settingStore, names[0], values[0])
		if err != nil {
			// The write may have been applied before the error was returned.
			// Neither the error nor a subsequent read proves this save's outcome.
			log.Print("TEI settings screen: save outcome unconfirmed")
			data.Message = "保存結果を確認できませんでした。再送信する前に現在の値を確認してください"
			data.Saved = false
			s.renderSettingScreen(w, r.Method, http.StatusInternalServerError, data)
			return
		}
		if result.Decision == settingmaint.DecisionAccept {
			data.Message = "保存しました"
			data.Saved = true
		} else {
			data.Message = "保存できませんでした: " + result.Refusal.Rule
			data.Saved = false
		}
	}
	s.renderSettingScreen(w, r.Method, http.StatusOK, data)
}

// renderSettingScreen preserves the declared rows and marks failed reads.
// Never copy store or template error details into a response or ordinary log.
func (s *webTargetServer) renderSettingScreen(w http.ResponseWriter, method string, status int, data settingScreenData) {
	rows, errs := settingmaint.ScreenRows(*s.settingSheet, s.settingStore)
	data.Rows = rows
	if len(errs) > 0 {
		log.Printf("TEI settings screen: %d current value read(s) failed", len(errs))
		// A GET requests the current rows. A POST reports the save outcome;
		// a failed subsequent observation must not replace that outcome with
		// a retryable HTTP error. The affected rows still show read failure.
		if method == http.MethodGet && status == http.StatusOK {
			status = http.StatusServiceUnavailable
		}
	}
	// Render before writing headers, as for the existing projection page.
	var page bytes.Buffer
	if err := settingScreenTemplate.Execute(&page, data); err != nil {
		log.Print("TEI settings screen: render failed")
		http.Error(w, "render settings screen", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(status)
	_, _ = w.Write(page.Bytes())
}
