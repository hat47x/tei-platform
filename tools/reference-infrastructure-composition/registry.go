package main

import (
	"sort"
)

// genFile is one file a generator emits, before a record is written.
type genFile struct {
	Path    string
	Content []byte
}

// Generator is one optional generation unit. The group is a registry, not a
// fallback chain: a caller names the target and the generator, and the tool
// either finds exactly that unit or refuses. There is no "best generator" and
// no implicit substitution.
type Generator struct {
	ID             string
	Target         string
	Format         string // the artifact family, e.g. cloudformation | terraform | cdk | onprem-manifest
	Emit           func(plan Plan, tv TargetVerdict) ([]genFile, error)
	NotEstablished []string
}

// Generators returns the generator group in a fixed order. Each entry is an
// optional unit: a plan and a diagram work with none of them.
func Generators() []Generator {
	return []Generator{
		{
			ID:     "cloudformation",
			Target: "aws",
			Format: "cloudformation-json",
			Emit:   generateCloudFormation,
			NotEstablished: []string{
				"template-is-not-validated-by-aws-cloudformation-validate-template",
				"cross-resource-references-and-iam-are-not-derived",
				"security-and-network-policy-are-not-derived",
				"stack-is-not-deployed",
			},
		},
		{
			ID:     "cdk",
			Target: "aws",
			Format: "cdk-typescript",
			Emit:   generateCDK,
			NotEstablished: []string{
				"app-is-not-synthesized",
				"constructs-are-not-wired",
				"security-and-network-policy-are-not-derived",
			},
		},
		{
			ID:     "terraform",
			Target: "aws",
			Format: "terraform-hcl",
			Emit:   generateTerraform,
			NotEstablished: []string{
				"required-attributes-are-listed-not-derived-as-variables",
				"cross-resource-references-are-not-derived",
				"state-backend-and-plan-are-not-verified",
			},
		},
		{
			ID:     "terraform",
			Target: "gcp",
			Format: "terraform-hcl",
			Emit:   generateTerraform,
			NotEstablished: []string{
				"required-attributes-are-listed-not-derived-as-variables",
				"cross-resource-references-are-not-derived",
				"state-backend-and-plan-are-not-verified",
			},
		},
		{
			ID:     "onprem-manifest",
			Target: "onprem",
			Format: "onprem-manifest-yaml",
			Emit:   generateOnPremManifest,
			NotEstablished: []string{
				"manifest-is-not-an-applied-deployment",
				"host-assignment-is-not-derived",
				"unit-contents-are-not-derived",
				"secrets-and-backup-are-not-derived",
			},
		},
		{
			ID:     "pulumi",
			Target: "aws",
			Format: "pulumi-typescript",
			Emit:   generatePulumi,
			NotEstablished: []string{
				"program-is-not-previewed",
				"resources-are-not-declared",
				"stack-and-credentials-are-not-derived",
				"security-and-network-policy-are-not-derived",
			},
		},
	}
}

// GeneratorGroupSupport lists the target x generator pairs this group offers.
// A pair that is missing is "not applicable", not an error to paper over.
func GeneratorGroupSupport() [][2]string {
	out := make([][2]string, 0, len(Generators()))
	for _, g := range Generators() {
		out = append(out, [2]string{g.Target, g.ID})
	}
	return out
}

// FindGenerator returns exactly one generator for the named target and
// generator ID. A target the group does not serve, a generator the group does
// not carry, and a generator that does not serve the target are three
// different refusals.
func FindGenerator(target, generator string) (Generator, error) {
	if _, ok := Profile(target); !ok {
		return Generator{}, refuse("TARGET_UNKNOWN", "target %q is not one of the built-in profiles", target)
	}
	var matched []Generator
	for _, g := range Generators() {
		if g.ID == generator && g.Target == target {
			matched = append(matched, g)
		}
	}
	if len(matched) > 1 {
		return Generator{}, refuse("GENERATOR_AMBIGUOUS", "generator %q for target %q is declared more than once", generator, target)
	}
	if len(matched) == 1 {
		return matched[0], nil
	}
	for _, g := range Generators() {
		if g.ID == generator {
			return Generator{}, refuse("GENERATOR_TARGET_NOT_APPLICABLE",
				"generator %q is declared for target %q, not for %q", generator, g.Target, target)
		}
	}
	return Generator{}, refuse("GENERATOR_UNKNOWN", "generator %q is not in the group", generator)
}

// Importer is one optional import unit. It reads a local saved file and
// returns an observation; it never writes the source and never promotes the
// observation to a plan or to accepted meaning.
type Importer struct {
	ID     string
	Format string // cloudformation | terraform | onprem-inventory
	Read   func(raw []byte) (Observation, error)
}

// Importers returns the import units in a fixed order.
func Importers() []Importer {
	return []Importer{
		{ID: "cloudformation", Format: "cloudformation", Read: importCloudFormation},
		{ID: "terraform", Format: "terraform", Read: importTerraform},
		{ID: "terraform-state", Format: "terraform-state", Read: importTerraformState},
		{ID: "terraform-plan", Format: "terraform-plan", Read: importTerraformPlan},
		{ID: "onprem-inventory", Format: "onprem-inventory", Read: importOnPremInventory},
		{ID: "kubernetes-manifests", Format: "kubernetes-manifests", Read: importKubernetesManifests},
		{ID: "docker-compose", Format: "docker-compose", Read: importDockerCompose},
	}
}

// FindImporter returns the named importer.
func FindImporter(id string) (Importer, error) {
	for _, im := range Importers() {
		if im.ID == id {
			return im, nil
		}
	}
	return Importer{}, refuse("IMPORTER_UNKNOWN", "importer %q is not in the group", id)
}

// GroupDescription is the machine-readable description of the optional group.
type GroupDescription struct {
	Schema          string                 `json:"schema"`
	Targets         []TargetProfile        `json:"targets"`
	Generators      []GeneratorDescription `json:"generators"`
	Importers       []ImporterDescription  `json:"importers"`
	DiagramFormats  []string               `json:"diagramFormats"`
	AuthorityLimits []string               `json:"authorityLimits"`
}

// GeneratorDescription is the declared surface of one optional generator.
type GeneratorDescription struct {
	ID             string   `json:"id"`
	Target         string   `json:"target"`
	Format         string   `json:"format"`
	NotEstablished []string `json:"notEstablished"`
}

// ImporterDescription is the declared surface of one optional importer.
type ImporterDescription struct {
	ID     string `json:"id"`
	Format string `json:"format"`
}

// DescribeGroup returns the group's declared surface. It is the "list" a
// caller reads before selecting a unit, and it is generated from the same
// registry the selection uses, so a description cannot drift from what runs.
func DescribeGroup() GroupDescription {
	group := GroupDescription{
		Schema:          "tei.infrastructure.plugin-group/v0",
		DiagramFormats:  DiagramFormats(),
		AuthorityLimits: AuthorityLimits,
	}
	for _, p := range Profiles() {
		group.Targets = append(group.Targets, p)
	}
	for _, g := range Generators() {
		group.Generators = append(group.Generators, GeneratorDescription{
			ID: g.ID, Target: g.Target, Format: g.Format, NotEstablished: g.NotEstablished,
		})
	}
	for _, im := range Importers() {
		group.Importers = append(group.Importers, ImporterDescription{ID: im.ID, Format: im.Format})
	}
	sort.SliceStable(group.Targets, func(i, j int) bool { return group.Targets[i].ID < group.Targets[j].ID })
	return group
}
