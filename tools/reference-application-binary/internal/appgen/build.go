package appgen

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// SharedBuildCacheEnv names the directory that holds the Go build cache for
// generated modules when several builds in one process share it. When it is
// empty (the default), each generated module keeps its caches inside its own
// source directory, so the caller's cleanup of that directory removes them.
// When it is set it must be an absolute path (Go rejects a relative cache), and
// the caller owns this directory and its cleanup; only tests
// that run for the lifetime of one process set it (see TestMain).
const SharedBuildCacheEnv = "TEI_APPGEN_SHARED_BUILD_CACHE"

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

	goCache := filepath.Join(sourceDir, ".gocache")
	goTmp := filepath.Join(sourceDir, ".gotmp")
	goModCache := filepath.Join(sourceDir, ".gomodcache")
	if sharedRoot := os.Getenv(SharedBuildCacheEnv); sharedRoot != "" {
		if !filepath.IsAbs(sharedRoot) {
			return nil, fmt.Errorf("%s must be an absolute path: %q", SharedBuildCacheEnv, sharedRoot)
		}
		goCache = filepath.Join(sharedRoot, "gocache")
		goModCache = filepath.Join(sharedRoot, "gomodcache")
	}
	for _, dir := range []string{goCache, goTmp, goModCache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("mkdir %s: %w", dir, err)
		}
	}

	// The generated module needs a writable module cache of its own. The
	// inherited GOMODCACHE can be unwritable (a shared Windows cache), and the
	// checksum database then fails the tidy step even though this tool's own
	// build succeeded. When TEI_APPGEN_SHARED_BUILD_CACHE is set (tests only),
	// GOCACHE and GOMODCACHE live under that caller-owned directory instead of
	// sourceDir, so repeated builds in one process reuse the downloaded module
	// and the compiled modernc.org/sqlite. GOFLAGS=-mod=mod lets tidy update the
	// generated go.mod, and GONOSUMDB/GOSUMDB turn off the checksum database.
	// These only disable the checksum database: `go mod tidy` still downloads
	// modules from the proxy when they are not already cached.
	buildEnv := append(buildEnv(),
		"GOCACHE="+goCache,
		"GOTMPDIR="+goTmp,
		"GOMODCACHE="+goModCache,
		"GOFLAGS=-mod=mod -modcacherw",
		"GONOSUMDB=*",
		"GOSUMDB=off")

	// `go mod tidy` resolves the generated module's dependencies. The module
	// cache starts empty (or, with the shared cache, it is empty for the first
	// build in the process), so the first tidy downloads what it needs. A
	// transient proxy failure on that download turns a healthy tree into a red
	// health run (observed: a TLS handshake timeout fetching modernc.org/sqlite).
	// Retry a bounded number of times; a genuine resolution error still fails
	// after the last attempt.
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
