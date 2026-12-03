package adapter

import (
	"errors"
	"testing"

	"github.com/AllenMuu/skill-manager/internal/resource"
	"github.com/AllenMuu/skill-manager/internal/subagent"
)

func TestHermesSubAgentIsUnsupported(t *testing.T) {
	a := directoryAdapter{target: Target("hermes"), dir: ".hermes"}
	if a.Supports(resource.SubAgent) || len(a.Capabilities(resource.SubAgent)) != 0 {
		t.Fatal("Hermes must not advertise SubAgent support")
	}
	for _, kind := range a.ResourceKinds() {
		if kind == resource.SubAgent {
			t.Fatal("Hermes resource kinds include SubAgent")
		}
	}
	d := subagent.Definition{Version: subagent.Version, ID: "reviewer", Name: "Reviewer", Role: "Reviews", Instructions: "Review."}
	r := SubAgentRequest{Root: t.TempDir(), Scope: SubAgentProject}
	inspection, err := a.InspectSubAgent(d, r)
	if err != nil || inspection.Supported || inspection.Destination != "" {
		t.Fatalf("inspection = %#v, %v", inspection, err)
	}
	plan, err := a.PlanSubAgent(d, r)
	if !errors.Is(err, ErrSubAgentUnsupported) || plan.Destination != "" || plan.Content != "" {
		t.Fatalf("plan = %#v, %v", plan, err)
	}
}
