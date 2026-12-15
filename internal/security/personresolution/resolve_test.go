package personresolution_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/orgperson"
	"tei/internal/security/personresolution"
)

type linkStoreFunc func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error)

func (f linkStoreFunc) FindBySubject(ctx context.Context, subject decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
	return f(ctx, subject)
}

type directoryFunc func(context.Context) (map[string]bool, error)

func (f directoryFunc) PersonIDs(ctx context.Context) (map[string]bool, error) { return f(ctx) }

func directory(ids ...string) directoryFunc {
	return func(context.Context) (map[string]bool, error) {
		out := make(map[string]bool, len(ids))
		for _, id := range ids {
			out[id] = true
		}
		return out, nil
	}
}

func linksIn(links ...decidedbinding.PersonLink) linkStoreFunc {
	return func(_ context.Context, subject decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		var out []decidedbinding.PersonLink
		for _, link := range links {
			if link.Subject == subject {
				out = append(out, link)
			}
		}
		return out, nil
	}
}

func clock(at time.Time) func() time.Time { return func() time.Time { return at } }

var (
	now     = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	subject = decidedbinding.Subject{Kind: decidedbinding.SubjectAuthorization, ID: "subject-order-editor"}
	other   = decidedbinding.Subject{Kind: decidedbinding.SubjectAuthorization, ID: "subject-viewer"}
)

func current(personID string) decidedbinding.PersonLink {
	return decidedbinding.PersonLink{Subject: subject, PersonID: personID}
}

// The whole point: a link that resolves but names a person who is not in the
// organization is denied. Resolving alone would have handed an empty person
// forward.
func TestResolveRequiresBothALinkAndARealPerson(t *testing.T) {
	resolver := personresolution.Resolver{
		Links:     linksIn(current("person-0042")),
		Directory: directory("person-0042"),
		Now:       clock(now),
	}
	result, err := resolver.Resolve(context.Background(), subject)
	if err != nil {
		t.Fatalf("a resolvable person must not error: %v", err)
	}
	if !result.Resolved() || result.PersonID != "person-0042" {
		t.Fatalf("result=%#v", result)
	}

	// The link exists; the person does not.
	missing := personresolution.Resolver{
		Links:     linksIn(current("person-deleted")),
		Directory: directory("person-0042"),
		Now:       clock(now),
	}
	result, err = missing.Resolve(context.Background(), subject)
	if err != nil {
		t.Fatalf("an absent person must be a denial, not an error: %v", err)
	}
	if result.Outcome != personresolution.OutcomeDenied || result.Reason != personresolution.ReasonPersonNotFound {
		t.Fatalf("result=%#v", result)
	}
	if result.PersonID != "" {
		t.Fatalf("a denied resolution leaked a person identity: %q", result.PersonID)
	}
}

// A subject with no current link is denied without asking the directory at all:
// there is nobody whose existence could be checked.
func TestResolveDoesNotCheckTheDirectoryWithoutALink(t *testing.T) {
	directoryRead := 0
	resolver := personresolution.Resolver{
		Links: linksIn(), // no links at all
		Directory: directoryFunc(func(context.Context) (map[string]bool, error) {
			directoryRead++
			return map[string]bool{"person-0042": true}, nil
		}),
		Now: clock(now),
	}
	result, err := resolver.Resolve(context.Background(), subject)
	if err != nil {
		t.Fatalf("absence of a link must not error: %v", err)
	}
	if result.Outcome != personresolution.OutcomeDenied || result.Reason != personresolution.ReasonUnknownSubject {
		t.Fatalf("result=%#v", result)
	}
	if directoryRead != 0 {
		t.Fatalf("the directory was read without a resolved person: %d", directoryRead)
	}
}

// The two failures are distinguishable to an operator but both are denials,
// and neither is an execution error.
func TestResolveDistinguishesTheTwoDenialsForOperators(t *testing.T) {
	cases := []struct {
		name      string
		links     linkStoreFunc
		directory orgperson.Directory
		want      string
	}{
		{
			name:      "結び付けが無い",
			links:     linksIn(),
			directory: directory("person-0042"),
			want:      personresolution.ReasonUnknownSubject,
		},
		{
			name:      "人物が組織に無い",
			links:     linksIn(current("person-gone")),
			directory: directory("person-0042"),
			want:      personresolution.ReasonPersonNotFound,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			resolver := personresolution.Resolver{Links: tt.links, Directory: tt.directory, Now: clock(now)}
			result, err := resolver.Resolve(context.Background(), subject)
			if err != nil {
				t.Fatalf("a denial must not be an execution error: %v", err)
			}
			if result.Outcome != personresolution.OutcomeDenied {
				t.Fatalf("result=%#v", result)
			}
			if result.Reason != tt.want {
				t.Fatalf("reason=%q want=%q", result.Reason, tt.want)
			}
		})
	}
}

// An expired or revoked link behaves like no link: the person is not current.
func TestResolveTreatsExpiredAndRevokedAsUnknown(t *testing.T) {
	expired := decidedbinding.PersonLink{Subject: subject, PersonID: "person-0042", NotAfter: now}
	revoked := decidedbinding.PersonLink{Subject: subject, PersonID: "person-0042", Revoked: true}
	for name, link := range map[string]decidedbinding.PersonLink{"期限ちょうど": expired, "失効": revoked} {
		t.Run(name, func(t *testing.T) {
			dirRead := 0
			resolver := personresolution.Resolver{
				Links: linksIn(link),
				Directory: directoryFunc(func(context.Context) (map[string]bool, error) {
					dirRead++
					return map[string]bool{"person-0042": true}, nil
				}),
				Now: clock(now),
			}
			result, err := resolver.Resolve(context.Background(), subject)
			if err != nil {
				t.Fatalf("err=%v", err)
			}
			if result.Outcome != personresolution.OutcomeDenied || result.Reason != personresolution.ReasonUnknownSubject {
				t.Fatalf("result=%#v", result)
			}
			if dirRead != 0 {
				t.Fatalf("the directory was read for a non-current link: %d", dirRead)
			}
		})
	}
}

// Store and directory failures are execution errors, never denials.
func TestResolveKeepsFailuresAsExecutionErrors(t *testing.T) {
	linkFailure := personresolution.Resolver{
		Links: linkStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
			return nil, errors.New("person link store unavailable")
		}),
		Directory: directory("person-0042"),
		Now:       clock(now),
	}
	result, err := linkFailure.Resolve(context.Background(), subject)
	if err == nil {
		t.Fatalf("a link store failure must be an execution error, got %#v", result)
	}
	if result.Outcome == personresolution.OutcomeDenied {
		t.Fatal("a link store failure must not be a denial")
	}

	directoryFailure := personresolution.Resolver{
		Links: linksIn(current("person-0042")),
		Directory: directoryFunc(func(context.Context) (map[string]bool, error) {
			return nil, errors.New("organization directory unavailable")
		}),
		Now: clock(now),
	}
	result, err = directoryFailure.Resolve(context.Background(), subject)
	if err == nil {
		t.Fatalf("a directory failure must be an execution error, got %#v", result)
	}
	if result.Reason == personresolution.ReasonPersonNotFound {
		t.Fatal("a directory failure must not be reported as an absent person")
	}
}

// Incomplete configuration fails closed, not on the first request.
func TestResolverRequiresConfiguration(t *testing.T) {
	good := personresolution.Resolver{
		Links:     linksIn(current("person-0042")),
		Directory: directory("person-0042"),
		Now:       clock(now),
	}
	cases := []struct {
		name     string
		resolver personresolution.Resolver
	}{
		{name: "Linksが無い", resolver: personresolution.Resolver{Directory: good.Directory, Now: good.Now}},
		{name: "Directoryが無い", resolver: personresolution.Resolver{Links: good.Links, Now: good.Now}},
		{name: "時計が無い", resolver: personresolution.Resolver{Links: good.Links, Directory: good.Directory}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.resolver.Resolve(context.Background(), subject); err == nil {
				t.Fatal("an incomplete resolver was accepted")
			}
		})
	}
	if _, err := good.Resolve(nil, subject); err == nil {
		t.Fatal("a missing context was accepted")
	}
}

// ResolveAll keeps the order and judges each subject independently: one denial
// does not stop the others.
func TestResolveAllKeepsOrderAndJudgesEachIndependently(t *testing.T) {
	resolver := personresolution.Resolver{
		Links: linksIn(
			decidedbinding.PersonLink{Subject: subject, PersonID: "person-0042"},
			decidedbinding.PersonLink{Subject: other, PersonID: "person-gone"},
		),
		Directory: directory("person-0042"),
		Now:       clock(now),
	}
	results, err := resolver.ResolveAll(context.Background(), []decidedbinding.Subject{other, subject})
	if err != nil {
		t.Fatalf("ResolveAll: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("results=%d want 2", len(results))
	}
	// Input order was [other, subject].
	if results[0].Outcome != personresolution.OutcomeDenied || results[0].Reason != personresolution.ReasonPersonNotFound {
		t.Fatalf("first result=%#v", results[0])
	}
	if results[1].Outcome != personresolution.OutcomeResolved || results[1].PersonID != "person-0042" {
		t.Fatalf("second result=%#v", results[1])
	}
}

// A store failure in the middle of a batch is an execution error for the whole
// call: a partial list would look like "these subjects have no person".
func TestResolveAllFailsWhollyOnAnExecutionError(t *testing.T) {
	calls := 0
	resolver := personresolution.Resolver{
		Links: linkStoreFunc(func(_ context.Context, s decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
			calls++
			if calls == 2 {
				return nil, errors.New("store went away")
			}
			return []decidedbinding.PersonLink{{Subject: s, PersonID: "person-0042"}}, nil
		}),
		Directory: directory("person-0042"),
		Now:       clock(now),
	}
	results, err := resolver.ResolveAll(context.Background(), []decidedbinding.Subject{subject, other})
	if err == nil {
		t.Fatalf("a mid-batch failure must be an execution error, got %#v", results)
	}
	if results != nil {
		t.Fatalf("a failed batch must not return partial results: %#v", results)
	}
}

// A person that exists is not a permission. The result carries only the
// identity, with no membership, role or grant to misread.
func TestResultCarriesNoAuthority(t *testing.T) {
	resolver := personresolution.Resolver{
		Links:     linksIn(current("person-0042")),
		Directory: directory("person-0042"),
		Now:       clock(now),
	}
	result, err := resolver.Resolve(context.Background(), subject)
	if err != nil {
		t.Fatal(err)
	}
	// Exactly two data fields: the outcome, the reason (empty when resolved) and
	// the person identity. There is no role, scope or grant field.
	if result.PersonID != "person-0042" || !result.Resolved() || result.Reason != "" {
		t.Fatalf("result=%#v", result)
	}
}
