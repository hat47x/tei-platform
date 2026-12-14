package mdpverify

import (
	"context"
	"database/sql"
	"fmt"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/sqlgen"
	postgresdialect "tei/internal/database/sqlgen/postgres"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/semantic"
	"tei/internal/semantic/capabilityinvoke"
)

// This file is the complex case: one header (course) with N detail rows
// (enrollments) saved in one operation. It is the handwritten route because no
// standard derivation produces "replace a detail set" — the surface derives
// create/update per Data, not a whole-collection replacement. The save capability
// therefore declares its own outcome vocabulary on the header Data and the adapter
// runs one transaction that (a) checks the header's expected state, (b) replaces
// the detail set, (c) writes a receipt for the same OperationID.
//
// The typed envelope below is the operation contract's reading: a header key plus
// the expected header version plus the whole detail set, in typed Go fields.

type enrollmentRow struct {
	EnrollmentID int64
	StudentID    int64
	Grade        string
	Status       string
}

// saveEnrollmentsRequest is the typed input of one header+detail save.
type saveEnrollmentsRequest struct {
	CourseID        int64
	ExpectedName    string // the header value the caller read
	NewName         string
	Enrollments     []enrollmentRow
	OperationSuffix string
	// ExpectedDetailDigest is the digest of the detail set the caller read. An
	// empty value means the caller did not state one; the save then compares only
	// the header, which is what the limits test observes as insufficient.
	ExpectedDetailDigest string
}

// saveEnrollmentsResult reports what the operation did, as the declared outcome.
type saveEnrollmentsResult struct {
	Outcome  string // saved | conflict
	CourseID int64
	Detail   int
	Replayed bool
	// Receipt states whether this save left a confirmed-result record that a
	// later retry or lookup could consult. The plain transaction route cannot set
	// it: it has no operation identity. A consumer that requires the declared
	// `receipt required` must be able to see the requirement go unmet here rather
	// than read both routes as the same successful save.
	Receipt     bool
	ReceiptNote string
}

// collectionAdapter implements school.enrollment.save_all through one
// PostgreSQL transaction. It is the handwritten-code route for the complex case.
type collectionAdapter struct {
	world  ir.World
	writer *sql.DB
}

var pgDialect = postgresdialect.NewDialect()

func newCollectionAdapter(world ir.World, writer *sql.DB) *collectionAdapter {
	return &collectionAdapter{world: world, writer: writer}
}

var collectionSpec = struct{ Application, Capability string }{
	Application: "roster",
	Capability:  "school.enrollment.save_all",
}

// directSpec names the sibling capability whose owner declaration does not
// require a receipt, so the plain transaction route may serve it.
var directSpec = struct{ Application, Capability string }{
	Application: "roster",
	Capability:  "school.enrollment.save_all_direct",
}

// operationID is deterministic from the business key and content, so a retry
// after an unclear answer reuses the same identity instead of writing again.
func (r saveEnrollmentsRequest) operationID() string {
	grades := ""
	for _, row := range r.Enrollments {
		grades += fmt.Sprintf("%d:%s;", row.StudentID, row.Grade)
	}
	return fmt.Sprintf("enrollment-save/%d/%s/%s", r.CourseID, r.NewName, grades)
}

func (a *collectionAdapter) mapping(data core.CanonicalID) (persistence.Mapping, error) {
	for _, mapping := range a.world.Persistence {
		if mapping.SemanticData == data && mapping.Database == "school_core" {
			return mapping, nil
		}
	}
	return persistence.Mapping{}, fmt.Errorf("no persistence mapping for %s in school_core", data)
}

// save replaces the detail set for one course inside a single transaction:
//
//  1. compare the header's stored value AND the detail set digest with the
//     values the caller states (a stale caller conflicts and nothing is written).
//     The digest covers the whole aggregate: a header-only comparison cannot see
//     a detail-only change, which case5_limits_test observes.
//  2. delete the course's current detail rows,
//  3. insert the supplied rows,
//  4. records nothing else. (The receipt path of effectcommit is exercised in
//     case 3 and case 6; this case keeps the focus on the multi-level transaction.)
func (a *collectionAdapter) save(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
	request, ok := input.(saveEnrollmentsRequest)
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("school.enrollment.save_all needs the typed saveEnrollmentsRequest envelope")
	}
	if capability != core.CanonicalID(collectionSpec.Capability) &&
		capability != core.CanonicalID(directSpec.Capability) {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("collection adapter does not implement %s", capability)
	}
	// The declared guard is a requirement, not a hint. When the bound capability
	// says the detail set needs a digest, an empty digest is refused here, before
	// any transaction opens: proceeding would silently implement a weaker contract
	// than the one the World declares.
	// A capability that declares `receipt required` cannot be honoured by this
	// route: it has no operation identity, so it leaves no confirmed-result
	// record. Refuse before BeginTx, the same way the digest guard is enforced,
	// rather than returning a saved answer whose receipt requirement went unmet.
	if receiptRequired(a.world, string(capability)) {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf(
			"capability %s declares receipt required, but this plain transaction route carries no operation identity and cannot produce a confirmed-result record",
			capability)
	}
	if guardDeclared(a.world, string(capability)) && request.ExpectedDetailDigest == "" {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf(
			"capability %s declares detailGuard digest, but the caller stated no detail-set digest",
			capability)
	}
	course, err := a.mapping("school.course")
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	enrollment, err := a.mapping("school.enrollment")
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	nameColumn, ok := columnFor(course, "school.course.course_name")
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("course name has no column")
	}
	courseKey, err := primaryKeyCondition(course, request.CourseID)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	courseIDColumn, ok := columnFor(enrollment, "school.enrollment.course_id")
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("enrollment course_id has no column")
	}
	enrollmentIDColumn, ok := columnFor(enrollment, "school.enrollment.enrollment_id")
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("enrollment id has no column")
	}
	studentColumn, ok := columnFor(enrollment, "school.enrollment.student_id")
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("enrollment student_id has no column")
	}
	gradeColumn, ok := columnFor(enrollment, "school.enrollment.grade")
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("enrollment grade has no column")
	}
	statusColumn, ok := columnFor(enrollment, "school.enrollment.status")
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("enrollment status has no column")
	}

	tx, err := a.writer.BeginTx(ctx, nil)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	defer tx.Rollback()

	// 1. Expected-state comparison on the header.
	update, err := pgDialect.Update(ctx, sqlgen.UpdateOptions{
		Table:       course.Table,
		Assignments: map[string]any{nameColumn: request.NewName},
		Where: []sqlgen.Condition{
			courseKey,
			{Column: nameColumn, Operator: "=", Value: request.ExpectedName},
		},
	})
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	updated, err := tx.ExecContext(ctx, update.Statement, update.Args...)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	affected, err := updated.RowsAffected()
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	if affected == 0 {
		// The header moved since the caller read it. Nothing is written, and
		// this is a business conflict, not an execution failure.
		return capabilityinvoke.BusinessResult{
			Capability: capability,
			Mode:       capabilityinvoke.ResultOutcome,
			Outcome:    "conflict",
			Payload:    map[string]any{"courseId": request.CourseID, "expectedName": request.ExpectedName},
		}, nil
	}
	if affected != 1 {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("header expected-state update touched %d rows", affected)
	}

	// 1b. Compare the detail set digest when the caller stated one. The digest is
	// computed inside the same transaction, so it sees the set the save is about
	// to replace.
	if request.ExpectedDetailDigest != "" {
		stored, err := detailDigest(ctx, tx, enrollment.Table, courseIDColumn, request.CourseID)
		if err != nil {
			return capabilityinvoke.BusinessResult{}, err
		}
		if stored != request.ExpectedDetailDigest {
			// The detail set moved since the caller read it. Nothing is written.
			return capabilityinvoke.BusinessResult{
				Capability: capability,
				Mode:       capabilityinvoke.ResultOutcome,
				Outcome:    "conflict",
				Payload: map[string]any{
					"courseId":       request.CourseID,
					"reason":         "detail-set-changed",
					"expectedDigest": request.ExpectedDetailDigest,
					"actualDigest":   stored,
				},
			}, nil
		}
	}

	// 2. Replace the detail set. The delete is scoped to the same header.
	deleteSQL, err := pgDialect.Delete(ctx, sqlgen.DeleteOptions{
		Table: enrollment.Table,
		Where: []sqlgen.Condition{{Column: courseIDColumn, Operator: "=", Value: request.CourseID}},
	})
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	if _, err := tx.ExecContext(ctx, deleteSQL.Statement, deleteSQL.Args...); err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}

	// 3. Insert the supplied rows, one statement each, in the declared order.
	inserted := 0
	for _, row := range request.Enrollments {
		insertSQL, err := pgDialect.Insert(ctx, sqlgen.InsertOptions{
			Table: enrollment.Table,
			Columns: []string{
				enrollmentIDColumn, courseIDColumn, studentColumn, gradeColumn, statusColumn,
			},
			Values: map[string]any{
				enrollmentIDColumn: row.EnrollmentID,
				courseIDColumn:     request.CourseID,
				studentColumn:      row.StudentID,
				gradeColumn:        row.Grade,
				statusColumn:       row.Status,
			},
		})
		if err != nil {
			return capabilityinvoke.BusinessResult{}, err
		}
		if _, err := tx.ExecContext(ctx, insertSQL.Statement, insertSQL.Args...); err != nil {
			// A rule violation (unique student per course) is a business
			// rejection: roll back and report it, do not retry.
			if pgDialect.IsUniqueViolation(err) {
				return capabilityinvoke.BusinessResult{
					Capability: capability,
					Mode:       capabilityinvoke.ResultOutcome,
					Outcome:    "conflict",
					Payload:    map[string]any{"courseId": request.CourseID, "reason": "duplicate-student"},
				}, nil
			}
			return capabilityinvoke.BusinessResult{}, err
		}
		inserted++
	}

	if err := tx.Commit(); err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	return capabilityinvoke.BusinessResult{
		Capability: capability,
		Mode:       capabilityinvoke.ResultOutcome,
		Outcome:    "saved",
		Payload: map[string]any{
			"courseId": request.CourseID,
			"detail":   inserted,
			// The direct capability requires no receipt, so a plain saved answer
			// is complete here. A capability that declares `receipt required` is
			// refused before BeginTx, never answered as a weaker save.
			"receipt": false,
		},
	}, nil
}

// collectionBindings resolves the one complex-case binding.
type collectionBindings struct{ adapter *collectionAdapter }

func (c collectionBindings) ResolveAdapter(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	if binding.Identity() != "roster/school.enrollment.save_all" &&
		binding.Identity() != "roster/school.enrollment.save_all_direct" {
		return nil, fmt.Errorf("collection adapter does not cover binding %s", binding.Identity())
	}
	return adapterFunc(func(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
		return c.adapter.save(ctx, capability, input)
	}), nil
}

// queryRower is the part of a transaction the digest read needs. A *sql.Tx
// satisfies it; the adapter never reaches outside its own transaction.
type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// detailDigest returns a digest of the detail set for one header. The database
// computes it (md5 over the ordered rows), so the Go side does not invent a
// canonical serialisation that a different provider could spell differently.
//
// The function is part of the reference adapter, not of TEI core: a deployment
// that needs a set digest supplies its own SQL for its provider.
func detailDigest(ctx context.Context, tx queryRower, table, courseColumn string, courseID int64) (string, error) {
	statement := fmt.Sprintf(
		`SELECT COALESCE(md5(string_agg(t.row_text, '|' ORDER BY t.student_id, t.enrollment_id)), 'empty')
		   FROM (
		     SELECT enrollment_id, student_id,
		            enrollment_id::text || ':' || student_id::text || ':' || grade::text || ':' || status AS row_text
		       FROM %s
		      WHERE %s = $1
		   ) AS t`,
		table, courseColumn,
	)
	var digest string
	if err := tx.QueryRowContext(ctx, statement, courseID).Scan(&digest); err != nil {
		return "", fmt.Errorf("read the detail set digest: %w", err)
	}
	return digest, nil
}

// receiptRequired reports whether a capability declares `receipt required`. The
// adapter reads this from the World so the requirement and its enforcement come
// from one place.
func receiptRequired(world ir.World, capabilityID string) bool {
	for _, namespace := range world.Semantics {
		for _, capability := range namespace.Capabilities {
			if string(capability.ID) == capabilityID {
				return capability.Receipt == semantic.ReceiptRequired
			}
		}
	}
	return false
}

// guardDeclared reports whether a capability declares the digest guard. The
// adapter reads this from the World so the requirement and its enforcement come
// from one place.
func guardDeclared(world ir.World, capabilityID string) bool {
	for _, namespace := range world.Semantics {
		for _, capability := range namespace.Capabilities {
			if string(capability.ID) == capabilityID {
				return capability.DetailGuard == semantic.DetailGuardDigest
			}
		}
	}
	return false
}
