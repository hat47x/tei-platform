package orgaccess

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Delegation is an explicit in-memory authorization candidate from one
// organization person to another for one role and action. Its Actor/Basis fields
// retain caller-supplied origin only; they are not authenticated audit evidence.
// It never converts an organizational relationship into a Host Grant by itself.
//
// The period is CLOSED: From <= t <= To. This matches the existing
// order-assist delegation acceptance (DG-08). Organization membership
// periods, by contrast, are half-open.
type Delegation struct {
	ID             string
	Grantor        PersonID
	Agent          PersonID
	Role           RoleID
	Action         string
	CaseScope      CaseID   // empty = every case the role covers
	TenantScope    TenantID // empty = every tenant the grantor's role covers
	From           time.Time
	To             time.Time
	AmountCapMinor *int64 // nil = no cap
	Revoked        bool
	RevokedAt      time.Time

	// GrantActor and GrantBasis preserve the supplied provenance for the
	// in-memory delegation record. They are not authenticated or persisted here.
	// Revocation provenance is retained separately on revoke.
	GrantActor string `json:"-"`
	GrantBasis string `json:"-"`

	RevokeActor string `json:"-"`
	RevokeBasis string `json:"-"`
}

// Contains reports whether t is inside the closed delegation period.
func (d Delegation) Contains(t time.Time) bool {
	if d.From.IsZero() || d.To.IsZero() {
		return false
	}
	return !t.Before(d.From) && !t.After(d.To)
}

var (
	ErrDelegationInput     = errors.New("delegation input is incomplete")
	ErrDelegationSelf      = errors.New("delegation grantor and agent are the same person")
	ErrDelegationPeriod    = errors.New("delegation period is invalid")
	ErrDelegationDuplicate = errors.New("a current delegation for this grantor, agent and role already exists")
	ErrDelegationChain     = errors.New("the grantor is already a delegate; re-delegation is not allowed")
	ErrDelegationCycle     = errors.New("the delegation would create a cycle")
	ErrDelegationNotFound  = errors.New("no current delegation matches the revocation")
)

// DelegationRequest is the decision to create a delegation. Actor and Basis
// are required so the record has provenance; this function does not verify
// that the actor currently holds the authority to delegate.
type DelegationRequest struct {
	Actor      string
	Basis      string
	Delegation Delegation
}

// GrantDelegation validates the creation-time invariants and returns a new
// slice with the delegation appended. The input slice is not mutated.
//
// Creation-time invariants: provenance, different people, finite period,
// not already expired, no duplicate current grant, no re-delegation, no cycle,
// non-negative cap. Scope values are recorded, not verified (the case/store
// owner decides whether the named case or tenant exists).
func GrantDelegation(existing []Delegation, request DelegationRequest, asOf time.Time) ([]Delegation, error) {
	if asOf.IsZero() {
		return nil, fmt.Errorf("%w: a time is required", ErrDelegationInput)
	}
	if strings.TrimSpace(request.Actor) == "" || strings.TrimSpace(request.Basis) == "" {
		return nil, fmt.Errorf("%w: actor and basis are required", ErrDelegationInput)
	}
	d := request.Delegation
	if strings.TrimSpace(d.ID) == "" ||
		strings.TrimSpace(string(d.Grantor)) == "" ||
		strings.TrimSpace(string(d.Agent)) == "" ||
		strings.TrimSpace(string(d.Role)) == "" ||
		strings.TrimSpace(d.Action) == "" {
		return nil, fmt.Errorf("%w: id, grantor, agent, role and action are required", ErrDelegationInput)
	}
	if d.Grantor == d.Agent {
		return nil, ErrDelegationSelf
	}
	if d.From.IsZero() || d.To.IsZero() || d.To.Before(d.From) {
		return nil, ErrDelegationPeriod
	}
	if d.To.Before(asOf) {
		return nil, fmt.Errorf("%w: the delegation is already expired", ErrDelegationPeriod)
	}
	if d.AmountCapMinor != nil && *d.AmountCapMinor < 0 {
		return nil, fmt.Errorf("%w: amount cap is negative", ErrDelegationInput)
	}
	if d.Revoked {
		return nil, fmt.Errorf("%w: a new delegation cannot already be revoked", ErrDelegationInput)
	}
	for _, current := range existing {
		if strings.TrimSpace(current.ID) == d.ID {
			return nil, fmt.Errorf("%w: delegation id %q already exists", ErrDelegationInput, d.ID)
		}
	}
	for _, current := range existing {
		if current.Revoked || !current.Contains(asOf) {
			continue
		}
		if current.Grantor == d.Grantor && current.Agent == d.Agent && current.Role == d.Role {
			return nil, ErrDelegationDuplicate
		}
	}
	// A cycle is stronger than a re-delegation: adding it would make the
	// authority loop, not merely pass it one step further.
	if delegationWouldCycle(existing, d) {
		return nil, ErrDelegationCycle
	}
	for _, current := range existing {
		if current.Revoked || !delegationsOverlap(current, d) {
			continue
		}
		if current.Agent == d.Grantor && current.Role == d.Role && current.Action == d.Action {
			return nil, ErrDelegationChain
		}
	}

	result := make([]Delegation, 0, len(existing)+1)
	result = append(result, existing...)
	d.Revoked = false
	d.RevokedAt = time.Time{}
	d.RevokeActor = ""
	d.RevokeBasis = ""
	d.GrantActor = request.Actor
	d.GrantBasis = request.Basis
	result = append(result, d)
	return result, nil
}

func delegationsOverlap(a, b Delegation) bool {
	if a.From.IsZero() || a.To.IsZero() || b.From.IsZero() || b.To.IsZero() {
		return false
	}
	return !a.To.Before(b.From) && !a.From.After(b.To)
}

func delegationWouldCycle(existing []Delegation, d Delegation) bool {
	adjacent := map[PersonID][]PersonID{}
	for _, current := range existing {
		if current.Revoked {
			continue
		}
		if current.Role != d.Role || current.Action != d.Action {
			continue
		}
		// A future delegation that overlaps the new one can close a cycle
		// later even when it is not active at asOf. Compare the periods, not
		// just the current instant.
		if !delegationsOverlap(current, d) {
			continue
		}
		adjacent[current.Grantor] = append(adjacent[current.Grantor], current.Agent)
	}
	visited := map[PersonID]bool{}
	var reaches func(from, want PersonID) bool
	reaches = func(from, want PersonID) bool {
		if from == want {
			return true
		}
		if visited[from] {
			return false
		}
		visited[from] = true
		for _, next := range adjacent[from] {
			if reaches(next, want) {
				return true
			}
		}
		return false
	}
	// The new edge is d.Grantor -> d.Agent. A path Agent -> ... -> Grantor
	// closes the loop.
	return reaches(d.Agent, d.Grantor)
}

// RevokeRequest is the decision to revoke an existing delegation. The
// function checks that the named current delegation matches Grantor, Agent
// and Action. It does not decide whether Actor currently has authority to
// revoke; the Host/caller owns that check.
type RevokeRequest struct {
	ID      string
	Grantor PersonID
	Agent   PersonID
	Action  string
	Actor   string
	Basis   string
	At      time.Time
}

// RevokeDelegation returns a new slice where the matching current delegation
// is marked revoked. History remains; the row is not deleted. The input slice
// is not mutated.
func RevokeDelegation(existing []Delegation, request RevokeRequest) ([]Delegation, error) {
	if strings.TrimSpace(request.ID) == "" ||
		strings.TrimSpace(string(request.Grantor)) == "" ||
		strings.TrimSpace(string(request.Agent)) == "" ||
		strings.TrimSpace(request.Action) == "" ||
		strings.TrimSpace(request.Actor) == "" ||
		strings.TrimSpace(request.Basis) == "" {
		return nil, fmt.Errorf("%w: id, grantor, agent, action, actor and basis are required", ErrDelegationInput)
	}
	if request.At.IsZero() {
		return nil, fmt.Errorf("%w: revocation time is required", ErrDelegationInput)
	}
	index := -1
	for i, current := range existing {
		if current.Revoked {
			continue
		}
		if current.ID != request.ID ||
			current.Grantor != request.Grantor ||
			current.Agent != request.Agent ||
			current.Action != request.Action {
			continue
		}
		index = i
		break
	}
	if index < 0 {
		return nil, ErrDelegationNotFound
	}
	result := make([]Delegation, len(existing))
	copy(result, existing)
	result[index].Revoked = true
	result[index].RevokedAt = request.At
	result[index].RevokeActor = request.Actor
	result[index].RevokeBasis = request.Basis
	return result, nil
}

// ActiveDelegations returns current, non-revoked delegations at asOf that
// cover asOf, ordered by ID (input order is preserved for equal IDs).
func ActiveDelegations(existing []Delegation, asOf time.Time) []Delegation {
	result := make([]Delegation, 0, len(existing))
	for _, current := range existing {
		if current.Revoked || !current.Contains(asOf) {
			continue
		}
		result = append(result, current)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}
