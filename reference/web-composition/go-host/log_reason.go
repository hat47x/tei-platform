package webcomposition

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"syscall"

	"github.com/jackc/pgx/v5/pgconn"

	"tei/internal/saveunit"
)

// ErrTargetPermissionUnavailable is what a Command authorizer wraps when it
// could not determine the permission, as opposed to a denial.
var ErrTargetPermissionUnavailable = errors.New("the target permission could not be determined")

// constraintChecks pairs an SQLSTATE with the PostgreSQL source file that reports
// that violation. A trigger's RAISE can claim the same SQLSTATE and put any value
// into the constraint, table, column and schema fields, but its file is
// pl_exec.c. An unlisted pair, such as one of a later version, loses its names.
var constraintChecks = map[[2]string]bool{
	{"23505", "nbtinsert.c"}:      true,
	{"23502", "execMain.c"}:       true,
	{"23514", "execMain.c"}:       true,
	{"23514", "execExprInterp.c"}: true, // a domain
	{"23P01", "execIndexing.c"}:   true,
	{"23503", "ri_triggers.c"}:    true,
	{"23001", "ri_triggers.c"}:    true, // ON UPDATE/DELETE RESTRICT from PostgreSQL 18
}

// LogReason describes err for a log without any stored or submitted value. A
// database puts row values into its message and detail, and the errors around it
// repeat them, so no such text is used: only failure codes, the SQLSTATE, the
// names of the objects of a constraint PostgreSQL itself checked, errors whose
// text is fixed (a refused or reset connection, a finished transaction) and,
// where there is nothing else, the Go type.
func LogReason(err error) string {
	var parts []string
	add := func(part string) {
		if len(parts) == 0 || parts[len(parts)-1] != part {
			parts = append(parts, part)
		}
	}
	var walk func(error)
	walk = func(err error) {
		if err == nil {
			return
		}
		switch err {
		case context.DeadlineExceeded, context.Canceled, ErrTargetPermissionUnavailable,
			sql.ErrTxDone, sql.ErrNoRows, sql.ErrConnDone, driver.ErrBadConn,
			io.EOF, io.ErrUnexpectedEOF, net.ErrClosed:
			add(err.Error())
			return
		}
		switch e := err.(type) {
		case syscall.Errno:
			add(e.Error())
			return
		case *pgconn.PgError:
			part := "SQLSTATE " + e.Code
			if constraintChecks[[2]string{e.Code, e.File}] {
				for _, name := range []struct{ label, value string }{
					{"schema", e.SchemaName}, {"table", e.TableName}, {"column", e.ColumnName}, {"constraint", e.ConstraintName},
				} {
					if name.value != "" {
						part += " " + name.label + "=" + name.value
					}
				}
			}
			add(part)
			return
		case *saveunit.SaveError:
			add(e.Code)
		case interface{ FailureCode() string }:
			add(e.FailureCode())
		default:
			if errors.Unwrap(err) == nil {
				if _, joined := err.(interface{ Unwrap() []error }); !joined {
					add(fmt.Sprintf("%T", err))
				}
			}
		}
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			for _, each := range joined.Unwrap() {
				walk(each)
			}
			return
		}
		walk(errors.Unwrap(err))
	}
	walk(err)
	return strings.Join(parts, ": ")
}
