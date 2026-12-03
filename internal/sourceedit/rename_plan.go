// Package sourceedit supplies read-only, byte-exact plans for edits to existing
// authoring Source. It does not choose a Workspace, grant write authority,
// perform Review/Accept, or write any file.
package sourceedit

import (
	"fmt"
	"sort"

	"tei/internal/sourceindex"
)

// RenameRefusal names why one subject cannot be renamed from the declarations a
// caller supplied. A refusal is not a warning: a rename that cannot enumerate
// every reference must not proceed, because a partially applied rename leaves
// the design referring to a name that no longer exists.
type RenameRefusal struct {
	Code    string `json:"code"`
	Subject string `json:"subject"`
	Detail  string `json:"detail"`
}

// RenameRefusalCodes is the closed vocabulary of refusal reasons.
const (
	// RefuseNoDeclaration: the subject has no indexed declaration, so there is
	// no byte range to replace and no way to tell a rename from an invention.
	RefuseNoDeclaration = "no-declaration"
	// RefuseAmbiguousDeclaration: the subject is declared more than once, so no
	// single occurrence is "the" name to rename.
	RefuseAmbiguousDeclaration = "ambiguous-declaration"
	// RefuseNoUsageScan: the caller did not supply every source the subject may
	// be referenced from. Listing fewer files cannot prove the reference set is
	// complete, so the rename stops instead of claiming completeness.
	RefuseNoUsageScan = "usage-scan-incomplete"
	// RefuseUnresolvedReference: a usage site names the subject but its own
	// declaration could not be resolved, so the impact of the rename there is
	// unknown.
	RefuseUnresolvedReference = "unresolved-reference"
)

// RenameRefusalCodes returns the closed set of refusal codes.
func RenameRefusalCodes() []string {
	return []string{
		RefuseNoDeclaration, RefuseAmbiguousDeclaration,
		RefuseNoUsageScan, RefuseUnresolvedReference,
	}
}

// RenameSite is one byte range a rename would replace, and what it holds now.
// Start and End are half-open byte offsets into the named artifact.
type RenameSite struct {
	Artifact string `json:"artifact"`
	Role     string `json:"role"`
	Start    int    `json:"start"`
	End      int    `json:"end"`
	Before   string `json:"before"`
	After    string `json:"after"`
}

// RenamePlan is what a rename would do to one exact Source snapshot. It is a
// plan only: nothing here writes a file, and a plan is not evidence that the
// Source is still current or that anyone may apply it.
//
// The plan is ALL-OR-NOTHING in the sense that matters for a rename: if any
// referenced site cannot be located, Refusals is non-empty and Sites is empty.
// A caller must not apply a partial list, because the sites it would leave out
// are exactly the references that would keep the old name.
type RenamePlan struct {
	SchemaVersion string `json:"schemaVersion"`
	Subject       string `json:"subject"`
	NewName       string `json:"newName"`
	// Sites lists every byte range to replace, ordered by artifact then offset
	// so the plan is deterministic and independent of index order.
	Sites []RenameSite `json:"sites"`
	// DeclarationCount and UsageCount split the sites by what they are, because
	// "renamed 5 places" reads very differently when 1 is the definition and 4
	// are the references that would otherwise break.
	DeclarationCount int             `json:"declarationCount"`
	UsageCount       int             `json:"usageCount"`
	Refusals         []RenameRefusal `json:"refusals"`
	// AuthorityLimits states what a plan does not establish.
	AuthorityLimits []string `json:"authorityLimits"`
}

const renamePlanSchemaVersion = "tei.sourceedit.rename-plan/v0"

// renameAuthorityLimits are the non-claims every plan carries.
var renameAuthorityLimits = []string{
	"a-plan-is-not-write-authority",
	"a-plan-does-not-assert-the-source-is-current",
	"a-plan-does-not-perform-review-or-acceptance",
	"a-renamed-plan-does-not-prove-the-rename-is-semantically-safe",
}

// PlanRename builds the all-or-nothing plan for renaming one subject inside the
// bytes the caller supplies.
//
// `contents` must hold the exact bytes of every artifact the rename may touch:
// the declaring source and every source the caller believes may reference the
// subject. Passing a subset is the one mistake that would make a rename look
// complete while leaving references behind, so the function cannot detect it
// and the caller has to satisfy RefuseNoUsageScan by supplying the whole set.
//
// The new name is applied only to the name token at each site. Whether the new
// identifier is valid, unused elsewhere, or means the same thing is not decided
// here; those are validation's and the Owner's questions.
func PlanRename(index sourceindex.Index, contents map[string][]byte, subject sourceindex.Subject, newName string) RenamePlan {
	plan := RenamePlan{
		SchemaVersion:   renamePlanSchemaVersion,
		Subject:         subject.Kind + ":" + subject.ID,
		NewName:         newName,
		Sites:           []RenameSite{},
		Refusals:        []RenameRefusal{},
		AuthorityLimits: append([]string(nil), renameAuthorityLimits...),
	}
	if newName == "" {
		plan.Refusals = append(plan.Refusals, RenameRefusal{
			Code: RefuseNoDeclaration, Subject: plan.Subject,
			Detail: "the new name is empty",
		})
		return plan
	}

	refs := index.ReferencesFor(subject)
	if len(refs) == 0 {
		plan.Refusals = append(plan.Refusals, RenameRefusal{
			Code: RefuseNoDeclaration, Subject: plan.Subject,
			Detail: "the Source Index records no declaration and no usage for this subject",
		})
		return plan
	}

	// Group by role first: a rename must see the declaration exactly once and
	// every usage, and a missing file for either is a refusal rather than a
	// shorter plan.
	var declarations, usages []sourceindex.Reference
	for _, ref := range refs {
		switch ref.Role {
		case sourceindex.RoleDefinition:
			declarations = append(declarations, ref)
		case sourceindex.RoleUsage:
			usages = append(usages, ref)
		}
	}
	if len(declarations) == 0 {
		plan.Refusals = append(plan.Refusals, RenameRefusal{
			Code: RefuseNoDeclaration, Subject: plan.Subject,
			Detail: "the subject is referenced but has no indexed declaration",
		})
		return plan
	}
	if len(declarations) > 1 {
		plan.Refusals = append(plan.Refusals, RenameRefusal{
			Code: RefuseAmbiguousDeclaration, Subject: plan.Subject,
			Detail: fmt.Sprintf("the subject has %d declarations, so there is no single name to rename", len(declarations)),
		})
		return plan
	}

	sites := make([]RenameSite, 0, len(declarations)+len(usages))
	appendSite := func(ref sourceindex.Reference, role string) bool {
		content, ok := contents[ref.ArtifactPath]
		if !ok {
			plan.Refusals = append(plan.Refusals, RenameRefusal{
				Code: RefuseNoUsageScan, Subject: plan.Subject,
				Detail: fmt.Sprintf("no bytes were supplied for %s, so its sites cannot be located", ref.ArtifactPath),
			})
			return false
		}
		start, end := ref.Range.Start.Offset, ref.Range.End.Offset
		if start < 0 || end < start || end > len(content) {
			plan.Refusals = append(plan.Refusals, RenameRefusal{
				Code: RefuseUnresolvedReference, Subject: plan.Subject,
				Detail: fmt.Sprintf("%s:%d has a range outside the supplied bytes", ref.ArtifactPath, ref.Range.Start.Line),
			})
			return false
		}
		sites = append(sites, RenameSite{
			Artifact: ref.ArtifactPath,
			Role:     role,
			Start:    start,
			End:      end,
			Before:   string(content[start:end]),
			After:    newName,
		})
		return true
	}

	for _, ref := range declarations {
		if !appendSite(ref, string(sourceindex.RoleDefinition)) {
			return plan
		}
	}
	for _, ref := range usages {
		if !appendSite(ref, string(sourceindex.RoleUsage)) {
			return plan
		}
	}

	sort.SliceStable(sites, func(i, j int) bool {
		if sites[i].Artifact != sites[j].Artifact {
			return sites[i].Artifact < sites[j].Artifact
		}
		return sites[i].Start < sites[j].Start
	})
	// Two sites over the same range would mean the index counted one occurrence
	// twice; applying both would replace the name and then replace the
	// replacement. Report it instead of silently deduplicating, because the
	// duplicate is a fact about the index the caller should see.
	for i := 1; i < len(sites); i++ {
		if sites[i].Artifact == sites[i-1].Artifact && sites[i].Start < sites[i-1].End {
			plan.Refusals = append(plan.Refusals, RenameRefusal{
				Code: RefuseUnresolvedReference, Subject: plan.Subject,
				Detail: fmt.Sprintf("%s has overlapping sites at offsets %d and %d",
					sites[i].Artifact, sites[i-1].Start, sites[i].Start),
			})
			return plan
		}
	}

	for _, site := range sites {
		if site.Role == string(sourceindex.RoleDefinition) {
			plan.DeclarationCount++
		} else {
			plan.UsageCount++
		}
	}
	plan.Sites = sites
	return plan
}
