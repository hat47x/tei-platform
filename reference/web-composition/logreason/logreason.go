// Package logreason is apart from the Host so that a target of one operation can
// use it without linking the Host's adapters.
package logreason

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
)

// Describe describes err for a log without any stored or submitted value. A
// database puts row values into its message and detail, and the errors around it
// repeat them, so no such text is used: only failure codes, the SQLSTATE,
// errors whose text is fixed (a refused or reset connection, a finished
// transaction) and, where there is nothing else, the Go type. The names of the
// database objects are left out too: a trigger can put a value there, by RAISE
// or by naming a temporary table after it.
//
// known, which may be nil, returns the fixed description of an error this
// package does not know, or "".
func Describe(err error, known func(error) string) string {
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
		case context.DeadlineExceeded, context.Canceled,
			sql.ErrTxDone, sql.ErrNoRows, sql.ErrConnDone, driver.ErrBadConn,
			io.EOF, io.ErrUnexpectedEOF, net.ErrClosed:
			add(err.Error())
			return
		}
		if known != nil {
			if named := known(err); named != "" {
				add(named)
				walk(errors.Unwrap(err))
				return
			}
		}
		switch e := err.(type) {
		case syscall.Errno:
			add(e.Error())
			return
		case interface{ SQLState() string }:
			add("SQLSTATE " + e.SQLState())
			return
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
