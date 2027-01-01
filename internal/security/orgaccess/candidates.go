package orgaccess

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// CandidateBasis is why a person appears in the derived candidate set.
type CandidateBasis string

const (
	BasisRole           CandidateBasis = "role"
	BasisResponsibility CandidateBasis = "responsibility"
	BasisSupervisor     CandidateBasis = "supervisor"
)

// Candidate is one derived candidate. It is not a Grant and it carries no
// permission to act; eligibility is decided separately.
type Candidate struct {
	PersonID PersonID
	Bases    []CandidateBasis
}

// CandidateStatus distinguishes "nobody", "one person", "several people",
// "the source data cannot decide", and "the supervisor chain loops".
type CandidateStatus string

const (
	CandidatesResolved CandidateStatus = "resolved"
	CandidatesMultiple CandidateStatus = "multiple"
	CandidatesNone     CandidateStatus = "none"
	CandidatesUnknown  CandidateStatus = "unknown"
	CandidatesCycle    CandidateStatus = "cycle"
)

// CandidateSet is a read-only derivation. Candidates are ordered by PersonID.
// Reasons are machine codes and are sorted.
type CandidateSet struct {
	Status     CandidateStatus
	Candidates []Candidate
	Reasons    []string
}

// ResolveCandidates derives who may be asked to approve this case from the
// organization records at asOf. It never reads Case.Applicant and never
// issues a Grant.
//
// A person must have at least one active Membership at asOf to be a candidate.
// That is a current-affiliation gate, not an inference of Tenant or write
// permission. Membership periods are half-open: From is included and To is
// excluded.
func ResolveCandidates(data Dataset, c Case, policy ApprovalPolicy, asOf time.Time) (CandidateSet, error) {
	return resolveCandidates(data, c, policy, asOf, indexAffiliations(data, asOf))
}

type affiliationIndex struct {
	known             map[PersonID]bool
	active            map[PersonID]bool
	duplicatePerson   bool
	unknownMembership bool
}

func indexAffiliations(data Dataset, asOf time.Time) affiliationIndex {
	index := affiliationIndex{known: map[PersonID]bool{}, active: map[PersonID]bool{}}
	for _, p := range data.Persons {
		if index.known[p.ID] {
			index.duplicatePerson = true
		}
		index.known[p.ID] = true
	}
	for _, m := range data.Memberships {
		if !m.Period.ContainsHalfOpen(asOf) {
			continue
		}
		if !index.known[m.PersonID] {
			index.unknownMembership = true
			continue
		}
		index.active[m.PersonID] = true
	}
	return index
}

func resolveCandidates(data Dataset, c Case, policy ApprovalPolicy, asOf time.Time, affiliations affiliationIndex) (CandidateSet, error) {
	if asOf.IsZero() {
		return CandidateSet{}, fmt.Errorf("orgaccess: candidate resolution requires a time")
	}
	if err := validateCase(c); err != nil {
		return CandidateSet{}, err
	}
	if strings.TrimSpace(string(policy.RequiredRole)) == "" {
		return CandidateSet{}, fmt.Errorf("orgaccess: policy required role is empty")
	}
	if err := data.validate(); err != nil {
		return CandidateSet{}, err
	}

	unknown := map[string]bool{}
	known := affiliations.known
	if affiliations.unknownMembership {
		unknown["membership_person_unknown"] = true
	}

	candidates := map[PersonID]map[CandidateBasis]bool{}
	add := func(person PersonID, basis CandidateBasis) {
		if !known[person] {
			unknown["unknown_person"] = true
			return
		}
		// A current affiliation is required. Without it, a stale role,
		// responsibility or occupancy is not a candidate for this case.
		if !affiliations.active[person] {
			return
		}
		bases := candidates[person]
		if bases == nil {
			bases = map[CandidateBasis]bool{}
			candidates[person] = bases
		}
		bases[basis] = true
	}

	for _, assignment := range data.RoleAssignments {
		if assignment.RoleID != policy.RequiredRole {
			continue
		}
		if !assignment.Period.ContainsHalfOpen(asOf) {
			continue
		}
		add(assignment.PersonID, BasisRole)
	}

	if policy.IncludeResponsibility {
		for _, responsibility := range data.Responsibilities {
			if responsibility.OrgUnitID != c.HandlingUnit {
				continue
			}
			if !responsibility.Period.ContainsHalfOpen(asOf) {
				continue
			}
			add(responsibility.PersonID, BasisResponsibility)
		}
	}

	cycle := false
	missingSupervisorUnit := false
	if policy.IncludeSupervisor {
		unitByID := map[OrgUnitID]OrgUnit{}
		for _, unit := range data.OrgUnits {
			unitByID[unit.ID] = unit
		}
		positionsByUnit := map[OrgUnitID][]string{}
		for _, position := range data.Positions {
			positionsByUnit[position.OrgUnitID] = append(positionsByUnit[position.OrgUnitID], position.ID)
		}
		activePersonByPosition := map[string][]PersonID{}
		for _, occupancy := range data.Occupancies {
			if !occupancy.Period.ContainsHalfOpen(asOf) {
				continue
			}
			if !known[occupancy.PersonID] {
				unknown["occupancy_person_unknown"] = true
				continue
			}
			activePersonByPosition[occupancy.PositionID] = append(
				activePersonByPosition[occupancy.PositionID], occupancy.PersonID)
		}

		visited := map[OrgUnitID]bool{}
		next := c.HandlingUnit
		for next != "" {
			if visited[next] {
				cycle = true
				break
			}
			visited[next] = true
			unit, found := unitByID[next]
			if !found {
				missingSupervisorUnit = true
				break
			}
			for _, positionID := range positionsByUnit[next] {
				for _, person := range activePersonByPosition[positionID] {
					add(person, BasisSupervisor)
				}
			}
			next = unit.SupervisorID
		}
	}

	if affiliations.duplicatePerson {
		unknown["duplicate_person"] = true
	}
	if missingSupervisorUnit {
		unknown["supervisor_unit_missing"] = true
	}

	result := CandidateSet{Candidates: []Candidate{}}
	for person, basisSet := range candidates {
		bases := make([]CandidateBasis, 0, len(basisSet))
		for basis := range basisSet {
			bases = append(bases, basis)
		}
		sort.Slice(bases, func(i, j int) bool { return basisOrder(bases[i]) < basisOrder(bases[j]) })
		result.Candidates = append(result.Candidates, Candidate{PersonID: person, Bases: bases})
	}
	sort.Slice(result.Candidates, func(i, j int) bool {
		return result.Candidates[i].PersonID < result.Candidates[j].PersonID
	})

	reasons := make([]string, 0, len(unknown))
	for reason := range unknown {
		reasons = append(reasons, reason)
	}
	sort.Strings(reasons)
	result.Reasons = reasons

	switch {
	case cycle:
		result.Status = CandidatesCycle
		if !containsReason(reasons, "supervisor_cycle") {
			result.Reasons = append(result.Reasons, "supervisor_cycle")
			sort.Strings(result.Reasons)
		}
	case len(reasons) > 0:
		result.Status = CandidatesUnknown
	case len(result.Candidates) == 0:
		result.Status = CandidatesNone
	case len(result.Candidates) == 1:
		result.Status = CandidatesResolved
	default:
		result.Status = CandidatesMultiple
	}
	return result, nil
}

func basisOrder(basis CandidateBasis) int {
	switch basis {
	case BasisRole:
		return 0
	case BasisResponsibility:
		return 1
	case BasisSupervisor:
		return 2
	default:
		return 3
	}
}

func containsReason(reasons []string, want string) bool {
	for _, reason := range reasons {
		if reason == want {
			return true
		}
	}
	return false
}

// HasCandidate reports whether person is in the derived set. It does not
// decide eligibility.
func (s CandidateSet) HasCandidate(person PersonID) bool {
	for _, candidate := range s.Candidates {
		if candidate.PersonID == person {
			return true
		}
	}
	return false
}

// BasesOf returns the union of bases for person, or nil.
func (s CandidateSet) BasesOf(person PersonID) []CandidateBasis {
	for _, candidate := range s.Candidates {
		if candidate.PersonID == person {
			return append([]CandidateBasis(nil), candidate.Bases...)
		}
	}
	return nil
}
