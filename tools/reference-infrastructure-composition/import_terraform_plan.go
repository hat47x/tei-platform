package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
)

// terraformPlan is the part of a `terraform show -json` plan document this
// importer reads: the planned values tree (same shape as a state's values tree)
// and the resource changes with their planned action names.
type terraformPlan struct {
	FormatVersion    string `json:"format_version"`
	TerraformVersion string `json:"terraform_version"`
	PlannedValues    struct {
		RootModule *terraformStateModule `json:"root_module"`
	} `json:"planned_values"`
	ResourceChanges []terraformPlanChange `json:"resource_changes"`
}

// terraformPlanChange is one planned resource change.
type terraformPlanChange struct {
	Address string `json:"address"`
	Mode    string `json:"mode"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Change  struct {
		Actions []string `json:"actions"`
	} `json:"change"`
}

// importTerraformPlan reads a saved plan document. The planned values are read
// as assets by the same rules as a state; the resource changes are named but
// not treated as assets, because a planned action is an intent that has not
// happened. Neither the plan nor the file is changed.
func importTerraformPlan(raw []byte) (Observation, error) {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var plan terraformPlan
	if err := json.Unmarshal(raw, &plan); err != nil {
		return Observation{}, refuse("IMPORT_PLAN_UNREADABLE", "decode the Terraform plan JSON: %v", err)
	}
	if plan.PlannedValues.RootModule == nil {
		return Observation{}, refuse("IMPORT_PLAN_UNREADABLE", "the Terraform plan has no planned_values.root_module")
	}
	observation := Observation{
		Schema:          ObservationSchema,
		Format:          "terraform-plan",
		AuthorityLimits: AuthorityLimits,
	}
	if plan.FormatVersion == "" {
		observation.Unresolved = append(observation.Unresolved, Unresolved{
			Code:    "IMPORT_PLAN_FORMAT_VERSION_ABSENT",
			Subject: "plan",
			Reason:  "the plan does not declare format_version",
		})
	} else if plan.FormatVersion != "1.0" {
		observation.Unresolved = append(observation.Unresolved, Unresolved{
			Code:    "IMPORT_PLAN_FORMAT_VERSION_UNKNOWN",
			Subject: "plan",
			Reason:  "format_version " + plan.FormatVersion + " is not the 1.0 shape this importer reads",
		})
	}
	walkTerraformStateModule(plan.PlannedValues.RootModule, &observation)
	changes := make([]terraformPlanChange, 0, len(plan.ResourceChanges))
	changes = append(changes, plan.ResourceChanges...)
	sort.SliceStable(changes, func(i, j int) bool { return changes[i].Address < changes[j].Address })
	for _, change := range changes {
		action := "unknown"
		if len(change.Change.Actions) > 0 {
			action = change.Change.Actions[0]
			for i := 1; i < len(change.Change.Actions); i++ {
				action += "," + change.Change.Actions[i]
			}
		}
		code := "IMPORT_PLAN_ACTION_NOT_COMPARED"
		reason := "planned actions are an intent that has not happened, not an observed asset"
		if action == "no-op" || action == "read" {
			code = "IMPORT_PLAN_NO_CHANGE"
			reason = "the plan records no change for this resource"
		}
		observation.Unresolved = append(observation.Unresolved, Unresolved{
			Code:    code,
			Subject: change.Address,
			Reason:  fmt.Sprintf("planned action %q: %s", action, reason),
		})
	}
	observation.Unresolved = append(observation.Unresolved, Unresolved{
		Code:    "IMPORT_PLAN_ATTRIBUTES_NOT_COMPARED",
		Subject: "plan",
		Reason:  "planned resource values, diffs, outputs, dependencies and provider metadata are not read",
	})
	sort.SliceStable(observation.Assets, func(i, j int) bool { return observation.Assets[i].ID < observation.Assets[j].ID })
	return observation, nil
}
