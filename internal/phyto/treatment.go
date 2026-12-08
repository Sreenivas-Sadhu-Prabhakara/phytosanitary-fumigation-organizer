package phyto

import (
	"errors"
	"fmt"
	"strings"
)

// Schedule is a treatment specification a certificate is checked against:
// the minimum the treatment must have achieved. Every figure is editable;
// CheckCurrent marks the ones the owner must confirm against the current text
// of the standard or the destination's import conditions.
type Schedule struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Method         Method  `json:"method"`
	MinTempC       float64 `json:"minTempC"`       // fumigation: lowest temperature this schedule is valid at
	DoseGPerM3     float64 `json:"doseGPerM3"`     // fumigation: minimum applied dose
	ExposureHours  float64 `json:"exposureHours"`  // fumigation: minimum exposure
	MinFinalGPerM3 float64 `json:"minFinalGPerM3"` // fumigation: minimum concentration at end of exposure
	MinCT          float64 `json:"minCT"`          // fumigation: minimum concentration × time, g·h/m³
	CoreTempC      float64 `json:"coreTempC"`      // heat: minimum core temperature
	CoreMinutes    float64 `json:"coreMinutes"`    // heat: minimum continuous minutes at core temperature
	Source         string  `json:"source"`
	CheckCurrent   bool    `json:"checkCurrent"`
}

func (s *Schedule) normalise() error {
	s.ID = strings.TrimSpace(s.ID)
	s.Name = strings.TrimSpace(s.Name)
	if s.ID == "" || strings.ContainsAny(s.ID, " \t\n/?#") {
		return errors.New("a schedule needs a short id with no spaces, such as ispm15-ht")
	}
	if s.Name == "" {
		return errors.New("a schedule needs a name")
	}
	var err error
	if s.Method, err = ParseMethod(string(s.Method)); err != nil {
		return err
	}
	if s.Method == MethodNone {
		return errors.New("a schedule needs a method")
	}
	for name, v := range map[string]float64{"dose": s.DoseGPerM3, "exposure": s.ExposureHours,
		"final concentration": s.MinFinalGPerM3, "CT": s.MinCT, "core minutes": s.CoreMinutes} {
		if v < 0 {
			return fmt.Errorf("%s cannot be negative", name)
		}
	}
	return nil
}

// DefaultSchedules are the wood-packaging schedules of ISPM 15. The heat
// schedule — 56 °C at the core for 30 continuous minutes — is the well-known
// one. The methyl bromide bands are shipped as we read ISPM 15 Annex 1 and
// flagged CheckCurrent: confirm them against the current text before relying
// on them. Commodity schedules vary by destination and pest and are not
// shipped at all — the owner adds the one their import permit or the
// destination's conditions name.
func DefaultSchedules() []Schedule {
	const src = "ISPM 15, Annex 1"
	return []Schedule{
		{ID: "ispm15-ht", Name: "ISPM 15 heat treatment (HT)", Method: MethodHT,
			CoreTempC: 56, CoreMinutes: 30, Source: src},
		{ID: "ispm15-mb-21", Name: "ISPM 15 methyl bromide, 21 °C or above", Method: MethodMB,
			MinTempC: 21, ExposureHours: 24, MinCT: 650, MinFinalGPerM3: 24, Source: src, CheckCurrent: true},
		{ID: "ispm15-mb-16", Name: "ISPM 15 methyl bromide, 16 °C or above", Method: MethodMB,
			MinTempC: 16, ExposureHours: 24, MinCT: 800, MinFinalGPerM3: 28, Source: src, CheckCurrent: true},
		{ID: "ispm15-mb-10", Name: "ISPM 15 methyl bromide, 10 °C or above", Method: MethodMB,
			MinTempC: 10, ExposureHours: 24, MinCT: 900, MinFinalGPerM3: 32, Source: src, CheckCurrent: true},
	}
}

// Finding is one line of a certificate check.
type Finding struct {
	Item   string `json:"item"`
	Status string `json:"status"` // ok, fail, missing
	Detail string `json:"detail"`
}

// Check is the verdict on one treatment certificate.
type Check struct {
	Overall  string    `json:"overall"` // pass, fail, incomplete
	CT       float64   `json:"ct"`
	Findings []Finding `json:"findings"`
}

// ConcentrationTime integrates the gas readings by the trapezoidal rule, in
// g·h/m³. It does not extrapolate before the first reading or after the last,
// so it can only understate the CT achieved — the safe direction for a check.
func ConcentrationTime(readings []Reading) float64 {
	var ct float64
	for i := 1; i < len(readings); i++ {
		a, b := readings[i-1], readings[i]
		ct += (b.Hour - a.Hour) * (a.GPerM + b.GPerM) / 2
	}
	return ct
}

// CheckTreatment compares a certificate with the schedule it claims, and with
// the sailing date of the shipment it covers. A nil schedule still checks the
// dates and says which schedule is missing.
func CheckTreatment(t Treatment, sch *Schedule, etd string, maxAgeDays int) Check {
	c := Check{Findings: []Finding{}}
	add := func(item, status, detail string) {
		c.Findings = append(c.Findings, Finding{Item: item, Status: status, Detail: detail})
	}

	if sch == nil {
		add("Schedule", "missing", "no schedule is set, so the figures on this certificate cannot be checked")
	} else {
		if sch.Method != t.Method {
			add("Method", "fail", fmt.Sprintf("the certificate is %s but the schedule %q is %s", t.Method.Label(), sch.Name, sch.Method.Label()))
		} else {
			add("Method", "ok", sch.Method.Label())
		}
		switch sch.Method {
		case MethodHT:
			checkHeat(t, sch, add)
		default:
			c.CT = checkFumigation(t, sch, add)
		}
	}

	if etd != "" {
		sail, when := mustDate(etd), mustDate(t.Date)
		gap := DaysBetween(when, sail)
		switch {
		case when.After(sail):
			add("Timing", "fail", fmt.Sprintf("treated on %s, after the sailing on %s", t.Date, etd))
		case maxAgeDays > 0 && gap > maxAgeDays:
			add("Timing", "fail", fmt.Sprintf("treated %d days before sailing; your limit is %d", gap, maxAgeDays))
		default:
			add("Timing", "ok", fmt.Sprintf("treated %d days before sailing", gap))
		}
	}

	c.Overall = "pass"
	for _, f := range c.Findings {
		if f.Status == "fail" {
			c.Overall = "fail"
			break
		}
		if f.Status == "missing" {
			c.Overall = "incomplete"
		}
	}
	return c
}

func checkHeat(t Treatment, sch *Schedule, add func(string, string, string)) {
	if sch.CoreTempC > 0 {
		switch {
		case t.CoreTempC == 0:
			add("Core temperature", "missing", fmt.Sprintf("the schedule needs %g °C at the core; none recorded", sch.CoreTempC))
		case t.CoreTempC < sch.CoreTempC:
			add("Core temperature", "fail", fmt.Sprintf("%g °C recorded, schedule needs at least %g °C", t.CoreTempC, sch.CoreTempC))
		default:
			add("Core temperature", "ok", fmt.Sprintf("%g °C ≥ %g °C", t.CoreTempC, sch.CoreTempC))
		}
	}
	if sch.CoreMinutes > 0 {
		switch {
		case t.CoreMinutes == 0:
			add("Time at temperature", "missing", fmt.Sprintf("the schedule needs %g continuous minutes; none recorded", sch.CoreMinutes))
		case t.CoreMinutes < sch.CoreMinutes:
			add("Time at temperature", "fail", fmt.Sprintf("%g min recorded, schedule needs at least %g min", t.CoreMinutes, sch.CoreMinutes))
		default:
			add("Time at temperature", "ok", fmt.Sprintf("%g min ≥ %g min", t.CoreMinutes, sch.CoreMinutes))
		}
	}
}

func checkFumigation(t Treatment, sch *Schedule, add func(string, string, string)) float64 {
	if sch.MinTempC != 0 {
		if t.TempC < sch.MinTempC {
			add("Temperature", "fail", fmt.Sprintf("%g °C recorded; this schedule is only valid at %g °C or above", t.TempC, sch.MinTempC))
		} else {
			add("Temperature", "ok", fmt.Sprintf("%g °C ≥ %g °C", t.TempC, sch.MinTempC))
		}
	}
	if sch.DoseGPerM3 > 0 {
		switch {
		case t.DoseGPerM3 == 0:
			add("Dose", "missing", fmt.Sprintf("the schedule needs %g g/m³; none recorded", sch.DoseGPerM3))
		case t.DoseGPerM3 < sch.DoseGPerM3:
			add("Dose", "fail", fmt.Sprintf("%g g/m³ applied, schedule needs at least %g g/m³", t.DoseGPerM3, sch.DoseGPerM3))
		default:
			add("Dose", "ok", fmt.Sprintf("%g g/m³ ≥ %g g/m³", t.DoseGPerM3, sch.DoseGPerM3))
		}
	}
	if sch.ExposureHours > 0 {
		switch {
		case t.ExposureHours == 0:
			add("Exposure", "missing", fmt.Sprintf("the schedule needs %g h; none recorded", sch.ExposureHours))
		case t.ExposureHours < sch.ExposureHours:
			add("Exposure", "fail", fmt.Sprintf("%g h recorded, schedule needs at least %g h", t.ExposureHours, sch.ExposureHours))
		default:
			add("Exposure", "ok", fmt.Sprintf("%g h ≥ %g h", t.ExposureHours, sch.ExposureHours))
		}
	}

	var ct float64
	if sch.MinFinalGPerM3 > 0 {
		if len(t.Readings) == 0 {
			add("Final concentration", "missing", fmt.Sprintf("the schedule needs at least %g g/m³ at the end of exposure; no readings recorded", sch.MinFinalGPerM3))
		} else {
			last := t.Readings[len(t.Readings)-1]
			switch {
			case sch.ExposureHours > 0 && last.Hour < sch.ExposureHours:
				add("Final concentration", "missing", fmt.Sprintf("the last reading is at %g h, before the end of the %g h exposure", last.Hour, sch.ExposureHours))
			case last.GPerM < sch.MinFinalGPerM3:
				add("Final concentration", "fail", fmt.Sprintf("%g g/m³ at %g h, schedule needs at least %g g/m³", last.GPerM, last.Hour, sch.MinFinalGPerM3))
			default:
				add("Final concentration", "ok", fmt.Sprintf("%g g/m³ at %g h ≥ %g g/m³", last.GPerM, last.Hour, sch.MinFinalGPerM3))
			}
		}
	}
	if sch.MinCT > 0 {
		if len(t.Readings) < 2 {
			add("Concentration × time", "missing", fmt.Sprintf("the schedule needs a CT of %g g·h/m³; at least two readings are needed to work it out", sch.MinCT))
		} else {
			ct = ConcentrationTime(t.Readings)
			if ct < sch.MinCT {
				add("Concentration × time", "fail", fmt.Sprintf("CT %.0f g·h/m³ from the readings, schedule needs at least %g", ct, sch.MinCT))
			} else {
				add("Concentration × time", "ok", fmt.Sprintf("CT %.0f g·h/m³ ≥ %g", ct, sch.MinCT))
			}
		}
	}
	return ct
}
