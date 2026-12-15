package scholarship

import (
	"strings"
	"testing"
)

// disburse releases funds against the fixture programme.
func disburse(t *testing.T, r *Register, ref string, centavos Centavos) {
	t.Helper()
	mustAppend(t, r, Entry{
		Kind: KindDisbursement, ProgrammeID: "TWSP-2026-01", DisbursementRef: ref,
		Centavos: centavos, Payee: "Example TVET Centre Inc.",
		Particulars: "training cost, first tranche", EventDate: day(10),
	})
}

func liquidate(t *testing.T, r *Register, disbursementRef, receiptRef string, centavos Centavos) {
	t.Helper()
	mustAppend(t, r, Entry{
		Kind: KindLiquidation, DisbursementRef: disbursementRef, ReceiptRef: receiptRef,
		Centavos: centavos, Payee: "Example Supplier", Particulars: "welding consumables",
		EventDate: day(12),
	})
}

// ---------- the money rules ----------

// A partial liquidation leaves a balance, and the balance is worked out, not
// stored.
func TestPartialLiquidationLeavesABalance(t *testing.T) {
	r := programmeRegister(t)
	disburse(t, r, "CHQ-1", 1_000_000) // PHP 10,000.00
	liquidate(t, r, "CHQ-1", "OR-0001", 625_050)

	view, err := r.View()
	if err != nil {
		t.Fatal(err)
	}
	disbursement := view.Disbursements["CHQ-1"]
	if disbursement.Liquidated != 625_050 {
		t.Fatalf("liquidated %s", disbursement.Liquidated)
	}
	if disbursement.Balance() != 374_950 {
		t.Fatalf("balance is %s, want PHP 3,749.50", disbursement.Balance())
	}
	if disbursement.Settled() {
		t.Fatal("a disbursement with a balance outstanding reported itself settled")
	}

	// Nothing in the file holds the balance: it is arithmetic on the entries.
	for _, entry := range r.Entries {
		if entry.Kind == KindDisbursement && entry.Centavos != 1_000_000 {
			t.Fatal("the disbursement entry was altered by a liquidation")
		}
	}
}

// A receipt for more than the disbursement released is refused, and the
// refusal states the arithmetic.
func TestReceiptExceedingItsDisbursementIsRefused(t *testing.T) {
	r := programmeRegister(t)
	disburse(t, r, "CHQ-1", 1_000_000)
	liquidate(t, r, "CHQ-1", "OR-0001", 600_000)

	err := refuses(t, r, Entry{
		Kind: KindLiquidation, DisbursementRef: "CHQ-1", ReceiptRef: "OR-0002",
		Centavos: 500_000, EventDate: day(13),
	}, "cannot exceed the funds released")
	for _, figure := range []string{"PHP 10,000.00", "PHP 6,000.00", "PHP 4,000.00", "PHP 5,000.00", "PHP 1,000.00"} {
		if !strings.Contains(err.Error(), figure) {
			t.Errorf("the refusal does not name %s: %v", figure, err)
		}
	}

	// And a single receipt larger than the whole disbursement, with nothing
	// liquidated yet.
	disburse(t, r, "CHQ-2", 100_000)
	refuses(t, r, Entry{
		Kind: KindLiquidation, DisbursementRef: "CHQ-2", ReceiptRef: "OR-0003",
		Centavos: 100_001, EventDate: day(13),
	}, "cannot exceed the funds released")
}

// The same receipt twice is the thing a review looks for first. It is refused
// against the same disbursement and against a different one.
func TestLiquidatingTwiceAgainstTheSameReceiptIsRefused(t *testing.T) {
	r := programmeRegister(t)
	disburse(t, r, "CHQ-1", 1_000_000)
	disburse(t, r, "CHQ-2", 1_000_000)
	liquidate(t, r, "CHQ-1", "OR-0001", 200_000)

	err := refuses(t, r, Entry{
		Kind: KindLiquidation, DisbursementRef: "CHQ-1", ReceiptRef: "OR-0001",
		Centavos: 200_000, EventDate: day(13),
	}, "can only be claimed once")
	if !strings.Contains(err.Error(), "entry") {
		t.Errorf("the refusal does not name the entry that already claimed it: %v", err)
	}

	refuses(t, r, Entry{
		Kind: KindLiquidation, DisbursementRef: "CHQ-2", ReceiptRef: "OR-0001",
		Centavos: 100_000, EventDate: day(13),
	}, "already been liquidated")

	// A void of the first claim frees the receipt, because the claim is gone.
	mustAppend(t, r, Entry{
		Kind: KindVoid, Supersedes: r.Entries[len(r.Entries)-1].Seq,
		Reason: "the receipt was attached to the wrong disbursement",
	})
	// (the void above targets the last accepted entry, which is the first
	// liquidation, since refused entries were never written)
	liquidate(t, r, "CHQ-2", "OR-0001", 100_000)
	view, err2 := r.View()
	if err2 != nil {
		t.Fatal(err2)
	}
	if view.Disbursements["CHQ-1"].Liquidated != 0 {
		t.Fatal("the voided claim still counts")
	}
	if view.Disbursements["CHQ-2"].Liquidated != 100_000 {
		t.Fatal("the re-claimed receipt did not land on the right disbursement")
	}
}

// A returned balance settles the rest of a disbursement, and over-returning
// is refused.
func TestReturnedBalanceSettlesTheDisbursement(t *testing.T) {
	r := programmeRegister(t)
	disburse(t, r, "CHQ-1", 1_000_000)
	liquidate(t, r, "CHQ-1", "OR-0001", 625_050)
	mustAppend(t, r, Entry{
		Kind: KindReturn, DisbursementRef: "CHQ-1", Centavos: 374_950,
		ReceiptRef: "DEPOSIT-SLIP-77", Particulars: "unexpended balance returned",
		EventDate: day(20),
	})

	view, err := r.View()
	if err != nil {
		t.Fatal(err)
	}
	disbursement := view.Disbursements["CHQ-1"]
	if disbursement.Returned != 374_950 {
		t.Fatalf("returned %s", disbursement.Returned)
	}
	if disbursement.Balance() != 0 || !disbursement.Settled() {
		t.Fatalf("balance is %s after the return", disbursement.Balance())
	}

	refuses(t, r, Entry{
		Kind: KindReturn, DisbursementRef: "CHQ-1", Centavos: 1,
		EventDate: day(21),
	}, "more than was ever outstanding")

	// And nothing more can be liquidated against a settled disbursement.
	refuses(t, r, Entry{
		Kind: KindLiquidation, DisbursementRef: "CHQ-1", ReceiptRef: "OR-0002",
		Centavos: 1, EventDate: day(21),
	}, "cannot exceed the funds released")
}

// Correcting a disbursement down below what has already been accounted for
// would leave the ledger claiming more than was released. It is refused, and
// the refusal says it is the correction that cannot be made.
func TestCorrectingADisbursementBelowWhatIsLiquidatedIsRefused(t *testing.T) {
	r := programmeRegister(t)
	disburse(t, r, "CHQ-1", 1_000_000)
	declaring := r.Entries[len(r.Entries)-1].Seq
	liquidate(t, r, "CHQ-1", "OR-0001", 900_000)

	err := refuses(t, r, Entry{
		Kind: KindDisbursement, ProgrammeID: "TWSP-2026-01", DisbursementRef: "CHQ-1",
		Centavos: 800_000, EventDate: day(10), Supersedes: declaring,
		Reason: "the cheque was for less than first recorded",
	}, "correction cannot be made")
	if !strings.Contains(err.Error(), "OR-0001") {
		t.Errorf("the refusal does not name the receipt that no longer fits: %v", err)
	}

	// Cutting it to exactly what is liquidated is fine.
	mustAppend(t, r, Entry{
		Kind: KindDisbursement, ProgrammeID: "TWSP-2026-01", DisbursementRef: "CHQ-1",
		Centavos: 900_000, EventDate: day(10), Supersedes: declaring,
		Reason: "the cheque was for less than first recorded",
	})
	view, err2 := r.View()
	if err2 != nil {
		t.Fatal(err2)
	}
	if view.Disbursements["CHQ-1"].Balance() != 0 {
		t.Fatalf("balance %s", view.Disbursements["CHQ-1"].Balance())
	}
}

func TestLiquidationNeedsItsDisbursementAndItsReceipt(t *testing.T) {
	r := programmeRegister(t)
	refuses(t, r, Entry{
		Kind: KindLiquidation, DisbursementRef: "CHQ-NOPE", ReceiptRef: "OR-1",
		Centavos: 100, EventDate: day(12),
	}, "no disbursement")
	disburse(t, r, "CHQ-1", 1_000)
	refuses(t, r, Entry{
		Kind: KindLiquidation, DisbursementRef: "CHQ-1", Centavos: 100, EventDate: day(12),
	}, "official receipt")
	refuses(t, r, Entry{
		Kind: KindLiquidation, DisbursementRef: "CHQ-1", ReceiptRef: "OR-1",
		Centavos: 0, EventDate: day(12),
	}, "greater than nought")
	refuses(t, r, Entry{
		Kind: KindLiquidation, DisbursementRef: "CHQ-1", ReceiptRef: "OR-1",
		Centavos: 100,
	}, "date on the receipt")
}

func TestDisbursementNeedsAKnownProgrammeAndAUniqueReference(t *testing.T) {
	r := programmeRegister(t)
	refuses(t, r, Entry{
		Kind: KindDisbursement, ProgrammeID: "NOT-A-PROGRAMME", DisbursementRef: "CHQ-1",
		Centavos: 1_000, EventDate: day(10),
	}, "not in this ledger")
	disburse(t, r, "CHQ-1", 1_000)
	refuses(t, r, Entry{
		Kind: KindDisbursement, ProgrammeID: "TWSP-2026-01", DisbursementRef: "CHQ-1",
		Centavos: 2_000, EventDate: day(10),
	}, "already in this ledger")
}

// ---------- the training record ----------

func TestSessionsOnlyBelongToEnrolledScholarsInTheirOwnWindow(t *testing.T) {
	r := programmeRegister(t)
	refuses(t, r, Entry{
		Kind: KindAttendance, ScholarID: "GHOST", Minutes: 60, EventDate: day(3),
	}, "not enrolled")

	enrol(t, r, "S1", "Juan Dela Cruz", 0)
	refuses(t, r, Entry{
		Kind: KindAttendance, ScholarID: "S1", Minutes: 60, EventDate: day(1),
	}, "before they joined")
	refuses(t, r, Entry{
		Kind: KindAttendance, ScholarID: "S1", Minutes: 0, EventDate: day(3),
	}, "not a session")
	refuses(t, r, Entry{
		Kind: KindAttendance, ScholarID: "S1", Minutes: Minutes(MaxSessionMinutes + 1), EventDate: day(3),
	}, "longer than")
}

func TestWithdrawalAndSessionsCannotContradictEachOther(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 3) // sessions on days 3, 4, 5

	// A withdrawal before a session already recorded is refused both ways round.
	refuses(t, r, Entry{
		Kind: KindWithdrawal, ScholarID: "S1", EventDate: day(4),
		Reason: "found work",
	}, "after the withdrawal date")

	mustAppend(t, r, Entry{
		Kind: KindWithdrawal, ScholarID: "S1", EventDate: day(6), Reason: "found work",
	})
	refuses(t, r, Entry{
		Kind: KindAttendance, ScholarID: "S1", Minutes: 60, EventDate: day(7),
	}, "withdrew on")
	refuses(t, r, Entry{
		Kind: KindWithdrawal, ScholarID: "S1", EventDate: day(8), Reason: "again",
	}, "already withdrew")

	// A session on the withdrawal day itself is still allowed: they trained
	// that morning and left that afternoon.
	mustAppend(t, r, Entry{
		Kind: KindAttendance, ScholarID: "S1", Minutes: 60, AttendanceRef: "SHEET-S1", EventDate: day(6),
	})
}

func TestWithdrawalNeedsItsReason(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 1)
	refuses(t, r, Entry{
		Kind: KindWithdrawal, ScholarID: "S1", EventDate: day(9),
	}, "needs its reason")
}

func TestEnrolmentNeedsAKnownProgramme(t *testing.T) {
	r := programmeRegister(t)
	refuses(t, r, Entry{
		Kind: KindEnrolment, ProgrammeID: "NOT-A-PROGRAMME", ScholarID: "S1",
		ScholarName: "Juan Dela Cruz", EventDate: day(2),
	}, "declare the programme")
	enrol(t, r, "S1", "Juan Dela Cruz", 0)
	refuses(t, r, Entry{
		Kind: KindEnrolment, ProgrammeID: "TWSP-2026-01", ScholarID: "S1",
		ScholarName: "Juan Dela Cruz", EventDate: day(2),
	}, "already enrolled")
}

func TestOutcomeKindsBelongWhereTheyBelong(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 1)

	refuses(t, r, Entry{
		Kind: KindOutcome, ScholarID: "S1", OutcomeKind: "nonsense",
		OutcomeRef: "X", EventDate: day(20),
	}, "not an outcome this tool records")
	refuses(t, r, Entry{
		Kind: KindOutcome, ScholarID: "S1", OutcomeKind: "assessment", EventDate: day(20),
	}, "reference of the document")
	// A billing statement belongs to the programme, not to one scholar.
	refuses(t, r, Entry{
		Kind: KindOutcome, ScholarID: "S1", OutcomeKind: "billing-statement",
		OutcomeRef: "BILL-1", EventDate: day(20),
	}, "belongs to the programme")
	// And an assessment result belongs to a scholar, not to the programme.
	refuses(t, r, Entry{
		Kind: KindOutcome, ProgrammeID: "TWSP-2026-01", OutcomeKind: "assessment",
		OutcomeRef: "RWAC-1", EventDate: day(20),
	}, "recorded against a scholar")

	mustAppend(t, r, Entry{
		Kind: KindOutcome, ProgrammeID: "TWSP-2026-01", OutcomeKind: "billing-statement",
		OutcomeRef: "BILL-1", EventDate: day(20),
	})
	view, err := r.View()
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Programmes["TWSP-2026-01"].Documents) != 1 {
		t.Fatal("the programme-level document was not recorded against the programme")
	}
}

// ---------- replay ----------

func TestReplayDerivesEveryTotal(t *testing.T) {
	r := programmeRegister(t)
	enrol(t, r, "S1", "Juan Dela Cruz", 10)
	enrol(t, r, "S2", "Maria Santos", 5)
	disburse(t, r, "CHQ-1", 2_000_000)
	liquidate(t, r, "CHQ-1", "OR-0001", 500_000)
	liquidate(t, r, "CHQ-1", "OR-0002", 500_000)

	view, err := r.View()
	if err != nil {
		t.Fatal(err)
	}
	if view.Scholars["S1"].Trained != 600 || view.Scholars["S2"].Trained != 300 {
		t.Fatalf("training time replayed as %s and %s", view.Scholars["S1"].Trained, view.Scholars["S2"].Trained)
	}
	if view.Scholars["S1"].SessionsWithRef != 10 {
		t.Fatalf("%d of 10 sessions name their sheet", view.Scholars["S1"].SessionsWithRef)
	}
	disbursement := view.Disbursements["CHQ-1"]
	if disbursement.Liquidated != 1_000_000 || disbursement.Balance() != 1_000_000 {
		t.Fatalf("liquidated %s, balance %s", disbursement.Liquidated, disbursement.Balance())
	}
	if len(disbursement.Receipts) != 2 {
		t.Fatalf("%d receipts", len(disbursement.Receipts))
	}
	if got := view.ScholarsOf("TWSP-2026-01"); len(got) != 2 || got[0].ID != "S1" {
		t.Fatalf("scholars came back in the wrong order: %v", got)
	}
	// Replaying twice gives the same answer; there is no state carried over.
	again, err := r.View()
	if err != nil {
		t.Fatal(err)
	}
	if again.Disbursements["CHQ-1"].Balance() != disbursement.Balance() {
		t.Fatal("two replays of the same ledger disagree")
	}
}
