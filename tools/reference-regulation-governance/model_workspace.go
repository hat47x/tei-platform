package reggov

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// RequiredTables are the decision tables the reference executes. A Workspace
// that does not declare one of them is not a regulation-governance model this
// reference can run; the reference refuses rather than inventing an answer.
var RequiredTables = []string{
	"governance.regulation_applies",
	"governance.exception_coverage",
	"governance.change_reverify",
}

// RequiredRules are the governance record rules the reference expects the
// model to state. They are read by the preflight mode: a model that leaves out
// one of them is reported, not silently accepted.
var RequiredRules = []string{
	"governance.exception.valid_to_is_stated",
	"governance.exception.approved_on_is_stated",
	"governance.exception.approved_by_is_stated",
	"governance.exception.requested_by_is_stated",
	"governance.exception.valid_from_not_after_valid_to",
	"governance.exception.approved_not_after_valid_from",
	"governance.exception.revocation_not_before_approval",
	"governance.exception.requester_differs_from_approver",
	"governance.regulation.effective_from_not_after_effective_to",
}

// Model is a loaded TEI Workspace read beside its decision tables.
type Model struct {
	Root   string
	Loaded workspace.Result
	tables map[core.CanonicalID]workspace.DecisionTable
}

// DecisionAnswer is what one decision table made of one record, kept as the
// table wrote it: which row answered and why.
type DecisionAnswer struct {
	Operator string           `json:"operator"`
	Outcome  string           `json:"outcome"`
	Row      int              `json:"row,omitempty"`
	Answer   string           `json:"answer,omitempty"`
	Rows     []int            `json:"rows,omitempty"`
	Missing  []string         `json:"missing,omitempty"`
	Unread   []string         `json:"unread,omitempty"`
	Reasons  []DecisionReason `json:"reasons,omitempty"`
}

// DecisionReason is why one row applies or does not, written as the table
// writes its cells so a reader can check the answer without running it again.
type DecisionReason struct {
	Row        int                 `json:"row"`
	Applies    bool                `json:"applies"`
	Conditions []DecisionCondition `json:"conditions"`
}

// DecisionCondition is one condition of one row: which input, what the table
// states, what the record held and whether the condition held.
type DecisionCondition struct {
	Input   string `json:"input"`
	Stated  string `json:"stated"`
	Held    string `json:"held"`
	Matched bool   `json:"matched"`
}

// LoadModel loads a Workspace and refuses one that does not declare the
// decision tables this reference executes. The tables are the model's meaning;
// the reference derives facts and asks them, so a missing table is a refusal,
// not a fallback answer.
func LoadModel(root string) (*Model, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return nil, fmt.Errorf("REGULATION_MODEL_LOAD_FAILED: %w", err)
	}
	tables := map[core.CanonicalID]workspace.DecisionTable{}
	var duplicates []string
	for _, table := range loaded.DecisionTables {
		if _, exists := tables[table.Operator]; exists {
			duplicates = append(duplicates, string(table.Operator))
		}
		tables[table.Operator] = table
	}
	if len(duplicates) > 0 {
		sort.Strings(duplicates)
		return nil, fmt.Errorf("REGULATION_MODEL_CONTRACT_DUPLICATE: decision tables are stated more than once: %s",
			strings.Join(duplicates, ", "))
	}
	var missing []string
	for _, required := range RequiredTables {
		if _, ok := tables[core.CanonicalID(required)]; !ok {
			missing = append(missing, required)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("REGULATION_MODEL_CONTRACT_MISSING: the Workspace states no decision table for %s",
			strings.Join(missing, ", "))
	}
	return &Model{Root: root, Loaded: loaded, tables: tables}, nil
}

// MissingRules names the required governance rules the loaded model does not
// state. The list is sorted, so a report is stable.
func (m *Model) MissingRules() []string {
	declared := map[core.CanonicalID]bool{}
	for _, namespace := range m.Loaded.World.Semantics {
		for _, rule := range namespace.Validations {
			declared[rule.ID] = true
		}
	}
	var missing []string
	for _, required := range RequiredRules {
		if !declared[core.CanonicalID(required)] {
			missing = append(missing, required)
		}
	}
	sort.Strings(missing)
	return missing
}

// DeclaredSubjects maps every model subject this reference can resolve to the
// kind of thing it is. Impact analysis uses it to tell a resolved binding from
// an unresolved one, and never guesses the kind from an identifier's spelling.
func (m *Model) DeclaredSubjects() map[string]string {
	subjects := map[string]string{}
	for _, namespace := range m.Loaded.World.Semantics {
		if namespace.ID != "" {
			subjects[string(namespace.ID)] = "namespace"
		}
		for _, data := range namespace.Data {
			subjects[string(data.ID)] = "data"
			for _, attribute := range data.Attributes {
				subjects[string(attribute.ID)] = "attribute"
			}
			for _, relation := range data.Relations {
				subjects[string(relation.ID)] = "relation"
			}
		}
		for _, rule := range namespace.Validations {
			subjects[string(rule.ID)] = "rule"
		}
		for _, operator := range namespace.Operators {
			subjects[string(operator.ID)] = "operator"
		}
	}
	for _, table := range m.Loaded.DecisionTables {
		subjects[string(table.Operator)] = "decision"
	}
	for _, application := range m.Loaded.World.Applications {
		subjects[string(application.ID)] = "application"
		for _, pattern := range application.Patterns {
			subjects[string(pattern.ID)] = "pattern"
		}
	}
	return subjects
}

// Decide applies one of the model's decision tables to one record. The record
// must state a value for every input the table reads; this reference builds
// complete records from derived facts, so a not-fetched input is a refusal
// here, not an undecided answer.
func (m *Model) Decide(operator string, record map[string]workspace.DecisionInputValue) (DecisionAnswer, workspace.DecisionTable, error) {
	table, ok := m.tables[core.CanonicalID(operator)]
	if !ok {
		return DecisionAnswer{}, workspace.DecisionTable{}, fmt.Errorf("REGULATION_DECISION_NOT_DECLARED: the Workspace states no decision table for %s; it states: %s",
			operator, strings.Join(m.tableNames(), ", "))
	}
	inference, err := workspace.ApplyDecisionTable(table, workspace.DecisionRecord(record))
	if err != nil {
		return DecisionAnswer{}, table, fmt.Errorf("REGULATION_DECISION_FAILED: %s: %w", operator, err)
	}
	answer := DecisionAnswer{
		Operator: operator,
		Outcome:  string(inference.Outcome),
		Row:      inference.Row,
		Answer:   UnquoteAnswer(inference.Answer),
		Rows:     inference.Rows,
		Missing:  inference.Missing,
		Unread:   inference.Unread,
	}
	for _, reason := range inference.Reasons {
		entry := DecisionReason{Row: reason.Row, Applies: reason.Applies}
		for _, condition := range reason.Conditions {
			entry.Conditions = append(entry.Conditions, DecisionCondition{
				Input: condition.Input, Stated: condition.Stated,
				Held: condition.Held, Matched: condition.Matched,
			})
		}
		answer.Reasons = append(answer.Reasons, entry)
	}
	return answer, table, nil
}

func (m *Model) tableNames() []string {
	names := make([]string, 0, len(m.tables))
	for name := range m.tables {
		names = append(names, string(name))
	}
	sort.Strings(names)
	return names
}

// UnquoteAnswer reads an answer the way the table writes it: a text answer in
// double quotes, a number or truth as written.
func UnquoteAnswer(answer string) string {
	trimmed := strings.TrimSpace(answer)
	if len(trimmed) >= 2 && strings.HasPrefix(trimmed, `"`) && strings.HasSuffix(trimmed, `"`) {
		return trimmed[1 : len(trimmed)-1]
	}
	return trimmed
}

// TruthValue builds a present truth input.
func TruthValue(value bool) workspace.DecisionInputValue {
	return workspace.DecisionInputValue{State: workspace.DecisionValuePresent, Truth: value}
}

// TextValue builds a present text input.
func TextValue(value string) workspace.DecisionInputValue {
	return workspace.DecisionInputValue{State: workspace.DecisionValuePresent, Text: value}
}

// SourceValidation is the read-only result of running the product's Workspace
// validation. It is the preflight's independent check of the model itself:
// syntax, reference resolution, examples and decision-table analysis.
type SourceValidation struct {
	OK               bool     `json:"ok"`
	Incomplete       bool     `json:"incomplete"`
	WorldFingerprint string   `json:"worldFingerprint,omitempty"`
	Errors           []string `json:"errors,omitempty"`
	Warnings         []string `json:"warnings,omitempty"`
}

// ValidateSources runs the product's validation on the Workspace. The
// reference does not implement a second source validator.
func ValidateSources(root string) (SourceValidation, error) {
	result, err := operations.ValidateWorkspace(root)
	if err != nil {
		return SourceValidation{}, err
	}
	report := operations.WorkspaceValidationReportFrom(result)
	summary := SourceValidation{
		OK:               report.OK,
		Incomplete:       result.InspectionIncomplete || report.Incomplete != nil,
		WorldFingerprint: report.WorldFingerprint,
	}
	for _, item := range report.Diagnostics {
		location := "<workspace>"
		if len(item.Sources) > 0 {
			source := item.Sources[0]
			location = fmt.Sprintf("%s:%d:%d", source.ArtifactPath, source.Range.Start.Line, source.Range.Start.Column)
		}
		message := fmt.Sprintf("%s\t%s\t%s", location, item.Diagnostic.Code, item.Diagnostic.Message)
		if string(item.Diagnostic.Severity) == "error" {
			summary.Errors = append(summary.Errors, message)
		} else {
			summary.Warnings = append(summary.Warnings, message)
		}
	}
	return summary, nil
}
