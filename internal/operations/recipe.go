package operations

import (
	"sort"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// StandardRecipeSchemaVersion identifies the read-only standard-recipe
// composition status of one Application. It answers "which Data can this
// Application turn into functions today, and which single declaration would add
// the next one" — the question a designer asks before writing more Source.
const StandardRecipeSchemaVersion = "tei.operations.standard-recipes/v0"

const (
	standardRecipeRuleID      = "tei.operations.standard-recipes"
	standardRecipeRuleVersion = "v2"
)

// standardRecipeRulePolicy is covered by the rule fingerprint. Changing how a
// composition is read without changing this text or the version must fail
// review: the fingerprint is what lets a consumer tell that two reports were
// produced by the same rules.
const standardRecipeRulePolicy = `standard-recipes/v2
one composition per Data an Application reaches through a database alias and a persistence mapping
operations: the kinds the standard derivation produced for that Data, read from the
            same operation surface and never derived a second time
declarations: the declared Patterns that name the Data directly, the target of the
              relation they name, or the target of the capability effect they name;
              ordered by pattern kind and then by pattern ID
state: usable when list and read are both derived, partial when only some kinds are,
       blocked when none is
nextStep: the first derivation gap by operation kind rank, or none; a composition
          never receives invented advice
unreached: every declared Pattern that this projection could not place beside a Data,
           with the reason. A declaration that names no Data is reported here rather
           than disappearing from the report: the reasons are
           relation-unresolved, capability-without-effect, no-persistence and
           unsupported-kind. The reason is a reading of the declarations, never a
           verdict that the declaration is wrong
a declared Pattern is reported beside the derivation; this projection does not
decide whether a declaration replaces a derived operation`

// Unreached reasons. Each names why a declaration could not be placed beside a
// Data. None of them says the declaration is wrong: a missing persistence
// mapping or an effectless capability is a declaration state, not a defect the
// projection judges.
const (
	UnreachedRelationUnresolved = "relation-unresolved"
	UnreachedCapabilityNoEffect = "capability-without-effect"
	UnreachedNoPersistence      = "no-persistence"
	UnreachedUnsupportedKind    = "unsupported-kind"
	UnreachedMissingDeclaration = "missing-semantics"
)

// Composition states. They name how far the standard derivation already carries
// one Data of one Application. None of them grants execution authority.
const (
	CompositionUsable  = "usable"
	CompositionPartial = "partial"
	CompositionBlocked = "blocked"
)

// CompositionVia names the declared subject that placed a Pattern beside a Data.
const (
	CompositionViaData       = "data"
	CompositionViaRelation   = "relation"
	CompositionViaCapability = "capability"
)

// StandardRecipeReport is the whole standard-recipe composition status for the
// selected Applications of one Workspace.
type StandardRecipeReport struct {
	SchemaVersion    string            `json:"schemaVersion"`
	Effect           string            `json:"effect"`
	Application      string            `json:"application,omitempty"`
	WorldFingerprint string            `json:"worldFingerprint"`
	ModelRevision    string            `json:"modelRevision"`
	Rule             SurfaceRule       `json:"rule"`
	Compositions     []DataComposition `json:"compositions"`
	// Unreached lists every declaration the projection could not place beside a
	// Data. A declared Pattern that names nothing derivable used to disappear
	// from the report, so a designer reading it saw an empty composition and no
	// reason. Empty slices are encoded as [] so "none" is a stated answer.
	Unreached       []UnreachedDeclaration `json:"unreached"`
	Summary         RecipeSummary          `json:"summary"`
	AuthorityLimits []string               `json:"authorityLimits"`
}

// UnreachedDeclaration is one declared Pattern the projection could not place
// beside a Data, with the reason it could not.
type UnreachedDeclaration struct {
	Application string `json:"application"`
	Pattern     string `json:"pattern"`
	Kind        string `json:"kind"`
	// Subject is the Data, relation or capability the declaration named, when it
	// named one. It is empty for a declaration that names nothing at all.
	Subject string `json:"subject,omitempty"`
	Reason  string `json:"reason"`
	Detail  string `json:"detail"`
}

// DataComposition is one Data of one Application read as a standard function
// composition: what the derivation already carries, what is declared beside it,
// and the first gap that stops it from carrying more.
type DataComposition struct {
	Application string `json:"application"`
	Data        string `json:"data"`
	// Operations lists the derived operation kinds for this Data in kind order.
	// It is a view of the operation surface, not a second derivation.
	Operations []string `json:"operations"`
	// OperationIDs carries the derived operation IDs so a reader can go from a
	// composition to tei operation-contract without a second lookup.
	OperationIDs []string `json:"operationIds"`
	// Declarations lists the declared Patterns that name this Data. A
	// declaration is a design intent beside the derivation; it is not reported
	// as replacing a derived operation.
	Declarations []PatternDeclaration `json:"declarations"`
	// Gaps are the derivation gaps the operation surface reported for this Data,
	// unchanged. They are the vocabulary a reader uses to decide what to
	// declare next.
	Gaps  []SurfaceGap `json:"gaps"`
	State string       `json:"state"`
	// NextStep is the first gap by operation kind rank, or absent. It is never
	// invented when the derivation reported no gap.
	NextStep *SurfaceGap `json:"nextStep,omitempty"`
	Basis    string      `json:"basis"`
}

// PatternDeclaration is one declared Pattern reported beside a Data.
type PatternDeclaration struct {
	Pattern string `json:"pattern"`
	Kind    string `json:"kind"`
	Via     string `json:"via"`
	// Subject is the Data the declaration named, directly or through a relation
	// target or a capability effect target.
	Subject string `json:"subject"`
}

// RecipeSummary counts the compositions for a reader and for tests.
type RecipeSummary struct {
	Applications int `json:"applications"`
	Compositions int `json:"compositions"`
	Usable       int `json:"usable"`
	Partial      int `json:"partial"`
	Blocked      int `json:"blocked"`
	// Unreached counts declared Patterns the projection could not place beside a
	// Data. A report with compositions and no unreached declarations has said
	// that every declaration found a Data.
	Unreached int `json:"unreached"`
	// Undeclared counts Data with no declared Pattern beside them. They still
	// have derived operations; the count says the design has not named them.
	Undeclared    int `json:"undeclared"`
	Declared      int `json:"declared"`
	Operations    int `json:"operations"`
	Gaps          int `json:"gaps"`
	MaxOperations int `json:"maxOperationsPerData"`
}

// StandardRecipesWorkspace reads a Workspace root and derives its standard
// recipe composition status. It uses the existing loader, Source Index and
// fingerprint helpers, so the report is bound to the same normalized World as
// the operation surface. It performs no write and records no acceptance.
func StandardRecipesWorkspace(root, applicationFilter string) (StandardRecipeReport, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return StandardRecipeReport{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	idx, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		return StandardRecipeReport{}, &ValidationFailure{Stage: StageSourceIndex, Err: err}
	}
	worldFP, _, err := workspaceProjectionFingerprints(loaded.World, idx)
	if err != nil {
		return StandardRecipeReport{}, err
	}
	out := DeriveStandardRecipes(loaded.World, applicationFilter)
	out.WorldFingerprint = worldFP
	out.ModelRevision = sourceindex.ModelRevision(idx)
	return out, nil
}

// DeriveStandardRecipes reads the accepted World and reports, per Application
// and Data, how far the standard derivation carries it and what is declared
// beside it.
//
// The operations come from DeriveOperationSurface for the same Application: this
// function adds no second derivation of the same meaning.
func DeriveStandardRecipes(world ir.World, applicationFilter string) StandardRecipeReport {
	report := StandardRecipeReport{
		SchemaVersion: StandardRecipeSchemaVersion,
		Effect:        "read-only",
		Application:   applicationFilter,
		Rule: SurfaceRule{
			ID:          standardRecipeRuleID,
			Version:     standardRecipeRuleVersion,
			Fingerprint: sourceindex.Fingerprint([]byte(standardRecipeRulePolicy)),
		},
		Compositions: []DataComposition{},
		// An empty list is stated as [] so a reader never has to tell "no
		// unplaced declaration" from "the field was absent".
		Unreached: []UnreachedDeclaration{},
		AuthorityLimits: []string{
			"composition-status-is-a-derived-read-only-projection",
			"composition-status-is-not-execution-authority",
			"declared-pattern-is-reported-beside-the-derivation-not-instead-of-it",
			"a-missing-declaration-is-reported-and-never-invented",
			"next-step-names-one-derivation-gap-and-does-not-choose-an-implementation",
			"an-unreached-declaration-is-a-reading-of-the-declarations-not-a-verdict-that-it-is-wrong",
		},
	}

	placed, unreached := declarationIndex(world, applicationFilter)
	applications := append([]application.Application(nil), world.Applications...)
	sort.Slice(applications, func(i, j int) bool { return applications[i].ID < applications[j].ID })
	for _, app := range applications {
		if applicationFilter != "" && string(app.ID) != applicationFilter {
			continue
		}
		report.Compositions = append(report.Compositions,
			deriveDataCompositions(world, app, placed[string(app.ID)])...)
		report.Summary.Applications++
	}
	sortCompositions(report.Compositions)

	// A declaration that named a Data is reachable only when that Data became a
	// composition of the same application. When the Data has no persistence
	// mapping inside the application's aliases, the declaration would otherwise
	// never appear: report it as unreached with the reason.
	reachable := map[string]bool{}
	for _, composition := range report.Compositions {
		reachable[composition.Application+"\x00"+composition.Data] = true
	}
	for applicationID, byData := range placed {
		for data, list := range byData {
			for _, declaration := range list {
				if reachable[applicationID+"\x00"+string(data)] {
					continue
				}
				report.Unreached = append(report.Unreached, UnreachedDeclaration{
					Application: applicationID,
					Pattern:     declaration.Pattern,
					Kind:        declaration.Kind,
					Subject:     declaration.Subject,
					Reason:      UnreachedNoPersistence,
					Detail: "the data " + string(data) + " is named by this declaration but has no persistence mapping " +
						"reachable through the application's database aliases",
				})
			}
		}
	}
	report.Unreached = append(report.Unreached, unreached...)
	sortUnreached(report.Unreached)
	report.Summary = summarizeCompositions(report.Compositions, report.Summary.Applications)
	report.Summary.Unreached = len(report.Unreached)
	return report
}

// sortUnreached orders the unreached declarations by application, reason and
// pattern, so two runs over the same declarations answer in one order.
func sortUnreached(unreached []UnreachedDeclaration) {
	sort.Slice(unreached, func(i, j int) bool {
		if unreached[i].Application != unreached[j].Application {
			return unreached[i].Application < unreached[j].Application
		}
		if unreached[i].Reason != unreached[j].Reason {
			return unreached[i].Reason < unreached[j].Reason
		}
		if unreached[i].Pattern != unreached[j].Pattern {
			return unreached[i].Pattern < unreached[j].Pattern
		}
		return unreached[i].Subject < unreached[j].Subject
	})
}

// declarationIndex maps a Data to the declared Patterns that name it, and lists
// the declarations it could not place. A relation is read through to its target
// Data and a capability to the Data its effect names; the reading is recorded so
// a reader can see which subject decided the entry.
//
// A declaration that names no Data is not dropped: it is returned in unreached
// with the reason the reading stopped, so a designer who declared something and
// sees no function gets an answer instead of silence.
func declarationIndex(world ir.World, applicationFilter string) (map[string]map[core.CanonicalID][]PatternDeclaration, []UnreachedDeclaration) {
	relationTargets := map[core.CanonicalID]core.CanonicalID{}
	capabilityTargets := map[core.CanonicalID]core.CanonicalID{}
	declaredData := map[core.CanonicalID]bool{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			if data.ID != "" {
				declaredData[data.ID] = true
			}
			for _, relation := range data.Relations {
				if relation.Target == "" {
					continue
				}
				if _, exists := relationTargets[relation.ID]; !exists {
					relationTargets[relation.ID] = relation.Target
				}
			}
		}
		for _, capability := range namespace.Capabilities {
			if capability.Effect == nil || capability.Effect.Data == "" {
				continue
			}
			if _, exists := capabilityTargets[capability.ID]; !exists {
				capabilityTargets[capability.ID] = capability.Effect.Data
			}
		}
	}

	out := map[string]map[core.CanonicalID][]PatternDeclaration{}
	var unreached []UnreachedDeclaration
	add := func(applicationID string, data core.CanonicalID, declaration PatternDeclaration) {
		if data == "" {
			return
		}
		byData := out[applicationID]
		if byData == nil {
			byData = map[core.CanonicalID][]PatternDeclaration{}
			out[applicationID] = byData
		}
		byData[data] = append(byData[data], declaration)
	}
	applicationExists := map[core.CanonicalID]bool{}
	for _, app := range world.Applications {
		applicationExists[app.ID] = true
	}

	applications := append([]application.Application(nil), world.Applications...)
	sort.Slice(applications, func(i, j int) bool { return applications[i].ID < applications[j].ID })
	for _, app := range applications {
		if applicationFilter != "" && string(app.ID) != applicationFilter {
			continue
		}
		patterns := append([]application.Pattern(nil), app.Patterns...)
		sort.Slice(patterns, func(i, j int) bool { return patterns[i].ID < patterns[j].ID })
		for _, pattern := range patterns {
			declaration := PatternDeclaration{Pattern: string(pattern.ID), Kind: string(pattern.Kind)}
			// unplace records a declaration this projection cannot put beside a
			// Data, naming the subject it did name (if any) so a reader can
			// follow the reason back to the declaration.
			unplace := func(subject, reason, detail string) {
				unreached = append(unreached, UnreachedDeclaration{
					Application: string(app.ID),
					Pattern:     string(pattern.ID),
					Kind:        string(pattern.Kind),
					Subject:     subject,
					Reason:      reason,
					Detail:      detail,
				})
			}
			switch pattern.Kind {
			case application.PatternBrowse, application.PatternRecord:
				if pattern.Data == "" {
					unplace("", UnreachedMissingDeclaration,
						"a "+string(pattern.Kind)+" pattern names no data")
					continue
				}
				declaration.Via = CompositionViaData
				declaration.Subject = string(pattern.Data)
				if !applicationExists[app.ID] || !declaredData[pattern.Data] {
					unplace(string(pattern.Data), UnreachedMissingDeclaration,
						"the named data "+string(pattern.Data)+" is not declared in this Workspace")
					continue
				}
				add(string(app.ID), pattern.Data, declaration)
			case application.PatternReference, application.PatternHeaderDetail:
				if pattern.Relation == "" {
					unplace("", UnreachedMissingDeclaration,
						"a "+string(pattern.Kind)+" pattern names no relation")
					continue
				}
				target, ok := relationTargets[pattern.Relation]
				if !ok {
					unplace(string(pattern.Relation), UnreachedRelationUnresolved,
						"relation "+string(pattern.Relation)+" has no declared target in this Workspace")
					continue
				}
				declaration.Via = CompositionViaRelation
				declaration.Subject = string(target)
				add(string(app.ID), target, declaration)
			case application.PatternCommand:
				// A command whose capability declares no effect names no Data of
				// this derivation. It stays unnamed rather than being attached
				// to a Data by guess, and it is reported as unreached.
				if pattern.Capability == "" {
					unplace("", UnreachedMissingDeclaration,
						"a command pattern names no capability")
					continue
				}
				target, ok := capabilityTargets[pattern.Capability]
				if !ok {
					unplace(string(pattern.Capability), UnreachedCapabilityNoEffect,
						"capability "+string(pattern.Capability)+" declares no effect on a data, so no derived operation can stand beside it")
					continue
				}
				declaration.Via = CompositionViaCapability
				declaration.Subject = string(target)
				add(string(app.ID), target, declaration)
			default:
				unplace("", UnreachedUnsupportedKind,
					"this rule reads only browse, record, reference, command and header-detail")
			}
		}
	}
	for applicationID := range out {
		for data := range out[applicationID] {
			list := out[applicationID][data]
			sort.Slice(list, func(i, j int) bool {
				if list[i].Kind != list[j].Kind {
					return list[i].Kind < list[j].Kind
				}
				return list[i].Pattern < list[j].Pattern
			})
			out[applicationID][data] = list
		}
	}
	sortUnreached(unreached)
	return out, unreached
}

// deriveDataCompositions lists one composition per Data the Application can
// reach through an alias and a persistence mapping, in the same order the
// operation surface enumerates them.
func deriveDataCompositions(
	world ir.World,
	app application.Application,
	declarations map[core.CanonicalID][]PatternDeclaration,
) []DataComposition {
	surface := DeriveOperationSurface(world, string(app.ID))

	operationsByData := map[string][]Operation{}
	for _, operation := range surface.Operations {
		operationsByData[operation.Target] = append(operationsByData[operation.Target], operation)
	}
	gapsByData := map[string][]SurfaceGap{}
	for _, gap := range surface.Gaps {
		gapsByData[gap.Target] = append(gapsByData[gap.Target], gap)
	}

	seen := map[string]struct{}{}
	known := semanticDataIndex(world)
	var out []DataComposition
	aliases := append([]application.DatabaseRequirement(nil), app.Databases...)
	sort.Slice(aliases, func(i, j int) bool { return aliases[i].Alias < aliases[j].Alias })
	for _, alias := range aliases {
		mappings := persistenceForDatabase(world.Persistence, alias.TargetDatabase)
		for _, mapping := range mappings {
			data := mapping.SemanticData
			if _, exists := seen[string(data)]; exists {
				continue
			}
			seen[string(data)] = struct{}{}
			if _, ok := known[data]; !ok {
				// A mapping without semantic data is reported by workspace
				// validation; the composition does not duplicate that finding.
				continue
			}
			operations := append([]Operation(nil), operationsByData[string(data)]...)
			sort.Slice(operations, func(i, j int) bool {
				if operationKindRank(operations[i].Kind) != operationKindRank(operations[j].Kind) {
					return operationKindRank(operations[i].Kind) < operationKindRank(operations[j].Kind)
				}
				return operations[i].ID < operations[j].ID
			})
			composition := DataComposition{
				Application:  string(app.ID),
				Data:         string(data),
				Operations:   make([]string, 0, len(operations)),
				OperationIDs: make([]string, 0, len(operations)),
				Declarations: append([]PatternDeclaration{}, declarations[data]...),
				Gaps:         append([]SurfaceGap{}, gapsByData[string(data)]...),
				Basis:        "derived by the operation surface from alias " + string(alias.Alias) + " and mapping " + string(mapping.ID),
			}
			for _, operation := range operations {
				composition.Operations = append(composition.Operations, operation.Kind)
				composition.OperationIDs = append(composition.OperationIDs, operation.ID)
			}
			composition.State = compositionState(composition.Operations)
			composition.NextStep = firstGap(composition.Gaps)
			out = append(out, composition)
		}
	}
	return out
}

// compositionState names how far the derivation already carries a Data. A Data
// with a list but no read can be browsed but not opened one record at a time, so
// it is partial rather than usable.
func compositionState(kinds []string) string {
	has := map[string]bool{}
	for _, kind := range kinds {
		has[kind] = true
	}
	switch {
	case has["list"] && has["read"]:
		return CompositionUsable
	case len(kinds) > 0:
		return CompositionPartial
	default:
		return CompositionBlocked
	}
}

// firstGap returns the gap that stops the derivation from carrying one more
// operation, ordered by operation kind rank so the answer does not depend on map
// iteration or declaration order. A composition with no gap returns nil.
func firstGap(gaps []SurfaceGap) *SurfaceGap {
	if len(gaps) == 0 {
		return nil
	}
	sorted := append([]SurfaceGap(nil), gaps...)
	sort.Slice(sorted, func(i, j int) bool {
		if left, right := operationKindRank(sorted[i].Kind), operationKindRank(sorted[j].Kind); left != right {
			return left < right
		}
		if sorted[i].Kind != sorted[j].Kind {
			return sorted[i].Kind < sorted[j].Kind
		}
		if sorted[i].Reason != sorted[j].Reason {
			return sorted[i].Reason < sorted[j].Reason
		}
		return sorted[i].Detail < sorted[j].Detail
	})
	first := sorted[0]
	return &first
}

func sortCompositions(compositions []DataComposition) {
	sort.Slice(compositions, func(i, j int) bool {
		if compositions[i].Application != compositions[j].Application {
			return compositions[i].Application < compositions[j].Application
		}
		return compositions[i].Data < compositions[j].Data
	})
}

func summarizeCompositions(compositions []DataComposition, applications int) RecipeSummary {
	summary := RecipeSummary{Compositions: len(compositions), Applications: applications}
	for _, composition := range compositions {
		switch composition.State {
		case CompositionUsable:
			summary.Usable++
		case CompositionPartial:
			summary.Partial++
		case CompositionBlocked:
			summary.Blocked++
		}
		if len(composition.Declarations) > 0 {
			summary.Declared++
		} else {
			summary.Undeclared++
		}
		summary.Operations += len(composition.Operations)
		if len(composition.Operations) > summary.MaxOperations {
			summary.MaxOperations = len(composition.Operations)
		}
		summary.Gaps += len(composition.Gaps)
	}
	return summary
}
