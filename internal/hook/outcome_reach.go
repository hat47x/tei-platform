package hook

import (
	"fmt"
	"reflect"
	"sort"
)

// OutcomeNamer は、実装が「自分が名乗り得る結末名」を申告する任意の
// インタフェースである。
//
// `hook.ValidateOutcome` は、実装が名乗った名前が語彙に載っているかを実行時に
// 照合する。その逆の問い――**語彙に載っている名前を、構成済みの実装が実際に
// 名乗れるか**――は、これまでどこでも確かめていなかった。語彙に名前を足しても
// その名前を返す実装が無ければ、その名前は宣言されているのに到達しない。
//
// 実装がこのインタフェースを満たすかどうかは任意である。満たさない実装は
// 「申告しない」と読む。申告しないことを「名乗らない」と読み替えると、
// 実装を足すたびに検査が誤って止まるためである。
type OutcomeNamer interface {
	// DeclarableOutcomes は、この実装が `NotSatisfied.Outcome` として
	// 名乗り得る名前を返す。順序は問わない。
	DeclarableOutcomes() []string
}

// OutcomeReach は、宣言された語彙と、構成済み実装の申告の比較結果である。
//
// どの欄も「失敗」ではない。語彙は**名乗ってよい名前の上限**であり、
// 下限ではない。したがって `Unreachable` が空でないことは、語彙の欠陥ではなく
// 「その名前を名乗る実装が今の構成に無い」という答えである。
type OutcomeReach struct {
	// Reachable は、語彙に載っており、かつ少なくとも一つの申告が名乗ると
	// 言った名前である。語彙の順に並ぶ。
	Reachable []string
	// Unreachable は、語彙に載っているが、どの申告も名乗らない名前である。
	// 語彙の順に並ぶ。
	Unreachable []string
	// Namers は、申告した実装の数である。
	Namers int
	// Silent は、申告しなかった実装の数である。`Namers` が 0 のとき、
	// `Unreachable` は「名乗らない」ではなく「誰も申告していない」を意味する。
	Silent int
}

// VocabularyReachOf は、実装が申告した結末名と語彙を照合する。
//
// 申告に語彙の外の名前があれば、それをエラーとして返す。その名前は実行時に
// `HOOK_OUTCOME_UNDECLARED` で拒否されるため、実行より先に構成の誤りとして
// 止める。語彙に載っていて誰も申告しない名前は、エラーではなく
// `Unreachable` として返す。
func VocabularyReachOf(implementations ...Implementation) (OutcomeReach, error) {
	declared := make(map[string]bool, len(NotSatisfiedOutcomes))
	for _, name := range NotSatisfiedOutcomes {
		declared[name] = true
	}
	reported := map[string]bool{}
	var unlisted []string
	seenUnlisted := map[string]bool{}
	var reach OutcomeReach
	for _, implementation := range implementations {
		if implementation == nil {
			continue
		}
		namer, ok := implementation.(OutcomeNamer)
		if !ok {
			reach.Silent++
			continue
		}
		reach.Namers++
		for _, name := range namer.DeclarableOutcomes() {
			if name == "" {
				continue
			}
			reported[name] = true
			if !declared[name] && !seenUnlisted[name] {
				seenUnlisted[name] = true
				unlisted = append(unlisted, name)
			}
		}
	}
	sort.Strings(unlisted)
	if len(unlisted) > 0 {
		return reach, &Error{
			Code: "HOOK_OUTCOME_UNDECLARED",
			Message: fmt.Sprintf("an implementation declares outcome names the vocabulary does not hold: %v",
				unlisted),
		}
	}
	for _, name := range NotSatisfiedOutcomes {
		if reported[name] {
			reach.Reachable = append(reach.Reachable, name)
			continue
		}
		reach.Unreachable = append(reach.Unreachable, name)
	}
	return reach, nil
}

// VocabularyReachOfRunner は、Runner が構成する実装を集めて照合する。
//
// 位相ごとの実装（`ByPhase`）と全体の実装（`Implementation`）の両方を見る。
// 同じ実装が両方に現れても、名乗り得る名前の集合は変わらない。
func (r Runner) VocabularyReachOfRunner() (OutcomeReach, error) {
	return VocabularyReachOf(r.ConfiguredImplementations()...)
}

// ConfiguredImplementations は、Runner が位相に割り当てている実装を、��複を
// 除いて返す。全体の実装が先で、位相ごとの実装が続く。
//
// 重複の判定は、実装の型が比較可能な場合だけ行う。実装はスライスを持つ構造体
// でもよく、その場合は同じ変数を二度渡しても同一性を判定できない。判定できない
// ことを panic にせず、重複を残す。重複は `VocabularyReachOf` が名前の集合を
// 作るため結果を変えない（`Namers` の数だけが増える）。
func (r Runner) ConfiguredImplementations() []Implementation {
	var out []Implementation
	var seen map[Implementation]bool
	add := func(implementation Implementation) {
		if implementation == nil {
			return
		}
		if seen == nil && comparableImplementation(implementation) {
			seen = map[Implementation]bool{}
		}
		if seen != nil && comparableImplementation(implementation) {
			if seen[implementation] {
				return
			}
			seen[implementation] = true
		}
		out = append(out, implementation)
	}
	add(r.Implementation)
	for _, phase := range PhaseOrder {
		add(r.ByPhase[phase])
	}
	return out
}

// comparableImplementation は、その実装を map の鍵にできるかを返す。
//
// 比較できない型を鍵にすると panic するため、先に確かめる。判定は型だけで
// 決まるので、同じ変数を二度呼んでも同じ答えになる。
func comparableImplementation(implementation Implementation) bool {
	if implementation == nil {
		return false
	}
	return reflect.TypeOf(implementation).Comparable()
}
