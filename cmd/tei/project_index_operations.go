package main

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/projectindex"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// projectIndexOperations is the Operation Surface projected onto the subjects a
// feature declares.
//
// This uses the Workspace-aware derivation behind `tei operations`. Data
// targets use the Workspace's canonical IDs, not three-element model-local IDs.
// Injected standard functions target their component and appear only in the
// forward Application view, not the reverse Data view.
//
// Two directions are answered together, because "what do I have to look at"
// differs between them: Targeting lists the operations that read or write the
// unit's Data, and FromApplication lists the operations of an Application the
// unit declares. Neither is implementation, execution or autonomy evidence.
type projectIndexOperations struct {
	// Applications are the Applications the surface was derived for.
	Applications []string `json:"applications"`
	// Targeting is the reverse direction: operations whose target is a Data
	// subject this unit (or a unit below it) declares.
	Targeting []projectIndexOperation `json:"targeting,omitempty"`
	// FromApplication is the forward direction: operations of an Application
	// subject this unit (or a unit below it) declares.
	FromApplication []projectIndexOperation `json:"fromApplication,omitempty"`
	// AuthorityLimits are the surface's own limits, carried so a consumer that
	// reads only the lists cannot take the operations as execution evidence.
	AuthorityLimits []string `json:"authorityLimits"`
	// NotCovered names what this crossing does not judge.
	NotCovered []string `json:"notCovered"`
}

// projectIndexOperation is one derived operation with the side the unit is on.
type projectIndexOperation struct {
	Application string `json:"application"`
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Target      string `json:"target"`
	Origin      string `json:"origin,omitempty"`
	Binding     string `json:"binding,omitempty"`
	// Scope is "unit" when the unit itself declares the Data or Application the
	// operation names and "subtree" when a unit below it does.
	Scope string `json:"scope,omitempty"`
}

// projectIndexOperationsFor derives the surface once per Application and keeps
// the operations the feature is on either side of. A Workspace that declares no
// Application returns an empty projection rather than an invented one.
func projectIndexOperationsFor(loaded workspace.Result, declared map[sourceindex.Subject]string) (projectIndexOperations, error) {
	out := projectIndexOperations{
		NotCovered: []string{"runtime-use", "whether-the-operation-is-implemented", "owner-acceptance"},
	}
	applications := make([]string, 0, len(loaded.World.Applications))
	for _, application := range loaded.World.Applications {
		applications = append(applications, string(application.ID))
	}
	sort.Strings(applications)
	out.Applications = applications
	if len(applications) == 0 {
		out.AuthorityLimits = operations.DeriveOperationSurface(loaded.World, "").AuthorityLimits
		return out, nil
	}
	components, bindings, err := workspace.ReadStandardDeclarations(loaded)
	if err != nil {
		return projectIndexOperations{}, fmt.Errorf("read standard component declarations: %w", err)
	}
	for _, application := range applications {
		surface := operations.DeriveOperationSurfaceWithStandardComponents(
			loaded.World, application, components, bindings)
		if out.AuthorityLimits == nil {
			// The limits are the surface rule's, not a per-application fact.
			out.AuthorityLimits = surface.AuthorityLimits
		}
		for _, op := range surface.Operations {
			entry := projectIndexOperation{
				Application: application,
				ID:          op.ID,
				Kind:        op.Kind,
				Target:      op.Target,
				Origin:      op.Origin,
				Binding:     op.Binding,
			}
			// Standard functions target their component, not a Data subject.
			if scope, ok := declared[sourceindex.Subject{Kind: "semantic-data", ID: op.Target}]; ok && op.Origin != operations.OriginStandardComponent {
				entry.Scope = scope
				out.Targeting = append(out.Targeting, entry)
			}
			if scope, ok := declared[sourceindex.Subject{Kind: "application", ID: application}]; ok {
				entry.Scope = scope
				out.FromApplication = append(out.FromApplication, entry)
			}
		}
	}
	sortOperations(out.Targeting)
	sortOperations(out.FromApplication)
	return out, nil
}

// declaredSubjectsByScope classifies definitions by typed subject, so a
// declaration of another kind with the same ID cannot shadow a match.
func declaredSubjectsByScope(index projectindex.Index, sources sourceindex.Index, feature projectindex.Feature) map[sourceindex.Subject]string {
	owner := map[string]core.CanonicalID{}
	for _, candidate := range index.Features {
		for _, file := range candidate.Files {
			owner[file] = candidate.ID
		}
	}
	below := descendantsOf(index, feature.ID)
	declared := map[sourceindex.Subject]string{}
	for _, reference := range sources.References {
		if reference.Role != sourceindex.RoleDefinition {
			continue
		}
		by := owner[reference.ArtifactPath]
		scope := ""
		switch {
		case by == feature.ID:
			scope = "unit"
		case below[by]:
			scope = "subtree"
		default:
			continue
		}
		// A unit and a descendant that both declare the same subject: the
		// nearer declaration wins, so the answer stays one entry.
		if declared[reference.Subject] == "unit" {
			continue
		}
		declared[reference.Subject] = scope
	}
	return declared
}

// descendantsOf returns the units below the given one, following the parent the
// map already decided (declared or directory).
func descendantsOf(index projectindex.Index, root core.CanonicalID) map[core.CanonicalID]bool {
	parents := map[core.CanonicalID]*core.CanonicalID{}
	for _, feature := range index.Features {
		parents[feature.ID] = feature.Parent
	}
	below := map[core.CanonicalID]bool{}
	for _, feature := range index.Features {
		if feature.ID == root {
			continue
		}
		seen := map[core.CanonicalID]bool{}
		for current := feature.ID; ; {
			if seen[current] {
				break
			}
			seen[current] = true
			parent, ok := parents[current]
			if !ok || parent == nil {
				break
			}
			if *parent == root {
				below[feature.ID] = true
				break
			}
			current = *parent
		}
	}
	return below
}

func sortOperations(list []projectIndexOperation) {
	sort.Slice(list, func(i, j int) bool {
		if list[i].Target != list[j].Target {
			return list[i].Target < list[j].Target
		}
		if list[i].Application != list[j].Application {
			return list[i].Application < list[j].Application
		}
		if list[i].Kind != list[j].Kind {
			return list[i].Kind < list[j].Kind
		}
		return list[i].ID < list[j].ID
	})
}

// writeOperationsText prints both directions. An empty list says what it is: the
// surface does not name the unit's declared meaning, which is not proof that
// nothing uses it.
func writeOperationsText(out io.Writer, operationsProjection projectIndexOperations) {
	var b strings.Builder
	fmt.Fprintf(&b, "\nCRUDと操作（Operation Surface から導出）:\n")
	if len(operationsProjection.Applications) == 0 {
		fmt.Fprintf(&b, "  なし（この Workspace は Application を宣言していないので、操作の面は空である）\n")
		io.WriteString(out, b.String())
		return
	}
	fmt.Fprintf(&b, "  対象の Application: %s\n", strings.Join(operationsProjection.Applications, "・"))
	fmt.Fprintf(&b, "  この単位（またはその下位）が宣言する Data を対象にする操作（逆方向）:\n")
	writeOperationLines(&b, operationsProjection.Targeting)
	fmt.Fprintf(&b, "  この単位（またはその下位）が宣言する Application の操作（順方向）:\n")
	writeOperationLines(&b, operationsProjection.FromApplication)
	fmt.Fprintf(&b, "  限界: この投影は Operation Surface の導出であり、実装・実行・自律・Owner受理の証明ではない\n")
	io.WriteString(out, b.String())
}

const shownOperations = 10

func writeOperationLines(b *strings.Builder, list []projectIndexOperation) {
	if len(list) == 0 {
		fmt.Fprintf(b, "    なし（この面の導出が対象を名指していない。使用が無いことの証明ではない）\n")
		return
	}
	for i, op := range list {
		if i == shownOperations {
			fmt.Fprintf(b, "    …他 %d 件\n", len(list)-shownOperations)
			break
		}
		scope := ""
		if op.Scope == "subtree" {
			scope = "（下位）"
		}
		extra := ""
		if op.Binding != "" {
			extra = "、束縛: " + op.Binding
		}
		fmt.Fprintf(b, "    %s %s ← %s%s（由来: %s%s）\n", op.Kind, op.Target, op.Application, scope, op.Origin, extra)
	}
}
