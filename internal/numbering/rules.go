package numbering

import (
	"context"
	"fmt"
	"time"

	"tei/internal/core"
	"tei/internal/ir"
)

// Rules describe one numbering Data with several rules: the identity role, the
// contract roles, and the rows. It joins what a caller otherwise combines by
// hand: pick the rows of one rule, bind the contract and the state, and issue.
//
// X-TEA read one row by IDNUMBER out of a table that held every rule
// (D:Session.java L1985–1994). The row's values and the rule's identity came from
// the same place, so a wrong IDNUMBER read another rule's counter. Here the rule
// is filtered first, and one Data is one contract per rule.
type Rules struct {
	Declaration Declaration
	Binding     RuleBinding
	Rows        []map[core.CanonicalID]string
}

// ResolveRules reads a numbering Data and its rows, so a caller does not have to
// resolve the declaration and the identity role separately.
func ResolveRules(world ir.World, dataID core.CanonicalID, rows []map[core.CanonicalID]string) (Rules, error) {
	declaration, err := Resolve(world, dataID)
	if err != nil {
		return Rules{}, err
	}
	binding, err := declaration.BindRule(world)
	if err != nil {
		return Rules{}, err
	}
	return Rules{Declaration: declaration, Binding: binding, Rows: rows}, nil
}

// BindRule binds the rows of one rule into a contract and the counter it holds.
//
// The rows of another rule are not consulted, and a rule with no row is reported,
// so a misspelt rule name does not silently issue from another rule.
func (r Rules) BindRule(ruleID string) (Contract, State, error) {
	rows, err := r.Binding.RowsFor(ruleID, r.Rows)
	if err != nil {
		return Contract{}, State{}, err
	}
	if len(rows) != 1 {
		// One rule is one counter: two rows for one rule mean the caller cannot
		// tell which counter to issue from, so the declaration is refused.
		return Contract{}, State{}, fmt.Errorf("%w: rule %s has %d rows, want 1", ErrNumbering, ruleID, len(rows))
	}
	return r.Declaration.Bind(rows[0])
}

// IssueRule issues the next number of one rule. It is BindRule followed by
// Contract.Issue. The store is the counter's home, so the counter read from the
// row is not passed on.
func (r Rules) IssueRule(ctx context.Context, store CounterStore, ruleID string, businessDate time.Time) (string, error) {
	contract, _, err := r.BindRule(ruleID)
	if err != nil {
		return "", err
	}
	return contract.Issue(ctx, store, ruleID, businessDate)
}
