package remotesupply

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tei/internal/composition"
	"tei/internal/externalcall"
)

const (
	supplyHostDocument  = "TEI_TEST_SUPPLY_HOST_DOCUMENT"
	supplyHostReady     = "TEI_TEST_SUPPLY_HOST_READY"
	supplyHostLoseReply = "TEI_TEST_SUPPLY_HOST_LOSE_REPLY"
	supplyHostToken     = "TEI_TEST_SUPPLY_HOST_TOKEN"
)

// startSupplyProcess runs the reference supplier with its own listener,
// memory and credential. The readiness line carries only the bound address.
func startSupplyProcess(t *testing.T, token string, lostReply string) (string, <-chan string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	document, err := publishedDocument()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "supplier.openapi.json")
	if err := os.WriteFile(path, document, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestSupplyProcessHost$")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), supplyHostReady+"=1", supplyHostToken+"="+token,
		supplyHostDocument+"=supplier.openapi.json", supplyHostLoseReply+"="+lostReply)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start supplier host: %v", err)
	}
	line := make(chan string, 1)
	methods := make(chan string, 16)
	done := make(chan struct{})
	go func() {
		defer close(methods)
		scanner := bufio.NewScanner(stdout)
		scanner.Scan()
		line <- scanner.Text()
		for scanner.Scan() {
			select {
			case methods <- scanner.Text():
			case <-done:
				return
			}
		}
	}()
	t.Cleanup(func() {
		close(done)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	timeout := time.NewTimer(15 * time.Second)
	defer timeout.Stop()
	select {
	case address := <-line:
		u, err := url.Parse(address)
		if err != nil || u.Hostname() != "127.0.0.1" || u.Scheme != "http" || u.Port() == "" {
			t.Fatal("supplier host did not publish a valid address")
		}
		return u.String(), methods
	case <-timeout.C:
		t.Fatal("supplier host did not become ready")
		return "", nil
	}
}

// Prove the process refuses an invalid configured disclosure even though the
// repository copy would be sufficient for the default reference constructor.
func TestSupplyProcessRejectsInvalidDisclosure(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	const name = "supplier.openapi.json"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(`{"paths":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestSupplyProcessHost$")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), supplyHostReady+"=1", supplyHostToken+"=fixture-invalid-disclosure",
		supplyHostDocument+"="+name, supplyHostLoseReply+"=")
	output, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() != 1 ||
		!strings.Contains(string(output), "load supplier disclosure:") || strings.Contains(string(output), "http://127.0.0.1:") {
		t.Fatalf("supplier did not refuse the disclosure before reporting readiness: err=%v, output=%q", err, output)
	}
}

func TestSupplyProcessHost(t *testing.T) {
	if os.Getenv(supplyHostReady) != "1" {
		t.Skip("supplier child process only")
	}
	token := os.Getenv(supplyHostToken)
	if token == "" {
		t.Fatal("missing supplier credential")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	document, err := os.ReadFile(os.Getenv(supplyHostDocument))
	if err != nil {
		t.Fatal("read supplier disclosure:", err)
	}
	supplier, err := newServerFromDisclosure(token, Inventory{"A-100": {Available: 2, ShipOn: "2026-12-18"}}, document)
	if err != nil {
		t.Fatal("load supplier disclosure:", err)
	}
	supplier.WithSupplier(SupplierIdentity{
		Name: "process-supplier", Revision: "offer-1", QuoteValidUntil: "2026-12-25",
	})
	handler := supplier.Handler()
	if loss := os.Getenv(supplyHostLoseReply); loss != "" {
		if loss != "before-acceptance" && loss != "after-acceptance" && loss != "drop-record-after-acceptance" {
			t.Fatal("invalid fixture reply loss mode")
		}
		var firstPost atomic.Bool
		var recordDropped atomic.Bool
		serve := handler
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet && recordDropped.Load() {
				// The record is gone before the inquiry can see it. What the
				// receiver answers is byte-for-byte what it answers for a key
				// it never received.
				writeJSON(w, http.StatusNotFound, map[string]string{
					"code": "unknown-inquiry", "message": "no inquiry is recorded for this key",
				})
				return
			}
			if r.Method == http.MethodPost && firstPost.CompareAndSwap(false, true) {
				if loss == "before-acceptance" {
					panic(http.ErrAbortHandler)
				}
				recorded := httptest.NewRecorder()
				serve.ServeHTTP(recorded, r)
				if recorded.Code != http.StatusAccepted {
					t.Errorf("supplier did not accept the inquiry before the reply was lost: %d", recorded.Code)
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				// The acceptance is recorded. Then the record is gone, as a
				// retention window would leave it, and the reply is lost for
				// the mode that models it.
				if loss == "drop-record-after-acceptance" {
					recordDropped.Store(true)
				}
				panic(http.ErrAbortHandler)
			}
			serve.ServeHTTP(w, r)
		})
	}
	host := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Report only the method, never the key, URI, or credentials.
		fmt.Fprintln(os.Stdout, r.Method)
		handler.ServeHTTP(w, r)
	}), ReadHeaderTimeout: 5 * time.Second}
	if _, err := fmt.Fprintln(os.Stdout, "http://"+listener.Addr().String()); err != nil {
		t.Fatal(err)
	}
	t.Fatal(host.Serve(listener))
}

// The supplier records acceptance before the connection closes. A positive
// lookup must keep the journal from releasing a second send.
func TestLostReplyAcrossProcessBoundary(t *testing.T) {
	const token = "fixture-process-lost-reply"
	address, methods := startSupplyProcess(t, token, "after-acceptance")
	binary := buildCLIBinary(t)
	dir := t.TempDir()
	// Give the consumer only the freshly derived public document. The host
	// still checks intake against the committed disclosure, not the Workspace.
	document := filepath.Join(dir, "derived.openapi.json")
	if err := os.WriteFile(document, publishedDocumentFromDerivation(t, binary), 0o600); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(dir, "journal.jsonl")
	bindingPath := writeBinding(t, dir, address)
	base := []string{"external-call", "-document", document,
		"-binding", bindingPath, "-operation", "POST:/supply/answers",
		"-idempotency-key", "LOST-1", "-journal", journal}
	request := append(append([]string(nil), base...), "-input", "inquiry_id=LOST-1",
		"-input", "item_code=A-100", "-input", "requested_quantity=3")
	env := []string{callerCredentialEnv + "=" + token}
	sent, code := runExternalCall(t, binary, env, request...)
	if code != 0 || !sent.envelope.OK || sent.envelope.Result.Outcome != "transport-error" ||
		sent.envelope.Result.ExternalEffect != "unknown" || sent.envelope.Result.Retry.Policy != "lookup_first" {
		t.Fatalf("send: code=%d result=%+v", code, sent.envelope.Result)
	}
	assertRerunRefused := func(want string) {
		t.Helper()
		run, code := runExternalCall(t, binary, env, append(request, "-rerun")...)
		if code != 2 || run.envelope.OK || run.envelope.Error == nil || run.envelope.Error.Code != want {
			t.Fatalf("rerun: code=%d envelope=%+v, want %s", code, run.envelope, want)
		}
	}
	assertRerunRefused("RERUN_REQUIRES_LOOKUP_RESULT")

	// A second supplier could legitimately have no record under the same key.
	// Its not-found must not clear the first supplier's unresolved attempt.
	const otherToken = "fixture-independent-lookup-party"
	otherAddress, otherMethods := startSupplyProcess(t, otherToken, "")
	otherEnv := []string{callerCredentialEnv + "=" + otherToken}
	otherArgs := []string{"external-call", "-document", document,
		"-binding", writeBinding(t, t.TempDir(), otherAddress), "-operation", "POST:/supply/answers",
		"-idempotency-key", "LOST-1", "-lookup"}
	wrongReceiver, code := runExternalCall(t, binary, otherEnv, append(append([]string(nil), otherArgs...), "-journal", journal)...)
	if code != 2 || wrongReceiver.envelope.OK || wrongReceiver.envelope.Error == nil ||
		wrongReceiver.envelope.Error.Code != "LOOKUP_BINDING_MISMATCH" {
		t.Fatalf("lookup at another supplier: code=%d envelope=%+v", code, wrongReceiver.envelope)
	}
	assertRerunRefused("RERUN_REQUIRES_LOOKUP_RESULT")

	// An explicit standalone inquiry is legal and shows the other supplier's
	// actual answer. A distinct method then marks the end of its trace.
	standalone, code := runExternalCall(t, binary, otherEnv, otherArgs...)
	if code != 0 || !standalone.envelope.OK || standalone.envelope.Result.Outcome != "lookup-not-found" {
		t.Fatalf("standalone lookup: code=%d result=%+v", code, standalone.envelope.Result)
	}
	probe, err := http.NewRequest(http.MethodOptions, otherAddress+"/supply/answers", nil)
	if err != nil {
		t.Fatal(err)
	}
	probe.Header.Set("Authorization", "Bearer "+otherToken)
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(probe)
	if err != nil {
		t.Fatalf("supplier trace barrier: %v", err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("supplier trace barrier status = %d, want 405", response.StatusCode)
	}
	assertSupplierMethods(t, otherMethods, http.MethodGet, http.MethodOptions)

	// The original receiver can still refuse an inquiry. A protocol-level
	// answer with exit zero is not an observation and cannot release a resend.
	denied, code := runExternalCall(t, binary, otherEnv, append(base, "-lookup")...)
	if code != 0 || !denied.envelope.OK || denied.envelope.Result.Outcome != "lookup-error" ||
		denied.envelope.Result.ExternalEffect != "unknown" || denied.envelope.Result.Lookup == nil ||
		denied.envelope.Result.Lookup.Status != http.StatusUnauthorized {
		t.Fatalf("denied lookup: code=%d result=%+v", code, denied.envelope.Result)
	}
	assertRerunRefused("RERUN_REQUIRES_LOOKUP_RESULT")

	observed, code := runExternalCall(t, binary, env, append(base, "-lookup")...)
	got := observed.envelope.Result
	if code != 0 || !observed.envelope.OK || got.Outcome != "lookup-observed" ||
		got.ExternalEffect != "unknown" || got.Lookup == nil || got.Lookup.Status != http.StatusOK {
		t.Fatalf("lookup: code=%d result=%+v", code, got)
	}
	assertRerunRefused("RERUN_OF_RECEIVED_RESPONSE_REQUIRES_LOOKUP")

	// The derived disclosure has no cancellation operation. A caller cannot
	// turn an observed acceptance into authority to invent a compensation.
	cancel, code := runExternalCall(t, binary, env, "external-call", "-document", document,
		"-binding", bindingPath, "-operation", "DELETE:/supply/answers")
	if code != 2 || cancel.envelope.OK || cancel.envelope.Error == nil || cancel.envelope.Error.Code != "OPERATION_NOT_FOUND" {
		t.Fatalf("undeclared cancellation: code=%d envelope=%+v", code, cancel.envelope)
	}

	// A final lookup is the barrier: the child reports each request before
	// handling it. A resend reaching the listener would precede this lookup.
	barrier, code := runExternalCall(t, binary, env, append(base, "-lookup")...)
	if code != 0 || !barrier.envelope.OK || barrier.envelope.Result.Outcome != "lookup-observed" {
		t.Fatalf("final lookup: code=%d result=%+v", code, barrier.envelope.Result)
	}
	records, err := externalcall.ReadJournal(journal)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 5 {
		t.Fatalf("journal has %d records, want send intent, completion, denied lookup, and two observed lookups", len(records))
	}
	if records[0].Kind != "send" || records[0].Phase != "started" ||
		records[1].Kind != "send" || records[1].Phase != "completed" || records[1].Outcome != "transport-error" {
		t.Fatal("journal did not preserve the unresolved send")
	}
	denial := records[2]
	if denial.Kind != "lookup" || denial.Outcome != "lookup-error" || denial.HTTPStatus != http.StatusUnauthorized ||
		denial.RequestHash != records[1].RequestHash || denial.BindingIdentity != records[1].BindingIdentity || denial.IdempotencyKey != "LOST-1" {
		t.Fatal("journal did not preserve the denied lookup for the original attempt")
	}
	for _, record := range records[3:] {
		if record.Kind != "lookup" || record.Outcome != "lookup-observed" || record.HTTPStatus != http.StatusOK ||
			record.ResponseDigest == "" || record.RequestHash == "" || record.RequestHash != records[1].RequestHash ||
			record.BindingIdentity == "" || record.BindingIdentity != records[1].BindingIdentity || record.IdempotencyKey != "LOST-1" {
			t.Fatal("journal lookup is not an observation of the original attempt")
		}
	}

	assertSupplierMethods(t, methods, http.MethodPost, http.MethodGet, http.MethodGet, http.MethodGet)
}

// This fixture drops the first request before recording acceptance. Its
// lookup reads that same acceptance store, not a different supplier or cache.
func TestSameReceiverRerunAfterPreAcceptanceLoss(t *testing.T) {
	const token = "fixture-pre-acceptance"
	address, methods := startSupplyProcess(t, token, "before-acceptance")
	binary := buildCLIBinary(t)
	dir := t.TempDir()
	journal := filepath.Join(dir, "journal.jsonl")
	base := []string{"external-call", "-document", publishedDisclosurePath(t),
		"-binding", writeBinding(t, dir, address), "-operation", "POST:/supply/answers",
		"-idempotency-key", "NOT-ACCEPTED-1", "-journal", journal}
	request := append(append([]string(nil), base...), "-input", "inquiry_id=NOT-ACCEPTED-1",
		"-input", "item_code=A-100", "-input", "requested_quantity=3")
	env := []string{callerCredentialEnv + "=" + token}
	sent, code := runExternalCall(t, binary, env, request...)
	if code != 0 || !sent.envelope.OK || sent.envelope.Result.Outcome != "transport-error" ||
		sent.envelope.Result.ExternalEffect != "unknown" || sent.envelope.Result.Retry.Policy != "lookup_first" {
		t.Fatalf("first send: code=%d result=%+v", code, sent.envelope.Result)
	}
	run, code := runExternalCall(t, binary, env, append(request, "-rerun")...)
	if code != 2 || run.envelope.OK || run.envelope.Error == nil || run.envelope.Error.Code != "RERUN_REQUIRES_LOOKUP_RESULT" {
		t.Fatalf("rerun before lookup: code=%d envelope=%+v", code, run.envelope)
	}
	lookup, code := runExternalCall(t, binary, env, append(base, "-lookup")...)
	if code != 0 || !lookup.envelope.OK || lookup.envelope.Result.Outcome != "lookup-not-found" {
		t.Fatalf("lookup: code=%d result=%+v", code, lookup.envelope.Result)
	}
	run, code = runExternalCall(t, binary, env, append(request, "-rerun")...)
	got := run.envelope.Result
	if code != 0 || !run.envelope.OK || got.Outcome != "accepted-pending" || got.ExternalEffect != "unknown" ||
		got.Response == nil || got.Response.Status != http.StatusAccepted || got.Attempt.Replay != "same-key-previously-attempted" {
		t.Fatalf("rerun after lookup: code=%d result=%+v", code, got)
	}
	lookup, code = runExternalCall(t, binary, env, append(base, "-lookup")...)
	if code != 0 || !lookup.envelope.OK || lookup.envelope.Result.Outcome != "lookup-observed" {
		t.Fatalf("lookup after rerun: code=%d result=%+v", code, lookup.envelope.Result)
	}
	assertSupplierMethods(t, methods, http.MethodPost, http.MethodGet, http.MethodPost, http.MethodGet)
	records, err := externalcall.ReadJournal(journal)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 6 || records[2].Kind != "lookup" || records[2].Outcome != "lookup-not-found" ||
		records[3].Kind != "send" || records[3].Phase != "started" || records[4].Outcome != "accepted-pending" {
		t.Fatal("journal did not record the absent lookup before the replacement send")
	}
	for _, record := range records {
		if record.IdempotencyKey != "NOT-ACCEPTED-1" || record.BindingIdentity == "" || record.BindingIdentity != records[0].BindingIdentity ||
			record.RequestHash == "" || record.RequestHash != records[0].RequestHash {
			t.Fatal("journal changed the request identity across attempts")
		}
	}
}

func assertSupplierMethods(t *testing.T, methods <-chan string, wants ...string) {
	t.Helper()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for _, want := range wants {
		select {
		case method := <-methods:
			if method != want {
				t.Fatalf("supplier received %q, want %q", method, want)
			}
		case <-timeout.C:
			t.Fatalf("supplier did not report %s", want)
		}
	}
}

// A successful result inquiry is not enough to use quantities in a calculation.
// Both cases read the same HTTP answer; only the project agreement differs.
func TestQuoteCompositionAcrossProcessBoundary(t *testing.T) {
	const token = "fixture-process-quote"
	address, _ := startSupplyProcess(t, token, "")
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	answer := inquireRaw(t, address, token, "A-100", "PROCESS-QUOTE-1")
	for _, tc := range []struct {
		name, supplier, unit, version string
		decisionAt                    time.Time
		want                          int
		wantErr                       error
	}{
		{"explicit agreement", "process-supplier", "piece", "v2", now, 5, nil},
		{"unit not agreed", "process-supplier", "", "v2", now, 0, ErrUpstreamUnavailable},
		{"version not agreed", "process-supplier", "piece", "", now, 0, ErrUpstreamUnavailable},
		{"unit differs from demand", "process-supplier", "box", "v2", now, 0, ErrUpstreamIdentity},
		{"version differs from demand", "process-supplier", "piece", "v3", now, 0, ErrUpstreamIdentity},
		{"answer names another supplier", "another-supplier", "piece", "v2", now, 0, ErrUpstreamUnavailable},
		{"previous observation is stale", "process-supplier", "piece", "v2", now.Add(31 * time.Minute), 0, ErrUpstreamStale},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mapping := quotationMapping{tc.supplier, "A-100", tc.unit, tc.version}
			quote, ok := mapping.read(answer, now)
			got, err := ComposeAnswer(3, SupplierIdentity{}, "A-100", "piece", "v2", quote, ok, tc.decisionAt,
				CompositionLimits{Freshness: 30 * time.Minute})
			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Fatalf("compose = %d, %v; want %d, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

// The project adapter reads the published operation, sends the inquiry, then
// reads the same observed lookup bytes as its local answer contract. The host
// owns its inventory and acceptance records in a different address space.
func TestRemoteProviderAcrossProcessBoundary(t *testing.T) {
	const token = "fixture-process-supplier"
	address, _ := startSupplyProcess(t, token, "")
	request := supplyInquiry{InquiryID: "PROCESS-1", ItemCode: "A-100", RequestedQuantity: 3}
	want := supplyAnswer{ItemCode: "A-100", AvailableQuantity: 2, ShipOn: "2026-12-18"}
	ctx := context.Background()
	registry := composition.NewRegistry()
	contract := supplyContract()
	const providerID = "separate-supplier"
	const scope = "process-test"
	if _, err := registry.Apply(0, []composition.Provider{{ID: providerID, Scope: scope, Offers: contract}}, nil); err != nil {
		t.Fatal(err)
	}
	selected, err := registry.Select(providerID, scope)
	if err != nil {
		t.Fatal(err)
	}
	binding := composition.Binding{
		ContractID: contract.ID, ContractVersion: contract.Version, ProviderID: providerID,
		ArtifactDigest: "sha256:" + strings.Repeat("a", 64), Generation: 1,
	}
	service, err := composition.NewService(ctx, registry, selected, binding,
		func(composition.Binding) error { return nil }, remoteRealization(t, address, token), composition.Lifecycle{
			Prepare: func(context.Context, *composition.Scope) error { return nil },
			Ready:   func(context.Context, composition.Binding) error { return nil },
		})
	if err != nil {
		t.Fatal(err)
	}
	answer, used, err := service.Invoke(ctx, request)
	if used != binding {
		t.Fatalf("provider binding = %+v, want %+v", used, binding)
	}
	if err != nil || answer != want {
		t.Fatalf("remote answer = %+v, err = %v; want %+v", answer, err, want)
	}
	if answer, err := remoteRealization(t, address, "fixture-other-party")(context.Background(), request); err == nil || !strings.Contains(err.Error(), "status 401") || answer != (supplyAnswer{}) {
		t.Fatal("adapter yielded an answer without the supplier credential")
	}
}
