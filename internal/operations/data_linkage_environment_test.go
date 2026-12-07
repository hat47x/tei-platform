package operations

import (
	"strings"
	"testing"

	"tei/internal/environment"
	"tei/internal/ir"
)

// linkageWorldWithTwoEnvironments declares the same aliases in two environments.
// The reference workspace has exactly this shape, so the projection must say
// which one answered.
func linkageWorldWithTwoEnvironments() ir.World {
	world := linkageWorld()
	world.Environments = []environment.Environment{
		{
			ID: "development",
			Instances: []environment.DatabaseInstance{{
				ID:         "shop_core.dev",
				Definition: "shop_core",
				Provider:   environment.ProviderPostgres,
			}},
			Bindings: []environment.ApplicationDatabaseBinding{{
				Application: "shop_desk",
				Alias:       "sales",
				Instance:    "shop_core.dev",
			}},
		},
		{
			ID: "production",
			Instances: []environment.DatabaseInstance{{
				ID:         "shop_core.prod",
				Definition: "shop_core",
				Provider:   environment.ProviderPostgres,
			}},
			Bindings: []environment.ApplicationDatabaseBinding{{
				Application: "shop_desk",
				Alias:       "sales",
				Instance:    "shop_core.prod",
			}},
		},
	}
	return world
}

// linkageWorldWithDisagreeingEnvironments declares a different Provider for the
// same alias in each environment. The projection must not pick one by declaration
// order: which environment a caller means is a question only the caller can
// answer.
func linkageWorldWithDisagreeingEnvironments() ir.World {
	world := linkageWorld()
	world.Environments = []environment.Environment{
		{
			ID: "development",
			Instances: []environment.DatabaseInstance{{
				ID:         "shop_core.dev",
				Definition: "shop_core",
				Provider:   environment.ProviderPostgres,
			}},
			Bindings: []environment.ApplicationDatabaseBinding{{
				Application: "shop_desk",
				Alias:       "sales",
				Instance:    "shop_core.dev",
			}},
		},
		{
			ID: "production",
			Instances: []environment.DatabaseInstance{{
				ID:         "shop_core.prod",
				Definition: "shop_core",
				Provider:   environment.ProviderOracle,
			}},
			Bindings: []environment.ApplicationDatabaseBinding{{
				Application: "shop_desk",
				Alias:       "sales",
				Instance:    "shop_core.prod",
			}},
		},
	}
	return world
}

// TestDataLinkageNamesTheEnvironmentThatAnswered pins the provenance. A World may
// declare several environments, and two of them binding the same alias is normal,
// so a Provider without the environment that supplied it is not attributable.
func TestDataLinkageNamesTheEnvironmentThatAnswered(t *testing.T) {
	surface := DeriveDataLinkageSurface(linkageWorldWithTwoEnvironments(), "")
	var bound *DataLinkage
	for i := range surface.Links {
		if surface.Links[i].Alias == "sales" {
			bound = &surface.Links[i]
		}
	}
	if bound == nil {
		t.Fatalf("the bound alias was not linked: %+v", surface.Links)
	}
	if bound.Provider.Selected != string(environment.ProviderPostgres) {
		t.Fatalf("selected=%q", bound.Provider.Selected)
	}
	if bound.Provider.Environment != "development" {
		t.Fatalf("environment=%q, want the environment whose binding answered", bound.Provider.Environment)
	}
	if len(bound.Provider.Disagreement) != 0 {
		t.Fatalf("agreeing environments reported a disagreement: %+v", bound.Provider.Disagreement)
	}
}

// TestDataLinkageRefusesToPickBetweenDisagreeingEnvironments pins the harder
// case. When the environments select different Providers, there is no single
// answer, and reporting the first one would silently make declaration order the
// decision.
func TestDataLinkageRefusesToPickBetweenDisagreeingEnvironments(t *testing.T) {
	surface := DeriveDataLinkageSurface(linkageWorldWithDisagreeingEnvironments(), "")
	var bound *DataLinkage
	for i := range surface.Links {
		if surface.Links[i].Alias == "sales" {
			bound = &surface.Links[i]
		}
	}
	if bound == nil {
		t.Fatalf("the bound alias was not linked: %+v", surface.Links)
	}
	if bound.Provider.Selected != DataLinkageProviderNotDerived {
		t.Fatalf("selected=%q, want not-derived when the environments disagree", bound.Provider.Selected)
	}
	if bound.Provider.Environment != "" {
		t.Fatalf("environment=%q, want empty when no single environment answered", bound.Provider.Environment)
	}
	if len(bound.Provider.Disagreement) != 2 {
		t.Fatalf("disagreement=%+v, want both environments named", bound.Provider.Disagreement)
	}
	// Both environments and both Providers must be visible, so the reader can
	// see which declaration to change.
	joined := strings.Join(bound.Provider.Disagreement, ",")
	for _, want := range []string{"development:", "production:", "postgres", "oracle"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("disagreement=%q omits %q", joined, want)
		}
	}
	// The reason must say why no single Provider was chosen.
	if !strings.Contains(bound.Provider.Reason, "different Providers") {
		t.Fatalf("reason=%q does not state that the environments differ", bound.Provider.Reason)
	}
}

// TestFirstDataLinkageExampleNamesItsEnvironmentNotApplicable documents that the
// reference workspace's own answer is attributable.
func TestReferenceWorkspaceNamesTheEnvironmentThatAnswered(t *testing.T) {
	surface, err := DataLinkageWorkspace("../../reference/workspace", "order_entry")
	if err != nil {
		t.Fatalf("derive from the reference workspace: %v", err)
	}
	if len(surface.Links) == 0 {
		t.Skip("the reference workspace declares no linkage to check")
	}
	for _, link := range surface.Links {
		if link.Provider.Selected == DataLinkageProviderNotDerived {
			continue
		}
		if link.Provider.Environment == "" {
			t.Fatalf("%s derives %q but names no environment, so the answer is not attributable",
				link.Alias, link.Provider.Selected)
		}
	}
}
