package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// runOperationDialogueSessionCommand walks one conversation with one operation:
// it starts a session, answers the slots it is given in order, and prints the
// state after each answer. When every slot is answered it prints the inputs the
// existing command route accepts.
//
// It never runs the operation. The command exists so a voice or natural-language
// entry point can be exercised against the real derivation without inventing its
// own copy of the slot rules.
func runOperationDialogueSessionCommand(workspacePath, applicationID, operationID, channelName string, answers []string, format, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("operation-dialogue-session requires -workspace")
	}
	if applicationID == "" {
		return fmt.Errorf("operation-dialogue-session requires -application")
	}
	if operationID == "" {
		return fmt.Errorf("operation-dialogue-session requires -operation")
	}
	if channelName == "" {
		return fmt.Errorf("operation-dialogue-session requires -dialogue-channel")
	}
	switch format {
	case "", "json", "text":
	default:
		return fmt.Errorf("operation-dialogue-session -dialogue-format supports json or text, not %q", format)
	}
	pairs, err := parseDialogueAnswers(answers)
	if err != nil {
		return err
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return err
	}
	session, err := operations.StartDialogueSession(
		loaded.World,
		core.MustCanonicalID(applicationID),
		core.MustCanonicalID(operationID),
		channelName,
	)
	if err != nil {
		return err
	}
	for _, pair := range pairs {
		binding, err := session.Answer(pair[0], pair[1])
		if err != nil {
			return err
		}
		if !binding.Accepted {
			return fmt.Errorf("the slot %s refused the value: %s", binding.Slot, binding.Reason)
		}
	}
	if outPath != "" {
		encoded, err := json.MarshalIndent(session, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
	}
	if format == "text" {
		_, err := os.Stdout.WriteString(renderDialogueSessionText(session))
		return err
	}
	writeJSON(session)
	return nil
}

// parseDialogueAnswers reads repeated name=value answers, in the order given.
// The order matters: a session asks one slot at a time, and an answer is applied
// to the slot it names rather than to a position.
func parseDialogueAnswers(raw []string) ([][2]string, error) {
	out := make([][2]string, 0, len(raw))
	seen := map[string]bool{}
	for _, pair := range raw {
		name, value, ok := strings.Cut(pair, "=")
		if !ok || strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("-dialogue-answer must be name=value")
		}
		name = strings.TrimSpace(name)
		if seen[name] {
			return nil, fmt.Errorf("-dialogue-answer %s is given more than once", name)
		}
		seen[name] = true
		out = append(out, [2]string{name, value})
	}
	return out, nil
}

// renderDialogueSessionText draws the conversation state as lines a person can
// read while building an entry point.
func renderDialogueSessionText(session operations.DialogueSession) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s / %s\n", session.Operation, session.Channel)
	fmt.Fprintf(&out, "  effect: %s\n", session.Effect)
	if len(session.ReadPreconditions) > 0 {
		fmt.Fprintf(&out, "  読み取り前提（表示行から供給）:\n")
		for _, precondition := range session.ReadPreconditions {
			extra := ""
			if len(precondition.Fields) > 0 {
				names := make([]string, 0, len(precondition.Fields))
				for _, name := range precondition.Fields {
					names = append(names, string(name))
				}
				extra = " / " + strings.Join(names, ", ")
			}
			if precondition.Attribute != "" {
				extra += " / " + string(precondition.Attribute)
			}
			fmt.Fprintf(&out, "    - %s [%s]%s\n", precondition.Name, precondition.Role, extra)
		}
	}
	if len(session.Filled) > 0 {
		fmt.Fprintf(&out, "  答えた:\n")
		for _, name := range sortedKeys(session.Filled) {
			fmt.Fprintf(&out, "    - %s = %s\n", name, session.Filled[name])
		}
	}
	if len(session.Remaining) > 0 {
		fmt.Fprintf(&out, "  残り: %s\n", strings.Join(session.Remaining, ", "))
	}
	if session.Next != nil {
		fmt.Fprintf(&out, "  次のターン: %s [%s]\n", session.Next.ID, session.Next.Kind)
		fmt.Fprintf(&out, "    prompt: %s\n", session.Next.Prompt)
	}
	if len(session.Inputs) > 0 {
		fmt.Fprintf(&out, "  実行に渡す入力:\n")
		for _, name := range sortedKeys(session.Inputs) {
			fmt.Fprintf(&out, "    - %s = %s\n", name, session.Inputs[name])
		}
		fmt.Fprintf(&out, "  cli: %s\n", session.CommandLine())
	}
	return out.String()
}

func sortedKeys(values map[string]string) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
