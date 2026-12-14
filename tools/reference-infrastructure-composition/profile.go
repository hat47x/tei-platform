package main

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// TargetProfile is a built-in, declared placement profile. A profile is a
// table of mechanisms the target offers, not a provider and not a measurement.
// Every verdict derived from a profile carries Basis so a reader can see that
// the answer came from the table, not from an observation.
type TargetProfile struct {
	ID        string
	Display   string
	Residency []string
	// AvailabilityMechanism is empty when the profile deliberately declares no
	// availability mechanism. An empty mechanism is "not declared", not "no
	// availability": a requirement then stays unresolved.
	AvailabilityMechanism string
	// AvailabilityTier is the numeric percentage the mechanism is declared for,
	// as a string so it can be compared without float formatting questions.
	AvailabilityTier string
	// SecretMechanism is "managed" when the target has a managed secret store.
	// "external-vault-required" means the target needs a vault this profile does
	// not declare, so a secret-storage requirement stays unresolved.
	SecretMechanism string
	// ThroughputPerService is the profile's declared per-service request budget.
	// Zero means the profile declares no such assumption.
	ThroughputPerService int
	// LatencyBudgetMS is the profile's declared per-request latency assumption
	// in milliseconds. Zero means the profile declares no such assumption.
	LatencyBudgetMS int
	// MaxServiceInstances is the profile's declared per-service instance
	// ceiling. Zero means the profile declares no such assumption.
	MaxServiceInstances int
	// BillingModel is the profile's declared cost model. Empty means the
	// profile declares no billing model.
	BillingModel string
	// SecurityMechanism is the profile's declared security mechanism (for
	// example at-rest encryption). "external-...-required" means the target
	// needs a component this profile does not declare.
	SecurityMechanism string
	// ObservabilityMechanism is the profile's declared metrics/trace sink. Empty
	// means not declared; "external-...-required" means the target needs an
	// external component this profile does not declare.
	ObservabilityMechanism string
	// AuditRetentionMechanism is the profile's declared audit record store and
	// retention. The meaning is the same as ObservabilityMechanism.
	AuditRetentionMechanism string
	// BackupMechanism is the profile's declared backup and restore mechanism.
	// "external-backup-required" means the target needs a backup system this
	// profile does not declare.
	BackupMechanism    string
	ServiceByComponent map[string]string
	ServiceByStore     map[string]string
	Notes              []string
}

// Profiles returns the built-in target profiles in a fixed order. The order is
// part of the output: a plan lists targets in this order, and a diagram draws
// them in this order, so two runs cannot differ by map iteration.
func Profiles() []TargetProfile {
	return []TargetProfile{
		{
			ID:                      "aws",
			Display:                 "AWS",
			Residency:               []string{"JP"},
			AvailabilityMechanism:   "multi-availability-zone",
			AvailabilityTier:        "99.99",
			SecretMechanism:         "managed",
			ThroughputPerService:    500,
			LatencyBudgetMS:         50,
			MaxServiceInstances:     100,
			BillingModel:            "usage-based",
			SecurityMechanism:       "managed-encryption-at-rest",
			ObservabilityMechanism:  "cloudwatch-otel-managed",
			AuditRetentionMechanism: "managed-log-retention",
			BackupMechanism:         "managed-backup",
			ServiceByComponent: map[string]string{
				"service":   "ecs-fargate-service",
				"worker":    "ecs-fargate-worker",
				"scheduler": "eventbridge-scheduler",
			},
			ServiceByStore: map[string]string{
				"relational": "rds-postgres",
				"object":     "s3-bucket",
				"cache":      "elasticache-redis",
			},
			Notes: []string{"region selection is left to the caller", "managed secret store declared by the profile"},
		},
		{
			ID:                      "gcp",
			Display:                 "GCP",
			Residency:               []string{"JP"},
			AvailabilityMechanism:   "multi-zone-regional",
			AvailabilityTier:        "99.95",
			SecretMechanism:         "managed",
			ThroughputPerService:    400,
			LatencyBudgetMS:         60,
			MaxServiceInstances:     100,
			BillingModel:            "usage-based",
			SecurityMechanism:       "managed-encryption-at-rest",
			ObservabilityMechanism:  "cloud-observability-managed",
			AuditRetentionMechanism: "managed-log-retention",
			BackupMechanism:         "managed-backup",
			ServiceByComponent: map[string]string{
				"service":   "cloud-run-service",
				"worker":    "cloud-run-job",
				"scheduler": "cloud-scheduler-job",
			},
			ServiceByStore: map[string]string{
				"relational": "cloud-sql-postgres",
				"object":     "gcs-bucket",
				"cache":      "memorystore-redis",
			},
			Notes: []string{"region selection is left to the caller", "managed secret store declared by the profile"},
		},
		{
			ID:                      "onprem",
			Display:                 "On-premise",
			Residency:               []string{"JP", "SITE"},
			AvailabilityMechanism:   "",
			AvailabilityTier:        "",
			SecretMechanism:         "external-vault-required",
			ThroughputPerService:    100,
			LatencyBudgetMS:         20,
			MaxServiceInstances:     20,
			BillingModel:            "capital",
			SecurityMechanism:       "external-key-management-required",
			ObservabilityMechanism:  "external-observability-required",
			AuditRetentionMechanism: "external-archive-required",
			BackupMechanism:         "external-backup-required",
			ServiceByComponent: map[string]string{
				"service":   "systemd-service",
				"worker":    "systemd-worker",
				"scheduler": "systemd-timer",
			},
			ServiceByStore: map[string]string{
				"relational": "self-managed-postgres",
				"object":     "filesystem-volume",
				"cache":      "self-managed-redis",
			},
			Notes: []string{
				"availability mechanism is not declared by this profile; it needs an operator declaration",
				"secret storage needs an external vault this profile does not declare",
			},
		},
	}
}

// Profile returns the profile with the given ID.
func Profile(id string) (TargetProfile, bool) {
	for _, p := range Profiles() {
		if p.ID == id {
			return p, true
		}
	}
	return TargetProfile{}, false
}

var firstNumber = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?`)

// latencyMilliseconds matches a value followed by an ms unit, so a percentile
// label such as "p95" is not read as the latency target itself.
var latencyMilliseconds = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s*ms`)

// latencyTargetIn returns the latency value an ms unit follows. It refuses a
// statement that only names a percentile (no value with an ms unit).
func latencyTargetIn(s string) (float64, bool) {
	match := latencyMilliseconds.FindStringSubmatch(s)
	if match == nil {
		return 0, false
	}
	value, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

// firstNumberIn returns the first decimal number in a statement. The sheet's
// statements are prose, so the tool extracts the number it can see and refuses
// (returns ok=false) when there is none.
func firstNumberIn(s string) (float64, bool) {
	m := firstNumber.FindString(s)
	if m == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// normalizeStatement collapses case and whitespace so "JP" and " jp " match
// the profile's declared residency list. It does not attempt synonymy: "Japan"
// does not match "JP".
func normalizeStatement(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// residencyDeclared reports whether the statement names a residency the profile
// declares. The first token is used, because a sheet writes "JP (Tokyo)".
func residencyDeclared(p TargetProfile, statement string) bool {
	token := normalizeStatement(statement)
	if i := strings.IndexAny(token, " ,/("); i >= 0 {
		token = token[:i]
	}
	for _, declared := range p.Residency {
		if strings.EqualFold(token, declared) {
			return true
		}
	}
	return false
}

// EvaluateRequirement returns the profile's verdict for one requirement.
func EvaluateRequirement(p TargetProfile, r Requirement) QualityVerdict {
	qv := QualityVerdict{ID: r.ID, Category: r.Category, Statement: r.Statement, Measured: false}
	switch r.Category {
	case "availability":
		if p.AvailabilityMechanism == "" || p.AvailabilityTier == "" {
			qv.Verdict = VerdictUnresolved
			qv.Reason = "target profile does not declare an availability mechanism"
			return qv
		}
		required, ok := firstNumberIn(r.Statement)
		if !ok {
			qv.Verdict = VerdictUnresolved
			qv.Reason = "requirement statement has no numeric availability target"
			return qv
		}
		declared, err := strconv.ParseFloat(p.AvailabilityTier, 64)
		if err != nil {
			qv.Verdict = VerdictUnresolved
			qv.Reason = "target profile declares an unreadable availability tier"
			return qv
		}
		qv.Mechanism = p.AvailabilityMechanism
		qv.Basis = "profile-declared-availability-tier"
		if required > declared {
			qv.Verdict = VerdictUnsatisfied
			qv.Reason = fmt.Sprintf("requirement %v%% exceeds the declared tier %s%%", required, p.AvailabilityTier)
			return qv
		}
		qv.Verdict = VerdictSatisfied
		return qv
	case "data-residency":
		if residencyDeclared(p, r.Statement) {
			qv.Verdict = VerdictSatisfied
			qv.Mechanism = "declared-residency"
			qv.Basis = "profile-declared-residency"
			return qv
		}
		qv.Verdict = VerdictUnsatisfied
		qv.Reason = "residency statement does not match a residency this profile declares"
		return qv
	case "secret-storage":
		if p.SecretMechanism == "" {
			qv.Verdict = VerdictUnresolved
			qv.Reason = "target profile declares no secret mechanism"
			return qv
		}
		if p.SecretMechanism == "managed" {
			qv.Verdict = VerdictSatisfied
			qv.Mechanism = "managed-secret-store"
			qv.Basis = "profile-declared-secret-mechanism"
			return qv
		}
		qv.Mechanism = p.SecretMechanism
		qv.Verdict = VerdictUnresolved
		qv.Reason = "target profile " + p.SecretMechanism + " and the sheet does not name the vault"
		return qv
	case "throughput":
		if p.ThroughputPerService == 0 {
			qv.Verdict = VerdictUnresolved
			qv.Reason = "target profile declares no throughput assumption"
			return qv
		}
		required, ok := firstNumberIn(r.Statement)
		if !ok {
			qv.Verdict = VerdictUnresolved
			qv.Reason = "requirement statement has no numeric throughput target"
			return qv
		}
		qv.Mechanism = "per-service-budget"
		qv.Basis = "profile-declared-assumption"
		if required > float64(p.ThroughputPerService) {
			qv.Verdict = VerdictUnsatisfied
			qv.Reason = fmt.Sprintf("requirement %v rps exceeds the declared assumption %d rps", required, p.ThroughputPerService)
			return qv
		}
		qv.Verdict = VerdictSatisfied
		return qv
	case "observability":
		return declaredExternalMechanismVerdict(qv, p.ObservabilityMechanism,
			"profile-declared-observability-mechanism",
			"target profile requires an external observability component the sheet does not name")
	case "audit-retention":
		return declaredExternalMechanismVerdict(qv, p.AuditRetentionMechanism,
			"profile-declared-audit-retention-mechanism",
			"target profile requires an external audit archive the sheet does not name")
	case "backup":
		return declaredExternalMechanismVerdict(qv, p.BackupMechanism,
			"profile-declared-backup-mechanism",
			"target profile requires an external backup system the sheet does not name")
	case "latency":
		if p.LatencyBudgetMS == 0 {
			qv.Verdict = VerdictUnresolved
			qv.Reason = "target profile declares no latency assumption"
			return qv
		}
		required, ok := latencyTargetIn(r.Statement)
		if !ok {
			qv.Verdict = VerdictUnresolved
			qv.Reason = "requirement statement has no latency value with an ms unit"
			return qv
		}
		qv.Mechanism = "per-service-latency-assumption"
		qv.Basis = "profile-declared-assumption"
		if required > float64(p.LatencyBudgetMS) {
			qv.Verdict = VerdictUnsatisfied
			qv.Reason = fmt.Sprintf("requirement %v ms exceeds the declared assumption %d ms", required, p.LatencyBudgetMS)
			return qv
		}
		qv.Verdict = VerdictSatisfied
		return qv
	case "security-compliance":
		return declaredExternalMechanismVerdict(qv, p.SecurityMechanism,
			"profile-declared-security-mechanism",
			"target profile requires an external key management system the sheet does not name")
	case "capacity":
		if p.MaxServiceInstances == 0 {
			qv.Verdict = VerdictUnresolved
			qv.Reason = "target profile declares no per-service instance ceiling"
			return qv
		}
		required, ok := firstNumberIn(r.Statement)
		if !ok {
			qv.Verdict = VerdictUnresolved
			qv.Reason = "requirement statement has no numeric instance target"
			return qv
		}
		qv.Mechanism = "per-service-instance-assumption"
		qv.Basis = "profile-declared-assumption"
		if required > float64(p.MaxServiceInstances) {
			qv.Verdict = VerdictUnsatisfied
			qv.Reason = fmt.Sprintf("requirement %v instances exceeds the declared assumption %d instances", required, p.MaxServiceInstances)
			return qv
		}
		qv.Verdict = VerdictSatisfied
		return qv
	case "cost-tier":
		// The prose statement is not parsed into a tier: the structured
		// preferredTier is the only input this comparison reads.
		if p.BillingModel == "" {
			qv.Verdict = VerdictUnresolved
			qv.Reason = "target profile declares no billing model"
			return qv
		}
		if r.PreferredTier == "" {
			qv.Verdict = VerdictUnresolved
			qv.Reason = "cost-tier requirement has no structured preferredTier; statement prose is not parsed"
			return qv
		}
		qv.Mechanism = "declared-billing-model"
		qv.Basis = "profile-declared-billing-model"
		if r.PreferredTier != p.BillingModel {
			qv.Verdict = VerdictUnsatisfied
			qv.Reason = fmt.Sprintf("required cost tier %q is not the declared billing model %q", r.PreferredTier, p.BillingModel)
			return qv
		}
		qv.Verdict = VerdictSatisfied
		return qv
	}
	qv.Verdict = VerdictUnresolved
	qv.Reason = "requirement category is not one this tool evaluates"
	return qv
}

// declaredExternalMechanismVerdict answers a requirement whose profile value is
// either empty (not declared), an external-*-required marker (the target needs a
// component the profile does not declare), or a managed mechanism. The three
// outcomes are unresolved, unresolved with a named reason, and satisfied; a
// managed mechanism is a declaration, never a measurement.
func declaredExternalMechanismVerdict(qv QualityVerdict, mechanism, basis, externalReason string) QualityVerdict {
	switch {
	case mechanism == "":
		qv.Verdict = VerdictUnresolved
		qv.Reason = "target profile declares no mechanism for this requirement"
	case strings.HasPrefix(mechanism, "external-"):
		qv.Mechanism = mechanism
		qv.Verdict = VerdictUnresolved
		qv.Reason = externalReason
	default:
		qv.Mechanism = mechanism
		qv.Basis = basis
		qv.Verdict = VerdictSatisfied
	}
	return qv
}

// placeComponent returns the placement of one component on the profile. A
// profile without a service for the component kind leaves the placement out and
// returns the unresolved entry that explains why.
func placeComponent(p TargetProfile, c Component) (Placement, *Unresolved) {
	service, ok := p.ServiceByComponent[c.Kind]
	if !ok {
		return Placement{}, &Unresolved{
			Code:    "PLACEMENT_SERVICE_NOT_DECLARED",
			Subject: c.ID,
			Reason:  fmt.Sprintf("target %s declares no service for component kind %q", p.ID, c.Kind),
		}
	}
	instances := c.Instances
	if instances < 1 {
		instances = 1
	}
	return Placement{ID: c.ID, Kind: "component", Service: service, Instances: instances}, nil
}

// placeStore returns the placement of one store on the profile.
func placeStore(p TargetProfile, s Store) (Placement, *Unresolved) {
	service, ok := p.ServiceByStore[s.Kind]
	if !ok {
		return Placement{}, &Unresolved{
			Code:    "PLACEMENT_STORE_NOT_DECLARED",
			Subject: s.ID,
			Reason:  fmt.Sprintf("target %s declares no service for store kind %q", p.ID, s.Kind),
		}
	}
	notes := []string{}
	if s.Engine != "" {
		notes = append(notes, "engine "+s.Engine)
	}
	return Placement{ID: s.ID, Kind: "store", Service: service, Notes: notes}, nil
}

// EvaluateTarget returns the plan's evaluation of one target profile.
func EvaluateTarget(p TargetProfile, sheet Sheet) TargetVerdict {
	tv := TargetVerdict{Target: p.ID}
	for _, r := range sheet.Requirements {
		tv.Qualities = append(tv.Qualities, EvaluateRequirement(p, r))
	}
	for _, c := range sheet.Components {
		placement, unresolved := placeComponent(p, c)
		if unresolved != nil {
			tv.Reasons = append(tv.Reasons, unresolved.Reason)
			tv.Verdict = VerdictUnresolved
			continue
		}
		tv.Placements = append(tv.Placements, placement)
	}
	for _, s := range sheet.Stores {
		placement, unresolved := placeStore(p, s)
		if unresolved != nil {
			tv.Reasons = append(tv.Reasons, unresolved.Reason)
			tv.Verdict = VerdictUnresolved
			continue
		}
		tv.Placements = append(tv.Placements, placement)
	}
	worst := VerdictSatisfied
	for _, q := range tv.Qualities {
		if VerdictRank(q.Verdict) < VerdictRank(worst) {
			worst = q.Verdict
		}
	}
	tv.Verdict = worst
	sort.SliceStable(tv.Placements, func(i, j int) bool { return tv.Placements[i].ID < tv.Placements[j].ID })
	return tv
}
