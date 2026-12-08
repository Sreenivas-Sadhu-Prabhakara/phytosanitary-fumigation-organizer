package phyto

import (
	"fmt"
	"strings"
)

// Field is one line of the application.
type Field struct {
	Label    string `json:"label"`
	Value    string `json:"value"`
	Required bool   `json:"required"`
}

// Application is the plant-quarantine application for one shipment, laid out
// in the order of the model phytosanitary certificate in ISPM 12 — the fields
// every exporting country's certificate carries — so the same sheet can be
// keyed into India's DPPQS system or carried to a BPI plant-quarantine office.
// It is a prepared draft, not an official form.
type Application struct {
	Ref        string    `json:"ref"`
	Fields     []Field   `json:"fields"`
	Treatments [][]Field `json:"treatments"`
	Missing    []string  `json:"missing"`
	Ready      bool      `json:"ready"`
}

// BuildApplication fills the application from the shipment, the exporter's
// profile, the requirement and the treatment certificates logged against it.
func BuildApplication(s Shipment, prof Profile, req Requirement, treatments []Treatment, schedules []Schedule) Application {
	app := Application{Ref: s.Ref, Missing: []string{}, Treatments: [][]Field{}}
	exporter := strings.TrimSpace(strings.Join(nonEmpty(prof.Name, prof.Address), "\n"))
	produce := strings.TrimSpace(strings.Join(nonEmpty(s.Commodity, s.Quantity), " — "))

	app.Fields = []Field{
		{"Name and address of exporter", exporter, true},
		{"Exporter registration", prof.Registration, false},
		{"Declared name and address of consignee", s.Consignee, true},
		{"Number and description of packages", s.Packages, true},
		{"Distinguishing marks", s.Marks, true},
		{"Place of origin", s.Origin, true},
		{"Declared means of conveyance", s.Conveyance, true},
		{"Port of exit", s.PortOfExit, true},
		{"Declared point of entry", s.PortOfEntry, true},
		{"Destination country", s.Destination, true},
		{"Name of produce and quantity declared", produce, true},
		{"Botanical name of plants", s.BotanicalName, s.Category != 1},
		{"Additional declaration", req.AdditionalDeclaration, false},
		{"Sailing date (ETD)", s.ETD, false},
		{"Shipment reference", s.Ref, false},
	}
	if strings.TrimSpace(s.Quantity) == "" {
		app.Missing = append(app.Missing, "Quantity declared")
	}
	if strings.TrimSpace(prof.Name) == "" {
		app.Missing = append(app.Missing, "Exporter name (set it under Exporter & settings)")
	}
	for _, f := range app.Fields {
		if f.Required && strings.TrimSpace(f.Value) == "" && f.Label != "Name and address of exporter" {
			app.Missing = append(app.Missing, f.Label)
		}
	}

	for _, t := range treatments {
		chemical := t.Chemical
		if chemical == "" && t.Method == MethodMB {
			chemical = "Methyl bromide"
		}
		var duration, conc string
		switch t.Method {
		case MethodHT:
			duration = fmt.Sprintf("%g min at %g °C core", t.CoreMinutes, t.CoreTempC)
		default:
			duration = fmt.Sprintf("%g h at %g °C", t.ExposureHours, t.TempC)
			if t.DoseGPerM3 > 0 {
				conc = fmt.Sprintf("%g g/m³", t.DoseGPerM3)
			}
		}
		info := strings.Join(nonEmpty("Certificate "+t.CertNo, t.Provider, accreditation(t.Accreditation), t.Covers), "; ")
		if sch := findSchedule(schedules, t.ScheduleID); sch != nil {
			info += "; schedule: " + sch.Name
		}
		app.Treatments = append(app.Treatments, []Field{
			{"Date", t.Date, true},
			{"Treatment", t.Method.Label(), true},
			{"Chemical (active ingredient)", chemical, false},
			{"Duration and temperature", duration, true},
			{"Concentration", conc, false},
			{"Additional information", info, false},
		})
	}
	if req.NeedsTreatment() && len(treatments) < len(req.Treatments) {
		app.Missing = append(app.Missing, fmt.Sprintf("Treatment certificate (%d needed, %d logged)", len(req.Treatments), len(treatments)))
	}
	app.Ready = len(app.Missing) == 0
	return app
}

func accreditation(a string) string {
	if strings.TrimSpace(a) == "" {
		return ""
	}
	return "accreditation " + strings.TrimSpace(a)
}

func nonEmpty(values ...string) []string {
	out := []string{}
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

// Text renders the application as a plain-text sheet for printing or pasting.
func (a Application) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "PLANT QUARANTINE / PHYTOSANITARY CERTIFICATE APPLICATION — DRAFT\n")
	fmt.Fprintf(&b, "Prepared with the Phytosanitary & Fumigation Organizer (Open MSME). Not an official form.\n\n")
	for _, f := range a.Fields {
		fmt.Fprintf(&b, "%s:\n  %s\n", f.Label, indent(orDash(f.Value)))
	}
	fmt.Fprintf(&b, "\nDISINFESTATION AND/OR DISINFECTION TREATMENT\n")
	if len(a.Treatments) == 0 {
		fmt.Fprintf(&b, "  none logged\n")
	}
	for i, t := range a.Treatments {
		fmt.Fprintf(&b, "  Treatment %d\n", i+1)
		for _, f := range t {
			fmt.Fprintf(&b, "    %s: %s\n", f.Label, orDash(f.Value))
		}
	}
	if len(a.Missing) > 0 {
		fmt.Fprintf(&b, "\nSTILL MISSING\n")
		for _, m := range a.Missing {
			fmt.Fprintf(&b, "  - %s\n", m)
		}
	}
	return b.String()
}

func orDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "—"
	}
	return v
}

func indent(v string) string { return strings.ReplaceAll(v, "\n", "\n  ") }
