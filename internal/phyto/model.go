package phyto

import (
	"errors"
	"fmt"
	"strings"
)

// Method is how a consignment or its packaging is treated.
type Method string

const (
	MethodNone        Method = ""
	MethodMB          Method = "MB"    // methyl bromide fumigation
	MethodHT          Method = "HT"    // heat treatment (ISPM 15 wood packaging)
	MethodPhosphine   Method = "PH3"   // aluminium / magnesium phosphide fumigation
	MethodVHT         Method = "VHT"   // vapour heat treatment (fresh fruit)
	MethodCold        Method = "COLD"  // cold treatment in transit or before shipment
	MethodIrradiation Method = "IRRAD" // irradiation
	MethodOther       Method = "OTHER"
)

var methodLabels = map[Method]string{
	MethodMB:          "Methyl bromide fumigation",
	MethodHT:          "Heat treatment",
	MethodPhosphine:   "Phosphine fumigation",
	MethodVHT:         "Vapour heat treatment",
	MethodCold:        "Cold treatment",
	MethodIrradiation: "Irradiation",
	MethodOther:       "Other treatment",
}

// Label is the plain-English name of a method.
func (m Method) Label() string {
	if l, ok := methodLabels[m]; ok {
		return l
	}
	return "No treatment"
}

// ParseMethod accepts a known code or the empty string.
func ParseMethod(raw string) (Method, error) {
	m := Method(strings.ToUpper(strings.TrimSpace(raw)))
	if m == MethodNone {
		return m, nil
	}
	if _, ok := methodLabels[m]; !ok {
		return "", fmt.Errorf("%q is not a treatment method this tool knows: use MB, HT, PH3, VHT, COLD, IRRAD or OTHER", raw)
	}
	return m, nil
}

// Wood describes the packaging a shipment travels in, which decides whether
// ISPM 15 applies regardless of what is inside.
type Wood string

const (
	WoodNone      Wood = "none"      // cartons, plastic crates, bulk
	WoodSolid     Wood = "solid"     // pallets, crates, dunnage of raw sawn wood
	WoodProcessed Wood = "processed" // plywood, particle board, OSB, veneer — outside ISPM 15
)

// Tri is a yes / no / not-recorded answer. Not recorded is a real state: a
// requirement nobody has looked up must not read as "not required".
type Tri string

const (
	Unknown Tri = ""
	Yes     Tri = "yes"
	No      Tri = "no"
)

func parseTri(raw Tri) (Tri, error) {
	switch Tri(strings.ToLower(strings.TrimSpace(string(raw)))) {
	case Unknown:
		return Unknown, nil
	case Yes:
		return Yes, nil
	case No:
		return No, nil
	}
	return "", fmt.Errorf("%q is not yes, no or blank", raw)
}

// Profile is the exporter's own details, printed on every application.
type Profile struct {
	Name         string `json:"name"`
	Address      string `json:"address"`
	Registration string `json:"registration"` // IEC, BPI exporter registration or similar, as the owner writes it
	Contact      string `json:"contact"`
}

// Settings are the planning conventions. None of them is a rule of any
// authority; each is the owner's own lead time and every one is editable.
type Settings struct {
	FumigatorLeadDays   int `json:"fumigatorLeadDays"`   // book the fumigator this many days before treatment starts
	TreatmentDays       int `json:"treatmentDays"`       // exposure plus aeration, start to certificate
	InspectionLeadDays  int `json:"inspectionLeadDays"`  // book the plant-quarantine inspection this many days ahead
	InspectionToCertDay int `json:"inspectionToCertDay"` // days from inspection to phyto certificate in hand
	CutoffBufferDays    int `json:"cutoffBufferDays"`    // used when no cargo cut-off is recorded: ETD minus this
	RemindDays          int `json:"remindDays"`          // a milestone this close is "due soon"
	TreatmentMaxAgeDays int `json:"treatmentMaxAgeDays"` // 0 = no limit; some destinations limit treatment-to-shipment gap
}

// DefaultSettings are this tool's starting conventions.
func DefaultSettings() Settings {
	return Settings{
		FumigatorLeadDays:   2,
		TreatmentDays:       2,
		InspectionLeadDays:  3,
		InspectionToCertDay: 2,
		CutoffBufferDays:    2,
		RemindDays:          3,
		TreatmentMaxAgeDays: 0,
	}
}

// Validate refuses a negative or absurd lead time.
func (s Settings) Validate() error {
	fields := map[string]int{
		"fumigator lead": s.FumigatorLeadDays, "treatment days": s.TreatmentDays,
		"inspection lead": s.InspectionLeadDays, "inspection to certificate": s.InspectionToCertDay,
		"cut-off buffer": s.CutoffBufferDays, "reminder window": s.RemindDays,
		"maximum treatment age": s.TreatmentMaxAgeDays,
	}
	for name, v := range fields {
		if v < 0 || v > 365 {
			return fmt.Errorf("%s must be between 0 and 365 days, not %d", name, v)
		}
	}
	return nil
}

// Rule is one destination requirement the exporter has looked up and
// recorded. Country and Commodity may be "*" to match anything; the most
// specific matching rule wins field by field.
type Rule struct {
	ID                    int    `json:"id"`
	Country               string `json:"country"`
	Commodity             string `json:"commodity"`
	Phyto                 Tri    `json:"phyto"`
	ImportPermit          Tri    `json:"importPermit"`
	Treatment             Method `json:"treatment"`
	ScheduleID            string `json:"scheduleId"`
	AdditionalDeclaration string `json:"additionalDeclaration"`
	Source                string `json:"source"`
	CheckedOn             string `json:"checkedOn"`
	Notes                 string `json:"notes"`
}

func (r *Rule) normalise() error {
	r.Country = strings.TrimSpace(r.Country)
	r.Commodity = strings.TrimSpace(r.Commodity)
	if r.Country == "" {
		r.Country = "*"
	}
	if r.Commodity == "" {
		r.Commodity = "*"
	}
	if r.Country == "*" && r.Commodity == "*" {
		return errors.New("a rule must name a destination country, a commodity, or both")
	}
	var err error
	if r.Phyto, err = parseTri(r.Phyto); err != nil {
		return fmt.Errorf("phyto: %w", err)
	}
	if r.ImportPermit, err = parseTri(r.ImportPermit); err != nil {
		return fmt.Errorf("import permit: %w", err)
	}
	if r.Treatment, err = ParseMethod(string(r.Treatment)); err != nil {
		return err
	}
	if _, err := ParseDate(r.CheckedOn); err != nil {
		return fmt.Errorf("checked on: %w", err)
	}
	r.ScheduleID = strings.TrimSpace(r.ScheduleID)
	return nil
}

// Shipment is one consignment on its way to a vessel or flight.
type Shipment struct {
	ID            int    `json:"id"`
	Ref           string `json:"ref"`
	Destination   string `json:"destination"`
	Commodity     string `json:"commodity"`
	BotanicalName string `json:"botanicalName"`
	Category      int    `json:"category"` // ISPM 32 commodity category 1–4, 0 = not set
	Quantity      string `json:"quantity"`
	Packages      string `json:"packages"`
	Marks         string `json:"marks"`
	Origin        string `json:"origin"`
	Consignee     string `json:"consignee"`
	Conveyance    string `json:"conveyance"`
	PortOfExit    string `json:"portOfExit"`
	PortOfEntry   string `json:"portOfEntry"`
	Wood          Wood   `json:"wood"`
	ETD           string `json:"etd"`
	Cutoff        string `json:"cutoff"`
	FumigatorOn   string `json:"fumigatorOn"`  // date the fumigator was booked
	InspectionOn  string `json:"inspectionOn"` // date the inspection was booked for
	PhytoNo       string `json:"phytoNo"`
	PhytoIssuedOn string `json:"phytoIssuedOn"`
	Notes         string `json:"notes"`
}

func (s *Shipment) normalise() error {
	s.Ref = strings.TrimSpace(s.Ref)
	s.Destination = strings.TrimSpace(s.Destination)
	s.Commodity = strings.TrimSpace(s.Commodity)
	if s.Ref == "" {
		return errors.New("a shipment needs a reference — an invoice, booking or lot number")
	}
	if s.Destination == "" {
		return errors.New("a shipment needs a destination country")
	}
	if s.Commodity == "" {
		return errors.New("a shipment needs a commodity")
	}
	if s.Category < 0 || s.Category > 4 {
		return fmt.Errorf("commodity category must be 1 to 4 (ISPM 32), or blank — not %d", s.Category)
	}
	switch s.Wood {
	case "":
		s.Wood = WoodNone
	case WoodNone, WoodSolid, WoodProcessed:
	default:
		return fmt.Errorf("wood packaging %q is not none, solid or processed", s.Wood)
	}
	for name, d := range map[string]string{"ETD": s.ETD, "cargo cut-off": s.Cutoff,
		"fumigator booked on": s.FumigatorOn, "inspection": s.InspectionOn, "phyto issued": s.PhytoIssuedOn} {
		if _, err := ParseDate(d); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if s.Cutoff != "" && s.ETD != "" && mustDate(s.Cutoff).After(mustDate(s.ETD)) {
		return fmt.Errorf("the cargo cut-off %s is after the sailing on %s", s.Cutoff, s.ETD)
	}
	return nil
}

// Reading is one gas concentration reading during a fumigation.
type Reading struct {
	Hour  float64 `json:"hour"`
	GPerM float64 `json:"gPerM3"`
}

// Treatment is one fumigation or treatment certificate, as issued by the
// treatment provider.
type Treatment struct {
	ID            int       `json:"id"`
	ShipmentID    int       `json:"shipmentId"` // 0 = not yet linked
	CertNo        string    `json:"certNo"`
	Provider      string    `json:"provider"`
	Accreditation string    `json:"accreditation"` // e.g. the provider's NPPO / AFAS accreditation number
	Method        Method    `json:"method"`
	Chemical      string    `json:"chemical"`
	ScheduleID    string    `json:"scheduleId"`
	Date          string    `json:"date"`
	DoseGPerM3    float64   `json:"doseGPerM3"`
	ExposureHours float64   `json:"exposureHours"`
	TempC         float64   `json:"tempC"`
	CoreTempC     float64   `json:"coreTempC"`
	CoreMinutes   float64   `json:"coreMinutes"`
	Readings      []Reading `json:"readings"`
	Covers        string    `json:"covers"` // commodity, packaging, or both
	Notes         string    `json:"notes"`
}

func (t *Treatment) normalise() error {
	t.CertNo = strings.TrimSpace(t.CertNo)
	if t.CertNo == "" {
		return errors.New("a treatment record needs the certificate number")
	}
	var err error
	if t.Method, err = ParseMethod(string(t.Method)); err != nil {
		return err
	}
	if t.Method == MethodNone {
		return errors.New("a treatment record needs a method")
	}
	if t.Date == "" {
		return errors.New("a treatment record needs the treatment date")
	}
	if _, err := ParseDate(t.Date); err != nil {
		return err
	}
	for name, v := range map[string]float64{"dose": t.DoseGPerM3, "exposure": t.ExposureHours,
		"core minutes": t.CoreMinutes} {
		if v < 0 {
			return fmt.Errorf("%s cannot be negative", name)
		}
	}
	for i, r := range t.Readings {
		if r.Hour < 0 || r.GPerM < 0 {
			return fmt.Errorf("reading %d cannot be negative", i+1)
		}
		if i > 0 && r.Hour <= t.Readings[i-1].Hour {
			return fmt.Errorf("readings must be in increasing hour order (reading %d at %g h)", i+1, r.Hour)
		}
	}
	t.ScheduleID = strings.TrimSpace(t.ScheduleID)
	return nil
}
