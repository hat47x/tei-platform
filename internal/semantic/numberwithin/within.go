package numberwithin

import (
	"fmt"
	"math/big"
)

// DecideNumberWithin tests a closed interval. A reversed interval is an error.
func DecideNumberWithin(value, low, high *big.Rat) (bool, error) {
	if value == nil || low == nil || high == nil {
		return false, fmt.Errorf("within needs a value and both bounds")
	}
	if low.Cmp(high) > 0 {
		return false, fmt.Errorf("within: low (%s) is greater than high (%s); the range specification is wrong", low.RatString(), high.RatString())
	}
	return value.Cmp(low) >= 0 && value.Cmp(high) <= 0, nil
}
