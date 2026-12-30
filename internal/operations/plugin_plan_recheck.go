package operations

import (
	"sort"
)

// A plan snapshot carries the facts from which a read-only preview was derived.
// This file compares a recorded snapshot with facts reconstructed from current
// inputs and names fields that moved. It never applies the preview, edits Source,
// issues a Lock, re-decides, or grants permission.

// PlanSnapshotRecheckSchemaVersion identifies the read-only comparison report.
// The comparison vocabulary is closed and versioned independently of Plan.
const PlanSnapshotRecheckSchemaVersion = "tei.operations.plugin-plan-recheck/v1"

// The closed vocabulary of fields a recheck compares. One word per fact, so a
// caller that learns the words once reads every recheck.
const (
	SnapshotFieldDeclarationFingerprint = "declaration-fingerprint"
	SnapshotFieldSourceFingerprint      = "source-fingerprint"
	// SnapshotFieldSourceProvenance names where the source fingerprint came
	// from. The same field carries two different digests, so a recheck compares
	// the provenance too: otherwise omitting -source-index would compare the
	// manifest's digest against an index's digest and report a movement that
	// did not happen.
	SnapshotFieldSourceProvenance      = "source-fingerprint-provenance"
	SnapshotFieldPluginLockFingerprint = "plugin-lock-fingerprint"
	// SnapshotFieldTargetLockFingerprint compares the lock an update plan was
	// made from. Without it a recheck would vouch for a diff built from a
	// different target lock.
	SnapshotFieldTargetLockFingerprint = "target-lock-fingerprint"
	SnapshotFieldPermission            = "permission"
)

// snapshotFieldOrder is the order a recheck reports in: the vocabulary's names,
// sorted, so the same record and the same current facts always produce the same
// order.
var snapshotFieldOrder = func() []string {
	names := []string{
		SnapshotFieldDeclarationFingerprint,
		SnapshotFieldPermission,
		SnapshotFieldPluginLockFingerprint,
		SnapshotFieldSourceFingerprint,
		SnapshotFieldSourceProvenance,
		SnapshotFieldTargetLockFingerprint,
	}
	sort.Strings(names)
	return names
}()

// SnapshotMovement is one field that moved between the recorded and the current
// snapshot.
type SnapshotMovement struct {
	Field string `json:"field"`
	// Recorded and Current are the two values. A missing value is reported as
	// the empty string: the snapshot does not distinguish absent from empty, and
	// a recheck does not introduce a distinction the plan does not have.
	Recorded string `json:"recorded"`
	Current  string `json:"current"`
}

// PlanSnapshotRecheck is the read-only answer to "are the facts the plan was
// made from still the same".
type PlanSnapshotRecheck struct {
	SchemaVersion string `json:"schemaVersion"`
	// Matches reports that every compared field is unchanged. It is a statement
	// about sameness, not about an edit or permission to apply.
	Matches bool `json:"matches"`
	// Moved is the ordered list of fields that moved. An unchanged field is not
	// listed: a report of sameness does not repeat every fact.
	Moved []SnapshotMovement `json:"moved"`
	// Checked names the fields that were compared.
	Checked []string `json:"checked"`
	// NotEstablished is the fixed ceiling of this projection.
	NotEstablished []string `json:"notEstablished"`
}

// recheckNotEstablished is the fixed ceiling of the recheck: it names what a
// sameness report does not establish.
var recheckNotEstablished = []string{
	"apply",
	"permission-grant",
	"runtime-authority",
	"consumer-adoption",
}

// snapshotField is one compared fact, before it is ordered or reported.
type snapshotField struct {
	name     string
	recorded string
	current  string
}

// RecheckPlanSnapshot compares the recorded facts with the same plan inputs
// rebuilt from the current Workspace.
func RecheckPlanSnapshot(recorded, current PlanSnapshot) PlanSnapshotRecheck {
	fields := []snapshotField{
		{SnapshotFieldDeclarationFingerprint, recorded.DeclarationFingerprint, current.DeclarationFingerprint},
		{SnapshotFieldSourceFingerprint, recorded.SourceFingerprint, current.SourceFingerprint},
		{SnapshotFieldSourceProvenance, recorded.SourceFingerprintProvenance, current.SourceFingerprintProvenance},
		{SnapshotFieldPluginLockFingerprint, recorded.PluginLockFingerprint, current.PluginLockFingerprint},
		{SnapshotFieldTargetLockFingerprint, recorded.TargetLockFingerprint, current.TargetLockFingerprint},
		{SnapshotFieldPermission, recorded.Permission, current.Permission},
	}
	byField := make(map[string]snapshotField, len(fields))
	for _, field := range fields {
		byField[field.name] = field
	}

	out := PlanSnapshotRecheck{
		SchemaVersion:  PlanSnapshotRecheckSchemaVersion,
		Matches:        true,
		Moved:          []SnapshotMovement{},
		Checked:        []string{},
		NotEstablished: append([]string(nil), recheckNotEstablished...),
	}
	// Walk the vocabulary in its fixed order so the report is deterministic.
	for _, name := range snapshotFieldOrder {
		field, ok := byField[name]
		if !ok {
			continue
		}
		out.Checked = append(out.Checked, name)
		if field.recorded != field.current {
			out.Matches = false
			out.Moved = append(out.Moved, SnapshotMovement{Field: name, Recorded: field.recorded, Current: field.current})
		}
	}
	return out
}

// VerifyPlanDigest reports whether a recorded plan's digest matches its content.
// It is a record-integrity check, not a judgement on plan decisions or authority.
func VerifyPlanDigest(plan Plan) bool {
	if plan.Digest == "" {
		return false
	}
	return planDigest(plan) == plan.Digest
}
