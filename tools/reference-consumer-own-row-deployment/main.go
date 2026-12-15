// Command reference-consumer-own-row-deployment assembles the full B2C read
// stack from real PostgreSQL stores and serves one protected route.
//
// It is the deployment wiring that the boundaries alone cannot prove: the
// identity-link store, the owner table and the row mechanic come from real
// PostgreSQL schemas, and the four-stage handler runs against them over
// net/http. The token verifier stays synthetic — a real IdP connection is
// #3412's P2 and is NOT RUN here.
//
//	reference-consumer-own-row-deployment -serve -config CONFIG.json
//
// The config names, per store, the fixed schema/table/columns. None of them
// come from a request. The config is read once at startup; the DSN comes from
// an environment variable, never from the config file or a request.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	ownerpostgres "tei/internal/security/consumerownrow/postgres"
	decidedbindingpostgres "tei/internal/security/decidedbinding/postgres"
)

// configSchema names the configuration document this command reads.
const configSchema = "tei.reference.consumer-own-row-deployment/v0"

// config is the deployment configuration. Every name is fixed by the
// deployment; none of them is read from a request.
type config struct {
	Schema string `json:"schema"`
	// IdentityLink is the table the identity-link postgres provider owns. The
	// provider creates its own table name (schema.identity_link), so only the
	// schema is configured here.
	IdentityLink struct{} `json:"identityLink"`
	// PrincipalID is the application principal every verified token maps to.
	// A real IdP connection maps tokens to principals per identity; that
	// connection is #3412's P2 and is NOT RUN here.
	PrincipalID string `json:"principalId"`
	// ConsumerLink is the external identity (provider, issuer, subject) that
	// the deployment's identity link row binds to PrincipalID. The link row is
	// deployment data; this command reads it from the store, never writes it.
	ConsumerLink struct {
		ProviderID string `json:"providerId"`
		Issuer     string `json:"issuer"`
		Subject    string `json:"subject"`
	} `json:"consumerLink"`
	// Verifier is the shipped token boundary's fixed expectations: the header
	// carrying the compact JWS, the issuer, client, key id and the path of the
	// trusted Ed25519 public key (base64url of the key bytes).
	Verifier struct {
		HeaderName    string `json:"headerName"`
		ProviderID    string `json:"providerId"`
		Issuer        string `json:"issuer"`
		ClientID      string `json:"clientId"`
		Kid           string `json:"kid"`
		PublicKeyPath string `json:"publicKeyPath"`
	} `json:"verifier"`
	// OwnerRow is the table that records which principal owns a resource row.
	OwnerRow struct {
		Table          string `json:"table"`
		ResourceColumn string `json:"resourceColumn"`
		OwnerColumn    string `json:"ownerColumn"`
	} `json:"ownerRow"`
	// ProviderRead is the table that records the payload of a resource row.
	// It is optional: when it is absent, the body discloses the row name
	// only, and the disclosure shape stays the Owner's (#2516).
	ProviderRead *struct {
		Table          string `json:"table"`
		ResourceColumn string `json:"resourceColumn"`
		PayloadColumn  string `json:"payloadColumn"`
	} `json:"providerRead,omitempty"`
	// ColumnRow is the table that records which columns of a resource row the
	// principal may read. It is optional: when it is absent, the deployment
	// discloses no column decision, and the body decides what to show. A
	// deployment that has no column table simply omits this section.
	ColumnRow *struct {
		Table           string `json:"table"`
		PrincipalColumn string `json:"principalColumn"`
		ResourceColumn  string `json:"resourceColumn"`
		ColumnColumn    string `json:"columnColumn"`
	} `json:"columnRow,omitempty"`
	// ResourceHeader is the one fixed request header that names the resource
	// row.
	ResourceHeader string `json:"resourceHeader"`
}

func readConfig(path string) (config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return config{}, fmt.Errorf("the deployment config could not be read: %w", err)
	}
	var c config
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return config{}, fmt.Errorf("the deployment config is not a %s document: %w", configSchema, err)
	}
	if c.Schema == "" || c.PrincipalID == "" || c.ConsumerLink.ProviderID == "" || c.ConsumerLink.Issuer == "" || c.ConsumerLink.Subject == "" || c.Verifier.HeaderName == "" || c.Verifier.ProviderID == "" || c.Verifier.Issuer == "" || c.Verifier.ClientID == "" || c.Verifier.Kid == "" || c.Verifier.PublicKeyPath == "" || c.OwnerRow.Table == "" || c.OwnerRow.ResourceColumn == "" ||
		c.OwnerRow.OwnerColumn == "" || c.ResourceHeader == "" {
		return config{}, fmt.Errorf("the deployment config needs schema, ownerRow table/resourceColumn/ownerColumn and resourceHeader")
	}
	return c, nil
}

// assemble opens one pool and builds every store from it. The pool is shared:
// one connection per store would make one outage look like three.
func assemble(dsn string, c config) (*pgxpool.Pool, decidedbindingpostgres.Provider, ownerpostgres.OwnerTable, *ownerpostgres.ColumnTable, *ownerpostgres.ReadTable, error) {
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		return nil, decidedbindingpostgres.Provider{}, ownerpostgres.OwnerTable{}, nil, nil, fmt.Errorf("the deployment database could not be opened: %w", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		return nil, decidedbindingpostgres.Provider{}, ownerpostgres.OwnerTable{}, nil, nil, fmt.Errorf("the deployment database could not be reached: %w", err)
	}
	links, err := decidedbindingpostgres.New(pool, c.Schema)
	if err != nil {
		pool.Close()
		return nil, decidedbindingpostgres.Provider{}, ownerpostgres.OwnerTable{}, nil, nil, fmt.Errorf("the identity link store could not be built: %w", err)
	}
	owners, err := ownerpostgres.New(pool, c.Schema, c.OwnerRow.Table, c.OwnerRow.ResourceColumn, c.OwnerRow.OwnerColumn)
	if err != nil {
		pool.Close()
		return nil, decidedbindingpostgres.Provider{}, ownerpostgres.OwnerTable{}, nil, nil, fmt.Errorf("the owner table could not be built: %w", err)
	}
	var columns *ownerpostgres.ColumnTable
	if c.ColumnRow != nil {
		ct, err := ownerpostgres.NewColumnTable(pool, c.Schema, c.ColumnRow.Table, c.ColumnRow.PrincipalColumn, c.ColumnRow.ResourceColumn, c.ColumnRow.ColumnColumn)
		if err != nil {
			pool.Close()
			return nil, decidedbindingpostgres.Provider{}, ownerpostgres.OwnerTable{}, nil, nil, fmt.Errorf("the column table could not be built: %w", err)
		}
		columns = &ct
	}
	var reads *ownerpostgres.ReadTable
	if c.ProviderRead != nil {
		rt, err := ownerpostgres.NewReadTable(pool, c.Schema, c.ProviderRead.Table, c.ProviderRead.ResourceColumn, c.ProviderRead.PayloadColumn)
		if err != nil {
			pool.Close()
			return nil, decidedbindingpostgres.Provider{}, ownerpostgres.OwnerTable{}, nil, nil, fmt.Errorf("the read table could not be built: %w", err)
		}
		reads = &rt
	}
	return pool, links, owners, columns, reads, nil
}

// schemaSQL collects the SQL every store requires. Applying it is the
// deployment's migration procedure, not this command's job.
func schemaSQL(links decidedbindingpostgres.Provider) []string {
	return links.LinkSchemaSQL()
}

// dsnEnv names the environment variable that carries the PostgreSQL
// connection string. The connection secret stays out of the config file, out
// of argv, and out of logs (plan/NOW.md).
const dsnEnv = "TEI_CONSUMER_OWN_ROW_PG_DSN"

// run parses the flags, assembles the stores, and serves the protected route.
// It returns an error for every deployment defect; a consumer denial is never
// an error.
func run(args []string, stdout, stderr *os.File) error {
	flags := flag.NewFlagSet("reference-consumer-own-row-deployment", flag.ContinueOnError)
	var (
		configPath  = flags.String("config", "", "deployment config JSON (fixed table and column names)")
		listen      = flags.String("listen", "127.0.0.1:8080", "HTTP listen address")
		printSchema = flags.Bool("print-schema", false, "print the SQL the stores require and exit; applying it is the deployment's migration procedure")
	)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if *configPath == "" {
		return fmt.Errorf("-config is required")
	}
	c, err := readConfig(*configPath)
	if err != nil {
		return err
	}
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		return fmt.Errorf("CONSUMER_DATABASE_UNCONFIGURED: -serve requires %s", dsnEnv)
	}
	pool, links, owners, columns, reads, err := assemble(dsn, c)
	if err != nil {
		return err
	}
	defer pool.Close()
	if *printSchema {
		for _, statement := range schemaSQL(links) {
			fmt.Fprintln(stdout, statement)
		}
		return nil
	}
	// The protected route itself is assembled in the serve step; see serve.go.
	return serve(pool, links, owners, columns, reads, c, *listen, stdout, stderr)
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
