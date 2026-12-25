package command

import (
	"errors"
	"testing"

	"tei/internal/database"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

func TestDSH09ProbeReadOnlyAliasStillRefusesCommand(t *testing.T) {
	loaded, err := workspace.Load("../../reference/standard-crud/workspace")
	if err != nil {
		t.Fatal(err)
	}
	world := loaded.World
	for i := range world.Applications {
		if world.Applications[i].ID != "ledger" {
			continue
		}
		for j := range world.Applications[i].Databases {
			if world.Applications[i].Databases[j].Alias == "archive" {
				world.Applications[i].Databases[j].Access = database.AccessRead
			}
		}
	}
	request := Request{Application: "ledger", Capability: "sales.order.cancel"}
	err = checkDatasourceAccess(world, request, &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"})
	var executionError *ExecutionError
	if !errors.As(err, &executionError) || executionError.Code != "COMMAND_DATASOURCE_READ_ONLY" {
		t.Fatalf("read-only archive with a unique read-write writer was not refused by the Command guard: %v", err)
	}
	t.Logf("real standard-crud copy with archive access=read: %s", executionError.Message)
}
