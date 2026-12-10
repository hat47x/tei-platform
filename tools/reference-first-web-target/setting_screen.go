//go:build !tei_api_only

package main

import (
	"html/template"
	"log"
	"net/http"

	"tei/internal/settingmaint"
)

// logSettingReadFailure records a screen read or render failure. The server
// log carries the store's detail; the page never does.
func logSettingReadFailure(err error) {
	log.Printf("TEI settings screen: %v", err)
}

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
	// refused, and meaningless when Message is empty.
	Saved bool
	// Writable is false when no store is attached. The screen still renders —
	// an operator can see the declarations and the current values — but every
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
{{if .Message}}<div class="notice{{if not .Saved}} refused{{end}}">{{.Message}}</div>{{end}}
{{if not .Writable}}<div class="notice">この配置は保存用のストアを持たないため、閲覧のみです。</div>{{end}}
<table>
<tr><th>設定</th><th>現在の値</th><th>設計の初期値</th><th>操作</th></tr>
{{range .Rows}}
<tr>
<td><code>{{.Name}}</code>
{{if .Required}}<span class="pill">必須</span>{{end}}
{{if .Secret}}<span class="pill">秘密</span>{{end}}
</td>
<td>{{if .Secret}}{{if .Found}}<span class="muted">（設定済み・非開示）</span>{{else}}<span class="muted">（存在未確認）</span>{{end}}{{else if .Found}}{{.Current}}{{else}}<span class="muted">（設計の初期値のまま）</span>{{end}}</td>
<td class="muted">{{if .HasInitial}}{{.Initial}}{{else}}—{{end}}</td>
<td>{{if and $.Writable (not .Secret)}}<form method="post" action="/settings/maintenance">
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
	s.renderSettingScreen(w, http.StatusOK, settingScreenData{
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
	data := settingScreenData{
		Sheet:    string(s.settingSheet.Sheet),
		Writable: s.settingStore != nil,
	}
	switch {
	case s.settingStore == nil:
		data.Message = "この配置は保存用のストアを持たないため、保存しませんでした"
	case r.FormValue("name") == "":
		data.Message = "設定の名前が空です。保存しませんでした"
	default:
		// The judgment and the write are one call: a save that breaks a rule
		// never reaches the store.
		result, err := settingmaint.SaveOne(*s.settingSheet, s.settingStore, r.FormValue("name"), r.FormValue("value"))
		if err != nil {
			// A technical failure: nothing was stored. The report names the
			// situation; the store's error text stays in the server log.
			data.Message = "ストアの書き込みに失敗しました。保存されていません"
			data.Saved = false
			s.renderSettingScreen(w, http.StatusInternalServerError, data)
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
	s.renderSettingScreen(w, http.StatusOK, data)
}

// renderSettingScreen renders the rows through the write-side store. A row
// whose read fails is rendered as not-found; the read errors are logged, not
// shown, because a screen row is not the place for a connection string.
func (s *webTargetServer) renderSettingScreen(w http.ResponseWriter, status int, data settingScreenData) {
	if s.settingStore != nil {
		rows, errs := settingmaint.ScreenRows(*s.settingSheet, s.settingStore)
		data.Rows = rows
		for _, err := range errs {
			// The server log may carry the store's detail; the page must not.
			logSettingReadFailure(err)
		}
	}
	if err := settingScreenTemplate.Execute(w, data); err != nil {
		// The template may have written part of the page already; the status
		// header was sent with a success code, so the error is logged only.
		logSettingReadFailure(err)
	}
}
