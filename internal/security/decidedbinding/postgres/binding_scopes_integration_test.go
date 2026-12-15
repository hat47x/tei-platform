package postgres

import (
	"context"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
)

func linkRequest(issuer, subject, principal string) decidedbinding.LinkProvisionRequest {
	return decidedbinding.LinkProvisionRequest{
		External:    decidedbinding.ExternalIdentity{ProviderID: "corp-idp", Issuer: issuer, Subject: subject},
		PrincipalID: principal,
		Scope:       decidedbinding.ScopePrincipalOnly,
		Actor:       "hr-sync-job",
		Basis:       "transfer-scope",
	}
}

// The same identifier string used under another organization scope (issuer) and
// as an authorization subject of the person binding is a different key each
// time. None of them may collide, refuse, or revoke another.
func TestSameIdentifierInAnotherScopeOrUseDoesNotCollide(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	const shared = "shared-0001"

	for _, request := range []decidedbinding.LinkProvisionRequest{
		linkRequest("https://idp.example.test/org-a", shared, "principal-a"),
		linkRequest("https://idp.example.test/org-b", shared, "principal-b"),
	} {
		result, err := decidedbinding.ProvisionLink(ctx, provider, request, clock(at))
		if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
			t.Fatalf("%s: %#v err=%v", request.External.Issuer, result, err)
		}
	}
	personSubject := decidedbinding.Subject{Kind: decidedbinding.SubjectAuthorization, ID: shared}
	result, err := decidedbinding.ProvisionPerson(ctx, provider, decidedbinding.PersonProvisionRequest{
		Subject: personSubject, PersonID: "person-shared", Actor: "hr-sync-job", Basis: "personnel-record-1",
	}, clock(at))
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("the same string as a person subject collided with a link: %#v err=%v", result, err)
	}

	want := map[string]string{"https://idp.example.test/org-a": "principal-a", "https://idp.example.test/org-b": "principal-b"}
	for issuer, principal := range want {
		resolution, err := decidedbinding.ResolveLink(ctx, provider,
			decidedbinding.ExternalIdentity{ProviderID: "corp-idp", Issuer: issuer, Subject: shared}, clock(at))
		if err != nil || !resolution.Linked() || resolution.Link.PrincipalID != principal {
			t.Fatalf("%s resolved to %#v err=%v, want %s", issuer, resolution, err, principal)
		}
	}

	// Revoking one scope leaves the other scope and the person binding alone.
	outcome, err := decidedbinding.RevokeLink(ctx, provider, decidedbinding.LinkRevokeRequest{
		External:    decidedbinding.ExternalIdentity{ProviderID: "corp-idp", Issuer: "https://idp.example.test/org-a", Subject: shared},
		PrincipalID: "principal-a", Actor: "admin-1", Basis: "leaver-1",
	})
	if err != nil || outcome != decidedbinding.RevokeRevoked {
		t.Fatalf("revoke: %v err=%v", outcome, err)
	}
	gone, err := decidedbinding.ResolveLink(ctx, provider,
		decidedbinding.ExternalIdentity{ProviderID: "corp-idp", Issuer: "https://idp.example.test/org-a", Subject: shared}, clock(at))
	if err != nil || gone.Linked() {
		t.Fatalf("the revoked scope still resolves: %#v err=%v", gone, err)
	}
	kept, err := decidedbinding.ResolveLink(ctx, provider,
		decidedbinding.ExternalIdentity{ProviderID: "corp-idp", Issuer: "https://idp.example.test/org-b", Subject: shared}, clock(at))
	if err != nil || !kept.Linked() || kept.Link.PrincipalID != "principal-b" {
		t.Fatalf("revoking org-a changed org-b: %#v err=%v", kept, err)
	}
	person, err := decidedbinding.ResolvePerson(ctx, provider, personSubject, clock(at))
	if err != nil || !person.Linked() || person.Link.PersonID != "person-shared" {
		t.Fatalf("revoking a link changed the person binding: %#v err=%v", person, err)
	}
}

// A business subject reached through a link and its person binding are two
// decisions about one subject. A competing second decision is refused in its
// own use, and revoking one never revokes the other.
func TestCompetingBindingsOfOneSubjectStaySeparate(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	external := decidedbinding.ExternalIdentity{ProviderID: "corp-idp", Issuer: "https://idp.example.test/org-a", Subject: "ext-7"}

	linkResult, err := decidedbinding.ProvisionLink(ctx, provider, decidedbinding.LinkProvisionRequest{
		External: external, PrincipalID: "principal-7", Scope: decidedbinding.ScopeBusinessSubject,
		SubjectID: "subject-7", Actor: "hr-sync-job", Basis: "transfer-7",
	}, clock(at))
	if err != nil || linkResult.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("link: %#v err=%v", linkResult, err)
	}
	subject, err := decidedbinding.SubjectFromIdentityLink(linkResult.Link)
	if err != nil {
		t.Fatal(err)
	}
	person := func(personID string) decidedbinding.PersonProvisionResult {
		result, err := decidedbinding.ProvisionPerson(ctx, provider, decidedbinding.PersonProvisionRequest{
			Subject: subject, PersonID: personID, Actor: "hr-sync-job", Basis: "personnel-" + personID,
		}, clock(at))
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if got := person("person-1"); got.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("first person: %#v", got)
	}
	if got := person("person-2"); got.Outcome != decidedbinding.ProvisionRefused || got.Reason != decidedbinding.RefusalReasonDuplicate {
		t.Fatalf("a competing person binding must be refused: %#v", got)
	}
	again, err := decidedbinding.ProvisionLink(ctx, provider, decidedbinding.LinkProvisionRequest{
		External: external, PrincipalID: "principal-other", Scope: decidedbinding.ScopePrincipalOnly,
		Actor: "hr-sync-job", Basis: "transfer-8",
	}, clock(at))
	if err != nil || again.Outcome != decidedbinding.ProvisionRefused {
		t.Fatalf("a competing link must be refused: %#v err=%v", again, err)
	}
	resolved, err := decidedbinding.ResolvePerson(ctx, provider, subject, clock(at))
	if err != nil || resolved.Link.PersonID != "person-1" {
		t.Fatalf("the refused decision changed the current person: %#v err=%v", resolved, err)
	}

	// Revoking the person binding frees only that use; the link stays current.
	if outcome, err := decidedbinding.RevokePerson(ctx, provider, subject, "person-1", "admin-1", "rehire-1"); err != nil || outcome != decidedbinding.RevokeRevoked {
		t.Fatalf("revoke person: %v err=%v", outcome, err)
	}
	if got := person("person-2"); got.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("the slot must be free after revocation: %#v", got)
	}
	link, err := decidedbinding.ResolveLink(ctx, provider, external, clock(at))
	if err != nil || !link.Linked() || link.Link.PrincipalID != "principal-7" {
		t.Fatalf("revoking the person binding changed the link: %#v err=%v", link, err)
	}
	current, err := decidedbinding.ResolvePerson(ctx, provider, subject, clock(at))
	if err != nil || current.Link.PersonID != "person-2" {
		t.Fatalf("person after re-decision: %#v err=%v", current, err)
	}
	var rows, revoked int
	if err := provider.Pool.QueryRow(ctx,
		"SELECT count(*), count(*) FILTER (WHERE revoked) FROM "+provider.PersonTableName()).Scan(&rows, &revoked); err != nil {
		t.Fatal(err)
	}
	if rows != 2 || revoked != 1 {
		t.Fatalf("person history rows=%d revoked=%d, want 2 and 1", rows, revoked)
	}
}

// Rows written in the layout both tables have always had, with revoked history
// beside a current row, read back through the merged component without a
// unique-key collision, and applying the declaration again changes nothing.
func TestOldRecordsReadBackAndRepeatedDeclarationLeavesThemUnchanged(t *testing.T) {
	// The tables come from the pre-merge declaration; only then is SchemaSQL applied.
	provider := openEmptyProvider(t)
	applyOldSchema(t, provider)
	ctx := context.Background()
	at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	recorded := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	external := decidedbinding.ExternalIdentity{ProviderID: "corp-idp", Issuer: "https://idp.example.test/org-a", Subject: "old-ext"}

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := provider.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	insertLink := func(principal, scope, businessSubject string, revoked bool) {
		exec(`INSERT INTO `+provider.LinkTableName()+`
			(provider_id, issuer, subject, principal_id, scope, business_subject, revoked,
			 recorded_by, recorded_basis, recorded_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,'legacy-import','legacy-basis',$8)`,
			external.ProviderID, external.Issuer, external.Subject, principal, scope, businessSubject, revoked, recorded)
	}
	insertPerson := func(person string, revoked bool) {
		exec(`INSERT INTO `+provider.PersonTableName()+`
			(subject_kind, subject_id, person_id, revoked, recorded_by, recorded_basis, recorded_at)
			VALUES ('authorization-subject','old-ext',$1,$2,'legacy-import','legacy-basis',$3)`,
			person, revoked, recorded)
	}
	// Two revoked generations and one current row, in both tables, under one key.
	insertLink("old-principal-1", "principal-only", "", true)
	insertLink("old-principal-2", "business-subject", "old-subject-2", true)
	insertLink("old-principal-3", "business-subject", "old-subject-3", false)
	insertPerson("person-a", true)
	insertPerson("person-b", true)
	insertPerson("person-c", false)

	// A second current row under the same key is still refused by the key.
	if _, err := provider.Pool.Exec(ctx, `INSERT INTO `+provider.LinkTableName()+`
		(provider_id, issuer, subject, principal_id, scope, business_subject, recorded_by, recorded_basis, recorded_at)
		VALUES ($1,$2,$3,'old-principal-4','principal-only','','legacy-import','legacy-basis',$4)`,
		external.ProviderID, external.Issuer, external.Subject, recorded); err == nil {
		t.Fatal("a second current link row was accepted")
	}

	readBack := func() (string, string, [4]int) {
		link, err := decidedbinding.ResolveLink(ctx, provider, external, clock(at))
		if err != nil || !link.Linked() {
			t.Fatalf("old link: %#v err=%v", link, err)
		}
		person, err := decidedbinding.ResolvePerson(ctx, provider,
			decidedbinding.Subject{Kind: decidedbinding.SubjectAuthorization, ID: "old-ext"}, clock(at))
		if err != nil || !person.Linked() {
			t.Fatalf("old person: %#v err=%v", person, err)
		}
		var counts [4]int
		if err := provider.Pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM `+provider.LinkTableName()+`),
			(SELECT count(*) FILTER (WHERE revoked) FROM `+provider.LinkTableName()+`),
			(SELECT count(*) FROM `+provider.PersonTableName()+`),
			(SELECT count(*) FILTER (WHERE revoked) FROM `+provider.PersonTableName()+`)`).
			Scan(&counts[0], &counts[1], &counts[2], &counts[3]); err != nil {
			t.Fatal(err)
		}
		return link.Link.PrincipalID + "/" + link.Link.SubjectID, person.Link.PersonID, counts
	}
	gotLink, gotPerson, counts := readBack()
	if gotLink != "old-principal-3/old-subject-3" || gotPerson != "person-c" || counts != [4]int{3, 2, 3, 2} {
		t.Fatalf("read back %q %q %v", gotLink, gotPerson, counts)
	}
	for range 2 {
		for _, statement := range provider.SchemaSQL() {
			exec(statement)
		}
		again, againPerson, againCounts := readBack()
		if again != gotLink || againPerson != gotPerson || againCounts != counts {
			t.Fatalf("declaring the tables again changed the records: %q %q %v", again, againPerson, againCounts)
		}
	}
}
