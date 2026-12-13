package buildclosure

import (
	"bytes"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// VerifiedModule is one module of a build that required third-party modules.
//
// Sum is the h1 hash of the module's content when the module graph needed it;
// GoMod is the h1 hash of the module's go.mod. Either may be empty when the
// other is stated. The hashes are the values go.sum states, and the
// executable's build info names the modules it linked.
type VerifiedModule struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	Sum     string `json:"sum,omitempty"`
	GoMod   string `json:"goMod,omitempty"`
	// ReplacePath and ReplaceVersion name the replacement module when the
	// build list uses one; the hashes are the replacement's.
	ReplacePath    string `json:"replacePath,omitempty"`
	ReplaceVersion string `json:"replaceVersion,omitempty"`
}

// ModulesVerification names how the module graph was verified when a built
// executable was handed in: its own build info names the modules it linked and
// each is checked against go.sum. It is not module signature verification, a
// supply source check or a claim that the module cache was not changed.
const ModulesVerification = "go.sum-h1 + executable build info dependencies (modules the build linked)"

// ModulesVerificationGraph is the fallback verification used when no built
// executable was handed in: the module graph is read with the go command.
const ModulesVerificationGraph = "go.sum-h1 + go mod download (needed modules) + go list -deps (modules the build compiled, offline cache)"

// verifyModuleGraph checks the module graph of one built module and returns
// the modules it names.
//
// It runs the go command the caller names with GOPROXY off, so the check can
// only see the module cache the build itself used. A module go.sum does not
// state a hash for is refused rather than recorded without an identity.
func verifyModuleGraph(dir, goExe string) ([]VerifiedModule, error) {
	if strings.TrimSpace(goExe) == "" {
		goExe = "go"
	}
	sumRaw, err := os.ReadFile(filepath.Join(dir, "go.sum"))
	if err != nil {
		return nil, fmt.Errorf("a module graph needs the checksums it was built with: %w", err)
	}
	env := append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	// Verify the modules the build needs, not every module the receiving go.mod
	// lists: a generated reader copies the repository's requirement set for an
	// offline build, and some of those modules are not part of any package this
	// module compiles. `go mod download` with no arguments resolves the modules
	// needed to build the packages in the main module and checks them against
	// go.sum; a module the build did not need is neither fetched nor claimed.
	download := exec.Command(goExe, "mod", "download")
	download.Dir = dir
	download.Env = env
	if out, err := download.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("go mod download (needed modules): %w\n%s", err, out)
	}
	list := exec.Command(goExe, "list", "-deps", "-json", ".")
	list.Dir = dir
	list.Env = env
	raw, err := list.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, fmt.Errorf("go list -deps: %w\n%s", err, exitErr.Stderr)
		}
		return nil, fmt.Errorf("go list -deps: %w", err)
	}
	var packages []packageInfo
	decoder := json.NewDecoder(bytes.NewReader(raw))
	for {
		var one packageInfo
		err := decoder.Decode(&one)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("decode go list -deps: %w", err)
		}
		packages = append(packages, one)
	}
	hashes := parseGoSum(sumRaw)
	// The modules the build actually compiled are the ones a package imported
	// from. A module only named by another module's go.mod is part of the
	// declared graph but was not consumed, so it is not recorded as verified.
	byIdentity := map[string]VerifiedModule{}
	for _, one := range packages {
		if one.Module == nil || one.Module.Version == "" {
			continue
		}
		record := VerifiedModule{Path: one.Module.Path, Version: one.Module.Version, Sum: one.Module.Sum}
		lookupPath, lookupVersion := one.Module.Path, one.Module.Version
		if one.Module.Replace != nil {
			record.ReplacePath, record.ReplaceVersion = one.Module.Replace.Path, one.Module.Replace.Version
			if one.Module.Replace.Version != "" {
				lookupPath, lookupVersion = one.Module.Replace.Path, one.Module.Replace.Version
			}
		}
		entry := hashes[lookupPath+"@"+lookupVersion]
		if record.Sum != "" && entry.content != "" && record.Sum != entry.content {
			return nil, fmt.Errorf("go list states %s@%s sum %q, go.sum states %q", lookupPath, lookupVersion, record.Sum, entry.content)
		}
		if record.Sum == "" {
			record.Sum = entry.content
		}
		record.GoMod = entry.goMod
		if record.Sum == "" && record.GoMod == "" {
			return nil, fmt.Errorf("go.sum states no hash for %s@%s; the closure cannot name the module the build compiled", lookupPath, lookupVersion)
		}
		byIdentity[record.Path+"@"+record.Version] = record
	}
	modules := make([]VerifiedModule, 0, len(byIdentity))
	for _, record := range byIdentity {
		modules = append(modules, record)
	}
	if len(modules) == 0 {
		return nil, fmt.Errorf("the build required modules but go list -deps named none of them")
	}
	sort.Slice(modules, func(i, j int) bool {
		if modules[i].Path != modules[j].Path {
			return modules[i].Path < modules[j].Path
		}
		return modules[i].Version < modules[j].Version
	})
	for i := 1; i < len(modules); i++ {
		if modules[i-1].Path == modules[i].Path && modules[i-1].Version == modules[i].Version {
			return nil, fmt.Errorf("the module graph names %s@%s twice", modules[i].Path, modules[i].Version)
		}
	}
	return modules, nil
}

// packageInfo is the part of go list -deps -json this package reads.
type packageInfo struct {
	Module *moduleInfo
}

// moduleInfo is the module identity of one listed package.
type moduleInfo struct {
	Path    string
	Version string
	Sum     string
	Replace *moduleInfo
}

// sumEntry is one module's hashes as go.sum states them.
type sumEntry struct {
	content string
	goMod   string
}

// parseGoSum reads the module hashes go.sum states, keyed by path@version.
func parseGoSum(raw []byte) map[string]sumEntry {
	entries := map[string]sumEntry{}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || !strings.HasPrefix(fields[2], "h1:") {
			continue
		}
		key := fields[0] + "@" + fields[1]
		entry := entries[key]
		if strings.HasSuffix(fields[1], "/go.mod") {
			moduleVersion := strings.TrimSuffix(fields[1], "/go.mod")
			entry = entries[fields[0]+"@"+moduleVersion]
			entry.goMod = fields[2]
			entries[fields[0]+"@"+moduleVersion] = entry
			continue
		}
		entry.content = fields[2]
		entries[key] = entry
	}
	return entries
}

// modulesFromBinary reads the modules the built executable linked from its own
// build info and checks each against go.sum.
//
// It is preferred over reading the module graph with the go command: the
// receiving module may list requirements the build did not use, and loading
// that graph offline can demand a cached go.mod for a module no package
// imported. The executable's build info names exactly the modules it linked,
// which is the consumption the closure can state.
func modulesFromBinary(binaryPath, sumPath string) ([]VerifiedModule, error) {
	raw, err := os.ReadFile(binaryPath)
	if err != nil {
		return nil, fmt.Errorf("read the built executable: %w", err)
	}
	info, err := buildinfo.Read(bytesReader(raw))
	if err != nil {
		return nil, fmt.Errorf("read the built executable's build info: %w", err)
	}
	sumRaw, err := os.ReadFile(sumPath)
	if err != nil {
		return nil, fmt.Errorf("a module graph needs the checksums it was built with: %w", err)
	}
	hashes := parseGoSum(sumRaw)
	byIdentity := map[string]VerifiedModule{}
	for _, dep := range info.Deps {
		record := VerifiedModule{Path: dep.Path, Version: dep.Version, Sum: dep.Sum}
		lookupPath, lookupVersion := dep.Path, dep.Version
		if dep.Replace != nil {
			record.ReplacePath, record.ReplaceVersion = dep.Replace.Path, dep.Replace.Version
			if dep.Replace.Version != "" {
				lookupPath, lookupVersion = dep.Replace.Path, dep.Replace.Version
			}
		}
		entry := hashes[lookupPath+"@"+lookupVersion]
		if record.Sum != "" && entry.content != "" && record.Sum != entry.content {
			return nil, fmt.Errorf("the executable states %s@%s sum %q, go.sum states %q", lookupPath, lookupVersion, record.Sum, entry.content)
		}
		if record.Sum == "" {
			record.Sum = entry.content
		}
		record.GoMod = entry.goMod
		if record.Sum == "" && record.GoMod == "" {
			return nil, fmt.Errorf("go.sum states no hash for %s@%s; the closure cannot name the module the executable linked", lookupPath, lookupVersion)
		}
		byIdentity[record.Path+"@"+record.Version] = record
	}
	if len(byIdentity) == 0 {
		return nil, fmt.Errorf("the executable's build info names no module, but the build required modules")
	}
	modules := make([]VerifiedModule, 0, len(byIdentity))
	for _, record := range byIdentity {
		modules = append(modules, record)
	}
	sort.Slice(modules, func(i, j int) bool {
		if modules[i].Path != modules[j].Path {
			return modules[i].Path < modules[j].Path
		}
		return modules[i].Version < modules[j].Version
	})
	return modules, nil
}
