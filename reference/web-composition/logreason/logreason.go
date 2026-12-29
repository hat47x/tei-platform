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

// knownStates are the SQLSTATEs a log shows. RAISE takes any five characters as
// the code, so one that is not listed may be a value and is not shown.
const knownStates = " " +
	"08000 08001 08003 08004 08006 08P01 0A000 21000 " +
	"22000 22001 22003 22007 22008 22012 22021 22023 22P02 22P05 " +
	"23000 23001 23502 23503 23505 23514 23P01 " +
	"25001 25006 25P02 25P03 25P04 28000 28P01 3D000 3F000 " +
	"40001 40002 40003 40P01 " +
	"428C9 42501 42601 42703 42704 42804 42846 42883 42P01 42P10 44000 " +
	"53000 53100 53200 53300 53400 54000 54001 55000 55006 55P03 " +
	"57014 57P01 57P02 57P03 57P04 57P05 58000 58030 " +
	"P0001 P0002 P0003 P0004 XX000 XX001 XX002 "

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
			if code := e.SQLState(); strings.Contains(knownStates, " "+code+" ") {
				add("SQLSTATE " + code)
			} else {
				add("SQLSTATE not listed")
			}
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
