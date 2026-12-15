package mdpverify

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/screenhtml"
	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
)

// The real-browser observation of the write path (U8 acceptance condition 5, in
// a real browser): a person fills the generated screen's form, submits it, and
// reads the business answer the page shows. The HTTP-level contract is pinned by
// TestGeneratedScreenFormReachesTheReceiptRoute; this test adds what that one
// cannot see — the form is operable by a person in a browser, and the answer the
// browser displays is the same business vocabulary.
//
// Skipped unless TEI_PLAYWRIGHT_ROOT (playwright-core) and TEI_TEST_BROWSER
// (a Chrome binary) are set: a missing browser must not read as a pass.
func TestGeneratedScreenFormSubmitsInARealBrowser(t *testing.T) {
	playwrightRoot := os.Getenv("TEI_PLAYWRIGHT_ROOT")
	if playwrightRoot == "" {
		t.Skip("TEI_PLAYWRIGHT_ROOT is unset; the generated form was not driven in a browser")
	}
	browser := os.Getenv("TEI_TEST_BROWSER")
	if browser == "" {
		t.Skip("TEI_TEST_BROWSER is unset; the generated form was not driven in a browser")
	}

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
	// shipped workspace derives no collection operation. This browser case needs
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

	contract, err := operations.BuildOperationContract(world, "roster", "roster.save_collection.school.course")
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	requestFor := func(form url.Values) (saveEnrollmentsRequest, error) {
		courseID, err := strconv.ParseInt(form.Get("course_id"), 10, 64)
		if err != nil {
			return saveEnrollmentsRequest{}, err
		}
		var rows []enrollmentRow
		if err := json.Unmarshal([]byte(form.Get("enrollments")), &rows); err != nil {
			return saveEnrollmentsRequest{}, err
		}
		return collectionRequestFromInputs(contractInputsOf(contract), courseID, map[string]string{
			"detail_digest":             form.Get("detail_digest"),
			"school.course.course_name": currentName(),
		}, rows, currentName())
	}

	saveID := "roster.save_collection.school.course"
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		rendered, err := screenhtml.Render(operations.WithCommandBase(operations.BuildScreenMarkup(screen), "/command"))
		if err != nil {
			http.Error(w, "render", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(rendered)
	})
	mux.HandleFunc("/command/"+saveID, func(w http.ResponseWriter, r *http.Request) {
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
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	// The form values a person would enter, written to a file the adapter reads.
	digest := readDetailDigest(t, reader, 1)
	valuesFile := filepath.Join(t.TempDir(), "values.json")
	if err := os.WriteFile(valuesFile, []byte(`{
		"course_id": "1",
		"detail_digest": "`+digest+`",
		"enrollments": "[{\"EnrollmentID\":4001,\"StudentID\":101,\"Grade\":\"93.0\",\"Status\":\"graded\"}]"
	}`), 0o644); err != nil {
		t.Fatal(err)
	}

	adapter := filepath.Join("..", "..", "..", "tools", "reference-browse-read-dom", "screen_command_dom.mjs")
	command := exec.Command("node", adapter, browser, srv.URL+"/", playwrightRoot,
		strconv.Itoa(1280), strconv.Itoa(800), valuesFile, saveID)
	var stdout, stderr strings.Builder
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("the browser adapter failed: %v\nstdout:\n%s\nstderr:\n%s",
			err, stdout.String(), stderr.String())
	}
	var observation struct {
		FormID     string            `json:"formId"`
		BodyText   string            `json:"bodyText"`
		Answer     map[string]string `json:"answer"`
		PageErrors []any             `json:"pageErrors"`
	}
	if err := json.Unmarshal([]byte(stdout.String()), &observation); err != nil {
		t.Fatalf("the adapter did not answer with JSON: %v\n%s", err, stdout.String())
	}
	if len(observation.PageErrors) != 0 {
		t.Fatalf("the page raised script errors: %v", observation.PageErrors)
	}
	if observation.Answer == nil {
		t.Fatalf("the browser received no JSON answer:\n%s", observation.BodyText)
	}
	if observation.Answer["status"] != "committed" {
		t.Fatalf("the browser's answer is %v, want committed", observation.Answer)
	}
	if receipts := receiptCount(); receipts != 1 {
		t.Fatalf("the committed save recorded %d receipts", receipts)
	}

	// The same submission again: the receipt answers replayed, so a person who
	// retries in the browser is not told a second save happened. Go refuses to
	// run one exec.Cmd twice ("exec: already started"), so the retry builds its
	// own command and its own output buffers.
	var retryStdout, retryStderr strings.Builder
	retry := exec.Command("node", adapter, browser, srv.URL+"/", playwrightRoot,
		strconv.Itoa(1280), strconv.Itoa(800), valuesFile, saveID)
	retry.Stdout = &retryStdout
	retry.Stderr = &retryStderr
	if err := retry.Run(); err != nil {
		t.Fatalf("the browser adapter failed on retry: %v\nstderr:\n%s", err, retryStderr.String())
	}
	if err := json.Unmarshal([]byte(retryStdout.String()), &observation); err != nil {
		t.Fatalf("the adapter did not answer with JSON on retry: %v", err)
	}
	if observation.Answer["status"] != "replayed" {
		t.Fatalf("the browser's retry answer is %v, want replayed", observation.Answer)
	}
	if receipts := receiptCount(); receipts != 1 {
		t.Fatalf("the replay added a receipt: %d", receipts)
	}

	// A second writer changes the set after the page read its digest. The next
	// browser submission states the now-stale digest and must see the declared
	// conflict, with the independent reader observing no write. This is the
	// stale-digest DOM observation in a real browser (#8364 D5).
	detailCount := func() int {
		var n int
		if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&n); err != nil {
			t.Fatalf("read detail rows: %v", err)
		}
		return n
	}
	staleDigest := readDetailDigest(t, reader, 1)
	if _, err := writer.ExecContext(ctx,
		`INSERT INTO public.school_enrollments (enrollment_id, course_id, student_id, grade, status)
		 VALUES (4999, 1, 199, '60.0', 'graded')`); err != nil {
		t.Fatalf("the concurrent detail change: %v", err)
	}
	beforeDetail := detailCount()
	staleValues := filepath.Join(t.TempDir(), "stale-values.json")
	if err := os.WriteFile(staleValues, []byte(`{
		"course_id": "1",
		"detail_digest": "`+staleDigest+`",
		"enrollments": "[{\"EnrollmentID\":4002,\"StudentID\":102,\"Grade\":\"70.0\",\"Status\":\"graded\"}]"
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var staleStdout, staleStderr strings.Builder
	stale := exec.Command("node", adapter, browser, srv.URL+"/", playwrightRoot,
		strconv.Itoa(1280), strconv.Itoa(800), staleValues, saveID)
	stale.Stdout = &staleStdout
	stale.Stderr = &staleStderr
	if err := stale.Run(); err != nil {
		t.Fatalf("the stale-digest browser submission failed: %v\nstderr:\n%s", err, staleStderr.String())
	}
	var staleObservation struct {
		BodyText   string            `json:"bodyText"`
		Answer     map[string]string `json:"answer"`
		PageErrors []any             `json:"pageErrors"`
	}
	if err := json.Unmarshal([]byte(staleStdout.String()), &staleObservation); err != nil {
		t.Fatalf("the stale-digest adapter did not answer with JSON: %v\n%s", err, staleStdout.String())
	}
	if len(staleObservation.PageErrors) != 0 {
		t.Fatalf("the stale-digest page raised script errors: %v", staleObservation.PageErrors)
	}
	if staleObservation.Answer == nil || staleObservation.Answer["status"] != string(effectcommit.StatusConflict) {
		t.Fatalf("the stale-digest browser answer is %v, want the declared conflict:\n%s", staleObservation.Answer, staleObservation.BodyText)
	}
	if after := detailCount(); after != beforeDetail {
		t.Fatalf("the conflicted browser save changed the detail set: %d -> %d", beforeDetail, after)
	}
	if receipts := receiptCount(); receipts != 1 {
		t.Fatalf("the conflicted browser save added a receipt: %d", receipts)
	}

	// An empty replacement set is a legitimate save (#8364 D5 "空集合を含む"):
	// stating the current digest and an empty enrollments array removes every
	// detail row. The browser sees committed, and the independent reader sees
	// zero rows — the empty set is not refused as a missing input.
	emptyDigest := readDetailDigest(t, reader, 1)
	emptyValues := filepath.Join(t.TempDir(), "empty-values.json")
	if err := os.WriteFile(emptyValues, []byte(`{
		"course_id": "1",
		"detail_digest": "`+emptyDigest+`",
		"enrollments": "[]"
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var emptyStdout, emptyStderr strings.Builder
	empty := exec.Command("node", adapter, browser, srv.URL+"/", playwrightRoot,
		strconv.Itoa(1280), strconv.Itoa(800), emptyValues, saveID)
	empty.Stdout = &emptyStdout
	empty.Stderr = &emptyStderr
	if err := empty.Run(); err != nil {
		t.Fatalf("the empty-set browser submission failed: %v\nstderr:\n%s", err, emptyStderr.String())
	}
	var emptyObservation struct {
		BodyText   string            `json:"bodyText"`
		Answer     map[string]string `json:"answer"`
		PageErrors []any             `json:"pageErrors"`
	}
	if err := json.Unmarshal([]byte(emptyStdout.String()), &emptyObservation); err != nil {
		t.Fatalf("the empty-set adapter did not answer with JSON: %v\n%s", err, emptyStdout.String())
	}
	if len(emptyObservation.PageErrors) != 0 {
		t.Fatalf("the empty-set page raised script errors: %v", emptyObservation.PageErrors)
	}
	if emptyObservation.Answer == nil || emptyObservation.Answer["status"] != string(effectcommit.StatusCommitted) {
		t.Fatalf("the empty-set browser answer is %v, want committed:\n%s", emptyObservation.Answer, emptyObservation.BodyText)
	}
	if after := detailCount(); after != 0 {
		t.Fatalf("the empty replacement left %d detail rows, want 0", after)
	}
	if receipts := receiptCount(); receipts != 2 {
		t.Fatalf("the empty-set save did not record its receipt: %d, want 2", receipts)
	}

	t.Logf("U8 observed in a real browser: the generated form was filled and submitted, the answer " +
		"the page showed was committed then replayed; after a concurrent writer changed the set, a stale " +
		"digest was refused as the declared conflict without changing rows or receipts; an empty replacement " +
		"set with the current digest committed and removed every detail row")
}
