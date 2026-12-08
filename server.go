package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/phytosanitary-fumigation-organizer/internal/phyto"
)

// maxBodyBytes caps every request body; the interface never sends much.
const maxBodyBytes = 1 << 20

// Server wires the embedded interface and the JSON API over one Store. All
// same-origin on loopback; no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/board", s.handleBoard)
	s.mux.HandleFunc("GET /api/shipment", s.handleShipment)
	s.mux.HandleFunc("GET /api/application.txt", s.handleApplicationText)
	s.mux.HandleFunc("GET /api/treatments", s.handleTreatments)
	s.mux.HandleFunc("GET /api/backup.json", s.handleBackup)

	s.mux.HandleFunc("PUT /api/shipment", s.handlePutShipment)
	s.mux.HandleFunc("DELETE /api/shipment", s.handleDelete(func(b *phyto.Book, id int) bool { return b.DeleteShipment(id) }))
	s.mux.HandleFunc("PUT /api/rule", s.handlePutRule)
	s.mux.HandleFunc("DELETE /api/rule", s.handleDelete(func(b *phyto.Book, id int) bool { return b.DeleteRule(id) }))
	s.mux.HandleFunc("PUT /api/treatment", s.handlePutTreatment)
	s.mux.HandleFunc("DELETE /api/treatment", s.handleDelete(func(b *phyto.Book, id int) bool { return b.DeleteTreatment(id) }))
	s.mux.HandleFunc("PUT /api/schedule", s.handlePutSchedule)
	s.mux.HandleFunc("DELETE /api/schedule", s.handleDeleteSchedule)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type methodInfo struct {
	Code  phyto.Method `json:"code"`
	Label string       `json:"label"`
}

type stateResponse struct {
	Today      string           `json:"today"`
	DataFile   string           `json:"dataFile"`
	Profile    phyto.Profile    `json:"profile"`
	Settings   phyto.Settings   `json:"settings"`
	Defaults   phyto.Settings   `json:"defaults"`
	Rules      []phyto.Rule     `json:"rules"`
	Schedules  []phyto.Schedule `json:"schedules"`
	Shipments  []shipmentRef    `json:"shipments"`
	Methods    []methodInfo     `json:"methods"`
	StaleAfter int              `json:"staleAfterDays"`
}

type shipmentRef struct {
	ID  int    `json:"id"`
	Ref string `json:"ref"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:      phyto.FormatDate(phyto.Today()),
		DataFile:   s.store.Path(),
		Defaults:   phyto.DefaultSettings(),
		Shipments:  []shipmentRef{},
		StaleAfter: phyto.StaleRuleDays,
	}
	for _, m := range []phyto.Method{phyto.MethodMB, phyto.MethodHT, phyto.MethodPhosphine, phyto.MethodVHT,
		phyto.MethodCold, phyto.MethodIrradiation, phyto.MethodOther} {
		out.Methods = append(out.Methods, methodInfo{m, m.Label()})
	}
	s.store.Read(func(b *phyto.Book) {
		out.Profile, out.Settings = b.Profile, b.Settings
		out.Rules = append([]phyto.Rule{}, b.Rules...)
		out.Schedules = append([]phyto.Schedule{}, b.Schedules...)
		for _, sh := range b.Shipments {
			out.Shipments = append(out.Shipments, shipmentRef{sh.ID, sh.Ref})
		}
	})
	writeJSON(w, http.StatusOK, out)
}

type boardResponse struct {
	AsOf string           `json:"asOf"`
	Rows []phyto.BoardRow `json:"rows"`
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := boardResponse{AsOf: phyto.FormatDate(asOf)}
	s.store.Read(func(b *phyto.Book) { out.Rows = b.Board(asOf) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) detail(r *http.Request) (phyto.ShipmentView, int, error) {
	asOf, err := asOfParam(r)
	if err != nil {
		return phyto.ShipmentView{}, http.StatusBadRequest, err
	}
	id, err := idParam(r)
	if err != nil {
		return phyto.ShipmentView{}, http.StatusBadRequest, err
	}
	var v phyto.ShipmentView
	s.store.Read(func(b *phyto.Book) { v, err = b.Detail(id, asOf) })
	if err != nil {
		return v, http.StatusNotFound, err
	}
	return v, http.StatusOK, nil
}

func (s *Server) handleShipment(w http.ResponseWriter, r *http.Request) {
	v, status, err := s.detail(r)
	if err != nil {
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleApplicationText(w http.ResponseWriter, r *http.Request) {
	v, status, err := s.detail(r)
	if err != nil {
		writeError(w, status, err)
		return
	}
	name := strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			return c
		}
		return '-'
	}, v.Shipment.Ref)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="phyto-application-%s.txt"`, name))
	_, _ = io.WriteString(w, v.Application.Text())
}

func (s *Server) handleTreatments(w http.ResponseWriter, r *http.Request) {
	var out []phyto.TreatmentView
	s.store.Read(func(b *phyto.Book) { out = b.TreatmentLog() })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Disposition", `attachment; filename="phytosanitary-fumigation-organizer-backup.json"`)
	s.store.Read(func(b *phyto.Book) { writeJSON(w, http.StatusOK, b) })
}

// ---------- writes ----------

func (s *Server) handlePutShipment(w http.ResponseWriter, r *http.Request) {
	var in phyto.Shipment
	put(w, r, s.store, &in, func(b *phyto.Book) (any, error) { return b.PutShipment(in) })
}

func (s *Server) handlePutRule(w http.ResponseWriter, r *http.Request) {
	var in phyto.Rule
	put(w, r, s.store, &in, func(b *phyto.Book) (any, error) { return b.PutRule(in) })
}

func (s *Server) handlePutTreatment(w http.ResponseWriter, r *http.Request) {
	var in phyto.Treatment
	put(w, r, s.store, &in, func(b *phyto.Book) (any, error) { return b.PutTreatment(in) })
}

func (s *Server) handlePutSchedule(w http.ResponseWriter, r *http.Request) {
	var in phyto.Schedule
	put(w, r, s.store, &in, func(b *phyto.Book) (any, error) { return b.PutSchedule(in) })
}

type settingsRequest struct {
	Profile  *phyto.Profile  `json:"profile"`
	Settings *phyto.Settings `json:"settings"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	put(w, r, s.store, &in, func(b *phyto.Book) (any, error) {
		if in.Settings != nil {
			if err := in.Settings.Validate(); err != nil {
				return nil, err
			}
			b.Settings = *in.Settings
		}
		if in.Profile != nil {
			b.Profile = *in.Profile
		}
		return map[string]any{"profile": b.Profile, "settings": b.Settings}, nil
	})
}

// put decodes the body into in, then runs fn under the write lock and returns
// whatever it saved.
func put(w http.ResponseWriter, r *http.Request, store *Store, in any, fn func(b *phyto.Book) (any, error)) {
	if err := decodeBody(r, in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved any
	if err := store.Write(func(b *phyto.Book) error {
		var err error
		saved, err = fn(b)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDelete(remove func(b *phyto.Book, id int) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := idParam(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := s.store.Write(func(b *phyto.Book) error {
			if !remove(b, id) {
				return fmt.Errorf("there is no record #%d", id)
			}
			return nil
		}); err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"removed": id})
	}
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(b *phyto.Book) error { return b.DeleteSchedule(id) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

// ---------- plumbing ----------

func asOfParam(r *http.Request) (time.Time, error) {
	t, err := phyto.ParseDate(r.URL.Query().Get("asOf"))
	if err != nil {
		return time.Time{}, err
	}
	if t.IsZero() {
		return phyto.Today(), nil
	}
	return t, nil
}

func idParam(r *http.Request) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("id"))
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%q is not a record number", raw)
	}
	return id, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
