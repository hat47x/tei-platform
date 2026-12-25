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

// LogReason describes err for a log without any stored or submitted value. A
// database puts row values into its message and detail, and the errors around it
// repeat them, so no such text is used: only failure codes, the SQLSTATE,
// errors whose text is fixed (a refused or reset connection, a finished
// transaction) and, where there is nothing else, the Go type. The names of the
// database objects are left out too: a trigger can raise with a value there, and
// a table or partition can be named after one.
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
			add("SQLSTATE " + e.Code)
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
