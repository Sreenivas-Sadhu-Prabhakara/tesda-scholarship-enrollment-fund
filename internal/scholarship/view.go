package scholarship

import (
	"fmt"
	"sort"
)

// This file replays the ledger.
//
// Nothing in this tool reads a stored total. Every figure — a scholar's
// training hours, a disbursement's liquidated amount, the balance still
// outstanding — is produced here, by walking the entries from the first one,
// every time it is asked for. An entry that has been superseded by a
// correction contributes nothing; the entry that superseded it contributes
// instead. Both stay in the file.
//
// The replay also RE-VALIDATES every entry. The tool cannot write an invalid
// entry, so an invalid ledger means the file was edited by something else — a
// text editor, a merge, a sync conflict. That must fail loudly and name the
// entry, not quietly produce a plausible-looking total. The same validation
// runs when a new entry is proposed, so there is one set of rules and not two.

// ReplayError says which entry of the ledger is wrong and why.
type ReplayError struct {
	Seq  int
	Kind Kind
	Err  error
}

func (e *ReplayError) Error() string {
	return fmt.Sprintf("ledger entry %d (%s) is not valid: %v", e.Seq, e.Kind, e.Err)
}

func (e *ReplayError) Unwrap() error { return e.Err }

// ProgrammeState is a programme as the ledger currently has it: the first
// declaration as amended by every correction since.
type ProgrammeState struct {
	ID            string  `json:"id"`
	Scheme        Scheme  `json:"scheme"`
	Qualification string  `json:"qualification"`
	FundingRef    string  `json:"fundingRef"`
	DeclaredOn    Date    `json:"declaredOn"`
	DeclaredSeq   int     `json:"declaredSeq"`
	AmendedSeq    int     `json:"amendedSeq,omitempty"`
	RequiredHours Minutes `json:"requiredMinutes"`
	// HoursBasis is the provider's own note of where the required hours came
	// from — normally the promulgated Training Regulation for the
	// qualification. This tool ships no hours figure for any qualification
	// and cannot check this one.
	HoursBasis string `json:"hoursBasis"`
	// HoursConfirmed is the provider saying they have checked the required
	// hours against that document. Until it is true, every verdict this tool
	// gives about training hours is marked unconfirmed, and the packet stays
	// a draft for that reason as well as for the layout.
	HoursConfirmed bool `json:"hoursConfirmed"`
	// TrainingCost is the training cost per scholar for this qualification,
	// as the provider read it from their own Schedule of Costs row. This tool
	// ships no rate for any qualification and cannot check this one. Nought
	// means the provider has not entered it, and no claimable figure is given
	// without it.
	TrainingCost Centavos `json:"trainingCostCentavos"`
	// Documents are programme-level document references — the billing
	// statement, the report exported from T2MIS or BSRS. This tool records
	// the reference and holds no document.
	Documents []OutcomeRecord `json:"documents"`
}

// OutcomeRecord is one outcome document a scholar has, by reference.
type OutcomeRecord struct {
	Seq       int    `json:"seq"`
	Kind      string `json:"kind"`
	Reference string `json:"reference"`
	On        Date   `json:"on"`
}

// ScholarState is a scholar as the ledger currently has it, with their
// training time replayed from their attendance entries.
type ScholarState struct {
	ID          string `json:"id"`
	ProgrammeID string `json:"programmeId"`
	// Name, Address and Identifier are personal data. They are held in the
	// local data file and nowhere else, they are never written to a log line,
	// and they never appear in the name of an exported file.
	Name           string `json:"name"`
	Address        string `json:"address"`
	IdentifierKind string `json:"identifierKind"`
	Identifier     string `json:"identifier"`

	EnrolledOn  Date `json:"enrolledOn"`
	EnrolledSeq int  `json:"enrolledSeq"`

	Withdrawn      bool   `json:"withdrawn"`
	WithdrawnOn    Date   `json:"withdrawnOn"`
	WithdrawReason string `json:"withdrawReason,omitempty"`
	WithdrawnSeq   int    `json:"withdrawnSeq,omitempty"`

	// Sessions is the number of attendance entries that still count, and
	// Trained is their total. Zero sessions is NOT zero hours satisfied: it
	// means no training time has been recorded at all, and every verdict in
	// this tool says so in those words.
	Sessions     int     `json:"sessions"`
	Trained      Minutes `json:"trainedMinutes"`
	FirstSession Date    `json:"firstSession"`
	LastSession  Date    `json:"lastSession"`
	// SessionsWithRef is how many of those sessions name the attendance sheet
	// they were taken from. A session total with no sheet behind it is a
	// figure nobody can check against anything.
	SessionsWithRef int `json:"sessionsWithRef"`

	Outcomes []OutcomeRecord `json:"outcomes"`
}

// ReceiptRecord is one receipt liquidating part or all of a disbursement.
type ReceiptRecord struct {
	Seq         int      `json:"seq"`
	ReceiptRef  string   `json:"receiptRef"`
	Amount      Centavos `json:"centavos"`
	On          Date     `json:"on"`
	Payee       string   `json:"payee,omitempty"`
	Particulars string   `json:"particulars,omitempty"`
}

// ReturnRecord is one return of an unexpended balance.
type ReturnRecord struct {
	Seq        int      `json:"seq"`
	Amount     Centavos `json:"centavos"`
	On         Date     `json:"on"`
	ReceiptRef string   `json:"receiptRef,omitempty"`
	Note       string   `json:"particulars,omitempty"`
}

// DisbursementState is money released to the provider and what has become of
// it. Liquidated and Returned are sums of the entries that still count;
// Balance is arithmetic on those, never a stored figure.
type DisbursementState struct {
	Ref         string   `json:"ref"`
	ProgrammeID string   `json:"programmeId"`
	ScholarID   string   `json:"scholarId,omitempty"`
	Amount      Centavos `json:"centavos"`
	ReleasedOn  Date     `json:"releasedOn"`
	Payee       string   `json:"payee,omitempty"`
	Particulars string   `json:"particulars,omitempty"`
	Seq         int      `json:"seq"`

	Liquidated Centavos        `json:"liquidated"`
	Returned   Centavos        `json:"returned"`
	Receipts   []ReceiptRecord `json:"receipts"`
	Returns    []ReturnRecord  `json:"returns"`
}

// Balance is what is still to be accounted for: released, less liquidated,
// less returned. Integer subtraction on centavos; nothing is rounded and
// nothing is stored.
func (d *DisbursementState) Balance() Centavos { return d.Amount - d.Liquidated - d.Returned }

// Settled reports whether every centavo released has been either liquidated
// by a receipt or returned.
func (d *DisbursementState) Settled() bool { return d.Balance() == 0 }

// View is the replayed state of the whole ledger.
type View struct {
	Programmes    map[string]*ProgrammeState    `json:"programmes"`
	Scholars      map[string]*ScholarState      `json:"scholars"`
	Disbursements map[string]*DisbursementState `json:"disbursements"`
	// Superseded maps a superseded entry to the entry that superseded it.
	Superseded map[int]int `json:"superseded"`

	// receipts maps every receipt reference used anywhere in the ledger to
	// the entry that used it. A receipt may be claimed exactly once.
	receipts map[string]int
	// kinds and targets remember what each entry of the file was and what it
	// was about, so a correction can be checked against the entry it names
	// even though that entry no longer counts towards anything.
	kinds   map[int]Kind
	targets map[int]string
}

// ProgrammeIDs lists programmes in a stable order.
func (v *View) ProgrammeIDs() []string { return sortedKeys(v.Programmes) }

// ScholarsOf lists the scholars enrolled in one programme, in enrolment
// order, with their own identifier breaking a tie.
func (v *View) ScholarsOf(programmeID string) []*ScholarState {
	out := []*ScholarState{}
	for _, id := range sortedKeys(v.Scholars) {
		if v.Scholars[id].ProgrammeID == programmeID {
			out = append(out, v.Scholars[id])
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].EnrolledSeq < out[b].EnrolledSeq })
	return out
}

// DisbursementsOf lists the disbursements against one programme in the order
// they were released.
func (v *View) DisbursementsOf(programmeID string) []*DisbursementState {
	out := []*DisbursementState{}
	for _, ref := range sortedKeys(v.Disbursements) {
		if v.Disbursements[ref].ProgrammeID == programmeID {
			out = append(out, v.Disbursements[ref])
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Seq < out[b].Seq })
	return out
}

// View replays the ledger. It returns a *ReplayError naming the first entry
// that does not hold up.
func (r *Register) View() (*View, error) {
	view := &View{
		Programmes:    map[string]*ProgrammeState{},
		Scholars:      map[string]*ScholarState{},
		Disbursements: map[string]*DisbursementState{},
		Superseded:    r.Superseded(),
		receipts:      map[string]int{},
		kinds:         map[int]Kind{},
		targets:       map[int]string{},
	}
	for _, entry := range r.Entries {
		view.kinds[entry.Seq] = entry.Kind
		view.targets[entry.Seq] = entry.target()
	}
	// First every correction in the file is checked against the entry it
	// names, in file order. This pass does not depend on any replayed state,
	// and it is what stops a correction of an entry that is not there from
	// being quietly skipped by the pass below.
	for _, entry := range r.Entries {
		if err := view.checkSupersedes(entry); err != nil {
			return nil, &ReplayError{Seq: entry.Seq, Kind: entry.Kind, Err: err}
		}
	}
	// Then the entries that still count are folded in, each at the place of
	// the entry it corrects, so that what came after a corrected entry still
	// has the thing it referred to.
	for _, entry := range r.effective() {
		if err := view.validate(entry); err != nil {
			return nil, &ReplayError{Seq: entry.Seq, Kind: entry.Kind, Err: err}
		}
		view.apply(entry)
	}
	return view, nil
}

// apply folds one entry into the view. It assumes validate has passed.
func (v *View) apply(e Entry) {
	switch e.Kind {
	case KindProgramme:
		state, known := v.Programmes[e.ProgrammeID]
		if !known {
			state = &ProgrammeState{
				ID: e.ProgrammeID, DeclaredOn: e.EventDate, DeclaredSeq: e.Seq,
				Documents: []OutcomeRecord{},
			}
			v.Programmes[e.ProgrammeID] = state
		} else {
			state.AmendedSeq = e.Seq
		}
		state.Scheme = e.Scheme
		state.Qualification = e.Qualification
		state.RequiredHours = e.RequiredMinutes
		state.HoursBasis = e.HoursBasis
		state.HoursConfirmed = e.HoursConfirmed
		state.TrainingCost = e.Centavos
		state.FundingRef = e.FundingRef

	case KindEnrolment:
		v.Scholars[e.ScholarID] = &ScholarState{
			ID:             e.ScholarID,
			ProgrammeID:    e.ProgrammeID,
			Name:           e.ScholarName,
			Address:        e.Address,
			IdentifierKind: e.IdentifierKind,
			Identifier:     e.Identifier,
			EnrolledOn:     e.EventDate,
			EnrolledSeq:    e.Seq,
			Outcomes:       []OutcomeRecord{},
		}

	case KindWithdrawal:
		if scholar := v.Scholars[e.ScholarID]; scholar != nil {
			scholar.Withdrawn = true
			scholar.WithdrawnOn = e.EventDate
			scholar.WithdrawReason = e.Reason
			scholar.WithdrawnSeq = e.Seq
		}

	case KindAttendance:
		if scholar := v.Scholars[e.ScholarID]; scholar != nil {
			scholar.Sessions++
			scholar.Trained += e.Minutes
			if e.AttendanceRef != "" {
				scholar.SessionsWithRef++
			}
			if scholar.FirstSession.Zero() || e.EventDate.Before(scholar.FirstSession) {
				scholar.FirstSession = e.EventDate
			}
			if e.EventDate.After(scholar.LastSession) {
				scholar.LastSession = e.EventDate
			}
		}

	case KindDisbursement:
		v.Disbursements[e.DisbursementRef] = &DisbursementState{
			Ref:         e.DisbursementRef,
			ProgrammeID: e.ProgrammeID,
			ScholarID:   e.ScholarID,
			Amount:      e.Centavos,
			ReleasedOn:  e.EventDate,
			Payee:       e.Payee,
			Particulars: e.Particulars,
			Seq:         e.Seq,
			Receipts:    []ReceiptRecord{},
			Returns:     []ReturnRecord{},
		}

	case KindLiquidation:
		v.receipts[e.ReceiptRef] = e.Seq
		if disbursement := v.Disbursements[e.DisbursementRef]; disbursement != nil {
			disbursement.Liquidated += e.Centavos
			disbursement.Receipts = append(disbursement.Receipts, ReceiptRecord{
				Seq: e.Seq, ReceiptRef: e.ReceiptRef, Amount: e.Centavos,
				On: e.EventDate, Payee: e.Payee, Particulars: e.Particulars,
			})
		}

	case KindReturn:
		if e.ReceiptRef != "" {
			v.receipts[e.ReceiptRef] = e.Seq
		}
		if disbursement := v.Disbursements[e.DisbursementRef]; disbursement != nil {
			disbursement.Returned += e.Centavos
			disbursement.Returns = append(disbursement.Returns, ReturnRecord{
				Seq: e.Seq, Amount: e.Centavos, On: e.EventDate,
				ReceiptRef: e.ReceiptRef, Note: e.Particulars,
			})
		}

	case KindOutcome:
		record := OutcomeRecord{Seq: e.Seq, Kind: e.OutcomeKind, Reference: e.OutcomeRef, On: e.EventDate}
		if e.ScholarID == "" {
			if programme := v.Programmes[e.ProgrammeID]; programme != nil {
				programme.Documents = append(programme.Documents, record)
			}
			return
		}
		if scholar := v.Scholars[e.ScholarID]; scholar != nil {
			scholar.Outcomes = append(scholar.Outcomes, record)
		}

	case KindVoid:
		// A void contributes nothing of its own; its whole effect is that the
		// entry it names stops counting, which Superseded already records.
	}
}

// validate checks one entry against the state built from the entries before
// it. The same function runs for a proposed entry and for every entry of a
// loaded file, so a file edited behind the tool's back is caught by the rules
// the tool itself enforces.
func (v *View) validate(e Entry) error {
	if e.Seq < 1 {
		return fmt.Errorf("an entry must have a sequence number")
	}
	if e.RecordedAt.IsZero() {
		return fmt.Errorf("an entry must record when it was written")
	}
	if err := v.checkSupersedes(e); err != nil {
		return err
	}
	switch e.Kind {
	case KindProgramme:
		return v.validateProgramme(e)
	case KindEnrolment:
		return v.validateEnrolment(e)
	case KindWithdrawal:
		return v.validateWithdrawal(e)
	case KindAttendance:
		return v.validateAttendance(e)
	case KindDisbursement:
		return v.validateDisbursement(e)
	case KindLiquidation:
		return v.validateLiquidation(e)
	case KindReturn:
		return v.validateReturn(e)
	case KindOutcome:
		return v.validateOutcome(e)
	case KindVoid:
		if e.Supersedes == 0 {
			return fmt.Errorf("a void has to name the entry it voids")
		}
		return nil
	}
	return fmt.Errorf("%q is not a kind of entry this tool knows", e.Kind)
}

func (v *View) checkSupersedes(e Entry) error {
	if e.Supersedes == 0 {
		if e.Kind != KindWithdrawal && e.Reason != "" && e.Kind != KindVoid {
			// A reason belongs to a correction, a void or a withdrawal. On
			// anything else it would read as part of the record without
			// being part of it.
			return fmt.Errorf("a reason can only be given on a correction, a void or a withdrawal")
		}
		return nil
	}
	if e.Supersedes >= e.Seq {
		return fmt.Errorf("entry %d cannot supersede entry %d: an entry can only correct one that came before it", e.Seq, e.Supersedes)
	}
	targetKind, exists := v.kinds[e.Supersedes]
	if !exists {
		return fmt.Errorf("there is no entry %d to supersede", e.Supersedes)
	}
	if targetKind == KindVoid {
		return fmt.Errorf("entry %d is itself a void and cannot be superseded", e.Supersedes)
	}
	if e.Kind != KindVoid {
		if targetKind != e.Kind {
			return fmt.Errorf("entry %d records %q, so it cannot be corrected by an entry that records %q — void it instead and append the right entry",
				e.Supersedes, targetKind.Label(), e.Kind.Label())
		}
		if was, mine := v.targets[e.Supersedes], e.target(); was != mine {
			return fmt.Errorf("entry %d is about %s and this correction is about %s; a correction amends one record, so void entry %d and append a fresh entry instead",
				e.Supersedes, was, mine, e.Supersedes)
		}
	}
	if by, already := v.Superseded[e.Supersedes]; already && by != e.Seq {
		return fmt.Errorf("entry %d has already been superseded by entry %d; correct entry %d instead", e.Supersedes, by, by)
	}
	if e.Reason == "" {
		return fmt.Errorf("a correction has to say why it was made; that reason is part of the record")
	}
	return nil
}

func (v *View) validateProgramme(e Entry) error {
	if e.ProgrammeID == "" {
		return fmt.Errorf("a programme needs your own reference for it, such as a batch or project code")
	}
	if _, err := ParseScheme(string(e.Scheme)); err != nil {
		return err
	}
	if e.Qualification == "" {
		return fmt.Errorf("a programme needs the qualification it trains for, written as it appears on your registration")
	}
	if e.RequiredMinutes < 0 || e.RequiredMinutes > MaxRequiredMinutes {
		return fmt.Errorf("the required training time has to be between nought and %s", Minutes(MaxRequiredMinutes))
	}
	if e.EventDate.Zero() {
		return fmt.Errorf("a programme needs the date it starts")
	}
	// The amount on a programme entry is the training cost per scholar for
	// the qualification, as the provider read it from their own Schedule of
	// Costs row. This tool ships no rate for any qualification.
	if e.Centavos < 0 || e.Centavos > Centavos(MaxCentavos) {
		return fmt.Errorf("the training cost per scholar has to be between nought and %s", Centavos(MaxCentavos))
	}
	if e.ScholarID != "" || e.Minutes != 0 || e.ReceiptRef != "" || e.DisbursementRef != "" {
		return fmt.Errorf("a programme entry cannot carry a scholar, a session or a receipt")
	}
	if _, known := v.Programmes[e.ProgrammeID]; e.Supersedes == 0 && known {
		return fmt.Errorf("programme %q is already in this ledger; amend it with a correction that supersedes the entry that declared it, rather than declaring it twice", e.ProgrammeID)
	}
	return nil
}

func (v *View) validateEnrolment(e Entry) error {
	if e.ProgrammeID == "" || e.ScholarID == "" {
		return fmt.Errorf("an enrolment needs a programme and your own reference for the scholar")
	}
	if _, known := v.Programmes[e.ProgrammeID]; !known {
		return fmt.Errorf("programme %q is not in this ledger; declare the programme before enrolling anybody in it", e.ProgrammeID)
	}
	if e.ScholarName == "" {
		return fmt.Errorf("an enrolment needs the scholar's name as it appears on their own documents")
	}
	if e.EventDate.Zero() {
		return fmt.Errorf("an enrolment needs the date the scholar was enrolled")
	}
	if e.Centavos != 0 || e.Minutes != 0 || e.ReceiptRef != "" {
		return fmt.Errorf("an enrolment entry cannot carry an amount, a session or a receipt")
	}
	if existing, known := v.Scholars[e.ScholarID]; e.Supersedes == 0 && known {
		return fmt.Errorf("scholar %q is already enrolled in programme %q (entry %d); correct that entry rather than enrolling them again",
			e.ScholarID, existing.ProgrammeID, existing.EnrolledSeq)
	}
	return nil
}

func (v *View) validateWithdrawal(e Entry) error {
	scholar, known := v.Scholars[e.ScholarID]
	if !known {
		return fmt.Errorf("scholar %q is not enrolled in this ledger", e.ScholarID)
	}
	if e.EventDate.Zero() {
		return fmt.Errorf("a withdrawal needs the date the scholar stopped training")
	}
	if e.Reason == "" {
		return fmt.Errorf("a withdrawal needs its reason; a liquidation has to account for why a scholar did not finish")
	}
	if e.Centavos != 0 || e.Minutes != 0 || e.ReceiptRef != "" {
		return fmt.Errorf("a withdrawal entry cannot carry an amount, a session or a receipt")
	}
	if e.Supersedes == 0 && scholar.Withdrawn {
		return fmt.Errorf("scholar %q already withdrew on %s (entry %d)", e.ScholarID, scholar.WithdrawnOn, scholar.WithdrawnSeq)
	}
	if scholar.Sessions > 0 && scholar.LastSession.After(e.EventDate) {
		return fmt.Errorf("scholar %q has a session recorded on %s, after the withdrawal date of %s; correct the session or the withdrawal date, because a scholar cannot attend training after they stopped",
			e.ScholarID, scholar.LastSession, e.EventDate)
	}
	return nil
}

func (v *View) validateAttendance(e Entry) error {
	scholar, known := v.Scholars[e.ScholarID]
	if !known {
		return fmt.Errorf("scholar %q is not enrolled in this ledger; a session can only be recorded against an enrolled scholar", e.ScholarID)
	}
	if e.Minutes <= 0 {
		return fmt.Errorf("a session needs its length; a session of no time is not a session, and if the scholar was absent you record nothing rather than nought")
	}
	if e.Minutes > MaxSessionMinutes {
		return fmt.Errorf("a single session cannot be longer than %s; if you meant hours, write them as hours", Minutes(MaxSessionMinutes))
	}
	if e.EventDate.Zero() {
		return fmt.Errorf("a session needs the date it was held")
	}
	if e.Centavos != 0 || e.ReceiptRef != "" {
		return fmt.Errorf("a session entry cannot carry an amount or a receipt")
	}
	if e.EventDate.Before(scholar.EnrolledOn) {
		return fmt.Errorf("scholar %q was enrolled on %s, so a session on %s is before they joined; correct the enrolment date if that is what is wrong",
			e.ScholarID, scholar.EnrolledOn, e.EventDate)
	}
	if scholar.Withdrawn && e.EventDate.After(scholar.WithdrawnOn) {
		return fmt.Errorf("scholar %q withdrew on %s, so a session on %s cannot be recorded against them",
			e.ScholarID, scholar.WithdrawnOn, e.EventDate)
	}
	return nil
}

func (v *View) validateDisbursement(e Entry) error {
	if e.DisbursementRef == "" {
		return fmt.Errorf("a disbursement needs its own reference — the cheque, the advice, or whatever your funding document calls it")
	}
	if _, known := v.Programmes[e.ProgrammeID]; !known {
		return fmt.Errorf("programme %q is not in this ledger; funds are released against a programme", e.ProgrammeID)
	}
	if e.Centavos <= 0 {
		return fmt.Errorf("a disbursement needs an amount greater than nought, in pesos and centavos")
	}
	if e.Centavos > Centavos(MaxCentavos) {
		return fmt.Errorf("that amount is larger than this tool accepts (the cap is %s)", Centavos(MaxCentavos))
	}
	if e.EventDate.Zero() {
		return fmt.Errorf("a disbursement needs the date the funds were released")
	}
	if e.Minutes != 0 || e.ReceiptRef != "" {
		return fmt.Errorf("a disbursement entry cannot carry a session or a receipt; a receipt liquidates a disbursement and is its own entry")
	}
	if e.ScholarID != "" {
		scholar, known := v.Scholars[e.ScholarID]
		if !known {
			return fmt.Errorf("scholar %q is not enrolled in this ledger", e.ScholarID)
		}
		if scholar.ProgrammeID != e.ProgrammeID {
			return fmt.Errorf("scholar %q is enrolled in programme %q, not %q", e.ScholarID, scholar.ProgrammeID, e.ProgrammeID)
		}
	}
	// A correction that cut the amount below what has already been liquidated
	// against it is refused too, but not here: the replay folds the
	// correction in at the original's place and then reaches the receipt that
	// no longer fits, which refuses it with the figures named. Checking it
	// twice would mean two rules to keep in step.
	if existing, known := v.Disbursements[e.DisbursementRef]; e.Supersedes == 0 && known {
		return fmt.Errorf("disbursement %q is already in this ledger (entry %d); a second release of funds needs its own reference",
			e.DisbursementRef, existing.Seq)
	}
	return nil
}

func (v *View) validateLiquidation(e Entry) error {
	if e.ReceiptRef == "" {
		return fmt.Errorf("a liquidation needs the number on the official receipt or invoice it is supported by")
	}
	if e.Centavos <= 0 {
		return fmt.Errorf("a liquidation needs an amount greater than nought, in pesos and centavos")
	}
	if e.Centavos > Centavos(MaxCentavos) {
		return fmt.Errorf("that amount is larger than this tool accepts (the cap is %s)", Centavos(MaxCentavos))
	}
	if e.EventDate.Zero() {
		return fmt.Errorf("a liquidation needs the date on the receipt")
	}
	if e.Minutes != 0 || e.ScholarID != "" {
		return fmt.Errorf("a liquidation entry cannot carry a session or a scholar; it liquidates a disbursement, and the disbursement says who it was for")
	}
	disbursement, known := v.Disbursements[e.DisbursementRef]
	if !known {
		return fmt.Errorf("there is no disbursement %q in this ledger to liquidate; record the release of the funds before the receipts that account for them", e.DisbursementRef)
	}
	// One receipt, one claim. The same receipt presented twice — against this
	// disbursement or against any other — is the thing a liquidation review
	// looks for first, and this tool refuses it outright.
	if seq, used := v.receipts[e.ReceiptRef]; used && seq != e.Seq {
		return fmt.Errorf("receipt %q has already been liquidated by entry %d. A receipt can only be claimed once. If that entry is wrong, correct or void it; do not claim the receipt again",
			e.ReceiptRef, seq)
	}
	accounted := disbursement.Liquidated + disbursement.Returned
	if accounted+e.Centavos > disbursement.Amount {
		excess := accounted + e.Centavos - disbursement.Amount
		return fmt.Errorf("disbursement %q released %s. %s has already been liquidated and %s returned, leaving %s to account for; receipt %q for %s is %s more than that. A liquidation cannot exceed the funds released, so record the excess against the disbursement it actually belongs to, or against none at all",
			e.DisbursementRef, disbursement.Amount, disbursement.Liquidated, disbursement.Returned,
			disbursement.Balance(), e.ReceiptRef, e.Centavos, excess)
	}
	return nil
}

func (v *View) validateReturn(e Entry) error {
	if e.Centavos <= 0 {
		return fmt.Errorf("a return needs an amount greater than nought, in pesos and centavos")
	}
	if e.Centavos > Centavos(MaxCentavos) {
		return fmt.Errorf("that amount is larger than this tool accepts (the cap is %s)", Centavos(MaxCentavos))
	}
	if e.EventDate.Zero() {
		return fmt.Errorf("a return needs the date the money went back")
	}
	if e.Minutes != 0 || e.ScholarID != "" {
		return fmt.Errorf("a return entry cannot carry a session or a scholar")
	}
	disbursement, known := v.Disbursements[e.DisbursementRef]
	if !known {
		return fmt.Errorf("there is no disbursement %q in this ledger to return anything against", e.DisbursementRef)
	}
	if e.ReceiptRef != "" {
		if seq, used := v.receipts[e.ReceiptRef]; used && seq != e.Seq {
			return fmt.Errorf("reference %q has already been used by entry %d", e.ReceiptRef, seq)
		}
	}
	accounted := disbursement.Liquidated + disbursement.Returned
	if accounted+e.Centavos > disbursement.Amount {
		excess := accounted + e.Centavos - disbursement.Amount
		return fmt.Errorf("disbursement %q released %s and has %s still to account for; returning %s is %s more than was ever outstanding",
			e.DisbursementRef, disbursement.Amount, disbursement.Balance(), e.Centavos, excess)
	}
	return nil
}

func (v *View) validateOutcome(e Entry) error {
	// An outcome with no scholar is a programme-level document: the billing
	// statement, or the trainee report exported from TESDA's own system.
	if e.ScholarID == "" {
		if _, known := v.Programmes[e.ProgrammeID]; !known {
			return fmt.Errorf("a document with no scholar against it is recorded against a programme, and programme %q is not in this ledger", e.ProgrammeID)
		}
	} else if _, known := v.Scholars[e.ScholarID]; !known {
		return fmt.Errorf("scholar %q is not enrolled in this ledger", e.ScholarID)
	}
	found := false
	for _, kind := range OutcomeKinds {
		if kind == e.OutcomeKind {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("%q is not an outcome this tool records; it is one of %v", e.OutcomeKind, OutcomeKinds)
	}
	if isProgrammeOutcome(e.OutcomeKind) != (e.ScholarID == "") {
		if e.ScholarID == "" {
			return fmt.Errorf("%q is recorded against a scholar, so it needs one", e.OutcomeKind)
		}
		return fmt.Errorf("%q belongs to the programme, not to one scholar; record it against the programme with no scholar", e.OutcomeKind)
	}
	if e.OutcomeRef == "" {
		return fmt.Errorf("an outcome needs the reference of the document that evidences it — this tool records that the document exists and where it is, and holds no document itself")
	}
	if e.EventDate.Zero() {
		return fmt.Errorf("an outcome needs the date on the document")
	}
	if e.Centavos != 0 || e.Minutes != 0 || e.ReceiptRef != "" {
		return fmt.Errorf("an outcome entry cannot carry an amount, a session or a receipt")
	}
	return nil
}
