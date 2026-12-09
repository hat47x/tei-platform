package opsmanual

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const twoTableManual = `---
manual: desk-operations
application: order_entry
---
## 受付
` + "```tei-ops-step\n" +
	"| step id | action | expect | note |\n" +
	"| --- | --- | --- | --- |\n" +
	"| receive | operation:order_entry.create.sales.order | ok | - |\n" +
	"```\n\n" +
	"```tei-ops-step\n" +
	"| step id | action | expect | note |\n" +
	"| --- | --- | --- | --- |\n" +
	"| read-order | operation:order_entry.read.sales.order | ok | - |\n" +
	"```\n"

// TestReadParsesEveryFenceOfOneProcedure fixes the boundary bug where a second
// step table in the same procedure replaced the first and its rows were lost
// without a diagnostic.
func TestReadParsesEveryFenceOfOneProcedure(t *testing.T) {
	root := writeManual(t, "two-tables.ops.md", twoTableManual)
	reading, err := Read(root, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	manual := reading.Manuals[0]
	if len(manual.Steps) != 2 {
		t.Fatalf("steps = %+v", manual.Steps)
	}
	if manual.Steps[0].ID != "receive" || manual.Steps[1].ID != "read-order" {
		t.Fatalf("steps = %+v", manual.Steps)
	}
	for _, step := range manual.Steps {
		if step.Procedure != "受付" {
			t.Fatalf("step %q procedure = %q", step.ID, step.Procedure)
		}
	}
}

// TestReadRefusesATableBeforeTheFirstProcedure states that a table which belongs
// to no procedure is reported rather than attached to the next heading.
func TestReadRefusesATableBeforeTheFirstProcedure(t *testing.T) {
	const content = `---
manual: desk-operations
application: order_entry
---
` + "```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| receive | operation:order_entry.create.sales.order | ok | - |\n" +
		"```\n\n" +
		"## 受付\n"
	root := writeManual(t, "before-procedure.ops.md", content)
	reading, err := Read(root, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	manual := reading.Manuals[0]
	if len(manual.Steps) != 0 {
		t.Fatalf("a table outside a procedure contributed steps: %+v", manual.Steps)
	}
	found := false
	for _, diagnostic := range manual.Diagnostics {
		if diagnostic.Code == "step-table-outside-procedure" && diagnostic.Line > 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("diagnostics = %+v", manual.Diagnostics)
	}
}

// TestReadRefusesAnUnclosedFence states that a fence opened but never closed
// ends the structural read instead of silently swallowing the rest.
func TestReadRefusesAnUnclosedFence(t *testing.T) {
	const content = `---
manual: desk-operations
application: order_entry
---
## 受付
` + "```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| receive | operation:order_entry.create.sales.order | ok | - |\n"
	root := writeManual(t, "unclosed.ops.md", content)
	reading, err := Read(root, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	manual := reading.Manuals[0]
	if len(manual.Steps) != 0 {
		t.Fatalf("an unclosed fence contributed steps: %+v", manual.Steps)
	}
	found := false
	for _, diagnostic := range manual.Diagnostics {
		if diagnostic.Code == "fence-unclosed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("diagnostics = %+v", manual.Diagnostics)
	}
}

// TestReadRefusesAStepIDReusedAcrossTables fixes the uniqueness scope: the id is
// unique within the manual, not within one table.
func TestReadRefusesAStepIDReusedAcrossTables(t *testing.T) {
	const content = `---
manual: desk-operations
application: order_entry
---
## 受付
` + "```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| receive | operation:order_entry.create.sales.order | ok | - |\n" +
		"```\n\n" +
		"## 照会\n" +
		"```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| receive | operation:order_entry.read.sales.order | ok | - |\n" +
		"```\n"
	root := writeManual(t, "reused.ops.md", content)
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
		t.Fatalf("diagnostics = %+v", manual.Diagnostics)
	}
}

// TestReadRefusesASecondManualWithTheSameID states that the manual id is unique
// across the root: it is the identity a report and a generated test cite.
func TestReadRefusesASecondManualWithTheSameID(t *testing.T) {
	const first = `---
manual: desk-operations
application: order_entry
---
## 受付
` + "```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| receive | operation:order_entry.create.sales.order | ok | - |\n" +
		"```\n"
	const second = `---
manual: desk-operations
application: order_entry
---
## 照会
` + "```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| read-order | operation:order_entry.read.sales.order | ok | - |\n" +
		"```\n"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.ops.md"), []byte(first), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.ops.md"), []byte(second), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	reading, err := Read(root, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(reading.Manuals) != 1 {
		t.Fatalf("manuals = %d, want 1", len(reading.Manuals))
	}
	found := false
	for _, diagnostic := range reading.Diagnostics {
		if diagnostic.Code == "manual-id-duplicate" && diagnostic.Path == "b.ops.md" {
			found = true
		}
	}
	if !found {
		t.Fatalf("diagnostics = %+v", reading.Diagnostics)
	}
}

// TestReadKeepsALiteralPipeInANote states that a cell can carry a pipe when it
// is escaped, so a condition quoted from a screen is not split into columns.
func TestReadKeepsALiteralPipeInANote(t *testing.T) {
	const content = `---
manual: desk-operations
application: order_entry
---
## 受付
` + "```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| receive | operation:order_entry.create.sales.order | ok | 画面の A \\| B を選択 |\n" +
		"```\n"
	root := writeManual(t, "pipe.ops.md", content)
	reading, err := Read(root, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	manual := reading.Manuals[0]
	if len(manual.Steps) != 1 {
		t.Fatalf("steps = %+v (diagnostics %+v)", manual.Steps, manual.Diagnostics)
	}
	if !strings.Contains(manual.Steps[0].Note, "A | B") {
		t.Fatalf("note = %q", manual.Steps[0].Note)
	}
}
