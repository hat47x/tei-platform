package main

// P0-2 (#6920): the DSL Shell, reference implementation.
//
// #6920 proposes a session server that reads a Workspace once, an interactive
// client, and `tei shell` in the same binary. This file implements the shell
// command itself as a *batch reference*: it reads lines that are ordinary
// `tei` command invocations (with or without the leading `tei`), fills the
// visible context defaults from the command catalogue, runs each line through
// this same binary, and writes the executed lines as a replayable shell script.
//
// What it deliberately does not do (documented as limitations):
//   - it does not keep a session cache; the read fingerprint invalidation of
//     #6920 B4 and the JSON-RPC session server are the next increment;
//   - it does not create a second interpreter: every line is a dispatched
//     command, and the shell adds no vocabulary of its own (B1);
//   - it does not reinterpret failures: the child's envelope and exit code are
//     the CLI's own, and the shell only aggregates them (B2/B3).

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"tei/internal/cliops"
)

// runShellCommand implements `tei shell`.
func runShellCommand(args []string, out io.Writer, errOut io.Writer) (int, error) {
	fs, script, history, workspace, application := shellFlagSet()
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(out, shellHelpText())
			return 0, nil
		}
		fmt.Fprintf(errOut, "shell: %v\n", err)
		return 2, nil
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(errOut, "shell does not accept positional arguments; use -script <file>\n")
		return 2, nil
	}
	context := shellContext{workspace: *workspace, application: *application}

	executed := make([]string, 0, 64)
	firstFailure := 0
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	source := "stdin"
	if *script != "" {
		file, err := os.Open(*script)
		if err != nil {
			fmt.Fprintf(errOut, "shell: open script: %v\n", err)
			return 2, nil
		}
		defer file.Close()
		scanner = bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		source = *script
	}
	// An interactive terminal gets a prompt; piped input and -script do not, so
	// a batch run has no shell-specific noise on stdout.
	interactive := *script == "" && isTerminalInput(os.Stdin)
	number := 0
	for {
		if interactive {
			fmt.Fprint(errOut, "tei> ")
		}
		if !scanner.Scan() {
			break
		}
		number++
		text := scanner.Text()
		// A UTF-8 BOM is common on Windows editors. It is not part of the first
		// command word, so strip it before tokenising rather than reporting an
		// unknown command that begins with an invisible byte.
		if number == 1 {
			text = strings.TrimPrefix(text, "\ufeff")
		}
		raw := strings.TrimSpace(text)
		if raw == "" {
			continue
		}
		args, err := shellSplit(raw)
		if err != nil {
			fmt.Fprintf(errOut, "%s:%d: %v\n", source, number, err)
			if firstFailure == 0 {
				firstFailure = 2
			}
			continue
		}
		if len(args) > 0 && args[0] == "tei" {
			args = args[1:]
		}
		if len(args) == 0 {
			continue
		}
		canonical, rest, err := shellResolveLine(args)
		if err != nil {
			fmt.Fprintf(errOut, "%s:%d: %v\n", source, number, err)
			if firstFailure == 0 {
				firstFailure = 2
			}
			continue
		}
		rest = context.fill(canonical, rest)
		replay := shellReplayLine(canonical, rest)
		executed = append(executed, replay)
		fmt.Fprintf(errOut, "tei> %s\n", replay)
		code, err := runShellChild(canonical, rest, out, errOut)
		if err != nil {
			fmt.Fprintf(errOut, "tei> %s: %v\n", replay, err)
		}
		if code != 0 {
			fmt.Fprintf(errOut, "tei> %s: exit %d\n", replay, code)
			if firstFailure == 0 {
				firstFailure = code
			}
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(errOut, "shell: %v\n", err)
		return 2, nil
	}
	if *history != "" {
		if err := writeShellHistory(*history, executed); err != nil {
			fmt.Fprintf(errOut, "shell: write history: %v\n", err)
			return 2, nil
		}
	}
	return firstFailure, nil
}

// isTerminalInput reports whether the shell is attached to a terminal, so the
// prompt is shown to a person and not to a pipeline.
func isTerminalInput(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// shellFlagSet isolates the shell's own flags from the shared FlagSet; the
// shell parses its arguments before a command exists, like the other early
// dispatch commands.
func shellFlagSet() (*flag.FlagSet, *string, *string, *string, *string) {
	fs := flag.NewFlagSet("shell", flag.ContinueOnError)
	script := fs.String("script", "", "read command lines from this file (default: standard input)")
	history := fs.String("history", "", "write the executed commands to this path as a replayable shell script")
	workspace := fs.String("workspace", "", "context default: append -workspace to commands that accept it")
	application := fs.String("application", "", "context default: append -application to commands that accept it")
	return fs, script, history, workspace, application
}

// shellResolveLine turns the words of one line into a canonical command and the
// arguments after it. Alias spellings (`plugin lock`) resolve through the same
// table argv uses.
func shellResolveLine(tokens []string) (string, []string, error) {
	if len(tokens) == 0 {
		return "", nil, errors.New("empty command")
	}
	catalog := commandSystemCatalog()
	for n := len(tokens); n >= 1; n-- {
		joined := strings.Join(tokens[:n], " ")
		if canonical, ok := cliops.ResolveCommandName(catalog, joined); ok {
			return canonical, tokens[n:], nil
		}
	}
	return "", nil, fmt.Errorf("unknown command %q; the shell runs only dispatched commands", strings.Join(tokens, " "))
}

// shellContext fills the visible defaults for a command that accepts them.
type shellContext struct {
	workspace   string
	application string
}

func (c shellContext) fill(canonical string, args []string) []string {
	entry, ok := cliops.LookupCommand(commandSystemCatalog(), canonical)
	if !ok {
		return args
	}
	accepted := map[string]bool{}
	for _, name := range entry.RequiredFlags {
		accepted[name] = true
	}
	for _, name := range entry.OptionalFlags {
		accepted[name] = true
	}
	filled := append([]string(nil), args...)
	for _, pair := range []struct{ flag, value string }{
		{"workspace", c.workspace},
		{"application", c.application},
	} {
		if pair.value == "" || !accepted[pair.flag] || shellHasFlag(filled, pair.flag) {
			continue
		}
		filled = append(filled, "-"+pair.flag, pair.value)
	}
	return filled
}

func shellHasFlag(args []string, name string) bool {
	for _, arg := range args {
		if arg == "-"+name || strings.HasPrefix(arg, "-"+name+"=") || arg == "--"+name || strings.HasPrefix(arg, "--"+name+"=") {
			return true
		}
	}
	return false
}

// shellReplayLine writes the command back in the form a normal shell can
// replay: `tei <canonical> <quoted args>`.
func shellReplayLine(canonical string, args []string) string {
	var out strings.Builder
	out.WriteString("tei ")
	out.WriteString(canonical)
	for _, arg := range args {
		out.WriteString(" ")
		out.WriteString(shellQuoteArg(arg))
	}
	return out.String()
}

// shellQuoteArg quotes one argument for a POSIX shell replay.
func shellQuoteArg(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t\n'\"\\$`;&|()<>*?[]{}!~#") {
		return arg
	}
	quoted := strings.ReplaceAll(arg, "'", `'\''`)
	return "'" + quoted + "'"
}

func writeShellHistory(path string, lines []string) error {
	var builder strings.Builder
	for _, line := range lines {
		builder.WriteString(line)
		builder.WriteString("\n")
	}
	return os.WriteFile(path, []byte(builder.String()), 0o600)
}

// runShellChild executes one canonical command in a child of this same binary,
// so the shell never reinterprets flags, envelopes or exit codes (B2).
func runShellChild(canonical string, args []string, out io.Writer, errOut io.Writer) (int, error) {
	binary, err := os.Executable()
	if err != nil {
		return 2, err
	}
	argv := append(strings.Fields(canonical), args...)
	cmd := exec.Command(binary, argv...)
	cmd.Stdout = out
	cmd.Stderr = errOut
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), nil
		}
		return 2, err
	}
	return 0, nil
}

// shellSplit tokenises one line without inventing syntax of its own: spaces
// separate words, single quotes keep everything literal, double quotes keep
// everything literal except an escaped quote, and a backslash escapes the next
// character outside single quotes. On Windows a backslash before a non-special
// character stays a path separator, so `C:\x` is one word.
func shellSplit(line string) ([]string, error) {
	var args []string
	var current strings.Builder
	hasToken := false
	inSingle, inDouble := false, false
	for index := 0; index < len(line); index++ {
		ch := line[index]
		switch {
		case ch == '\\' && !inSingle:
			if index+1 < len(line) {
				next := line[index+1]
				escapes := next == '"' || next == '\\' || next == '\'' || next == ' ' || next == '\t'
				if inDouble {
					escapes = next == '"' || next == '\\'
				}
				if escapes {
					current.WriteByte(next)
					hasToken = true
					index++
					continue
				}
			}
			current.WriteByte(ch)
			hasToken = true
		case ch == '\'' && !inDouble:
			inSingle = !inSingle
			hasToken = true
		case ch == '"' && !inSingle:
			inDouble = !inDouble
			hasToken = true
		case (ch == ' ' || ch == '\t') && !inSingle && !inDouble:
			if hasToken {
				args = append(args, current.String())
				current.Reset()
				hasToken = false
			}
		default:
			current.WriteByte(ch)
			hasToken = true
		}
	}
	if inSingle {
		return nil, errors.New("unterminated single quote")
	}
	if inDouble {
		return nil, errors.New("unterminated double quote")
	}
	if hasToken {
		args = append(args, current.String())
	}
	return args, nil
}

func shellHelpText() string {
	return "usage: tei shell [-script <file>] [-history <file>] [-workspace <dir>] [-application <id>]\n" +
		"\tread `tei` command lines (from -script or standard input) and run each through\n" +
		"\tthis binary. -workspace/-application fill those flags for commands whose\n" +
		"\tdeclaration accepts them, and the filled command is echoed and written to\n" +
		"\t-history as a replayable script. The shell adds no syntax of its own.\n"
}
