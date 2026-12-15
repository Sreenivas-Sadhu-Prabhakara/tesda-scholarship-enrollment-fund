package scholarship

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ---------- money ----------

// Centavos is an amount of Philippine currency held as a whole number of
// centavos. Every amount in this tool is one of these, it is never converted
// to a float, and the unit travels with it: the JSON field is centavos, the
// interface labels the figure in pesos and centavos, and every export states
// the unit in its header.
//
// Public money is reconciled to the centavo. A peso amount held as a binary
// float cannot represent ₱1,234.57 exactly, and a liquidation that is one
// centavo out is a liquidation that gets sent back.
type Centavos int64

// Pesos renders the amount as a decimal string with two places and no
// grouping, for an export where a spreadsheet will read the column.
func (c Centavos) Pesos() string {
	negative := c < 0
	n := int64(c)
	if negative {
		n = -n
	}
	out := fmt.Sprintf("%d.%02d", n/CentavosPerPeso, n%CentavosPerPeso)
	if negative {
		return "-" + out
	}
	return out
}

// String renders the amount for a person to read, with thousands separators
// and the peso sign.
func (c Centavos) String() string {
	negative := c < 0
	n := int64(c)
	if negative {
		n = -n
	}
	whole := strconv.FormatInt(n/CentavosPerPeso, 10)
	var grouped strings.Builder
	for i, digit := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(digit)
	}
	out := fmt.Sprintf("PHP %s.%02d", grouped.String(), n%CentavosPerPeso)
	if negative {
		return "-" + out
	}
	return out
}

// ParseCentavos reads an amount a person typed. It accepts a plain integer
// number of pesos, a decimal with one or two places, grouping commas and
// spaces, and a leading peso sign. It refuses three or more decimal places
// rather than rounding them away, because an amount with a third decimal is a
// typo and silently dropping it is how a reconciliation goes wrong.
func ParseCentavos(raw string) (Centavos, error) {
	text := strings.TrimSpace(raw)
	text = strings.TrimPrefix(text, "PHP")
	text = strings.TrimPrefix(text, "php")
	text = strings.TrimPrefix(text, "₱") // the peso sign
	text = strings.ReplaceAll(text, ",", "")
	text = strings.ReplaceAll(text, " ", "")
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, fmt.Errorf("no amount was given")
	}

	negative := false
	switch text[0] {
	case '-':
		negative, text = true, text[1:]
	case '+':
		text = text[1:]
	}

	whole, fraction, hasFraction := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	pesos, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount: the part before the decimal point is not a whole number", raw)
	}
	var centavos int64
	if hasFraction {
		switch len(fraction) {
		case 0:
			// "100." — treat as no fraction.
		case 1:
			digit, err := strconv.ParseInt(fraction, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("%q is not an amount: %q is not a number of centavos", raw, fraction)
			}
			centavos = digit * 10
		case 2:
			centavos, err = strconv.ParseInt(fraction, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("%q is not an amount: %q is not a number of centavos", raw, fraction)
			}
		default:
			return 0, fmt.Errorf("%q has more than two decimal places; money here is whole centavos, and this tool will not round your figure for you", raw)
		}
	}
	if pesos > MaxCentavos/CentavosPerPeso {
		return 0, fmt.Errorf("%q is larger than this tool accepts (the cap is %s)", raw, Centavos(MaxCentavos))
	}
	total := pesos*CentavosPerPeso + centavos
	if negative {
		total = -total
	}
	return Centavos(total), nil
}

// ---------- training time ----------

// Minutes is a length of training time as a whole number of minutes. Hours
// are a display convenience; the comparison against a programme's required
// time is always made in minutes.
type Minutes int

// String renders the time as hours and minutes, which is how a training
// register reads.
func (m Minutes) String() string {
	negative := m < 0
	n := int(m)
	if negative {
		n = -n
	}
	out := fmt.Sprintf("%d h %02d m", n/60, n%60)
	if negative {
		return "-" + out
	}
	return out
}

// Hours renders the time as a decimal number of hours with two places, for a
// column a spreadsheet will total.
func (m Minutes) Hours() string {
	negative := m < 0
	n := int(m)
	if negative {
		n = -n
	}
	out := fmt.Sprintf("%d.%02d", n/60, (n%60)*100/60)
	if negative {
		return "-" + out
	}
	return out
}

// ParseMinutes reads training time a person typed. It accepts whole minutes
// ("90m", "90 min"), hours and minutes ("1h30", "1h 30m"), and a decimal
// number of hours ("1.5h", "1.5"), which it converts to minutes exactly and
// refuses if it does not land on a whole minute.
func ParseMinutes(raw string) (Minutes, error) {
	text := strings.ToLower(strings.TrimSpace(raw))
	text = strings.ReplaceAll(text, " ", "")
	if text == "" {
		return 0, fmt.Errorf("no training time was given")
	}

	if hoursPart, minutesPart, found := strings.Cut(text, "h"); found {
		hours, err := strconv.Atoi(hoursPart)
		if err != nil {
			// "1.5h" — a decimal number of hours.
			if minutesPart == "" || minutesPart == "r" || minutesPart == "rs" {
				return decimalHoursToMinutes(hoursPart, raw)
			}
			return 0, fmt.Errorf("%q is not a length of training time", raw)
		}
		minutesPart = strings.TrimSuffix(strings.TrimSuffix(minutesPart, "ins"), "in")
		minutesPart = strings.TrimSuffix(minutesPart, "m")
		minutes := 0
		if minutesPart != "" {
			minutes, err = strconv.Atoi(minutesPart)
			if err != nil {
				return 0, fmt.Errorf("%q is not a length of training time", raw)
			}
		}
		if minutes < 0 || hours < 0 {
			return 0, fmt.Errorf("training time cannot be negative")
		}
		return Minutes(hours*60 + minutes), nil
	}

	text = strings.TrimSuffix(strings.TrimSuffix(text, "ins"), "in")
	if plain, found := strings.CutSuffix(text, "m"); found {
		minutes, err := strconv.Atoi(plain)
		if err != nil {
			return 0, fmt.Errorf("%q is not a length of training time", raw)
		}
		if minutes < 0 {
			return 0, fmt.Errorf("training time cannot be negative")
		}
		return Minutes(minutes), nil
	}

	// A bare number is read as hours, because a training register is kept in
	// hours and "8" means a day's training, not eight minutes.
	return decimalHoursToMinutes(text, raw)
}

func decimalHoursToMinutes(text, raw string) (Minutes, error) {
	whole, fraction, hasFraction := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	hours, err := strconv.Atoi(whole)
	if err != nil || hours < 0 {
		return 0, fmt.Errorf("%q is not a length of training time; give hours (8), hours and minutes (7h30) or minutes (450m)", raw)
	}
	minutes := hours * 60
	if hasFraction && fraction != "" {
		if len(fraction) > 4 {
			return 0, fmt.Errorf("%q is too precise to be a length of training time", raw)
		}
		digits, err := strconv.Atoi(fraction)
		if err != nil || digits < 0 {
			return 0, fmt.Errorf("%q is not a length of training time", raw)
		}
		scale := 1
		for range fraction {
			scale *= 10
		}
		part := digits * 60
		if part%scale != 0 {
			return 0, fmt.Errorf("%q is not a whole number of minutes; training time here is whole minutes, and this tool will not round your figure for you", raw)
		}
		minutes += part / scale
	}
	return Minutes(minutes), nil
}

// ---------- dates ----------

// Date is a calendar day with no time and no zone: the day a session was held
// or a receipt was issued, as the operator asserts it. It is deliberately
// separate from the moment the tool recorded the entry, which the ledger
// stamps itself and nobody can set.
type Date struct {
	Year  int        `json:"y"`
	Month time.Month `json:"m"`
	Day   int        `json:"d"`
}

// NewDate builds a date.
func NewDate(year int, month time.Month, day int) Date {
	return Date{Year: year, Month: month, Day: day}
}

// Today is the local calendar day.
func Today() Date {
	now := time.Now()
	return NewDate(now.Year(), now.Month(), now.Day())
}

// Zero reports whether the date is unset.
func (d Date) Zero() bool { return d.Year == 0 && d.Month == 0 && d.Day == 0 }

// String renders the date as YYYY-MM-DD, or an empty string when unset.
func (d Date) String() string {
	if d.Zero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

// MarshalJSON writes the date as YYYY-MM-DD so the data file and the API read
// the same way a person would write it.
func (d Date) MarshalJSON() ([]byte, error) {
	return []byte(strconv.Quote(d.String())), nil
}

// UnmarshalJSON reads YYYY-MM-DD, and an empty string as unset.
func (d *Date) UnmarshalJSON(raw []byte) error {
	text, err := strconv.Unquote(string(raw))
	if err != nil {
		return fmt.Errorf("a date must be written as \"YYYY-MM-DD\"")
	}
	parsed, err := ParseDate(text)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// ParseDate reads YYYY-MM-DD. An empty string is an unset date, which is a
// different thing from an invalid one: the caller decides whether unset is
// allowed in the field being read.
func ParseDate(raw string) (Date, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return Date{}, nil
	}
	parsed, err := time.Parse("2006-01-02", text)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date written as YYYY-MM-DD", raw)
	}
	return NewDate(parsed.Year(), parsed.Month(), parsed.Day()), nil
}

// Before reports whether d falls before other. An unset date is before every
// real one.
func (d Date) Before(other Date) bool {
	if d.Year != other.Year {
		return d.Year < other.Year
	}
	if d.Month != other.Month {
		return d.Month < other.Month
	}
	return d.Day < other.Day
}

// After reports whether d falls after other.
func (d Date) After(other Date) bool { return other.Before(d) }
