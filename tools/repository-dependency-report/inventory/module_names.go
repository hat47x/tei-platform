package main

import (
	"regexp"
	"strconv"
	"strings"
)

type moduleName struct {
	File   string `json:"file"`
	Name   string `json:"name,omitempty"`
	Status string `json:"status"`
}

// Only the ordinary single-line module directive is observed. This is not
// a go.mod validator and does not resolve require, replace or workspace.
var moduleLine = regexp.MustCompile(`^module[ \t]+("(?:[^"\\]|\\.)*"|[^ \t"]+)[ \t]*(?://.*)?$`)

func observeModuleNames(root, head string, files []string) ([]moduleName, error) {
	result := make([]moduleName, 0, len(files))
	for _, file := range files {
		data, err := git(root, "show", head+":"+file)
		if err != nil {
			return nil, err
		}
		result = append(result, moduleNameCandidate(file, data))
	}
	return result, nil
}

func moduleNameCandidate(file, data string) moduleName {
	r := moduleName{File: file, Status: "not-found"}
	count := 0
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "module" {
			continue
		}
		count++
		if count > 1 {
			return moduleName{File: file, Status: "ambiguous"}
		}
		m := moduleLine.FindStringSubmatch(line)
		if m == nil {
			r.Status = "unsupported"
			continue
		}
		name := m[1]
		if strings.HasPrefix(name, "\"") {
			var err error
			name, err = strconv.Unquote(name)
			if err != nil {
				r.Status = "unsupported"
				continue
			}
		}
		if name == "" || strings.ContainsAny(name, " \t\r\n()") {
			r.Status = "unsupported"
			continue
		}
		r.Name, r.Status = name, "literal-candidate"
	}
	return r
}
