package facetmappingcheck

import "testing"

// #4533 S4の移植試験。逆編集の安全性は写像全体の性質ではなく操作ごとに決まる。
// 各操作を、その操作が消費する範囲に絞ったMapping契約1行として書き、既存の
// checkerに通す。新しい型は作らない。
//
// 書き分けの規則:
//   - 操作が消費する範囲（1つのnode、表示中の1つのedge）だけをStructureと
//     Representationに載せる。全体写像（multigraph→tree）が失う
//     edge-multiplicity・parent-arity・hidden-edgeは、その操作が消費しない
//     限り契約行に現れない。
//   - 操作が失われたfacet（隠れた2番目の親など）を必要とするなら、その契約行は
//     全体構造を載せることになり、non-invertibleな損失が検出されて不適格になる。
//
// 最初の試験はNode属性の編集である（契約の指定）。

// graphOperationCaseは、Graph→Treeの操作粒度の契約行を組み立てる。
//
// consumeStructureは、その操作がmultigraph構造そのものを消費するかを示す。
// Node属性編集やEdge IDつきの付替えは、名指された1つのnode/edgeだけを読み書き
// するので、multigraph構造を消費しない——契約行には載せない。移動・削除・
// Edge属性編集（Edge ID無し）は2番目の親のedgeを必要とし、multigraph構造を
// 消費するので契約行に載せ、3つのnon-invertible損失が検出される。
// これが「安全性は操作ごとに決まる」の符号化である。
func graphOperationCase(id, mode string, inverseEligible bool, consumeStructure bool, mutate func(*Case)) Case {
	c := Case{
		ID: id,
		Structure: Structure{ID: "intake.graph", Family: "graph",
			Facets: Facets{Composition: "multigraph", Multiplicity: "single", Grain: "node"}},
		Representation: Representation{ID: "r", Kind: "tree", ContextID: "ctx",
			Facets: Facets{Multiplicity: "single", Grain: "node"}},
		Mapping: Mapping{
			Identity:  IdentityColumn{Kind: "1:1", ClaimedPreserved: true, Evidence: []string{"node id carried"}},
			Order:     Claim{ClaimedPreserved: true, Evidence: []string{"child order unchanged by the edit"}},
			Multiset:  MultisetColumn{Fanout: 1, ClaimedPreserved: true, Evidence: []string{"the operation reads one node"}},
			Grain:     GrainColumn{SourceGrain: "node", TargetGrain: "node", ClaimedPreserved: true, Evidence: []string{"same grain"}},
			Coverage:  CoverageColumn{Claimed: "complete", Observed: "complete"},
			Operation: OperationColumn{Mode: mode, InverseEligible: inverseEligible},
		},
	}
	if !consumeStructure {
		// 操作がmultigraph構造を消費しないなら、構成のfacetはこの契約行の対象外
		// である。全体写像の損失（edge-multiplicity等）は、全体写像の契約が管理する。
		c.Structure.Facets.Composition = ""
	}
	if mutate != nil {
		mutate(&c)
	}
	return c
}

func runOne(c Case) Result {
	report := Check(CaseFile{SchemaVersion: InputSchema, Cases: []Case{c}}, Options{})
	for _, result := range report.Results {
		return result
	}
	return Result{}
}

// 最初の試験（契約の指定）: Node所有属性の編集は、操作粒度の契約でpreservedになり、
// declared inverseはeligibleになる。全体写像が失う3つのedge損失は、この操作が
// 消費しないため契約行に現れない。
func TestNodeAttributeEditIsPreservedAtOperationGrain(t *testing.T) {
	c := graphOperationCase("node-attribute-edit", "edit-node-attribute", true, false, nil)
	result := runOne(c)
	if result.Verdict != VerdictPreserved {
		t.Fatalf("verdict=%q with losses=%v; Node所有属性の編集はpreservedになるはず（#4533 S4の最初の試験）", result.Verdict, result.Losses)
	}
	if result.Inverse != InverseEligible {
		t.Fatalf("inverse=%q; preservedな操作はeligibleになるはず", result.Inverse)
	}
	for _, loss := range []string{LossEdgeMultiplicity, LossParentArity, LossHiddenEdge} {
		for _, observed := range result.Losses {
			if observed == loss {
				t.Fatalf("loss %s fired at operation grain; the operation does not consume the multigraph structure", loss)
			}
		}
	}
}

// Edge IDが運ばれる付替えは、edgeの同一性が保存されるのでeligible。
func TestReParentWithEdgeIDIsEligible(t *testing.T) {
	// The contract describes one edge, not the node that displays it.
	c := graphOperationCase("re-parent-with-edge-id", "re-parent", true, false, func(c *Case) {
		c.Structure.Facets.Grain = "edge"
		c.Representation.Facets.Grain = "edge"
		c.Mapping.Identity = IdentityColumn{Kind: "1:1", ClaimedPreserved: true,
			Evidence: []string{"the edge id travels with the displayed edge"}}
		c.Mapping.Multiset = MultisetColumn{Fanout: 1, ClaimedPreserved: true,
			Evidence: []string{"the operation addresses one edge"}}
		c.Mapping.Order = Claim{ClaimedPreserved: true, Evidence: []string{"no sibling order is edited"}}
		c.Mapping.Grain = GrainColumn{SourceGrain: "edge", TargetGrain: "edge",
			ClaimedPreserved: true, Evidence: []string{"same edge grain"}}
	})
	result := runOne(c)
	if result.Verdict != VerdictPreserved {
		t.Fatalf("verdict=%q with losses=%v; Edge IDつきの付替えはpreservedになるはず", result.Verdict, result.Losses)
	}
	if result.Inverse != InverseEligible {
		t.Fatalf("inverse=%q", result.Inverse)
	}

	// Keep the operation and the declared grain fixed. Two source edges
	// collapsed to one tree slot do not preserve the edge occurrence.
	// This is a contract-level contrast, not a runtime ID lookup.
	c.ID = "re-parent-without-edge-identity"
	c.Mapping.Identity = IdentityColumn{Kind: "N:1", ClaimedPreserved: false}
	result = runOne(c)
	assertLoss(t, result, LossOccurrenceIdentity)
	if result.Inverse != InverseIneligible {
		t.Fatalf("inverse=%q; collapsed edge identity must not permit re-parent", result.Inverse)
	}
}

// Edge IDを持たない移動は、2番目の親のedgeを必要とする。操作がmultigraph全体を
// 消費する契約行になり、non-invertibleな損失が3つ検出されて不適格になる。
func TestMoveWithoutEdgeIDIsIneligible(t *testing.T) {
	c := graphOperationCase("move-without-edge-id", "move", true, true, func(c *Case) {
		// 移動は両親のedgeを消費する: 操作粒度の契約はmultigraph全体になる。
		c.Structure.Facets.Multiplicity = "multi"
		c.Representation.Facets.Multiplicity = "single"
		c.Mapping.Multiset = MultisetColumn{Fanout: 2, ClaimedPreserved: true,
			Evidence: []string{"the move needs both parent edges"}}
	})
	result := runOne(c)
	if result.Verdict != VerdictLossy && result.Verdict != VerdictRejected {
		t.Fatalf("verdict=%q; multigraph消費の移動は損失を検出するはず: losses=%v", result.Verdict, result.Losses)
	}
	if result.Inverse != InverseIneligible {
		t.Fatalf("inverse=%q; Edge IDの無い移動は不適格（#4533 S5の契約）: losses=%v", result.Inverse, result.Losses)
	}
	for _, want := range []string{LossEdgeMultiplicity, LossParentArity, LossHiddenEdge} {
		assertLoss(t, result, want)
	}
}

// Edge IDを持たない削除は、隠れたedgeの完全性を必要とする。coverageの過大主張
// として検出され、rejectedになり不適格。
func TestDeleteWithoutEdgeIDIsRejectedAndIneligible(t *testing.T) {
	c := graphOperationCase("delete-without-edge-id", "delete", true, true, func(c *Case) {
		c.Structure.Facets.Multiplicity = "multi"
		c.Representation.Facets.Multiplicity = "single"
		c.Mapping.Coverage = CoverageColumn{Claimed: "complete", Observed: "partial"}
	})
	result := runOne(c)
	if result.Verdict != VerdictRejected {
		t.Fatalf("verdict=%q; 隠れたedgeの上での完全主張はrejected: losses=%v", result.Verdict, result.Losses)
	}
	assertLoss(t, result, LossCoverage)
	if result.Inverse != InverseIneligible {
		t.Fatalf("inverse=%q", result.Inverse)
	}
}

// Edge所有属性の編集も、Edge IDが無ければoccurrence identityが失われ不適格。
func TestEdgeAttributeEditWithoutEdgeIDIsIneligible(t *testing.T) {
	c := graphOperationCase("edge-attribute-edit", "edit-edge-attribute", true, true, func(c *Case) {
		c.Structure.Facets.Multiplicity = "multi"
		c.Representation.Facets.Multiplicity = "single"
		c.Mapping.Multiset = MultisetColumn{Fanout: 2, ClaimedPreserved: true,
			Evidence: []string{"the edge attribute edit needs the edge occurrence"}}
	})
	result := runOne(c)
	assertLoss(t, result, LossOccurrenceIdentity)
	if result.Inverse != InverseIneligible {
		t.Fatalf("inverse=%q; Edge IDの無いEdge属性編集は不適格", result.Inverse)
	}
}

// navigateは編集ではなく、逆写像の主張もしない。
func TestNavigateIsNotClaimedAsAnInverse(t *testing.T) {
	c := graphOperationCase("navigate", "navigate", false, true, func(c *Case) {
		c.Structure.Facets.Multiplicity = "multi"
		c.Representation.Facets.Multiplicity = "single"
	})
	result := runOne(c)
	if result.Inverse != InverseNotClaimed {
		t.Fatalf("inverse=%q; navigateは逆写像を主張しない", result.Inverse)
	}
}

// JOIN→集計Chartの値変更は、grainが変わり書戻し先の行が無い。rejectedで不適格。
func TestAggregateChartValueEditIsRejected(t *testing.T) {
	c := graphOperationCase("aggregate-chart-edit", "edit-aggregate", true, true, func(c *Case) {
		c.Structure.Facets.Grain = "row"
		c.Representation.Facets.Grain = "chart"
		c.Mapping.Grain = GrainColumn{SourceGrain: "row", TargetGrain: "chart", Steps: 1,
			ClaimedPreserved: true, Evidence: []string{"the chart value is the aggregate"}}
	})
	result := runOne(c)
	if result.Verdict != VerdictRejected {
		t.Fatalf("verdict=%q; 集計値の書戻しはrejected: losses=%v", result.Verdict, result.Losses)
	}
	assertLoss(t, result, LossAggregationInverse)
	if result.Inverse != InverseIneligible {
		t.Fatalf("inverse=%q", result.Inverse)
	}
}

// 部分取得→一覧の置換は、coverageの過大主張としてrejectedになり不適格。
func TestPartialListReplacementIsRejected(t *testing.T) {
	c := graphOperationCase("partial-list-replace", "replace", true, true, func(c *Case) {
		c.Mapping.Coverage = CoverageColumn{Claimed: "complete", Observed: "partial"}
	})
	result := runOne(c)
	if result.Verdict != VerdictRejected {
		t.Fatalf("verdict=%q; 部分取得の上での完全主張はrejected: losses=%v", result.Verdict, result.Losses)
	}
	assertLoss(t, result, LossCoverage)
	if result.Inverse != InverseIneligible {
		t.Fatalf("inverse=%q", result.Inverse)
	}
}

// Quantityの丸め値の書戻しは、precisionの損失を保存と主張するものとしてrejected。
func TestRoundedQuantityWriteBackIsRejected(t *testing.T) {
	c := Case{
		ID: "rounded-quantity-write-back",
		Structure: Structure{ID: "s", Family: "collection",
			Facets: Facets{Multiplicity: "multi", Grain: "line"}},
		Representation: Representation{ID: "r", Kind: "table", ContextID: "ctx",
			Facets: Facets{Multiplicity: "multi", Grain: "line"}},
		Mapping: Mapping{
			Identity: IdentityColumn{Kind: "1:1", ClaimedPreserved: true, Evidence: []string{"id carried"}},
			Grain:    GrainColumn{SourceGrain: "line", TargetGrain: "line", ClaimedPreserved: true, Evidence: []string{"same grain"}},
			Coverage: CoverageColumn{Claimed: "complete", Observed: "complete"},
			Quantity: QuantityColumn{SourceUnit: "JPY", TargetUnit: "JPY", Approximation: "round",
				ClaimedPreserved: true, Evidence: []string{"rounded for display"}},
			Operation: OperationColumn{Mode: "edit-quantity", InverseEligible: true},
		},
	}
	result := runOne(c)
	if result.Verdict != VerdictRejected {
		t.Fatalf("verdict=%q; 丸め値の保存主張はrejected: losses=%v", result.Verdict, result.Losses)
	}
	assertLoss(t, result, LossPrecision)
	if result.Inverse != InverseIneligible {
		t.Fatalf("inverse=%q", result.Inverse)
	}
}
