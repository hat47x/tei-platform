package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The readback is exercised on a generation this process wrote: the record and
// the files agree, and the importer reads back the mapped subset.
func TestVerifyReadsBackAWrittenGeneration(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	dir := t.TempDir()
	record, files, err := GenerateArtifacts(plan, "aws", "cloudformation")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeArtifacts(dir, files, record); err != nil {
		t.Fatal(err)
	}
	result, err := verifyRecord(dir)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !result.Verified || len(result.Mismatches) != 0 {
		t.Fatalf("a fresh generation did not verify: %#v", result)
	}
	if len(result.Files) != 1 || !result.Files[0].Found {
		t.Fatalf("files: %#v", result.Files)
	}
	if result.Importer == nil || result.Importer.Format != "cloudformation" {
		t.Fatalf("importer readback missing: %#v", result.Importer)
	}
	// The generated template has four resources this importer maps; the
	// unconditional not-compared entry is the only unresolved code.
	if result.Importer.Assets != 4 {
		t.Fatalf("importer read %d assets, want 4", result.Importer.Assets)
	}
	for _, code := range result.Importer.UnresolvedCodes {
		if code == "IMPORT_RESOURCE_TYPE_NOT_MAPPED" {
			t.Fatalf("the verified template names an unmapped type: %v", result.Importer.UnresolvedCodes)
		}
	}
}

func TestVerifyDetectsAChangedFile(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	dir := t.TempDir()
	record, files, err := GenerateArtifacts(plan, "aws", "terraform")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeArtifacts(dir, files, record); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "terraform", "main.tf")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, []byte("\n# tampered\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := verifyRecord(dir)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if result.Verified {
		t.Fatal("a changed file verified as if it were the record's bytes")
	}
	if len(result.Mismatches) == 0 || result.Importer != nil {
		t.Fatalf("mismatches = %v, importer = %#v", result.Mismatches, result.Importer)
	}
}

func TestVerifyRefusals(t *testing.T) {
	if _, err := verifyRecord(filepath.Join(t.TempDir(), "no-such-dir")); err == nil {
		t.Fatal("a directory without a record verified")
	} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "VERIFY_RECORD_UNREADABLE" {
		t.Fatalf("refusal = %#v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "record.json"), []byte(`{"schema":"other"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyRecord(dir); err == nil {
		t.Fatal("a record with another schema verified")
	} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "VERIFY_RECORD_SCHEMA_UNKNOWN" {
		t.Fatalf("refusal = %#v", err)
	}
	if _, err := verifyRecord(""); err == nil {
		t.Fatal("an empty directory name verified")
	}
}

// A file the record names but the directory lacks is a mismatch, not a crash.
func TestVerifyReportsAMissingFileWithoutRefusing(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	dir := t.TempDir()
	record, files, err := GenerateArtifacts(plan, "onprem", "onprem-manifest")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeArtifacts(dir, files, record); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "onprem", "deploy-plan.yaml")); err != nil {
		t.Fatal(err)
	}
	result, err := verifyRecord(dir)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if result.Verified || len(result.Mismatches) == 0 {
		t.Fatalf("a missing file did not surface: %#v", result)
	}
}
