package realization

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/query"
)

// validateContractQueryInputMappings checks that every Contract input has
// exactly one physical parameter and that no two inputs share one parameter.
//
// This is the single copy of the rule. The SQL, stored procedure and database
// function forms all call it, so a change here changes every form together and
// no form can silently grow a looser or stricter rule.
func validateContractQueryInputMappings(kind, identity string, mappings []ContractQueryInputParameterMapping, contract database.QueryContract) error {
	declaredInputs := make(map[core.LocalName]database.QueryInput, len(contract.Inputs))
	for _, input := range contract.Inputs {
		name, err := core.ParseLocalName(string(input.Name))
		if err != nil {
			return fmt.Errorf("Contract Query %sのinput名 %qを%sへ接続できません: %w", contract.Name, input.Name, kind, err)
		}
		if _, exists := declaredInputs[name]; exists {
			return fmt.Errorf("Contract Query %sのinput %sが重複しています", contract.Name, name)
		}
		declaredInputs[name] = input
	}

	usedInputs := make(map[core.LocalName]struct{}, len(mappings))
	usedParameters := make(map[string]struct{}, len(mappings))
	for _, mapping := range mappings {
		if mapping.Input == "" {
			return fmt.Errorf("%s %sにinput名のないparameter mappingがあります", kind, identity)
		}
		if mapping.Parameter == "" {
			return fmt.Errorf("%s %sのinput %sに物理parameter名がありません", kind, identity, mapping.Input)
		}
		if _, exists := declaredInputs[mapping.Input]; !exists {
			return fmt.Errorf("%s %sがsignatureにないinput %sをparameterへ対応付けています", kind, identity, mapping.Input)
		}
		if mapping.Nullable != declaredInputs[mapping.Input].Nullable {
			return fmt.Errorf("%s %s の input %s の nullable が signature と一致しません", kind, identity, mapping.Input)
		}
		if _, exists := usedInputs[mapping.Input]; exists {
			return fmt.Errorf("%s %sでinput %sのparameter mappingが重複しています", kind, identity, mapping.Input)
		}
		if _, exists := usedParameters[mapping.Parameter]; exists {
			return fmt.Errorf("%s %sで物理parameter %qが重複しています", kind, identity, mapping.Parameter)
		}
		usedInputs[mapping.Input] = struct{}{}
		usedParameters[mapping.Parameter] = struct{}{}
	}
	for input := range declaredInputs {
		if _, exists := usedInputs[input]; !exists {
			return fmt.Errorf("%s %sにinput %sのparameter mappingがありません", kind, identity, input)
		}
	}
	return nil
}

// validateContractQueryResultColumns checks that every raw result column is
// named, maps to one Semantic attribute, and that no column or attribute is
// used twice. The physical column spellings and the Semantic attributes stay
// separate identities; neither is inferred from the other.
func validateContractQueryResultColumns(kind, identity string, columns []query.ResultColumnMapping) error {
	if len(columns) == 0 {
		return fmt.Errorf("%s %sにresult column mappingがありません", kind, identity)
	}
	usedColumns := make(map[string]struct{}, len(columns))
	usedAttributes := make(map[core.CanonicalID]struct{}, len(columns))
	for _, mapping := range columns {
		if mapping.Column == "" {
			return fmt.Errorf("%s %sに名前のないraw result列があります", kind, identity)
		}
		if mapping.Attribute == "" {
			return fmt.Errorf("%s %sのraw result列 %qにSemantic attributeがありません", kind, identity, mapping.Column)
		}
		if _, exists := usedColumns[mapping.Column]; exists {
			return fmt.Errorf("%s %sでraw result列 %qのmappingが重複しています", kind, identity, mapping.Column)
		}
		if _, exists := usedAttributes[mapping.Attribute]; exists {
			return fmt.Errorf("%s %sでSemantic attribute %sのmappingが重複しています", kind, identity, mapping.Attribute)
		}
		usedColumns[mapping.Column] = struct{}{}
		usedAttributes[mapping.Attribute] = struct{}{}
	}
	return nil
}

// mapContractQueryRuntimeParameters is the single copy of the runtime input
// rule: every mapped input must be present and an explicitly absent (nil) value
// may pass only when the mapping declares nullable. Missing, explicit NULL and
// a value are three different states and are not merged.
func mapContractQueryRuntimeParameters(kind, identity string, mappings []ContractQueryInputParameterMapping, parameters map[string]any) (map[string]any, error) {
	mapped := make(map[string]any, len(mappings))
	usedInputs := make(map[string]struct{}, len(mappings))
	for _, mapping := range mappings {
		input := string(mapping.Input)
		if input == "" || mapping.Parameter == "" {
			return nil, fmt.Errorf("%s %sのparameter mappingが不完全です", kind, identity)
		}
		value, exists := parameters[input]
		if !exists {
			return nil, fmt.Errorf("%s %sへ渡すinput %sのruntime値がありません", kind, identity, input)
		}
		if value == nil && !mapping.Nullable {
			return nil, fmt.Errorf("%s %s の input %s は NULL を受け付けません", kind, identity, input)
		}
		if _, exists := mapped[mapping.Parameter]; exists {
			return nil, fmt.Errorf("%s %sで物理parameter %qへ複数のruntime値を渡そうとしています", kind, identity, mapping.Parameter)
		}
		mapped[mapping.Parameter] = value
		usedInputs[input] = struct{}{}
	}
	for input := range parameters {
		if _, exists := usedInputs[input]; !exists {
			return nil, fmt.Errorf("%s %sにruntime input %sのparameter mappingがありません", kind, identity, input)
		}
	}
	return mapped, nil
}
