package main

import (
	"fmt"
	"strings"
	"time"
)

// OperationContext is the value every step of one operation reads instead of
// the clock or the session: the business date, who acts, through which entry,
// and for which tenant.
//
// It is fixed once, before the operation starts, and has no setter. Numbering,
// the period a counter restarts in, the date part of a number, and the recorded
// business date of the order all read this one value, so two of them cannot
// disagree when the operation crosses midnight or when the clock and the
// business calendar differ (a closing day entered on the next morning).
//
// The name is "operation context" rather than "context" so it is not confused
// with context.Context or with the bounded contexts of the design.
type OperationContext struct {
	businessDate time.Time
	actor        string
	entry        string
	tenant       string
}

// FixOperationContext validates the inputs and fixes the operation context.
//
// The business date is a calendar date (YYYY-MM-DD). It is never defaulted to
// today: an operation without a business date is refused as an input problem,
// because a silent default would make the clock the owner of a business value.
func FixOperationContext(businessDate, actor, entry, tenant string) (OperationContext, error) {
	var problems []string
	date, err := time.Parse("2006-01-02", strings.TrimSpace(businessDate))
	if strings.TrimSpace(businessDate) == "" {
		problems = append(problems, "business date is required (YYYY-MM-DD); it is not taken from the clock")
	} else if err != nil {
		problems = append(problems, fmt.Sprintf("business date %q is not a calendar date (YYYY-MM-DD)", businessDate))
	}
	if strings.TrimSpace(actor) == "" {
		problems = append(problems, "actor is required")
	}
	if strings.TrimSpace(entry) == "" {
		problems = append(problems, "entry is required")
	}
	if strings.TrimSpace(tenant) == "" {
		problems = append(problems, "tenant is required")
	}
	if len(problems) > 0 {
		return OperationContext{}, fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return OperationContext{
		businessDate: date,
		actor:        strings.TrimSpace(actor),
		entry:        strings.TrimSpace(entry),
		tenant:       strings.TrimSpace(tenant),
	}, nil
}

// BusinessDate is the fixed business date (UTC midnight of the calendar date).
func (c OperationContext) BusinessDate() time.Time { return c.businessDate }

// Actor is who performs the operation.
func (c OperationContext) Actor() string { return c.actor }

// Entry is the entry point the operation came through (for example the CLI).
func (c OperationContext) Entry() string { return c.entry }

// Tenant is the tenant whose data the operation may touch.
func (c OperationContext) Tenant() string { return c.tenant }

// View is the context as it appears in the result.
func (c OperationContext) View() *ContextView {
	return &ContextView{
		BusinessDate: c.businessDate.Format("2006-01-02"),
		Actor:        c.actor,
		Entry:        c.entry,
		Tenant:       c.tenant,
	}
}

// ContextView is the operation context in the result.
type ContextView struct {
	BusinessDate string `json:"businessDate"`
	Actor        string `json:"actor"`
	Entry        string `json:"entry"`
	Tenant       string `json:"tenant"`
}
