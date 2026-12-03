// Package bankcsv reads bank statement CSV files using a bank profile, which
// describes one bank's export format. See "Bank profiles" in docs/design.md.
package bankcsv

import "slices"

// Profile describes a CSV export format. Profiles are written in Go rather
// than configured, so each new format is reviewed and tested.
//
// It only supports one signed amount column. Add fields when a real bank
// needs something else, such as separate debit and credit columns.
type Profile struct {
	// Name identifies the profile in requests and saved imports, so it must
	// never change.
	Name string
	// Label is the name shown to the user.
	Label string
	// Version changes whenever parsing changes, so imports record exactly how
	// their rows were read.
	Version int
	// Header must match the file's first row exactly, in order.
	Header []string

	DateColumn        string
	DescriptionColumn string
	AmountColumn      string
	// DateLayout is a Go layout, such as "02/01/2006" for DD/MM/YYYY.
	DateLayout string

	// Excluded lists columns that are never stored, such as account numbers.
	Excluded []string
}

// Synthetic is a made-up format for development and tests. It doesn't
// represent a real bank.
var Synthetic = Profile{
	Name:              "synthetic",
	Label:             "Synthetic test format",
	Version:           1,
	Header:            []string{"Date", "Description", "Amount", "Balance", "Account Number"},
	DateColumn:        "Date",
	DescriptionColumn: "Description",
	AmountColumn:      "Amount",
	DateLayout:        "02/01/2006",
	Excluded:          []string{"Account Number"},
}

// profiles lists every supported profile. Add real bank profiles here.
var profiles = []Profile{Synthetic}

// Profiles returns the supported profiles. It returns a copy, so callers
// can't change the list.
func Profiles() []Profile {
	return slices.Clone(profiles)
}

// LookupProfile returns the profile with the given name.
func LookupProfile(name string) (Profile, bool) {
	i := slices.IndexFunc(profiles, func(p Profile) bool { return p.Name == name })
	if i < 0 {
		return Profile{}, false
	}
	return profiles[i], true
}

// column returns the position of a column in the header.
func (p Profile) column(name string) int {
	return slices.Index(p.Header, name)
}

// StoredHeader returns the header without excluded columns.
func (p Profile) StoredHeader() []string {
	return p.keep(p.Header)
}

// keep returns the cells that aren't in excluded columns. It returns a new
// slice, so the excluded values can't be reached through it.
func (p Profile) keep(cells []string) []string {
	kept := make([]string, 0, len(cells))
	for i, cell := range cells {
		if !slices.Contains(p.Excluded, p.Header[i]) {
			kept = append(kept, cell)
		}
	}
	return kept
}
