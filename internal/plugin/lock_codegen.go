package plugin

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"tei/internal/core"
)

// LockedGenerator pins the Source bytes of a generation-time component.
type LockedGenerator struct {
	Identity
	SourceDigest string `json:"sourceDigest"`
}

// ResolveLockedGenerator checks the bytes the caller is about to evaluate.
// A Runtime Plugin entry does not satisfy a generation-time pin.
func ResolveLockedGenerator(lock Lock, identity Identity, source []byte) (LockedGenerator, error) {
	if err := validatePluginLock(lock); err != nil {
		return LockedGenerator{}, err
	}
	for _, pinned := range lock.Generators {
		if pinned.Identity != identity {
			continue
		}
		if pinned.SourceDigest != fmt.Sprintf("sha256:%x", sha256.Sum256(source)) {
			return LockedGenerator{}, lockMismatch("Generator Source digest differs from the lock for %s@%s", identity.ID, identity.Version)
		}
		return pinned, nil
	}
	return LockedGenerator{}, lockMismatch("generator %s@%s is not in the lock", identity.ID, identity.Version)
}

func validateCodegenPins(lock Lock) error {
	if len(lock.Generators) == 0 && len(lock.GenerationInputs) == 0 {
		return nil
	}
	if lock.FormatVersion != CodegenLockFormatVersion {
		return fmt.Errorf("plugin lock format %d cannot contain generation pins", lock.FormatVersion)
	}
	seen := make(map[Identity]bool, len(lock.Generators))
	for _, pin := range lock.Generators {
		if _, err := core.ParseCanonicalID(string(pin.ID)); err != nil {
			return fmt.Errorf("locked generator ID: %w", err)
		}
		if !core.ValidNumericVersion(pin.Version) {
			return fmt.Errorf("locked generator %s version %q must be major.minor.patch", pin.ID, pin.Version)
		}
		if err := validateBuildDigest("locked Generator Source digest", pin.SourceDigest); err != nil {
			return err
		}
		if seen[pin.Identity] {
			return fmt.Errorf("locked generator %s@%s is declared more than once", pin.ID, pin.Version)
		}
		seen[pin.Identity] = true
	}
	return validateGenerationInputs(lock.GenerationInputs)
}

// GenerationPinSource supplies the actual bytes behind the generation pins of
// a lock: the Generator Source for a generator, and for a generation input the
// content its Kind defines (see LockedGenerationInput).
type GenerationPinSource interface {
	GeneratorSource(Identity) ([]byte, error)
	GenerationInput(kind GenerationInputKind, id, version string) ([]byte, error)
}

// verifyGenerationPins checks every generation pin of lock against sources.
func verifyGenerationPins(lock Lock, sources GenerationPinSource) error {
	if len(lock.Generators) == 0 && len(lock.GenerationInputs) == 0 {
		return nil
	}
	if sources == nil {
		return lockMismatch("plugin lock has %d generator and %d generation input pins that cannot be verified without their Sources",
			len(lock.Generators), len(lock.GenerationInputs))
	}
	for _, pin := range lock.Generators {
		source, err := sources.GeneratorSource(pin.Identity)
		if err != nil {
			return lockMismatch("read Generator Source for %s@%s: %s", pin.ID, pin.Version, err)
		}
		if _, err := ResolveLockedGenerator(lock, pin.Identity, source); err != nil {
			return err
		}
	}
	for _, pin := range lock.GenerationInputs {
		content, err := sources.GenerationInput(pin.Kind, pin.ID, pin.Version)
		if err != nil {
			return lockMismatch("read %s input %s@%s: %s", pin.Kind, pin.ID, pin.Version, err)
		}
		if _, err := ResolveLockedGenerationInput(lock, pin.Kind, pin.ID, pin.Version, content); err != nil {
			return err
		}
	}
	return nil
}

type GenerationInputKind string

const (
	GenerationInputAuthoring           GenerationInputKind = "authoring"
	GenerationInputTargetContract      GenerationInputKind = "target-contract"
	GenerationInputGoTarget            GenerationInputKind = "go-target"
	GenerationInputGeneratorExecutable GenerationInputKind = "generator-executable"
)

// LockedGenerationInput identifies one input alongside the generator. Digest
// covers the selected binding, contract, or executable, according to Kind.
type LockedGenerationInput struct {
	Kind    GenerationInputKind `json:"kind"`
	ID      string              `json:"id"`
	Version string              `json:"version"`
	Digest  string              `json:"digest"`
}

func validateGenerationInputs(inputs []LockedGenerationInput) error {
	seen := make(map[struct {
		kind        GenerationInputKind
		id, version string
	}]bool, len(inputs))
	for _, input := range inputs {
		switch input.Kind {
		case GenerationInputAuthoring, GenerationInputTargetContract, GenerationInputGoTarget, GenerationInputGeneratorExecutable:
		default:
			return fmt.Errorf("unsupported generation input kind %q", input.Kind)
		}
		if strings.TrimSpace(input.ID) == "" || strings.TrimSpace(input.Version) == "" {
			return fmt.Errorf("locked %s input must have an ID and version", input.Kind)
		}
		if err := validateBuildDigest("locked "+string(input.Kind)+" digest", input.Digest); err != nil {
			return err
		}
		key := struct {
			kind        GenerationInputKind
			id, version string
		}{input.Kind, input.ID, input.Version}
		if seen[key] {
			return fmt.Errorf("locked %s input %s@%s is declared more than once", input.Kind, input.ID, input.Version)
		}
		seen[key] = true
	}
	return nil
}

// ResolveLockedGenerationInput verifies the actual selected input bytes.
func ResolveLockedGenerationInput(lock Lock, kind GenerationInputKind, id, version string, content []byte) (LockedGenerationInput, error) {
	if err := validatePluginLock(lock); err != nil {
		return LockedGenerationInput{}, err
	}
	for _, pin := range lock.GenerationInputs {
		if pin.Kind != kind || pin.ID != id || pin.Version != version {
			continue
		}
		if pin.Digest != fmt.Sprintf("sha256:%x", sha256.Sum256(content)) {
			return LockedGenerationInput{}, lockMismatch("%s input %s@%s digest differs from the lock", kind, pin.ID, pin.Version)
		}
		return pin, nil
	}
	return LockedGenerationInput{}, lockMismatch("%s input %s@%s is not in the lock", kind, id, version)
}

// LookupLockedGeneratorExecutable finds the optional executable pin for a
// generator and platform. A pin for another version is a mismatch.
func LookupLockedGeneratorExecutable(lock Lock, id, version string) (LockedGenerationInput, bool, error) {
	if err := validatePluginLock(lock); err != nil {
		return LockedGenerationInput{}, false, err
	}
	var selected LockedGenerationInput
	for _, pin := range lock.GenerationInputs {
		if pin.Kind != GenerationInputGeneratorExecutable || pin.ID != id {
			continue
		}
		if selected.ID != "" {
			return LockedGenerationInput{}, false, invalidLock("multiple generator executable versions for %s", id)
		}
		selected = pin
	}
	if selected.ID != "" && selected.Version != version {
		return LockedGenerationInput{}, false, lockMismatch("generator executable version differs from the lock for %s", id)
	}
	return selected, selected.ID != "", nil
}

type lockJSON Lock

// UnmarshalJSON retains optional fields at the top level for later re-encoding.
func (lock *Lock) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	var decoded lockJSON
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	for name := range fields {
		switch strings.ToLower(name) {
		case "formatversion", "environments", "generators", "generationinputs":
			delete(fields, name)
		}
	}
	if len(fields) != 0 {
		decoded.extensions = fields
	}
	*lock = Lock(decoded)
	return nil
}

func (lock Lock) MarshalJSON() ([]byte, error) {
	raw, err := json.Marshal(lockJSON(lock))
	if err != nil || len(lock.extensions) == 0 {
		return raw, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	for name, value := range lock.extensions {
		fields[name] = value
	}
	return json.Marshal(fields)
}
