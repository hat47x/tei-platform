package semantic

import "fmt"

// OperatorInputNameCollision locates a repeated name in an explicit operator
// signature. Both indices are zero-based positions in Operator.Inputs.
type OperatorInputNameCollision struct {
	Name                  string
	FirstIndex, NextIndex int
}

func (c OperatorInputNameCollision) String() string {
	return fmt.Sprintf("input %q is declared at both inputs[%d] and inputs[%d]; declare it only once",
		c.Name, c.FirstIndex, c.NextIndex)
}

// OperatorInputNameCollisions returns each repeated explicit name in declaration
// order. An empty name denotes "value" as it does for operator readers; legacy
// single-input contracts have no explicit signature to check.
func OperatorInputNameCollisions(inputs []OperatorInputDeclaration) []OperatorInputNameCollision {
	if len(inputs) < 2 {
		return nil
	}
	first := make(map[string]int, len(inputs))
	var collisions []OperatorInputNameCollision
	for i, input := range inputs {
		name := input.Name
		if name == "" {
			name = "value"
		}
		if index, repeated := first[name]; repeated {
			collisions = append(collisions, OperatorInputNameCollision{Name: name, FirstIndex: index, NextIndex: i})
			continue
		}
		first[name] = i
	}
	return collisions
}
