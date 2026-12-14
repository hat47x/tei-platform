package main

// The CLI side of cli(): the allowlist and the child process. The notebook
// package asks for a row set; it does not decide that a command is safe.
// Only the read-only, enveloped commands the CLI already advertises are
// admitted, their declared flags are the whole accepted flag set, and a
// command whose declaration names a write flag is refused because "read-only"
// in the catalogue means the canonical meaning is not changed, not that the
// process writes nothing.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// notebookCLIOutputLimit bounds the child's stdout. A notebook that pulls a
// whole model catalog must not be able to exhaust memory through a command
// that happened to print far more than its contract promises.
const notebookCLIOutputLimit = 16 << 20

// notebookCLIExitCode maps a child's non-zero exit into an error the cell can
// show without losing the code or the diagnostic.
type notebookCLIExitCode int

func (e notebookCLIExitCode) Error() string {
	return fmt.Sprintf("cli: command exited with code %d", int(e))
}

// notebookCLIRunner builds the read-only allowlist once per invocation.
func notebookCLIRunner() func(command string, args []string) ([]byte, error) {
	records := map[string]cliCommandRecord{}
	for _, record := range commandCatalog().Commands {
		if record.Effect != "read-only" || record.JSONContract != "enveloped" {
			continue
		}
		if len(record.WriteFlags) > 0 || len(record.Subcommands) > 0 {
			continue
		}
		records[record.Name] = record
	}
	return func(command string, args []string) ([]byte, error) {
		command = strings.TrimSpace(command)
		record, allowed := records[command]
		if !allowed {
			return nil, fmt.Errorf("cli(%q): not a read-only enveloped command this CLI advertises", command)
		}
		flags := map[string]bool{}
		for _, name := range record.RequiredFlags {
			flags[name] = true
		}
		for _, name := range record.OptionalFlags {
			flags[name] = true
		}
		expectValue := false
		for _, arg := range args {
			if !strings.HasPrefix(arg, "-") {
				if expectValue {
					expectValue = false
					continue
				}
				return nil, fmt.Errorf("cli(%q): %q is not a flag and does not follow one", command, arg)
			}
			name := strings.TrimLeft(arg, "-")
			if equals := strings.Index(name, "="); equals >= 0 {
				name = name[:equals]
				expectValue = false
			} else {
				expectValue = true
			}
			if !flags[name] {
				return nil, fmt.Errorf("cli(%q): flag -%s is not in the command's declared flag set", command, name)
			}
		}
		return runNotebookCLIChild(command, args)
	}
}

// runNotebookCLIChild runs the current binary with the command words. It uses
// a bounded buffer and a timeout so a bad command cannot hang an interactive
// session indefinitely.
func runNotebookCLIChild(command string, args []string) ([]byte, error) {
	binary, err := os.Executable()
	if err != nil {
		return nil, err
	}
	argv := append(strings.Fields(command), args...)
	context, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	child := exec.CommandContext(context, binary, argv...)
	stdout := &boundedBuffer{limit: notebookCLIOutputLimit}
	stderr := &boundedBuffer{limit: 1 << 20}
	child.Stdout = stdout
	child.Stderr = stderr
	if err := child.Run(); err != nil {
		if context.Err() != nil {
			return nil, fmt.Errorf("cli(%q): timed out after 60s", command)
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			message := strings.TrimSpace(stderr.String())
			if message == "" {
				return nil, notebookCLIExitCode(exit.ExitCode())
			}
			return nil, fmt.Errorf("cli(%q): exit %d: %s", command, exit.ExitCode(), message)
		}
		return nil, fmt.Errorf("cli(%q): %w", command, err)
	}
	if stdout.overflow {
		return nil, fmt.Errorf("cli(%q): output exceeded %d bytes", command, notebookCLIOutputLimit)
	}
	return []byte(stdout.String()), nil
}

// boundedBuffer collects output up to limit bytes and records an overflow
// instead of growing without bound.
type boundedBuffer struct {
	bytes.Buffer
	limit    int
	overflow bool
}

func (b *boundedBuffer) Write(data []byte) (int, error) {
	if b.Buffer.Len()+len(data) > b.limit {
		b.overflow = true
		return 0, io.ErrShortWrite
	}
	return b.Buffer.Write(data)
}
