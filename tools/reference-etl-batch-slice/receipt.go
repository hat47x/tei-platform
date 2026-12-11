package etlbatchslice

// 失敗回復の照会（Receipt lookup、#4411 W7）。journalの記録がUnresolved（効果が
// 適用されたか不明の操作）を持つとき、resume判定は現行どおり「lookup first」で
// 拒否する。このfileは、その照会を実際に答える経路を級ごとに提供する。
//
// 純粋変換と冪等な書込みは、効果がローカルの派生物（公開済み出力・DB slice内）
// に現れるので、呼び手が観測を供給すれば判定はそれで解決する。非冪等な外部作用
// とCommit結果不明は、効果の正本が外部にあり（#1174のexternal receipt）、この
// sliceは観測を持たない。そちらは照会せず、external receiptを必要とする旨を
// 名指して拒否する——unknownを成功/失敗へ丸めない（N-07）のはこのためである。

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/runlog"
)

// The three answers an effect lookup can give. "unknown" is a real answer and
// is never rounded to the other two (N-07).
const (
	ObservationApplied    = "applied"
	ObservationNotApplied = "not-applied"
	ObservationUnknown    = "unknown"
)

// EffectObservation is what one lookup answered for one unresolved step.
type EffectObservation struct {
	// State is one of the three observation constants above.
	State string `json:"state"`
	// Source names what answered, so a reader can tell a local observation
	// from an external receipt without guessing.
	Source string `json:"source,omitempty"`
}

// ObservedStep pairs one unresolved step with what the lookup answered for it.
type ObservedStep struct {
	Step        string            `json:"step"`
	Observation EffectObservation `json:"observation"`
}

// EffectLookup resolves one unresolved step's effect state. A lookup that
// cannot answer reports ObservationUnknown rather than guessing.
type EffectLookup func(step string) EffectObservation

// receiptForClass reports whether the class's receipt can be observed from
// inside this slice. The effect-unknown and non-idempotent classes carry their
// receipt in an external system (#1174), which this slice does not read; their
// lookup refuses with LookupRequired, exactly as a decision without a lookup
// does — but naming the boundary instead of a bare stop.
func receiptForClass(class ResumeClass) (local bool, whyNot string) {
	switch class {
	case ClassPureConversion, ClassIdempotentWrite:
		// The effect lands in the published output or the local slice, both of
		// which the caller can observe.
		return true, ""
	default:
		return false, "the receipt for a " + string(class) + " operation lives in the external system (#1174); this slice observes nothing external, so the lookup must be answered there before the run resumes"
	}
}

// ResolveUnresolvedSteps consults the lookup for every unresolved step and
// returns the answers, sorted by step name for a stable report. A nil lookup
// yields no observations: the caller asked for the lookup path but supplied no
// answerer, which the decision reports rather than hiding.
func ResolveUnresolvedSteps(steps []string, lookup EffectLookup) []ObservedStep {
	if lookup == nil {
		return nil
	}
	sorted := append([]string(nil), steps...)
	sort.Strings(sorted)
	out := make([]ObservedStep, 0, len(sorted))
	for _, step := range sorted {
		out = append(out, ObservedStep{Step: step, Observation: lookup(step)})
	}
	return out
}

// DecideResumeWithLookup is DecideResume with a receipt lookup attached.
//
// When the checkpoint's record carries unresolved steps, the decision consults
// the lookup for each of them instead of stopping at "lookup first":
//
//   - effect-unknown and non-idempotent-effect classes never consult the local
//     lookup: their receipt is external (#1174), so the decision refuses with
//     LookupRequired and names the boundary. Passing a lookup for them cannot
//     make the answer local.
//   - pure-conversion and idempotent-write classes consult the lookup for each
//     unresolved step. An observation of "not-applied" resolves the step: the
//     run may resume and redo it. An observation of "applied" also resolves it:
//     both classes repeat without changing the end state, and the observation
//     is recorded as EffectReported. An observation of "unknown" is never
//     rounded (N-07): the decision refuses with LookupRequired.
//
// A nil lookup behaves like DecideResume: the unresolved steps refuse with
// LookupRequired and no observations are manufactured. The version conditions
// still gate a lookup-resolved resume: the receipt answers whether the earlier
// effect landed, not whether this attempt may reuse the recorded inputs.
func DecideResumeWithLookup(req ResumeRequest, lookup EffectLookup) ResumeDecision {
	if len(req.RecordedUnresolved) == 0 {
		return DecideResume(req)
	}

	local, whyNot := receiptForClass(req.Class)
	if !local {
		decision := refuseUnresolved(req)
		decision.Reason = whyNot
		return decision
	}
	if lookup == nil {
		decision := refuseUnresolved(req)
		decision.Reason += "; no effect lookup was supplied, so the unresolved steps stay unresolved"
		return decision
	}

	observations := ResolveUnresolvedSteps(req.RecordedUnresolved, lookup)
	for _, observed := range observations {
		if observed.Observation.State != ObservationApplied && observed.Observation.State != ObservationNotApplied {
			decision := refuseUnresolved(req)
			decision.Reason = fmt.Sprintf(
				"the lookup for %q answered %q; an unresolved step whose effect is unknown is never rounded to applied or not-applied (N-07)",
				observed.Step, observed.Observation.State)
			decision.LookupRequired = true
			decision.EffectState = EffectNotObservable
			return decision
		}
	}

	// The lookup answered for every unresolved step. The decision then reads
	// the version conditions as if the steps were resolved — because they now
	// are: each carries an observation instead of an unknown.
	resolved := req
	resolved.RecordedUnresolved = nil
	decision := DecideResume(resolved)
	if decision.Action == runlog.Refuse {
		return decision
	}
	decision.EffectState = EffectReported
	decision.Reason += "; the unresolved steps were looked up: " + summarizeObservations(observations)
	return decision
}

// refuseUnresolved is DecideResume's own unresolved-steps stop, extracted so
// the lookup paths repeat the same failed condition instead of a second one.
func refuseUnresolved(req ResumeRequest) ResumeDecision {
	decision := ResumeDecision{
		Class:       req.Class,
		Attempt:     1,
		FenceEpoch:  1,
		Action:      runlog.Refuse,
		EffectState: EffectNotObservable,
	}
	decision.Reason = fmt.Sprintf("the recorded attempt left %d step(s) unresolved; look each one up before reprocessing (%s)",
		len(req.RecordedUnresolved), strings.Join(req.RecordedUnresolved, ", "))
	decision.LookupRequired = true
	decision.FailedConditions = []string{ConditionUnresolvedSteps}
	return decision
}

// summarizeObservations renders the observations for the decision's reason, in
// the order they were collected (the sorted steps).
func summarizeObservations(observations []ObservedStep) string {
	parts := make([]string, 0, len(observations))
	for _, observed := range observations {
		parts = append(parts, observed.Step+"="+observed.Observation.State+" ("+observed.Observation.Source+")")
	}
	return strings.Join(parts, ", ")
}
