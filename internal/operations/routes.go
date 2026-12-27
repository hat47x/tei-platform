package operations

import (
	"sort"
	"strings"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
)

// A mapping can be reached through several aliases, each with its own binding.
// Count declared paths before testing keys or capabilities. A broken candidate
// must never select another database by elimination.
type operationRoute struct {
	alias   application.DatabaseRequirement
	mapping persistence.Mapping
}

type dataRoutes struct {
	data                  core.CanonicalID
	all, readers, writers []operationRoute
}

func applicationRoutes(world ir.World, app application.Application) []dataRoutes {
	byData := map[core.CanonicalID]int{}
	var groups []dataRoutes
	aliases := append([]application.DatabaseRequirement(nil), app.Databases...)
	sort.Slice(aliases, func(i, j int) bool { return aliases[i].Alias < aliases[j].Alias })
	for _, alias := range aliases {
		for _, m := range persistenceForDatabase(world.Persistence, alias.TargetDatabase) {
			id := m.SemanticData
			i, ok := byData[id]
			if !ok {
				i = len(groups)
				byData[id] = i
				groups = append(groups, dataRoutes{data: id})
			}
			g := &groups[i]
			r := operationRoute{alias, m}
			g.all = append(g.all, r)
			if alias.Access != database.AccessWrite {
				g.readers = append(g.readers, r)
			}
			if alias.Access != database.AccessRead {
				g.writers = append(g.writers, r)
			}
		}
	}
	return groups
}

func routeNames(routes []operationRoute) string {
	names := make([]string, len(routes))
	for i, r := range routes {
		names[i] = string(r.alias.Alias) + " -> " + string(r.mapping.ID)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

func (g dataRoutes) basis() string {
	if len(g.all) == 1 {
		r := g.all[0]
		return "derived by the operation surface from alias " + string(r.alias.Alias) + " and mapping " + string(r.mapping.ID)
	}
	return "read candidates [" + routeNames(g.readers) + "]; write candidates [" + routeNames(g.writers) + "]"
}

func routeGap(data core.CanonicalID, kind string, routes []operationRoute) SurfaceGap {
	reason := "ambiguous database routes"
	for _, r := range routes[1:] {
		if r.mapping.ID != routes[0].mapping.ID {
			reason = "more than one persistence mapping reachable"
			break
		}
	}
	return SurfaceGap{Target: string(data), Kind: kind, Reason: "conflict", Detail: reason + " for " + kind + ": " + routeNames(routes)}
}
