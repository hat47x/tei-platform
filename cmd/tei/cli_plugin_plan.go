package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/plugin"
)

// pluginPlanJSON serves the read-only preview of an explicit Workspace edit
// (#4377/#7155). It neither edits the selection Source nor writes the shared
// lock; those are separate, explicit human operations.
func pluginPlanJSON(out io.Writer, workspacePath, worldPath, environmentID, action, pluginID, pluginLockPath, targetLockPath, sourceIndexPath string, extraArgs int) (int, error) {
	if (workspacePath == "") == (worldPath == "") {
		return resultInvalidArgument(out, "plugin-plan", "plugin-plan requires exactly one of -workspace or -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-plan", "plugin-plan does not accept positional arguments")
	}
	if environmentID == "" {
		return resultInvalidArgument(out, "plugin-plan", "plugin-plan requires -environment")
	}
	if action == "" {
		return resultInvalidArgument(out, "plugin-plan", "plugin-plan requires -action")
	}
	if operations.IsPlanAction(action) && action != operations.PlanActionUpdate && targetLockPath != "" {
		return resultInvalidArgument(out, "plugin-plan", "-target-lock is only valid with -action update")
	}
	if pluginID == "" {
		return resultInvalidArgument(out, "plugin-plan", "plugin-plan requires -plugin")
	}

	envID, envErr := core.ParseCanonicalID(environmentID)
	if envErr != nil {
		return resultInvalidArgument(out, "plugin-plan", "invalid -environment: "+envErr.Error())
	}
	// The target is an already-declared plugin. The caller edits the environment
	// row separately when considering an enable.
	var targetID core.CanonicalID
	if pluginID != "" {
		parsed, pluginErr := core.ParseCanonicalID(pluginID)
		if pluginErr != nil {
			return resultInvalidArgument(out, "plugin-plan", "invalid -plugin: "+pluginErr.Error())
		}
		targetID = parsed
	}

	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-plan", err)
	}

	var lock *plugin.Lock
	if pluginLockPath != "" {
		decoded, decodeErr := decodePluginLockFile(pluginLockPath)
		if decodeErr != nil {
			// A lock whose bytes are unusable is an input problem and keeps the
			// existing code, so the same bad lock is classified the same way
			// whichever command reads it (#3184).
			return emitResult(out, resultFailure("plugin-plan", resultCodeInvalidPluginLock, decodeErr), 2)
		}
		lock = &decoded
	}
	var targetLock *plugin.Lock
	if targetLockPath != "" {
		decoded, decodeErr := decodePluginLockFile(targetLockPath)
		if decodeErr != nil {
			return emitResult(out, resultFailure("plugin-plan", resultCodeInvalidPluginLock, decodeErr), 2)
		}
		targetLock = &decoded
	}

	// The plan snapshot records the Source it was read at. An explicit
	// -source-index file binds it to that index; otherwise the Workspace
	// manifest identity is the fingerprint.
	// The fingerprint and its provenance are recorded together. The same field
	// carries two different digests, so a recheck that keeps only the digest
	// cannot rebuild the fact it is comparing.
	sourceFingerprint := ""
	sourceProvenance := ""
	if sourceIndexPath != "" {
		fp, fpErr := sourceIndexFingerprint(sourceIndexPath)
		if fpErr != nil {
			return resultInvalidArgument(out, "plugin-plan", "invalid -source-index: "+fpErr.Error())
		}
		sourceFingerprint = fp
		sourceProvenance = operations.SourceFingerprintProvenanceSourceIndex
	} else if identity != nil {
		sourceFingerprint = identity.Manifest.SHA256
		sourceProvenance = operations.SourceFingerprintProvenanceManifest
	}

	plan, planErr := operations.PluginPlan(operations.PluginPlanInput{
		Plugins:                     w.Plugins,
		Bundles:                     w.Bundles,
		Environments:                w.Environments,
		Environment:                 envID,
		Action:                      action,
		Plugin:                      targetID,
		Lock:                        lock,
		TargetLock:                  targetLock,
		SourceFingerprint:           sourceFingerprint,
		SourceFingerprintProvenance: sourceProvenance,
	})
	if planErr != nil {
		var badAction *operations.InvalidPlanActionError
		var unknownEnv *operations.UnknownEnvironmentError
		switch {
		case errors.As(planErr, &badAction):
			return resultInvalidArgument(out, "plugin-plan", "invalid -action: "+planErr.Error())
		case errors.As(planErr, &unknownEnv):
			return emitResult(out, resultFailure("plugin-plan", resultCodeUnknownEnvironment, planErr), 2)
		case plugin.IsInvalidLock(planErr), plugin.IsLockMismatch(planErr):
			return emitResult(out, resultFailure("plugin-plan", resultCodeInvalidPluginLock, planErr), 2)
		default:
			return emitResult(out, resultFailure("plugin-plan", resultCodePluginResolveFailed, planErr), 2)
		}
	}

	return emitResult(out, resultEnvelopeWithWorkspace("plugin-plan", "", plan, identity), 0)
}

// sourceIndexFingerprint is the byte照合 of a source-index file, so a plan can
// name the exact index it was read against without carrying the index itself.
func sourceIndexFingerprint(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
