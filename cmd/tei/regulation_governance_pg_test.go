package main

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// governanceDecision is one decision table's answer for one row, as the view
// report writes it.
type governanceDecision struct {
	Outcome string `json:"outcome"`
	Row     int    `json:"row"`
	Answer  string `json:"answer"`
}

// governanceDerivedDecision is a governanceDecision with the inputs its rules
// derived.
type governanceDerivedDecision struct {
	governanceDecision
	Derived []struct {
		Input string `json:"input"`
		Value string `json:"value"`
	} `json:"derived"`
}

// derived is the value the rules gave an input, empty when they left it open.
func (d governanceDerivedDecision) derived(input string) string {
	for _, candidate := range d.Derived {
		if candidate.Input == input {
			return candidate.Value
		}
	}
	return "not derived"
}

// TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI reads the
// regulation-governance Workspace from a real, disposable PostgreSQL database
// through the product CLI.
//
// The test is deliberately one layer above the reference tool: it does not
// call tools/reference-regulation-governance. It asks the product's
// `tei view -environment` to read exceptions under one regulation and evaluate
// the model's rules and decision tables against the rows, then compares the
// answers with expectations written from testdata/regulation-governance/seed.sql
// and the model's tables. The approval and period facts are derived by the rules
// the coverage table names, over the raw values the Contract Query returns; the
// other facts are the Query's. The decision tables are the model's meaning.
//
// A missing DSN skips the test. A skip is not a pass: the workflow that runs
// this file rejects a skip that names the DSN.
func TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI(t *testing.T) {
	const databaseName = "tei_regulation_governance_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the regulation governance real PostgreSQL read was not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	workspace := filepath.Join("..", "..", "examples", "regulation-governance")
	fixtures := filepath.Join("..", "..", "testdata", "regulation-governance")
	binary := buildCLIForLifecycle(t)

	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspace,
		"-database", "governance_core", "-provider", "postgres", "-format", "sql",
	)
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	tables := []string{
		"public.governance_approvals",
		"public.governance_bindings",
		"public.governance_clauses",
		"public.governance_controls",
		"public.governance_exceptions",
		"public.governance_policies",
		"public.governance_regulations",
		"public.governance_scopes",
	}
	for _, table := range tables {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range tables {
			if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
				t.Errorf("cannot clean up %s: %v", table, err)
			}
		}
	})
	if _, err := db.Exec(ddl.stdout); err != nil {
		t.Fatalf("cannot apply the generated DDL: %v", err)
	}
	seed, err := os.ReadFile(filepath.Join(fixtures, "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(seed)); err != nil {
		t.Fatalf("cannot seed the regulation governance rows: %v", err)
	}

	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspace); validated.code != 0 {
		t.Fatalf("the regulation governance Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}

	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "exception_register",
		"-pattern", "exception_register.exceptions",
		"-environment", "development",
		"-input", "regulation_id=REG-SALES-01",
		"-input", "as_of=2026-12-09",
		"-input", "scope_ref=sales.order.submit",
		"-input", "subject_kind=operation",
		"-input", "org_unit=sales",
		"-format", "json",
	)
	if got.code != 0 {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	if strings.Contains(got.stdout, dsn) {
		t.Fatal("the database connection string appeared in the JSON output")
	}
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Application    string                                   `json:"application"`
			Pattern        string                                   `json:"pattern"`
			Environment    string                                   `json:"environment"`
			KeyAttributes  []string                                 `json:"keyAttributes"`
			Coverage       string                                   `json:"coverage"`
			Rows           []json.RawMessage                        `json:"rows"`
			PerRow         map[string]map[string]string             `json:"perRow"`
			DecisionPerRow map[string]map[string]governanceDecision `json:"decisionPerRow"`
			DecisionTables []struct {
				Operator string `json:"operator"`
				Inputs   []struct {
					Name              string   `json:"name"`
					Item              string   `json:"item"`
					DerivedFrom       []string `json:"derivedFrom"`
					DerivationNotUsed string   `json:"derivationNotUsed"`
				} `json:"inputs"`
			} `json:"decisionTables"`
			DecisionNotApplied []struct {
				Operator string `json:"operator"`
				Reason   string `json:"reason"`
			} `json:"decisionNotApplied"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("invalid CLI JSON: %v (%s)", err, got.stdout)
	}
	if !report.OK {
		t.Fatalf("the header-detail read did not succeed: %s", got.stdout)
	}
	if report.Result.Application != "exception_register" || report.Result.Pattern != "exception_register.exceptions" ||
		report.Result.Environment != "development" {
		t.Fatalf("application=%q pattern=%q environment=%q",
			report.Result.Application, report.Result.Pattern, report.Result.Environment)
	}
	if !reflect.DeepEqual(report.Result.KeyAttributes, []string{"governance.exception.exception_id"}) {
		t.Fatalf("keyAttributes=%v", report.Result.KeyAttributes)
	}
	// A header-detail read never claims every row of the relation; the one
	// regulation read here happens to hold every exception of that regulation.
	if report.Result.Coverage != "partial" {
		t.Fatalf("coverage=%q, want partial", report.Result.Coverage)
	}

	// The Seed's exceptions under REG-SALES-01, in the Query's ORDER BY
	// exception_id. EXC-OPS belongs to REG-OPS-02 and must not appear.
	//
	// The SET is hand-written from the Seed. The SEQUENCE is not: which collation
	// orders "EXC-REVOKE-EARLY" before "EXC-REVOKED" is a property of the database
	// the test is pointed at, not of this repository. Asking the same database to
	// order the hand-written set keeps the set independent of the implementation
	// and makes the sequence check portable across collations (#2586).
	wantKeys := []string{
		"EXC-ACTIVE", "EXC-EXPIRED", "EXC-FUTURE", "EXC-LATE",
		"EXC-NO-APPROVAL", "EXC-NO-APPROVER", "EXC-RETAIN", "EXC-REVERSED",
		"EXC-REVOKE-EARLY", "EXC-REVOKED", "EXC-ROLE", "EXC-SCOPE",
		"EXC-SOD", "EXC-UNBOUNDED",
	}
	var keys []string
	for _, raw := range report.Result.Rows {
		var row struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatalf("row shape: %v", err)
		}
		keys = append(keys, row.Key)
	}
	wantOrder := databaseOrderOfKeys(t, db, wantKeys)
	if !reflect.DeepEqual(keys, wantOrder) {
		t.Fatalf("keys=%v, want the Seed's keys in the database's ORDER BY order %v", keys, wantOrder)
	}

	// The rule answers that are not "satisfied". Every other rule answer on
	// every row is "satisfied" and is checked below, so a row or rule that
	// drifts cannot pass silently.
	wantRuleAnomalies := map[string]map[string]string{
		"EXC-LATE": {
			"governance.exception.approved_not_after_valid_from": "not-satisfied",
		},
		"EXC-NO-APPROVAL": {
			"governance.exception.approved_on_is_stated":         "not-satisfied",
			"governance.exception.approved_not_after_valid_from": "undecided",
		},
		"EXC-NO-APPROVER": {
			"governance.exception.approved_by_is_stated":           "not-satisfied",
			"governance.exception.requester_differs_from_approver": "undecided",
		},
		"EXC-REVERSED": {
			"governance.exception.valid_from_not_after_valid_to": "not-satisfied",
		},
		"EXC-ROLE": {
			"governance.exception.approver_role_is_the_required_role": "not-satisfied",
		},
		"EXC-REVOKE-EARLY": {
			"governance.exception.revocation_not_before_approval": "not-satisfied",
		},
		"EXC-SOD": {
			"governance.exception.requester_differs_from_approver": "not-satisfied",
		},
		"EXC-UNBOUNDED": {
			"governance.exception.valid_to_is_stated":            "not-satisfied",
			"governance.exception.valid_from_not_after_valid_to": "undecided",
		},
	}
	rules := []string{
		"governance.exception.valid_to_is_stated",
		"governance.exception.approved_on_is_stated",
		"governance.exception.approved_by_is_stated",
		"governance.exception.requested_by_is_stated",
		"governance.exception.valid_from_not_after_valid_to",
		"governance.exception.approved_not_after_valid_from",
		"governance.exception.revocation_not_before_approval",
		"governance.exception.requester_differs_from_approver",
		"governance.exception.approver_role_is_stated",
		"governance.exception.approver_role_is_the_required_role",
	}
	if len(report.Result.PerRow) != len(wantKeys) {
		t.Fatalf("%d rule-answer rows, want %d", len(report.Result.PerRow), len(wantKeys))
	}
	for _, key := range wantKeys {
		answers := report.Result.PerRow[key]
		if len(answers) != len(rules) {
			t.Fatalf("%s has %d rule answers, want %d: %v", key, len(answers), len(rules), answers)
		}
		for _, rule := range rules {
			want := "satisfied"
			if anomalies, ok := wantRuleAnomalies[key]; ok {
				if anomaly, ok := anomalies[rule]; ok {
					want = anomaly
				}
			}
			if answers[rule] != want {
				t.Errorf("%s %s=%q, want %q", key, rule, answers[rule], want)
			}
		}
	}

	// The decision tables are the model's meaning. The row and answer of each
	// table are written from the tables as authored and from the Seed's facts;
	// they are not copied from this run.
	wantDecisions := map[string]map[string]governanceDecision{
		"EXC-ACTIVE":       {"governance.exception_coverage": {Outcome: "matched", Row: 1, Answer: `"exception-covers"`}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
		"EXC-EXPIRED":      {"governance.exception_coverage": {Outcome: "matched", Row: 3, Answer: `"control-required"`}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
		"EXC-FUTURE":       {"governance.exception_coverage": {Outcome: "matched", Row: 7, Answer: `"control-required"`}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
		"EXC-LATE":         {"governance.exception_coverage": {Outcome: "matched", Row: 5, Answer: `"control-required"`}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
		"EXC-NO-APPROVAL":  {"governance.exception_coverage": {Outcome: "matched", Row: 5, Answer: `"control-required"`}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
		"EXC-NO-APPROVER":  {"governance.exception_coverage": {Outcome: "matched", Row: 5, Answer: `"control-required"`}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
		"EXC-RETAIN":       {"governance.exception_coverage": {Outcome: "matched", Row: 2, Answer: `"control-required"`}, "governance.regulation_applies": {Outcome: "matched", Row: 5, Answer: `"not-applies"`}},
		"EXC-REVERSED":     {"governance.exception_coverage": {Outcome: "matched", Row: 3, Answer: `"control-required"`}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
		"EXC-REVOKE-EARLY": {"governance.exception_coverage": {Outcome: "matched", Row: 5, Answer: `"control-required"`}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
		"EXC-REVOKED":      {"governance.exception_coverage": {Outcome: "matched", Row: 5, Answer: `"control-required"`}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
		"EXC-ROLE":         {"governance.exception_coverage": {Outcome: "matched", Row: 5, Answer: `"control-required"`}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
		"EXC-SCOPE":        {"governance.exception_coverage": {Outcome: "matched", Row: 2, Answer: `"control-required"`}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
		"EXC-SOD":          {"governance.exception_coverage": {Outcome: "matched", Row: 5, Answer: `"control-required"`}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
		"EXC-UNBOUNDED":    {"governance.exception_coverage": {Outcome: "undecided"}, "governance.regulation_applies": {Outcome: "matched", Row: 1, Answer: `"applies"`}},
	}
	if len(report.Result.DecisionPerRow) != len(wantKeys) {
		t.Fatalf("%d decision rows, want %d", len(report.Result.DecisionPerRow), len(wantKeys))
	}
	for _, key := range wantKeys {
		want, ok := wantDecisions[key]
		if !ok {
			t.Fatalf("no expected decisions for %s", key)
		}
		got := report.Result.DecisionPerRow[key]
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s decisions=%+v, want %+v", key, got, want)
		}
	}
	// The change-reverify table has no row item to read: it is reported as not
	// applied, with the reason, rather than answered from nothing.
	if len(report.Result.DecisionNotApplied) != 1 {
		t.Fatalf("decisionNotApplied=%+v; want exactly change_reverify", report.Result.DecisionNotApplied)
	}
	if report.Result.DecisionNotApplied[0].Operator != "governance.change_reverify" ||
		!strings.Contains(report.Result.DecisionNotApplied[0].Reason, "change_kind") {
		t.Fatalf("decisionNotApplied=%+v; want change_reverify naming change_kind", report.Result.DecisionNotApplied)
	}

	// The approval and the period have one source, the declared rules. The Query
	// returns no fact of the same name that could answer in their place (#8412).
	derivedInputs := map[string]int{}
	for _, table := range report.Result.DecisionTables {
		for _, input := range table.Inputs {
			if input.DerivationNotUsed != "" {
				t.Errorf("%s %s was not derived: %s", table.Operator, input.Name, input.DerivationNotUsed)
			}
			if len(input.DerivedFrom) != 0 {
				if input.Item != "" {
					t.Errorf("%s %s has two sources: %+v", table.Operator, input.Name, input)
				}
				derivedInputs[input.Name] = len(input.DerivedFrom)
			}
		}
	}
	if want := map[string]int{"exception_granted": 10, "exception_in_period": 2}; !reflect.DeepEqual(derivedInputs, want) {
		t.Errorf("derived inputs and their rule counts = %v, want %v", derivedInputs, want)
	}

	// The applicability decision must also be answered on real rows when the
	// facts are false. The same exceptions are read with org_unit=logistics:
	// the clause reaching org unit sales no longer matches (row 3 of the
	// applicability table), and the clause reaching every org unit has a
	// subject-kind mismatch (row 5). The coverage table's own facts do not
	// depend on the organization input, so its answers stay as above.
	otherOrg := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "exception_register",
		"-pattern", "exception_register.exceptions",
		"-environment", "development",
		"-input", "regulation_id=REG-SALES-01",
		"-input", "as_of=2026-12-09",
		"-input", "scope_ref=sales.order.submit",
		"-input", "subject_kind=operation",
		"-input", "org_unit=logistics",
		"-format", "json",
	)
	if otherOrg.code != 0 {
		t.Fatalf("the other-organization read failed: code=%d stdout=%s stderr=%s", otherOrg.code, otherOrg.stdout, otherOrg.stderr)
	}
	var otherReport struct {
		OK     bool `json:"ok"`
		Result struct {
			DecisionPerRow map[string]map[string]governanceDecision `json:"decisionPerRow"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(otherOrg.stdout), &otherReport); err != nil {
		t.Fatalf("invalid other-organization JSON: %v (%s)", err, otherOrg.stdout)
	}
	if !otherReport.OK {
		t.Fatalf("the other-organization read did not succeed: %s", otherOrg.stdout)
	}
	for _, key := range wantKeys {
		decisions := otherReport.Result.DecisionPerRow[key]
		applicability, ok := decisions["governance.regulation_applies"]
		if !ok {
			t.Fatalf("%s: no applicability decision in the other-organization read", key)
		}
		wantRow := 3
		if key == "EXC-RETAIN" {
			wantRow = 5
		}
		if applicability.Outcome != "matched" || applicability.Row != wantRow || applicability.Answer != `"not-applies"` {
			t.Errorf("%s applicability in the other organization = %+v; want row %d not-applies", key, applicability, wantRow)
		}
		coverage := decisions["governance.exception_coverage"]
		if coverage != wantDecisions[key]["governance.exception_coverage"] {
			t.Errorf("%s coverage in the other organization = %+v; want %+v",
				key, coverage, wantDecisions[key]["governance.exception_coverage"])
		}
	}

	// Extend only this disposable database after the original seed assertions.
	// Each new row differs from EXC-ACTIVE only in its identity and one
	// participant value. PostgreSQL distinguishes SQL NULL from empty text;
	// neither is a stated participant of this business record.
	if _, err := db.Exec(`
		INSERT INTO public.governance_exceptions
		    (exception_id, clause_id, regulation_id, scope_ref, valid_from, valid_to,
		     approved_on, revoked_on, requested_by, approved_by, approver_role)
		SELECT v.id, e.clause_id, e.regulation_id, e.scope_ref, e.valid_from, e.valid_to,
		       e.approved_on, e.revoked_on, v.requester, v.approver, v.role
		FROM public.governance_exceptions e
		CROSS JOIN (VALUES
		    ('EXC-NO-REQUESTER', NULL::text, 'tanaka', 'sales-manager'),
		    ('EXC-EMPTY-REQUESTER', '', 'tanaka', 'sales-manager'),
		    ('EXC-EMPTY-APPROVER', 'sato', '', 'sales-manager'),
		    ('EXC-EMPTY-ROLE', 'sato', 'tanaka', '')
		) AS v(id, requester, approver, role)
		WHERE e.exception_id = 'EXC-ACTIVE'
	`); err != nil {
		t.Fatalf("cannot seed participant boundary rows: %v", err)
	}

	// The fixed December read does not prove the approval or revocation
	// boundary. Read the same seeded records at adjacent evaluation dates.
	// Compare both routes on the same seeded records. The record carries the role
	// its control asks for, read from the control and not written by hand.
	for _, tc := range []struct {
		key, asOf string
		row       int
		answer    string
	}{
		{"EXC-ACTIVE", "2026-09-19", 7, "control-required"},
		{"EXC-ACTIVE", "2026-09-20", 3, "control-required"},
		{"EXC-ACTIVE", "2026-10-01", 1, "exception-covers"},
		{"EXC-UNBOUNDED", "2026-09-20", 3, "control-required"},
		{"EXC-REVOKED", "2026-10-31", 1, "exception-covers"},
		{"EXC-REVOKED", "2026-11-01", 5, "control-required"},
		{"EXC-REVOKED", "2026-11-02", 5, "control-required"},
		{"EXC-REVOKE-EARLY", "2026-12-09", 5, "control-required"},
		{"EXC-NO-REQUESTER", "2026-12-09", 5, "control-required"},
		{"EXC-EMPTY-REQUESTER", "2026-12-09", 5, "control-required"},
		{"EXC-EMPTY-APPROVER", "2026-12-09", 5, "control-required"},
		{"EXC-ROLE", "2026-12-09", 5, "control-required"},
		{"EXC-EMPTY-ROLE", "2026-12-09", 5, "control-required"},
	} {
		t.Run(tc.key+"/"+tc.asOf, func(t *testing.T) {
			want := governanceDecision{Outcome: "matched", Row: tc.row, Answer: `"` + tc.answer + `"`}
			view := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", workspace,
				"-application", "exception_register",
				"-pattern", "exception_register.exceptions",
				"-environment", "development",
				"-input", "regulation_id=REG-SALES-01",
				"-input", "as_of="+tc.asOf,
				"-input", "scope_ref=sales.order.submit",
				"-input", "subject_kind=operation",
				"-input", "org_unit=sales",
				"-format", "json",
			)
			var boundaryReport struct {
				OK     bool `json:"ok"`
				Result struct {
					DecisionPerRow map[string]map[string]governanceDecision `json:"decisionPerRow"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(view.stdout), &boundaryReport); err != nil {
				t.Fatalf("boundary view JSON: %v", err)
			}
			if view.code != 0 || !boundaryReport.OK {
				t.Fatalf("boundary view failed: code=%d stderr=%s", view.code, view.stderr)
			}
			if got := boundaryReport.Result.DecisionPerRow[tc.key]["governance.exception_coverage"]; got != want {
				t.Fatalf("view %s at %s = %+v, want %+v", tc.key, tc.asOf, got, want)
			}
			// Read only raw persisted attributes. A retrieved SQL NULL becomes
			// an explicit empty value in the existing record contract, not an
			// omitted (unread) key. The evaluation date is the same caller input.
			attributes := []string{"valid_from", "valid_to", "approved_on", "revoked_on", "requested_by", "approved_by", "approver_role", "required_role"}
			var raw [8]sql.NullString
			if err := db.QueryRow(`
				SELECT e.valid_from::text, e.valid_to::text, e.approved_on::text,
				       e.revoked_on::text, e.requested_by, e.approved_by, e.approver_role, ctl.approval_role
				FROM public.governance_exceptions e
				JOIN public.governance_policies p ON p.clause_id = e.clause_id
				JOIN public.governance_controls ctl ON ctl.policy_id = p.policy_id
				WHERE e.exception_id = $1
			`, tc.key).Scan(&raw[0], &raw[1], &raw[2], &raw[3], &raw[4], &raw[5], &raw[6], &raw[7]); err != nil {
				t.Fatalf("read raw exception attributes: %v", err)
			}
			// Pin the physical value before the record contract maps both
			// SQL NULL and empty text to an explicit empty record value.
			switch tc.key {
			case "EXC-NO-REQUESTER":
				if raw[4].Valid {
					t.Fatal("expected SQL NULL requester")
				}
			case "EXC-EMPTY-REQUESTER":
				if !raw[4].Valid || raw[4].String != "" {
					t.Fatalf("expected empty SQL requester, got %+v", raw[4])
				}
			case "EXC-EMPTY-APPROVER":
				if !raw[5].Valid || raw[5].String != "" {
					t.Fatalf("expected empty SQL approver, got %+v", raw[5])
				}
			}
			record := map[string]string{"governance.exception.evaluated_on": tc.asOf}
			for i, attr := range attributes {
				record["governance.exception."+attr] = raw[i].String
			}
			encoded, err := json.Marshal(record)
			if err != nil {
				t.Fatal(err)
			}
			recordPath := filepath.Join(t.TempDir(), "exception.json")
			if err := os.WriteFile(recordPath, encoded, 0o600); err != nil {
				t.Fatal(err)
			}
			decision := runCLIProcessWithStreams(t, binary,
				"decide", "-workspace", workspace,
				"-operator", "governance.exception_coverage",
				"-record", recordPath,
				"-values", "exception_scope_matches=true",
				"-format", "json",
			)
			var derived struct {
				OK     bool               `json:"ok"`
				Result governanceDecision `json:"result"`
			}
			if err := json.Unmarshal([]byte(decision.stdout), &derived); err != nil {
				t.Fatalf("boundary decide JSON: %v", err)
			}
			if decision.code != 0 || !derived.OK {
				t.Fatalf("boundary decide failed: code=%d stderr=%s", decision.code, decision.stderr)
			}
			if derived.Result != want {
				t.Fatalf("record %s at %s = %+v, want %+v", tc.key, tc.asOf, derived.Result, want)
			}
		})
	}

	// A clause can name several controls. Until the model defines which
	// control(s) an exception covers, neither picking the first row nor
	// deduplicating identical answers is valid. Pin the existing read
	// boundary's refusal, even when both controls require the same role.
	for _, tc := range []struct {
		name, role string
	}{
		{"same-role-controls", "sales-manager"},
		{"different-role-controls", "sales-auditor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const controlID = "CTRL-APPROVAL-EXTRA"
			if _, err := db.Exec(`
				INSERT INTO public.governance_controls
				    (control_id, policy_id, control_kind, evidence_class, approval_role)
				VALUES ($1, 'POL-SALES-APPROVAL', 'preventive', 'blocking-approval', $2)
			`, controlID, tc.role); err != nil {
				t.Fatalf("insert second control: %v", err)
			}
			t.Cleanup(func() {
				if _, err := db.Exec("DELETE FROM public.governance_controls WHERE control_id = $1", controlID); err != nil {
					t.Errorf("remove second control: %v", err)
				}
			})

			view := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", workspace,
				"-application", "exception_register",
				"-pattern", "exception_register.exceptions",
				"-environment", "development",
				"-input", "regulation_id=REG-SALES-01",
				"-input", "as_of=2026-12-09",
				"-input", "scope_ref=sales.order.submit",
				"-input", "subject_kind=operation",
				"-input", "org_unit=sales",
				"-format", "json",
			)
			var refused struct {
				OK bool `json:"ok"`
			}
			if err := json.Unmarshal([]byte(view.stdout), &refused); err != nil {
				t.Fatalf("duplicate-control refusal is not JSON: %v (%s)", err, view.stdout)
			}
			if view.code != 1 || refused.OK ||
				!strings.Contains(view.stdout, "VIEW_EXECUTION_FAILED") ||
				!strings.Contains(view.stdout, "two rows with the key EXC-ACTIVE") ||
				strings.Contains(view.stdout, "decisionPerRow") {
				t.Fatalf("duplicate controls must refuse the read without decisions: code=%d stdout=%s stderr=%s",
					view.code, view.stdout, view.stderr)
			}
		})
	}

	// A policy without a control is not a second candidate control, and
	// the absence of every candidate must not erase the exception record.
	// Keep the existing answer for a single candidate; with no candidate,
	// the required role is unknown. A known SoD violation still refutes
	// granted independently of role resolution.
	for _, tc := range []struct {
		name           string
		withoutControl bool
		want           governanceDecision
	}{
		{"empty-sibling-policy", false, governanceDecision{Outcome: "matched", Row: 1, Answer: `"exception-covers"`}},
		{"no-candidate-control", true, governanceDecision{Outcome: "undecided"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const policyID = "POL-SALES-EMPTY"
			if _, err := db.Exec(`
				INSERT INTO public.governance_policies (policy_id, clause_id, statement, enforcement)
				VALUES ($1, 'CLAUSE-SALES-3.2', 'No control in this fixture', 'blocking')
			`, policyID); err != nil {
				t.Fatalf("insert empty policy: %v", err)
			}
			t.Cleanup(func() {
				if _, err := db.Exec("DELETE FROM public.governance_policies WHERE policy_id = $1", policyID); err != nil {
					t.Errorf("remove empty policy: %v", err)
				}
			})
			if tc.withoutControl {
				result, err := db.Exec("DELETE FROM public.governance_controls WHERE control_id = 'CTRL-APPROVAL-10K'")
				if err != nil {
					t.Fatalf("remove the seeded control: %v", err)
				}
				t.Cleanup(func() {
					if _, err := db.Exec(`
						INSERT INTO public.governance_controls
						    (control_id, policy_id, control_kind, evidence_class, approval_role)
						VALUES ('CTRL-APPROVAL-10K', 'POL-SALES-APPROVAL',
						        'preventive', 'blocking-approval', 'sales-manager')
					`); err != nil {
						t.Errorf("restore the seeded control: %v", err)
					}
				})
				if n, err := result.RowsAffected(); err != nil || n != 1 {
					t.Fatalf("removed %d controls, want one: %v", n, err)
				}
			}

			view := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", workspace,
				"-application", "exception_register",
				"-pattern", "exception_register.exceptions",
				"-environment", "development",
				"-input", "regulation_id=REG-SALES-01",
				"-input", "as_of=2026-12-09",
				"-input", "scope_ref=sales.order.submit",
				"-input", "subject_kind=operation",
				"-input", "org_unit=sales",
				"-format", "json",
			)
			var observed struct {
				OK     bool `json:"ok"`
				Result struct {
					Coverage string `json:"coverage"`
					Rows     []struct {
						Key string `json:"key"`
					} `json:"rows"`
					DecisionPerRow map[string]map[string]governanceDerivedDecision `json:"decisionPerRow"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(view.stdout), &observed); err != nil {
				t.Fatalf("control boundary JSON: %v (%s)", err, view.stdout)
			}
			if view.code != 0 || !observed.OK {
				t.Fatalf("control boundary read failed: code=%d stdout=%s stderr=%s", view.code, view.stdout, view.stderr)
			}
			if observed.Result.Coverage != "partial" || len(observed.Result.Rows) != len(wantKeys)+4 ||
				len(observed.Result.DecisionPerRow) != len(wantKeys)+4 {
				t.Fatalf("control boundary coverage=%q rows=%d decision rows=%d; want partial and %d rows",
					observed.Result.Coverage, len(observed.Result.Rows), len(observed.Result.DecisionPerRow), len(wantKeys)+4)
			}
			count := 0
			for _, row := range observed.Result.Rows {
				if row.Key != "EXC-ACTIVE" {
					continue
				}
				count++
				want := "true"
				if tc.withoutControl {
					want = ""
				}
				if got := observed.Result.DecisionPerRow[row.Key]["governance.exception_coverage"].derived("exception_granted"); got != want {
					t.Fatalf("granted = %q, want %q", got, want)
				}
			}
			if count != 1 {
				t.Fatalf("active exception appeared %d times, want exactly once", count)
			}
			if got := observed.Result.DecisionPerRow["EXC-ACTIVE"]["governance.exception_coverage"].governanceDecision; got != tc.want {
				t.Fatalf("active exception decision = %+v, want %+v", got, tc.want)
			}
			wantRefuted := governanceDecision{Outcome: "matched", Row: 5, Answer: `"control-required"`}
			if got := observed.Result.DecisionPerRow["EXC-SOD"]["governance.exception_coverage"].governanceDecision; got != wantRefuted {
				t.Fatalf("known SoD violation = %+v, want %+v", got, wantRefuted)
			}
		})
	}

	// Row security can hide a candidate control, and the rows then look exactly
	// like a single candidate. One visible candidate does not prove that it is the
	// only one, so the required role stays unknown (#8412). What refutes the
	// approval without the control still answers, and the reason names the table.
	t.Run("row-security-can-hide-a-candidate", func(t *testing.T) {
		const role, password = "tei_regulation_reader", "local_fixture_only"
		for _, statement := range []string{
			"DROP ROLE IF EXISTS " + role,
			"CREATE ROLE " + role + " LOGIN PASSWORD '" + password + "'",
			"GRANT SELECT ON " + strings.Join(tables, ", ") + " TO " + role,
		} {
			if _, err := db.Exec(statement); err != nil {
				t.Fatalf("prepare the limited role: %v", err)
			}
		}
		t.Cleanup(func() {
			if _, err := db.Exec("DROP OWNED BY " + role + "; DROP ROLE " + role); err != nil {
				t.Errorf("remove the limited role: %v", err)
			}
		})
		limited, err := url.Parse(dsn)
		if err != nil {
			t.Fatal("the test DSN is not a URL")
		}
		limited.User = url.UserPassword(role, password)

		covers := governanceDecision{Outcome: "matched", Row: 1, Answer: `"exception-covers"`}
		refuted := governanceDecision{Outcome: "matched", Row: 5, Answer: `"control-required"`}
		undecided := governanceDecision{Outcome: "undecided"}
		for _, tc := range []struct {
			name, table, visible string
			active               governanceDecision
		}{
			{"no-row-security", "", "", covers},
			{"second-control-hidden", "public.governance_controls", "control_id <> 'CTRL-HIDDEN'", undecided},
			{"second-policy-hidden", "public.governance_policies", "policy_id <> 'POL-HIDDEN'", undecided},
			{"every-control-hidden", "public.governance_controls", "false", undecided},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if tc.table != "" {
					t.Cleanup(func() {
						if _, err := db.Exec(`DROP POLICY IF EXISTS reader ON ` + tc.table + `;
							ALTER TABLE ` + tc.table + ` DISABLE ROW LEVEL SECURITY;
							DELETE FROM public.governance_controls WHERE control_id = 'CTRL-HIDDEN';
							DELETE FROM public.governance_policies WHERE policy_id = 'POL-HIDDEN'`); err != nil {
							t.Errorf("restore the candidates: %v", err)
						}
					})
					if _, err := db.Exec(`
						INSERT INTO public.governance_policies (policy_id, clause_id, statement, enforcement)
						VALUES ('POL-HIDDEN', 'CLAUSE-SALES-3.2', 'A second policy', 'blocking');
						INSERT INTO public.governance_controls
						    (control_id, policy_id, control_kind, evidence_class, approval_role)
						VALUES ('CTRL-HIDDEN', 'POL-HIDDEN', 'preventive', 'blocking-approval', 'role-hidden');
						ALTER TABLE ` + tc.table + ` ENABLE ROW LEVEL SECURITY;
						CREATE POLICY reader ON ` + tc.table + ` FOR SELECT TO ` + role + ` USING (` + tc.visible + `)`); err != nil {
						t.Fatalf("hide a candidate: %v", err)
					}
				}
				t.Setenv("TEI_VIEW_PG_DSN", limited.String())
				view := runCLIProcessWithStreams(t, binary,
					"view", "-workspace", workspace,
					"-application", "exception_register",
					"-pattern", "exception_register.exceptions",
					"-environment", "development",
					"-input", "regulation_id=REG-SALES-01",
					"-input", "as_of=2026-12-09",
					"-input", "scope_ref=sales.order.submit",
					"-input", "subject_kind=operation",
					"-input", "org_unit=sales",
					"-format", "json",
				)
				var observed struct {
					OK     bool `json:"ok"`
					Result struct {
						CoverageReason string                                          `json:"coverageReason"`
						DecisionPerRow map[string]map[string]governanceDerivedDecision `json:"decisionPerRow"`
					} `json:"result"`
				}
				if err := json.Unmarshal([]byte(view.stdout), &observed); err != nil {
					t.Fatalf("limited view JSON: %v (%s)", err, view.stdout)
				}
				if view.code != 0 || !observed.OK {
					t.Fatalf("limited read failed: code=%d stdout=%s stderr=%s", view.code, view.stdout, view.stderr)
				}
				for _, secret := range []string{"CTRL-HIDDEN", "POL-HIDDEN", "role-hidden", password} {
					if strings.Contains(view.stdout+view.stderr, secret) {
						t.Errorf("the output discloses %q", secret)
					}
				}

				want := map[string]governanceDecision{
					"EXC-ACTIVE":       tc.active,
					"EXC-SOD":          refuted,
					"EXC-REVOKED":      refuted,
					"EXC-REVOKE-EARLY": refuted,
					"EXC-LATE":         refuted,
					"EXC-NO-APPROVAL":  refuted,
					"EXC-NO-APPROVER":  refuted,
					// Approved after the evaluated day, and outside its period.
					"EXC-FUTURE": {Outcome: "matched", Row: 7, Answer: `"control-required"`},
				}
				if tc.table == "" {
					if strings.Contains(observed.Result.CoverageReason, "row security") {
						t.Errorf("reason without row security = %q", observed.Result.CoverageReason)
					}
				} else {
					if !strings.Contains(observed.Result.CoverageReason, "row security is active in this session on "+tc.table+";") {
						t.Errorf("reason = %q, want it to name %s", observed.Result.CoverageReason, tc.table)
					}
					// Only the hidden control could refute this one.
					want["EXC-ROLE"] = undecided
					// The period or the scope is known to be false, but the table answers
					// only when every input is known, so the open approval keeps it open.
					for _, key := range []string{"EXC-EXPIRED", "EXC-RETAIN", "EXC-REVERSED", "EXC-SCOPE"} {
						want[key] = undecided
					}
				}
				for key, answer := range want {
					if got := observed.Result.DecisionPerRow[key]["governance.exception_coverage"].governanceDecision; got != answer {
						t.Errorf("%s = %+v, want %+v", key, got, answer)
					}
				}
				for _, key := range []string{"EXC-EXPIRED", "EXC-REVERSED"} {
					if got := observed.Result.DecisionPerRow[key]["governance.exception_coverage"].derived("exception_in_period"); got != "false" {
						t.Errorf("%s period = %q, want false", key, got)
					}
				}
				for _, key := range wantKeys {
					before := report.Result.DecisionPerRow[key]["governance.regulation_applies"]
					if got := observed.Result.DecisionPerRow[key]["governance.regulation_applies"].governanceDecision; got != before || before.Outcome == "" {
						t.Errorf("%s regulation_applies = %+v, want the unrestricted answer %+v", key, got, before)
					}
				}
			})
		}
	})

	// The two facts are separate. A missing start leaves the approval open, since
	// "approved before the start" cannot be judged, and does not refute it (#8412).
	t.Run("period-with-missing-boundary", func(t *testing.T) {
		if _, err := db.Exec(`
			INSERT INTO public.governance_exceptions
			    (exception_id, clause_id, regulation_id, scope_ref, valid_from, valid_to,
			     approved_on, revoked_on, requested_by, approved_by, approver_role)
			SELECT 'EXC-NO-START', clause_id, regulation_id, scope_ref, NULL, valid_to,
			       approved_on, revoked_on, requested_by, approved_by, approver_role
			FROM public.governance_exceptions WHERE exception_id = 'EXC-ACTIVE'
		`); err != nil {
			t.Fatalf("seed missing start: %v", err)
		}
		t.Cleanup(func() {
			if _, err := db.Exec("DELETE FROM public.governance_exceptions WHERE exception_id = 'EXC-NO-START'"); err != nil {
				t.Errorf("remove missing start: %v", err)
			}
		})
		for _, tc := range []struct {
			key, asOf, period, granted, outcome string
		}{
			{"EXC-UNBOUNDED", "2026-09-20", "false", "true", "matched"},
			{"EXC-UNBOUNDED", "2026-10-01", "", "true", "undecided"},
			// A missing start leaves the answer itself open at both dates.
			{"EXC-NO-START", "2026-12-31", "", "", "undecided"},
			{"EXC-NO-START", "2027-01-01", "false", "", "undecided"},
		} {
			t.Run(tc.key+"/"+tc.asOf, func(t *testing.T) {
				view := runCLIProcessWithStreams(t, binary,
					"view", "-workspace", workspace,
					"-application", "exception_register",
					"-pattern", "exception_register.exceptions",
					"-environment", "development",
					"-input", "regulation_id=REG-SALES-01",
					"-input", "as_of="+tc.asOf,
					"-input", "scope_ref=sales.order.submit",
					"-input", "subject_kind=operation",
					"-input", "org_unit=sales",
					"-format", "json",
				)
				var observed struct {
					OK     bool `json:"ok"`
					Result struct {
						DecisionPerRow map[string]map[string]governanceDerivedDecision `json:"decisionPerRow"`
					} `json:"result"`
				}
				if err := json.Unmarshal([]byte(view.stdout), &observed); err != nil {
					t.Fatalf("period view JSON: %v (%s)", err, view.stdout)
				}
				if view.code != 0 || !observed.OK {
					t.Fatalf("period read failed: code=%d stdout=%s stderr=%s", view.code, view.stdout, view.stderr)
				}
				decision, found := observed.Result.DecisionPerRow[tc.key]["governance.exception_coverage"]
				if !found {
					t.Fatalf("missing row %s", tc.key)
				}
				if period, granted := decision.derived("exception_in_period"), decision.derived("exception_granted"); period != tc.period || granted != tc.granted {
					t.Fatalf("period = %q, granted = %q, want %q and %q", period, granted, tc.period, tc.granted)
				}
				if decision.Outcome != tc.outcome {
					t.Fatalf("coverage outcome = %q, want %q", decision.Outcome, tc.outcome)
				}
			})
		}
	})
}

// databaseOrderOfKeys asks the database the test is pointed at to order the keys
// the test wrote by hand. The Query under test declares ORDER BY, and which
// sequence a collation produces is a property of the host, so hardcoding one
// collation's answer made the check fail on hosts whose default differs (for
// example Windows' Japanese_Japan.932, or an ICU default). Ordering the same set
// here keeps the assertion about the Query's ordering without pinning the order
// to the collation of the machine that wrote the expectation (#2586).
func databaseOrderOfKeys(t *testing.T, db *sql.DB, keys []string) []string {
	t.Helper()
	rows, err := db.Query(
		"SELECT k FROM unnest(string_to_array($1, E',')) AS k ORDER BY k",
		strings.Join(keys, ","),
	)
	if err != nil {
		t.Fatalf("the database could not order the expected keys: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var ordered []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			t.Fatalf("scan ordered key: %v", err)
		}
		ordered = append(ordered, key)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read ordered keys: %v", err)
	}
	if len(ordered) != len(keys) {
		t.Fatalf("the database ordered %d keys, want %d", len(ordered), len(keys))
	}
	return ordered
}
