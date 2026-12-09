package opsmanual

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeManual writes one manual file into a fresh directory.
func writeManual(t *testing.T, name, content string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
		t.Fatalf("write manual: %v", err)
	}
	return root
}

const goodManual = `---
manual: desk-operations
title:  窓口の手順
application: order_entry
status: current
verified-by: desk
verified-at: 2026-12-01
---

# 窓口の手順

## 受付

` + "```tei-ops-step\n" +
	"| step id | action | expect | note |\n" +
	"| --- | --- | --- | --- |\n" +
	"| receive | operation:order_entry.create.sales.order | ok | 締め前のみ |\n" +
	"| browse | query:order_entry.recent_orders | - | - |\n" +
	"```\n"

func TestReadRecordsTheManualAsAKnowledgeAsset(t *testing.T) {
	root := writeManual(t, "desk.ops.md", goodManual)
	reading, err := Read(root, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if reading.SchemaVersion != ReadingSchemaVersion {
		t.Fatalf("schemaVersion = %q", reading.SchemaVersion)
	}
	if len(reading.Manuals) != 1 {
		t.Fatalf("manuals = %d, want 1", len(reading.Manuals))
	}
	manual := reading.Manuals[0]
	if manual.ID != "desk-operations" || manual.Title != "窓口の手順" || manual.Application != "order_entry" {
		t.Fatalf("manual identity = %+v", manual)
	}
	if manual.Status != "current" || manual.VerifiedBy != "desk" || manual.VerifiedAt != "2026-12-01" {
		t.Fatalf("manual verification = %+v", manual)
	}
	if manual.Digest == "" || !strings.HasPrefix(manual.Digest, "sha256:") {
		t.Fatalf("digest = %q", manual.Digest)
	}
	if len(manual.Procedures) != 1 || manual.Procedures[0].Title != "受付" {
		t.Fatalf("procedures = %+v", manual.Procedures)
	}
	if len(manual.Steps) != 2 {
		t.Fatalf("steps = %d, want 2", len(manual.Steps))
	}
	if manual.Steps[0].ID != "receive" || manual.Steps[0].Action.Kind != ActionOperation ||
		manual.Steps[0].Action.Target != "order_entry.create.sales.order" ||
		manual.Steps[0].Expect != "ok" || manual.Steps[0].Note != "締め前のみ" {
		t.Fatalf("step 0 = %+v", manual.Steps[0])
	}
	if manual.Steps[0].Procedure != "受付" {
		t.Fatalf("step procedure = %q", manual.Steps[0].Procedure)
	}
	if reading.Revision == "" || !strings.HasPrefix(reading.Revision, "sha256:") {
		t.Fatalf("revision = %q", reading.Revision)
	}
	if len(reading.Diagnostics) != 0 {
		t.Fatalf("diagnostics = %+v", reading.Diagnostics)
	}
}

func TestReadRefusesAManualWithoutItsIdentity(t *testing.T) {
	root := writeManual(t, "anonymous.ops.md", "# 手順\n\n## 受付\n")
	_, err := Read(root, DefaultOptions())
	if err == nil {
		t.Fatalf("Read accepted a root whose only file declares no manual id")
	}
}

func TestReadStatesEveryRefusedStep(t *testing.T) {
	const bad = `---
manual: desk-operations
application: order_entry
---
## 受付
` + "```tei-ops-step\n" +
		"| step id | action | expect | note | mystery |\n" +
		"| --- | --- | --- | --- | --- |\n" +
		"| receive | operation:order_entry.create.sales.order | ok | - | x |\n" +
		"```\n"
	root := writeManual(t, "bad.ops.md", bad)
	reading, err := Read(root, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(reading.Manuals) != 1 || len(reading.Manuals[0].Steps) != 0 {
		t.Fatalf("a refused table must not contribute steps: %+v", reading.Manuals)
	}
	code := ""
	for _, diagnostic := range reading.Manuals[0].Diagnostics {
		if diagnostic.Code == "step-table-column" {
			code = diagnostic.Code
		}
	}
	if code != "step-table-column" {
		t.Fatalf("diagnostics = %+v", reading.Manuals[0].Diagnostics)
	}
}

func TestReadRefusesDuplicateStepIDs(t *testing.T) {
	const duplicate = `---
manual: desk-operations
application: order_entry
---
## 受付
` + "```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| receive | operation:order_entry.create.sales.order | ok | - |\n" +
		"| receive | operation:order_entry.read.sales.order | ok | - |\n" +
		"```\n"
	root := writeManual(t, "duplicate.ops.md", duplicate)
	reading, err := Read(root, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	manual := reading.Manuals[0]
	if len(manual.Steps) != 1 {
		t.Fatalf("steps = %+v", manual.Steps)
	}
	found := false
	for _, diagnostic := range manual.Diagnostics {
		if diagnostic.Code == "step-id-duplicate" {
			found = true
		}
	}
	if !found {
		t.Fatalf("duplicate step id was not reported: %+v", manual.Diagnostics)
	}
}

func TestReadRefusesAnActionTheReaderCannotInterpret(t *testing.T) {
	const bad = `---
manual: desk-operations
application: order_entry
---
## 受付
` + "```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| receive | do-something | ok | - |\n" +
		"```\n"
	root := writeManual(t, "action.ops.md", bad)
	reading, err := Read(root, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	manual := reading.Manuals[0]
	if len(manual.Steps) != 0 {
		t.Fatalf("an unparsable action must not be kept as a step: %+v", manual.Steps)
	}
	found := false
	for _, diagnostic := range manual.Diagnostics {
		if diagnostic.Code == "step-action" {
			found = true
		}
	}
	if !found {
		t.Fatalf("diagnostics = %+v", manual.Diagnostics)
	}
}
