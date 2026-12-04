package threeelement

import (
	"fmt"
	"sort"
	"strings"
)

// CRUDTable is one row of a generated CRUD table.
type CRUDTable struct {
	FunctionID              string `json:"functionId"`
	FunctionName            string `json:"functionName"`
	DataID                  string `json:"dataId"`
	DataName                string `json:"dataName"`
	Create                  bool   `json:"create"`
	Read                    bool   `json:"read"`
	Update                  bool   `json:"update"`
	Delete                  bool   `json:"delete"`
	Source                  string `json:"source,omitempty"`
	ConflictingDeclarations bool   `json:"conflictingDeclarations,omitempty"`
	// DerivedOperations keeps the Function.Operations intent that an explicit
	// CRUDDefinition replaced, so the two qualifications stay distinguishable.
	DerivedOperations string `json:"derivedOperations,omitempty"`
}

// GenerateCRUDTable derives a deterministic, read-only CRUD table.
// It includes declared Function/Data pairs even when the Function has no
// Operations. ConflictingDeclarations is a review flag, not Owner acceptance.
func GenerateCRUDTable(model ThreeElementModel) []CRUDTable {
	dataByID, fnByID, _ := model.Index()
	type pair struct{ fn, data string }
	explicit := map[pair]CRUDDefinition{}
	for _, crud := range model.CRUDDefinitions {
		explicit[pair{crud.FunctionID, crud.DataID}] = crud
	}
	conflicting := conflictingCRUDPairs(model)
	derived := derivedOperationsByPair(model)
	// The review flag and the overridden intent are keyed to the pair, not to
	// whichever declaration happened to be read last. Reordering the source
	// must not make a disagreement disappear from the projected cell.
	opposing := map[[2]string]bool{}
	for _, pair := range model.OpposingCRUDPairs() {
		opposing[pair] = true
	}
	seen := map[pair]bool{}
	var rows []CRUDTable
	for _, fn := range model.FunctionElements {
		for _, op := range fn.Operations {
			key := pair{fn.ID, op.DataID}
			if seen[key] {
				continue // One Function/Data cell even if several operations mention it.
			}
			row := CRUDTable{
				FunctionID:              fn.ID,
				FunctionName:            fn.Name,
				DataID:                  op.DataID,
				DataName:                dataByID[op.DataID].Name,
				Source:                  CRUDSourceDerived,
				ConflictingDeclarations: conflicting[[2]string{fn.ID, op.DataID}],
			}
			if crud, ok := explicit[key]; ok {
				row.Create = crud.Create
				row.Read = crud.Read
				row.Update = crud.Update
				row.Delete = crud.Delete
				row.Source = crud.Source
				// Precedence here is a projection convention, not an Owner
				// decision. Whenever the derived intent differs at all, keep it
				// readable instead of letting the override erase a source fact.
				// The review flag stays reserved for true mutual opposition so
				// a refinement (one side is a subset) is not rejected outright.
				if intent := derived[[2]string{fn.ID, op.DataID}]; intent != operationsForCRUD(crud) {
					row.DerivedOperations = intent
				}
				if opposing[[2]string{fn.ID, op.DataID}] {
					row.ConflictingDeclarations = true
				}
			} else {
				// Preserve the full declared intent for this pair, not just the
				// first FunctionOperation encountered in the source.
				for _, ch := range derived[[2]string{fn.ID, op.DataID}] {
					switch ch {
					case 'C':
						row.Create = true
					case 'R':
						row.Read = true
					case 'U':
						row.Update = true
					case 'D':
						row.Delete = true
					}
				}
			}
			rows = append(rows, row)
			seen[key] = true
		}
	}
	// Explicit definitions are a source of model facts in their own right.
	// If a pair is absent from Function.Operations, do not silently drop it.
	// Contradictions must still be separately reviewed (not last-wins proof).
	for _, declared := range model.CRUDDefinitions {
		key := pair{declared.FunctionID, declared.DataID}
		if seen[key] {
			continue
		}
		seen[key] = true
		crud := explicit[key]
		rows = append(rows, CRUDTable{
			FunctionID:              crud.FunctionID,
			FunctionName:            fnByID[crud.FunctionID].Name,
			DataID:                  crud.DataID,
			DataName:                dataByID[crud.DataID].Name,
			Create:                  crud.Create,
			Read:                    crud.Read,
			Update:                  crud.Update,
			Delete:                  crud.Delete,
			Source:                  crud.Source,
			ConflictingDeclarations: conflicting[[2]string{crud.FunctionID, crud.DataID}],
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].FunctionID != rows[j].FunctionID {
			return rows[i].FunctionID < rows[j].FunctionID
		}
		return rows[i].DataID < rows[j].DataID
	})
	return rows
}

// BusinessFunctionCrossReference describes Business→Function mappings.
type BusinessFunctionCrossReference struct {
	BusinessID   string `json:"businessId"`
	BusinessName string `json:"businessName"`
	ActivityID   string `json:"activityId"`
	ActivityName string `json:"activityName"`
	FunctionID   string `json:"functionId"`
	FunctionName string `json:"functionName"`
}

// FunctionDataCrossReference describes Function→Data mappings.
type FunctionDataCrossReference struct {
	FunctionID              string `json:"functionId"`
	FunctionName            string `json:"functionName"`
	DataID                  string `json:"dataId"`
	DataName                string `json:"dataName"`
	Operations              string `json:"operations"`
	Source                  string `json:"source,omitempty"`
	ConflictingDeclarations bool   `json:"conflictingDeclarations,omitempty"`
	// DerivedOperations is the Function.Operations intent for the same pair
	// when it differs from the explicit declaration that took precedence.
	DerivedOperations string `json:"derivedOperations,omitempty"`
}

// GenerateBusinessFunctionCrossReference derives Business→Function mappings.
func GenerateBusinessFunctionCrossReference(model ThreeElementModel) []BusinessFunctionCrossReference {
	_, fnByID, _ := model.Index()
	var out []BusinessFunctionCrossReference
	for _, bus := range model.BusinessElements {
		for _, act := range bus.Activities {
			for _, fid := range act.FunctionIDs {
				out = append(out, BusinessFunctionCrossReference{
					BusinessID:   bus.ID,
					BusinessName: bus.Name,
					ActivityID:   act.ID,
					ActivityName: act.Name,
					FunctionID:   fid,
					FunctionName: fnByID[fid].Name,
				})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].BusinessID != out[j].BusinessID {
			return out[i].BusinessID < out[j].BusinessID
		}
		if out[i].ActivityID != out[j].ActivityID {
			return out[i].ActivityID < out[j].ActivityID
		}
		return out[i].FunctionID < out[j].FunctionID
	})
	return out
}

// GenerateFunctionDataCrossReference derives Function→Data mappings including
// explicit-only CRUD pairs. It does not reclassify conflicting declarations.
func GenerateFunctionDataCrossReference(model ThreeElementModel) []FunctionDataCrossReference {
	dataByID, fnByID, _ := model.Index()
	type pair struct{ fn, data string }
	explicit := map[pair]CRUDDefinition{}
	for _, crud := range model.CRUDDefinitions {
		explicit[pair{crud.FunctionID, crud.DataID}] = crud
	}
	conflicting := conflictingCRUDPairs(model)
	derived := derivedOperationsByPair(model)
	opposing := map[[2]string]bool{}
	for _, pair := range model.OpposingCRUDPairs() {
		opposing[pair] = true
	}
	seen := map[pair]bool{}
	var out []FunctionDataCrossReference
	for _, fn := range model.FunctionElements {
		for _, op := range fn.Operations {
			key := pair{fn.ID, op.DataID}
			if seen[key] {
				continue
			}
			seen[key] = true
			row := FunctionDataCrossReference{
				FunctionID:              fn.ID,
				FunctionName:            fn.Name,
				DataID:                  op.DataID,
				DataName:                dataByID[op.DataID].Name,
				Operations:              derived[[2]string{fn.ID, op.DataID}],
				Source:                  CRUDSourceDerived,
				ConflictingDeclarations: conflicting[[2]string{fn.ID, op.DataID}],
			}
			if crud, ok := explicit[key]; ok {
				row.Operations = operationsForCRUD(crud)
				row.Source = crud.Source
				if intent := derived[[2]string{fn.ID, op.DataID}]; intent != row.Operations {
					row.DerivedOperations = intent
				}
				if opposing[[2]string{fn.ID, op.DataID}] {
					row.ConflictingDeclarations = true
				}
			}
			out = append(out, row)
		}
	}
	for _, declared := range model.CRUDDefinitions {
		key := pair{declared.FunctionID, declared.DataID}
		if seen[key] {
			continue
		}
		seen[key] = true
		crud := explicit[key]
		out = append(out, FunctionDataCrossReference{
			FunctionID:              crud.FunctionID,
			FunctionName:            fnByID[crud.FunctionID].Name,
			DataID:                  crud.DataID,
			DataName:                dataByID[crud.DataID].Name,
			Operations:              operationsForCRUD(crud),
			Source:                  crud.Source,
			ConflictingDeclarations: conflicting[[2]string{crud.FunctionID, crud.DataID}],
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FunctionID != out[j].FunctionID {
			return out[i].FunctionID < out[j].FunctionID
		}
		return out[i].DataID < out[j].DataID
	})
	return out
}

// conflictingCRUDPairs flags an ambiguous projection without making a
// structural severity or business-meaning decision.
func conflictingCRUDPairs(model ThreeElementModel) map[[2]string]bool {
	conflicting := map[[2]string]bool{}
	for _, crud := range model.ContradictoryCRUDs() {
		conflicting[[2]string{crud.FunctionID, crud.DataID}] = true
	}
	return conflicting
}

func operationsForCRUD(crud CRUDDefinition) string {
	var ops []string
	if crud.Create {
		ops = append(ops, "C")
	}
	if crud.Read {
		ops = append(ops, "R")
	}
	if crud.Update {
		ops = append(ops, "U")
	}
	if crud.Delete {
		ops = append(ops, "D")
	}
	return strings.Join(ops, "")
}

// normalizeOperations canonicalises an operation letter set to C,R,U,D order,
// ignoring repeats and case so two spellings of the same intent compare equal.
func normalizeOperations(raw string) string {
	var create, read, update, del bool
	for _, ch := range strings.ToUpper(raw) {
		switch ch {
		case 'C':
			create = true
		case 'R':
			read = true
		case 'U':
			update = true
		case 'D':
			del = true
		}
	}
	return operationsForCRUD(CRUDDefinition{Create: create, Read: read, Update: update, Delete: del})
}

// explicitCRUDFor returns the explicit declaration for one Function/Data pair.
func explicitCRUDFor(model ThreeElementModel, functionID, dataID string) (CRUDDefinition, bool) {
	for _, crud := range model.CRUDDefinitions {
		if crud.FunctionID == functionID && crud.DataID == dataID {
			return crud, true
		}
	}
	return CRUDDefinition{}, false
}

// derivedOperationsByPair unions the Function.Operations intent per
// Function/Data pair. A pair absent from Operations has no derived intent and
// therefore cannot oppose an explicit definition.
func derivedOperationsByPair(model ThreeElementModel) map[[2]string]string {
	type pair struct{ fn, data string }
	raw := map[pair]string{}
	for _, fn := range model.FunctionElements {
		for _, op := range fn.Operations {
			key := pair{fn.ID, op.DataID}
			raw[key] += strings.ToUpper(op.Operations)
		}
	}
	out := map[[2]string]string{}
	for key, value := range raw {
		out[[2]string{key.fn, key.data}] = normalizeOperations(value)
	}
	return out
}

// CRUDGap reports CRUD cells that are expected but absent.
type CRUDGap struct {
	FunctionID   string `json:"functionId"`
	FunctionName string `json:"functionName"`
	DataID       string `json:"dataId"`
	DataName     string `json:"dataName"`
	Missing      string `json:"missing"` // subset of CRUD
	Message      string `json:"message"`
}

// GenerateCRUDGaps finds missing CRUD operations based on declared cross-references.
//
// Two kinds of gap are reported, and they are different facts:
//
//   - "CRUD": a function-to-data cross-reference declares a relationship but no
//     CRUD definition covers that pair at all.
//   - a subset of "R"/"C"/"U"/"D": a CRUD definition exists, but the operation
//     the cross-reference implies is not declared on it.
//
// The second kind used to be computed and discarded (the slice was assigned to
// `_`), so a definition with read:false was silently treated as covered. Only R
// is derived here: C/U/D need to know whether the function is meant to write,
// which this model does not state, so inferring them from a reference would
// invent a gap. Reporting R is safe because a function that reads no data cannot
// be the reader side of a declared function-to-data reference.
func GenerateCRUDGaps(model ThreeElementModel) []CRUDGap {
	// A non-nil empty slice is what the projection promises: an absent array would
	// encode "the comparison did not run", while an empty one says it ran and found
	// no declared gap (#7003).
	gaps := []CRUDGap{}
	dataByID, fnByID, _ := model.Index()

	// Build explicit CRUD lookup.
	type pair struct{ fn, data string }
	crudMap := map[pair]CRUDDefinition{}
	for _, crud := range model.CRUDDefinitions {
		crudMap[pair{crud.FunctionID, crud.DataID}] = crud
	}

	for _, ref := range model.CrossReferences {
		if ref.Kind != "function-to-data" {
			continue
		}
		fn := fnByID[ref.FromID]
		data := dataByID[ref.ToID]
		if fn.ID == "" || data.ID == "" {
			continue
		}
		key := pair{fn.ID, data.ID}
		crud, ok := crudMap[key]
		if !ok {
			// If no CRUD exists at all for a declared function-to-data relation, flag it.
			gaps = append(gaps, CRUDGap{
				FunctionID:   fn.ID,
				FunctionName: fn.Name,
				DataID:       data.ID,
				DataName:     data.Name,
				Missing:      "CRUD",
				Message:      fmt.Sprintf("cross-reference %q links function %q to data %q but no CRUD definition exists", ref.ID, fn.ID, data.ID),
			})
			continue
		}
		// A definition that exists but declares no read cannot satisfy a
		// function-to-data reference. Report the cell rather than the whole
		// CRUD, so a caller can tell "one direction is missing" from "nothing
		// is declared".
		if !crud.Read {
			gaps = append(gaps, CRUDGap{
				FunctionID:   fn.ID,
				FunctionName: fn.Name,
				DataID:       data.ID,
				DataName:     data.Name,
				Missing:      "R",
				Message:      fmt.Sprintf("cross-reference %q links function %q to data %q but CRUD %q declares no read", ref.ID, fn.ID, data.ID, crud.ID),
			})
		}
	}

	sort.Slice(gaps, func(i, j int) bool {
		if gaps[i].FunctionID != gaps[j].FunctionID {
			return gaps[i].FunctionID < gaps[j].FunctionID
		}
		return gaps[i].DataID < gaps[j].DataID
	})
	return gaps
}
