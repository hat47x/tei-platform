package cemitadapter

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/conformance"
	"tei/internal/core"
)

// executePositive runs the generated C for each example row and reads the
// answers back. The generated bundle and a small harness are compiled together
// with the machine's C compiler; the harness supplies one reading per row and
// prints the three-valued answer the generated check gave.
//
// The harness is the adapter's own, not the kit's: a case states what it expects
// the Rule to answer, and this code only asks the generated C.
//
// Only positive rules are run. A design with another kind is reported per row
// as a stated failure, so a case that declares execution is not-run rather than
// passed on a rule this harness cannot ask.
func executePositive(design []byte, emitted cemit.Output, examples conformance.Examples) ([]conformance.ExampleAnswers, error) {
	decoded, err := DecodeDesign(design)
	if err != nil {
		return nil, err
	}
	for _, rule := range decoded.Rules {
		if !supportedKind(rule.Kind) {
			return failures(examples, fmt.Sprintf("the C execution harness asks value rules only; the design states %s", rule.Kind)), nil
		}
	}
	if emitted.Err() != nil {
		return failures(examples, "the design was refused, so no rule ran"), nil
	}
	if len(emitted.Files) == 0 {
		return failures(examples, "the generation produced no C to run"), nil
	}
	mapping, err := attributeNumbers(emitted.Attributes)
	if err != nil {
		return nil, err
	}
	if len(emitted.Bindings) == 0 {
		return failures(examples, "the generation binds no rule, so no answer could be asked"), nil
	}
	source, err := harnessSource(emitted.Bindings, mapping, examples)
	if err != nil {
		return nil, err
	}
	var files []conformance.File
	for _, file := range emitted.Files {
		files = append(files, conformance.File{Path: file.Path, Content: file.Content})
	}
	output, err := compileAndRun(files, source)
	if err != nil {
		return failures(examples, err.Error()), nil
	}
	return parseAnswers(examples, emitted.Bindings, output)
}

// attributeNumbers maps each Attribute ID to the number the C header defines.
func attributeNumbers(attributes []cemit.Attribute) (map[core.CanonicalID]uint32, error) {
	out := map[core.CanonicalID]uint32{}
	for _, attribute := range attributes {
		if attribute.Number == 0 {
			return nil, fmt.Errorf("the generation numbered the attribute %s as zero", attribute.ID)
		}
		out[attribute.ID] = attribute.Number
	}
	return out, nil
}

// failures answers every row with the same stated reason, so the kit reports
// not-run with a cause instead of a silent pass.
func failures(examples conformance.Examples, reason string) []conformance.ExampleAnswers {
	answers := make([]conformance.ExampleAnswers, 0, len(examples.Rows))
	for _, row := range examples.Rows {
		answers = append(answers, conformance.ExampleAnswers{Name: row.Name, Failure: reason})
	}
	return answers
}

// harnessSource renders the C harness that asks each bound rule about each row.
// It supplies one reading per Attribute the binding reads: the value (and the
// high bound for a within rule), or the two presence readings a required-if
// rule reads. An Attribute the row does not state is read as not fetched, which
// the generated check turns into undecided.
//
// Only the helpers a case's bindings actually use are emitted: the harness is
// compiled with -Werror, and an unused function is a warning there.
func harnessSource(bindings []cemit.Binding, mapping map[core.CanonicalID]uint32, examples conformance.Examples) ([]byte, error) {
	// A required-if binding names its trigger attribute by number only, so the
	// number map is read backwards for it.
	type attributeRef struct {
		id     core.CanonicalID
		number uint32
	}
	byNumber := map[uint32]core.CanonicalID{}
	for id, number := range mapping {
		byNumber[number] = id
	}
	// A binding states its second attribute in one of three ways: as a named
	// Attribute (within's high bound), by number only (required-if's trigger and
	// not-after's end date), or not at all. The number map is read backwards for
	// the second case.
	const (
		readingValue = iota
		readingPresence
		readingDate
	)
	needed := make([][]attributeRef, len(bindings))
	mode := make([]int, len(bindings))
	secondary := func(binding cemit.Binding) core.CanonicalID {
		if binding.ComparedAttr != "" {
			return binding.ComparedAttr
		}
		if binding.ComparedNumber != 0 {
			return byNumber[binding.ComparedNumber]
		}
		return ""
	}
	for index, binding := range bindings {
		mode[index] = readingValue
		attributes := []core.CanonicalID{binding.ValueAttr, binding.HighAttr}
		switch binding.Kind {
		case "required-if":
			mode[index] = readingPresence
			attributes = []core.CanonicalID{binding.ValueAttr, secondary(binding)}
		case "not-after":
			mode[index] = readingDate
			attributes = []core.CanonicalID{binding.ValueAttr, secondary(binding)}
		}
		attrs := []attributeRef{}
		for _, attribute := range attributes {
			if attribute == "" {
				continue
			}
			number, ok := mapping[attribute]
			if !ok {
				return nil, fmt.Errorf("the binding %s names the attribute %s, which the generation did not number", binding.Element, attribute)
			}
			attrs = append(attrs, attributeRef{id: attribute, number: number})
		}
		if len(attrs) == 0 {
			return nil, fmt.Errorf("the binding %s names no attribute to read", binding.Element)
		}
		needed[index] = attrs
	}
	anyPresence, anyValue, anyDate := false, false, false
	for _, one := range mode {
		switch one {
		case readingPresence:
			anyPresence = true
		case readingDate:
			anyDate = true
		default:
			anyValue = true
		}
	}

	var body strings.Builder
	body.WriteString("/* Code generated by the conformance adapter; DO NOT EDIT. */\n")
	body.WriteString("#include <stdio.h>\n#include <string.h>\n#include <stdint.h>\n#include <stdbool.h>\n#include \"tei_rules.h\"\n\n")
	body.WriteString("typedef struct {\n    uint32_t attribute;\n    const char *text;\n    int state; /* 0 present, 1 null, 2 not fetched */\n} reading_entry;\n\n")
	if anyPresence {
		body.WriteString(`/* A presence reading only says whether an Attribute holds a value. */
static tei_status read_presence_entries(const reading_entry *entries, size_t count,
                                        uint32_t attribute, tei_presence_reading *out) {
    out->attempt = 7;
    out->attempt_known = true;
    for (size_t i = 0; i < count; ++i) {
        if (entries[i].attribute != attribute) {
            continue;
        }
        switch (entries[i].state) {
        case 0:
            out->state = TEI_PRESENT;
            return TEI_OK;
        case 1:
            out->state = TEI_NULL;
            return TEI_OK;
        default:
            out->state = TEI_NOT_FETCHED;
            return TEI_OK;
        }
    }
    out->state = TEI_NOT_FETCHED;
    return TEI_OK;
}

`)
	}
	if anyDate {
		body.WriteString(`/* A date reading carries a calendar date: YYYY-MM-DD and nothing else. */
static tei_status read_date_entries(const reading_entry *entries, size_t count,
                                    uint32_t attribute, tei_date_reading *out) {
    for (size_t i = 0; i < count; ++i) {
        if (entries[i].attribute != attribute) {
            continue;
        }
        switch (entries[i].state) {
        case 0: {
            tei_date value;
            tei_date_status status = tei_date_from_text(entries[i].text, strlen(entries[i].text), &value);
            if (status != TEI_DATE_OK) {
                return TEI_INVALID_READING;
            }
            out->state = TEI_PRESENT;
            out->value = value;
            return TEI_OK;
        }
        case 1:
            out->state = TEI_NULL;
            return TEI_OK;
        default:
            out->state = TEI_NOT_FETCHED;
            return TEI_OK;
        }
    }
    out->state = TEI_NOT_FETCHED;
    return TEI_OK;
}

`)
	}
	if anyValue {
		body.WriteString(`static tei_status read_entries(const reading_entry *entries, size_t count,
                               uint32_t attribute, tei_reading *out) {
    out->attempt = 7;
    out->attempt_known = true;
    for (size_t i = 0; i < count; ++i) {
        if (entries[i].attribute != attribute) {
            continue;
        }
        switch (entries[i].state) {
        case 0: {
            tei_decimal value;
            tei_status status = tei_decimal_from_text(entries[i].text, strlen(entries[i].text), &value);
            if (status != TEI_OK) {
                return status;
            }
            out->state = TEI_PRESENT;
            out->value = value;
            return TEI_OK;
        }
        case 1:
            out->state = TEI_NULL;
            return TEI_OK;
        default:
            out->state = TEI_NOT_FETCHED;
            return TEI_OK;
        }
    }
    out->state = TEI_NOT_FETCHED;
    return TEI_OK;
}

`)
	}
	body.WriteString(`static const char *result_name(tei_result result) {
    switch (result) {
    case TEI_SATISFIED:
        return "satisfied";
    case TEI_NOT_SATISFIED:
        return "not-satisfied";
    case TEI_UNDECIDED:
        return "undecided";
    }
    return "unknown";
}

`)
	for index := range bindings {
		attrs := needed[index]
		switch mode[index] {
		case readingPresence:
			fmt.Fprintf(&body, "static tei_status read_%d(void *context, uint32_t attribute, tei_presence_reading *out) {\n", index)
			fmt.Fprintf(&body, "    return read_presence_entries(context, %d, attribute, out);\n}\n\n", len(attrs))
		case readingDate:
			fmt.Fprintf(&body, "static tei_status read_%d(void *context, uint32_t attribute, tei_date_reading *out) {\n", index)
			fmt.Fprintf(&body, "    return read_date_entries(context, %d, attribute, out);\n}\n\n", len(attrs))
		default:
			fmt.Fprintf(&body, "static tei_status read_%d(void *context, uint32_t attribute, tei_reading *out) {\n", index)
			fmt.Fprintf(&body, "    return read_entries(context, %d, attribute, out);\n}\n\n", len(attrs))
		}
	}
	body.WriteString("int main(void) {\n")
	for index, row := range examples.Rows {
		for bindingIndex, binding := range bindings {
			attrs := needed[bindingIndex]
			body.WriteString("\t{\n")
			fmt.Fprintf(&body, "\t\treading_entry entries[%d] = {\n", len(attrs))
			for _, attr := range attrs {
				text, state := rowValue(row, string(attr.id))
				fmt.Fprintf(&body, "\t\t\t{%d, ", attr.number)
				switch state {
				case statePresent:
					fmt.Fprintf(&body, "%s, 0},\n", cStringLiteral(text))
				case stateNull:
					body.WriteString("NULL, 1},\n")
				default:
					body.WriteString("NULL, 2},\n")
				}
			}
			body.WriteString("\t\t};\n")
			body.WriteString("\t\ttei_result result = TEI_UNDECIDED;\n")
			body.WriteString("\t\ttei_reason reason = TEI_REASON_NONE;\n")
			if mode[bindingIndex] == readingPresence || mode[bindingIndex] == readingDate {
				body.WriteString("\t\tuint32_t about = 0;\n")
				fmt.Fprintf(&body, "\t\ttei_status status = %s(read_%d, entries, &result, &reason, &about);\n", binding.Check, bindingIndex)
				body.WriteString("\t\tif (status != TEI_OK) {\n")
				fmt.Fprintf(&body, "\t\t\tprintf(\"%d\\t%s\\terror-%%d\\n\", (int)status);\n", index, string(binding.Element))
				body.WriteString("\t\t} else {\n")
				fmt.Fprintf(&body, "\t\t\tprintf(\"%d\\t%s\\t%%s\\n\", result_name(result));\n", index, string(binding.Element))
				body.WriteString("\t\t}\n")
			} else {
				fmt.Fprintf(&body, "\t\ttei_status status = %s(read_%d, entries, &result, &reason);\n", binding.Check, bindingIndex)
				body.WriteString("\t\tif (status != TEI_OK) {\n")
				fmt.Fprintf(&body, "\t\t\tprintf(\"%d\\t%s\\terror-%%d\\n\", (int)status);\n", index, string(binding.Element))
				body.WriteString("\t\t} else {\n")
				fmt.Fprintf(&body, "\t\t\tprintf(\"%d\\t%s\\t%%s\\n\", result_name(result));\n", index, string(binding.Element))
				body.WriteString("\t\t}\n")
			}
			body.WriteString("\t}\n")
		}
	}
	body.WriteString("\treturn 0;\n}\n")
	return []byte(body.String()), nil
}

// rowState is how an example row states one value.
type rowState int

const (
	statePresent rowState = iota
	stateNull
	stateNotFetched
)

// rowValue reads one example row's value for an attribute. A missing key is
// "not fetched"; a key whose value is null is a null reading; a present key
// carries the text.
func rowValue(row conformance.Example, attribute string) (string, rowState) {
	value, ok := row.Values[attribute]
	if !ok {
		return "", stateNotFetched
	}
	if value == nil {
		return "", stateNull
	}
	return *value, statePresent
}

// cStringLiteral renders text as a C string literal.
func cStringLiteral(text string) string {
	var out strings.Builder
	out.WriteByte('"')
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\\':
			out.WriteString(`\\`)
		case '"':
			out.WriteString(`\"`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		default:
			if text[i] < 0x20 || text[i] > 0x7e {
				fmt.Fprintf(&out, `\x%02x""`, text[i])
				continue
			}
			out.WriteByte(text[i])
		}
	}
	out.WriteByte('"')
	return out.String()
}

// compileAndRun writes the generated files and the harness into a temporary
// directory, compiles them with the machine's C compiler, and runs the result.
// A machine without a compiler states that the answer could not be observed;
// it is never reported as an answer.
func compileAndRun(files []conformance.File, harness []byte) (string, error) {
	native, wsl, err := cCompiler()
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "tei-cemit-execute-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	for _, file := range files {
		path := filepath.Join(dir, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, file.Content, 0o644); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "harness.c"), harness, 0o644); err != nil {
		return "", err
	}
	var sourceFiles []string
	for _, file := range files {
		if strings.HasSuffix(file.Path, ".c") {
			sourceFiles = append(sourceFiles, file.Path)
		}
	}
	args := append([]string{"-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic"}, sourceFiles...)
	args = append(args, "harness.c", "-o", "harness")
	var build, run *exec.Cmd
	if wsl {
		wslArgs := append([]string{"--cd", dir, "-e", "gcc"}, args...)
		build = exec.Command("wsl.exe", wslArgs...)
		run = exec.Command("wsl.exe", "--cd", dir, "-e", "./harness")
	} else {
		build = exec.Command(native, args...)
		build.Dir = dir
		name := "harness"
		if runtime.GOOS == "windows" {
			name = "harness.exe"
		}
		run = exec.Command(filepath.Join(dir, name))
		run.Dir = dir
	}
	if output, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("the generated C and the harness did not compile: %v\n%s", err, output)
	}
	output, err := run.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("the C harness did not run: %v\n%s", err, output)
	}
	return string(output), nil
}

// cCompiler locates a native C compiler, or states that on Windows the compiler
// is reached through WSL. It reports which of the two this machine has.
func cCompiler() (native string, wsl bool, err error) {
	for _, name := range []string{"gcc", "cc", "clang"} {
		if path, lookErr := exec.LookPath(name); lookErr == nil {
			return path, false, nil
		}
	}
	if runtime.GOOS == "windows" {
		if _, lookErr := exec.LookPath("wsl.exe"); lookErr == nil {
			return "", true, nil
		}
	}
	return "", false, fmt.Errorf("no C compiler is available on this machine")
}

// parseAnswers turns the harness output into one answer set per example row.
func parseAnswers(examples conformance.Examples, bindings []cemit.Binding, raw string) ([]conformance.ExampleAnswers, error) {
	answers := make([]conformance.ExampleAnswers, 0, len(examples.Rows))
	for _, row := range examples.Rows {
		answers = append(answers, conformance.ExampleAnswers{Name: row.Name, Answers: map[string]string{}})
	}
	elements := map[string]bool{}
	for _, binding := range bindings {
		elements[string(binding.Element)] = true
	}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		// A native Windows compiler writes CRLF; the answer is the same.
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			return nil, fmt.Errorf("the C harness printed %q, which is not row, element, answer", line)
		}
		index, err := strconv.Atoi(fields[0])
		if err != nil || index < 0 || index >= len(answers) {
			return nil, fmt.Errorf("the C harness named row %q, which the examples do not hold", fields[0])
		}
		if !elements[fields[1]] {
			return nil, fmt.Errorf("the C harness answered %q, which no binding names", fields[1])
		}
		if strings.HasPrefix(fields[2], "error-") {
			answers[index].Failure = "the generated check returned " + fields[2]
			continue
		}
		answers[index].Answers[fields[1]] = fields[2]
	}
	for i, answer := range answers {
		if answer.Failure != "" {
			continue
		}
		for symbol := range examples.Rows[i].Expect {
			if _, ok := answer.Answers[symbol]; !ok {
				answers[i].Failure = "the generated check gave no answer for " + symbol
			}
		}
	}
	return answers, nil
}
