package scholarship

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestParseCentavos(t *testing.T) {
	cases := []struct {
		in   string
		want Centavos
	}{
		{"0", 0},
		{"1", 100},
		{"12690", 1_269_000},
		{"12,690.00", 1_269_000},
		{"PHP 12,690.00", 1_269_000},
		{"₱ 1 234.56", 123_456},
		{"0.01", 1},
		{"0.1", 10},
		{".5", 50},
		{"100.", 10_000},
		{"-250.75", -25_075},
		{"+250.75", 25_075},
		{"22147", 2_214_700},
	}
	for _, c := range cases {
		got, err := ParseCentavos(c.in)
		if err != nil {
			t.Fatalf("ParseCentavos(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("ParseCentavos(%q) = %d centavos, want %d", c.in, got, c.want)
		}
	}
}

// A third decimal place is a typo, and rounding it away silently is how a
// reconciliation ends up a centavo out with nobody able to say where.
func TestParseCentavosRefusesSubCentavo(t *testing.T) {
	for _, bad := range []string{"1.234", "0.001", "12,690.125"} {
		if _, err := ParseCentavos(bad); err == nil {
			t.Errorf("ParseCentavos(%q) was accepted; it has more than two decimal places", bad)
		} else if !strings.Contains(err.Error(), "will not round") {
			t.Errorf("ParseCentavos(%q) refused with %q, which does not say why", bad, err)
		}
	}
}

func TestParseCentavosRefusesRubbish(t *testing.T) {
	for _, bad := range []string{"", "   ", "abc", "1.2.3", "12a.00"} {
		if _, err := ParseCentavos(bad); err == nil {
			t.Errorf("ParseCentavos(%q) was accepted", bad)
		}
	}
}

func TestParseCentavosRefusesOverCap(t *testing.T) {
	if _, err := ParseCentavos("999999999999"); err == nil {
		t.Error("an amount far over the cap was accepted")
	}
}

func TestCentavosFormatting(t *testing.T) {
	cases := []struct {
		in     Centavos
		pesos  string
		pretty string
	}{
		{0, "0.00", "PHP 0.00"},
		{1, "0.01", "PHP 0.01"},
		{2_214_700, "22147.00", "PHP 22,147.00"},
		{123_456_789, "1234567.89", "PHP 1,234,567.89"},
		{-25_075, "-250.75", "-PHP 250.75"},
	}
	for _, c := range cases {
		if got := c.in.Pesos(); got != c.pesos {
			t.Errorf("Centavos(%d).Pesos() = %q, want %q", c.in, got, c.pesos)
		}
		if got := c.in.String(); got != c.pretty {
			t.Errorf("Centavos(%d).String() = %q, want %q", c.in, got, c.pretty)
		}
	}
}

// Money must survive a round trip through the data file as an integer. A
// float would lose a centavo somewhere in the middle of a batch.
func TestCentavosMarshalsAsAnInteger(t *testing.T) {
	raw, err := json.Marshal(Centavos(2_214_701))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "2214701" {
		t.Fatalf("Centavos marshalled as %s; it has to be a plain integer of centavos", raw)
	}
	var back Centavos
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back != 2_214_701 {
		t.Fatalf("round trip gave %d", back)
	}
}

func TestParseMinutes(t *testing.T) {
	cases := []struct {
		in   string
		want Minutes
	}{
		{"8", 480},
		{"8h", 480},
		{"7h30", 450},
		{"7h30m", 450},
		{"7h 30 m", 450},
		{"450m", 450},
		{"450 mins", 450},
		{"1.5", 90},
		{"1.5h", 90},
		{"0.25", 15},
		{"302", 302 * 60},
		{"0", 0},
	}
	for _, c := range cases {
		got, err := ParseMinutes(c.in)
		if err != nil {
			t.Fatalf("ParseMinutes(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("ParseMinutes(%q) = %d minutes, want %d", c.in, got, c.want)
		}
	}
}

func TestParseMinutesRefusesPartMinutes(t *testing.T) {
	// A tenth of an hour is six minutes, which is fine. A hundredth is not a
	// whole minute, and the tool refuses rather than rounding.
	if _, err := ParseMinutes("1.1"); err != nil {
		t.Fatalf("1.1 hours is 66 minutes exactly: %v", err)
	}
	for _, bad := range []string{"1.01", "0.333"} {
		if _, err := ParseMinutes(bad); err == nil {
			t.Errorf("ParseMinutes(%q) was accepted; it is not a whole number of minutes", bad)
		}
	}
	for _, bad := range []string{"", "abc", "-5", "8hx"} {
		if _, err := ParseMinutes(bad); err == nil {
			t.Errorf("ParseMinutes(%q) was accepted", bad)
		}
	}
}

func TestMinutesFormatting(t *testing.T) {
	cases := []struct {
		in    Minutes
		human string
		hours string
	}{
		{0, "0 h 00 m", "0.00"},
		{90, "1 h 30 m", "1.50"},
		{450, "7 h 30 m", "7.50"},
		{18120, "302 h 00 m", "302.00"},
		{65, "1 h 05 m", "1.08"},
	}
	for _, c := range cases {
		if got := c.in.String(); got != c.human {
			t.Errorf("Minutes(%d).String() = %q, want %q", c.in, got, c.human)
		}
		if got := c.in.Hours(); got != c.hours {
			t.Errorf("Minutes(%d).Hours() = %q, want %q", c.in, got, c.hours)
		}
	}
}

func TestDateParsingAndOrder(t *testing.T) {
	empty, err := ParseDate("  ")
	if err != nil || !empty.Zero() {
		t.Fatalf("an empty date should parse as unset, got %v %v", empty, err)
	}
	day, err := ParseDate("2026-02-02")
	if err != nil {
		t.Fatal(err)
	}
	if day.Year != 2026 || day.Month != time.February || day.Day != 2 {
		t.Fatalf("parsed %v", day)
	}
	if day.String() != "2026-02-02" {
		t.Fatalf("rendered %q", day.String())
	}
	if _, err := ParseDate("02/02/2026"); err == nil {
		t.Error("a date in the wrong shape was accepted")
	}
	if _, err := ParseDate("2026-13-01"); err == nil {
		t.Error("month 13 was accepted")
	}
	earlier := NewDate(2026, time.January, 31)
	if !earlier.Before(day) || !day.After(earlier) {
		t.Error("date ordering is wrong")
	}
	if day.Before(day) || day.After(day) {
		t.Error("a date is neither before nor after itself")
	}
}

func TestDateJSONRoundTrip(t *testing.T) {
	raw, err := json.Marshal(NewDate(2026, time.December, 1))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `"2026-12-01"` {
		t.Fatalf("a date marshalled as %s", raw)
	}
	var back Date
	if err := json.Unmarshal([]byte(`"2026-12-01"`), &back); err != nil {
		t.Fatal(err)
	}
	if back.String() != "2026-12-01" {
		t.Fatalf("round trip gave %q", back)
	}
	if err := json.Unmarshal([]byte(`"01-12-2026"`), &back); err == nil {
		t.Error("a date in the wrong shape was accepted from JSON")
	}
}
