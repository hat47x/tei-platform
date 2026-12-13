package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/plugin"
)

// pluginPlanRecheckReport is the read-only answer to "are the facts this plan
// was made from still the same". It carries the recorded plan's identity, the
// sameness answer, and the movements; it never applies, never re-decides and
// never grants.
type pluginPlanRecheckReport struct {
	SchemaVersion string                         `json:"schemaVersion"`
	Action        string                         `json:"action"`
	Environment   string                         `json:"environment"`
	PlanDigest    string                         `json:"planDigest"`
	Recheck       operations.PlanSnapshotRecheck `json:"recheck"`
	// AuthorityLimits names what this answer does not do, at the envelope as
	// well as inside the recheck, so a caller that reads one level still sees it.
	AuthorityLimits []string `json:"authorityLimits"`
}

// pluginPlanRecheckJSON serves `plugin-plan-recheck` (#2550). It reads a plan
// the planner produced, checks that the plan is the plan it says it is, rebuilds
// the facts that hold now through the same code path the planner uses, and names
// every field that moved.
//
// A movement is not a refusal of the plan: applying it would be unsafe, which is
// the recheck's answer, and applying remains a separate qualified operation.
func pluginPlanRecheckJSON(out io.Writer, planPath, workspacePath, worldPath, incomingPackagePath string, signaturePath string, trustedKeys []string, trustedDirectoryPath, revocationListPath, pluginLockPath, targetLockPath, sourceIndexPath string, extraArgs int) (int, error) {
	if planPath == "" {
		return resultInvalidArgument(out, "plugin-plan-recheck", "plugin-plan-recheck requires -plan: the recorded plan is the thing being rechecked")
	}
	if (workspacePath == "") == (worldPath == "") {
		return resultInvalidArgument(out, "plugin-plan-recheck", "plugin-plan-recheck requires exactly one of -workspace or -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-plan-recheck", "plugin-plan-recheck does not accept positional arguments")
	}
	planBytes, err := os.ReadFile(planPath)
	if err != nil {
		return resultInputLoadFailure(out, "plugin-plan-recheck", err)
	}
	recorded, decodeErr := decodeRecordedPlan(planBytes)
	if decodeErr != nil {
		return resultInvalidArgument(out, "plugin-plan-recheck", decodeErr.Error())
	}
	// The digest is the planner's own check that the bytes are a plan it produced.
	// Without it, the recheck would be comparing facts to something that was never
	// a plan.
	if !operations.VerifyPlanDigest(recorded) {
		return emitResult(out, resultFailure("plugin-plan-recheck", resultCodeInvalidPlanDigest,
			errors.New("the recorded plan does not carry the digest of its own content; it is not a plan as the planner produced it")), 2)
	}
	action := recorded.Action
	if action == "" {
		return resultInvalidArgument(out, "plugin-plan-recheck", "the recorded plan names no action")
	}
	if !operations.IsPlanAction(action) {
		return resultInvalidArgument(out, "plugin-plan-recheck", "invalid recorded action: "+action)
	}
	if recorded.Environment == "" {
		return resultInvalidArgument(out, "plugin-plan-recheck", "the recorded plan names no environment")
	}
	envID, envErr := core.ParseCanonicalID(recorded.Environment)
	if envErr != nil {
		return resultInvalidArgument(out, "plugin-plan-recheck", "invalid recorded environment: "+envErr.Error())
	}

	// The same inputs the plan needed. Asking for them is what keeps the recheck
	// from fabricating a movement: a fact it cannot rebuild is an input problem.
	if action == operations.PlanActionInstall && incomingPackagePath == "" {
		return resultInvalidArgument(out, "plugin-plan-recheck",
			"the recorded plan was made from an incoming package; recheck requires -package")
	}
	if action != operations.PlanActionInstall && incomingPackagePath != "" {
		return resultInvalidArgument(out, "plugin-plan-recheck", "-package belongs to a recorded install plan")
	}
	if action != operations.PlanActionInstall &&
		(signaturePath != "" || len(trustedKeys) > 0 || trustedDirectoryPath != "" || revocationListPath != "") {
		return resultInvalidArgument(out, "plugin-plan-recheck",
			"trust material belongs to a recorded install plan: no other action reads an incoming package")
	}
	if recorded.Snapshot.PluginLockFingerprint != "" && pluginLockPath == "" {
		return resultInvalidArgument(out, "plugin-plan-recheck",
			"the recorded plan was made with a plugin lock; recheck requires -plugin-lock")
	}
	// An update is made from two locks. The recorded diff only describes what
	// those two said, so the target lock is rebuilt too rather than substituted.
	if recorded.Snapshot.TargetLockFingerprint != "" && targetLockPath == "" {
		return resultInvalidArgument(out, "plugin-plan-recheck",
			"the recorded plan was made from a target lock; recheck requires -target-lock")
	}
	// The source fingerprint carries two different digests. A recheck that
	// substituted the other provenance would report a movement that did not
	// happen, so the recorded provenance decides which input is required.
	switch recorded.Snapshot.SourceFingerprintProvenance {
	case operations.SourceFingerprintProvenanceSourceIndex:
		if sourceIndexPath == "" {
			return resultInvalidArgument(out, "plugin-plan-recheck",
				"the recorded plan's source fingerprint came from a Source Index; recheck requires -source-index")
		}
	case operations.SourceFingerprintProvenanceManifest:
		if sourceIndexPath != "" {
			return resultInvalidArgument(out, "plugin-plan-recheck",
				"the recorded plan's source fingerprint came from the Workspace manifest; do not pass -source-index, which would compare a different fact")
		}
	}

	w, identity, loadErr := loadWorldWithIdentity(worldPath, workspacePath)
	if loadErr != nil {
		return resultLoadFailure(out, "plugin-plan-recheck", loadErr)
	}

	var incoming *plugin.PackageVerification
	if incomingPackagePath != "" {
		raw, readErr := os.ReadFile(incomingPackagePath)
		if readErr != nil {
			return resultInputLoadFailure(out, "plugin-plan-recheck", readErr)
		}
		verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
		incoming = &verification
		material, code, materialErr := loadPluginTrustMaterial("plugin-plan-recheck", out, raw,
			signaturePath, trustedKeys, trustedDirectoryPath, revocationListPath)
		if code != 0 {
			return code, materialErr
		}
		if verification.Verified {
			material.applyTo(incoming)
		}
	}

	var pluginLock *plugin.Lock
	if pluginLockPath != "" {
		decoded, decodeErr := decodePluginLockFile(pluginLockPath)
		if decodeErr != nil {
			return emitResult(out, resultFailure("plugin-plan-recheck", resultCodeInvalidPluginLock, decodeErr), 2)
		}
		pluginLock = &decoded
	}
	var targetLock *plugin.Lock
	if targetLockPath != "" {
		decoded, decodeErr := decodePluginLockFile(targetLockPath)
		if decodeErr != nil {
			return emitResult(out, resultFailure("plugin-plan-recheck", resultCodeInvalidPluginLock, decodeErr), 2)
		}
		targetLock = &decoded
	}

	// The Source fingerprint is rebuilt the way the planner rebuilt it.
	// The current fact is rebuilt with the same provenance the record names. The
	// guard above already refused a substituted input, so this switch can only
	// reproduce the recorded provenance.
	sourceFingerprint := ""
	sourceProvenance := ""
	switch {
	case sourceIndexPath != "":
		fp, fpErr := sourceIndexFingerprint(sourceIndexPath)
		if fpErr != nil {
			return resultInvalidArgument(out, "plugin-plan-recheck", "invalid -source-index: "+fpErr.Error())
		}
		sourceFingerprint = fp
		sourceProvenance = operations.SourceFingerprintProvenanceSourceIndex
	case identity != nil:
		sourceFingerprint = identity.Manifest.SHA256
		sourceProvenance = operations.SourceFingerprintProvenanceManifest
	}

	// The recorded plan's target, as the plan itself named it.
	pluginID := recorded.Requested.Plugin
	var targetID core.CanonicalID
	if pluginID != "" {
		parsed, pluginErr := core.ParseCanonicalID(pluginID)
		if pluginErr != nil {
			return resultInvalidArgument(out, "plugin-plan-recheck", "invalid recorded plugin: "+pluginErr.Error())
		}
		targetID = parsed
	}
	if action == operations.PlanActionInstall && incoming != nil && incoming.Verified {
		targetID = incoming.Plugin.ID
	}

	currentPlan, planErr := operations.PluginPlan(operations.PluginPlanInput{
		Plugins:                     w.Plugins,
		Bundles:                     w.Bundles,
		Environments:                w.Environments,
		Environment:                 envID,
		Action:                      action,
		Plugin:                      targetID,
		Lock:                        pluginLock,
		TargetLock:                  targetLock,
		SourceFingerprint:           sourceFingerprint,
		SourceFingerprintProvenance: sourceProvenance,
		Incoming:                    incoming,
	})
	if planErr != nil {
		var badAction *operations.InvalidPlanActionError
		var unknownEnv *operations.UnknownEnvironmentError
		switch {
		case errors.As(planErr, &badAction):
			return resultInvalidArgument(out, "plugin-plan-recheck", "invalid recorded action: "+planErr.Error())
		case errors.As(planErr, &unknownEnv):
			return emitResult(out, resultFailure("plugin-plan-recheck", resultCodeUnknownEnvironment, planErr), 2)
		default:
			return emitResult(out, resultFailure("plugin-plan-recheck", resultCodePluginResolveFailed, planErr), 2)
		}
	}

	recheck := operations.RecheckPlanSnapshot(recorded.Snapshot, currentPlan.Snapshot)
	report := pluginPlanRecheckReport{
		SchemaVersion: resultSchemaVersion("plugin-plan-recheck"),
		Action:        action,
		Environment:   recorded.Environment,
		PlanDigest:    recorded.Digest,
		Recheck:       recheck,
		AuthorityLimits: []string{
			"this is a read-only comparison of the recorded facts with the facts that hold now",
			"a movement is not a refusal of the plan: it says applying it would be unsafe",
			"it does not apply, re-decide, approve or grant anything; applying is a separate qualified operation",
		},
	}
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-plan-recheck", "", report, identity), 0)
}

// decodeRecordedPlan accepts the plan as the CLI printed it (an envelope whose
// result is the plan) or the bare plan document, so a caller can recheck the
// file it saved without reshaping it. It insists on ok:true when the envelope
// says otherwise: a failed plan is not a plan to recheck.
func decodeRecordedPlan(planBytes []byte) (operations.Plan, error) {
	var envelope struct {
		OK     *bool           `json:"ok"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(planBytes, &envelope); err == nil && envelope.OK != nil {
		if !*envelope.OK {
			return operations.Plan{}, errors.New("the recorded plan is a failed envelope, not a plan")
		}
		if len(envelope.Result) == 0 {
			return operations.Plan{}, errors.New("the recorded envelope carries no plan")
		}
		var plan operations.Plan
		if err := json.Unmarshal(envelope.Result, &plan); err != nil {
			return operations.Plan{}, fmt.Errorf("the recorded plan cannot be decoded: %w", err)
		}
		return plan, nil
	}
	var plan operations.Plan
	if err := json.Unmarshal(planBytes, &plan); err != nil {
		return operations.Plan{}, fmt.Errorf("the recorded plan cannot be decoded: %w", err)
	}
	return plan, nil
}
