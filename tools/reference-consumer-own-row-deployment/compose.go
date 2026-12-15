package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	ownerpostgres "tei/internal/security/consumerownrow/postgres"
	decidedbindingpostgres "tei/internal/security/decidedbinding/postgres"
	webcomposition "tei/reference/web-composition/go-host"
)

// composeHandler builds the four-stage handler from the deployment's stores and
// config.
//
// serve() and the E2E test both call this one function. Before it existed, the
// test assembled its own copy of the same wiring, so the two could disagree:
// reverting the production body's principal (the column decision then read with
// an empty principal) left the test green, because the test's copy still passed
// the real principal. One composition means a change to the production wiring
// cannot leave the test passing.
//
// The audit is a parameter because the two callers report it differently: the
// server logs it to stderr, the test discards it. Everything else is shared.
func composeHandler(
	links decidedbindingpostgres.Provider,
	owners ownerpostgres.OwnerTable,
	columns *ownerpostgres.ColumnTable,
	reads *ownerpostgres.ReadTable,
	c config,
	audit func(webcomposition.ConsumerAuditRecord),
) (webcomposition.ConsumerOwnRowHandler, error) {
	// The token verifier runs the real oidclogin boundary over a deployment
	// supplied key set. A real IdP connection (Discovery, JWKS fetch) is
	// #3412's P2 and is NOT RUN here.
	verifier, err := buildVerifier(c, time.Now)
	if err != nil {
		return webcomposition.ConsumerOwnRowHandler{}, err
	}
	// The column mechanic copies the Owner's column decision for a row the
	// consumer can read. It is optional: when the deployment configures no
	// column table, the body decides what to show without a column decision.
	var columnScope *webcomposition.ConsumerColumnScope
	if columns != nil {
		ot := *columns
		columnScope = &webcomposition.ConsumerColumnScope{ColumnsOf: func(ctx context.Context, principal webcomposition.ConsumerPrincipal, resource string) ([]string, bool, error) {
			return ot.ColumnsOf(ctx, principal.PrincipalID, resource)
		}}
	}
	// The provider read runs after the row mechanic names the row, and only
	// for that row. It is optional: without a read table the body discloses
	// the row name only, and the disclosure shape stays the Owner's (#2516).
	var providerRead *webcomposition.ConsumerProviderRead
	if reads != nil {
		rt := *reads
		providerRead = &webcomposition.ConsumerProviderRead{ReadRow: rt.PayloadOf}
	}
	handler := webcomposition.ConsumerOwnRowHandler{
		Verifier: verifier,
		// The row mechanic compares the verified principal with the recorded
		// owner. It is a mechanic, not a policy: which table records ownership
		// is the deployment's choice, made in the config.
		Route: webcomposition.ConsumerRoute{
			Store: links,
			Now:   time.Now,
		},
		Rows:           webcomposition.ConsumerOwnsRow{OwnerOf: owners.OwnerOf},
		ResourceHeader: c.ResourceHeader,
		Body: func(w http.ResponseWriter, principal webcomposition.ConsumerPrincipal, scope webcomposition.ConsumerScope) error {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			// The provider read runs on the row the mechanic named. When the
			// deployment configures a read table, the body discloses the
			// Provider's answer for that row. The read cannot be ordered
			// before the decision through this composition: ReadNamedRow
			// takes the mechanic's decision, not the request's header value.
			answer := map[string]any{"rows": scope.Rows}
			if providerRead != nil && scope.Rows != nil {
				payload, err := providerRead.ReadNamedRow(context.Background(), scope)
				if err != nil {
					return fmt.Errorf("the resource payload could not be read: %w", err)
				}
				if payload != nil {
					answer["payload"] = json.RawMessage(payload)
				}
			}
			// The column decision is the Owner's, and it is read with the
			// principal this request verified: ColumnsOf refuses an empty
			// principal, so passing one here would make the own row's columns
			// unreadable rather than absent.
			if columnScope != nil && scope.Rows != nil {
				resource, _ := scope.Rows.(string)
				cols, err := columnScope.DecideColumns(context.Background(), principal, resource)
				if err != nil {
					return fmt.Errorf("the column decision could not be read: %w", err)
				}
				answer["columns"] = cols
			}
			return json.NewEncoder(w).Encode(answer)
		},
		Audit: audit,
	}
	if err := handler.Validate(); err != nil {
		return webcomposition.ConsumerOwnRowHandler{}, fmt.Errorf("the composed handler is not deployable: %w", err)
	}
	return handler, nil
}
