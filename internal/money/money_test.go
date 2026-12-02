package money

import (
	"errors"
	"math"
	"testing"
)

func TestParseDecimal(t *testing.T) {
	tests := []struct {
		in   string
		want Pence
		err  error
	}{
		{"0.00", 0, nil},
		{"-0.00", 0, nil},
		{"0.01", 1, nil},
		{"-0.01", -1, nil},
		{"12.50", 1250, nil},
		{"-12.50", -1250, nil},
		{"1234.56", 123456, nil},
		{"1,234.56", 123456, nil},
		{"-1,234,567.89", -123456789, nil},
		{"999.99", 99999, nil},
		{"92233720368547758.07", math.MaxInt64, nil},
		{"-92233720368547758.08", math.MinInt64, nil},
		{"92,233,720,368,547,758.07", math.MaxInt64, nil},

		{"92233720368547758.08", 0, ErrOutOfRange},
		{"-92233720368547758.09", 0, ErrOutOfRange},
		{"100000000000000000.00", 0, ErrOutOfRange},

		{"", 0, ErrInvalid},
		{"-", 0, ErrInvalid},
		{"12", 0, ErrInvalid},
		{"12.5", 0, ErrInvalid},
		{"12.505", 0, ErrInvalid},
		{".50", 0, ErrInvalid},
		{"-.50", 0, ErrInvalid},
		{"12.", 0, ErrInvalid},
		{"+12.50", 0, ErrInvalid},
		{"--12.50", 0, ErrInvalid},
		{"12.50-", 0, ErrInvalid},
		{"(12.50)", 0, ErrInvalid},
		{" 12.50", 0, ErrInvalid},
		{"12.50 ", 0, ErrInvalid},
		{"- 12.50", 0, ErrInvalid},
		{"£12.50", 0, ErrInvalid},
		{"12,50", 0, ErrInvalid},
		{"1.234,56", 0, ErrInvalid},
		{"1e3", 0, ErrInvalid},
		{"0x10.00", 0, ErrInvalid},
		{"012.50", 0, ErrInvalid},
		{"00.50", 0, ErrInvalid},
		{"1,23.45", 0, ErrInvalid},
		{"1234,567.89", 0, ErrInvalid},
		{",123.45", 0, ErrInvalid},
		{"1,,234.00", 0, ErrInvalid},
		{"1,234,.00", 0, ErrInvalid},
		{"0,123.00", 0, ErrInvalid},
		{"012,345.00", 0, ErrInvalid},
		{"12.5a", 0, ErrInvalid},
		{"١٢.٥٠", 0, ErrInvalid}, // Arabic-Indic digits
		{"１２.５０", 0, ErrInvalid}, // Full-width digits
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseDecimal(tt.in)
			if !errors.Is(err, tt.err) {
				t.Fatalf("ParseDecimal(%q) error = %v, want %v", tt.in, err, tt.err)
			}
			if got != tt.want {
				t.Errorf("ParseDecimal(%q) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}

func TestAdd(t *testing.T) {
	tests := []struct {
		a, b, want Pence
		err        error
	}{
		{1250, -300, 950, nil},
		{-1250, -300, -1550, nil},
		{math.MaxInt64, 0, math.MaxInt64, nil},
		{math.MaxInt64, math.MinInt64, -1, nil},
		{math.MaxInt64 - 1, 1, math.MaxInt64, nil},
		{math.MinInt64 + 1, -1, math.MinInt64, nil},
		{math.MaxInt64, 1, 0, ErrOutOfRange},
		{math.MinInt64, -1, 0, ErrOutOfRange},
		{math.MinInt64, math.MinInt64, 0, ErrOutOfRange},
	}
	for _, tt := range tests {
		got, err := Add(tt.a, tt.b)
		if !errors.Is(err, tt.err) || got != tt.want {
			t.Errorf("Add(%d, %d) = %d, %v; want %d, %v", tt.a, tt.b, got, err, tt.want, tt.err)
		}
	}
}

func TestString(t *testing.T) {
	tests := map[Pence]string{
		0:             "0.00",
		5:             "0.05",
		-5:            "-0.05",
		1250:          "12.50",
		-123456:       "-1234.56",
		math.MaxInt64: "92233720368547758.07",
		math.MinInt64: "-92233720368547758.08",
	}
	for p, want := range tests {
		if got := p.String(); got != want {
			t.Errorf("Pence(%d).String() = %q, want %q", int64(p), got, want)
		}
	}
}

// FuzzParseDecimal tries many generated inputs. `go test` only runs the seed
// values below. To search for new failures, run:
//
//	go test ./internal/money -fuzz FuzzParseDecimal -fuzztime 30s
func FuzzParseDecimal(f *testing.F) {
	for _, seed := range []string{"0.00", "-12.50", "1,234.56", "92233720368547758.07", "-92233720368547758.08", "12.5", "+1.00", "1,23.45", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		p, err := ParseDecimal(s)
		if err != nil {
			if p != 0 {
				t.Errorf("ParseDecimal(%q) returned %d with an error", s, p)
			}
			return
		}
		// Any accepted amount must format and parse back to the same value.
		again, err := ParseDecimal(p.String())
		if err != nil || again != p {
			t.Errorf("ParseDecimal(%q) = %d, but its String() %q parsed as %d, %v", s, p, p.String(), again, err)
		}
	})
}
