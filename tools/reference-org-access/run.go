package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/identitylink/oidclogin"
	"tei/internal/security/orgaccess"
)

const resultSchema = "tei.org-access.result/v0"

type identityResult struct {
	Principal    string `json:"principal"`
	Verification string `json:"verification"`
	Outcome      string `json:"outcome"`
	Reason       string `json:"reason,omitempty"`
	Detail       string `json:"detail,omitempty"`
	SubjectID    string `json:"subjectId,omitempty"`
	PersonID     string `json:"personId,omitempty"`
}

type candidateResult struct {
	Status  string   `json:"status"`
	Persons []string `json:"persons"`
	Reasons []string `json:"reasons,omitempty"`
}

type requestResult struct {
	ID           string          `json:"id"`
	Outcome      string          `json:"outcome"`
	Reason       string          `json:"reason"`
	Basis        []string        `json:"basis,omitempty"`
	DelegationID string          `json:"delegationId,omitempty"`
	OnBehalfOf   string          `json:"onBehalfOf,omitempty"`
	Candidates   candidateResult `json:"candidates"`
	Expect       Expect          `json:"expect"`
	Matched      bool            `json:"matched"`
}

type resultDocument struct {
	Schema     string           `json:"schema"`
	Scenario   string           `json:"scenario"`
	AsOf       string           `json:"asOf"`
	Identities []identityResult `json:"identities"`
	Requests   []requestResult  `json:"requests"`
	Mismatches []string         `json:"mismatches"`
}

type memoryIdentityStore struct {
	byKey map[string][]decidedbinding.Link
}

func identityKey(identity decidedbinding.ExternalIdentity) string {
	return identity.ProviderID + "\x00" + identity.Issuer + "\x00" + identity.Subject
}

func (s memoryIdentityStore) FindByExternalIdentity(_ context.Context, identity decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
	return append([]decidedbinding.Link(nil), s.byKey[identityKey(identity)]...), nil
}

type memoryPersonStore struct {
	bySubject map[string][]decidedbinding.PersonLink
}

func (s memoryPersonStore) FindBySubject(_ context.Context, subject decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
	return append([]decidedbinding.PersonLink(nil), s.bySubject[string(subject.Kind)+"\x00"+subject.ID]...), nil
}

type memoryDirectory struct {
	persons map[string]bool
}

func (d memoryDirectory) PersonIDs(context.Context) (map[string]bool, error) {
	ids := map[string]bool{}
	for id, present := range d.persons {
		ids[id] = present
	}
	return ids, nil
}

func buildDataset(scenario Scenario) (orgaccess.Dataset, error) {
	dataset := orgaccess.Dataset{}
	for _, person := range scenario.Persons {
		dataset.Persons = append(dataset.Persons, orgaccess.Person{ID: orgaccess.PersonID(person)})
	}
	for _, unit := range scenario.OrgUnits {
		dataset.OrgUnits = append(dataset.OrgUnits, orgaccess.OrgUnit{
			ID: orgaccess.OrgUnitID(unit.ID), SupervisorID: orgaccess.OrgUnitID(unit.SupervisorID),
		})
	}
	for i, membership := range scenario.Memberships {
		from, err := optionalTime(membership.From, fmt.Sprintf("membership %d from", i+1))
		if err != nil {
			return orgaccess.Dataset{}, err
		}
		to, err := optionalPointerTime(membership.To, fmt.Sprintf("membership %d to", i+1))
		if err != nil {
			return orgaccess.Dataset{}, err
		}
		dataset.Memberships = append(dataset.Memberships, orgaccess.Membership{
			PersonID:  orgaccess.PersonID(membership.PersonID),
			OrgUnitID: orgaccess.OrgUnitID(membership.OrgUnitID),
			Period:    orgaccess.Period{From: from, To: to},
		})
	}
	for _, position := range scenario.Positions {
		dataset.Positions = append(dataset.Positions, orgaccess.Position{
			ID: position.ID, OrgUnitID: orgaccess.OrgUnitID(position.OrgUnitID),
		})
	}
	for i, occupancy := range scenario.Occupancies {
		from, err := optionalTime(occupancy.From, fmt.Sprintf("occupancy %d from", i+1))
		if err != nil {
			return orgaccess.Dataset{}, err
		}
		to, err := optionalPointerTime(occupancy.To, fmt.Sprintf("occupancy %d to", i+1))
		if err != nil {
			return orgaccess.Dataset{}, err
		}
		dataset.Occupancies = append(dataset.Occupancies, orgaccess.Occupancy{
			PersonID:   orgaccess.PersonID(occupancy.PersonID),
			PositionID: occupancy.PositionID,
			Period:     orgaccess.Period{From: from, To: to},
		})
	}
	for i, assignment := range scenario.RoleAssignments {
		from, err := optionalTime(assignment.From, fmt.Sprintf("role assignment %d from", i+1))
		if err != nil {
			return orgaccess.Dataset{}, err
		}
		to, err := optionalPointerTime(assignment.To, fmt.Sprintf("role assignment %d to", i+1))
		if err != nil {
			return orgaccess.Dataset{}, err
		}
		dataset.RoleAssignments = append(dataset.RoleAssignments, orgaccess.RoleAssignment{
			PersonID: orgaccess.PersonID(assignment.PersonID),
			RoleID:   orgaccess.RoleID(assignment.RoleID),
			Period:   orgaccess.Period{From: from, To: to},
		})
	}
	for i, responsibility := range scenario.Responsibilities {
		from, err := optionalTime(responsibility.From, fmt.Sprintf("responsibility %d from", i+1))
		if err != nil {
			return orgaccess.Dataset{}, err
		}
		to, err := optionalPointerTime(responsibility.To, fmt.Sprintf("responsibility %d to", i+1))
		if err != nil {
			return orgaccess.Dataset{}, err
		}
		dataset.Responsibilities = append(dataset.Responsibilities, orgaccess.Responsibility{
			PersonID:  orgaccess.PersonID(responsibility.PersonID),
			OrgUnitID: orgaccess.OrgUnitID(responsibility.OrgUnitID),
			Period:    orgaccess.Period{From: from, To: to},
		})
	}
	return dataset, nil
}

func buildStores(scenario Scenario) (memoryIdentityStore, memoryPersonStore, memoryDirectory, error) {
	identityStore := memoryIdentityStore{byKey: map[string][]decidedbinding.Link{}}
	for i, link := range scenario.IdentityLinks {
		identity := decidedbinding.ExternalIdentity{
			ProviderID: link.Provider,
			Issuer:     link.Issuer,
			Subject:    link.ExternalSubject,
		}
		identityStore.byKey[identityKey(identity)] = append(identityStore.byKey[identityKey(identity)], decidedbinding.Link{
			ExternalIdentity: identity,
			PrincipalID:      link.Principal,
			Scope:            decidedbinding.Scope(link.Scope),
			SubjectID:        link.Subject,
		})
		_ = i
	}
	personStore := memoryPersonStore{bySubject: map[string][]decidedbinding.PersonLink{}}
	for i, link := range scenario.PersonLinks {
		subject := decidedbinding.Subject{Kind: decidedbinding.SubjectAuthorization, ID: link.Subject}
		notAfter, err := optionalTime(link.NotAfter, fmt.Sprintf("person link %d notAfter", i+1))
		if err != nil {
			return memoryIdentityStore{}, memoryPersonStore{}, memoryDirectory{}, err
		}
		personStore.bySubject[string(subject.Kind)+"\x00"+subject.ID] = append(
			personStore.bySubject[string(subject.Kind)+"\x00"+subject.ID],
			decidedbinding.PersonLink{Subject: subject, PersonID: link.Person, NotAfter: notAfter},
		)
	}
	directory := memoryDirectory{persons: map[string]bool{}}
	for _, person := range scenario.Persons {
		directory.persons[person] = true
	}
	return identityStore, personStore, directory, nil
}

func buildCases(scenario Scenario) (map[string]orgaccess.Case, error) {
	cases := map[string]orgaccess.Case{}
	for _, c := range scenario.Cases {
		cases[c.ID] = orgaccess.Case{
			ID: orgaccess.CaseID(c.ID), QuoteDigest: c.QuoteDigest,
			Applicant: orgaccess.PersonID(c.Applicant), Tenant: orgaccess.TenantID(c.Tenant),
			AmountMinor: c.AmountMinor, HandlingUnit: orgaccess.OrgUnitID(c.HandlingUnit),
			PolicyVersion: c.PolicyVersion,
		}
	}
	return cases, nil
}

func buildPolicies(scenario Scenario) map[string]orgaccess.ApprovalPolicy {
	policies := map[string]orgaccess.ApprovalPolicy{}
	for _, p := range scenario.Policies {
		policy := orgaccess.ApprovalPolicy{
			RequiredRole:          orgaccess.RoleID(p.RequiredRole),
			IncludeResponsibility: p.IncludeResponsibility,
			IncludeSupervisor:     p.IncludeSupervisor,
		}
		for _, role := range p.ExcludedRoles {
			policy.ExcludedRoles = append(policy.ExcludedRoles, orgaccess.RoleID(role))
		}
		policies[p.ID] = policy
	}
	return policies
}

func buildDelegations(scenario Scenario, asOf time.Time) ([]orgaccess.Delegation, error) {
	var delegations []orgaccess.Delegation
	for i, d := range scenario.Delegations {
		from, err := optionalTime(d.From, fmt.Sprintf("delegation %d from", i+1))
		if err != nil {
			return nil, err
		}
		to, err := optionalTime(d.To, fmt.Sprintf("delegation %d to", i+1))
		if err != nil {
			return nil, err
		}
		if d.Revoked {
			return nil, fmt.Errorf("delegation %s: revoked fixture rows are history and are not loaded; keep only current rows", d.ID)
		}
		request := orgaccess.DelegationRequest{
			Actor: "scenario-loader",
			Basis: "scenario:" + d.ID,
			Delegation: orgaccess.Delegation{
				ID: d.ID, Grantor: orgaccess.PersonID(d.Grantor), Agent: orgaccess.PersonID(d.Agent),
				Role: orgaccess.RoleID(d.Role), Action: d.Action,
				CaseScope: orgaccess.CaseID(d.CaseScope), TenantScope: orgaccess.TenantID(d.TenantScope),
				From: from, To: to, AmountCapMinor: d.AmountCapMinor,
			},
		}
		delegations, err = orgaccess.GrantDelegation(delegations, request, asOf)
		if err != nil {
			return nil, fmt.Errorf("delegation %s: %w", d.ID, err)
		}
	}
	return delegations, nil
}

func runCLI(args []string, stdout, stderr io.Writer) int {
	flags := newFlagSet(stderr)
	scenarioPath := flags.String("scenario", "", "scenario JSON path")
	outPath := flags.String("out", "", "write the result JSON to this file as well")
	requestID := flags.String("request", "", "evaluate only this request id")
	strict := flags.Bool("strict", true, "compare each request's expect and exit 1 on mismatch")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*scenarioPath) == "" {
		fmt.Fprintln(stderr, "reference-org-access: -scenario is required")
		return 2
	}
	scenario, err := loadScenario(*scenarioPath)
	if err != nil {
		fmt.Fprintln(stderr, "reference-org-access:", err)
		return 2
	}
	asOf, err := scenario.clock()
	if err != nil {
		fmt.Fprintln(stderr, "reference-org-access:", err)
		return 2
	}
	document, mismatches, err := evaluate(scenario, filepath.Base(*scenarioPath), asOf, *requestID)
	if err != nil {
		fmt.Fprintln(stderr, "reference-org-access:", err)
		return 2
	}
	document.Mismatches = mismatches
	if *strict && len(mismatches) > 0 {
		// The JSON still goes to stdout so an operator can see the whole run.
	}

	raw, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, "reference-org-access: encode result:", err)
		return 2
	}
	if _, err := fmt.Fprintln(stdout, string(raw)); err != nil {
		fmt.Fprintln(stderr, "reference-org-access: write result:", err)
		return 2
	}
	if strings.TrimSpace(*outPath) != "" {
		if err := os.WriteFile(*outPath, append(raw, '\n'), 0o600); err != nil {
			fmt.Fprintln(stderr, "reference-org-access: write -out:", err)
			return 2
		}
	}
	if *strict && len(mismatches) > 0 {
		for _, mismatch := range mismatches {
			fmt.Fprintln(stderr, "reference-org-access: mismatch:", mismatch)
		}
		return 1
	}
	return 0
}

func evaluate(scenario Scenario, scenarioName string, asOf time.Time, requestFilter string) (resultDocument, []string, error) {
	document := resultDocument{
		Schema: resultSchema, Scenario: scenarioName, AsOf: asOf.UTC().Format(time.RFC3339),
		Identities: []identityResult{}, Requests: []requestResult{}, Mismatches: []string{},
	}
	dataset, err := buildDataset(scenario)
	if err != nil {
		return resultDocument{}, nil, err
	}
	identityStore, personStore, directory, err := buildStores(scenario)
	if err != nil {
		return resultDocument{}, nil, err
	}
	cases, err := buildCases(scenario)
	if err != nil {
		return resultDocument{}, nil, err
	}
	policies := buildPolicies(scenario)
	delegations, err := buildDelegations(scenario, asOf)
	if err != nil {
		return resultDocument{}, nil, err
	}
	keys, err := scenario.verificationKeys()
	if err != nil {
		return resultDocument{}, nil, err
	}

	resolvedPersons := map[orgaccess.PersonID]bool{}
	ctx := context.Background()
	for _, identity := range scenario.Identities {
		result := identityResult{Principal: identity.Principal}
		var external decidedbinding.ExternalIdentity
		switch {
		case identity.Token != "" && identity.HostVerified:
			return resultDocument{}, nil, fmt.Errorf("identity %s declares both token and hostVerified", identity.Principal)
		case identity.Token != "":
			result.Verification = "token"
			if len(keys) == 0 {
				return resultDocument{}, nil, fmt.Errorf("identity %s has a token but the scenario has no verification key", identity.Principal)
			}
			verified, err := oidclogin.Verify(identity.Token, oidclogin.Config{
				ProviderID:     scenario.Provider,
				ExpectedIssuer: scenario.Issuer,
				ClientID:       scenario.ClientID,
				ClockSkew:      0,
				Keys:           keys,
			}, func() time.Time { return asOf })
			if err != nil {
				if oidclogin.IsRejection(err) {
					result.Outcome = "denied"
					result.Reason = decidedbinding.ReasonUnknownIdentity
					result.Detail = oidclogin.RejectionCode(err)
					document.Identities = append(document.Identities, result)
					continue
				}
				return resultDocument{}, nil, fmt.Errorf("identity %s token verification is not configured: %w", identity.Principal, err)
			}
			external = verified.Identity
		case identity.HostVerified:
			result.Verification = "host-verified"
			external = decidedbinding.ExternalIdentity{
				ProviderID: identity.Provider, Issuer: identity.Issuer, Subject: identity.ExternalSubject,
			}
		default:
			return resultDocument{}, nil, fmt.Errorf("identity %s has neither token nor hostVerified", identity.Principal)
		}

		resolution, err := orgaccess.ResolvePerson(ctx, identityStore, personStore, directory, external, func() time.Time { return asOf })
		if err != nil {
			return resultDocument{}, nil, fmt.Errorf("identity %s: %w", identity.Principal, err)
		}
		if resolution.Outcome == orgaccess.PersonDenied {
			result.Outcome = "denied"
			result.Reason = resolution.Reason
			document.Identities = append(document.Identities, result)
			continue
		}
		if resolution.PrincipalID != identity.Principal {
			result.Outcome = "denied"
			result.Reason = "principal_mismatch"
			document.Identities = append(document.Identities, result)
			continue
		}
		result.Outcome = "resolved"
		result.SubjectID = resolution.SubjectID
		result.PersonID = string(resolution.PersonID)
		resolvedPersons[resolution.PersonID] = true
		document.Identities = append(document.Identities, result)
	}

	requests := scenario.Requests
	if requestFilter != "" {
		requests = nil
		for _, request := range scenario.Requests {
			if request.ID == requestFilter {
				requests = append(requests, request)
			}
		}
		if len(requests) == 0 {
			return resultDocument{}, nil, fmt.Errorf("request %s not found", requestFilter)
		}
	}
	mismatches := []string{}
	for _, request := range requests {
		c, ok := cases[request.Case]
		if !ok {
			return resultDocument{}, nil, fmt.Errorf("request %s names unknown case %s", request.ID, request.Case)
		}
		policy, ok := policies[request.Policy]
		if !ok {
			return resultDocument{}, nil, fmt.Errorf("request %s names unknown policy %s", request.ID, request.Policy)
		}
		requestAsOf := asOf
		if request.AsOf != "" {
			parsed, err := optionalTime(request.AsOf, "request asOf")
			if err != nil {
				return resultDocument{}, nil, fmt.Errorf("request %s: %w", request.ID, err)
			}
			if !parsed.Equal(asOf) {
				return resultDocument{}, nil, fmt.Errorf("request %s asOf must equal the scenario asOf; identity links are resolved at the scenario time", request.ID)
			}
		}
		out := requestResult{ID: request.ID, Expect: request.Expect}
		actor := orgaccess.PersonID(request.Actor)
		if !resolvedPersons[actor] {
			out.Outcome = string(orgaccess.DecisionIneligible)
			out.Reason = "unknown_actor"
			out.Candidates = candidateResult{Status: string(orgaccess.CandidatesNone), Persons: []string{}}
			out.Matched = matchesExpectation(out, request.Expect)
			document.Requests = append(document.Requests, out)
			if !out.Matched {
				mismatches = append(mismatches, mismatchText(request.ID, request.Expect, out))
			}
			continue
		}
		decision, err := orgaccess.DecideApproval(dataset, delegations, orgaccess.ApprovalRequest{
			Case: c, Actor: actor, Action: request.Action,
			ExpectedQuoteDigest: request.ExpectedQuoteDigest, Policy: policy, AsOf: requestAsOf,
		})
		if err != nil {
			return resultDocument{}, nil, fmt.Errorf("request %s: %w", request.ID, err)
		}
		out.Outcome = string(decision.Outcome)
		out.Reason = decision.Reason
		out.Basis = basesToStrings(decision.Bases)
		out.DelegationID = decision.DelegationID
		out.OnBehalfOf = string(decision.OnBehalfOf)
		out.Candidates = candidateResult{
			Status:  string(decision.Candidates.Status),
			Persons: []string{},
			Reasons: decision.Candidates.Reasons,
		}
		out.Candidates.Persons = candidatePersons(decision.Candidates)
		out.Matched = matchesExpectation(out, request.Expect)
		document.Requests = append(document.Requests, out)
		if !out.Matched {
			mismatches = append(mismatches, mismatchText(request.ID, request.Expect, out))
		}
	}
	if mismatches == nil {
		mismatches = []string{}
	}
	if document.Identities == nil {
		document.Identities = []identityResult{}
	}
	if document.Requests == nil {
		document.Requests = []requestResult{}
	}
	return document, mismatches, nil
}

func candidatePersons(set orgaccess.CandidateSet) []string {
	persons := make([]string, 0, len(set.Candidates))
	for _, candidate := range set.Candidates {
		persons = append(persons, string(candidate.PersonID))
	}
	sort.Strings(persons)
	return persons
}

func basesToStrings(bases []orgaccess.CandidateBasis) []string {
	out := make([]string, 0, len(bases))
	for _, basis := range bases {
		out = append(out, string(basis))
	}
	return out
}

func matchesExpectation(got requestResult, expect Expect) bool {
	if expect.Outcome != "" && got.Outcome != expect.Outcome {
		return false
	}
	if expect.Reason != "" && got.Reason != expect.Reason {
		return false
	}
	if len(expect.Basis) > 0 {
		if len(got.Basis) != len(expect.Basis) {
			return false
		}
		for i := range expect.Basis {
			if got.Basis[i] != expect.Basis[i] {
				return false
			}
		}
	}
	if expect.DelegationID != "" && got.DelegationID != expect.DelegationID {
		return false
	}
	return true
}

func mismatchText(id string, expect Expect, got requestResult) string {
	return fmt.Sprintf("%s: expect outcome=%s reason=%s delegation=%s, got outcome=%s reason=%s basis=%v delegation=%s",
		id, expect.Outcome, expect.Reason, expect.DelegationID, got.Outcome, got.Reason, got.Basis, got.DelegationID)
}
