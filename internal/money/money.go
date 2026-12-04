// Package money handles amounts as whole pence. Never use floats for money:
// see docs/decisions/0002-store-money-as-whole-pence.md.
package money

import (
	"errors"
	"math"
	"strconv"
)

// Pence is an amount in whole pence. Positive means money in and negative
// means money out. Unlike an alias, this named type means Go reports an error
// if a plain int64 is used where Pence is expected.
type Pence int64

var (
	// ErrInvalid means the text isn't an amount in the expected format.
	ErrInvalid = errors.New("invalid amount")
	// ErrOutOfRange means the amount is too large to store.
	ErrOutOfRange = errors.New("amount out of range")
)

// ParseDecimal converts text such as "-1,234.56" to pence without using
// floats. It accepts an optional minus sign, digits with optional thousands
// separators in the right places, and exactly two decimal places.
//
// It rejects anything else, including "+12.50", "12.5", "£12.50", "012.50"
// and spaces, rather than guessing what the text means. Errors don't include
// the text, which could be financial data.
func ParseDecimal(s string) (Pence, error) {
	negative := len(s) > 0 && s[0] == '-'
	if negative {
		s = s[1:]
	}

	// Every valid amount ends with a point and two decimal places.
	if len(s) < 4 || s[len(s)-3] != '.' {
		return 0, ErrInvalid
	}
	whole, fraction := s[:len(s)-3], s[len(s)-2:]
	digits, ok := wholeDigits(whole)
	if !ok || !allDigits(fraction) {
		return 0, ErrInvalid
	}

	// Build the amount in pence from the digits. uint64 can hold one more than
	// the largest int64, which the smallest negative amount needs.
	limit := uint64(math.MaxInt64)
	if negative {
		limit++
	}
	var n uint64
	for _, c := range digits + fraction {
		d := uint64(c - '0')
		if n > (limit-d)/10 {
			return 0, ErrOutOfRange
		}
		n = n*10 + d
	}

	if negative {
		// -int64(n) would overflow for the smallest value, so convert first.
		return Pence(-int64(n-1) - 1), nil
	}
	return Pence(n), nil
}

// wholeDigits checks the pounds part and returns its digits without thousands
// separators. Leading zeros are only allowed in "0".
func wholeDigits(s string) (string, bool) {
	if s == "" {
		return "", false
	}
	groups := splitGroups(s)
	first := groups[0]
	if !allDigits(first) || (len(first) > 1 && first[0] == '0') {
		return "", false
	}
	if len(groups) == 1 {
		return first, true
	}

	// With separators, the first group has 1 to 3 digits and the rest have
	// exactly 3, such as "1,234,567".
	if len(first) > 3 || first == "0" {
		return "", false
	}
	digits := first
	for _, g := range groups[1:] {
		if len(g) != 3 || !allDigits(g) {
			return "", false
		}
		digits += g
	}
	return digits, true
}

func splitGroups(s string) []string {
	var groups []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			groups = append(groups, s[start:i])
			start = i + 1
		}
	}
	return append(groups, s[start:])
}

// allDigits only accepts ASCII digits, so digits from other scripts, such as
// Arabic-Indic digits, are rejected.
func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Add returns a + b, or ErrOutOfRange if the result is too large to store.
// Plain + would silently wrap around to a value with the wrong sign.
func Add(a, b Pence) (Pence, error) {
	sum := a + b
	if (a > 0 && b > 0 && sum < 0) || (a < 0 && b < 0 && sum >= 0) {
		return 0, ErrOutOfRange
	}
	return sum, nil
}

// String formats the amount as pounds with two decimal places, such as
// "-1234.56". It's for tests and debugging. The API returns pence instead.
func (p Pence) String() string {
	sign := ""
	n := uint64(p)
	if p < 0 {
		sign = "-"
		n = -n // Two's complement, so this also works for the smallest value.
	}
	pence := strconv.FormatUint(n%100, 10)
	if len(pence) == 1 {
		pence = "0" + pence
	}
	return sign + strconv.FormatUint(n/100, 10) + "." + pence
}
