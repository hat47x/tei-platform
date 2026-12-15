package orgaccess

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/orgperson"
)

// ReasonNoBusinessSubject is returned when a valid identity link closes at
// the application principal and cannot reach a business authorization
// subject. The B2C/consumer path uses this on purpose.
const ReasonNoBusinessSubject = "no_business_subject"

// PersonResolutionOutcome distinguishes a resolved organization Person from
// a business denial. Execution errors are returned separately.
type PersonResolutionOutcome string

const (
	PersonResolved PersonResolutionOutcome = "resolved"
	PersonDenied   PersonResolutionOutcome = "denied"
)

// PersonResolution is the three-step binding result. PrincipalID and
// SubjectID are audit identifiers, not permissions.
type PersonResolution struct {
	Outcome     PersonResolutionOutcome
	Reason      string
	PrincipalID string
	SubjectID   string
	PersonID    PersonID
}

// ResolvePerson binds a already-verified external identity to an existing
// organization Person through the existing identity link and person link
// boundaries.
//
// It does not authenticate the token, does not compare the presented
// principal (the Host's authorization boundary does that), and does not
// derive membership, role, Tenant or permission.
//
// Denials are outcomes, not errors: a missing, revoked or expired link, a
// principal-only link, a missing person link, and a Person absent from the
// organization all produce PersonDenied. Store failures and configuration
// defects produce errors.
func ResolvePerson(
	ctx context.Context,
	links decidedbinding.LinkStore,
	persons decidedbinding.PersonStore,
	directory orgperson.Directory,
	identity decidedbinding.ExternalIdentity,
	now func() time.Time,
) (PersonResolution, error) {
	if ctx == nil {
		return PersonResolution{}, errors.New("orgaccess: person resolution requires a context")
	}
	if links == nil {
		return PersonResolution{}, errors.New("orgaccess: person resolution requires an identity link store")
	}
	if persons == nil {
		return PersonResolution{}, errors.New("orgaccess: person resolution requires a person link store")
	}
	if directory == nil {
		return PersonResolution{}, errors.New("orgaccess: person resolution requires an organization directory")
	}
	if now == nil {
		return PersonResolution{}, errors.New("orgaccess: person resolution requires a clock")
	}
	if strings.TrimSpace(identity.ProviderID) == "" ||
		strings.TrimSpace(identity.Issuer) == "" ||
		strings.TrimSpace(identity.Subject) == "" {
		return PersonResolution{}, errors.New("orgaccess: external identity is incomplete")
	}

	resolution, err := decidedbinding.ResolveLink(ctx, links, identity, now)
	if err != nil {
		return PersonResolution{}, fmt.Errorf("orgaccess: resolve identity link: %w", err)
	}
	if !resolution.Linked() {
		return PersonResolution{Outcome: PersonDenied, Reason: resolution.Reason}, nil
	}
	link := resolution.Link
	if link.Scope != decidedbinding.ScopeBusinessSubject {
		return PersonResolution{
			Outcome:     PersonDenied,
			Reason:      ReasonNoBusinessSubject,
			PrincipalID: link.PrincipalID,
		}, nil
	}
	if strings.TrimSpace(link.SubjectID) == "" {
		return PersonResolution{}, errors.New("orgaccess: business-subject identity link has no subject")
	}

	person, err := decidedbinding.ResolvePerson(ctx, persons, decidedbinding.Subject{
		Kind: decidedbinding.SubjectAuthorization,
		ID:   link.SubjectID,
	}, now)
	if err != nil {
		return PersonResolution{}, fmt.Errorf("orgaccess: resolve person link: %w", err)
	}
	if !person.Linked() {
		return PersonResolution{
			Outcome:     PersonDenied,
			Reason:      person.Reason,
			PrincipalID: link.PrincipalID,
			SubjectID:   link.SubjectID,
		}, nil
	}

	check, err := orgperson.Check(ctx, directory, person.Link.PersonID)
	if err != nil {
		return PersonResolution{}, fmt.Errorf("orgaccess: check organization person: %w", err)
	}
	if check.Outcome != orgperson.OutcomePresent {
		return PersonResolution{
			Outcome:     PersonDenied,
			Reason:      "person_not_in_organization",
			PrincipalID: link.PrincipalID,
			SubjectID:   link.SubjectID,
			PersonID:    PersonID(person.Link.PersonID),
		}, nil
	}

	return PersonResolution{
		Outcome:     PersonResolved,
		PrincipalID: link.PrincipalID,
		SubjectID:   link.SubjectID,
		PersonID:    PersonID(person.Link.PersonID),
	}, nil
}
