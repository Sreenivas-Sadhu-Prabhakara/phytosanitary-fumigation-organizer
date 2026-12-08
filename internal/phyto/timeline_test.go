package phyto

import (
	"strings"
	"testing"
)

func milestone(p Plan, key string) Milestone {
	for _, m := range p.Milestones {
		if m.Key == key {
			return m
		}
	}
	return Milestone{Status: "absent"}
}

func needsBoth() Requirement {
	return Requirement{Phyto: PhytoRequired, Treatments: []NeededTreatment{{For: "commodity", Method: MethodMB}}}
}

func TestPlanWorksBackwardsFromTheCutoff(t *testing.T) {
	s := Shipment{ETD: "2026-04-20", Cutoff: "2026-04-18"}
	p := PlanFor(s, needsBoth(), DefaultSettings(), 0, mustDate("2026-04-01"))
	// cut-off 18 → inspection 16 (−2) → book inspection 13 (−3);
	// treatment done 16 → start 14 (−2) → book fumigator 12 (−2).
	want := map[string]string{
		"book-treatment": "2026-04-12", "start-treatment": "2026-04-14", "treatment-cert": "2026-04-16",
		"book-inspection": "2026-04-13", "inspection": "2026-04-16", "phyto": "2026-04-18",
	}
	for key, due := range want {
		if got := milestone(p, key).Due; got != due {
			t.Errorf("%s due %s, want %s", key, got, due)
		}
	}
	if p.Anchor != "2026-04-18" || p.AnchorBasis != "cargo cut-off" {
		t.Fatalf("anchor %s (%s)", p.Anchor, p.AnchorBasis)
	}
	if p.Urgency != StatusLater || p.Next == nil || p.Next.Key != "book-treatment" {
		t.Fatalf("urgency %s next %+v", p.Urgency, p.Next)
	}
}

func TestPlanUsesETDLessBufferWithoutACutoff(t *testing.T) {
	p := PlanFor(Shipment{ETD: "2026-04-20"}, needsBoth(), DefaultSettings(), 0, mustDate("2026-04-01"))
	if p.Anchor != "2026-04-18" || !strings.Contains(p.AnchorBasis, "buffer") {
		t.Fatalf("anchor %s (%s)", p.Anchor, p.AnchorBasis)
	}
}

func TestPlanStatusesAgainstToday(t *testing.T) {
	s := Shipment{Cutoff: "2026-04-18"}
	p := PlanFor(s, needsBoth(), DefaultSettings(), 0, mustDate("2026-04-13"))
	if m := milestone(p, "book-treatment"); m.Status != StatusOverdue || m.Days != -1 {
		t.Fatalf("book-treatment %+v", m)
	}
	if m := milestone(p, "book-inspection"); m.Status != StatusDue || m.Days != 0 {
		t.Fatalf("book-inspection %+v", m)
	}
	if m := milestone(p, "phyto"); m.Status != StatusLater { // 5 days > 3
		t.Fatalf("phyto %+v", m)
	}
	if p.Urgency != StatusOverdue {
		t.Fatalf("urgency %s", p.Urgency)
	}
}

func TestPlanMarksDoneFromRecordedFacts(t *testing.T) {
	s := Shipment{Cutoff: "2026-04-18", InspectionOn: "2026-04-16"}
	p := PlanFor(s, needsBoth(), DefaultSettings(), 1, mustDate("2026-04-17"))
	for _, key := range []string{"book-treatment", "start-treatment", "treatment-cert", "book-inspection"} {
		if milestone(p, key).Status != StatusDone {
			t.Errorf("%s should be done: %+v", key, milestone(p, key))
		}
	}
	if p.Next == nil || p.Next.Key != "inspection" {
		t.Fatalf("next = %+v", p.Next)
	}
	s.PhytoNo = "PSC/2026/1"
	p = PlanFor(s, needsBoth(), DefaultSettings(), 1, mustDate("2026-04-17"))
	if p.Urgency != StatusDone || p.Next != nil {
		t.Fatalf("all done expected: %+v", p)
	}
}

func TestPlanWithoutPhytoFinishesTreatmentByTheCutoff(t *testing.T) {
	req := Requirement{Phyto: PhytoNotRequired, Treatments: []NeededTreatment{{For: "wood packaging", Method: MethodHT}}}
	p := PlanFor(Shipment{Cutoff: "2026-04-18"}, req, DefaultSettings(), 0, mustDate("2026-04-01"))
	if milestone(p, "treatment-cert").Due != "2026-04-18" || milestone(p, "phyto").Status != "absent" {
		t.Fatalf("%+v", p.Milestones)
	}
}

func TestPlanEdgeCases(t *testing.T) {
	p := PlanFor(Shipment{}, needsBoth(), DefaultSettings(), 0, mustDate("2026-04-01"))
	if len(p.Milestones) != 0 || !strings.Contains(p.Note, "No sailing date") {
		t.Fatalf("%+v", p)
	}
	p = PlanFor(Shipment{Cutoff: "2026-04-18"}, Requirement{Phyto: PhytoNotRequired}, DefaultSettings(), 0, mustDate("2026-04-01"))
	if p.Urgency != StatusDone || len(p.Milestones) != 0 {
		t.Fatalf("%+v", p)
	}
	p = PlanFor(Shipment{Cutoff: "2026-04-18"}, Requirement{Phyto: PhytoUnknown}, DefaultSettings(), 0, mustDate("2026-04-01"))
	if p.Urgency != StatusDue || !strings.Contains(p.Note, "unknown") {
		t.Fatalf("%+v", p)
	}
}

func TestMilestonesAreInDateOrder(t *testing.T) {
	p := PlanFor(Shipment{Cutoff: "2026-04-18"}, needsBoth(), DefaultSettings(), 0, mustDate("2026-04-01"))
	for i := 1; i < len(p.Milestones); i++ {
		if p.Milestones[i].Due < p.Milestones[i-1].Due {
			t.Fatalf("out of order at %d: %+v", i, p.Milestones)
		}
	}
}
