package operations

import (
	"sort"
)

// A plan's snapshot is the fact set the plan was made from. An applier rechecks
// it before applying and changes nothing when one field has moved (#2550). This
// file is that recheck: it compares a recorded snapshot with the facts that hold
// now and names every field that moved.
//
// It never applies, never re-decides and never grants. A movement is a reason
// applying the plan would be unsafe, not a refusal of the plan: the answer is
// still a completed observation.

// PlanSnapshotRecheckSchemaVersion identifies the read-only recheck report.
const PlanSnapshotRecheckSchemaVersion = "tei.operations.plugin-plan-recheck/v0"

// The closed vocabulary of fields a recheck compares. One word per fact, so a
// caller that learns the words once reads every recheck.
const (
	SnapshotFieldSettingsVersion        = "settings-version"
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
	SnapshotFieldTargetLockFingerprint   = "target-lock-fingerprint"
	SnapshotFieldPermission              = "permission"
	SnapshotFieldIncomingDefinition      = "incoming-definition-fingerprint"
	SnapshotFieldIncomingArtifactDigest  = "incoming-artifact-digest"
	SnapshotFieldIncomingTrustSignature  = "incoming-trust-signature"
	SnapshotFieldIncomingTrustPublisher  = "incoming-trust-publisher"
	SnapshotFieldIncomingTrustKey        = "incoming-trust-key-fingerprint"
	SnapshotFieldIncomingTrustKeyBinding = "incoming-trust-key-binding"
	SnapshotFieldIncomingTrustRevocation = "incoming-trust-revocation-asked"
)

// snapshotFieldOrder is the order a recheck reports in: the vocabulary's names,
// sorted, so the same record and the same current facts always produce the same
// order.
var snapshotFieldOrder = func() []string {
	names := []string{
		SnapshotFieldDeclarationFingerprint,
		SnapshotFieldIncomingArtifactDigest,
		SnapshotFieldIncomingDefinition,
		SnapshotFieldIncomingTrustKey,
		SnapshotFieldIncomingTrustKeyBinding,
		SnapshotFieldIncomingTrustPublisher,
		SnapshotFieldIncomingTrustRevocation,
		SnapshotFieldIncomingTrustSignature,
		SnapshotFieldPermission,
		SnapshotFieldPluginLockFingerprint,
		SnapshotFieldSettingsVersion,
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
	// about sameness, not about permission to apply.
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
	"install-or-enable",
}

// snapshotField is one compared fact, before it is ordered or reported.
type snapshotField struct {
	name     string
	recorded string
	current  string
}

// RecheckPlanSnapshot compares a recorded snapshot with the snapshot the plan
// would be made from now.
//
// The incoming facts are compared only when both sides carry them: the caller
// that wants them compares rebuilt them by supplying the same inputs, and a
// caller that supplies no incoming package gets the same refusal the plan itself
// gives rather than a fabricated "moved".
func RecheckPlanSnapshot(recorded, current PlanSnapshot) PlanSnapshotRecheck {
	fields := []snapshotField{
		{SnapshotFieldDeclarationFingerprint, recorded.DeclarationFingerprint, current.DeclarationFingerprint},
		{SnapshotFieldSourceFingerprint, recorded.SourceFingerprint, current.SourceFingerprint},
		{SnapshotFieldSourceProvenance, recorded.SourceFingerprintProvenance, current.SourceFingerprintProvenance},
		{SnapshotFieldPluginLockFingerprint, recorded.PluginLockFingerprint, current.PluginLockFingerprint},
		{SnapshotFieldTargetLockFingerprint, recorded.TargetLockFingerprint, current.TargetLockFingerprint},
		{SnapshotFieldPermission, recorded.Permission, current.Permission},
		{SnapshotFieldSettingsVersion, settingsVersionText(recorded.SettingsVersion), settingsVersionText(current.SettingsVersion)},
	}
	if recorded.Incoming != nil && current.Incoming != nil {
		fields = append(fields,
			snapshotField{SnapshotFieldIncomingDefinition, recorded.Incoming.DefinitionFingerprint, current.Incoming.DefinitionFingerprint},
			snapshotField{SnapshotFieldIncomingArtifactDigest, recorded.Incoming.ArtifactDigest, current.Incoming.ArtifactDigest},
			snapshotField{SnapshotFieldIncomingTrustSignature, recorded.Incoming.Trust.Signature, current.Incoming.Trust.Signature},
			snapshotField{SnapshotFieldIncomingTrustPublisher, recorded.Incoming.Trust.Publisher, current.Incoming.Trust.Publisher},
			snapshotField{SnapshotFieldIncomingTrustKey, recorded.Incoming.Trust.PublicKeyFingerprint, current.Incoming.Trust.PublicKeyFingerprint},
			snapshotField{SnapshotFieldIncomingTrustKeyBinding, recorded.Incoming.Trust.KeyBinding, current.Incoming.Trust.KeyBinding},
			snapshotField{SnapshotFieldIncomingTrustRevocation, boolText(recorded.Incoming.Trust.RevocationAsked), boolText(current.Incoming.Trust.RevocationAsked)},
		)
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
	// Walk the vocabulary in its fixed order so the report is deterministic, and
	// only name fields this recheck actually compared: an incoming field on a
	// plan without an incoming package was not compared and is not checked.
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

// settingsVersionText renders the settings version the same way the comparison
// reads it: absent and empty are the same fact.
func settingsVersionText(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// boolText renders an asked-question flag as the report's value. The snapshot
// vocabulary is words, so a boolean is reported as "true" or "false" rather than
// introducing a second type into the table.
func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// VerifyPlanDigest reports whether a recorded plan carries the digest of its own
// content. It is the check that the thing being rechecked is a plan as the
// planner produced it, not that its decisions are right: the snapshot comparison
// answers that.
func VerifyPlanDigest(plan Plan) bool {
	if plan.Digest == "" {
		return false
	}
	return planDigest(plan) == plan.Digest
}
