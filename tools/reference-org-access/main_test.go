package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization"
)

const fixturePath = "testdata/scenario.json"

func readFixture(t *testing.T) Scenario {
	t.Helper()
	scenario, err := loadScenario(fixturePath)
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	return scenario
}

func runArgs(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runCLI(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func writeScenario(t *testing.T, scenario Scenario) string {
	t.Helper()
	raw, err := json.MarshalIndent(scenario, "", "  ")
	if err != nil {
		t.Fatalf("encode scenario: %v", err)
	}
	path := filepath.Join(t.TempDir(), "scenario.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write scenario: %v", err)
	}
	return path
}

func TestFixtureRunsAndMatchesStrict(t *testing.T) {
	code, stdout, stderr := runArgs(t, "-scenario", fixturePath)
	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	var document resultDocument
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if len(document.Mismatches) != 0 {
		t.Fatalf("mismatches: %+v", document.Mismatches)
	}
	if document.Schema != resultSchema {
		t.Fatalf("schema = %q", document.Schema)
	}
	if document.Scenario != "scenario.json" {
		t.Fatalf("scenario = %q", document.Scenario)
	}
	if len(document.Identities) != 9 || len(document.Requests) != 11 {
		t.Fatalf("got %d identities, %d requests", len(document.Identities), len(document.Requests))
	}
	if document.Identities[0].Verification != "token" || document.Identities[0].Outcome != "resolved" {
		t.Fatalf("token identity was not verified: %+v", document.Identities[0])
	}
	if document.Identities[1].Reason != "no_business_subject" {
		t.Fatalf("principal-only identity: %+v", document.Identities[1])
	}
	for _, request := range document.Requests {
		if !request.Matched {
			t.Fatalf("request %s did not match: %+v", request.ID, request)
		}
	}
	if document.Requests[2].DelegationID != "del-01" || document.Requests[2].OnBehalfOf != "person-01" {
		t.Fatalf("delegation result: %+v", document.Requests[2])
	}
	if document.Requests[4].Reason != "case_changed" {
		t.Fatalf("case revision result: %+v", document.Requests[4])
	}
}

func TestStrictExpectationMismatchExitsOne(t *testing.T) {
	scenario := readFixture(t)
	scenario.Requests[0].Expect.Reason = "delegation"
	path := writeScenario(t, scenario)
	code, stdout, stderr := runArgs(t, "-scenario", path)
	if code != 1 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	var document resultDocument
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if len(document.Mismatches) != 1 || !strings.Contains(document.Mismatches[0], "R-01") {
		t.Fatalf("mismatches: %+v", document.Mismatches)
	}
}

func TestNonStrictMismatchExitsZero(t *testing.T) {
	scenario := readFixture(t)
	scenario.Requests[0].Expect.Reason = "delegation"
	path := writeScenario(t, scenario)
	code, _, stderr := runArgs(t, "-scenario", path, "-strict=false")
	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
}

func TestUnknownRequestFilterExitsTwo(t *testing.T) {
	code, _, stderr := runArgs(t, "-scenario", fixturePath, "-request", "R-99")
	if code != 2 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(stderr, "not found") {
		t.Fatalf("stderr: %s", stderr)
	}
}

func TestRequestFilterSelectsOne(t *testing.T) {
	code, stdout, stderr := runArgs(t, "-scenario", fixturePath, "-request", "R-03")
	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	var document resultDocument
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(document.Requests) != 1 || document.Requests[0].ID != "R-03" {
		t.Fatalf("requests: %+v", document.Requests)
	}
	if len(document.Identities) != 9 {
		t.Fatalf("identities were filtered: %d", len(document.Identities))
	}
}

func TestBadTokenSignatureIsDeniedNotACrash(t *testing.T) {
	scenario := readFixture(t)
	scenario.Identities[0].Token = scenario.Identities[0].Token + "x"
	path := writeScenario(t, scenario)
	code, stdout, stderr := runArgs(t, "-scenario", path, "-strict=false")
	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	var document resultDocument
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if document.Identities[0].Outcome != "denied" || document.Identities[0].Reason != "unknown_identity" {
		t.Fatalf("identity: %+v", document.Identities[0])
	}
	if document.Identities[0].Detail == "" {
		t.Fatalf("expected an audit detail: %+v", document.Identities[0])
	}
}

func TestTokenWithoutKeysIsDeploymentDefect(t *testing.T) {
	scenario := readFixture(t)
	scenario.Keys = nil
	path := writeScenario(t, scenario)
	code, _, stderr := runArgs(t, "-scenario", path, "-strict=false")
	if code != 2 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(stderr, "no verification key") {
		t.Fatalf("stderr: %s", stderr)
	}
}

func TestVerifiedSubjectReachesExistingLegacyAuthorization(t *testing.T) {
	scenario := readFixture(t)
	asOf, err := scenario.clock()
	if err != nil {
		t.Fatalf("clock: %v", err)
	}
	document, mismatches, err := evaluate(scenario, "scenario.json", asOf, "")
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(mismatches) != 0 {
		t.Fatalf("mismatches: %+v", mismatches)
	}
	var resolved identityResult
	for _, identity := range document.Identities {
		if identity.Principal == "principal-01" {
			resolved = identity
		}
	}
	if resolved.Outcome != "resolved" {
		t.Fatalf("principal-01: %+v", resolved)
	}
	if resolved.SubjectID != "subject-order-editor" {
		t.Fatalf("principal-01 subject: %+v", resolved)
	}

	// The verified token resolves to the business subject the existing
	// legacy-auth fixture already uses. The same subject then reaches the
	// canonical security.authorize capability, not a second permission engine.
	store, err := legacyauth.LoadFixtureStore(filepath.Join("..", "..", "reference", "legacy-auth", "users.json"))
	if err != nil {
		t.Fatalf("legacy users: %v", err)
	}
	rule, err := legacyauthorization.LoadFixtureRule(filepath.Join("..", "..", "reference", "legacy-auth", "authorization.json"))
	if err != nil {
		t.Fatalf("legacy rules: %v", err)
	}
	adapter := legacyauthorization.Adapter{Store: store, Rule: rule}
	allowed, err := adapter.Invoke(context.Background(), legacyauthorization.AuthorizationCapability, legacyauthorization.Input{
		SubjectID: resolved.SubjectID,
		Action:    "execute",
		Resource:  "order_entry.submit_order",
	})
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}
	if allowed.Outcome != "allowed" {
		t.Fatalf("allowed outcome: %+v", allowed)
	}

	// A viewer subject does not get the editor action.
	denied, err := adapter.Invoke(context.Background(), legacyauthorization.AuthorizationCapability, legacyauthorization.Input{
		SubjectID: "subject-order-viewer",
		Action:    "execute",
		Resource:  "order_entry.submit_order",
	})
	if err != nil {
		t.Fatalf("authorize viewer: %v", err)
	}
	if denied.Outcome != "denied" {
		t.Fatalf("viewer outcome: %+v", denied)
	}
}

func TestMissingScenarioIsConfigError(t *testing.T) {
	code, _, stderr := runArgs(t, "-scenario", filepath.Join(t.TempDir(), "none.json"))
	if code != 2 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
}

func TestRequestAsOfMustMatchTheScenarioClock(t *testing.T) {
	scenario := readFixture(t)
	scenario.Requests[0].AsOf = "2026-12-15T00:00:00Z"
	path := writeScenario(t, scenario)
	code, _, stderr := runArgs(t, "-scenario", path)
	if code != 2 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(stderr, "must equal the scenario asOf") {
		t.Fatalf("stderr: %s", stderr)
	}
}

func TestUnsupportedSchemaIsConfigError(t *testing.T) {
	scenario := readFixture(t)
	scenario.Schema = "tei.org-access.scenario/v1"
	path := writeScenario(t, scenario)
	code, _, stderr := runArgs(t, "-scenario", path)
	if code != 2 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(stderr, "schema") {
		t.Fatalf("stderr: %s", stderr)
	}
}
