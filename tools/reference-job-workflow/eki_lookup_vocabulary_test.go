package jobflow

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tei/internal/externalcall"
)

// The characterization here fixes an asymmetry between two vocabularies that a
// future EKI integration must not collapse: the external-call boundary's lookup
// answers (observed / not-found / error) and EKI's result-route answers
// (a result, RESULT_NOT_READY, RESULT_NOT_AVAILABLE, a missing result path).
//
// `lookup-not-found` means "nothing was sent under the identity that was asked
// about". After an admission there is a Task id, so no EKI result answer can
// mean that. Mapping EKI's "no accepted result" to not-found would release a
// retry of work that may well have run.

// ekiObservationServer answers one task's status and result route with the given
// results, so the observation can be read for each answer shape.
func ekiObservationServer(t *testing.T, taskID string, state string, resultStatus int, resultBody string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case request.URL.Path == "/v1/tasks/"+taskID && request.Method == http.MethodGet:
			writer.WriteHeader(200)
			fmt.Fprintf(writer, `{"schema":"eki.task-public-status/v1","task_id":%q,"status":%q,"terminal_code":"COMPLETED","submitted_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}`, taskID, state)
		case request.URL.Path == "/v1/tasks/"+taskID+"/result":
			writer.WriteHeader(resultStatus)
			fmt.Fprint(writer, resultBody)
		default:
			http.NotFound(writer, request)
		}
	}))
}

// TestAnEKIResultAnswerCannotMeanNothingWasSent fixes the asymmetry: every
// observed answer is a fact about a task that was already admitted, so none of
// them is the external boundary's "nothing was sent" answer, and none is
// promoted to a business effect.
func TestAnEKIResultAnswerCannotMeanNothingWasSent(t *testing.T) {
	cases := []struct {
		name          string
		resultStatus  int
		resultBody    string
		wantAvailable bool
		wantProblem   string
	}{
		{name: "a result is present", resultStatus: 200,
			resultBody:    `{"schema":"eki.task-result/v1","task_id":"tsk_v","output_digest":"sha256:aa","artifacts":[]}`,
			wantAvailable: true},
		{name: "not ready yet", resultStatus: 409,
			resultBody:  `{"code":"RESULT_NOT_READY","detail":"the task has not finished"}`,
			wantProblem: "RESULT_NOT_READY"},
		{name: "finished without an accepted result", resultStatus: 409,
			resultBody:  `{"code":"RESULT_NOT_AVAILABLE","detail":"no accepted result"}`,
			wantProblem: "RESULT_NOT_AVAILABLE"},
		{name: "this deployment has no result path", resultStatus: 501,
			resultBody: `{"code":"NOT_IMPLEMENTED","detail":"no result read path"}`,
			// The boundary keeps the answer body's own code when it has one.
			wantProblem: "NOT_IMPLEMENTED"},
		{name: "no result path and no problem code", resultStatus: 501,
			resultBody: ``,
			// Without a code the boundary names the missing path itself.
			wantProblem: "RESULT_PATH_NOT_IMPLEMENTED"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := ekiObservationServer(t, "tsk_v", "completed", testCase.resultStatus, testCase.resultBody)
			defer server.Close()
			observation, err := ObserveEKITask(context.Background(), server.URL, "token", "tsk_v", 5*time.Second, 5*time.Millisecond)
			if err != nil {
				t.Fatalf("observe: %v", err)
			}
			if observation.Result.Available != testCase.wantAvailable {
				t.Fatalf("available=%v, want %v (%+v)", observation.Result.Available, testCase.wantAvailable, observation.Result)
			}
			if testCase.wantProblem != "" && observation.Result.ProblemCode != testCase.wantProblem {
				t.Fatalf("problemCode=%q, want %q", observation.Result.ProblemCode, testCase.wantProblem)
			}
			// An answer about an admitted task is never a statement about
			// whether the work was sent, and never a business effect.
			if observation.TaskID != "tsk_v" {
				t.Fatalf("the observation lost the admitted task id: %+v", observation)
			}
			if observation.ExternalEffect != "unknown" || observation.AcceptancePromotedToExecution {
				t.Fatalf("an EKI answer was promoted to an effect: %+v", observation)
			}
		})
	}
}

// TestTheTwoVocabulariesAreDifferentWords fixes the words themselves: the
// external-call lookup vocabulary has a "nothing was sent" word, and the EKI
// result observation has no field that says it. A future mapping must therefore
// choose, and the boundary README records which choice is refused.
func TestTheTwoVocabulariesAreDifferentWords(t *testing.T) {
	if externalcall.OutcomeLookupNotFound == externalcall.OutcomeLookupObserved ||
		externalcall.OutcomeLookupNotFound == externalcall.OutcomeLookupError {
		t.Fatalf("the external lookup vocabulary collapsed: %q %q %q",
			externalcall.OutcomeLookupNotFound, externalcall.OutcomeLookupObserved, externalcall.OutcomeLookupError)
	}
	// The observation records raw EKI answers. None of its fields is the
	// external boundary's not-found word, and no mapping is applied here.
	server := ekiObservationServer(t, "tsk_w", "completed", 409, `{"code":"RESULT_NOT_AVAILABLE","detail":"none"}`)
	defer server.Close()
	observation, err := ObserveEKITask(context.Background(), server.URL, "token", "tsk_w", 5*time.Second, 5*time.Millisecond)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if observation.Result.ProblemCode == externalcall.OutcomeLookupNotFound {
		t.Fatalf("an EKI answer was rewritten into the external lookup word: %+v", observation.Result)
	}
}
