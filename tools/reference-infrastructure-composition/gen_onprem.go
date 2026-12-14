package main

import (
	"fmt"
	"strconv"
	"strings"
)

// yamlQuote quotes one YAML scalar. The manifest is a local plan file; quoting
// every value keeps a placement ID or a requirement statement from changing the
// document's shape.
func yamlQuote(s string) string { return strconv.Quote(s) }

// generateOnPremManifest emits the on-premise deployment manifest: a plan of
// units a human (or another tool) applies. It is not a CloudFormation or CDK
// target, and it does not name Terraform, because those IaC vocabularies are
// not derived for a site the sheet does not describe.
func generateOnPremManifest(plan Plan, tv TargetVerdict) ([]genFile, error) {
	if tv.Target != "onprem" {
		return nil, refuse("GENERATION_TARGET_NOT_APPLICABLE", "on-prem manifest generation is declared for onprem, not %q", tv.Target)
	}
	fingerprint, err := PlanFingerprint(plan)
	if err != nil {
		return nil, refuse("GENERATION_FINGERPRINT_FAILED", "compute the plan fingerprint: %v", err)
	}
	ids, names, err := placementSymbols(tv, symbol)
	if err != nil {
		return nil, err
	}
	_ = names
	var b strings.Builder
	b.WriteString("# " + generationNote(plan, tv, tv.Target, "onprem-manifest") + "\n")
	b.WriteString("schema: \"tei.infrastructure.onprem-manifest/v0\"\n")
	fmt.Fprintf(&b, "plan: %s\n", yamlQuote(plan.ID))
	fmt.Fprintf(&b, "planFingerprint: %s\n", yamlQuote(fingerprint))
	fmt.Fprintf(&b, "target: %s\n", yamlQuote(tv.Target))
	fmt.Fprintf(&b, "targetVerdict: %s\n", yamlQuote(string(tv.Verdict)))
	b.WriteString("authorityLimits:\n")
	for _, limit := range AuthorityLimits {
		fmt.Fprintf(&b, "  - %s\n", yamlQuote(limit))
	}
	b.WriteString("requirements:\n")
	for _, q := range tv.Qualities {
		fmt.Fprintf(&b, "  - id: %s\n", yamlQuote(q.ID))
		fmt.Fprintf(&b, "    category: %s\n", yamlQuote(q.Category))
		fmt.Fprintf(&b, "    verdict: %s\n", yamlQuote(string(q.Verdict)))
		if q.Mechanism != "" {
			fmt.Fprintf(&b, "    mechanism: %s\n", yamlQuote(q.Mechanism))
		}
		if q.Reason != "" {
			fmt.Fprintf(&b, "    reason: %s\n", yamlQuote(q.Reason))
		}
	}
	b.WriteString("units:\n")
	for _, id := range ids {
		p := placementByID(tv, id)
		fmt.Fprintf(&b, "  - id: %s\n", yamlQuote(p.ID))
		fmt.Fprintf(&b, "    kind: %s\n", yamlQuote(p.Kind))
		fmt.Fprintf(&b, "    service: %s\n", yamlQuote(p.Service))
		if p.Instances > 0 {
			fmt.Fprintf(&b, "    instances: %d\n", p.Instances)
		}
		for _, note := range p.Notes {
			_ = note
		}
	}
	b.WriteString("notDerived:\n")
	for _, item := range []string{
		"host-assignment",
		"package-versions",
		"network-topology-and-firewall",
		"backup-and-restore",
		"secret-vault-and-credential-delivery",
		"systemd-unit-contents",
		"rollout-and-rollback-procedure",
	} {
		fmt.Fprintf(&b, "  - %s\n", yamlQuote(item))
	}
	return []genFile{{Path: "onprem/deploy-plan.yaml", Content: []byte(b.String())}}, nil
}
