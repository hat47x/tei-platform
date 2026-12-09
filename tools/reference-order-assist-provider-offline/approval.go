package orderassistoffline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
)

// Stage is one step of a discount approval policy.
type Stage struct {
	ID           string `json:"id"`
	Role         string `json:"role"`
	CreditBefore bool   `json:"creditBefore,omitempty"` // the external credit must be consumed before this stage decides
	SendbackTo   string `json:"sendbackTo,omitempty"`
	// Exclude declares stage IDs whose decisions this stage may not share an
	// actor with. A policy uses it to separate duties (SoD): whoever decided
	// an excluded stage on the same case cannot also decide this stage, no
	// matter which role they hold or which delegation they present. The pair
	// is symmetric: declaring S2 excludes S1 means the S1 approver cannot
	// decide S2 and the S2 approver cannot decide S1.
	Exclude []string `json:"exclude,omitempty"`
}

// Policy is a versioned approval policy. A case is pinned to the version
// (and its digest) it was opened with (P-WF-02).
type Policy struct {
	Schema  string  `json:"schema"`
	Version string  `json:"version"`
	Stages  []Stage `json:"stages"`
	// SendbackInvalidates declares which approvals a sendback withdraws:
	// "target-and-later" (approvals at the sendback target and every later
	// stage) or "all".
	SendbackInvalidates string `json:"sendbackInvalidates"`
}

// Migration maps the stages of one policy version onto another.
type Migration struct {
	Schema   string            `json:"schema"`
	From     string            `json:"from"`
	To       string            `json:"to"`
	StageMap map[string]string `json:"stageMap"`    // pending stage -> landing stage
	Carry    map[string]string `json:"approvalMap"` // approved stage -> stage the approval counts for
}

const (
	policySchema    = "tei.reference.order-assist.approval-policy/candidate-v0"
	migrationSchema = "tei.reference.order-assist.policy-migration/candidate-v0"
)

func (p Policy) index(stage string) int {
	for i, s := range p.Stages {
		if s.ID == stage {
			return i
		}
	}
	return -1
}

// Validate checks the policy is internally consistent.
func (p Policy) Validate() error {
	if p.Schema != policySchema || p.Version == "" || len(p.Stages) == 0 {
		return fmt.Errorf("policy %q: schema, version or stages missing", p.Version)
	}
	if p.SendbackInvalidates != "target-and-later" && p.SendbackInvalidates != "all" {
		return fmt.Errorf("policy %q: undeclared sendback scope %q", p.Version, p.SendbackInvalidates)
	}
	for i, s := range p.Stages {
		if s.ID == "" || s.Role == "" || p.index(s.ID) != i {
			return fmt.Errorf("policy %q: stage %d id/role missing or duplicate", p.Version, i)
		}
		if s.SendbackTo != "" {
			if t := p.index(s.SendbackTo); t < 0 || t >= i {
				return fmt.Errorf("policy %q: stage %s sends back to a later or unknown stage", p.Version, s.ID)
			}
		}
	}
	return nil
}

// Validate checks the migration against both policies.
func (m Migration) Validate(from, to Policy) error {
	if m.Schema != migrationSchema || m.From != from.Version || m.To != to.Version {
		return fmt.Errorf("migration %s->%s does not match policies %s->%s", m.From, m.To, from.Version, to.Version)
	}
	for k, v := range m.StageMap {
		if from.index(k) < 0 || to.index(v) < 0 {
			return fmt.Errorf("migration stage map %s->%s names an unknown stage", k, v)
		}
	}
	for k, v := range m.Carry {
		if from.index(k) < 0 || to.index(v) < 0 {
			return fmt.Errorf("migration approval map %s->%s names an unknown stage", k, v)
		}
	}
	return nil
}

func policyDigest(p Policy) string {
	raw, _ := json.Marshal(p)
	c, _ := canonicalJSON(raw)
	return digestBytes(c)
}

// LoadPolicy reads and validates a policy file.
func LoadPolicy(path string) (Policy, error) {
	var p Policy
	raw, err := os.ReadFile(path)
	if err == nil {
		err = decodeStrict(raw, &p)
	}
	if err == nil {
		err = p.Validate()
	}
	return p, err
}

// LoadMigration reads a migration file.
func LoadMigration(path string) (Migration, error) {
	var m Migration
	raw, err := os.ReadFile(path)
	if err == nil {
		err = decodeStrict(raw, &m)
	}
	return m, err
}

func decodeStrict(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// Approval errors. Each refused attempt is also recorded as an event.
var (
	ErrStaleQuote          = errors.New("approval targets a quote digest that is not current")
	ErrQuoteNotValid       = errors.New("quote is not valid for approval")
	ErrWrongStage          = errors.New("case is not at this stage")
	ErrCaseClosed          = errors.New("case is closed")
	ErrNotAuthorized       = errors.New("actor holds neither the role nor a delegation for it")
	ErrDelegationOutOfTerm = errors.New("delegation does not cover the business date")
	// ErrSelfApproval is a decision on the actor's own case. A delegation
	// does not cure it: the interest conflict stands whoever holds the pen.
	ErrSelfApproval = errors.New("the actor is the case's own applicant")
	// ErrSoDConflict: the actor already decided a stage the policy declares
	// excluded from this one, on the same case. 職務分掌の排他は、役職や委任が
	// あっても免除されない。
	ErrSoDConflict    = errors.New("the actor already decided a stage excluded from this one")
	ErrCreditNotReady = errors.New("external credit is not consumed for this quote digest")
	ErrNoSendback     = errors.New("stage declares no sendback target")
	ErrUnmappedStage  = errors.New("case is at a stage the migration does not map")
)

// Delegation-granting errors. Each is a design rule from
// plan/design/ORGANIZATION_RELATION_GOVERNANCE_MODEL_2026-10.md §5.2 and
// plan/design/ORGANIZATION_STAGED_MODELING_PLAN_2026-11.md §10.13 that this
// reference turns into a constraint, so the rule is enforced even when the
// caller is the deployment itself.
var (
	// ErrDelegationAmplification: the delegator does not hold the role, so
	// granting it would give the delegate authority the delegator does not
	// have. 委任先が元の委任者より広い権限を取得することを認めない。
	ErrDelegationAmplification = errors.New("delegation would grant a role the delegator does not hold")
	// ErrDelegationChain: the delegate already holds a delegation of the same
	// role, so this grant would start a chain. 再委任の連鎖は既定で許可しない。
	ErrDelegationChain = errors.New("delegation would chain onto a role the delegate already holds by delegation")
	// ErrDelegationCycle is a self-delegation, the smallest cycle.
	ErrDelegationCycle = errors.New("delegation cannot name the delegator as its own delegate")
	// ErrDelegationRevoked is a refused revocation of an already-revoked or
	// absent delegation.
	ErrDelegationRevoked = errors.New("delegation is not current")
	// ErrDelegationOverCap: the amount the delegate is deciding on exceeds the
	// delegation's amount cap. A Host Grant does not lift it. The cap is part
	// of the delegation itself, and the delegate inherits the cap, not the
	// delegator's whole authority.
	ErrDelegationOverCap = errors.New("the decided amount exceeds the delegation's amount cap")
	// ErrDelegationOutOfScope: the delegation is scoped to a different case.
	// A case-scoped delegation does not travel, and a Host Grant does not move
	// it. 対象すり替えを拒否する。
	ErrDelegationOutOfScope = errors.New("the delegation is scoped to a different case")
)

// InstallPolicy stores a policy version; active makes it the one new cases use.
func (s *Server) InstallPolicy(ctx context.Context, p Policy, active bool) error {
	if err := p.Validate(); err != nil {
		return err
	}
	raw, _ := json.Marshal(p)
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if active {
			if _, err := tx.Exec(ctx, `UPDATE oapo.policy SET active_for_new_cases=false`); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO oapo.policy VALUES ($1,$2,$3,$4)`, p.Version, policyDigest(p), raw, active); err != nil {
			return err
		}
		_, err := recordEvent(ctx, tx, "policy-installed", "", "", map[string]any{"version": p.Version, "digest": policyDigest(p), "active": active})
		return err
	})
}

// AddPrincipal registers a person with a role.
func (s *Server) AddPrincipal(ctx context.Context, id, role string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO oapo.principal VALUES ($1,$2)`, id, role)
	return err
}

// AddPrincipalInTenant registers a person with a role in one tenant. The
// tenant id is recorded so a delegation may be scoped to it. TEI Core keeps
// the single User/Identity/Tenant ledger; this fixture only records the id.
func (s *Server) AddPrincipalInTenant(ctx context.Context, id, role, tenant string) error {
	if tenant == "" {
		return errors.New("a principal in a tenant needs a tenant id")
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO oapo.principal(principal_id, role, tenant) VALUES ($1,$2,$3)`, id, role, tenant)
	return err
}

// AddDelegation lets delegate act for delegator's role between two business
// dates. amountCapMinor caps the amount the delegate may decide on; 0 means
// no cap. caseScope scopes the delegation to a single case; empty means the
// delegation covers every case the role could act on. The cap and the scope
// are part of the delegation: the delegate inherits the constraint, never the
// delegator's whole authority. A Host Grant does not lift either.
//
// The grant is refused when it would violate the governance rules this
// reference is responsible for enforcing:
//
//   - the delegator must hold the role themselves (no amplification);
//   - the delegator must not delegate to themselves (no cycle);
//   - the delegate must not already hold a delegation of the same role (no
//     chains, so a holder of delegated authority cannot pass it on).
//
// Refusals are recorded as events in their own transaction, so an operator can
// see who tried to grant what and why it did not happen. The grant itself and
// its event commit atomically; a refusal records that nothing was granted.
// AddDelegation lets delegate act for delegator's role between two business
// dates. amountCapMinor caps the amount the delegate may decide on; 0 means
// no cap. caseScope scopes the delegation to a single case; empty means the
// delegation covers every case the role could act on. tenantScope scopes the
// delegation to one tenant; empty means every tenant the role could act on.
// The cap and the scopes are part of the delegation: the delegate inherits
// the constraint, never the delegator's whole authority. A Host Grant does
// not lift either.
func (s *Server) AddDelegation(ctx context.Context, delegator, delegate, role, from, to string, amountCapMinor int64, caseScope string) error {
	return s.addDelegation(ctx, delegator, delegate, role, from, to, amountCapMinor, caseScope, "")
}

// AddDelegationInTenant grants a delegation scoped to one tenant. The grant
// is refused when the delegation would violate the same governance rules as
// AddDelegation; the tenant scope only narrows what the delegate may decide.
func (s *Server) AddDelegationInTenant(ctx context.Context, delegator, delegate, role, from, to string, amountCapMinor int64, caseScope, tenantScope string) error {
	if tenantScope == "" {
		return errors.New("a tenant-scoped delegation needs a tenant id")
	}
	return s.addDelegation(ctx, delegator, delegate, role, from, to, amountCapMinor, caseScope, tenantScope)
}

func (s *Server) addDelegation(ctx context.Context, delegator, delegate, role, from, to string, amountCapMinor int64, caseScope, tenantScope string) error {
	// The refusal record carries the scopes the grant tried to declare. An
	// audit that shows "amplification refused" without the scopes cannot
	// answer "what would this grant have covered had it succeeded".
	refuse := func(reason string, err error) error {
		recordErr := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
			_, err := recordEvent(ctx, tx, "delegation-refused", "", "", map[string]any{
				"delegator": delegator, "delegate": delegate, "role": role, "reason": reason,
				"caseScope": caseScope, "tenantScope": tenantScope,
			})
			return err
		})
		if recordErr != nil {
			return fmt.Errorf("%w (refusal could not be recorded: %v)", err, recordErr)
		}
		return err
	}
	if delegator == delegate {
		return refuse("cycle", fmt.Errorf("%w: delegator and delegate are the same principal %q", ErrDelegationCycle, delegator))
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		// No amplification: the delegator must hold the role themselves. A
		// delegation sourced from nothing would grant authority nobody has.
		var delegatorRole string
		if err := tx.QueryRow(ctx, `SELECT role FROM oapo.principal WHERE principal_id=$1`, delegator).Scan(&delegatorRole); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return refuse("amplification", fmt.Errorf("%w: delegator %q holds no principal record", ErrDelegationAmplification, delegator))
			}
			return err
		}
		if delegatorRole != role {
			return refuse("amplification", fmt.Errorf("%w: delegator %q holds %q, not %q", ErrDelegationAmplification, delegator, delegatorRole, role))
		}
		// No chains: the delegate must not already be acting for somebody else
		// in the same role. Chains are the path by which delegated authority
		// drifts away from whoever is accountable for it.
		var chainID int64
		chainErr := tx.QueryRow(ctx,
			`SELECT delegation_id FROM oapo.delegation WHERE delegate=$1 AND role=$2 AND revoked_at IS NULL`,
			delegate, role).Scan(&chainID)
		if chainErr == nil {
			return refuse("chain", fmt.Errorf("%w: delegate %q already holds a current delegation of %q", ErrDelegationChain, delegate, role))
		} else if !errors.Is(chainErr, pgx.ErrNoRows) {
			return chainErr
		}
		if caseScope != "" {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM oapo.approval_case WHERE case_id=$1)`, caseScope).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return refuse("case-scope", fmt.Errorf("%w: the scoped case %q does not exist", ErrDelegationOutOfScope, caseScope))
			}
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO oapo.delegation(delegator, delegate, role, valid_from, valid_to, amount_cap_minor, case_scope, tenant_scope) VALUES ($1,$2,$3,$4,$5,NULLIF($6,0),NULLIF($7,''),NULLIF($8,''))`,
			delegator, delegate, role, from, to, amountCapMinor, caseScope, tenantScope); err != nil {
			return err
		}
		_, err := recordEvent(ctx, tx, "delegation-granted", "", "", map[string]any{
			"delegator": delegator, "delegate": delegate, "role": role, "validFrom": from, "validTo": to, "amountCapMinor": amountCapMinor, "caseScope": caseScope, "tenantScope": tenantScope,
		})
		return err
	})
}

// DelegationAuditRow is one delegation audit event for one principal: what was
// granted, refused, or revoked, with the scopes the grant declared.
type DelegationAuditRow struct {
	Seq    int64
	Kind   string
	Detail []byte
}

// DelegationAudit reads the delegation audit trail for one principal — the
// grants, refusals, and revocations whose delegator or delegate is that
// principal, oldest first. It is the read path a deployment's audit display
// composes on; this reference records the events but displays nothing, and the
// display shape is the Owner's (#5875/#2020).
//
// The returned Detail is the event's JSON payload as recorded — this read path
// does not filter, reshape, or interpret it. A principal with no audit trail
// returns an empty slice; a store failure is an execution error.
func (s *Server) DelegationAudit(ctx context.Context, principal string) ([]DelegationAuditRow, error) {
	if principal == "" {
		return nil, errors.New("reading a delegation audit trail needs a principal")
	}
	rows, err := s.Pool.Query(ctx,
		`SELECT seq, kind, detail FROM oapo.event
		 WHERE kind IN ('delegation-granted','delegation-refused','delegation-revoked')
		   AND (detail->>'delegator' = $1 OR detail->>'delegate' = $1)
		 ORDER BY seq`, principal)
	if err != nil {
		return nil, fmt.Errorf("the delegation audit trail could not be read: %w", err)
	}
	defer rows.Close()
	var out []DelegationAuditRow
	for rows.Next() {
		var r DelegationAuditRow
		if err := rows.Scan(&r.Seq, &r.Kind, &r.Detail); err != nil {
			return nil, fmt.Errorf("the delegation audit trail could not be read: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("the delegation audit trail could not be read: %w", err)
	}
	return out, nil
}

// RevokeDelegation withdraws a current delegation named by its full key
// (delegator, delegate, role). The revocation is itself a decision: it needs
// an actor and a basis, and it leaves the row in place with its history, so
// what was delegated and why it ended stays readable.
//
// Repeatedly revoking an already-revoked delegation is refused rather than
// treated as success: the caller is asserting that a delegation is current
// when it is not, which is a caller defect worth surfacing instead of hiding.
func (s *Server) RevokeDelegation(ctx context.Context, delegator, delegate, role, actor, basis string) error {
	if actor == "" || basis == "" {
		return errors.New("revoking a delegation needs the revoking actor and a basis")
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE oapo.delegation SET revoked_at=now(), revoked_by=$4, revoked_basis=$5
			 WHERE delegator=$1 AND delegate=$2 AND role=$3 AND revoked_at IS NULL`,
			delegator, delegate, role, actor, basis)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: the delegation %q->%q of %q is already revoked or does not exist",
				ErrDelegationRevoked, delegator, delegate, role)
		}
		_, err = recordEvent(ctx, tx, "delegation-revoked", "", "", map[string]any{
			"delegator": delegator, "delegate": delegate, "role": role, "revokedBy": actor, "basis": basis,
		})
		return err
	})
}

// SetBusinessDate moves the business date. Delegation periods are judged on
// this date, not on any machine clock.
func (s *Server) SetBusinessDate(ctx context.Context, date string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE oapo.clock SET business_date=$1 WHERE id=1`, date)
	return err
}

func loadPolicyTx(ctx context.Context, tx pgx.Tx, version string) (Policy, string, error) {
	var raw []byte
	var digest string
	if err := tx.QueryRow(ctx, `SELECT definition, digest FROM oapo.policy WHERE version=$1`, version).Scan(&raw, &digest); err != nil {
		return Policy{}, "", err
	}
	var p Policy
	err := json.Unmarshal(raw, &p)
	return p, digest, err
}

// OpenCase opens an approval case for a valid quote under the active policy.
//
// applicant records who is asking for the approval. It is optional (empty
// means "unknown"), but when it names a principal, no one — neither that
// principal themselves nor anyone acting on their behalf — may decide the
// case. 自己承認は委任があっても拒否する。
func (s *Server) OpenCase(ctx context.Context, caseID, quoteID, applicant string) error {
	return s.openCase(ctx, caseID, quoteID, applicant, "tenant-a")
}

// OpenCaseInTenant opens a case in one tenant. The tenant is recorded on the
// case so a tenant-scoped delegation decides only cases of its own tenant.
func (s *Server) OpenCaseInTenant(ctx context.Context, caseID, quoteID, applicant, tenant string) error {
	if tenant == "" {
		return errors.New("opening a case in a tenant needs a tenant id")
	}
	return s.openCase(ctx, caseID, quoteID, applicant, tenant)
}

func (s *Server) openCase(ctx context.Context, caseID, quoteID, applicant, tenant string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var status, digest string
		if err := tx.QueryRow(ctx, `SELECT status, digest FROM oapo.quote WHERE quote_id=$1 FOR SHARE`, quoteID).Scan(&status, &digest); err != nil {
			return err
		}
		if status != "valid" {
			return fmt.Errorf("%w: %s", ErrQuoteNotValid, status)
		}
		var version string
		if err := tx.QueryRow(ctx, `SELECT version FROM oapo.policy WHERE active_for_new_cases`).Scan(&version); err != nil {
			return err
		}
		p, pd, err := loadPolicyTx(ctx, tx, version)
		if err != nil {
			return err
		}
		if applicant != "" {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM oapo.principal WHERE principal_id=$1)`, applicant).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return fmt.Errorf("the case applicant %q holds no principal record", applicant)
			}
		}
		seq, err := recordEvent(ctx, tx, "case-opened", quoteID, caseID, map[string]any{"policy": version, "policyDigest": pd, "quoteDigest": digest, "applicant": applicant})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO oapo.approval_case(case_id, quote_id, quote_digest, policy_version, policy_digest, stage, status, opened_seq, applicant, tenant)
			VALUES ($1,$2,$3,$4,$5,$6,'pending',$7,NULLIF($8,''),$9)`, caseID, quoteID, digest, version, pd, p.Stages[0].ID, seq, applicant, tenant)
		return err
	})
}

// Decision is one approver action. IfMatch is the quote digest the approver
// saw; it must still be the current digest (RFC 9110 conditional request).
type Decision struct {
	CaseID   string
	Stage    string
	Actor    string
	Decision string // approve | sendback | reject
	IfMatch  string
}

// ActionRecord is a stored approver action.
type ActionRecord struct {
	ActionID          int64  `json:"actionId"`
	PolicyVersion     string `json:"policyVersion"`
	Stage             string `json:"stage"`
	Decision          string `json:"decision"`
	Actor             string `json:"actor"`
	OnBehalfOf        string `json:"onBehalfOf,omitempty"`
	QuoteDigest       string `json:"quoteDigest"`
	BusinessDate      string `json:"businessDate"`
	Valid             bool   `json:"valid"`
	InvalidatedReason string `json:"invalidatedReason,omitempty"`
	MigratedFrom      string `json:"migratedFrom,omitempty"`
}

// CaseState is the current state of a case.
type CaseState struct {
	CaseID        string         `json:"caseId"`
	QuoteID       string         `json:"quoteId"`
	QuoteDigest   string         `json:"quoteDigest"`
	PolicyVersion string         `json:"policyVersion"`
	PolicyDigest  string         `json:"policyDigest"`
	Stage         string         `json:"stage"`
	Status        string         `json:"status"`
	Actions       []ActionRecord `json:"actions"`
}

// Case reads a case with its actions.
func (s *Server) Case(ctx context.Context, caseID string) (CaseState, error) {
	var c CaseState
	if err := s.Pool.QueryRow(ctx, `SELECT case_id, quote_id, quote_digest, policy_version, policy_digest, coalesce(stage,''), status
		FROM oapo.approval_case WHERE case_id=$1`, caseID).Scan(&c.CaseID, &c.QuoteID, &c.QuoteDigest, &c.PolicyVersion, &c.PolicyDigest, &c.Stage, &c.Status); err != nil {
		return c, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT action_id, policy_version, stage, decision, actor, coalesce(on_behalf_of,''), quote_digest,
		business_date::text, valid, coalesce(invalidated_reason,''), coalesce(migrated_from,'') FROM oapo.approval_action WHERE case_id=$1 ORDER BY action_id`, caseID)
	if err != nil {
		return c, err
	}
	c.Actions, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ActionRecord, error) {
		var a ActionRecord
		err := r.Scan(&a.ActionID, &a.PolicyVersion, &a.Stage, &a.Decision, &a.Actor, &a.OnBehalfOf, &a.QuoteDigest, &a.BusinessDate,
			&a.Valid, &a.InvalidatedReason, &a.MigratedFrom)
		return a, err
	})
	return c, err
}

// Decide records an approver action. A refused attempt is committed as an
// event and the error is returned.
func (s *Server) Decide(ctx context.Context, d Decision) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	refuse := func(cause error, detail map[string]any) error {
		detail["refused"] = cause.Error()
		detail["decision"] = d.Decision
		detail["stage"] = d.Stage
		detail["actor"] = d.Actor
		detail["ifMatch"] = d.IfMatch
		if _, err := recordEvent(ctx, tx, "decision-refused", "", d.CaseID, detail); err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		return cause
	}
	var c CaseState
	var applicant *string
	if err := tx.QueryRow(ctx, `SELECT quote_id, quote_digest, policy_version, coalesce(stage,''), status, applicant FROM oapo.approval_case WHERE case_id=$1 FOR UPDATE`,
		d.CaseID).Scan(&c.QuoteID, &c.QuoteDigest, &c.PolicyVersion, &c.Stage, &c.Status, &applicant); err != nil {
		return err
	}
	if c.Status != "pending" {
		return refuse(ErrCaseClosed, map[string]any{"status": c.Status})
	}
	// 自己承認の拒否。委任の有無とは独立に、actor が案件の申請者自身であれば
	// 判断できない。利益相反は、誰がペンを持っていても利益相反である。
	if applicant != nil && *applicant != "" && *applicant == d.Actor {
		return refuse(ErrSelfApproval, map[string]any{"applicant": *applicant})
	}

	var qStatus, qDigest, bizDate string
	if err := tx.QueryRow(ctx, `SELECT status, digest FROM oapo.quote WHERE quote_id=$1 FOR SHARE`, c.QuoteID).Scan(&qStatus, &qDigest); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT business_date::text FROM oapo.clock WHERE id=1`).Scan(&bizDate); err != nil {
		return err
	}
	if d.IfMatch != qDigest || c.QuoteDigest != qDigest {
		return refuse(ErrStaleQuote, map[string]any{"currentDigest": qDigest, "caseDigest": c.QuoteDigest})
	}
	if qStatus != "valid" {
		return refuse(ErrQuoteNotValid, map[string]any{"quoteStatus": qStatus})
	}
	p, _, err := loadPolicyTx(ctx, tx, c.PolicyVersion)
	if err != nil {
		return err
	}
	idx := p.index(d.Stage)
	if d.Stage != c.Stage || idx < 0 {
		return refuse(ErrWrongStage, map[string]any{"caseStage": c.Stage})
	}
	stage := p.Stages[idx]
	// 職務分掌の排他。Policy がこの段に Exclude を宣言していれば、同じ案件で
	// 排他対象の段を既に判断した actor は、役職・委任の如何を問わず、この段を
	// 判断できない。排他は対称である。判定は、有効な判断の記録（approval_action）
	// を読んで行う。差し戻しで無効化された判断は、排他の根拠にならない。
	if len(stage.Exclude) > 0 {
		var excludedStage string
		err := tx.QueryRow(ctx, `SELECT stage FROM oapo.approval_action
			WHERE case_id=$1 AND actor=$2 AND valid AND decision='approve' AND stage = ANY($3) LIMIT 1`,
			d.CaseID, d.Actor, stage.Exclude).Scan(&excludedStage)
		if err == nil {
			return refuse(ErrSoDConflict, map[string]any{"decidedStage": excludedStage, "thisStage": d.Stage})
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	var role string
	if err := tx.QueryRow(ctx, `SELECT role FROM oapo.principal WHERE principal_id=$1`, d.Actor).Scan(&role); err != nil {
		return refuse(ErrNotAuthorized, map[string]any{})
	}
	var onBehalf *string
	var delegationID *int64
	if role != stage.Role {
		var inTerm, anyDelegation bool
		var who string
		var id int64
		var cap *int64
		var scope *string
		var tenantScope *string
		err := tx.QueryRow(ctx, `SELECT delegation_id, delegator, $3::date BETWEEN valid_from AND valid_to, amount_cap_minor, case_scope, tenant_scope FROM oapo.delegation
			WHERE delegate=$1 AND role=$2 AND revoked_at IS NULL ORDER BY ($3::date BETWEEN valid_from AND valid_to) DESC, delegation_id LIMIT 1`,
			d.Actor, stage.Role, bizDate).Scan(&id, &who, &inTerm, &cap, &scope, &tenantScope)
		if err == nil {
			anyDelegation = true
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if !anyDelegation {
			return refuse(ErrNotAuthorized, map[string]any{"role": role, "stageRole": stage.Role})
		}
		if !inTerm {
			return refuse(ErrDelegationOutOfTerm, map[string]any{"businessDate": bizDate, "delegationId": id, "delegator": who})
		}
		// The case scope is part of the delegation. A scoped delegation does
		// not travel to another case, whoever asks for it.
		if scope != nil && *scope != d.CaseID {
			return refuse(ErrDelegationOutOfScope, map[string]any{"caseScope": *scope, "requestedCase": d.CaseID, "delegationId": id, "delegator": who})
		}
		// The tenant scope is part of the delegation. A tenant-scoped
		// delegation does not travel to another tenant: the case's tenant is
		// read from the case, and a delegation scoped to another tenant
		// decides nothing here, whoever asks for it.
		if tenantScope != nil {
			var caseTenant string
			if err := tx.QueryRow(ctx, `SELECT tenant FROM oapo.approval_case WHERE case_id=$1`, d.CaseID).Scan(&caseTenant); err != nil {
				return err
			}
			if *tenantScope != caseTenant {
				return refuse(ErrDelegationOutOfScope, map[string]any{"tenantScope": *tenantScope, "caseTenant": caseTenant, "delegationId": id, "delegator": who})
			}
		}
		// The amount cap is part of the delegation. It is checked only when the
		// decision is an approval; a sendback or a reject decides nothing about
		// money, so the cap does not bound it.
		if d.Decision == "approve" && cap != nil {
			var net int64
			if err := tx.QueryRow(ctx, `SELECT coalesce((revalidation->'judgment'->'result'->>'netMinor')::bigint, 0) FROM oapo.quote WHERE quote_id=$1`,
				c.QuoteID).Scan(&net); err != nil {
				return err
			}
			if net > *cap {
				return refuse(ErrDelegationOverCap, map[string]any{"netMinor": net, "amountCapMinor": *cap, "delegationId": id, "delegator": who})
			}
		}
		onBehalf, delegationID = &who, &id
	}
	newStage, newStatus := c.Stage, "pending"
	switch d.Decision {
	case "approve":
		if stage.CreditBefore {
			var state, creditDigest string
			err := tx.QueryRow(ctx, `SELECT state, quote_digest FROM oapo.credit_step WHERE case_id=$1`, d.CaseID).Scan(&state, &creditDigest)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && (state != "consumed" || creditDigest != c.QuoteDigest)) {
				return refuse(ErrCreditNotReady, map[string]any{"creditState": state})
			} else if err != nil {
				return err
			}
		}
		if idx+1 < len(p.Stages) {
			newStage = p.Stages[idx+1].ID
		} else {
			newStatus = "approved"
		}
	case "sendback":
		if stage.SendbackTo == "" {
			return refuse(ErrNoSendback, map[string]any{})
		}
		target := p.index(stage.SendbackTo)
		var stages []string
		for i, st := range p.Stages {
			if p.SendbackInvalidates == "all" || i >= target {
				stages = append(stages, st.ID)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE oapo.approval_action SET valid=false, invalidated_reason='sendback-from-'||$2
			WHERE case_id=$1 AND valid AND decision='approve' AND stage = ANY($3)`, d.CaseID, d.Stage, stages); err != nil {
			return err
		}
		newStage = stage.SendbackTo
	case "reject":
		newStatus = "rejected"
	default:
		return fmt.Errorf("unknown decision %q", d.Decision)
	}
	seq, err := recordEvent(ctx, tx, "decision", c.QuoteID, d.CaseID, map[string]any{"decision": d.Decision, "stage": d.Stage,
		"actor": d.Actor, "onBehalfOf": onBehalf, "policy": c.PolicyVersion, "quoteDigest": c.QuoteDigest, "businessDate": bizDate})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO oapo.approval_action(case_id, policy_version, stage, decision, actor, on_behalf_of, delegation_id,
		quote_digest, business_date, seq, valid) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,true)`,
		d.CaseID, c.PolicyVersion, d.Stage, d.Decision, d.Actor, onBehalf, delegationID, c.QuoteDigest, bizDate, seq); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE oapo.approval_case SET stage=$2, status=$3 WHERE case_id=$1`, d.CaseID, newStage, newStatus); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// invalidateApprovalsForQuote runs in the transaction that changed a quote's
// digest: every pending case on the quote loses its approvals and returns to
// its policy's first stage, now pinned to the new digest.
func invalidateApprovalsForQuote(ctx context.Context, tx pgx.Tx, quoteID, newDigest string) error {
	rows, err := tx.Query(ctx, `SELECT c.case_id, c.quote_digest, p.definition->'stages'->0->>'id' FROM oapo.approval_case c
		JOIN oapo.policy p ON p.version=c.policy_version WHERE c.quote_id=$1 AND c.status='pending' FOR UPDATE OF c`, quoteID)
	if err != nil {
		return err
	}
	type pending struct{ id, digest, first string }
	cases, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pending, error) {
		var p pending
		err := r.Scan(&p.id, &p.digest, &p.first)
		return p, err
	})
	if err != nil {
		return err
	}
	for _, c := range cases {
		tag, err := tx.Exec(ctx, `UPDATE oapo.approval_action SET valid=false, invalidated_reason='quote-changed' WHERE case_id=$1 AND valid AND decision='approve'`, c.id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE oapo.approval_case SET stage=$2, quote_digest=$3 WHERE case_id=$1`, c.id, c.first, newDigest); err != nil {
			return err
		}
		if _, err := recordEvent(ctx, tx, "approvals-invalidated", quoteID, c.id, map[string]any{"from": c.digest, "to": newDigest,
			"invalidated": tag.RowsAffected(), "restartAt": c.first}); err != nil {
			return err
		}
	}
	return nil
}

// MigrateCase moves a pending case to the migration's target policy. The
// case lands on the mapped stage; approvals listed in the approval map are
// carried for earlier stages, others are withdrawn. A case at an unmapped
// stage is refused and stays on its policy.
func (s *Server) MigrateCase(ctx context.Context, caseID string, m Migration) (string, error) {
	var landed string
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var stage, version, status, quoteID string
		if err := tx.QueryRow(ctx, `SELECT coalesce(stage,''), policy_version, status, quote_id FROM oapo.approval_case WHERE case_id=$1 FOR UPDATE`,
			caseID).Scan(&stage, &version, &status, &quoteID); err != nil {
			return err
		}
		from, _, err := loadPolicyTx(ctx, tx, m.From)
		if err != nil {
			return err
		}
		to, toDigest, err := loadPolicyTx(ctx, tx, m.To)
		if err != nil {
			return err
		}
		if err := m.Validate(from, to); err != nil {
			return err
		}
		if status != "pending" || version != m.From {
			return fmt.Errorf("%w: case %s is %s on %s", ErrCaseClosed, caseID, status, version)
		}
		target, ok := m.StageMap[stage]
		if !ok {
			return fmt.Errorf("%w: %s", ErrUnmappedStage, stage)
		}
		landed = target
		landIdx := to.index(target)
		rows, err := tx.Query(ctx, `SELECT action_id, stage FROM oapo.approval_action WHERE case_id=$1 AND valid AND decision='approve'`, caseID)
		if err != nil {
			return err
		}
		type act struct {
			id    int64
			stage string
		}
		acts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (act, error) {
			var a act
			return a, r.Scan(&a.id, &a.stage)
		})
		if err != nil {
			return err
		}
		carried := map[string]string{}
		for _, a := range acts {
			if dst, ok := m.Carry[a.stage]; ok && to.index(dst) < landIdx {
				if _, err := tx.Exec(ctx, `UPDATE oapo.approval_action SET stage=$2, policy_version=$3, migrated_from=$4 WHERE action_id=$1`,
					a.id, dst, to.Version, version+"#"+a.stage); err != nil {
					return err
				}
				carried[a.stage] = dst
			} else if _, err := tx.Exec(ctx, `UPDATE oapo.approval_action SET valid=false, invalidated_reason='not-carried-by-migration' WHERE action_id=$1`, a.id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE oapo.approval_case SET policy_version=$2, policy_digest=$3, stage=$4,
			history = history || jsonb_build_array(jsonb_build_object('migratedFrom',$5::text,'fromStage',$6::text,'toStage',$4::text))
			WHERE case_id=$1`, caseID, to.Version, toDigest, target, version, stage); err != nil {
			return err
		}
		_, err = recordEvent(ctx, tx, "case-migrated", quoteID, caseID, map[string]any{"from": version, "to": to.Version,
			"fromStage": stage, "toStage": target, "carried": carried})
		return err
	})
	if errors.Is(err, ErrUnmappedStage) {
		_ = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
			_, e := recordEvent(ctx, tx, "case-migration-refused", "", caseID, map[string]any{"reason": err.Error(), "migration": m.From + "->" + m.To})
			return e
		})
	}
	return landed, err
}
