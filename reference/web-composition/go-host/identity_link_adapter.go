package webcomposition

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/legacyauthorization"
)

// NewResolvedSubjectLinks adapts the identity-link resolver to the Host's
// SubjectLinkLookup. It is the one place where the Host decides whether a
// verified external identity reaches an existing business authorization
// subject at all.
//
// Two deployments share this adapter:
//
//   - A B2B deployment links employees to existing business subjects. The
//     resolver returns a business-subject link and this adapter hands it on.
//   - A B2C deployment links consumers to application principals only. The
//     resolver returns a principal-only link, and this adapter reports no link,
//     so a business Command authorization never runs for a consumer principal.
//     A consumer's own read path is a different owner's problem; this adapter
//     does not invent a business subject for it.
//
// The principal binding stays where it already is: NewCanonicalActionAuthorizer
// compares link.PrincipalID with the principal the Host verified. This adapter
// adds no second check and no second policy.
//
// This lookup does not check a legacy account lifecycle. Compose it with
// NewActiveLegacySubjectLinks when the deployment's authorization subject is an
// existing account record.
func NewResolvedSubjectLinks(
	store decidedbinding.LinkStore,
	now func() time.Time,
) (SubjectLinkLookup, error) {
	if store == nil {
		return nil, errors.New("resolved subject links require an identity link store")
	}
	if now == nil {
		// The resolver needs a clock for link expiry. Falling back to time.Now
		// inside the Host would hide an unwired dependency.
		return nil, errors.New("resolved subject links require a clock")
	}
	return func(ctx context.Context, source ExternalSubject) (SubjectLink, bool, error) {
		resolution, err := decidedbinding.ResolveLink(ctx, store, decidedbinding.ExternalIdentity{
			ProviderID: source.ProviderID,
			Issuer:     source.Issuer,
			Subject:    source.Subject,
		}, now)
		if err != nil {
			return SubjectLink{}, false, fmt.Errorf("identity link resolution failed: %w", err)
		}
		if !resolution.Linked() {
			// Absent, revoked and expired links are one indistinguishable denial.
			return SubjectLink{}, false, nil
		}
		link := resolution.Link
		if link.Scope != decidedbinding.ScopeBusinessSubject {
			// A principal-only link grants no business subject. Reporting it as
			// found would hand an empty subject to the authorization boundary.
			return SubjectLink{}, false, nil
		}
		return SubjectLink{
			PrincipalID: link.PrincipalID,
			SubjectID:   link.SubjectID,
		}, true, nil
	}, nil
}

// ComposeBusinessSubjectLinks builds the B2B composition in one call: resolve
// the external identity to a business subject, then require that linked account
// to still be eligible now. Both steps keep their own failure meaning; a
// missing account is a denial, while a store failure remains an execution error.
//
// A B2C deployment must not use this function. It has no business subject to
// check, and requiring an account record would reintroduce exactly the
// Membership precondition B2C is required not to have.
func ComposeBusinessSubjectLinks(
	store decidedbinding.LinkStore,
	accounts legacyauthorization.SubjectStore,
	now func() time.Time,
) (SubjectLinkLookup, error) {
	resolved, err := NewResolvedSubjectLinks(store, now)
	if err != nil {
		return nil, err
	}
	return NewActiveLegacySubjectLinks(resolved, accounts, now)
}
