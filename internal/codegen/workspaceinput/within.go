// Package workspaceinput binds resolved generation inputs to one Workspace Load.
package workspaceinput

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/token"
	"slices"
	"strings"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/record"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// WithinInput holds the selected rule and its exact observed generation input.
// A matching input identifies the Workspace revision and lowering settings.
type WithinInput struct {
	input       goemit.Input
	source      sourceindex.Reference
	sourceBytes []byte
	recordBytes []byte
	fingerprint string
}

// PrepareWithin resolves one within rule from the same Workspace Load used to
// obtain its Source Index. Imported Workspaces are refused by the same-load
// snapshot API. The Workspace manifest is bound separately from the index.
func PrepareWithin(root string, loaded workspace.Result, id core.CanonicalID, packageName string) (WithinInput, error) {
	bound := WithinInput{}
	identity := loaded.Identity()
	if identity.Manifest.SHA256 == "" || !token.IsIdentifier(packageName) || packageName == "_" || id == "" {
		return bound, fmt.Errorf("within generation requires a loaded Workspace manifest, rule ID and target Go package")
	}
	var rule semantic.Validation
	types := map[core.CanonicalID]core.CanonicalID{}
	for _, namespace := range loaded.World.Semantics {
		for _, candidate := range namespace.Validations {
			if candidate.ID != id {
				continue
			}
			if rule.ID != "" {
				return bound, fmt.Errorf("validation %s is declared more than once", id)
			}
			rule = candidate
		}
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				if _, exists := types[attribute.ID]; exists {
					return bound, fmt.Errorf("attribute %s is declared more than once", attribute.ID)
				}
				types[attribute.ID] = attribute.TypeRef
			}
		}
	}
	if rule.Kind != semantic.ValidationOperator || rule.Operator == "" {
		return bound, fmt.Errorf("validation %s is not a selected operator rule", id)
	}
	var operator semantic.Operator
	for _, namespace := range loaded.World.Semantics {
		for _, candidate := range namespace.Operators {
			if candidate.ID != rule.Operator {
				continue
			}
			if operator.ID != "" {
				return bound, fmt.Errorf("operator %s is declared more than once", rule.Operator)
			}
			operator = candidate
		}
	}
	var implementation string
	for _, candidate := range loaded.OperatorImplementations {
		if candidate.Operator == string(rule.Operator) {
			if implementation != "" {
				return bound, fmt.Errorf("operator %s has multiple implementation selections", rule.Operator)
			}
			implementation = candidate.Implementation
		}
	}
	if operator.ID == "" || implementation != "tei.number.within" {
		return bound, fmt.Errorf("validation %s requires a declared operator with the selected built-in tei.number.within", id)
	}
	var high core.CanonicalID
	for _, assignment := range rule.Inputs {
		if assignment.Name == "high" {
			if high != "" {
				return bound, fmt.Errorf("validation %s assigns high more than once", id)
			}
			high = core.CanonicalID(assignment.Value)
		}
	}
	if types[rule.Attribute] != "std.decimal" || types[high] != "std.decimal" {
		return bound, fmt.Errorf("validation %s requires resolved std.decimal value and high attributes", id)
	}

	index, err := workspace.BuildSourceIndexFromLoad(root, loaded)
	if err != nil {
		return bound, err
	}
	for _, ref := range index.ReferencesFor(sourceindex.Subject{Kind: "semantic-validation", ID: string(id)}) {
		if ref.Role != sourceindex.RoleDefinition {
			continue
		}
		if bound.source.ArtifactPath != "" {
			return WithinInput{}, fmt.Errorf("validation %s has multiple Source definitions", id)
		}
		bound.source = ref
	}
	if bound.source.ArtifactPath == "" {
		return WithinInput{}, fmt.Errorf("validation %s has no indexed Source definition", id)
	}
	for _, artifact := range index.Artifacts {
		if artifact.Path == bound.source.ArtifactPath {
			bound.sourceBytes, err = workspace.ReadParsedLoadedArtifact(loaded, artifact)
			if err != nil {
				return WithinInput{}, err
			}
			break
		}
	}
	if bound.sourceBytes == nil {
		return WithinInput{}, fmt.Errorf("validation %s has no indexed Source artifact", id)
	}
	rule.Inputs = slices.Clone(rule.Inputs)
	operator.Inputs = slices.Clone(operator.Inputs)
	bound.input = goemit.Input{PackageName: packageName, Rules: []goemit.Rule{{
		Validation: rule, AttributeType: types[rule.Attribute],
		Within: &goemit.WithinBinding{Operator: operator, Implementation: implementation,
			HighAttribute: high, HighAttributeType: types[high]},
	}}}
	inputBytes, err := json.Marshal(struct {
		Workspace      workspace.WorkspaceIdentity
		SourceRevision string
		Source         sourceindex.Reference
		GoInput        goemit.Input
	}{
		Workspace: identity, SourceRevision: sourceindex.ModelRevision(index),
		Source: bound.source, GoInput: bound.input,
	})
	if err != nil {
		return WithinInput{}, fmt.Errorf("encode resolved within input: %w", err)
	}
	bound.recordBytes = inputBytes
	bound.fingerprint = strings.TrimPrefix(sourceindex.Fingerprint(bound.recordBytes), "sha256:")
	return bound, nil
}

// Source returns the original indexed definition and an independent copy of
// its Load-time bytes for a caller to stage beside the generated Go.
func (i WithinInput) Source() (sourceindex.Reference, []byte) {
	return i.source, bytes.Clone(i.sourceBytes)
}

// Record returns the exact bytes whose SHA-256 is named in the manifest.
func (i WithinInput) Record() []byte { return bytes.Clone(i.recordBytes) }

// Generate emits the selected Go package with its input digest in the manifest.
func (i WithinInput) Generate() (goemit.Output, record.Manifest, error) {
	if i.fingerprint == "" {
		return goemit.Output{}, record.Manifest{}, fmt.Errorf("within generation input is missing")
	}
	out := goemit.Emit(i.input)
	if err := out.Err(); err != nil {
		return out, record.Manifest{}, err
	}
	manifest := out.Manifest(goemit.Writer)
	manifest.Input = i.fingerprint
	return out, manifest, manifest.Validate()
}

// MatchManifestInput checks input compatibility. Callers still verify the emitted
// files and built binary against their evidence before using an artifact.
func (i WithinInput) MatchManifestInput(manifest record.Manifest) error {
	if err := manifest.Validate(); err != nil {
		return err
	}
	if i.fingerprint == "" || manifest.Input != i.fingerprint {
		return fmt.Errorf("within manifest does not match the resolved Workspace input")
	}
	return nil
}
