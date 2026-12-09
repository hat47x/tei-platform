package reggov

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/workspace"
)

// ImpactReport is the impact mode's answer. It lists what one candidate
// regulation change reaches through the bindings the packet declares, what the
// model's change-reverify decision says has to be done, and which temporal
// cases flip. A reference the packet or the model does not resolve is reported
// as unresolved; it is never counted as unaffected.
type ImpactReport struct {
	Mode          string          `json:"mode"`
	AsOf          string          `json:"asOf"`
	ChangeID      string          `json:"changeId"`
	RegulationID  string          `json:"regulationId,omitempty"`
	FromVersion   string          `json:"fromVersion,omitempty"`
	ToVersion     string          `json:"toVersion,omitempty"`
	Items         []ImpactItem    `json:"items"`
	Bindings      []BindingImpact `json:"bindings"`
	TemporalFlips []TemporalFlip  `json:"temporalFlips,omitempty"`
	Actions       []string        `json:"actions"`
	Counts        ImpactCounts    `json:"counts"`
	Warnings      []string        `json:"warnings,omitempty"`
}

// ImpactItem is one change item and the action the model's decision table
// answered for its kind. An unstated or unknown kind has no answer: the report
// keeps it unanswered instead of guessing what a kind means.
type ImpactItem struct {
	ChangeID   string         `json:"changeId"`
	ChangeKind string         `json:"changeKind"`
	ClauseID   string         `json:"clauseId,omitempty"`
	Action     string         `json:"action,omitempty"`
	Decision   DecisionAnswer `json:"decision"`
}

// BindingImpact is one binding the change reaches, and whether its target and
// consumer resolved in the loaded model.
type BindingImpact struct {
	BindingID        string `json:"bindingId"`
	ClauseID         string `json:"clauseId"`
	TargetKind       string `json:"targetKind"`
	TargetRef        string `json:"targetRef"`
	TargetResolved   bool   `json:"targetResolved"`
	TargetModelKind  string `json:"targetModelKind,omitempty"`
	Consumer         string `json:"consumer"`
	ConsumerResolved bool   `json:"consumerResolved"`
	Action           string `json:"action"`
}

// TemporalFlip is one case whose regulation-in-period fact differs between the
// old and the candidate period at the packet's as-of date. A period change can
// reach a case even when no clause text changed.
type TemporalFlip struct {
	CaseID   string `json:"caseId"`
	ClauseID string `json:"clauseId"`
	Before   string `json:"before"` // "in-period" or "out-of-period"
	After    string `json:"after"`
}

// ImpactCounts counts the pieces an impact report names.
type ImpactCounts struct {
	Changes             int `json:"changes"`
	AffectedBindings    int `json:"affectedBindings"`
	UnresolvedTargets   int `json:"unresolvedTargets"`
	UnresolvedConsumers int `json:"unresolvedConsumers"`
	TemporalFlips       int `json:"temporalFlips"`
	Actions             int `json:"actions"`
}

// Impact answers which declared bindings and temporal cases one candidate
// change reaches. The change classification is the model's
// `governance.change_reverify` decision; this reference derives the facts and
// follows the declared bindings. It does not infer a dependency from a shared
// name or from an unchanged value.
func Impact(model *Model, packet Packet, change Change) (ImpactReport, error) {
	if problems := CheckPacket(packet); len(problems) > 0 {
		return ImpactReport{}, problems[0]
	}
	if len(change.Changes) == 0 {
		return ImpactReport{}, Problem{Code: "CHANGE_ITEMS_MISSING", Message: "the change states no change item"}
	}
	report := ImpactReport{
		Mode:         "impact",
		AsOf:         packet.AsOf,
		ChangeID:     change.ChangeID,
		RegulationID: change.RegulationID,
		FromVersion:  change.FromVersion,
		ToVersion:    change.ToVersion,
	}
	subjects := model.DeclaredSubjects()
	actionSet := map[string]bool{}
	recordAction := func(action string) {
		action = strings.TrimSpace(action)
		if action != "" {
			actionSet[action] = true
		}
	}
	warn := func(message string) {
		report.Warnings = append(report.Warnings, message)
	}

	actionsByClause := map[string]map[string]bool{}
	for _, item := range change.Changes {
		itemReport := ImpactItem{ChangeID: item.ChangeID, ChangeKind: item.ChangeKind, ClauseID: item.ClauseID}
		answer, table, err := model.Decide(RequiredTables[2], map[string]workspace.DecisionInputValue{
			"change_kind": TextValue(item.ChangeKind),
		})
		if err != nil {
			return ImpactReport{}, err
		}
		_ = table
		itemReport.Decision = answer
		if answer.Outcome != string(workspace.DecisionMatched) {
			warn(fmt.Sprintf("change %s names kind %q, which the model's change-reverify decision does not answer (outcome %s); its meaning is not assumed",
				item.ChangeID, item.ChangeKind, answer.Outcome))
		} else {
			itemReport.Action = answer.Answer
			recordAction(answer.Answer)
			recordAction(item.ActionKey(change))
		}
		if item.ClauseID != "" {
			if !clauseExists(packet, item.ClauseID) {
				warn(fmt.Sprintf("change %s names clause %s, which the packet does not hold; no binding is followed for it", item.ChangeID, item.ClauseID))
			} else {
				if actionsByClause[item.ClauseID] == nil {
					actionsByClause[item.ClauseID] = map[string]bool{}
				}
				if answer.Outcome == string(workspace.DecisionMatched) {
					actionsByClause[item.ClauseID][answer.Answer] = true
				}
			}
		}
		report.Items = append(report.Items, itemReport)
	}

	affectedBindings := 0
	unresolvedTargets := 0
	unresolvedConsumers := 0
	for _, clauseID := range sortedClauseIDs(actionsByClause) {
		for _, binding := range packet.Bindings {
			if binding.ClauseID != clauseID {
				continue
			}
			entry := BindingImpact{
				BindingID:  binding.ID,
				ClauseID:   binding.ClauseID,
				TargetKind: binding.TargetKind,
				TargetRef:  binding.TargetRef,
				Consumer:   binding.Consumer,
			}
			if kind, ok := subjects[binding.TargetRef]; ok {
				entry.TargetResolved = true
				entry.TargetModelKind = kind
			} else {
				unresolvedTargets++
				warn(fmt.Sprintf("binding %s names target %s, which the loaded model does not declare; the target's kind and currentness are unknown",
					binding.ID, binding.TargetRef))
				recordAction("resolve-target:" + binding.TargetRef)
			}
			if binding.Consumer == "" {
				warn(fmt.Sprintf("binding %s states no consumer; who must re-verify is unknown", binding.ID))
			} else if _, ok := subjects[binding.Consumer]; ok {
				entry.ConsumerResolved = true
			} else {
				unresolvedConsumers++
				warn(fmt.Sprintf("binding %s names consumer %s, which the loaded model does not declare; whether that consumer exists and is affected is unknown",
					binding.ID, binding.Consumer))
				recordAction("resolve-consumer:" + binding.Consumer)
			}
			actions := map[string]bool{}
			for action := range actionsByClause[clauseID] {
				actions[action] = true
			}
			if !entry.TargetResolved {
				actions["resolve-target:"+binding.TargetRef] = true
			}
			entry.Action = strings.Join(sortedUniqueStrings(actions), "; ")
			affectedBindings++
			report.Bindings = append(report.Bindings, entry)
		}
	}

	// Temporal impact: a period change reaches cases whose in-period fact
	// flips. Both periods must be readable; an unreadable one is reported and
	// not turned into "no impact".
	flips, err := temporalFlips(packet, change)
	if err != nil {
		warn(err.Error())
	} else {
		report.TemporalFlips = flips
		for range flips {
			recordAction("review-temporal-decisions")
		}
	}

	report.Actions = sortedUniqueStrings(actionSet)
	report.Counts = ImpactCounts{
		Changes:             len(report.Items),
		AffectedBindings:    affectedBindings,
		UnresolvedTargets:   unresolvedTargets,
		UnresolvedConsumers: unresolvedConsumers,
		TemporalFlips:       len(report.TemporalFlips),
		Actions:             len(report.Actions),
	}
	sort.SliceStable(report.Bindings, func(i, j int) bool { return report.Bindings[i].BindingID < report.Bindings[j].BindingID })
	sort.SliceStable(report.Items, func(i, j int) bool { return report.Items[i].ChangeID < report.Items[j].ChangeID })
	return report, nil
}

// ActionKey is the caller-facing obligation an item adds beyond the model
// action: a period change asks for a temporal review, and a change with no
// clause asks the model to say which clauses it reaches before bindings can be
// followed.
func (item ChangeItem) ActionKey(change Change) string {
	switch {
	case item.ChangeKind == "effective-period" || item.FromPeriod != "" || item.ToPeriod != "":
		return "review-temporal-decisions"
	case item.ClauseID == "":
		return "name-the-clause-before-following-bindings"
	}
	return ""
}

func sortedClauseIDs(actionsByClause map[string]map[string]bool) []string {
	ids := make([]string, 0, len(actionsByClause))
	for id := range actionsByClause {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func sortedUniqueStrings(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func clauseExists(packet Packet, clauseID string) bool {
	_, ok := lookupClause(packet.Clauses, clauseID)
	return ok
}

// temporalFlips compares the in-period fact before and after the candidate
// period for every case whose clause belongs to the changed regulation.
func temporalFlips(packet Packet, change Change) ([]TemporalFlip, error) {
	newFrom, newTo := change.EffectiveFrom, change.EffectiveTo
	var periodItems []ChangeItem
	for _, item := range change.Changes {
		if item.FromPeriod != "" || item.ToPeriod != "" {
			periodItems = append(periodItems, item)
		}
	}
	if len(periodItems) == 0 && newFrom == "" && newTo == "" {
		return nil, nil
	}
	regulation, ok := lookupRegulation(packet.Regulations, change.RegulationID)
	if change.RegulationID != "" && !ok {
		return nil, fmt.Errorf("REGULATION_UNKNOWN: change names regulation %s, which the packet does not hold; temporal impact is unknown", change.RegulationID)
	}
	var flips []TemporalFlip
	for _, caseItem := range packet.Cases {
		clause, ok := lookupClause(packet.Clauses, caseItem.ClauseID)
		if !ok {
			continue
		}
		if change.RegulationID != "" && clause.RegulationID != change.RegulationID {
			continue
		}
		oldFrom, oldTo := regulation.EffectiveFrom, regulation.EffectiveTo
		candidateFrom, candidateTo := newFrom, newTo
		if len(periodItems) > 0 {
			// A period item states the old period and the candidate period as
			// FROM..TO. An item that names no clause changes the period for the
			// regulation the change names.
			var chosen *ChangeItem
			for index := range periodItems {
				periodItem := &periodItems[index]
				if periodItem.ClauseID == "" || periodItem.ClauseID == caseItem.ClauseID {
					chosen = periodItem
					break
				}
			}
			if chosen == nil {
				continue
			}
			itemOldFrom, itemOldTo, err := parsePeriod(chosen.FromPeriod)
			if err != nil {
				return nil, fmt.Errorf("change %s: %w", chosen.ChangeID, err)
			}
			itemNewFrom, itemNewTo, err := parsePeriod(chosen.ToPeriod)
			if err != nil {
				return nil, fmt.Errorf("change %s: %w", chosen.ChangeID, err)
			}
			oldFrom, oldTo = itemOldFrom, itemOldTo
			candidateFrom, candidateTo = itemNewFrom, itemNewTo
		}
		before, beforeKnown := periodContains(oldFrom, oldTo, packet.AsOf)
		after, afterKnown := periodContains(candidateFrom, candidateTo, packet.AsOf)
		if !beforeKnown || !afterKnown {
			return nil, fmt.Errorf("TEMPORAL_PERIOD_UNKNOWN: the period of clause %s cannot be read; whether case %s is in period is unknown", clause.ID, caseItem.CaseID)
		}
		if before == after {
			continue
		}
		word := func(inPeriod bool) string {
			if inPeriod {
				return "in-period"
			}
			return "out-of-period"
		}
		flips = append(flips, TemporalFlip{CaseID: caseItem.CaseID, ClauseID: caseItem.ClauseID, Before: word(before), After: word(after)})
	}
	return flips, nil
}

// parsePeriod reads a period written as "FROM..TO". The end may be empty
// ("FROM.."), which states an open period; a missing ".." is refused.
func parsePeriod(text string) (from string, to string, err error) {
	parts := strings.SplitN(text, "..", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("period %q is not written FROM..TO", text)
	}
	from = strings.TrimSpace(parts[0])
	to = strings.TrimSpace(parts[1])
	if from != "" && !LooksLikeDate(from) {
		return "", "", fmt.Errorf("period start %q is not YYYY-MM-DD", from)
	}
	if to != "" && !LooksLikeDate(to) {
		return "", "", fmt.Errorf("period end %q is not YYYY-MM-DD", to)
	}
	return from, to, nil
}

// periodContains reads whether one date is inside a period. The second result
// is false when the period's start is not stated, so "out of period" is never
// returned for an unreadable period.
func periodContains(from, to, at string) (bool, bool) {
	if from == "" {
		return false, false
	}
	if at < from {
		return false, true
	}
	if to == "" {
		return true, true
	}
	if at > to {
		return false, true
	}
	return true, true
}
