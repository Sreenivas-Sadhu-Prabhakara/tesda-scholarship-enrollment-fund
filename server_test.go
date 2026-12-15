package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/tesda-scholarship-enrollment-fund/internal/scholarship"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(tempFile(t))
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>test</title>")}}
	return NewServer(store, ui)
}

func do(t *testing.T, s *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader("")
	}
	request := httptest.NewRequest(method, path, reader)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	s.ServeHTTP(recorder, request)
	return recorder
}

func post(t *testing.T, s *Server, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return do(t, s, "POST", "/api/entry", body)
}

func mustPost(t *testing.T, s *Server, body map[string]any) {
	t.Helper()
	recorder := post(t, s, body)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("POST /api/entry %v gave %d: %s", body["kind"], recorder.Code, recorder.Body.String())
	}
}

func errorOf(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("the response is not JSON: %s", recorder.Body.String())
	}
	text, _ := payload["error"].(string)
	return text
}

// seedProgramme sets a provider and one programme up through the API, the way
// the interface does.
func seedProgramme(t *testing.T, s *Server) {
	t.Helper()
	recorder := do(t, s, "PUT", "/api/provider", map[string]any{
		"name": "Example TVET Centre Inc.", "accreditationRef": "PROVIDER-REF-0001",
		"address": "Example City", "districtOffice": "Example Provincial Office",
		"contact": "provider@example.test", "focalPerson": "A. Registrar",
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("PUT /api/provider gave %d: %s", recorder.Code, recorder.Body.String())
	}
	mustPost(t, s, map[string]any{
		"kind": "programme", "programmeId": "TWSP-2026-01", "scheme": "TWSP",
		"qualification": "Shielded Metal Arc Welding NC II", "requiredTime": "10",
		"hoursBasis": "Training Regulation for the qualification", "hoursConfirmed": true,
		"fundingRef": "FUND-DOC-2026-01", "amount": "12,690.00", "eventDate": "2026-03-02",
	})
}

func TestStateCarriesTheReferenceMaterial(t *testing.T) {
	s := testServer(t)
	recorder := do(t, s, "GET", "/api/state", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/state gave %d", recorder.Code)
	}
	var out stateResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Reference.LayoutPrescribed {
		t.Fatal("the API tells the interface the layout is prescribed")
	}
	if !strings.Contains(out.Reference.LayoutNotice, "NOT TESDA'S PRESCRIBED FORMAT") {
		t.Fatalf("the layout notice reads %q", out.Reference.LayoutNotice)
	}
	for name, count := range map[string]int{
		"unsourced": len(out.Reference.Unsourced), "citations": len(out.Reference.Citations),
		"billing documents": len(out.Reference.BillingDocuments), "siblings": len(out.Reference.Siblings),
		"kinds": len(out.Reference.Kinds), "schemes": len(out.Reference.Schemes),
		"sections": len(out.Reference.Sections),
	} {
		if count == 0 {
			t.Errorf("the state carries no %s", name)
		}
	}
	if out.Params.BandsConfirmed {
		t.Error("the bands arrive confirmed")
	}
	if out.DataFile == "" {
		t.Error("the interface is not told which file it is working in")
	}
}

func TestAppendParsesWhatTheOperatorTyped(t *testing.T) {
	s := testServer(t)
	seedProgramme(t, s)
	mustPost(t, s, map[string]any{
		"kind": "enrolment", "programmeId": "TWSP-2026-01", "scholarId": "S1",
		"scholarName": "Juan Dela Cruz", "address": "Barangay Example",
		"identifierKind": "Learner reference", "identifier": "LRN-0001",
		"eventDate": "2026-03-02",
	})
	mustPost(t, s, map[string]any{
		"kind": "attendance", "scholarId": "S1", "trainingTime": "7h30",
		"attendanceRef": "SHEET-1", "eventDate": "2026-03-03",
	})

	var state stateResponse
	recorder := do(t, s, "GET", "/api/state", nil)
	if err := json.Unmarshal(recorder.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Scholars) != 1 || state.Scholars[0].Trained != 450 {
		t.Fatalf("\"7h30\" was read as %v", state.Scholars)
	}
	if len(state.Programmes) != 1 {
		t.Fatalf("%d programmes", len(state.Programmes))
	}
	if state.Programmes[0].RequiredHours != 600 {
		t.Fatalf("a required time of \"10\" was read as %s", state.Programmes[0].RequiredHours)
	}
	if state.Programmes[0].TrainingCost != 1_269_000 {
		t.Fatalf("\"12,690.00\" was read as %s", state.Programmes[0].TrainingCost)
	}
	if !state.Chain.Intact {
		t.Fatalf("the chain is broken after three entries: %s", state.Chain.Detail)
	}
}

func TestAppendRefusalsComeBackAsFourHundred(t *testing.T) {
	s := testServer(t)
	seedProgramme(t, s)

	cases := []struct {
		name    string
		body    map[string]any
		mustSay string
	}{
		{"unknown kind", map[string]any{"kind": "whatever", "eventDate": "2026-03-02"}, "not a kind"},
		{"bad date", map[string]any{"kind": "enrolment", "eventDate": "02/03/2026"}, "YYYY-MM-DD"},
		{"bad amount", map[string]any{
			"kind": "disbursement", "programmeId": "TWSP-2026-01", "disbursementRef": "C1",
			"amount": "1.234", "eventDate": "2026-03-10"}, "will not round"},
		{"bad training time", map[string]any{
			"kind": "attendance", "scholarId": "S1", "trainingTime": "half a day",
			"eventDate": "2026-03-03"}, "session length"},
		{"bad scheme", map[string]any{
			"kind": "programme", "programmeId": "P2", "scheme": "TWSPX",
			"qualification": "X", "eventDate": "2026-03-02"}, "not a scheme"},
	}
	for _, c := range cases {
		recorder := post(t, s, c.body)
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("%s gave %d, want 400: %s", c.name, recorder.Code, recorder.Body.String())
			continue
		}
		if !strings.Contains(errorOf(t, recorder), c.mustSay) {
			t.Errorf("%s: the error does not mention %q: %s", c.name, c.mustSay, recorder.Body.String())
		}
	}
}

func TestADuplicateReceiptIsRefusedOverTheAPI(t *testing.T) {
	s := testServer(t)
	seedProgramme(t, s)
	mustPost(t, s, map[string]any{
		"kind": "disbursement", "programmeId": "TWSP-2026-01", "disbursementRef": "CHQ-1",
		"amount": "10,000.00", "payee": "Example TVET Centre Inc.", "eventDate": "2026-03-10",
	})
	mustPost(t, s, map[string]any{
		"kind": "liquidation", "disbursementRef": "CHQ-1", "receiptRef": "OR-0001",
		"amount": "2,500.00", "eventDate": "2026-03-12",
	})
	recorder := post(t, s, map[string]any{
		"kind": "liquidation", "disbursementRef": "CHQ-1", "receiptRef": "OR-0001",
		"amount": "2,500.00", "eventDate": "2026-03-13",
	})
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("a repeated receipt gave %d", recorder.Code)
	}
	if !strings.Contains(errorOf(t, recorder), "only be claimed once") {
		t.Fatalf("the refusal reads %s", recorder.Body.String())
	}
}

// There is no edit and no delete. Not a soft one, not a hidden one.
func TestThereIsNoWayToEditOrDeleteAnEntry(t *testing.T) {
	s := testServer(t)
	seedProgramme(t, s)
	for _, method := range []string{"PUT", "DELETE", "PATCH"} {
		recorder := do(t, s, method, "/api/entry", map[string]any{"kind": "programme"})
		if recorder.Code != http.StatusMethodNotAllowed && recorder.Code != http.StatusNotFound {
			t.Errorf("%s /api/entry gave %d; there must be no way to change an entry", method, recorder.Code)
		}
	}
	for _, path := range []string{"/api/entry/1", "/api/ledger/1", "/api/delete"} {
		recorder := do(t, s, "DELETE", path, nil)
		if recorder.Code != http.StatusNotFound && recorder.Code != http.StatusMethodNotAllowed {
			t.Errorf("DELETE %s gave %d", path, recorder.Code)
		}
	}
}

func TestUnknownFieldsAreRefused(t *testing.T) {
	s := testServer(t)
	recorder := post(t, s, map[string]any{"kind": "programme", "recordedAt": "1999-01-01T00:00:00Z"})
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("a body with recordedAt in it gave %d; the recording time is the tool's, not the caller's", recorder.Code)
	}
}

// The whole flow: an incomplete packet is refused as a document and named as
// incomplete, and only becomes a document once nothing is missing.
func TestPacketFlow(t *testing.T) {
	s := testServer(t)
	seedProgramme(t, s)
	mustPost(t, s, map[string]any{
		"kind": "enrolment", "programmeId": "TWSP-2026-01", "scholarId": "S1",
		"scholarName": "Juan Dela Cruz", "address": "Barangay Example",
		"identifierKind": "Learner reference", "identifier": "LRN-0001", "eventDate": "2026-03-02",
	})

	// Nothing recorded yet: incomplete, and the document is refused.
	recorder := do(t, s, "GET", "/api/packet?programme=TWSP-2026-01&asOf=2026-03-25", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/packet gave %d", recorder.Code)
	}
	var packet scholarship.Packet
	if err := json.Unmarshal(recorder.Body.Bytes(), &packet); err != nil {
		t.Fatal(err)
	}
	if packet.Complete {
		t.Fatal("a packet with no hours, no documents and no funds reported itself complete")
	}
	if len(packet.Blocking) == 0 {
		t.Fatal("an incomplete packet lists nothing as blocking it")
	}

	for _, path := range []string{"/api/packet.txt", "/api/scholars.csv", "/api/funds.csv"} {
		recorder := do(t, s, "GET", path+"?programme=TWSP-2026-01", nil)
		if recorder.Code != http.StatusConflict {
			t.Errorf("GET %s on an incomplete packet gave %d, want 409", path, recorder.Code)
		}
		if !strings.Contains(recorder.Body.String(), "NOT complete") {
			t.Errorf("GET %s does not say the packet is incomplete: %s", path, recorder.Body.String())
		}
		if !strings.Contains(recorder.Header().Get("Content-Type"), "application/json") {
			t.Errorf("GET %s refused with a %s body, which a browser would save as the document",
				path, recorder.Header().Get("Content-Type"))
		}
	}

	// Fill in everything the packet needs.
	for session := 3; session <= 12; session++ {
		mustPost(t, s, map[string]any{
			"kind": "attendance", "scholarId": "S1", "trainingTime": "1h",
			"attendanceRef": "SHEET-1", "eventDate": "2026-03-" + twoDigits(session),
		})
	}
	mustPost(t, s, map[string]any{
		"kind": "outcome", "scholarId": "S1", "outcomeKind": "assessment",
		"outcomeRef": "RWAC-0001", "eventDate": "2026-03-20",
	})
	mustPost(t, s, map[string]any{
		"kind": "outcome", "programmeId": "TWSP-2026-01", "outcomeKind": "billing-statement",
		"outcomeRef": "BILL-2026-01", "eventDate": "2026-03-22",
	})
	mustPost(t, s, map[string]any{
		"kind": "outcome", "programmeId": "TWSP-2026-01", "outcomeKind": "trainee-report",
		"outcomeRef": "T2MIS-EXPORT-01", "eventDate": "2026-03-22",
	})
	mustPost(t, s, map[string]any{
		"kind": "disbursement", "programmeId": "TWSP-2026-01", "disbursementRef": "CHQ-1",
		"amount": "12,690.00", "payee": "Example TVET Centre Inc.",
		"particulars": "training cost", "eventDate": "2026-03-10",
	})
	mustPost(t, s, map[string]any{
		"kind": "liquidation", "disbursementRef": "CHQ-1", "receiptRef": "OR-0001",
		"amount": "10,000.00", "particulars": "consumables", "eventDate": "2026-03-12",
	})
	// Still a balance: partly liquidated.
	recorder = do(t, s, "GET", "/api/packet.txt?programme=TWSP-2026-01", nil)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("a partly liquidated packet rendered: %d", recorder.Code)
	}
	mustPost(t, s, map[string]any{
		"kind": "return", "disbursementRef": "CHQ-1", "amount": "2,690.00",
		"receiptRef": "DEPOSIT-77", "particulars": "unexpended balance returned",
		"eventDate": "2026-03-24",
	})

	recorder = do(t, s, "GET", "/api/packet.txt?programme=TWSP-2026-01&asOf=2026-03-25", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("a complete packet gave %d: %s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, must := range []string{"DRAFT", "NOT TESDA'S PRESCRIBED FORMAT", "Juan Dela Cruz", "OR-0001", "DEPOSIT-77"} {
		if !strings.Contains(body, must) {
			t.Errorf("the rendered packet does not contain %q", must)
		}
	}
	// A scholar's name or identifier must never travel in a file name.
	disposition := recorder.Header().Get("Content-Disposition")
	if !strings.Contains(disposition, "DRAFT-packet-TWSP-2026-01") {
		t.Errorf("Content-Disposition is %q", disposition)
	}
	for _, personal := range []string{"Juan", "Dela", "LRN-0001"} {
		if strings.Contains(disposition, personal) {
			t.Errorf("the file name carries personal data: %q", disposition)
		}
	}

	for _, path := range []string{"/api/scholars.csv", "/api/funds.csv"} {
		recorder := do(t, s, "GET", path+"?programme=TWSP-2026-01", nil)
		if recorder.Code != http.StatusOK {
			t.Errorf("GET %s gave %d", path, recorder.Code)
		}
		if !strings.Contains(recorder.Header().Get("Content-Type"), "text/csv") {
			t.Errorf("GET %s served %s", path, recorder.Header().Get("Content-Type"))
		}
	}
}

func TestPacketNeedsAProgramme(t *testing.T) {
	s := testServer(t)
	seedProgramme(t, s)
	if recorder := do(t, s, "GET", "/api/packet", nil); recorder.Code != http.StatusBadRequest {
		t.Errorf("no programme gave %d", recorder.Code)
	}
	if recorder := do(t, s, "GET", "/api/packet?programme=NOPE", nil); recorder.Code != http.StatusBadRequest {
		t.Errorf("an unknown programme gave %d", recorder.Code)
	}
	if recorder := do(t, s, "GET", "/api/packet?programme=TWSP-2026-01&asOf=nonsense", nil); recorder.Code != http.StatusBadRequest {
		t.Errorf("a bad asOf gave %d", recorder.Code)
	}
}

func TestParamsCanBeEditedAndAreValidated(t *testing.T) {
	s := testServer(t)
	recorder := do(t, s, "PUT", "/api/params", map[string]any{
		"bands": []map[string]any{
			{"minPercent": 0, "claimPercent": 0, "note": "none"},
			{"minPercent": 60, "claimPercent": 75, "note": "our district's figure"},
		},
		"bandsSource":    "read off our own copy of the current Omnibus Guidelines",
		"bandsConfirmed": true,
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("PUT /api/params gave %d: %s", recorder.Code, recorder.Body.String())
	}
	var state stateResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if !state.Params.BandsConfirmed || len(state.Params.Bands) != 2 {
		t.Fatalf("the bands came back as %+v", state.Params)
	}

	bad := do(t, s, "PUT", "/api/params", map[string]any{
		"bands": []map[string]any{{"minPercent": 50, "claimPercent": 100}},
	})
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bands that do not start at nought gave %d", bad.Code)
	}
	if !strings.Contains(errorOf(t, bad), "nought per cent") {
		t.Errorf("the refusal reads %s", bad.Body.String())
	}
}

func TestVerifyAndLedgerEndpoints(t *testing.T) {
	s := testServer(t)
	seedProgramme(t, s)
	recorder := do(t, s, "GET", "/api/verify", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/verify gave %d", recorder.Code)
	}
	var status scholarship.ChainStatus
	if err := json.Unmarshal(recorder.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if !status.Intact || status.Entries != 1 {
		t.Fatalf("verify says %+v", status)
	}

	recorder = do(t, s, "GET", "/api/ledger", nil)
	var ledger ledgerResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &ledger); err != nil {
		t.Fatal(err)
	}
	if len(ledger.Entries) != 1 || ledger.Entries[0].Hash == "" {
		t.Fatalf("the ledger came back as %+v", ledger.Entries)
	}
	if ledger.Entries[0].RecordedAt.IsZero() {
		t.Error("the entry has no recording time")
	}
}

func TestInterfaceIsServedFromTheBinary(t *testing.T) {
	s := testServer(t)
	recorder := do(t, s, "GET", "/", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET / gave %d", recorder.Code)
	}
	if recorder.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("the response headers are missing")
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Error("a page holding personal data is cacheable")
	}
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}
