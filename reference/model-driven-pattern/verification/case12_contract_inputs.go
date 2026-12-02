package mdpverify

import (
	"fmt"

	"tei/internal/operations"
)

// contractInputs turns a derived operation contract into the input names a caller
// must supply, so an adapter reads the names from the contract instead of
// hard-coding them. A detail-set input and a declared digest input both appear
// here: they are the operation's shape, not the adapter's private convention.
type contractInputs struct {
	// Fields are the scalar inputs, in contract order.
	Fields []string
	// DetailSet names the relation whose rows the operation replaces.
	DetailSet string
	// DigestInput is non-empty only when the contract declares a digest guard.
	DigestInput string
}

// contractInputsOf reads the shape from one derived operation contract.
func contractInputsOf(contract operations.OperationContract) contractInputs {
	out := contractInputs{}
	for _, input := range contract.Inputs {
		if input.Role == "detail-set" {
			out.DetailSet = string(input.Attribute)
			continue
		}
		out.Fields = append(out.Fields, string(input.Attribute))
	}
	if contract.DetailSet != nil && contract.DetailSet.Guard == "digest" {
		out.DigestInput = string(contract.DetailSet.DigestInput)
	}
	return out
}

// collectionRequestFromInputs builds the adapter's typed request from a map keyed
// by the contract's input names. It refuses a missing required digest: the
// contract says the guard needs one, so an adapter that silently proceeded would
// be weaker than the contract it claims to implement.
func collectionRequestFromInputs(shape contractInputs, courseID int64, values map[string]string, rows []enrollmentRow, newName string) (saveEnrollmentsRequest, error) {
	digest := ""
	if shape.DigestInput != "" {
		stated, ok := values[shape.DigestInput]
		if !ok || stated == "" {
			return saveEnrollmentsRequest{}, fmt.Errorf("the contract requires input %s (detail-set digest) and the caller stated none", shape.DigestInput)
		}
		digest = stated
	}
	return saveEnrollmentsRequest{
		CourseID:             courseID,
		ExpectedName:         values["school.course.course_name"],
		NewName:              newName,
		Enrollments:          rows,
		ExpectedDetailDigest: digest,
	}, nil
}
