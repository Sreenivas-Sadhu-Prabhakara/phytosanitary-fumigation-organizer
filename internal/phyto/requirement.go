package phyto

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Phyto status values: either a recorded answer, or the ISPM 32 default when
// the owner has recorded nothing for this destination and commodity.
const (
	PhytoRequired    = "required"
	PhytoNotRequired = "not-required"
	PhytoLikely      = "likely"
	PhytoUnlikely    = "unlikely"
	PhytoUnknown     = "unknown"
)

// StaleRuleDays is when a recorded rule is flagged for re-checking. A
// convention of this tool: import conditions change and a year-old lookup is
// worth confirming before the next shipment.
const StaleRuleDays = 365

// NeededTreatment is one treatment the shipment needs before it sails.
type NeededTreatment struct {
	For          string `json:"for"` // "commodity" or "wood packaging"
	Method       Method `json:"method"`
	MethodLabel  string `json:"methodLabel"`
	ScheduleID   string `json:"scheduleId"`
	Basis        string `json:"basis"`
	CheckCurrent bool   `json:"checkCurrent"`
}

// Requirement is what the destination asks of this shipment, as far as the
// owner's own rules and the international standards can say.
type Requirement struct {
	Phyto                 string            `json:"phyto"`
	PhytoBasis            string            `json:"phytoBasis"`
	ImportPermit          Tri               `json:"importPermit"`
	ImportPermitBasis     string            `json:"importPermitBasis"`
	Treatments            []NeededTreatment `json:"treatments"`
	AdditionalDeclaration string            `json:"additionalDeclaration"`
	RuleIDs               []int             `json:"ruleIds"`
	Notes                 []string          `json:"notes"`
}

// NeedsTreatment reports whether anything has to be treated before sailing.
func (r Requirement) NeedsTreatment() bool { return len(r.Treatments) > 0 }

// NeedsPhyto reports whether the shipment should be planned as needing a
// certificate: a recorded yes, or a likely-by-category with nothing recorded.
func (r Requirement) NeedsPhyto() bool {
	return r.Phyto == PhytoRequired || r.Phyto == PhytoLikely
}

func ruleLabel(r Rule) string {
	return fmt.Sprintf("your rule #%d (%s · %s)", r.ID, r.Country, r.Commodity)
}

// matchRules returns the rules that apply to a shipment, most specific first:
// country and commodity, then country alone, then commodity alone.
func matchRules(s Shipment, rules []Rule) []Rule {
	type scored struct {
		rule  Rule
		score int
	}
	var hits []scored
	for _, r := range rules {
		country := r.Country == "*" || strings.EqualFold(r.Country, s.Destination)
		commodity := r.Commodity == "*" || strings.EqualFold(r.Commodity, s.Commodity)
		if !country || !commodity {
			continue
		}
		score := 0
		if r.Country != "*" {
			score += 2
		}
		if r.Commodity != "*" {
			score++
		}
		hits = append(hits, scored{r, score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].rule.ID < hits[j].rule.ID
	})
	out := make([]Rule, len(hits))
	for i, h := range hits {
		out[i] = h.rule
	}
	return out
}

// categoryDefault is what ISPM 32 suggests when the owner has recorded
// nothing for this destination and commodity.
func categoryDefault(category int) (string, string) {
	switch category {
	case 1:
		return PhytoUnlikely, "ISPM 32 category 1: processed to the point it cannot carry quarantine pests, so a phytosanitary certificate should not normally be required. Nothing is recorded for this destination — confirm before you rely on it."
	case 2:
		return PhytoLikely, "ISPM 32 category 2: processed, but may still carry some pests. Destinations commonly ask for a certificate. Nothing is recorded for this destination — look it up and record a rule."
	case 3:
		return PhytoLikely, "ISPM 32 category 3: not processed, for consumption or processing. Destinations commonly ask for a certificate. Nothing is recorded for this destination — look it up and record a rule."
	case 4:
		return PhytoLikely, "ISPM 32 category 4: plants or seeds for planting, the highest-risk class. A certificate, and often an import permit, is usual. Nothing is recorded for this destination — look it up and record a rule."
	}
	return PhytoUnknown, "Nothing is recorded for this destination and commodity, and no ISPM 32 category is set on the shipment. Look up the destination's import conditions and record a rule."
}

// RequirementFor works out what a shipment needs. Rules the owner recorded
// always win; the standards fill in only what no rule says.
func RequirementFor(s Shipment, rules []Rule, schedules []Schedule, asOf time.Time) Requirement {
	req := Requirement{Treatments: []NeededTreatment{}, RuleIDs: []int{}, Notes: []string{}}
	matched := matchRules(s, rules)
	for _, r := range matched {
		req.RuleIDs = append(req.RuleIDs, r.ID)
		if r.CheckedOn != "" && DaysBetween(mustDate(r.CheckedOn), asOf) > StaleRuleDays {
			req.Notes = append(req.Notes, fmt.Sprintf("%s was last checked on %s — over a year ago. Re-check it.", ruleLabel(r), r.CheckedOn))
		}
		if r.CheckedOn == "" {
			req.Notes = append(req.Notes, fmt.Sprintf("%s has no checked-on date.", ruleLabel(r)))
		}
	}

	// Phytosanitary certificate.
	for _, r := range matched {
		if r.Phyto != Unknown {
			req.Phyto = PhytoNotRequired
			if r.Phyto == Yes {
				req.Phyto = PhytoRequired
			}
			req.PhytoBasis = ruleLabel(r) + sourceSuffix(r)
			break
		}
	}
	if req.Phyto == "" {
		req.Phyto, req.PhytoBasis = categoryDefault(s.Category)
	}

	// Import permit.
	req.ImportPermitBasis = "not recorded for this destination"
	for _, r := range matched {
		if r.ImportPermit != Unknown {
			req.ImportPermit = r.ImportPermit
			req.ImportPermitBasis = ruleLabel(r) + sourceSuffix(r)
			break
		}
	}

	// Additional declaration.
	for _, r := range matched {
		if strings.TrimSpace(r.AdditionalDeclaration) != "" {
			req.AdditionalDeclaration = strings.TrimSpace(r.AdditionalDeclaration)
			break
		}
	}

	// Commodity treatment.
	for _, r := range matched {
		if r.Treatment != MethodNone {
			nt := NeededTreatment{For: "commodity", Method: r.Treatment, MethodLabel: r.Treatment.Label(),
				ScheduleID: r.ScheduleID, Basis: ruleLabel(r) + sourceSuffix(r)}
			if r.ScheduleID != "" {
				if sch := findSchedule(schedules, r.ScheduleID); sch == nil {
					req.Notes = append(req.Notes, fmt.Sprintf("%s names schedule %q, which is not in your schedules.", ruleLabel(r), r.ScheduleID))
				} else {
					nt.CheckCurrent = sch.CheckCurrent
				}
			} else {
				req.Notes = append(req.Notes, fmt.Sprintf("%s asks for %s but names no schedule, so a certificate cannot be checked against it.", ruleLabel(r), r.Treatment.Label()))
			}
			if r.Treatment == MethodMB {
				req.Notes = append(req.Notes, "Methyl bromide is phased out under the Montreal Protocol except for quarantine and pre-shipment use. Some destinations restrict it or prefer an alternative — confirm it is still accepted.")
			}
			req.Treatments = append(req.Treatments, nt)
			break
		}
	}

	// Wood packaging: ISPM 15 applies whatever is inside.
	switch s.Wood {
	case WoodSolid:
		req.Treatments = append(req.Treatments, NeededTreatment{
			For: "wood packaging", Method: MethodHT, MethodLabel: "Heat treatment or methyl bromide",
			ScheduleID: "ispm15-ht",
			Basis:      "ISPM 15: solid wood packaging (pallets, crates, dunnage) must be treated by an approved measure and carry the IPPC mark. Most countries apply it; a supplier's pallets already marked HT or MB meet it.",
		})
	case WoodProcessed:
		req.Notes = append(req.Notes, "Packaging is processed wood (plywood, particle board, OSB, veneer), which ISPM 15 does not regulate. Make sure no solid-wood dunnage or skids are mixed in.")
	}

	return req
}

func sourceSuffix(r Rule) string {
	if strings.TrimSpace(r.Source) == "" {
		return " — no source recorded"
	}
	return " — source: " + strings.TrimSpace(r.Source)
}

func findSchedule(schedules []Schedule, id string) *Schedule {
	for i := range schedules {
		if schedules[i].ID == id {
			return &schedules[i]
		}
	}
	return nil
}
