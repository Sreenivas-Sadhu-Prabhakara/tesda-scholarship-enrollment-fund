package scholarship

import (
	"encoding/csv"
	"fmt"
	"strings"
)

// THIS FILE IS THE WHOLE OF THE PACKET LAYOUT. Every section, every column
// heading and every line of the assembled document is defined here and
// nowhere else, so that when the layout has to change — and it will — there
// is one file to change it in.
//
// ─────────────────────────────────────────────────────────────────────────
// READ THIS BEFORE YOU SUBMIT ANYTHING THIS TOOL PRODUCES
//
// THE LAYOUT BELOW IS THIS TOOL'S OWN WORKING LAYOUT. IT IS NOT TESDA'S
// PRESCRIBED FORMAT, AND IT IS NOT A PUBLISHED FORM.
//
// What we could source: TESDA's scholarship Omnibus Guidelines name the
// DOCUMENTS a provider submits for payment — a billing statement, the trainee
// report generated from T2MIS or BSRS, and the daily attendance sheet — and
// the Guidelines carry named, revision-controlled annex forms for the
// attendance sheet and the learners' achievement report.
//
// What we could not source: any prescribed form, field layout, column order
// or cover sheet for the billing statement itself, or for the packet as a
// whole. We looked, and we did not find one. TESDA's issuances define the
// packet as a list of documents, not as a form.
//
// So this tool lays the supporting record out in a shape of its own choosing.
// It is a working sheet: it is meant to be read alongside your own billing
// statement and the documents your provincial or district office asks for,
// and to be checked against their current checklist before it goes anywhere.
// A provider who submits this as though it were the required format has been
// let down by this tool, which is why the notice below is printed at the head
// of every packet, shown in the interface, and repeated in the README and in
// the explainer.
// ─────────────────────────────────────────────────────────────────────────

// LayoutName names this layout, with a version, so that a packet printed last
// year can be told apart from one printed today.
const LayoutName = "Open MSME working packet layout v1"

// LayoutIsPrescribed is false, and there is no code path that sets it true.
// If a prescribed layout is ever sourced, it goes in this file beside this
// one and this constant stays false for the layout it describes.
const LayoutIsPrescribed = false

// LayoutNotice is the one sentence this tool will not let a provider miss. It
// is printed at the head of every assembled packet, shown in the interface
// above the packet, and quoted in the README and the explainer — all from
// here, so there is one wording and it cannot drift.
const LayoutNotice = "THIS LAYOUT IS THIS TOOL'S OWN, NOT TESDA'S PRESCRIBED " +
	"FORMAT. No published TESDA form or field layout for the billing packet " +
	"could be sourced, so the sections and columns below were chosen by this " +
	"tool. Check them against your current Omnibus Guidelines and your " +
	"provincial or district office's own checklist before you submit anything " +
	"based on this. Every packet this tool produces is a DRAFT for that reason."

// Section is one part of the packet: what it is for, and the columns it
// carries where it is a table.
type Section struct {
	Title   string   `json:"title"`
	Purpose string   `json:"purpose"`
	Columns []string `json:"columns,omitempty"`
}

// Sections is the packet's shape. The two schedules' column orders are read
// from here by both the rendered document and the CSV exports, so a change to
// a heading changes every place it appears.
func Sections() []Section {
	return []Section{
		{
			Title: "A. Notice",
			Purpose: "The layout notice, the rounding statement, and what this tool did and did " +
				"not source. Printed first so it cannot be skipped.",
		},
		{
			Title:   "B. Provider and programme",
			Purpose: "Who is submitting, under which scheme, for which qualification, and the required training time with the basis the provider recorded for it.",
		},
		{
			Title: "C. Completeness",
			Purpose: "Every requirement this tool checked, what the ledger holds against it, and the rule the " +
				"verdict came from. Anything missing is listed here first and by name.",
		},
		{
			Title:   "D. Scholar schedule",
			Purpose: "One line per scholar: enrolment, training time against the requirement, what became of them, and the outcome document on file.",
			Columns: scholarColumns,
		},
		{
			Title:   "E. Fund schedule",
			Purpose: "One line per disbursement and per receipt or return against it, with the balance replayed from the ledger.",
			Columns: fundColumns,
		},
		{
			Title:   "F. Ledger references",
			Purpose: "The ledger entries every line above was read from, and the hash-chain verification, so that any figure can be traced back to the entry that produced it.",
		},
	}
}

// scholarColumns is the scholar schedule's column order.
var scholarColumns = []string{
	"Scholar reference",
	"Name",
	"Identifier kind",
	"Identifier",
	"Address",
	"Enrolled on",
	"Sessions",
	"Training time (h.mm)",
	"Training time (minutes)",
	"Required (minutes)",
	"Per cent of required",
	"Attendance band",
	"Claimable training cost (PHP)",
	"Disposition",
	"Outcome documents",
	"Missing",
}

// fundColumns is the fund schedule's column order.
var fundColumns = []string{
	"Disbursement reference",
	"Line",
	"Date",
	"Receipt or reference",
	"Payee",
	"Particulars",
	"Amount (PHP)",
	"Ledger entry",
}

// Render writes the packet out as plain text, the way it would be read on
// paper.
//
// It REFUSES to render an incomplete packet. There is no flag, no option and
// no query parameter that overrides this: a document that looks like a packet
// is a document somebody will submit, and a packet assembled around a missing
// receipt or a missing training record is exactly the submission that gets
// disallowed. The error names everything that is missing, so the refusal is
// also the to-do list.
func Render(p *Packet) (string, error) {
	if !p.Complete {
		return "", &IncompleteError{Blocking: p.Blocking}
	}

	var out strings.Builder
	line := func(format string, args ...any) {
		fmt.Fprintf(&out, format+"\n", args...)
	}
	rule := func() { line("%s", strings.Repeat("-", 78)) }

	line("DRAFT — %s", LayoutName)
	rule()
	line("%s", wrap(LayoutNotice, 78))
	line("")
	line("Draft because:")
	for index, reason := range p.DraftReasons {
		line("  %d. %s", index+1, wrapIndent(reason, 74, "     "))
	}
	line("")
	line("Rounding: %s", wrapIndent(p.Rounding, 68, "          "))
	line("")
	line("%s", wrap(VocabularyNote, 78))
	rule()

	line("PROVIDER AND PROGRAMME")
	line("  Provider            %s", p.Provider.Name)
	line("  Provider reference  %s", p.Provider.AccreditationRef)
	line("  Address             %s", p.Provider.Address)
	line("  TESDA office        %s", p.Provider.DistrictOffice)
	line("  Focal person        %s", p.Provider.FocalPerson)
	line("  Programme           %s", p.Prog.ID)
	line("  Scheme              %s", p.Prog.Scheme.Label())
	line("  Qualification       %s", p.Prog.Qualification)
	line("  Funding reference   %s", p.Prog.FundingRef)
	line("  Required training   %s (basis: %s) — %s",
		p.Prog.RequiredHours, orNone(p.Prog.HoursBasis), confirmedWord(p.Prog.HoursConfirmed))
	if p.Prog.TrainingCost > 0 {
		line("  Training cost       %s per scholar, the provider's own figure", p.Prog.TrainingCost)
	}
	line("  Packet as of        %s", p.AsOf)
	rule()

	line("COMPLETENESS — every requirement checked, and the rule it came from")
	for _, check := range p.Checks {
		line("  [%s] %s", strings.ToUpper(string(check.Status)), check.Item)
		line("        found:       %s", wrapIndent(check.Found, 60, "                     "))
		line("        requirement: %s", wrapIndent(check.Requirement, 60, "                     "))
		line("        source:      %s", wrapIndent(check.Source, 60, "                     "))
		if !check.Confirmed {
			line("        NOT CONFIRMED — check this against your own copy before you bill on it.")
		}
	}
	rule()

	line("SCHOLAR SCHEDULE")
	for _, scholar := range p.Scholars {
		line("  %s  %s", scholar.ScholarID, scholar.Name)
		line("        enrolled %s · %d session(s) · %s of %s (%d%%)",
			scholar.EnrolledOn, scholar.Sessions, scholar.Trained,
			p.Prog.RequiredHours, scholar.PercentOfRequired)
		line("        %s", scholar.Disposition)
		if scholar.HasClaimable {
			line("        band: %s", wrapIndent(scholar.Band, 60, "              "))
			line("        claimable: %s", scholar.Claimable)
		}
		for _, outcome := range scholar.Outcomes {
			line("        outcome: %s %s (%s), ledger entry %d", outcome.Kind, outcome.Reference, outcome.On, outcome.Seq)
		}
	}
	rule()

	line("FUND SCHEDULE")
	for _, disbursement := range p.Funds {
		line("  %s  released %s on %s (ledger entry %d)",
			disbursement.Ref, disbursement.Amount, disbursement.ReleasedOn, disbursement.Seq)
		if disbursement.Particulars != "" {
			line("        %s", disbursement.Particulars)
		}
		for _, receipt := range disbursement.Receipts {
			line("        receipt %s  %s  %s  %s  (entry %d)",
				receipt.ReceiptRef, receipt.On, receipt.Amount, receipt.Particulars, receipt.Seq)
		}
		for _, returned := range disbursement.Returns {
			line("        returned %s  %s  %s  (entry %d)",
				returned.Amount, returned.On, returned.ReceiptRef, returned.Seq)
		}
		line("        liquidated %s · returned %s · balance %s",
			disbursement.Liquidated, disbursement.Returned, disbursement.Balance())
	}
	line("")
	line("  TOTAL released    %s", p.Totals.Released)
	line("  TOTAL liquidated  %s over %d receipt(s)", p.Totals.Liquidated, p.Totals.Receipts)
	line("  TOTAL returned    %s", p.Totals.Returned)
	line("  BALANCE           %s   (released − liquidated − returned, replayed from the ledger)", p.Totals.Outstanding)
	if p.HasClaimable {
		line("  CLAIMABLE         %s   (sum of the per-scholar bands above — confirm the bands before billing on this)", p.Claimable)
	}
	rule()

	line("WHAT THIS TOOL DID NOT SOURCE")
	for index, item := range Unsourced {
		line("  %d. %s", index+1, wrapIndent(item, 74, "     "))
	}
	rule()
	line("DRAFT — %s. %s", LayoutName, "Not TESDA's prescribed format.")
	return out.String(), nil
}

// IncompleteError is the refusal to render an incomplete packet, carrying
// everything that is missing.
type IncompleteError struct {
	Blocking []string
}

func (e *IncompleteError) Error() string {
	var out strings.Builder
	out.WriteString("this packet is NOT complete and will not be assembled. ")
	fmt.Fprintf(&out, "%d thing(s) are missing or unaccounted for:", len(e.Blocking))
	for _, item := range e.Blocking {
		out.WriteString("\n  · " + item)
	}
	return out.String()
}

// ScholarScheduleCSV writes the scholar schedule for a spreadsheet, in the
// column order defined above.
//
// It refuses an incomplete packet for the same reason Render does: a CSV of
// scholars opens in a spreadsheet looking every bit as finished as the
// document, and is easier to attach to an email.
func ScholarScheduleCSV(p *Packet) (string, error) {
	if !p.Complete {
		return "", &IncompleteError{Blocking: p.Blocking}
	}
	var out strings.Builder
	writer := csv.NewWriter(&out)
	_ = writer.Write([]string{"# " + LayoutName + " — DRAFT — " + LayoutNotice})
	_ = writer.Write([]string{"# Rounding: " + RoundingStatement})
	_ = writer.Write([]string{"# Money is in pesos and centavos. Training time is in whole minutes; the h.mm column is for reading."})
	_ = writer.Write(scholarColumns)
	for _, scholar := range p.Scholars {
		outcomes := []string{}
		for _, outcome := range scholar.Outcomes {
			outcomes = append(outcomes, fmt.Sprintf("%s %s (%s)", outcome.Kind, outcome.Reference, outcome.On))
		}
		claimable := ""
		if scholar.HasClaimable {
			claimable = scholar.Claimable.Pesos()
		}
		_ = writer.Write([]string{
			scholar.ScholarID,
			scholar.Name,
			scholar.IdentifierKind,
			scholar.Identifier,
			scholar.Address,
			scholar.EnrolledOn.String(),
			fmt.Sprintf("%d", scholar.Sessions),
			scholar.Trained.Hours(),
			fmt.Sprintf("%d", int(scholar.Trained)),
			fmt.Sprintf("%d", int(p.Prog.RequiredHours)),
			fmt.Sprintf("%d", scholar.PercentOfRequired),
			scholar.Band,
			claimable,
			scholar.Disposition,
			strings.Join(outcomes, "; "),
			strings.Join(scholar.Missing, "; "),
		})
	}
	writer.Flush()
	return out.String(), writer.Error()
}

// FundScheduleCSV writes the fund schedule for a spreadsheet: one line for
// each disbursement, then one for each receipt and return against it, then
// its balance.
func FundScheduleCSV(p *Packet) (string, error) {
	if !p.Complete {
		return "", &IncompleteError{Blocking: p.Blocking}
	}
	var out strings.Builder
	writer := csv.NewWriter(&out)
	_ = writer.Write([]string{"# " + LayoutName + " — DRAFT — " + LayoutNotice})
	_ = writer.Write([]string{"# Rounding: " + RoundingStatement})
	_ = writer.Write([]string{"# Every amount is in pesos and centavos. Balances are released minus liquidated minus returned, replayed from the ledger."})
	_ = writer.Write(fundColumns)
	for _, disbursement := range p.Funds {
		_ = writer.Write([]string{
			disbursement.Ref, "released", disbursement.ReleasedOn.String(), disbursement.Ref,
			disbursement.Payee, disbursement.Particulars, disbursement.Amount.Pesos(),
			fmt.Sprintf("%d", disbursement.Seq),
		})
		for _, receipt := range disbursement.Receipts {
			_ = writer.Write([]string{
				disbursement.Ref, "liquidated", receipt.On.String(), receipt.ReceiptRef,
				receipt.Payee, receipt.Particulars, receipt.Amount.Pesos(),
				fmt.Sprintf("%d", receipt.Seq),
			})
		}
		for _, returned := range disbursement.Returns {
			_ = writer.Write([]string{
				disbursement.Ref, "returned", returned.On.String(), returned.ReceiptRef,
				"", returned.Note, returned.Amount.Pesos(),
				fmt.Sprintf("%d", returned.Seq),
			})
		}
		_ = writer.Write([]string{
			disbursement.Ref, "balance", p.AsOf.String(), "", "",
			"released minus liquidated minus returned", disbursement.Balance().Pesos(), "",
		})
	}
	_ = writer.Write([]string{
		"ALL", "total released", p.AsOf.String(), "", "", "", p.Totals.Released.Pesos(), "",
	})
	_ = writer.Write([]string{
		"ALL", "total liquidated", p.AsOf.String(), "", "",
		fmt.Sprintf("%d receipt(s)", p.Totals.Receipts), p.Totals.Liquidated.Pesos(), "",
	})
	_ = writer.Write([]string{
		"ALL", "total returned", p.AsOf.String(), "", "", "", p.Totals.Returned.Pesos(), "",
	})
	_ = writer.Write([]string{
		"ALL", "balance", p.AsOf.String(), "", "", "", p.Totals.Outstanding.Pesos(), "",
	})
	writer.Flush()
	return out.String(), writer.Error()
}

// ---------- small helpers for the rendered document ----------

func orNone(text string) string {
	if strings.TrimSpace(text) == "" {
		return "none recorded"
	}
	return text
}

// confirmedWord describes whether the provider has checked a figure against
// the document it came from. It is used only where there IS such a document:
// a requirement that is this tool's own choice has nothing outside it to
// confirm, and says so in its source line instead.
func confirmedWord(confirmed bool) string {
	if confirmed {
		return "confirmed by you against the document it came from"
	}
	return "NOT CONFIRMED by you against the document it came from"
}

// wrap breaks text to a width on word boundaries.
func wrap(text string, width int) string { return wrapIndent(text, width, "") }

// wrapIndent breaks text to a width and indents every line after the first.
func wrapIndent(text string, width int, indent string) string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}
	var out strings.Builder
	length := 0
	for index, word := range words {
		switch {
		case index == 0:
			out.WriteString(word)
			length = len(word)
		case length+1+len(word) > width:
			out.WriteString("\n" + indent + word)
			length = len(word)
		default:
			out.WriteString(" " + word)
			length += 1 + len(word)
		}
	}
	return out.String()
}
