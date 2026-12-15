package scholarship

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// ---------- fixtures ----------

func day(d int) Date { return NewDate(2026, time.March, d) }

func mustAppend(t *testing.T, r *Register, e Entry) Entry {
	t.Helper()
	saved, err := r.Append(e)
	if err != nil {
		t.Fatalf("appending a %s entry: %v", e.Kind, err)
	}
	return saved
}

func refuses(t *testing.T, r *Register, e Entry, mustSay string) error {
	t.Helper()
	before := len(r.Entries)
	_, err := r.Append(e)
	if err == nil {
		t.Fatalf("a %s entry that should have been refused was accepted", e.Kind)
	}
	if mustSay != "" && !strings.Contains(err.Error(), mustSay) {
		t.Fatalf("refused with %q, which does not mention %q", err, mustSay)
	}
	if len(r.Entries) != before {
		t.Fatalf("a refused entry changed the ledger: %d entries, was %d", len(r.Entries), before)
	}
	return err
}

// programmeRegister is a provider with one TWSP programme requiring ten hours
// of training. Ten is not any qualification's real figure — the real one
// comes from the Training Regulation and this tool ships none — it is simply
// a round number to do arithmetic against.
func programmeRegister(t *testing.T) *Register {
	t.Helper()
	r := New()
	r.Provider = Provider{Name: "Example TVET Centre Inc.", AccreditationRef: "PROVIDER-REF-0001"}
	mustAppend(t, r, Entry{
		Kind: KindProgramme, ProgrammeID: "TWSP-2026-01", Scheme: SchemeTWSP,
		Qualification: "Shielded Metal Arc Welding NC II", RequiredMinutes: 600,
		HoursBasis:     "Training Regulation for the qualification, read by the registrar",
		HoursConfirmed: true, FundingRef: "FUND-DOC-2026-01", EventDate: day(2),
	})
	return r
}

// enrol adds a scholar and gives them whole-hour sessions.
func enrol(t *testing.T, r *Register, id, name string, sessions int) {
	t.Helper()
	mustAppend(t, r, Entry{
		Kind: KindEnrolment, ProgrammeID: "TWSP-2026-01", ScholarID: id,
		ScholarName: name, Address: "Barangay Example, Example City",
		IdentifierKind: "Learner reference as the provider holds it", Identifier: "LRN-" + id,
		EventDate: day(2),
	})
	for session := 0; session < sessions; session++ {
		mustAppend(t, r, Entry{
			Kind: KindAttendance, ScholarID: id, Minutes: 60,
			AttendanceRef: "SHEET-" + id, EventDate: day(3 + session),
		})
	}
}

// ---------- append-only ----------

func TestAppendStampsAndChains(t *testing.T) {
	r := programmeRegister(t)
	first := r.Entries[0]
	if first.Seq != 1 {
		t.Fatalf("the first entry is numbered %d", first.Seq)
	}
	if first.PrevHash != "" {
		t.Error("the first entry should have no predecessor hash")
	}
	if first.Hash == "" {
		t.Error("the first entry has no hash")
	}
	if first.RecordedAt.IsZero() {
		t.Error("the first entry is not stamped with when it was recorded")
	}
	enrol(t, r, "S1", "Juan Dela Cruz", 1)
	if r.Entries[1].PrevHash != first.Hash {
		t.Error("the second entry does not chain to the first")
	}
}

// Nothing a caller sends decides when an entry was recorded, so nothing can
// be back-dated into the ledger. The event date, which IS the caller's, is a
// separate field and stays exactly as given.
func TestRecordedAtCannotBeBackDated(t *testing.T) {
	r := programmeRegister(t)
	backDated := time.Date(1999, time.January, 1, 0, 0, 0, 0, time.UTC)
	saved := mustAppend(t, r, Entry{
		Kind: KindEnrolment, ProgrammeID: "TWSP-2026-01", ScholarID: "S1",
		ScholarName: "Juan Dela Cruz", EventDate: day(2), RecordedAt: backDated,
	})
	if saved.RecordedAt.Equal(backDated) {
		t.Fatal("a caller back-dated the moment an entry was recorded")
	}
	if saved.RecordedAt.Before(time.Now().Add(-time.Hour)) {
		t.Fatalf("the recorded time %v is not from the clock", saved.RecordedAt)
	}
	if saved.EventDate != day(2) {
		t.Fatalf("the event date the operator asserted was changed to %v", saved.EventDate)
	}
}

func TestAppendRefusesAnEntryWholesaleOnOneBadField(t *testing.T) {
	r := programmeRegister(t)
	refuses(t, r, Entry{
		Kind: KindEnrolment, ProgrammeID: "TWSP-2026-01", ScholarID: "S1",
		ScholarName: "", EventDate: day(2),
	}, "name")
}

// ---------- tamper evidence ----------

func TestVerifyIntactChain(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 3)
	status := r.Verify()
	if !status.Intact || status.BreaksAt != 0 {
		t.Fatalf("a chain this tool built does not verify: %+v", status)
	}
	if status.Entries != len(r.Entries) {
		t.Fatalf("verified %d of %d entries", status.Entries, len(r.Entries))
	}
}

func TestVerifyOnAnEmptyLedger(t *testing.T) {
	status := New().Verify()
	if !status.Intact {
		t.Error("an empty ledger should verify")
	}
	if !strings.Contains(status.Detail, "empty") {
		t.Errorf("an empty ledger reported %q", status.Detail)
	}
}

// The proof of the words "tamper-evident": serialise the ledger, change one
// entry's content in the file the way an editor would, read it back, and the
// verification names that entry.
func TestVerifyFindsAMutatedSerialisedEntry(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 2)
	mustAppend(t, r, Entry{
		Kind: KindDisbursement, ProgrammeID: "TWSP-2026-01", DisbursementRef: "CHQ-1",
		Centavos: 1_000_000, Payee: "Example TVET Centre Inc.", EventDate: day(10),
	})

	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	// Somebody opens the data file and makes the cheque bigger.
	edited := strings.Replace(string(raw), `"centavos": 1000000`, `"centavos": 9000000`, 1)
	if edited == string(raw) {
		edited = strings.Replace(string(raw), `"centavos":1000000`, `"centavos":9000000`, 1)
	}
	if edited == string(raw) {
		t.Fatal("the test could not find the amount in the serialised ledger")
	}

	var tampered Register
	if err := json.Unmarshal([]byte(edited), &tampered); err != nil {
		t.Fatal(err)
	}
	status := tampered.Verify()
	if status.Intact {
		t.Fatal("an edited ledger verified as intact")
	}
	wantSeq := len(r.Entries)
	if status.BreaksAt != wantSeq {
		t.Fatalf("the chain broke at entry %d; the edited entry is %d", status.BreaksAt, wantSeq)
	}
	if !strings.Contains(status.Detail, "altered") {
		t.Errorf("the detail %q does not say the entry was altered", status.Detail)
	}
}

func TestVerifyFindsARemovedEntry(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 3)
	cut := &Register{Provider: r.Provider, Params: r.Params}
	cut.Entries = append(cut.Entries, r.Entries[0])
	cut.Entries = append(cut.Entries, r.Entries[2:]...) // entry 2 pulled out
	status := cut.Verify()
	if status.Intact {
		t.Fatal("a ledger with an entry pulled out verified as intact")
	}
	if status.BreaksAt != 2 {
		t.Fatalf("the break was reported at entry %d, not 2: %s", status.BreaksAt, status.Detail)
	}
}

// ---------- corrections ----------

func TestCorrectionSupersedesWithoutRemoving(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 1)
	wrong := r.Entries[len(r.Entries)-1]
	if wrong.Kind != KindAttendance {
		t.Fatalf("expected the last entry to be a session, got %s", wrong.Kind)
	}

	mustAppend(t, r, Entry{
		Kind: KindAttendance, ScholarID: "S1", Minutes: 45, AttendanceRef: "SHEET-S1",
		EventDate: wrong.EventDate, Supersedes: wrong.Seq,
		Reason: "the session ended early; corrected from the signed sheet",
	})

	// The original is still in the file, hashed into the chain.
	if r.Entries[wrong.Seq-1].Minutes != 60 {
		t.Fatal("the superseded entry was changed in place")
	}
	if !r.Verify().Intact {
		t.Fatal("the chain broke when a correction was appended")
	}

	view, err := r.View()
	if err != nil {
		t.Fatal(err)
	}
	scholar := view.Scholars["S1"]
	if scholar.Trained != 45 {
		t.Fatalf("after the correction the scholar has %s, want 45 minutes", scholar.Trained)
	}
	if scholar.Sessions != 1 {
		t.Fatalf("the correction created a second session: %d", scholar.Sessions)
	}
	if view.Superseded[wrong.Seq] == 0 {
		t.Error("the superseded entry is not marked as superseded")
	}
}

// A correction of the entry that declared a programme has to take that
// entry's place, or everything recorded against the programme in between is
// left pointing at nothing.
func TestCorrectingTheDeclaringEntryKeepsWhatCameAfterIt(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 2)
	mustAppend(t, r, Entry{
		Kind: KindProgramme, ProgrammeID: "TWSP-2026-01", Scheme: SchemeTWSP,
		Qualification: "Shielded Metal Arc Welding NC II", RequiredMinutes: 900,
		HoursBasis:     "Training Regulation, re-read after the first figure was queried",
		HoursConfirmed: true, FundingRef: "FUND-DOC-2026-01", EventDate: day(2),
		Supersedes: 1, Reason: "the required hours were taken from the wrong row",
	})
	view, err := r.View()
	if err != nil {
		t.Fatalf("the ledger stopped replaying after the declaring entry was corrected: %v", err)
	}
	if view.Programmes["TWSP-2026-01"].RequiredHours != 900 {
		t.Fatalf("the correction did not take effect: %v", view.Programmes["TWSP-2026-01"].RequiredHours)
	}
	if view.Scholars["S1"] == nil || view.Scholars["S1"].Sessions != 2 {
		t.Fatal("the scholar enrolled before the correction was lost")
	}
}

func TestVoidRemovesAnEntrysEffect(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 2)
	last := r.Entries[len(r.Entries)-1]
	mustAppend(t, r, Entry{
		Kind: KindVoid, Supersedes: last.Seq,
		Reason: "this session was recorded against the wrong scholar",
	})
	view, err := r.View()
	if err != nil {
		t.Fatal(err)
	}
	if got := view.Scholars["S1"].Sessions; got != 1 {
		t.Fatalf("after the void the scholar has %d sessions, want 1", got)
	}
	if len(r.Entries) != last.Seq+1 {
		t.Fatal("the void removed an entry from the file instead of adding one")
	}
}

func TestCorrectionRules(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 1)
	session := r.Entries[len(r.Entries)-1]

	refuses(t, r, Entry{
		Kind: KindAttendance, ScholarID: "S1", Minutes: 30, EventDate: session.EventDate,
		Supersedes: session.Seq,
	}, "why it was made")

	refuses(t, r, Entry{
		Kind: KindAttendance, ScholarID: "S1", Minutes: 30, EventDate: session.EventDate,
		Supersedes: 9999, Reason: "typo",
	}, "only correct one that came before it")

	refuses(t, r, Entry{
		Kind: KindEnrolment, ProgrammeID: "TWSP-2026-01", ScholarID: "S1",
		ScholarName: "Juan Dela Cruz", EventDate: day(2),
		Supersedes: session.Seq, Reason: "wrong kind",
	}, "void it instead")

	// A session cannot be moved to another scholar by correcting it.
	enrol(t, r, "S2", "Maria Santos", 0)
	refuses(t, r, Entry{
		Kind: KindAttendance, ScholarID: "S2", Minutes: 60, EventDate: session.EventDate,
		Supersedes: session.Seq, Reason: "it was really S2 who attended",
	}, "void entry")

	// One correction is allowed; a second of the same entry is not.
	mustAppend(t, r, Entry{
		Kind: KindAttendance, ScholarID: "S1", Minutes: 45, EventDate: session.EventDate,
		Supersedes: session.Seq, Reason: "corrected from the sheet",
	})
	refuses(t, r, Entry{
		Kind: KindAttendance, ScholarID: "S1", Minutes: 50, EventDate: session.EventDate,
		Supersedes: session.Seq, Reason: "corrected again",
	}, "already been superseded")
}

func TestReasonOnlyBelongsOnACorrection(t *testing.T) {
	r := programmeRegister(t)
	refuses(t, r, Entry{
		Kind: KindEnrolment, ProgrammeID: "TWSP-2026-01", ScholarID: "S1",
		ScholarName: "Juan Dela Cruz", EventDate: day(2),
		Reason: "a note that would read as part of the record",
	}, "only be given on a correction")
}

// ---------- parameters ----------

func TestParamsValidate(t *testing.T) {
	if err := DefaultParams().Validate(); err != nil {
		t.Fatalf("the shipped bands do not validate: %v", err)
	}
	bad := []Params{
		{Bands: nil},
		{Bands: []AttendanceBand{{MinPercent: 50, ClaimPercent: 100}}},
		{Bands: []AttendanceBand{{MinPercent: 0, ClaimPercent: 0}, {MinPercent: 0, ClaimPercent: 50}}},
		{Bands: []AttendanceBand{{MinPercent: 0, ClaimPercent: 0}, {MinPercent: 80, ClaimPercent: 120}}},
		{Bands: []AttendanceBand{{MinPercent: 0, ClaimPercent: 0}, {MinPercent: 101, ClaimPercent: 100}}},
	}
	for index, params := range bad {
		if err := params.Validate(); err == nil {
			t.Errorf("bands case %d was accepted", index)
		}
	}
}

func TestNormaliseRestoresMissingBands(t *testing.T) {
	r := &Register{}
	r.Normalise()
	if len(r.Params.Bands) == 0 {
		t.Fatal("a register loaded without bands has no bands to match an attendance percentage to")
	}
	if r.Params.BandsConfirmed {
		t.Fatal("bands must never default to confirmed")
	}
	if r.Params.BandsSource == "" {
		t.Fatal("the bands have no source annotation")
	}
}
