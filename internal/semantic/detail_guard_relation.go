package semantic

import "fmt"

// GuardedDetailRelation returns the detail set that `detailGuard digest` compares
// when a capability updates only the header Data. The capability names no
// relation, so the header must declare exactly one to-many relation; choosing
// among several would guard a set nobody named.
func GuardedDetailRelation(header Data) (Relation, error) {
	var found []Relation
	for _, relation := range header.Relations {
		if relation.Cardinality == CardinalityMany {
			found = append(found, relation)
		}
	}
	if len(found) != 1 {
		return Relation{}, fmt.Errorf("detailGuard digest on an update of %s needs exactly one to-many relation to compare, but it declares %d", header.ID, len(found))
	}
	return found[0], nil
}
