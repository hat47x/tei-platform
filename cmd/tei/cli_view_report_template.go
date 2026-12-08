package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/reportmedia"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// templateAssetsFromIndex turns the workspace's Source Index into the layout
// assets a report may declare.
//
// A template is a managed Source like any other: it has a path and the
// fingerprint of its bytes. The index is what already knows both, so no second
// reading of the filesystem is needed and the fingerprint is the one the
// workspace's own revision used.
//
// The name of an asset is its file name without its extension. A file called
// `a4-v1.json` is therefore the template `a4-v1`. That keeps the declaration
// in a Pattern short and readable, and it means two files with the same base
// name are two assets: the resolver sorts them, and the first is chosen, so a
// workspace that declares one name for two files is ambiguous rather than
// silently one of them.
func templateAssetsFromIndex(index sourceindex.Index) []reportmedia.TemplateAsset {
	assets := make([]reportmedia.TemplateAsset, 0, len(index.Artifacts))
	for _, artifact := range index.Artifacts {
		base := filepath.Base(artifact.Path)
		name := strings.TrimSuffix(base, filepath.Ext(base))
		if name == "" || name == "." {
			continue
		}
		assets = append(assets, reportmedia.TemplateAsset{
			Name:        name,
			Path:        artifact.Path,
			Fingerprint: artifact.Fingerprint,
			Format:      artifact.Format,
		})
	}
	return assets
}

// resolveTemplate resolves the template a Pattern declared against the
// workspace's own assets.
//
// A Pattern that declares no template resolves to no asset and no refusal: it
// uses the default layout. A Pattern that declares one which the workspace does
// not carry is reported as missing, and the document says so rather than
// quietly using another layout.
func resolveTemplate(root string, loaded workspace.Result, declared string) (reportmedia.TemplateAsset, error) {
	if strings.TrimSpace(declared) == "" {
		return reportmedia.TemplateAsset{}, nil
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		// The index could not be built. That is not the template's fault, and
		// refusing here would hide a workspace problem behind a template
		// problem, so the caller is told the difference.
		return reportmedia.TemplateAsset{}, fmt.Errorf("cannot read the workspace assets to resolve the template %q: %w", declared, err)
	}
	resolver := reportmedia.NewTemplateResolver(templateAssetsFromIndex(index))
	return resolver.Resolve(declared)
}

// applyDeclaredTemplate resolves the template the Pattern declared and records
// it in the document.
//
// The declaration travels with the Pattern, so the document already names it.
// What the document does not yet know is which asset that name points at, and
// that is what this adds: the path and the fingerprint of the bytes the report
// was rendered from.
func applyDeclaredTemplate(root string, loaded workspace.Result, document reportmedia.Document) (reportmedia.Document, error) {
	declared := document.Source.PrintTemplate
	if strings.TrimSpace(declared) == "" {
		return document, nil
	}
	asset, err := resolveTemplate(root, loaded, declared)
	if err != nil {
		return document, err
	}
	return reportmedia.ApplyTemplate(document, asset), nil
}

// templateAssetOfFile reads one template file the caller named and returns its
// identity.
//
// This is the path for a template that lives outside the workspace's managed
// sources — an asset a caller keeps beside its own documents. Its bytes are
// fingerprinted here, so the report records the asset it actually used rather
// than the name it was called by.
func templateAssetOfFile(name, path string) (reportmedia.TemplateAsset, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return reportmedia.TemplateAsset{}, err
	}
	format := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	return reportmedia.TemplateAsset{
		Name:        name,
		Path:        path,
		Fingerprint: sourceindex.Fingerprint(content),
		Format:      format,
	}, nil
}
