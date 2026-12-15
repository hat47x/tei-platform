package numberingsqlite

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tei/internal/numbering"
)

// TestNumberingHelperProcess is the child side of the multi-process test. It waits
// for the parent to close stdin (the barrier), reserves one number from the shared
// counter, and prints OK or REFUSED. It exits 0 either way, so the parent counts
// the outcomes rather than the exit codes.
func TestNumberingHelperProcess(t *testing.T) {
	if os.Getenv("TEI_NUMBERING_HELPER") != "1" {
		t.Skip("helper process only")
	}
	store, err := Open(os.Getenv("TEI_NUMBERING_DB"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, _ = io.Copy(io.Discard, os.Stdin)
	number, err := issueInBusinessTransaction(os.Getenv("TEI_NUMBERING_DB"), os.Getenv("TEI_NUMBERING_RULE"))
	if err != nil {
		fmt.Printf("REFUSED: %v\n", err)
		return
	}
	fmt.Printf("OK: %s\n", number)
}

// issueInBusinessTransaction is what a host does for gaps: not-allowed: it opens
// its own connection, issues inside its business transaction, and commits.
func issueInBusinessTransaction(database, rule string) (string, error) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(database)+"?_txlock=immediate&_pragma=busy_timeout(60000)")
	if err != nil {
		return "", err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	contract := numbering.Contract{Digits: 6, Reset: numbering.ResetNever, Gaps: numbering.GapsNotAllowed}
	number, err := contract.Issue(ctx, InTx(tx), rule, time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC))
	if err != nil {
		return "", err
	}
	return number, tx.Commit()
}

type raceResult struct {
	ok     int
	output []string
}

// raceProcesses starts one child per env set, releases them together by closing
// stdin, and counts the successes.
func raceProcesses(t *testing.T, database string, racers []map[string]string) raceResult {
	t.Helper()
	commands := make([]*exec.Cmd, 0, len(racers))
	outputs := make([]*bytes.Buffer, 0, len(racers))
	writers := make([]io.WriteCloser, 0, len(racers))
	for _, env := range racers {
		command := exec.Command(os.Args[0], "-test.run=^TestNumberingHelperProcess$")
		environment := append(os.Environ(), "TEI_NUMBERING_HELPER=1", "TEI_NUMBERING_DB="+database)
		for key, value := range env {
			environment = append(environment, key+"="+value)
		}
		command.Env = environment
		writer, err := command.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		buffer := &bytes.Buffer{}
		command.Stdout = buffer
		command.Stderr = buffer
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		commands = append(commands, command)
		outputs = append(outputs, buffer)
		writers = append(writers, writer)
	}
	for _, writer := range writers {
		_ = writer.Close()
	}
	result := raceResult{}
	for i, command := range commands {
		if err := command.Wait(); err != nil {
			t.Fatalf("child %d failed: %v\n%s", i, err, outputs[i].String())
		}
		text := outputs[i].String()
		result.output = append(result.output, text)
		if strings.Contains(text, "OK:") {
			result.ok++
		}
	}
	return result
}

// TestTwoProcessesNeverIssueTheSameNumber checks the invariant that matters: two
// business transactions in two processes both succeed, the second after waiting,
// with different numbers and a counter equal to the number of issuances.
func TestTwoProcessesNeverIssueTheSameNumber(t *testing.T) {
	database := filepath.Join(t.TempDir(), "counter.db")
	// The host prepares the counter table before any business transaction.
	prepared, err := Open(database)
	if err != nil {
		t.Fatal(err)
	}
	if err := prepared.Close(); err != nil {
		t.Fatal(err)
	}
	result := raceProcesses(t, database, []map[string]string{
		{"TEI_NUMBERING_RULE": "order"},
		{"TEI_NUMBERING_RULE": "order"},
	})
	issued := map[string]bool{}
	for _, output := range result.output {
		for _, line := range strings.Split(output, "\n") {
			if !strings.HasPrefix(line, "OK: ") {
				continue
			}
			number := strings.TrimSpace(strings.TrimPrefix(line, "OK: "))
			if issued[number] {
				t.Fatalf("number %s was issued twice:\n%s", number, strings.Join(result.output, "\n"))
			}
			issued[number] = true
		}
	}
	if len(issued) != 2 || result.ok != 2 {
		t.Fatalf("issued=%v ok=%d:\n%s", issued, result.ok, strings.Join(result.output, "\n"))
	}
	store, err := Open(database)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	state, version, err := store.Load(context.Background(), "order")
	if err != nil {
		t.Fatal(err)
	}
	// The counter equals the number of successes, and the version moved once per
	// successful write. A lost update would leave the counter below the issuances.
	if state.Current != result.ok || version != result.ok {
		t.Fatalf("state=%+v version=%d ok=%d", state, version, result.ok)
	}
}

// TestTwoProcessesIssueDistinctNumbers checks that the two processes end up with the
// numbers 1 and 2 when they run one after the other, so a refusal does not lose an
// issuance in the counter.
func TestTwoProcessesIssueDistinctNumbers(t *testing.T) {
	database := filepath.Join(t.TempDir(), "counter.db")
	store, err := Open(database)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	first, err := issueInBusinessTransaction(database, "order")
	if err != nil {
		t.Fatal(err)
	}

	result := raceProcesses(t, database, []map[string]string{{"TEI_NUMBERING_RULE": "order"}})
	if result.ok != 1 {
		t.Fatalf("successful issuance=%d:\n%s", result.ok, strings.Join(result.output, "\n"))
	}
	if first != "000001" {
		t.Fatalf("first=%q", first)
	}
	if !strings.Contains(result.output[0], "000002") {
		t.Fatalf("the second process did not take the next number:\n%s", result.output[0])
	}
}
