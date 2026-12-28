package appgen

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	sharedBuildCacheOnce sync.Once
	sharedBuildCacheRoot string
	sharedBuildCacheErr  error
)

// sharedBuildCache returns a writable cache root reused by every generated
// module build in this process. Reusing GOCACHE and GOMODCACHE compiles
// modernc.org/sqlite and downloads its module once instead of once per
// generated application. The directory is created here rather than inherited
// from GOMODCACHE: an inherited cache may be unwritable.
func sharedBuildCache() (string, error) {
	sharedBuildCacheOnce.Do(func() {
		sharedBuildCacheRoot, sharedBuildCacheErr = os.MkdirTemp("", "tei-appgen-shared-cache-")
	})
	return sharedBuildCacheRoot, sharedBuildCacheErr
}

// BuildResult holds build artifact metadata including performance timing.
type BuildResult struct {
	Digest        string
	BinaryPath    string
	SourceDir     string
	Platform      string
	BuildDuration time.Duration
	BinarySize    int64
}

// Build compiles the generated source tree into a single binary.
func Build(workspaceRoot, appID, sourceDir, outputPath, platform string) (*BuildResult, error) {
	if err := writeGoMod(sourceDir, appID); err != nil {
		return nil, fmt.Errorf("write go.mod: %w", err)
	}
	return BuildModule(sourceDir, outputPath, platform)
}

// BuildModule compiles an already complete generated Go module (its own
// go.mod included) into a single binary. The caller owns the module contents.
func BuildModule(sourceDir, outputPath, platform string) (*BuildResult, error) {
	buildStart := time.Now()

	sharedCache, err := sharedBuildCache()
	if err != nil {
		return nil, fmt.Errorf("shared build cache: %w", err)
	}
	goCache := filepath.Join(sharedCache, "gocache")
	goTmp := filepath.Join(sourceDir, ".gotmp")
	goModCache := filepath.Join(sharedCache, "gomodcache")
	for _, dir := range []string{goCache, goTmp, goModCache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("mkdir %s: %w", dir, err)
		}
	}

	// The generated module needs a writable module cache. The inherited
	// GOMODCACHE can be unwritable (a shared Windows cache), and the checksum
	// database then fails the tidy step even though this tool's own build
	// succeeded. This process creates its own shared cache root once
	// (sharedBuildCache), so every generated application in the process reuses
	// the downloaded module and the compiled modernc.org/sqlite. GOFLAGS=-mod=mod
	// lets tidy update the generated go.mod, and GONOSUMDB/GOSUMDB keep the
	// generated module from reaching the network.
	buildEnv := append(buildEnv(),
		"GOCACHE="+goCache,
		"GOTMPDIR="+goTmp,
		"GOMODCACHE="+goModCache,
		"GOFLAGS=-mod=mod -modcacherw",
		"GONOSUMDB=*",
		"GOSUMDB=off")

	// `go mod tidy` resolves the generated module's dependencies. The shared
	// module cache starts empty, so the first tidy in the process downloads what
	// it needs; later builds reuse it. A transient proxy failure on that first
	// download turns a healthy tree into a red health run (observed: a TLS
	// handshake timeout fetching modernc.org/sqlite). Retry a bounded number of
	// times; a genuine resolution error still fails after the last attempt.
	if err := runTidy(sourceDir, buildEnv); err != nil {
		return nil, err
	}

	env := buildEnv
	if platform != "" {
		parts := strings.Split(platform, "/")
		if len(parts) == 2 {
			env = append(env, "GOOS="+parts[0], "GOARCH="+parts[1])
		}
	}

	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-o", outputPath, ".")
	cmd.Dir = sourceDir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("go build failed: %v\n%s", err, out)
	}
	buildDuration := time.Since(buildStart)

	info, err := os.Stat(outputPath)
	if err != nil {
		return nil, fmt.Errorf("stat binary: %w", err)
	}

	digest, err := fileDigest(outputPath)
	if err != nil {
		return nil, fmt.Errorf("artifact digest: %w", err)
	}
	return &BuildResult{
		Digest:        "sha256:" + digest,
		BinaryPath:    outputPath,
		SourceDir:     sourceDir,
		Platform:      platform,
		BuildDuration: buildDuration,
		BinarySize:    info.Size(),
	}, nil
}

// generatedModuleSQLiteVersion is the modernc.org/sqlite version the generated
// module requires. It must match this tool's own go.mod, otherwise `go mod
// tidy` in the generated tree resolves a second, different version and the
// module cache lookup can fail where the tool's own build succeeded.
const generatedModuleSQLiteVersion = "v1.62.0"

func writeGoMod(moduleDir, appID string) error {
	path := filepath.Join(moduleDir, "go.mod")
	body := "module app/" + appID + "\n\ngo 1.26.10\n\nrequire (\n\tmodernc.org/sqlite " + generatedModuleSQLiteVersion + "\n)\n"
	return os.WriteFile(path, []byte(body), 0o644)
}

// buildEnv inherits the caller's environment for ordinary development builds.
// It is not an isolated or hermetic build environment.
func buildEnv() []string {
	return append(os.Environ(), "GO111MODULE=on")
}

func fileDigest(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// tidyAttempts bounds how many times runTidy tries `go mod tidy`. The module
// cache for the generated tree is private (so an inherited shared cache cannot
// make the tidy fail) and therefore empty on the first run: tidy must download
// the generated module's dependencies. A proxy hiccup is not a statement about
// the generated tree, so the attempt is retried; a genuine resolution error
// still fails after the last attempt.
const tidyAttempts = 3

// tidyRetryDelay is how long runTidy waits between attempts. A short constant
// wait covers a transient proxy failure without delaying a real error much.
const tidyRetryDelay = 2 * time.Second

// runTidy runs `go mod tidy` in sourceDir, retrying a failed attempt a bounded
// number of times. The returned error names how many attempts were made and
// carries the last attempt's output, so a genuine failure is still diagnosable.
func runTidy(sourceDir string, env []string) error {
	out, err := retryOutput(tidyAttempts, tidyRetryDelay, func() ([]byte, error) {
		tidy := exec.Command("go", "mod", "tidy")
		tidy.Dir = sourceDir
		tidy.Env = env
		return tidy.CombinedOutput()
	})
	if err != nil {
		return fmt.Errorf("go mod tidy failed after %d attempt(s): %v\n%s", tidyAttempts, err, out)
	}
	return nil
}

// retryOutput runs fn up to attempts times, sleeping delay between failed
// attempts, and returns the output and error of the last attempt. It is the
// retry rule itself, separated from the command so the rule can be tested
// without a network or a Go toolchain.
func retryOutput(attempts int, delay time.Duration, fn func() ([]byte, error)) ([]byte, error) {
	if attempts < 1 {
		attempts = 1
	}
	var out []byte
	var err error
	for attempt := 1; attempt <= attempts; attempt++ {
		out, err = fn()
		if err == nil {
			return out, nil
		}
		if attempt < attempts && delay > 0 {
			time.Sleep(delay)
		}
	}
	return out, err
}
