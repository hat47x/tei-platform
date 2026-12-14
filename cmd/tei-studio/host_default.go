//go:build !studio_generated

package main

import (
	"context"
	"tei/internal/inspectoradapter"
	"tei/internal/operations"
	"tei/internal/studiohost"
)

// The normal Studio Host uses the same explicitly compiled reference
// Inspector Provider/Contract as the CLI. Workspace roots remain entirely
// host-owned and must pass studiohost's startup allowlist/identity checks.
// This is a static local Composition, not dynamic Plugin deployment.
func newStudioHost(paths []string) (*studiohost.ReadOnly, error) {
	return newStudioHostWithWriteService(context.Background(), paths, "", "")
}

// newStudioHostWithWriteService is newStudioHost plus an opt-in write
// composition. A non-empty writeDSN composes the derived-write execution service
// described in write_composition.go; an empty one leaves every Studio entrance a
// read projection and makes a write answer EXECUTION_UNSERVICEABLE.
func newStudioHostWithWriteService(ctx context.Context, paths []string, writeDSN, writeReceipts string) (*studiohost.ReadOnly, error) {
	inspector, err := inspectoradapter.NewLocalInspectorHost()
	if err != nil {
		return nil, err
	}
	host, err := newStudioHostWithInspector(paths, inspector)
	if err != nil {
		return nil, err
	}
	service, closer, err := composeWriteService(ctx, writeDSN, writeReceipts, paths)
	if err != nil {
		return nil, err
	}
	if service == nil {
		return host, nil
	}
	// The closer is not called here: the host outlives this function and the
	// pool must stay open for the process lifetime.
	_ = closer
	host.Execution = service
	return host, nil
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
				Catalog:    localCatalogService{root: trustedRoot},
				Validation: localValidationService{root: trustedRoot},
				Inspection: selected,
			}, nil
		}, studioXeadObserver{})
}

type localCatalogService struct{ root string }

func (s localCatalogService) Catalog(namespace string) (operations.ModelCatalog, error) {
	return operations.CatalogWorkspace(s.root, namespace)
}

type localValidationService struct{ root string }

func (s localValidationService) Validate() (operations.WorkspaceValidation, error) {
	return operations.ValidateWorkspace(s.root)
}

var _ studiohost.CatalogService = localCatalogService{}
var _ studiohost.ValidationService = localValidationService{}
