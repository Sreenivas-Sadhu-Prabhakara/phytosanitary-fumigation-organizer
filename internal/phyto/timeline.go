package phyto

import (
	"fmt"
	"sort"
	"time"
)

// Milestone statuses, worst first.
const (
	StatusOverdue = "overdue"
	StatusDue     = "due"
	StatusLater   = "later"
	StatusDone    = "done"
)

var statusRank = map[string]int{StatusOverdue: 0, StatusDue: 1, StatusLater: 2, StatusDone: 3}

// Milestone is one step that has to happen by a date for the papers to be
// ready for the vessel.
type Milestone struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Due    string `json:"due"`
	Days   int    `json:"days"` // from asOf to Due; negative is late
	Status string `json:"status"`
}

// Plan is the backwards schedule for one shipment.
type Plan struct {
	Anchor      string      `json:"anchor"`
	AnchorBasis string      `json:"anchorBasis"`
	Milestones  []Milestone `json:"milestones"`
	Next        *Milestone  `json:"next"`
	Urgency     string      `json:"urgency"`
	Note        string      `json:"note"`
}

// PlanFor works backwards from the cargo cut-off (or, if none is recorded,
// the sailing date less the buffer) to say by when each step must be done.
// linkedTreatments is how many treatment certificates are already logged
// against the shipment.
func PlanFor(s Shipment, req Requirement, set Settings, linkedTreatments int, asOf time.Time) Plan {
	p := Plan{Milestones: []Milestone{}}
	var anchor time.Time
	switch {
	case s.Cutoff != "":
		anchor = mustDate(s.Cutoff)
		p.AnchorBasis = "cargo cut-off"
	case s.ETD != "":
		anchor = AddDays(mustDate(s.ETD), -set.CutoffBufferDays)
		p.AnchorBasis = fmt.Sprintf("sailing on %s less your %d-day cut-off buffer", s.ETD, set.CutoffBufferDays)
	default:
		p.Urgency = StatusLater
		p.Note = "No sailing date or cargo cut-off is recorded, so nothing can be scheduled yet."
		return p
	}
	p.Anchor = FormatDate(anchor)

	needPhyto := req.NeedsPhyto()
	needTreat := req.NeedsTreatment()
	if !needPhyto && !needTreat {
		p.Urgency = StatusDone
		p.Note = "Nothing on record needs a certificate or a treatment for this shipment."
		if req.Phyto == PhytoUnknown {
			p.Urgency = StatusDue
			p.Note = "The requirement for this destination is unknown. Look it up before the cut-off on " + p.Anchor + "."
		}
		return p
	}

	add := func(key, label string, due time.Time, done bool) {
		m := Milestone{Key: key, Label: label, Due: FormatDate(due), Days: DaysBetween(asOf, due)}
		switch {
		case done:
			m.Status = StatusDone
		case m.Days < 0:
			m.Status = StatusOverdue
		case m.Days <= set.RemindDays:
			m.Status = StatusDue
		default:
			m.Status = StatusLater
		}
		p.Milestones = append(p.Milestones, m)
	}

	inspection := AddDays(anchor, -set.InspectionToCertDay)
	treatDone := anchor
	if needPhyto {
		treatDone = inspection
	}
	if needTreat {
		treatStart := AddDays(treatDone, -set.TreatmentDays)
		treated := linkedTreatments >= len(req.Treatments)
		add("book-treatment", "Book the fumigator / treatment provider",
			AddDays(treatStart, -set.FumigatorLeadDays), treated || s.FumigatorOn != "")
		add("start-treatment", "Treatment starts", treatStart, treated)
		add("treatment-cert", "Treatment finished, certificate logged here", treatDone, treated)
	}
	if needPhyto {
		issued := s.PhytoNo != ""
		add("book-inspection", "Book the plant-quarantine inspection",
			AddDays(inspection, -set.InspectionLeadDays), issued || s.InspectionOn != "")
		add("inspection", "Inspection of the consignment", inspection, issued)
		add("phyto", "Phytosanitary certificate in hand", anchor, issued)
	}

	// Shown in the order they fall due, so the list reads as a calendar.
	sort.SliceStable(p.Milestones, func(i, j int) bool { return p.Milestones[i].Due < p.Milestones[j].Due })
	p.Urgency = StatusDone
	for i := range p.Milestones {
		m := &p.Milestones[i]
		if m.Status != StatusDone && p.Next == nil {
			next := *m
			p.Next = &next
		}
		if statusRank[m.Status] < statusRank[p.Urgency] {
			p.Urgency = m.Status
		}
	}
	return p
}
