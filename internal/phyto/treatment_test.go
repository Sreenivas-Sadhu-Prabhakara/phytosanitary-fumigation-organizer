package phyto

import (
	"math"
	"strings"
	"testing"
)

func schedule(t *testing.T, id string) *Schedule {
	t.Helper()
	all := DefaultSchedules()
	s := findSchedule(all, id)
	if s == nil {
		t.Fatalf("no default schedule %q", id)
	}
	return s
}

func findingStatus(c Check, item string) string {
	for _, f := range c.Findings {
		if f.Item == item {
			return f.Status
		}
	}
	return "absent"
}

// A typical 24-hour wood-packaging fumigation log.
var goodReadings = []Reading{{0, 48}, {2, 40}, {4, 36}, {24, 30}}

func TestConcentrationTimeIsTrapezoidal(t *testing.T) {
	// (2×(48+40)/2) + (2×(40+36)/2) + (20×(36+30)/2) = 88 + 76 + 660
	if got := ConcentrationTime(goodReadings); math.Abs(got-824) > 1e-9 {
		t.Fatalf("CT = %v, want 824", got)
	}
	if got := ConcentrationTime([]Reading{{0, 40}}); got != 0 {
		t.Fatalf("one reading gives CT %v, want 0", got)
	}
	if got := ConcentrationTime(nil); got != 0 {
		t.Fatalf("no readings gives CT %v, want 0", got)
	}
}

func TestMethylBromidePassesTheBandItMeets(t *testing.T) {
	tr := Treatment{CertNo: "F1", Method: MethodMB, Date: "2026-03-01", DoseGPerM3: 48,
		ExposureHours: 24, TempC: 18, Readings: goodReadings}
	c := CheckTreatment(tr, schedule(t, "ispm15-mb-16"), "2026-03-05", 0)
	if c.Overall != "pass" {
		t.Fatalf("overall = %s, findings %+v", c.Overall, c.Findings)
	}
	if math.Abs(c.CT-824) > 1e-9 {
		t.Fatalf("CT = %v", c.CT)
	}
}

func TestMethylBromideFailsAColderBandsCT(t *testing.T) {
	tr := Treatment{CertNo: "F1", Method: MethodMB, Date: "2026-03-01", ExposureHours: 24, TempC: 12, Readings: goodReadings}
	c := CheckTreatment(tr, schedule(t, "ispm15-mb-10"), "", 0)
	if c.Overall != "fail" || findingStatus(c, "Concentration × time") != "fail" {
		t.Fatalf("824 < 900 should fail: %+v", c)
	}
	if findingStatus(c, "Final concentration") != "fail" { // 30 < 32
		t.Fatalf("final 30 < 32 should fail: %+v", c.Findings)
	}
}

func TestMethylBromideBelowTheBandTemperatureFails(t *testing.T) {
	tr := Treatment{CertNo: "F1", Method: MethodMB, Date: "2026-03-01", ExposureHours: 24, TempC: 12, Readings: goodReadings}
	c := CheckTreatment(tr, schedule(t, "ispm15-mb-16"), "", 0)
	if findingStatus(c, "Temperature") != "fail" || c.Overall != "fail" {
		t.Fatalf("12 °C on a 16 °C schedule should fail: %+v", c)
	}
}

func TestFumigationWithoutReadingsIsIncomplete(t *testing.T) {
	tr := Treatment{CertNo: "F1", Method: MethodMB, Date: "2026-03-01", ExposureHours: 24, TempC: 25}
	c := CheckTreatment(tr, schedule(t, "ispm15-mb-21"), "", 0)
	if c.Overall != "incomplete" {
		t.Fatalf("overall = %s", c.Overall)
	}
	if findingStatus(c, "Final concentration") != "missing" || findingStatus(c, "Concentration × time") != "missing" {
		t.Fatalf("%+v", c.Findings)
	}
}

func TestReadingsThatStopEarlyDoNotProveTheFinalConcentration(t *testing.T) {
	tr := Treatment{CertNo: "F1", Method: MethodMB, Date: "2026-03-01", ExposureHours: 24, TempC: 25,
		Readings: []Reading{{0, 60}, {4, 50}}}
	c := CheckTreatment(tr, schedule(t, "ispm15-mb-21"), "", 0)
	if findingStatus(c, "Final concentration") != "missing" {
		t.Fatalf("%+v", c.Findings)
	}
}

func TestDoseAndExposureAgainstACommoditySchedule(t *testing.T) {
	sch := &Schedule{ID: "x", Name: "x", Method: MethodMB, DoseGPerM3: 32, ExposureHours: 24}
	low := Treatment{CertNo: "F", Method: MethodMB, Date: "2026-01-01", DoseGPerM3: 24, ExposureHours: 12}
	c := CheckTreatment(low, sch, "", 0)
	if findingStatus(c, "Dose") != "fail" || findingStatus(c, "Exposure") != "fail" {
		t.Fatalf("%+v", c.Findings)
	}
	none := Treatment{CertNo: "F", Method: MethodMB, Date: "2026-01-01"}
	c = CheckTreatment(none, sch, "", 0)
	if findingStatus(c, "Dose") != "missing" || c.Overall != "incomplete" {
		t.Fatalf("%+v", c)
	}
}

func TestHeatTreatment(t *testing.T) {
	sch := schedule(t, "ispm15-ht")
	cases := []struct {
		temp, mins float64
		want       string
	}{
		{56, 30, "pass"},
		{60, 45, "pass"},
		{55.9, 30, "fail"},
		{56, 29, "fail"},
		{0, 30, "incomplete"},
	}
	for _, tc := range cases {
		tr := Treatment{CertNo: "H", Method: MethodHT, Date: "2026-01-01", CoreTempC: tc.temp, CoreMinutes: tc.mins}
		if got := CheckTreatment(tr, sch, "", 0).Overall; got != tc.want {
			t.Errorf("%g °C / %g min = %s, want %s", tc.temp, tc.mins, got, tc.want)
		}
	}
}

func TestWrongMethodFails(t *testing.T) {
	tr := Treatment{CertNo: "H", Method: MethodHT, Date: "2026-01-01", CoreTempC: 60, CoreMinutes: 60}
	c := CheckTreatment(tr, schedule(t, "ispm15-mb-21"), "", 0)
	if findingStatus(c, "Method") != "fail" {
		t.Fatalf("%+v", c.Findings)
	}
}

func TestNoScheduleIsIncompleteButStillChecksTiming(t *testing.T) {
	tr := Treatment{CertNo: "F", Method: MethodPhosphine, Date: "2026-03-10"}
	c := CheckTreatment(tr, nil, "2026-03-08", 0)
	if c.Overall != "fail" || findingStatus(c, "Timing") != "fail" {
		t.Fatalf("treated after sailing should fail: %+v", c)
	}
	c = CheckTreatment(tr, nil, "2026-03-12", 0)
	if c.Overall != "incomplete" || findingStatus(c, "Schedule") != "missing" {
		t.Fatalf("%+v", c)
	}
}

func TestMaximumTreatmentAge(t *testing.T) {
	tr := Treatment{CertNo: "F", Method: MethodHT, Date: "2026-03-01", CoreTempC: 56, CoreMinutes: 30}
	sch := schedule(t, "ispm15-ht")
	if c := CheckTreatment(tr, sch, "2026-03-22", 21); c.Overall != "pass" {
		t.Fatalf("21 days with a 21-day limit should pass: %+v", c)
	}
	c := CheckTreatment(tr, sch, "2026-03-23", 21)
	if c.Overall != "fail" || !strings.Contains(c.Findings[len(c.Findings)-1].Detail, "22 days") {
		t.Fatalf("22 days should fail: %+v", c)
	}
	if c := CheckTreatment(tr, sch, "2026-09-01", 0); c.Overall != "pass" {
		t.Fatalf("no limit set should pass: %+v", c)
	}
}

func TestScheduleValidation(t *testing.T) {
	bad := []Schedule{
		{ID: "", Name: "x", Method: MethodMB},
		{ID: "has space", Name: "x", Method: MethodMB},
		{ID: "a", Name: "", Method: MethodMB},
		{ID: "a", Name: "x", Method: ""},
		{ID: "a", Name: "x", Method: "GAS"},
		{ID: "a", Name: "x", Method: MethodMB, DoseGPerM3: -1},
	}
	for i, s := range bad {
		if err := s.normalise(); err == nil {
			t.Errorf("case %d accepted: %+v", i, s)
		}
	}
	for _, s := range DefaultSchedules() {
		if err := s.normalise(); err != nil {
			t.Errorf("default %s refused: %v", s.ID, err)
		}
	}
}
