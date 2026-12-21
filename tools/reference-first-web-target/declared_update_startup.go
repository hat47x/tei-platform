package main

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/operations"
	"tei/internal/realization"
	"tei/internal/saveunit"
	"tei/internal/security/identitylink"
	"tei/internal/security/identitylink/oidcjws"
	"tei/internal/security/identitylink/oidclogin"
	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// declaredUpdateStartupConfig is the deployment configuration for the first
// declared update route of this reference Host. It names the already accepted
// verifier and authorizer inputs; it does not add an authentication product.
type declaredUpdateStartupConfig struct {
	OperationID string `json:"operationId"`
	ActionID    string `json:"actionId"`
	Session     struct {
		HeaderName      string `json:"headerName"`
		ProviderID      string `json:"providerId"`
		Issuer          string `json:"issuer"`
		ClientID        string `json:"clientId"`
		KeyID           string `json:"keyId"`
		PublicKey       string `json:"publicKey"`
		PrincipalPrefix string `json:"principalPrefix"`
	} `json:"session"`
	CSRFKey string            `json:"csrfKey"`
	Links   map[string]string `json:"links"`
}

type declaredUpdateBindingAdapters func(context.Context, realization.CustomGoBinding) (capabilityinvoke.Adapter, error)

func (f declaredUpdateBindingAdapters) ResolveAdapter(ctx context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	return f(ctx, binding)
}

func readDeclaredUpdateStartupConfig(path string) (declaredUpdateStartupConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return declaredUpdateStartupConfig{}, err
	}
	var config declaredUpdateStartupConfig
	if err := json.Unmarshal(raw, &config); err != nil {
		return declaredUpdateStartupConfig{}, fmt.Errorf("read declared update config: %w", err)
	}
	if config.OperationID == "" || config.ActionID == "" {
		return declaredUpdateStartupConfig{}, errors.New("declared update config needs operationId and actionId")
	}
	if config.Session.HeaderName == "" || config.Session.ProviderID == "" || config.Session.Issuer == "" ||
		config.Session.ClientID == "" || config.Session.KeyID == "" || config.Session.PublicKey == "" {
		return declaredUpdateStartupConfig{}, errors.New("declared update config needs complete session verifier settings")
	}
	if config.Session.PrincipalPrefix == "" {
		config.Session.PrincipalPrefix = "principal-"
	}
	if config.CSRFKey == "" {
		return declaredUpdateStartupConfig{}, errors.New("declared update config needs csrfKey")
	}
	if len(config.Links) == 0 {
		return declaredUpdateStartupConfig{}, errors.New("declared update config needs links")
	}
	return config, nil
}

// buildDeclaredUpdateWiring composes the one declared update behind the existing
// webcomposition.NewHost boundary and the existing canonical action authorizer.
// The workspace revision comes from the loaded workspace's own Source index.
func buildDeclaredUpdateWiring(
	configPath string,
	applicationID core.CanonicalID,
	loaded workspace.Result,
	workspaceRoot string,
	usersPath string,
	authorizationPath string,
	db *sql.DB,
) (*declaredUpdateWiring, error) {
	config, err := readDeclaredUpdateStartupConfig(configPath)
	if err != nil {
		return nil, err
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, applicationID, core.CanonicalID(config.OperationID))
	if err != nil {
		return nil, err
	}
	if db == nil {
		return nil, errors.New("declared update needs the Host's PostgreSQL connection (-serve-read-from-db and " + readDSNEnv + ")")
	}
	index, err := workspace.BuildSourceIndex(workspaceRoot, loaded)
	if err != nil {
		return nil, fmt.Errorf("index the Workspace for the declared update revision: %w", err)
	}
	revision := sourceindex.ModelRevision(index)

	publicKey, err := base64.RawURLEncoding.DecodeString(config.Session.PublicKey)
	if err != nil || len(publicKey) != ed25519.PublicKeySize {
		return nil, errors.New("declared update session publicKey must be a base64url raw Ed25519 public key")
	}
	verifier := webcomposition.TokenSessionVerifier{
		HeaderName: config.Session.HeaderName,
		Config: oidclogin.Config{
			ProviderID: config.Session.ProviderID, ExpectedIssuer: config.Session.Issuer,
			ClientID: config.Session.ClientID, ClockSkew: 30 * time.Second,
			Keys: []oidcjws.Key{{Kid: config.Session.KeyID, Alg: oidcjws.AlgEdDSA, Public: ed25519.PublicKey(publicKey)}},
		},
		PrincipalID: func(identity identitylink.ExternalIdentity) (string, error) {
			return config.Session.PrincipalPrefix + identity.Subject, nil
		},
		Now: time.Now,
	}
	csrfKey, err := base64.RawURLEncoding.DecodeString(config.CSRFKey)
	if err != nil {
		return nil, errors.New("declared update config csrfKey must be base64url")
	}
	csrfVerifier, err := webcomposition.NewCSRFVerifier(webcomposition.CSRFConfig{Key: csrfKey})
	if err != nil {
		return nil, fmt.Errorf("compose the existing CSRF verifier: %w", err)
	}

	users, err := legacyauth.LoadFixtureStore(usersPath)
	if err != nil {
		return nil, fmt.Errorf("load the legacy users for the declared update: %w", err)
	}
	rule, err := legacyauthorization.LoadFixtureRule(authorizationPath)
	if err != nil {
		return nil, fmt.Errorf("load the legacy authorization for the declared update: %w", err)
	}
	adapter := legacyauthorization.Adapter{Store: users, Rule: rule}
	links := func(_ context.Context, origin webcomposition.ExternalSubject) (webcomposition.SubjectLink, bool, error) {
		if origin.ProviderID != config.Session.ProviderID || origin.Issuer != config.Session.Issuer {
			return webcomposition.SubjectLink{}, false, nil
		}
		subjectID, found := config.Links[origin.Subject]
		if !found {
			return webcomposition.SubjectLink{}, false, nil
		}
		return webcomposition.SubjectLink{
			PrincipalID: config.Session.PrincipalPrefix + origin.Subject,
			SubjectID:   subjectID,
		}, true, nil
	}
	authorize, err := webcomposition.NewCanonicalActionAuthorizer(
		driver.NewResolver(loaded.World), applicationID, core.CanonicalID(config.ActionID), links,
		declaredUpdateBindingAdapters(func(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
			if binding.Identity() != "order_entry/security.authorize" {
				return nil, errors.New("unexpected authorization binding")
			}
			return adapter, nil
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("compose the existing canonical action authorizer: %w", err)
	}

	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		return nil, err
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
	if err != nil {
		return nil, err
	}
	invoker := command.Invoker{
		World:        loaded.World,
		Executor:     command.PostgresDataExecutor{World: loaded.World, Store: store},
		Authorizer:   command.ReferenceAuthorizer{},
		DurableStore: true,
	}
	host, err := webcomposition.NewHost(webcomposition.Policy{
		Path: update.Route, Method: http.MethodPost, ActionID: config.ActionID,
		Providers: map[string]string{config.Session.ProviderID: config.Session.Issuer},
	}, webcomposition.Dependencies{
		VerifySession: verifier.VerifySession,
		VerifyCSRF:    csrfVerifier.VerifyCSRF,
		Authorize:     authorize,
		Invoke: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			webcomposition.DeclaredUpdateHandler{Update: update, Invoker: invoker, Revision: revision}.ServeHTTP(w, r)
		}),
		Audit: func(webcomposition.AuditRecord) {},
	})
	if err != nil {
		return nil, err
	}
	return &declaredUpdateWiring{Route: update.Route, Handler: host}, nil
}
