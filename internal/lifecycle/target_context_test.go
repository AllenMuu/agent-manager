package lifecycle

import (
	"testing"

	"github.com/AllenMuu/skill-manager/internal/operation"
)

func TestSamePlanRejectsChangedTargetContext(t *testing.T) {
	left := operation.NewPlan("activate")
	left.TargetContexts = []operation.TargetContext{{Agent: "hermes", Scope: "project", TargetRoot: "/project", TargetPath: "/project/.hermes/skills/demo", Profile: "one"}}
	right := left
	right.TargetContexts = append([]operation.TargetContext(nil), left.TargetContexts...)
	if !samePlan(left, right) {
		t.Fatal("identical target contexts did not match")
	}
	right.TargetContexts[0].Profile = "two"
	if samePlan(left, right) {
		t.Fatal("different target contexts matched")
	}
}

func TestSamePlanAcceptsReorderedTargetContexts(t *testing.T) {
	left := operation.NewPlan("activate")
	left.TargetContexts = []operation.TargetContext{
		{Agent: "hermes", Scope: "project", TargetRoot: "/project", TargetPath: "/project/.hermes/skills/demo"},
		{Agent: "hermes", Scope: "project", TargetRoot: "/project", TargetPath: "/project/.agents/skills/demo"},
	}
	right := left
	right.TargetContexts = []operation.TargetContext{left.TargetContexts[1], left.TargetContexts[0]}
	if !samePlan(left, right) {
		t.Fatal("reordered identical target contexts did not match")
	}
}
