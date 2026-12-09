package beargame

import "strings"

// StopReasonListIn reads the scheduler's STOP_REASONS constant.
//
// The scheduler states it as:
//
//	const STOP_REASONS: Array[StringName] = [&"requested", &"event", ...]
//
// Each element is a StringName literal, written with a leading &. Reading the
// constant the scheduler refuses other values against is stronger than reading
// a test that asserts on a subset.
func StopReasonListIn(body string) ([]string, bool) { return stopReasonListIn(body) }

func stopReasonListIn(body string) ([]string, bool) {
	const marker = "STOP_REASONS"
	at := strings.Index(body, marker)
	if at < 0 {
		return nil, false
	}
	// The declaration has a type annotation that also holds brackets:
	// `const STOP_REASONS: Array[StringName] = [...]`. Anchor on the assignment
	// so the annotation's bracket is not mistaken for the list.
	rest := body[at+len(marker):]
	assign := strings.Index(rest, "= [")
	if assign < 0 {
		return nil, false
	}
	open := at + len(marker) + assign + len("= ")
	// Find the matching closing bracket, skipping quoted strings.
	depth := 0
	inString := false
	close := -1
	for i := open; i < len(body); i++ {
		c := body[i]
		if c == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		switch c {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				close = i
			}
		}
		if close >= 0 {
			break
		}
	}
	if close < 0 {
		return nil, false
	}
	var reasons []string
	inner := body[open+1 : close]
	for {
		first := strings.Index(inner, `"`)
		if first < 0 {
			break
		}
		inner = inner[first+1:]
		second := strings.Index(inner, `"`)
		if second < 0 {
			return nil, false
		}
		reasons = append(reasons, inner[:second])
		inner = inner[second+1:]
	}
	if len(reasons) == 0 {
		return nil, false
	}
	return reasons, true
}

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

// ScenarioSchemaIn reads the validator's SCENARIO_SCHEMA constant.
//
// The validator states it as:
//
//	const SCENARIO_SCHEMA: String = "bot-scenario-1"
func ScenarioSchemaIn(body string) (string, bool) { return scenarioSchemaIn(body) }

func scenarioSchemaIn(body string) (string, bool) {
	const marker = "SCENARIO_SCHEMA"
	at := strings.Index(body, marker)
	if at < 0 {
		return "", false
	}
	rest := body[at+len(marker):]
	// The declaration line ends at the newline; the value is the first quoted
	// string on it. A `const` line holds no earlier quoted text, but a later
	// use of the constant does, so stop at the line end.
	if end := strings.Index(rest, "\n"); end >= 0 {
		rest = rest[:end]
	}
	first := strings.Index(rest, `"`)
	if first < 0 {
		return "", false
	}
	rest = rest[first+1:]
	second := strings.Index(rest, `"`)
	if second < 0 {
		return "", false
	}
	value := rest[:second]
	if value == "" {
		return "", false
	}
	return value, true
}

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
