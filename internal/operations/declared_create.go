package operations

import (
	"errors"
	"fmt"

	"tei/internal/core"
	"tei/internal/ir"
)

// ErrNotACreate is what DeriveDeclaredCreate returns for any other operation.
var ErrNotACreate = errors.New("the operation is not a create")

// DeclaredCreate is the one-row create an application declares for HTTP, read
// from its `bind http-api` command and the record pattern that runs it.
type DeclaredCreate struct {
	Operation                        string
	Application, Pattern, Capability core.CanonicalID
	Data                             core.CanonicalID
	Route                            string
}

// DeriveDeclaredCreate derives the declared create of operationID.
func DeriveDeclaredCreate(world ir.World, applicationID, operationID core.CanonicalID) (DeclaredCreate, error) {
	api, err := BuildOperationAPI(world, applicationID, operationID)
	if err != nil {
		return DeclaredCreate{}, err
	}
	op := api.XTeiOperation
	if op.Kind != "create" {
		return DeclaredCreate{}, fmt.Errorf("%w: %s is a %s", ErrNotACreate, operationID, op.Kind)
	}
	if op.Binding == "" {
		return DeclaredCreate{}, fmt.Errorf("operation %s has no bound Capability", operationID)
	}
	route, err := declaredPostRoute(api, operationID)
	if err != nil {
		return DeclaredCreate{}, err
	}
	pattern, _, err := recordPatternRunning(world, applicationID, operationID, op)
	if err != nil {
		return DeclaredCreate{}, err
	}
	return DeclaredCreate{
		Operation: api.Operation, Application: applicationID, Pattern: core.CanonicalID(pattern),
		Capability: core.CanonicalID(op.Binding), Data: op.Target, Route: route,
	}, nil
}
