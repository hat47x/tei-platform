//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"tei/internal/applicationview"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/realization"
	"tei/internal/saveunit"
	"tei/internal/scenariotest"
	"tei/internal/security/identitylink"
	"tei/internal/security/identitylink/oidcjws"
	"tei/internal/security/identitylink/oidclogin"
	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization"
	"tei/internal/security/legacyauthorization/commandbinding"
	"tei/internal/semantic"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// declaredUpdateStartupConfig is the deployment configuration for the first
// declared update route of this reference Host. It names the already accepted
// verifier and authorizer inputs; it does not add an authentication product.
type declaredUpdateStartupConfig struct {
	Writer         string `json:"writer"`
	WriterDatabase string `json:"writerDatabase"`
	WriterSystemID string `json:"writerSystemId"`
	OperationID    string `json:"operationId"`
	ActionID       string `json:"actionId"`
	Session        struct {
		HeaderName      string `json:"headerName"`
		ProviderID      string `json:"providerId"`
		Issuer          string `json:"issuer"`
		ClientID        string `json:"clientId"`
		Algorithm       string `json:"algorithm,omitempty"`
		KeyID           string `json:"keyId"`
		PublicKey       string `json:"publicKey"`
		PrincipalPrefix string `json:"principalPrefix"`
	} `json:"session"`
	CSRFKey string            `json:"csrfKey"`
	Links   map[string]string `json:"links"`
	// ScopeOrderID is the server-side business context of an order or order-line
	// update: a line is writable only when the mapping row says it belongs to
	// this order. It is deployment configuration, not a value accepted from the
	// request body. Any other business key is authorized per target and must not
	// state it.
	ScopeOrderID string `json:"scopeOrderId"`
}

type declaredUpdateBindingAdapters func(context.Context, realization.CustomGoBinding) (capabilityinvoke.Adapter, error)

func (f declaredUpdateBindingAdapters) ResolveAdapter(ctx context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	return f(ctx, binding)
}

// refuseRepeatedConfigFields refuses a file that states one field twice.
// encoding/json keeps the last value, and matches a field name in any letter
// case. The names under links are data, so only an exact repeat is one there.
func refuseRepeatedConfigFields(raw []byte) error {
	if err := scenariotest.RejectDuplicateJSONMembers(raw); err != nil {
		return err
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return err
	}
	objects := []map[string]json.RawMessage{top}
	for name, value := range top {
		if strings.EqualFold(name, "session") {
			var session map[string]json.RawMessage
			if err := json.Unmarshal(value, &session); err != nil {
				return err
			}
			objects = append(objects, session)
		}
	}
	for _, object := range objects {
		names := slices.Sorted(maps.Keys(object))
		for i, name := range names {
			if slices.ContainsFunc(names[:i], func(other string) bool { return strings.EqualFold(other, name) }) {
				return fmt.Errorf("the field %q is stated more than once", name)
			}
		}
	}
	return nil
}

func readDeclaredUpdateStartupConfig(path string) (declaredUpdateStartupConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return declaredUpdateStartupConfig{}, err
	}
	var config declaredUpdateStartupConfig
	// A key this Host does not know may be a renamed or misspelled setting.
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return declaredUpdateStartupConfig{}, fmt.Errorf("read declared update config: %w", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return declaredUpdateStartupConfig{}, errors.New("read declared update config: the file must hold one JSON document")
	}
	if err := refuseRepeatedConfigFields(raw); err != nil {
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

// declaredSessionConfig pins both the signing algorithm and the public key
// in deployment configuration. The callback and the update Host use the same
// verifier inputs. No token header can select a different trust source.
func declaredSessionConfig(config declaredUpdateStartupConfig) (oidclogin.Config, error) {
	s := config.Session
	key := oidcjws.Key{Kid: s.KeyID}
	raw, err := base64.RawURLEncoding.DecodeString(s.PublicKey)
	switch oidcjws.Algorithm(s.Algorithm) {
	case "", oidcjws.AlgEdDSA:
		if err != nil || len(raw) != ed25519.PublicKeySize {
			return oidclogin.Config{}, errors.New("declared update session publicKey must be a base64url raw Ed25519 public key")
		}
		key.Alg, key.Public = oidcjws.AlgEdDSA, ed25519.PublicKey(raw)
	case oidcjws.AlgRS256:
		parsed, parseErr := x509.ParsePKIXPublicKey(raw)
		public, ok := parsed.(*rsa.PublicKey)
		if err != nil || parseErr != nil || !ok || public.N.BitLen() < 2048 {
			return oidclogin.Config{}, errors.New("RS256 requires a base64url PKIX DER RSA public key of at least 2048 bits")
		}
		key.Alg, key.Public = oidcjws.AlgRS256, public
	default:
		return oidclogin.Config{}, errors.New("declared update session algorithm must be EdDSA or RS256")
	}
	return oidclogin.Config{
		ProviderID: s.ProviderID, ExpectedIssuer: s.Issuer, ClientID: s.ClientID,
		ClockSkew: 30 * time.Second, Keys: []oidcjws.Key{key},
	}, nil
}

// orderScopedKey reports whether the derived key is one the order scope guard
// understands. Every other key is authorized per target.
func orderScopedKey(key []string) bool {
	return len(key) == 1 && (key[0] == "order_id" || key[0] == "order_line_id")
}

// declaredTargetResource names the row a request addresses: the Data ID plus
// the complete key the Store will use. It returns "" (which CommandAuthorizer
// refuses) when the key cannot be derived. saveunit.KeyResource states the form
// and why one resource never names two rows.
func declaredTargetResource(world ir.World, request command.Request) string {
	plan, err := applicationview.BuildCommandPlan(world, request.Application, request.Pattern, request.Capability, request.Inputs)
	if err != nil || plan.Effect == nil {
		return ""
	}
	key, err := command.PostgresEffectKey(world, request, &semantic.DataEffect{
		Kind: semantic.DataEffectKind(plan.Effect.Kind), Data: plan.Effect.Data,
	})
	if err != nil {
		return ""
	}
	resource, ok := saveunit.KeyResource(key)
	if !ok {
		return ""
	}
	return string(plan.Effect.Data) + "/" + resource
}

// guardReadsStored reports whether a transition guard reads at least one
// attribute and every attribute it reads has a mapped column.
func guardReadsStored(world ir.World, reads []core.CanonicalID) bool {
	mapped := map[core.CanonicalID]bool{}
	for _, mapping := range world.Persistence {
		for _, column := range mapping.Columns {
			mapped[column.Attribute] = true
		}
	}
	for _, read := range reads {
		if !mapped[read] {
			return false
		}
	}
	return len(reads) != 0
}

// targetAuthorizer asks the existing rules about the exact target, then lets the
// embedding Host and the Host's own lifetime refuse the same target.
type targetAuthorizer struct {
	rules  commandbinding.CommandAuthorizer
	effect func(context.Context, string, string) error
}

// The refusal reason stays in the Host's log; the answer carries fixed text.
// It names the requested key, so it is quoted: a key cannot start a new line.
func (a targetAuthorizer) Authorize(ctx context.Context, request command.Request) error {
	if err := a.rules.Authorize(ctx, request); err != nil {
		log.Printf("declared update refused: %q", err.Error())
		return err
	}
	if a.effect == nil {
		return nil
	}
	err := a.effect(ctx, a.rules.Subject, a.rules.Resource(request))
	if err == nil {
		return nil
	}
	log.Printf("declared update refused by the Host effect check: %q", hostEffectLogReason(err))
	if errors.Is(err, errHostEffectDenied) {
		return err
	}
	return fmt.Errorf("%w: %w", webcomposition.ErrTargetPermissionUnavailable, err)
}

// hostEffectLogReason tells a denial from a check that could not decide. The
// check may read a database, so its own text can hold stored values.
func hostEffectLogReason(err error) string {
	if errors.Is(err, errHostEffectDenied) {
		return errHostEffectDenied.Error()
	}
	return webcomposition.LogReason(err)
}

func refuseDeclaredUpdate(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "rejected", Code: code, Message: message})
}

// buildDeclaredUpdateWiring composes the one declared update behind the existing
// webcomposition.NewHost boundary and the existing canonical action authorizer.
// The workspace revision comes from the loaded workspace's own Source index.
//
// hostEffect is the standard order permission and applies to order keys only.
// targetEffect is what the embedding Host adds for any other key. confirmEffect
// applies to both, inside the save's transaction (webHostWiring.confirmEffect).
func buildDeclaredUpdateWiring(
	configPath string,
	applicationID core.CanonicalID,
	loaded workspace.Result,
	workspaceRoot string,
	usersPath string,
	authorizationPath string,
	db *sql.DB,
	hostEffect func(context.Context, string, string) error,
	afterGuardRead func(),
	confirmEffect func(context.Context, *sql.Tx, string, string) error,
	targetEffect ...func(context.Context, string, string) error,
) (*declaredUpdateWiring, error) {
	config, err := readDeclaredUpdateStartupConfig(configPath)
	if err != nil {
		return nil, err
	}
	// The revision covers the full source, not a filtered execution view.
	original := loaded
	if config.Writer != "" {
		if config.WriterDatabase == "" || config.WriterSystemID == "" {
			return nil, errors.New("writer requires writerDatabase and writerSystemId")
		}
		loaded.World, err = operations.SelectUpdateWriter(loaded.World, applicationID, core.CanonicalID(config.OperationID), config.Writer)
		if err != nil {
			return nil, err
		}
	} else if config.WriterDatabase != "" || config.WriterSystemID != "" {
		return nil, errors.New("database expectations require a writer")
	}
	var update operations.DeclaredUpdate
	create, err := operations.DeriveDeclaredCreate(loaded.World, applicationID, core.CanonicalID(config.OperationID))
	creates := !errors.Is(err, operations.ErrNotACreate)
	if creates {
		update.Operation, update.Route = create.Operation, create.Route
	} else {
		update, err = operations.DeriveDeclaredUpdate(loaded.World, applicationID, core.CanonicalID(config.OperationID))
	}
	if err != nil {
		return nil, err
	}
	orderScoped := orderScopedKey(update.Key)
	switch {
	case orderScoped && config.ScopeOrderID == "":
		return nil, errors.New("declared update config needs the server-side scopeOrderId; without it writes are refused")
	case creates && config.ScopeOrderID != "":
		return nil, fmt.Errorf("declared update config scopeOrderId applies only to order keys; %s creates a row", config.OperationID)
	case !orderScoped && config.ScopeOrderID != "":
		return nil, fmt.Errorf("declared update config scopeOrderId applies only to order keys; %s is keyed by %s", config.OperationID, strings.Join(update.Key, ", "))
	case !orderScoped && !creates && !update.Versioned:
		// Without a row version the save cannot refuse a stale writer.
		return nil, fmt.Errorf("declared update %s has no business row version, which per-target authorization requires", config.OperationID)
	case !orderScoped && update.Transition != nil && len(update.Transition.Requires) != 0 &&
		!guardReadsStored(loaded.World, update.TransitionGuardReads):
		// What the guard decides on must be columns the same UPDATE can compare.
		return nil, fmt.Errorf("declared update %s has transition requirements that read no stored column or an unmapped attribute, which per-target authorization does not support", config.OperationID)
	}
	if db == nil {
		return nil, errors.New("declared update needs the Host's PostgreSQL connection (-serve-read-from-db and " + readDSNEnv + ")")
	}
	index, err := workspace.BuildSourceIndex(workspaceRoot, original)
	if err != nil {
		return nil, fmt.Errorf("index the Workspace for the declared update revision: %w", err)
	}
	revision := sourceindex.ModelRevision(index)
	operators, err := workspaceOperatorSet(loaded)
	if err != nil {
		return nil, fmt.Errorf("compose the workspace operator implementations for the declared update: %w", err)
	}

	sessionConfig, err := declaredSessionConfig(config)
	if err != nil {
		return nil, err
	}
	verifier := webcomposition.TokenSessionVerifier{
		HeaderName: config.Session.HeaderName,
		Config:     sessionConfig,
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

	var closeWriter func()
	if config.Writer != "" {
		// Only this operation uses the checked pool. Unrelated reads retain their
		// original database and their original application requirements.
		writerDB, openErr := openDeclaredWriter(os.Getenv(readDSNEnv), config.WriterDatabase, config.WriterSystemID)
		if openErr != nil {
			return nil, openErr
		}
		db = writerDB
		closeWriter = func() { _ = writerDB.Close() }
		defer func() {
			if closeWriter != nil {
				closeWriter()
			}
		}()
	}
	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		return nil, err
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
	if err != nil {
		return nil, err
	}
	if update.DetailRelation != "" {
		if err := store.CheckDefaultIsolation(context.Background()); err != nil {
			return nil, fmt.Errorf("declared update %s: %w", config.OperationID, err)
		}
	}
	// The declared transition target is written even when the Capability has no
	// input for it.
	fixed := map[core.CanonicalID]string{}
	for _, input := range update.FixedInputs {
		fixed[input.Attribute] = input.Value
	}
	scopeValues, err := declaredUpdateScopeValues(loaded.World, update, config.ScopeOrderID)
	if err != nil {
		return nil, fmt.Errorf("bind the verified order scope to the declared update: %w", err)
	}
	lineQuery := `select order_id::text from public.order_lines where order_line_id::text = $1`
	if config.Writer != "" && len(update.Key) == 1 && update.Key[0] == "order_line_id" {
		lineQuery, err = orderLineScopeQuery(loaded.World)
		if err != nil {
			return nil, err
		}
	}
	executor := command.PostgresDataExecutor{
		World: loaded.World, Store: store, FixedValues: fixed, ScopeValues: scopeValues,
	}
	invoker := command.Invoker{
		World:        loaded.World,
		Executor:     executor,
		Authorizer:   command.ReferenceAuthorizer{},
		DurableStore: true,
	}
	// confirmed is the same save with confirmEffect asked in its transaction.
	confirmed := func(subjectID string, resource func(command.Request) string) command.Executor {
		if confirmEffect == nil {
			return executor
		}
		confirming := executor
		confirming.ConfirmInTransaction = func(ctx context.Context, tx *sql.Tx, request command.Request) error {
			err := confirmEffect(ctx, tx, subjectID, resource(request))
			if err == nil {
				return nil
			}
			log.Printf("declared update refused inside its save: %q", hostEffectLogReason(err))
			if errors.Is(err, errHostEffectDenied) {
				return &command.ExecutionError{Code: "COMMAND_UNAUTHORIZED", Message: "the permission is no longer current", Cause: err}
			}
			// Not %w: a deadline in the chain would turn the answer into a TIMEOUT,
			// which no longer says that nothing was written.
			return fmt.Errorf("%w: %v", webcomposition.ErrTargetPermissionUnavailable, err)
		}
		return confirming
	}
	policy := webcomposition.Policy{
		Path: update.Route, Method: http.MethodPost, ActionID: config.ActionID,
		Providers: map[string]string{config.Session.ProviderID: config.Session.Issuer},
	}
	var protectedLookup http.Handler
	deps := webcomposition.Dependencies{
		VerifySession: verifier.VerifySession,
		VerifyCSRF:    csrfVerifier.VerifyCSRF,
		Authorize:     authorize,
		Invoke: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !matchesDeclaredWriter(r.Header, config.Writer) {
				refuseDeclaredUpdate(w, http.StatusConflict, "WRITER_MISMATCH", "the generated writer does not match this Host")
				return
			}
			// subject resolves the verified session through the configured links;
			// nothing in the request body can name a subject.
			subject := func() (string, bool) {
				principal, ok := webcomposition.PrincipalFromContext(r.Context())
				if !ok {
					http.Error(w, "the verified session is unavailable", http.StatusUnauthorized)
					return "", false
				}
				link, found, err := links(r.Context(), webcomposition.ExternalSubject{
					ProviderID: principal.ProviderID, Issuer: principal.Issuer, Subject: principal.Subject,
				})
				if err != nil || !found || link.PrincipalID != principal.PrincipalID {
					refuseDeclaredUpdate(w, http.StatusForbidden, "TARGET_PERMISSION_UNAVAILABLE",
						"the verified subject link is unavailable for this target")
					return "", false
				}
				return link.SubjectID, true
			}
			lookup, valid := declaredAttemptMode(r, update.Route)
			if !valid {
				refuseDeclaredUpdate(w, http.StatusConflict, "ATTEMPT_MODE_MISMATCH", "result lookup and save routes cannot be interchanged")
				return
			}
			if !validResumeMode(r.Header, lookup, config.Writer) {
				refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_ATTEMPT", "a resumable save requires a bound attempt")
				return
			}
			var resumed *declaredResumeMaterial
			var acknowledge bool
			if lookup {
				subjectID, ok := subject()
				if !ok {
					return
				}
				if len(r.Header.Values("X-Tei-Attempt")) == 0 {
					listDeclaredPending(w, r, config, update, revision, subjectID, store, protectedLookup)
					return
				}
				if resumed, acknowledge, ok = restoreDeclaredAttempt(w, r, config, update, revision, subjectID, store); !ok {
					return
				}
			}
			withAttempt := func(call command.Invoker) (command.Invoker, bool) {
				if !lookup && len(r.Header.Values("X-Tei-Attempt")) == 0 {
					return call, true
				}
				subjectID, ok := subject()
				if !ok {
					return call, false
				}
				if config.Writer == "" || (orderScoped && hostEffect == nil) {
					refuseDeclaredUpdate(w, http.StatusForbidden, "ATTEMPT_UNAVAILABLE", "this Host cannot verify the attempt")
					return call, false
				}
				return bindDeclaredAttempt(w, r, lookup, acknowledge, config, update, revision, subjectID, resumed, call)
			}
			if !orderScoped {
				subjectID, ok := subject()
				if !ok {
					return
				}
				// Read the files on every request so a revocation applies without a restart.
				users, err := legacyauth.LoadFixtureStore(usersPath)
				var rule *legacyauthorization.FixtureRule
				if err == nil {
					rule, err = legacyauthorization.LoadFixtureRule(authorizationPath)
				}
				if err != nil {
					log.Printf("declared update rules could not be read: %q", webcomposition.LogReason(err))
					refuseDeclaredUpdate(w, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE",
						"the target permission could not be determined")
					return
				}
				authorizer := targetAuthorizer{rules: commandbinding.CommandAuthorizer{
					Subject: subjectID,
					Action:  func(command.Request) string { return update.Operation },
					Resource: func(request command.Request) string {
						if creates {
							// No rule can name a row that does not exist yet.
							return string(create.Data)
						}
						return declaredTargetResource(loaded.World, request)
					},
					Store: users, Rule: rule,
				}}
				if len(targetEffect) != 0 {
					authorizer.effect = targetEffect[0]
				}
				perTarget := invoker
				perTarget.Authorizer = authorizer
				perTarget.Executor = confirmed(subjectID, authorizer.rules.Resource)
				perTarget, ok = withAttempt(perTarget)
				if !ok {
					return
				}
				if creates {
					webcomposition.DeclaredCreateHandler{
						Application: create.Application, Pattern: create.Pattern, Capability: create.Capability, Keys: create.Keys, Invoker: perTarget,
					}.ServeHTTP(w, r)
					return
				}
				declared := webcomposition.DeclaredUpdateHandler{Update: update, Invoker: perTarget, Revision: revision}
				if update.Transition != nil && len(update.Transition.Requires) != 0 {
					// The same rules judge this subject, operation and complete key
					// before the guard reads the row. The Invoker judges the full
					// request again before the write.
					authorizeTarget := func(request command.Request) *guardRefusal {
						err := authorizer.Authorize(r.Context(), request)
						switch {
						case err == nil:
							return nil
						case errors.Is(err, webcomposition.ErrTargetPermissionUnavailable):
							return &guardRefusal{status: http.StatusServiceUnavailable, code: "TARGET_PERMISSION_UNAVAILABLE", message: "the target permission could not be determined"}
						default:
							return &guardRefusal{status: http.StatusForbidden, code: "COMMAND_UNAUTHORIZED", message: "the subject is not authorized for this target"}
						}
					}
					guardExpected, refusal := evaluateDeclaredTransitionGuards(r, update, revision, loaded, store, operators, authorizeTarget, afterGuardRead)
					if refusal != nil && !refusal.stale {
						writeGuardRefusal(w, refusal)
						return
					}
					declared.GuardExpected = guardExpected
					declared.StaleVersion = refusal != nil
				}
				declared.ServeHTTP(w, r)
				return
			}
			if err := requireDeclaredUpdateScope(r, db, config.ScopeOrderID, update.Key, lineQuery); errors.Is(err, webcomposition.ErrTargetPermissionUnavailable) {
				log.Printf("declared update scope could not be read: %q", webcomposition.LogReason(err))
				refuseDeclaredUpdate(w, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE",
					"the target permission could not be determined")
				return
			} else if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{
					Status: "rejected", Code: "TARGET_OUT_OF_SCOPE", Message: err.Error(),
				})
				return
			}
			scoped := invoker
			if hostEffect != nil || confirmEffect != nil {
				subjectID, ok := subject()
				if !ok {
					return
				}
				resource := "order/" + config.ScopeOrderID
				scoped.Executor = confirmed(subjectID, func(command.Request) string { return resource })
				var err error
				if hostEffect != nil {
					err = hostEffect(r.Context(), subjectID, resource)
				}
				if err != nil {
					log.Printf("declared update refused by the Host effect check: %q", hostEffectLogReason(err))
					if errors.Is(err, errHostEffectDenied) {
						refuseDeclaredUpdate(w, http.StatusForbidden, "TARGET_PERMISSION_DENIED",
							"the subject is not authorized for this target")
					} else {
						refuseDeclaredUpdate(w, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE",
							"the target permission could not be determined")
					}
					return
				}
			}
			bound, ok := withAttempt(scoped)
			if !ok {
				return
			}
			declared := webcomposition.DeclaredUpdateHandler{Update: update, Invoker: bound, Revision: revision}
			if update.Transition != nil && len(update.Transition.Requires) != 0 {
				guardExpected, refusal := evaluateDeclaredTransitionGuards(r, update, revision, loaded, store, operators, nil, afterGuardRead)
				if refusal != nil && !refusal.stale {
					writeGuardRefusal(w, refusal)
					return
				}
				declared.GuardExpected = guardExpected
				declared.StaleVersion = refusal != nil
			}
			declared.ServeHTTP(w, r)
		}),
		Audit: func(webcomposition.AuditRecord) {},
	}
	host, err := webcomposition.NewHost(policy, deps)
	if err != nil {
		return nil, err
	}
	if creates {
		host, err = withDeclaredCreatePage(host, loaded.World, create, verifier.VerifySession, webcomposition.CSRFConfig{Key: csrfKey})
		if err != nil {
			return nil, err
		}
	}
	wired := &declaredUpdateWiring{Route: update.Route, Handler: host, closeWriter: closeWriter}
	if config.Writer != "" {
		policy.Path += "/result"
		wired.resultHandler, err = webcomposition.NewHost(policy, deps)
		protectedLookup = wired.resultHandler
		if err != nil {
			return nil, err
		}
	}
	closeWriter = nil
	return wired, nil
}

const (
	declaredOrderScopeRelation  core.CanonicalID = "sales.order.lines"
	declaredOrderScopeAttribute core.CanonicalID = "sales.order.order_id"
)

// declaredUpdateScopeValues binds the verified order context to the UPDATE
// condition for an order-line write. The line's order_id is a relation support
// column, not a semantic attribute, so it is named by the relation-storage
// component that the mapping declares and is never read from the request. The
// relation and source attribute are identified by their canonical identities,
// not by a trailing local name that another relation could share. The header
// key order_id is already the row key and needs no separate condition.
func declaredUpdateScopeValues(world ir.World, update operations.DeclaredUpdate, scopeOrderID string) (map[core.CanonicalID]string, error) {
	if len(update.Key) != 1 || update.Key[0] != "order_line_id" {
		return nil, nil
	}
	target, err := capabilityEffectData(world, core.CanonicalID(update.Capability))
	if err != nil {
		return nil, err
	}
	storages := 0
	components := 0
	column := ""
	for _, mapping := range world.Persistence {
		if mapping.SemanticData != target {
			continue
		}
		for _, storage := range mapping.RelationStorage {
			if storage.Relation != declaredOrderScopeRelation {
				continue
			}
			storages++
			for _, component := range storage.Components {
				if component.SourceAttribute != declaredOrderScopeAttribute {
					continue
				}
				components++
				column = component.Column
			}
		}
	}
	switch {
	case storages == 0:
		return nil, fmt.Errorf("%s declares no relation storage for %s, which carries the verified order scope", target, declaredOrderScopeRelation)
	case storages > 1:
		return nil, fmt.Errorf("%s declares %d relation storage entries for %s, so the scope column is ambiguous", target, storages, declaredOrderScopeRelation)
	case components == 0:
		return nil, fmt.Errorf("%s relation storage %s has no component for %s, so the verified order scope has no column", target, declaredOrderScopeRelation, declaredOrderScopeAttribute)
	case components > 1:
		return nil, fmt.Errorf("%s relation storage %s maps %s to %d components, so the scope column is ambiguous", target, declaredOrderScopeRelation, declaredOrderScopeAttribute, components)
	case column == "":
		return nil, fmt.Errorf("%s relation storage %s maps %s to no physical column", target, declaredOrderScopeRelation, declaredOrderScopeAttribute)
	default:
		return map[core.CanonicalID]string{declaredOrderScopeAttribute: scopeOrderID}, nil
	}
}

// requireDeclaredUpdateScope verifies the requested order line belongs to the
// server-side business context before the existing handler can write. It
// restores the request body for the handler. A lookup failure or a missing line
// is a refusal, never a write.
func requireDeclaredUpdateScope(r *http.Request, db *sql.DB, scopeOrderID string, keyNames []string, lineQuery string) error {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<16+1))
	if err != nil {
		return errors.New("the update request body could not be read")
	}
	r.Body = io.NopCloser(strings.NewReader(string(raw)))
	if len(raw) > 1<<16 {
		return errors.New("the update request is too large")
	}
	var requested map[string]json.RawMessage
	if err := json.Unmarshal(raw, &requested); err != nil {
		return errors.New("the update request must state its declared business key")
	}
	if len(keyNames) == 1 && keyNames[0] == "order_id" {
		var orderID string
		if err := json.Unmarshal(requested["order_id"], &orderID); err != nil || orderID == "" {
			return errors.New("the update request must state its declared business key")
		}
		if orderID != scopeOrderID {
			return errors.New("the requested order is outside the verified business context")
		}
		return nil
	}
	if !(len(keyNames) == 1 && keyNames[0] == "order_line_id") {
		return errors.New("the declared business-key structure is not supported for scoped writes")
	}
	var lineID string
	if err := json.Unmarshal(requested["order_line_id"], &lineID); err != nil || lineID == "" {
		return errors.New("the update request must state its declared business key")
	}
	var orderID string
	err = db.QueryRowContext(r.Context(), lineQuery, lineID).Scan(&orderID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("the requested line is outside the verified business context")
		}
		return fmt.Errorf("%w: %w", webcomposition.ErrTargetPermissionUnavailable, err)
	}
	if orderID != scopeOrderID {
		return errors.New("the requested line is outside the verified business context")
	}
	return nil
}
