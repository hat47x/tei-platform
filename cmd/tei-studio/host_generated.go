//go:build studio_generated

package main

import (
	"context"
	"errors"
	"tei/internal/inspectoradapter"
	"tei/internal/studiohost"
	"tei/internal/studiohost/staticservices"
)

// Generated Catalog/Validation and the local selected Inspector share the
// same Host-resolved Workspace root. The Inspector is an explicitly compiled
// reference Provider, not yet a generated or independently attested Plugin.
var (
	_ studiohost.CatalogService    = (*staticservices.CatalogService)(nil)
	_ studiohost.ValidationService = (*staticservices.ValidateService)(nil)
	_ studiohost.InspectionService = (*inspectoradapter.Selected)(nil)
)

func newStudioHost(paths []string) (*studiohost.ReadOnly, error) {
	return newStudioHostWithWriteService(context.Background(), paths, "", "")
}

// newStudioHostWithWriteService is newStudioHost plus an opt-in write
// composition.
//
// The generated build does NOT compose a write service. Its Catalog and
// Validation come from the generated staticservices package, and the write path
// needs a database pool plus a standardadapter, neither of which this variant
// imports. Accepting the flag and refusing to honour it would be worse than
// refusing the configuration, so a non-empty DSN is rejected with the reason.
func newStudioHostWithWriteService(_ context.Context, paths []string, writeDSN, writeReceipts string) (*studiohost.ReadOnly, error) {
	if writeDSN != "" || writeReceipts != "" {
		return nil, errors.New("the studio_generated build does not compose a write service; rebuild without the studio_generated tag to use -write-dsn or -write-receipts")
	}
	inspector, err := inspectoradapter.NewLocalInspectorHost()
	if err != nil {
		return nil, err
	}
	return newStudioHostWithInspector(paths, inspector)
}

// newStudioHostWithInspector serves the Inspector the composing Host already
// selected. The renderer still supplies workspace IDs only; it cannot name a
// Provider, and every root reaches the Inspector through the allowlist.
func newStudioHostWithInspector(paths []string, inspector *inspectoradapter.LocalInspectorHost) (*studiohost.ReadOnly, error) {
	return studiohost.NewReadOnlyWithFactoryAndObserver(paths,
		func(trustedRoot string) (studiohost.RootServices, error) {
			selected, err := inspector.Bind(trustedRoot)
			if err != nil {
				return studiohost.RootServices{}, err
			}
			return studiohost.RootServices{
				Catalog:    staticservices.NewCatalogService(trustedRoot),
				Validation: staticservices.NewValidateService(trustedRoot),
				Inspection: selected,
			}, nil
		}, studioXeadObserver{})
}
