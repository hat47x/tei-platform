package plugin

import (
	"sort"

	"tei/internal/core"
)

// DependencyClosureSchemaVersion identifies the read-only projection produced by
// ResolveDependencyClosure.
const DependencyClosureSchemaVersion = "tei.plugin-dependency-closure/v0"

// Closure states. A requirement is in exactly one state, so the list is a
// partition of the closure rather than a set of hints.
const (
	// ClosureSatisfied means the catalog resolves this requirement, and every
	// requirement below it is satisfied too.
	ClosureSatisfied = "satisfied"
	// ClosureMissing means no catalog plugin matches the id and major.
	ClosureMissing = "missing"
	// ClosureAmbiguous means more than one catalog plugin declares the same id
	// and version, so no single definition can be chosen.
	ClosureAmbiguous = "ambiguous"
	// ClosureIncompatible means the id resolves to a version whose major does not
	// satisfy this requirement, because another path fixed it first.
	ClosureIncompatible = "incompatible"
	// ClosureCycle means this requirement closes a cycle.
	ClosureCycle = "cycle"
	// ClosureInvalid means the requirement itself is malformed.
	ClosureInvalid = "invalid"
)

// ClosureStates lists every state in report order.
var ClosureStates = []string{
	ClosureSatisfied,
	ClosureMissing,
	ClosureAmbiguous,
	ClosureIncompatible,
	ClosureCycle,
	ClosureInvalid,
}

// ClosureNode is one requirement in the closure, with the path that reached it so
// a reader can see *why* a version was demanded.
type ClosureNode struct {
	// Plugin is the required id and major.
	Plugin string `json:"plugin"`
	Major  int    `json:"major"`
	// State is one of ClosureStates.
	State string `json:"state"`
	// Version is the version the catalog would choose, when one was chosen.
	Version string `json:"version,omitempty"`
	// RequiredBy is the plugin id that declared this requirement, or empty for
	// the package's own direct requirements.
	RequiredBy string `json:"requiredBy,omitempty"`
	// Depth is the distance from the root; 1 is a direct requirement of the root.
	Depth int `json:"depth"`
	// ResolverCode is the resolver's own code when resolution refused, so the two
	// vocabularies stay separate.
	ResolverCode string `json:"resolverCode,omitempty"`
	// Message is the resolver's own text, unedited.
	Message string `json:"message,omitempty"`
}

// DependencyClosure is the read-only answer to "what does this package need, and
// what of that is already here".
type DependencyClosure struct {
	SchemaVersion string `json:"schemaVersion"`
	// Root is the package the closure was computed for.
	Root    string `json:"root,omitempty"`
	Version string `json:"version,omitempty"`
	// Complete reports that every node is satisfied. It is a statement about the
	// declared closure and this catalog only.
	Complete bool `json:"complete"`
	// Nodes is the ordered closure, breadth-first from the root then by id.
	Nodes []ClosureNode `json:"nodes"`
	// Direct and Transitive count the nodes at depth 1 and deeper.
	Direct     int `json:"direct"`
	Transitive int `json:"transitive"`
	// Missing names the ids that are not in the catalog at all.
	Missing []string `json:"missing"`
	// NotEstablished is the fixed ceiling of this projection.
	NotEstablished []string `json:"notEstablished"`
}

// closureNotEstablished is reported with every result, including a complete one.
var closureNotEstablished = []string{
	"environment-selection",
	"provider-binding-coverage",
	"build-execution",
	"publication-or-origin",
	"publisher-signature",
	"contract-conformance",
	"consumer-adoption",
	"runtime-authority",
	"install-or-enable",
}

// ResolveDependencyClosure walks the declared dependencies of one package against
// a catalog and reports every requirement with the state it reached.
//
// It deliberately uses the *same* `resolvePlugin` the environment resolver uses,
// so a version chosen here is the version the resolver would choose. It does not
// build a second selection algorithm. What it adds is the walk itself: the
// resolver stops at the first refusal and returns an error, while a caller who is
// deciding whether to adopt a package needs to see every unsatisfied requirement
// at once, with the path that reached it.
//
// The root package is not added to the catalog. A caller who wants to resolve the
// package *as if* it were declared should pass a catalog that already contains
// it, which is what CheckPackageAdoption does.
func ResolveDependencyClosure(root Definition, catalog Catalog) DependencyClosure {
	out := DependencyClosure{
		SchemaVersion:  DependencyClosureSchemaVersion,
		Root:           string(root.ID),
		Version:        root.Version,
		Nodes:          []ClosureNode{},
		Missing:        []string{},
		NotEstablished: append([]string(nil), closureNotEstablished...),
	}
	// resolved fixes the version chosen for each id, so a later requirement for
	// the same id is judged against the choice already made, exactly as the
	// environment resolver does.
	resolved := map[core.CanonicalID]Definition{}
	missing := map[string]bool{}

	type frame struct {
		requirement Requirement
		depth       int
		requiredBy  core.CanonicalID
		// path is the chain of plugin ids that led to this requirement, nearest
		// ancestor last. A requirement naming one of these closes a cycle. The
		// resolver detects cycles with a DFS visit stack; a breadth-first walk has
		// to carry the path instead, because by the time a second path reaches an
		// id, the first path has already fixed it.
		path []core.CanonicalID
	}
	queue := make([]frame, 0, len(root.Requires))
	for _, requirement := range root.Requires {
		queue = append(queue, frame{requirement: requirement, depth: 1})
	}
	// Capability requirements of the root are walked alongside the id ones. A
	// capability requirement names a need, so its frame carries the requirement
	// it came from and the definition it hangs on, and the walk records what
	// fills it as a node in the same report.
	type capabilityFrame struct {
		requirement CapabilityRequirement
		depth       int
		requiredBy  core.CanonicalID
		path        []core.CanonicalID
	}
	capabilityQueue := make([]capabilityFrame, 0, len(root.RequiresCapabilities))
	for _, requirement := range root.RequiresCapabilities {
		capabilityQueue = append(capabilityQueue, capabilityFrame{requirement: requirement, depth: 1})
	}
	// Breath-first so the report reads outward from the package. The two queues
	// drain into one loop: a capability requirement's filler joins the id queue
	// with its own requirements, and an id requirement's definition joins the
	// capability queue with its own needs, so either kind of requirement can
	// reach either kind at any depth.
	for len(queue) > 0 || len(capabilityQueue) > 0 {
		if len(queue) == 0 {
			// Drain one capability frame into the id machinery: the filler's
			// identity becomes an id requirement frame, and its needs go back on
			// the capability queue.
			current := capabilityQueue[0]
			capabilityQueue = capabilityQueue[1:]
			node := ClosureNode{
				Plugin:     string(current.requirement.ID),
				RequiredBy: string(current.requiredBy),
				Depth:      current.depth,
			}
			chosen, err := catalog.resolveCapabilityRequirement(current.requirement, nil)
			if err != nil {
				if current.requirement.Optional {
					node.State = ClosureSatisfied
					node.Message = "optional and unfilled: the package runs without it"
					out.Nodes = append(out.Nodes, node)
					continue
				}
				node.State = ClosureMissing
				node.ResolverCode = ResolveCode(err)
				node.Message = err.Error()
				missing[node.Plugin] = true
				out.Missing = append(out.Missing, node.Plugin)
				out.Nodes = append(out.Nodes, node)
				continue
			}
			node.State = ClosureSatisfied
			node.Version = chosen.Version
			out.Nodes = append(out.Nodes, node)
			resolved[chosen.ID] = chosen
			childPath := append(append([]core.CanonicalID(nil), current.path...), chosen.ID)
			for _, child := range chosen.Requires {
				queue = append(queue, frame{
					requirement: child,
					depth:       current.depth + 1,
					requiredBy:  chosen.ID,
					path:        childPath,
				})
			}
			for _, child := range chosen.RequiresCapabilities {
				capabilityQueue = append(capabilityQueue, capabilityFrame{
					requirement: child,
					depth:       current.depth + 1,
					requiredBy:  chosen.ID,
					path:        childPath,
				})
			}
			continue
		}
		current := queue[0]
		queue = queue[1:]
		node := ClosureNode{
			Plugin:     string(current.requirement.Plugin),
			Major:      current.requirement.CompatibleMajor,
			RequiredBy: string(current.requiredBy),
			Depth:      current.depth,
		}

		if err := ValidateRequirementValues([]Requirement{current.requirement}); err != nil {
			node.State = ClosureInvalid
			node.Message = err.Error()
			out.Nodes = append(out.Nodes, node)
			continue
		}
		// A requirement naming an ancestor closes a cycle. This is checked before
		// the already-fixed branch: the id is in the resolved set precisely because
		// it is an ancestor, and reporting that as "satisfied" would hide the cycle.
		if containsID(current.path, current.requirement.Plugin) {
			node.State = ClosureCycle
			node.ResolverCode = DiagnosticDependencyCycle
			node.Message = "plugin dependency cycle at " + string(current.requirement.Plugin)
			out.Nodes = append(out.Nodes, node)
			continue
		}
		// The id is already fixed by another path.
		if existing, ok := resolved[current.requirement.Plugin]; ok {
			if !CompatibleMajor(existing.Version, current.requirement.CompatibleMajor) {
				node.State = ClosureIncompatible
				node.ResolverCode = DiagnosticIncompatibleTransitive
				node.Message = "plugin " + string(current.requirement.Plugin) +
					" is already fixed at " + existing.Version +
					", which does not satisfy this requirement"
			} else {
				node.State = ClosureSatisfied
				node.Version = existing.Version
			}
			out.Nodes = append(out.Nodes, node)
			continue
		}

		definition, err := catalog.resolvePlugin(current.requirement)
		if err != nil {
			node.State = closureStateFor(err)
			node.ResolverCode = ResolveCode(err)
			node.Message = err.Error()
			if node.State == ClosureMissing {
				missing[node.Plugin] = true
				out.Missing = append(out.Missing, node.Plugin)
			}
			out.Nodes = append(out.Nodes, node)
			continue
		}

		resolved[current.requirement.Plugin] = definition
		node.State = ClosureSatisfied
		node.Version = definition.Version
		out.Nodes = append(out.Nodes, node)

		children := append([]Requirement(nil), definition.Requires...)
		sort.Slice(children, func(i, j int) bool {
			if children[i].Plugin != children[j].Plugin {
				return children[i].Plugin < children[j].Plugin
			}
			return children[i].CompatibleMajor < children[j].CompatibleMajor
		})
		childPath := append(append([]core.CanonicalID(nil), current.path...), definition.ID)
		for _, child := range children {
			queue = append(queue, frame{
				requirement: child,
				depth:       current.depth + 1,
				requiredBy:  definition.ID,
				path:        childPath,
			})
		}
		// The resolved definition's own capability requirements are walked with
		// the same frames, so a transitive capability need appears in the report.
		for _, child := range definition.RequiresCapabilities {
			capabilityQueue = append(capabilityQueue, capabilityFrame{
				requirement: child,
				depth:       current.depth + 1,
				requiredBy:  definition.ID,
				path:        childPath,
			})
		}
	}

	sort.SliceStable(out.Nodes, func(i, j int) bool {
		if out.Nodes[i].Depth != out.Nodes[j].Depth {
			return out.Nodes[i].Depth < out.Nodes[j].Depth
		}
		if out.Nodes[i].Plugin != out.Nodes[j].Plugin {
			return out.Nodes[i].Plugin < out.Nodes[j].Plugin
		}
		return out.Nodes[i].Major < out.Nodes[j].Major
	})
	sort.Strings(out.Missing)
	for _, node := range out.Nodes {
		if node.Depth == 1 {
			out.Direct++
		} else {
			out.Transitive++
		}
	}
	out.Complete = true
	for _, node := range out.Nodes {
		if node.State != ClosureSatisfied {
			out.Complete = false
			break
		}
	}
	return out
}

// closureStateFor maps a resolver error to a closure state. A code with no
// specific closure meaning falls back to "missing", because that is the state a
// reader acts on by adding a catalog entry; the resolver code is reported beside
// it so nothing is lost.
func closureStateFor(err error) string {
	switch ResolveCode(err) {
	case DiagnosticNoCompatiblePlugin:
		return ClosureMissing
	case DiagnosticDuplicatePluginVersion:
		return ClosureAmbiguous
	case DiagnosticIncompatibleTransitive:
		return ClosureIncompatible
	case DiagnosticDependencyCycle:
		return ClosureCycle
	case DiagnosticInvalidRequirement:
		return ClosureInvalid
	default:
		return ClosureMissing
	}
}

// containsID reports whether id is in the path.
func containsID(path []core.CanonicalID, id core.CanonicalID) bool {
	for _, value := range path {
		if value == id {
			return true
		}
	}
	return false
}
