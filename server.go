package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/tesda-scholarship-enrollment-fund/internal/scholarship"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large; one ledger entry is a few hundred bytes.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and
// talks to /api on the same loopback address. There is no other origin and no
// outbound request of any kind.
//
// There is exactly ONE write path to the ledger — POST /api/entry. There is
// no PUT and no DELETE for an entry, and adding one would be the whole point
// of this tool undone.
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
	// A local tool still sets the headers that stop a stray page in another
	// tab from reading somebody's scholars.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/ledger", s.handleLedger)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	s.mux.HandleFunc("GET /api/packet", s.handlePacket)
	s.mux.HandleFunc("GET /api/packet.txt", s.handlePacketText)
	s.mux.HandleFunc("GET /api/scholars.csv", s.handleScholarsCSV)
	s.mux.HandleFunc("GET /api/funds.csv", s.handleFundsCSV)

	s.mux.HandleFunc("POST /api/entry", s.handleAppendEntry)
	s.mux.HandleFunc("PUT /api/provider", s.handlePutProvider)
	s.mux.HandleFunc("PUT /api/params", s.handlePutParams)
}

// ---------- reads ----------

type kindInfo struct {
	Kind  scholarship.Kind `json:"kind"`
	Label string           `json:"label"`
}

type schemeInfo struct {
	Scheme scholarship.Scheme `json:"scheme"`
	Label  string             `json:"label"`
}

type referenceInfo struct {
	LayoutName       string                        `json:"layoutName"`
	LayoutNotice     string                        `json:"layoutNotice"`
	LayoutPrescribed bool                          `json:"layoutPrescribed"`
	Sections         []scholarship.Section         `json:"sections"`
	Rounding         string                        `json:"rounding"`
	Vocabulary       string                        `json:"vocabulary"`
	Unsourced        []string                      `json:"unsourced"`
	Citations        []scholarship.Citation        `json:"citations"`
	BillingDocuments []scholarship.BillingDocument `json:"billingDocuments"`
	Siblings         []scholarship.Sibling         `json:"siblings"`
	Kinds            []kindInfo                    `json:"kinds"`
	Schemes          []schemeInfo                  `json:"schemes"`
	OutcomeKinds     []string                      `json:"outcomeKinds"`
	ProgrammeOutcome []string                      `json:"programmeOutcomeKinds"`
	MaxSessionMin    int                           `json:"maxSessionMinutes"`
}

type stateResponse struct {
	Today         scholarship.Date                 `json:"today"`
	DataFile      string                           `json:"dataFile"`
	Provider      scholarship.Provider             `json:"provider"`
	Params        scholarship.Params               `json:"params"`
	Programmes    []*scholarship.ProgrammeState    `json:"programmes"`
	Scholars      []*scholarship.ScholarState      `json:"scholars"`
	Disbursements []*scholarship.DisbursementState `json:"disbursements"`
	Chain         scholarship.ChainStatus          `json:"chain"`
	Entries       int                              `json:"entries"`
	Reference     referenceInfo                    `json:"reference"`
}

func reference() referenceInfo {
	out := referenceInfo{
		LayoutName:       scholarship.LayoutName,
		LayoutNotice:     scholarship.LayoutNotice,
		LayoutPrescribed: scholarship.LayoutIsPrescribed,
		Sections:         scholarship.Sections(),
		Rounding:         scholarship.RoundingStatement,
		Vocabulary:       scholarship.VocabularyNote,
		Unsourced:        scholarship.Unsourced,
		Citations:        scholarship.Citations(),
		BillingDocuments: scholarship.BillingDocuments(),
		Siblings:         scholarship.Siblings(),
		OutcomeKinds:     scholarship.OutcomeKinds,
		ProgrammeOutcome: scholarship.ProgrammeOutcomeKinds,
		MaxSessionMin:    scholarship.MaxSessionMinutes,
	}
	for _, kind := range scholarship.AllKinds() {
		out.Kinds = append(out.Kinds, kindInfo{Kind: kind, Label: kind.Label()})
	}
	for _, scheme := range scholarship.AllSchemes() {
		out.Schemes = append(out.Schemes, schemeInfo{Scheme: scheme, Label: scheme.Label()})
	}
	return out
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:         scholarship.Today(),
		DataFile:      s.store.Path(),
		Programmes:    []*scholarship.ProgrammeState{},
		Scholars:      []*scholarship.ScholarState{},
		Disbursements: []*scholarship.DisbursementState{},
		Reference:     reference(),
	}
	var replayErr error
	s.store.Read(func(register *scholarship.Register) {
		out.Provider = register.Provider
		out.Params = register.Params
		out.Chain = register.Verify()
		out.Entries = len(register.Entries)

		view, err := register.View()
		if err != nil {
			replayErr = err
			return
		}
		for _, id := range view.ProgrammeIDs() {
			out.Programmes = append(out.Programmes, view.Programmes[id])
			out.Scholars = append(out.Scholars, view.ScholarsOf(id)...)
			out.Disbursements = append(out.Disbursements, view.DisbursementsOf(id)...)
		}
	})
	if replayErr != nil {
		// The tool cannot write a ledger that does not replay, so this means
		// the file was changed underneath it. Say so rather than serving a
		// half-built picture.
		writeError(w, http.StatusConflict, replayErr)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type ledgerResponse struct {
	Entries    []scholarship.Entry     `json:"entries"`
	Superseded map[string]int          `json:"superseded"`
	Chain      scholarship.ChainStatus `json:"chain"`
}

func (s *Server) handleLedger(w http.ResponseWriter, r *http.Request) {
	out := ledgerResponse{Entries: []scholarship.Entry{}, Superseded: map[string]int{}}
	s.store.Read(func(register *scholarship.Register) {
		out.Entries = append(out.Entries, register.Entries...)
		for superseded, by := range register.Superseded() {
			out.Superseded[strconv.Itoa(superseded)] = by
		}
		out.Chain = register.Verify()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var out scholarship.ChainStatus
	s.store.Read(func(register *scholarship.Register) { out = register.Verify() })
	writeJSON(w, http.StatusOK, out)
}

// packetFor assembles the packet named in the query.
func (s *Server) packetFor(r *http.Request) (*scholarship.Packet, error) {
	programmeID := strings.TrimSpace(r.URL.Query().Get("programme"))
	if programmeID == "" {
		return nil, fmt.Errorf("which programme? give ?programme=<your programme reference>")
	}
	asOf, err := asOfParam(r)
	if err != nil {
		return nil, err
	}
	var packet *scholarship.Packet
	var assembleErr error
	s.store.Read(func(register *scholarship.Register) {
		packet, assembleErr = register.Assemble(programmeID, asOf)
	})
	if assembleErr != nil {
		return nil, assembleErr
	}
	return packet, nil
}

func (s *Server) handlePacket(w http.ResponseWriter, r *http.Request) {
	packet, err := s.packetFor(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, packet)
}

// handlePacketText serves the assembled document. An incomplete packet is
// refused with 409 and the list of what is missing — there is no parameter
// that produces the document anyway.
func (s *Server) handlePacketText(w http.ResponseWriter, r *http.Request) {
	packet, err := s.packetFor(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	text, err := scholarship.Render(packet)
	if err != nil {
		writeIncomplete(w, packet, err)
		return
	}
	// The file name carries the programme reference and the date, and no
	// scholar's name or identifier ever goes into it.
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", attachment("packet", packet))
	_, _ = io.WriteString(w, text)
}

func (s *Server) handleScholarsCSV(w http.ResponseWriter, r *http.Request) {
	s.serveCSV(w, r, "scholar-schedule", scholarship.ScholarScheduleCSV)
}

func (s *Server) handleFundsCSV(w http.ResponseWriter, r *http.Request) {
	s.serveCSV(w, r, "fund-schedule", scholarship.FundScheduleCSV)
}

func (s *Server) serveCSV(w http.ResponseWriter, r *http.Request, name string,
	render func(*scholarship.Packet) (string, error)) {
	packet, err := s.packetFor(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	text, err := render(packet)
	if err != nil {
		writeIncomplete(w, packet, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", attachment(name, packet))
	_, _ = io.WriteString(w, text)
}

// attachment names a downloaded file. Scholars' names and identifiers are
// personal data and never appear in a file name — a file name travels through
// a downloads folder, an email subject and a chat message.
func attachment(name string, packet *scholarship.Packet) string {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		}
		return '-'
	}, packet.Prog.ID)
	return fmt.Sprintf("attachment; filename=\"DRAFT-%s-%s-%s.%s\"",
		name, safe, packet.AsOf, extensionFor(name))
}

func extensionFor(name string) string {
	if name == "packet" {
		return "txt"
	}
	return "csv"
}

// ---------- the one write path ----------

// entryRequest is a proposed ledger entry as the interface sends it. Amounts
// and training times arrive as the text the operator typed and are parsed
// here by the domain's own parsers, so there is one place that decides what
// "7h30" or "12,690.00" means and it is the place that is tested.
type entryRequest struct {
	Kind       string `json:"kind"`
	EventDate  string `json:"eventDate"`
	Supersedes int    `json:"supersedes"`
	Reason     string `json:"reason"`

	ProgrammeID string `json:"programmeId"`
	ScholarID   string `json:"scholarId"`

	Scheme         string `json:"scheme"`
	Qualification  string `json:"qualification"`
	RequiredTime   string `json:"requiredTime"`
	HoursBasis     string `json:"hoursBasis"`
	HoursConfirmed bool   `json:"hoursConfirmed"`
	FundingRef     string `json:"fundingRef"`

	ScholarName    string `json:"scholarName"`
	Address        string `json:"address"`
	IdentifierKind string `json:"identifierKind"`
	Identifier     string `json:"identifier"`

	TrainingTime  string `json:"trainingTime"`
	SessionNote   string `json:"sessionNote"`
	AttendanceRef string `json:"attendanceRef"`

	Amount          string `json:"amount"`
	DisbursementRef string `json:"disbursementRef"`
	ReceiptRef      string `json:"receiptRef"`
	Payee           string `json:"payee"`
	Particulars     string `json:"particulars"`

	OutcomeKind string `json:"outcomeKind"`
	OutcomeRef  string `json:"outcomeRef"`
}

func (in entryRequest) toEntry() (scholarship.Entry, error) {
	entry := scholarship.Entry{
		Kind:            scholarship.Kind(strings.TrimSpace(in.Kind)),
		Supersedes:      in.Supersedes,
		Reason:          in.Reason,
		ProgrammeID:     in.ProgrammeID,
		ScholarID:       in.ScholarID,
		Qualification:   in.Qualification,
		HoursBasis:      in.HoursBasis,
		HoursConfirmed:  in.HoursConfirmed,
		FundingRef:      in.FundingRef,
		ScholarName:     in.ScholarName,
		Address:         in.Address,
		IdentifierKind:  in.IdentifierKind,
		Identifier:      in.Identifier,
		SessionNote:     in.SessionNote,
		AttendanceRef:   in.AttendanceRef,
		DisbursementRef: in.DisbursementRef,
		ReceiptRef:      in.ReceiptRef,
		Payee:           in.Payee,
		Particulars:     in.Particulars,
		OutcomeKind:     in.OutcomeKind,
		OutcomeRef:      in.OutcomeRef,
	}

	eventDate, err := scholarship.ParseDate(in.EventDate)
	if err != nil {
		return scholarship.Entry{}, err
	}
	entry.EventDate = eventDate

	if strings.TrimSpace(in.Scheme) != "" {
		scheme, err := scholarship.ParseScheme(in.Scheme)
		if err != nil {
			return scholarship.Entry{}, err
		}
		entry.Scheme = scheme
	}
	if strings.TrimSpace(in.RequiredTime) != "" {
		required, err := scholarship.ParseMinutes(in.RequiredTime)
		if err != nil {
			return scholarship.Entry{}, fmt.Errorf("the required training time: %w", err)
		}
		entry.RequiredMinutes = required
	}
	if strings.TrimSpace(in.TrainingTime) != "" {
		trained, err := scholarship.ParseMinutes(in.TrainingTime)
		if err != nil {
			return scholarship.Entry{}, fmt.Errorf("the session length: %w", err)
		}
		entry.Minutes = trained
	}
	if strings.TrimSpace(in.Amount) != "" {
		amount, err := scholarship.ParseCentavos(in.Amount)
		if err != nil {
			return scholarship.Entry{}, err
		}
		entry.Centavos = amount
	}
	return entry, nil
}

type appendResponse struct {
	Entry scholarship.Entry       `json:"entry"`
	Chain scholarship.ChainStatus `json:"chain"`
}

func (s *Server) handleAppendEntry(w http.ResponseWriter, r *http.Request) {
	var in entryRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	proposed, err := in.toEntry()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out appendResponse
	if err := s.store.Write(func(register *scholarship.Register) error {
		saved, err := register.Append(proposed)
		if err != nil {
			return err
		}
		out.Entry = saved
		out.Chain = register.Verify()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) handlePutProvider(w http.ResponseWriter, r *http.Request) {
	var in scholarship.Provider
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	for _, field := range []string{in.Name, in.AccreditationRef, in.Address, in.DistrictOffice, in.Contact, in.FocalPerson} {
		if len(field) > scholarship.MaxTextLen {
			writeError(w, http.StatusBadRequest,
				fmt.Errorf("one of those fields is longer than %d characters", scholarship.MaxTextLen))
			return
		}
	}
	if err := s.store.Write(func(register *scholarship.Register) error {
		register.Provider = in
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutParams(w http.ResponseWriter, r *http.Request) {
	var in scholarship.Params
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *scholarship.Register) error {
		register.Params = in
		register.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

func asOfParam(r *http.Request) (scholarship.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return scholarship.Today(), nil
	}
	parsed, err := scholarship.ParseDate(raw)
	if err != nil {
		return scholarship.Date{}, err
	}
	if parsed.Zero() {
		return scholarship.Today(), nil
	}
	return parsed, nil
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
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// writeIncomplete refuses a document for a packet that is not complete, with
// 409 and every missing item named. The status is deliberately not 200 with a
// warning in the body: a 200 is something a browser saves to a downloads
// folder.
func writeIncomplete(w http.ResponseWriter, packet *scholarship.Packet, err error) {
	writeJSON(w, http.StatusConflict, map[string]any{
		"error":    err.Error(),
		"blocking": packet.Blocking,
		"complete": false,
	})
}
