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
	"sync"
	"testing"

	"tei/internal/operations"
	"tei/internal/screenhtml"
	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
)

// TestTwoBrowsersRacingTheSameDigestProduceOneCommitAndOneConflict is the
// "2クライアント" half of #8364 D5 observed in real browsers: two independent
// browser processes open the same generated screen, both read the same detail
// digest, and both submit — each replacing the detail set with its OWN rows.
// The parent-row lock serialises them, so exactly one sees committed and the
// other sees the declared conflict; the independent reader then sees exactly
// the winner's rows and one receipt. Which client wins is scheduling-dependent,
// so the assertion is on the outcome PAIR and the final set, not the winner.
//
// Skipped unless TEI_PLAYWRIGHT_ROOT, TEI_TEST_BROWSER and the disposable DSN
// (TEI_MDP_PG_DSN / TEI_MDP_PG_CONFIRM_ISOLATED) are set.
func TestTwoBrowsersRacingTheSameDigestProduceOneCommitAndOneConflict(t *testing.T) {
	playwrightRoot := os.Getenv("TEI_PLAYWRIGHT_ROOT")
	if playwrightRoot == "" {
		t.Skip("TEI_PLAYWRIGHT_ROOT is unset; the two clients were not driven in browsers")
	}
	browser := os.Getenv("TEI_TEST_BROWSER")
	if browser == "" {
		t.Skip("TEI_TEST_BROWSER is unset; the two clients were not driven in browsers")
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
	world = worldWithOneCollectionCapability(world)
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
	detailIDs := func() []int64 {
		rows, err := reader.Query(`SELECT enrollment_id FROM public.school_enrollments WHERE course_id=1 ORDER BY enrollment_id`)
		if err != nil {
			t.Fatalf("read detail ids: %v", err)
		}
		defer rows.Close()
		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatalf("scan detail id: %v", err)
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("detail rows: %v", err)
		}
		return ids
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
		return collectionRequestFromInputs(shape, courseID, map[string]string{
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
	mux.HandleFunc("/command/", func(w http.ResponseWriter, r *http.Request) {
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

	// Both clients read the SAME digest, then each states it with its OWN rows.
	digest := readDetailDigest(t, reader, 1)
	clientIDs := []int64{4001, 4002}
	clientRows := []string{
		`[{"EnrollmentID":4001,"StudentID":101,"Grade":"93.0","Status":"graded"}]`,
		`[{"EnrollmentID":4002,"StudentID":102,"Grade":"70.0","Status":"graded"}]`,
	}
	valuesFiles := make([]string, len(clientIDs))
	for i := range clientIDs {
		path := filepath.Join(t.TempDir(), "client-"+strconv.Itoa(i)+".json")
		if err := os.WriteFile(path, []byte(`{
		"course_id": "1",
		"detail_digest": "`+digest+`",
		"enrollments": `+strconv.Quote(clientRows[i])+`
	}`), 0o644); err != nil {
			t.Fatal(err)
		}
		valuesFiles[i] = path
	}

	adapter := filepath.Join("..", "..", "..", "tools", "reference-browse-read-dom", "screen_command_dom.mjs")
	answers := make([]map[string]string, len(clientIDs))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range clientIDs {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			var stdout, stderr strings.Builder
			command := exec.Command("node", adapter, browser, srv.URL+"/", playwrightRoot,
				strconv.Itoa(1280), strconv.Itoa(800), valuesFiles[i], saveID)
			command.Stdout = &stdout
			command.Stderr = &stderr
			if err := command.Run(); err != nil {
				t.Errorf("client %d browser failed: %v\nstderr:\n%s", i, err, stderr.String())
				return
			}
			var observation struct {
				Answer     map[string]string `json:"answer"`
				PageErrors []any             `json:"pageErrors"`
			}
			if err := json.Unmarshal([]byte(stdout.String()), &observation); err != nil {
				t.Errorf("client %d adapter did not answer with JSON: %v\nstdout:\n%s", i, err, stdout.String())
				return
			}
			if len(observation.PageErrors) != 0 {
				t.Errorf("client %d page raised script errors: %v", i, observation.PageErrors)
			}
			answers[i] = observation.Answer
		}()
	}
	close(start)
	wg.Wait()
	if t.Failed() {
		t.Fatal("a browser client failed before the outcome could be read")
	}

	// Exactly one commit and one declared conflict, whichever client won.
	committed, conflicted, winner := 0, 0, -1
	for i, answer := range answers {
		if answer == nil {
			t.Fatalf("client %d received no JSON answer", i)
		}
		switch answer["status"] {
		case string(effectcommit.StatusCommitted):
			committed++
			winner = i
		case string(effectcommit.StatusConflict):
			conflicted++
		default:
			t.Fatalf("client %d status=%q, want committed or conflict", i, answer["status"])
		}
	}
	if committed != 1 || conflicted != 1 {
		t.Fatalf("outcomes committed=%d conflict=%d, want exactly 1 and 1", committed, conflicted)
	}

	// The independent reader sees exactly the winner's replacement and one receipt.
	ids := detailIDs()
	if len(ids) != 1 || ids[0] != clientIDs[winner] {
		t.Fatalf("stored detail ids=%v, want exactly the winner's id %d", ids, clientIDs[winner])
	}
	if receipts := receiptCount(); receipts != 1 {
		t.Fatalf("receipts=%d, want 1 (only the committed client records one)", receipts)
	}

	t.Logf("two real browsers raced the same digest: client %d committed, the other answered conflict; "+
		"the reader saw only enrollment %d and one receipt", winner, clientIDs[winner])
}
