package submit

import (
	"sort"
)

// BuildOutcomeMapping reads one target's declared outcome names and states, for
// each disposition, which declared outcome the current code reports.
//
// The pairing is supplied by the target, because it is the target's reading. This
// function's job is to make the pairing readable and to refuse a table that
// silently loses a disposition.
func BuildOutcomeMapping(declared []string, reading map[Disposition]string) OutcomeMappingTable {
	out := OutcomeMappingTable{
		SchemaVersion: OutcomeMappingSchemaVersion,
		Effect:        "read-only",
		Dispositions:  DispositionMeanings,
		Mappings:      []OutcomeMapping{},
		AuthorityLimits: []string{
			"the-table-records-the-current-reading-not-an-owner-approval",
			"a-disposition-with-no-outcome-is-listed-as-unmapped-and-must-be-decided",
			"uncertain-and-failed-are-not-business-outcomes",
		},
	}
	declaredSet := map[string]bool{}
	for _, name := range declared {
		declaredSet[name] = true
	}
	dispositions := append([]Disposition(nil), Dispositions...)
	sort.Slice(dispositions, func(i, j int) bool { return dispositions[i] < dispositions[j] })
	for _, disposition := range dispositions {
		outcome, ok := reading[disposition]
		if !ok || outcome == "" {
			out.Unmapped = append(out.Unmapped, disposition)
			continue
		}
		if !declaredSet[outcome] {
			// An outcome the operation never declares is a defect in the reading,
			// not a business answer. Report it as unmapped rather than inventing a
			// declared outcome.
			out.Unmapped = append(out.Unmapped, disposition)
			continue
		}
		out.Mappings = append(out.Mappings, OutcomeMapping{
			Disposition: disposition,
			Outcome:     outcome,
			Reason:      mappingReason(disposition),
		})
	}
	return out
}

// mappingReason explains why a disposition may be reported as the paired outcome.
func mappingReason(disposition Disposition) string {
	switch disposition {
	case Committed:
		return "the effect was committed by this call, so the target reports its success outcome"
	case Replayed:
		return "the same operation already committed; whether that is the success outcome or a distinct one is the target's reading"
	case NotCommitted:
		return "the runner refused the effect, so the target reports its business refusal outcome"
	case Uncertain:
		return "the effect may or may not have been applied; a target must not report a success or a refusal for it"
	case Failed:
		return "the failure is outside the business vocabulary; it is an execution error, not an outcome"
	case NotRecorded:
		return "a lookup found no receipt; the target decides whether that is a refusal or an absence"
	}
	return ""
}
