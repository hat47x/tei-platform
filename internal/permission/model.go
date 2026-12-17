package permission

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
)

type Kind string

const (
	KindFilesystem Kind = "filesystem"
	KindNetwork    Kind = "network"
	KindSecret     Kind = "secret"
)

type Access string

const (
	AccessRead      Access = "read"
	AccessWrite     Access = "write"
	AccessReadWrite Access = "read-write"
	AccessConnect   Access = "connect"
)

type Spec struct {
	Kind   Kind   `json:"kind"`
	Access Access `json:"access"`
	Scope  string `json:"scope"`
}

// kindRules is the authority for both the discovery vocabulary and the
// access modes accepted by Spec.Validate.
var kindRules = [...]struct {
	kind                Kind
	accesses            []Access
	accessesDescription string
}{
	{KindFilesystem, []Access{AccessRead, AccessWrite, AccessReadWrite}, "read, write, or read-write"},
	{KindNetwork, []Access{AccessConnect}, "connect"},
	{KindSecret, []Access{AccessRead}, "read"},
}

// Kinds returns the permission kinds accepted by Spec.Validate, in report order.
func Kinds() []Kind {
	out := make([]Kind, 0, len(kindRules))
	for _, rule := range kindRules {
		out = append(out, rule.kind)
	}
	return out
}

// Valid reports whether k names a known kind, without validating a whole Spec.
func (k Kind) Valid() bool {
	for _, rule := range kindRules {
		if rule.kind == k {
			return true
		}
	}
	return false
}

func (s Spec) Validate() error {
	if strings.TrimSpace(s.Scope) == "" {
		return fmt.Errorf("permission scope is required")
	}
	for _, rule := range kindRules {
		if rule.kind != s.Kind {
			continue
		}
		for _, access := range rule.accesses {
			if s.Access == access {
				return nil
			}
		}
		return fmt.Errorf("%s permission access must be %s", s.Kind, rule.accessesDescription)
	}
	return fmt.Errorf("unknown permission kind %q", s.Kind)
}

func (s Spec) Key() string { return string(s.Kind) + "|" + string(s.Access) + "|" + s.Scope }

type Grant struct {
	CapabilityKind string           `json:"capabilityKind"`
	CapabilityID   core.CanonicalID `json:"capabilityId"`
	Permission     Spec             `json:"permission"`
}

func Normalize(in []Spec) []Spec {
	out := append([]Spec(nil), in...)
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out
}
