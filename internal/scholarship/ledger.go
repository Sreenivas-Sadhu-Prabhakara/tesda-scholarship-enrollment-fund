package scholarship

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// This file holds the ledger: the one place a scholarship enrolment, a
// training session, a disbursement of public money, a receipt liquidating it
// and a returned balance are written down.
//
// The ledger is APPEND-ONLY. There is no edit path and no delete path in the
// domain, in the API or in the interface. A mistake is corrected by appending
// a new entry that names the entry it supersedes and says why, and both stay
// in the ledger and both stay visible. Nothing can be back-dated: the moment
// an entry was recorded is stamped by the tool and cannot be set by a caller,
// and it is a separate, separately-labelled field from the date the operator
// asserts the thing happened on.
//
// NO BALANCE IS STORED. Every total in this tool — hours trained, funds
// released, funds liquidated, funds returned, the outstanding balance — is
// worked out by replaying the entries from the first one each time it is
// asked for. There is no running total to drift, to be edited, or to be wrong
// in a way nobody notices.
//
// The ledger is tamper-evident, and that phrase is used here because it is
// implemented: each entry carries a SHA-256 hash of the previous entry's hash
// together with its own content, so changing any entry in the stored file
// breaks the chain at that entry and at every entry after it. Verify re-walks
// the chain and names the first entry where it breaks. It is evidence of
// tampering, not prevention of it: anyone who can write the file can rewrite
// the whole chain. It tells you the file has been edited behind the tool's
// back; it does not stop that happening.

// Kind is what an entry records.
type Kind string

// The kinds of entry. Each one is validated by its own rules in view.go.
const (
	KindProgramme    Kind = "programme"
	KindEnrolment    Kind = "enrolment"
	KindWithdrawal   Kind = "withdrawal"
	KindAttendance   Kind = "attendance"
	KindDisbursement Kind = "disbursement"
	KindLiquidation  Kind = "liquidation"
	KindReturn       Kind = "return"
	KindOutcome      Kind = "outcome"
	KindVoid         Kind = "void"
)

// AllKinds lists the entry kinds in the order the interface offers them.
func AllKinds() []Kind {
	return []Kind{
		KindProgramme, KindEnrolment, KindWithdrawal, KindAttendance,
		KindDisbursement, KindLiquidation, KindReturn, KindOutcome, KindVoid,
	}
}

// Label describes the kind in the words a provider would use.
func (k Kind) Label() string {
	switch k {
	case KindProgramme:
		return "Programme declared or amended"
	case KindEnrolment:
		return "Scholar enrolled"
	case KindWithdrawal:
		return "Scholar withdrew"
	case KindAttendance:
		return "Training session attended"
	case KindDisbursement:
		return "Funds released to the provider"
	case KindLiquidation:
		return "Receipt liquidating funds"
	case KindReturn:
		return "Unexpended balance returned"
	case KindOutcome:
		return "Outcome document recorded"
	case KindVoid:
		return "Entry voided"
	}
	return string(k)
}

// Scheme is the TESDA scholarship programme the training is delivered under.
type Scheme string

// The schemes this tool names. TWSP and STEP are real TESDA scholarship
// programmes; Other exists so a provider delivering under something else is
// not forced to mislabel it.
const (
	SchemeTWSP  Scheme = "TWSP"
	SchemeSTEP  Scheme = "STEP"
	SchemeOther Scheme = "OTHER"
)

// AllSchemes lists the schemes.
func AllSchemes() []Scheme { return []Scheme{SchemeTWSP, SchemeSTEP, SchemeOther} }

// Label spells the scheme out.
func (s Scheme) Label() string {
	switch s {
	case SchemeTWSP:
		return "TWSP — Training for Work Scholarship Program"
	case SchemeSTEP:
		return "STEP — Special Training for Employment Program"
	case SchemeOther:
		return "Other scholarship or funding arrangement"
	}
	return string(s)
}

// ParseScheme reads a scheme from the API.
func ParseScheme(raw string) (Scheme, error) {
	candidate := Scheme(strings.ToUpper(strings.TrimSpace(raw)))
	for _, s := range AllSchemes() {
		if s == candidate {
			return s, nil
		}
	}
	return "", fmt.Errorf("%q is not a scheme this tool knows; it is one of TWSP, STEP or OTHER", raw)
}

// OutcomeKinds are the documents this tool records a reference to. It records
// that the document exists and where it is; it does not assess anybody, award
// anything, decide an outcome, or hold a document.
//
// The first four are recorded against a scholar. The last two are recorded
// against the programme, with no scholar: the billing statement is the
// provider's own, and the trainee report comes out of T2MIS or BSRS, so
// neither is something this tool produces.
var OutcomeKinds = []string{
	"training-completion", "assessment", "certificate", "employment",
	"billing-statement", "trainee-report",
}

// ProgrammeOutcomeKinds are the ones recorded against the programme rather
// than against a scholar.
var ProgrammeOutcomeKinds = []string{"billing-statement", "trainee-report"}

// isProgrammeOutcome reports whether a kind belongs to the programme.
func isProgrammeOutcome(kind string) bool {
	for _, candidate := range ProgrammeOutcomeKinds {
		if candidate == kind {
			return true
		}
	}
	return false
}

// Entry is one line of the ledger. It is written once and never changed.
//
// The fields are flat rather than one struct per kind so that the hash is a
// straightforward, order-stable serialisation of the whole entry and there is
// exactly one validation path. Only the fields a kind uses are set; the rest
// stay at their zero values and are refused if a caller sets them.
type Entry struct {
	// Seq is the entry's position in the chain, from 1. It is assigned by the
	// ledger, never by a caller.
	Seq int `json:"seq"`
	// Kind is what this entry records.
	Kind Kind `json:"kind"`
	// RecordedAt is when this tool wrote the entry down. The tool stamps it
	// from the clock; no caller can set it, so it cannot be back-dated.
	RecordedAt time.Time `json:"recordedAt"`
	// EventDate is the day the operator asserts the thing happened on — the
	// session date, the date on the receipt, the day the scholar withdrew. It
	// is the operator's assertion, it is a different field from RecordedAt,
	// and the two are shown separately everywhere.
	EventDate Date `json:"eventDate"`
	// Supersedes names the entry this one corrects, or 0. Both entries stay
	// in the ledger; the superseded one stops counting towards any total and
	// is shown struck through with this entry's reason beside it.
	Supersedes int `json:"supersedes,omitempty"`
	// Reason is why a correction or a void was made. Required on both.
	Reason string `json:"reason,omitempty"`

	ProgrammeID string `json:"programmeId,omitempty"`
	ScholarID   string `json:"scholarId,omitempty"`

	// Programme payload.
	Scheme          Scheme  `json:"scheme,omitempty"`
	Qualification   string  `json:"qualification,omitempty"`
	RequiredMinutes Minutes `json:"requiredMinutes,omitempty"`
	HoursBasis      string  `json:"hoursBasis,omitempty"`
	HoursConfirmed  bool    `json:"hoursConfirmed,omitempty"`
	FundingRef      string  `json:"fundingRef,omitempty"`

	// Scholar payload. Personal data: it stays in the local data file, it is
	// never written to a log line, and it never appears in the name of an
	// exported file.
	ScholarName    string `json:"scholarName,omitempty"`
	Address        string `json:"address,omitempty"`
	IdentifierKind string `json:"identifierKind,omitempty"`
	Identifier     string `json:"identifier,omitempty"`

	// Attendance payload.
	Minutes     Minutes `json:"minutes,omitempty"`
	SessionNote string  `json:"sessionNote,omitempty"`
	// AttendanceRef points at the attendance record this session was taken
	// from — a sign-in sheet, a daily time record, or the reference produced
	// by the Open MSME attendance capture tool. This tool holds the reference
	// and the minutes; it captures nothing itself.
	AttendanceRef string `json:"attendanceRef,omitempty"`

	// Money payload. Centavos is a whole number of centavos, always.
	Centavos        Centavos `json:"centavos,omitempty"`
	DisbursementRef string   `json:"disbursementRef,omitempty"`
	ReceiptRef      string   `json:"receiptRef,omitempty"`
	Payee           string   `json:"payee,omitempty"`
	Particulars     string   `json:"particulars,omitempty"`

	// Outcome payload.
	OutcomeKind string `json:"outcomeKind,omitempty"`
	OutcomeRef  string `json:"outcomeRef,omitempty"`

	// PrevHash is the hash of the entry before this one, empty for the first.
	PrevHash string `json:"prevHash"`
	// Hash is SHA-256 over PrevHash and every other field of this entry.
	Hash string `json:"hash"`
}

// contentHash is SHA-256 over the previous hash and this entry's content.
// Hash itself is excluded, because it is the output.
func (e Entry) contentHash() (string, error) {
	bare := e
	bare.Hash = ""
	// Marshalling a struct is field-order stable and there is no map
	// anywhere in Entry, so this serialisation is deterministic.
	raw, err := json.Marshal(bare)
	if err != nil {
		return "", fmt.Errorf("could not hash entry %d: %w", e.Seq, err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// Provider is who is submitting. It is the provider's own description of
// itself, typed in, and it is printed at the head of the packet. Unlike the
// ledger it is ordinary settings and can be changed: correcting a misspelled
// address is not a transaction.
type Provider struct {
	Name string `json:"name"`
	// AccreditationRef is whatever reference the provider is known by to
	// TESDA — their own text. This tool does not know, check or validate any
	// registration or accreditation number, and getting a programme
	// registered is a different tool's job.
	AccreditationRef string `json:"accreditationRef"`
	Address          string `json:"address"`
	DistrictOffice   string `json:"districtOffice"`
	Contact          string `json:"contact"`
	FocalPerson      string `json:"focalPerson"`
}

// Params are the figures this tool compares against that come from outside
// it. They are editable, they travel with their source, and they carry the
// provider's confirmation — because a figure nobody has checked against the
// document it came from is a figure this tool will not let a packet rest on.
type Params struct {
	// Bands are the attendance thresholds that decide how much of a trainee's
	// training cost is claimable.
	Bands []AttendanceBand `json:"bands"`
	// BandsSource is where the bands came from, shown wherever they are used.
	BandsSource string `json:"bandsSource"`
	// BandsConfirmed is the provider saying they have read their own current
	// copy of the Omnibus Guidelines and checked both the bands above and the
	// document list this tool shows against it. Until it is true, every
	// claimable figure this tool produces is marked unconfirmed and the
	// packet stays a draft for that reason.
	BandsConfirmed bool `json:"bandsConfirmed"`
}

// DefaultParams are what a new register starts with: the bands as this tool
// read them, and unconfirmed.
func DefaultParams() Params {
	return Params{Bands: DefaultBands(), BandsSource: BandsSource, BandsConfirmed: false}
}

// Validate checks a set of bands a provider has edited. Bands have to start
// at nought so that every attendance percentage falls in one, rise in order,
// and never claim more than the whole cost.
func (p Params) Validate() error {
	if len(p.Bands) == 0 {
		return fmt.Errorf("there has to be at least one attendance band, or no attendance percentage falls in any band at all")
	}
	previous := -1
	for index, band := range p.Bands {
		if band.MinPercent < 0 || band.MinPercent > 100 {
			return fmt.Errorf("band %d starts at %d per cent, which is not between nought and a hundred", index+1, band.MinPercent)
		}
		if band.ClaimPercent < 0 || band.ClaimPercent > 100 {
			return fmt.Errorf("band %d claims %d per cent of the training cost, which is not between nought and a hundred", index+1, band.ClaimPercent)
		}
		if band.MinPercent <= previous {
			return fmt.Errorf("the bands have to be in order and each has to start above the one before it; band %d starts at %d per cent", index+1, band.MinPercent)
		}
		previous = band.MinPercent
	}
	if p.Bands[0].MinPercent != 0 {
		return fmt.Errorf("the first band has to start at nought per cent, so that a trainee with almost no attendance still falls in a band rather than in none")
	}
	return nil
}

// Register is the whole of the tool's state: who the provider is, the figures
// they are comparing against, and the ledger.
type Register struct {
	Provider Provider `json:"provider"`
	Params   Params   `json:"params"`
	Entries  []Entry  `json:"entries"`
}

// New starts an empty register.
func New() *Register { return &Register{Params: DefaultParams(), Entries: []Entry{}} }

// Append stamps a proposed entry, chains it, and keeps it only if the whole
// ledger still replays cleanly with it in place. It is the ONLY way an entry
// gets into the ledger, and it either appends a complete valid entry or
// changes nothing at all.
//
// Validating by replaying the whole ledger, rather than checking the new
// entry on its own, is what makes a correction safe: cutting a disbursement's
// amount below what has already been liquidated against it is refused here,
// because the replay reaches the receipt that no longer fits and says so.
func (r *Register) Append(proposed Entry) (Entry, error) {
	if len(r.Entries) >= MaxEntries {
		return Entry{}, fmt.Errorf("this ledger already holds %d entries, which is this tool's limit", MaxEntries)
	}
	if _, err := r.View(); err != nil {
		// The file is already inconsistent. Refuse to pile a good entry on
		// top of a broken ledger.
		return Entry{}, fmt.Errorf("this ledger does not replay cleanly as it stands, so nothing more can be added until that is resolved — %w", err)
	}

	entry := proposed
	entry.Seq = len(r.Entries) + 1
	entry.RecordedAt = time.Now().UTC().Truncate(time.Second)
	entry.PrevHash = ""
	entry.Hash = ""
	if len(r.Entries) > 0 {
		entry.PrevHash = r.Entries[len(r.Entries)-1].Hash
	}
	entry.trim()
	hash, err := entry.contentHash()
	if err != nil {
		return Entry{}, err
	}
	entry.Hash = hash

	r.Entries = append(r.Entries, entry)
	if _, err := r.View(); err != nil {
		r.Entries = r.Entries[:len(r.Entries)-1]
		var replay *ReplayError
		if errors.As(err, &replay) {
			if replay.Seq == entry.Seq {
				// The new entry is the problem; the operator does not need to
				// be told its sequence number for an entry that was never
				// written.
				return Entry{}, replay.Err
			}
			if entry.Supersedes > 0 {
				return Entry{}, fmt.Errorf("that correction cannot be made, because it would leave an entry already in the ledger invalid — %w", err)
			}
		}
		return Entry{}, err
	}
	return entry, nil
}

// target is what an entry is about: the thing a correction has to agree with.
// A correction amends one record; moving a receipt to a different
// disbursement, or a session to a different scholar, is a void of the wrong
// entry and a fresh entry for the right one, so that the ledger shows what
// happened rather than quietly reassigning it.
func (e Entry) target() string {
	switch e.Kind {
	case KindProgramme:
		return "programme " + e.ProgrammeID
	case KindOutcome:
		if e.ScholarID == "" {
			return "programme " + e.ProgrammeID
		}
		return "scholar " + e.ScholarID
	case KindEnrolment, KindWithdrawal, KindAttendance:
		return "scholar " + e.ScholarID
	case KindDisbursement, KindLiquidation, KindReturn:
		return "disbursement " + e.DisbursementRef
	}
	return ""
}

// effective puts the ledger into the order the facts actually happened in.
//
// A correction says what an earlier entry should have said, so it takes that
// earlier entry's PLACE: the corrected content is folded in where the
// original was, and the correction's own later position is dropped. Without
// this, correcting the entry that declared a programme would leave everything
// recorded against that programme in between dangling. A void removes the
// place altogether.
//
// Nothing here changes the file. The file keeps every entry, in the order it
// was written, hashed into the chain.
func (r *Register) effective() []Entry {
	bySeq := make(map[int]Entry, len(r.Entries))
	for _, entry := range r.Entries {
		bySeq[entry.Seq] = entry
	}
	superseder := r.Superseded()

	out := make([]Entry, 0, len(r.Entries))
	for _, entry := range r.Entries {
		if entry.Supersedes > 0 {
			continue // it will be folded in at the place of the entry it corrects
		}
		current := entry
		for depth := 0; depth < len(r.Entries); depth++ {
			next, corrected := superseder[current.Seq]
			if !corrected {
				break
			}
			current = bySeq[next]
		}
		if current.Kind == KindVoid {
			continue
		}
		out = append(out, current)
	}
	return out
}

// trim tidies the free text a caller sent and caps its length, so one pasted
// document cannot bloat the ledger.
func (e *Entry) trim() {
	cut := func(s string) string {
		s = strings.TrimSpace(s)
		if len(s) > MaxTextLen {
			s = s[:MaxTextLen]
		}
		return s
	}
	e.Reason = cut(e.Reason)
	e.ProgrammeID = cut(e.ProgrammeID)
	e.ScholarID = cut(e.ScholarID)
	e.Qualification = cut(e.Qualification)
	e.HoursBasis = cut(e.HoursBasis)
	e.FundingRef = cut(e.FundingRef)
	e.ScholarName = cut(e.ScholarName)
	e.Address = cut(e.Address)
	e.IdentifierKind = cut(e.IdentifierKind)
	e.Identifier = cut(e.Identifier)
	e.SessionNote = cut(e.SessionNote)
	e.AttendanceRef = cut(e.AttendanceRef)
	e.DisbursementRef = cut(e.DisbursementRef)
	e.ReceiptRef = cut(e.ReceiptRef)
	e.Payee = cut(e.Payee)
	e.Particulars = cut(e.Particulars)
	e.OutcomeKind = cut(e.OutcomeKind)
	e.OutcomeRef = cut(e.OutcomeRef)
}

// ChainStatus is the result of re-walking the hash chain.
type ChainStatus struct {
	// Intact is true only when every entry's hash is the hash of its own
	// content and its predecessor's hash, all the way through.
	Intact bool `json:"intact"`
	// Entries is how many entries were checked.
	Entries int `json:"entries"`
	// BreaksAt is the sequence number of the FIRST entry whose hash does not
	// match, or 0 when the chain is intact. Every entry from here on is
	// suspect, because each one's hash depends on this one.
	BreaksAt int `json:"breaksAt"`
	// Detail says what is wrong, in words.
	Detail string `json:"detail"`
}

// Verify re-walks the hash chain from the first entry and reports the first
// place it breaks. A mismatch means the stored file was changed by something
// other than this tool — the tool itself cannot produce a broken chain.
func (r *Register) Verify() ChainStatus {
	status := ChainStatus{Intact: true, Entries: len(r.Entries)}
	previous := ""
	for index, entry := range r.Entries {
		expectedSeq := index + 1
		if entry.Seq != expectedSeq {
			return ChainStatus{
				Entries:  len(r.Entries),
				BreaksAt: expectedSeq,
				Detail: fmt.Sprintf("entry %d of the file says it is entry %d; the ledger is numbered from 1 with no gaps, so an entry has been inserted, removed or renumbered",
					expectedSeq, entry.Seq),
			}
		}
		if entry.PrevHash != previous {
			return ChainStatus{
				Entries:  len(r.Entries),
				BreaksAt: entry.Seq,
				Detail: fmt.Sprintf("entry %d does not follow entry %d: it records a different predecessor hash from the one entry %d actually has, so an entry before it has been changed or removed",
					entry.Seq, entry.Seq-1, entry.Seq-1),
			}
		}
		recomputed, err := entry.contentHash()
		if err != nil {
			return ChainStatus{Entries: len(r.Entries), BreaksAt: entry.Seq, Detail: err.Error()}
		}
		if recomputed != entry.Hash {
			return ChainStatus{
				Entries:  len(r.Entries),
				BreaksAt: entry.Seq,
				Detail: fmt.Sprintf("entry %d has been altered: its content no longer matches its own hash. Every entry from %d onwards is now unverifiable, because each one's hash is computed over the one before it",
					entry.Seq, entry.Seq),
			}
		}
		previous = entry.Hash
	}
	if status.Entries == 0 {
		status.Detail = "the ledger is empty; there is nothing to verify yet"
		return status
	}
	status.Detail = fmt.Sprintf("all %d entries verified: every entry's hash matches its own content and the entry before it", status.Entries)
	return status
}

// Normalise sorts nothing and changes nothing. It exists because a loaded
// file is validated by View and Verify, not repaired: a ledger that does not
// replay is a ledger the operator has to look at, not one this tool quietly
// rewrites. Sorting or renumbering entries would destroy the evidence that
// something was wrong.
func (r *Register) Normalise() {
	if r.Entries == nil {
		r.Entries = []Entry{}
	}
	if len(r.Params.Bands) == 0 {
		r.Params = DefaultParams()
	}
	if r.Params.BandsSource == "" {
		r.Params.BandsSource = BandsSource
	}
}

// Superseded returns, for each superseded entry, the entry that superseded
// it. It is used by the interface to strike a line through an entry that no
// longer counts, and by the replay to fold the correction in at its place.
// The FIRST correction of an entry wins; a second one is refused when it is
// proposed, and keeping the first here is what produces that refusal.
func (r *Register) Superseded() map[int]int {
	out := map[int]int{}
	for _, entry := range r.Entries {
		if entry.Supersedes > 0 {
			if _, already := out[entry.Supersedes]; !already {
				out[entry.Supersedes] = entry.Seq
			}
		}
	}
	return out
}

// sortedKeys gives a stable order to a map keyed by a reference, so every
// export and every response reads the same way twice running.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
