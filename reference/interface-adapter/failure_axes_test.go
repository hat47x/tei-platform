package interfaceadapter

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"tei/internal/command"
	"tei/internal/failure"
)

// axes is what a caller branches on. Every expected value in this file was
// written by hand from the failure contract (internal/failure) and the reason
// codes of command.ReportedFailure, not copied from an adapter's output.
type axes struct {
	code    string
	kind    failure.Kind
	retry   failure.RetryPolicy
	unknown bool
}

func axesOf(result Result) axes {
	if result.Failure == nil {
		return axes{}
	}
	f := *result.Failure
	return axes{f.FailureCode(), f.Kind(), f.Retryable(), f.HasEffectUnknown()}
}

var lostAnswer = axes{"TRANSPORT_ERROR", failure.TechnicalFailure, failure.LookupFirst, true}

type stubExecutor struct {
	runs int
	err  error
}

func (e *stubExecutor) Execute(context.Context, command.Request) (command.Result, error) {
	e.runs++
	return command.Result{}, e.err
}

// committedUnrecorded is what a wrapper reports when a required record could not
// be stored after the commit: the effect is known, and must not be sent again.
type committedUnrecorded struct{}

func (committedUnrecorded) Error() string                  { return "RECORD_FAILED: the save is committed" }
func (committedUnrecorded) FailureCode() string            { return "RECORD_FAILED" }
func (committedUnrecorded) FailureMessage() string         { return "the save is committed" }
func (committedUnrecorded) FailureCause() error            { return nil }
func (committedUnrecorded) Kind() failure.Kind             { return failure.TechnicalFailure }
func (committedUnrecorded) Retryable() failure.RetryPolicy { return failure.LookupFirst }
func (committedUnrecorded) HasEffectUnknown() bool         { return false }

type refusingAuthorizer struct{}

func (refusingAuthorizer) Authorize(context.Context, command.Request) error {
	return errors.New("not granted")
}

func editorHTTP(t *testing.T, core Core) (HTTPAdapter, *int) {
	t.Helper()
	server, err := NewHTTPServer(HTTPOptions{
		Core: core, Path: "/commands/invoke", ActionID: "sales.submit", ProviderID: "fixture", Issuer: "fixture:issuer",
		Tokens: map[string]HTTPIdentity{"editor-token": {Subject: "user-1", Role: "editor"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	status := new(int)
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)
	return HTTPAdapter{URL: httpServer.URL + "/commands/invoke", Token: "editor-token", CSRF: "matching",
		Client: &http.Client{Transport: recordStatus{status}}}, status
}

type recordStatus struct{ status *int }

func (r recordStatus) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := http.DefaultTransport.RoundTrip(request)
	if err == nil {
		*r.status = response.StatusCode
	}
	return response, err
}

// The same failure means the same thing on every route: the reason, whether
// anything may have been applied, and whether it may be sent again (#8350,
// #1158).
func TestAdaptersAgreeOnWhyAnOperationFailed(t *testing.T) {
	unknown := axes{"COMMAND_EFFECT_UNKNOWN", failure.TechnicalFailure, failure.LookupFirst, true}
	cases := []struct {
		name       string
		inputs     map[string]string
		revision   string
		executor   error
		commitLost bool
		beginFails bool
		denied     bool
		want       axes
		status     int
		runs       int
	}{
		{name: "input missing", inputs: map[string]string{}, status: 400,
			want: axes{"INVALID_COMMAND_INPUT", failure.BusinessRejection, failure.NotRetryable, false}},
		{name: "not authorized", denied: true, status: 403,
			want: axes{"COMMAND_UNAUTHORIZED", failure.BusinessRejection, failure.NotRetryable, false}},
		{name: "old workspace revision", revision: "rev-0", status: 409,
			want: axes{"STALE_REVISION", failure.BusinessRejection, failure.NotRetryable, false}},
		{name: "transaction did not begin", beginFails: true, status: 400,
			want: axes{"COMMAND_TRANSACTION_BEGIN_FAILED", failure.TechnicalFailure, failure.Retryable, false}},
		{name: "executor failed", executor: errors.New("connection refused"), status: 502, runs: 1, want: unknown},
		{name: "executor cannot tell", executor: command.NewUnknownExecutionError("PROVIDER_ERROR", "answer lost", nil), status: 502, runs: 1, want: unknown},
		{name: "commit answer lost", commitLost: true, status: 502, runs: 1, want: unknown},
		{name: "committed without its required record", executor: committedUnrecorded{}, status: 502, runs: 1, want: unknown},
		{name: "partly applied", executor: &failure.PartialError{Code: "PROVIDER_PARTIAL", Message: "2 of 3"}, status: 502, runs: 1,
			want: axes{"COMMAND_PARTIAL_SUCCESS", failure.PartialSuccess, failure.LookupFirst, true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := testRequest(testRevision)
			if tc.revision != "" {
				request.Revision = tc.revision
			}
			if tc.inputs != nil {
				request.Inputs = tc.inputs
			}
			newCore := func() (Core, *stubExecutor) {
				core, executor := testCore(), &stubExecutor{err: tc.executor}
				core.Invoker.Executor = executor
				core.Invoker.UnitOfWork = &command.MemoryUnitOfWork{FailBegin: tc.beginFails, FailCommit: tc.commitLost}
				if tc.denied {
					core.Invoker.Authorizer = refusingAuthorizer{}
				}
				return core, executor
			}
			check := func(route string, result Result, executor *stubExecutor) {
				t.Helper()
				if got := axesOf(result); got != tc.want {
					t.Errorf("%s = %+v, want %+v", route, got, tc.want)
				}
				if executor.runs != tc.runs {
					t.Errorf("%s ran the operation %d time(s), want %d", route, executor.runs, tc.runs)
				}
			}
			principal := Principal{Subject: "user-1", Role: "editor"}

			core, executor := newCore()
			check("in-process", InProcessAdapter{Core: core}.Execute(context.Background(), principal, request), executor)

			core, executor = newCore()
			web, status := editorHTTP(t, core)
			result, err := web.Execute(context.Background(), request)
			if err != nil {
				t.Fatal(err)
			}
			check("http", result, executor)
			if *status != tc.status {
				t.Errorf("http status = %d, want %d", *status, tc.status)
			}

			core, executor = newCore()
			ipc, server := newIPC(t, principal)
			server.Core = core
			if result, err = ipc.Execute(request); err != nil {
				t.Fatal(err)
			}
			check("ipc", result, executor)
		})
	}
}

// The Invoker names a changed row and a business denial itself (#9391). The
// routes only have to carry the names: neither may arrive as a technical
// failure or as something to send again.
func TestRoutesCarryARefusalOfTheStoredState(t *testing.T) {
	for code, status := range map[string]int{"COMMAND_RESOURCE_CONFLICT": 409, "COMMAND_BUSINESS_DENIED": 400} {
		t.Run(code, func(t *testing.T) {
			refused := Result{Failure: &Failure{Code: code, Message: "refused"}}
			want := axes{code, failure.BusinessRejection, failure.NotRetryable, false}

			got := new(int)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				writeHTTPResult(w, statusFor(refused), refused)
			}))
			defer server.Close()
			web, err := HTTPAdapter{URL: server.URL, Client: &http.Client{Transport: recordStatus{got}}}.Execute(context.Background(), testRequest(testRevision))
			if err != nil {
				t.Fatal(err)
			}
			ipc, err := answerOverIPC(t, string(mustEncode(t, refused)))
			if err != nil {
				t.Fatal(err)
			}
			for route, result := range map[string]Result{"in-process": refused, "http": web, "ipc": ipc} {
				if axesOf(result) != want {
					t.Errorf("%s = %+v, want %+v", route, axesOf(result), want)
				}
			}
			if *got != status {
				t.Errorf("http status = %d, want %d", *got, status)
			}
		})
	}
}

// An answer that cannot be read does not say whether the operation ran. Only a
// 401 or 403 does: the protected Host answers those before the operation.
func TestAnUnreadableHTTPAnswerIsNotARefusal(t *testing.T) {
	denied := func(code string) axes { return axes{code, failure.BusinessRejection, failure.NotRetryable, false} }
	cases := []struct {
		name, body string
		status     int
		want       axes
	}{
		{"success without a body", "", 200, lostAnswer},
		{"success cut short", `{"outcome":"submi`, 200, lostAnswer},
		{"success that says nothing", `{}`, 200, lostAnswer},
		{"failure without a code", `{"failure":{}}`, 400, lostAnswer},
		{"bad request in plain text", "bad request", 400, lostAnswer},
		{"conflict in plain text", "conflict", 409, lostAnswer},
		{"server error in plain text", "internal error", 500, lostAnswer},
		{"gateway error page", "<html></html>", 502, lostAnswer},
		{"gateway timeout, empty object", `{}`, 504, lostAnswer},
		{"success written over an error status", `{"outcome":"submitted","revision":"rev-1"}`, 502, lostAnswer},
		{"success and failure at once", `{"outcome":"submitted","revision":"rev-1","failure":{"code":"COMMAND_EXECUTION_FAILED"}}`, 400, lostAnswer},
		{"outcome beside a failure", `{"outcome":"submitted","failure":{"code":"COMMAND_EXECUTION_FAILED"}}`, 400, lostAnswer},
		{"revision beside a failure", `{"revision":"rev-1","failure":{"code":"COMMAND_EXECUTION_FAILED"}}`, 400, lostAnswer},
		{"retryable failure under a gateway status", `{"failure":{"code":"COMMAND_EXECUTION_FAILED"}}`, 502, lostAnswer},
		{"retryable failure under success", `{"failure":{"code":"COMMAND_EXECUTION_FAILED"}}`, 200, lostAnswer},
		{"success under forbidden", `{"outcome":"submitted","revision":"rev-1"}`, 403, lostAnswer},
		{"success cut short under forbidden", `{"outcome":"submitted","revi`, 403, lostAnswer},
		{"success under created", `{"outcome":"submitted","revision":"rev-1"}`, 201, lostAnswer},
		{"success on another revision", `{"outcome":"submitted","revision":"rev-2"}`, 200, lostAnswer},
		{"success followed by more", `{"outcome":"submitted","revision":"rev-1"} {"failure":{"code":"FORBIDDEN"}}`, 200, lostAnswer},
		{"success without an outcome", `{"revision":"rev-1"}`, 200, axes{}},
		{"unknown effect under another status", `{"failure":{"code":"COMMAND_EFFECT_UNKNOWN"}}`, 400,
			axes{"COMMAND_EFFECT_UNKNOWN", failure.TechnicalFailure, failure.LookupFirst, true}},
		{"failure that names no reason", `{"failure":{"code":"COMMAND_FAILED"}}`, 400,
			axes{"COMMAND_FAILED", failure.TechnicalFailure, failure.LookupFirst, true}},
		{"session refused by the Host", "authentication required", 401, denied("UNAUTHENTICATED")},
		{"access refused by the Host", "access denied", 403, denied("FORBIDDEN")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			result, err := HTTPAdapter{URL: server.URL}.Execute(context.Background(), testRequest(testRevision))
			if err != nil {
				t.Fatal(err)
			}
			if got := axesOf(result); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// The operation ran and its answer was lost on the way back.
func TestALostAnswerAfterTheOperationRanIsUnknown(t *testing.T) {
	check := func(t *testing.T, result Result, err error, runs int) {
		t.Helper()
		if err == nil {
			t.Error("the lost answer gave no error")
		}
		if got := axesOf(result); got != lostAnswer || result.OK() {
			t.Errorf("got %+v ok=%v, want %+v", got, result.OK(), lostAnswer)
		}
		if runs != 1 {
			t.Errorf("the operation ran %d time(s), want 1", runs)
		}
	}
	principal := Principal{Subject: "user-1", Role: "editor"}
	t.Run("http", func(t *testing.T) {
		core, executor := testCore(), &stubExecutor{}
		core.Invoker.Executor = executor
		server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			var request Request
			_ = json.NewDecoder(r.Body).Decode(&request)
			core.Invoke(r.Context(), principal, request)
			panic(http.ErrAbortHandler)
		}))
		defer server.Close()
		result, err := HTTPAdapter{URL: server.URL}.Execute(context.Background(), testRequest(testRevision))
		check(t, result, err, executor.runs)
	})
	t.Run("ipc", func(t *testing.T) {
		core, executor := testCore(), &stubExecutor{}
		core.Invoker.Executor = executor
		client, server := net.Pipe()
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer server.Close()
			var request Request
			_ = readIPCFrame(server, &request)
			core.Invoke(context.Background(), principal, request)
		}()
		result, err := IPCAdapter{Conn: client}.Execute(testRequest(testRevision))
		<-done
		check(t, result, err, executor.runs)
	})
	t.Run("http handler broke after the change", func(t *testing.T) {
		core := testCore()
		executor := &panickingExecutor{}
		core.Invoker.Executor = executor
		web, status := editorHTTP(t, core)
		result, err := web.Execute(context.Background(), testRequest(testRevision))
		if err != nil {
			t.Fatal(err)
		}
		if got := axesOf(result); got != lostAnswer || *status != 500 || executor.runs != 1 {
			t.Fatalf("got %+v status=%d runs=%d, want %+v status=500 runs=1", got, *status, executor.runs, lostAnswer)
		}
	})
}

type panickingExecutor struct{ runs int }

func (e *panickingExecutor) Execute(context.Context, command.Request) (command.Result, error) {
	e.runs++
	panic("after the change")
}

func TestAnUnreadableIPCAnswerIsNotSuccess(t *testing.T) {
	for name, answer := range map[string]string{
		"not JSON":                    "oops",
		"says nothing":                `{}`,
		"failure without a code":      `{"failure":{}}`,
		"success and failure at once": `{"outcome":"submitted","revision":"rev-1","failure":{"code":"COMMAND_EXECUTION_FAILED"}}`,
		"success on another revision": `{"outcome":"submitted","revision":"rev-2"}`,
		"success followed by more":    `{"outcome":"submitted","revision":"rev-1"} x`,
	} {
		t.Run(name, func(t *testing.T) {
			result, _ := answerOverIPC(t, answer)
			if got := axesOf(result); got != lostAnswer || result.OK() {
				t.Fatalf("got %+v ok=%v, want %+v", got, result.OK(), lostAnswer)
			}
		})
	}
}

// Only an answer read to its end counts. One that breaks off or goes over the
// limit may look like a success or a refusal up to that point.
func TestAnHTTPAnswerNotReadWholeIsUnknown(t *testing.T) {
	const success = `{"outcome":"submitted","revision":"rev-1"}`
	padded := func(start string, size int) string { return start + strings.Repeat(" ", size-len(start)) }
	cases := []struct {
		name, body string
		status     int
		cut        bool
		want       axes
	}{
		{"success exactly at the limit", padded(success, maxHTTPAnswer), 200, false, axes{}},
		{"success one byte over", padded(success, maxHTTPAnswer+1), 200, false, lostAnswer},
		{"success with more past the limit", padded(success, maxHTTPAnswer) + `{"failure":{}}`, 200, false, lostAnswer},
		{"refusal over the limit", padded("access denied", maxHTTPAnswer+1), 403, false, lostAnswer},
		{"success cut off", success, 200, true, lostAnswer},
		{"session refusal cut off", "authentication req", 401, true, lostAnswer},
		{"access refusal cut off", "access den", 403, true, lostAnswer},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.cut {
					w.Header().Set("Content-Length", strconv.Itoa(len(tc.body)+10))
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			result, err := HTTPAdapter{URL: server.URL}.Execute(context.Background(), testRequest(testRevision))
			if got := axesOf(result); got != tc.want || (err != nil) != (tc.want == lostAnswer) {
				t.Fatalf("got %+v err=%v, want %+v", got, err, tc.want)
			}
		})
	}
}

type slowExecutor struct {
	runs    int
	release chan struct{}
}

func (e *slowExecutor) Execute(context.Context, command.Request) (command.Result, error) {
	e.runs++
	if e.runs == 1 {
		<-e.release
		return command.Result{}, nil
	}
	return command.Result{}, errors.New("refused")
}

// The first answer comes after the caller stopped waiting. The next call on the
// connection must not take it for its own.
func TestALateIPCAnswerIsNotTheNextAnswer(t *testing.T) {
	core, executor := testCore(), &slowExecutor{release: make(chan struct{})}
	core.Invoker.Executor = executor
	server := &IPCServer{Core: core, Principal: Principal{Subject: "user-1", Role: "editor"}}
	// A real socket holds the late answer, which net.Pipe cannot do.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if conn, err := listener.Accept(); err == nil {
			_ = server.ServeConn(conn)
		}
	}()
	client, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	adapter := IPCAdapter{Conn: client}
	_ = client.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	first, err := adapter.Execute(testRequest(testRevision))
	if got := axesOf(first); err == nil || got != lostAnswer {
		t.Fatalf("first call = %+v err=%v, want %+v and an error", got, err, lostAnswer)
	}
	close(executor.release)
	_ = client.SetReadDeadline(time.Time{})
	second, err := adapter.Execute(testRequest(testRevision))
	if got := axesOf(second); err == nil || got != lostAnswer {
		t.Fatalf("second call = %+v err=%v, want %+v and an error", got, err, lostAnswer)
	}
	_ = client.Close()
	<-done
}

// A peer that sent something else first is one answer behind. Its answer to the
// first call must not be taken for the answer to the second, which was refused.
func TestAContradictoryIPCAnswerEndsTheConnection(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	go func() {
		defer server.Close()
		answers := [][]Result{
			{{Outcome: "submitted", Revision: "rev-0"}, {Outcome: "submitted", Revision: testRevision}},
			{{Failure: &Failure{Code: "COMMAND_UNAUTHORIZED", Message: "refused"}}},
		}
		for _, frames := range answers {
			var request Request
			if readIPCFrame(server, &request) != nil {
				return
			}
			for _, result := range frames {
				go func() { _ = writeIPCFrame(server, result) }()
				time.Sleep(20 * time.Millisecond)
			}
		}
	}()
	adapter := IPCAdapter{Conn: client}
	first, _ := adapter.Execute(testRequest(testRevision))
	if got := axesOf(first); got != lostAnswer {
		t.Fatalf("first call = %+v, want %+v", got, lostAnswer)
	}
	second, err := adapter.Execute(testRequest(testRevision))
	if got := axesOf(second); err == nil || got != lostAnswer {
		t.Fatalf("second call = %+v err=%v, want %+v and an error", got, err, lostAnswer)
	}
}

// An error never comes with a result that reads as success. A request refused
// before any of it was sent did not run; one that broke off while it was sent is
// left unknown, as over HTTP.
func TestAFailedSendIsNotSuccess(t *testing.T) {
	notSent := axes{"INVALID_REQUEST", failure.TechnicalFailure, failure.NotRetryable, false}
	check := func(t *testing.T, result Result, err error, want axes) {
		t.Helper()
		if got := axesOf(result); err == nil || result.OK() || got != want {
			t.Fatalf("got %+v ok=%v err=%v, want %+v and an error", got, result.OK(), err, want)
		}
	}
	t.Run("ipc closed", func(t *testing.T) {
		client, server := net.Pipe()
		_ = server.Close()
		result, err := IPCAdapter{Conn: client}.Execute(testRequest(testRevision))
		check(t, result, err, lostAnswer)
	})
	t.Run("ipc sent in part", func(t *testing.T) {
		client, server := net.Pipe()
		defer server.Close()
		go func() { _, _ = io.ReadFull(server, make([]byte, 10)) }()
		_ = client.SetWriteDeadline(time.Now().Add(50 * time.Millisecond))
		result, err := IPCAdapter{Conn: client}.Execute(testRequest(testRevision))
		check(t, result, err, lostAnswer)
		_ = client.SetWriteDeadline(time.Time{})
		if _, err := client.Write([]byte("next")); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("the connection with half a request is still open: %v", err)
		}
	})
	t.Run("ipc too large", func(t *testing.T) {
		request := testRequest(testRevision)
		request.Inputs = map[string]string{"order": strings.Repeat("x", maxIPCFrame)}
		ipc, server := newIPC(t, Principal{Subject: "user-1", Role: "editor"})
		result, err := ipc.Execute(request)
		check(t, result, err, notSent)
		if result, err = ipc.Execute(testRequest(testRevision)); err != nil || !result.OK() || server.Invocations() != 1 {
			t.Fatalf("the connection was not usable after a request that was never sent: %+v err=%v", result, err)
		}
	})
	t.Run("http bad address", func(t *testing.T) {
		result, err := HTTPAdapter{URL: "://"}.Execute(context.Background(), testRequest(testRevision))
		check(t, result, err, notSent)
	})
	t.Run("http no server", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		server.Close()
		result, err := HTTPAdapter{URL: server.URL}.Execute(context.Background(), testRequest(testRevision))
		check(t, result, err, lostAnswer)
	})
}

// answerOverIPC sends one request to a peer that answers with the given frame.
func answerOverIPC(t *testing.T, answer string) (Result, error) {
	t.Helper()
	client, server := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer server.Close()
		var request Request
		_ = readIPCFrame(server, &request)
		_, _ = server.Write(append([]byte{0, 0, 0, byte(len(answer))}, answer...))
	}()
	result, err := IPCAdapter{Conn: client}.Execute(testRequest(testRevision))
	<-done
	return result, err
}

func mustEncode(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
