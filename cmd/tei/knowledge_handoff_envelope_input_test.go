package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/knowledgecontext"
)

// The producer writes a successful CLI envelope, while the consumer used to
// accept only the inner BuilderReviewHandoff. These cases pin both accepted
// shapes and the refusals that keep envelope metadata from becoming authority.
func TestDecodeBuilderReviewHandoffFileAcceptsBareAndSuccessfulEnvelope(t *testing.T) {
	handoff := knowledgecontext.BuilderReviewHandoff{
		ProjectionRevision:           "tei.knowledge.builder-review-handoff/v1",
		Fingerprint:                  "sha256:inner",
		Purpose:                      "design-change",
		ReviewPlanProjectionRevision: "tei.knowledge.builder-review-plan/v1",
		ReviewPlanFingerprint:        "sha256:plan",
		RoutingScope:                 "current-knowledge-context",
		Status:                       "qualified-for-disclosure",
	}
	handoff.Subject.Kind = "semantic-data"
	handoff.Subject.ID = "sales.order"
	bare, err := json.Marshal(handoff)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := json.Marshal(map[string]any{
		"schemaVersion": "tei.cli.knowledge-review-handoff/v0",
		"ok":            true,
		"mode":          "handoff",
		"result":        handoff,
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{name: "bare handoff", raw: bare},
		{name: "successful CLI envelope", raw: envelope},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "handoff.json")
			if err := os.WriteFile(path, tc.raw, 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := decodeBuilderReviewHandoffFile("-review-handoff", path)
			if err != nil {
				t.Fatalf("valid handoff was refused: %v", err)
			}
			if got.Fingerprint != handoff.Fingerprint || got.Subject != handoff.Subject {
				t.Fatalf("decoded handoff changed identity: %+v", got)
			}
		})
	}
}

func TestDecodeBuilderReviewHandoffFileRejectsInvalidEnvelopes(t *testing.T) {
	valid := `{"schemaVersion":"tei.cli.knowledge-review-handoff/v0","ok":true,"mode":"handoff","result":{"fingerprint":"sha256:inner"}}`
	for _, tc := range []struct {
		name string
		raw  string
		want string
	}{
		{name: "wrong schema", raw: strings.Replace(valid, "tei.cli.knowledge-review-handoff/v0", "tei.cli.other/v0", 1), want: "schemaVersion"},
		{name: "failed envelope", raw: strings.Replace(valid, `"ok":true`, `"ok":false`, 1), want: "successful"},
		{name: "wrong mode", raw: strings.Replace(valid, `"mode":"handoff"`, `"mode":"disclosure"`, 1), want: "mode"},
		{name: "missing result", raw: `{"schemaVersion":"tei.cli.knowledge-review-handoff/v0","ok":true,"mode":"handoff"}`, want: "result"},
		{name: "null result", raw: `{"schemaVersion":"tei.cli.knowledge-review-handoff/v0","ok":true,"mode":"handoff","result":null}`, want: "result"},
		{name: "error present", raw: strings.Replace(valid, `"result"`, `"error":{"code":"X","message":"bad"},"result"`, 1), want: "successful"},
		{name: "unknown envelope field", raw: strings.Replace(valid, `"ok":true`, `"ok":true,"accepted":true`, 1), want: "unknown field"},
		{name: "unknown inner field", raw: strings.Replace(valid, `"fingerprint"`, `"accepted":true,"fingerprint"`, 1), want: "unknown field"},
		{name: "trailing document", raw: valid + ` {}`, want: "trailing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "handoff.json")
			if err := os.WriteFile(path, []byte(tc.raw), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := decodeBuilderReviewHandoffFile("-review-handoff", path)
			if err == nil {
				t.Fatalf("invalid envelope was accepted: %s", tc.raw)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("refusal does not say %q: %v", tc.want, err)
			}
		})
	}
}

// This is the regression the old tests missed: the producer's raw stdout is
// the consumer's input, with no re-marshalling of the inner result.
func TestKnowledgeReviewHandoffStdoutFeedsDisclosureDirectly(t *testing.T) {
	binary := sharedCLIBinary(t)
	workspace := filepath.Join("..", "..", "reference", "workspace")
	requirements := filepath.Join(t.TempDir(), "requirements.json")
	if err := os.WriteFile(requirements, []byte(`{"expectedKind":"semantic-data"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	handoffCmd := exec.Command(binary, "knowledge-review-handoff",
		"-workspace", workspace, "-subject-kind", "semantic-data", "-subject-id", "sales.order",
		"-qualification-requirements", requirements)
	var handoffStdout, handoffStderr bytes.Buffer
	handoffCmd.Stdout, handoffCmd.Stderr = &handoffStdout, &handoffStderr
	if err := handoffCmd.Run(); err != nil {
		t.Fatalf("handoff failed: %v\nstdout=%s\nstderr=%s", err, handoffStdout.String(), handoffStderr.String())
	}
	var produced cliResultEnvelope
	if err := json.Unmarshal(handoffStdout.Bytes(), &produced); err != nil {
		t.Fatalf("handoff stdout is not an envelope: %v", err)
	}
	if produced.SchemaVersion != "tei.cli.knowledge-review-handoff/v0" || !produced.OK || produced.Mode != resultModeHandoff {
		t.Fatalf("unexpected producer envelope: %+v", produced)
	}

	handoffPath := filepath.Join(t.TempDir(), "handoff.json")
	if err := os.WriteFile(handoffPath, handoffStdout.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	discloseCmd := exec.Command(binary, "knowledge-review-disclose",
		"-workspace", workspace, "-subject-kind", "semantic-data", "-subject-id", "sales.order",
		"-review-handoff", handoffPath)
	var discloseStdout, discloseStderr bytes.Buffer
	discloseCmd.Stdout, discloseCmd.Stderr = &discloseStdout, &discloseStderr
	if err := discloseCmd.Run(); err != nil {
		t.Fatalf("disclose rejected producer stdout: %v\nstdout=%s\nstderr=%s", err, discloseStdout.String(), discloseStderr.String())
	}
	var disclosed cliResultEnvelope
	if err := json.Unmarshal(discloseStdout.Bytes(), &disclosed); err != nil {
		t.Fatalf("disclose stdout is not an envelope: %v", err)
	}
	if !disclosed.OK || disclosed.Mode != resultModeDisclosure {
		t.Fatalf("unexpected disclosure envelope: %+v", disclosed)
	}
}
