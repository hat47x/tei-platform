package reportmedia

import (
	"fmt"
	"sort"
	"strings"
)

// The template asset contract answers a question the document's own text cannot:
// which version of which layout asset did this report use?
//
// A Pattern may declare `print-template <name>`. On its own that name says
// nothing about the bytes: a name can point at a different file after the
// asset is edited, and two workspaces can use the same name for different
// layouts. So the document carries the asset's path and the fingerprint of its
// bytes. A report issued from one version can then be told apart from a report
// issued from another that carries the same name.
//
// The template is a derived input, not the meaning. It changes the layout, not
// the values: the document's values come from the read, and the template says
// how they are arranged. A template therefore never supplies a value, and a
// document whose template is missing says so rather than falling back to a
// default layout.

// TemplateAsset is one layout asset a report was rendered from.
type TemplateAsset struct {
	// Name is the name the Pattern declared.
	Name string `json:"name"`
	// Path is the workspace-relative path of the asset's bytes. It is empty
	// when the declared name resolved to no file.
	Path string `json:"path,omitempty"`
	// Fingerprint is the fingerprint of the asset's bytes. It is empty when
	// there is no asset.
	Fingerprint string `json:"fingerprint,omitempty"`
	// Format is the file format of the asset, when one was recognised.
	Format string `json:"format,omitempty"`
	// Missing says the declared name resolved to no asset. A missing template
	// is reported, not replaced: a report that silently used another layout is
	// a report whose reader was misled.
	Missing bool `json:"missing,omitempty"`
}

// TemplateResolver finds a declared template name in a set of assets.
//
// The assets are the workspace's own files, so a template is a managed Source
// like any other: it has a path and a fingerprint, and a change to its bytes
// changes what the report that used it was rendered from.
type TemplateResolver struct {
	assets []TemplateAsset
}

// NewTemplateResolver builds a resolver over the assets of a workspace. The
// assets are sorted by name so two workspaces with the same files resolve the
// same way regardless of the order they were read in.
func NewTemplateResolver(assets []TemplateAsset) *TemplateResolver {
	sorted := append([]TemplateAsset(nil), assets...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Name != sorted[j].Name {
			return sorted[i].Name < sorted[j].Name
		}
		return sorted[i].Path < sorted[j].Path
	})
	return &TemplateResolver{assets: sorted}
}

// Resolve finds the asset the declared name points at.
//
// An empty name resolves to no asset and no refusal: a Pattern that declares no
// template uses the default layout, and saying so is not an error. A name that
// resolves to no file is reported as missing.
func (r *TemplateResolver) Resolve(name string) (TemplateAsset, error) {
	if strings.TrimSpace(name) == "" {
		return TemplateAsset{}, nil
	}
	if r == nil {
		return TemplateAsset{Name: name, Missing: true}, nil
	}
	for _, asset := range r.assets {
		if asset.Name == name {
			return asset, nil
		}
	}
	return TemplateAsset{Name: name, Missing: true}, nil
}

// Assets returns the assets the resolver knows, in a stable order.
func (r *TemplateResolver) Assets() []TemplateAsset {
	if r == nil {
		return nil
	}
	return append([]TemplateAsset(nil), r.assets...)
}

// ApplyTemplate records the template a document was rendered from.
//
// The document gains the asset's identity and nothing else. The template does
// not carry values, so it cannot put a value into the document, and the
// document's own structure is unchanged: a report rendered from a template and
// a report rendered from the default layout differ in what they say about the
// asset, not in what they say about the business.
func ApplyTemplate(document Document, asset TemplateAsset) Document {
	if asset.Name == "" {
		return document
	}
	document.Source.Template = &asset
	if asset.Missing {
		document.Sections = append(document.Sections, Section{
			Heading: "Notes",
			Notes: []string{
				"The declared print template " + asset.Name + " resolved to no asset; this report was rendered from the default layout.",
			},
		})
	}
	return document
}

// TemplateMissing reports that a declared template resolved to no asset. It is
// a separate refusal from an unsupported character or an unusable font, because
// the caller can fix it by providing the asset rather than by choosing a
// different rendering.
var TemplateMissing = fmt.Errorf("report template resolved to no asset")
