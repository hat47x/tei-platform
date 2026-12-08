package operations

import (
	"fmt"
	"sort"

	"tei/internal/core"
	"tei/internal/ir"
)

// ApplicationScreenSchemaVersion identifies the read model that composes several
// operation forms into one application screen. It is the level above a single
// operation: placement, grouping and navigation between operations of the same
// application.
const ApplicationScreenSchemaVersion = "tei.operations.application-screen/v0"

// ApplicationScreen is what a screen needs to place every operation of one
// application. Each screen is built only from operation forms, so a screen never
// carries a control, a label or an outcome that no operation contract states.
type ApplicationScreen struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	Application   string `json:"application"`
	// Screens are per target Data, in target order. A Data with list/create/
	// update operations becomes one maintenance screen; a Data that only a
	// collection save names becomes a collection screen.
	Screens []DataScreen `json:"screens"`
	// Unplaced lists operations that no screen places, with the reason. An
	// operation the composition cannot place must be visible, not silently
	// dropped.
	Unplaced []ScreenGap `json:"unplaced,omitempty"`
	// Navigation is the transition graph the screens can offer: from a list to
	// the record it lists, and from a record to its detail set.
	Navigation      []ScreenTransition `json:"navigation,omitempty"`
	AuthorityLimits []string           `json:"authorityLimits"`
}

// DataScreen is the set of operations placed for one target Data.
type DataScreen struct {
	Target core.CanonicalID `json:"target"`
	// Title is the reader-facing name taken from the Data's symbol.
	Title string `json:"title"`
	// Kind is maintenance, collection, or read-only. It is decided by which
	// operations exist, not by a preference.
	Kind string `json:"kind"`
	// Operations are the screen's forms, in a fixed order: list, read, create,
	// update, save_collection. A missing kind is absent, never empty.
	Operations []ScreenOperation `json:"operations"`
}

// ScreenOperation is one operation placed on a screen.
type ScreenOperation struct {
	ID      string        `json:"id"`
	Kind    string        `json:"kind"`
	Form    OperationForm `json:"form"`
	Binding string        `json:"binding,omitempty"`
}

// ScreenTransition names one move a screen may offer.
type ScreenTransition struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

// ScreenGap records an operation the composition could not place.
type ScreenGap struct {
	Operation string `json:"operation"`
	Kind      string `json:"kind"`
	Reason    string `json:"reason"`
}

// screenOrder fixes the vertical order of a maintenance screen. It is a fixed
// list so the screen does not depend on map iteration or derivation order.
var screenOrder = []string{"list", "read", "create", "update", "save_collection"}

// BuildApplicationScreen composes every derived operation of one application into
// screens. Operations are grouped by target Data; each group is placed in a fixed
// order; the navigation graph is derived from the same grouping.
func BuildApplicationScreen(world ir.World, applicationID core.CanonicalID) (ApplicationScreen, error) {
	// A mistyped but syntactically valid application ID must not appear as a
	// successful empty screen. Distinguish "unknown Application" from a known
	// Application that genuinely derives no operations.
	found := false
	for _, app := range world.Applications {
		if app.ID == applicationID {
			found = true
			break
		}
	}
	if !found {
		return ApplicationScreen{}, fmt.Errorf("application %s is not declared in this World", applicationID)
	}
	surface := DeriveOperationSurface(world, string(applicationID))
	out := ApplicationScreen{
		SchemaVersion: ApplicationScreenSchemaVersion,
		Effect:        "read-only",
		Application:   string(applicationID),
		Screens:       []DataScreen{},
		AuthorityLimits: []string{
			"screen-is-composed-from-operation-forms-only",
			"screen-is-not-execution-authority",
			"placement-does-not-create-an-operation",
		},
	}

	// Group by target Data.
	byTarget := map[core.CanonicalID][]Operation{}
	var targets []core.CanonicalID
	for _, operation := range surface.Operations {
		target := core.CanonicalID(operation.Target)
		if _, seen := byTarget[target]; !seen {
			targets = append(targets, target)
		}
		byTarget[target] = append(byTarget[target], operation)
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i] < targets[j] })

	symbols := dataSymbols(world)
	for _, target := range targets {
		operations := byTarget[target]
		screen := DataScreen{
			Target: target,
			Title:  symbols[target],
		}
		if screen.Title == "" {
			screen.Title = string(target)
		}
		for _, kind := range screenOrder {
			for _, operation := range operations {
				if operation.Kind != kind {
					continue
				}
				form, err := BuildOperationForm(world, applicationID, core.CanonicalID(operation.ID))
				if err != nil {
					// An operation whose form cannot be derived is not placed; the
					// reason is reported instead of a half-built form.
					out.Unplaced = append(out.Unplaced, ScreenGap{
						Operation: operation.ID,
						Kind:      operation.Kind,
						Reason:    "the operation form could not be derived: " + err.Error(),
					})
					continue
				}
				screen.Operations = append(screen.Operations, ScreenOperation{
					ID:      operation.ID,
					Kind:    operation.Kind,
					Form:    form,
					Binding: operation.Binding,
				})
			}
		}
		// An operation of a kind the fixed order does not name is reported, not
		// dropped: a new kind must be placed deliberately.
		if len(screen.Operations) != len(operations) {
			for _, operation := range operations {
				if !kindInScreenOrder(operation.Kind) {
					out.Unplaced = append(out.Unplaced, ScreenGap{
						Operation: operation.ID,
						Kind:      operation.Kind,
						Reason:    "the screen order does not place this operation kind",
					})
				}
			}
		}
		if len(screen.Operations) == 0 {
			continue
		}
		screen.Kind = screenKind(screen.Operations)
		out.Screens = append(out.Screens, screen)
	}

	out.Navigation = navigationFor(out.Screens)
	sort.Slice(out.Unplaced, func(i, j int) bool { return out.Unplaced[i].Operation < out.Unplaced[j].Operation })
	return out, nil
}

// screenKind decides the screen's shape from the operations it carries.
func screenKind(operations []ScreenOperation) string {
	hasList := false
	hasWrite := false
	hasCollection := false
	for _, operation := range operations {
		switch operation.Kind {
		case "list":
			hasList = true
		case "create", "update":
			hasWrite = true
		case "save_collection":
			hasCollection = true
		}
	}
	switch {
	case hasCollection:
		return "collection"
	case hasWrite:
		return "maintenance"
	case hasList:
		return "read-only"
	default:
		return "record"
	}
}

func kindInScreenOrder(kind string) bool {
	for _, ordered := range screenOrder {
		if ordered == kind {
			return true
		}
	}
	return false
}

// navigationFor derives the moves a set of screens can offer. The list of a Data
// leads to that Data's record; a record leads to the collection screen of any
// Data whose collection save names it.
func navigationFor(screens []DataScreen) []ScreenTransition {
	var out []ScreenTransition
	for _, screen := range screens {
		var listID, recordID string
		for _, operation := range screen.Operations {
			switch operation.Kind {
			case "list":
				listID = operation.ID
			case "read":
				recordID = operation.ID
			}
		}
		if listID != "" && recordID != "" {
			out = append(out, ScreenTransition{
				From:  listID,
				To:    recordID,
				Kind:  "list-to-record",
				Label: screen.Title + "を一つ開く",
			})
		}
	}
	// A collection screen is reachable from the header record when both exist.
	recordByTarget := map[core.CanonicalID]string{}
	for _, screen := range screens {
		for _, operation := range screen.Operations {
			if operation.Kind == "read" {
				recordByTarget[screen.Target] = operation.ID
			}
		}
	}
	for _, screen := range screens {
		if screen.Kind != "collection" {
			continue
		}
		for _, operation := range screen.Operations {
			if operation.Kind != "save_collection" || operation.Form.DetailSet == nil {
				continue
			}
			// The collection screen replaces the detail rows of the target Data,
			// so it is reached from the record screen of that same target.
			if recordID, ok := recordByTarget[core.CanonicalID(operation.Form.Target)]; ok {
				out = append(out, ScreenTransition{
					From:  recordID,
					To:    operation.ID,
					Kind:  "record-to-collection",
					Label: screen.Title + "の詳細を保存する",
				})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].To < out[j].To
	})
	return out
}

// dataSymbols reads the reader-facing name of each Data once.
func dataSymbols(world ir.World) map[core.CanonicalID]string {
	out := map[core.CanonicalID]string{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			if _, exists := out[data.ID]; exists {
				continue
			}
			if data.Symbol != "" {
				out[data.ID] = data.Symbol
			}
		}
	}
	return out
}
