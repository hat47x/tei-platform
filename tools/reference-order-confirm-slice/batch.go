package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"tei/internal/failure"
)

// The batch confirm is the second vertical slice of the cross-issue review on
// #5798, applied to #1130. It confirms a set of orders and checks, in one run,
//
//   - S1: the target set is fixed once, before the first unit, from either an
//     explicit list or one search. An order added afterwards is not in the run,
//     whichever unit is still to come.
//   - S2: the commit unit of the set is declared (whole, per-customer,
//     per-order) and has no default. "One bad order keeps the whole set out" is
//     the value whole, not a hidden rule of the code.
//   - S3: each order keeps its own three-axis result, each unit has one
//     execution outcome, and the batch outcome is aggregated from them. Partial
//     success is derived from the counts, not reported as a kind of its own.
//
// Two rules of this slice are fixed and named here, not declared: orders and
// units run in ascending order id / group key, and a technical failure or an
// unknown commit stops the batch (later units are not started), while a
// business rejection of a unit lets the next unit run.

// BatchUnit is the declared commit unit of a batch.
type BatchUnit string

const (
	BatchUnitWhole       BatchUnit = "whole"
	BatchUnitPerCustomer BatchUnit = "per-customer"
	BatchUnitPerOrder    BatchUnit = "per-order"
)

func parseBatchUnit(value string) (BatchUnit, error) {
	switch BatchUnit(value) {
	case BatchUnitWhole, BatchUnitPerCustomer, BatchUnitPerOrder:
		return BatchUnit(value), nil
	case "":
		return "", fmt.Errorf("the batch commit unit is required (whole | per-customer | per-order); it is business meaning and has no default")
	}
	return "", fmt.Errorf("unknown batch commit unit %q (whole | per-customer | per-order)", value)
}

// TargetSelection is how the caller names the target set.
type TargetSelection struct {
	// Explicit is a list of order ids the caller fixed.
	Explicit []int64
	// Search is a named search run once ("pending": pending orders of the
	// operation's tenant).
	Search string
}

const searchPending = "pending"

// parseTargetSelection accepts exactly one of an explicit list or a search.
func parseTargetSelection(orders, search string) (TargetSelection, error) {
	orders, search = strings.TrimSpace(orders), strings.TrimSpace(search)
	switch {
	case orders == "" && search == "":
		return TargetSelection{}, fmt.Errorf("name the target set: -orders <id,id,...> or -select pending")
	case orders != "" && search != "":
		return TargetSelection{}, fmt.Errorf("-orders and -select are exclusive: the target set has one source")
	case search != "":
		if search != searchPending {
			return TargetSelection{}, fmt.Errorf("unknown search %q (pending)", search)
		}
		return TargetSelection{Search: search}, nil
	}
	seen := map[int64]bool{}
	var ids []int64
	for _, part := range strings.Split(orders, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || id <= 0 {
			return TargetSelection{}, fmt.Errorf("order id %q is not a positive integer", part)
		}
		if seen[id] {
			return TargetSelection{}, fmt.Errorf("order id %d is listed twice", id)
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return TargetSelection{Explicit: ids}, nil
}

// TargetSetView is the fixed target set as the result reports it.
type TargetSetView struct {
	// Source is "explicit" or "search".
	Source   string  `json:"source"`
	Search   string  `json:"search,omitempty"`
	OrderIDs []int64 `json:"orderIds"`
	// FixedBeforeFirstUnit states the time point: the set was resolved once,
	// in its own read, before any unit began. Nothing re-reads it.
	FixedBeforeFirstUnit bool `json:"fixedBeforeFirstUnit"`
}

type target struct {
	id       int64
	customer string
	found    bool
}

// UnitResult is the outcome of one commit unit.
type UnitResult struct {
	Key       string        `json:"key"`
	Execution ExecutionAxis `json:"execution"`
	Orders    []Result      `json:"orders"`
}

// BatchSummary is aggregated from the per-order results.
type BatchSummary struct {
	Orders       int `json:"orders"`
	Confirmed    int `json:"confirmed"`
	Rejected     int `json:"rejected"`
	NotAttempted int `json:"notAttempted"`
	Undetermined int `json:"undetermined"`
	// Outcome is derived: all-confirmed, none-confirmed, partial, undetermined,
	// or empty when the fixed target set had no order.
	Outcome string `json:"outcome"`
}

const batchResultSchema = "tei.reference.order-confirm-slice.batch-result/v0"

// BatchResult is the product of the axes for one batch.
type BatchResult struct {
	Schema           string         `json:"schema"`
	Operation        string         `json:"operation"`
	Input            InputAxis      `json:"input"`
	CommitUnit       BatchUnit      `json:"commitUnit,omitempty"`
	OperationContext *ContextView   `json:"operationContext,omitempty"`
	Numbering        *NumberingView `json:"numbering,omitempty"`
	TargetSet        *TargetSetView `json:"targetSet,omitempty"`
	Units            []UnitResult   `json:"units"`
	Summary          BatchSummary   `json:"summary"`
}

func newBatchResult() BatchResult {
	return BatchResult{Schema: batchResultSchema, Operation: "sales.order.confirm-batch", Units: []UnitResult{}}
}

func batchInputRefused(code, message string) BatchResult {
	r := newBatchResult()
	r.Input = InputAxis{State: InputRefused, Code: code, Message: message}
	r.Summary.Outcome = "none-confirmed"
	return r
}

// batcher confirms a set of orders with the confirm operation of the first
// slice, one transaction per declared unit.
type batcher struct {
	confirmer
	unit BatchUnit
	// Test seams. afterResolve runs once the target set is fixed and before
	// the first unit; beforeCommit and afterCommit run around each unit's
	// commit. An error from beforeCommit is a technical failure before the
	// commit; an error from afterCommit is a commit whose outcome is lost on
	// the way back, so the unit is unknown even though it landed.
	afterResolve func() error
	beforeCommit func(unit string) error
	afterCommit  func(unit string) error
}

// ConfirmBatch runs the batch.
func (b batcher) ConfirmBatch(ctx context.Context, op OperationContext, sel TargetSelection) BatchResult {
	r := newBatchResult()
	r.Input = InputAxis{State: InputAccepted}
	r.CommitUnit = b.unit
	r.OperationContext = op.View()
	unit := commitUnitSame
	if b.contract.GapsRequiresOwnTransaction() {
		unit = commitUnitSeparate
	}
	r.Numbering = &NumberingView{Rule: b.contract.Rule, Gaps: string(b.contract.Gaps), Reset: string(b.contract.Reset), CommitUnit: unit}
	if key, err := b.contract.StoreKey(op.BusinessDate()); err == nil {
		r.Numbering.StoreKey = key
	}

	// S1: fix the target set once.
	targets, view, err := b.resolve(ctx, op, sel)
	if err != nil {
		u := UnitResult{Key: "(target set)", Execution: ExecutionAxis{State: ExecutionTechnicalFailure, Retry: failure.Retryable, Code: "resolve-failed", Message: err.Error()}, Orders: []Result{}}
		r.Units = append(r.Units, u)
		r.Summary = summarize(r.Units)
		return r
	}
	r.TargetSet = view
	if b.afterResolve != nil {
		if err := b.afterResolve(); err != nil {
			u := UnitResult{Key: "(target set)", Execution: ExecutionAxis{State: ExecutionTechnicalFailure, Retry: failure.Retryable, Code: "after-resolve-failed", Message: err.Error()}, Orders: []Result{}}
			r.Units = append(r.Units, u)
			r.Summary = summarize(r.Units)
			return r
		}
	}

	stopped := ""
	for _, group := range b.groups(targets) {
		if stopped != "" {
			r.Units = append(r.Units, notStartedUnit(group, stopped))
			continue
		}
		u := b.runUnit(ctx, op, group)
		r.Units = append(r.Units, u)
		if u.Execution.State == ExecutionTechnicalFailure || u.Execution.State == ExecutionUnknown {
			stopped = u.Key
		}
	}
	r.Summary = summarize(r.Units)
	return r
}

// resolve reads the target set in one statement, outside any unit.
func (b batcher) resolve(ctx context.Context, op OperationContext, sel TargetSelection) ([]target, *TargetSetView, error) {
	view := &TargetSetView{FixedBeforeFirstUnit: true, OrderIDs: []int64{}}
	var rows *sql.Rows
	var err error
	if sel.Search != "" {
		view.Source, view.Search = "search", sel.Search
		rows, err = b.db.QueryContext(ctx,
			`SELECT order_id, customer FROM `+b.table("orders")+` WHERE tenant = $1 AND status = 'pending' ORDER BY order_id`,
			op.Tenant())
	} else {
		view.Source = "explicit"
		rows, err = b.db.QueryContext(ctx,
			`SELECT order_id, customer FROM `+b.table("orders")+` WHERE tenant = $1 AND order_id = ANY($2::bigint[])`,
			op.Tenant(), int64ArrayLiteral(sel.Explicit))
	}
	if err != nil {
		return nil, nil, fmt.Errorf("resolve target set: %w", err)
	}
	defer rows.Close()
	found := map[int64]string{}
	var order []int64
	for rows.Next() {
		var id int64
		var customer string
		if err := rows.Scan(&id, &customer); err != nil {
			return nil, nil, fmt.Errorf("resolve target set: %w", err)
		}
		found[id] = customer
		order = append(order, id)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("resolve target set: %w", err)
	}
	if sel.Search == "" {
		// An explicit id the tenant does not own stays in the set: the caller
		// named it, and its unit rejects it with order-not-found.
		order = append([]int64{}, sel.Explicit...)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	var targets []target
	for _, id := range order {
		customer, ok := found[id]
		targets = append(targets, target{id: id, customer: customer, found: ok})
		view.OrderIDs = append(view.OrderIDs, id)
	}
	return targets, view, nil
}

func int64ArrayLiteral(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

type group struct {
	key     string
	targets []target
}

// groups splits the fixed set into the declared units, in ascending key order.
func (b batcher) groups(targets []target) []group {
	if len(targets) == 0 {
		return nil
	}
	switch b.unit {
	case BatchUnitWhole:
		return []group{{key: "whole", targets: targets}}
	case BatchUnitPerOrder:
		var out []group
		for _, t := range targets {
			out = append(out, group{key: "order:" + strconv.FormatInt(t.id, 10), targets: []target{t}})
		}
		return out
	}
	byKey := map[string][]target{}
	var keys []string
	for _, t := range targets {
		key := "customer:" + t.customer
		if !t.found {
			// An order the tenant does not own has no customer to group by; it
			// becomes a unit of its own and is rejected there.
			key = "unresolved:" + strconv.FormatInt(t.id, 10)
		}
		if _, ok := byKey[key]; !ok {
			keys = append(keys, key)
		}
		byKey[key] = append(byKey[key], t)
	}
	sort.Strings(keys)
	out := make([]group, 0, len(keys))
	for _, k := range keys {
		out = append(out, group{key: k, targets: byKey[k]})
	}
	return out
}

// runUnit confirms every order of one unit in one business transaction. A
// business rejection of any order rolls the unit back: the rejected order
// keeps its own reason and every other order of the unit is rejected with
// unit-rejected.
func (b batcher) runUnit(ctx context.Context, op OperationContext, g group) UnitResult {
	u := UnitResult{Key: g.key, Orders: []Result{}}
	tx, err := b.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return technicalUnit(g, "begin-failed", err)
	}
	numbers := map[int64]string{}
	for i, t := range g.targets {
		number, _, err := b.confirmInTransaction(ctx, tx, op, t.id)
		if err == nil {
			numbers[t.id] = number
			continue
		}
		_ = tx.Rollback()
		f, ok := failure.AsFailure(err)
		if !ok || f.Kind() != failure.BusinessRejection {
			return technicalUnit(g, "confirm-failed", err)
		}
		u.Execution = ExecutionAxis{State: ExecutionCompleted}
		for j, other := range g.targets {
			o := orderResult(other.id)
			o.Execution = ExecutionAxis{State: ExecutionCompleted}
			o.Business.State = BusinessRejected
			if j == i {
				o.Business.Reason, o.Business.Message = f.FailureCode(), f.FailureMessage()
			} else {
				o.Business.Reason = "unit-rejected"
				o.Business.Message = fmt.Sprintf("unit %s was rolled back because order %d was rejected (%s)", g.key, t.id, f.FailureCode())
			}
			u.Orders = append(u.Orders, o)
		}
		return u
	}
	if b.beforeCommit != nil {
		if err := b.beforeCommit(g.key); err != nil {
			_ = tx.Rollback()
			return technicalUnit(g, "confirm-failed", err)
		}
	}
	err = tx.Commit()
	if err == nil && b.afterCommit != nil {
		err = b.afterCommit(g.key)
	}
	if err != nil {
		u.Execution = ExecutionAxis{State: ExecutionUnknown, Retry: failure.LookupFirst, Code: "commit-outcome-unknown", Message: err.Error()}
		for _, t := range g.targets {
			o := orderResult(t.id)
			o.Execution = u.Execution
			o.Business.State = BusinessUndetermined
			u.Orders = append(u.Orders, o)
		}
		return u
	}
	u.Execution = ExecutionAxis{State: ExecutionCompleted}
	for _, t := range g.targets {
		o := orderResult(t.id)
		o.Execution = ExecutionAxis{State: ExecutionCompleted}
		o.Business.State = BusinessConfirmed
		o.Business.OrderNumber = numbers[t.id]
		u.Orders = append(u.Orders, o)
	}
	return u
}

func orderResult(id int64) Result {
	r := newResult()
	r.Input = InputAxis{State: InputAccepted}
	r.Business.OrderID = id
	return r
}

func technicalUnit(g group, code string, err error) UnitResult {
	u := UnitResult{Key: g.key, Execution: ExecutionAxis{State: ExecutionTechnicalFailure, Retry: failure.Retryable, Code: code, Message: err.Error()}, Orders: []Result{}}
	for _, t := range g.targets {
		o := orderResult(t.id)
		o.Execution = u.Execution
		o.Business.State = BusinessNotAttempted
		u.Orders = append(u.Orders, o)
	}
	return u
}

func notStartedUnit(g group, stoppedAt string) UnitResult {
	exec := ExecutionAxis{State: ExecutionNotStarted, Retry: failure.Retryable, Code: "batch-stopped", Message: "the batch stopped at unit " + stoppedAt}
	u := UnitResult{Key: g.key, Execution: exec, Orders: []Result{}}
	for _, t := range g.targets {
		o := orderResult(t.id)
		o.Execution = exec
		o.Business.State = BusinessNotAttempted
		u.Orders = append(u.Orders, o)
	}
	return u
}

func summarize(units []UnitResult) BatchSummary {
	var s BatchSummary
	for _, u := range units {
		for _, o := range u.Orders {
			s.Orders++
			switch o.Business.State {
			case BusinessConfirmed:
				s.Confirmed++
			case BusinessRejected:
				s.Rejected++
			case BusinessNotAttempted:
				s.NotAttempted++
			case BusinessUndetermined:
				s.Undetermined++
			}
		}
	}
	switch {
	case s.Orders == 0:
		s.Outcome = "empty"
	case s.Undetermined > 0:
		s.Outcome = "undetermined"
	case s.Orders > 0 && s.Confirmed == s.Orders:
		s.Outcome = "all-confirmed"
	case s.Confirmed == 0:
		s.Outcome = "none-confirmed"
	default:
		s.Outcome = "partial"
	}
	return s
}

// Validate checks every order result, that each order follows its unit, and
// that the summary is the aggregate of the orders.
func (r BatchResult) Validate() error {
	if r.Input.State == InputRefused {
		if len(r.Units) != 0 {
			return fmt.Errorf("a refused batch must not run a unit")
		}
		return nil
	}
	if r.Input.State != InputAccepted {
		return fmt.Errorf("unknown input state %q", r.Input.State)
	}
	if r.CommitUnit == "" {
		return fmt.Errorf("an accepted batch must name its commit unit")
	}
	seen := map[int64]bool{}
	for _, u := range r.Units {
		for _, o := range u.Orders {
			if err := o.Validate(); err != nil {
				return fmt.Errorf("unit %s order %d: %w", u.Key, o.Business.OrderID, err)
			}
			if o.Execution.State != u.Execution.State {
				return fmt.Errorf("unit %s order %d: execution %q differs from its unit %q", u.Key, o.Business.OrderID, o.Execution.State, u.Execution.State)
			}
			if seen[o.Business.OrderID] {
				return fmt.Errorf("order %d appears in two units", o.Business.OrderID)
			}
			seen[o.Business.OrderID] = true
		}
	}
	if r.TargetSet != nil {
		if len(seen) != len(r.TargetSet.OrderIDs) {
			return fmt.Errorf("units cover %d orders, the target set has %d", len(seen), len(r.TargetSet.OrderIDs))
		}
		for _, id := range r.TargetSet.OrderIDs {
			if !seen[id] {
				return fmt.Errorf("order %d of the target set has no result", id)
			}
		}
	}
	if got := summarize(r.Units); got != r.Summary {
		return fmt.Errorf("summary %+v is not the aggregate of the units %+v", r.Summary, got)
	}
	return nil
}

// ExitCode projects the batch onto one exit code: the most severe state any
// order is in. Partial success is not an exit code; it is in the JSON summary.
func (r BatchResult) ExitCode() int {
	if r.Input.State == InputRefused {
		return ExitInputRefused
	}
	exit := ExitConfirmed
	for _, u := range r.Units {
		code := ExitConfirmed
		switch u.Execution.State {
		case ExecutionUnknown:
			code = ExitOutcomeUnknown
		case ExecutionTechnicalFailure, ExecutionNotStarted:
			code = ExitTechnicalFailure
		case ExecutionCompleted:
			for _, o := range u.Orders {
				if o.Business.State == BusinessRejected {
					code = ExitBusinessRejected
				}
			}
		}
		if severity(code) > severity(exit) {
			exit = code
		}
	}
	return exit
}

func severity(code int) int {
	switch code {
	case ExitOutcomeUnknown:
		return 4
	case ExitTechnicalFailure:
		return 3
	case ExitBusinessRejected:
		return 2
	}
	return 0
}

// Diagnostic is the one stderr line, or "" when every order was confirmed.
func (r BatchResult) Diagnostic() string {
	if r.Input.State == InputRefused {
		return fmt.Sprintf("input refused: %s: %s", r.Input.Code, r.Input.Message)
	}
	if r.ExitCode() == ExitConfirmed {
		return ""
	}
	s := r.Summary
	line := fmt.Sprintf("batch %s: %d confirmed, %d rejected, %d not attempted, %d undetermined", s.Outcome, s.Confirmed, s.Rejected, s.NotAttempted, s.Undetermined)
	if s.Undetermined > 0 {
		line += ": look the undetermined orders up before retrying"
	}
	return line
}

// Emit writes the batch result as one JSON document and returns the exit code.
func (r BatchResult) Emit(stdout, stderr io.Writer) int {
	if err := r.Validate(); err != nil {
		fmt.Fprintf(stderr, "internal error: inconsistent batch result: %v\n", err)
		return ExitOutcomeUnknown
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(r); err != nil {
		fmt.Fprintf(stderr, "internal error: write result: %v\n", err)
		return ExitOutcomeUnknown
	}
	if line := r.Diagnostic(); line != "" {
		fmt.Fprintln(stderr, line)
	}
	return r.ExitCode()
}
