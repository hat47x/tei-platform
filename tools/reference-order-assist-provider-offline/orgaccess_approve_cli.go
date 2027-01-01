package orderassistoffline

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/orgaccess/postgres"
)

var ErrOrgAccessIneligible = errors.New("org-access preflight did not authorize this approval")

type approvalCLIResult struct {
	CaseID   string                   `json:"caseId"`
	Actor    string                   `json:"actor"`
	Stage    string                   `json:"stage"`
	Decision OrgAccessDecisionOutcome `json:"decision"`
}

// runApproval is the existing reference CLI entry for an approval operation.
// It requires a DSN from TEI_ORGACCESS_PG_DSN (never from argv), two
// deployment-fixed schemas, case and actor, the expected quote digest, an
// as-of timestamp, and an exact case confirmation so a copied command cannot
// silently approve another case.
func runApproval(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("approve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	orgSchema := fs.String("org-schema", "", "deployment-fixed schema containing orgaccess Dataset tables")
	mappingSchema := fs.String("mapping-schema", "", "deployment-fixed schema containing principal/person, policy-role and case/unit mappings")
	caseID := fs.String("case", "", "case id")
	actor := fs.String("actor", "", "oapo principal id")
	ifMatch := fs.String("if-match", "", "expected quote digest")
	asOfText := fs.String("as-of", "", "as-of timestamp in RFC3339")
	confirmCase := fs.String("confirm-case", "", "must exactly equal -case to confirm the approval attempt")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("approve does not accept positional arguments")
	}
	dsn := strings.TrimSpace(os.Getenv("TEI_ORGACCESS_PG_DSN"))
	for name, value := range map[string]string{
		"TEI_ORGACCESS_PG_DSN": dsn, "-org-schema": *orgSchema, "-mapping-schema": *mappingSchema,
		"-case": *caseID, "-actor": *actor, "-if-match": *ifMatch, "-as-of": *asOfText,
		"-confirm-case": *confirmCase,
	} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("approve requires %s", name)
		}
	}
	if *confirmCase != *caseID {
		return fmt.Errorf("-confirm-case must exactly match -case")
	}
	asOf, err := time.Parse(time.RFC3339, *asOfText)
	if err != nil {
		return fmt.Errorf("-as-of must be RFC3339: %w", err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect approval database: %w", err)
	}
	defer pool.Close()
	caseDB, err := NewCaseDatabase(pool, *mappingSchema)
	if err != nil {
		return err
	}
	binding, err := caseDB.LoadBinding(ctx)
	if err != nil {
		return err
	}
	organization, err := postgres.New(pool, *orgSchema)
	if err != nil {
		return err
	}
	caseRecord, _, _, err := caseDB.LoadCase(ctx, *caseID)
	if err != nil {
		return err
	}

	server := &Server{Pool: pool}
	outcome, operationErr := server.DecideThroughOrgAccessFromDatabase(ctx, caseDB, binding, organization,
		Decision{CaseID: *caseID, Stage: caseRecord.Stage, Actor: *actor, Decision: "approve", IfMatch: *ifMatch}, asOf)
	result := approvalCLIResult{CaseID: *caseID, Actor: *actor, Stage: caseRecord.Stage, Decision: outcome}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(result); err != nil {
		return fmt.Errorf("encode approval result: %w", err)
	}
	if operationErr != nil {
		return fmt.Errorf("approval operation failed; inspect commit status in result: %w", operationErr)
	}
	if outcome.Eligibility.Outcome != "eligible" {
		return fmt.Errorf("%w: %s", ErrOrgAccessIneligible, outcome.Eligibility.Reason)
	}
	return nil
}
