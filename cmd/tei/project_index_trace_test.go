package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func decodeProjectIndexTrace(t *testing.T, out *bytes.Buffer) (string, bool, map[string]any) {
	t.Helper()
	var envelope struct {
		SchemaVersion string         `json:"schemaVersion"`
		OK            bool           `json:"ok"`
		Mode          string         `json:"mode"`
		Result        map[string]any `json:"result"`
		Error         *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not one JSON document: %v: %s", err, out.String())
	}
	if !envelope.OK {
		if envelope.Error == nil {
			t.Fatalf("ok=false without an error: %s", out.String())
		}
		return envelope.SchemaVersion, false, map[string]any{"code": envelope.Error.Code}
	}
	if envelope.Mode != "trace" {
		t.Fatalf("mode=%q, want trace", envelope.Mode)
	}
	return envelope.SchemaVersion, true, envelope.Result
}

func TestProjectIndexTraceProjectsTheFeatureReadingPath(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "json", "sales", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	version, ok, result := decodeProjectIndexTrace(t, &out)
	if version != "tei.cli.project-index/v0" || !ok {
		t.Fatalf("version=%q ok=%v", version, ok)
	}
	feature, _ := result["feature"].(map[string]any)
	if feature["id"] != "sales" {
		t.Fatalf("feature=%+v", feature)
	}
	path, _ := result["path"].([]any)
	if len(path) != 2 {
		t.Fatalf("path=%+v, want design -> sales", path)
	}
	if first, _ := path[0].(map[string]any); first["id"] != "design" {
		t.Fatalf("path root=%+v", path[0])
	}
	readingOrder, _ := result["readingOrder"].(float64)
	if readingOrder != 3 {
		t.Fatalf("readingOrder=%v, want 3 (design, customer, sales)", result["readingOrder"])
	}
	outgoing, _ := result["outgoing"].([]any)
	if len(outgoing) != 1 {
		t.Fatalf("outgoing=%+v", outgoing)
	}
	edge, _ := outgoing[0].(map[string]any)
	if edge["to"] != "customer.customer" || edge["kind"] != "subject" || edge["observed"] != true {
		t.Fatalf("edge=%+v", edge)
	}
	evidence, _ := edge["evidence"].([]any)
	if len(evidence) == 0 {
		t.Fatalf("observed edge has no source evidence: %+v", edge)
	}
	first, _ := evidence[0].(map[string]any)
	if first["path"] != "semantic/sales/capability.tei" {
		t.Fatalf("unexpected evidence location: %+v", first)
	}
}

func TestProjectIndexTraceCountsARulesAttributeTokensAsReaders(t *testing.T) {
	// A rule written as Markdown names the attributes it reads. Those tokens are
	// kept out of the recorded Source Index (a plan must not claim it can
	// rewrite them), so the change scope has to merge them, the same way it
	// merges the decision table's operator tokens. Without this the rule that
	// reads an attribute this feature owns would be invisible.
	root := filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons")
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "json", "dispatch.shipment", 0)
	if err != nil || code != 0 {
		t.Fatalf("json code=%d err=%v body=%s", code, err, out.String())
	}
	_, ok, result := decodeProjectIndexTrace(t, &out)
	if !ok {
		t.Fatalf("dispatch.shipment was not found: %s", out.String())
	}
	readers, _ := result["readers"].([]any)
	found := false
	for _, item := range readers {
		reader, _ := item.(map[string]any)
		if reader["artifactPath"] == "semantic/dispatch/hold-reason-rules.tei.md" && reader["role"] == "usage" {
			found = true
			if kind, _ := reader["subjectKind"].(string); kind != "semantic-attribute" {
				t.Fatalf("reader=%+v, want typed semantic-attribute", reader)
			}
			if subject, _ := reader["subject"].(string); subject == "" {
				t.Fatalf("reader has no subject: %+v", reader)
			}
		}
	}
	if !found {
		t.Fatalf("readers=%+v, want the Markdown rule's attribute token", readers)
	}

	var text bytes.Buffer
	code, err = projectIndexTraceCommand(&text, root, "", "text", "dispatch.shipment", 0)
	if err != nil || code != 0 {
		t.Fatalf("text code=%d err=%v body=%s", code, err, text.String())
	}
	if !strings.Contains(text.String(), "semantic/dispatch/hold-reason-rules.tei.md から") {
		t.Fatalf("change scope does not count the Markdown rule as an internal reader:\n%s", text.String())
	}
}

func TestProjectIndexTraceSummarisesALargeFeatureForAReader(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "examples", "regulation-governance")
	var text bytes.Buffer
	code, err := projectIndexTraceCommand(&text, root, "", "text", "governance", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, text.String())
	}
	// A large unit owns twelve Data and dozens of attributes. Listing every
	// attribute ID is a wall a reader cannot use; the projection names the
	// Data with an attribute count and keeps every ID in the JSON.
	for _, want := range []string{
		"宣言する意味（Data・型）:",
		"governance.exception（属性 37 件）",
		"governance.regulation（属性 12 件）",
		"変更範囲（この単位の外から読む箇所）:",
		"なし（この単位の外に、Source Index が観測した読取りは無い",
		"同じ単位の中の参照",
	} {
		if !strings.Contains(text.String(), want) {
			t.Fatalf("large-unit text lacks %q:\n%s", want, text.String())
		}
	}
	// The question "what outside this unit breaks" must not be answered by a
	// list the reader has to count; the internal references are grouped.
	if strings.Count(text.String(), "governance.exception.") > 40 {
		t.Fatalf("the text still lists attribute-level IDs one by one:\n%s", text.String())
	}

	// The JSON keeps every declared subject for a machine consumer.
	var out bytes.Buffer
	code, err = projectIndexTraceCommand(&out, root, "", "json", "governance", 0)
	if err != nil || code != 0 {
		t.Fatalf("json code=%d err=%v body=%s", code, err, out.String())
	}
	_, ok, result := decodeProjectIndexTrace(t, &out)
	if !ok {
		t.Fatalf("governance was not found: %s", out.String())
	}
	declares, _ := result["declares"].([]any)
	if len(declares) < 50 {
		t.Fatalf("declares=%d, want every attribute kept in JSON", len(declares))
	}
	readers, _ := result["readers"].([]any)
	if len(readers) < 30 {
		t.Fatalf("readers=%d, want every observed position kept in JSON", len(readers))
	}
}

func TestProjectIndexTraceCountsADecisionTableAsAReader(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "examples", "decision-table")
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "json", "sales.shipping", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	_, ok, result := decodeProjectIndexTrace(t, &out)
	if !ok {
		t.Fatalf("sales.shipping was not found: %s", out.String())
	}
	declares, _ := result["declares"].([]any)
	found := false
	for _, subject := range declares {
		if subject == "sales.shipping_band" {
			found = true
		}
	}
	if !found {
		t.Fatalf("declares=%+v, want the operator sales.shipping_band", declares)
	}
	readers, _ := result["readers"].([]any)
	if len(readers) != 1 {
		t.Fatalf("readers=%+v, want the decision table reading the operator", readers)
	}
	reader, _ := readers[0].(map[string]any)
	if reader["subjectKind"] != "semantic-operator" {
		t.Fatalf("reader=%+v, want typed application-pattern", reader)
	}
	if reader["subject"] != "sales.shipping_band" || reader["feature"] != "sales.shipping" ||
		reader["artifactPath"] != "semantic/sales/shipping-band.tei.md" || reader["role"] != "usage" {
		t.Fatalf("reader=%+v", reader)
	}

	var text bytes.Buffer
	code, err = projectIndexTraceCommand(&text, root, "", "text", "sales.shipping", 0)
	if err != nil || code != 0 {
		t.Fatalf("text code=%d err=%v body=%s", code, err, text.String())
	}
	// The decision table is in the same unit, so the cross-unit section is
	// empty and the internal references name the table's file.
	if !strings.Contains(text.String(), "同じ単位の中の参照 1 件（観測した読取り箇所の分類。変更の影響が単位内に限られるという意味ではない）") ||
		!strings.Contains(text.String(), "未使用や変更安全の証明ではない") ||
		!strings.Contains(text.String(), "semantic/sales/shipping-band.tei.md から 1 件") {
		t.Fatalf("change scope does not count the decision table as an internal reader:\n%s", text.String())
	}
}

func TestProjectIndexTraceShowsChangeScopeOfDeclaredMeaning(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "json", "customer", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	_, ok, result := decodeProjectIndexTrace(t, &out)
	if !ok {
		t.Fatalf("customer was not found: %s", out.String())
	}
	declares, _ := result["declares"].([]any)
	found := false
	for _, subject := range declares {
		if subject == "customer.customer" {
			found = true
		}
	}
	if !found {
		t.Fatalf("declares=%+v, want customer.customer", declares)
	}
	readers, _ := result["readers"].([]any)
	if len(readers) != 1 {
		t.Fatalf("readers=%+v, want the sales capability reading customer.customer", readers)
	}
	reader, _ := readers[0].(map[string]any)
	if reader["subject"] != "customer.customer" || reader["feature"] != "sales" ||
		reader["artifactPath"] != "semantic/sales/capability.tei" || reader["role"] != "usage" {
		t.Fatalf("reader=%+v", reader)
	}

	var text bytes.Buffer
	code, err = projectIndexTraceCommand(&text, root, "", "text", "customer", 0)
	if err != nil || code != 0 {
		t.Fatalf("text code=%d err=%v body=%s", code, err, text.String())
	}
	for _, want := range []string{"宣言する意味（Data・型）:", "customer.customer", "変更範囲", "customer.customer <- sales (使用)"} {
		if !strings.Contains(text.String(), want) {
			t.Fatalf("change-scope text lacks %q:\n%s", want, text.String())
		}
	}
}

func TestProjectIndexTraceOfARootListsChildren(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "json", "design", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	_, ok, result := decodeProjectIndexTrace(t, &out)
	if !ok {
		t.Fatalf("design was not found: %s", out.String())
	}
	children, _ := result["children"].([]any)
	if len(children) != 2 {
		t.Fatalf("children=%+v, want customer and sales", children)
	}
	order, _ := result["readingOrder"].(float64)
	if order != 1 {
		t.Fatalf("readingOrder=%v, want 1", result["readingOrder"])
	}
}

func TestProjectIndexTraceTextReadsLikeAPath(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "text", "sales", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{
		"フィーチャ: sales (販売)",
		"読み順: 3 番目",
		"階層:",
		"[design] 設計資産",
		"[sales] 販売",
		"最初に読む:",
		"semantic/sales/order.tei.md",
		"-> customer.customer (subject) 宣言・観測",
		"根拠: semantic/sales/capability.tei:",
		"証明ではありません",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("text trace does not contain %q:\n%s", want, out.String())
		}
	}
}

func TestProjectIndexTraceUnknownFeatureIsAnErrorNotAnEmptyMap(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "json", "unknown", 0)
	if err != nil || code != 1 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	_, ok, result := decodeProjectIndexTrace(t, &out)
	if ok || result["code"] != "PROJECT_INDEX_FEATURE_UNKNOWN" {
		t.Fatalf("unknown trace=%s", out.String())
	}
}

func TestProjectIndexTraceRejectsANonCanonicalID(t *testing.T) {
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, "somewhere", "", "json", "Not.A.Feature", 0)
	if err != nil || code != 2 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "canonical feature ID") {
		t.Fatalf("error does not name the canonical ID rule: %s", out.String())
	}
}

func TestProjectIndexTraceReadsTheShippedStageExample(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "project-index", "nested")
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "json", "sales", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	_, ok, result := decodeProjectIndexTrace(t, &out)
	if !ok {
		t.Fatalf("sales was not found in the shipped example: %s", out.String())
	}
	path, _ := result["path"].([]any)
	if len(path) != 2 || path[0].(map[string]any)["id"] != "design" {
		t.Fatalf("path=%+v", path)
	}
}

type projectIndexTraceRejectedWriter struct {
	err error
}

func (w projectIndexTraceRejectedWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func TestProjectIndexTracePropagatesOutputFailure(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	want := errors.New("trace output unavailable")
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			code, err := projectIndexTraceCommand(projectIndexTraceRejectedWriter{err: want}, root, "", format, "sales", 0)
			if code != 2 || !errors.Is(err, want) {
				t.Fatalf("code=%d error=%v, want code 2 and output failure %v", code, err, want)
			}
		})
	}
}
