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

// pluginPlanJSON serves `plugin-plan` (#4377). It derives a read-only change
// plan from the Workspace the same way every read-only command does, and
// returns the plan the existing resolver and declarations support. It applies
// nothing: no Source edit, no setting change, no data deletion, no Artifact
// change. Applying a plan is a separate, qualified operation (#2550/#2553).
func pluginPlanJSON(out io.Writer, workspacePath, worldPath, environmentID, action, pluginID, pluginLockPath, targetLockPath, sourceIndexPath, incomingPackagePath string, signaturePath string, trustedKeys []string, trustedDirectoryPath, revocationListPath string, extraArgs int) (int, error) {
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
	if action == "install" && incomingPackagePath == "" {
		return resultInvalidArgument(out, "plugin-plan", "plugin-plan -action install requires -package: the plan is never built from bytes the command has not read")
	}
	if action != "install" && incomingPackagePath != "" {
		return resultInvalidArgument(out, "plugin-plan", "-package belongs to -action install")
	}
	if action != "install" {
		if signaturePath != "" || len(trustedKeys) > 0 || trustedDirectoryPath != "" || revocationListPath != "" {
			return resultInvalidArgument(out, "plugin-plan",
				"trust material belongs to -action install: no other action reads an incoming package to check")
		}
	}
	if action != "install" && pluginID == "" {
		return resultInvalidArgument(out, "plugin-plan", "plugin-plan requires -plugin")
	}

	envID, envErr := core.ParseCanonicalID(environmentID)
	if envErr != nil {
		return resultInvalidArgument(out, "plugin-plan", "invalid -environment: "+envErr.Error())
	}
	// install derives the target from the package it verified; the other
	// actions name an already-declared plugin.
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

	// The incoming package is read and verified before the plan sees it, the
	// same way every package-reading command does. An unverified package
	// produces no plan (operations refuses), so the refusal path stays in one
	// place.
	var incoming *plugin.PackageVerification
	var incomingRaw []byte
	if incomingPackagePath != "" {
		raw, readErr := os.ReadFile(incomingPackagePath)
		if readErr != nil {
			return resultInputLoadFailure(out, "plugin-plan", readErr)
		}
		incomingRaw = raw
		verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
		incoming = &verification
		if verification.Verified {
			// The planner names the target from the package itself; the -plugin
			// flag names an already-declared plugin and does not apply here.
			targetID = verification.Plugin.ID
		}
	}

	// The trust material answers the same question about the same bytes that the
	// byte observation asks, read by the same code. Supplying it is what makes
	// the incoming package's signature part of the plan's fact set: a signature
	// asked about and refused stops the plan, while a signature nobody asked
	// about leaves the plan as it was and keeps the ceiling honest.
	if incomingPackagePath != "" {
		material, code, materialErr := loadPluginTrustMaterial("plugin-plan", out, incomingRaw,
			signaturePath, trustedKeys, trustedDirectoryPath, revocationListPath)
		if code != 0 {
			return code, materialErr
		}
		// The plan only accepts a verified incoming package, so attaching the
		// evidence to an unverified one would create an answer nothing reads.
		if incoming.Verified {
			material.applyTo(incoming)
		}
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
		Incoming:                    incoming,
	})
	if planErr != nil {
		var badAction *operations.InvalidPlanActionError
		var unknownEnv *operations.UnknownEnvironmentError
		switch {
		case errors.As(planErr, &badAction):
			return resultInvalidArgument(out, "plugin-plan", "invalid -action: "+planErr.Error())
		case errors.As(planErr, &unknownEnv):
			return emitResult(out, resultFailure("plugin-plan", resultCodeUnknownEnvironment, planErr), 2)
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
