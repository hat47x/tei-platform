package main

import (
	"bytes"
	"encoding/json"
	"sort"
)

// ReconcileState is the closed answer of one placement against one
// observation. It is deliberately weaker than "present" or "covered": an
// imported asset of the same category may be a different instance, and the
// importer already says it does not read identity, configuration or
// relationships.
type ReconcileState string

const (
	// ReconcileCandidate means the observation has at least one asset of the
	// placement's category. It does not mean that asset serves this placement.
	ReconcileCandidate ReconcileState = "candidate"
	// ReconcileAbsent means the observation has no asset of that category. An
	// importer that maps the category is still only one sample of a saved file;
	// absence here is absence in the read bytes, not in the environment.
	ReconcileAbsent ReconcileState = "absent"
)

// ReconcileRow is one placement checked against one observation.
type ReconcileRow struct {
	Placement  string         `json:"placement"`
	Service    string         `json:"service"`
	Category   string         `json:"category"`
	State      ReconcileState `json:"state"`
	Candidates []string       `json:"candidates,omitempty"`
	// Reason names why the state is what it is, in a closed vocabulary.
	Reason string `json:"reason,omitempty"`
}

// ReconcileReport is the result of comparing one target's placements with one
// or more existing-asset observations. It never changes the plan or the
// observations, and the candidate rows do not say which observation an asset
// came from.
type ReconcileReport struct {
	Schema             string         `json:"schema"`
	PlanFingerprint    string         `json:"planFingerprint"`
	Target             string         `json:"target"`
	ObservationSources []SourcePin    `json:"observationSources"`
	Rows               []ReconcileRow `json:"rows"`
	// UnmappedAssets are observation assets whose category is empty or which no
	// placement asked for. They are listed, not dropped.
	UnmappedAssets  []string `json:"unmappedAssets,omitempty"`
	NotCompared     []string `json:"notCompared"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// reconcileSchema is the report's identity.
const reconcileSchema = "tei.infrastructure.reconcile-report/v0"

// placementCategory maps one target profile service to the asset category an
// importer would use. A service with no comparable category is refused.
func placementCategory(target, service string) (string, error) {
	category, ok := serviceCategory(target, service)
	if !ok {
		return "", refuse("RECONCILE_CATEGORY_NOT_DECLARED",
			"placement service %q on target %q has no comparable asset category", service, target)
	}
	return category, nil
}

// serviceCategory is the target x service -> asset category table. It is the
// bridge between the profile's service names and the importer's categories;
// both sides name the same closed set, so a new service or category must be
// added to both and to the tests together.
func serviceCategory(target, service string) (string, bool) {
	key := target + "/" + service
	switch key {
	case "aws/ecs-fargate-service", "aws/ecs-fargate-worker", "gcp/cloud-run-service",
		"gcp/cloud-run-job", "onprem/systemd-service", "onprem/systemd-worker",
		"onprem/systemd-timer", "aws/eventbridge-scheduler", "gcp/cloud-scheduler-job":
		return "compute", true
	case "aws/rds-postgres", "gcp/cloud-sql-postgres", "onprem/self-managed-postgres":
		return "relational", true
	case "aws/s3-bucket", "gcp/gcs-bucket", "onprem/filesystem-volume":
		return "object", true
	case "aws/elasticache-redis", "gcp/memorystore-redis", "onprem/self-managed-redis":
		return "cache", true
	}
	return "", false
}

// Reconcile compares one target's placements with one or more observations.
// Matching is by category only: the report says candidate, never present, and
// it repeats what the inputs do not say. Candidate asset IDs are the union of
// the observations; the report does not attribute an ID to one observation.
func Reconcile(plan Plan, observations []Observation, target string) (ReconcileReport, error) {
	if len(observations) == 0 {
		return ReconcileReport{}, refuse("RECONCILE_NO_OBSERVATION", "reconcile needs at least one observation")
	}
	var tv *TargetVerdict
	for i := range plan.Targets {
		if plan.Targets[i].Target == target {
			tv = &plan.Targets[i]
			break
		}
	}
	if tv == nil {
		return ReconcileReport{}, refuse("TARGET_NOT_IN_PLAN", "target %q was not evaluated by this plan", target)
	}
	fingerprint, err := PlanFingerprint(plan)
	if err != nil {
		return ReconcileReport{}, refuse("PLAN_FINGERPRINT_FAILED", "compute the plan fingerprint: %v", err)
	}
	byCategory := map[string][]string{}
	seenAsset := map[struct{ category, id string }]bool{}
	for _, observation := range observations {
		for _, asset := range observation.Assets {
			if asset.Category == "" {
				continue
			}
			key := struct{ category, id string }{asset.Category, asset.ID}
			if seenAsset[key] {
				// Deduplicate display candidates within a category, not
				// physical assets or IDs across unrelated categories.
				continue
			}
			seenAsset[key] = true
			byCategory[asset.Category] = append(byCategory[asset.Category], asset.ID)
		}
	}
	for _, ids := range byCategory {
		sort.Strings(ids)
	}
	sources := make([]SourcePin, 0, len(observations))
	for _, observation := range observations {
		sources = append(sources, observation.Source)
	}
	sort.SliceStable(sources, func(i, j int) bool {
		if sources[i].Path != sources[j].Path {
			return sources[i].Path < sources[j].Path
		}
		return sources[i].SHA256 < sources[j].SHA256
	})
	report := ReconcileReport{
		Schema:             reconcileSchema,
		PlanFingerprint:    fingerprint,
		Target:             target,
		ObservationSources: sources,
		AuthorityLimits:    AuthorityLimits,
		NotCompared: []string{
			"asset-identity-whether-a-candidate-serves-this-placement",
			"asset-configuration-sizing-and-version",
			"asset-relationships-references-and-ownership",
			"asset-currentness-and-completeness-of-the-saved-file",
			"candidate-asset-to-observation-provenance",
			"placement-verdict-is-not-evidence-that-the-asset-satisfies-it",
		},
	}
	for _, p := range tv.Placements {
		category, err := placementCategory(target, p.Service)
		if err != nil {
			return ReconcileReport{}, err
		}
		row := ReconcileRow{Placement: p.ID, Service: p.Service, Category: category}
		candidates := byCategory[category]
		if len(candidates) == 0 {
			row.State = ReconcileAbsent
			row.Reason = "observations have no asset of this category"
		} else {
			row.State = ReconcileCandidate
			row.Candidates = candidates
			row.Reason = "observations have assets of this category; identity is not compared"
		}
		report.Rows = append(report.Rows, row)
	}
	// An asset whose category no placement uses is listed rather than dropped:
	// the reader decides whether the extra asset is expected.
	used := map[string]bool{}
	for _, row := range report.Rows {
		used[row.Category] = true
	}
	seenUnmapped := map[string]bool{}
	for _, observation := range observations {
		for _, asset := range observation.Assets {
			if seenUnmapped[asset.ID] {
				continue
			}
			if asset.Category == "" || !used[asset.Category] {
				seenUnmapped[asset.ID] = true
				report.UnmappedAssets = append(report.UnmappedAssets, asset.ID)
			}
		}
	}
	sort.Strings(report.UnmappedAssets)
	sort.SliceStable(report.Rows, func(i, j int) bool { return report.Rows[i].Placement < report.Rows[j].Placement })
	return report, nil
}

// readObservationFile reads one observation a previous `import -out` command
// wrote.
func readObservationFile(path string) (Observation, error) {
	raw, _, err := readSource(path)
	if err != nil {
		return Observation{}, refuse("OBSERVATION_UNREADABLE", "%v", err)
	}
	var observation Observation
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&observation); err != nil {
		return Observation{}, refuse("OBSERVATION_UNREADABLE", "decode the observation: %v", err)
	}
	if observation.Schema != ObservationSchema {
		return Observation{}, refuse("OBSERVATION_SCHEMA_UNKNOWN", "observation schema is %q, want %q", observation.Schema, ObservationSchema)
	}
	return observation, nil
}
