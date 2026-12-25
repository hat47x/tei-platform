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
	standardRecipeRuleVersion = "v9"
)

// standardRecipeRulePolicy is covered by the rule fingerprint. Changing how a
// composition is read without changing this text or the version must fail
// review: the fingerprint is what lets a consumer tell that two reports were
// produced by the same rules.
const standardRecipeRulePolicy = `standard-recipes/v9
one composition per Data an Application reaches through a database alias and a persistence mapping
operations: the kinds the operation surface reports with origin derived or overridden for
            that Data, in kind order. A declared-only operation is NOT counted here: it is
            design intent, reported in declarations and gaps, and counting it would make a
            Data look carried by the standard derivation when only a declaration carries it.
            A Data whose identity key cannot address a row carries no row operation there
            (standard-crud/v6), so it is partial at most and nextStep names that key
replacements: the declaration that replaced a derived operation of this Data
              (origin=overridden), copied from the operation surface. The derived
              operation stays listed: a replacement does not remove it
conflicts: two declarations competing for one operation of this Data, copied from
           the operation surface; reported and never resolved here
declarations: the declared Patterns that name the Data directly, the target of the
              relation they name, or the target of the capability effect they name;
              ordered by pattern kind and then by pattern ID
state: usable when list and read are both carried (derived or overridden), partial when
       only some kinds are, blocked when none is
nextStep: the first derivation gap by operation kind rank, or none; a composition
          never receives invented advice
unreached: every declared Pattern that this projection could not place beside a Data,
           with the reason. A declaration that names no Data is reported here rather
           than disappearing from the report: the reasons are
           relation-unresolved, capability-without-effect, no-persistence and
           unsupported-kind. The reason is a reading of the declarations, never a
           verdict that the declaration is wrong
next: for each unreached declaration, the one declaration kind that would let it
      reach a Data, naming only elements the Workspace already declares: the data
      it named, the database that already claims that data's namespace, the
      capability it named, and the inputs/outputs that capability mentions. When
      no such declaration can be named the field is absent rather than guessed
proposals: the same declarations grouped by the declaration they name, so one
           missing declaration that several Applications need appears once with
           the entries it clears. Grouping compares kind, subject and where; it
           does not merge two declarations that name different places
           the proposals are ranked by coverage: the declaration that reaches the most
           unreached entries first, then the one reaching the most Applications, then
           kind/subject/where. The rank states how much a declaration reaches in this
           Workspace; it is never a business priority, which is the Owner's judgement
           the rank counts cover the reported set: a filtered report counts only the
           entries the filter kept, and its basis says so, so a filtered rank is
           never read as a workspace-wide one
a declared Pattern is reported beside the derivation; whether it replaced a derived
operation is copied from the operation surface and never decided here`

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
	Unreached []UnreachedDeclaration `json:"unreached"`
	// Proposals groups the one declaration each unreached entry needs, by the
	// declaration itself. Two Applications that name the same missing
	// declaration share one row, so a reader sees that ONE declaration clears
	// several entries instead of counting them as separate work. Empty slices
	// are encoded as [] so "none" is a stated answer.
	Proposals       []RecipeProposal `json:"proposals"`
	Summary         RecipeSummary    `json:"summary"`
	AuthorityLimits []string         `json:"authorityLimits"`
}

// RecipeProposal is one declaration, together with every unreached entry it
// would clear. It is the report-level view of the per-entry `next` field: the
// same proposal appears once here however many Applications need it.
type RecipeProposal struct {
	// Kind, Subject and Where identify the declaration. Two proposals with the
	// same triple ARE the same declaration and are merged.
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Where   string `json:"where,omitempty"`
	// Elements lists the existing subjects the declaration would involve, sorted
	// and deduplicated across every entry it serves.
	Elements []string `json:"elements,omitempty"`
	// Clears names the unreached declarations this one would let reach a Data,
	// as application/pattern, sorted.
	Clears []string `json:"clears"`
	// Applications lists the Applications whose report would change, sorted and
	// deduplicated. Its length is how many entries one declaration buys.
	Applications []string `json:"applications"`
	// Rank is the position of this proposal in the coverage order, starting at 1.
	// The order says how much each declaration reaches in this Workspace. It is
	// NOT a business priority: which work matters first is the Owner's
	// judgement (#3796), and this projection does not make it.
	Rank int `json:"rank"`
	// Detail states what the declaration changes, in the report's own terms.
	Detail string `json:"detail"`
	// Basis states which counts produced the rank, so a reader never has to
	// guess why one proposal is ahead of another.
	Basis string `json:"basis"`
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
	// Next names the one declaration that would let this one reach a Data. It is
	// derived from declarations already in the Workspace, so it never proposes
	// an element that does not exist and never writes Source. Absent when the
	// projection cannot name a declaration that would help.
	Next *NextDeclaration `json:"next,omitempty"`
}

// NextDeclaration is the declaration kind that would clear one unreached reason,
// together with the subjects it would concern. It is a reading of the existing
// Workspace, not a generated Source and not a suggestion that the declaration is
// the only or the correct design.
type NextDeclaration struct {
	// Kind is the declaration kind to add, in the Workspace's own words:
	// "persistence", "effect", "data" or "relation".
	Kind string `json:"kind"`
	// Subject is the element the declaration would be written about.
	Subject string `json:"subject"`
	// Elements lists the subjects that already exist and would be involved, so a
	// reader can tell that the proposal reuses them instead of inventing names.
	Elements []string `json:"elements,omitempty"`
	// Where names the database or namespace the declaration would belong to,
	// when the Workspace already declares one that fits.
	Where string `json:"where,omitempty"`
	// Detail states what the declaration will change in this report, in terms of
	// the same reasons and states the report already uses.
	Detail string `json:"detail"`
	// Basis records how the projection reached this proposal, so a reader can
	// re-derive it.
	Basis string `json:"basis"`
}

// DataComposition is one Data of one Application read as a standard function
// composition: what the derivation already carries, what is declared beside it,
// and the first gap that stops it from carrying more.
type DataComposition struct {
	Application string `json:"application"`
	Data        string `json:"data"`
	// Operations lists the operation kinds the surface reports as carried
	// (origin derived or overridden) for this Data, in kind order. A declared-only
	// operation is not counted here; it appears under Declarations and its gap.
	// It is a view of the operation surface, not a second derivation.
	Operations []string `json:"operations"`
	// OperationIDs carries the carried operation IDs so a reader can go from a
	// composition to tei operation-contract without a second lookup. It follows
	// the same carried set as Operations.
	OperationIDs []string `json:"operationIds"`
	// Declarations lists the declared Patterns that name this Data. A
	// declaration is a design intent beside the derivation.
	Declarations []PatternDeclaration `json:"declarations"`
	// Replacements lists the declarations the operation surface reports as
	// replacing a derived operation of this Data (origin=overridden). The
	// derived operation stays in Operations: a replacement does not remove it.
	Replacements []CompositionReplacement `json:"replacements"`
	// Conflicts lists the declarations that compete for one operation of this
	// Data, copied from the operation surface. They are reported and never
	// resolved by this projection.
	Conflicts []CompositionConflict `json:"conflicts"`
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

// CompositionReplacement is one declaration that replaced a derived operation of
// a Data. It names the operation kind and the declared Pattern; it is a copying
// of the operation surface, not a second decision.
type CompositionReplacement struct {
	Kind    string `json:"kind"`
	Pattern string `json:"pattern"`
}

// CompositionConflict is two declarations competing for one operation of a Data,
// as the operation surface reported it. This projection does not choose between
// them.
type CompositionConflict struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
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
	// Proposals counts the distinct declarations that would clear the unreached
	// entries. It is what a reader acts on: writing one declaration may clear
	// several entries, so the proposal count is the real remaining work.
	Proposals int `json:"proposals"`
	// Undeclared counts Data with no declared Pattern beside them. They still
	// have derived operations; the count says the design has not named them.
	Undeclared int `json:"undeclared"`
	Declared   int `json:"declared"`
	Operations int `json:"operations"`
	Gaps       int `json:"gaps"`
	// Replacements counts derived operations a declaration replaced, as the
	// operation surface reported them.
	Replacements int `json:"replacements"`
	// Conflicts counts declarations competing for one operation, as the
	// operation surface reported them.
	Conflicts     int `json:"conflicts"`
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
			"a-replacement-is-copied-from-the-operation-surface-and-does-not-remove-the-derived-operation",
			"a-conflict-is-reported-and-never-resolved-by-this-projection",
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
	// Every unreached declaration gets the one declaration that would let it
	// reach a Data, derived from the declarations already in the Workspace.
	for i := range report.Unreached {
		report.Unreached[i].Next = nextFor(world, report.Unreached[i])
	}
	sortUnreached(report.Unreached)
	report.Proposals = groupProposals(report.Unreached, report.Application)
	report.Summary = summarizeCompositions(report.Compositions, report.Summary.Applications)
	report.Summary.Unreached = len(report.Unreached)
	report.Summary.Proposals = len(report.Proposals)
	return report
}

// groupProposals merges the per-entry `next` proposals by the declaration they
// name. Two Applications that both need the same missing persistence mapping
// share ONE row here, so a reader sees that one declaration buys several
// entries instead of counting them as separate work.
//
// The grouping key is the whole declaration identity: kind, subject and where. A
// declaration that names no place (where empty) groups only with another
// proposal that also names no place, which is correct: the same kind on the same
// subject in an unnamed place is the same declaration.
func groupProposals(unreached []UnreachedDeclaration, scope string) []RecipeProposal {
	type key struct{ kind, subject, where string }
	order := []key{}
	byKey := map[key]*RecipeProposal{}
	elements := map[key][]string{}
	for _, entry := range unreached {
		next := entry.Next
		if next == nil {
			continue
		}
		k := key{kind: next.Kind, subject: next.Subject, where: next.Where}
		proposal, seen := byKey[k]
		if !seen {
			proposal = &RecipeProposal{
				Kind:    next.Kind,
				Subject: next.Subject,
				Where:   next.Where,
				Detail:  next.Detail,
			}
			byKey[k] = proposal
			order = append(order, k)
		}
		proposal.Clears = append(proposal.Clears, entry.Application+"/"+entry.Pattern)
		proposal.Applications = append(proposal.Applications, entry.Application)
		elements[k] = append(elements[k], next.Elements...)
	}
	out := make([]RecipeProposal, 0, len(order))
	for _, k := range order {
		proposal := byKey[k]
		sort.Strings(proposal.Clears)
		proposal.Applications = dedupeSorted(proposal.Applications)
		proposal.Elements = dedupeSorted(elements[k])
		out = append(out, *proposal)
	}
	// The order is a COVERAGE order: the declaration that reaches the most
	// unreached entries comes first, then the one that reaches the most
	// Applications, then kind/subject/where for a stable tie-break.
	//
	// It is deliberately NOT a business priority. How many declarations a
	// Workspace has is a fact about the declarations; which work matters first
	// is the Owner's judgement (#3796), and this projection does not make it.
	// The `basis` field of each proposal says which count produced the rank, so
	// a reader never has to guess why one is first.
	sort.SliceStable(out, func(i, j int) bool {
		if len(out[i].Clears) != len(out[j].Clears) {
			return len(out[i].Clears) > len(out[j].Clears)
		}
		if len(out[i].Applications) != len(out[j].Applications) {
			return len(out[i].Applications) > len(out[j].Applications)
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		if out[i].Subject != out[j].Subject {
			return out[i].Subject < out[j].Subject
		}
		return out[i].Where < out[j].Where
	})
	for i := range out {
		out[i].Rank = i + 1
		out[i].Basis = proposalRankBasis(out[i], scope)
	}
	return out
}

// proposalRankBasis states, in the report's own terms, why a proposal has the
// rank it has. It names the counts the order used and the scope those counts
// cover, so a reader can see that the order is a coverage order within this
// report and not a judgement about the business.
//
// The scope matters: a filtered report counts only the entries the filter kept,
// so rank 1 there may not be rank 1 in the workspace-wide report. Saying so
// stops a reader from promoting a filtered rank into a global one.
func proposalRankBasis(proposal RecipeProposal, scope string) string {
	ranked := "ranked by coverage: this declaration reaches " + itoa(len(proposal.Clears)) +
		" unreached declaration(s) in " + itoa(len(proposal.Applications)) +
		" application(s)"
	if scope != "" {
		ranked += ". The counts cover application " + scope + " only, because the report was filtered to it; " +
			"the same declaration may reach more entries in other applications"
	} else {
		ranked += ". The counts cover every application in this Workspace"
	}
	return ranked + ". The order is how much each declaration reaches in this report, " +
		"not which work matters first; that is the Owner's judgement"
}

// dedupeSorted returns the sorted distinct values of a slice, dropping empties.
func dedupeSorted(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

// nextFor returns the proposal for one unreached declaration, or nil when no
// single declaration would help.
func nextFor(world ir.World, unreached UnreachedDeclaration) *NextDeclaration {
	switch unreached.Reason {
	case UnreachedNoPersistence:
		return nextPersistence(world, unreached)
	case UnreachedCapabilityNoEffect:
		return nextEffect(world, unreached)
	case UnreachedRelationUnresolved:
		return nextRelation(world, unreached)
	default:
		// A declaration that names nothing, or a Kind this rule does not read,
		// has no single declaration that would help: the author has to decide
		// what the declaration is about before a target can be named.
		return nil
	}
}

// nextPersistence proposes the persistence mapping that would make a Data
// reachable. It names the Data, the database that already declares it as part of
// its semantic surface, and the application alias that reaches that database.
func nextPersistence(world ir.World, unreached UnreachedDeclaration) *NextDeclaration {
	data := core.CanonicalID(unreached.Subject)
	if data == "" {
		return nil
	}
	var owners []string
	for _, db := range world.Databases {
		for _, namespace := range db.SemanticUses {
			if string(namespace) == namespaceOf(data) {
				owners = append(owners, string(db.ID))
			}
		}
	}
	sort.Strings(owners)
	proposal := &NextDeclaration{
		Kind:    "persistence",
		Subject: string(data),
		Detail: "adds the persistence mapping for " + string(data) + ", which turns its unreached declarations into " +
			"a usable composition with list and read",
		Basis: "the declaration names " + string(data) + "; no persistence mapping for it is reachable through " +
			"the application's database aliases",
	}
	proposal.Elements = append(proposal.Elements, string(data))
	if len(owners) > 0 {
		proposal.Where = owners[0]
		proposal.Elements = append(proposal.Elements, owners...)
	}
	return proposal
}

// nextEffect proposes the effect declaration a command's capability needs. It
// names the capability, which already exists, and the Data the command's inputs
// or outputs already mention, so no element is invented.
func nextEffect(world ir.World, unreached UnreachedDeclaration) *NextDeclaration {
	capabilityID := core.CanonicalID(unreached.Subject)
	if capabilityID == "" {
		return nil
	}
	for _, namespace := range world.Semantics {
		for _, capability := range namespace.Capabilities {
			if capability.ID != capabilityID {
				continue
			}
			candidates := make([]string, 0, len(capability.Inputs)+1)
			seen := map[string]bool{}
			addCandidate := func(id core.CanonicalID) {
				if id == "" || seen[string(id)] {
					return
				}
				seen[string(id)] = true
				candidates = append(candidates, string(id))
			}
			for _, input := range capability.Inputs {
				addCandidate(input.Type)
			}
			addCandidate(capability.Output)
			sort.Strings(candidates)
			proposal := &NextDeclaration{
				Kind:    "effect",
				Subject: string(capabilityID),
				Where:   string(namespace.ID),
				Detail: "declares what " + string(capabilityID) + " intends to change, which lets the command " +
					"pattern bind to the derived write operation",
				Basis: "the capability " + string(capabilityID) + " declares no effect; a command pattern names it",
			}
			if len(candidates) > 0 {
				proposal.Elements = candidates
			}
			return proposal
		}
	}
	return nil
}

// nextRelation proposes the relation a reference or header-detail names but the
// Workspace does not declare. It cannot invent the target, so it names only the
// relation the declaration already names and leaves the choice to the author.
func nextRelation(world ir.World, unreached UnreachedDeclaration) *NextDeclaration {
	relation := core.CanonicalID(unreached.Subject)
	if relation == "" {
		return nil
	}
	return &NextDeclaration{
		Kind:    "relation",
		Subject: string(relation),
		Detail: "declares the relation " + string(relation) + " and its target data, which lets the pattern " +
			"read through to a derived operation",
		Basis: "the declaration names relation " + string(relation) + ", which no data in this Workspace declares",
	}
}

// namespaceOf returns the namespace part of a canonical ID, which is the part
// before the first dot.
func namespaceOf(id core.CanonicalID) string {
	for i := 0; i < len(id); i++ {
		if id[i] == '.' {
			return string(id[:i])
		}
	}
	return string(id)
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
	conflictsByData := map[string][]SurfaceConflict{}
	for _, conflict := range surface.Conflicts {
		conflictsByData[conflict.Target] = append(conflictsByData[conflict.Target], conflict)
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
			operations := carriedOperations(operationsByData[string(data)])
			composition := DataComposition{
				Application:  string(app.ID),
				Data:         string(data),
				Operations:   make([]string, 0, len(operations)),
				OperationIDs: make([]string, 0, len(operations)),
				Declarations: append([]PatternDeclaration{}, declarations[data]...),
				Replacements: []CompositionReplacement{},
				Conflicts:    []CompositionConflict{},
				Gaps:         append([]SurfaceGap{}, gapsByData[string(data)]...),
				Basis:        "derived by the operation surface from alias " + string(alias.Alias) + " and mapping " + string(mapping.ID),
			}
			for _, operation := range operations {
				composition.Operations = append(composition.Operations, operation.Kind)
				composition.OperationIDs = append(composition.OperationIDs, operation.ID)
				if operation.Origin == "overridden" {
					composition.Replacements = append(composition.Replacements, CompositionReplacement{
						Kind: operation.Kind, Pattern: operation.OverriddenBy,
					})
				}
			}
			sortReplacementKinds(composition.Replacements)
			for _, conflict := range conflictsByData[string(data)] {
				composition.Conflicts = append(composition.Conflicts, CompositionConflict{
					Kind: conflict.Kind, Detail: conflict.Detail,
				})
			}
			sort.Slice(composition.Conflicts, func(i, j int) bool {
				if composition.Conflicts[i].Kind != composition.Conflicts[j].Kind {
					return composition.Conflicts[i].Kind < composition.Conflicts[j].Kind
				}
				return composition.Conflicts[i].Detail < composition.Conflicts[j].Detail
			})
			composition.State = compositionState(composition.Operations)
			composition.NextStep = firstGap(composition.Gaps)
			out = append(out, composition)
		}
	}
	return out
}

// carriedOperations is the half of one Data's surface this projection counts as
// carried by the standard derivation: the operations whose origin is "derived"
// or "overridden". A declared-only operation (origin "declared") is design intent
// reported in Declarations and Gaps, so counting it here would make a Data look
// carried by the derivation when only a declaration carries it (W3-F1, #8608).
// An origin outside that closed set is not carried either: an unknown origin is
// not read as permission.
func carriedOperations(operations []Operation) []Operation {
	carried := make([]Operation, 0, len(operations))
	for _, operation := range operations {
		if operation.Carried() {
			carried = append(carried, operation)
		}
	}
	sort.Slice(carried, func(i, j int) bool {
		if operationKindRank(carried[i].Kind) != operationKindRank(carried[j].Kind) {
			return operationKindRank(carried[i].Kind) < operationKindRank(carried[j].Kind)
		}
		return carried[i].ID < carried[j].ID
	})
	return carried
}

// compositionState names how far the derivation already carries a Data: the
// input is the carried half above, never a declared-only operation. A Data with
// a list but no read can be browsed but not opened one record at a time, so it
// is partial rather than usable.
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

// sortReplacementKinds orders replacements by operation kind rank, then by the
// declared pattern id, so the report does not depend on declaration order.
func sortReplacementKinds(replacements []CompositionReplacement) {
	sort.Slice(replacements, func(i, j int) bool {
		if left, right := operationKindRank(replacements[i].Kind), operationKindRank(replacements[j].Kind); left != right {
			return left < right
		}
		if replacements[i].Kind != replacements[j].Kind {
			return replacements[i].Kind < replacements[j].Kind
		}
		return replacements[i].Pattern < replacements[j].Pattern
	})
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
		summary.Replacements += len(composition.Replacements)
		summary.Conflicts += len(composition.Conflicts)
	}
	return summary
}
