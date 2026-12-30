package operations

import (
	"fmt"
	"slices"
	"strings"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/environment"
	"tei/internal/ir"
)

// SelectUpdateWriter projects the World for one standard HTTP update. The
// composition supplies environment/alias/mapping, never the HTTP caller.
// The returned view shares immutable declarations with world. A deployment
// still has to verify the actual PostgreSQL session before applying effects.
func SelectUpdateWriter(world ir.World, appID, opID core.CanonicalID, writer string) (ir.World, error) {
	parts := strings.Split(writer, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return ir.World{}, fmt.Errorf("update writer requires environment/alias/mapping")
	}
	appIndex, err := uniqueWriterIndex(world.Applications, "application", func(a application.Application) bool {
		return a.ID == appID
	})
	if err != nil {
		return ir.World{}, err
	}
	app := world.Applications[appIndex]
	ai, err := uniqueWriterIndex(app.Databases, "application database alias", func(a application.DatabaseRequirement) bool {
		return string(a.Alias) == parts[1]
	})
	if err != nil {
		return ir.World{}, err
	}
	alias := app.Databases[ai]
	if alias.Access != database.AccessReadWrite && alias.Access != database.AccessWrite {
		return ir.World{}, fmt.Errorf("database alias %s does not allow writes", alias.Alias)
	}
	mi, err := uniqueWriterIndex(world.Persistence, "persistence mapping", func(m persistence.Mapping) bool {
		return string(m.ID) == parts[2]
	})
	if err != nil {
		return ir.World{}, err
	}
	mapping := world.Persistence[mi]
	if mapping.Database == "" || mapping.Database != alias.TargetDatabase ||
		mapping.SemanticData == "" || operationID(appID, "update", mapping.SemanticData) != string(opID) {
		return ir.World{}, fmt.Errorf("mapping %s does not select the standard update %s through alias %s", mapping.ID, opID, alias.Alias)
	}
	if err := checkWriterBinding(world, appID, alias, core.CanonicalID(parts[0])); err != nil {
		return ir.World{}, err
	}

	// The Command key lookup and Store construction must see the same mapping.
	// Keep other Data in this database for relation checks.
	world.Applications = slices.Clone(world.Applications)
	world.Applications[appIndex].Databases = []application.DatabaseRequirement{alias}
	var selected []persistence.Mapping
	for _, m := range world.Persistence {
		if m.Database == mapping.Database && (m.SemanticData != mapping.SemanticData || m.ID == mapping.ID) {
			selected = append(selected, m)
		}
	}
	world.Persistence = selected
	if _, err := DeriveDeclaredUpdate(world, appID, opID); err != nil {
		return ir.World{}, err
	}
	return world, nil
}

func checkWriterBinding(world ir.World, appID core.CanonicalID, alias application.DatabaseRequirement, envID core.CanonicalID) error {
	ei, err := uniqueWriterIndex(world.Environments, "environment", func(e environment.Environment) bool {
		return e.ID == envID
	})
	if err != nil {
		return err
	}
	env := world.Environments[ei]
	bi, err := uniqueWriterIndex(env.Bindings, "database binding", func(b environment.ApplicationDatabaseBinding) bool {
		return b.Application == appID && b.Alias == alias.Alias
	})
	if err != nil {
		return err
	}
	binding := env.Bindings[bi]
	ii, err := uniqueWriterIndex(env.Instances, "database instance", func(i environment.DatabaseInstance) bool {
		return i.ID != "" && i.ID == binding.Instance
	})
	if err != nil {
		return err
	}
	instance := env.Instances[ii]
	if instance.Definition != alias.TargetDatabase || instance.Provider != environment.ProviderPostgres {
		return fmt.Errorf("instance %s must realize %s on PostgreSQL", instance.ID, alias.TargetDatabase)
	}
	return nil
}

func uniqueWriterIndex[T any](items []T, name string, matches func(T) bool) (int, error) {
	found := -1
	for i, item := range items {
		if matches(item) {
			if found >= 0 {
				return -1, fmt.Errorf("ambiguous update writer %s", name)
			}
			found = i
		}
	}
	if found < 0 {
		return -1, fmt.Errorf("no matching update writer %s", name)
	}
	return found, nil
}
