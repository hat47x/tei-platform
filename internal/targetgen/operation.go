package targetgen

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// Operation is the declared one-row update or create a generated application serves. It
// is derived, never written by the caller: the route and method come from the
// `bind http-api` command of the Workspace, the key and the changeable inputs
// from the derived operation contract, and Revision is the Workspace revision
// the generation read. The generated route holds no store and no principal; it
// checks the request against this declaration and hands it, with the caller's
// credentials unchanged, to the Host named by TEI_TARGET_HOST_URL, which owns
// session, CSRF, current authorization and the existing Command and Store.
type Operation struct {
	// ID is the derived operation ID, for example order_entry.update.sales.order_line.
	ID string
	// Route is the declared route; the method is always POST.
	Route string
	// Create is true for a declared create. The Host draws its entry page and knows
	// its items, so only ID and Route are set and the generated route relays both.
	Create bool
	// Key lists the input names carrying the permanent key.
	Key []string
	// KeyAttributes maps each key input name to the Attribute on a read row
	// that supplies its displayed value. A name without an entry cannot be
	// materialized from that row.
	KeyAttributes map[string]core.CanonicalID
	// Mutable lists the input names the update may change, sorted.
	Mutable []string
	// MutableAttributes maps each mutable input name to the Attribute whose
	// displayed value is both the expected value and the initial screen value.
	MutableAttributes map[string]core.CanonicalID
	// Versioned is true when the request must state the row version it read.
	Versioned bool
	// VersionAttribute is the Attribute the persistence mapping declares as
	// the row version. Its displayed value is the expectedVersion.
	VersionAttribute core.CanonicalID
	// FixedInputs are the server-bound inputs (the declared transition). They
	// are never accepted from the caller; the generated route supplies them.
	FixedInputs []operations.FixedInput
	// DetailRelation is the detail set whose digest the request must state;
	// empty when the operation declares no detailGuard.
	DetailRelation core.CanonicalID
	TransitionFrom string
	// Revision is the Workspace revision this generation read.
	Revision string
	// Writer is the explicit environment/alias/mapping this update goes to, and
	// WriterDatabase its database definition. deriveOperation has already refused a
	// list reader of another definition. Both are empty without a selection.
	Writer         string
	WriterDatabase core.CanonicalID
}

// offeredFrom drops the operations whose explicit writer uses another database
// definition than reader: equal keys and versions there may be other rows.
func offeredFrom(operations []Operation, reader *Reader) []Operation {
	var out []Operation
	for _, operation := range operations {
		if operation.Writer == "" || operation.WriterDatabase == reader.Database {
			out = append(out, operation)
		}
	}
	return out
}

// deriveOperation resolves the operation ID against the Workspace.
func deriveOperation(root string, loaded workspace.Result, operationID, writer string, reader *Reader) (Operation, error) {
	var applicationID core.CanonicalID
	for _, app := range loaded.World.Applications {
		prefix := string(app.ID) + "."
		if len(operationID) > len(prefix) && operationID[:len(prefix)] == prefix {
			applicationID = app.ID
		}
	}
	if applicationID == "" {
		return Operation{}, fmt.Errorf("operation %s does not belong to a declared application", operationID)
	}
	world := loaded.World
	if writer == "" {
		create, err := operations.DeriveDeclaredCreate(world, applicationID, core.CanonicalID(operationID))
		if err == nil {
			form, err := operations.BuildOperationForm(world, applicationID, core.CanonicalID(operationID))
			if err != nil {
				return Operation{}, err
			}
			if err := refuseRowInput(form, operationID); err != nil {
				return Operation{}, err
			}
			return Operation{ID: create.Operation, Route: create.Route, Create: true}, nil
		}
		if !errors.Is(err, operations.ErrNotACreate) {
			return Operation{}, err
		}
	} else {
		selected, err := operations.SelectUpdateWriter(world, applicationID, core.CanonicalID(operationID), writer)
		if err != nil {
			return Operation{}, err
		}
		// Until a cross-database correspondence is declared, a read version from
		// another database cannot qualify as the precondition for this update.
		for _, mapping := range selected.Persistence {
			if reader == nil || reader.Database != mapping.Database {
				return Operation{}, fmt.Errorf("the reader and explicit writer must use the same database definition")
			}
		}
		world = selected
	}
	declared, err := operations.DeriveDeclaredUpdate(world, applicationID, core.CanonicalID(operationID))
	if err != nil {
		return Operation{}, err
	}
	form, err := operations.BuildOperationForm(world, applicationID, core.CanonicalID(operationID))
	if err != nil {
		return Operation{}, err
	}
	if err := refuseRowInput(form, operationID); err != nil {
		return Operation{}, err
	}
	readState := map[string]bool{}
	versioned := false
	var versionAttribute core.CanonicalID
	for _, precondition := range form.ReadPreconditions {
		switch precondition.Role {
		case "read-state":
			for _, name := range precondition.Fields {
				readState[string(name)] = true
			}
		case "read-version":
			if precondition.Required && precondition.Name == operations.DeclaredUpdateExpectedVersionField {
				versioned = true
				versionAttribute = precondition.Attribute
			}
		}
	}
	if versioned != declared.Versioned {
		return Operation{}, fmt.Errorf("operation %s: form and declared update disagree about whether it is versioned", operationID)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		return Operation{}, fmt.Errorf("index the Workspace: %w", err)
	}
	op := Operation{
		ID:                declared.Operation,
		Route:             declared.Route,
		Key:               append([]string(nil), declared.Key...),
		KeyAttributes:     make(map[string]core.CanonicalID),
		MutableAttributes: make(map[string]core.CanonicalID, len(declared.Mutable)),
		Versioned:         versioned,
		VersionAttribute:  versionAttribute,
		DetailRelation:    declared.DetailRelation,
		Revision:          sourceindex.ModelRevision(index),
		Writer:            writer,
	}
	if writer != "" {
		op.WriterDatabase = reader.Database
	}
	attributeByName := make(map[string]core.CanonicalID, len(form.Fields))
	for _, field := range form.Fields {
		attributeByName[string(field.Name)] = field.Attribute
	}
	for _, name := range declared.Key {
		if attribute, ok := attributeByName[name]; ok {
			op.KeyAttributes[name] = attribute
		}
	}
	for name := range declared.Mutable {
		if !readState[name] {
			return Operation{}, fmt.Errorf("operation %s: declared mutable input %s is not in the form's read-state fields", operationID, name)
		}
		op.Mutable = append(op.Mutable, name)
		op.MutableAttributes[name] = core.CanonicalID(declared.Mutable[name])
	}
	for name := range readState {
		if _, ok := declared.Mutable[name]; !ok {
			return Operation{}, fmt.Errorf("operation %s: form read-state field %s is not a declared mutable input", operationID, name)
		}
	}
	sort.Strings(op.Mutable)
	if versioned && versionAttribute == "" {
		return Operation{}, fmt.Errorf("operation %s: form says read-version without a version attribute", operationID)
	}
	if declared.Transition != nil {
		if declared.Transition.Attribute == "" || declared.Transition.From == "" || declared.Transition.To == "" {
			return Operation{}, fmt.Errorf("operation %s declares an incomplete transition", operationID)
		}
		if len(declared.FixedInputs) != 1 {
			return Operation{}, fmt.Errorf("operation %s transition needs one server-fixed input", operationID)
		}
		op.FixedInputs = append([]operations.FixedInput(nil), declared.FixedInputs...)
		op.TransitionFrom = declared.Transition.From
	}
	return op, nil
}

// refuseRowInput stops before an application is generated for an operation the
// declared route can never run.
func refuseRowInput(form operations.OperationForm, operationID string) error {
	for _, message := range form.Messages {
		if message.Kind == operations.ReasonRowInputNotInRequest {
			return fmt.Errorf("operation %s: %s", operationID, message.Message)
		}
	}
	return nil
}

func quoteList(names []string) string {
	var b bytes.Buffer
	b.WriteString("[]string{")
	for i, name := range names {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Quote(name))
	}
	b.WriteString("}")
	return b.String()
}

// operationSource is the generated operation.go. It imports only the standard
// library and does not depend on the reader file.
func operationSource(op Operation) []byte {
	var b bytes.Buffer
	if op.Create {
		b.WriteString("// Code generated by TEI targetgen; DO NOT EDIT.\n//\n")
		b.WriteString("// The declared create route. It relays the Host's entry page and hands what the\n")
		b.WriteString("// page sends to the Host; it holds no store, no principal and no grant.\n\n")
		b.WriteString("package main\n\nimport (\n\t\"bytes\"\n\t\"encoding/json\"\n\t\"io\"\n\t\"net/http\"\n\t\"net/http/httputil\"\n\t\"net/url\"\n\t\"os\"\n\t\"strings\"\n\t\"time\"\n)\n\n")
		fmt.Fprintf(&b, "const opRoute = %s\n\n", strconv.Quote(op.Route))
		b.WriteString(createOperationHandlerSource)
		return b.Bytes()
	}
	transitionInput, transitionFrom, transitionTo := "", "", ""
	if len(op.FixedInputs) == 1 {
		transitionInput = string(op.FixedInputs[0].Name)
		transitionFrom = op.TransitionFrom
		transitionTo = op.FixedInputs[0].Value
	}
	b.WriteString("// Code generated by TEI targetgen; DO NOT EDIT.\n//\n")
	b.WriteString("// The declared update route. It validates the request against the declaration\n")
	b.WriteString("// and forwards it to the Host; it holds no store, no principal and no grant.\n\n")
	b.WriteString("package main\n\nimport (\n\t\"bytes\"\n\t\"encoding/json\"\n\t\"io\"\n\t\"net/http\"\n\t\"os\"\n\t\"strings\"\n\t\"time\"\n)\n\n")
	if op.Writer != "" {
		fmt.Fprintf(&b, "const opWriter = %s\n\n", strconv.Quote(op.Writer))
	}
	fmt.Fprintf(&b, "const (\n\topOperation = %s\n\topRoute     = %s\n\topVersioned = %t\n\t// opResumable says that a save can be looked up: only with an explicit writer.\n\topResumable = %t\n\t// opTransitionInput is the server-bound transition input. It is never accepted from the caller.\n\topTransitionInput = %s\n\topTransitionFrom  = %s\n\topTransitionTo    = %s\n\topTransitionToJSON = %s\n\t// opRevision is the Workspace revision this program was generated from.\n\topRevision = %s\n)\n\n",
		strconv.Quote(op.ID), strconv.Quote(op.Route), op.Versioned, op.Writer != "",
		strconv.Quote(transitionInput), strconv.Quote(transitionFrom), strconv.Quote(transitionTo),
		strconv.Quote(strconv.Quote(transitionTo)), strconv.Quote(op.Revision))
	fmt.Fprintf(&b, "var (\n\topKey     = %s\n\topMutable = %s\n)\n\n", quoteList(op.Key), quoteList(op.Mutable))
	handler := operationHandlerSource
	if op.DetailRelation != "" {
		handler = guardedOperationHandlerSource
	}
	if op.Writer != "" {
		handler = mustReplaceOnce(handler,
			"\tforward.Header.Set(\"Content-Type\", \"application/json\")\n",
			"\tforward.Header.Set(\"Content-Type\", \"application/json\")\n\tforward.Header.Set(\"X-Tei-Writer\", opWriter)\n")
	}
	b.WriteString(handler)
	return b.Bytes()
}

// suffixOperationSource gives the identifiers of one generated operation file
// a unique suffix. The template is deliberately reused rather than duplicated:
// each additional operation in the same generated application still carries
// exactly the single-operation route logic (fixed values, key, expected state,
// revision and the one-attempt forward).
func suffixOperationSource(source, suffix string) []byte {
	for _, name := range []string{
		"operationAnswer", "operationHandler", "forwardOperation", "operationPage", "opTransitionToJSON",
		"opTransitionInput", "opTransitionFrom", "opTransitionTo",
		"opOperation", "opResumable", "opVersioned", "opRevision", "opMutable", "opRoute", "opKey", "answer",
	} {
		source = strings.ReplaceAll(source, name, name+suffix)
	}
	return []byte(source)
}

// createOperationHandlerSource is the update's route without what only an update
// has (key, changeable inputs, read state, revision, lookup): the one attempt and
// the reading of the Host's answer stay the same text.
var createOperationHandlerSource = func() string {
	head, _, found := strings.Cut(operationHandlerSource, "func operationHandler(w")
	_, forward, sends := strings.Cut(operationHandlerSource, "func forwardOperation(")
	if !found || !sends {
		panic("the declared update route has no part that sends the request")
	}
	head = mustReplaceOnce(head, `		if opResumable {
			mux.HandleFunc(opRoute+"/result", func(w http.ResponseWriter, r *http.Request) {
				operationHandlerFor(w, r, true)
			})
		}
`, "")
	forward = mustReplaceOnce(forward, `	revision, _ := json.Marshal(opRevision)
	body["workspaceRevision"] = revision
`, "")
	// The update answers three 5xx refusals as rejected; a create only the first,
	// so a create whose permission could not be read stays unknown.
	forward = mustReplaceOnce(forward, `(host200.Code == "ENVIRONMENT_PREREQUISITE_MISMATCH" || host200.Code == "TARGET_PERMISSION_UNAVAILABLE" || host200.Code == "RECEIPT_UNAVAILABLE")`,
		`host200.Code == "ENVIRONMENT_PREREQUISITE_MISMATCH"`)
	forward = mustReplaceOnce(forward, `	// A 5xx does not say that nothing was written, except these three refusals.
	// The Host answers them before the change, or after it undid the change: the
	// database's isolation differs, the target permission cannot be read, or there
	// is no place for the receipt a resumable save needs.
`, `	// A 5xx does not say that nothing was written, except this one refusal: the
	// Host answers it before the change, when the database's isolation differs.
`)
	return head + createHandlerSource + "func forwardOperation(" + forward + operationPageSource
}()

const createHandlerSource = `func operationHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		operationPage(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		answer(w, http.StatusMethodNotAllowed, operationAnswer{Status: "rejected", Code: "METHOD_NOT_ALLOWED"})
		return
	}
	host := strings.TrimRight(os.Getenv("TEI_TARGET_HOST_URL"), "/")
	if host == "" {
		answer(w, http.StatusServiceUnavailable, operationAnswer{Status: "rejected", Code: "HOST_NOT_CONFIGURED", Message: "no Host authenticates and authorizes the change, so no write starts"})
		return
	}
	var body map[string]json.RawMessage
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
		answer(w, http.StatusBadRequest, operationAnswer{Status: "rejected", Code: "INVALID_REQUEST", Message: err.Error()})
		return
	}
	forwardOperation(w, r, host, opRoute, "", false, body)
}

`

const operationPageSource = `
// operationPage relays the Host's entry page, with the cookie that lets the page
// send. The page posts to the route it was read from, which is this one.
func operationPage(w http.ResponseWriter, r *http.Request) {
	target, err := url.Parse(os.Getenv("TEI_TARGET_HOST_URL"))
	if err != nil || target.Host == "" {
		http.Error(w, "no Host serves the entry page", http.StatusServiceUnavailable)
		return
	}
	(&httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) { p.SetURL(target) },
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "the Host did not answer", http.StatusBadGateway)
		},
	}).ServeHTTP(w, r)
}
`

const operationHandlerSource = `func init() {
	previous := serveRoutes
	serveRoutes = func(mux *http.ServeMux) {
		previous(mux)
		mux.HandleFunc(opRoute, operationHandler)
		if opResumable {
			mux.HandleFunc(opRoute+"/result", func(w http.ResponseWriter, r *http.Request) {
				operationHandlerFor(w, r, true)
			})
		}
	}
}

// operationAnswer separates what happened from why: applied, rejected (nothing
// was written) or unknown (the Host may have committed; read the row, do not
// resend).
type operationAnswer struct {
	Status   string ` + "`json:\"status\"`" + `
	Code     string ` + "`json:\"code,omitempty\"`" + `
	Conflict string ` + "`json:\"conflict,omitempty\"`" + `
	Message  string ` + "`json:\"message,omitempty\"`" + `
}

func answer(w http.ResponseWriter, status int, a operationAnswer) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(a)
}

func operationHandler(w http.ResponseWriter, r *http.Request) {
	operationHandlerFor(w, r, false)
}

func operationHandlerFor(w http.ResponseWriter, r *http.Request, lookup bool) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		answer(w, http.StatusMethodNotAllowed, operationAnswer{Status: "rejected", Code: "METHOD_NOT_ALLOWED"})
		return
	}
	// Never send a lookup to the update endpoint (including older Hosts).
	markers := r.Header.Values("X-Tei-Lookup")
	if (lookup && (len(markers) != 1 || markers[0] != "1")) || (!lookup && len(markers) != 0) {
		answer(w, http.StatusBadRequest, operationAnswer{Status: "unknown", Code: "INVALID_LOOKUP_ROUTE"})
		return
	}
	path := opRoute
	if lookup {
		path += "/result"
		w.Header().Set("Cache-Control", "no-store")
	}
	attempt := r.Header.Get("X-Tei-Attempt")
	host := strings.TrimRight(os.Getenv("TEI_TARGET_HOST_URL"), "/")
	if host == "" {
		answer(w, http.StatusServiceUnavailable, operationAnswer{Status: "rejected", Code: "HOST_NOT_CONFIGURED", Message: "no Host authenticates and authorizes the change, so no write starts"})
		return
	}
	var body map[string]json.RawMessage
	requestBytes, readErr := io.ReadAll(io.LimitReader(r.Body, (1<<16)+1))
	if readErr != nil || len(requestBytes) > 1<<16 || json.Unmarshal(requestBytes, &body) != nil || body == nil {
		answer(w, http.StatusBadRequest, operationAnswer{Status: "rejected", Code: "INVALID_REQUEST"})
		return
	}
	// Only discovery has no attempt. The Host derives the subject and scope
	// from its authenticated context. No client-provided filters are accepted.
	if lookup && len(body) == 1 && string(body["pending"]) == "true" && len(r.Header.Values("X-Tei-Attempt")) == 0 {
		forwardOperation(w, r, host, path, "", true, body)
		return
	}
	if lookup || len(r.Header.Values("X-Tei-Attempt")) != 0 {
		if !opResumable || len(r.Header.Values("X-Tei-Attempt")) != 1 || len(attempt) != 32 || strings.Trim(attempt, "0123456789abcdef") != "" {
			answer(w, http.StatusBadRequest, operationAnswer{Status: "unknown", Code: "INVALID_ATTEMPT"})
			return
		}
	}
	// A resume carries no editable values. Derive both route and generation
	// here, then let the Host restore the authenticated receipt material.
	if lookup && len(body) == 1 && (string(body["resume"]) == "true" || string(body["acknowledge"]) == "true") {
		forwardOperation(w, r, host, path, attempt, lookup, body)
		return
	}
	allowed := map[string]bool{"expected": true}
	if opVersioned {
		allowed["expectedVersion"] = true
	}
	for _, name := range opKey {
		allowed[name] = true
	}
	for _, name := range opMutable {
		allowed[name] = true
	}
	for name := range body {
		if !allowed[name] {
			answer(w, http.StatusBadRequest, operationAnswer{Status: "rejected", Code: "INVALID_REQUEST", Message: "field " + name + " is not part of this operation"})
			return
		}
	}
	for _, name := range opKey {
		var value string
		if json.Unmarshal(body[name], &value) != nil || value == "" {
			answer(w, http.StatusUnprocessableEntity, operationAnswer{Status: "rejected", Code: "KEY_INCOMPLETE", Message: "the request must carry the whole key: " + strings.Join(opKey, ", ")})
			return
		}
	}
	changed := 0
	for _, name := range opMutable {
		if _, sent := body[name]; sent {
			changed++
		}
	}
	if opTransitionInput != "" {
		changed++
	}
	if changed == 0 {
		answer(w, http.StatusUnprocessableEntity, operationAnswer{Status: "rejected", Code: "NOTHING_TO_SET"})
		return
	}
	if _, ok := body["expected"]; (!ok && opTransitionInput == "") || (opVersioned && body["expectedVersion"] == nil) {
		answer(w, http.StatusUnprocessableEntity, operationAnswer{Status: "rejected", Code: "PRECONDITION_REQUIRED", Message: "state the values that were read"})
		return
	}
	if opTransitionInput != "" {
		if _, supplied := body[opTransitionInput]; supplied {
			answer(w, http.StatusUnprocessableEntity, operationAnswer{Status: "rejected", Code: "TRANSITION_TARGET_FIXED", Message: "the transition input is server-fixed"})
			return
		}
		// A transition is not a caller-chosen mutable field. The generated
		// route supplies the declared target; the Host still checks the stored
		// source and applies the same fixed binding to direct requests.
		body[opTransitionInput] = json.RawMessage(opTransitionToJSON)
	}
	// The generation, not the caller, says which Workspace this program is from.
	forwardOperation(w, r, host, path, attempt, lookup, body)
}

func forwardOperation(w http.ResponseWriter, r *http.Request, host, path, attempt string, lookup bool, body map[string]json.RawMessage) {
	revision, _ := json.Marshal(opRevision)
	body["workspaceRevision"] = revision
	payload, err := json.Marshal(body)
	if err != nil {
		answer(w, http.StatusInternalServerError, operationAnswer{Status: "rejected", Code: "OPERATION_INTERNAL_ERROR", Message: err.Error()})
		return
	}
	forward, err := http.NewRequestWithContext(r.Context(), http.MethodPost, host+path, bytes.NewReader(payload))
	if err != nil {
		answer(w, http.StatusInternalServerError, operationAnswer{Status: "rejected", Code: "OPERATION_INTERNAL_ERROR", Message: err.Error()})
		return
	}
	// The caller's credentials travel unchanged; the Host decides who they are.
	for name, values := range r.Header {
		switch http.CanonicalHeaderKey(name) {
		case "Content-Length", "Content-Type", "Host", "X-Tei-Lookup", "Connection", "X-Tei-Writer":
			continue
		}
		for _, value := range values {
			forward.Header.Add(name, value)
		}
	}
	forward.Header.Set("Content-Type", "application/json")
	if lookup {
		forward.Header.Set("X-Tei-Lookup", "1")
	}
	unknown := operationAnswer{Status: "unknown", Code: "HOST_OUTCOME_UNKNOWN", Message: "the change may or may not have been applied; read the row before deciding, do not resend"}
	// One attempt only: a resend after an unknown outcome could apply twice.
	// Without GetBody the transport cannot replay the POST by itself, which it
	// otherwise does when the caller sent an idempotency header.
	forward.GetBody = nil
	// A redirect is not followed either: the page it leads to cannot say whether
	// the Host wrote, so a redirected save stays unknown.
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(forward)
	if err != nil {
		answer(w, http.StatusBadGateway, unknown)
		return
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20+1))
	if err != nil {
		answer(w, http.StatusBadGateway, unknown)
		return
	}
	var host200 operationAnswer
	if lookup {
		unavailable := operationAnswer{Status: "unknown", Code: "LOOKUP_UNAVAILABLE"}
		// A lookup of one attempt goes on: it tells "no receipt" from "no answer".
		if (attempt == "" || string(body["acknowledge"]) == "true") && (response.StatusCode != http.StatusOK || len(raw) > 1<<20) {
			answer(w, http.StatusBadGateway, unavailable)
			return
		}
		if attempt == "" {
			var list struct {
				Status string ` + "`json:\"status\"`" + `
				Attempts []string ` + "`json:\"attempts\"`" + `
			}
			if json.Unmarshal(raw, &list) != nil || list.Status != "pending" || list.Attempts == nil || len(list.Attempts) > 100 {
				answer(w, http.StatusBadGateway, unavailable)
				return
			}
			seen := make(map[string]bool)
			for _, id := range list.Attempts {
				if len(id) != 32 || strings.Trim(id, "0123456789abcdef") != "" || seen[id] {
					answer(w, http.StatusBadGateway, unavailable)
					return
				}
				seen[id] = true
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(list)
			return
		}
		if len(body) == 2 && string(body["acknowledge"]) == "true" {
			if json.Unmarshal(raw, &host200) == nil && host200.Status == "acknowledged" &&
				len(response.Header.Values("X-Tei-Attempt")) == 1 && response.Header.Get("X-Tei-Attempt") == attempt {
				w.Header().Set("X-Tei-Attempt", attempt)
				answer(w, http.StatusOK, operationAnswer{Status:"acknowledged"})
			} else {
				answer(w, http.StatusBadGateway, unavailable)
			}
			return
		}
		// An ordinary applied response or even a valid receipt for a different
		// attempt cannot confirm this request. Lookup failures never mean a
		// rejected save and are never retry instructions for the mutation.
		if response.StatusCode == http.StatusOK && len(raw) <= 1<<20 &&
			json.Unmarshal(raw, &host200) == nil && host200.Status == "applied" &&
			host200.Code == "LOOKUP_CONFIRMED" && host200.Conflict == "" &&
			len(response.Header.Values("X-Tei-Attempt")) == 1 && response.Header.Get("X-Tei-Attempt") == attempt {
			w.Header().Set("X-Tei-Attempt", attempt)
			answer(w, http.StatusOK, host200)
		} else if response.StatusCode == http.StatusConflict && len(raw) <= 1<<20 &&
			json.Unmarshal(raw, &host200) == nil && host200.Status == "unknown" &&
			host200.Code == "LOOKUP_NOT_RECORDED" && host200.Conflict == "" {
			// The Host looked and holds no receipt it can show. That is not proof
			// that nothing was written, but it is not a failed lookup either.
			answer(w, http.StatusBadGateway, operationAnswer{Status: "unknown", Code: "LOOKUP_NOT_RECORDED"})
		} else {
			answer(w, http.StatusBadGateway, operationAnswer{Status: "unknown", Code: "LOOKUP_UNAVAILABLE"})
		}
		return
	}
	parsed := len(raw) <= 1<<20 && json.Unmarshal(raw, &host200) == nil && (host200.Status == "applied" || host200.Status == "rejected" || host200.Status == "unknown")
	// A body that starts as a JSON object is an attempted operation answer
	// unless it is one complete object without a status. An attempt that cannot
	// be read does not establish that nothing was written.
	attempted := false
	if text := bytes.TrimSpace(raw); bytes.HasPrefix(text, []byte("{")) {
		var fields map[string]json.RawMessage
		broken := len(raw) > 1<<20 || json.Unmarshal(text, &fields) != nil
		_, statesStatus := fields["status"]
		attempted = broken || statesStatus
	}
	switch {
	case parsed && host200.Status == "applied" && response.StatusCode == http.StatusOK:
		answer(w, http.StatusOK, host200)
	// A 5xx does not say that nothing was written, except these three refusals.
	// The Host answers them before the change, or after it undid the change: the
	// database's isolation differs, the target permission cannot be read, or there
	// is no place for the receipt a resumable save needs.
	case parsed && host200.Status == "rejected" && response.StatusCode >= 400 &&
		(response.StatusCode < 500 || response.StatusCode == http.StatusServiceUnavailable && host200.Conflict == "" &&
			(host200.Code == "ENVIRONMENT_PREREQUISITE_MISMATCH" || host200.Code == "TARGET_PERMISSION_UNAVAILABLE" || host200.Code == "RECEIPT_UNAVAILABLE")):
		answer(w, response.StatusCode, host200)
	case parsed && host200.Status == "unknown":
		answer(w, http.StatusBadGateway, host200)
	case !parsed && !attempted && response.StatusCode >= 400 && response.StatusCode < 500:
		// The Host refused before running the change (session, CSRF, route or
		// authorization): nothing was written.
		answer(w, response.StatusCode, operationAnswer{Status: "rejected", Code: "HOST_REFUSED", Message: strings.TrimSpace(string(raw))})
	default:
		answer(w, http.StatusBadGateway, unknown)
	}
}
`
