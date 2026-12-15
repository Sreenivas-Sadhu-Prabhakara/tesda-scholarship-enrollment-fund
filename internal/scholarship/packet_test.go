package scholarship

import (
	"strings"
	"testing"
)

// findCheck returns the named check from a list, failing if it is not there.
func findCheck(t *testing.T, checks []Check, item string) Check {
	t.Helper()
	for _, check := range checks {
		if strings.HasPrefix(check.Item, item) {
			return check
		}
	}
	t.Fatalf("there is no %q check; the packet has %v", item, checkNames(checks))
	return Check{}
}

func checkNames(checks []Check) []string {
	names := []string{}
	for _, check := range checks {
		names = append(names, check.Item)
	}
	return names
}

func assemble(t *testing.T, r *Register) *Packet {
	t.Helper()
	packet, err := r.Assemble("TWSP-2026-01", day(25))
	if err != nil {
		t.Fatalf("assembling the packet: %v", err)
	}
	return packet
}

// completeRegister is a programme where everything the packet needs is there:
// two scholars with their hours and their outcome documents, the programme
// documents, and a disbursement fully liquidated.
func completeRegister(t *testing.T) *Register {
	t.Helper()
	r := programmeRegister(t)
	r.Params.BandsConfirmed = true
	enrol(t, r, "S1", "Juan Dela Cruz", 10)
	enrol(t, r, "S2", "Maria Santos", 10)
	for _, id := range []string{"S1", "S2"} {
		mustAppend(t, r, Entry{
			Kind: KindOutcome, ScholarID: id, OutcomeKind: "assessment",
			OutcomeRef: "RWAC-" + id, EventDate: day(20),
		})
	}
	mustAppend(t, r, Entry{
		Kind: KindOutcome, ProgrammeID: "TWSP-2026-01", OutcomeKind: "billing-statement",
		OutcomeRef: "BILL-2026-01", EventDate: day(22),
	})
	mustAppend(t, r, Entry{
		Kind: KindOutcome, ProgrammeID: "TWSP-2026-01", OutcomeKind: "trainee-report",
		OutcomeRef: "T2MIS-EXPORT-2026-01", EventDate: day(22),
	})
	disburse(t, r, "CHQ-1", 1_000_000)
	liquidate(t, r, "CHQ-1", "OR-0001", 1_000_000)
	return r
}

func TestCompletePacketAssembles(t *testing.T) {
	packet := assemble(t, completeRegister(t))
	if !packet.Complete {
		t.Fatalf("a packet with everything present is not complete: %v", packet.Blocking)
	}
	if len(packet.Blocking) != 0 {
		t.Fatalf("a complete packet still lists %v", packet.Blocking)
	}
	if packet.Totals.Released != 1_000_000 || packet.Totals.Outstanding != 0 {
		t.Fatalf("totals: %+v", packet.Totals)
	}
	// Complete is still a draft, and says why.
	if !packet.Draft || len(packet.DraftReasons) == 0 {
		t.Fatal("a complete packet must still be a draft, with its reasons")
	}
	if packet.Prescribed {
		t.Fatal("the packet claims a prescribed layout")
	}
	if !strings.Contains(packet.DraftReasons[0], "NOT TESDA'S PRESCRIBED FORMAT") {
		t.Fatalf("the first draft reason is not the layout notice: %q", packet.DraftReasons[0])
	}
}

// The headline rule: no attendance entry is a MISSING training record, never
// a scholar who satisfied nought hours.
func TestNoTrainingHoursReadsAsMissingNotZero(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 0)
	packet := assemble(t, r)

	scholar := packet.Scholars[0]
	check := findCheck(t, scholar.Checks, "Training hours")
	if check.Status != StatusMissing {
		t.Fatalf("a scholar with no attendance is %q, want %q", check.Status, StatusMissing)
	}
	if !strings.Contains(check.Found, "NO TRAINING HOURS RECORDED") {
		t.Fatalf("the finding reads %q", check.Found)
	}
	if strings.Contains(check.Found, "0 h 00 m of") {
		t.Fatalf("the finding presents a missing record as nought hours: %q", check.Found)
	}
	if !strings.Contains(check.Found, "not a scholar who attended nothing") {
		t.Errorf("the finding does not distinguish missing from nought: %q", check.Found)
	}
	if check.Requirement == "" {
		t.Error("the verdict does not name the rule it came from")
	}
	if packet.Complete {
		t.Fatal("a packet with no training record for a scholar reported itself complete")
	}
	if !strings.Contains(strings.Join(packet.Blocking, "\n"), "S1") {
		t.Errorf("the blocking list does not name the scholar: %v", packet.Blocking)
	}
}

// Required hours not entered is a third state: no verdict at all, and not a
// finding that nought hours are required.
func TestRequiredHoursNotSetGivesNoVerdict(t *testing.T) {
	r := New()
	r.Provider = Provider{Name: "Example TVET Centre Inc.", AccreditationRef: "REF"}
	mustAppend(t, r, Entry{
		Kind: KindProgramme, ProgrammeID: "TWSP-2026-01", Scheme: SchemeTWSP,
		Qualification: "Shielded Metal Arc Welding NC II", RequiredMinutes: 0,
		FundingRef: "FUND-1", EventDate: day(2),
	})
	enrol(t, r, "S1", "Juan Dela Cruz", 4)
	packet := assemble(t, r)

	programmeCheck := findCheck(t, packet.Checks, "Required training hours")
	if programmeCheck.Status != StatusNotSet {
		t.Fatalf("required hours of nought reported as %q", programmeCheck.Status)
	}
	if !strings.Contains(programmeCheck.Found, "NOT SET") {
		t.Fatalf("the finding reads %q", programmeCheck.Found)
	}
	if !strings.Contains(programmeCheck.Found, "not a finding that nought hours are required") {
		t.Errorf("the finding does not rule out the dangerous reading: %q", programmeCheck.Found)
	}

	hours := findCheck(t, packet.Scholars[0].Checks, "Training hours")
	if hours.Status != StatusNotSet {
		t.Fatalf("with no requirement set the scholar's hours are %q", hours.Status)
	}
	if hours.Confirmed {
		t.Error("a comparison against a figure nobody entered is marked confirmed")
	}
	if packet.Complete {
		t.Fatal("a packet with no requirement to measure against reported itself complete")
	}
}

// A scholar short of the requirement is short, and says by how much.
func TestShortHoursAreShort(t *testing.T) {
	r := completeRegister(t)
	enrol(t, r, "S3", "Pedro Reyes", 7) // 7 h of the 10 h required
	packet := assemble(t, r)

	var scholar ScholarPacket
	for _, candidate := range packet.Scholars {
		if candidate.ScholarID == "S3" {
			scholar = candidate
		}
	}
	check := findCheck(t, scholar.Checks, "Training hours")
	if check.Status != StatusShort {
		t.Fatalf("a scholar 3 hours short is %q", check.Status)
	}
	if !strings.Contains(check.Found, "3 h 00 m short") {
		t.Fatalf("the finding does not say how far short: %q", check.Found)
	}
	if scholar.PercentOfRequired != 70 {
		t.Fatalf("70 per cent attendance reported as %d", scholar.PercentOfRequired)
	}
	if packet.Complete {
		t.Fatal("a packet with a scholar short of the requirement reported itself complete")
	}
}

// A scholar who withdrew mid-programme is accounted for, not failed: short
// hours are expected, the reason is on the record, and the packet can still
// be complete — but the funds released for them still have to be settled.
func TestScholarWhoWithdrewMidProgramme(t *testing.T) {
	r := completeRegister(t)
	enrol(t, r, "S3", "Pedro Reyes", 4)
	mustAppend(t, r, Entry{
		Kind: KindWithdrawal, ScholarID: "S3", EventDate: day(8),
		Reason: "took full-time work in another province",
	})
	packet := assemble(t, r)

	var scholar ScholarPacket
	for _, candidate := range packet.Scholars {
		if candidate.ScholarID == "S3" {
			scholar = candidate
		}
	}
	if !scholar.Withdrawn {
		t.Fatal("the scholar is not marked as withdrawn")
	}
	if !strings.Contains(scholar.Disposition, "withdrew on 2026-03-08") ||
		!strings.Contains(scholar.Disposition, "full-time work") {
		t.Fatalf("the disposition reads %q", scholar.Disposition)
	}
	hours := findCheck(t, scholar.Checks, "Training hours")
	if hours.Status != StatusNoted {
		t.Fatalf("a withdrawn scholar's hours are %q, want %q", hours.Status, StatusNoted)
	}
	if !strings.Contains(hours.Found, "withdrew on") {
		t.Fatalf("the finding does not mention the withdrawal: %q", hours.Found)
	}
	if !strings.Contains(hours.Requirement, "still have to be liquidated or returned") {
		t.Errorf("the rule does not say the funds still have to be settled: %q", hours.Requirement)
	}
	outcome := findCheck(t, scholar.Checks, "Outcome document")
	if outcome.Status != StatusNoted {
		t.Fatalf("a withdrawn scholar with no outcome is %q, want %q", outcome.Status, StatusNoted)
	}
	if !scholar.Complete {
		t.Fatalf("a properly recorded withdrawal blocks the packet: %v", scholar.Missing)
	}
	if !packet.Complete {
		t.Fatalf("the packet is blocked by a recorded withdrawal: %v", packet.Blocking)
	}
}

// A withdrawn scholar with no training record at all is still a missing
// training record. Withdrawing does not excuse the hours actually attended.
func TestWithdrawnScholarWithNoRecordIsStillMissing(t *testing.T) {
	r := completeRegister(t)
	enrol(t, r, "S3", "Pedro Reyes", 0)
	mustAppend(t, r, Entry{
		Kind: KindWithdrawal, ScholarID: "S3", EventDate: day(3),
		Reason: "never started",
	})
	packet := assemble(t, r)
	for _, scholar := range packet.Scholars {
		if scholar.ScholarID != "S3" {
			continue
		}
		check := findCheck(t, scholar.Checks, "Training hours")
		if check.Status != StatusMissing {
			t.Fatalf("a withdrawn scholar with no record is %q", check.Status)
		}
		if !strings.Contains(check.Found, "NO TRAINING HOURS RECORDED") {
			t.Fatalf("the finding reads %q", check.Found)
		}
	}
	if packet.Complete {
		t.Fatal("a packet with an empty training record reported itself complete")
	}
}

// An unliquidated disbursement is named as unliquidated, never as a tidy nil
// balance.
func TestUnliquidatedAndPartlyLiquidatedFundsBlockThePacket(t *testing.T) {
	r := completeRegister(t)
	disburse(t, r, "CHQ-2", 500_000)
	packet := assemble(t, r)
	check := findCheck(t, packet.Checks, "Disbursement CHQ-2")
	if check.Status != StatusMissing {
		t.Fatalf("a disbursement with nothing against it is %q", check.Status)
	}
	if !strings.Contains(check.Found, "UNLIQUIDATED") {
		t.Fatalf("the finding reads %q", check.Found)
	}
	if packet.Complete {
		t.Fatal("a packet with an unliquidated disbursement reported itself complete")
	}

	liquidate(t, r, "CHQ-2", "OR-0002", 300_000)
	packet = assemble(t, r)
	check = findCheck(t, packet.Checks, "Disbursement CHQ-2")
	if check.Status != StatusShort {
		t.Fatalf("a partly liquidated disbursement is %q", check.Status)
	}
	if !strings.Contains(check.Found, "PARTLY LIQUIDATED") || !strings.Contains(check.Found, "PHP 2,000.00") {
		t.Fatalf("the finding does not state the outstanding balance: %q", check.Found)
	}
	if packet.Totals.Outstanding != 200_000 {
		t.Fatalf("outstanding total %s", packet.Totals.Outstanding)
	}

	mustAppend(t, r, Entry{
		Kind: KindReturn, DisbursementRef: "CHQ-2", Centavos: 200_000,
		ReceiptRef: "DEPOSIT-88", Particulars: "unexpended balance returned", EventDate: day(24),
	})
	packet = assemble(t, r)
	if !packet.Complete {
		t.Fatalf("a returned balance did not settle the packet: %v", packet.Blocking)
	}
	check = findCheck(t, packet.Checks, "Disbursement CHQ-2")
	if !strings.Contains(check.Found, "returned") {
		t.Fatalf("the settled finding does not mention the return: %q", check.Found)
	}
}

// An empty programme must never read as a clean bill of health. This is the
// bug class the whole tool is built against.
func TestEmptyProgrammeIsNotAllClear(t *testing.T) {
	r := programmeRegister(t)
	packet := assemble(t, r)
	if packet.Complete {
		t.Fatal("a programme with no scholars and no funds reported a complete packet")
	}
	scholars := findCheck(t, packet.Checks, "Scholars enrolled")
	if scholars.Status != StatusMissing || !strings.Contains(scholars.Found, "NO SCHOLARS ENROLLED") {
		t.Fatalf("an empty roster reads as %q / %q", scholars.Status, scholars.Found)
	}
	funds := findCheck(t, packet.Checks, "Funds released")
	if funds.Status != StatusMissing || !strings.Contains(funds.Found, "NO DISBURSEMENT RECORDED") {
		t.Fatalf("an empty fund schedule reads as %q / %q", funds.Status, funds.Found)
	}
	if !strings.Contains(funds.Found, "not a settled account") {
		t.Errorf("the finding does not rule out the dangerous reading: %q", funds.Found)
	}
}

func TestMissingProgrammeDocumentsBlockThePacket(t *testing.T) {
	r := completeRegister(t)
	// Take the programme documents away by starting again without them.
	bare := programmeRegister(t)
	bare.Provider = r.Provider
	bare.Params.BandsConfirmed = true
	enrol(t, bare, "S1", "Juan Dela Cruz", 10)
	mustAppend(t, bare, Entry{
		Kind: KindOutcome, ScholarID: "S1", OutcomeKind: "assessment",
		OutcomeRef: "RWAC-S1", EventDate: day(20),
	})
	disburse(t, bare, "CHQ-1", 100_000)
	liquidate(t, bare, "CHQ-1", "OR-0001", 100_000)

	packet := assemble(t, bare)
	if packet.Complete {
		t.Fatal("a packet with no billing statement or trainee report reported itself complete")
	}
	for _, item := range []string{"Billing statement reference", "Trainee report reference"} {
		check := findCheck(t, packet.Checks, item)
		if check.Status != StatusMissing {
			t.Errorf("%s is %q", item, check.Status)
		}
		if !strings.Contains(check.Requirement, "Omnibus Guidelines") {
			t.Errorf("%s does not cite where the requirement comes from: %q", item, check.Requirement)
		}
	}
}

func TestSessionsWithoutASheetReferenceAreNamed(t *testing.T) {
	r := completeRegister(t)
	mustAppend(t, r, Entry{
		Kind: KindAttendance, ScholarID: "S1", Minutes: 60, EventDate: day(14),
	})
	packet := assemble(t, r)
	check := findCheck(t, packet.Checks, "Daily attendance sheets")
	if check.Status != StatusNoted {
		t.Fatalf("a session with no sheet reference is %q", check.Status)
	}
	if !strings.Contains(check.Found, "1 do not") {
		t.Fatalf("the finding does not count them: %q", check.Found)
	}
}

// ---------- the attendance bands and the claimable share ----------

func TestBandForAndClaimRounding(t *testing.T) {
	bands := DefaultBands()
	cases := []struct {
		percent int
		claim   int
	}{
		{0, 0}, {49, 0}, {50, 50}, {79, 50}, {80, 100}, {100, 100}, {140, 100},
	}
	for _, c := range cases {
		band, matched := BandFor(bands, c.percent)
		if !matched {
			t.Fatalf("%d per cent matched no band", c.percent)
		}
		if band.ClaimPercent != c.claim {
			t.Errorf("%d per cent attendance claims %d per cent, want %d", c.percent, band.ClaimPercent, c.claim)
		}
	}

	// The one division in the tool is floored, so the claim is never larger
	// than the exact share.
	half := AttendanceBand{MinPercent: 50, ClaimPercent: 50}
	if got := Claim(Centavos(12_345), half); got != 6_172 {
		t.Errorf("half of 123.45 pesos claimed as %s, want PHP 61.72 (floored from 61.725)", got)
	}
	if got := Claim(Centavos(1), half); got != 0 {
		t.Errorf("half of one centavo claimed as %s, want nought", got)
	}
	if got := Claim(Centavos(1_269_000), AttendanceBand{ClaimPercent: 100}); got != 1_269_000 {
		t.Errorf("a full claim came back as %s", got)
	}
	if got := Claim(Centavos(1_269_000), AttendanceBand{ClaimPercent: 0}); got != 0 {
		t.Errorf("a nil band claimed %s", got)
	}
}

func TestClaimableSharePerScholar(t *testing.T) {
	r := programmeRegister(t)
	r.Params.BandsConfirmed = true
	// Give the programme a training cost, which is the provider's own figure.
	mustAppend(t, r, Entry{
		Kind: KindProgramme, ProgrammeID: "TWSP-2026-01", Scheme: SchemeTWSP,
		Qualification: "Shielded Metal Arc Welding NC II", RequiredMinutes: 600,
		HoursBasis: "Training Regulation for the qualification", HoursConfirmed: true,
		FundingRef: "FUND-DOC-2026-01", Centavos: 1_000_000, EventDate: day(2),
		Supersedes: 1, Reason: "training cost added from the provider's schedule of costs row",
	})
	enrol(t, r, "FULL", "Attended all of it", 10) // 100%
	enrol(t, r, "MOST", "Attended most of it", 8) // 80%
	enrol(t, r, "HALF", "Attended half", 5)       // 50%
	enrol(t, r, "FEW", "Attended a little", 2)    // 20%
	packet := assemble(t, r)

	want := map[string]Centavos{"FULL": 1_000_000, "MOST": 1_000_000, "HALF": 500_000, "FEW": 0}
	for _, scholar := range packet.Scholars {
		if !scholar.HasClaimable {
			t.Fatalf("%s has no claimable figure", scholar.ScholarID)
		}
		if scholar.Claimable != want[scholar.ScholarID] {
			t.Errorf("%s (%d%%) claims %s, want %s",
				scholar.ScholarID, scholar.PercentOfRequired, scholar.Claimable, want[scholar.ScholarID])
		}
		check := findCheck(t, scholar.Checks, "Claimable training cost")
		if !strings.Contains(check.Requirement, "per cent of the required training time") {
			t.Errorf("%s: the claim does not name the band rule: %q", scholar.ScholarID, check.Requirement)
		}
		if check.Source == "" {
			t.Errorf("%s: the claim does not say where the band came from", scholar.ScholarID)
		}
	}
	if packet.Claimable != 2_500_000 {
		t.Fatalf("the programme's claimable total is %s, want PHP 25,000.00", packet.Claimable)
	}
}

// Without a training cost there is no claimable figure — not a claim of
// nought.
func TestNoTrainingCostMeansNoClaimableFigure(t *testing.T) {
	r := completeRegister(t)
	packet := assemble(t, r)
	if packet.HasClaimable {
		t.Fatal("a programme with no training cost produced a claimable total")
	}
	for _, check := range packet.Scholars[0].Checks {
		if strings.HasPrefix(check.Item, "Claimable") {
			t.Fatal("a claimable check was given with no training cost to apply a band to")
		}
	}
}

// Unconfirmed bands keep the packet a draft and say so.
func TestUnconfirmedBandsAreStructurallyBlocking(t *testing.T) {
	r := programmeRegister(t)
	mustAppend(t, r, Entry{
		Kind: KindProgramme, ProgrammeID: "TWSP-2026-01", Scheme: SchemeTWSP,
		Qualification: "Shielded Metal Arc Welding NC II", RequiredMinutes: 600,
		HoursBasis: "Training Regulation", HoursConfirmed: true, FundingRef: "F",
		Centavos: 1_000_000, EventDate: day(2), Supersedes: 1, Reason: "cost added",
	})
	enrol(t, r, "S1", "Juan Dela Cruz", 10)
	packet := assemble(t, r)
	if packet.Params.BandsConfirmed {
		t.Fatal("the bands default to confirmed")
	}
	check := findCheck(t, packet.Scholars[0].Checks, "Claimable training cost")
	if check.Confirmed {
		t.Fatal("a claim against unconfirmed bands is marked confirmed")
	}
	joined := strings.Join(packet.DraftReasons, "\n")
	if !strings.Contains(joined, "have not been confirmed by you") {
		t.Fatalf("the draft reasons do not mention the unconfirmed bands: %v", packet.DraftReasons)
	}
}

func TestEveryVerdictNamesItsRule(t *testing.T) {
	packet := assemble(t, completeRegister(t))
	all := append([]Check{}, packet.Checks...)
	for _, scholar := range packet.Scholars {
		all = append(all, scholar.Checks...)
	}
	if len(all) < 8 {
		t.Fatalf("only %d checks were made", len(all))
	}
	for _, check := range all {
		if check.Item == "" || check.Found == "" {
			t.Errorf("a check has no item or no finding: %+v", check)
		}
		if check.Requirement == "" {
			t.Errorf("%q gives a verdict with no rule behind it", check.Item)
		}
		if check.Source == "" {
			t.Errorf("%q does not say where its rule comes from", check.Item)
		}
	}
}

// ---------- rendering ----------

// An incomplete packet is never rendered, and the refusal is the to-do list.
func TestRenderRefusesAnIncompletePacket(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 0)
	packet := assemble(t, r)

	for name, render := range map[string]func(*Packet) (string, error){
		"document":      Render,
		"scholar CSV":   ScholarScheduleCSV,
		"fund schedule": FundScheduleCSV,
	} {
		out, err := render(packet)
		if err == nil {
			t.Fatalf("the %s was produced for an incomplete packet", name)
		}
		if out != "" {
			t.Fatalf("the %s produced output alongside its refusal", name)
		}
		var incomplete *IncompleteError
		if !asIncomplete(err, &incomplete) {
			t.Fatalf("the %s refusal is not an IncompleteError: %v", name, err)
		}
		if len(incomplete.Blocking) != len(packet.Blocking) {
			t.Errorf("the %s refusal lists %d of %d missing things", name, len(incomplete.Blocking), len(packet.Blocking))
		}
		if !strings.Contains(err.Error(), "NOT complete") {
			t.Errorf("the %s refusal does not say the packet is incomplete: %v", name, err)
		}
	}
}

func TestRenderedPacketCarriesItsNotices(t *testing.T) {
	packet := assemble(t, completeRegister(t))
	out, err := Render(packet)
	if err != nil {
		t.Fatalf("a complete packet would not render: %v", err)
	}
	for _, must := range []string{
		"DRAFT",
		"NOT TESDA'S PRESCRIBED FORMAT",
		"Example TVET Centre Inc.",
		"TWSP — Training for Work Scholarship Program",
		"Shielded Metal Arc Welding NC II",
		"Juan Dela Cruz",
		"BILL-2026-01",
		"OR-0001",
		"PHP 10,000.00",
		"BILLING STATEMENT",
		"WHAT THIS TOOL DID NOT SOURCE",
		"released − liquidated − returned",
	} {
		if !strings.Contains(out, must) {
			t.Errorf("the rendered packet does not contain %q", must)
		}
	}
	if strings.Contains(out, "prescribed format of TESDA") {
		t.Error("the packet claims to be TESDA's format")
	}
}

func TestScholarAndFundCSVs(t *testing.T) {
	packet := assemble(t, completeRegister(t))
	scholars, err := ScholarScheduleCSV(packet)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(scholars, strings.Join(scholarColumns[:3], ",")) {
		t.Errorf("the scholar CSV header is not the layout's column order:\n%s", firstLines(scholars, 5))
	}
	for _, must := range []string{"S1", "Juan Dela Cruz", "600", "10.00", "NOT TESDA'S PRESCRIBED FORMAT"} {
		if !strings.Contains(scholars, must) {
			t.Errorf("the scholar CSV does not contain %q", must)
		}
	}

	funds, err := FundScheduleCSV(packet)
	if err != nil {
		t.Fatal(err)
	}
	for _, must := range []string{"CHQ-1", "OR-0001", "10000.00", "total liquidated", "balance"} {
		if !strings.Contains(funds, must) {
			t.Errorf("the fund CSV does not contain %q", must)
		}
	}
	// Money in a CSV is a plain decimal with two places, never a float
	// rendered by a locale.
	if strings.Contains(funds, "10000.0,") || strings.Contains(funds, "1e+") {
		t.Error("an amount in the fund CSV is not a two-place decimal")
	}
}

func TestLayoutIsHonestAboutItself(t *testing.T) {
	if LayoutIsPrescribed {
		t.Fatal("the tool claims its layout is prescribed")
	}
	if !strings.Contains(LayoutNotice, "NOT TESDA'S PRESCRIBED FORMAT") {
		t.Fatal("the layout notice does not say what it has to say")
	}
	sections := Sections()
	if len(sections) < 5 {
		t.Fatalf("the layout has %d sections", len(sections))
	}
	for _, section := range sections {
		if section.Title == "" || section.Purpose == "" {
			t.Errorf("a section is unlabelled: %+v", section)
		}
	}
}

func TestAssembleRefusesAnUnknownProgramme(t *testing.T) {
	r := programmeRegister(t)
	if _, err := r.Assemble("NOT-A-PROGRAMME", day(25)); err == nil {
		t.Fatal("a packet was assembled for a programme that is not in the ledger")
	}
}

// ---------- helpers ----------

func asIncomplete(err error, target **IncompleteError) bool {
	if candidate, ok := err.(*IncompleteError); ok {
		*target = candidate
		return true
	}
	return false
}

func firstLines(text string, n int) string {
	lines := strings.Split(text, "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}
