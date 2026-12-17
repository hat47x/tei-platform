package plugin

import (
	"fmt"
	"strings"
)

func validateDiscoveryCapabilityKind(kind CapabilityKind) error {
	if kind.Valid() {
		return nil
	}
	return unknownDiscoveryKind("capability kind", kind, CapabilityKinds)
}

func unknownDiscoveryKind[T ~string](axis string, value T, accepted []T) error {
	words := make([]string, 0, len(accepted))
	for _, kind := range accepted {
		words = append(words, string(kind))
	}
	return fmt.Errorf("unknown %s %q; accepted kinds are %s", axis, value, strings.Join(words, ", "))
}
