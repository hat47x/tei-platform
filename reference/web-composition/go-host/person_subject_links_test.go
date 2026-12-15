package webcomposition

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/legacyauth"
	"tei/internal/security/orgperson"
)

type personLinkStoreFunc func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error)

func (f personLinkStoreFunc) FindBySubject(ctx context.Context, subject decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
	return f(ctx, subject)
}

type orgDirectoryFunc func(context.Context) (map[string]bool, error)

func (f orgDirectoryFunc) PersonIDs(ctx context.Context) (map[string]bool, error) { return f(ctx) }

var (
	// employeeExternal は、外部IdPが確認したB2Bの従業員である。
	employeeExternal = ExternalSubject{
		ProviderID: "corporate-idp",
		Issuer:     "https://idp.example.invalid/tenant-a",
		Subject:    "oidc-employee-7",
	}
	employeeSubject = decidedbinding.Subject{Kind: decidedbinding.SubjectAuthorization, ID: "subject-order-editor"}
)

func employeeIdentityLink() decidedbinding.Link {
	return decidedbinding.Link{
		ExternalIdentity: decidedbinding.ExternalIdentity{
			ProviderID: employeeExternal.ProviderID,
			Issuer:     employeeExternal.Issuer,
			Subject:    employeeExternal.Subject,
		},
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   "subject-order-editor",
	}
}

func consumerIdentityLink() decidedbinding.Link {
	return decidedbinding.Link{
		ExternalIdentity: decidedbinding.ExternalIdentity{
			ProviderID: employeeExternal.ProviderID,
			Issuer:     employeeExternal.Issuer,
			Subject:    employeeExternal.Subject,
		},
		PrincipalID: "principal-consumer-3",
		Scope:       decidedbinding.ScopePrincipalOnly,
	}
}

// PS-01: 組織Personの実在が確認できた従業員は、既存の業務subjectへ届く。
// PS-02: 人物の結び付きが無い。
// PS-03: 人物の結び付けはあるが、組織モデルに実在しない（退職・誤登録）。
// PS-04: B2Cの消費者は業務subjectを得ず、人物の保存先もディレクトリも読まない。
// PS-05: 結び付きが無い。
func TestPersonResolvedSubjectLinksRequireAPersonInTheOrganizationModel(t *testing.T) {
	fixedNow := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)

	cases := []struct {
		id          string
		name        string
		links       []decidedbinding.Link
		personLinks []decidedbinding.PersonLink
		directory   map[string]bool
		wantFound   bool
		wantLink    SubjectLink
		wantStores  int
		wantDirs    int
	}{
		{
			id:          "PS-01",
			name:        "組織Personの実在が確認できた従業員",
			links:       []decidedbinding.Link{employeeIdentityLink()},
			personLinks: []decidedbinding.PersonLink{{Subject: employeeSubject, PersonID: "person-0042"}},
			directory:   map[string]bool{"person-0042": true},
			wantFound:   true,
			wantLink:    SubjectLink{PrincipalID: "principal-employee-7", SubjectID: "subject-order-editor"},
			wantStores:  1,
			wantDirs:    1,
		},
		{
			id:         "PS-02",
			name:       "人物の結び付きが無い",
			links:      []decidedbinding.Link{employeeIdentityLink()},
			directory:  map[string]bool{"person-0042": true},
			wantFound:  false,
			wantStores: 1,
			wantDirs:   0,
		},
		{
			id:          "PS-03",
			name:        "人物が組織モデルに実在しない",
			links:       []decidedbinding.Link{employeeIdentityLink()},
			personLinks: []decidedbinding.PersonLink{{Subject: employeeSubject, PersonID: "person-0042"}},
			directory:   map[string]bool{"person-9999": true},
			wantFound:   false,
			wantStores:  1,
			wantDirs:    1,
		},
		{
			id:         "PS-04",
			name:       "B2Cの消費者は人物の保存先へ到達しない",
			links:      []decidedbinding.Link{consumerIdentityLink()},
			directory:  map[string]bool{"person-0042": true},
			wantFound:  false,
			wantStores: 0,
			wantDirs:   0,
		},
		{
			id:        "PS-05",
			name:      "結び付きが無い",
			links:     nil,
			wantFound: false,
		},
	}

	for _, tt := range cases {
		t.Run(tt.id+" "+tt.name, func(t *testing.T) {
			stores := 0
			dirs := 0
			store := identityLinkStoreFunc(func(_ context.Context, _ decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
				return tt.links, nil
			})
			personStore := personLinkStoreFunc(func(_ context.Context, _ decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
				stores++
				return tt.personLinks, nil
			})
			directory := orgDirectoryFunc(func(context.Context) (map[string]bool, error) {
				dirs++
				out := make(map[string]bool, len(tt.directory))
				for id := range tt.directory {
					out[id] = true
				}
				return out, nil
			})

			lookup, err := NewPersonResolvedSubjectLinks(store, personStore, directory, func() time.Time { return fixedNow })
			if err != nil {
				t.Fatal(err)
			}
			link, found, err := lookup(context.Background(), employeeExternal)
			if err != nil {
				t.Fatalf("a decision must not surface as an execution error: %v", err)
			}
			if found != tt.wantFound {
				t.Fatalf("found=%v want=%v", found, tt.wantFound)
			}
			if tt.wantFound && link != tt.wantLink {
				t.Fatalf("link=%+v want=%+v", link, tt.wantLink)
			}
			if !tt.wantFound && link != (SubjectLink{}) {
				t.Fatalf("a rejected identity must not leak a link: %+v", link)
			}
			if stores != tt.wantStores {
				t.Fatalf("person link store calls=%d want=%d", stores, tt.wantStores)
			}
			if dirs != tt.wantDirs {
				t.Fatalf("directory calls=%d want=%d", dirs, tt.wantDirs)
			}
		})
	}
}

// PS-06: 保存先の障害は実行エラーとして残る。「この人は組織に居ない」という
// 業務判断へ化けてはならない。
func TestPersonResolvedSubjectLinksKeepStoreFailuresAsExecutionErrors(t *testing.T) {
	fixedNow := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	failure := errors.New("the organization directory is unavailable")

	store := identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return []decidedbinding.Link{employeeIdentityLink()}, nil
	})
	personStore := personLinkStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		return []decidedbinding.PersonLink{{Subject: employeeSubject, PersonID: "person-0042"}}, nil
	})
	directory := orgDirectoryFunc(func(context.Context) (map[string]bool, error) {
		return nil, failure
	})

	lookup, err := NewPersonResolvedSubjectLinks(store, personStore, directory, func() time.Time { return fixedNow })
	if err != nil {
		t.Fatal(err)
	}
	_, found, err := lookup(context.Background(), employeeExternal)
	if err == nil {
		t.Fatal("a directory failure must remain an execution error")
	}
	if found {
		t.Fatal("a directory failure must not produce a link")
	}
	if !errors.Is(err, failure) {
		t.Fatalf("err=%v must wrap the directory failure", err)
	}
}

// PS-07: 構成の不備は、要求を処理する前に拒否する。依存の欠落を「見つからない」
// にしてしまわない。
func TestPersonResolvedSubjectLinksRefuseAnUnwiredComposition(t *testing.T) {
	fixedNow := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	store := identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return nil, nil
	})
	personStore := personLinkStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		return nil, nil
	})
	directory := orgDirectoryFunc(func(context.Context) (map[string]bool, error) {
		return map[string]bool{}, nil
	})

	cases := []struct {
		name      string
		store     decidedbinding.LinkStore
		links     decidedbinding.PersonStore
		directory orgperson.Directory
		now       func() time.Time
	}{
		{name: "結び付けの保存先が無い", links: personStore, directory: directory, now: func() time.Time { return fixedNow }},
		{name: "人物の保存先が無い", store: store, directory: directory, now: func() time.Time { return fixedNow }},
		{name: "ディレクトリが無い", store: store, links: personStore, now: func() time.Time { return fixedNow }},
		{name: "時計が無い", store: store, links: personStore, directory: directory},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewPersonResolvedSubjectLinks(tt.store, tt.links, tt.directory, tt.now); err == nil {
				t.Fatal("an unwired composition must refuse")
			}
		})
	}
}

// PS-08: B2Bの一続きの合成は、人物が組織モデルに居ないsubjectを、勘定が有効でも
// 認可へ通さない。人物のゲートは勘定の有効性より前に効く。
func TestComposeBusinessSubjectLinksWithPersonStopsAtTheMissingPerson(t *testing.T) {
	fixedNow := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	store := identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return []decidedbinding.Link{employeeIdentityLink()}, nil
	})
	personStore := personLinkStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		return []decidedbinding.PersonLink{{Subject: employeeSubject, PersonID: "person-0042"}}, nil
	})
	directory := orgDirectoryFunc(func(context.Context) (map[string]bool, error) {
		// 人物は組織モデルに居ない。しかし勘定は有効である。
		return map[string]bool{"person-9999": true}, nil
	})
	accounts := legacyAccountFunc(func(_ context.Context, subject string) (legacyauth.User, bool, error) {
		return legacyauth.User{SubjectID: subject}, true, nil
	})

	lookup, err := ComposeBusinessSubjectLinksWithPerson(store, personStore, directory, accounts, func() time.Time { return fixedNow })
	if err != nil {
		t.Fatal(err)
	}
	link, found, err := lookup(context.Background(), employeeExternal)
	if err != nil {
		t.Fatalf("a decision must not surface as an execution error: %v", err)
	}
	if found {
		t.Fatalf("a subject whose person is gone must not reach authorization: %+v", link)
	}
}

// PS-09: 人物が実在し、勘定も有効なら、既存の業務subjectへ届く。
func TestComposeBusinessSubjectLinksWithPersonReachesTheBusinessSubject(t *testing.T) {
	fixedNow := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	store := identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return []decidedbinding.Link{employeeIdentityLink()}, nil
	})
	personStore := personLinkStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		return []decidedbinding.PersonLink{{Subject: employeeSubject, PersonID: "person-0042"}}, nil
	})
	directory := orgDirectoryFunc(func(context.Context) (map[string]bool, error) {
		return map[string]bool{"person-0042": true}, nil
	})
	accounts := legacyAccountFunc(func(_ context.Context, subject string) (legacyauth.User, bool, error) {
		return legacyauth.User{SubjectID: subject}, true, nil
	})

	lookup, err := ComposeBusinessSubjectLinksWithPerson(store, personStore, directory, accounts, func() time.Time { return fixedNow })
	if err != nil {
		t.Fatal(err)
	}
	link, found, err := lookup(context.Background(), employeeExternal)
	if err != nil {
		t.Fatalf("a decision must not surface as an execution error: %v", err)
	}
	want := SubjectLink{PrincipalID: "principal-employee-7", SubjectID: "subject-order-editor"}
	if !found || link != want {
		t.Fatalf("found=%v link=%+v want=%+v", found, link, want)
	}
}

// PS-10: B2Cの消費者は、この合成でも業務subjectを得ない。B2Cの経路に
// Membershipの前提を持ち込まない。
func TestComposeBusinessSubjectLinksWithPersonRefusesAConsumer(t *testing.T) {
	fixedNow := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	stores := 0
	store := identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return []decidedbinding.Link{consumerIdentityLink()}, nil
	})
	personStore := personLinkStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		stores++
		return nil, nil
	})
	directory := orgDirectoryFunc(func(context.Context) (map[string]bool, error) {
		return map[string]bool{"person-0042": true}, nil
	})
	accounts := legacyAccountFunc(func(context.Context, string) (legacyauth.User, bool, error) {
		return legacyauth.User{}, false, nil
	})

	lookup, err := ComposeBusinessSubjectLinksWithPerson(store, personStore, directory, accounts, func() time.Time { return fixedNow })
	if err != nil {
		t.Fatal(err)
	}
	_, found, err := lookup(context.Background(), employeeExternal)
	if err != nil {
		t.Fatalf("a decision must not surface as an execution error: %v", err)
	}
	if found {
		t.Fatal("a consumer must not receive a business subject")
	}
	if stores != 0 {
		t.Fatalf("person link store calls=%d want=0", stores)
	}
}
