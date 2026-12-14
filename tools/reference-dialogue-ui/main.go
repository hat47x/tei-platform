// Command reference-dialogue-ui is a reference NATURAL-LANGUAGE entry point for
// TEI operations. It is not a product UI and not a second meaning: it reads the
// same derivation the CLI exposes (`operation-dialogue-index`,
// `operation-dialogue-session`) and drives a conversation from a typed line.
//
// # What it proves
//
// The derivation is enough to build a conversational entry point. This program
// contains no knowledge of any Data, slot, prompt or outcome: it asks the
// derivation what can be said, matches a typed phrase against the index it
// reads, and lets the session ask for the values one at a time.
//
// # What it does not do
//
// It does not understand language. Matching is exact against the phrases the
// derivation publishes; a paraphrase is refused with the phrases that would
// work rather than guessed. It does not execute an operation: when every slot is
// answered it prints the inputs the existing command route accepts, and stops.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

func main() {
	workspacePath := flag.String("workspace", "", "TEI workspace directory")
	applicationID := flag.String("application", "", "application canonical ID")
	channelName := flag.String("channel", "natural-language", "channel: natural-language or voice")
	utterance := flag.String("say", "", "the phrase to match against the derivation; omit to list what can be said")
	answers := flag.String("answer", "", "slot answers as name=value,name=value")
	// -report names the outcome the existing route answered with, after a
	// complete conversation. It prints the words the contract declared for
	// that result; it does not run the operation or judge the outcome.
	reportName := flag.String("report", "", "after the run, the outcome the existing route answered with")
	jsonOut := flag.Bool("json", false, "print the JSON state instead of text")
	flag.Parse()

	if *workspacePath == "" || *applicationID == "" {
		fail("both -workspace and -application are required")
	}
	loaded, err := workspace.Load(*workspacePath)
	if err != nil {
		fail(err.Error())
	}
	app := core.MustCanonicalID(*applicationID)

	index, err := operations.BuildDialogueIndex(loaded.World, app, *channelName)
	if err != nil {
		fail(err.Error())
	}

	// With no -say, list what the channel can say. This is the entry point a
	// person (or a speech client) reads before saying anything.
	if *utterance == "" {
		if *jsonOut {
			printJSON(index)
			return
		}
		printIndex(index)
		return
	}

	// Match the typed phrase against the phrases the derivation publishes.
	match, err := matchUtterance(index, *utterance)
	if err != nil {
		fail(err.Error())
	}

	// Start a session for the matched operation and answer what was given.
	session, err := operations.StartDialogueSession(loaded.World, app, core.CanonicalID(match.Operation), *channelName)
	if err != nil {
		fail(err.Error())
	}
	pairs, err := parseAnswers(*answers)
	if err != nil {
		fail(err.Error())
	}
	for _, pair := range pairs {
		binding, err := session.Answer(pair[0], pair[1])
		if err != nil {
			fail(err.Error())
		}
		if !binding.Accepted {
			fail(fmt.Sprintf("the slot %s refused the value: %s", binding.Slot, binding.Reason))
		}
	}
	if *jsonOut {
		printJSON(session)
		return
	}
	printSession(loaded, app, session)
	// After a COMPLETE conversation, print the words the contract declared for
	// the outcome the existing route answered with. Reporting before the
	// conversation is complete would read as if the run had happened; the
	// reference UI does not run the operation, so it refuses to speak the
	// words until every slot is answered.
	if *reportName != "" {
		if !session.Complete() {
			fail(fmt.Sprintf("the conversation is not complete; %s is still to answer", strings.Join(session.Remaining, ", ")))
		}
		report, err := session.Report(*reportName)
		if err != nil {
			fail(err.Error())
		}
		fmt.Printf("  報告: %s\n", report.Message)
	}
}

// matchUtterance finds the one entry the phrase names. An exact match is the
// only accepted answer: a phrase that matches nothing, or matches two
// operations, is refused with what would have worked. Guessing a near match is
// exactly the failure a conversational UI must not make.
func matchUtterance(index operations.DialogueIndex, phrase string) (operations.DialogueIndexEntry, error) {
	wanted := strings.TrimSpace(phrase)
	var exact []operations.DialogueIndexEntry
	for _, entry := range index.Entries {
		if entry.PhraseDerived && entry.Phrase == wanted {
			exact = append(exact, entry)
		}
	}
	switch len(exact) {
	case 1:
		return exact[0], nil
	case 0:
		// Name the phrases that exist, so a caller learns the vocabulary rather
		// than being told only that it was wrong.
		available := make([]string, 0, len(index.Entries))
		for _, entry := range index.Entries {
			if entry.PhraseDerived {
				available = append(available, entry.Phrase)
			}
		}
		sort.Strings(available)
		return operations.DialogueIndexEntry{}, fmt.Errorf(
			"no operation answers to %q; this channel can say:\n  %s",
			wanted, strings.Join(available, "\n  "))
	default:
		ids := make([]string, 0, len(exact))
		for _, entry := range exact {
			ids = append(ids, entry.Operation)
		}
		sort.Strings(ids)
		return operations.DialogueIndexEntry{}, fmt.Errorf(
			"%q names more than one operation (%s); say the operation ID instead",
			wanted, strings.Join(ids, ", "))
	}
}

// parseAnswers reads name=value pairs. A pair without "=" is an argument error,
// not a slot with an empty value.
//
// The value is never trimmed: the caller may mean whitespace to be part of the
// value (a text field whose leading and trailing spaces matter), and deciding
// that belongs to the slot's binding, not to the argument adapter. Only the
// NAME is trimmed, because a name with spaces names no slot. The whole string
// is only tested for emptiness; it is split as the caller wrote it.
func parseAnswers(raw string) ([][2]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var out [][2]string
	seen := map[string]bool{}
	for _, pair := range strings.Split(raw, ",") {
		name, value, ok := strings.Cut(pair, "=")
		if !ok || strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("-answer must be name=value pairs")
		}
		name = strings.TrimSpace(name)
		if seen[name] {
			return nil, fmt.Errorf("-answer %s is given more than once", name)
		}
		seen[name] = true
		out = append(out, [2]string{name, value})
	}
	return out, nil
}

func printIndex(index operations.DialogueIndex) {
	fmt.Printf("%s / %s\n", index.Application, index.Channel)
	fmt.Printf("  effect: %s\n", index.Effect)
	if len(index.Entries) > 0 {
		fmt.Printf("  言えること:\n")
		for _, entry := range index.Entries {
			if entry.PhraseDerived {
				fmt.Printf("    %s\n", entry.Phrase)
			}
		}
	}
	if len(index.AmbiguousTargets) > 0 {
		fmt.Printf("  曖昧な対象:\n")
		for _, ambiguity := range index.AmbiguousTargets {
			fmt.Printf("    %s <- %s\n", ambiguity.Target, strings.Join(ambiguity.Kinds, ", "))
		}
	}
	if len(index.Unsupported) > 0 {
		fmt.Printf("  言えないこと: %d件（理由は -json で読む）\n", len(index.Unsupported))
	}
}

func printSession(loaded workspace.Result, app core.CanonicalID, session operations.DialogueSession) {
	fmt.Printf("→ %s\n", session.Operation)
	if len(session.Filled) > 0 {
		names := make([]string, 0, len(session.Filled))
		for name := range session.Filled {
			names = append(names, name)
		}
		sort.Strings(names)
		fmt.Printf("  答えた:\n")
		for _, name := range names {
			fmt.Printf("    %s = %s\n", name, session.Filled[name])
		}
	}
	if session.Next != nil {
		fmt.Printf("  次のターン: %s\n", session.Next.Prompt)
	}
	if session.Complete() {
		// An operation with no slots (a list) is complete as soon as it starts.
		// Say so rather than printing an empty input table and a bare `tei view`,
		// which reads like a command with no arguments.
		if len(session.Inputs) == 0 {
			fmt.Printf("  入力は要らない（スロットが無い）\n")
			// A slotless READ still has to be run somehow: the derivation names
			// the declared patterns that read the target Data, so a caller
			// pastes one instead of hunting through the application files.
			printReadCommands(loaded, app, session)
			return
		}
		fmt.Printf("  実行に渡す入力:\n")
		names := make([]string, 0, len(session.Inputs))
		for name := range session.Inputs {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fmt.Printf("    %s = %s\n", name, session.Inputs[name])
		}
		// A name that differs from the slot it collected is carried by the
		// channel's mapping. Say the pair, so the caller can see why the input
		// name differs from the question the conversation asked. Sorted by
		// slot so two runs print the same lines.
		pairs := make([]string, 0, len(session.ParameterNames))
		for slot, parameter := range session.ParameterNames {
			pairs = append(pairs, fmt.Sprintf("    （%s はスロット %s の値）", parameter, slot))
		}
		sort.Strings(pairs)
		for _, pair := range pairs {
			fmt.Println(pair)
		}
		if line := session.CommandLine(); line != "" {
			fmt.Printf("  cli: tei view %s\n", line)
		}
	}
}

// printReadCommands surfaces the declared reading patterns for a completed
// read whose conversation carries no inputs. The commands come from the
// channel derivation (ChannelProjection.viewPatterns), which the session does
// not carry — so the entry point derives the channel for the operation the
// session was started for and reads the same commands the CLI projection
// publishes. A read with no declared pattern says so instead of inventing one.
func printReadCommands(loaded workspace.Result, app core.CanonicalID, session operations.DialogueSession) {
	channel, err := operations.BuildDialogueChannel(loaded.World, app, core.CanonicalID(session.Operation))
	if err != nil {
		fail(err.Error())
	}
	var cli *operations.ChannelProjection
	for i := range channel.Projections {
		if channel.Projections[i].Channel == "cli" {
			cli = &channel.Projections[i]
			break
		}
	}
	if cli == nil || len(cli.ViewPatterns) == 0 {
		fmt.Printf("  読み取りの宣言patternが無いので、読み方この導出の外で選ぶ\n")
		return
	}
	fmt.Printf("  読み取り:\n")
	for _, pattern := range cli.ViewPatterns {
		fmt.Printf("    cli: tei view -pattern %s -format json\n", pattern)
	}
}

func printJSON(value any) {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fail(err.Error())
	}
	os.Stdout.Write(append(encoded, byte(10)))
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}
