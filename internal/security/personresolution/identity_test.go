package personresolution_test

import (
	"context"
	"errors"
	"testing"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/personresolution"
)

// businessLink は、既存業務認可subjectまで届く結び付けである。
func businessLink(subjectID string) decidedbinding.Link {
	return decidedbinding.Link{
		ExternalIdentity: decidedbinding.ExternalIdentity{
			ProviderID: "corporate-idp",
			Issuer:     "https://idp.example.invalid/tenant-a",
			Subject:    "oidc-employee-7",
		},
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   subjectID,
	}
}

// countingLinkStore は、呼ばれた回数を数える。它で「B2Cの経路が人物の保存先を
// 読まない」ことを、返回值ではなく観察で確かめる。
type countingLinkStore struct {
	links []decidedbinding.PersonLink
	err   error
	calls int
}

func (s *countingLinkStore) FindBySubject(_ context.Context, subject decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	var out []decidedbinding.PersonLink
	for _, link := range s.links {
		if link.Subject == subject {
			out = append(out, link)
		}
	}
	return out, nil
}

// countingDirectory は、呼ばれた回数を数えるディレクトリである。
type countingDirectory struct {
	ids   map[string]bool
	err   error
	calls int
}

func (d *countingDirectory) PersonIDs(context.Context) (map[string]bool, error) {
	d.calls++
	if d.err != nil {
		return nil, d.err
	}
	out := make(map[string]bool, len(d.ids))
	for id := range d.ids {
		out[id] = true
	}
	return out, nil
}

// IR-01: 業務subjectまで届く結び付きは、人物まで解決される。
// IR-02: principal-only の結び付きは拒否であり、人物の保存先もディレクトリも読まない。
// IR-03: 人物の結び付きが無い。
// IR-04: 人物の結び付けはあるが、組織モデルに実在しない。
// IR-05: 保存先の障害は実行エラーであり、拒否ではない。
func TestResolveLinkDecidesFromTheIdentityLinkToTheOrganizationPerson(t *testing.T) {
	cases := []struct {
		id          string
		name        string
		link        decidedbinding.Link
		personLinks []decidedbinding.PersonLink
		directory   map[string]bool
		wantOutcome personresolution.Outcome
		wantReason  string
		wantPerson  string
		wantErr     bool
		wantStores  int
		wantDirs    int
	}{
		{
			id:          "IR-01",
			name:        "業務subjectの結び付きと実在する人物",
			link:        businessLink("subject-order-editor"),
			personLinks: []decidedbinding.PersonLink{current("person-0042")},
			directory:   map[string]bool{"person-0042": true},
			wantOutcome: personresolution.OutcomeResolved,
			wantPerson:  "person-0042",
			wantStores:  1,
			wantDirs:    1,
		},
		{
			id:          "IR-02",
			name:        "principal-onlyの消費者",
			link:        decidedbinding.Link{Scope: decidedbinding.ScopePrincipalOnly, PrincipalID: "principal-consumer-3"},
			directory:   map[string]bool{"person-0042": true},
			wantOutcome: personresolution.OutcomeDenied,
			wantReason:  personresolution.ReasonNoBusinessSubject,
			wantStores:  0,
			wantDirs:    0,
		},
		{
			id:          "IR-03",
			name:        "人物の結び付きが無い",
			link:        businessLink("subject-order-editor"),
			directory:   map[string]bool{"person-0042": true},
			wantOutcome: personresolution.OutcomeDenied,
			wantReason:  personresolution.ReasonUnknownSubject,
			wantStores:  1,
			wantDirs:    0,
		},
		{
			id:          "IR-04",
			name:        "人物が組織モデルに実在しない",
			link:        businessLink("subject-order-editor"),
			personLinks: []decidedbinding.PersonLink{current("person-0042")},
			directory:   map[string]bool{"person-9999": true},
			wantOutcome: personresolution.OutcomeDenied,
			wantReason:  personresolution.ReasonPersonNotFound,
			wantStores:  1,
			wantDirs:    1,
		},
	}

	for _, tt := range cases {
		t.Run(tt.id+" "+tt.name, func(t *testing.T) {
			links := &countingLinkStore{links: tt.personLinks}
			dir := &countingDirectory{ids: tt.directory}
			resolver := personresolution.IdentityResolver{
				Links:     links,
				Directory: dir,
				Now:       clock(now),
			}
			result, err := resolver.ResolveLink(context.Background(), tt.link)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an execution error")
				}
				return
			}
			if err != nil {
				t.Fatalf("a decision must not surface as an execution error: %v", err)
			}
			if result.Outcome != tt.wantOutcome {
				t.Fatalf("outcome=%q want=%q", result.Outcome, tt.wantOutcome)
			}
			if result.Reason != tt.wantReason {
				t.Fatalf("reason=%q want=%q", result.Reason, tt.wantReason)
			}
			if result.PersonID != tt.wantPerson {
				t.Fatalf("person=%q want=%q", result.PersonID, tt.wantPerson)
			}
			if links.calls != tt.wantStores {
				t.Fatalf("person link store calls=%d want=%d", links.calls, tt.wantStores)
			}
			if dir.calls != tt.wantDirs {
				t.Fatalf("directory calls=%d want=%d", dir.calls, tt.wantDirs)
			}
		})
	}
}

// IR-05: 保存先の障害は実行エラーとして残す。障害を「その人は組織に居ない」
// という業務判断へ化けてはならない。
func TestResolveLinkKeepsStoreFailuresAsExecutionErrors(t *testing.T) {
	failure := errors.New("the person link store is unavailable")
	links := &countingLinkStore{err: failure}
	resolver := personresolution.IdentityResolver{
		Links:     links,
		Directory: &countingDirectory{ids: map[string]bool{"person-0042": true}},
		Now:       clock(now),
	}
	result, err := resolver.ResolveLink(context.Background(), businessLink("subject-order-editor"))
	if err == nil {
		t.Fatal("a store failure must remain an execution error")
	}
	if result.Outcome == personresolution.OutcomeDenied {
		t.Fatal("a store failure must not become a business denial")
	}
	if !errors.Is(err, failure) {
		t.Fatalf("err=%v must wrap the store failure", err)
	}
}

// IR-05b: ディレクトリ（組織Data）の障害も実行エラーである。
func TestResolveLinkKeepsDirectoryFailuresAsExecutionErrors(t *testing.T) {
	failure := errors.New("the organization directory is unavailable")
	resolver := personresolution.IdentityResolver{
		Links:     &countingLinkStore{links: []decidedbinding.PersonLink{current("person-0042")}},
		Directory: &countingDirectory{err: failure},
		Now:       clock(now),
	}
	result, err := resolver.ResolveLink(context.Background(), businessLink("subject-order-editor"))
	if err == nil {
		t.Fatal("a directory failure must remain an execution error")
	}
	if result.Outcome == personresolution.OutcomeDenied {
		t.Fatal("a directory failure must not become a business denial")
	}
	if !errors.Is(err, failure) {
		t.Fatalf("err=%v must wrap the directory failure", err)
	}
}

// IR-06: 業務subjectを名乗るのにsubjectを持たない結び付きは、記録の不整合であり
// 拒否ではない。拒否に丸めると、壊れた記録が「その人は居ない」に化ける。
func TestResolveLinkRefusesAnInconsistentBusinessSubjectLink(t *testing.T) {
	links := &countingLinkStore{links: []decidedbinding.PersonLink{current("person-0042")}}
	resolver := personresolution.IdentityResolver{
		Links:     links,
		Directory: &countingDirectory{ids: map[string]bool{"person-0042": true}},
		Now:       clock(now),
	}
	broken := businessLink("")
	result, err := resolver.ResolveLink(context.Background(), broken)
	if err == nil {
		t.Fatal("an inconsistent link must remain an execution error")
	}
	if result.Outcome == personresolution.OutcomeDenied {
		t.Fatal("an inconsistent link must not become a business denial")
	}
}

// IR-07: 構成の不備は、保存先を読む前に実行エラーとして現れる。
func TestResolveLinkRefusesAnUnwiredResolver(t *testing.T) {
	broken := businessLink("subject-order-editor")
	cases := []struct {
		name     string
		resolver personresolution.IdentityResolver
	}{
		{
			name:     "人物の保存先が無い",
			resolver: personresolution.IdentityResolver{Directory: &countingDirectory{}, Now: clock(now)},
		},
		{
			name:     "ディレクトリが無い",
			resolver: personresolution.IdentityResolver{Links: &countingLinkStore{}, Now: clock(now)},
		},
		{
			name:     "時計が無い",
			resolver: personresolution.IdentityResolver{Links: &countingLinkStore{}, Directory: &countingDirectory{}},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.resolver.ResolveLink(context.Background(), broken); err == nil {
				t.Fatal("an unwired resolver must refuse")
			}
		})
	}
}

// IR-08: context が無い時は、保存先を読む前に拒否する。
func TestResolveLinkRefusesWithoutAContext(t *testing.T) {
	links := &countingLinkStore{links: []decidedbinding.PersonLink{current("person-0042")}}
	resolver := personresolution.IdentityResolver{
		Links:     links,
		Directory: &countingDirectory{ids: map[string]bool{"person-0042": true}},
		Now:       clock(now),
	}
	//nolint:staticcheck // 引数にnilを渡さないことを確かめる試験。
	if _, err := resolver.ResolveLink(nil, businessLink("subject-order-editor")); err == nil {
		t.Fatal("a resolver without a context must refuse")
	}
	if links.calls != 0 {
		t.Fatalf("person link store calls=%d want=0", links.calls)
	}
}

// 解決の結果は人物識別子だけを運ぶ。所属・役職・権限を読む余地を残さない。
func TestResolveLinkResultCarriesNoAuthority(t *testing.T) {
	resolver := personresolution.IdentityResolver{
		Links:     &countingLinkStore{links: []decidedbinding.PersonLink{current("person-0042")}},
		Directory: &countingDirectory{ids: map[string]bool{"person-0042": true}},
		Now:       clock(now),
	}
	result, err := resolver.ResolveLink(context.Background(), businessLink("subject-order-editor"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != personresolution.OutcomeResolved || result.PersonID != "person-0042" {
		t.Fatalf("result=%#v", result)
	}
	// Result には outcome / reason / person_id しか無い。所属や権限の項目を
	// 足す本题は、この型から読むようにしない。
	if result.Reason != "" {
		t.Fatalf("a resolved result must not carry a denial reason: %q", result.Reason)
	}
}
