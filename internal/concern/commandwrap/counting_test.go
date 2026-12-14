package commandwrap

import (
	"context"

	"tei/internal/concern"
)

// countingHandler counts how often a contribution ran, so a test can assert the
// applied order and the exactly-once rule.
type countingHandler struct {
	inner concern.Handler
	calls int
}

func (h *countingHandler) Handle(ctx context.Context, operation concern.Operation) (concern.Observation, error) {
	h.calls++
	return h.inner.Handle(ctx, operation)
}
