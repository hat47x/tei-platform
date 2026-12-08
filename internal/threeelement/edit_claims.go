package threeelement

import (
	"errors"
	"sort"
	"strings"
)

// This file adds the write-side counterpart the parallel-editing design names:
// who intends to change which identity, and whether two intents overlap.
//
// The merge answers "can these two finished edits be combined?". It cannot
// answer "were these two edits made to the same identity at the same time?"
// because by then both have happened. A claim is made BEFORE writing, so two
// actors can see the overlap while it is still avoidable.
//
// What a claim is and is not:
//
//   - it is a declaration by the actor. Nothing here enforces it, and a writer
//     that does not consult this package is not excluded. That is the same
//     cooperative boundary the file lock keeps, and stating it is part of the
//     contract rather than a limitation to hide.
//   - an overlap is reported, not resolved. Two actors claiming one identity
//     means "one of you must stop or agree", and the package has no authority
//     to say which.
//   - a claim on a conflicted identity is reported too: an identity the merge
//     refused to resolve is not writable until someone resolves it, and a
//     writer that claims it anyway needs to know.

// ClaimAuthorityLimits states what a claim check does not establish.
func ClaimAuthorityLimits() []string {
	return []string{
		"claims-are-declarations-not-enforcement",
		"a-writer-that-does-not-consult-claims-is-not-excluded",
		"overlap-is-reported-not-resolved",
		"claims-do-not-accept-owner-meaning",
		"a-claim-does-not-reserve-a-source-byte-range",
		"claim-check-does-not-authorize-a-write",
	}
}

// EditScope is one actor's declared intent to change identities.
//
// Actor names the person or agent. Every identity is (category, id), the same
// pair the diff and the merge use, so a claim and a merge conflict name the same
// thing.
type EditScope struct {
	Actor  string  `json:"actor"`
	Role   string  `json:"role,omitempty"`
	Claims []Claim `json:"claims"`
}

// Claim is one identity an actor intends to change.
type Claim struct {
	Category string `json:"category"` // one of diffCategoryList
	ID       string `json:"id"`
	// Change says what the actor intends: one of the diff kinds. It is required
	// because "I will add x" and "I will remove x" are different intents, and an
	// overlap between them is not the same disagreement.
	Change string `json:"change"` // one of diffKindList
}

// ClaimConflictKind is the closed vocabulary of ways two scopes interact.
const (
	// ClaimConflictSameIdentity: two actors claim the same identity. Whether
	// their intents agree does not matter: both will write it.
	ClaimConflictSameIdentity = "same-identity"
	// ClaimConflictConflictedIdentity: an actor claims an identity the merge left
	// in conflict, so it is not currently writable.
	ClaimConflictConflictedIdentity = "conflicted-identity"
)

var (
	claimConflictKindList = []string{ClaimConflictSameIdentity, ClaimConflictConflictedIdentity}
	claimConflictKinds    = sliceToSet(claimConflictKindList)
)

// ClaimConflictKinds returns the closed set of claim conflict kinds.
func ClaimConflictKinds() []string {
	out := make([]string, len(claimConflictKindList))
	copy(out, claimConflictKindList)
	return out
}

// ClaimConflict is one identity two actors both intend to write, or one actor
// intends to write while the merge says it is unresolved.
type ClaimConflict struct {
	Category string   `json:"category"`
	ID       string   `json:"id"`
	Kind     string   `json:"kind"` // one of claimConflictKindList
	Actors   []string `json:"actors"`
	// Changes names the intended change per actor, so a reader can tell
	// "both rename it differently" from "both delete it".
	Changes []string `json:"changes,omitempty"`
}

// ClaimReport is the result of checking a set of declared scopes.
type ClaimReport struct {
	SchemaVersion string `json:"schemaVersion"`
	// Status is clear when there is nothing to stop for, contended otherwise.
	Status    string          `json:"status"`
	Actors    []string        `json:"actors"`
	Conflicts []ClaimConflict `json:"conflicts,omitempty"`
	// OverlappedIdentities counts the distinct identities two actors claimed.
	OverlappedIdentities int `json:"overlappedIdentities"`
	// ConflictedClaims counts the distinct identities that were claimed and that
	// the merge left in conflict. It counts identities, not actors: the same way
	// OverlappedIdentities does, so one identity claimed by two actors is one
	// conflicted identity.
	ConflictedClaims int      `json:"conflictedClaims"`
	AuthorityLimits  []string `json:"authorityLimits,omitempty"`
}

// Claim statuses.
const (
	// ClaimStatusClear: no two actors claim one identity and no claim touches an
	// unresolved identity.
	ClaimStatusClear = "clear"
	// ClaimStatusContended: at least one overlap or unresolved claim was found.
	ClaimStatusContended = "contended"
)

var (
	claimStatusList = []string{ClaimStatusClear, ClaimStatusContended}
	claimStatuses   = sliceToSet(claimStatusList)
)

// ClaimStatuses returns the closed set of claim statuses.
func ClaimStatuses() []string {
	out := make([]string, len(claimStatusList))
	copy(out, claimStatusList)
	return out
}

// CheckClaims reports where declared edit scopes overlap.
//
// conflicted may be nil when there is no merge to compare against; in that case
// only actor-against-actor overlap is checked. Actor names must be distinct,
// because two scopes under one name cannot be told apart.
func CheckClaims(scopes []EditScope, conflicted []MergeConflict) (ClaimReport, error) {
	report := ClaimReport{
		SchemaVersion:   "tei.three-element.claims/v0",
		Status:          ClaimStatusClear,
		AuthorityLimits: ClaimAuthorityLimits(),
	}

	seen := map[string]bool{}
	for _, scope := range scopes {
		actor := strings.TrimSpace(scope.Actor)
		if actor == "" {
			return ClaimReport{}, errors.New("an edit scope has no actor")
		}
		if seen[actor] {
			return ClaimReport{}, errors.New("actor " + actor + " declared more than one scope")
		}
		seen[actor] = true
		report.Actors = append(report.Actors, actor)
		for _, claim := range scope.Claims {
			if _, ok := diffKinds[claim.Change]; !ok {
				return ClaimReport{}, errors.New("actor " + actor + " names an unknown change " + claim.Change)
			}
			if _, ok := diffCategories[claim.Category]; !ok {
				return ClaimReport{}, errors.New("actor " + actor + " names an unknown category " + claim.Category)
			}
			if strings.TrimSpace(claim.ID) == "" {
				return ClaimReport{}, errors.New("actor " + actor + " claims an empty identity")
			}
		}
	}
	sort.Strings(report.Actors)

	// Actor against actor: one identity claimed by two actors is one overlap,
	// whatever their intents.
	type claimRecord struct {
		actor  string
		change string
	}
	byIdentity := map[mergeKey][]claimRecord{}
	for _, scope := range scopes {
		for _, claim := range scope.Claims {
			key := mergeKey{claim.Category, claim.ID}
			byIdentity[key] = append(byIdentity[key], claimRecord{scope.Actor, claim.Change})
		}
	}
	unresolved := map[mergeKey]bool{}
	for _, conflict := range conflicted {
		unresolved[mergeKey{conflict.Category, conflict.ID}] = true
	}

	keys := make([]mergeKey, 0, len(byIdentity))
	for key := range byIdentity {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].category != keys[j].category {
			return keys[i].category < keys[j].category
		}
		return keys[i].id < keys[j].id
	})

	for _, key := range keys {
		records := byIdentity[key]
		actors := map[string]bool{}
		var changes []string
		for _, record := range records {
			actors[record.actor] = true
			changes = append(changes, record.actor+":"+record.change)
		}
		sort.Strings(changes)

		if len(actors) > 1 {
			names := make([]string, 0, len(actors))
			for actor := range actors {
				names = append(names, actor)
			}
			sort.Strings(names)
			report.Conflicts = append(report.Conflicts, ClaimConflict{
				Category: key.category, ID: key.id,
				Kind: ClaimConflictSameIdentity, Actors: names, Changes: changes,
			})
			report.OverlappedIdentities++
		}
		if unresolved[key] {
			names := make([]string, 0, len(actors))
			for actor := range actors {
				names = append(names, actor)
			}
			sort.Strings(names)
			report.Conflicts = append(report.Conflicts, ClaimConflict{
				Category: key.category, ID: key.id,
				Kind: ClaimConflictConflictedIdentity, Actors: names,
			})
			report.ConflictedClaims++
		}
	}

	if len(report.Conflicts) > 0 {
		report.Status = ClaimStatusContended
	}
	sort.Slice(report.Conflicts, func(i, j int) bool {
		a, b := report.Conflicts[i], report.Conflicts[j]
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Kind < b.Kind
	})
	return report, nil
}
