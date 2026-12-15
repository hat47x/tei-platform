package orgaccess

import (
	"errors"
	"testing"
	"time"
)

func delegationAt(id string, grantor, agent PersonID) Delegation {
	return Delegation{
		ID:      id,
		Grantor: grantor,
		Agent:   agent,
		Role:    "approver",
		Action:  "approve",
		From:    time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		To:      time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
	}
}

func grantRequest(d Delegation) DelegationRequest {
	return DelegationRequest{Actor: "admin-01", Basis: "delegation-request-01", Delegation: d}
}

func TestGrantDelegationInvariants(t *testing.T) {
	// DG-01: a valid delegation is appended; input is not mutated.
	existing := []Delegation{delegationAt("del-old", "p1", "p3")}
	before := len(existing)
	got, err := GrantDelegation(existing, grantRequest(delegationAt("del-01", "p1", "p2")), testTime)
	if err != nil {
		t.Fatalf("DG-01: %v", err)
	}
	if len(got) != before+1 || got[before].ID != "del-01" {
		t.Fatalf("DG-01: got %+v", got)
	}
	if len(existing) != before || existing[before-1].ID != "del-old" {
		t.Fatalf("DG-01: input was mutated: %+v", existing)
	}

	// DG-02: self-delegation.
	d := delegationAt("del-02", "p1", "p1")
	if _, err := GrantDelegation(nil, grantRequest(d), testTime); !errors.Is(err, ErrDelegationSelf) {
		t.Fatalf("DG-02: got %v", err)
	}

	// DG-03: reversed period.
	d = delegationAt("del-03", "p1", "p2")
	d.From, d.To = d.To, d.From
	if _, err := GrantDelegation(nil, grantRequest(d), testTime); !errors.Is(err, ErrDelegationPeriod) {
		t.Fatalf("DG-03: got %v", err)
	}

	// DG-04: already expired at creation.
	d = delegationAt("del-04", "p1", "p2")
	d.From = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	d.To = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	if _, err := GrantDelegation(nil, grantRequest(d), testTime); !errors.Is(err, ErrDelegationPeriod) {
		t.Fatalf("DG-04: got %v", err)
	}

	// DG-05: duplicate current grant.
	if _, err := GrantDelegation([]Delegation{delegationAt("del-05a", "p1", "p2")}, grantRequest(delegationAt("del-05b", "p1", "p2")), testTime); !errors.Is(err, ErrDelegationDuplicate) {
		t.Fatalf("DG-05: got %v", err)
	}

	// DG-06: re-delegation (grantor is already a delegate for this role).
	existing = []Delegation{delegationAt("del-06a", "p1", "p2")}
	if _, err := GrantDelegation(existing, grantRequest(delegationAt("del-06b", "p2", "p3")), testTime); !errors.Is(err, ErrDelegationChain) {
		t.Fatalf("DG-06: got %v", err)
	}

	// DG-07: two-node cycle.
	existing = []Delegation{delegationAt("del-07a", "p1", "p2")}
	if _, err := GrantDelegation(existing, grantRequest(delegationAt("del-07b", "p2", "p1")), testTime); !errors.Is(err, ErrDelegationCycle) {
		t.Fatalf("DG-07: got %v", err)
	}

	// DG-07b: a future delegation that overlaps the new period still closes a
	// cycle, even though it is not active at asOf.
	future := delegationAt("del-07c", "p1", "p2")
	future.From = testTime.Add(24 * time.Hour)
	future.To = testTime.Add(48 * time.Hour)
	newDelegation := delegationAt("del-07d", "p2", "p1")
	newDelegation.From = testTime
	newDelegation.To = testTime.Add(72 * time.Hour)
	if _, err := GrantDelegation([]Delegation{future}, grantRequest(newDelegation), testTime); !errors.Is(err, ErrDelegationCycle) {
		t.Fatalf("DG-07b: got %v", err)
	}

	// DG-07c: a future delegation that does not overlap the new period does
	// not close a cycle.
	disjoint := delegationAt("del-07e", "p1", "p2")
	disjoint.From = testTime.Add(96 * time.Hour)
	disjoint.To = testTime.Add(120 * time.Hour)
	nonOverlapping := delegationAt("del-07f", "p2", "p1")
	nonOverlapping.From = testTime
	nonOverlapping.To = testTime.Add(72 * time.Hour)
	if _, err := GrantDelegation([]Delegation{disjoint}, grantRequest(nonOverlapping), testTime); errors.Is(err, ErrDelegationCycle) {
		t.Fatalf("DG-07c: false cycle for disjoint periods: %v", err)
	}

	// DG-08: three-node cycle.
	existing = []Delegation{
		delegationAt("del-08a", "p1", "p2"),
		delegationAt("del-08b", "p2", "p3"),
	}
	if _, err := GrantDelegation(existing, grantRequest(delegationAt("del-08c", "p3", "p1")), testTime); !errors.Is(err, ErrDelegationCycle) {
		t.Fatalf("DG-08: got %v", err)
	}

	// DG-09: amount cap is recorded and may be zero; negative is refused.
	zero := int64(0)
	d = delegationAt("del-09", "p1", "p2")
	d.AmountCapMinor = &zero
	got, err = GrantDelegation(nil, grantRequest(d), testTime)
	if err != nil || got[0].AmountCapMinor == nil || *got[0].AmountCapMinor != 0 {
		t.Fatalf("DG-09: got %+v, %v", got, err)
	}
	negative := int64(-1)
	d.AmountCapMinor = &negative
	if _, err := GrantDelegation(nil, grantRequest(d), testTime); !errors.Is(err, ErrDelegationInput) {
		t.Fatalf("DG-09: negative cap: got %v", err)
	}

	// DG-10: duplicate delegation id is refused.
	existing = []Delegation{delegationAt("del-10", "p1", "p3")}
	if _, err := GrantDelegation(existing, grantRequest(delegationAt("del-10", "p1", "p2")), testTime); !errors.Is(err, ErrDelegationInput) {
		t.Fatalf("DG-10: got %v", err)
	}

	// DG-11: provenance is mandatory.
	if _, err := GrantDelegation(nil, DelegationRequest{Delegation: delegationAt("del-11", "p1", "p2")}, testTime); !errors.Is(err, ErrDelegationInput) {
		t.Fatalf("DG-11: got %v", err)
	}

	// DG-12: absent time is a configuration defect.
	if _, err := GrantDelegation(nil, grantRequest(delegationAt("del-12", "p1", "p2")), time.Time{}); !errors.Is(err, ErrDelegationInput) {
		t.Fatalf("DG-12: got %v", err)
	}
}

func TestRevokeDelegation(t *testing.T) {
	existing := []Delegation{delegationAt("del-20", "p1", "p2")}

	// DG-13: revocation marks the row and keeps history.
	got, err := RevokeDelegation(existing, RevokeRequest{
		ID: "del-20", Grantor: "p1", Agent: "p2", Action: "approve",
		Actor: "admin-01", Basis: "revocation-01", At: testTime,
	})
	if err != nil {
		t.Fatalf("DG-13: %v", err)
	}
	if len(got) != 1 || !got[0].Revoked || !got[0].RevokedAt.Equal(testTime) {
		t.Fatalf("DG-13: got %+v", got)
	}
	if existing[0].Revoked {
		t.Fatalf("DG-13: input was mutated: %+v", existing)
	}

	// DG-14: wrong grantor/agent pair is not found.
	if _, err := RevokeDelegation(existing, RevokeRequest{
		ID: "del-20", Grantor: "p2", Agent: "p1", Action: "approve",
		Actor: "admin-01", Basis: "revocation-01", At: testTime,
	}); !errors.Is(err, ErrDelegationNotFound) {
		t.Fatalf("DG-14: got %v", err)
	}

	// DG-15: already revoked is not found again.
	revoked, _ := RevokeDelegation(existing, RevokeRequest{
		ID: "del-20", Grantor: "p1", Agent: "p2", Action: "approve",
		Actor: "admin-01", Basis: "revocation-01", At: testTime,
	})
	if _, err := RevokeDelegation(revoked, RevokeRequest{
		ID: "del-20", Grantor: "p1", Agent: "p2", Action: "approve",
		Actor: "admin-01", Basis: "revocation-02", At: testTime,
	}); !errors.Is(err, ErrDelegationNotFound) {
		t.Fatalf("DG-15: got %v", err)
	}

	// DG-16: provenance is mandatory.
	if _, err := RevokeDelegation(existing, RevokeRequest{
		ID: "del-20", Grantor: "p1", Agent: "p2", Action: "approve", At: testTime,
	}); !errors.Is(err, ErrDelegationInput) {
		t.Fatalf("DG-16: got %v", err)
	}
}

func TestDelegationPeriodIsClosed(t *testing.T) {
	d := delegationAt("del-30", "p1", "p2")
	if !d.Contains(d.From) || !d.Contains(d.To) {
		t.Fatalf("DG-17: closed interval was not honoured: %+v", d)
	}
	if d.Contains(d.From.Add(-time.Nanosecond)) || d.Contains(d.To.Add(time.Nanosecond)) {
		t.Fatalf("DG-18: outside the closed interval was contained: %+v", d)
	}
}

func TestActiveDelegations(t *testing.T) {
	revoked, _ := RevokeDelegation([]Delegation{delegationAt("del-41", "p1", "p2")}, RevokeRequest{
		ID: "del-41", Grantor: "p1", Agent: "p2", Action: "approve",
		Actor: "admin-01", Basis: "revocation-01", At: testTime,
	})
	expired := delegationAt("del-42", "p1", "p3")
	expired.From = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	expired.To = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	future := delegationAt("del-43", "p1", "p4")
	future.From = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	future.To = time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	active := delegationAt("del-44", "p1", "p2")
	active.To = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

	got := ActiveDelegations([]Delegation{revoked[0], expired, future, active}, testTime)
	if len(got) != 1 || got[0].ID != "del-44" {
		t.Fatalf("DG-19: got %+v", got)
	}
}
