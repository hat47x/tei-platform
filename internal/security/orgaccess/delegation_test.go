package orgaccess

import (
	"encoding/json"
	"errors"
	"strings"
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

func TestGrantDelegationRetainsOriginInMemory(t *testing.T) {
	input := delegationAt("del-origin-01", "p1", "p2")
	// Caller-supplied origin is not trusted; the request is authoritative for
	// what this in-memory record says was supplied to GrantDelegation.
	input.GrantActor = "stale-actor"
	input.GrantBasis = "stale-basis"
	input.RevokeActor = "stale-revoker"
	input.RevokeBasis = "stale-revocation-basis"

	got, err := GrantDelegation(nil, DelegationRequest{
		Actor: "admin-42", Basis: "approval-917", Delegation: input,
	}, testTime)
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d delegations, want 1", len(got))
	}
	if got[0].GrantActor != "admin-42" || got[0].GrantBasis != "approval-917" ||
		got[0].RevokeActor != "" || got[0].RevokeBasis != "" {
		t.Fatalf("grant origin was not replaced/isolated from caller data: %+v", got[0])
	}

	// The grant history is value-carried through eligibility filtering, but
	// origin is not an authority input to the decision.
	active := ActiveDelegations(got, testTime)
	if len(active) != 1 || active[0].GrantActor != "admin-42" || active[0].GrantBasis != "approval-917" {
		t.Fatalf("active delegation lost its grant origin: %+v", active)
	}
	decision, err := DecideApproval(baseDataset(), active, approvalRequest("p2"))
	if err != nil || decision.Outcome != DecisionEligible || decision.Reason != ReasonDelegation {
		t.Fatalf("a valid grant was changed by provenance retention: %+v err=%v", decision, err)
	}
}

func TestDelegationJSONOmitsRequestProvenance(t *testing.T) {
	delegation := delegationAt("del-json-01", "p1", "p2")
	delegation.GrantActor = "admin-42"
	delegation.GrantBasis = "approval-917"
	delegation.RevokeActor = "revoker-02"
	delegation.RevokeBasis = "revoke-reason-02"

	encoded, err := json.Marshal(delegation)
	if err != nil {
		t.Fatalf("marshal delegation: %v", err)
	}
	for _, sensitive := range []string{delegation.GrantActor, delegation.GrantBasis, delegation.RevokeActor, delegation.RevokeBasis} {
		if strings.Contains(string(encoded), sensitive) {
			t.Fatalf("in-memory provenance leaked in JSON: %s", encoded)
		}
	}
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

	// DG-11: grant provenance is independently mandatory.
	for _, tc := range []struct {
		name  string
		actor string
		basis string
	}{
		{name: "actor missing", basis: "basis-11"},
		{name: "basis missing", actor: "actor-11"},
		{name: "actor blank", actor: "  ", basis: "basis-11"},
		{name: "basis blank", actor: "actor-11", basis: "  "},
	} {
		t.Run("DG-11/"+tc.name, func(t *testing.T) {
			_, err := GrantDelegation(nil, DelegationRequest{
				Actor: tc.actor, Basis: tc.basis,
				Delegation: delegationAt("del-11", "p1", "p2"),
			}, testTime)
			if !errors.Is(err, ErrDelegationInput) {
				t.Fatalf("got %v, want ErrDelegationInput", err)
			}
		})
	}

	// DG-12: absent time is a configuration defect.
	if _, err := GrantDelegation(nil, grantRequest(delegationAt("del-12", "p1", "p2")), time.Time{}); !errors.Is(err, ErrDelegationInput) {
		t.Fatalf("DG-12: got %v", err)
	}
}

func TestRevokeDelegation(t *testing.T) {
	existing, err := GrantDelegation(nil, grantRequest(delegationAt("del-20", "p1", "p2")), testTime)
	if err != nil {
		t.Fatalf("grant setup: %v", err)
	}

	// DG-13: revocation marks the row, keeps grant origin and adds distinct
	// revoke origin. Both are inputs, not proof that either actor had authority.
	got, err := RevokeDelegation(existing, RevokeRequest{
		ID: "del-20", Grantor: "p1", Agent: "p2", Action: "approve",
		Actor: "revoker-02", Basis: "revoke-reason-02", At: testTime,
	})
	if err != nil {
		t.Fatalf("DG-13: %v", err)
	}
	if len(got) != 1 || !got[0].Revoked || !got[0].RevokedAt.Equal(testTime) {
		t.Fatalf("DG-13: got %+v", got)
	}
	if got[0].GrantActor != "admin-01" || got[0].GrantBasis != "delegation-request-01" ||
		got[0].RevokeActor != "revoker-02" || got[0].RevokeBasis != "revoke-reason-02" {
		t.Fatalf("DG-13: grant/revoke origin was not retained independently: %+v", got[0])
	}
	if existing[0].Revoked || existing[0].GrantActor != "admin-01" ||
		existing[0].GrantBasis != "delegation-request-01" ||
		existing[0].RevokeActor != "" || existing[0].RevokeBasis != "" {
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

	// DG-16: revoke provenance is independently mandatory.
	for _, tc := range []struct {
		name  string
		actor string
		basis string
	}{
		{name: "actor missing", basis: "basis-16"},
		{name: "basis missing", actor: "actor-16"},
		{name: "actor blank", actor: "  ", basis: "basis-16"},
		{name: "basis blank", actor: "actor-16", basis: "  "},
	} {
		t.Run("DG-16/"+tc.name, func(t *testing.T) {
			_, err := RevokeDelegation(existing, RevokeRequest{
				ID: "del-20", Grantor: "p1", Agent: "p2", Action: "approve",
				Actor: tc.actor, Basis: tc.basis, At: testTime,
			})
			if !errors.Is(err, ErrDelegationInput) {
				t.Fatalf("got %v, want ErrDelegationInput", err)
			}
		})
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
