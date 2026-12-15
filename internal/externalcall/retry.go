package externalcall

import "tei/internal/failure"

func failurePolicyLookupFirst() failure.RetryPolicy { return failure.LookupFirst }
func failurePolicyRetryable() failure.RetryPolicy   { return failure.Retryable }
func failurePolicyNotRetryable() failure.RetryPolicy {
	return failure.NotRetryable
}
