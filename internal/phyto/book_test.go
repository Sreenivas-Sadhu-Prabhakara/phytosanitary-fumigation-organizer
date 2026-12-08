package phyto

import (
	"strings"
	"testing"
)

func fullShipment() Shipment {
	return Shipment{
		Ref: "INV-0042", Destination: "Japan", Commodity: "Fresh mango", BotanicalName: "Mangifera indica",
		Category: 3, Quantity: "4,800 kg", Packages: "1,200 corrugated cartons", Marks: "AGRO/JP/0042",
		Origin: "Maharashtra, India", Consignee: "Tokyo Fruits KK, Tokyo", Conveyance: "By sea, MV Example",
		PortOfExit: "Nhava Sheva", PortOfEntry: "Tokyo", Wood: WoodSolid, ETD: "2026-04-20", Cutoff: "2026-04-18",
	}
}

func TestBookShipmentLifecycle(t *testing.T) {
	b := New()
	s, err := b.PutShipment(fullShipment())
	if err != nil || s.ID != 1 {
		t.Fatalf("put: %v %+v", err, s)
	}
	s.Notes = "edited"
	if _, err := b.PutShipment(s); err != nil {
		t.Fatal(err)
	}
	if got, _ := b.Shipment(1); got.Notes != "edited" {
		t.Fatalf("edit lost: %+v", got)
	}
	if _, err := b.PutShipment(Shipment{ID: 99, Ref: "x", Destination: "x", Commodity: "x"}); err == nil {
		t.Fatal("editing a missing shipment should fail")
	}
	tr, err := b.PutTreatment(Treatment{ShipmentID: 1, CertNo: "MB-1", Method: MethodMB, Date: "2026-04-15"})
	if err != nil {
		t.Fatal(err)
	}
	if !b.DeleteShipment(1) || b.DeleteShipment(1) {
		t.Fatal("delete should succeed once")
	}
	if len(b.Treatments) != 1 || b.Treatments[0].ShipmentID != 0 || b.Treatments[0].ID != tr.ID {
		t.Fatalf("certificate should stay, unlinked: %+v", b.Treatments)
	}
}

func TestShipmentValidation(t *testing.T) {
	b := New()
	bad := []Shipment{
		{Destination: "x", Commodity: "x"},
		{Ref: "x", Commodity: "x"},
		{Ref: "x", Destination: "x"},
		{Ref: "x", Destination: "x", Commodity: "x", Category: 5},
		{Ref: "x", Destination: "x", Commodity: "x", Wood: "bamboo"},
		{Ref: "x", Destination: "x", Commodity: "x", ETD: "20-04-2026"},
		{Ref: "x", Destination: "x", Commodity: "x", ETD: "2026-04-20", Cutoff: "2026-04-21"},
	}
	for i, s := range bad {
		if _, err := b.PutShipment(s); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	if len(b.Shipments) != 0 {
		t.Fatal("a refused shipment was stored")
	}
}

func TestTreatmentValidation(t *testing.T) {
	b := New()
	bad := []Treatment{
		{Method: MethodMB, Date: "2026-01-01"},
		{CertNo: "a", Date: "2026-01-01"},
		{CertNo: "a", Method: MethodMB},
		{CertNo: "a", Method: MethodMB, Date: "2026-01-01", ShipmentID: 7},
		{CertNo: "a", Method: MethodMB, Date: "2026-01-01", ScheduleID: "nope"},
		{CertNo: "a", Method: MethodMB, Date: "2026-01-01", DoseGPerM3: -1},
		{CertNo: "a", Method: MethodMB, Date: "2026-01-01", Readings: []Reading{{4, 30}, {2, 40}}},
	}
	for i, tr := range bad {
		if _, err := b.PutTreatment(tr); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	if _, err := b.PutTreatment(Treatment{CertNo: "a", Provider: "P", Method: MethodMB, Date: "2026-01-01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.PutTreatment(Treatment{CertNo: "a", Provider: "P", Method: MethodHT, Date: "2026-01-02"}); err == nil {
		t.Fatal("duplicate certificate from the same provider accepted")
	}
}

func TestSchedulesInUseCannotBeDeleted(t *testing.T) {
	b := New()
	if _, err := b.PutRule(Rule{Country: "Japan", ScheduleID: "ispm15-ht"}); err != nil {
		t.Fatal(err)
	}
	if err := b.DeleteSchedule("ispm15-ht"); err == nil {
		t.Fatal("deleted a schedule a rule uses")
	}
	if err := b.DeleteSchedule("ispm15-mb-10"); err != nil {
		t.Fatal(err)
	}
	if err := b.DeleteSchedule("ispm15-mb-10"); err == nil {
		t.Fatal("deleted twice")
	}
	sch, err := b.PutSchedule(Schedule{ID: "ispm15-ht", Name: "Edited", Method: MethodHT, CoreTempC: 56, CoreMinutes: 30})
	if err != nil || sch.Name != "Edited" || len(b.Schedules) != 3 {
		t.Fatalf("replace by id: %v %d", err, len(b.Schedules))
	}
}

func TestNormaliseKeepsIDsAhead(t *testing.T) {
	b := &Book{Shipments: []Shipment{{ID: 7}}, Treatments: []Treatment{{ID: 9}}}
	b.Normalise()
	if b.NextID != 10 || b.Rules == nil || b.Treatments[0].Readings == nil {
		t.Fatalf("%+v", b)
	}
}

func TestDetailAndApplication(t *testing.T) {
	b := New()
	b.Profile = Profile{Name: "Agro Exports", Address: "Pune", Registration: "IEC 0000000000"}
	if _, err := b.PutRule(Rule{Country: "Japan", Commodity: "Fresh mango", Phyto: Yes, Treatment: MethodVHT,
		AdditionalDeclaration: "Fruit treated with VHT", CheckedOn: "2026-03-01"}); err != nil {
		t.Fatal(err)
	}
	s, _ := b.PutShipment(fullShipment())
	asOf := mustDate("2026-04-01")

	v, err := b.Detail(s.ID, asOf)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Requirement.Treatments) != 2 { // VHT on the fruit + ISPM 15 on the pallets
		t.Fatalf("treatments %+v", v.Requirement.Treatments)
	}
	if v.Application.Ready || !strings.Contains(strings.Join(v.Application.Missing, "|"), "2 needed, 0 logged") {
		t.Fatalf("missing = %v", v.Application.Missing)
	}

	if _, err := b.PutTreatment(Treatment{ShipmentID: s.ID, CertNo: "VHT-1", Method: MethodVHT, Date: "2026-04-15", TempC: 47, ExposureHours: 0.33}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.PutTreatment(Treatment{ShipmentID: s.ID, CertNo: "HT-1", Provider: "Pallet Co", Accreditation: "IN-001",
		Method: MethodHT, ScheduleID: "ispm15-ht", Date: "2026-04-10", CoreTempC: 56, CoreMinutes: 30, Covers: "pallets"}); err != nil {
		t.Fatal(err)
	}
	v, _ = b.Detail(s.ID, asOf)
	if !v.Application.Ready {
		t.Fatalf("should be ready, missing %v", v.Application.Missing)
	}
	text := v.Application.Text()
	for _, want := range []string{"Agro Exports", "Mangifera indica", "Fruit treated with VHT", "HT-1", "accreditation IN-001", "ISPM 15 heat treatment"} {
		if !strings.Contains(text, want) {
			t.Errorf("application text lacks %q", want)
		}
	}
	if _, err := b.Detail(99, asOf); err == nil {
		t.Fatal("detail of a missing shipment")
	}
}

func TestApplicationListsEveryMissingRequiredField(t *testing.T) {
	app := BuildApplication(Shipment{Ref: "R", Destination: "Japan", Commodity: "Tea", Category: 1}, Profile{}, Requirement{}, nil, nil)
	got := strings.Join(app.Missing, "|")
	for _, want := range []string{"Quantity declared", "Exporter name", "Declared name and address of consignee", "Distinguishing marks", "Declared point of entry"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing list lacks %q: %s", want, got)
		}
	}
	if strings.Contains(got, "Botanical") {
		t.Error("botanical name should be optional for an ISPM 32 category 1 product")
	}
	if !strings.Contains(app.Text(), "STILL MISSING") {
		t.Error("text should list what is missing")
	}
}

func TestBoardPutsTheMostUrgentFirst(t *testing.T) {
	b := New()
	mk := func(ref, cutoff string, cat int) {
		s := Shipment{Ref: ref, Destination: "Japan", Commodity: "Tea", Category: cat, Cutoff: cutoff}
		if _, err := b.PutShipment(s); err != nil {
			t.Fatal(err)
		}
	}
	mk("later", "2026-06-30", 3)
	mk("late", "2026-04-05", 3)
	mk("none", "2026-04-05", 1)
	mk("soon", "2026-04-09", 3)
	rows := b.Board(mustDate("2026-04-01"))
	order := []string{}
	for _, r := range rows {
		order = append(order, r.Ref+":"+r.Urgency)
	}
	want := "late:overdue|soon:due|later:later|none:done"
	if strings.Join(order, "|") != want {
		t.Fatalf("board order %v, want %s", order, want)
	}
}

func TestBoardFlagsAFailingCertificate(t *testing.T) {
	b := New()
	s, _ := b.PutShipment(Shipment{Ref: "R", Destination: "USA", Commodity: "Coir", Wood: WoodSolid, Cutoff: "2026-06-30"})
	if _, err := b.PutTreatment(Treatment{ShipmentID: s.ID, CertNo: "HT", Method: MethodHT, ScheduleID: "ispm15-ht",
		Date: "2026-06-01", CoreTempC: 50, CoreMinutes: 30}); err != nil {
		t.Fatal(err)
	}
	rows := b.Board(mustDate("2026-04-01"))
	if rows[0].Failing != 1 || rows[0].Urgency != StatusDue {
		t.Fatalf("%+v", rows[0])
	}
	log := b.TreatmentLog()
	if len(log) != 1 || log[0].ShipmentRef != "R" || log[0].Check.Overall != "fail" {
		t.Fatalf("%+v", log)
	}
}

func TestSettingsValidation(t *testing.T) {
	if err := DefaultSettings().Validate(); err != nil {
		t.Fatal(err)
	}
	s := DefaultSettings()
	s.InspectionLeadDays = -1
	if s.Validate() == nil {
		t.Fatal("negative accepted")
	}
	s = DefaultSettings()
	s.TreatmentMaxAgeDays = 400
	if s.Validate() == nil {
		t.Fatal("400 accepted")
	}
}

func TestParseDate(t *testing.T) {
	if d, err := ParseDate(" 2026-02-28 "); err != nil || FormatDate(d) != "2026-02-28" {
		t.Fatalf("%v %v", d, err)
	}
	if _, err := ParseDate("2026-02-30"); err == nil {
		t.Fatal("30 February accepted")
	}
	if d, err := ParseDate(""); err != nil || !d.IsZero() || FormatDate(d) != "" {
		t.Fatal("empty should be zero")
	}
	if DaysBetween(mustDate("2026-03-01"), mustDate("2026-02-27")) != -2 {
		t.Fatal("days between")
	}
}
