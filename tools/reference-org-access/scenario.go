package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"tei/internal/security/identitylink/oidcjws"
)

// Scenario is the reproducible input of one reference run. It is a
// deployment fixture, not a TEI semantic source and not an authentication
// store.
type Scenario struct {
	Schema     string     `json:"schema"`
	Provider   string     `json:"provider"`
	Issuer     string     `json:"issuer"`
	ClientID   string     `json:"clientId"`
	Keys       []Key      `json:"keys"`
	AsOf       string     `json:"asOf"`
	Identities []Identity `json:"identities"`

	IdentityLinks    []IdentityLink   `json:"identityLinks"`
	PersonLinks      []PersonLink     `json:"personLinks"`
	Persons          []string         `json:"persons"`
	OrgUnits         []OrgUnit        `json:"orgUnits"`
	Memberships      []Membership     `json:"memberships"`
	Positions        []Position       `json:"positions"`
	Occupancies      []Occupancy      `json:"occupancies"`
	RoleAssignments  []RoleAssignment `json:"roleAssignments"`
	Responsibilities []Responsibility `json:"responsibilities"`
	Cases            []Case           `json:"cases"`
	Policies         []Policy         `json:"policies"`
	Delegations      []Delegation     `json:"delegations"`
	Requests         []Request        `json:"requests"`
}

type Key struct {
	Kid       string `json:"kid"`
	Alg       string `json:"alg"`
	PublicKey string `json:"publicKey"`
}

type Identity struct {
	Principal       string `json:"principal"`
	Token           string `json:"token"`
	HostVerified    bool   `json:"hostVerified"`
	Provider        string `json:"provider"`
	Issuer          string `json:"issuer"`
	ExternalSubject string `json:"externalSubject"`
}

type IdentityLink struct {
	Principal       string `json:"principal"`
	Provider        string `json:"provider"`
	Issuer          string `json:"issuer"`
	ExternalSubject string `json:"externalSubject"`
	Scope           string `json:"scope"`
	Subject         string `json:"subject"`
}

type PersonLink struct {
	Subject  string `json:"subject"`
	Person   string `json:"person"`
	NotAfter string `json:"notAfter"`
}

type OrgUnit struct {
	ID           string `json:"id"`
	SupervisorID string `json:"supervisor"`
}

type Period struct {
	From string  `json:"from"`
	To   *string `json:"to"`
}

type Membership struct {
	PersonID  string  `json:"person"`
	OrgUnitID string  `json:"unit"`
	From      string  `json:"from"`
	To        *string `json:"to"`
}

type Position struct {
	ID        string `json:"id"`
	OrgUnitID string `json:"unit"`
}

type Occupancy struct {
	PersonID   string  `json:"person"`
	PositionID string  `json:"position"`
	From       string  `json:"from"`
	To         *string `json:"to"`
}

type RoleAssignment struct {
	PersonID string  `json:"person"`
	RoleID   string  `json:"role"`
	From     string  `json:"from"`
	To       *string `json:"to"`
}

type Responsibility struct {
	PersonID  string  `json:"person"`
	OrgUnitID string  `json:"unit"`
	From      string  `json:"from"`
	To        *string `json:"to"`
}

type Case struct {
	ID            string `json:"id"`
	QuoteDigest   string `json:"quoteDigest"`
	Applicant     string `json:"applicant"`
	Tenant        string `json:"tenant"`
	AmountMinor   int64  `json:"amountMinor"`
	HandlingUnit  string `json:"handlingUnit"`
	PolicyVersion string `json:"policyVersion"`
}

type Policy struct {
	ID                    string   `json:"id"`
	RequiredRole          string   `json:"requiredRole"`
	IncludeResponsibility bool     `json:"includeResponsibility"`
	IncludeSupervisor     bool     `json:"includeSupervisor"`
	ExcludedRoles         []string `json:"excludedRoles"`
}

type Delegation struct {
	ID             string `json:"id"`
	Grantor        string `json:"grantor"`
	Agent          string `json:"agent"`
	Role           string `json:"role"`
	Action         string `json:"action"`
	CaseScope      string `json:"caseScope"`
	TenantScope    string `json:"tenantScope"`
	From           string `json:"from"`
	To             string `json:"to"`
	AmountCapMinor *int64 `json:"amountCapMinor"`
	Revoked        bool   `json:"revoked"`
}

type Request struct {
	ID                  string `json:"id"`
	Case                string `json:"case"`
	Actor               string `json:"actor"`
	Action              string `json:"action"`
	ExpectedQuoteDigest string `json:"expectedQuoteDigest"`
	Policy              string `json:"policy"`
	AsOf                string `json:"asOf"`
	Expect              Expect `json:"expect"`
}

type Expect struct {
	Outcome      string   `json:"outcome"`
	Reason       string   `json:"reason"`
	Basis        []string `json:"basis"`
	DelegationID string   `json:"delegationId"`
}

func loadScenario(path string) (Scenario, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Scenario{}, fmt.Errorf("read scenario: %w", err)
	}
	var scenario Scenario
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&scenario); err != nil {
		return Scenario{}, fmt.Errorf("decode scenario: %w", err)
	}
	if scenario.Schema != "tei.org-access.scenario/v0" {
		return Scenario{}, fmt.Errorf("scenario schema must be tei.org-access.scenario/v0")
	}
	if strings.TrimSpace(scenario.Provider) == "" || strings.TrimSpace(scenario.Issuer) == "" ||
		strings.TrimSpace(scenario.ClientID) == "" {
		return Scenario{}, fmt.Errorf("scenario provider, issuer and clientId are required")
	}
	if _, err := scenario.clock(); err != nil {
		return Scenario{}, err
	}
	return scenario, nil
}

func (s Scenario) clock() (time.Time, error) {
	if strings.TrimSpace(s.AsOf) == "" {
		return time.Time{}, fmt.Errorf("scenario asOf is required")
	}
	asOf, err := time.Parse(time.RFC3339, s.AsOf)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse asOf: %w", err)
	}
	return asOf, nil
}

func (s Scenario) verificationKeys() ([]oidcjws.Key, error) {
	keys := make([]oidcjws.Key, 0, len(s.Keys))
	for i, key := range s.Keys {
		if strings.TrimSpace(key.Kid) == "" || strings.TrimSpace(key.Alg) == "" ||
			strings.TrimSpace(key.PublicKey) == "" {
			return nil, fmt.Errorf("key %d requires kid, alg and publicKey", i+1)
		}
		raw, err := base64.RawURLEncoding.DecodeString(key.PublicKey)
		if err != nil {
			return nil, fmt.Errorf("key %s publicKey is not base64url: %w", key.Kid, err)
		}
		if len(raw) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("key %s publicKey is not an ed25519 public key", key.Kid)
		}
		keys = append(keys, oidcjws.Key{
			Kid:    key.Kid,
			Alg:    oidcjws.Algorithm(key.Alg),
			Public: ed25519.PublicKey(raw),
		})
	}
	return keys, nil
}

func optionalTime(value string, field string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse %s: %w", field, err)
	}
	return parsed, nil
}

func optionalPointerTime(value *string, field string) (time.Time, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return time.Time{}, nil
	}
	return optionalTime(*value, field)
}
