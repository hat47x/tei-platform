package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ownerpostgres "tei/internal/security/consumerownrow/postgres"
	identitylinkpostgres "tei/internal/security/identitylink/postgres"
	webcomposition "tei/reference/web-composition/go-host"
)

// serve wires the four-stage handler from the real stores and serves it.
//
// The token verifier is intentionally synthetic: it maps every verified
// identity to a principal the config names, and refuses every token that the
// deployment's fixed header does not carry. A real IdP connection is #3412's
// P2 and is NOT RUN here. What this wiring proves is the parts below the
// token: the link store, the owner table, the row mechanic, and the handler's
// stage order over net/http with real PostgreSQL underneath.
func serve(
	pool *pgxpool.Pool,
	links identitylinkpostgres.Provider,
	owners ownerpostgres.OwnerTable,
	c config,
	listen string,
	stdout *os.File,
	stderr *os.File,
) error {
	// The row mechanic compares the verified principal with the recorded
	// owner. It is a mechanic, not a policy: which table records ownership is
	// the deployment's choice, made in the config.
	rows := webcomposition.ConsumerOwnsRow{OwnerOf: owners.OwnerOf}
	handler := webcomposition.ConsumerOwnRowHandler{
		Route: webcomposition.ConsumerRoute{
			Store: links,
			Now:   time.Now,
		},
		Rows:           rows,
		ResourceHeader: c.ResourceHeader,
		Body: func(w http.ResponseWriter, _ webcomposition.ConsumerPrincipal, scope webcomposition.ConsumerScope) error {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			return json.NewEncoder(w).Encode(map[string]any{"rows": scope.Rows})
		},
		Audit: func(record webcomposition.ConsumerAuditRecord) {
			// The audit never receives the token. Stage and reason only.
			_, _ = fmt.Fprintf(stderr, "audit stage=%s reason=%s\n", record.Stage, record.Reason)
		},
	}
	if err := handler.Validate(); err != nil {
		return fmt.Errorf("the composed handler is not deployable: %w", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/consumer/row", handler)
	_, _ = fmt.Fprintf(stdout, "listening on %s, resource header %s\n", listen, c.ResourceHeader)
	server := &http.Server{Addr: listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	return server.ListenAndServe()
}

var _ = errors.New
var _ = json.Marshal
