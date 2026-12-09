package opsmanual

// This file exercises the prose reference reader and the inline-code span
// reader, which are the two places a manual's prose can be mistaken for a step.

import (
	"strings"
	"testing"
)

func TestInlineCodeSpansKeepALongerSpanWhole(t *testing.T) {
	spans := inlineCodeSpans("a ``x`y`` b `z` c")
	if len(spans) != 2 || spans[0] != "x`y" || spans[1] != "z" {
		t.Fatalf("spans = %q", spans)
	}
	if spans := inlineCodeSpans("a `unclosed"); len(spans) != 0 {
		t.Fatalf("unclosed span was read: %q", spans)
	}
}

func TestProseMentionsRecordOnlyCanonicalReferences(t *testing.T) {
	line := "`order_entry.recent_orders` と `docs/manual.md`、`tei-ops-step`、`operation:sales.order.cancel` を参照する。"
	mentions := proseMentions("desk.ops.md", 12, "照会", line)
	if len(mentions) != 2 {
		t.Fatalf("mentions = %+v", mentions)
	}
	if mentions[0].Reference != "order_entry.recent_orders" || mentions[0].Kind != "" {
		t.Fatalf("mention 0 = %+v", mentions[0])
	}
	if mentions[1].Reference != "sales.order.cancel" || mentions[1].Kind != "operation" {
		t.Fatalf("mention 1 = %+v", mentions[1])
	}
	if mentions[0].Line != 12 || mentions[0].Procedure != "照会" || mentions[0].Path != "desk.ops.md" {
		t.Fatalf("mention 0 provenance = %+v", mentions[0])
	}
}

// TestReadIgnoresProseInsideFencesAndTables states that a reference inside a
// step table or a non-step fence is not a prose mention: the steps are already
// the document's structured facts, and a code sample is an example.
func TestReadIgnoresProseInsideFencesAndTables(t *testing.T) {
	const content = `---
manual: desk-operations
application: order_entry
---
## 受付
` + "```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| receive | operation:order_entry.create.sales.order | ok | `sales.order` を確認 |\n" +
		"```\n\n" +
		"```bash\n" +
		"echo `sales.order.cancel`\n" +
		"```\n"
	root := writeManual(t, "fences.ops.md", content)
	reading, err := Read(root, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(reading.Manuals[0].ProseMentions) != 0 {
		t.Fatalf("prose mentions = %+v", reading.Manuals[0].ProseMentions)
	}
}

func TestProseReferenceCheckNamesUnresolvedAndStaysSilentOnDeclared(t *testing.T) {
	declared := proseReferenceDeclared(testDesignForProse(), ProseMention{Reference: "covered_app.list.data"})
	if !declared {
		t.Fatalf("a declared operation reference was not resolved")
	}
	design := testDesignForProse()
	check := checkProseMention(design, Manual{ID: "desk-operations"}, ProseMention{Reference: "missing.thing", Line: 3, Procedure: "照会"})
	if len(check) != 1 || check[0].Code != CheckUnresolvedProseReference || check[0].Subject != "missing.thing" {
		t.Fatalf("check = %+v", check)
	}
	if !strings.Contains(check[0].Detail, "no World source declares it") {
		t.Fatalf("detail = %q", check[0].Detail)
	}
}
