package modelref

import (
	"sort"
	"strconv"
	"strings"
)

// ReviewImpactDiff compares two fully supplied candidate snapshots. Without
// an after snapshot an added subject cannot have its consumers reviewed;
// ReviewImpact intentionally rejects that case.
func ReviewImpactDiff(before, after Graph, rules []Rule) ImpactReview {
	result := ImpactReview{
		SchemaVersion:   "tei.modelref.impact-review/v0",
		RuleFingerprint: RuleFingerprint(rules),
		AuthorityLimits: []string{
			"typed-graphs-are-candidates-not-accepted-meaning",
			"graph-completeness-and-dynamic-references-unverified",
			"snapshot-revisions-and-sources-are-unverified",
			"semantic-impact-does-not-prove-runtime-effects",
		},
	}
	for _, finding := range Validate(before, rules) {
		finding.At = "before/" + finding.At
		result.Diagnostics = append(result.Diagnostics, finding)
	}
	for _, finding := range Validate(after, rules) {
		finding.At = "after/" + finding.At
		result.Diagnostics = append(result.Diagnostics, finding)
	}
	if len(result.Diagnostics) != 0 {
		sort.Slice(result.Diagnostics, func(i, j int) bool {
			if result.Diagnostics[i].At != result.Diagnostics[j].At {
				return result.Diagnostics[i].At < result.Diagnostics[j].At
			}
			return result.Diagnostics[i].Code < result.Diagnostics[j].Code
		})
		return result
	}
	result.GraphValid = true
	result.Changes = Diff(before, after)
	// New subjects need the after graph. Removed subjects need the before
	// graph. For changed stable IDs, combine both so newly introduced
	// consumers are not silently omitted from the candidate review.
	var oldChanges, newChanges []Change
	for _, change := range result.Changes {
		switch change.Kind {
		case "added":
			newChanges = append(newChanges, change)
		case "removed":
			oldChanges = append(oldChanges, change)
		default:
			oldChanges = append(oldChanges, change)
			newChanges = append(newChanges, change)
		}
	}
	all := append(Impact(before, oldChanges, rules), Impact(after, newChanges, rules)...)
	// Affected carries the path that witnessed it, so two entries with the
	// same changed subject and consumer are the same candidate only when
	// they also agreed on the path. Entries are keyed by their fields rather
	// than by the struct, which now holds a slice and is not comparable.
	seen := make(map[string]bool, len(all))
	for _, item := range all {
		key := affectedKey(item)
		if seen[key] {
			continue
		}
		seen[key] = true
		result.Affected = append(result.Affected, item)
	}
	sort.Slice(result.Affected, func(i, j int) bool {
		a, b := result.Affected[i], result.Affected[j]
		if a.Changed != b.Changed {
			return keyLess(a.Changed, b.Changed)
		}
		if a.Consumer != b.Consumer {
			return keyLess(a.Consumer, b.Consumer)
		}
		return a.Reason < b.Reason
	})
	return result
}

// affectedKey is a comparable identity for one review candidate.
//
// The parts are written with their lengths, not joined by a separator: a valid
// author-defined identifier may itself contain any byte, so
// `Kind="data", ID="x\0y"` and `Kind="data\0x", ID="y"` would share a
// delimiter-joined representation. Length prefixes make the encoding
// injective, so two different candidates never share a key.
func affectedKey(item Affected) string {
	var b strings.Builder
	writePart := func(value string) {
		b.WriteString(strconv.Itoa(len(value)))
		b.WriteByte(':')
		b.WriteString(value)
	}
	writeKey := func(k Key) {
		writePart(k.Scope)
		writePart(k.Subject.Kind)
		writePart(k.Subject.ID)
	}
	writeKey(item.Changed)
	writeKey(item.Consumer)
	writePart(item.Reason)
	b.WriteString(strconv.Itoa(item.Hops))
	writePart("path")
	b.WriteString(strconv.Itoa(len(item.Path)))
	for _, hop := range item.Path {
		writeKey(hop)
	}
	return b.String()
}
