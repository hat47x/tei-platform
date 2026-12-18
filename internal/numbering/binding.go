// Package numbering binds a declared numbering Data to the counter and the
// formatting rules the contract uses.
//
// X-TEA read a numbering table by row ID (IDNUMBER) and took the counter, the
// digit count, the prefix, and the check-digit flag from columns (NRCURRENT,
// NRNUMDIGIT, TXPREFIX, FGWITHCD) that came from a table named by a system
// variable (D:Session.java L1980–2009). The row was written back with an
// optimistic check on UPDCOUNTER whose result was never inspected, so a
// concurrent update lost the issuance silently. Here the attributes are declared
// by role, and the contract refuses to issue when the declaration cannot say
// what the number looks like.
package numbering

import (
	"fmt"
	"strconv"

	"tei/internal/core"
	"tei/internal/ir"
)

// Attribute roles a numbering Data must declare.
const (
	RoleCounter  = "numbering-counter"
	RoleDigits   = "numbering-digits"
	RolePrefix   = "numbering-prefix"
	RoleCheck    = "numbering-check"
	RoleOverflow = "numbering-overflow"
	RoleDatePart = "numbering-date-part"
	RoleReset    = "numbering-reset"
	RoleGaps     = "numbering-gaps"
)

// Declaration is the attributes a numbering Data declares, plus the contract
// rules that are not per-row.
type Declaration struct {
	DataID   core.CanonicalID
	Counter  core.CanonicalID
	Digits   core.CanonicalID
	Prefix   core.CanonicalID
	Check    core.CanonicalID
	Overflow core.CanonicalID
	DatePart core.CanonicalID
	Reset    core.CanonicalID
	Gaps     core.CanonicalID
}

// Resolve reads the numbering declaration from the world.
//
// The counter, the digit count, the reset, and the gaps policy are required:
// without them the contract cannot say where the sequence is, how wide it is,
// when it restarts, or whether a number may go missing. The last two are business
// meaning, so nothing fills them in. The prefix, the check digit, the date part,
// and the overflow column are optional; an empty column means no prefix, no check
// digit, and no date in the number. A numbering role on two attributes is
// refused: the declaration order must not decide which one is meant.
func Resolve(world ir.World, dataID core.CanonicalID) (Declaration, error) {
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			if data.ID != dataID {
				continue
			}
			declaration := Declaration{DataID: data.ID}
			seen := map[string]core.CanonicalID{}
			for _, attribute := range data.Attributes {
				switch attribute.Role {
				case RoleCounter, RoleDigits, RolePrefix, RoleCheck, RoleOverflow, RoleDatePart, RoleReset, RoleGaps, RoleRule:
					if first, ok := seen[attribute.Role]; ok {
						return Declaration{}, fmt.Errorf("numbering data %s declares %s on both %s and %s; declare it on one attribute", dataID, attribute.Role, first, attribute.ID)
					}
					seen[attribute.Role] = attribute.ID
				}
				switch attribute.Role {
				case RoleCounter:
					declaration.Counter = attribute.ID
				case RoleDigits:
					declaration.Digits = attribute.ID
				case RolePrefix:
					declaration.Prefix = attribute.ID
				case RoleCheck:
					declaration.Check = attribute.ID
				case RoleOverflow:
					declaration.Overflow = attribute.ID
				case RoleDatePart:
					declaration.DatePart = attribute.ID
				case RoleReset:
					declaration.Reset = attribute.ID
				case RoleGaps:
					declaration.Gaps = attribute.ID
				}
			}
			var missing []string
			if declaration.Counter == "" {
				missing = append(missing, RoleCounter)
			}
			if declaration.Digits == "" {
				missing = append(missing, RoleDigits)
			}
			if declaration.Reset == "" {
				missing = append(missing, RoleReset)
			}
			if declaration.Gaps == "" {
				missing = append(missing, RoleGaps)
			}
			if len(missing) > 0 {
				return Declaration{}, fmt.Errorf("numbering data %s does not declare %v", dataID, missing)
			}
			return declaration, nil
		}
	}
	return Declaration{}, fmt.Errorf("numbering data %s is not declared", dataID)
}

// Bind turns one stored row into a contract and the state the counter is at.
//
// A row is one numbering rule. The digits are read per row because a table can
// hold several rules with different widths; the prefix and the overflow rule are
// read the same way, so a caller does not have to repeat them. A row that asks
// for a wrap, or leaves reset or gaps empty, is a design error.
func (d Declaration) Bind(row map[core.CanonicalID]string) (Contract, State, error) {
	// A legacy row asks for a wrap and also lacks reset and gaps: say how to
	// migrate first, so the one message is not hidden behind the others.
	if d.Overflow != "" {
		if err := refuseWrap(Overflow(row[d.Overflow])); err != nil {
			return Contract{}, State{}, fmt.Errorf("numbering row: %w", err)
		}
	}
	digits, err := parseInt(row[d.Digits], "digit width")
	if err != nil {
		return Contract{}, State{}, fmt.Errorf("numbering row: %s: %w", d.Digits, err)
	}
	current, err := parseInt(row[d.Counter], "counter")
	if err != nil {
		return Contract{}, State{}, fmt.Errorf("numbering row: %s: %w", d.Counter, err)
	}
	contract := Contract{Digits: digits, Reset: Reset(row[d.Reset]), Gaps: Gaps(row[d.Gaps])}
	if contract.Reset == "" {
		return Contract{}, State{}, fmt.Errorf("numbering row: %w: %s is empty; declare never, yearly, monthly, or daily", ErrNumbering, d.Reset)
	}
	if contract.Gaps == "" {
		return Contract{}, State{}, fmt.Errorf("numbering row: %w: %s is empty; declare allowed or not-allowed", ErrNumbering, d.Gaps)
	}
	if d.DatePart != "" {
		contract.DatePart = DatePart(row[d.DatePart])
	}
	if d.Prefix != "" {
		contract.Prefix = row[d.Prefix]
	}
	if d.Check != "" {
		switch raw := row[d.Check]; raw {
		case "", "F":
		case "T":
			contract.CheckDigit = CheckDigitModulus10Weighted
		default:
			return Contract{}, State{}, fmt.Errorf("numbering row: %s: %q is neither T nor F", d.Check, raw)
		}
	}
	if d.Overflow != "" {
		if raw := row[d.Overflow]; raw != "" {
			contract.Overflow = Overflow(raw)
		}
	}
	if err := contract.validate(); err != nil {
		return Contract{}, State{}, fmt.Errorf("numbering row: %w", err)
	}
	if current < 0 {
		return Contract{}, State{}, fmt.Errorf("numbering row: counter %d is negative", current)
	}
	return contract, State{Current: current}, nil
}

func parseInt(value, label string) (int, error) {
	if value == "" {
		return 0, fmt.Errorf("%s is empty", label)
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s %q is not a whole number", label, value)
	}
	return parsed, nil
}
