package civil

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	const ukLayout = "02/01/2006"
	tests := []struct {
		layout, in, want string
		ok               bool
	}{
		{ukLayout, "05/01/2026", "2026-01-05", true},
		{ukLayout, "31/12/2025", "2025-12-31", true},
		{ukLayout, "29/02/2024", "2024-02-29", true}, // Leap year
		{"2006-01-02", "2026-01-05", "2026-01-05", true},

		{ukLayout, "29/02/2025", "", false}, // Not a leap year
		{ukLayout, "31/04/2026", "", false},
		{ukLayout, "00/01/2026", "", false},
		{ukLayout, "05/13/2026", "", false},
		{ukLayout, "5/1/2026", "", false},
		{ukLayout, "05/01/26", "", false},
		{ukLayout, "2026-01-05", "", false},
		{ukLayout, " 05/01/2026", "", false},
		{ukLayout, "05/01/2026 ", "", false},
		{ukLayout, "05/01/2026 10:00", "", false},
		{ukLayout, "", "", false},
		{"2006-01-02", "2026-1-5", "", false},
	}
	for _, tt := range tests {
		got, err := Parse(tt.layout, tt.in)
		if !tt.ok {
			if !errors.Is(err, ErrInvalid) {
				t.Errorf("Parse(%q, %q) error = %v, want ErrInvalid", tt.layout, tt.in, err)
			}
			continue
		}
		if err != nil || got.String() != tt.want {
			t.Errorf("Parse(%q, %q) = %v, %v; want %s", tt.layout, tt.in, got, err, tt.want)
		}
	}
}

func TestNewRejectsDatesThatDontExist(t *testing.T) {
	if _, err := New(2026, time.February, 30); !errors.Is(err, ErrInvalid) {
		t.Errorf("New(2026, February, 30) error = %v, want ErrInvalid", err)
	}
}

// The date must stay the same whatever the computer's time zone is.
func TestDateIgnoresLocalTimeZone(t *testing.T) {
	original := time.Local
	t.Cleanup(func() { time.Local = original })

	for _, zone := range []string{"America/Los_Angeles", "Pacific/Kiritimati", "Europe/London"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Skipf("time zone data isn't available: %v", err)
		}
		time.Local = loc
		d, err := Parse("02/01/2006", "01/01/2026")
		if err != nil || d.String() != "2026-01-01" {
			t.Errorf("in %s: got %v, %v; want 2026-01-01", zone, d, err)
		}
	}
}

func TestJSON(t *testing.T) {
	d, err := New(2026, time.January, 5)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(struct {
		Date Date `json:"date"`
	}{d})
	if err != nil || string(b) != `{"date":"2026-01-05"}` {
		t.Fatalf("json.Marshal = %s, %v", b, err)
	}

	var back struct {
		Date Date `json:"date"`
	}
	if err := json.Unmarshal(b, &back); err != nil || back.Date != d {
		t.Errorf("json.Unmarshal = %v, %v; want %v", back.Date, err, d)
	}
	if err := json.Unmarshal([]byte(`{"date":"05/01/2026"}`), &back); err == nil {
		t.Error("json.Unmarshal accepted a date that isn't YYYY-MM-DD")
	}
	if _, err := json.Marshal(struct{ Date Date }{}); err == nil {
		t.Error("json.Marshal accepted a zero date")
	}
}

func TestCompare(t *testing.T) {
	a, _ := New(2026, time.January, 5)
	b, _ := New(2026, time.January, 6)
	if !a.Before(b) || !b.After(a) || a.After(b) || a == b {
		t.Error("dates don't compare correctly")
	}
	same, _ := New(2026, time.January, 5)
	// Date can be compared with ==, because it always stores midnight UTC.
	if a != same {
		t.Error("equal dates aren't ==")
	}
}
