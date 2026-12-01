package generatorselection

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"tei/internal/codegen/record"
	"tei/internal/plugin"
)

// GoTargetIdentity records the Go driver and the target it reports under the
// reference build settings. Its JSON form is the content of a go-target pin.
type GoTargetIdentity struct {
	GoVersion    string `json:"goVersion"`
	GOOS         string `json:"goos"`
	GOARCH       string `json:"goarch"`
	DriverDigest string `json:"driverDigest"`
}

// ObserveGoTarget reports the native target to pin before a reference build.
func ObserveGoTarget(ctx context.Context) (GoTargetIdentity, error) {
	dir, err := os.MkdirTemp("", "tei-observe-go-target-*")
	if err != nil {
		return GoTargetIdentity{}, err
	}
	defer os.RemoveAll(dir)
	identity, _, _, err := resolveGoTarget(ctx, dir)
	return identity, err
}

// resolveGoTarget holds the selected command and its environment for the build.
func resolveGoTarget(ctx context.Context, dir string) (GoTargetIdentity, string, []string, error) {
	var identity GoTargetIdentity
	goCommand, err := exec.LookPath("go")
	if err != nil {
		return identity, "", nil, err
	}
	goCommand, err = filepath.Abs(goCommand)
	if err != nil {
		return identity, "", nil, err
	}
	driver, err := os.ReadFile(goCommand)
	if err != nil {
		return identity, "", nil, err
	}
	env := append(os.Environ(), "GOTOOLCHAIN=local", "GOENV=off", "GOFLAGS=", "GO111MODULE=off",
		"GOWORK=off", "GOPROXY=off", "GOPATH="+filepath.Join(dir, "gopath"), "CGO_ENABLED=0",
		"GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
	query := exec.CommandContext(ctx, goCommand, "env", "-json", "GOVERSION", "GOOS", "GOARCH")
	query.Dir, query.Env = dir, env
	out, err := query.Output()
	if err != nil {
		return identity, "", nil, fmt.Errorf("read referenced Go target: %w", err)
	}
	var variables struct{ GOVERSION, GOOS, GOARCH string }
	if err := json.Unmarshal(out, &variables); err != nil {
		return identity, "", nil, err
	}
	if variables.GOVERSION == "" || variables.GOOS != runtime.GOOS || variables.GOARCH != runtime.GOARCH {
		return identity, "", nil, fmt.Errorf("Go driver did not report the requested native target")
	}
	identity = GoTargetIdentity{GoVersion: variables.GOVERSION, GOOS: variables.GOOS,
		GOARCH: variables.GOARCH, DriverDigest: digest(driver)}
	return identity, goCommand, env, nil
}

// LockedTransformBuild binds the bytes built in a reference trial to the
// generation input, generated file and Go target pins.
type LockedTransformBuild struct {
	InputDigest  string                       `json:"inputDigest"`
	SourceDigest string                       `json:"sourceDigest"`
	Target       plugin.LockedGenerationInput `json:"target"`
	BinaryDigest string                       `json:"binaryDigest"`
	Binary       []byte                       `json:"-"`
}

// BuildLockedTransformTarget builds the exact main.go named by the manifest
// using the Go target pinned in the same lock used for generation.
func BuildLockedTransformTarget(ctx context.Context, candidateDir, lockPath string) (LockedTransformBuild, error) {
	var build LockedTransformBuild
	input, err := os.ReadFile(filepath.Join(candidateDir, "input-record.json"))
	if err != nil {
		return build, err
	}
	var recorded transformInputRecord
	if err := json.Unmarshal(input, &recorded); err != nil {
		return build, err
	}
	if recorded.Schema != transformInputSchema {
		return build, fmt.Errorf("unsupported locked Transform input schema %q", recorded.Schema)
	}
	var manifest record.Manifest
	if _, err := readJSON(filepath.Join(candidateDir, "codegen-manifest.json"), &manifest); err != nil {
		return build, err
	}
	if err := manifest.Validate(); err != nil {
		return build, err
	}
	if manifest.Input != strings.TrimPrefix(digest(input), "sha256:") ||
		len(manifest.Files) != 1 || manifest.Files[0].Path != "main.go" {
		return build, fmt.Errorf("Manifest does not bind the input record and main.go")
	}
	lockRaw, err := os.ReadFile(lockPath)
	if err != nil {
		return build, err
	}
	if recorded.LockDigest != digest(lockRaw) {
		return build, fmt.Errorf("build lock differs from the generation lock")
	}
	var lock plugin.Lock
	if err := json.Unmarshal(lockRaw, &lock); err != nil {
		return build, err
	}
	source, err := os.ReadFile(filepath.Join(candidateDir, "main.go"))
	if err != nil {
		return build, err
	}
	if digest(source) != "sha256:"+manifest.Files[0].SHA256 {
		return build, fmt.Errorf("main.go differs from the generation Manifest")
	}
	dir, err := os.MkdirTemp("", "tei-locked-go-target-*")
	if err != nil {
		return build, err
	}
	defer os.RemoveAll(dir)
	identity, goCommand, env, err := resolveGoTarget(ctx, dir)
	if err != nil {
		return build, err
	}
	identityJSON, err := json.Marshal(identity)
	if err != nil {
		return build, err
	}
	pin, err := plugin.ResolveLockedGenerationInput(lock, plugin.GenerationInputGoTarget,
		"go", identity.GoVersion, identityJSON)
	if err != nil {
		return build, err
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), source, 0600); err != nil {
		return build, err
	}
	binaryPath := candidateBinaryPath(filepath.Join(dir, "target"))
	if err := buildGoFiles(ctx, goCommand, env, dir, binaryPath, []string{"main.go"}); err != nil {
		return build, err
	}
	driver, err := os.ReadFile(goCommand)
	if err != nil {
		return build, err
	}
	if digest(driver) != identity.DriverDigest {
		return build, fmt.Errorf("Go driver changed during the reference build")
	}
	binary, err := os.ReadFile(binaryPath)
	if err != nil {
		return build, err
	}
	info, err := buildinfo.Read(bytes.NewReader(binary))
	if err != nil {
		return build, err
	}
	settings := make(map[string]string, len(info.Settings))
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	if info.GoVersion != identity.GoVersion || settings["GOOS"] != identity.GOOS || settings["GOARCH"] != identity.GOARCH {
		return build, fmt.Errorf("built Go target does not match the pinned version and platform")
	}
	return LockedTransformBuild{InputDigest: digest(input), SourceDigest: digest(source),
		Target: pin, BinaryDigest: digest(binary), Binary: binary}, nil
}
