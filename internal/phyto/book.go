package phyto

import (
	"fmt"
	"sort"
	"time"
)

// Book is everything the tool keeps: the exporter's details, the planning
// settings, the destination rules, the treatment schedules, the shipments and
// the treatment certificates. It is what the data file holds.
type Book struct {
	Profile    Profile     `json:"profile"`
	Settings   Settings    `json:"settings"`
	Rules      []Rule      `json:"rules"`
	Schedules  []Schedule  `json:"schedules"`
	Shipments  []Shipment  `json:"shipments"`
	Treatments []Treatment `json:"treatments"`
	NextID     int         `json:"nextId"`
}

// New is an empty book with the default settings and the ISPM 15 schedules.
func New() *Book {
	return &Book{Settings: DefaultSettings(), Schedules: DefaultSchedules(), NextID: 1}
}

// Normalise repairs a book loaded from disk: nil slices and an ID counter
// that must stay ahead of every ID in use.
func (b *Book) Normalise() {
	if b.Rules == nil {
		b.Rules = []Rule{}
	}
	if b.Schedules == nil {
		b.Schedules = []Schedule{}
	}
	if b.Shipments == nil {
		b.Shipments = []Shipment{}
	}
	if b.Treatments == nil {
		b.Treatments = []Treatment{}
	}
	for i := range b.Treatments {
		if b.Treatments[i].Readings == nil {
			b.Treatments[i].Readings = []Reading{}
		}
	}
	max := 0
	for _, r := range b.Rules {
		max = maxInt(max, r.ID)
	}
	for _, s := range b.Shipments {
		max = maxInt(max, s.ID)
	}
	for _, t := range b.Treatments {
		max = maxInt(max, t.ID)
	}
	if b.NextID <= max {
		b.NextID = max + 1
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (b *Book) take() int {
	b.Normalise()
	id := b.NextID
	b.NextID++
	return id
}

// PutShipment adds a shipment (ID 0) or replaces the one with its ID.
func (b *Book) PutShipment(s Shipment) (Shipment, error) {
	if err := s.normalise(); err != nil {
		return Shipment{}, err
	}
	if s.ID == 0 {
		s.ID = b.take()
		b.Shipments = append(b.Shipments, s)
		return s, nil
	}
	for i := range b.Shipments {
		if b.Shipments[i].ID == s.ID {
			b.Shipments[i] = s
			return s, nil
		}
	}
	return Shipment{}, fmt.Errorf("there is no shipment #%d", s.ID)
}

// DeleteShipment removes a shipment. Its treatment certificates stay in the
// log, unlinked: a certificate is a record of something that was done and is
// not thrown away with the booking.
func (b *Book) DeleteShipment(id int) bool {
	for i := range b.Shipments {
		if b.Shipments[i].ID == id {
			b.Shipments = append(b.Shipments[:i], b.Shipments[i+1:]...)
			for j := range b.Treatments {
				if b.Treatments[j].ShipmentID == id {
					b.Treatments[j].ShipmentID = 0
				}
			}
			return true
		}
	}
	return false
}

// Shipment finds one shipment.
func (b *Book) Shipment(id int) (Shipment, bool) {
	for _, s := range b.Shipments {
		if s.ID == id {
			return s, true
		}
	}
	return Shipment{}, false
}

// PutRule adds or replaces a destination rule.
func (b *Book) PutRule(r Rule) (Rule, error) {
	if err := r.normalise(); err != nil {
		return Rule{}, err
	}
	if r.ID == 0 {
		r.ID = b.take()
		b.Rules = append(b.Rules, r)
		return r, nil
	}
	for i := range b.Rules {
		if b.Rules[i].ID == r.ID {
			b.Rules[i] = r
			return r, nil
		}
	}
	return Rule{}, fmt.Errorf("there is no rule #%d", r.ID)
}

// DeleteRule removes a rule.
func (b *Book) DeleteRule(id int) bool {
	for i := range b.Rules {
		if b.Rules[i].ID == id {
			b.Rules = append(b.Rules[:i], b.Rules[i+1:]...)
			return true
		}
	}
	return false
}

// PutSchedule adds a schedule or replaces the one with the same ID.
func (b *Book) PutSchedule(s Schedule) (Schedule, error) {
	if err := s.normalise(); err != nil {
		return Schedule{}, err
	}
	for i := range b.Schedules {
		if b.Schedules[i].ID == s.ID {
			b.Schedules[i] = s
			return s, nil
		}
	}
	b.Schedules = append(b.Schedules, s)
	return s, nil
}

// DeleteSchedule removes a schedule that nothing refers to.
func (b *Book) DeleteSchedule(id string) error {
	for _, r := range b.Rules {
		if r.ScheduleID == id {
			return fmt.Errorf("rule #%d uses schedule %q; change it first", r.ID, id)
		}
	}
	for _, t := range b.Treatments {
		if t.ScheduleID == id {
			return fmt.Errorf("certificate %s is checked against schedule %q; change it first", t.CertNo, id)
		}
	}
	for i := range b.Schedules {
		if b.Schedules[i].ID == id {
			b.Schedules = append(b.Schedules[:i], b.Schedules[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("there is no schedule %q", id)
}

// PutTreatment adds or replaces a treatment certificate.
func (b *Book) PutTreatment(t Treatment) (Treatment, error) {
	if err := t.normalise(); err != nil {
		return Treatment{}, err
	}
	if t.ShipmentID != 0 {
		if _, ok := b.Shipment(t.ShipmentID); !ok {
			return Treatment{}, fmt.Errorf("there is no shipment #%d to link this certificate to", t.ShipmentID)
		}
	}
	if t.ScheduleID != "" && findSchedule(b.Schedules, t.ScheduleID) == nil {
		return Treatment{}, fmt.Errorf("there is no schedule %q", t.ScheduleID)
	}
	if t.Readings == nil {
		t.Readings = []Reading{}
	}
	for _, other := range b.Treatments {
		if other.ID != t.ID && other.CertNo == t.CertNo && other.Provider == t.Provider {
			return Treatment{}, fmt.Errorf("certificate %s from this provider is already logged", t.CertNo)
		}
	}
	if t.ID == 0 {
		t.ID = b.take()
		b.Treatments = append(b.Treatments, t)
		return t, nil
	}
	for i := range b.Treatments {
		if b.Treatments[i].ID == t.ID {
			b.Treatments[i] = t
			return t, nil
		}
	}
	return Treatment{}, fmt.Errorf("there is no treatment record #%d", t.ID)
}

// DeleteTreatment removes a certificate record.
func (b *Book) DeleteTreatment(id int) bool {
	for i := range b.Treatments {
		if b.Treatments[i].ID == id {
			b.Treatments = append(b.Treatments[:i], b.Treatments[i+1:]...)
			return true
		}
	}
	return false
}

// TreatmentsFor lists the certificates linked to a shipment.
func (b *Book) TreatmentsFor(shipmentID int) []Treatment {
	out := []Treatment{}
	for _, t := range b.Treatments {
		if t.ShipmentID == shipmentID {
			out = append(out, t)
		}
	}
	return out
}

// TreatmentView is one certificate with its check.
type TreatmentView struct {
	Treatment   Treatment `json:"treatment"`
	ShipmentRef string    `json:"shipmentRef"`
	Check       Check     `json:"check"`
}

func (b *Book) view(t Treatment) TreatmentView {
	v := TreatmentView{Treatment: t}
	etd := ""
	if s, ok := b.Shipment(t.ShipmentID); ok {
		v.ShipmentRef, etd = s.Ref, s.ETD
	}
	v.Check = CheckTreatment(t, findSchedule(b.Schedules, t.ScheduleID), etd, b.Settings.TreatmentMaxAgeDays)
	return v
}

// TreatmentLog is every certificate, newest treatment first, with its check.
func (b *Book) TreatmentLog() []TreatmentView {
	out := make([]TreatmentView, 0, len(b.Treatments))
	for _, t := range b.Treatments {
		out = append(out, b.view(t))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Treatment.Date > out[j].Treatment.Date })
	return out
}

// ShipmentView is everything about one shipment.
type ShipmentView struct {
	Shipment    Shipment        `json:"shipment"`
	Requirement Requirement     `json:"requirement"`
	Plan        Plan            `json:"plan"`
	Application Application     `json:"application"`
	Treatments  []TreatmentView `json:"treatments"`
}

// Detail works out the requirement, the plan, the application and the
// certificate checks for one shipment.
func (b *Book) Detail(id int, asOf time.Time) (ShipmentView, error) {
	s, ok := b.Shipment(id)
	if !ok {
		return ShipmentView{}, fmt.Errorf("there is no shipment #%d", id)
	}
	linked := b.TreatmentsFor(id)
	req := RequirementFor(s, b.Rules, b.Schedules, asOf)
	v := ShipmentView{
		Shipment:    s,
		Requirement: req,
		Plan:        PlanFor(s, req, b.Settings, len(linked), asOf),
		Application: BuildApplication(s, b.Profile, req, linked, b.Schedules),
		Treatments:  []TreatmentView{},
	}
	for _, t := range linked {
		tv := b.view(t)
		if tv.Check.Overall == "fail" {
			v.Requirement.Notes = append(v.Requirement.Notes, fmt.Sprintf("Certificate %s fails its check — see the treatment log.", t.CertNo))
		}
		v.Treatments = append(v.Treatments, tv)
	}
	return v, nil
}

// BoardRow is one line of the shipments board.
type BoardRow struct {
	ID          int        `json:"id"`
	Ref         string     `json:"ref"`
	Destination string     `json:"destination"`
	Commodity   string     `json:"commodity"`
	ETD         string     `json:"etd"`
	Phyto       string     `json:"phyto"`
	Treatments  int        `json:"treatments"`
	Logged      int        `json:"logged"`
	Failing     int        `json:"failing"`
	Urgency     string     `json:"urgency"`
	Next        *Milestone `json:"next"`
	Note        string     `json:"note"`
}

// Board lists every shipment, most urgent first.
func (b *Book) Board(asOf time.Time) []BoardRow {
	rows := make([]BoardRow, 0, len(b.Shipments))
	for _, s := range b.Shipments {
		v, _ := b.Detail(s.ID, asOf)
		row := BoardRow{ID: s.ID, Ref: s.Ref, Destination: s.Destination, Commodity: s.Commodity, ETD: s.ETD,
			Phyto: v.Requirement.Phyto, Treatments: len(v.Requirement.Treatments), Logged: len(v.Treatments),
			Urgency: v.Plan.Urgency, Next: v.Plan.Next, Note: v.Plan.Note}
		for _, t := range v.Treatments {
			if t.Check.Overall == "fail" {
				row.Failing++
			}
		}
		if row.Failing > 0 && row.Urgency != StatusOverdue {
			row.Urgency = StatusDue
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if statusRank[rows[i].Urgency] != statusRank[rows[j].Urgency] {
			return statusRank[rows[i].Urgency] < statusRank[rows[j].Urgency]
		}
		return nextDue(rows[i]) < nextDue(rows[j])
	})
	return rows
}

func nextDue(r BoardRow) string {
	if r.Next == nil {
		return "9999-12-31"
	}
	return r.Next.Due
}
