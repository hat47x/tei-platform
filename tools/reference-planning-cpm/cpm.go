package planningcpm

import (
	"fmt"
	"sort"
	"strings"
)

// Options carries the mutant switches a test can set to prove the rules bite.
// Every option widens the computation in a way the design forbids, so a test
// sets one, observes the forbidden answer, and thereby shows the default rule
// is doing the holding.
type Options struct {
	// TreatParentsAsPrecedence reads a WBS parent link as if the parent had to
	// finish before the child could start. The design forbids this: a
	// hierarchy is decomposition, not precedence.
	TreatParentsAsPrecedence bool
}

// Compute judges the input and, when it can, computes the schedule.
//
// The result is deterministic: the same input always produces the same report.
// Every task order is the task ID order; the resource order is the stated rule
// (a precedence-feasible order preferring earliest start, then task ID). The
// serialization rule makes no optimality claim; it is one stated scenario.
func Compute(in Input, opts Options) Report {
	report := Report{
		SchemaVersion: ReportSchema,
		TimeUnit:      in.TimeUnit,
		Verdict:       VerdictRejected,
		Tasks:         []TaskSchedule{},
	}
	diagnostics := structuralDiagnostics(in)
	if len(diagnostics) > 0 {
		report.Diagnostics = diagnostics
		return report
	}

	dependencies := in.Dependencies
	if opts.TreatParentsAsPrecedence {
		for _, link := range in.WBSParents {
			dependencies = append(dependencies, Dependency{From: link.Parent, To: link.Task})
		}
	}

	schedule, rejection, ok := forwardPass(in.Tasks, dependencies)
	if !ok {
		report.Diagnostics = []Diagnostic{*rejection}
		return report
	}
	backwardPass(in.Tasks, dependencies, schedule)
	completion := schedule.Completion
	report.Verdict = VerdictComputed
	report.Completion = &completion
	report.Tasks = schedule.Tasks
	report.CriticalTasks = criticalTasks(schedule.Tasks)
	for _, resource := range in.ExclusiveResources {
		report.Resources = append(report.Resources, serializeResource(in, dependencies, resource, schedule))
	}
	return report
}

// structuralDiagnostics runs the checks that do not involve the dependency
// graph shape. The checks are cumulative: a reader fixing one malformed
// declaration should still see the remaining ones.
func structuralDiagnostics(in Input) []Diagnostic {
	var diagnostics []Diagnostic
	add := func(code, format string, args ...any) {
		diagnostics = append(diagnostics, Diagnostic{Code: code, Detail: fmt.Sprintf(format, args...)})
	}
	if strings.TrimSpace(in.TimeUnit) == "" {
		add(DiagTimeUnitMissing, "the input declares no time unit, so a duration is a bare number")
	}
	byID := map[string]bool{}
	declared := map[string]int{}
	for _, task := range in.Tasks {
		if strings.TrimSpace(task.ID) == "" {
			add(DiagTaskIDEmpty, "a task carries an empty id")
			continue
		}
		declared[task.ID]++
		if declared[task.ID] == 2 {
			add(DiagDuplicateTask, "task %q is declared more than once", task.ID)
		}
		byID[task.ID] = true
		if task.Duration == nil {
			add(DiagDurationMissing, "task %q declares no duration; say 0 for a milestone, do not leave it out", task.ID)
		} else if *task.Duration < 0 {
			add(DiagDurationNegative, "task %q carries duration %d; a duration is not negative", task.ID, *task.Duration)
		}
	}
	for position, dep := range in.Dependencies {
		if dep.From == "" || dep.To == "" {
			add(DiagDependencyEmpty, "dependency %d names an empty endpoint", position)
			continue
		}
		if !byID[dep.From] {
			add(DiagDependencyUnknown, "dependency %d starts at %q, which no task declares", position, dep.From)
		}
		if !byID[dep.To] {
			add(DiagDependencyUnknown, "dependency %d ends at %q, which no task declares", position, dep.To)
		}
		if dep.From == dep.To {
			add(DiagSelfDependency, "dependency %d runs from %q to itself", position, dep.From)
		}
	}
	seenDep := map[Dependency]bool{}
	for _, dep := range in.Dependencies {
		if seenDep[dep] {
			add(DiagDuplicateDependency, "the dependency %s -> %s is declared twice", dep.From, dep.To)
		}
		seenDep[dep] = true
	}
	for _, link := range in.WBSParents {
		if !byID[link.Task] {
			add(DiagWBSTaskUnknown, "the wbs link names task %q, which no task declares", link.Task)
		}
		if !byID[link.Parent] {
			add(DiagWBSParentUnknown, "the wbs link names parent %q, which no task declares", link.Parent)
		}
		if link.Task == link.Parent {
			add(DiagWBSParentIsSelf, "task %q is declared its own wbs parent", link.Task)
		}
	}
	seenResource := map[string]int{}
	for _, resource := range in.ExclusiveResources {
		if strings.TrimSpace(resource.Name) == "" {
			add(DiagResourceNameEmpty, "an exclusive resource carries an empty name")
		} else {
			seenResource[resource.Name]++
			if seenResource[resource.Name] == 2 {
				add(DiagResourceNameDuplicated, "the resource name %q is declared more than once", resource.Name)
			}
		}
		seenTask := map[string]bool{}
		for _, taskID := range resource.Tasks {
			if taskID == "" {
				add(DiagResourceTaskEmpty, "resource %q lists an empty task", resource.Name)
				continue
			}
			if !byID[taskID] {
				add(DiagResourceTaskUnknown, "resource %q lists task %q, which no task declares", resource.Name, taskID)
			}
			if seenTask[taskID] {
				add(DiagResourceTaskDuplicate, "resource %q lists task %q twice", resource.Name, taskID)
			}
			seenTask[taskID] = true
		}
	}
	sortDiagnostics(diagnostics)
	return diagnostics
}

// forwardPass walks the dependency DAG in topological order and fills the
// earliest start and finish of every task. When the edges do not form a
// directed acyclic graph it names one cycle instead of guessing an order, and
// when a sum of durations leaves the representable range it refuses to return
// the wrapped value as a schedule.
func forwardPass(tasks []Task, dependencies []Dependency) (*scheduleState, *Diagnostic, bool) {
	byID := map[string]Task{}
	var ids []string
	for _, task := range tasks {
		byID[task.ID] = task
		ids = append(ids, task.ID)
	}
	sort.Strings(ids)

	durations := map[string]int{}
	for _, task := range tasks {
		durations[task.ID] = *task.Duration
	}
	succs := map[string][]string{}
	indegree := map[string]int{}
	for _, dep := range dependencies {
		if _, ok := byID[dep.From]; !ok {
			continue
		}
		if _, ok := byID[dep.To]; !ok {
			continue
		}
		succs[dep.From] = append(succs[dep.From], dep.To)
		indegree[dep.To]++
	}
	state := &scheduleState{
		earliestStart:  map[string]int{},
		earliestFinish: map[string]int{},
	}
	var ready []string
	for _, id := range ids {
		if indegree[id] == 0 {
			ready = append(ready, id)
		}
	}
	for len(ready) > 0 {
		sort.Strings(ready)
		id := ready[0]
		ready = ready[1:]
		state.order = append(state.order, id)
		finish := state.earliestStart[id] + durations[id]
		if durations[id] > 0 && state.earliestStart[id] > finish {
			return nil, &Diagnostic{
				Code: DiagDurationOverflow,
				Detail: fmt.Sprintf("task %q would finish at %d + %d, which the day count cannot hold; the sum of durations leaves the range this reference computes in",
					id, state.earliestStart[id], durations[id]),
			}, false
		}
		state.earliestFinish[id] = finish
		for _, next := range succs[id] {
			if finish := state.earliestFinish[id]; finish > state.earliestStart[next] {
				state.earliestStart[next] = finish
			}
			indegree[next]--
			if indegree[next] == 0 {
				ready = append(ready, next)
			}
		}
	}
	if len(state.order) != len(ids) {
		remaining := map[string]bool{}
		for _, id := range ids {
			if _, done := state.earliestFinish[id]; !done {
				remaining[id] = true
			}
		}
		cycle := nameCycle(remaining, succs)
		return nil, &Diagnostic{
			Code:         DiagCycleInDependencies,
			Detail:       "the dependency edges form the cycle " + cycle.loop,
			CycleMembers: cycle.members,
		}, false
	}
	for _, id := range state.order {
		if finish := state.earliestFinish[id]; finish > state.Completion {
			state.Completion = finish
		}
		state.Tasks = append(state.Tasks, TaskSchedule{ID: id})
	}
	return state, nil, true
}

// backwardPass fills the latest start and finish from the computed completion.
// A task with no successor finishes at the completion of the project.
func backwardPass(tasks []Task, dependencies []Dependency, state *scheduleState) {
	byID := map[string]Task{}
	for _, task := range tasks {
		byID[task.ID] = task
	}
	succs := map[string][]string{}
	for _, dep := range dependencies {
		if _, ok := byID[dep.From]; !ok {
			continue
		}
		if _, ok := byID[dep.To]; !ok {
			continue
		}
		succs[dep.From] = append(succs[dep.From], dep.To)
	}
	latestStart := map[string]int{}
	latestFinish := map[string]int{}
	for index := len(state.order) - 1; index >= 0; index-- {
		id := state.order[index]
		latestFinish[id] = state.Completion
		for _, next := range succs[id] {
			if latestStart[next] < latestFinish[id] {
				latestFinish[id] = latestStart[next]
			}
		}
		latestStart[id] = latestFinish[id] - *byID[id].Duration
	}
	byIDRow := map[string]*TaskSchedule{}
	for index := range state.Tasks {
		byIDRow[state.Tasks[index].ID] = &state.Tasks[index]
	}
	for _, id := range state.order {
		row := byIDRow[id]
		row.EarliestStart = state.earliestStart[id]
		row.EarliestFinish = state.earliestFinish[id]
		row.LatestStart = latestStart[id]
		row.LatestFinish = latestFinish[id]
		row.Slack = latestStart[id] - state.earliestStart[id]
		row.Critical = row.Slack == 0
	}
	sort.SliceStable(state.Tasks, func(i, j int) bool { return state.Tasks[i].ID < state.Tasks[j].ID })
}

// criticalTasks lists the critical tasks in schedule order (earliest start,
// then ID). Several critical chains may coexist; the list is the critical set,
// not a claim that it is one path.
func criticalTasks(tasks []TaskSchedule) []string {
	critical := make([]TaskSchedule, 0)
	for _, task := range tasks {
		if task.Critical {
			critical = append(critical, task)
		}
	}
	sort.SliceStable(critical, func(i, j int) bool {
		if critical[i].EarliestStart != critical[j].EarliestStart {
			return critical[i].EarliestStart < critical[j].EarliestStart
		}
		return critical[i].ID < critical[j].ID
	})
	out := make([]string, 0, len(critical))
	for _, task := range critical {
		out = append(out, task.ID)
	}
	return out
}

// serializeResource computes the one resource scenario. The order is a
// precedence-feasible order of the resource's own tasks, chosen by the
// deterministic priority (earliest start of the unconstrained schedule, then
// task ID): repeatedly pick, among the tasks whose resource predecessors are
// already placed, the one the priority prefers. Precedence between two
// resource tasks is reachability over the full dependency graph  Ea path may
// pass through tasks that share no resource  Eso the chain edges this scenario
// adds can never close a cycle. The report keeps the unconstrained completion
// untouched: adding a constraint asks a different question.
func serializeResource(in Input, dependencies []Dependency, resource ExclusiveResource, base *scheduleState) ResourceSchedule {
	order := priorityTopologicalOrder(resource.Tasks, dependencies, base.earliestStart)
	constrained := append([]Dependency(nil), dependencies...)
	for index := 1; index < len(order); index++ {
		constrained = append(constrained, Dependency{From: order[index-1], To: order[index]})
	}
	serialized, rejection, ok := forwardPass(in.Tasks, constrained)
	if !ok {
		// The scenario order respects every reachability precedence between
		// the resource's own tasks, so the added chain edges cannot close a
		// cycle. What can still fail is the day count: serializing can push a
		// sum of durations past the representable range. The honest answer is
		// the order without a completion and with the reason attached, not a
		// made-up completion and not a silent gap.
		scenario := ResourceSchedule{Name: resource.Name, Order: order}
		if rejection != nil {
			scenario.Diagnostics = []Diagnostic{*rejection}
		}
		return scenario
	}
	completion := serialized.Completion
	return ResourceSchedule{Name: resource.Name, Order: order, Completion: &completion}
}

// priorityTopologicalOrder orders the given tasks so that every precedence
// between them is respected, preferring (earliest start, then task ID) among
// the tasks that are free to run. u precedes v when v is reachable from u over
// the full dependency graph, because a serial schedule of tasks that cannot
// run together must also respect the indirect order a path through other
// tasks carries. The result is deterministic.
func priorityTopologicalOrder(tasks []string, dependencies []Dependency, earliestStart map[string]int) []string {
	adjacency := map[string][]string{}
	for _, dep := range dependencies {
		adjacency[dep.From] = append(adjacency[dep.From], dep.To)
	}
	// Reachability from each resource task, over the whole graph. Two passes
	// that meet through different paths yield the same set, so the order does
	// not depend on the walk order.
	precedes := map[string]map[string]bool{}
	for _, start := range tasks {
		seen := map[string]bool{}
		queue := []string{start}
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			for _, next := range adjacency[current] {
				if !seen[next] {
					seen[next] = true
					queue = append(queue, next)
				}
			}
		}
		for _, other := range tasks {
			if other != start && seen[other] {
				if precedes[start] == nil {
					precedes[start] = map[string]bool{}
				}
				precedes[start][other] = true
			}
		}
	}
	indegree := map[string]int{}
	for _, start := range tasks {
		for other := range precedes[start] {
			indegree[other]++
		}
	}
	var ready []string
	for _, id := range tasks {
		if indegree[id] == 0 {
			ready = append(ready, id)
		}
	}
	var order []string
	for len(ready) > 0 {
		best := 0
		for index := 1; index < len(ready); index++ {
			if preferred(ready[index], ready[best], earliestStart) {
				best = index
			}
		}
		id := ready[best]
		ready = append(ready[:best], ready[best+1:]...)
		order = append(order, id)
		for next := range precedes[id] {
			indegree[next]--
			if indegree[next] == 0 {
				ready = append(ready, next)
			}
		}
	}
	return order
}

// preferred reports whether candidate should run before current under the
// stated priority: earlier unconstrained start first, then the smaller ID.
func preferred(candidate, current string, earliestStart map[string]int) bool {
	if earliestStart[candidate] != earliestStart[current] {
		return earliestStart[candidate] < earliestStart[current]
	}
	return candidate < current
}

// namedCycle is the loop the rejection names: the members as identifiers and
// the loop rendered as "a -> b -> a" for a reader.
type namedCycle struct {
	members []string
	loop    string
}

// nameCycle names one real loop of the remaining subgraph. It computes the
// strongly connected components of the remaining nodes (Tarjan, deterministic
// order), picks the smallest component with more than one member  Eevery member
// of such a component lies on a loop, and a component never contains a node
// that is merely upstream  Eand walks from its smallest member, following the
// smallest edge that stays inside the component, until a node repeats. The walk
// can only return to a visited node, so the named loop is exactly one loop.
func nameCycle(remaining map[string]bool, succs map[string][]string) namedCycle {
	components := stronglyConnectedComponents(remaining, succs)
	sort.Slice(components, func(i, j int) bool {
		return strings.Join(components[i], ",") < strings.Join(components[j], ",")
	})
	for _, component := range components {
		if len(component) < 2 {
			continue
		}
		inComponent := map[string]bool{}
		for _, id := range component {
			inComponent[id] = true
		}
		var members []string
		members = append(members, component...)
		sort.Strings(members)

		walked := map[string]int{}
		var order []string
		current := members[0]
		for {
			if at, seen := walked[current]; seen {
				order = append(order, current)
				return namedCycle{
					members: members,
					loop:    strings.Join(order[at:], " -> "),
				}
			}
			walked[current] = len(order)
			order = append(order, current)
			var nexts []string
			for _, next := range succs[current] {
				if inComponent[next] {
					nexts = append(nexts, next)
				}
			}
			sort.Strings(nexts)
			current = nexts[0]
		}
	}
	// A rejected schedule always contains a component of two or more members,
	// so this line is unreachable. If it ever runs, name the remainder instead
	// of pretending a loop was found.
	var members []string
	for id := range remaining {
		members = append(members, id)
	}
	sort.Strings(members)
	return namedCycle{members: members, loop: strings.Join(members, ", ")}
}

// stronglyConnectedComponents returns the components of the remaining
// subgraph, each sorted by task ID. Neighbors are visited in ID order, so the
// components do not depend on map iteration order.
func stronglyConnectedComponents(remaining map[string]bool, succs map[string][]string) [][]string {
	var ids []string
	for id := range remaining {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	index := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var components [][]string
	counter := 0

	var visit func(id string)
	visit = func(id string) {
		index[id] = counter
		low[id] = counter
		counter++
		stack = append(stack, id)
		onStack[id] = true
		successors := append([]string(nil), succs[id]...)
		sort.Strings(successors)
		for _, next := range successors {
			if !remaining[next] {
				continue
			}
			if _, seen := index[next]; !seen {
				visit(next)
				if low[next] < low[id] {
					low[id] = low[next]
				}
			} else if onStack[next] {
				if index[next] < low[id] {
					low[id] = index[next]
				}
			}
		}
		if low[id] == index[id] {
			var component []string
			for {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[top] = false
				component = append(component, top)
				if top == id {
					break
				}
			}
			sort.Strings(component)
			components = append(components, component)
		}
	}
	for _, id := range ids {
		if _, seen := index[id]; !seen {
			visit(id)
		}
	}
	return components
}

func sortDiagnostics(diagnostics []Diagnostic) {
	sort.SliceStable(diagnostics, func(i, j int) bool {
		if diagnostics[i].Code != diagnostics[j].Code {
			return diagnostics[i].Code < diagnostics[j].Code
		}
		return diagnostics[i].Detail < diagnostics[j].Detail
	})
}

// scheduleState is the working memory of one pass. It is not part of the report.
type scheduleState struct {
	order          []string
	earliestStart  map[string]int
	earliestFinish map[string]int
	Tasks          []TaskSchedule
	Completion     int
}
