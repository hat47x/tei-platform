package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/codegen/record"
)

func TestWorkspaceOriginBindsSourceWithoutChangingGeneration(t *testing.T) {
	root := t.TempDir()
	fixture := filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", "decimal")
	workspaceDir := filepath.Join(root, "workspace")
	if err := os.CopyFS(workspaceDir, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	runGeneration := func(label string, options ...string) Receipt {
		t.Helper()
		artifact := filepath.Join(root, label+".json")
		args := append([]string{"-workspace", workspaceDir, "-out", filepath.Join(root, label), "-artifact-out", artifact}, options...)
		var stdout, stderr bytes.Buffer
		if exit := run(args, &stdout, &stderr); exit != 0 {
			t.Fatalf("generation returned %d: %s", exit, stderr.String())
		}
		raw, err := os.ReadFile(artifact)
		if err != nil {
			t.Fatal(err)
		}
		var receipt Receipt
		if err := json.Unmarshal(raw, &receipt); err != nil {
			t.Fatal(err)
		}
		var report struct {
			Version string `json:"schemaVersion"`
			Digest  string `json:"artifactDigest"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		if receipt.Outcome != "generated" || len(receipt.Files) == 0 ||
			report.Digest != record.Fingerprint(raw) || report.Version != receipt.Schema {
			t.Fatalf("unexpected generation or report: %+v, %+v", receipt, report)
		}
		return receipt
	}

	legacy := runGeneration("legacy")
	before := runGeneration("before", "-workspace-origin")
	if legacy.Schema != ReceiptSchema || legacy.WorkspaceOrigin != nil ||
		before.Schema != receiptWithOriginSchema || before.WorkspaceOrigin == nil ||
		len(before.WorkspaceOrigin.Rules) != 2 {
		t.Fatalf("unexpected format or source pins: legacy=%+v origin=%+v", legacy, before.WorkspaceOrigin)
	}

	sourcePath := filepath.Join(workspaceDir, "semantic", "rules.tei")
	raw, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	edited := append(bytes.Clone(raw), '\n')
	if err := os.WriteFile(sourcePath, edited, 0o600); err != nil {
		t.Fatal(err)
	}
	after := runGeneration("after", "-workspace-origin")
	if !maps.Equal(legacy.Files, before.Files) || !maps.Equal(before.Files, after.Files) ||
		legacy.InputDigest != before.InputDigest || before.InputDigest != after.InputDigest {
		t.Fatal("recording origin or changing only whitespace changed the generation")
	}
	if after.WorkspaceOrigin == nil || len(after.WorkspaceOrigin.Rules) != 2 ||
		before.WorkspaceOrigin.SourceRevision == after.WorkspaceOrigin.SourceRevision ||
		before.WorkspaceOrigin.Workspace != after.WorkspaceOrigin.Workspace {
		t.Fatalf("unexpected Workspace observations: before=%+v after=%+v", before.WorkspaceOrigin, after.WorkspaceOrigin)
	}
	const ruleID = "sales.order_line.quantity_positive"
	for i, pin := range before.WorkspaceOrigin.Rules {
		if pin.Subject.ID != ruleID {
			continue
		}
		later := after.WorkspaceOrigin.Rules[i]
		if pin.ArtifactPath != "semantic/rules.tei" || pin.Digest != record.Fingerprint(raw) ||
			later.Subject != pin.Subject || later.Digest != record.Fingerprint(edited) {
			t.Fatalf("unexpected file pins: before=%+v after=%+v", pin, later)
		}
		return
	}
	t.Fatalf("source rule %s not recorded", ruleID)
}
