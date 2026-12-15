package scholarship

import "fmt"

// This file decides whether a liquidation packet is complete, and says what is
// missing when it is not.
//
// Two rules govern everything here.
//
// The first: an incomplete packet fails loudly. There is no path through this
// code that produces a packet which reads as complete while a receipt, a
// training record or an outcome document is absent. Nothing absent is ever
// reported as a zero: a scholar with no attendance entries has NO TRAINING
// HOURS RECORDED, which is a missing record, and never "0 h 00 m of 268 h",
// which would read as a scholar who simply attended nothing. A programme with
// no disbursements recorded has nothing to liquidate, and says so, rather than
// reporting a tidy nil balance.
//
// The second: every verdict names the rule it came from, and says whether
// that rule has been confirmed. The required training hours are the
// provider's own figure from the Training Regulation for the qualification;
// this tool ships none and can check none, so until the provider says they
// have confirmed theirs, every hours verdict is marked unconfirmed and the
// packet stays a draft.

// ownLayout is the source line for a requirement that is this tool's own
// choice rather than anybody else's rule. There is nothing outside the tool
// to confirm it against, which is exactly why the layout notice has to travel
// with it.
const ownLayout = "This tool's own packet layout, not a prescribed one — see the layout notice."

// Status is what a check found.
type Status string

// The statuses a check can return. "missing" and "not-set" both mean this
// tool does not have the information, and they are never shown as a figure of
// nought.
const (
	StatusPresent Status = "present"
	StatusMissing Status = "missing"
	StatusShort   Status = "short"
	StatusExcess  Status = "excess"
	StatusNotSet  Status = "not-set"
	StatusNoted   Status = "noted"
)

// Blocking reports whether this status stops the packet being complete.
func (s Status) Blocking() bool {
	switch s {
	case StatusPresent, StatusNoted:
		return false
	}
	return true
}

// Check is one requirement of the packet, what the ledger holds against it,
// and the rule the verdict came from.
type Check struct {
	Item   string `json:"item"`
	Status Status `json:"status"`
	// Found is what the ledger actually holds, in words.
	Found string `json:"found"`
	// Requirement is the rule this verdict came from, written out. A verdict
	// without its rule is not a verdict a provider can act on or argue with.
	Requirement string `json:"requirement"`
	// Source is where the rule itself comes from.
	Source string `json:"source"`
	// Confirmed is whether the rule behind this verdict is settled.
	//
	// It is true for a requirement that is this tool's own layout choice —
	// there is nothing outside the tool to check it against, and the source
	// line says so. It is false while a figure that came from somewhere else
	// has not been checked by the provider against the document it came from:
	// the programme's required training time, and the attendance bands and
	// document list read out of the Omnibus Guidelines. Those two are the
	// only places the warning means anything, which is why it is not shown
	// everywhere.
	Confirmed bool `json:"confirmed"`
	// Entries are the ledger entries this check read, so every line of the
	// packet can be traced back to the entry it came from.
	Entries []int `json:"entries"`
}

// Blocking reports whether this check stops the packet being complete.
func (c Check) Blocking() bool { return c.Status.Blocking() }

// ScholarPacket is one scholar's part of the packet.
type ScholarPacket struct {
	ScholarID string `json:"scholarId"`
	// Name, Address and Identifier are personal data, present here because
	// the packet is a document about these people. They go to the local
	// interface and into a file the provider saves themselves; this tool
	// sends them nowhere.
	Name           string `json:"name"`
	Address        string `json:"address"`
	IdentifierKind string `json:"identifierKind"`
	Identifier     string `json:"identifier"`

	// Disposition is what became of this scholar, in words: still in
	// training, withdrew on a date, or finished.
	Disposition string `json:"disposition"`
	Withdrawn   bool   `json:"withdrawn"`

	EnrolledOn   Date    `json:"enrolledOn"`
	Trained      Minutes `json:"trainedMinutes"`
	Sessions     int     `json:"sessions"`
	FirstSession Date    `json:"firstSession"`
	LastSession  Date    `json:"lastSession"`
	// PercentOfRequired is floored to a whole per cent and is decoration. No
	// verdict in this tool is taken from it; the comparisons are made in
	// whole minutes.
	PercentOfRequired int `json:"percentOfRequired"`

	Outcomes []OutcomeRecord `json:"outcomes"`

	// Band is the attendance band this scholar falls in, and Claimable is
	// what that band makes of the programme's training cost. Both are empty
	// until the provider has entered the required hours and the training
	// cost, and both are marked unconfirmed until the provider has confirmed
	// the bands against their own current Omnibus Guidelines.
	Band         string   `json:"band"`
	Claimable    Centavos `json:"claimableCentavos"`
	HasClaimable bool     `json:"hasClaimable"`

	Checks   []Check  `json:"checks"`
	Missing  []string `json:"missing"`
	Complete bool     `json:"complete"`
}

// BandFor finds the attendance band a percentage falls in. The bands start at
// nought, so every percentage falls in one; the highest band whose threshold
// the percentage reaches is the one that applies.
func BandFor(bands []AttendanceBand, percent int) (AttendanceBand, bool) {
	var found AttendanceBand
	ok := false
	for _, band := range bands {
		if percent >= band.MinPercent {
			found, ok = band, true
		}
	}
	return found, ok
}

// Claim works out the claimable share of a training cost for an attendance
// band. The division is floored, so the figure is never larger than the exact
// share — a claim rounded up is a claim partly disallowed.
func Claim(cost Centavos, band AttendanceBand) Centavos {
	if cost <= 0 || band.ClaimPercent <= 0 {
		return 0
	}
	if band.ClaimPercent >= 100 {
		return cost
	}
	return Centavos(int64(cost) * int64(band.ClaimPercent) / 100)
}

// FundTotals are the money figures for the packet, every one of them replayed
// from the ledger rather than stored.
type FundTotals struct {
	Released    Centavos `json:"released"`
	Liquidated  Centavos `json:"liquidated"`
	Returned    Centavos `json:"returned"`
	Outstanding Centavos `json:"outstanding"`
	Receipts    int      `json:"receipts"`
}

// Packet is the assembled liquidation packet for one programme, or the reason
// it cannot be assembled.
type Packet struct {
	// Layout names the layout this packet is laid out in, and whether that
	// layout is a prescribed one. It is not.
	Layout       string `json:"layout"`
	LayoutNotice string `json:"layoutNotice"`
	Prescribed   bool   `json:"prescribed"`

	AsOf     Date           `json:"asOf"`
	Provider Provider       `json:"provider"`
	Prog     ProgrammeState `json:"programme"`
	// Params are the figures this packet was assessed against, carried on the
	// packet so that a packet printed today still says what it was measured
	// by when the bands are reissued next year.
	Params Params `json:"params"`

	Scholars []ScholarPacket      `json:"scholars"`
	Funds    []*DisbursementState `json:"funds"`
	Totals   FundTotals           `json:"totals"`
	// Claimable is the sum of the per-scholar claimable shares, where the
	// provider has entered a training cost. It is what the attendance bands
	// make of the programme, and it is NOT a figure to bill from without
	// confirming the bands first.
	Claimable    Centavos `json:"claimableCentavos"`
	HasClaimable bool     `json:"hasClaimable"`
	// Documents are the programme-level document references — the billing
	// statement and the report exported from TESDA's own system.
	Documents []OutcomeRecord `json:"documents"`

	// Checks are the programme-level requirements.
	Checks []Check `json:"checks"`

	// Complete is true only when every check on the programme and on every
	// scholar is satisfied. It is never true with anything in Blocking.
	Complete bool `json:"complete"`
	// Blocking lists, in words, everything that stops this packet being
	// submitted. It is what the interface shows first.
	Blocking []string `json:"blocking"`
	// Draft is always true, and DraftReasons says why. This tool cannot
	// produce a packet that is not a draft, because it cannot confirm the
	// layout against a prescribed form it could not source.
	Draft        bool     `json:"draft"`
	DraftReasons []string `json:"draftReasons"`
	// Rounding is printed on the packet so that whoever reads it knows what
	// arithmetic produced the figures.
	Rounding string `json:"rounding"`
}

// Assemble works out the state of the liquidation packet for one programme.
// It always returns a packet: the packet is the answer whether or not it can
// be submitted, and when it cannot, Blocking says why in the provider's own
// terms. It returns an error only when the programme is not in the ledger at
// all, which is a different thing from an incomplete packet and is reported
// differently.
func (r *Register) Assemble(programmeID string, asOf Date) (*Packet, error) {
	view, err := r.View()
	if err != nil {
		return nil, err
	}
	programme, known := view.Programmes[programmeID]
	if !known {
		return nil, fmt.Errorf("programme %q is not in this ledger, so there is no packet to assemble for it", programmeID)
	}

	packet := &Packet{
		Layout:       LayoutName,
		LayoutNotice: LayoutNotice,
		Prescribed:   LayoutIsPrescribed,
		AsOf:         asOf,
		Provider:     r.Provider,
		Prog:         *programme,
		Params:       r.Params,
		Scholars:     []ScholarPacket{},
		Funds:        []*DisbursementState{},
		Documents:    programme.Documents,
		Checks:       []Check{},
		Blocking:     []string{},
		Draft:        true,
		DraftReasons: []string{},
		Rounding:     RoundingStatement,
	}
	if packet.Documents == nil {
		packet.Documents = []OutcomeRecord{}
	}

	packet.checkProvider()
	packet.checkProgramme()
	packet.buildScholars(view)
	packet.checkDocuments(view)
	packet.buildFunds(view)
	packet.finish()
	return packet, nil
}

// checkProvider makes sure the packet knows who is submitting it. A packet
// with no provider on it is not a packet.
func (p *Packet) checkProvider() {
	found := "no provider name has been entered"
	status := StatusMissing
	if p.Provider.Name != "" {
		found = p.Provider.Name
		status = StatusPresent
	}
	p.Checks = append(p.Checks, Check{
		Item:        "Provider",
		Status:      status,
		Found:       found,
		Requirement: "The packet has to name the TVET provider submitting it.",
		Source:      ownLayout,
		Confirmed:   true,
	})

	found = "no provider reference has been entered"
	status = StatusMissing
	if p.Provider.AccreditationRef != "" {
		found = p.Provider.AccreditationRef
		status = StatusPresent
	}
	p.Checks = append(p.Checks, Check{
		Item:   "Provider reference",
		Status: status,
		Found:  found,
		Requirement: "The packet carries the provider's own TESDA reference as the provider states it. " +
			"This tool does not know, look up or validate any accreditation or registration number.",
		Source:    ownLayout,
		Confirmed: true,
	})
}

// checkProgramme checks the programme's own parameters, the required training
// hours above all. A required-hours figure of nought is NOT nought hours
// required: it is a figure the provider has not entered, and no verdict about
// training hours can be given without it.
func (p *Packet) checkProgramme() {
	found := "no funding reference has been entered for this programme"
	status := StatusMissing
	if p.Prog.FundingRef != "" {
		found = p.Prog.FundingRef
		status = StatusPresent
	}
	p.Checks = append(p.Checks, Check{
		Item:   "Funding reference",
		Status: status,
		Found:  found,
		Requirement: "The packet carries the provider's own reference for the funding this programme " +
			"was delivered under, as it appears on the provider's funding document.",
		Source:    ownLayout,
		Confirmed: true,
		Entries:   []int{p.Prog.DeclaredSeq},
	})

	basis := p.Prog.HoursBasis
	if basis == "" {
		basis = "no basis recorded for this figure"
	}
	switch {
	case p.Prog.RequiredHours <= 0:
		p.Checks = append(p.Checks, Check{
			Item:   "Required training hours",
			Status: StatusNotSet,
			Found: "NOT SET — the required training time for this programme has not been entered, " +
				"so this tool can give no verdict at all about whether any scholar has trained enough. " +
				"This is not a finding that nought hours are required.",
			Requirement: "The required training time comes from the promulgated Training Regulation for " +
				"the qualification and differs for every qualification. This tool ships no figure for any " +
				"qualification: enter the hours your programme requires and record where you got them.",
			Source:    "Programme parameter, entered per programme",
			Confirmed: false,
			Entries:   []int{p.Prog.DeclaredSeq},
		})
	default:
		p.Checks = append(p.Checks, Check{
			Item:   "Required training hours",
			Status: StatusPresent,
			Found:  fmt.Sprintf("%s per scholar (basis: %s)", p.Prog.RequiredHours, basis),
			Requirement: fmt.Sprintf("Programme %q trains for %q and the provider has entered %s as its required training time.",
				p.Prog.ID, p.Prog.Qualification, p.Prog.RequiredHours),
			Source:    "Programme parameter, entered per programme — basis: " + basis,
			Confirmed: p.Prog.HoursConfirmed,
			Entries:   []int{p.Prog.DeclaredSeq},
		})
	}
}

// checkDocuments looks for the documents the Omnibus Guidelines name in the
// payment packet, which this tool does not produce and does not pretend to:
// the billing statement is the provider's own, and the trainee report comes
// out of TESDA's own system. What this tool holds is their references, and
// the record behind them.
func (p *Packet) checkDocuments(view *View) {
	held := map[string]OutcomeRecord{}
	for _, document := range p.Documents {
		held[document.Kind] = document
	}
	for _, kind := range ProgrammeOutcomeKinds {
		name := "Billing statement reference"
		produced := "The provider's own billing statement. This tool does not produce it; " +
			"it assembles the record behind it."
		if kind == "trainee-report" {
			name = "Trainee report reference (MIS-03 series / terminal report)"
			produced = "Exported from T2MIS or BSRS from the trainee profiles encoded there. " +
				"This tool cannot generate it and does not try."
		}
		document, found := held[kind]
		if !found {
			p.Checks = append(p.Checks, Check{
				Item:   name,
				Status: StatusMissing,
				Found:  "NOT RECORDED — no reference for this document has been entered against the programme.",
				Requirement: "The Omnibus Guidelines name this document in the payment packet. " + produced +
					" Record its reference here once you have it.",
				Source:    DocumentsSource,
				Confirmed: p.Params.BandsConfirmed,
			})
			continue
		}
		p.Checks = append(p.Checks, Check{
			Item:        name,
			Status:      StatusPresent,
			Found:       fmt.Sprintf("%s (%s)", document.Reference, document.On),
			Requirement: "The Omnibus Guidelines name this document in the payment packet. " + produced,
			Source:      DocumentsSource, Confirmed: p.Params.BandsConfirmed,
			Entries: []int{document.Seq},
		})
	}

	sessions, referenced := 0, 0
	for _, scholar := range view.ScholarsOf(p.Prog.ID) {
		sessions += scholar.Sessions
		referenced += scholar.SessionsWithRef
	}
	requirement := "Each session total in this tool names the attendance sheet it was taken from, " +
		"so that every hour claimed can be traced back to the sheet behind it. This tool is not an " +
		"attendance sheet and does not replace one."
	switch {
	case sessions == 0:
		// The per-scholar hours checks have already said this loudly. Saying
		// it again at programme level would bury them.
	case referenced == 0:
		p.Checks = append(p.Checks, Check{
			Item:   "Daily attendance sheets",
			Status: StatusMissing,
			Found: fmt.Sprintf("NONE REFERENCED — %d session(s) are recorded and not one names the attendance "+
				"sheet it came from, so no hour in this packet can be traced to a sheet.", sessions),
			Requirement: requirement, Source: DocumentsSource, Confirmed: p.Params.BandsConfirmed,
		})
	case referenced < sessions:
		p.Checks = append(p.Checks, Check{
			Item:   "Daily attendance sheets",
			Status: StatusNoted,
			Found: fmt.Sprintf("%d of %d session(s) name the sheet they came from; %d do not",
				referenced, sessions, sessions-referenced),
			Requirement: requirement, Source: DocumentsSource, Confirmed: p.Params.BandsConfirmed,
		})
	default:
		p.Checks = append(p.Checks, Check{
			Item:        "Daily attendance sheets",
			Status:      StatusPresent,
			Found:       fmt.Sprintf("all %d session(s) name the sheet they came from", sessions),
			Requirement: requirement, Source: DocumentsSource, Confirmed: p.Params.BandsConfirmed,
		})
	}
}

// buildScholars assembles each scholar's part of the packet.
func (p *Packet) buildScholars(view *View) {
	scholars := view.ScholarsOf(p.Prog.ID)
	if len(scholars) == 0 {
		p.Checks = append(p.Checks, Check{
			Item:   "Scholars enrolled",
			Status: StatusMissing,
			Found: "NO SCHOLARS ENROLLED — this programme has no enrolment entries, so there is no one " +
				"for the packet to be about. An empty scholar list is a missing record, not a complete packet.",
			Requirement: "A liquidation packet accounts for the scholars actually enrolled in the programme.",
			Source:      ownLayout, Confirmed: true,
		})
		return
	}
	for _, scholar := range scholars {
		built := p.buildScholar(scholar)
		if built.HasClaimable {
			p.Claimable += built.Claimable
			p.HasClaimable = true
		}
		p.Scholars = append(p.Scholars, built)
	}
}

func (p *Packet) buildScholar(scholar *ScholarState) ScholarPacket {
	out := ScholarPacket{
		ScholarID:      scholar.ID,
		Name:           scholar.Name,
		Address:        scholar.Address,
		IdentifierKind: scholar.IdentifierKind,
		Identifier:     scholar.Identifier,
		Withdrawn:      scholar.Withdrawn,
		EnrolledOn:     scholar.EnrolledOn,
		Trained:        scholar.Trained,
		Sessions:       scholar.Sessions,
		FirstSession:   scholar.FirstSession,
		LastSession:    scholar.LastSession,
		Outcomes:       scholar.Outcomes,
		Checks:         []Check{},
		Missing:        []string{},
	}
	if p.Prog.RequiredHours > 0 {
		out.PercentOfRequired = int(scholar.Trained) * 100 / int(p.Prog.RequiredHours)
	}

	switch {
	case scholar.Withdrawn:
		out.Disposition = fmt.Sprintf("withdrew on %s — %s", scholar.WithdrawnOn, scholar.WithdrawReason)
	case p.Prog.RequiredHours > 0 && scholar.Trained >= p.Prog.RequiredHours:
		out.Disposition = "training hours complete"
	default:
		out.Disposition = "in training"
	}

	out.Checks = append(out.Checks, Check{
		Item:        "Enrolment record",
		Status:      StatusPresent,
		Found:       fmt.Sprintf("enrolled %s", scholar.EnrolledOn),
		Requirement: "Every scholar in the packet is enrolled by a ledger entry that records the date.",
		Source:      ownLayout, Confirmed: true,
		Entries: []int{scholar.EnrolledSeq},
	})

	out.Checks = append(out.Checks, p.hoursCheck(scholar))
	out.Checks = append(out.Checks, p.outcomeCheck(scholar))
	if claim, given := p.claimCheck(scholar, &out); given {
		out.Checks = append(out.Checks, claim)
	}

	for _, check := range out.Checks {
		if check.Blocking() {
			out.Missing = append(out.Missing, fmt.Sprintf("%s: %s", check.Item, check.Found))
		}
	}
	out.Complete = len(out.Missing) == 0
	return out
}

// hoursCheck compares training time against the programme's requirement. The
// three outcomes that are not "met" are deliberately different from one
// another: no record at all, a record short of the requirement, and a
// requirement nobody has entered are three different problems and are never
// collapsed into one.
func (p *Packet) hoursCheck(scholar *ScholarState) Check {
	basis := p.Prog.HoursBasis
	if basis == "" {
		basis = "no basis recorded"
	}
	requirement := fmt.Sprintf("Programme %q requires %s of training per scholar (basis: %s).",
		p.Prog.ID, p.Prog.RequiredHours, basis)
	source := "Programme parameter, entered per programme — basis: " + basis

	if scholar.Sessions == 0 {
		found := "NO TRAINING HOURS RECORDED — there is no attendance entry for this scholar. " +
			"This is a missing training record, not a scholar who attended nothing."
		if scholar.Withdrawn {
			found = "NO TRAINING HOURS RECORDED — this scholar withdrew on " + scholar.WithdrawnOn.String() +
				" and no attendance entry was ever recorded for them. A withdrawal does not excuse the " +
				"training record for the time they did attend; if they attended nothing at all, say so in " +
				"the packet rather than leaving the record empty."
		}
		if p.Prog.RequiredHours <= 0 {
			requirement = fmt.Sprintf("Programme %q has no required training time entered, so there is nothing to compare against either.", p.Prog.ID)
		}
		return Check{
			Item: "Training hours", Status: StatusMissing, Found: found,
			Requirement: requirement, Source: source, Confirmed: p.Prog.HoursConfirmed,
		}
	}

	found := fmt.Sprintf("%s recorded over %d session(s), %s to %s",
		scholar.Trained, scholar.Sessions, scholar.FirstSession, scholar.LastSession)

	if p.Prog.RequiredHours <= 0 {
		return Check{
			Item: "Training hours", Status: StatusNotSet,
			Found: found + " — but the programme's required training time has not been entered, " +
				"so this tool cannot say whether it is enough",
			Requirement: fmt.Sprintf("Programme %q has no required training time entered. Enter it and record where it came from.", p.Prog.ID),
			Source:      source, Confirmed: false,
		}
	}

	if scholar.Withdrawn {
		return Check{
			Item: "Training hours", Status: StatusNoted,
			Found: found + fmt.Sprintf(" — withdrew on %s with %s of the %s required",
				scholar.WithdrawnOn, scholar.Trained, p.Prog.RequiredHours),
			Requirement: requirement + " A scholar who withdrew part-way is not expected to meet it; the packet " +
				"reports the hours they did attend and the reason they stopped, and the funds released for them " +
				"still have to be liquidated or returned.",
			Source: source, Confirmed: p.Prog.HoursConfirmed,
		}
	}

	if scholar.Trained < p.Prog.RequiredHours {
		return Check{
			Item: "Training hours", Status: StatusShort,
			Found: found + fmt.Sprintf(" — %s short of the %s required",
				p.Prog.RequiredHours-scholar.Trained, p.Prog.RequiredHours),
			Requirement: requirement, Source: source, Confirmed: p.Prog.HoursConfirmed,
		}
	}

	return Check{
		Item: "Training hours", Status: StatusPresent,
		Found:       found + fmt.Sprintf(" — meets the %s required", p.Prog.RequiredHours),
		Requirement: requirement, Source: source, Confirmed: p.Prog.HoursConfirmed,
	}
}

// claimCheck works out how much of this programme's training cost is
// claimable for one scholar, from the attendance band they fall in.
//
// This is the arithmetic a provider most often gets wrong in the direction
// that costs them: billing the whole training cost for a trainee who attended
// two thirds of the programme. It is also the arithmetic this tool is least
// entitled to be confident about, because the bands come from a circular that
// is reissued every year. So it is given only when the provider has entered
// both figures it needs, it always names the band it used and where that band
// came from, and it is marked unconfirmed until the provider says they have
// checked the bands themselves.
//
// It returns false when there is nothing to say — no required hours, no
// training cost, or no attendance record — rather than a reassuring nought.
func (p *Packet) claimCheck(scholar *ScholarState, out *ScholarPacket) (Check, bool) {
	if p.Prog.TrainingCost <= 0 {
		return Check{}, false
	}
	source := p.Params.BandsSource
	if p.Prog.RequiredHours <= 0 || scholar.Sessions == 0 {
		// The hours check has already said what is missing and why. Saying it
		// a second time as a money figure of nought would be the exact
		// mistake this tool exists to avoid.
		return Check{
			Item:   "Claimable training cost",
			Status: StatusMissing,
			Found: "CANNOT BE WORKED OUT — the attendance band depends on training time against " +
				"the programme's requirement, and that is missing above. No claimable figure is " +
				"given, and none should be read as nought.",
			Requirement: "The claimable share of the training cost follows the attendance band the " +
				"trainee falls in.",
			Source: source, Confirmed: p.Params.BandsConfirmed,
		}, true
	}

	band, matched := BandFor(p.Params.Bands, out.PercentOfRequired)
	if !matched {
		return Check{
			Item:   "Claimable training cost",
			Status: StatusMissing,
			Found: fmt.Sprintf("NO BAND MATCHES %d per cent attendance. The bands in this tool do not "+
				"cover this trainee, so no claimable figure can be given.", out.PercentOfRequired),
			Requirement: "Attendance bands have to start at nought per cent so that every trainee falls in one.",
			Source:      source, Confirmed: p.Params.BandsConfirmed,
		}, true
	}

	out.Band = fmt.Sprintf("%d%%+ of required training time — %d%% of the training cost claimable (%s)",
		band.MinPercent, band.ClaimPercent, band.Note)
	out.Claimable = Claim(p.Prog.TrainingCost, band)
	out.HasClaimable = true

	status := StatusPresent
	if band.ClaimPercent < 100 {
		// Not a defect in the packet — a figure the provider has to bill to.
		status = StatusNoted
	}
	return Check{
		Item:   "Claimable training cost",
		Status: status,
		Found: fmt.Sprintf("%s of the %s training cost — %d per cent attendance (%s of %s) puts this trainee in the %d per cent band",
			out.Claimable, p.Prog.TrainingCost, out.PercentOfRequired,
			scholar.Trained, p.Prog.RequiredHours, band.ClaimPercent),
		Requirement: fmt.Sprintf("A trainee who attended at least %d per cent of the required training time may be "+
			"billed %d per cent of the training cost (%s). Training cost of %s per scholar is the provider's own "+
			"figure from their Schedule of Costs row; this tool ships no rate for any qualification.",
			band.MinPercent, band.ClaimPercent, band.Note, p.Prog.TrainingCost),
		Source: source, Confirmed: p.Params.BandsConfirmed,
	}, true
}

// outcomeCheck looks for the outcome document the packet needs. This tool
// records only that the document exists and where it is: the assessment
// itself, the certification and the employment outcome are other tools' jobs
// and other people's decisions.
func (p *Packet) outcomeCheck(scholar *ScholarState) Check {
	seqs := []int{}
	refs := ""
	for _, outcome := range scholar.Outcomes {
		seqs = append(seqs, outcome.Seq)
		if refs != "" {
			refs += "; "
		}
		refs += fmt.Sprintf("%s %s (%s)", outcome.Kind, outcome.Reference, outcome.On)
	}
	requirement := "The packet carries a reference to at least one outcome document per scholar — a " +
		"training-completion record, an assessment result, a certificate or an employment reference. " +
		"This tool holds the reference only; the documents themselves stay where the provider keeps them."
	source := ownLayout

	if len(scholar.Outcomes) == 0 {
		if scholar.Withdrawn {
			return Check{
				Item: "Outcome document", Status: StatusNoted,
				Found: fmt.Sprintf("none — scholar withdrew on %s (%s)", scholar.WithdrawnOn, scholar.WithdrawReason),
				Requirement: requirement + " A scholar who withdrew is accounted for by the withdrawal entry " +
					"and its reason instead.",
				Source: source, Confirmed: true, Entries: []int{scholar.WithdrawnSeq},
			}
		}
		return Check{
			Item: "Outcome document", Status: StatusMissing,
			Found: "NO OUTCOME DOCUMENT RECORDED — no assessment result, certificate, completion record or " +
				"employment reference has been recorded for this scholar. This is a missing document, not an " +
				"outcome of none.",
			Requirement: requirement, Source: source, Confirmed: true,
		}
	}
	return Check{
		Item: "Outcome document", Status: StatusPresent, Found: refs,
		Requirement: requirement, Source: source, Confirmed: true, Entries: seqs,
	}
}

// buildFunds assembles the money side: what was released, what each receipt
// accounted for, and what is still outstanding. No figure here is stored;
// every one is replayed.
func (p *Packet) buildFunds(view *View) {
	p.Funds = view.DisbursementsOf(p.Prog.ID)

	if len(p.Funds) == 0 {
		p.Checks = append(p.Checks, Check{
			Item:   "Funds released",
			Status: StatusMissing,
			Found: "NO DISBURSEMENT RECORDED — no release of funds has been entered against this programme, " +
				"so there is nothing for a liquidation to account for. An empty fund schedule is a missing " +
				"record, not a settled account.",
			Requirement: "A liquidation packet accounts for funds that were released. Record each release " +
				"with the reference your funding document gives it.",
			Source: ownLayout, Confirmed: true,
		})
		return
	}

	for _, disbursement := range p.Funds {
		p.Totals.Released += disbursement.Amount
		p.Totals.Liquidated += disbursement.Liquidated
		p.Totals.Returned += disbursement.Returned
		p.Totals.Receipts += len(disbursement.Receipts)

		entries := []int{disbursement.Seq}
		for _, receipt := range disbursement.Receipts {
			entries = append(entries, receipt.Seq)
		}
		for _, returned := range disbursement.Returns {
			entries = append(entries, returned.Seq)
		}

		requirement := "Every centavo released has to be either liquidated by a receipt or returned. " +
			"Balance = released − liquidated − returned, worked out by replaying the ledger."
		source := "Arithmetic on the ledger. This tool asserts no TESDA billing rate, ceiling or deadline."
		const settled = true

		switch {
		case len(disbursement.Receipts) == 0 && disbursement.Returned == 0:
			p.Checks = append(p.Checks, Check{
				Item:   "Disbursement " + disbursement.Ref,
				Status: StatusMissing,
				Found: fmt.Sprintf("UNLIQUIDATED — %s was released on %s and NO receipt and NO return has been "+
					"recorded against it. Nothing has been accounted for.",
					disbursement.Amount, disbursement.ReleasedOn),
				Requirement: requirement, Source: source, Confirmed: settled, Entries: entries,
			})
		case disbursement.Balance() > 0:
			p.Checks = append(p.Checks, Check{
				Item:   "Disbursement " + disbursement.Ref,
				Status: StatusShort,
				Found: fmt.Sprintf("PARTLY LIQUIDATED — %s released, %s liquidated by %d receipt(s), %s returned, "+
					"%s still to account for",
					disbursement.Amount, disbursement.Liquidated, len(disbursement.Receipts),
					disbursement.Returned, disbursement.Balance()),
				Requirement: requirement, Source: source, Confirmed: settled, Entries: entries,
			})
		default:
			found := fmt.Sprintf("settled — %s released, %s liquidated by %d receipt(s)",
				disbursement.Amount, disbursement.Liquidated, len(disbursement.Receipts))
			if disbursement.Returned > 0 {
				found += fmt.Sprintf(", %s returned", disbursement.Returned)
			}
			p.Checks = append(p.Checks, Check{
				Item:   "Disbursement " + disbursement.Ref,
				Status: StatusPresent, Found: found,
				Requirement: requirement, Source: source, Confirmed: settled, Entries: entries,
			})
		}
	}
	p.Totals.Outstanding = p.Totals.Released - p.Totals.Liquidated - p.Totals.Returned
}

// finish collects everything blocking the packet and sets the draft reasons.
// Complete is set here and nowhere else, so there is one place where a packet
// can become complete and it is reachable only with nothing blocking.
func (p *Packet) finish() {
	for _, check := range p.Checks {
		if check.Blocking() {
			p.Blocking = append(p.Blocking, fmt.Sprintf("%s — %s", check.Item, check.Found))
		}
	}
	for _, scholar := range p.Scholars {
		for _, missing := range scholar.Missing {
			p.Blocking = append(p.Blocking, fmt.Sprintf("Scholar %s — %s", scholar.ScholarID, missing))
		}
	}
	p.Complete = len(p.Blocking) == 0

	// The layout is the first reason this is a draft and it can never be
	// cleared inside this tool.
	p.DraftReasons = append(p.DraftReasons, LayoutNotice)
	if !p.Prog.HoursConfirmed {
		p.DraftReasons = append(p.DraftReasons,
			fmt.Sprintf("The required training time of %s for programme %q has not been confirmed by you "+
				"against the Training Regulation for %q. Until it is, every verdict in this packet about "+
				"training hours is a comparison against an unconfirmed figure.",
				p.Prog.RequiredHours, p.Prog.ID, p.Prog.Qualification))
	}
	if p.Prog.RequiredHours <= 0 {
		p.DraftReasons = append(p.DraftReasons,
			"No required training time has been entered for this programme, so this packet makes no "+
				"finding about training hours at all.")
	}
	if p.HasClaimable && !p.Params.BandsConfirmed {
		p.DraftReasons = append(p.DraftReasons,
			"The attendance bands this packet used have not been confirmed by you. "+p.Params.BandsSource)
	}
	p.DraftReasons = append(p.DraftReasons, VocabularyNote)
}
