package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tei/internal/security/effectcommit/submit"
	"tei/internal/targetgen"
	webcomposition "tei/reference/web-composition/go-host"
	operationresultdisplay "tei/tools/reference-operation-result-display"
)

// The generated POST and a target re-read are two different observations.
// TestTheGeneratedAppSavesTheDeclaredLineThroughTheHostSession (on #9289)
// already covers lost acknowledgement (502 unknown while the committed row
// changed) and the no-resend host-drop control. The draw here is the separate
// observation: the response must not invent a re-read, a successful read after
// an unknown result must not promote it to confirmed, and a failed read must
// not erase that the write was unknown.
//
// DeclaredUpdateAnswer currently carries status/code/conflict/message only.
// This test maps its generated status to the existing submit classification so
// the existing display can classify the observed facts. That mapping is an
// acceptance contrast, not product code: no operation ID or lookup entry is
// available in this harness, so every unknown result is lookup-unavailable.
func TestNormalGeneratedPostKeepsLostAcknowledgementAndRereadObservationsSeparate(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := normalStartWorkspace(t)
	hostURL, update, sessionKey, csrfIssuer := normalStartHostAndServer(t, db, root)

	var posts atomic.Int64
	var dropResponse atomic.Bool
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
		}
		requestBody, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		forward, err := http.NewRequestWithContext(r.Context(), r.Method, hostURL+r.URL.RequestURI(), bytes.NewReader(requestBody))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		forward.Header = r.Header.Clone()
		forward.Header.Del("Content-Length")
		response, err := http.DefaultClient.Do(forward)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		raw, readErr := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if readErr != nil {
			http.Error(w, readErr.Error(), http.StatusBadGateway)
			return
		}
		if dropResponse.Load() && r.Method == http.MethodPost {
			// The Host has already committed and answered. Drop only the answer
			// to the generated app, so it sees a lost acknowledgement.
			connection, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = connection.Close()
				return
			}
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", response.Header.Get("Content-Type"))
		w.WriteHeader(response.StatusCode)
		_, _ = w.Write(raw)
	}))
	t.Cleanup(proxy.Close)
	appAddress := startNormalContrastApp(t, root, proxy.URL)

	status, price, version := normalContrastReadIdentity(t, appAddress)
	if status != http.StatusOK || price != "0" || version != "1" {
		t.Fatalf("initial generated /identity: HTTP %d unit_price=%q version=%q, want 200 0 1", status, price, version)
	}
	bodyBytes, err := json.Marshal(map[string]any{
		"order_line_id": "3", "unit_price": "25",
		"expected": map[string]string{"unit_price": price}, "expectedVersion": version,
	})
	if err != nil {
		t.Fatal(err)
	}
	body := string(bodyBytes)

	// One explicit POST reaches the normally started Host. Its commit succeeds
	// but the response to the generated app is dropped by the test proxy.
	dropResponse.Store(true)
	status, answer := normalContrastPost(t, appAddress, update.Route, sessionKey, csrfIssuer, body)
	dropResponse.Store(false)
	if status != http.StatusBadGateway || answer.Status != "unknown" {
		t.Fatalf("lost acknowledgement: HTTP %d answer=%+v, want 502 unknown", status, answer)
	}
	if attempts := posts.Load(); attempts != 1 {
		t.Fatalf("Host requests after lost acknowledgement=%d, want exactly one (no resend)", attempts)
	}
	t.Logf("lost acknowledgement: HTTP %d status=%q (Host requests=%d)", status, answer.Status, posts.Load())
	unknown := generatedPostOutcome(t, answer)

	// A re-read not yet attempted is not a read failure. With no operation ID
	// or authorized lookup entry, the existing display can only refuse lookup
	// and must not recommend a resend.
	notAttempted := classifyGeneratedObservation(t, unknown, operationresultdisplay.ReadOutcome{})
	if notAttempted.Category != operationresultdisplay.CategoryOutcomeUnknown ||
		notAttempted.Write != operationresultdisplay.WriteUnknown ||
		notAttempted.RereadRequired || notAttempted.RereadFailed ||
		notAttempted.ResendAllowed || notAttempted.Resend != operationresultdisplay.ResendNever {
		t.Fatalf("lost acknowledgement before any re-read: %+v", notAttempted)
	}

	// The generated read observes the stored row after the lost answer. That
	// proves what is stored now, but does not turn the POST's unknown answer
	// into a confirmed result.
	status, priceAfter, versionAfter := normalContrastReadIdentity(t, appAddress)
	if status != http.StatusOK || priceAfter != "25" || versionAfter != "2" {
		t.Fatalf("independent generated re-read: HTTP %d unit_price=%q version=%q, want 200 25 2", status, priceAfter, versionAfter)
	}
	t.Logf("independent re-read after lost acknowledgement: unit_price=%s version=%s", priceAfter, versionAfter)
	readSucceeded := classifyGeneratedObservation(t, unknown,
		operationresultdisplay.ReadOutcome{Attempted: true, Failed: false})
	if readSucceeded.Category != operationresultdisplay.CategoryOutcomeUnknown ||
		readSucceeded.Write != operationresultdisplay.WriteUnknown ||
		readSucceeded.RereadFailed ||
		readSucceeded.ResendAllowed || readSucceeded.Resend != operationresultdisplay.ResendNever {
		t.Fatalf("lost acknowledgement after a successful re-read: %+v", readSucceeded)
	}

	// Make the next generated read fail in the synthetic database. That is an
	// observation failure, not evidence that the write failed or was confirmed.
	if _, err := db.Exec(`drop table public.order_lines`); err != nil {
		t.Fatal(err)
	}
	status, _, _ = normalContrastReadIdentity(t, appAddress)
	if status == http.StatusOK {
		t.Fatalf("the target re-read answered 200 after its table was removed")
	}
	t.Logf("target re-read failure after lost acknowledgement: HTTP %d", status)
	readFailed := classifyGeneratedObservation(t, unknown,
		operationresultdisplay.ReadOutcome{Attempted: true, Failed: status != http.StatusOK})
	if readFailed.Category != operationresultdisplay.CategoryOutcomeUnknown ||
		readFailed.Write != operationresultdisplay.WriteUnknown ||
		!readFailed.RereadFailed ||
		readFailed.ResendAllowed || readFailed.Resend != operationresultdisplay.ResendNever {
		t.Fatalf("lost acknowledgement after a failed re-read: %+v", readFailed)
	}

	// A separate confirmed success is the previous contract's
	// confirmed-reread-failed case: the write is confirmed and only the display
	// refresh failed. Re-create the rows and send the known-good operation with
	// the acknowledgement present; then make its target re-read fail.
	normalStartLineTables(t, db)
	status, price, version = normalContrastReadIdentity(t, appAddress)
	if status != http.StatusOK || price != "0" || version != "1" {
		t.Fatalf("re-created generated /identity: HTTP %d unit_price=%q version=%q, want 200 0 1", status, price, version)
	}
	bodyBytes, err = json.Marshal(map[string]any{
		"order_line_id": "3", "unit_price": "25",
		"expected": map[string]string{"unit_price": price}, "expectedVersion": version,
	})
	if err != nil {
		t.Fatal(err)
	}
	status, answer = normalContrastPost(t, appAddress, update.Route, sessionKey, csrfIssuer, string(bodyBytes))
	if status != http.StatusOK || answer.Status != "applied" {
		t.Fatalf("known success: HTTP %d answer=%+v, want 200 applied", status, answer)
	}
	t.Logf("known success: HTTP %d status=%q (Host requests=%d)", status, answer.Status, posts.Load())
	applied := generatedPostOutcome(t, answer)
	confirmedNoRead := classifyGeneratedObservation(t, applied, operationresultdisplay.ReadOutcome{})
	if confirmedNoRead.Category != operationresultdisplay.CategoryConfirmed ||
		confirmedNoRead.Write != operationresultdisplay.WriteAppliedConfirmed ||
		confirmedNoRead.RereadRequired || confirmedNoRead.RereadFailed ||
		confirmedNoRead.ResendAllowed || confirmedNoRead.Resend != operationresultdisplay.ResendNever {
		t.Fatalf("confirmed result before any re-read: %+v", confirmedNoRead)
	}

	if _, err := db.Exec(`drop table public.order_lines`); err != nil {
		t.Fatal(err)
	}
	status, _, _ = normalContrastReadIdentity(t, appAddress)
	if status == http.StatusOK {
		t.Fatalf("the target re-read answered 200 after its table was removed")
	}
	t.Logf("target re-read failure after known success: HTTP %d", status)
	confirmedReadFailed := classifyGeneratedObservation(t, applied,
		operationresultdisplay.ReadOutcome{Attempted: true, Failed: status != http.StatusOK})
	if confirmedReadFailed.Category != operationresultdisplay.CategoryConfirmedRereadFailed ||
		confirmedReadFailed.Write != operationresultdisplay.WriteAppliedConfirmed ||
		!confirmedReadFailed.RereadRequired || !confirmedReadFailed.RereadFailed ||
		confirmedReadFailed.ResendAllowed || confirmedReadFailed.Resend != operationresultdisplay.ResendNever {
		t.Fatalf("confirmed write after a failed re-read: %+v", confirmedReadFailed)
	}
}

func startNormalContrastApp(t *testing.T, root, hostURL string) string {
	t.Helper()
	app, err := targetgen.Generate(targetgen.Options{
		Root: root, ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres", OperationID: normalStartOperationID,
	})
	if err != nil {
		t.Fatalf("generate the application: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app, Dir: filepath.Join(t.TempDir(), "build"), ModulePath: "example.com/normal-reread-contrast",
	})
	if err != nil {
		t.Fatalf("build the generated application: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Logf("generated binary digest=%s", built.BinaryDigest)
	address := freeLoopbackAddress(t)
	command := exec.Command(binary, "-serve")
	command.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+address,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_HOST_URL="+hostURL,
	)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatalf("start the generated application: %v", err)
	}
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_, _ = command.Process.Wait()
	})
	normalStartWaitHTTP(t, "http://"+address+"/healthz", 20*time.Second)
	return address
}

func normalContrastPost(t *testing.T, appAddress, route string, key ed25519.PrivateKey, csrfIssuer webcomposition.CSRFIssuer, body string) (int, webcomposition.DeclaredUpdateAnswer) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, "http://"+appAddress+route, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(normalStartHostHeader, normalStartToken(t, key, "editor"))
	issued, err := csrfIssuer.Issue(webcomposition.Principal{
		ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
		Subject: "editor", PrincipalID: "principal-editor",
	})
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(issued.Cookie)
	request.Header.Set("X-CSRF-Token", issued.Token)
	response, err := (&http.Client{Timeout: 60 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var answer webcomposition.DeclaredUpdateAnswer
	_ = json.Unmarshal(raw, &answer)
	return response.StatusCode, answer
}

func normalContrastReadIdentity(t *testing.T, appAddress string) (status int, price, version string) {
	t.Helper()
	response, err := (&http.Client{Timeout: 30 * time.Second}).Get("http://" + appAddress + "/identity?order_id=1001")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		return response.StatusCode, "", ""
	}
	var rows struct {
		Rows []struct {
			Key []struct {
				Attribute string
				Value     *string
			} `json:"key"`
			Values []struct {
				Attribute string
				Value     *string
			} `json:"values"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		t.Fatalf("parse generated /identity: %v\n%s", err, body)
	}
	for _, row := range rows.Rows {
		key := ""
		for _, part := range row.Key {
			if strings.EqualFold(part.Attribute, "sales.order_line.order_line_id") && part.Value != nil {
				key = *part.Value
			}
		}
		if key != "3" {
			continue
		}
		for _, value := range row.Values {
			if value.Value == nil {
				continue
			}
			switch strings.ToLower(value.Attribute) {
			case "sales.order_line.unit_price":
				price = *value.Value
			case "sales.order_line.version":
				version = *value.Value
			}
		}
	}
	return response.StatusCode, price, version
}

// generatedPostOutcome is the test-only bridge from the generated answer to
// the existing submit classification that operationresultdisplay accepts. The
// generated answer has no operation ID; this test does not invent one.
func generatedPostOutcome(t *testing.T, answer webcomposition.DeclaredUpdateAnswer) submit.Outcome {
	t.Helper()
	switch answer.Status {
	case "applied":
		return submit.Outcome{Disposition: submit.Committed}
	case "unknown":
		return submit.Outcome{Disposition: submit.Uncertain}
	default:
		t.Fatalf("unexpected generated answer status %q: %+v", answer.Status, answer)
		return submit.Outcome{}
	}
}

func classifyGeneratedObservation(t *testing.T, outcome submit.Outcome, read operationresultdisplay.ReadOutcome) operationresultdisplay.View {
	t.Helper()
	view, err := operationresultdisplay.Classify(operationresultdisplay.Evidence{
		Outcome: &outcome,
		Reread:  read,
	})
	if err != nil {
		t.Fatal(err)
	}
	return view
}
