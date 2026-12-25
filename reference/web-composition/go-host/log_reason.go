package webcomposition

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"tei/internal/saveunit"
)

// LogReason describes err for a log without any stored or submitted value. A
// database puts row values into its message and detail, and the errors around it
// repeat them, so no message text is used: only failure codes, the SQLSTATE, the
// names of the database objects and, where there is nothing else, the Go type.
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
		case context.DeadlineExceeded, context.Canceled:
			add(err.Error())
			return
		}
		switch e := err.(type) {
		case *pgconn.PgError:
			part := "SQLSTATE " + e.Code
			for _, name := range []struct{ label, value string }{
				{"schema", e.SchemaName}, {"table", e.TableName}, {"column", e.ColumnName}, {"constraint", e.ConstraintName},
			} {
				if name.value != "" {
					part += " " + name.label + "=" + name.value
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
