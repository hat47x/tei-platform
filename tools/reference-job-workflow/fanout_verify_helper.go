package jobflow

import (
	"encoding/json"
	"fmt"
	"os"
)

// verifyFanoutItems re-reads the aggregate of a fan-out step and each item
// stream it recorded. It reports problems instead of folding them into one
// boolean, so a reader sees which item changed.
func verifyFanoutItems(stepID, aggregatePath string) (bool, string, []string) {
	raw, err := os.ReadFile(aggregatePath)
	if err != nil {
		return false, "the aggregate record cannot be read", []string{fmt.Sprintf("step %q fanout aggregate: %v", stepID, err)}
	}
	var aggregate FanoutItemsReport
	if err := json.Unmarshal(raw, &aggregate); err != nil {
		return false, "the aggregate record cannot be decoded", []string{fmt.Sprintf("step %q fanout aggregate: %v", stepID, err)}
	}
	var problems []string
	if aggregate.Executed != len(aggregate.Items) {
		problems = append(problems, fmt.Sprintf("step %q fanout aggregate says %d executed but records %d items", stepID, aggregate.Executed, len(aggregate.Items)))
	}
	ok := len(problems) == 0
	for _, item := range aggregate.Items {
		for _, stream := range []struct {
			name   string
			record OutputRecord
		}{{"stdout", item.Stdout}, {"stderr", item.Stderr}} {
			if stream.record.Path == "" {
				continue
			}
			observed, observeErr := observeOutput(stream.name, stream.record.Path)
			if observeErr != nil {
				ok = false
				problems = append(problems, fmt.Sprintf("step %q fanout item %d %s: %v", stepID, item.Index, stream.name, observeErr))
				continue
			}
			if observed.Digest != stream.record.Digest || observed.Bytes != stream.record.Bytes {
				ok = false
				problems = append(problems, fmt.Sprintf("step %q fanout item %d %s changed: recorded %s/%d, now %s/%d",
					stepID, item.Index, stream.name, stream.record.Digest, stream.record.Bytes, observed.Digest, observed.Bytes))
			}
		}
	}
	if ok {
		return true, fmt.Sprintf("%d item streams re-observed", len(aggregate.Items)*2), nil
	}
	return false, "a recorded item stream changed", problems
}
