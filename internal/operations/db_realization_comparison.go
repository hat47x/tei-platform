package operations

import (
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/realization"
)

// Comparison statuses. A comparison never declares which form is faster; it
// states whether two or more form measurements share the comparison conditions
// and where they do not.
const (
	DBRealizationComparisonComparable        = "comparable"
	DBRealizationComparisonSingleForm        = "single-form"
	DBRealizationComparisonAmbiguousIdentity = "ambiguous-identity"
	DBRealizationComparisonUnverifiedInput   = "unverified-input"
)

// DBRealizationComparisonEntry is one measured form inside a comparison.
type DBRealizationComparisonEntry struct {
	Form                   realization.DBExecutionForm `json:"form"`
	Callable               string                      `json:"callable,omitempty"`
	SampleCount            int                         `json:"sampleCount"`
	P50Microseconds        int64                       `json:"p50Microseconds"`
	P95Microseconds        int64                       `json:"p95Microseconds"`
	MeasuredAt             string                      `json:"measuredAt"`
	Host                   string                      `json:"host"`
	ProviderVersion        string                      `json:"providerVersion,omitempty"`
	ContractSignature      string                      `json:"contractSignature,omitempty"`
	DeclarationFingerprint string                      `json:"declarationFingerprint,omitempty"`
}

// DBRealizationComparison groups measurements that share the comparison
// conditions: same target, provider, Contract signature, typed inputs, dataset,
// workload and independent Expected.
//
// Different datasets, workloads or Expecteds are different questions and never
// appear in one comparison. The entries are listed, not ranked; deciding which
// answer is acceptable stays with the Owner.
type DBRealizationComparison struct {
	// Identity names the comparison basis: target and the three digests.
	Identity       string                       `json:"identity"`
	Database       core.CanonicalID             `json:"database"`
	Contract       core.CanonicalID             `json:"contract"`
	Query          core.LocalName               `json:"query"`
	Provider       environment.DatabaseProvider `json:"provider"`
	DatasetDigest  string                       `json:"datasetDigest"`
	WorkloadDigest string                       `json:"workloadDigest"`
	ExpectedDigest string                       `json:"expectedDigest"`
	// Empty on records that did not identify them.
	ContractSignature string                         `json:"contractSignature,omitempty"`
	InputFingerprint  string                         `json:"inputFingerprint,omitempty"`
	Status            string                         `json:"status"`
	Entries           []DBRealizationComparisonEntry `json:"entries"`
	Reasons           []string                       `json:"reasons,omitempty"`
}

type dbRealizationComparisonKey struct {
	Database       core.CanonicalID
	Contract       core.CanonicalID
	Query          core.LocalName
	Provider       environment.DatabaseProvider
	DatasetDigest  string
	WorkloadDigest string
	ExpectedDigest string

	ContractSignature string
	InputFingerprint  string
}

// The declared digests are free text, so their "/" is escaped; a sha256 digest
// reads unchanged.
var dbComparisonIdentityPart = strings.NewReplacer("%", "%25", "/", "%2F")

func (k dbRealizationComparisonKey) identity() string {
	escape := dbComparisonIdentityPart.Replace
	return string(k.Database) + "/" + string(k.Contract) + "/" + string(k.Query) +
		"/" + string(k.Provider) + "/" + escape(k.DatasetDigest) + "/" + escape(k.WorkloadDigest) + "/" + escape(k.ExpectedDigest) +
		"/" + k.ContractSignature + "/" + k.InputFingerprint
}

// CompareDBRealizationMeasurements groups measurements into comparison bases.
//
// A group with one form is reported as single-form rather than omitted, so a
// reader sees that no alternative was measured. Two records for the same form
// and callable under the same conditions are an ambiguous identity, not two
// samples of two forms.
func CompareDBRealizationMeasurements(measurements []DBRealizationMeasurement) []DBRealizationComparison {
	groups := map[dbRealizationComparisonKey][]DBRealizationComparisonEntry{}
	order := make([]dbRealizationComparisonKey, 0)
	duplicates := map[dbRealizationComparisonKey][]string{}
	for _, measurement := range measurements {
		key := dbRealizationComparisonKey{
			Database:       measurement.Database,
			Contract:       measurement.Contract,
			Query:          measurement.Query,
			Provider:       measurement.Provider,
			DatasetDigest:  measurement.DatasetDigest,
			WorkloadDigest: measurement.WorkloadDigest,
			ExpectedDigest: measurement.ExpectedDigest,

			ContractSignature: measurement.ContractSignature,
			InputFingerprint:  measurement.InputFingerprint,
		}
		if _, exists := groups[key]; !exists {
			order = append(order, key)
		}
		entryKey := string(measurement.Form) + "/" + measurement.Callable
		for _, existing := range groups[key] {
			if string(existing.Form)+"/"+existing.Callable == entryKey {
				duplicates[key] = append(duplicates[key], entryKey)
			}
		}
		groups[key] = append(groups[key], DBRealizationComparisonEntry{
			Form:                   measurement.Form,
			Callable:               measurement.Callable,
			SampleCount:            measurement.SampleCount,
			P50Microseconds:        measurement.P50Microseconds,
			P95Microseconds:        measurement.P95Microseconds,
			MeasuredAt:             measurement.MeasuredAt,
			Host:                   measurement.Host,
			ProviderVersion:        measurement.ProviderVersion,
			ContractSignature:      measurement.ContractSignature,
			DeclarationFingerprint: measurement.DeclarationFingerprint,
		})
	}
	sort.Slice(order, func(i, j int) bool { return order[i].identity() < order[j].identity() })

	out := make([]DBRealizationComparison, 0, len(order))
	for _, key := range order {
		entries := groups[key]
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].Form != entries[j].Form {
				return entries[i].Form < entries[j].Form
			}
			return entries[i].Callable < entries[j].Callable
		})
		comparison := DBRealizationComparison{
			Identity:       key.identity(),
			Database:       key.Database,
			Contract:       key.Contract,
			Query:          key.Query,
			Provider:       key.Provider,
			DatasetDigest:  key.DatasetDigest,
			WorkloadDigest: key.WorkloadDigest,
			ExpectedDigest: key.ExpectedDigest,
			Entries:        entries,

			ContractSignature: key.ContractSignature,
			InputFingerprint:  key.InputFingerprint,

			Status: DBRealizationComparisonComparable,
		}
		if len(duplicates[key]) > 0 {
			comparison.Status = DBRealizationComparisonAmbiguousIdentity
			comparison.Reasons = []string{"the same form and callable object were measured more than once under the same conditions; these records are not two alternatives"}
		} else if len(entries) == 1 {
			comparison.Status = DBRealizationComparisonSingleForm
			comparison.Reasons = []string{"only one form was measured under these conditions; no alternative is compared"}
		}
		if key.ContractSignature == "" || key.InputFingerprint == "" {
			if comparison.Status == DBRealizationComparisonComparable {
				comparison.Status = DBRealizationComparisonUnverifiedInput
			}
			comparison.Reasons = append(comparison.Reasons, "the Contract signature or the typed inputs of these records were not identified; they are not shown to answer the same question")
		}
		if len(entries) > 1 {
			comparison.Reasons = append(comparison.Reasons, dbComparisonEnvironmentReasons(entries)...)
		}
		out = append(out, comparison)
	}
	return out
}

// dbComparisonEnvironmentReasons reports observed differences and missing facts
// without changing the comparison basis or claiming environmental equivalence.
// Host is the measurement producer's host, not the database instance identity.
func dbComparisonEnvironmentReasons(entries []DBRealizationComparisonEntry) []string {
	hosts := map[string]struct{}{}
	versions := map[string]struct{}{}
	unknownHost, unknownVersion := false, false
	for _, entry := range entries {
		host := strings.TrimSpace(entry.Host)
		if host == "" || host == "unknown-host" {
			unknownHost = true
		} else {
			hosts[host] = struct{}{}
		}
		version := strings.TrimSpace(entry.ProviderVersion)
		if version == "" {
			unknownVersion = true
		} else {
			versions[version] = struct{}{}
		}
	}
	var reasons []string
	if len(hosts) > 1 {
		reasons = append(reasons, "recorded-hosts-differ")
	}
	if unknownHost {
		reasons = append(reasons, "recorded-host-is-unknown")
	}
	if len(versions) > 1 {
		reasons = append(reasons, "recorded-provider-versions-differ")
	}
	if unknownVersion {
		reasons = append(reasons, "recorded-provider-version-is-unknown")
	}
	return append(reasons, "recorded-host-and-provider-version-do-not-establish-equivalent-execution-environments")
}
