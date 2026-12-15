package numbering_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/failure"
	"tei/internal/numbering"
)

func day(text string) time.Time {
	date, err := time.Parse("2006-01-02", text)
	if err != nil {
		panic(err)
	}
	return date
}

func allowed(digits int, reset numbering.Reset) numbering.Contract {
	return numbering.Contract{Digits: digits, Reset: reset, Gaps: numbering.GapsAllowed}
}

// TestIssueRefusesAFullCounterWithoutWriting checks #5798's first expectation:
// two digits at 99 answer sequence-exhausted and the table stays at 99.
func TestIssueRefusesAFullCounterWithoutWriting(t *testing.T) {
	store := numbering.NewMemoryCounterStore()
	ctx := context.Background()
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 99}); err != nil {
		t.Fatal(err)
	}
	number, err := allowed(2, numbering.ResetNever).Issue(ctx, store, "order", day("2026-11-24"))
	var exhausted *numbering.Exhausted
	if !errors.As(err, &exhausted) || exhausted.Rule != "order" || !failure.IsBusinessRejection(err) || number != "" {
		t.Fatalf("number=%q err=%v", number, err)
	}
	state, version, err := store.Load(ctx, "order")
	if err != nil || state.Current != 99 || version != 1 {
		t.Fatalf("state=%+v version=%d err=%v", state, version, err)
	}
}

// TestResetFollowsTheBusinessDate checks each period boundary: a counter at 5
// goes to 6 inside the period and to 1 in the next one.
func TestResetFollowsTheBusinessDate(t *testing.T) {
	cases := []struct {
		reset              numbering.Reset
		key, inside, after string
		wantAfter          string
	}{
		{numbering.ResetYearly, "order|2026", "2026-12-31", "2027-01-01", "001"},
		{numbering.ResetMonthly, "order|2026-11", "2026-11-30", "2026-12-01", "001"},
		{numbering.ResetDaily, "order|2026-11-24", "2026-11-24", "2026-11-25", "001"},
		{numbering.ResetNever, "order", "2026-12-31", "2027-01-01", "007"},
	}
	for _, c := range cases {
		store := numbering.NewMemoryCounterStore()
		ctx := context.Background()
		if err := store.Save(ctx, c.key, 0, numbering.State{Current: 5}); err != nil {
			t.Fatal(err)
		}
		contract := allowed(3, c.reset)
		inside, err := contract.Issue(ctx, store, "order", day(c.inside))
		if err != nil || inside != "006" {
			t.Fatalf("%s inside: %q err=%v", c.reset, inside, err)
		}
		after, err := contract.Issue(ctx, store, "order", day(c.after))
		if err != nil || after != c.wantAfter {
			t.Fatalf("%s after: %q err=%v", c.reset, after, err)
		}
	}
}

// TestDatePartIsWrittenFromTheBusinessDate checks that the number carries the
// given date, not the clock, and that two numbers of one operation agree.
func TestDatePartIsWrittenFromTheBusinessDate(t *testing.T) {
	ctx := context.Background()
	businessDate := day("2026-11-24")
	for part, want := range map[numbering.DatePart]string{
		numbering.DatePartYear:  "SO-20260001",
		numbering.DatePartMonth: "SO-2026110001",
		numbering.DatePartDay:   "SO-202611240001",
	} {
		contract := allowed(4, numbering.ResetNever)
		contract.Prefix, contract.DatePart = "SO-", part
		store := numbering.NewMemoryCounterStore()
		first, err := contract.Issue(ctx, store, "order", businessDate)
		if err != nil || first != want {
			t.Fatalf("%s: %q want %q err=%v", part, first, want, err)
		}
		second, err := contract.Issue(ctx, store, "slip", businessDate)
		if err != nil || second != want {
			t.Fatalf("%s second rule: %q want %q err=%v", part, second, want, err)
		}
		if _, _, err := contract.Next(numbering.State{}); !errors.Is(err, numbering.ErrNumbering) {
			t.Fatalf("%s: a number was formatted without its date part: %v", part, err)
		}
	}
}

// joinedMemory only marks a memory store as joined, to check which store Issue
// accepts. The real joining is tested against the database stores.
type joinedMemory struct{ *numbering.MemoryCounterStore }

func (joinedMemory) JoinsBusinessTransaction() {}

// TestIssueRefusesWhatItCannotHonour checks the design and configuration faults:
// nothing is written for any of them.
func TestIssueRefusesWhatItCannotHonour(t *testing.T) {
	ctx := context.Background()
	memory := numbering.NewMemoryCounterStore()
	separate, joined := numbering.CounterStore(memory), numbering.CounterStore(joinedMemory{memory})
	notAllowed := numbering.Contract{Digits: 3, Reset: numbering.ResetNever, Gaps: numbering.GapsNotAllowed}
	date := day("2026-11-24")
	cases := []struct {
		name     string
		contract numbering.Contract
		store    numbering.CounterStore
		rule     string
		date     time.Time
	}{
		{"not-allowed on a store that commits alone", notAllowed, separate, "order", date},
		{"allowed on a joined store", allowed(3, numbering.ResetNever), joined, "order", date},
		{"no reset", numbering.Contract{Digits: 3, Gaps: numbering.GapsAllowed}, separate, "order", date},
		{"no gaps", numbering.Contract{Digits: 3, Reset: numbering.ResetNever}, separate, "order", date},
		{"no business date", allowed(3, numbering.ResetNever), separate, "order", time.Time{}},
		{"no rule", allowed(3, numbering.ResetNever), separate, "", date},
		{"rule that looks like a period key", allowed(3, numbering.ResetNever), separate, "order|2026", date},
		{"no store", allowed(3, numbering.ResetNever), nil, "order", date},
	}
	for _, c := range cases {
		if number, err := c.contract.Issue(ctx, c.store, c.rule, c.date); !errors.Is(err, numbering.ErrNumbering) || number != "" {
			t.Fatalf("%s: number=%q err=%v", c.name, number, err)
		}
	}
	for _, rule := range []string{"order", "", "order|2026"} {
		if _, version, _ := memory.Load(ctx, rule); version != 0 {
			t.Fatalf("a refused issuance wrote %q", rule)
		}
	}
	if number, err := notAllowed.Issue(ctx, joined, "order", date); err != nil || number != "001" {
		t.Fatalf("number=%q err=%v", number, err)
	}
}
