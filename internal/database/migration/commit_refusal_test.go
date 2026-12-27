package migration

import (
	"errors"
	"fmt"
	"testing"
)

type stateError string

func (e stateError) Error() string    { return "SQLSTATE " + string(e) }
func (e stateError) SQLState() string { return string(e) }

func TestCommitRefusalIsReadFromSQLState(t *testing.T) {
	for state, want := range map[string]bool{
		"23505": true, "23503": true, "40001": true, "40P01": true, "P0001": true,
		"40003": false, // the completion is unknown
		"57P01": false, // the server closed the connection
		"08006": false, "XX000": false, "": false,
	} {
		if got := refusedAtCommit(fmt.Errorf("commit: %w", stateError(state))); got != want {
			t.Errorf("SQLSTATE %q: refused=%v, want %v", state, got, want)
		}
	}
	if refusedAtCommit(errors.New("connection reset")) {
		t.Error("an error without a SQLSTATE was read as a rollback")
	}
}
