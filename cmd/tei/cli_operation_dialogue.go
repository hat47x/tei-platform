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
//
// With -channel it prints the ordered turn plan for that one channel instead:
// which value is asked for, in which order, when to confirm, and what to report.
// The plan stops at confirmed input; it does not run the operation.
func runOperationDialogueCommand(workspacePath, applicationID, operationID, channelName, format, outPath string) error {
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
	if channelName != "" {
		plan, err := operations.BuildDialogueTurnPlan(
			loaded.World,
			core.MustCanonicalID(applicationID),
			core.MustCanonicalID(operationID),
			channelName,
		)
		if err != nil {
			return err
		}
		return writeDialoguePayload(outPath, format, plan, renderDialogueTurnPlanText(plan))
	}
	channel, err := operations.BuildDialogueChannel(
		loaded.World,
		core.MustCanonicalID(applicationID),
		core.MustCanonicalID(operationID),
	)
	if err != nil {
		return err
	}
	return writeDialoguePayload(outPath, format, channel, renderOperationDialogueText(channel))
}

// writeDialoguePayload writes the JSON form to a file when -out is given,
// otherwise the text form or the JSON form to standard output.
func writeDialoguePayload(outPath, format string, value any, text string) error {
	if outPath != "" {
		encoded, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
	}
	if format == "text" {
		_, err := os.Stdout.WriteString(text)
		return err
	}
	writeJSON(value)
	return nil
}

// renderDialogueTurnPlanText draws the turn plan as lines a person can read
// while building an entry point.
func renderDialogueTurnPlanText(plan operations.DialogueTurnPlan) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s / %s\n", plan.Operation, plan.Channel)
	fmt.Fprintf(&out, "  effect: %s\n", plan.Effect)
	if len(plan.Turns) > 0 {
		fmt.Fprintf(&out, "  ターン:\n")
		for _, turn := range plan.Turns {
			line := "    - " + turn.ID + " [" + turn.Kind + "]"
			if turn.Slot != "" {
				line += " slot=" + turn.Slot
			}
			fmt.Fprintf(&out, "%s\n", line)
			fmt.Fprintf(&out, "      prompt: %s\n", turn.Prompt)
			fmt.Fprintf(&out, "      why: %s\n", turn.Why)
		}
	}
	return out.String()
}

// renderOperationDialogueText draws the channel material as lines a person can
// read while building a voice or natural-language entry point. It is a
// projection of the same value the JSON form carries, so the two cannot drift
// on what a channel is called or whether it is supported.
func renderOperationDialogueText(channel operations.DialogueChannel) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s\n", channel.Operation)
	fmt.Fprintf(&out, "  kind: %s / target: %s / effect: %s\n", channel.Kind, channel.Target, channel.Effect)
	writeReadPreconditionLines(&out, channel.ReadPreconditions)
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
			// The CLI's -input names the capability parameter, which can differ
			// from the slot name. Say which one to pass rather than letting a
			// caller hand over the slot name and be refused.
			if parameter, ok := channel.ParameterNames[slot.Name]; ok {
				fmt.Fprintf(&out, "      cli -input: %s（スロット名 %s とは異なる）\n", parameter, slot.Name)
			}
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
			// The declared reading patterns are the concrete commands a caller
			// can paste; a placeholder name without them sent the caller to
			// hunt through the application files.
			for _, pattern := range projection.ViewPatterns {
				fmt.Fprintf(&out, "        view: %s\n", pattern)
			}
		}
	}
	return out.String()
}

// writeReadPreconditionLines prints the displayed-read inputs the channel
// carries. They are not answer slots: Complete reports that the slots were
// answered, not that these values were supplied.
func writeReadPreconditionLines(out *strings.Builder, preconditions []operations.ReadPrecondition) {
	if len(preconditions) == 0 {
		return
	}
	fmt.Fprintf(out, "  読み取り前提（表示行から供給。Completeはslot回答の終了であり、この供給を意味しない）:\n")
	for _, precondition := range preconditions {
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
		fmt.Fprintf(out, "    - %s [%s]%s\n", precondition.Name, precondition.Role, extra)
	}
}
