//go:build !tei_api_only

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"

	"tei/internal/messagedecl"
	"tei/internal/settingmaint"
	"tei/internal/settingsop"
	"tei/tools/reference-first-web-target/messageresolve"
)

const webTargetServerHasPresentation = true

type webTargetServer struct {
	projection                  webTargetProjection
	readScenario                readScenarioRunner
	commandScenario             commandScenarioRunner
	protectedSessionConfig      *protectedSessionCommandConfig
	protectedSessionHandler     http.Handler
	protectedSessionOptionCount int
	declaredUpdates             []declaredUpdateMount
	customerLookup              customerLookupRunner
	index                       *template.Template
	customSubmit                *template.Template
	customerLookupPage          *template.Template
	// operationSettings serves the operation-owned settings this Target reads
	// per operation. It is nil when the design declares none.
	operationSettings *operationSettings
	// messageDeclarations are the leaf message tables the startup input carried.
	// They serve the display-text route without the Workspace loader.
	messageDeclarations []messagedecl.Table
	// delegatedTextStore reads the operator's current text for a delegated
	// column. It is nil when no store is supplied.
	delegatedTextStore messageresolve.Store
	// messageTextStore is the deployment's write-side store for delegated
	// message texts. It is nil when the deployment supplies none; the message
	// maintenance surface then renders read-only.
	messageTextStore settingmaint.MessageTextStore
	// settingSheet is the one operation-owned sheet the maintenance screen
	// serves. It is nil when the design declares none, and the screen route is
	// then not registered.
	settingSheet *settingsop.Sheet
	// settingStore is the deployment's write-side store. It is nil when the
	// deployment supplies none; the screen then renders read-only.
	settingStore settingmaint.Store
}

// applicationBound is implemented by every scenario runner. The server refuses to start when a
// runner executes a different Application than the projected one, instead of serving one
// Application's manifest in front of another Application's scenario.
type applicationBound interface {
	ApplicationID() string
}

// webTargetOption configures optional scenario runners without changing existing call sites.
type webTargetOption func(*webTargetServer)

func withCustomerLookup(runner customerLookupRunner) webTargetOption {
	return func(s *webTargetServer) { s.customerLookup = runner }
}

type declaredUpdateMount struct {
	route   string
	handler http.Handler
}

// withDeclaredUpdate mounts one declared update operation on the Host's
// existing Handler. The handler is already composed behind the existing Host
// session, CSRF and canonical action authorization; this option only places it
// on the same server as the Target's normal routes. Calling it repeatedly
// mounts each declared operation on its own declared route.
func withDeclaredUpdate(route string, handler http.Handler) webTargetOption {
	return func(s *webTargetServer) {
		s.declaredUpdates = append(s.declaredUpdates, declaredUpdateMount{route: route, handler: handler})
	}
}

// withOperationSettings attaches the operation-owned settings reader, so the
// health answer accounts for a value that can no longer be read.
func withOperationSettings(operation *operationSettings) webTargetOption {
	return func(s *webTargetServer) { s.operationSettings = operation }
}

// withMessageDeclarations attaches the leaf message tables, so the display-text
// route serves the design's texts without the Workspace loader.
func withMessageDeclarations(tables []messagedecl.Table) webTargetOption {
	return func(s *webTargetServer) { s.messageDeclarations = tables }
}

// withDelegatedTextStore attaches the operator's text store, so a delegated
// column's current wording replaces the design's initial text.
func withDelegatedTextStore(store messageresolve.Store) webTargetOption {
	return func(s *webTargetServer) { s.delegatedTextStore = store }
}

// withMessageTextStore attaches the deployment's write-side store for
// delegated message texts, so the maintenance surface can save judged text.
func withMessageTextStore(store settingmaint.MessageTextStore) webTargetOption {
	return func(s *webTargetServer) { s.messageTextStore = store }
}

// withSettingMaintenance attaches the operation-owned sheet and the
// deployment's write-side store, so the maintenance screen serves it. A nil
// store renders the screen read-only: an operator sees the declarations and
// the current values, and every form is disabled.
func withSettingMaintenance(sheet *settingsop.Sheet, store settingmaint.Store) webTargetOption {
	return func(s *webTargetServer) { s.settingSheet = sheet; s.settingStore = store }
}

func requireApplicationMatch(kind string, runner any, want string) error {
	bound, ok := runner.(applicationBound)
	if !ok {
		return fmt.Errorf("%s runner does not declare its Application; refusing to serve Application %s", kind, want)
	}
	if got := bound.ApplicationID(); got != want {
		return fmt.Errorf("%s runner executes Application %s but the projection is for Application %s", kind, got, want)
	}
	return nil
}

func newWebTargetServer(
	projection webTargetProjection,
	readScenario readScenarioRunner,
	commandScenario commandScenarioRunner,
	options ...webTargetOption,
) (*webTargetServer, error) {
	index, err := template.New("index").Parse(indexHTML + `{{define "target_footer"}}` + referenceIndexFooterHTML() + `{{end}}`)
	if err != nil {
		return nil, err
	}
	customSubmit, customerLookupPage, err := referenceScenarioTemplates()
	if err != nil {
		return nil, err
	}
	server := &webTargetServer{
		projection:         projection,
		readScenario:       readScenario,
		commandScenario:    commandScenario,
		index:              index,
		customSubmit:       customSubmit,
		customerLookupPage: customerLookupPage,
	}
	for _, option := range options {
		option(server)
	}

	if server.readScenario != nil {
		if err := requireApplicationMatch("read scenario", server.readScenario, projection.ApplicationID); err != nil {
			return nil, err
		}
	}
	if server.commandScenario != nil {
		if err := requireApplicationMatch("command scenario", server.commandScenario, projection.ApplicationID); err != nil {
			return nil, err
		}
	}
	if server.customerLookup != nil {
		if err := requireApplicationMatch("customer lookup scenario", server.customerLookup, projection.ApplicationID); err != nil {
			return nil, err
		}
	}
	seenDeclaredRoutes := map[string]bool{}
	for _, declared := range server.declaredUpdates {
		if declared.handler == nil || declared.route == "" {
			return nil, fmt.Errorf("declared update needs both a route and a handler")
		}
		if seenDeclaredRoutes[declared.route] {
			return nil, fmt.Errorf("declared update route %s is mounted more than once", declared.route)
		}
		seenDeclaredRoutes[declared.route] = true
	}
	if err := server.configureProtectedSessionCommand(); err != nil {
		return nil, err
	}
	return server, nil
}

func (s *webTargetServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/manifest.json", s.handleManifest)
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/messages/text", s.handleDisplayText)
	// The maintenance screen serves only when the design declares an
	// operation-owned sheet; without one there is nothing to maintain, and the
	// route answering would invent a screen for nothing.
	if s.settingSheet != nil {
		mux.HandleFunc("/settings/maintenance", s.handleSettingMaintenance)
	}
	// The message-text surface serves only when the design declares message
	// tables: without them there is nothing to maintain.
	if len(s.messageDeclarations) > 0 {
		mux.HandleFunc("/messages/maintenance", s.handleMessageTextMaintenance)
	}
	// The comparison read serves only when the deployment attached a store: a
	// read with no store would answer nothing and call it current.
	if s.settingSheet != nil && s.settingStore != nil {
		mux.HandleFunc("/settings/current", s.handleSettingsCurrent)
	}

	registerCombinedScenarioRoutes(mux, s)
	for _, declared := range s.declaredUpdates {
		mux.Handle(declared.route, declared.handler)
	}
	return mux
}

func (s *webTargetServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	// A template may fail after producing some HTML. Do not commit a 200
	// response or a partial page before the rendering has succeeded.
	var page bytes.Buffer
	if err := s.index.Execute(&page, s.projection); err != nil {
		http.Error(w, "render target projection", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page.Bytes())
}

func (s *webTargetServer) handleManifest(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(s.projection); err != nil {
		http.Error(w, "encode target manifest", http.StatusInternalServerError)
	}
}

func (s *webTargetServer) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// A health answer that ignores an operation-owned value that can no longer
	// be read tells the caller the application is healthy when its business
	// answers would be computed from a value the design said must be current.
	//
	// The read is cheap: a value inside its cadence is served from the last
	// read, and only an exhausted one causes a re-read.
	if s.operationSettings != nil {
		if _, err := s.operationSettings.ValueForOperation(); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("operation settings unavailable\n"))
			return
		}
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

const indexHTML = `<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>TEI First Web Target — {{.ApplicationID}}</title>
<style>
:root { font-family: system-ui, -apple-system, "Segoe UI", sans-serif; color-scheme: light dark; }
body { margin: 0; line-height: 1.55; }
header, main { max-width: 1120px; margin: 0 auto; padding: 24px; }
header { border-bottom: 1px solid currentColor; }
h1, h2, h3 { line-height: 1.2; }
.meta, .limits { display: grid; grid-template-columns: repeat(auto-fit,minmax(220px,1fr)); gap: 8px 20px; }
.meta > div, .limits > li, .pattern { min-width: 0; }
code { font-family: ui-monospace, SFMono-Regular, Consolas, monospace; overflow-wrap: anywhere; }
.patterns { display: grid; grid-template-columns: repeat(auto-fit,minmax(300px,1fr)); gap: 16px; }
.pattern { border: 1px solid currentColor; padding: 16px; }
.kv { display: grid; grid-template-columns: 130px 1fr; gap: 5px 12px; }
.kv dt { opacity: .72; }
.kv dd { margin: 0; overflow-wrap: anywhere; }
.badge { display: inline-block; border: 1px solid currentColor; padding: 1px 7px; margin-right: 6px; font-size: .82rem; }
.notice { border-left: 4px solid currentColor; padding: 10px 14px; margin: 18px 0; }
ul.compact { margin-top: 6px; padding-left: 20px; }
footer { max-width: 1120px; margin: 0 auto; padding: 0 24px 40px; opacity: .72; }
</style>
</head>
<body>
<header>
<p><strong>TEI / First Web Target Reference</strong></p>
<h1>{{.ApplicationID}}</h1>
<div class="meta">
<div><small>Handover baseline</small><br><code>{{.HandoverBaselineID}}</code></div>
<div><small>Baseline revision R</small><br><code>{{.BaselineRepositoryRevision}}</code></div>
<div><small>Target build revision T</small><br><code>{{.TargetBuildRevision}}</code></div>
<div><small>Adapter / Host</small><br><code>{{.TargetAdapter}} / {{.Host}}</code></div>
</div>
<div class="notice">
<strong>Stage: {{.Stage}}</strong><br>
この画面はCanonical Applicationから導出したReference projectionです。Web側の業務正本ではありません。
</div>
</header>

<main>
<section>
<h2>Application meaning</h2>
<div class="limits">
<div>
<h3>Semantic uses</h3>
<ul class="compact">{{range .SemanticUses}}<li><code>{{.}}</code></li>{{end}}</ul>
</div>
<div>
<h3>Validations</h3>
<ul class="compact">{{range .Validations}}<li><code>{{.}}</code></li>{{else}}<li>none declared at Application level</li>{{end}}</ul>
</div>
</div>
</section>

<section>
<h2>Patterns</h2>
<div class="patterns">
{{range .Patterns}}
<article class="pattern">
<p><span class="badge">{{.Kind}}</span><span class="badge">web: {{.PresentationCandidate}}</span></p>
<h3><code>{{.ID}}</code></h3>
<dl class="kv">
{{if .Data}}<dt>Data</dt><dd><code>{{.Data}}</code></dd>{{end}}
{{if .Relation}}<dt>Relation</dt><dd><code>{{.Relation.ID}}</code><br><small><code>{{.Relation.Source}} → {{.Relation.Target}}</code></small></dd>{{end}}
{{if .Query}}<dt>Query</dt><dd><code>{{.Query}}</code></dd>{{end}}
{{if .Datasource}}<dt>Datasource</dt><dd><code>{{.Datasource.Alias}}</code> → <code>{{.Datasource.Target}}</code> (<code>{{.Datasource.Access}}</code>)</dd>{{end}}
{{if .Capability}}<dt>Capability</dt><dd><code>{{.Capability}}</code></dd>{{end}}
{{if .ContractQuery}}
<dt>Contract Query</dt><dd><code>{{.ContractQuery.Contract}} v{{.ContractQuery.ContractVersion}} / {{.ContractQuery.Query}}</code><br>
<small>result <code>{{.ContractQuery.Result}}</code> / <code>{{.ContractQuery.ResultCardinality}}</code></small>
{{if .ContractQuery.Inputs}}<ul class="compact">{{range .ContractQuery.Inputs}}<li><code>{{.SemanticAttribute}}</code> → <code>{{.QueryInput}}</code> <small>({{.QueryInputType}})</small></li>{{end}}</ul>{{end}}
</dd>{{end}}
</dl>
</article>
{{end}}
</div>
</section>

<section>
<h2>Unresolved in this increment</h2>
<ul class="compact">{{range .Unresolved}}<li><code>{{.}}</code></li>{{end}}</ul>
</section>

<section>
<h2>Authority limits</h2>
<ul class="compact">{{range .AuthorityLimits}}<li><code>{{.}}</code></li>{{end}}</ul>
</section>
</main>
{{template "target_footer" .}}
</body>
</html>
`
