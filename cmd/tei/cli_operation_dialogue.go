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

// runOperationDialogueCommand prints the channel material derived from one
// operation contract. It is a read-only projection: the dialogue channel names
// what each entry point must obtain and what it may say, and it is not an
// execution authority.
func runOperationDialogueCommand(workspacePath, applicationID, operationID, format, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("operation-dialogue requires -workspace")
	}
	if operationID == "" {
		return fmt.Errorf("operation-dialogue requires -operation")
	}
	if applicationID == "" {
		return fmt.Errorf("operation-dialogue requires -application")
	}
	switch format {
	case "", "json", "text":
	default:
		return fmt.Errorf("operation-dialogue -dialogue-format supports json or text, not %q", format)
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return err
	}
	channel, err := operations.BuildDialogueChannel(
		loaded.World,
		core.MustCanonicalID(applicationID),
		core.MustCanonicalID(operationID),
	)
	if err != nil {
		return err
	}
	if outPath != "" {
		encoded, err := json.MarshalIndent(channel, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
	}
	if format == "text" {
		_, err := os.Stdout.WriteString(renderOperationDialogueText(channel))
		return err
	}
	writeJSON(channel)
	return nil
}

// renderOperationDialogueText draws the channel material as lines a person can
// read while building a voice or natural-language entry point. It is a
// projection of the same value the JSON form carries, so the two cannot drift
// on what a channel is called or whether it is supported.
func renderOperationDialogueText(channel operations.DialogueChannel) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s\n", channel.Operation)
	fmt.Fprintf(&out, "  kind: %s / target: %s / effect: %s\n", channel.Kind, channel.Target, channel.Effect)
	if len(channel.Slots) > 0 {
		fmt.Fprintf(&out, "  スロット:\n")
		for _, slot := range channel.Slots {
			requirement := "任意"
			if slot.Required {
				requirement = "必須"
			}
			marks := make([]string, 0, 3)
			if slot.Key {
				marks = append(marks, "key")
			}
			if slot.ReadOnly {
				marks = append(marks, "read-only")
			}
			if slot.Role != "" {
				marks = append(marks, slot.Role)
			}
			line := "    - " + slot.Name
			if slot.Label != "" && slot.Label != slot.Name {
				line += " (" + slot.Label + ")"
			}
			line += " " + requirement
			if len(marks) > 0 {
				line += " [" + strings.Join(marks, ", ") + "]"
			}
			fmt.Fprintf(&out, "%s\n", line)
			fmt.Fprintf(&out, "      prompt: %s\n", slot.Prompt)
		}
	}
	if len(channel.Utterances) > 0 {
		fmt.Fprintf(&out, "  発話:\n")
		for _, utterance := range channel.Utterances {
			fmt.Fprintf(&out, "    - %s: %s\n", utterance.Channel, utterance.Template)
		}
	}
	if len(channel.Outcomes) > 0 {
		fmt.Fprintf(&out, "  確定結果:\n")
		for _, outcome := range channel.Outcomes {
			fmt.Fprintf(&out, "    - %s: %s\n", outcome.Outcome, outcome.Confirmation)
		}
	}
	if len(channel.Projections) > 0 {
		fmt.Fprintf(&out, "  チャネル:\n")
		for _, projection := range channel.Projections {
			line := "    - " + projection.Channel + ": " + projection.Support
			if projection.Reason != "" {
				line += " (" + projection.Reason + ")"
			}
			fmt.Fprintf(&out, "%s\n", line)
		}
	}
	return out.String()
}
