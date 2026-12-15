package scholarship

// Every figure, limit and label this tool uses lives in this file. Read it
// before you rely on any number the tool shows you.
//
// The short version: this tool ships NO TESDA rate, NO per-scholar training
// cost, NO allowance amount, NO circular number and NO filing deadline. Not
// because they do not exist, but because we could not source them to a current
// published document we could quote, and a wrong figure on a liquidation
// report is worse than no figure at all. Everything that drives a verdict is
// typed in by the provider, carries the provider's own note of where it came
// from, and is shown as unconfirmed until the provider says they have checked
// it.
//
// What this tool does assert, it asserts because it is arithmetic: a peso is
// one hundred centavos, a receipt cannot be claimed twice, and a balance is
// what was released minus what was liquidated minus what was returned.

// ---------- what we did source ----------

// Citation is one named instrument this tool points at, with where we read it
// and what we could not settle about it. Nothing in this list is quoted as a
// figure the tool relies on: a provider's own copy of their current Omnibus
// Guidelines is the one that counts, and every figure taken from one of these
// is an editable parameter marked unconfirmed until the provider confirms it.
type Citation struct {
	Instrument string `json:"instrument"`
	Issued     string `json:"issued"`
	What       string `json:"what"`
	Where      string `json:"where"`
	Caveat     string `json:"caveat"`
}

// Citations lists the named instruments behind this tool. The TESDA circulars
// are reissued every year — the number changes with the fiscal year, and the
// Schedule of Costs is amended mid-year — so a circular named here is a
// pointer to the series, not a figure to rely on.
func Citations() []Citation {
	return []Citation{
		{
			Instrument: TESDAAct + ", section 32 (Scholarship Grants)",
			Issued:     "approved 25 August 1994",
			What: "The Authority shall adopt a system of allocation and funding of " +
				"scholarship grants responsive to the technical education and skills " +
				"development needs of the different regions. This is the authority TWSP " +
				"and STEP are run under.",
			Where: "Republic Act No. 7796",
			Caveat: "Neither TWSP nor STEP has an enabling statute of its own. They are " +
				"section 32 programmes funded through the annual General Appropriations Act, " +
				"which is why no programme-specific law is cited anywhere in this tool.",
		},
		{
			Instrument: "TESDA Circular No. 014, series of 2026 — Omnibus Guidelines for the " +
				"Implementation of FY 2026 TESDA Scholarship Programs",
			Issued: "02 February 2026; supersedes TESDA Circular Nos. 014, 014-A and 014-B, s. 2025",
			What: "The documents a provider submits for payment, and the attendance " +
				"thresholds that decide how much of a trainee's training cost may be claimed.",
			Where: "tesda.gov.ph circulars index; the file is served from intranet.tesda.gov.ph",
			Caveat: "The Omnibus Guidelines are REISSUED EVERY FISCAL YEAR under a new circular " +
				"number, and amended in-year by lettered addenda. The circular numbered here was " +
				"current when this tool was written. Read your own current copy: it is the one " +
				"your payment is assessed against.",
		},
		{
			Instrument: "TESDA Circular No. 015, series of 2026 — Schedule of Costs of TESDA " +
				"Scholarship Programs",
			Issued: "12 February 2026; supersedes TESDA Circular Nos. 010, 010-A and 010-B, s. 2025",
			What: "The per-qualification training cost, assessment fee and training support " +
				"fund. This is where the amounts you type into this tool come from.",
			Where: "tesda.gov.ph circulars index; the file is served from intranet.tesda.gov.ph",
			Caveat: "THIS TOOL SHIPS NONE OF THOSE FIGURES. The schedule is a long " +
				"per-qualification table that is amended mid-year, and a stale rate in a tool " +
				"is worse than no rate. Read your own qualification's row and type the figures in.",
		},
	}
}

// VocabularyNote is shown wherever this tool says "liquidation", because the
// word is the provider's and not TESDA's.
const VocabularyNote = "This tool says \"liquidation\", because that is what " +
	"providers call accounting for scholarship funds. TESDA's own scholarship " +
	"issuances do not use the word: they say BILLING DOCUMENTS and BILLING " +
	"STATEMENT, and payment is made in tranches against those. If you are " +
	"searching your Omnibus Guidelines for \"liquidation\" and finding nothing, " +
	"that is why — search for \"billing\"."

// ---------- the attendance thresholds ----------
//
// The Omnibus Guidelines tie how much of a trainee's training cost may be
// claimed to how much of the nominal duration that trainee actually attended,
// in bands. That link is the single most common reason a scholarship claim is
// cut: a provider bills the full training cost for a trainee who attended two
// thirds of the programme, and the difference is disallowed.
//
// The bands below are what this tool read from the FY 2026 Omnibus
// Guidelines. THEY ARE SHIPPED UNCONFIRMED and this tool treats them that
// way: until the provider confirms them against their own current copy, every
// claimable figure is marked unconfirmed and the packet stays a draft for
// that reason. They are editable, because they are reissued annually.

// AttendanceBand is one threshold: a trainee who attended at least MinPercent
// of the programme's required training time may be billed ClaimPercent of the
// training cost.
type AttendanceBand struct {
	MinPercent   int    `json:"minPercent"`
	ClaimPercent int    `json:"claimPercent"`
	Note         string `json:"note"`
}

// DefaultBands are the bands this tool ships, unconfirmed.
func DefaultBands() []AttendanceBand {
	return []AttendanceBand{
		{MinPercent: 0, ClaimPercent: 0, Note: "below half the required training time — no training cost claimable for this trainee"},
		{MinPercent: 50, ClaimPercent: 50, Note: "at least half but under four fifths — half the training cost claimable"},
		{MinPercent: 80, ClaimPercent: 100, Note: "at least four fifths — the whole training cost claimable"},
	}
}

// BandsSource is the annotation that travels with the bands everywhere they
// are shown.
const BandsSource = "Attendance thresholds as read from TESDA Circular No. 014, " +
	"s. 2026 (Omnibus Guidelines for the Implementation of FY 2026 TESDA " +
	"Scholarship Programs, issued 02 February 2026). UNCONFIRMED BY THIS TOOL — " +
	"the Omnibus Guidelines are reissued every fiscal year under a new circular " +
	"number and amended in-year, so confirm these bands against your own current " +
	"copy before you bill anything on them."

// ---------- the documents TESDA names ----------

// BillingDocument is one document the Omnibus Guidelines name in the payment
// packet, and what this tool can and cannot do about it.
type BillingDocument struct {
	Name     string `json:"name"`
	Produced string `json:"producedBy"`
	ThisTool string `json:"thisTool"`
}

// DocumentsSource is the annotation that travels with the document list, the
// way BandsSource travels with the bands. Both came out of the same issuance
// and both are confirmed by the same tick, because the tick is the provider
// saying they have read their own current copy of it.
const DocumentsSource = "Document list as read from TESDA Circular No. 014, " +
	"s. 2026 (Omnibus Guidelines for the Implementation of FY 2026 TESDA " +
	"Scholarship Programs, issued 02 February 2026). UNCONFIRMED BY THIS TOOL, " +
	"and NOT A CLOSED LIST: the Affidavit of Undertaking a provider signs binds " +
	"them to submit any other document TESDA or the Commission on Audit asks " +
	"for. Your provincial or district office's own checklist is the one that counts."

// BillingDocuments is the document list as this tool read it from the FY 2026
// Omnibus Guidelines. It is a reference list, not a claim that your packet is
// complete when these exist: the Affidavit of Undertaking a provider signs
// binds them to submit any other document TESDA or the Commission on Audit
// asks for, so no checklist anywhere — including this one — closes.
func BillingDocuments() []BillingDocument {
	return []BillingDocument{
		{
			Name:     "Billing statement",
			Produced: "the provider",
			ThisTool: "This tool does NOT produce your billing statement. It assembles the " +
				"supporting record behind it and records the statement's own reference.",
		},
		{
			Name:     "The approved trainee report generated from T2MIS or BSRS (the MIS-03 series / terminal report)",
			Produced: "TESDA's own systems — T2MIS or BSRS",
			ThisTool: "This tool cannot generate it and does not try: it is produced from the " +
				"trainee profiles encoded in TESDA's system. Export it there and record its " +
				"reference here.",
		},
		{
			Name:     "Daily attendance sheet for the training duration",
			Produced: "T2MIS or BSRS where applicable, otherwise the annex form on the provider's letterhead",
			ThisTool: "This tool holds the session totals in minutes and the reference of the " +
				"sheet each session was taken from. It is not an attendance sheet and does not " +
				"replace one.",
		},
	}
}

// ---------- what we could not source ----------

// Unsourced lists, in the tool's own words, every figure or layout a provider
// might expect this tool to know and that it deliberately does not. The
// interface, the README and the Pages explainer all show this list; it is
// written once, here.
var Unsourced = []string{
	"The prescribed layout of the packet. The Omnibus Guidelines name the " +
		"DOCUMENTS a provider submits for payment, and there are named, " +
		"revision-controlled annex forms for the attendance sheet and the " +
		"achievement report. There is NO prescribed form or field layout for the " +
		"billing statement or for the packet as a whole, and we found none. The " +
		"packet this tool assembles therefore uses ITS OWN working layout. See the " +
		"notice on the packet itself.",
	"Per-scholar training cost, assessment fee and training support fund " +
		"amounts. These are set per qualification in TESDA's Schedule of Costs " +
		"circular, which is reissued annually and amended in-year. This tool ships " +
		"NONE of them: you read your own qualification's row and type the figures in.",
	"Liquidation or billing deadlines. We could not source a current deadline " +
		"we were confident enough to print, so this tool sets none and warns of " +
		"none. Your own TESDA provincial or district office and your funding " +
		"document say when the billing is due.",
	"Required training hours per qualification. These come from the " +
		"promulgated Training Regulation for the qualification and the Schedule of " +
		"Costs row, and they differ for every qualification. You enter the hours " +
		"for your programme and record where you got the figure.",
	"The attendance thresholds that decide how much is claimable. These ARE in " +
		"the Omnibus Guidelines, and this tool ships what it read there — but " +
		"unconfirmed, because the Guidelines are reissued every fiscal year. " +
		"Confirm them against your own copy; until you do, nothing this tool says " +
		"about a claimable amount is more than arithmetic on an unconfirmed band.",
	"Whether your packet is complete. The Affidavit of Undertaking a provider " +
		"signs binds them to submit any other document TESDA or the Commission on " +
		"Audit asks for, and the provincial office may verify a sample of scholars " +
		"directly before paying. No checklist closes — including this tool's.",
}

// ---------- rounding and units ----------
//
// Money is held as an integer number of centavos, never as a decimal or a
// floating-point number, and the unit is written next to the figure in the
// interface and in every export.
//
// No division is performed on money anywhere in this tool. A balance is
// amount − liquidated − returned, all integer subtraction, so no rounding
// occurs and none needs to be stated for money. Nothing is apportioned, split
// or pro-rated: if a provider needs a per-scholar share of a programme-level
// disbursement, they work it out themselves and record the amount they
// actually released.
//
// Training time is held as an integer number of MINUTES and compared in
// minutes. The percentage shown against a programme's required hours is
// floored to a whole per cent and is decoration only — every completeness
// verdict compares minutes exactly, so a scholar one minute short is short.

// RoundingStatement is shown in the interface and printed on every export.
const RoundingStatement = "Money is stored, added and subtracted as whole " +
	"centavos. Released, liquidated, returned and the balance are integer " +
	"arithmetic with no division at all, so no rounding occurs in any of them. " +
	"The one division in this tool is the claimable share of a training cost, " +
	"cost x band / 100, which is FLOORED to the centavo — rounded down, never " +
	"up, so the tool never produces a larger claim than the exact share. " +
	"Training time is stored and compared as whole minutes. The attendance " +
	"percentage is floored to a whole per cent before it is matched to a band, " +
	"so a trainee on 79.9 per cent is in the 50 per cent band."

// CentavosPerPeso is the only currency conversion in the tool.
const CentavosPerPeso = 100

// ---------- sanity caps ----------
//
// These exist so a typo or a broken import cannot produce nonsense or
// overflow a sum, not because any rule sets them.

const (
	// MaxCentavos caps one money entry at one billion pesos. Any real figure
	// is orders of magnitude below it, and the cap keeps every running total
	// inside the range a browser can hold exactly as well as inside int64.
	MaxCentavos = int64(100_000_000_000)

	// MaxSessionMinutes caps one attendance entry at twenty-four hours, so a
	// figure typed in minutes where hours were meant is caught at the form.
	MaxSessionMinutes = 24 * 60

	// MaxRequiredMinutes caps a programme's required training time at ten
	// thousand hours, far beyond any TVET qualification.
	MaxRequiredMinutes = 10_000 * 60

	// MaxTextLen caps every free-text field, so a pasted document cannot
	// bloat the data file.
	MaxTextLen = 500

	// MaxEntries caps the ledger. A provider runs batches of tens of
	// scholars, not millions of ledger entries.
	MaxEntries = 200_000
)

// ---------- the named programmes ----------
//
// TESDA, TWSP and STEP are real. The Technical Education and Skills
// Development Authority was created by the Technical Education and Skills
// Development Act of 1994 (Republic Act No. 7796). The Training for Work
// Scholarship Program (TWSP) and the Special Training for Employment Program
// (STEP) are TESDA scholarship programmes delivered through accredited TVET
// providers.
//
// That is the whole of what this tool asserts about them. It quotes no
// circular, no guideline number, no rate and no deadline, because we could
// not source one we were confident enough to print. Where your funding
// document or your district office says something different from this tool,
// they are right and this tool is wrong.

// TESDAAct is the one statute this tool names.
const TESDAAct = "Technical Education and Skills Development Act of 1994 (Republic Act No. 7796)"

// ---------- sibling tools ----------
//
// Open MSME has tools for the jobs either side of this one. This tool records
// a REFERENCE to what they produce and does not reimplement any of them, so
// there is one place for each fact rather than two that disagree.

// Sibling is a neighbouring tool and the job this tool leaves to it.
type Sibling struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	Does  string `json:"does"`
}

// Siblings is shown in the interface and in the explainer.
func Siblings() []Sibling {
	return []Sibling{
		{
			Slug:  "tesda-utpras-program-registration",
			Title: "TESDA UTPRAS Program Registration",
			Does: "Getting the programme registered under UTPRAS in the first " +
				"place. This tool assumes your programme is already registered and " +
				"holds your own registration reference as text.",
		},
		{
			Slug:  "audit-grade-attendance-qr-selfie",
			Title: "Audit-grade Attendance (QR + selfie)",
			Does: "Capturing attendance at the session itself, with evidence. " +
				"This tool holds the session totals in minutes and a reference to " +
				"the capture record; it does no capture and stores no photograph.",
		},
		{
			Slug:  "tvet-competency-based-assessment",
			Title: "TVET Competency-based Assessment",
			Does: "Running competency assessment and tracking certification. " +
				"This tool records that an assessment result exists, by its " +
				"reference; it does not assess anybody or decide a result.",
		},
		{
			Slug:  "trainee-placement-retention-outcome",
			Title: "Trainee Placement & Retention Outcome",
			Does: "Employment outcomes and retention after training. This tool " +
				"records a placement reference as one packet document; it does not " +
				"track retention over time.",
		},
		{
			Slug:  "skilling-scheme-batch-milestone-payment",
			Title: "Skilling Scheme Batch Milestone Payment",
			Does: "The Indian counterpart — PMKVY batch milestone tranches. " +
				"Different scheme, different country, different arithmetic; this " +
				"tool is Philippines-only.",
		},
	}
}
