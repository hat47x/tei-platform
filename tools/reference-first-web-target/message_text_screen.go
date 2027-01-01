//go:build !tei_api_only

package main

import (
	"html/template"
	"log"
	"net/http"

	"tei/internal/core"
	"tei/internal/settingmaint"
	"tei/reference/web-composition/logreason"
)

// The message-text maintenance surface is where an operator maintains a
// delegated language column's text, under the design's rules.
//
// Every save goes through settingmaint.SaveMessageText: the judgment (the
// placeholder names must be the design's contract, spanning every language of
// the message) and the write are one call, so a save that breaks the contract
// never reaches the store. A save lands unapproved — the artifact's own
// resolver (messageresolve) shows it only after a reviewer approves it.
//
// A fixed language column has no form: its text is the design's, and the
// surface states that instead of pretending the operator can change it.

// messageTextPageData is what the template renders for one message.
type messageTextPageData struct {
	Sheet   string
	Message string
	// Columns are the language columns the design declares, in table order,
	// with the design's text and (for delegated columns) the operator's
	// current text. A fixed column carries no operator text.
	Columns []messageTextColumnData
	// Outcome is the result of the last save or approval, stated in the
	// design's words. Empty on first load.
	Outcome string
	// Saved is true when the last save was accepted.
	Saved bool
	// Approved is true when the last action was an approval.
	Approved bool
	// Writable is false when no write-side store is attached. The surface
	// still shows the texts, but every form is disabled.
	Writable bool
	// unknownColumn is the language of a save or approval that ended without an
	// answer, empty otherwise.
	unknownColumn string
}

// messageTextColumnData is one language column of one message.
type messageTextColumnData struct {
	Tag       string
	Delegated bool
	// DesignText is the design's text for this language.
	DesignText string
	// CurrentText is the operator's current text, empty when none was saved or
	// when the column is fixed.
	CurrentText string
	// CurrentFound is true when the store holds a saved text for this column.
	CurrentFound bool
	// ReadFailed is true when the current text could not be read. It is not the
	// same as no saved text, so the column offers no form.
	ReadFailed bool
	// Unknown is true when this request's save or approval of the column ended
	// without an answer. The page then offers no form to send it again.
	Unknown bool
}

// messageTextTemplate is parsed once per process; the rows carry the values.
const messageTextHTML = `<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>TEI Message Text Maintenance — {{.Sheet}} / {{.Message}}</title>
<style>
:root { font-family: system-ui, -apple-system, "Segoe UI", sans-serif; color-scheme: light dark; }
body { margin: 0; line-height: 1.55; }
main { max-width: 960px; margin: 0 auto; padding: 32px 24px 56px; }
h1 { margin-bottom: 4px; }
textarea { font: inherit; padding: 8px; width: 100%; box-sizing: border-box; min-height: 64px; }
button { font: inherit; padding: 8px 14px; margin-top: 10px; }
.column { border: 1px solid currentColor; padding: 14px; margin-top: 16px; }
.design { border-left: 4px solid currentColor; padding: 8px 12px; margin: 8px 0; }
.notice { border-left: 4px solid currentColor; padding: 10px 14px; margin: 16px 0; }
.refused { border-left-color: #c0392b; }
.pill { display: inline-block; border: 1px solid currentColor; padding: 0 7px; font-size: .84rem; }
.muted { opacity: .72; }
</style>
</head>
<body>
<main>
<p><a href="/">← Projection</a></p>
<h1>Message Text Maintenance</h1>
<p class="muted">委譲した言語列の本文を保守します。保存は設計の規則（置換えの名前の集合は設計の契約どおり・委譲された列だけ）を通ります。保存された本文は未承認として記録され、承認されるまで表示に届きません。</p>
{{if .Outcome}}<div class="notice{{if and (not .Saved) (not .Approved)}} refused{{end}}">{{.Outcome}}</div>{{end}}
{{if not .Writable}}<div class="notice">この配置は書込み用のストアを持たないため、閲覧のみです。</div>{{end}}
{{range .Columns}}
<div class="column">
<h3>{{.Tag}}{{if .Delegated}} <span class="pill">委譲</span>{{else}} <span class="pill">設計の本文</span>{{end}}</h3>
<div class="design"><span class="muted">設計の本文:</span> {{.DesignText}}</div>
{{if .ReadFailed}}<p class="notice refused">現在の本文を読み取れませんでした。未保存とは限りません。読み直してから保守してください。</p>
<p><a href="/messages/maintenance?sheet={{$.Sheet}}&amp;message={{$.Message}}">読み直す</a></p>
{{else if .Unknown}}<p class="notice refused">{{if .CurrentFound}}現在の本文: {{.CurrentText}}{{else}}保存された本文はありません。{{end}} 本文が見えても、承認されたかは分かりません。</p>
<p><a href="/messages/maintenance?sheet={{$.Sheet}}&amp;message={{$.Message}}">読み直してから操作する</a></p>
{{else if and $.Writable .Delegated}}
<form method="post" action="/messages/maintenance">
<input type="hidden" name="sheet" value="{{$.Sheet}}">
<input type="hidden" name="message" value="{{$.Message}}">
<input type="hidden" name="language" value="{{.Tag}}">
<textarea name="text">{{if .CurrentFound}}{{.CurrentText}}{{else}}{{.DesignText}}{{end}}</textarea>
<button type="submit" name="action" value="save">保存（未承認）</button>
</form>
<form method="post" action="/messages/maintenance">
<input type="hidden" name="sheet" value="{{$.Sheet}}">
<input type="hidden" name="message" value="{{$.Message}}">
<input type="hidden" name="language" value="{{.Tag}}">
<input type="hidden" name="text" value="">
<button type="submit" name="action" value="approve">承認</button>
</form>
{{else if not .Delegated}}<p class="muted">この列の本文は設計のものです。運用担当は書けません。</p>
{{else}}<p class="muted">この配置は書込み用のストアを持たないため、閲覧のみです。</p>{{end}}
</div>
{{end}}
</main>
</body>
</html>`

var messageTextTemplate = template.Must(template.New("message-text").Parse(messageTextHTML))

// logMessageTextFailure records a maintenance read or render failure. The
// server log carries the failure's codes without the stored text; the
// page carries neither.
func logMessageTextFailure(err error) {
	log.Printf("TEI message text maintenance: %q", logreason.Describe(err, nil))
}

// handleMessageTextMaintenance renders the surface for one message, or applies
// one save/approval and re-renders with the outcome.
func (s *webTargetServer) handleMessageTextMaintenance(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if len(s.messageDeclarations) == 0 {
		// The surface serves only when the design declares message tables;
		// without them there is nothing to maintain, and answering would
		// invent a surface.
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPost {
		s.applyMessageTextAction(w, r)
		return
	}
	query := r.URL.Query()
	s.renderMessageTextPage(w, r.Method, http.StatusOK, messageTextPageData{
		Sheet:    query.Get("sheet"),
		Message:  query.Get("message"),
		Writable: s.messageTextStore != nil,
	})
}

// applyMessageTextAction applies one posted save or approval.
func (s *webTargetServer) applyMessageTextAction(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "read the form", http.StatusBadRequest)
		return
	}
	data := messageTextPageData{
		Sheet:    r.FormValue("sheet"),
		Message:  r.FormValue("message"),
		Writable: s.messageTextStore != nil,
	}
	language := r.FormValue("language")
	switch {
	case s.messageTextStore == nil:
		data.Outcome = "この配置は書込み用のストアを持たないため、保存しませんでした"
	case r.FormValue("message") == "" || language == "":
		data.Outcome = "メッセージと言語を指定してください"
	case r.FormValue("action") == "approve":
		refusal, err := settingmaint.ApproveMessageText(s.messageDeclarations, s.messageTextStore,
			core.CanonicalID(data.Sheet), core.CanonicalID(data.Message), language)
		if err != nil {
			data.Outcome = "承認の結果を確認できませんでした"
			data.unknownColumn = language
			s.renderMessageTextPage(w, r.Method, http.StatusInternalServerError, data)
			return
		}
		if refusal != nil {
			data.Outcome = "承認できませんでした: " + refusal.Rule + " — " + refusal.Detail
		} else {
			data.Outcome = "承認しました。表示に届きます"
			data.Approved = true
		}
	case r.FormValue("action") == "save":
		// The judgment and the write are one call: a save that breaks the
		// placeholder contract never reaches the store.
		result, err := settingmaint.SaveMessageText(s.messageDeclarations, s.messageTextStore,
			core.CanonicalID(data.Sheet), core.CanonicalID(data.Message), language, r.FormValue("text"))
		if err != nil {
			// The store may have written before it answered with an error.
			data.Outcome = "保存の結果を確認できませんでした。再送信する前に現在の本文を確認してください"
			data.unknownColumn = language
			s.renderMessageTextPage(w, r.Method, http.StatusInternalServerError, data)
			return
		}
		if result.Decision == settingmaint.DecisionAccept {
			data.Outcome = "保存しました（未承認）。承認されるまで表示に届きません"
			data.Saved = true
		} else {
			data.Outcome = "保存できませんでした: " + result.Refusal.Rule + " — " + result.Refusal.Detail
			data.Saved = false
		}
	default:
		data.Outcome = "保存か承認を指定してください"
	}
	s.renderMessageTextPage(w, r.Method, http.StatusOK, data)
}

// renderMessageTextPage renders the columns of one message through the stores.
func (s *webTargetServer) renderMessageTextPage(w http.ResponseWriter, method string, status int, data messageTextPageData) {
	if s.delegatedTextStore != nil {
		sheet := core.CanonicalID(data.Sheet)
		message := core.CanonicalID(data.Message)
		for i := range s.messageDeclarations {
			table := &s.messageDeclarations[i]
			if string(table.Sheet) != data.Sheet {
				continue
			}
			for _, column := range table.Languages {
				columnData := messageTextColumnData{Tag: column.Tag, Delegated: column.Editable,
					Unknown: column.Editable && column.Tag == data.unknownColumn}
				for _, definition := range table.Messages {
					if definition.ID != message {
						continue
					}
					columnData.DesignText = definition.Texts[column.Tag]
					if column.Editable && s.delegatedTextStore != nil {
						if text, found, err := s.delegatedTextStore.LookupText(sheet, message, column.Tag); err == nil {
							columnData.CurrentText = text
							columnData.CurrentFound = found
						} else {
							logMessageTextFailure(err)
							columnData.ReadFailed = true
							// A read failure makes a GET unavailable. A POST keeps
							// the answer it already has about its own save.
							if method == http.MethodGet {
								status = http.StatusServiceUnavailable
							}
						}
					}
				}
				data.Columns = append(data.Columns, columnData)
			}
			break
		}
	}
	w.WriteHeader(status)
	if err := messageTextTemplate.Execute(w, data); err != nil {
		logMessageTextFailure(err)
	}
}
