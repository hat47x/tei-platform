package beargame

import "strings"

// HostKindListIn reads the host-kind list a scenario validator checks against.
//
// The validator states its refusal as:
//
//	if not ["scripted", "payload", ...].has(host_kind):
//
// Reading the list the code enforces, rather than a sample of values that
// happen to appear in fixtures, is the difference between an enumeration and a
// guess. The probe's first copy of this list was taken from fixture files and
// was wrong: it held three kinds where the validator accepts six.
//
// It lives in the package, not in a test, so a test can check the parser against
// the exact text without needing the upstream checkout present.
func HostKindListIn(body string) ([]string, bool) { return hostKindListIn(body) }

func hostKindListIn(body string) ([]string, bool) {
	const marker = `].has(host_kind)`
	at := strings.Index(body, marker)
	if at < 0 {
		return nil, false
	}
	// Walk back to the opening bracket of this list. The scan starts at at-1:
	// the marker itself begins with the list's own closing bracket, so starting
	// at `at` would stop on the first character.
	open := -1
	inString := false
	for i := at - 1; i >= 0; i-- {
		c := body[i]
		if c == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		if c == ']' {
			return nil, false
		}
		if c == '[' {
			open = i
			break
		}
	}
	if open < 0 {
		return nil, false
	}
	var kinds []string
	quoted := body[open+1 : at]
	for {
		first := strings.Index(quoted, `"`)
		if first < 0 {
			break
		}
		quoted = quoted[first+1:]
		second := strings.Index(quoted, `"`)
		if second < 0 {
			return nil, false
		}
		kinds = append(kinds, quoted[:second])
		quoted = quoted[second+1:]
	}
	if len(kinds) == 0 {
		return nil, false
	}
	return kinds, true
}
