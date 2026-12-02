// Package civil provides a calendar date without a time or time zone, like
// Ruby's Date. Statement dates use it because a time.Time at midnight can move
// to the day before when it's converted to another time zone.
package civil

import (
	"errors"
	"time"
)

const isoLayout = "2006-01-02"

// ErrInvalid means the text isn't a real date in the expected format.
var ErrInvalid = errors.New("invalid date")

// Date is a calendar date. The zero value means "no date".
type Date struct {
	// t is always midnight UTC. It's unexported, so other packages can't
	// create a Date with a time or another time zone.
	t time.Time
}

// New returns the date for a year, month and day, or an error if it doesn't
// exist, such as 30 February.
func New(year int, month time.Month, day int) (Date, error) {
	t := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	// time.Date silently changes 30 February to 2 March, so check it didn't.
	if t.Year() != year || t.Month() != month || t.Day() != day {
		return Date{}, ErrInvalid
	}
	return Date{t: t}, nil
}

// Parse reads a date using a Go layout containing only date parts, such as
// "02/01/2006" for DD/MM/YYYY. Go layouts describe one example date,
// 2 January 2006, rather than using codes like Ruby's "%d/%m/%Y".
//
// It's stricter than time.Parse: the text must be exactly what the layout
// would produce, so "5/1/2026" is rejected for "02/01/2006".
func Parse(layout, s string) (Date, error) {
	t, err := time.ParseInLocation(layout, s, time.UTC)
	if err != nil || t.Format(layout) != s {
		// Don't wrap the error, as it would include the text.
		return Date{}, ErrInvalid
	}
	return New(t.Year(), t.Month(), t.Day())
}

// IsZero reports whether d is the zero value.
func (d Date) IsZero() bool { return d.t.IsZero() }

// Year, Month and Day return the parts of the date.
func (d Date) Year() int          { return d.t.Year() }
func (d Date) Month() time.Month  { return d.t.Month() }
func (d Date) Day() int           { return d.t.Day() }
func (d Date) Before(e Date) bool { return d.t.Before(e.t) }
func (d Date) After(e Date) bool  { return d.t.After(e.t) }

// String returns the date as YYYY-MM-DD.
func (d Date) String() string { return d.t.Format(isoLayout) }

// MarshalText makes JSON use YYYY-MM-DD.
func (d Date) MarshalText() ([]byte, error) {
	if d.IsZero() {
		return nil, errors.New("civil: can't encode a zero date")
	}
	return []byte(d.String()), nil
}

// UnmarshalText reads a YYYY-MM-DD date from JSON.
func (d *Date) UnmarshalText(b []byte) error {
	parsed, err := Parse(isoLayout, string(b))
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}
