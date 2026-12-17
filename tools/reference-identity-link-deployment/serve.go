package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/decidedbinding"
	decidedbindingpostgres "tei/internal/security/decidedbinding/postgres"
	"tei/internal/security/orgperson"
	gohost "tei/reference/web-composition/go-host"
)

// composeRoutes builds the two routes the deployment owns.
//
//   - POST /identity-links: the operator's provision decision. Actor and basis
//     are required; without them the provision is refused (provisionの契約).
//   - GET  /identity-links/resolve: the three-stage person-resolved read path
//     (decidedbinding ã®Link → decidedbinding ã®PersonLink → orgperson). This is the same composition
//     the Host composes for authorization; this reference exposes it over
//     HTTP so the deployment can be observed end to end.
//
// この配備参照は許可を付与しない。resolveが返すのは既存のSubjectLinkだけであ
// り、所属・役職・権限は既存の security.authorize（#1174）が決める。
func composeRoutes(
	links decidedbindingpostgres.Provider,
	personLinks decidedbindingpostgres.Provider,
	directory orgperson.Directory,
	c config,
) (http.Handler, error) {
	resolve, err := gohost.NewPersonResolvedSubjectLinks(links, personLinks, directory, time.Now)
	if err != nil {
		return nil, fmt.Errorf("the composed read path is not deployable: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /identity-links", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ProviderID  string `json:"providerId"`
			Issuer      string `json:"issuer"`
			Subject     string `json:"subject"`
			PrincipalID string `json:"principalId"`
			Scope       string `json:"scope"`
			SubjectID   string `json:"subjectId"`
			Actor       string `json:"actor"`
			Basis       string `json:"basis"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "the provision request is not JSON", http.StatusBadRequest)
			return
		}
		// Provision makes its own refusals: self-provisioning, duplicate
		// links, missing actor or basis. This handler only maps the store's
		// outcome to a response code.
		result, err := decidedbinding.ProvisionLink(r.Context(), links, decidedbinding.LinkProvisionRequest{
			External: decidedbinding.ExternalIdentity{
				ProviderID: body.ProviderID,
				Issuer:     body.Issuer,
				Subject:    body.Subject,
			},
			PrincipalID: body.PrincipalID,
			Scope:       decidedbinding.Scope(body.Scope),
			SubjectID:   body.SubjectID,
			Actor:       body.Actor,
			Basis:       body.Basis,
		}, time.Now)
		if err != nil {
			// A refusal is a business outcome; an execution error is the
			// only error Provision returns.
			http.Error(w, "the identity link could not be recorded", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch result.Outcome {
		case decidedbinding.ProvisionCreated:
			w.WriteHeader(http.StatusCreated)
		case decidedbinding.ProvisionRefused:
			// A duplicate is an operator decision to make, not a server fault.
			w.WriteHeader(http.StatusConflict)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"outcome": string(result.Outcome), "reason": result.Reason})
	})
	mux.HandleFunc("GET /identity-links/resolve", func(w http.ResponseWriter, r *http.Request) {
		source := gohost.ExternalSubject{
			ProviderID: r.URL.Query().Get("providerId"),
			Issuer:     r.URL.Query().Get("issuer"),
			Subject:    r.URL.Query().Get("subject"),
		}
		link, found, err := resolve(r.Context(), source)
		if err != nil {
			http.Error(w, "the identity link resolution failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if !found {
			// Absent, revoked, expired, and no-person-in-the-model are one
			// indistinguishable denial (resolveの契約).
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"found": false})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"found": true, "principalId": link.PrincipalID, "subjectId": link.SubjectID})
	})
	return mux, nil
}

// serve wires the composed routes into an HTTP server.
func serve(
	pool *pgxpool.Pool,
	links decidedbindingpostgres.Provider,
	personLinks decidedbindingpostgres.Provider,
	directory orgperson.Directory,
	c config,
	listen string,
	stdout *os.File,
	stderr *os.File,
) error {
	handler, err := composeRoutes(links, personLinks, directory, c)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("/identity-links", handler)
	mux.Handle("/identity-links/", handler)
	_, _ = fmt.Fprintf(stdout, "listening on %s, schema %s\n", listen, c.Schema)
	server := &http.Server{Addr: listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	return server.ListenAndServe()
}
