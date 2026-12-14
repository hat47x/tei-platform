package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
)

// terraformState is the shape of `terraform show -json` output this importer
// reads. Only the values tree is read: the resource addresses and types under
// each module. Nothing else in the document is interpreted.
type terraformState struct {
	FormatVersion    string `json:"format_version"`
	TerraformVersion string `json:"terraform_version"`
	Values           struct {
		RootModule *terraformStateModule `json:"root_module"`
	} `json:"values"`
}

// terraformStateModule is one module in the state's values tree.
type terraformStateModule struct {
	Address      string                   `json:"address"`
	Resources    []terraformStateResource `json:"resources"`
	ChildModules []terraformStateModule   `json:"child_modules"`
}

// terraformStateResource is one resource entry in a state module.
type terraformStateResource struct {
	Address      string `json:"address"`
	Mode         string `json:"mode"`
	Type         string `json:"type"`
	Name         string `json:"name"`
	ProviderName string `json:"provider_name"`
}

// importTerraformState reads a saved `terraform show -json` document. It reads
// module addresses, resource addresses, modes and types only. Resource values,
// sensitive values, dependencies and outputs are not read, and the observation
// says so. The source file is never written.
func importTerraformState(raw []byte) (Observation, error) {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var state terraformState
	if err := json.Unmarshal(raw, &state); err != nil {
		return Observation{}, refuse("IMPORT_STATE_UNREADABLE", "decode the Terraform state JSON: %v", err)
	}
	if state.Values.RootModule == nil {
		return Observation{}, refuse("IMPORT_STATE_UNREADABLE", "the Terraform state has no values.root_module")
	}
	observation := Observation{
		Schema:          ObservationSchema,
		Format:          "terraform-state",
		AuthorityLimits: AuthorityLimits,
	}

	if state.FormatVersion == "" {
		observation.Unresolved = append(observation.Unresolved, Unresolved{
			Code:    "IMPORT_STATE_FORMAT_VERSION_ABSENT",
			Subject: "state",
			Reason:  "the state does not declare format_version",
		})
	} else if state.FormatVersion != "1.0" {
		observation.Unresolved = append(observation.Unresolved, Unresolved{
			Code:    "IMPORT_STATE_FORMAT_VERSION_UNKNOWN",
			Subject: "state",
			Reason:  "format_version " + state.FormatVersion + " is not the 1.0 shape this importer reads",
		})
	}

	walkTerraformStateModule(state.Values.RootModule, &observation)
	observation.Unresolved = append(observation.Unresolved, Unresolved{
		Code:    "IMPORT_STATE_ATTRIBUTES_NOT_COMPARED",
		Subject: "state",
		Reason:  "resource values, sensitive values, dependencies, outputs and provider metadata are not read",
	})
	sort.SliceStable(observation.Assets, func(i, j int) bool { return observation.Assets[i].ID < observation.Assets[j].ID })
	return observation, nil
}

// walkTerraformStateModule appends every resource under one module. Resources
// and child modules are sorted by address so the observation does not depend on
// the order a state writer happened to emit.
func walkTerraformStateModule(module *terraformStateModule, observation *Observation) {
	resources := module.Resources
	sorted := make([]terraformStateResource, 0, len(resources))
	sorted = append(sorted, resources...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Address < sorted[j].Address })
	for _, resource := range sorted {
		observation.AssetsForState(resource)
	}
	children := make([]terraformStateModule, 0, len(module.ChildModules))
	children = append(children, module.ChildModules...)
	sort.SliceStable(children, func(i, j int) bool { return children[i].Address < children[j].Address })
	for i := range children {
		walkTerraformStateModule(&children[i], observation)
	}
}

// AssetsForState records one state resource as an asset or as an unresolved
// entry. A data source is not a managed asset; an unknown mode is not one
// either. Both stay named rather than silently dropped.
func (o *Observation) AssetsForState(resource terraformStateResource) {
	switch resource.Mode {
	case "managed":
		category, mapped := terraformCategories[resource.Type]
		o.Assets = append(o.Assets, Asset{
			ID:       resource.Address,
			Type:     resource.Type,
			Category: category,
			Origin:   resource.Type,
		})
		if !mapped {
			o.Unresolved = append(o.Unresolved, Unresolved{
				Code:    "IMPORT_RESOURCE_TYPE_NOT_MAPPED",
				Subject: resource.Address,
				Reason:  fmt.Sprintf("resource type %s is not mapped", resource.Type),
			})
		}
	case "data":
		o.Unresolved = append(o.Unresolved, Unresolved{
			Code:    "IMPORT_STATE_DATA_SOURCE_NOT_ASSET",
			Subject: resource.Address,
			Reason:  "a data source is not a managed infrastructure asset",
		})
	default:
		o.Unresolved = append(o.Unresolved, Unresolved{
			Code:    "IMPORT_STATE_MODE_NOT_ASSET",
			Subject: resource.Address,
			Reason:  fmt.Sprintf("resource mode %q is not a managed infrastructure asset", resource.Mode),
		})
	}
}
