package mdpverify

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/screenhtml"
	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
)

// TestGeneratedScreenFormReachesTheReceiptRoute closes the U8 acceptance
// conditions 1-4 from plan/design/GENERATED_SCREEN_EXECUTION_CONNECTION_2026-12-09.md.
//
// The generated screen's form target, once a deployment supplies a command base,
// names a path the deployment serves. This test implements that path the way the
// design says a deployment does: one POST per placed operation, and the same
// effectcommit Runner the CLI verification uses behind it. The answers are then
// the same business vocabulary (committed / replayed / resource-conflict) and the
// same receipt record, so a browser posting the generated form and the CLI
// running the same operation cannot disagree about what happened.
func TestGeneratedScreenFormReachesTheReceiptRoute(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)
	_, runner, grant := newAggregateFixture(t, dsn)

	world, _ := loadWorld(t)
	// The shared fixture declares two capabilities that can replace the same
	// relation (school.enrollment.save_all and save_all_direct). The derivation
	// refuses to choose one by ID (#8095 S-8095-ID1, fail-closed), so the
	// shipped workspace derives no collection operation. This HTTP case needs
	// ONE derivable collection operation: it removes the direct capability from
	// an in-memory copy of the World (the shipped workspace stays unchanged;
	// case12/13 still exercise save_all_direct directly).
	withoutDirect := world
	for i := range withoutDirect.Semantics {
		caps := withoutDirect.Semantics[i].Capabilities[:0:0]
		for _, capability := range withoutDirect.Semantics[i].Capabilities {
			if capability.ID != "school.enrollment.save_all_direct" {
				caps = append(caps, capability)
			}
		}
		withoutDirect.Semantics[i].Capabilities = caps
	}
	world = withoutDirect
	ensureTables(t, writer, world)
	seedCoursesAndEnrollments(t, writer)

	screen, err := operations.BuildApplicationScreen(world, "roster")
	if err != nil {
		t.Fatalf("build the screen: %v", err)
	}
	contract, err := operations.BuildOperationContract(world, "roster", "roster.save_collection.school.course")
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	shape := contractInputsOf(contract)
	plain := newCollectionAdapter(world, writer)
	ctx := context.Background()

	currentName := func() string {
		var name string
		if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=1`).Scan(&name); err != nil {
			t.Fatalf("read the header name: %v", err)
		}
		return name
	}
	receiptCount := func() int {
		var n int
		if err := reader.QueryRow(`SELECT count(*) FROM "` + aggregateEffectSchema + `"."receipts"`).Scan(&n); err != nil {
			t.Fatalf("read receipts: %v", err)
		}
		return n
	}
	detailCount := func() int {
		var n int
		if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&n); err != nil {
			t.Fatalf("read detail rows: %v", err)
		}
		return n
	}

	var baseURL string
	requestFor := func(form url.Values) (saveEnrollmentsRequest, error) {
		courseID, err := strconv.ParseInt(form.Get("course_id"), 10, 64)
		if err != nil {
			return saveEnrollmentsRequest{}, err
		}
		var rows []enrollmentRow
		if err := json.Unmarshal([]byte(form.Get("enrollments")), &rows); err != nil {
			return saveEnrollmentsRequest{}, err
		}
		return collectionRequestFromInputs(shape, courseID, map[string]string{
			"detail_digest":             form.Get("detail_digest"),
			"school.course.course_name": currentName(),
		}, rows, currentName())
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		markup := operations.WithCommandBase(operations.BuildScreenMarkup(screen), baseURL+"/command")
		doc, err := screenhtml.Render(markup)
		if err != nil {
			http.Error(w, "render", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(doc)
	})
	// The receipt route: bind the placed operation to its exact path.
	mux.HandleFunc("/command/roster.save_collection.school.course", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		request, err := requestFor(r.PostForm)
		if err != nil {
			http.Error(w, "request: "+err.Error(), http.StatusBadRequest)
			return
		}
		intent, err := aggregateIntent(request)
		if err != nil {
			http.Error(w, "intent: "+err.Error(), http.StatusInternalServerError)
			return
		}
		req, err := submit.RequestFromGrant(aggregateSpec, grant, intent)
		if err != nil {
			http.Error(w, "request: "+err.Error(), http.StatusInternalServerError)
			return
		}
		result, err := runner.Execute(ctx, req, grant)
		if err != nil {
			http.Error(w, "execute: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": string(result.Status)})
	})
	// The plain transaction route: it has no operation identity, so the declared
	// receipt requirement must refuse it before any transaction opens.
	mux.HandleFunc("/plain/", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		request, err := requestFor(r.PostForm)
		if err != nil {
			http.Error(w, "request: "+err.Error(), http.StatusBadRequest)
			return
		}
		if _, err := plain.save(ctx, "school.enrollment.save_all", request); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]string{"status": "refused", "reason": err.Error()})
			return
		}
		http.Error(w, "the plain route accepted a receipt-required save", http.StatusInternalServerError)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	baseURL = srv.URL

	// ── The generated document names a served path ─────────────────────────
	response, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("get the generated screen: %v", err)
	}
	const maxPageBytes = 1 << 20
	doc, err := io.ReadAll(io.LimitReader(response.Body, maxPageBytes+1))
	response.Body.Close()
	if err != nil {
		t.Fatalf("read the generated screen: %v", err)
	}
	if len(doc) > maxPageBytes {
		t.Fatal("the generated screen exceeds the test read limit")
	}
	page := string(doc)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("the generated screen answered %d", response.StatusCode)
	}
	formPattern := regexp.MustCompile(`<form method="([a-z]+)" action="([^"]+)" id="([^"]+)">`)
	forms := formPattern.FindAllStringSubmatch(page, -1)
	if len(forms) == 0 {
		t.Fatalf("the generated screen carries no form")
	}
	var saveAction string
	for _, form := range forms {
		if form[3] != "roster.save_collection.school.course" {
			continue
		}
		if form[1] != "post" {
			t.Fatalf("the save form is not a POST: %q", form[1])
		}
		saveAction = form[2]
	}
	if saveAction != srv.URL+"/command/roster.save_collection.school.course" {
		t.Fatalf("the save form's action is not the served path: %q", saveAction)
	}

	// ── Condition 5: the page a browser receives and the CLI's answer agree ─
	//
	// The CLI-facing answer is the operation form the CLI prints (its own
	// projection of the same contract). The browser-facing answer is what the
	// served page displays beside the form: the declared outcomes and the rules.
	// A person reading the page and an operator reading the CLI must not be told
	// different things about the same operation.
	formAnswer, err := operations.BuildOperationForm(world, "roster", "roster.save_collection.school.course")
	if err != nil {
		t.Fatalf("build the CLI-facing form: %v", err)
	}
	start := strings.Index(page, `id="roster.save_collection.school.course"`)
	if start < 0 {
		t.Fatalf("the save form is not in the page")
	}
	rest := page[start:]
	end := strings.Index(rest, "</section>")
	if end < 0 {
		end = len(rest)
	}
	block := rest[:end]
	pageOutcomes := codesIn(block, `class="outcomes"`)
	pageRules := codesIn(block, `class="rules"`)
	cliOutcomes := make([]string, 0, len(formAnswer.Actions))
	for _, action := range formAnswer.Actions {
		cliOutcomes = append(cliOutcomes, string(action.Outcome))
	}
	cliRules := make([]string, 0, len(formAnswer.Messages))
	for _, message := range formAnswer.Messages {
		cliRules = append(cliRules, string(message.Rule))
	}
	if !sameSet(pageOutcomes, cliOutcomes) {
		t.Fatalf("the page's confirmed results %v differ from the CLI's %v", pageOutcomes, cliOutcomes)
	}
	if !sameSet(pageRules, cliRules) {
		t.Fatalf("the page's rules %v differ from the CLI's %v", pageRules, cliRules)
	}
	if formAnswer.Binding == "" {
		t.Fatalf("the CLI-facing form names no binding for a save the screen offers")
	}

	// ── Condition 1: the posted form commits and records a receipt ─────────
	digest := readDetailDigest(t, reader, 1)
	form := url.Values{}
	form.Set("course_id", "1")
	form.Set("detail_digest", digest)
	form.Set("enrollments", `[{"EnrollmentID":4001,"StudentID":101,"Grade":"93.0","Status":"graded"}]`)
	post := func(target string, values url.Values) (int, map[string]string) {
		t.Helper()
		resp, err := http.PostForm(target, values)
		if err != nil {
			t.Fatalf("post %s: %v", target, err)
		}
		defer resp.Body.Close()
		var body map[string]string
		json.NewDecoder(resp.Body).Decode(&body)
		return resp.StatusCode, body
	}
	// A valid body cannot select the fixed Runner through an unknown operation.
	// Check this before the real submission so a replay cannot mask an effect.
	unknownName, unknownReceipts := currentName(), receiptCount()
	unknownCode, _ := post(srv.URL+"/command/roster.unknown.school.course", form)
	if unknownCode != http.StatusNotFound {
		t.Fatalf("an unknown operation answered %d, want 404", unknownCode)
	}
	if currentName() != unknownName || readDetailDigest(t, reader, 1) != digest || receiptCount() != unknownReceipts {
		t.Fatal("the unknown operation changed the header, detail digest, or receipt count")
	}

	// A correct operation ID is still not permission to submit by GET.
	wrongMethod, err := http.Get(saveAction + "?" + form.Encode())
	if err != nil {
		t.Fatalf("get the command route: %v", err)
	}
	wrongMethod.Body.Close()
	if wrongMethod.StatusCode != http.StatusMethodNotAllowed || wrongMethod.Header.Get("Allow") != http.MethodPost {
		t.Fatalf("GET command: status=%d Allow=%q, want 405 POST", wrongMethod.StatusCode, wrongMethod.Header.Get("Allow"))
	}
	if currentName() != unknownName || readDetailDigest(t, reader, 1) != digest || receiptCount() != unknownReceipts {
		t.Fatal("the wrong method changed the header, detail digest, or receipt count")
	}

	code, body := post(saveAction, form)
	if code != http.StatusOK || body["status"] != string(effectcommit.StatusCommitted) {
		t.Fatalf("the posted form answered %d %v, want 200 committed", code, body)
	}
	if receipts := receiptCount(); receipts != 1 {
		t.Fatalf("the committed save recorded %d receipts", receipts)
	}

	// ── Condition 2: the same OperationID replays without a second receipt ──
	code, body = post(saveAction, form)
	if code != http.StatusOK || body["status"] != string(effectcommit.StatusReplayed) {
		t.Fatalf("the retry answered %d %v, want 200 replayed", code, body)
	}
	if receipts := receiptCount(); receipts != 1 {
		t.Fatalf("the retry added a receipt: %d", receipts)
	}

	// ── Condition 4: a stale digest is a conflict that writes nothing ───────
	freshDigest := readDetailDigest(t, reader, 1)
	if _, err := writer.ExecContext(ctx,
		`INSERT INTO public.school_enrollments (enrollment_id, course_id, student_id, grade, status)
		 VALUES (4999, 1, 199, '60.0', 'graded')`); err != nil {
		t.Fatalf("concurrent detail change: %v", err)
	}
	beforeName, beforeDetail, beforeReceipts := currentName(), detailCount(), receiptCount()
	staleForm := url.Values{}
	staleForm.Set("course_id", "1")
	staleForm.Set("detail_digest", freshDigest)
	staleForm.Set("enrollments", `[{"EnrollmentID":4001,"StudentID":101,"Grade":"93.0","Status":"graded"}]`)
	code, body = post(saveAction, staleForm)
	if code != http.StatusOK || body["status"] != string(effectcommit.StatusConflict) {
		t.Fatalf("the stale-digest post answered %d %v, want a resource conflict", code, body)
	}
	if currentName() != beforeName || detailCount() != beforeDetail || receiptCount() != beforeReceipts {
		t.Fatalf("the conflicted save wrote: name %q->%q detail %d->%d receipts %d->%d",
			beforeName, currentName(), beforeDetail, detailCount(), beforeReceipts, receiptCount())
	}

	// ── Condition 3: the plain route is refused before any transaction ──────
	plainForm := url.Values{}
	plainForm.Set("course_id", "1")
	plainForm.Set("detail_digest", readDetailDigest(t, reader, 1))
	plainForm.Set("enrollments", `[{"EnrollmentID":4002,"StudentID":102,"Grade":"70.0","Status":"graded"}]`)
	beforeName, beforeDetail, beforeReceipts = currentName(), detailCount(), receiptCount()
	code, body = post(srv.URL+"/plain/roster.save_collection.school.course", plainForm)
	if code != http.StatusConflict || body["status"] != "refused" {
		t.Fatalf("the plain route answered %d %v, want 409 refused", code, body)
	}
	if !strings.Contains(body["reason"], "receipt required") {
		t.Fatalf("the refusal does not name the unmet requirement: %q", body["reason"])
	}
	if currentName() != beforeName || detailCount() != beforeDetail || receiptCount() != beforeReceipts {
		t.Fatalf("the refused save wrote: name %q->%q detail %d->%d receipts %d->%d",
			beforeName, currentName(), beforeDetail, detailCount(), beforeReceipts, receiptCount())
	}

	t.Logf("U8 observed: the generated form's action reached the receipt route; the posted save committed " +
		"with one receipt, the retry replayed without adding one, a stale detail digest was a conflict that " +
		"wrote nothing, and the plain route was refused before any transaction")
}

// codesIn returns the text of every <code> inside the paragraph whose class
// attribute contains want. The generated page only uses <code> for the values
// the contract stated, so the text is the value a browser renders.
func codesIn(block, want string) []string {
	at := strings.Index(block, want)
	if at < 0 {
		return nil
	}
	paragraph := block[at:]
	if stop := strings.Index(paragraph, "</p>"); stop >= 0 {
		paragraph = paragraph[:stop]
	}
	code := regexp.MustCompile(`<code>([^<]*)</code>`)
	var out []string
	for _, match := range code.FindAllStringSubmatch(paragraph, -1) {
		out = append(out, match[1])
	}
	return out
}

// sameSet reports whether two lists carry the same values, ignoring order.
func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]int, len(a))
	for _, value := range a {
		seen[value]++
	}
	for _, value := range b {
		seen[value]--
		if seen[value] < 0 {
			return false
		}
	}
	return true
}
