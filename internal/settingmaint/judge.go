// Package settingmaint applies the design's rules when an operator saves a
// value on the generated application's maintenance screen.
//
// The read side (internal/settingsop) is deliberately read-only: it promises
// never to change a value. The write side is where the design's rules live,
// because writing without them would let an operator break what the design
// fixed. This package is that write side; the maintenance screen calls it
// instead of writing the store directly.
//
// The rules a save must pass:
//
//   - Only a setting the design declares can be written. A name the sheet does
//     not declare is refused: writing it would put a value in the store that
//     no code reads.
//   - A required setting cannot be emptied. The empty string is a value
//     (internal/settingsop distinguishes "empty" from "absent"), but a
//     required setting with no value cannot serve an operation.
//   - A secret setting cannot be written through this path. The screen's
//     channel is not one the design's secret rules permit (the value would
//     travel in an HTTP form body); a secret is supplied by the deployment's
//     secret delivery, not by typing into a page.
//   - The design's structure is not changed by a save: an operator edits the
//     value of a declared setting, and nothing else.
//
// What this package does not do:
//
//   - It does not write. It judges a save and returns what the screen may
//     store; the screen's own write path applies the decision. Separating the
//     judgment from the write lets one generated screen and one CLI import
//     share the same rules.
//   - It does not read the store. It knows the design's declarations and the
//     proposed value; whether the row already exists is the caller's knowledge.
package settingmaint

import (
	"fmt"
	"strings"

	"tei/internal/settingsop"
)

// Decision is what a save may do.
type Decision string

const (
	// DecisionAccept means the save passes the design's rules; the caller may
	// store the value.
	DecisionAccept Decision = "accept"
	// DecisionRefuse means the save breaks a rule; the caller stores nothing
	// and reports the refusal to the operator.
	DecisionRefuse Decision = "refuse"
)

// Refusal names why a save was refused. The Detail names the rule, not the
// value: echoing the proposed value back would put it in a log or a page.
type Refusal struct {
	Sheet string
	Name  string
	// Rule is the design rule the save broke, in the design's words.
	Rule   string
	Detail string
}

// Error renders the refusal.
func (r *Refusal) Error() string {
	return fmt.Sprintf("%s: setting %s in sheet %s: %s", r.Rule, r.Name, r.Sheet, r.Detail)
}

// Judge decides whether one save may be stored.
//
// The sheet is the declaration the design wrote; the name and value are what
// the operator proposed. The judgment is against the declaration alone — the
// store's current content is not a rule about what may be written next.
func Judge(sheet settingsop.Sheet, name string, value string) (Decision, *Refusal) {
	var declared *settingsop.Setting
	for i := range sheet.Settings {
		if sheet.Settings[i].Name == name {
			declared = &sheet.Settings[i]
			break
		}
	}
	if declared == nil {
		return DecisionRefuse, &Refusal{
			Sheet: string(sheet.Sheet), Name: name,
			Rule:   "the screen writes declared settings only",
			Detail: "the design declares no setting with this name, so the store must not gain one",
		}
	}
	if declared.Required && strings.TrimSpace(value) == "" {
		return DecisionRefuse, &Refusal{
			Sheet: string(sheet.Sheet), Name: name,
			Rule:   "a required setting cannot be emptied",
			Detail: "the design states this setting is required; an operation cannot be served without a value",
		}
	}
	// A secret setting is never written through the screen. The screen's form
	// body is a plain channel: the value would sit in a request log, a page
	// cache, or a browser history entry. The design's secret rules name the
	// channels a secret may arrive through, and none of them is this one. The
	// refusal is judged before any value check, and the Detail never quotes the
	// proposed value.
	if declared.Secret {
		return DecisionRefuse, &Refusal{
			Sheet: string(sheet.Sheet), Name: name,
			Rule:   "the screen does not write a secret",
			Detail: "the design declares this value secret; a form body is a plain channel, and the value would sit in a request log or a browser history entry",
		}
	}
	return DecisionAccept, nil
}
