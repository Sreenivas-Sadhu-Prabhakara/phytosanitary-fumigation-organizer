package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/phytosanitary-fumigation-organizer/internal/phyto"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "book.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}}
	return NewServer(store, ui), path
}

func do(t *testing.T, srv *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(method, target, reader))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestServesTheInterfaceWithSafeHeaders(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := do(t, srv, http.MethodGet, "/", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("GET / = %d %v", rec.Code, rec.Header())
	}
}

func TestEndToEndShipmentFlow(t *testing.T) {
	srv, path := newTestServer(t)

	if rec := do(t, srv, http.MethodPut, "/api/settings", map[string]any{
		"profile": phyto.Profile{Name: "Agro Exports", Address: "Pune"}}); rec.Code != http.StatusOK {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body)
	}
	rec := do(t, srv, http.MethodPut, "/api/rule", phyto.Rule{Country: "Japan", Commodity: "Mango", Phyto: phyto.Yes,
		Treatment: phyto.MethodVHT, CheckedOn: "2026-03-01", Source: "destination NPPO page"})
	if rec.Code != http.StatusOK {
		t.Fatalf("rule: %d %s", rec.Code, rec.Body)
	}

	rec = do(t, srv, http.MethodPut, "/api/shipment", phyto.Shipment{Ref: "INV/42", Destination: "Japan", Commodity: "Mango",
		Category: 3, Wood: phyto.WoodSolid, Cutoff: "2026-04-18", ETD: "2026-04-20"})
	if rec.Code != http.StatusOK {
		t.Fatalf("shipment: %d %s", rec.Code, rec.Body)
	}
	sh := decode[phyto.Shipment](t, rec)

	rec = do(t, srv, http.MethodPut, "/api/treatment", phyto.Treatment{ShipmentID: sh.ID, CertNo: "HT-9", Method: phyto.MethodHT,
		ScheduleID: "ispm15-ht", Date: "2026-04-10", CoreTempC: 56, CoreMinutes: 30})
	if rec.Code != http.StatusOK {
		t.Fatalf("treatment: %d %s", rec.Code, rec.Body)
	}

	rec = do(t, srv, http.MethodGet, fmt.Sprintf("/api/shipment?id=%d&asOf=2026-04-01", sh.ID), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", rec.Code, rec.Body)
	}
	v := decode[phyto.ShipmentView](t, rec)
	if v.Requirement.Phyto != phyto.PhytoRequired || len(v.Requirement.Treatments) != 2 || len(v.Treatments) != 1 {
		t.Fatalf("detail = %+v", v.Requirement)
	}
	if v.Treatments[0].Check.Overall != "pass" || v.Plan.Anchor != "2026-04-18" {
		t.Fatalf("check %s anchor %s", v.Treatments[0].Check.Overall, v.Plan.Anchor)
	}

	rec = do(t, srv, http.MethodGet, "/api/board?asOf=2026-04-01", nil)
	board := decode[boardResponse](t, rec)
	if len(board.Rows) != 1 || board.Rows[0].Logged != 1 {
		t.Fatalf("board %+v", board)
	}

	rec = do(t, srv, http.MethodGet, fmt.Sprintf("/api/application.txt?id=%d", sh.ID), nil)
	if !strings.Contains(rec.Body.String(), "Agro Exports") ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "phyto-application-INV-42.txt") {
		t.Fatalf("application: %s %v", rec.Body, rec.Header())
	}

	// Everything survives a restart.
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Read(func(b *phyto.Book) {
		if len(b.Shipments) != 1 || len(b.Rules) != 1 || len(b.Treatments) != 1 || b.Profile.Name != "Agro Exports" {
			t.Fatalf("reloaded %+v", b)
		}
	})
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("data file mode %v", info.Mode().Perm())
	}

	if rec := do(t, srv, http.MethodDelete, fmt.Sprintf("/api/shipment?id=%d", sh.ID), nil); rec.Code != http.StatusOK {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := do(t, srv, http.MethodDelete, fmt.Sprintf("/api/shipment?id=%d", sh.ID), nil); rec.Code != http.StatusNotFound {
		t.Fatalf("second delete: %d", rec.Code)
	}
	log := decode[[]phyto.TreatmentView](t, do(t, srv, http.MethodGet, "/api/treatments", nil))
	if len(log) != 1 || log[0].Treatment.ShipmentID != 0 {
		t.Fatalf("certificate should survive unlinked: %+v", log)
	}
}

func TestARejectedWriteChangesNothing(t *testing.T) {
	srv, path := newTestServer(t)
	rec := do(t, srv, http.MethodPut, "/api/shipment", phyto.Shipment{Ref: "x"})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "destination") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("a refused write created the data file")
	}
	rec = do(t, srv, http.MethodPut, "/api/settings", map[string]any{"settings": phyto.Settings{InspectionLeadDays: -2}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad settings: %d", rec.Code)
	}
	state := decode[stateResponse](t, do(t, srv, http.MethodGet, "/api/state", nil))
	if state.Settings != phyto.DefaultSettings() || len(state.Schedules) != 4 {
		t.Fatalf("state changed: %+v", state)
	}
}

func TestBadInputs(t *testing.T) {
	srv, _ := newTestServer(t)
	cases := []struct {
		method, target string
		body           any
		want           int
	}{
		{http.MethodGet, "/api/board?asOf=tomorrow", nil, http.StatusBadRequest},
		{http.MethodGet, "/api/shipment?id=abc", nil, http.StatusBadRequest},
		{http.MethodGet, "/api/shipment?id=5", nil, http.StatusNotFound},
		{http.MethodPut, "/api/rule", map[string]any{"country": "Japan", "colour": "red"}, http.StatusBadRequest},
		{http.MethodDelete, "/api/schedule?id=nope", nil, http.StatusBadRequest},
		{http.MethodDelete, "/api/rule?id=0", nil, http.StatusBadRequest},
	}
	for _, tc := range cases {
		if rec := do(t, srv, tc.method, tc.target, tc.body); rec.Code != tc.want {
			t.Errorf("%s %s = %d, want %d (%s)", tc.method, tc.target, rec.Code, tc.want, rec.Body)
		}
	}
}

func TestSchedulesAndBackup(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := do(t, srv, http.MethodPut, "/api/schedule", phyto.Schedule{ID: "grain-mb", Name: "Grain MB", Method: phyto.MethodMB,
		DoseGPerM3: 32, ExposureHours: 24, CheckCurrent: true})
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(t, srv, http.MethodDelete, "/api/schedule?id=grain-mb", nil); rec.Code != http.StatusOK {
		t.Fatalf("delete schedule %d", rec.Code)
	}
	rec = do(t, srv, http.MethodGet, "/api/backup.json", nil)
	book := decode[phyto.Book](t, rec)
	if len(book.Schedules) != 4 || !strings.Contains(rec.Header().Get("Content-Disposition"), "backup") {
		t.Fatalf("backup %+v", book)
	}
}
