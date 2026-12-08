package phyto

import (
	"strings"
	"testing"
)

func anyNote(notes []string, part string) bool {
	for _, n := range notes {
		if strings.Contains(n, part) {
			return true
		}
	}
	return false
}

func TestCategoryDefaultsWhenNothingIsRecorded(t *testing.T) {
	asOf := mustDate("2026-06-01")
	cases := map[int]string{0: PhytoUnknown, 1: PhytoUnlikely, 2: PhytoLikely, 3: PhytoLikely, 4: PhytoLikely}
	for cat, want := range cases {
		req := RequirementFor(Shipment{Destination: "Japan", Commodity: "Mango", Category: cat}, nil, nil, asOf)
		if req.Phyto != want {
			t.Errorf("category %d = %s, want %s", cat, req.Phyto, want)
		}
		if !strings.Contains(req.PhytoBasis, "Nothing is recorded") {
			t.Errorf("category %d basis does not say nothing is recorded: %s", cat, req.PhytoBasis)
		}
	}
}

func TestMostSpecificRuleWinsFieldByField(t *testing.T) {
	rules := []Rule{
		{ID: 1, Country: "*", Commodity: "Mango", Phyto: Yes, AdditionalDeclaration: "generic AD"},
		{ID: 2, Country: "Japan", Commodity: "*", ImportPermit: No, Source: "MAFF page"},
		{ID: 3, Country: "japan", Commodity: "mango", Phyto: Yes, Treatment: MethodVHT, ScheduleID: "jp-vht", AdditionalDeclaration: "Treated with VHT"},
		{ID: 4, Country: "Korea", Commodity: "Mango", Phyto: No},
	}
	schedules := []Schedule{{ID: "jp-vht", Name: "VHT", Method: MethodVHT}}
	req := RequirementFor(Shipment{Destination: "Japan", Commodity: "Mango", Wood: WoodNone}, rules, schedules, mustDate("2026-06-01"))

	if req.Phyto != PhytoRequired || !strings.Contains(req.PhytoBasis, "#3") {
		t.Fatalf("phyto from rule 3 expected: %s / %s", req.Phyto, req.PhytoBasis)
	}
	if req.ImportPermit != No || !strings.Contains(req.ImportPermitBasis, "MAFF page") {
		t.Fatalf("import permit from rule 2 expected: %s / %s", req.ImportPermit, req.ImportPermitBasis)
	}
	if req.AdditionalDeclaration != "Treated with VHT" {
		t.Fatalf("AD = %q", req.AdditionalDeclaration)
	}
	if len(req.Treatments) != 1 || req.Treatments[0].Method != MethodVHT || req.Treatments[0].ScheduleID != "jp-vht" {
		t.Fatalf("treatments = %+v", req.Treatments)
	}
	if len(req.RuleIDs) != 3 || req.RuleIDs[0] != 3 || req.RuleIDs[1] != 2 || req.RuleIDs[2] != 1 {
		t.Fatalf("rule order = %v, want [3 2 1]", req.RuleIDs)
	}
}

func TestARecordedNoBeatsTheCategoryDefault(t *testing.T) {
	rules := []Rule{{ID: 1, Country: "Singapore", Commodity: "Rice crackers", Phyto: No, CheckedOn: "2026-05-01"}}
	req := RequirementFor(Shipment{Destination: "Singapore", Commodity: "Rice crackers", Category: 3}, rules, nil, mustDate("2026-06-01"))
	if req.Phyto != PhytoNotRequired || req.NeedsPhyto() {
		t.Fatalf("got %s", req.Phyto)
	}
	if len(req.Notes) != 0 {
		t.Fatalf("unexpected notes %v", req.Notes)
	}
}

func TestSolidWoodPackagingAddsISPM15(t *testing.T) {
	req := RequirementFor(Shipment{Destination: "USA", Commodity: "Coir", Wood: WoodSolid}, nil, nil, mustDate("2026-06-01"))
	if len(req.Treatments) != 1 || req.Treatments[0].For != "wood packaging" || !strings.Contains(req.Treatments[0].Basis, "ISPM 15") {
		t.Fatalf("%+v", req.Treatments)
	}
	proc := RequirementFor(Shipment{Destination: "USA", Commodity: "Coir", Wood: WoodProcessed}, nil, nil, mustDate("2026-06-01"))
	if len(proc.Treatments) != 0 || !anyNote(proc.Notes, "processed wood") {
		t.Fatalf("processed wood: %+v", proc)
	}
}

func TestStaleAndUndatedRulesAreFlagged(t *testing.T) {
	rules := []Rule{
		{ID: 1, Country: "UAE", Commodity: "*", Phyto: Yes, CheckedOn: "2024-01-01"},
		{ID: 2, Country: "*", Commodity: "Onion", Phyto: Yes},
	}
	req := RequirementFor(Shipment{Destination: "UAE", Commodity: "Onion"}, rules, nil, mustDate("2026-06-01"))
	if !anyNote(req.Notes, "over a year ago") || !anyNote(req.Notes, "no checked-on date") {
		t.Fatalf("notes = %v", req.Notes)
	}
}

func TestMethylBromideRuleCarriesTheMontrealNoteAndScheduleGaps(t *testing.T) {
	rules := []Rule{{ID: 1, Country: "Australia", Commodity: "*", Phyto: Yes, Treatment: MethodMB}}
	req := RequirementFor(Shipment{Destination: "Australia", Commodity: "Cocopeat"}, rules, nil, mustDate("2026-06-01"))
	if !anyNote(req.Notes, "Montreal Protocol") || !anyNote(req.Notes, "names no schedule") {
		t.Fatalf("notes = %v", req.Notes)
	}
	rules[0].ScheduleID = "missing"
	req = RequirementFor(Shipment{Destination: "Australia", Commodity: "Cocopeat"}, rules, nil, mustDate("2026-06-01"))
	if !anyNote(req.Notes, "not in your schedules") {
		t.Fatalf("notes = %v", req.Notes)
	}
}

func TestRuleValidation(t *testing.T) {
	bad := []Rule{
		{},
		{Country: "*", Commodity: "*"},
		{Country: "Japan", Phyto: "maybe"},
		{Country: "Japan", ImportPermit: "sometimes"},
		{Country: "Japan", Treatment: "smoke"},
		{Country: "Japan", CheckedOn: "01/02/2026"},
	}
	for i, r := range bad {
		if err := r.normalise(); err == nil {
			t.Errorf("case %d accepted: %+v", i, r)
		}
	}
	ok := Rule{Country: " Japan ", Phyto: "YES", Treatment: "mb"}
	if err := ok.normalise(); err != nil {
		t.Fatal(err)
	}
	if ok.Commodity != "*" || ok.Phyto != Yes || ok.Treatment != MethodMB || ok.Country != "Japan" {
		t.Fatalf("normalised = %+v", ok)
	}
}
