package buildclosure

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// parseModule reads the module path, the `go` directive and the requirements of
// one go.mod file. It reads the small subset a generated application's module
// uses and refuses anything it does not understand, so a closure never records
// a module it misread.
func parseModule(raw []byte, packageName string) (path, goVersion string, requirements []Requirement, err error) {
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	seenModule, seenGo := false, false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		switch {
		case strings.HasPrefix(line, "module "):
			if seenModule {
				return "", "", nil, fmt.Errorf("module file declares more than one module path")
			}
			seenModule = true
			path = strings.TrimSpace(strings.TrimPrefix(line, "module "))
			if path == "" {
				return "", "", nil, fmt.Errorf("module file declares an empty module path")
			}
		case strings.HasPrefix(line, "go "):
			if seenGo {
				return "", "", nil, fmt.Errorf("module file declares more than one go directive")
			}
			seenGo = true
			goVersion = strings.TrimSpace(strings.TrimPrefix(line, "go "))
		case strings.HasPrefix(line, "require "):
			rest := strings.TrimSpace(strings.TrimPrefix(line, "require "))
			if rest == "(" {
				// The block form is on the following lines; a generated
				// application never needs one, so refuse rather than parse
				// it wrong.
				return "", "", nil, fmt.Errorf("module file uses a require block; the closure reads only single-line requirements")
			}
			requirement, err := parseRequirement(rest)
			if err != nil {
				return "", "", nil, err
			}
			requirements = append(requirements, requirement)
		case strings.HasPrefix(line, "toolchain "), strings.HasPrefix(line, "replace "), strings.HasPrefix(line, "exclude "):
			return "", "", nil, fmt.Errorf("module file declares %q, which this closure does not read", strings.Fields(line)[0])
		default:
			return "", "", nil, fmt.Errorf("module file has a line this closure does not read: %q", line)
		}
	}
	if !seenModule {
		return "", "", nil, fmt.Errorf("module file declares no module path")
	}
	if !seenGo {
		return "", "", nil, fmt.Errorf("module file declares no go directive")
	}
	return path, goVersion, requirements, nil
}

func parseRequirement(rest string) (Requirement, error) {
	fields := strings.Fields(rest)
	if len(fields) != 2 {
		return Requirement{}, fmt.Errorf("module requirement %q is not '<path> <version>'", rest)
	}
	return Requirement{Path: fields[0], Version: fields[1]}, nil
}

func requirementNames(requirements []Requirement) string {
	names := make([]string, len(requirements))
	for i, requirement := range requirements {
		names[i] = requirement.Path + "@" + requirement.Version
	}
	return strings.Join(names, ", ")
}

// bytesReader adapts a byte slice to the io.ReaderAt buildinfo needs.
type bytesReaderAt struct {
	data []byte
	off  int64
}

func (r *bytesReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= int64(len(r.data)) {
		return 0, fmt.Errorf("offset %d outside the binary", off)
	}
	n := copy(p, r.data[off:])
	if n < len(p) {
		return n, errEOF
	}
	return n, nil
}

var errEOF = fmt.Errorf("unexpected end of binary")

func bytesReader(data []byte) *bytesReaderAt { return &bytesReaderAt{data: data} }

// jsonMarshal is the JSON encoder this package uses. It is a variable so a test
// can confirm the record is what encoding/json writes, without the test
// computing a digest to compare against.
var jsonMarshal = func(v any) ([]byte, error) {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}
