package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// runOperationDialogueIndexCommand prints what one speech channel can say about
// one application: every derived operation it can drive, every target more than
// one operation names, and every operation it cannot drive with the reason.
//
// It is the boot-time read for a voice or natural-language entry point. Without
// it the entry point has to be told an operation ID before a person can say
// anything, which defeats the point of a conversational channel.
func runOperationDialogueIndexCommand(workspacePath, applicationID, channelName, format, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("operation-dialogue-index requires -workspace")
	}
	if applicationID == "" {
		return fmt.Errorf("operation-dialogue-index requires -application")
	}
	if channelName == "" {
		return fmt.Errorf("operation-dialogue-index requires -dialogue-channel")
	}
	switch format {
	case "", "json", "text":
	default:
		return fmt.Errorf("operation-dialogue-index -dialogue-format supports json or text, not %q", format)
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return err
	}
	index, err := operations.BuildDialogueIndex(
		loaded.World,
		core.MustCanonicalID(applicationID),
		channelName,
	)
	if err != nil {
		return err
	}
	text := renderOperationDialogueIndexText(index)
	if outPath != "" {
		encoded, err := json.MarshalIndent(index, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
	}
	if format == "text" {
		_, err := os.Stdout.WriteString(text)
		return err
	}
	writeJSON(index)
	return nil
}

// renderOperationDialogueIndexText draws the index as lines a person can read
// while building a voice or natural-language entry point.
func renderOperationDialogueIndexText(index operations.DialogueIndex) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s / %s\n", index.Application, index.Channel)
	fmt.Fprintf(&out, "  effect: %s\n", index.Effect)
	if len(index.Entries) > 0 {
		fmt.Fprintf(&out, "  言えること:\n")
		for _, entry := range index.Entries {
			fmt.Fprintf(&out, "    - %s\n", entry.Operation)
			if entry.PhraseDerived {
				fmt.Fprintf(&out, "      phrase: %s\n", entry.Phrase)
			} else {
				fmt.Fprintf(&out, "      phrase: （この入口は発話を持たない）\n")
			}
			if len(entry.Slots) > 0 {
				fmt.Fprintf(&out, "      slots: %s\n", strings.Join(entry.Slots, ", "))
			}
			if len(entry.DeferredSlots) > 0 {
				fmt.Fprintf(&out, "      screen slots: %s\n", strings.Join(entry.DeferredSlots, ", "))
			}
		}
	}
	if len(index.AmbiguousTargets) > 0 {
		fmt.Fprintf(&out, "  曖昧な対象:\n")
		for _, ambiguity := range index.AmbiguousTargets {
			fmt.Fprintf(&out, "    - %s <- %s\n", ambiguity.Target, strings.Join(ambiguity.Kinds, ", "))
			fmt.Fprintf(&out, "      operations: %s\n", strings.Join(ambiguity.Operations, ", "))
			fmt.Fprintf(&out, "      resolve by: %s\n", ambiguity.ResolvedBy)
		}
	}
	if len(index.Unsupported) > 0 {
		fmt.Fprintf(&out, "  言えないこと:\n")
		for _, gap := range index.Unsupported {
			fmt.Fprintf(&out, "    - %s (%s): %s\n", gap.Operation, gap.Kind, gap.Reason)
		}
	}
	return out.String()
}
