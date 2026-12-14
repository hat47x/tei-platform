package sourceedit_test

import (
	"strings"
	"testing"

	"tei/internal/sourceedit"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// TestPlanRenameOnTheReferenceWorkspace checks the rename plan against the
// repository's own reference Workspace rather than a synthetic fixture.
//
// A synthetic fixture proves the planner's rules; it does not prove that the
// Source Index of a real Workspace describes the real Source bytes. This test
// uses the real index and the real bytes, and refuses when they disagree.
func TestPlanRenameOnTheReferenceWorkspace(t *testing.T) {
	root := "../../reference/workspace"
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the reference Workspace: %v", err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatalf("build the Source Index: %v", err)
	}

	sources := map[string][]byte{}
	for _, artifact := range index.Artifacts {
		content, readErr := workspace.ReadSource(root, artifact.Path, 4<<20)
		if readErr != nil {
			t.Fatalf("read %s: %v", artifact.Path, readErr)
		}
		sources[artifact.Path] = content
	}
	input := sourceedit.RenamePlanInput{Sources: sources, Index: index}

	// `sales.order_line.line_number` is declared once and read twice, so it is
	// a subject with more than one place to change.
	subject := sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.line_number"}
	plan, err := sourceedit.PlanRename(input, subject, "lineNo")
	if err != nil {
		t.Fatalf("plan rename on the reference Workspace: %v", err)
	}
	if len(plan.Occurrences) < 2 {
		t.Fatalf("the reference subject has %d occurrences, want more than one: %+v",
			len(plan.Occurrences), plan.Occurrences)
	}
	if len(plan.Artifacts) < 2 {
		t.Fatalf("the plan touches %d Sources, want more than one: %v",
			len(plan.Artifacts), plan.Artifacts)
	}

	// Every occurrence must read the name the Source writes and sit inside the
	// Source it names. This is the check that the real index and the real
	// bytes agree.
	//
	// The name on the page is the author's own spelling (`lineNumber`), not
	// the normalised identity (`line_number`): the identity is normalised
	// one-way, so it cannot tell us what is written.
	for _, occurrence := range plan.Occurrences {
		content, ok := sources[occurrence.ArtifactPath]
		if !ok {
			t.Fatalf("the plan names an unknown Source %s", occurrence.ArtifactPath)
		}
		if occurrence.Start < 0 || occurrence.End > len(content) {
			t.Fatalf("the occurrence is outside %s: %+v", occurrence.ArtifactPath, occurrence)
		}
		actual := string(content[occurrence.Start:occurrence.End])
		if actual != "lineNumber" && actual != subject.ID {
			t.Fatalf("the occurrence reads %q, which is neither the written name nor the identity", actual)
		}
	}

	// The reference Workspace writes the attribute in a persistence mapping
	// that the Source Index does not list as a subject reference. The plan
	// must therefore say it is partial and name that place, rather than
	// claiming to cover everything.
	if plan.Complete {
		t.Fatalf("the plan claims to be complete, but the real Workspace has %d uncovered places: %+v",
			len(plan.Uncovered), plan.Uncovered)
	}
	if len(plan.Uncovered) == 0 {
		t.Fatal("the plan does not name the places the Source Index does not list")
	}
	t.Logf("the reference Workspace has %d uncovered places, first: %s:%d",
		len(plan.Uncovered), plan.Uncovered[0].ArtifactPath, plan.Uncovered[0].Start)

	// A rename that would collide with an existing written name must be
	// refused. The identity of an attribute is normalised (`item_code`), while
	// the Source writes the author's spelling (`itemCode`), so the collision
	// is checked on what is written.
	collision := sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.item_code"}
	if _, err := sourceedit.PlanRename(input, collision, "quantity"); err == nil {
		t.Fatal("a rename onto an existing written name was accepted")
	} else if !strings.Contains(err.Error(), "already used") {
		t.Fatalf("the refusal does not say what is wrong: %v", err)
	}
}
