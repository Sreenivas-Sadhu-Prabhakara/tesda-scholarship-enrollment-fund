# TESDA Scholarship Enrolment & Fund-Liquidation Packager

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, offline tools for
micro and small businesses in India and the Philippines.

> **Read this first.** No published TESDA form or field layout for the billing packet could be sourced.
> The packet this tool assembles uses **this tool's own working layout, not TESDA's prescribed format**.
> Check it against your current Omnibus Guidelines and your provincial or district office's own
> checklist before you submit anything based on it. Every packet this tool produces is stamped **DRAFT**
> for exactly that reason, and there is no option anywhere that removes the stamp.

> **A note on the word "liquidation."** This tool says it, because that is what providers call accounting
> for scholarship funds. TESDA's own scholarship issuances do not use the word: they say **billing
> documents** and **billing statement**, and payment is made in tranches against those. If you are
> searching your Omnibus Guidelines for "liquidation" and finding nothing, that is why — search for
> "billing".

## What it does

A TVET provider delivering a **TWSP** or **STEP** scholarship has to be able to show, per scholar, that
the training happened and that the money was spent on it. This tool keeps that record and tells you what
is missing from it.

- **Enrols scholars** against a programme you declare, with the date, the name as it appears on their
  own documents, and whatever identifier you record for them.
- **Tracks training hours** session by session, against the **required training time you enter for that
  programme**. A scholar with no attendance entries reads as **NO TRAINING HOURS RECORDED** — a missing
  training record — and never as a scholar who satisfied nought hours. Those are different problems and
  this tool never collapses them.
- **Records funds released, receipts, and returned balances** in whole centavos. A receipt can be
  claimed **once**. A liquidation can never exceed the funds released. The balance is `released −
  liquidated − returned`, worked out by replaying the ledger every time it is asked for.
- **Works out what is claimable** from the attendance band a trainee falls in, where you have entered a
  training cost — and marks the figure unconfirmed until you have checked the bands against your own
  current Omnibus Guidelines.
- **Assembles the packet — or refuses to.** While anything is missing, there is no document. The
  refusal names every missing item and is itself the to-do list.
- **Every verdict names the rule it came from** and says whether the figure behind that rule has been
  confirmed by you. There is no bare yes or no anywhere in this tool.

## Who it's for

TVET providers in the **Philippines** delivering TESDA scholarship programmes — **TWSP** (Training for
Work Scholarship Program) and **STEP** (Special Training for Employment Program) — and the registrar or
scholarship focal person who assembles the billing documents.

It is for the provider who has the attendance sheets in one folder, the receipts in another, and no way
of telling, before the packet goes in, which scholar is missing an outcome document.

## The named rules it implements

| Rule | Where it comes from | What this tool does with it | Confirmed? |
|---|---|---|---|
| TESDA runs scholarship grants | **Technical Education and Skills Development Act of 1994 (Republic Act No. 7796)**, section 32 | The only statute this tool names. TWSP and STEP have **no enabling statute of their own** — they are section 32 programmes funded through the annual General Appropriations Act, which is why no programme-specific law is cited anywhere here. | yes |
| The documents in the payment packet — a billing statement, the trainee report generated from T2MIS or BSRS, the daily attendance sheet | **TESDA Circular No. 014, s. 2026** — Omnibus Guidelines for the Implementation of FY 2026 TESDA Scholarship Programs, issued 02 February 2026 | Shown as a reference list, with what this tool can and cannot evidence against each. The billing statement is yours; the trainee report comes out of TESDA's system; this tool produces neither. | **you confirm it** |
| Attendance decides how much of a trainee's training cost is claimable, in bands | the same Omnibus Guidelines | Editable bands in one place, shipped **unconfirmed**. Until you confirm them, every claimable figure is marked unconfirmed and the packet stays a draft for that reason as well. | **you confirm it** |
| Required training time per qualification | the promulgated **Training Regulation** for the qualification, and your Schedule of Costs row | **This tool ships no figure for any qualification.** You enter it per programme and record where you got it. | **you confirm it** |
| Per-scholar training cost, assessment fee, training support fund | **TESDA Circular No. 015, s. 2026** — Schedule of Costs of TESDA Scholarship Programs, issued 12 February 2026 | **This tool ships none of these figures.** You read your own qualification's row and type the amounts in. | n/a — yours |

**The circular numbers rotate every fiscal year** and the Schedule of Costs is amended in-year by
lettered addenda. The circulars named above were current when this tool was written. Your own current
copy is the one your payment is assessed against — if it differs from anything here, it is right and
this tool is wrong.

## Install & run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o tesda-scholarship-enrollment-fund .
./tesda-scholarship-enrollment-fund

# or run it straight from the source directory
go run .

# choose a different port or data file
./tesda-scholarship-enrollment-fund -addr 127.0.0.1:20285 -data ~/scholarships.json

# run the tests
go test ./...
```

Then open `http://127.0.0.1:20285/`. It binds to the loopback address, so it is not reachable from your
network unless you deliberately change `-addr`.

Start under **Settings & scope**: enter your provider details, then read the attendance bands and either
confirm them against your own copy of the Omnibus Guidelines or replace them with your own. Then declare
a programme, enter its required training time, and enrol your scholars.

## The ledger

Everything is one **append-only ledger**. There is no edit path and no delete path — not in the
interface, not in the API, not in the domain. `POST /api/entry` is the only way an entry is created, and
there is no `PUT` or `DELETE` for one.

- A mistake is corrected by a **new entry** that names the entry it supersedes and says why. Both stay
  in the ledger; the superseded one is shown struck through with the reason beside it and stops counting
  towards any total.
- An entry that should never have been made at all is **voided** — which, again, adds an entry.
- **Nothing can be back-dated.** The moment an entry was recorded is stamped by the tool from the clock
  and no caller can set it. The date you assert something happened on is a separate, separately-labelled
  field, and the two are shown apart everywhere.
- **No balance is stored.** Hours trained, funds released, funds liquidated, funds returned, the
  outstanding balance — every one is produced by replaying the entries from the first one, each time it
  is asked for. There is no running total to drift or to be quietly wrong.

### Tamper-evident

That phrase is used here because it is implemented, not as a slogan. Each entry carries a **SHA-256**
hash over the previous entry's hash together with its own content. **Verify the chain** re-walks it and
names the first entry where it breaks; every entry after that one is unverifiable too, because each
hash is computed over the one before it. There is a test that serialises a ledger, edits an amount in it
the way a text editor would, reads it back and checks that the break is reported at that entry.

If the chain is broken when the tool starts, **the tool will not open the file** and says which entry is
at fault. A chain this tool wrote cannot break, so a break means the file was changed by something else.
Showing balances read off a ledger nobody can vouch for would be worse than not opening at all.

This is evidence of tampering, not prevention of it: anyone who can write the file can rewrite the whole
chain. It tells you the file was edited behind the tool's back. It does not stop that happening.

## Money and training time

- Every amount is a whole number of **centavos**, held as an integer, never as a decimal or a
  floating-point number. The unit is in the data model and on screen.
- **Released, liquidated, returned and the balance involve no division at all** — integer addition and
  subtraction only — so no rounding occurs in any of them.
- The **one** division in the tool is the claimable share of a training cost, `cost × band ÷ 100`. It is
  **floored** to the centavo: rounded down, never up, so the tool never produces a larger claim than the
  exact share.
- An amount with three or more decimal places is **refused**, not rounded. A third decimal is a typo and
  silently dropping it is how a reconciliation ends up a centavo out with nobody able to say where.
- Training time is whole **minutes**, compared in minutes. The attendance percentage is floored to a
  whole per cent before it is matched to a band, so a trainee on 79.9 per cent is in the lower band.

## Scope and accuracy — what it does NOT do

- **It is not TESDA's prescribed packet format.** See the notice at the top. The layout lives in exactly
  one file, `internal/scholarship/packetlayout.go`, so there is one place to change it when you have
  your office's real requirements.
- **It ships no rate, no allowance, no per-scholar cost and no deadline.** Not one peso figure comes from
  this tool. It also sets no liquidation or billing deadline and warns of none.
- **It produces no billing statement and no trainee report.** The billing statement is yours. The
  trainee report is generated from the trainee profiles encoded in **T2MIS** or **BSRS**. This tool
  records their references and the record behind them, and generates neither.
- **It holds no documents.** Not an attendance sheet, not a receipt, not an assessment result, not a
  certificate. It holds a *reference* — a number, a path, a note in your own words — and never the
  document itself. A tool that holds a provider's evidence is a tool that can lose it.
- **It is connected to nothing.** No outbound network call of any kind: no telemetry, no analytics, no
  update check, no third-party script or font, and no connection to T2MIS, BSRS or any other TESDA
  system. It submits nothing on your behalf.
- **No checklist closes.** The Affidavit of Undertaking a provider signs binds them to submit any other
  document TESDA or the Commission on Audit asks for, and the provincial office may verify a sample of
  scholars directly before paying. This tool's checklist is this tool's; your office's is the one that
  counts.
- **It knows only what you typed in.** A scholar you did not enrol cannot appear. A session you did not
  record is a missing record and is reported as one — but a session you recorded wrongly stays wrong.
- It makes nobody compliant, eligible or entitled to anything, and it is not advice.

## Jobs it leaves to other Open MSME tools

This tool records a *reference* to what these produce and reimplements none of them, so each fact has
one home rather than two that disagree.

| Tool | Its job |
|---|---|
| [TESDA UTPRAS Program Registration](https://sreenivas-sadhu-prabhakara.github.io/tesda-utpras-program-registration/) | Getting the programme registered under UTPRAS. This tool assumes yours already is, and holds your registration reference as text. |
| [Audit-grade Attendance (QR + selfie)](https://sreenivas-sadhu-prabhakara.github.io/audit-grade-attendance-qr-selfie/) | Capturing attendance at the session, with evidence. This tool holds the session totals and a reference to the capture record; it captures nothing and stores no photograph. |
| [TVET Competency-based Assessment](https://sreenivas-sadhu-prabhakara.github.io/tvet-competency-based-assessment/) | Running competency assessment and tracking certification. This tool records that a result exists, by its reference. It assesses nobody. |
| [Trainee Placement & Retention Outcome](https://sreenivas-sadhu-prabhakara.github.io/trainee-placement-retention-outcome/) | Employment outcomes and retention after training. This tool records a placement reference as one packet document; it tracks no retention. |
| [Skilling Scheme Batch Milestone Payment](https://sreenivas-sadhu-prabhakara.github.io/skilling-scheme-batch-milestone-payment/) | The Indian counterpart — PMKVY batch milestone tranches. Different scheme, different country, different arithmetic. This tool is Philippines-only. |

## Your data, and who can read it

Everything lives in **one JSON file**, at the path given by `-data`, printed when the tool starts and
shown in the interface.

It holds **personal data**: scholars' names, their addresses, and whatever identifier you record for
them. Treat it as you would the enrolment forms in your filing cabinet.

- **Who can read it:** the operating-system user account that owns it, and nobody else. The file is
  written with owner-only permissions (`0600` on macOS and Linux) and written atomically — to a
  temporary file in the same directory, then renamed into place — so an interrupted write cannot corrupt
  what you already had. Anyone with administrator or root access to that machine can read it, as can
  anyone you give the file to, and anywhere you copy or back it up to inherits the same responsibility.
  This tool cannot and does not control any of that.
- **A scholar's name, address or identifier never appears in a log line.** The tool's startup output
  names the data file and the port and nothing else.
- **A scholar's name or identifier never appears in the name of a file you download.** A file name
  travels through a downloads folder, an email subject and a chat message; the packet and the CSVs are
  named by programme reference and date only.
- Nothing leaves the machine. The interface is embedded in the binary, the tool binds to loopback, and
  it makes no outbound request of any kind.
- Back it up by copying that one file.

## Licence

MIT. See [LICENSE](LICENSE).
