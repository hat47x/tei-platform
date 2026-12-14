package main

import (
	"fmt"
	"sort"
	"strings"
)

// GenerateArtifacts is the one generation entry point. It refuses an
// unsatisfied target and an unrequired target instead of generating around
// them, and it records the target's verdict and the generator's declared
// ceiling in the same record as the files it wrote.
func GenerateArtifacts(plan Plan, target, generatorID string) (Record, []genFile, error) {
	var tv *TargetVerdict
	for i := range plan.Targets {
		if plan.Targets[i].Target == target {
			tv = &plan.Targets[i]
			break
		}
	}
	if tv == nil {
		return Record{}, nil, refuse("TARGET_NOT_IN_PLAN",
			"target %q was not evaluated by this plan; a generation does not add a target", target)
	}
	if tv.Verdict == VerdictUnsatisfied {
		return Record{}, nil, refuse("GENERATION_TARGET_UNSATISFIED",
			"target %q is unsatisfied for a requirement; fix the sheet or the requirement before generating", target)
	}
	generator, err := FindGenerator(target, generatorID)
	if err != nil {
		return Record{}, nil, err
	}
	files, err := generator.Emit(plan, *tv)
	if err != nil {
		return Record{}, nil, err
	}
	if len(files) == 0 {
		return Record{}, nil, refuse("GENERATION_EMPTY", "generator %q produced no file", generatorID)
	}
	fingerprint, err := PlanFingerprint(plan)
	if err != nil {
		return Record{}, nil, refuse("GENERATION_FINGERPRINT_FAILED", "compute the plan fingerprint: %v", err)
	}
	record := Record{
		Schema:          RecordSchema,
		PlanFingerprint: fingerprint,
		Target:          target,
		TargetVerdict:   tv.Verdict,
		Generator:       generator.ID,
		NotEstablished:  append([]string{}, generator.NotEstablished...),
		AuthorityLimits: AuthorityLimits,
	}
	for _, tvOutcome := range tv.Qualities {
		if tvOutcome.Verdict != VerdictSatisfied {
			record.Warnings = append(record.Warnings,
				fmt.Sprintf("requirement %s is %s on %s", tvOutcome.ID, tvOutcome.Verdict, target))
		}
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	for _, f := range files {
		record.Files = append(record.Files, RecordFile{Path: f.Path, SHA256: digestBytes([]byte(f.Content))})
	}
	return record, files, nil
}

// symbol turns a canonical-ish identifier into a CamelCase symbol usable as a
// CloudFormation logical ID, a Terraform resource name, or a TypeScript
// variable. The mapping is deterministic and total; a collision it creates is
// refused by the generator, never resolved by appending an index.
func symbol(id string) string {
	var b strings.Builder
	upper := true
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z':
			if upper {
				b.WriteRune(r - 'a' + 'A')
			} else {
				b.WriteRune(r)
			}
			upper = false
		case r >= 'A' && r <= 'Z':
			if upper {
				b.WriteRune(r)
			} else {
				b.WriteRune(r)
			}
			upper = false
		case r >= '0' && r <= '9':
			b.WriteRune(r)
			upper = false
		default:
			upper = true
		}
	}
	s := b.String()
	if s == "" {
		return "X"
	}
	if s[0] >= '0' && s[0] <= '9' {
		return "X" + s
	}
	return s
}

// terraformName is the resource local name form for one placement: symbols are
// camel case in CloudFormation and CDK; Terraform names are lower snake case.
func terraformName(id string) string {
	var b strings.Builder
	prevUnderscore := false
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevUnderscore = false
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r - 'A' + 'a')
			prevUnderscore = false
		default:
			if !prevUnderscore && b.Len() > 0 {
				b.WriteRune('_')
				prevUnderscore = true
			}
		}
	}
	s := strings.Trim(b.String(), "_")
	if s == "" {
		return "x"
	}
	if s[0] >= '0' && s[0] <= '9' {
		return "x_" + s
	}
	return s
}

// checkCollisions refuses a symbol table in which two placements map to the
// same logical name. Two different placements under one name would make the
// generated artifact claim one resource where the plan has two.
func checkCollisions(kind string, names map[string]string) error {
	seen := map[string]string{}
	for id, name := range names {
		if other, exists := seen[name]; exists {
			return refuse("GENERATION_LOGICAL_ID_COLLISION",
				"%s logical id %q is produced by both %q and %q", kind, name, other, id)
		}
		seen[name] = id
	}
	return nil
}

// placementSymbols returns the symbol for every placement in a deterministic
// ID-sorted order.
func placementSymbols(tv TargetVerdict, form func(string) string) ([]string, map[string]string, error) {
	ids := make([]string, 0, len(tv.Placements))
	names := map[string]string{}
	for _, p := range tv.Placements {
		ids = append(ids, p.ID)
		names[p.ID] = form(p.ID)
	}
	sort.Strings(ids)
	if err := checkCollisions("placement", names); err != nil {
		return nil, nil, err
	}
	return ids, names, nil
}

// generationNote is the fixed provenance comment every generated text file
// starts with. A reader who opens one generated file alone can see which plan
// and target produced it.
func generationNote(plan Plan, tv TargetVerdict, target, generator string) string {
	return fmt.Sprintf("generated by tei-infrastructure-composition; plan %s; target %s (%s); generator %s; source %s",
		plan.ID, target, tv.Verdict, generator, plan.Source.SHA256)
}
