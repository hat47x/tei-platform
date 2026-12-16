package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"tei/internal/sourceindex"
)

const markdownRuleUsageManifest = "workspace: markdown_rule_usage_all_test\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n"

const markdownRuleUsageData = `namespace dispatch

type ShipmentId from std.identifier

data Shipment {
    attribute shipmentId type dispatch.shipment_id
    attribute heldOn type std.date
    attribute holdReason type std.text
}
`

// Two rules, each naming an attribute in its condition. The second rule also
// assigns an operator input by name, so the accessor has to resolve the
// operator contract rather than trust the spelling.
const markdownRuleUsageRules = `# 保留の理由

` + "```tei" + `
namespace dispatch

rule dispatch.shipment.reason_stated:
  dispatch.shipment.hold_reason is required if dispatch.shipment.held_on
` + "```" + `

` + "```tei" + `
namespace dispatch

rule dispatch.shipment.held_after_ordered:
  dispatch.shipment.held_on is required if dispatch.shipment.held_on
` + "```" + `
`

func writeMarkdownRuleUsageWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"tei.workspace.yaml":                   markdownRuleUsageManifest,
		"semantic/dispatch/shipment.tei":       markdownRuleUsageData,
		"semantic/dispatch/hold-reason.tei.md": markdownRuleUsageRules,
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestAllMarkdownRuleSubjectUsagesFindsEveryAuthoredAttributeRead(t *testing.T) {
	root := writeMarkdownRuleUsageWorkspace(t)
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	uses := loaded.AllMarkdownRuleSubjectUsages()
	if len(uses) == 0 {
		t.Fatal("no Markdown rule operand sites were reported")
	}
	seen := map[string]int{}
	for _, use := range uses {
		if use.Subject.Kind != "semantic-attribute" {
			t.Fatalf("use names kind %q; only an authored attribute token is a rule operand site", use.Subject.Kind)
		}
		if use.Role != sourceindex.RoleUsage {
			t.Fatalf("use role=%q, want usage", use.Role)
		}
		if use.ArtifactPath != "semantic/dispatch/hold-reason.tei.md" {
			t.Fatalf("use artifact=%q, want the rule document", use.ArtifactPath)
		}
		if use.Range.Start.Line < 1 {
			t.Fatalf("use has no position: %+v", use)
		}
		seen[use.Subject.ID]++
	}
	for _, id := range []string{"dispatch.shipment.hold_reason", "dispatch.shipment.held_on"} {
		if seen[id] == 0 {
			t.Fatalf("no operand site for %s; found %v", id, seen)
		}
	}
	// The aggregate must be the per-subject accessor's answer, not a second
	// reading of the source that could disagree with it.
	direct := loaded.MarkdownRuleSubjectUsages(sourceindex.Subject{Kind: "semantic-attribute", ID: "dispatch.shipment.held_on"})
	if seen["dispatch.shipment.held_on"] != len(direct) {
		t.Fatalf("aggregate reports %d sites for held_on, the subject accessor reports %d", seen["dispatch.shipment.held_on"], len(direct))
	}
}

func TestAllMarkdownRuleSubjectUsagesStaysOutOfTheRecordedSourceIndex(t *testing.T) {
	root := writeMarkdownRuleUsageWorkspace(t)
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	idx, err := BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatalf("BuildSourceIndex: %v", err)
	}
	for _, reference := range idx.References {
		if reference.Subject.Kind != "semantic-attribute" || reference.Role != sourceindex.RoleUsage {
			continue
		}
		if reference.ArtifactPath == "semantic/dispatch/hold-reason.tei.md" {
			t.Fatalf("a Markdown rule operand entered the recorded index: %+v", reference)
		}
	}
}
