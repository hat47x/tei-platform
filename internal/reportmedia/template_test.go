package reportmedia_test

import (
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// The assets below stand for a workspace's layout files. Their fingerprints are
// written here by hand so the expected identity does not come from the code
// under test.
var templateAssets = []reportmedia.TemplateAsset{
	{Name: "a4-v1", Path: "templates/a4-v1.json", Format: "json", Fingerprint: "sha256:1111111111111111111111111111111111111111111111111111111111111111"},
	{Name: "a4-v2", Path: "templates/a4-v2.json", Format: "json", Fingerprint: "sha256:2222222222222222222222222222222222222222222222222222222222222222"},
}

// A declared template resolves to the asset's path and the fingerprint of its
// bytes. The name alone says nothing about which version was used, so the
// document carries both.
func TestTemplateResolvesToItsAssetIdentity(t *testing.T) {
	resolver := reportmedia.NewTemplateResolver(templateAssets)
	asset, err := resolver.Resolve("a4-v1")
	if err != nil {
		t.Fatal(err)
	}
	if asset.Path != "templates/a4-v1.json" || asset.Fingerprint == "" {
		t.Fatalf("asset = %+v", asset)
	}
	if asset.Missing {
		t.Fatal("a declared template was reported missing")
	}
}

// Two versions of the same template name are two assets. A report issued from
// one must be distinguishable from a report issued from the other.
func TestTwoVersionsOfOneTemplateHaveDifferentFingerprints(t *testing.T) {
	resolver := reportmedia.NewTemplateResolver(templateAssets)
	first, err := resolver.Resolve("a4-v1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := resolver.Resolve("a4-v2")
	if err != nil {
		t.Fatal(err)
	}
	if first.Fingerprint == second.Fingerprint {
		t.Fatal("two versions of a template share one fingerprint")
	}
}

// A declared template that resolves to no asset is reported, not replaced. A
// report that silently used another layout would tell its reader a falsehood.
func TestMissingTemplateIsReported(t *testing.T) {
	resolver := reportmedia.NewTemplateResolver(templateAssets)
	asset, err := resolver.Resolve("a4-v9")
	if err != nil {
		t.Fatal(err)
	}
	if !asset.Missing {
		t.Fatalf("a missing template was not reported: %+v", asset)
	}
	document := reportmedia.ApplyTemplate(reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "x",
		Source:        reportmedia.Source{Pattern: "p", PrintTemplate: "a4-v9"},
	}, asset)
	if document.Source.Template == nil || !document.Source.Template.Missing {
		t.Fatalf("the document does not carry the missing template: %+v", document.Source)
	}
	note := document.Sections[len(document.Sections)-1]
	if !strings.Contains(note.Notes[0], "default layout") {
		t.Fatalf("the document does not say it used the default layout: %+v", note)
	}
}

// A Pattern that declares no template uses the default layout. That is not a
// missing asset, so it produces no note and no refusal.
func TestNoDeclaredTemplateIsNotAMissingAsset(t *testing.T) {
	resolver := reportmedia.NewTemplateResolver(templateAssets)
	asset, err := resolver.Resolve("")
	if err != nil {
		t.Fatal(err)
	}
	if asset.Missing {
		t.Fatalf("a Pattern with no template was reported missing: %+v", asset)
	}
	document := reportmedia.ApplyTemplate(reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "x",
		Source:        reportmedia.Source{Pattern: "p"},
	}, asset)
	if document.Source.Template != nil {
		t.Fatalf("a document with no template carries one: %+v", document.Source.Template)
	}
}

// The template changes what the document says about the asset, not what it says
// about the business. A document rendered from a template keeps the same
// sections and the same values.
func TestTemplateDoesNotChangeTheDocumentStructure(t *testing.T) {
	resolver := reportmedia.NewTemplateResolver(templateAssets)
	asset, err := resolver.Resolve("a4-v1")
	if err != nil {
		t.Fatal(err)
	}
	base := reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "x",
		Source:        reportmedia.Source{Pattern: "p", PrintTemplate: "a4-v1"},
		Sections: []reportmedia.Section{{
			Heading: "Detail",
			Table:   &reportmedia.Table{Columns: []string{"a"}},
		}},
	}
	withTemplate := reportmedia.ApplyTemplate(base, asset)
	if len(withTemplate.Sections) != len(base.Sections) {
		t.Fatalf("the template changed the section count: %d vs %d", len(withTemplate.Sections), len(base.Sections))
	}
	if withTemplate.Sections[0].Table == nil || len(withTemplate.Sections[0].Table.Columns) != 1 {
		t.Fatal("the template changed the table")
	}
	if withTemplate.Source.Template == nil || withTemplate.Source.Template.Fingerprint == "" {
		t.Fatalf("the document does not carry the template identity: %+v", withTemplate.Source.Template)
	}
}
