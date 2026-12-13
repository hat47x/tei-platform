package migration

import (
	"fmt"
	"sort"
	"strings"
)

// RenderSource renders a migration Definition as the `.tei` declaration a
// Workspace reads, so a planned migration can be placed in the working tree
// and become a Source declaration rather than staying a JSON file beside it.
//
// The result parses back through the migration declaration grammar
// (`migration <id> { database ... recovery ... schema|data|verify sql
// <provider> { ... } }`). The statements are carried verbatim inside the
// blocks; the raw block reader is quote- and comment-aware, so a `}` inside a
// statement does not end the block.
//
// What survives the round trip and what does not is stated rather than
// implied: the statements survive, and the per-change bookkeeping a plan
// derives from a schema diff (Step.Change) does not, because the declaration
// grammar carries SQL rather than a diff. A caller that needs the diff-level
// form keeps the JSON plan; this form is the declaration a person maintains.
func RenderSource(definition Definition) (string, error) {
	if err := checkRenderable(definition); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "migration %s {\n", definition.ID)
	fmt.Fprintf(&b, "    database %s\n", definition.Database)
	for _, parent := range definition.Parents {
		fmt.Fprintf(&b, "    parent %s\n", parent)
	}
	fmt.Fprintf(&b, "    recovery %s\n", definition.Recovery)
	// The observation the version was planned against. The apply compares it
	// with the database just before running the version, so a database that
	// changed since the plan was written stops the version instead of running
	// against a schema the plan did not see. A version a person wrote by hand
	// carries no based-on, and the apply skips the drift check for it.
	if definition.BasedOnActualFingerprint != "" {
		fmt.Fprintf(&b, "    based-on %q\n", definition.BasedOnActualFingerprint)
	}

	// One `schema sql <provider>` block carries the plan's statements. A plan
	// derives statements from a diff, so they are schema statements; a
	// declaration that also names data or verify steps is rendered from its
	// own steps instead.
	if len(definition.Realizations) == 1 {
		provider := definition.Realizations[0].Provider
		statements := definition.Realizations[0].Statements
		if len(statements) == 0 {
			return "", fmt.Errorf("migration %s has a realization that carries no statement to declare", definition.ID)
		}
		b.WriteString("\n")
		fmt.Fprintf(&b, "    schema sql %s {\n", provider)
		for _, statement := range statements {
			b.WriteString(indentBlock(statement, "        "))
			b.WriteString("\n")
		}
		b.WriteString("    }\n")
	}
	// Steps that carry SQL of their own are rendered by kind, in report order,
	// so a declaration that names a data or verify step keeps it. The step's
	// declared properties are rendered with it: a data step's
	// idempotent/batch/reversible tokens go between the provider and the
	// block, and a verify step's `expect <count>` goes there too. Dropping
	// either would render a declaration that loses what the author stated —
	// the idempotence claim, the batch limit, or the number a verify step is
	// held to.
	for _, kind := range StepKinds {
		for _, step := range definition.Steps {
			if step.Kind != kind || step.SQL == nil {
				continue
			}
			b.WriteString("\n")
			switch {
			case kind == StepData && step.Declarations != nil && !step.Declarations.Empty():
				fmt.Fprintf(&b, "    %s sql %s %s {\n", step.Kind, step.SQL.Provider,
					FormatDataStepDeclarations(*step.Declarations))
			case kind == StepVerify && strings.HasPrefix(strings.TrimSpace(step.Description), ExpectedRowsPrefix):
				fmt.Fprintf(&b, "    %s sql %s expect %s {\n", step.Kind, step.SQL.Provider,
					strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(step.Description), ExpectedRowsPrefix)))
			case kind == StepVerify && IsViolationRowsDeclaration(step.Description):
				// The violation-rows declaration is rendered as itself, so a
				// declaration that round-trips through RenderSource keeps
				// saying which question its SQL answers.
				fmt.Fprintf(&b, "    %s sql %s %s {\n", step.Kind, step.SQL.Provider, ViolationRowsDeclaration)
			default:
				fmt.Fprintf(&b, "    %s sql %s {\n", step.Kind, step.SQL.Provider)
			}
			b.WriteString(indentBlock(step.SQL.Source, "        "))
			b.WriteString("\n    }\n")
		}
	}
	// An instruction carries prose, not SQL, so it is rendered on its own: a
	// model-first plan always ends with one ("re-introspect database and
	// compare with desired physical schema"), and a declaration that dropped it
	// would state less than the plan that produced it. The block reader counts
	// nested braces and honours quotes, so a brace inside the prose survives
	// the same way a brace inside SQL does.
	for _, step := range definition.Steps {
		if step.Kind != StepInstruction {
			continue
		}
		b.WriteString("\n")
		b.WriteString("    instruction {\n")
		b.WriteString(indentBlock(step.Description, "        "))
		b.WriteString("\n    }\n")
	}
	b.WriteString("}\n")
	return b.String(), nil
}

// checkRenderable refuses a plan the declaration grammar cannot carry, naming
// what it cannot express. A plan that was rendered despite the refusal would
// be a declaration a reader trusts and the database does not follow.
func checkRenderable(definition Definition) error {
	if strings.TrimSpace(definition.ID) == "" {
		return fmt.Errorf("migration to declare has no ID")
	}
	if !isDeclarableIdentifier(definition.ID) {
		return fmt.Errorf("migration ID %q is not a name the declaration grammar can carry; it must start with a letter and contain only letters, digits, '_', '-' or '.'",
			definition.ID)
	}
	if definition.Database == "" {
		return fmt.Errorf("migration %s names no database", definition.ID)
	}
	if !definition.Recovery.Valid() {
		return fmt.Errorf("migration %s declares recovery %q, which is not one of %s; a declaration must say how a failed attempt is recovered",
			definition.ID, definition.Recovery, recoveryList())
	}
	switch len(definition.Realizations) {
	case 0:
		// A plan with no realization but with SQL steps is still declarable;
		// a plan with neither carries nothing to declare.
		if !hasSQLStep(definition) {
			return fmt.Errorf("migration %s carries no realization and no SQL step, so there is nothing to declare",
				definition.ID)
		}
	case 1:
	default:
		return fmt.Errorf("migration %s carries %d realizations; a declaration names one provider's SQL, so the plan must be split before it can be declared",
			definition.ID, len(definition.Realizations))
	}
	for _, realization := range definition.Realizations {
		if !realization.Provider.Known() {
			return fmt.Errorf("migration %s realizes for %q, which is not a database provider the declaration grammar names",
				definition.ID, realization.Provider)
		}
	}
	for _, step := range definition.Steps {
		if !step.Kind.Valid() {
			return fmt.Errorf("migration %s has a step of kind %q, which the declaration grammar does not carry",
				definition.ID, step.Kind)
		}
		if step.SQL == nil {
			// An instruction is the only step without SQL. Declaring it empty
			// would render a block that says nothing, so the refusal names it
			// instead of emitting a blank instruction. Prose the block reader
			// cannot carry is refused too, because a rendered declaration must
			// read back.
			if step.Kind == StepInstruction {
				if strings.TrimSpace(step.Description) == "" {
					return fmt.Errorf("migration %s has an instruction step with no prose to declare",
						definition.ID)
				}
				if err := instructionProseIsCarried(step.Description); err != nil {
					return fmt.Errorf("migration %s instruction step: %w", definition.ID, err)
				}
			}
			continue
		}
		if !step.SQL.Provider.Known() {
			return fmt.Errorf("migration %s has a %s step for %q, which is not a database provider",
				definition.ID, step.Kind, step.SQL.Provider)
		}
		if strings.TrimSpace(step.SQL.Source) == "" {
			return fmt.Errorf("migration %s has a %s step with no SQL", definition.ID, step.Kind)
		}
	}
	return nil
}

// hasSQLStep reports whether any step carries SQL of its own.
func hasSQLStep(definition Definition) bool {
	for _, step := range definition.Steps {
		if step.SQL != nil && strings.TrimSpace(step.SQL.Source) != "" {
			return true
		}
	}
	return false
}

// recoveryList names the accepted recovery strategies for a refusal message.
func recoveryList() string {
	names := make([]string, 0, len(RecoveryStrategies))
	for _, strategy := range RecoveryStrategies {
		names = append(names, string(strategy))
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// isDeclarableIdentifier reports whether text is a name the declaration
// grammar reads as one identifier.
//
// The rule mirrors the lexer's identifier bytes rather than inventing a
// narrower one: the shipped Workspace declares `migration 20260826_001`, which
// begins with a digit, so requiring a leading letter would refuse to re-render
// a declaration the product already reads.
func isDeclarableIdentifier(text string) bool {
	if text == "" {
		return false
	}
	for i := 0; i < len(text); i++ {
		b := text[i]
		if b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' ||
			b == '_' || b == '-' || b == '.' || b == '/' || b == '*' {
			continue
		}
		return false
	}
	return true
}

// indentBlock indents every line of a block body, so the rendered declaration
// is readable and the raw block reader sees the same SQL after trimming.
func indentBlock(text, indent string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			lines[i] = ""
			continue
		}
		lines[i] = indent + line
	}
	return strings.Join(lines, "\n")
}
